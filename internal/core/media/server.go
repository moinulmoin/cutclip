package media

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/moinulmoin/cutclip/internal/core/engine"
	"github.com/moinulmoin/cutclip/internal/core/logging"
	"github.com/moinulmoin/cutclip/internal/core/proc"
)

type RegisteredMedia struct {
	ID           string
	SourcePath   string
	PlaybackPath string
	Probe        *ProbeInfo
}

type ThumbnailManifest struct {
	Count    int      `json:"count"`
	Interval float64  `json:"interval"`
	URLs     []string `json:"urls"`
}

type WaveformPeaks struct {
	Duration float64   `json:"duration"`
	Peaks    []float64 `json:"peaks"`
}

// Server serves registered local media over 127.0.0.1 with strict token auth,
// opaque media ID allowlisting (no filesystem path parameters), Range support,
// keyframe thumbnails, and compact waveform peaks.
type Server struct {
	mu       sync.RWMutex
	engines  *engine.Manager
	cacheDir string
	logger   *logging.Logger

	token    string
	addr     string
	listener net.Listener
	httpSrv  *http.Server

	registry      map[string]*RegisteredMedia
	remoteURLs    map[string]string
	remoteClient  *http.Client
	proxyProvider func() string
}

// SetProxyProvider configures an optional app-scoped proxy callback for remote preview proxying.
func (s *Server) SetProxyProvider(fn func() string) {
	s.mu.Lock()
	s.proxyProvider = fn
	s.mu.Unlock()
}

func (s *Server) httpClientForRemote() *http.Client {
	s.mu.RLock()
	fn := s.proxyProvider
	s.mu.RUnlock()
	if fn != nil {
		if raw := strings.TrimSpace(fn()); raw != "" {
			if u, err := url.Parse(raw); err == nil {
				return &http.Client{
					Transport: &http.Transport{
						Proxy: http.ProxyURL(u),
					},
				}
			}
		}
	}
	return s.remoteClient
}

func NewServer(engines *engine.Manager, cacheDir string, logger *logging.Logger) (*Server, error) {
	tokBytes := make([]byte, 24)
	if _, err := rand.Read(tokBytes); err != nil {
		return nil, err
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}

	s := &Server{
		engines:  engines,
		cacheDir: cacheDir,
		logger:   logger,
		token:    hex.EncodeToString(tokBytes),
		addr:         ln.Addr().String(),
		listener:     ln,
		registry:     make(map[string]*RegisteredMedia),
		remoteURLs:   make(map[string]string),
		remoteClient: &http.Client{Timeout: 0},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/media/", s.handleMedia)

	s.httpSrv = &http.Server{
		Handler:           s.authMiddleware(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		if err := s.httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed && logger != nil {
			logger.Error("media-server", "server exited: %v", err)
		}
	}()

	return s, nil
}

func (s *Server) BaseURL() string {
	return "http://" + s.addr
}

func (s *Server) Token() string {
	return s.token
}

func (s *Server) Close(ctx context.Context) error {
	if s.httpSrv != nil {
		return s.httpSrv.Shutdown(ctx)
	}
	return nil
}

// Register probes a local media file, prepares a remux/proxy if required for webview playback,
// and registers it under an opaque random media ID.
func (s *Server) Register(ctx context.Context, filePath string) (*RegisteredMedia, error) {
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, err
	}

	info, err := Probe(ctx, s.engines, absPath)
	if err != nil {
		return nil, err
	}

	idBytes := make([]byte, 12)
	_, _ = rand.Read(idBytes)
	id := hex.EncodeToString(idBytes)

	playbackPath := absPath
	switch info.PlaybackMode {
	case PlaybackRemux:
		remuxed, rErr := s.prepareFastRemux(ctx, id, absPath)
		if rErr != nil {
			return nil, fmt.Errorf("failed to prepare compatible MP4 preview for %s: %w", filepath.Base(absPath), rErr)
		}
		playbackPath = remuxed
	case PlaybackProxy:
		proxied, pErr := s.preparePreviewProxy(ctx, id, absPath)
		if pErr != nil {
			return nil, fmt.Errorf("failed to generate playable preview proxy for %s: %w", filepath.Base(absPath), pErr)
		}
		playbackPath = proxied
	}

	item := &RegisteredMedia{
		ID:           id,
		SourcePath:   absPath,
		PlaybackPath: playbackPath,
		Probe:        info,
	}

	s.mu.Lock()
	s.registry[id] = item
	s.mu.Unlock()

	return item, nil
}

func (s *Server) Lookup(id string) (*RegisteredMedia, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.registry[id]
	return item, ok
}

// RegisterRemoteProxy registers a validated remote media stream URL under an opaque random ID
// and returns the local 127.0.0.1 tokenized proxy URL so WKWebView & WebView2 stream with native Range support.
func (s *Server) RegisterRemoteProxy(remoteURL string) (string, string) {
	idBytes := make([]byte, 12)
	_, _ = rand.Read(idBytes)
	id := hex.EncodeToString(idBytes)

	s.mu.Lock()
	s.remoteURLs[id] = remoteURL
	s.mu.Unlock()

	return id, fmt.Sprintf("%s/media/remote/%s?token=%s", s.BaseURL(), id, s.token)
}

func (s *Server) LookupRemote(id string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.remoteURLs[id]
	return u, ok
}

func (s *Server) StreamURL(id string) string {
	return fmt.Sprintf("http://%s/media/%s/stream?token=%s", s.addr, id, s.token)
}

func (s *Server) PeaksURL(id string) string {
	return fmt.Sprintf("http://%s/media/%s/peaks.json?token=%s", s.addr, id, s.token)
}

func (s *Server) ThumbsManifestURL(id string) string {
	return fmt.Sprintf("http://%s/media/%s/thumbs/manifest.json?token=%s", s.addr, id, s.token)
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Reject DNS rebinding / non-loopback Host headers
		if r.Host != s.addr {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}

		// Allow Wails webview origins (wails://wails.localhost, http://wails.localhost, localhost dev)
		origin := r.Header.Get("Origin")
		if origin != "" {
			if isAllowedOrigin(origin) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Headers", "Range, X-CutClip-Token")
				w.Header().Set("Access-Control-Expose-Headers", "Content-Range, Accept-Ranges, Content-Length")
			} else {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		provided := r.URL.Query().Get("token")
		if provided == "" {
			provided = r.Header.Get("X-CutClip-Token")
		}
		if subtle.ConstantTimeCompare([]byte(provided), []byte(s.token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func isAllowedOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if scheme == "wails" && (host == "wails.localhost" || host == "") {
		return true
	}
	if (scheme == "http" || scheme == "https") && host == "wails.localhost" {
		return true
	}
	if scheme == "http" && (host == "localhost" || host == "127.0.0.1") {
		return true
	}
	return false
}

func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	// Expected paths:
	// /media/remote/{id}
	// /media/{id}/stream
	// /media/{id}/peaks.json
	// /media/{id}/thumbs/manifest.json
	// /media/{id}/thumbs/{index}.jpg
	trimmed := strings.TrimPrefix(r.URL.Path, "/media/")
	parts := strings.Split(trimmed, "/")
	if len(parts) < 2 {
		http.NotFound(w, r)
		return
	}

	if parts[0] == "remote" && len(parts) == 2 {
		s.serveRemoteProxy(w, r, parts[1])
		return
	}

	id := parts[0]
	item, ok := s.Lookup(id)
	if !ok {
		http.NotFound(w, r)
		return
	}

	switch parts[1] {
	case "stream":
		s.serveStream(w, r, item)
	case "peaks.json":
		s.servePeaks(w, r, item)
	case "thumbs":
		if len(parts) != 3 {
			http.NotFound(w, r)
			return
		}
		if parts[2] == "manifest.json" {
			s.serveThumbManifest(w, r, item)
			return
		}
		s.serveThumbImage(w, r, item, parts[2])
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) serveRemoteProxy(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	targetURL, ok := s.LookupRemote(id)
	if !ok || targetURL == "" {
		http.NotFound(w, r)
		return
	}

	upReq, err := http.NewRequestWithContext(r.Context(), r.Method, targetURL, nil)
	if err != nil {
		http.Error(w, "invalid remote stream", http.StatusBadGateway)
		return
	}
	if rng := r.Header.Get("Range"); rng != "" {
		upReq.Header.Set("Range", rng)
	}
	if ifRange := r.Header.Get("If-Range"); ifRange != "" {
		upReq.Header.Set("If-Range", ifRange)
	}
	upReq.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Safari/605.1.15")

	resp, err := s.httpClientForRemote().Do(upReq)
	if err != nil {
		if r.Context().Err() == nil && s.logger != nil {
			s.logger.Warn("media-proxy", "upstream remote stream error: %v", err)
		}
		http.Error(w, "upstream stream unavailable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	for _, hdr := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified"} {
		if val := resp.Header.Get(hdr); val != "" {
			w.Header().Set(hdr, val)
		}
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "video/mp4")
	}
	if w.Header().Get("Accept-Ranges") == "" {
		w.Header().Set("Accept-Ranges", "bytes")
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

func (s *Server) serveStream(w http.ResponseWriter, r *http.Request, item *RegisteredMedia) {
	f, err := os.Open(item.PlaybackPath)
	if err != nil {
		http.Error(w, "media file unreadable", http.StatusNotFound)
		return
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		http.Error(w, "stat failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, filepath.Base(item.PlaybackPath), st.ModTime(), f)
}

func (s *Server) prepareFastRemux(ctx context.Context, id, srcPath string) (string, error) {
	ffmpegBin := s.engines.Path(engine.ToolFFmpeg)
	if ffmpegBin == "" {
		return "", fmt.Errorf("ffmpeg missing")
	}
	remuxDir := filepath.Join(s.cacheDir, "remux")
	_ = os.MkdirAll(remuxDir, 0o755)
	outPath := filepath.Join(remuxDir, id+".mp4")

	tctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	cmd := exec.Command(ffmpegBin,
		"-y", "-hide_banner", "-loglevel", "error",
		"-i", srcPath,
		"-c", "copy",
		"-movflags", "+faststart",
		outPath,
	)
	cmd.Env = s.engines.Environment()
	if err := proc.StartAndWait(tctx, cmd); err != nil {
		_ = os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}

// preparePreviewProxy creates a fast low-res H.264/AAC preview proxy for codecs that native
// webviews cannot decode directly (e.g. ProRes, DTS, or unsupported HEVC). Final exports always use SourcePath.
func (s *Server) preparePreviewProxy(ctx context.Context, id, srcPath string) (string, error) {
	ffmpegBin := s.engines.Path(engine.ToolFFmpeg)
	if ffmpegBin == "" {
		return "", fmt.Errorf("ffmpeg missing")
	}
	proxyDir := filepath.Join(s.cacheDir, "proxies")
	_ = os.MkdirAll(proxyDir, 0o755)
	outPath := filepath.Join(proxyDir, id+".mp4")

	tctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	cmd := exec.Command(ffmpegBin,
		"-y", "-hide_banner", "-loglevel", "error",
		"-i", srcPath,
		"-vf", "scale='min(960,iw)':-2",
		"-c:v", "libx264", "-preset", "ultrafast", "-crf", "28", "-g", "30", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "128k",
		"-movflags", "+faststart",
		outPath,
	)
	cmd.Env = s.engines.Environment()
	if err := proc.StartAndWait(tctx, cmd); err != nil {
		_ = os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}

// ComputeWaveformPeaks computes compact normalized peak buckets (0..1) via ffmpeg mono 8kHz PCM pipe.
func (s *Server) ComputeWaveformPeaks(ctx context.Context, item *RegisteredMedia, bucketCount int) (*WaveformPeaks, error) {
	if bucketCount <= 0 || bucketCount > 2000 {
		bucketCount = 600
	}
	peaksFile := filepath.Join(s.cacheDir, "peaks", item.ID+".json")
	if raw, err := os.ReadFile(peaksFile); err == nil {
		var cached WaveformPeaks
		if json.Unmarshal(raw, &cached) == nil && len(cached.Peaks) > 0 {
			return &cached, nil
		}
	}

	ffmpegBin := s.engines.Path(engine.ToolFFmpeg)
	if ffmpegBin == "" || !item.Probe.HasAudio {
		return &WaveformPeaks{Duration: item.Probe.Duration, Peaks: make([]float64, 0)}, nil
	}

	tctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	// Downsample audio to 4kHz mono 16-bit PCM — fast & tiny (~8 KB/sec even for long videos)
	cmd := exec.Command(ffmpegBin,
		"-hide_banner", "-loglevel", "error",
		"-i", item.SourcePath,
		"-vn", "-ac", "1", "-ar", "4000",
		"-f", "s16le", "pipe:1",
	)
	cmd.Env = s.engines.Environment()
	var stdout bytes.Buffer
	cmd.Stdout = &stdout

	if err := proc.StartAndWait(tctx, cmd); err != nil {
		return nil, err
	}

	pcm := stdout.Bytes()
	sampleCount := len(pcm) / 2
	if sampleCount == 0 {
		return &WaveformPeaks{Duration: item.Probe.Duration, Peaks: make([]float64, 0)}, nil
	}

	peaks := make([]float64, bucketCount)
	samplesPerBucket := float64(sampleCount) / float64(bucketCount)
	maxPeak := 0.001

	for b := 0; b < bucketCount; b++ {
		start := int(float64(b) * samplesPerBucket)
		end := int(float64(b+1) * samplesPerBucket)
		if end > sampleCount {
			end = sampleCount
		}
		if start >= end {
			continue
		}
		var sumSq float64
		for i := start; i < end; i++ {
			sample := int16(binary.LittleEndian.Uint16(pcm[i*2 : i*2+2]))
			amp := float64(sample) / 32768.0
			sumSq += amp * amp
		}
		rms := math.Sqrt(sumSq / float64(end-start))
		peaks[b] = rms
		if rms > maxPeak {
			maxPeak = rms
		}
	}

	// Normalize to 0..1
	for i := range peaks {
		peaks[i] = math.Round((peaks[i]/maxPeak)*1000) / 1000
	}

	result := &WaveformPeaks{
		Duration: item.Probe.Duration,
		Peaks:    peaks,
	}

	_ = os.MkdirAll(filepath.Dir(peaksFile), 0o755)
	if encoded, err := json.Marshal(result); err == nil {
		_ = os.WriteFile(peaksFile, encoded, 0o600)
	}
	return result, nil
}

func (s *Server) servePeaks(w http.ResponseWriter, r *http.Request, item *RegisteredMedia) {
	peaks, err := s.ComputeWaveformPeaks(r.Context(), item, 500)
	if err != nil {
		http.Error(w, "waveform failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(peaks)
}

// GenerateKeyframeThumbnails builds up to maxThumbs keyframe-only JPEGs fast (-skip_frame nokey).
func (s *Server) GenerateKeyframeThumbnails(ctx context.Context, item *RegisteredMedia, maxThumbs int) (*ThumbnailManifest, error) {
	if maxThumbs <= 0 || maxThumbs > 40 {
		maxThumbs = 18
	}
	thumbDir := filepath.Join(s.cacheDir, "thumbs", item.ID)
	_ = os.MkdirAll(thumbDir, 0o755)

	existing, _ := filepath.Glob(filepath.Join(thumbDir, "thumb_*.jpg"))
	if len(existing) == 0 {
		ffmpegBin := s.engines.Path(engine.ToolFFmpeg)
		if ffmpegBin == "" {
			return &ThumbnailManifest{}, nil
		}
		dur := item.Probe.Duration
		if dur <= 0 {
			dur = 10
		}
		interval := dur / float64(maxThumbs)
		if interval < 0.5 {
			interval = 0.5
		}

		tctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()

		fpsFilter := fmt.Sprintf("fps=1/%.3f,scale=160:-2", interval)
		cmd := exec.Command(ffmpegBin,
			"-y", "-hide_banner", "-loglevel", "error",
			"-skip_frame", "nokey",
			"-i", item.SourcePath,
			"-vf", fpsFilter,
			"-frames:v", strconv.Itoa(maxThumbs),
			"-q:v", "6",
			filepath.Join(thumbDir, "thumb_%03d.jpg"),
		)
		cmd.Env = s.engines.Environment()
		_ = proc.StartAndWait(tctx, cmd)
		existing, _ = filepath.Glob(filepath.Join(thumbDir, "thumb_*.jpg"))
	}

	urls := make([]string, 0, len(existing))
	for i := 1; i <= len(existing); i++ {
		urls = append(urls, fmt.Sprintf("http://%s/media/%s/thumbs/thumb_%03d.jpg?token=%s", s.addr, item.ID, i, s.token))
	}

	interval := 0.0
	if len(urls) > 0 && item.Probe.Duration > 0 {
		interval = item.Probe.Duration / float64(len(urls))
	}

	return &ThumbnailManifest{
		Count:    len(urls),
		Interval: interval,
		URLs:     urls,
	}, nil
}

func (s *Server) serveThumbManifest(w http.ResponseWriter, r *http.Request, item *RegisteredMedia) {
	manifest, err := s.GenerateKeyframeThumbnails(r.Context(), item, 18)
	if err != nil {
		http.Error(w, "thumbnails failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(manifest)
}

func (s *Server) serveThumbImage(w http.ResponseWriter, r *http.Request, item *RegisteredMedia, filename string) {
	// Strict filename validation (prevent any path traversal)
	if !strings.HasPrefix(filename, "thumb_") || !strings.HasSuffix(filename, ".jpg") || strings.Contains(filename, "/") || strings.Contains(filename, "..") {
		http.NotFound(w, r)
		return
	}
	p := filepath.Join(s.cacheDir, "thumbs", item.ID, filename)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, p)
}

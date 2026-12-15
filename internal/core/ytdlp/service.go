package ytdlp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/moinulmoin/cutclip/internal/core/engine"
	"github.com/moinulmoin/cutclip/internal/core/logging"
	"github.com/moinulmoin/cutclip/internal/core/proc"
)

type Chapter struct {
	Title     string  `json:"title"`
	StartTime float64 `json:"start_time"`
	EndTime   float64 `json:"end_time"`
}

type HeatmapPoint struct {
	StartTime float64 `json:"start_time"`
	EndTime   float64 `json:"end_time"`
	Value     float64 `json:"value"`
}

type RemoteMediaInfo struct {
	ID              string         `json:"id"`
	URL             string         `json:"url"`
	Title           string         `json:"title"`
	Uploader        string         `json:"uploader"`
	Duration        float64        `json:"duration"`
	Thumbnail       string         `json:"thumbnail"`
	Extractor       string         `json:"extractor"`
	Chapters        []Chapter      `json:"chapters"`
	Heatmap         []HeatmapPoint `json:"heatmap"`
	PreviewHLSURL   string         `json:"previewHlsUrl"`
	PreviewMode     string         `json:"previewMode,omitempty"` // "progressive" or "hls"
	CaptionLangs    []string       `json:"captionLangs"`
	CachedVideoPath string         `json:"cachedVideoPath,omitempty"`
}

// Service owns all remote yt-dlp operations through a single paced scheduler.
type Service struct {
	engines     *engine.Manager
	cooldown    *CooldownTracker
	cacheDir    string
	logger      *logging.Logger
	resolveMu          sync.Mutex // Serialize metadata resolutions to avoid burst-triggering anti-bot
	lastRequest        time.Time
	downloadPaceMu     sync.Mutex
	lastDownloadFinish time.Time
	proxyMu            sync.RWMutex
	proxyProvider      func() string
	cookiesProvider    func() string
	batchDelayProvider func() time.Duration
}

// SetProxyProvider configures an optional callback returning an active app-scoped proxy URL.
func (s *Service) SetProxyProvider(fn func() string) {
	s.proxyMu.Lock()
	s.proxyProvider = fn
	s.proxyMu.Unlock()
}

// SetCookiesProvider configures an optional callback returning a yt-dlp --cookies-from-browser spec.
func (s *Service) SetCookiesProvider(fn func() string) {
	s.proxyMu.Lock()
	s.cookiesProvider = fn
	s.proxyMu.Unlock()
}

// SetBatchDelayProvider configures an optional polite pause between consecutive remote clip downloads.
func (s *Service) SetBatchDelayProvider(fn func() time.Duration) {
	s.proxyMu.Lock()
	s.batchDelayProvider = fn
	s.proxyMu.Unlock()
}

func (s *Service) activeProxyURL() string {
	s.proxyMu.RLock()
	fn := s.proxyProvider
	s.proxyMu.RUnlock()
	if fn == nil {
		return ""
	}
	return strings.TrimSpace(fn())
}

func (s *Service) activeCookiesSpec() string {
	s.proxyMu.RLock()
	fn := s.cookiesProvider
	s.proxyMu.RUnlock()
	if fn == nil {
		return ""
	}
	return strings.TrimSpace(fn())
}

func (s *Service) activeBatchDelay() time.Duration {
	s.proxyMu.RLock()
	fn := s.batchDelayProvider
	s.proxyMu.RUnlock()
	if fn == nil {
		return 0
	}
	return fn()
}

// waitBatchPace applies a cancellable polite delay between consecutive remote downloads
// to avoid tripping YouTube burst rate limits during multi-clip batches.
func (s *Service) waitBatchPace(ctx context.Context) error {
	delay := s.activeBatchDelay()
	if delay <= 0 {
		return nil
	}
	s.downloadPaceMu.Lock()
	last := s.lastDownloadFinish
	s.downloadPaceMu.Unlock()
	if last.IsZero() {
		return nil
	}
	remaining := delay - time.Since(last)
	if remaining <= 0 {
		return nil
	}
	timer := time.NewTimer(remaining)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (s *Service) recordDownloadFinished() {
	s.downloadPaceMu.Lock()
	s.lastDownloadFinish = time.Now()
	s.downloadPaceMu.Unlock()
}

func NewService(engines *engine.Manager, cooldown *CooldownTracker, cacheDir string, logger *logging.Logger) *Service {
	_ = os.MkdirAll(filepath.Join(cacheDir, "metadata"), 0o755)
	_ = os.MkdirAll(filepath.Join(cacheDir, "videos"), 0o755)
	return &Service{
		engines:  engines,
		cooldown: cooldown,
		cacheDir: cacheDir,
		logger:   logger,
	}
}

func ValidateURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("please enter a valid http(s) video URL")
	}
	return nil
}

// Inspect resolves metadata ONCE per URL (caching info.json on disk for reuse across clips).
func (s *Service) Inspect(ctx context.Context, rawURL string) (*RemoteMediaInfo, error) {
	if err := ValidateURL(rawURL); err != nil {
		return nil, err
	}

	cacheKey := hashURL(rawURL)
	cacheFile := filepath.Join(s.cacheDir, "metadata", cacheKey+".json")
	if info, ok := s.loadCachedInfo(cacheFile, 30*time.Minute); ok {
		return info, nil
	}

	if st := s.cooldown.Status(); st.Active {
		return nil, fmt.Errorf("remote downloads are cooling down (%ds remaining): %s", st.RemainingSeconds, st.Reason)
	}

	s.resolveMu.Lock()
	defer s.resolveMu.Unlock()

	// Pacing between remote metadata requests
	s.paceLocked(1500 * time.Millisecond)

	ytDlpBin := s.engines.Path(engine.ToolYtDlp)
	if ytDlpBin == "" {
		return nil, fmt.Errorf("yt-dlp is not installed yet; please finish setup first")
	}

	args := []string{
		"--dump-single-json",
		"--no-playlist",
		"--ignore-config",
		"--no-warnings",
		"--skip-download",
	}
	if denoPath := s.engines.Path(engine.ToolDeno); denoPath != "" {
		args = append(args, "--js-runtimes", "deno:"+denoPath)
	}
	if proxyURL := s.activeProxyURL(); proxyURL != "" {
		args = append(args, "--proxy", proxyURL)
	}
	if cookiesSpec := s.activeCookiesSpec(); cookiesSpec != "" {
		args = append(args, "--cookies-from-browser", cookiesSpec)
	}
	args = append(args, rawURL)

	tctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	cmd := exec.Command(ytDlpBin, args...)
	cmd.Env = s.engines.Environment()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := proc.StartAndWait(tctx, cmd); err != nil {
		classified := ClassifyStderr(stderr.String())
		if classified.TriggersCooldown {
			s.cooldown.Trip(classified.Kind, classified.Summary, classified.RetryAfter)
		}
		if s.logger != nil {
			s.logger.Error("ytdlp", "inspect failed kind=%s err=%v stderr=%s", classified.Kind, err, truncate(stderr.String(), 400))
		}
		return nil, fmt.Errorf("%s", classified.Summary)
	}

	s.cooldown.RecordSuccess()

	info, err := parseDumpJSON(rawURL, stdout.Bytes())
	if err != nil {
		return nil, err
	}

	s.saveCachedInfo(cacheFile, info)
	return info, nil
}

// DownloadSource downloads a cached copy of the remote video (reused across all clips from this URL).
// Uses a canonical URL hash cache key (preventing cross-site ID collisions), an isolated staging directory
// per attempt (preventing stale .part files from being published), and process-tree-safe streaming cancellation.
func (s *Service) DownloadSource(ctx context.Context, rawURL, videoID, maxHeight string, onProgress func(float64)) (string, error) {
	if st := s.cooldown.Status(); st.Active {
		return "", fmt.Errorf("remote downloads paused for cooldown (%ds remaining)", st.RemainingSeconds)
	}

	ytDlpBin := s.engines.Path(engine.ToolYtDlp)
	ffmpegBin := s.engines.Path(engine.ToolFFmpeg)
	if ytDlpBin == "" || ffmpegBin == "" {
		return "", fmt.Errorf("media engines are not ready; please run setup")
	}

	if maxHeight == "" {
		maxHeight = "1080"
	}

	videosDir := filepath.Join(s.cacheDir, "videos")
	_ = os.MkdirAll(videosDir, 0o755)

	// Key strictly by canonical URL hash + height so unrelated extractors with identical IDs never collide
	cacheKey := fmt.Sprintf("%s_%sp", hashURL(rawURL)[:16], maxHeight)
	targetMP4 := filepath.Join(videosDir, cacheKey+".mp4")
	if st, err := os.Stat(targetMP4); err == nil && st.Size() > 1024 {
		if onProgress != nil {
			onProgress(100)
		}
		return targetMP4, nil
	}

	if err := s.waitBatchPace(ctx); err != nil {
		return "", err
	}
	defer s.recordDownloadFinished()

	// Isolated staging directory per attempt ensures failed/canceled partials can never pollute retries
	stageDir, err := os.MkdirTemp(videosDir, ".dl-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stageDir)

	formatExpr := fmt.Sprintf(
		"bestvideo[height<=%s][ext=mp4]+bestaudio[ext=m4a]/bestvideo[height<=%s]+bestaudio/best[height<=%s]/best",
		maxHeight, maxHeight, maxHeight,
	)

	outputTemplate := filepath.Join(stageDir, "source.%(ext)s")
	args := []string{
		"--format", formatExpr,
		"--merge-output-format", "mp4",
		"--ffmpeg-location", filepath.Dir(ffmpegBin),
		"--output", outputTemplate,
		"--print", "after_move:CUTCLIP_FINAL_FILE:%(filepath)s",
		"--no-playlist",
		"--ignore-config",
		"--newline",
		"--progress",
		"--concurrent-fragments", "3",
		"--sleep-requests", "1",
		"--retries", "3",
		"--fragment-retries", "3",
	}
	if denoPath := s.engines.Path(engine.ToolDeno); denoPath != "" {
		args = append(args, "--js-runtimes", "deno:"+denoPath)
	}
	if proxyURL := s.activeProxyURL(); proxyURL != "" {
		args = append(args, "--proxy", proxyURL)
	}
	if cookiesSpec := s.activeCookiesSpec(); cookiesSpec != "" {
		args = append(args, "--cookies-from-browser", cookiesSpec)
	}
	args = append(args, rawURL)

	cmd := exec.Command(ytDlpBin, args...)
	cmd.Env = s.engines.Environment()

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	var reportedPath string
	runErr := proc.RunStreaming(ctx, cmd, func(line string) {
		if strings.HasPrefix(line, "CUTCLIP_FINAL_FILE:") {
			reportedPath = strings.TrimSpace(strings.TrimPrefix(line, "CUTCLIP_FINAL_FILE:"))
			return
		}
		if pct, ok := parsePercent(line); ok && onProgress != nil {
			onProgress(pct)
		}
	})

	if runErr != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		classified := ClassifyStderr(stderr.String())
		if classified.TriggersCooldown {
			s.cooldown.Trip(classified.Kind, classified.Summary, classified.RetryAfter)
		}
		if s.logger != nil {
			s.logger.Error("ytdlp", "download failed kind=%s err=%v", classified.Kind, runErr)
		}
		return "", fmt.Errorf("%s", classified.Summary)
	}

	s.cooldown.RecordSuccess()

	// Resolve exact final output inside our isolated staging directory
	finalStaged := reportedPath
	if finalStaged == "" {
		entries, _ := os.ReadDir(stageDir)
		for _, e := range entries {
			if e.IsDir() || strings.HasSuffix(e.Name(), ".part") || strings.HasSuffix(e.Name(), ".ytdl") {
				continue
			}
			finalStaged = filepath.Join(stageDir, e.Name())
			break
		}
	}
	if finalStaged == "" {
		return "", fmt.Errorf("download finished but final media file was not produced")
	}

	if err := os.Rename(finalStaged, targetMP4); err != nil {
		return "", fmt.Errorf("failed to move downloaded media into cache: %w", err)
	}
	return targetMP4, nil
}

// HasCachedSource reports whether a full cached download already exists for rawURL at maxHeight.
func (s *Service) HasCachedSource(rawURL, maxHeight string) (string, bool) {
	if maxHeight == "" {
		maxHeight = "1080"
	}
	cacheKey := fmt.Sprintf("%s_%sp", hashURL(rawURL)[:16], maxHeight)
	targetMP4 := filepath.Join(s.cacheDir, "videos", cacheKey+".mp4")
	if st, err := os.Stat(targetMP4); err == nil && st.Size() > 1024 {
		return targetMP4, true
	}
	return "", false
}

// DownloadSection downloads ONLY the padded [startSec-2s, endSec+2s] segment using yt-dlp --download-sections,
// cutting bandwidth & download time by 10x–100x on long podcasts while reducing IP rate-limit pressure.
// Caller is responsible for removing the returned temporary file after exporting.
func (s *Service) DownloadSection(
	ctx context.Context,
	rawURL, maxHeight string,
	startSec, endSec float64,
	onProgress func(float64),
) (string, float64, error) {
	if st := s.cooldown.Status(); st.Active {
		return "", 0, fmt.Errorf("remote downloads paused for cooldown (%ds remaining)", st.RemainingSeconds)
	}
	ytDlpBin := s.engines.Path(engine.ToolYtDlp)
	ffmpegBin := s.engines.Path(engine.ToolFFmpeg)
	if ytDlpBin == "" || ffmpegBin == "" {
		return "", 0, fmt.Errorf("media engines are not ready; please run setup")
	}
	if maxHeight == "" {
		maxHeight = "1080"
	}

	if err := s.waitBatchPace(ctx); err != nil {
		return "", 0, err
	}
	defer s.recordDownloadFinished()

	padStart := math.Max(0, startSec-2.0)
	padEnd := endSec + 2.0

	sectionsDir := filepath.Join(s.cacheDir, "sections")
	_ = os.MkdirAll(sectionsDir, 0o755)
	stageDir, err := os.MkdirTemp(sectionsDir, ".sec-*")
	if err != nil {
		return "", 0, err
	}
	defer os.RemoveAll(stageDir)

	formatExpr := fmt.Sprintf(
		"bestvideo[height<=%s][ext=mp4]+bestaudio[ext=m4a]/bestvideo[height<=%s]+bestaudio/best[height<=%s]/best",
		maxHeight, maxHeight, maxHeight,
	)
	outputTemplate := filepath.Join(stageDir, "section.%(ext)s")
	args := []string{
		"--format", formatExpr,
		"--merge-output-format", "mp4",
		"--ffmpeg-location", filepath.Dir(ffmpegBin),
		"--download-sections", fmt.Sprintf("*%.2f-%.2f", padStart, padEnd),
		"--force-keyframes-at-cuts",
		"--output", outputTemplate,
		"--print", "after_move:CUTCLIP_FINAL_FILE:%(filepath)s",
		"--no-playlist",
		"--ignore-config",
		"--newline",
		"--progress",
		"--retries", "2",
		"--fragment-retries", "2",
	}
	if denoPath := s.engines.Path(engine.ToolDeno); denoPath != "" {
		args = append(args, "--js-runtimes", "deno:"+denoPath)
	}
	if proxyURL := s.activeProxyURL(); proxyURL != "" {
		args = append(args, "--proxy", proxyURL)
	}
	if cookiesSpec := s.activeCookiesSpec(); cookiesSpec != "" {
		args = append(args, "--cookies-from-browser", cookiesSpec)
	}
	args = append(args, rawURL)

	cmd := exec.Command(ytDlpBin, args...)
	cmd.Env = s.engines.Environment()

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	var reportedPath string
	runErr := proc.RunStreaming(ctx, cmd, func(line string) {
		if strings.HasPrefix(line, "CUTCLIP_FINAL_FILE:") {
			reportedPath = strings.TrimSpace(strings.TrimPrefix(line, "CUTCLIP_FINAL_FILE:"))
			return
		}
		if pct, ok := parsePercent(line); ok && onProgress != nil {
			onProgress(pct)
		}
	})
	if runErr != nil {
		if ctx.Err() != nil {
			return "", 0, ctx.Err()
		}
		classified := ClassifyStderr(stderr.String())
		if classified.TriggersCooldown {
			s.cooldown.Trip(classified.Kind, classified.Summary, classified.RetryAfter)
		}
		return "", 0, fmt.Errorf("%s", classified.Summary)
	}

	s.cooldown.RecordSuccess()

	finalStaged := reportedPath
	if finalStaged == "" {
		entries, _ := os.ReadDir(stageDir)
		for _, e := range entries {
			if e.IsDir() || strings.HasSuffix(e.Name(), ".part") || strings.HasSuffix(e.Name(), ".ytdl") {
				continue
			}
			finalStaged = filepath.Join(stageDir, e.Name())
			break
		}
	}
	if finalStaged == "" {
		return "", 0, fmt.Errorf("section download did not produce a media file")
	}

	outFile, err := os.CreateTemp(sectionsDir, "clip-section-*.mp4")
	if err != nil {
		return "", 0, err
	}
	outPath := outFile.Name()
	_ = outFile.Close()
	if err := os.Rename(finalStaged, outPath); err != nil {
		_ = os.Remove(outPath)
		return "", 0, err
	}
	return outPath, padStart, nil
}

func (s *Service) paceLocked(minGap time.Duration) {
	if !s.lastRequest.IsZero() {
		jitter := time.Duration(rand.Intn(600)) * time.Millisecond
		wait := minGap + jitter - time.Since(s.lastRequest)
		if wait > 0 {
			time.Sleep(wait)
		}
	}
	s.lastRequest = time.Now()
}

type rawDump struct {
	ID                string                 `json:"id"`
	Title             string                 `json:"title"`
	Uploader          string                 `json:"uploader"`
	Duration          float64                `json:"duration"`
	Thumbnail         string                 `json:"thumbnail"`
	Extractor         string                 `json:"extractor"`
	Chapters          []Chapter              `json:"chapters"`
	Heatmap           []HeatmapPoint         `json:"heatmap"`
	AutomaticCaptions map[string]any         `json:"automatic_captions"`
	Subtitles         map[string]any         `json:"subtitles"`
	Formats           []rawFormat            `json:"formats"`
}

type rawFormat struct {
	URL      string  `json:"url"`
	Protocol string  `json:"protocol"`
	Height   int     `json:"height"`
	VCodec   string  `json:"vcodec"`
	ACodec   string  `json:"acodec"`
	Ext      string  `json:"ext"`
}

func parseDumpJSON(rawURL string, data []byte) (*RemoteMediaInfo, error) {
	var d rawDump
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, fmt.Errorf("failed to parse remote metadata: %w", err)
	}

	langs := make([]string, 0)
	seen := map[string]bool{}
	for k := range d.Subtitles {
		if !seen[k] {
			seen[k] = true
			langs = append(langs, k)
		}
	}
	for k := range d.AutomaticCaptions {
		if !seen[k] {
			seen[k] = true
			langs = append(langs, k)
		}
	}

	// Pick the most reliable preview stream for WKWebView & WebView2:
	// 1. Progressive muxed H.264+AAC MP4 (<=720p, e.g. YouTube format 18/22) — plays natively with audio & instant seeking
	// 2. Any progressive muxed MP4 (<=720p)
	// 3. H.264 HLS (.m3u8) stream (144p-720p)
	// 4. Any HLS (.m3u8) stream (144p-480p)
	previewURL, previewMode := selectPreviewStream(d.Formats)

	return &RemoteMediaInfo{
		ID:            d.ID,
		URL:           rawURL,
		Title:         d.Title,
		Uploader:      d.Uploader,
		Duration:      d.Duration,
		Thumbnail:     d.Thumbnail,
		Extractor:     d.Extractor,
		Chapters:      d.Chapters,
		Heatmap:       d.Heatmap,
		PreviewHLSURL: previewURL,
		PreviewMode:   previewMode,
		CaptionLangs:  langs,
	}, nil
}

func selectPreviewStream(formats []rawFormat) (string, string) {
	pickProgressive := func(requireAVC bool) string {
		bestURL := ""
		bestH := 0
		for _, f := range formats {
			if f.URL == "" || f.VCodec == "" || f.VCodec == "none" || f.ACodec == "" || f.ACodec == "none" {
				continue
			}
			proto := strings.ToLower(f.Protocol)
			if proto != "https" && proto != "http" {
				continue
			}
			if !strings.EqualFold(f.Ext, "mp4") {
				continue
			}
			if requireAVC && !strings.HasPrefix(strings.ToLower(f.VCodec), "avc1") && !strings.HasPrefix(strings.ToLower(f.VCodec), "h264") {
				continue
			}
			h := f.Height
			if h == 0 {
				h = 360
			}
			if h <= 720 && h >= bestH {
				bestH = h
				bestURL = f.URL
			}
		}
		return bestURL
	}

	if u := pickProgressive(true); u != "" {
		return u, "progressive"
	}
	if u := pickProgressive(false); u != "" {
		return u, "progressive"
	}

	pickHLS := func(requireAVC bool, maxH int) string {
		bestURL := ""
		bestH := 0
		for _, f := range formats {
			if f.URL == "" || f.VCodec == "" || f.VCodec == "none" {
				continue
			}
			if !strings.Contains(strings.ToLower(f.Protocol), "m3u8") {
				continue
			}
			if requireAVC && !strings.HasPrefix(strings.ToLower(f.VCodec), "avc1") && !strings.HasPrefix(strings.ToLower(f.VCodec), "h264") {
				continue
			}
			if f.Height >= 144 && f.Height <= maxH && f.Height >= bestH {
				bestH = f.Height
				bestURL = f.URL
			}
		}
		return bestURL
	}

	if u := pickHLS(true, 720); u != "" {
		return u, "hls"
	}
	if u := pickHLS(false, 480); u != "" {
		return u, "hls"
	}
	return "", ""
}

func (s *Service) loadCachedInfo(path string, maxAge time.Duration) (*RemoteMediaInfo, bool) {
	st, err := os.Stat(path)
	if err != nil || time.Since(st.ModTime()) > maxAge {
		return nil, false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var info RemoteMediaInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		return nil, false
	}
	// Invalidate older cache entries created before PreviewMode selection was added
	if info.PreviewHLSURL != "" && info.PreviewMode == "" {
		return nil, false
	}
	return &info, true
}

func (s *Service) saveCachedInfo(path string, info *RemoteMediaInfo) {
	raw, err := json.Marshal(info)
	if err != nil {
		return
	}
	_ = os.WriteFile(path, raw, 0o600)
}

func hashURL(u string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(u)))
	return hex.EncodeToString(sum[:16])
}

func sanitizeID(id string) string {
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func parsePercent(line string) (float64, bool) {
	idx := strings.Index(line, "%")
	if idx <= 0 {
		return 0, false
	}
	start := idx - 1
	for start >= 0 && ((line[start] >= '0' && line[start] <= '9') || line[start] == '.') {
		start--
	}
	valStr := line[start+1 : idx]
	if valStr == "" {
		return 0, false
	}
	var pct float64
	if _, err := fmt.Sscanf(valStr, "%f", &pct); err != nil {
		return 0, false
	}
	if pct < 0 || pct > 100 {
		return 0, false
	}
	return pct, true
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

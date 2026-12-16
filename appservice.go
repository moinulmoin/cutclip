package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/moinulmoin/cutclip/internal/core/captions"
	"github.com/moinulmoin/cutclip/internal/core/engine"
	"github.com/moinulmoin/cutclip/internal/core/feedback"
	"github.com/moinulmoin/cutclip/internal/core/highlights"
	"github.com/moinulmoin/cutclip/internal/core/ipc"
	"github.com/moinulmoin/cutclip/internal/core/license"
	"github.com/moinulmoin/cutclip/internal/core/logging"
	"github.com/moinulmoin/cutclip/internal/core/media"
	"github.com/moinulmoin/cutclip/internal/core/paths"
	"github.com/moinulmoin/cutclip/internal/core/proxycfg"
	"github.com/moinulmoin/cutclip/internal/core/queue"
	"github.com/moinulmoin/cutclip/internal/core/updater"
	"github.com/moinulmoin/cutclip/internal/core/ytdlp"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// AppVersion can be overridden at build time via -ldflags "-X main.AppVersion=2.0.1".
var AppVersion = "2.0.1"

// PolarOrganizationID is the live production Polar organization ID for CutClip.
const PolarOrganizationID = "62f7c153-5a03-4f00-97b4-5183df86a0d9"

// PolarV2ProBenefitID and PolarV2TeamBenefitID enforce CutClip v2 Pro (CCV2P-) and Team (CCV2T-)
// entitlements once created in Polar. Can also be injected via -ldflags or env vars.
var (
	PolarV2ProBenefitID  = "c1f02487-fc69-4b2c-9c7e-92aeffc30789" // CutClip v2 Pro License (CCV2P-, 2 activations)
	PolarV2TeamBenefitID = "6c412b05-07be-48a2-9cfe-e55691d03077" // CutClip v2 Team License (CCV2T-, 5 activations)
)

type BootstrapState struct {
	AppVersion string              `json:"appVersion"`
	OS         string              `json:"os"`
	Arch       string              `json:"arch"`
	OutputDir  string              `json:"outputDir"`
	Engine     engine.Status       `json:"engine"`
	License    license.Status      `json:"license"`
	Cooldown   ytdlp.CooldownState `json:"cooldown"`
	Jobs       []queue.ExportJob   `json:"jobs"`
	Update     *updater.Info       `json:"update,omitempty"`
	Proxy      proxycfg.Config     `json:"proxy"`
}

type LoadedSource struct {
	SourceType        string               `json:"sourceType"` // "local" or "remote"
	MediaID           string               `json:"mediaId,omitempty"`
	SourcePath        string               `json:"sourcePath"` // local path or remote URL
	VideoID           string               `json:"videoId,omitempty"`
	Title             string               `json:"title"`
	Uploader          string               `json:"uploader,omitempty"`
	Duration          float64              `json:"duration"`
	Thumbnail         string               `json:"thumbnail,omitempty"`
	StreamURL         string               `json:"streamUrl,omitempty"`
	PeaksURL          string               `json:"peaksUrl,omitempty"`
	ThumbsManifestURL string               `json:"thumbsManifestUrl,omitempty"`
	PlaybackMode      string               `json:"playbackMode,omitempty"`
	Width             int                  `json:"width,omitempty"`
	Height            int                  `json:"height,omitempty"`
	FPS               float64              `json:"fps,omitempty"`
	VideoCodec        string               `json:"videoCodec,omitempty"`
	AudioCodec        string               `json:"audioCodec,omitempty"`
	Chapters          []ytdlp.Chapter      `json:"chapters"`
	Heatmap           []ytdlp.HeatmapPoint `json:"heatmap"`
	CaptionLangs      []string             `json:"captionLangs"`
}

type EnqueueRequest struct {
	SourceType string           `json:"sourceType"`
	SourcePath string           `json:"sourcePath"`
	VideoID    string           `json:"videoId"`
	Title      string           `json:"title"`
	OutputDir  string           `json:"outputDir"`
	Clips      []queue.ClipSpec `json:"clips"`
}

type HighlightRequest struct {
	SourceType string               `json:"sourceType"`
	MediaID    string               `json:"mediaId"`
	Duration   float64              `json:"duration"`
	Heatmap    []ytdlp.HeatmapPoint `json:"heatmap"`
	Chapters   []ytdlp.Chapter      `json:"chapters"`
	MaxResults int                  `json:"maxResults"`
}

type MCPSetupInfo struct {
	BinaryPath        string `json:"binaryPath"`
	IPCActive         bool   `json:"ipcActive"`
	ClaudeCodeCmd     string `json:"claudeCodeCmd"`
	JSONConfigSnippet string `json:"jsonConfigSnippet"`
}

type MCPTimelinePush struct {
	Source LoadedSource     `json:"source"`
	Clips  []queue.ClipSpec `json:"clips"`
}

// CutClipService exposes the pure-Go CutClip v2 core to the Wails v3 React frontend.
type CutClipService struct {
	app             *application.App
	dirs            paths.AppDirs
	logger          *logging.Logger
	engines         *engine.Manager
	mediaSrv        *media.Server
	ipcSrv          *ipc.Server
	cooldown        *ytdlp.CooldownTracker
	ytdlpSvc        *ytdlp.Service
	queueMgr        *queue.Manager
	licenseMgr      *license.Manager
	cancelHeartbeat context.CancelFunc
	feedbackCl      *feedback.Client
	proxyMgr        *proxycfg.Manager

	installMu  sync.Mutex
	installing bool
	updateMu   sync.Mutex
	updateInfo *updater.Info
}

func NewCutClipService() (*CutClipService, error) {
	dirs, err := paths.Resolve()
	if err != nil {
		return nil, err
	}

	logger, err := logging.New(dirs.LogsDir)
	if err != nil {
		return nil, err
	}
	logger.Info("app", "CutClip v%s starting on %s/%s", AppVersion, runtime.GOOS, runtime.GOARCH)

	eng := engine.NewManager(dirs.BinDir, logger)
	mediaSrv, err := media.NewServer(eng, dirs.CacheDir, logger)
	if err != nil {
		_ = logger.Close()
		return nil, err
	}

	svc := &CutClipService{
		dirs:     dirs,
		logger:   logger,
		engines:  eng,
		mediaSrv: mediaSrv,
	}

	svc.cooldown = ytdlp.NewCooldownTracker(dirs.DataDir, func(st ytdlp.CooldownState) {
		if svc.app != nil {
			svc.app.Event.Emit("cooldown:updated", st)
		}
	})

	svc.proxyMgr = proxycfg.NewManager(dirs.DataDir)
	mediaSrv.SetProxyProvider(svc.proxyMgr.ActiveURL)
	svc.ytdlpSvc = ytdlp.NewService(eng, svc.cooldown, dirs.CacheDir, logger)
	svc.ytdlpSvc.SetProxyProvider(svc.proxyMgr.ActiveURL)
	svc.ytdlpSvc.SetCookiesProvider(svc.proxyMgr.ActiveCookiesSpec)
	svc.ytdlpSvc.SetBatchDelayProvider(svc.proxyMgr.BatchDelay)
	exporter := queue.NewExporter(eng, logger)
	svc.queueMgr = queue.NewManager(dirs.DataDir, exporter, svc.ytdlpSvc, svc.cooldown, logger, func(jobs []queue.ExportJob) {
		if svc.app != nil {
			svc.app.Event.Emit("queue:updated", jobs)
		}
	})

	orgID := resolvePolarOrgID()
	svc.licenseMgr = license.NewManager(dirs.DataDir, orgID, os.Getenv("CUTCLIP_POLAR_BASE_URL"), logger)
	svc.licenseMgr.SetAllowedV2Benefits(resolvePolarV2ProBenefitID(), resolvePolarV2TeamBenefitID())
	svc.feedbackCl = feedback.NewClient("", AppVersion, logger)

	if ipcSrv, ipcErr := ipc.Listen(dirs.DataDir, svc.handleIPC); ipcErr == nil {
		svc.ipcSrv = ipcSrv
		logger.Info("ipc", "private per-user IPC server started for cutclip --mcp")
	} else {
		logger.Warn("ipc", "failed to start IPC server: %v", ipcErr)
	}

	return svc, nil
}

func resolvePolarOrgID() string {
	if orgID := os.Getenv("CUTCLIP_POLAR_ORG_ID"); orgID != "" {
		return orgID
	}
	return PolarOrganizationID
}

func resolvePolarV2ProBenefitID() string {
	if id := os.Getenv("CUTCLIP_POLAR_V2_PRO_BENEFIT_ID"); id != "" {
		return id
	}
	return PolarV2ProBenefitID
}

func resolvePolarV2TeamBenefitID() string {
	if id := os.Getenv("CUTCLIP_POLAR_V2_TEAM_BENEFIT_ID"); id != "" {
		return id
	}
	return PolarV2TeamBenefitID
}

func (s *CutClipService) bindApp(app *application.App) {
	s.app = app
	ctx, cancel := context.WithCancel(context.Background())
	s.cancelHeartbeat = cancel
	go func() {
		revalidate := func() {
			st := s.licenseMgr.RevalidateIfNeeded(ctx)
			if ctx.Err() == nil && app != nil {
				app.Event.Emit("license:updated", st)
			}
		}
		revalidate()
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				revalidate()
			}
		}
	}()
	go func() {
		if info, err := updater.CheckLatest(context.Background(), AppVersion, ""); err == nil && info.Available {
			s.updateMu.Lock()
			copied := info
			s.updateInfo = &copied
			s.updateMu.Unlock()
			if s.app != nil {
				s.app.Event.Emit("update:available", info)
			}
		}
	}()
}

func (s *CutClipService) shutdown() {
	if s.cancelHeartbeat != nil {
		s.cancelHeartbeat()
	}
	if s.ipcSrv != nil {
		_ = s.ipcSrv.Close()
	}
	if s.queueMgr != nil {
		s.queueMgr.Stop()
	}
	if s.mediaSrv != nil {
		_ = s.mediaSrv.Close(context.Background())
	}
	if s.logger != nil {
		_ = s.logger.Close()
	}
}

// handleIPC bridges commands from `cutclip --mcp` into the running CutClip GUI.
func (s *CutClipService) handleIPC(ctx context.Context, req ipc.Request) ipc.Response {
	switch req.Method {
	case "ping":
		return ipc.Response{OK: true, Message: "pong"}
	case "queue_status":
		return ipc.Response{OK: true, Jobs: s.queueMgr.List()}
	case "set_timeline_clips":
		if !s.licenseMgr.IsPro() {
			return ipc.Response{OK: false, Message: "PRO_REQUIRED: CutClip MCP automation requires CutClip Pro."}
		}
		if req.Payload == nil {
			return ipc.Response{OK: false, Message: "missing payload"}
		}
		var loaded *LoadedSource
		var err error
		if req.Payload.SourceType == "remote" {
			loaded, err = s.loadRemoteURLCtx(ctx, req.Payload.Source)
		} else {
			loaded, err = s.loadLocalFileCtx(ctx, req.Payload.Source)
		}
		if err != nil {
			return ipc.Response{OK: false, Message: err.Error()}
		}
		if ctx.Err() != nil {
			return ipc.Response{OK: false, Message: "request canceled before timeline update"}
		}
		if s.app != nil {
			s.app.Event.Emit("mcp:timeline_clips", MCPTimelinePush{
				Source: *loaded,
				Clips:  req.Payload.Clips,
			})
		}
		return ipc.Response{OK: true, Message: fmt.Sprintf("Loaded %d clips onto CutClip timeline", len(req.Payload.Clips))}
	case "enqueue_clips":
		if !s.licenseMgr.IsPro() {
			return ipc.Response{OK: false, Message: "PRO_REQUIRED: CutClip MCP export requires CutClip Pro."}
		}
		if req.Payload == nil {
			return ipc.Response{OK: false, Message: "missing payload"}
		}
		title := filepath.Base(req.Payload.Source)
		videoID := ""
		if req.Payload.SourceType == "remote" {
			info, err := s.ytdlpSvc.Inspect(ctx, req.Payload.Source)
			if ctx.Err() != nil {
				return ipc.Response{OK: false, Message: "request canceled before enqueue"}
			}
			if err == nil {
				title = info.Title
				videoID = info.ID
			}
		}
		if ctx.Err() != nil {
			return ipc.Response{OK: false, Message: "request canceled before enqueue"}
		}
		jobs, err := s.EnqueueClips(EnqueueRequest{
			SourceType: req.Payload.SourceType,
			SourcePath: req.Payload.Source,
			VideoID:    videoID,
			Title:      title,
			OutputDir:  req.OutputDir,
			Clips:      req.Payload.Clips,
		})
		if err != nil {
			return ipc.Response{OK: false, Message: err.Error()}
		}
		return ipc.Response{OK: true, Jobs: jobs}
	default:
		return ipc.Response{OK: false, Message: "unknown IPC method"}
	}
}

func (s *CutClipService) GetBootstrapState() BootstrapState {
	s.updateMu.Lock()
	var upd *updater.Info
	if s.updateInfo != nil {
		c := *s.updateInfo
		upd = &c
	}
	s.updateMu.Unlock()

	return BootstrapState{
		AppVersion: AppVersion,
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		OutputDir:  s.dirs.ExportsDir,
		Engine:     s.engines.Refresh(),
		License:    s.licenseMgr.Status(),
		Cooldown:   s.cooldown.Status(),
		Jobs:       s.queueMgr.List(),
		Update:     upd,
		Proxy:      s.proxyMgr.Get(),
	}
}

func (s *CutClipService) InstallEngines() (engine.Status, error) {
	s.installMu.Lock()
	if s.installing {
		s.installMu.Unlock()
		return s.engines.Refresh(), fmt.Errorf("engine installation already in progress")
	}
	s.installing = true
	s.installMu.Unlock()

	defer func() {
		s.installMu.Lock()
		s.installing = false
		s.installMu.Unlock()
	}()

	err := s.engines.InstallAll(context.Background(), func(p engine.Progress) {
		if s.app != nil {
			s.app.Event.Emit("engine:progress", p)
		}
	})
	return s.engines.Refresh(), err
}

func (s *CutClipService) PickLocalFile() (*LoadedSource, error) {
	if s.app == nil {
		return nil, fmt.Errorf("application not initialized")
	}
	path, err := s.app.Dialog.OpenFile().
		SetTitle("Open Video File").
		AddFilter("Video Files", "*.mp4;*.mov;*.mkv;*.webm;*.m4v").
		PromptForSingleSelection()
	if err != nil || path == "" {
		return nil, nil
	}
	return s.LoadLocalFile(path)
}

func (s *CutClipService) LoadLocalFile(filePath string) (*LoadedSource, error) {
	return s.loadLocalFileCtx(context.Background(), filePath)
}

func (s *CutClipService) loadLocalFileCtx(ctx context.Context, filePath string) (*LoadedSource, error) {
	reg, err := s.mediaSrv.Register(ctx, filePath)
	if err != nil {
		return nil, err
	}

	title := filepath.Base(reg.SourcePath)
	ext := filepath.Ext(title)
	title = title[:len(title)-len(ext)]

	return &LoadedSource{
		SourceType:        "local",
		MediaID:           reg.ID,
		SourcePath:        reg.SourcePath,
		Title:             title,
		Duration:          reg.Probe.Duration,
		StreamURL:         s.mediaSrv.StreamURL(reg.ID),
		PeaksURL:          s.mediaSrv.PeaksURL(reg.ID),
		ThumbsManifestURL: s.mediaSrv.ThumbsManifestURL(reg.ID),
		PlaybackMode:      string(reg.Probe.PlaybackMode),
		Width:             reg.Probe.Width,
		Height:            reg.Probe.Height,
		FPS:               reg.Probe.FPS,
		VideoCodec:        reg.Probe.VideoCodec,
		AudioCodec:        reg.Probe.AudioCodec,
		Chapters:          []ytdlp.Chapter{},
		Heatmap:           []ytdlp.HeatmapPoint{},
		CaptionLangs:      []string{},
	}, nil
}

func (s *CutClipService) LoadRemoteURL(rawURL string) (*LoadedSource, error) {
	return s.loadRemoteURLCtx(context.Background(), rawURL)
}

func (s *CutClipService) loadRemoteURLCtx(ctx context.Context, rawURL string) (*LoadedSource, error) {
	info, err := s.ytdlpSvc.Inspect(ctx, rawURL)
	if err != nil {
		return nil, err
	}

	playbackMode := info.PreviewMode
	if playbackMode == "" && info.PreviewHLSURL != "" {
		if strings.Contains(info.PreviewHLSURL, ".m3u8") || strings.Contains(info.PreviewHLSURL, "hls_playlist") {
			playbackMode = "hls"
		} else {
			playbackMode = "progressive"
		}
	}

	streamURL := info.PreviewHLSURL
	mediaID := ""
	if playbackMode == "progressive" && streamURL != "" && s.mediaSrv != nil {
		mediaID, streamURL = s.mediaSrv.RegisterRemoteProxy(streamURL)
	}

	return &LoadedSource{
		SourceType:   "remote",
		MediaID:      mediaID,
		SourcePath:   info.URL,
		VideoID:      info.ID,
		Title:        info.Title,
		Uploader:     info.Uploader,
		Duration:     info.Duration,
		Thumbnail:    info.Thumbnail,
		StreamURL:    streamURL,
		PlaybackMode: playbackMode,
		Chapters:     info.Chapters,
		Heatmap:      info.Heatmap,
		CaptionLangs: info.CaptionLangs,
	}, nil
}

func (s *CutClipService) DetectHighlights(req HighlightRequest) ([]highlights.Candidate, error) {
	if !s.licenseMgr.IsPro() {
		return nil, fmt.Errorf("PRO_REQUIRED: Auto-Highlight discovery requires CutClip Pro.")
	}
	var audioPeaks []float64
	if req.SourceType == "local" && req.MediaID != "" {
		if item, ok := s.mediaSrv.Lookup(req.MediaID); ok {
			if p, err := s.mediaSrv.ComputeWaveformPeaks(context.Background(), item, 500); err == nil && p != nil {
				audioPeaks = p.Peaks
			}
		}
	} else if req.SourceType == "remote" && len(req.Heatmap) == 0 && len(req.Chapters) == 0 && req.MediaID != "" {
		// When a YouTube video has no Most Replayed heatmap or chapters, scan audio energy from its lightweight preview stream.
		if remoteStream, ok := s.mediaSrv.LookupRemote(req.MediaID); ok && remoteStream != "" {
			tmpReg := &media.RegisteredMedia{
				ID:           "remote-" + req.MediaID,
				SourcePath:   remoteStream,
				PlaybackPath: remoteStream,
				Probe:        &media.ProbeInfo{Duration: req.Duration},
			}
			if p, err := s.mediaSrv.ComputeWaveformPeaks(context.Background(), tmpReg, 300); err == nil && p != nil {
				audioPeaks = p.Peaks
			}
		}
	}
	return highlights.Detect(req.Duration, req.Heatmap, req.Chapters, audioPeaks, req.MaxResults), nil
}

func (s *CutClipService) FetchRemoteCaptions(rawURL, lang string) (*captions.Transcript, error) {
	if !s.licenseMgr.IsPro() {
		return nil, fmt.Errorf("PRO_REQUIRED: Auto-Captions & SRT export require CutClip Pro.")
	}
	return captions.FetchRemoteTranscriptWithNetwork(
		context.Background(),
		s.engines,
		s.cooldown,
		s.dirs.CacheDir,
		rawURL,
		lang,
		s.proxyMgr.ActiveURL(),
		s.proxyMgr.ActiveCookiesSpec(),
	)
}

func (s *CutClipService) PickSubtitleFile() ([]captions.Cue, error) {
	if !s.licenseMgr.IsPro() {
		return nil, fmt.Errorf("PRO_REQUIRED: Caption burn-in requires CutClip Pro.")
	}
	if s.app == nil {
		return nil, nil
	}
	path, err := s.app.Dialog.OpenFile().
		SetTitle("Import Subtitle File (.srt or .vtt)").
		AddFilter("Subtitles", "*.srt;*.vtt").
		PromptForSingleSelection()
	if err != nil || path == "" {
		return nil, nil
	}
	return s.LoadSubtitleFile(path)
}

func (s *CutClipService) LoadSubtitleFile(filePath string) ([]captions.Cue, error) {
	if !s.licenseMgr.IsPro() {
		return nil, fmt.Errorf("PRO_REQUIRED: Caption burn-in requires CutClip Pro.")
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	cues := captions.ParseSubtitles(string(raw))
	if len(cues) == 0 {
		return nil, fmt.Errorf("no valid subtitle cues found in %s", filepath.Base(filePath))
	}
	return cues, nil
}

func (s *CutClipService) GetMCPSetupInfo() MCPSetupInfo {
	exePath, _ := os.Executable()
	if exePath == "" {
		exePath = "cutclip"
	}
	cfgObj := map[string]any{
		"mcpServers": map[string]any{
			"cutclip": map[string]any{
				"command": exePath,
				"args":    []string{"--mcp"},
			},
		},
	}
	snippet, _ := json.MarshalIndent(cfgObj, "", "  ")
	return MCPSetupInfo{
		BinaryPath:        exePath,
		IPCActive:         s.ipcSrv != nil,
		ClaudeCodeCmd:     fmt.Sprintf(`claude mcp add cutclip -- "%s" --mcp`, exePath),
		JSONConfigSnippet: string(snippet),
	}
}

func (s *CutClipService) PickOutputDir() (string, error) {
	if s.app == nil {
		return s.dirs.ExportsDir, nil
	}
	dir, err := s.app.Dialog.OpenFile().
		SetTitle("Choose Export Folder").
		CanChooseDirectories(true).
		CanChooseFiles(false).
		PromptForSingleSelection()
	if err != nil || dir == "" {
		return "", nil
	}
	return dir, nil
}

func (s *CutClipService) EnqueueClips(req EnqueueRequest) ([]queue.ExportJob, error) {
	if len(req.Clips) == 0 {
		return nil, fmt.Errorf("add at least one clip range before exporting")
	}

	// Feature-gated Pro check: unlimited single-clip MP4 / MP3 exports in Original ratio are free;
	// batch multi-clip exports (2+), 9:16/1:1 reframing, Discord/GIF/ProRes presets, and captions require Pro.
	isPro := s.licenseMgr.IsPro()
	if !isPro {
		if len(req.Clips) > 1 {
			return nil, fmt.Errorf("PRO_REQUIRED: Batch multi-clip export requires CutClip Pro. Single-clip exports are unlimited and free!")
		}
		for _, c := range req.Clips {
			if c.AspectRatio != "" && c.AspectRatio != queue.AspectOriginal {
				return nil, fmt.Errorf("PRO_REQUIRED: 9:16 / 1:1 social reframing requires CutClip Pro.")
			}
			if c.Preset == queue.PresetDiscord10M || c.Preset == queue.PresetGIF || c.Preset == queue.PresetProRes {
				return nil, fmt.Errorf("PRO_REQUIRED: %s export preset requires CutClip Pro.", c.Preset)
			}
			if c.BurnCaptions || c.ExportSRT {
				return nil, fmt.Errorf("PRO_REQUIRED: Styled caption burn-in and SRT export require CutClip Pro.")
			}
		}
	}

	outDir := req.OutputDir
	if outDir == "" {
		outDir = s.dirs.ExportsDir
	}

	added := s.queueMgr.Enqueue(req.SourceType, req.SourcePath, req.VideoID, req.Title, outDir, req.Clips)
	return added, nil
}

func (s *CutClipService) CancelJob(jobID string) {
	s.queueMgr.Cancel(jobID)
}

func (s *CutClipService) RetryJob(jobID string) error {
	job, ok := s.queueMgr.Lookup(jobID)
	if !ok {
		return fmt.Errorf("job not found")
	}
	if !s.licenseMgr.IsPro() {
		c := job.Clip
		if c.AspectRatio != "" && c.AspectRatio != queue.AspectOriginal {
			return fmt.Errorf("PRO_REQUIRED: 9:16 and 1:1 reframing requires CutClip Pro.")
		}
		if c.Preset == queue.PresetDiscord10M || c.Preset == queue.PresetGIF || c.Preset == queue.PresetProRes {
			return fmt.Errorf("PRO_REQUIRED: %s export preset requires CutClip Pro.", c.Preset)
		}
		if c.BurnCaptions || c.ExportSRT {
			return fmt.Errorf("PRO_REQUIRED: Caption burn-in & SRT sidecars require CutClip Pro.")
		}
	}
	if !s.queueMgr.Retry(jobID) {
		return fmt.Errorf("job is not in a retryable state")
	}
	return nil
}

func (s *CutClipService) ClearCompletedJobs() {
	s.queueMgr.ClearCompleted()
}

func (s *CutClipService) GetCooldownStatus() ytdlp.CooldownState {
	return s.cooldown.Status()
}

func (s *CutClipService) ResetCooldown() ytdlp.CooldownState {
	st := s.cooldown.Reset()
	s.queueMgr.TriggerWake()
	return st
}

func (s *CutClipService) RevealInFolder(filePath string) error {
	if filePath == "" {
		return nil
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-R", filePath).Start()
	case "windows":
		return exec.Command("explorer", "/select,", filepath.Clean(filePath)).Start()
	default:
		return exec.Command("xdg-open", filepath.Dir(filePath)).Start()
	}
}

func (s *CutClipService) GetLicenseStatus() license.Status {
	return s.licenseMgr.Status()
}

func (s *CutClipService) ActivateLicense(key string) (license.Status, error) {
	st, err := s.licenseMgr.Activate(context.Background(), key)
	if err == nil && s.app != nil {
		s.app.Event.Emit("license:updated", st)
	}
	return st, err
}

func (s *CutClipService) DeactivateLicense() (license.Status, error) {
	st, err := s.licenseMgr.Deactivate(context.Background())
	if err == nil && s.app != nil {
		s.app.Event.Emit("license:updated", st)
	}
	return st, err
}

func (s *CutClipService) PreviewFeedbackLogs() string {
	return s.feedbackCl.PreviewLogs()
}

func (s *CutClipService) SubmitFeedback(req feedback.Request) error {
	return s.feedbackCl.Submit(context.Background(), req)
}

func (s *CutClipService) CheckForUpdates() (updater.Info, error) {
	return updater.CheckLatest(context.Background(), AppVersion, "")
}

func (s *CutClipService) OpenUpdateURL(rawURL string) error {
	if !updater.IsAllowedReleaseURL(rawURL) {
		return fmt.Errorf("invalid release URL")
	}
	if s.app != nil {
		return s.app.Browser.OpenURL(rawURL)
	}
	return nil
}

func (s *CutClipService) GetProxyConfig() proxycfg.Config {
	return s.proxyMgr.Get()
}

func (s *CutClipService) SaveProxyConfig(cfg proxycfg.Config) (proxycfg.Config, error) {
	saved, err := s.proxyMgr.Save(cfg)
	if err == nil && s.logger != nil {
		s.logger.Info(
			"network",
			"network shield saved (proxy=%v %s, cookies=%q, batchDelay=%ds)",
			saved.Enabled,
			saved.DisplayURL,
			saved.CookiesBrowser,
			saved.BatchDelaySec,
		)
	}
	return saved, err
}

func (s *CutClipService) TestProxyConnection(proxyURL string) proxycfg.TestResult {
	return proxycfg.Test(context.Background(), proxyURL, "")
}

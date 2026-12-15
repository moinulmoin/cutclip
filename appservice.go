package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/moinulmoin/cutclip/internal/core/engine"
	"github.com/moinulmoin/cutclip/internal/core/feedback"
	"github.com/moinulmoin/cutclip/internal/core/license"
	"github.com/moinulmoin/cutclip/internal/core/logging"
	"github.com/moinulmoin/cutclip/internal/core/media"
	"github.com/moinulmoin/cutclip/internal/core/paths"
	"github.com/moinulmoin/cutclip/internal/core/queue"
	"github.com/moinulmoin/cutclip/internal/core/ytdlp"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	AppVersion          = "2.0.0"
	PolarOrganizationID = "96798005-5ded-42a9-b477-b0753868ba6f"
)

type BootstrapState struct {
	AppVersion   string              `json:"appVersion"`
	OS           string              `json:"os"`
	Arch         string              `json:"arch"`
	OutputDir    string              `json:"outputDir"`
	Engine       engine.Status       `json:"engine"`
	License      license.Status      `json:"license"`
	Cooldown     ytdlp.CooldownState `json:"cooldown"`
	Jobs         []queue.ExportJob   `json:"jobs"`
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

// CutClipService exposes the pure-Go CutClip v2 core to the Wails v3 React frontend.
type CutClipService struct {
	app        *application.App
	dirs       paths.AppDirs
	logger     *logging.Logger
	engines    *engine.Manager
	mediaSrv   *media.Server
	cooldown   *ytdlp.CooldownTracker
	ytdlpSvc   *ytdlp.Service
	queueMgr   *queue.Manager
	licenseMgr *license.Manager
	feedbackCl *feedback.Client

	installMu  sync.Mutex
	installing bool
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

	svc.ytdlpSvc = ytdlp.NewService(eng, svc.cooldown, dirs.CacheDir, logger)
	exporter := queue.NewExporter(eng, logger)
	svc.queueMgr = queue.NewManager(dirs.DataDir, exporter, svc.ytdlpSvc, svc.cooldown, logger, func(jobs []queue.ExportJob) {
		if svc.app != nil {
			svc.app.Event.Emit("queue:updated", jobs)
		}
	})

	orgID := os.Getenv("CUTCLIP_POLAR_ORG_ID")
	if orgID == "" {
		orgID = PolarOrganizationID
	}
	svc.licenseMgr = license.NewManager(dirs.DataDir, orgID, "", logger)
	svc.feedbackCl = feedback.NewClient("", AppVersion, logger)

	return svc, nil
}

func (s *CutClipService) bindApp(app *application.App) {
	s.app = app
	// Revalidate Polar license in background (max once per 24h, increment_usage: 0)
	go func() {
		st := s.licenseMgr.RevalidateIfNeeded(context.Background())
		if s.app != nil {
			s.app.Event.Emit("license:updated", st)
		}
	}()
}

func (s *CutClipService) shutdown() {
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

func (s *CutClipService) GetBootstrapState() BootstrapState {
	return BootstrapState{
		AppVersion: AppVersion,
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		OutputDir:  s.dirs.ExportsDir,
		Engine:     s.engines.Refresh(),
		License:    s.licenseMgr.Status(),
		Cooldown:   s.cooldown.Status(),
		Jobs:       s.queueMgr.List(),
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
	reg, err := s.mediaSrv.Register(context.Background(), filePath)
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
	info, err := s.ytdlpSvc.Inspect(context.Background(), rawURL)
	if err != nil {
		return nil, err
	}

	return &LoadedSource{
		SourceType:    "remote",
		SourcePath:    info.URL,
		VideoID:       info.ID,
		Title:         info.Title,
		Uploader:      info.Uploader,
		Duration:      info.Duration,
		Thumbnail:     info.Thumbnail,
		StreamURL:     info.PreviewHLSURL,
		PlaybackMode:  "hls",
		Chapters:      info.Chapters,
		Heatmap:       info.Heatmap,
		CaptionLangs:  info.CaptionLangs,
	}, nil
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

	// Feature-gated Pro check: unlimited single-clip exports in Original ratio are free;
	// batch multi-clip exports (2+) and 9:16/1:1 social reframing require CutClip Pro.
	isPro := s.licenseMgr.IsPro()
	if !isPro {
		if len(req.Clips) > 1 {
			return nil, fmt.Errorf("PRO_REQUIRED: Batch multi-clip export requires CutClip Pro. Single-clip exports are unlimited and free!")
		}
		for _, c := range req.Clips {
			if c.AspectRatio != "" && c.AspectRatio != queue.AspectOriginal {
				return nil, fmt.Errorf("PRO_REQUIRED: 9:16 / 1:1 social reframing requires CutClip Pro.")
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

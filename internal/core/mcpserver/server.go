package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/moinulmoin/cutclip/internal/core/captions"
	"github.com/moinulmoin/cutclip/internal/core/engine"
	"github.com/moinulmoin/cutclip/internal/core/highlights"
	"github.com/moinulmoin/cutclip/internal/core/ipc"
	"github.com/moinulmoin/cutclip/internal/core/license"
	"github.com/moinulmoin/cutclip/internal/core/logging"
	"github.com/moinulmoin/cutclip/internal/core/media"
	"github.com/moinulmoin/cutclip/internal/core/paths"
	"github.com/moinulmoin/cutclip/internal/core/proxycfg"
	"github.com/moinulmoin/cutclip/internal/core/queue"
	"github.com/moinulmoin/cutclip/internal/core/ytdlp"
)

type ClipInput struct {
	Name         string  `json:"name" jsonschema:"Short clip title"`
	StartTime    float64 `json:"start_time" jsonschema:"Start timestamp in seconds"`
	EndTime      float64 `json:"end_time" jsonschema:"End timestamp in seconds"`
	AspectRatio  string  `json:"aspect_ratio,omitempty" jsonschema:"'original', '9:16', or '1:1'"`
	ReframeStyle string  `json:"reframe_style,omitempty" jsonschema:"'crop', 'blur_bg', or 'split_lr' (for 9:16 / 1:1)"`
	CropOffset   float64 `json:"crop_offset,omitempty" jsonschema:"Horizontal crop focus for 'crop' style: -1.0 (left), 0.0 (center), +1.0 (right)"`
	Preset       string  `json:"preset,omitempty" jsonschema:"'mp4', 'discord_10mb', 'gif', 'audio_mp3', or 'editing_prores'"`
	Mode         string  `json:"mode,omitempty" jsonschema:"'fast_cut' or 'precise_cut'"`
	BurnCaptions bool    `json:"burn_captions,omitempty" jsonschema:"Burn styled creator captions into exported clip"`
	ExportSRT    bool    `json:"export_srt,omitempty" jsonschema:"Write an .srt subtitle file alongside the clip"`
}

// RunStdio launches CutClip's embedded MCP server over stdio.
// Must be invoked before Wails GUI initialization so stdout stays exclusively JSON-RPC.
func RunStdio(ctx context.Context, appVersion, polarOrgID, v2ProBenefitID, v2TeamBenefitID string) error {
	dirs, err := paths.Resolve()
	if err != nil {
		return err
	}
	logger, _ := logging.New(dirs.LogsDir)
	if logger != nil {
		defer logger.Close()
		logger.Info("mcp", "starting CutClip MCP stdio server v%s", appVersion)
	}

	eng := engine.NewManager(dirs.BinDir, logger)
	cooldown := ytdlp.NewCooldownTracker(dirs.DataDir, nil)
	proxyMgr := proxycfg.NewManager(dirs.DataDir)
	ytdlpSvc := ytdlp.NewService(eng, cooldown, dirs.CacheDir, logger)
	ytdlpSvc.SetProxyProvider(proxyMgr.ActiveURL)
	ytdlpSvc.SetCookiesProvider(proxyMgr.ActiveCookiesSpec)
	ytdlpSvc.SetBatchDelayProvider(proxyMgr.BatchDelay)
	licenseMgr := license.NewManager(dirs.DataDir, polarOrgID, "", logger)
	licenseMgr.SetAllowedV2Benefits(v2ProBenefitID, v2TeamBenefitID)
	// Only the GUI checks Polar and writes license.json. MCP reads it via Reload.

	srv := newServer(dirs, appVersion, eng, cooldown, ytdlpSvc, proxyMgr, licenseMgr, logger)
	return srv.Run(ctx, &mcp.StdioTransport{})
}

func newServer(
	dirs paths.AppDirs,
	appVersion string,
	eng *engine.Manager,
	cooldown *ytdlp.CooldownTracker,
	ytdlpSvc *ytdlp.Service,
	proxyMgr *proxycfg.Manager,
	licenseMgr *license.Manager,
	logger *logging.Logger,
) *mcp.Server {
	// Always re-read persisted license state so GUI activations/revocations take effect immediately.
	isPro := func() bool {
		return licenseMgr.Reload().IsPro
	}

	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "cutclip",
		Version: appVersion,
	}, nil)

	// Tool 1: inspect_media
	type InspectArgs struct {
		Source string `json:"source" jsonschema:"Local video file path or http(s) video URL to inspect"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "inspect_media",
		Description: "Inspect a local video file or YouTube/web URL and return duration, chapters, YouTube Most Replayed heatmap peaks, and available caption languages.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args InspectArgs) (*mcp.CallToolResult, any, error) {
		src := strings.TrimSpace(args.Source)
		if src == "" {
			return errResult("source is required"), nil, nil
		}
		if isHTTPURL(src) {
			info, err := ytdlpSvc.Inspect(ctx, src)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			return jsonResult(info), nil, nil
		}
		probe, err := media.Probe(ctx, eng, src)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		return jsonResult(probe), nil, nil
	})

	// Tool 2: find_highlights (Pro)
	type HighlightsArgs struct {
		Source     string `json:"source" jsonschema:"Local video file path or http(s) video URL"`
		MaxResults int    `json:"max_results,omitempty" jsonschema:"Maximum highlight candidates to return (default 5, max 50)"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "find_highlights",
		Description: "Automatically detect clip-worthy highlight timestamps using YouTube Most Replayed heatmap peaks, audio-energy hype spikes, and chapters. Requires CutClip Pro.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args HighlightsArgs) (*mcp.CallToolResult, any, error) {
		if !isPro() {
			return errResult("Auto-Highlight discovery requires CutClip Pro. Activate your Polar license in CutClip."), nil, nil
		}
		src := strings.TrimSpace(args.Source)
		if src == "" {
			return errResult("source is required"), nil, nil
		}
		maxRes := args.MaxResults
		if maxRes <= 0 {
			maxRes = 5
		}
		if maxRes > highlights.MaxHighlightResults {
			maxRes = highlights.MaxHighlightResults
		}
		if isHTTPURL(src) {
			info, err := ytdlpSvc.Inspect(ctx, src)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			cands := highlights.Detect(info.Duration, info.Heatmap, info.Chapters, nil, maxRes)
			return jsonResult(map[string]any{
				"title":      info.Title,
				"duration":   info.Duration,
				"highlights": cands,
			}), nil, nil
		}

		// Local file: probe + compute audio peaks via media server helper
		probe, err := media.Probe(ctx, eng, src)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		mediaSrv, err := media.NewServer(eng, dirs.CacheDir, logger)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		defer mediaSrv.Close(ctx)
		reg := &media.RegisteredMedia{ID: "mcp-local", SourcePath: src, PlaybackPath: src, Probe: probe}
		peaks, _ := mediaSrv.ComputeWaveformPeaks(ctx, reg, 400)
		var peakVals []float64
		if peaks != nil {
			peakVals = peaks.Peaks
		}
		cands := highlights.Detect(probe.Duration, nil, nil, peakVals, maxRes)
		return jsonResult(map[string]any{
			"title":      probe.FileName,
			"duration":   probe.Duration,
			"highlights": cands,
		}), nil, nil
	})

	// Tool 3: get_transcript (Pro)
	type TranscriptArgs struct {
		URL  string `json:"url" jsonschema:"http(s) video URL to fetch timestamped captions/transcript from"`
		Lang string `json:"lang,omitempty" jsonschema:"Preferred language code (default 'en')"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "get_transcript",
		Description: "Fetch timestamped captions/transcript from a YouTube or web video so the agent can identify hooks, quotes, and clip ranges. Requires CutClip Pro.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args TranscriptArgs) (*mcp.CallToolResult, any, error) {
		if !isPro() {
			return errResult("Captions and transcript fetching require CutClip Pro. Activate your Polar license in CutClip."), nil, nil
		}
		proxyURL, cookiesSpec := "", ""
		if proxyMgr != nil {
			proxyURL = proxyMgr.ActiveURL()
			cookiesSpec = proxyMgr.ActiveCookiesSpec()
		}
		tr, err := captions.FetchRemoteTranscriptWithNetwork(ctx, eng, cooldown, dirs.CacheDir, args.URL, args.Lang, proxyURL, cookiesSpec)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		return jsonResult(map[string]any{
			"language":   tr.Language,
			"cue_count":  len(tr.Cues),
			"transcript": tr.Plain,
		}), nil, nil
	})

	// Tool 4: set_timeline_clips (drives live CutClip GUI timeline over private per-user IPC)
	type SetTimelineArgs struct {
		Source       string      `json:"source" jsonschema:"Local video file path or http(s) URL"`
		Clips        []ClipInput `json:"clips" jsonschema:"Suggested clip ranges to load onto the live CutClip timeline for human review"`
		SubtitlePath string      `json:"subtitle_path,omitempty" jsonschema:"Optional local .srt or .vtt subtitle file when requesting captions for local videos"`
		CaptionLang  string      `json:"caption_lang,omitempty" jsonschema:"Preferred caption language when auto-fetching captions for remote URLs (default 'en')"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "set_timeline_clips",
		Description: "Load a video and place suggested clip ranges directly onto the open CutClip desktop timeline so the user can review and export them. Requires CutClip Pro.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args SetTimelineArgs) (*mcp.CallToolResult, any, error) {
		if !isPro() {
			return errResult("CutClip MCP automation requires CutClip Pro. Activate your Polar license in CutClip."), nil, nil
		}
		specs, srcType, err := validateClipInputs(args.Source, args.Clips)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		if err := populateCaptionCues(ctx, eng, cooldown, proxyMgr, dirs.CacheDir, strings.TrimSpace(args.Source), srcType, args.SubtitlePath, args.CaptionLang, specs); err != nil {
			return errResult(err.Error()), nil, nil
		}
		resp, err := ipc.Call(ctx, dirs.DataDir, ipc.Request{
			Method: "set_timeline_clips",
			Payload: &ipc.TimelineSyncPayload{
				Source:     strings.TrimSpace(args.Source),
				SourceType: srcType,
				Clips:      specs,
			},
		})
		if err != nil {
			return errResult("Open the CutClip desktop app first to push clips onto the live timeline: " + err.Error()), nil, nil
		}
		if !resp.OK {
			return errResult(resp.Message), nil, nil
		}
		return jsonResult(map[string]any{"status": "loaded_in_gui", "message": resp.Message, "clip_count": len(specs)}), nil, nil
	})

	// Tool 5: export_clips (queues clips in running CutClip GUI, or exports headlessly if local)
	type ExportArgs struct {
		Source       string      `json:"source" jsonschema:"Local video file path or http(s) URL"`
		Clips        []ClipInput `json:"clips" jsonschema:"List of clip ranges to export (max 20 per call)"`
		OutputDir    string      `json:"output_dir,omitempty" jsonschema:"Optional output directory (defaults to CutClip Exports folder)"`
		SubtitlePath string      `json:"subtitle_path,omitempty" jsonschema:"Local .srt or .vtt subtitle file (required when burn_captions/export_srt is true for local files)"`
		CaptionLang  string      `json:"caption_lang,omitempty" jsonschema:"Preferred caption language when auto-fetching captions for remote URLs (default 'en')"`
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "export_clips",
		Description: "Queue clip exports in CutClip (supports Fast Cut, Precise Cut, 9:16 crop/blur_bg, Discord 10MB, GIF, MP3, ProRes, and captions). Requires CutClip Pro.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args ExportArgs) (*mcp.CallToolResult, any, error) {
		if !isPro() {
			return errResult("CutClip MCP export requires CutClip Pro. Activate your Polar license in CutClip."), nil, nil
		}
		if len(args.Clips) > 20 {
			return errResult("maximum 20 clips per export_clips call"), nil, nil
		}
		specs, srcType, err := validateClipInputs(args.Source, args.Clips)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		src := strings.TrimSpace(args.Source)
		if err := populateCaptionCues(ctx, eng, cooldown, proxyMgr, dirs.CacheDir, src, srcType, args.SubtitlePath, args.CaptionLang, specs); err != nil {
			return errResult(err.Error()), nil, nil
		}

		// Prefer forwarding to the running CutClip GUI queue over private IPC
		resp, ipcErr := ipc.Call(ctx, dirs.DataDir, ipc.Request{
			Method:    "enqueue_clips",
			OutputDir: args.OutputDir,
			Payload: &ipc.TimelineSyncPayload{
				Source:     src,
				SourceType: srcType,
				Clips:      specs,
			},
		})
		if ipcErr == nil {
			if !resp.OK {
				return errResult(resp.Message), nil, nil
			}
			return jsonResult(map[string]any{"queued_in_gui": true, "jobs": resp.Jobs}), nil, nil
		}

		// Headless fallback if GUI is closed: run local export directly
		if srcType != "local" {
			return errResult("Open the CutClip app to export remote URLs via the persistent cooldown-aware queue"), nil, nil
		}
		outDir := args.OutputDir
		if outDir == "" {
			outDir = dirs.ExportsDir
		}
		exp := queue.NewExporter(eng, logger)
		outputs := make([]map[string]string, 0, len(specs))
		for _, spec := range specs {
			res, err := exp.ExportClipWithResult(ctx, src, spec.Name, spec, outDir, nil)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
			entry := map[string]string{"output_path": res.OutputPath}
			if res.SRTPath != "" {
				entry["srt_path"] = res.SRTPath
			}
			outputs = append(outputs, entry)
		}
		return jsonResult(map[string]any{"queued_in_gui": false, "outputs": outputs}), nil, nil
	})

	// Tool 6: get_queue_status
	type EmptyArgs struct{}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "get_queue_status",
		Description: "Return live CutClip export queue jobs, progress, output paths, and remote cooldown status.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ EmptyArgs) (*mcp.CallToolResult, any, error) {
		cd := cooldown.Status()
		resp, err := ipc.Call(ctx, dirs.DataDir, ipc.Request{Method: "queue_status"})
		if err != nil {
			return jsonResult(map[string]any{
				"gui_running": false,
				"cooldown":    cd,
				"jobs":        []queue.ExportJob{},
			}), nil, nil
		}
		return jsonResult(map[string]any{
			"gui_running": true,
			"cooldown":    cd,
			"jobs":        resp.Jobs,
		}), nil, nil
	})

	return srv
}

// populateCaptionCues ensures any clip requesting burn_captions or export_srt actually receives
// subtitle cues (from subtitle_path or fetched remote captions), returning an explicit error instead
// of silently exporting captionless clips.
func populateCaptionCues(
	ctx context.Context,
	eng *engine.Manager,
	cooldown *ytdlp.CooldownTracker,
	proxyMgr *proxycfg.Manager,
	cacheDir string,
	source string,
	srcType string,
	subtitlePath string,
	captionLang string,
	specs []queue.ClipSpec,
) error {
	needsCaptions := false
	for _, s := range specs {
		if s.BurnCaptions || s.ExportSRT {
			needsCaptions = true
			break
		}
	}
	subPath := strings.TrimSpace(subtitlePath)
	if !needsCaptions && subPath == "" {
		return nil
	}

	var cues []captions.Cue
	if subPath != "" {
		raw, err := os.ReadFile(subPath)
		if err != nil {
			return fmt.Errorf("failed to read subtitle_path %q: %w", subPath, err)
		}
		cues = captions.ParseSubtitles(string(raw))
		if len(cues) == 0 {
			return fmt.Errorf("no valid subtitle cues found in %q", subPath)
		}
	} else if srcType == "remote" {
		proxyURL, cookiesSpec := "", ""
		if proxyMgr != nil {
			proxyURL = proxyMgr.ActiveURL()
			cookiesSpec = proxyMgr.ActiveCookiesSpec()
		}
		tr, err := captions.FetchRemoteTranscriptWithNetwork(ctx, eng, cooldown, cacheDir, source, captionLang, proxyURL, cookiesSpec)
		if err != nil {
			return fmt.Errorf("captions requested, but failed to fetch remote subtitles: %w", err)
		}
		cues = tr.Cues
	} else {
		return fmt.Errorf("captions were requested for a local video, but subtitle_path (.srt or .vtt) was not provided")
	}

	for i := range specs {
		if specs[i].BurnCaptions || specs[i].ExportSRT {
			sliced := captions.SliceAndShift(cues, specs[i].StartTime, specs[i].EndTime)
			if len(sliced) == 0 {
				return fmt.Errorf("clip %q [%.1fs–%.1fs] requested captions, but no subtitle cues overlap that range", specs[i].Name, specs[i].StartTime, specs[i].EndTime)
			}
			specs[i].CaptionCues = cues
		}
	}
	return nil
}

func isHTTPURL(s string) bool {
	low := strings.ToLower(s)
	return strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://")
}

func validateClipInputs(source string, inputs []ClipInput) ([]queue.ClipSpec, string, error) {
	src := strings.TrimSpace(source)
	if src == "" {
		return nil, "", fmt.Errorf("source is required")
	}
	srcType := "local"
	if isHTTPURL(src) {
		if err := ytdlp.ValidateURL(src); err != nil {
			return nil, "", err
		}
		srcType = "remote"
	} else {
		if st, err := os.Stat(src); err != nil || st.IsDir() {
			return nil, "", fmt.Errorf("local source file not found: %s", src)
		}
	}
	if len(inputs) == 0 {
		return nil, "", fmt.Errorf("at least one clip range is required")
	}

	specs := make([]queue.ClipSpec, 0, len(inputs))
	for i, c := range inputs {
		if c.EndTime <= c.StartTime || c.StartTime < 0 {
			return nil, "", fmt.Errorf("clip %d has invalid range [%.2f, %.2f]", i+1, c.StartTime, c.EndTime)
		}
		mode := queue.ModeFastCut
		if c.Mode == string(queue.ModePreciseCut) {
			mode = queue.ModePreciseCut
		}
		ar := queue.AspectOriginal
		switch c.AspectRatio {
		case string(queue.AspectVertical):
			ar = queue.AspectVertical
			mode = queue.ModePreciseCut
		case string(queue.AspectSquare):
			ar = queue.AspectSquare
			mode = queue.ModePreciseCut
		}
		style := queue.ReframeCrop
		switch c.ReframeStyle {
		case string(queue.ReframeBlurBG):
			style = queue.ReframeBlurBG
		case string(queue.ReframeSplitLR):
			style = queue.ReframeSplitLR
		}
		cropOffset := c.CropOffset
		if cropOffset < -1 {
			cropOffset = -1
		} else if cropOffset > 1 {
			cropOffset = 1
		}
		preset := queue.PresetMP4
		switch c.Preset {
		case string(queue.PresetDiscord10M):
			preset = queue.PresetDiscord10M
		case string(queue.PresetGIF):
			preset = queue.PresetGIF
		case string(queue.PresetAudioMP3):
			preset = queue.PresetAudioMP3
		case string(queue.PresetProRes):
			preset = queue.PresetProRes
		}
		name := strings.TrimSpace(c.Name)
		if name == "" {
			name = fmt.Sprintf("Clip %d", i+1)
		}
		specs = append(specs, queue.ClipSpec{
			Name:         name,
			StartTime:    c.StartTime,
			EndTime:      c.EndTime,
			Mode:         mode,
			AspectRatio:  ar,
			ReframeStyle: style,
			CropOffset:   cropOffset,
			Preset:       preset,
			Quality:      "1080",
			BurnCaptions: c.BurnCaptions,
			ExportSRT:    c.ExportSRT,
		})
	}
	return specs, srcType, nil
}

func jsonResult(v any) *mcp.CallToolResult {
	b, _ := json.MarshalIndent(v, "", "  ")
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(b)}},
	}
}

func errResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
	}
}

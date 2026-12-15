package queue

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moinulmoin/cutclip/internal/core/captions"
	"github.com/moinulmoin/cutclip/internal/core/engine"
	"github.com/moinulmoin/cutclip/internal/core/media"
)

func TestExporterFastAndPreciseCutIntegration(t *testing.T) {
	eng := engine.NewManager(t.TempDir(), nil)
	ffmpegBin := eng.Path(engine.ToolFFmpeg)
	ffprobeBin := eng.Path(engine.ToolFFprobe)
	if ffmpegBin == "" || ffprobeBin == "" {
		t.Skip("ffmpeg/ffprobe not available on host for integration test")
	}

	dir := t.TempDir()
	fixture := filepath.Join(dir, "fixture.mp4")

	// Generate a 5-second 640x360 H.264/AAC fixture with 1s keyframes
	cmd := exec.Command(ffmpegBin,
		"-y", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30:duration=5",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=5",
		"-c:v", "libx264", "-g", "30", "-pix_fmt", "yuv420p",
		"-c:a", "aac",
		fixture,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to generate fixture: %v (%s)", err, string(out))
	}

	exp := NewExporter(eng, nil)
	outDir := filepath.Join(dir, "exports")

	// 1. Fast Cut (stream copy) [1.0s .. 3.0s]
	fastOut, err := exp.ExportClip(context.Background(), fixture, "Demo Video", ClipSpec{
		Name:        "Fast Clip",
		StartTime:   1.0,
		EndTime:     3.0,
		Mode:        ModeFastCut,
		AspectRatio: AspectOriginal,
	}, outDir, nil)
	if err != nil {
		t.Fatalf("Fast Cut failed: %v", err)
	}
	if _, err := os.Stat(fastOut); err != nil {
		t.Fatalf("Fast Cut output missing: %v", err)
	}
	fastProbe, err := media.Probe(context.Background(), eng, fastOut)
	if err != nil {
		t.Fatalf("probe fast output failed: %v", err)
	}
	if fastProbe.Duration < 1.5 || fastProbe.Duration > 3.2 {
		t.Fatalf("unexpected Fast Cut duration: %.2fs", fastProbe.Duration)
	}

	// 2. Precise Cut + 9:16 Vertical Reframe [1.25s .. 3.25s]
	preciseOut, err := exp.ExportClip(context.Background(), fixture, "Demo Video", ClipSpec{
		Name:        "Vertical Short",
		StartTime:   1.25,
		EndTime:     3.25,
		Mode:        ModePreciseCut,
		AspectRatio: AspectVertical,
	}, outDir, nil)
	if err != nil {
		t.Fatalf("Precise Cut failed: %v", err)
	}
	preciseProbe, err := media.Probe(context.Background(), eng, preciseOut)
	if err != nil {
		t.Fatalf("probe precise output failed: %v", err)
	}
	if math.Abs(preciseProbe.Duration-2.0) > 0.25 {
		t.Fatalf("expected ~2.0s Precise Cut duration, got %.2fs", preciseProbe.Duration)
	}
	if preciseProbe.Width%2 != 0 || preciseProbe.Height%2 != 0 {
		t.Fatalf("expected mod-2 even dimensions, got %dx%d", preciseProbe.Width, preciseProbe.Height)
	}
	if preciseProbe.Width >= preciseProbe.Height {
		t.Fatalf("expected vertical 9:16 aspect ratio, got %dx%d", preciseProbe.Width, preciseProbe.Height)
	}

	// 3. Collision-free unique filename check
	secondOut, err := exp.ExportClip(context.Background(), fixture, "Demo Video", ClipSpec{
		Name:        "Fast Clip",
		StartTime:   1.0,
		EndTime:     3.0,
		Mode:        ModeFastCut,
		AspectRatio: AspectOriginal,
	}, outDir, nil)
	if err != nil {
		t.Fatalf("second Fast Cut failed: %v", err)
	}
	if secondOut == fastOut {
		t.Fatalf("expected unique output path for duplicate clip, both wrote to %s", fastOut)
	}

	// 4. Ultra-tall portrait source (300x800 -> narrower than 9:16) must crop height to ~9:16
	tallFixture := filepath.Join(dir, "tall.mp4")
	tallCmd := exec.Command(ffmpegBin,
		"-y", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc2=size=300x800:rate=30:duration=2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		tallFixture,
	)
	if out, err := tallCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to generate tall fixture: %v (%s)", err, string(out))
	}
	tallOut, err := exp.ExportClip(context.Background(), tallFixture, "Tall Portrait", ClipSpec{
		Name:        "Portrait 9x16",
		StartTime:   0,
		EndTime:     1.5,
		Mode:        ModePreciseCut,
		AspectRatio: AspectVertical,
	}, outDir, nil)
	if err != nil {
		t.Fatalf("tall portrait 9:16 cut failed: %v", err)
	}
	tallProbe, err := media.Probe(context.Background(), eng, tallOut)
	if err != nil {
		t.Fatalf("probe tall output failed: %v", err)
	}
	ratio := float64(tallProbe.Width) / float64(tallProbe.Height)
	if math.Abs(ratio-(9.0/16.0)) > 0.03 {
		t.Fatalf("expected ~9:16 (0.5625) aspect ratio for tall source, got %dx%d (%.4f)", tallProbe.Width, tallProbe.Height, ratio)
	}

	// 5. Phase 2 presets: Blur-BG 9:16, GIF, Audio MP3, and Discord 10MB
	blurOut, err := exp.ExportClip(context.Background(), fixture, "Demo Video", ClipSpec{
		Name:         "BlurBG Short",
		StartTime:    0.5,
		EndTime:      2.0,
		Mode:         ModePreciseCut,
		AspectRatio:  AspectVertical,
		ReframeStyle: ReframeBlurBG,
		Preset:       PresetMP4,
	}, outDir, nil)
	if err != nil {
		t.Fatalf("BlurBG 9:16 export failed: %v", err)
	}
	blurProbe, err := media.Probe(context.Background(), eng, blurOut)
	if err != nil || blurProbe.Width != 1080 || blurProbe.Height != 1920 {
		t.Fatalf("expected 1080x1920 BlurBG output, got %+v err=%v", blurProbe, err)
	}

	gifOut, err := exp.ExportClip(context.Background(), fixture, "Demo Video", ClipSpec{
		Name:      "Reaction GIF",
		StartTime: 0.5,
		EndTime:   1.5,
		Preset:    PresetGIF,
	}, outDir, nil)
	if err != nil || filepath.Ext(gifOut) != ".gif" {
		t.Fatalf("GIF export failed: out=%s err=%v", gifOut, err)
	}

	mp3Out, err := exp.ExportClip(context.Background(), fixture, "Demo Video", ClipSpec{
		Name:      "Audio Quote",
		StartTime: 0.5,
		EndTime:   2.0,
		Preset:    PresetAudioMP3,
	}, outDir, nil)
	if err != nil || filepath.Ext(mp3Out) != ".mp3" {
		t.Fatalf("MP3 export failed: out=%s err=%v", mp3Out, err)
	}

	discordOut, err := exp.ExportClip(context.Background(), fixture, "Demo Video", ClipSpec{
		Name:      "Discord Clip",
		StartTime: 0.5,
		EndTime:   2.5,
		Preset:    PresetDiscord10M,
	}, outDir, nil)
	if err != nil {
		t.Fatalf("Discord 10MB export failed: %v", err)
	}
	if st, err := os.Stat(discordOut); err != nil || st.Size() > 10*1024*1024 {
		t.Fatalf("Discord 10MB output invalid: err=%v size=%d", err, st.Size())
	}

	// 6. GIF with Blur-BG 9:16 must honor blur_bg filtergraph and succeed
	gifBlurFilter := buildGIFFilter(AspectVertical, ReframeBlurBG, 0, "")
	if !strings.Contains(gifBlurFilter, "boxblur=") || !strings.Contains(gifBlurFilter, "overlay=") {
		t.Fatalf("expected GIF blur_bg filtergraph to include boxblur+overlay, got: %s", gifBlurFilter)
	}
	gifBlurOut, err := exp.ExportClip(context.Background(), fixture, "Demo Video", ClipSpec{
		Name:         "Blur GIF",
		StartTime:    0.5,
		EndTime:      1.5,
		AspectRatio:  AspectVertical,
		ReframeStyle: ReframeBlurBG,
		Preset:       PresetGIF,
	}, outDir, nil)
	if err != nil || filepath.Ext(gifBlurOut) != ".gif" {
		t.Fatalf("GIF blur_bg export failed: out=%s err=%v", gifBlurOut, err)
	}

	// 6b. Split-Screen Podcast Stack (Left/Right -> Top/Bottom 1080x1920) & Custom CropOffset (-1 left / +1 right)
	splitOut, err := exp.ExportClip(context.Background(), fixture, "Demo Video", ClipSpec{
		Name:         "Podcast Split",
		StartTime:    0.5,
		EndTime:      1.8,
		Mode:         ModePreciseCut,
		AspectRatio:  AspectVertical,
		ReframeStyle: ReframeSplitLR,
		Preset:       PresetMP4,
	}, outDir, nil)
	if err != nil {
		t.Fatalf("SplitLR 9:16 export failed: %v", err)
	}
	splitProbe, err := media.Probe(context.Background(), eng, splitOut)
	if err != nil || splitProbe.Width != 1080 || splitProbe.Height != 1920 {
		t.Fatalf("expected 1080x1920 SplitLR output, got %+v err=%v", splitProbe, err)
	}

	leftCropOut, err := exp.ExportClip(context.Background(), fixture, "Demo Video", ClipSpec{
		Name:         "Left Speaker",
		StartTime:    0.5,
		EndTime:      1.8,
		Mode:         ModePreciseCut,
		AspectRatio:  AspectVertical,
		ReframeStyle: ReframeCrop,
		CropOffset:   -1.0,
		Preset:       PresetMP4,
	}, outDir, nil)
	if err != nil {
		t.Fatalf("Left-focused 9:16 crop export failed: %v", err)
	}
	leftProbe, err := media.Probe(context.Background(), eng, leftCropOut)
	if err != nil || leftProbe.Width >= leftProbe.Height {
		t.Fatalf("expected vertical output for left crop, got %+v err=%v", leftProbe, err)
	}

	// 7. SRT sidecar must NOT overwrite an existing .srt file and must not leave orphan on failed export
	cues := []captions.Cue{{Start: 0.5, End: 2.0, Text: "New caption line"}}
	existingSRT := filepath.Join(outDir, "SRT Test - Keep [00.00-00.02].srt")
	if err := os.WriteFile(existingSRT, []byte("ORIGINAL_DO_NOT_OVERWRITE"), 0o644); err != nil {
		t.Fatal(err)
	}
	resSRT, err := exp.ExportClipWithResult(context.Background(), fixture, "SRT Test", ClipSpec{
		Name:        "Keep",
		StartTime:   0.0,
		EndTime:     2.0,
		Mode:        ModeFastCut,
		ExportSRT:   true,
		CaptionCues: cues,
	}, outDir, nil)
	if err != nil {
		t.Fatalf("SRT export failed: %v", err)
	}
	if resSRT.SRTPath == existingSRT || resSRT.SRTPath == "" {
		t.Fatalf("expected unique non-overwriting SRT path, got %q (existing=%q)", resSRT.SRTPath, existingSRT)
	}
	origBytes, _ := os.ReadFile(existingSRT)
	if string(origBytes) != "ORIGINAL_DO_NOT_OVERWRITE" {
		t.Fatalf("existing SRT was overwritten: %q", string(origBytes))
	}

	// Failed export must not leave an SRT sidecar behind
	badDir := filepath.Join(dir, "bad-exports")
	if _, err := exp.ExportClipWithResult(context.Background(), filepath.Join(dir, "missing.mp4"), "Fail Case", ClipSpec{
		Name:        "Broken",
		StartTime:   0.0,
		EndTime:     2.0,
		ExportSRT:   true,
		CaptionCues: cues,
	}, badDir, nil); err == nil {
		t.Fatal("expected missing source export to fail")
	}
	leftovers, _ := os.ReadDir(badDir)
	if len(leftovers) != 0 {
		t.Fatalf("expected zero orphaned files after failed export, found %d", len(leftovers))
	}
}

func TestDiscordTargetBitratesRejectsImpossibleDuration(t *testing.T) {
	v, a, err := discordTargetBitrates(60)
	if err != nil || v < 800 || a != 96 {
		t.Fatalf("unexpected 60s discord bitrates: v=%d a=%d err=%v", v, a, err)
	}
	// 240s (4 minutes) must stay under 10 MB cap cleanly (v + a <= ~315 kbps)
	v4, a4, err := discordTargetBitrates(240)
	if err != nil {
		t.Fatalf("expected 4-min clip to be feasible: %v", err)
	}
	if float64(v4+a4)*240.0*1000.0/8.0 > float64(discordMaxBytes) {
		t.Fatalf("4-min target bitrates exceed 10MB cap: v=%d a=%d", v4, a4)
	}
	// 900s (15 minutes) cannot fit under 10 MB at acceptable quality -> explicit error
	if _, _, err := discordTargetBitrates(900); err == nil {
		t.Fatal("expected 15-min clip to fail Discord 10MB feasibility check")
	}
}

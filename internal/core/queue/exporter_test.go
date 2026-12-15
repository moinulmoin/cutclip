package queue

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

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
}

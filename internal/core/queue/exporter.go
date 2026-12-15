package queue

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/moinulmoin/cutclip/internal/core/engine"
	"github.com/moinulmoin/cutclip/internal/core/logging"
	"github.com/moinulmoin/cutclip/internal/core/proc"
)

type Exporter struct {
	engines *engine.Manager
	logger  *logging.Logger

	hwOnce    sync.Once
	hwEncoder string
}

func NewExporter(engines *engine.Manager, logger *logging.Logger) *Exporter {
	return &Exporter{
		engines: engines,
		logger:  logger,
	}
}

// ExportClip cuts [start, end] from localFile into an atomic, collision-free output path.
func (e *Exporter) ExportClip(
	ctx context.Context,
	localFile string,
	title string,
	clip ClipSpec,
	outputDir string,
	onProgress func(float64),
) (string, error) {
	if clip.EndTime <= clip.StartTime {
		return "", fmt.Errorf("end time must be greater than start time")
	}
	ffmpegBin := e.engines.Path(engine.ToolFFmpeg)
	if ffmpegBin == "" {
		return "", fmt.Errorf("ffmpeg is not installed")
	}

	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return "", err
	}

	finalPath, err := ReserveUniqueOutputPath(outputDir, title, clip.Name, clip.StartTime, clip.EndTime, ".mp4")
	if err != nil {
		return "", fmt.Errorf("failed to reserve output filename: %w", err)
	}
	tmpPath := finalPath + ".tmp.mp4"
	published := false
	defer func() {
		_ = os.Remove(tmpPath)
		if !published {
			_ = os.Remove(finalPath)
		}
	}()

	duration := clip.EndTime - clip.StartTime

	// Fast Cut (stream copy) is only valid when aspect ratio is unchanged
	useFastCut := clip.Mode == ModeFastCut && (clip.AspectRatio == "" || clip.AspectRatio == AspectOriginal)

	var args []string
	if useFastCut {
		args = []string{
			"-y", "-hide_banner", "-loglevel", "error",
			"-progress", "pipe:1",
			"-ss", fmt.Sprintf("%.3f", clip.StartTime),
			"-i", localFile,
			"-t", fmt.Sprintf("%.3f", duration),
			"-c", "copy",
			"-avoid_negative_ts", "make_zero",
			"-movflags", "+faststart",
			tmpPath,
		}
	} else {
		vcodec, encArgs := e.selectVideoEncoder()
		args = []string{
			"-y", "-hide_banner", "-loglevel", "error",
			"-progress", "pipe:1",
			"-ss", fmt.Sprintf("%.3f", clip.StartTime),
			"-i", localFile,
			"-t", fmt.Sprintf("%.3f", duration),
		}
		if vf := buildVideoFilter(clip.AspectRatio); vf != "" {
			args = append(args, "-vf", vf)
		}
		args = append(args, "-c:v", vcodec)
		args = append(args, encArgs...)
		args = append(args,
			"-c:a", "aac", "-b:a", "192k",
			"-movflags", "+faststart",
			tmpPath,
		)
	}

	if err := e.runFFmpeg(ctx, ffmpegBin, args, duration, onProgress); err != nil {
		// If hardware encoder failed on an unusual source, transparently retry once with software libx264
		if !useFastCut && e.detectHWEncoder() != "libx264" && ctx.Err() == nil {
			if e.logger != nil {
				e.logger.Warn("exporter", "hardware encode failed, retrying with libx264: %v", err)
			}
			fallbackArgs := []string{
				"-y", "-hide_banner", "-loglevel", "error",
				"-progress", "pipe:1",
				"-ss", fmt.Sprintf("%.3f", clip.StartTime),
				"-i", localFile,
				"-t", fmt.Sprintf("%.3f", duration),
			}
			if vf := buildVideoFilter(clip.AspectRatio); vf != "" {
				fallbackArgs = append(fallbackArgs, "-vf", vf)
			}
			fallbackArgs = append(fallbackArgs,
				"-c:v", "libx264", "-preset", "veryfast", "-crf", "18", "-pix_fmt", "yuv420p",
				"-c:a", "aac", "-b:a", "192k",
				"-movflags", "+faststart",
				tmpPath,
			)
			if fbErr := e.runFFmpeg(ctx, ffmpegBin, fallbackArgs, duration, onProgress); fbErr != nil {
				return "", fbErr
			}
		} else {
			return "", err
		}
	}

	if err := os.Rename(tmpPath, finalPath); err != nil {
		return "", fmt.Errorf("failed to publish exported clip: %w", err)
	}
	published = true
	if onProgress != nil {
		onProgress(100)
	}
	return finalPath, nil
}

func (e *Exporter) runFFmpeg(ctx context.Context, ffmpegBin string, args []string, totalSeconds float64, onProgress func(float64)) error {
	cmd := exec.Command(ffmpegBin, args...)
	cmd.Env = e.engines.Environment()

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	err := proc.RunStreaming(ctx, cmd, func(line string) {
		if strings.HasPrefix(line, "out_time_us=") && totalSeconds > 0 && onProgress != nil {
			if us, pErr := strconv.ParseInt(strings.TrimPrefix(line, "out_time_us="), 10, 64); pErr == nil && us >= 0 {
				pct := (float64(us) / 1_000_000.0 / totalSeconds) * 100.0
				if pct > 99 {
					pct = 99
				}
				onProgress(pct)
			}
		}
	})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("ffmpeg failed: %v (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func (e *Exporter) detectHWEncoder() string {
	e.hwOnce.Do(func() {
		e.hwEncoder = "libx264"
		ffmpegBin := e.engines.Path(engine.ToolFFmpeg)
		if ffmpegBin == "" {
			return
		}
		out, err := exec.Command(ffmpegBin, "-hide_banner", "-encoders").Output()
		if err != nil {
			return
		}
		encoders := string(out)
		var candidates []string
		switch runtime.GOOS {
		case "darwin":
			candidates = []string{"h264_videotoolbox"}
		case "windows":
			candidates = []string{"h264_nvenc", "h264_qsv", "h264_amf", "h264_mf"}
		}
		for _, c := range candidates {
			if strings.Contains(encoders, c) {
				e.hwEncoder = c
				return
			}
		}
	})
	return e.hwEncoder
}

func (e *Exporter) selectVideoEncoder() (string, []string) {
	enc := e.detectHWEncoder()
	switch enc {
	case "h264_videotoolbox":
		return enc, []string{"-q:v", "65", "-pix_fmt", "yuv420p"}
	case "h264_nvenc":
		return enc, []string{"-preset", "p4", "-cq", "20", "-pix_fmt", "yuv420p"}
	case "h264_qsv":
		return enc, []string{"-global_quality", "20", "-pix_fmt", "yuv420p"}
	case "h264_amf":
		return enc, []string{"-quality", "balanced", "-pix_fmt", "yuv420p"}
	case "h264_mf":
		return enc, []string{"-pix_fmt", "yuv420p"}
	default:
		return "libx264", []string{"-preset", "veryfast", "-crf", "18", "-pix_fmt", "yuv420p"}
	}
}

// buildVideoFilter enforces mod-2 even dimensions (required by VideoToolbox & YUV420p)
// and crops both landscape and ultra-tall portrait inputs accurately to target aspect ratios.
func buildVideoFilter(aspect AspectRatio) string {
	switch aspect {
	case AspectVertical:
		// True 9:16 center crop for both landscape (crop width) and tall portrait (crop height)
		return "crop=trunc(min(iw\\,ih*9/16)/2)*2:trunc(min(ih\\,iw*16/9)/2)*2,scale=trunc(iw/2)*2:trunc(ih/2)*2"
	case AspectSquare:
		return "crop=trunc(min(iw\\,ih)/2)*2:trunc(min(iw\\,ih)/2)*2"
	default:
		return "scale=trunc(iw/2)*2:trunc(ih/2)*2"
	}
}

// ReserveUniqueOutputPath atomically reserves a collision-free output path using O_CREATE|O_EXCL.
func ReserveUniqueOutputPath(outputDir, title, clipName string, startSec, endSec float64, ext string) (string, error) {
	baseTitle := sanitizeFilename(title)
	if baseTitle == "" {
		baseTitle = "CutClip"
	}
	if len(baseTitle) > 48 {
		baseTitle = strings.TrimSpace(baseTitle[:48])
	}

	label := sanitizeFilename(clipName)
	stamp := fmt.Sprintf("%s-%s", formatStamp(startSec), formatStamp(endSec))
	stem := fmt.Sprintf("%s [%s]", baseTitle, stamp)
	if label != "" {
		stem = fmt.Sprintf("%s - %s [%s]", baseTitle, label, stamp)
	}

	tryReserve := func(candidate string) bool {
		f, err := os.OpenFile(candidate, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return false
		}
		_ = f.Close()
		return true
	}

	candidate := filepath.Join(outputDir, stem+ext)
	if tryReserve(candidate) {
		return candidate, nil
	}
	for i := 2; i < 1000; i++ {
		next := filepath.Join(outputDir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if tryReserve(next) {
			return next, nil
		}
	}
	return "", fmt.Errorf("could not reserve unique filename for %s", stem)
}

func sanitizeFilename(s string) string {
	replacer := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "*", "", "?", "", "\"", "", "<", "", ">", "", "|", "")
	clean := strings.TrimSpace(replacer.Replace(s))
	return strings.Join(strings.Fields(clean), " ")
}

func formatStamp(sec float64) string {
	total := int(sec)
	if total < 0 {
		total = 0
	}
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%02d.%02d.%02d", h, m, s)
	}
	return fmt.Sprintf("%02d.%02d", m, s)
}

package queue

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/moinulmoin/cutclip/internal/core/captions"
	"github.com/moinulmoin/cutclip/internal/core/engine"
	"github.com/moinulmoin/cutclip/internal/core/logging"
	"github.com/moinulmoin/cutclip/internal/core/proc"
)

type ExportResult struct {
	OutputPath string
	SRTPath    string
}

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

// ExportClip cuts [start, end] from localFile into an atomic, collision-free output path,
// supporting Fast Cut, Precise Cut, 9:16/1:1 crop or blur-background reframing,
// export presets (MP4, Discord 10MB, GIF, MP3, ProRes), and optional burned-in / sidecar captions.
func (e *Exporter) ExportClip(
	ctx context.Context,
	localFile string,
	title string,
	clip ClipSpec,
	outputDir string,
	onProgress func(float64),
) (string, error) {
	res, err := e.ExportClipWithResult(ctx, localFile, title, clip, outputDir, onProgress)
	if err != nil {
		return "", err
	}
	return res.OutputPath, nil
}

func (e *Exporter) ExportClipWithResult(
	ctx context.Context,
	localFile string,
	title string,
	clip ClipSpec,
	outputDir string,
	onProgress func(float64),
) (ExportResult, error) {
	if clip.EndTime <= clip.StartTime {
		return ExportResult{}, fmt.Errorf("end time must be greater than start time")
	}
	ffmpegBin := e.engines.Path(engine.ToolFFmpeg)
	if ffmpegBin == "" {
		return ExportResult{}, fmt.Errorf("ffmpeg is not installed")
	}

	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return ExportResult{}, err
	}

	preset := clip.Preset
	if preset == "" {
		preset = PresetMP4
	}
	ext := presetExtension(preset)

	duration := clip.EndTime - clip.StartTime

	// Validate Discord 10 MB feasibility before reserving files or starting FFmpeg
	var discordVideoKbps, discordAudioKbps int
	if preset == PresetDiscord10M {
		var dErr error
		discordVideoKbps, discordAudioKbps, dErr = discordTargetBitrates(duration)
		if dErr != nil {
			return ExportResult{}, dErr
		}
	}

	finalPath, err := ReserveUniqueOutputPath(outputDir, title, clip.Name, clip.StartTime, clip.EndTime, ext)
	if err != nil {
		return ExportResult{}, fmt.Errorf("failed to reserve output filename: %w", err)
	}
	tmpPath := finalPath + ".tmp" + ext
	var srtFinalPath string
	var srtTmpPath string
	published := false
	defer func() {
		_ = os.Remove(tmpPath)
		if srtTmpPath != "" {
			_ = os.Remove(srtTmpPath)
		}
		if !published {
			_ = os.Remove(finalPath)
			if srtFinalPath != "" {
				_ = os.Remove(srtFinalPath)
			}
		}
	}()

	// Prepare sliced captions if requested and available
	var assPath string
	slicedCues := captions.SliceAndShift(clip.CaptionCues, clip.StartTime, clip.EndTime)
	if len(slicedCues) > 0 {
		if clip.BurnCaptions && preset != PresetAudioMP3 {
			tmpASS, aErr := os.CreateTemp("", "cutclip-sub-*.ass")
			if aErr == nil {
				assContent := captions.FormatCreatorASS(slicedCues, clip.AspectRatio == AspectVertical)
				_, _ = tmpASS.WriteString(assContent)
				_ = tmpASS.Close()
				assPath = tmpASS.Name()
				defer os.Remove(assPath)
			}
		}
		if clip.ExportSRT {
			reservedSRT, rErr := reserveUniqueCompanionPath(strings.TrimSuffix(finalPath, ext), ".srt")
			if rErr != nil {
				return ExportResult{}, fmt.Errorf("failed to reserve SRT filename: %w", rErr)
			}
			srtFinalPath = reservedSRT
			srtTmpPath = reservedSRT + ".tmp"
			if wErr := os.WriteFile(srtTmpPath, []byte(captions.FormatSRT(slicedCues)), 0o644); wErr != nil {
				return ExportResult{}, fmt.Errorf("failed to stage SRT captions: %w", wErr)
			}
		}
	}

	args, canFallbackSW := e.buildFFmpegArgs(localFile, tmpPath, duration, clip, preset, assPath, discordVideoKbps, discordAudioKbps)

	if err := e.runFFmpeg(ctx, ffmpegBin, args, duration, onProgress); err != nil {
		if canFallbackSW && ctx.Err() == nil {
			if e.logger != nil {
				e.logger.Warn("exporter", "hardware encode failed, retrying with libx264: %v", err)
			}
			fbArgs := e.buildSoftwareMP4Args(localFile, tmpPath, duration, clip, preset, assPath)
			if fbErr := e.runFFmpeg(ctx, ffmpegBin, fbArgs, duration, onProgress); fbErr != nil {
				return ExportResult{}, fbErr
			}
		} else {
			return ExportResult{}, err
		}
	}

	// Verify Discord 10 MB size cap and run one tighter adaptive retry if VBV overshot
	if preset == PresetDiscord10M {
		if st, sErr := os.Stat(tmpPath); sErr == nil && st.Size() > discordMaxBytes {
			scale := (float64(discordMaxBytes) / float64(st.Size())) * 0.85
			retryV := int(math.Floor(float64(discordVideoKbps) * scale))
			if retryV >= 48 && ctx.Err() == nil {
				if e.logger != nil {
					e.logger.Warn("exporter", "discord export %.2f MB exceeded 10 MB; retrying at %dkbps", float64(st.Size())/(1024*1024), retryV)
				}
				retryArgs, _ := e.buildFFmpegArgs(localFile, tmpPath, duration, clip, preset, assPath, retryV, discordAudioKbps)
				if rErr := e.runFFmpeg(ctx, ffmpegBin, retryArgs, duration, onProgress); rErr != nil {
					return ExportResult{}, rErr
				}
				st, sErr = os.Stat(tmpPath)
			}
			if sErr == nil && st.Size() > discordMaxBytes {
				return ExportResult{}, fmt.Errorf("discord export size (%.2f MB) exceeded 10 MB limit; shorten the clip or use Standard MP4", float64(st.Size())/(1024*1024))
			}
		}
	}

	if err := os.Rename(tmpPath, finalPath); err != nil {
		return ExportResult{}, fmt.Errorf("failed to publish exported clip: %w", err)
	}
	var srtPath string
	if srtTmpPath != "" && srtFinalPath != "" {
		if err := os.Rename(srtTmpPath, srtFinalPath); err != nil {
			_ = os.Remove(srtFinalPath)
			return ExportResult{}, fmt.Errorf("failed to publish SRT sidecar: %w", err)
		}
		srtPath = srtFinalPath
	}
	published = true
	if onProgress != nil {
		onProgress(100)
	}
	return ExportResult{OutputPath: finalPath, SRTPath: srtPath}, nil
}

func presetExtension(p ExportPreset) string {
	switch p {
	case PresetGIF:
		return ".gif"
	case PresetAudioMP3:
		return ".mp3"
	case PresetProRes:
		return ".mov"
	default:
		return ".mp4"
	}
}

func (e *Exporter) buildFFmpegArgs(localFile, tmpPath string, duration float64, clip ClipSpec, preset ExportPreset, assPath string, discordVideoKbps, discordAudioKbps int) ([]string, bool) {
	base := []string{
		"-y", "-hide_banner", "-loglevel", "error",
		"-progress", "pipe:1",
		"-ss", fmt.Sprintf("%.3f", clip.StartTime),
		"-i", localFile,
		"-t", fmt.Sprintf("%.3f", duration),
	}

	// 1. Audio-only MP3 preset
	if preset == PresetAudioMP3 {
		return append(base, "-vn", "-c:a", "libmp3lame", "-b:a", "320k", tmpPath), false
	}

	// 2. Animated GIF preset (high-quality palettegen/paletteuse, 15fps, 480px width, honors crop/cropOffset, blur_bg, split_lr)
	if preset == PresetGIF {
		filter := buildGIFFilter(clip.AspectRatio, clip.ReframeStyle, clip.CropOffset, assPath)
		return append(base, "-an", "-filter_complex", filter, "-map", "[gifout]", "-loop", "0", tmpPath), false
	}

	// 3. ProRes 422 LT editing preset
	if preset == PresetProRes {
		args := append(base, e.videoFilterArgs(clip.AspectRatio, clip.ReframeStyle, clip.CropOffset, assPath)...)
		args = append(args,
			"-c:v", "prores_ks", "-profile:v", "1", "-pix_fmt", "yuv422p10le",
			"-c:a", "pcm_s16le",
			tmpPath,
		)
		return args, false
	}

	// 4. Fast Cut (stream copy) — valid only for MP4 without reframing/captions/discord cap
	needsVideoFilter := (clip.AspectRatio != "" && clip.AspectRatio != AspectOriginal) || assPath != ""
	if preset == PresetMP4 && clip.Mode == ModeFastCut && !needsVideoFilter {
		return append(base,
			"-c", "copy",
			"-avoid_negative_ts", "make_zero",
			"-movflags", "+faststart",
			tmpPath,
		), false
	}

	// 5. Precise Cut MP4 or Discord 10MB auto-fit
	args := append(base, e.videoFilterArgs(clip.AspectRatio, clip.ReframeStyle, clip.CropOffset, assPath)...)
	if preset == PresetDiscord10M {
		vBitrateK := discordVideoKbps
		aBitrateK := discordAudioKbps
		if vBitrateK <= 0 {
			vBitrateK, aBitrateK, _ = discordTargetBitrates(duration)
		}
		if vBitrateK < 48 {
			vBitrateK = 48
		}
		if aBitrateK <= 0 {
			aBitrateK = 64
		}
		args = append(args,
			"-c:v", "libx264", "-preset", "veryfast",
			"-b:v", fmt.Sprintf("%dk", vBitrateK),
			"-maxrate", fmt.Sprintf("%dk", int(float64(vBitrateK)*1.08)),
			"-bufsize", fmt.Sprintf("%dk", vBitrateK*2),
			"-pix_fmt", "yuv420p",
			"-c:a", "aac", "-b:a", fmt.Sprintf("%dk", aBitrateK),
			"-movflags", "+faststart",
			tmpPath,
		)
		return args, false
	}

	vcodec, encArgs := e.selectVideoEncoder()
	args = append(args, "-c:v", vcodec)
	args = append(args, encArgs...)
	args = append(args,
		"-c:a", "aac", "-b:a", "192k",
		"-movflags", "+faststart",
		tmpPath,
	)
	return args, vcodec != "libx264"
}

func (e *Exporter) buildSoftwareMP4Args(localFile, tmpPath string, duration float64, clip ClipSpec, _ ExportPreset, assPath string) []string {
	args := []string{
		"-y", "-hide_banner", "-loglevel", "error",
		"-progress", "pipe:1",
		"-ss", fmt.Sprintf("%.3f", clip.StartTime),
		"-i", localFile,
		"-t", fmt.Sprintf("%.3f", duration),
	}
	args = append(args, e.videoFilterArgs(clip.AspectRatio, clip.ReframeStyle, clip.CropOffset, assPath)...)
	args = append(args,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "18", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "192k",
		"-movflags", "+faststart",
		tmpPath,
	)
	return args
}

// videoFilterArgs returns either -vf or -filter_complex (for blur_bg / split_lr) plus optional ASS subtitle burn-in.
func (e *Exporter) videoFilterArgs(aspect AspectRatio, style ReframeStyle, cropOffset float64, assPath string) []string {
	if style == ReframeBlurBG && (aspect == AspectVertical || aspect == AspectSquare) {
		outW, outH := 1080, 1920
		if aspect == AspectSquare {
			outW, outH = 1080, 1080
		}
		fgChain := fmt.Sprintf("[0:v]scale=%d:%d:force_original_aspect_ratio=decrease,scale=trunc(iw/2)*2:trunc(ih/2)*2[fg]", outW, outH)
		bgChain := fmt.Sprintf("[0:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,boxblur=24:12[bg]", outW, outH, outW, outH)
		overlay := "[bg][fg]overlay=(W-w)/2:(H-h)/2"
		if assPath != "" {
			overlay += ",ass=" + escapeFilterPath(assPath)
		}
		complex := fmt.Sprintf("%s;%s;%s[vout]", bgChain, fgChain, overlay)
		return []string{"-filter_complex", complex, "-map", "[vout]", "-map", "0:a?"}
	}

	if style == ReframeSplitLR && (aspect == AspectVertical || aspect == AspectSquare) {
		outW, halfH := 1080, 960
		if aspect == AspectSquare {
			outW, halfH = 1080, 540
		}
		topChain := fmt.Sprintf("[0:v]crop=trunc(iw/4)*2:trunc(ih/2)*2:0:0,scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d[top]", outW, halfH, outW, halfH)
		botChain := fmt.Sprintf("[0:v]crop=trunc(iw/4)*2:trunc(ih/2)*2:trunc(iw/4)*2:0,scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d[bot]", outW, halfH, outW, halfH)
		stack := "[top][bot]vstack=inputs=2"
		if assPath != "" {
			stack += ",ass=" + escapeFilterPath(assPath)
		}
		complex := fmt.Sprintf("%s;%s;%s[vout]", topChain, botChain, stack)
		return []string{"-filter_complex", complex, "-map", "[vout]", "-map", "0:a?"}
	}

	vf := buildVideoFilter(aspect, cropOffset)
	if assPath != "" {
		vf += ",ass=" + escapeFilterPath(assPath)
	}
	return []string{"-vf", vf}
}

const discordMaxBytes = 10 * 1024 * 1024

func buildGIFFilter(aspect AspectRatio, style ReframeStyle, cropOffset float64, assPath string) string {
	if style == ReframeBlurBG && (aspect == AspectVertical || aspect == AspectSquare) {
		outW, outH := 480, 854
		if aspect == AspectSquare {
			outW, outH = 480, 480
		}
		fgChain := fmt.Sprintf("[0:v]scale=%d:%d:force_original_aspect_ratio=decrease,scale=trunc(iw/2)*2:trunc(ih/2)*2[fg]", outW, outH)
		bgChain := fmt.Sprintf("[0:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,boxblur=16:8[bg]", outW, outH, outW, outH)
		overlay := "[bg][fg]overlay=(W-w)/2:(H-h)/2"
		if assPath != "" {
			overlay += ",ass=" + escapeFilterPath(assPath)
		}
		return fmt.Sprintf("%s;%s;%s,fps=15,split[s0][s1];[s0]palettegen=max_colors=128[p];[s1][p]paletteuse=dither=bayer[gifout]", bgChain, fgChain, overlay)
	}

	if style == ReframeSplitLR && (aspect == AspectVertical || aspect == AspectSquare) {
		outW, halfH := 480, 426
		if aspect == AspectSquare {
			outW, halfH = 480, 240
		}
		topChain := fmt.Sprintf("[0:v]crop=trunc(iw/4)*2:trunc(ih/2)*2:0:0,scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d[top]", outW, halfH, outW, halfH)
		botChain := fmt.Sprintf("[0:v]crop=trunc(iw/4)*2:trunc(ih/2)*2:trunc(iw/4)*2:0,scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d[bot]", outW, halfH, outW, halfH)
		stack := "[top][bot]vstack=inputs=2"
		if assPath != "" {
			stack += ",ass=" + escapeFilterPath(assPath)
		}
		return fmt.Sprintf("%s;%s;%s,fps=15,split[s0][s1];[s0]palettegen=max_colors=128[p];[s1][p]paletteuse=dither=bayer[gifout]", topChain, botChain, stack)
	}

	base := buildVideoFilter(aspect, cropOffset) + ",fps=15,scale='min(480,iw)':-2:flags=lanczos"
	if assPath != "" {
		base += ",ass=" + escapeFilterPath(assPath)
	}
	return fmt.Sprintf("[0:v]%s,split[s0][s1];[s0]palettegen=max_colors=128[p];[s1][p]paletteuse=dither=bayer[gifout]", base)
}

// discordTargetBitrates calculates video & audio bitrates targeting ~9.0 MiB total
// to stay safely under Discord's 10 MiB upload cap, returning an error if a clip is too long.
func discordTargetBitrates(durationSec float64) (videoKbps int, audioKbps int, err error) {
	if durationSec < 1 {
		durationSec = 1
	}
	// 9.0 MiB in decimal kbits (1000 bits/kb) for FFmpeg -b:v / -b:a units
	totalKbits := (9.0 * 1024.0 * 1024.0 * 8.0) / 1000.0
	totalKbps := totalKbits / durationSec

	audioKbps = 96
	switch {
	case totalKbps < 220:
		audioKbps = 48
	case totalKbps < 500:
		audioKbps = 64
	}

	vKbps := int(math.Floor(totalKbps)) - audioKbps
	if vKbps < 64 {
		return 0, 0, fmt.Errorf("clip duration (%.0fs) is too long to fit under Discord's 10 MB limit; shorten the clip or use Standard MP4", durationSec)
	}
	if vKbps > 6000 {
		vKbps = 6000
	}
	return vKbps, audioKbps, nil
}

// escapeFilterPath escapes file paths for FFmpeg libavfilter options (handles Windows C:\ paths too).
func escapeFilterPath(p string) string {
	p = filepath.ToSlash(p)
	p = strings.ReplaceAll(p, ":", `\:`)
	p = strings.ReplaceAll(p, "'", `\'`)
	p = strings.ReplaceAll(p, "[", `\[`)
	p = strings.ReplaceAll(p, "]", `\]`)
	return "'" + p + "'"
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
// and crops both landscape and ultra-tall portrait inputs accurately with customizable horizontal crop focus (-1..+1).
func buildVideoFilter(aspect AspectRatio, cropOffset float64) string {
	if cropOffset < -1 {
		cropOffset = -1
	} else if cropOffset > 1 {
		cropOffset = 1
	}
	// Map [-1, +1] -> [0.0, 1.0] where 0.0 = left edge, 0.5 = center, 1.0 = right edge
	xFrac := (cropOffset + 1.0) / 2.0
	switch aspect {
	case AspectVertical:
		return fmt.Sprintf("crop=trunc(min(iw\\,ih*9/16)/2)*2:trunc(min(ih\\,iw*16/9)/2)*2:trunc((iw-ow)*%.4f/2)*2:trunc((ih-oh)/2)*2,scale=trunc(iw/2)*2:trunc(ih/2)*2", xFrac)
	case AspectSquare:
		return fmt.Sprintf("crop=trunc(min(iw\\,ih)/2)*2:trunc(min(iw\\,ih)/2)*2:trunc((iw-ow)*%.4f/2)*2:trunc((ih-oh)/2)*2", xFrac)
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

// reserveUniqueCompanionPath atomically reserves a sidecar path (e.g. .srt) without overwriting existing files.
func reserveUniqueCompanionPath(baseWithoutExt, ext string) (string, error) {
	tryReserve := func(candidate string) bool {
		f, err := os.OpenFile(candidate, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return false
		}
		_ = f.Close()
		return true
	}
	candidate := baseWithoutExt + ext
	if tryReserve(candidate) {
		return candidate, nil
	}
	for i := 2; i < 1000; i++ {
		next := fmt.Sprintf("%s (%d)%s", baseWithoutExt, i, ext)
		if tryReserve(next) {
			return next, nil
		}
	}
	return "", fmt.Errorf("could not reserve unique sidecar path for %s%s", baseWithoutExt, ext)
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

package media

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/moinulmoin/cutclip/internal/core/engine"
	"github.com/moinulmoin/cutclip/internal/core/proc"
)

type PlaybackMode string

const (
	PlaybackDirect PlaybackMode = "direct"
	PlaybackRemux  PlaybackMode = "remux"
	PlaybackProxy  PlaybackMode = "proxy"
)

type ProbeInfo struct {
	FilePath     string       `json:"filePath"`
	FileName     string       `json:"fileName"`
	Duration     float64      `json:"duration"`
	Width        int          `json:"width"`
	Height       int          `json:"height"`
	FPS          float64      `json:"fps"`
	VideoCodec   string       `json:"videoCodec"`
	AudioCodec   string       `json:"audioCodec"`
	HasAudio     bool         `json:"hasAudio"`
	SizeBytes    int64        `json:"sizeBytes"`
	PlaybackMode PlaybackMode `json:"playbackMode"`
}

type ffprobeOutput struct {
	Format struct {
		Duration string `json:"duration"`
		Size     string `json:"size"`
	} `json:"format"`
	Streams []struct {
		CodecType    string `json:"codec_type"`
		CodecName    string `json:"codec_name"`
		Width        int    `json:"width"`
		Height       int    `json:"height"`
		AvgFrameRate string `json:"avg_frame_rate"`
		RFrameRate   string `json:"r_frame_rate"`
	} `json:"streams"`
}

// Probe runs ffprobe on a local media file and classifies the safest preview path for the host webview.
func Probe(ctx context.Context, engines *engine.Manager, filePath string) (*ProbeInfo, error) {
	ffprobeBin := engines.Path(engine.ToolFFprobe)
	if ffprobeBin == "" {
		return nil, fmt.Errorf("ffprobe is not installed yet")
	}

	tctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	cmd := exec.Command(ffprobeBin,
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		filePath,
	)
	cmd.Env = engines.Environment()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := proc.StartAndWait(tctx, cmd); err != nil {
		return nil, fmt.Errorf("ffprobe failed: %v (%s)", err, strings.TrimSpace(stderr.String()))
	}

	var raw ffprobeOutput
	if err := json.Unmarshal(stdout.Bytes(), &raw); err != nil {
		return nil, fmt.Errorf("failed to decode ffprobe output: %w", err)
	}

	info := &ProbeInfo{
		FilePath: filePath,
		FileName: filepath.Base(filePath),
	}
	info.Duration, _ = strconv.ParseFloat(raw.Format.Duration, 64)
	info.SizeBytes, _ = strconv.ParseInt(raw.Format.Size, 10, 64)

	for _, s := range raw.Streams {
		switch s.CodecType {
		case "video":
			if info.VideoCodec == "" {
				info.VideoCodec = strings.ToLower(s.CodecName)
				info.Width = s.Width
				info.Height = s.Height
				info.FPS = parseFrameRate(s.AvgFrameRate)
				if info.FPS <= 0 {
					info.FPS = parseFrameRate(s.RFrameRate)
				}
			}
		case "audio":
			if info.AudioCodec == "" {
				info.AudioCodec = strings.ToLower(s.CodecName)
				info.HasAudio = true
			}
		}
	}

	info.PlaybackMode = classifyPlayback(filePath, info.VideoCodec, info.AudioCodec)
	return info, nil
}

func classifyPlayback(filePath, vcodec, acodec string) PlaybackMode {
	ext := strings.ToLower(filepath.Ext(filePath))
	audioOK := acodec == "" || acodec == "aac" || acodec == "mp3" || acodec == "opus"

	// MP4/MOV with H.264 + web-safe audio plays natively on both WKWebView and WebView2
	if (ext == ".mp4" || ext == ".m4v" || ext == ".mov") && vcodec == "h264" && audioOK {
		return PlaybackDirect
	}

	// WebM VP9/VP8 plays directly in WebView2 and modern WKWebView
	if ext == ".webm" && (vcodec == "vp9" || vcodec == "vp8") && audioOK {
		return PlaybackDirect
	}

	// MKV with H.264/AAC cannot play natively in macOS WKWebView — fast lossless remux to MP4
	if ext == ".mkv" && vcodec == "h264" && audioOK {
		if runtime.GOOS == "darwin" {
			return PlaybackRemux
		}
		return PlaybackRemux
	}

	// HEVC on macOS Apple Silicon works directly in MP4/MOV; on Windows or exotic codecs (ProRes/DTS), use proxy
	if runtime.GOOS == "darwin" && (ext == ".mp4" || ext == ".mov") && vcodec == "hevc" && audioOK {
		return PlaybackDirect
	}

	return PlaybackProxy
}

func parseFrameRate(expr string) float64 {
	parts := strings.Split(expr, "/")
	if len(parts) == 2 {
		num, err1 := strconv.ParseFloat(parts[0], 64)
		den, err2 := strconv.ParseFloat(parts[1], 64)
		if err1 == nil && err2 == nil && den > 0 {
			return num / den
		}
	}
	v, _ := strconv.ParseFloat(expr, 64)
	return v
}

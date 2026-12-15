package queue

import (
	"time"

	"github.com/moinulmoin/cutclip/internal/core/captions"
)

type ExportMode string

const (
	ModeFastCut    ExportMode = "fast_cut"    // Keyframe-snapped stream copy (-c copy)
	ModePreciseCut ExportMode = "precise_cut" // Frame-accurate hardware/software re-encode
)

type AspectRatio string

const (
	AspectOriginal AspectRatio = "original"
	AspectVertical AspectRatio = "9:16"
	AspectSquare   AspectRatio = "1:1"
)

type ReframeStyle string

const (
	ReframeCrop    ReframeStyle = "crop"
	ReframeBlurBG  ReframeStyle = "blur_bg"
	ReframeSplitLR ReframeStyle = "split_lr" // Left half stacked on top, right half stacked on bottom
)

type ExportPreset string

const (
	PresetMP4        ExportPreset = "mp4"
	PresetDiscord10M ExportPreset = "discord_10mb"
	PresetGIF        ExportPreset = "gif"
	PresetAudioMP3   ExportPreset = "audio_mp3"
	PresetProRes     ExportPreset = "editing_prores"
)

type JobStatus string

const (
	StatusQueued      JobStatus = "queued"
	StatusPaused      JobStatus = "paused_cooldown"
	StatusDownloading JobStatus = "downloading"
	StatusExporting   JobStatus = "exporting"
	StatusDone        JobStatus = "done"
	StatusFailed      JobStatus = "failed"
	StatusCanceled    JobStatus = "canceled"
)

type ClipSpec struct {
	Name         string         `json:"name"`
	StartTime    float64        `json:"startTime"`
	EndTime      float64        `json:"endTime"`
	Mode         ExportMode     `json:"mode"`
	AspectRatio  AspectRatio    `json:"aspectRatio"`
	ReframeStyle ReframeStyle   `json:"reframeStyle,omitempty"` // "crop", "blur_bg", or "split_lr"
	CropOffset   float64        `json:"cropOffset,omitempty"`   // -1.0 (left) to 0.0 (center) to +1.0 (right) for crop focus
	Preset       ExportPreset   `json:"preset,omitempty"`       // "mp4", "discord_10mb", "gif", "audio_mp3", "editing_prores"
	Quality      string         `json:"quality"`                // e.g. "2160", "1080", "720"
	BurnCaptions bool           `json:"burnCaptions,omitempty"`
	ExportSRT    bool           `json:"exportSrt,omitempty"`
	CaptionCues  []captions.Cue `json:"captionCues,omitempty"`
}

type ExportJob struct {
	ID         string    `json:"id"`
	SourceType string    `json:"sourceType"` // "local" or "remote"
	SourcePath string    `json:"sourcePath"` // local path or remote URL
	VideoID    string    `json:"videoId,omitempty"`
	Title      string    `json:"title"`
	Clip       ClipSpec  `json:"clip"`
	OutputDir  string    `json:"outputDir"`
	OutputPath string    `json:"outputPath,omitempty"`
	SRTPath    string    `json:"srtPath,omitempty"`
	Status     JobStatus `json:"status"`
	Progress   float64   `json:"progress"`
	Error      string    `json:"error,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

package queue

import "time"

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

type JobStatus string

const (
	StatusQueued    JobStatus = "queued"
	StatusPaused    JobStatus = "paused_cooldown"
	StatusDownloading JobStatus = "downloading"
	StatusExporting JobStatus = "exporting"
	StatusDone      JobStatus = "done"
	StatusFailed    JobStatus = "failed"
	StatusCanceled  JobStatus = "canceled"
)

type ClipSpec struct {
	Name        string      `json:"name"`
	StartTime   float64     `json:"startTime"`
	EndTime     float64     `json:"endTime"`
	Mode        ExportMode  `json:"mode"`
	AspectRatio AspectRatio `json:"aspectRatio"`
	Quality     string      `json:"quality"` // e.g. "1080", "720", "best"
}

type ExportJob struct {
	ID         string      `json:"id"`
	SourceType string      `json:"sourceType"` // "local" or "remote"
	SourcePath string      `json:"sourcePath"` // local path or remote URL
	VideoID    string      `json:"videoId,omitempty"`
	Title      string      `json:"title"`
	Clip       ClipSpec    `json:"clip"`
	OutputDir  string      `json:"outputDir"`
	OutputPath string      `json:"outputPath,omitempty"`
	Status     JobStatus   `json:"status"`
	Progress   float64     `json:"progress"`
	Error      string      `json:"error,omitempty"`
	CreatedAt  time.Time   `json:"createdAt"`
	UpdatedAt  time.Time   `json:"updatedAt"`
}

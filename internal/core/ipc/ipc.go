package ipc

import (
	"context"
	"errors"
	"time"

	"github.com/moinulmoin/cutclip/internal/core/queue"
)

const (
	defaultCallTimeout = 55 * time.Second
	maxRequestBytes    = 4 << 20 // 4 MiB cap on IPC payloads
)

// ErrAlreadyListening is returned by Listen when another live CutClip GUI instance
// already owns the local IPC endpoint.
var ErrAlreadyListening = errors.New("another CutClip instance is already listening on IPC")

type TimelineSyncPayload struct {
	Source     string           `json:"source"`
	SourceType string           `json:"sourceType"` // "local" or "remote"
	Clips      []queue.ClipSpec `json:"clips"`
}

type Request struct {
	Method    string               `json:"method"` // "ping", "set_timeline_clips", "enqueue_clips", "queue_status"
	Payload   *TimelineSyncPayload `json:"payload,omitempty"`
	OutputDir string               `json:"outputDir,omitempty"`
	TimeoutMs int                  `json:"timeoutMs,omitempty"`
}

type Response struct {
	OK      bool              `json:"ok"`
	Message string            `json:"message,omitempty"`
	Jobs    []queue.ExportJob `json:"jobs,omitempty"`
}

// Handler processes IPC requests inside the running CutClip GUI instance.
type Handler func(ctx context.Context, req Request) Response

func effectiveCallTimeout(ctx context.Context) time.Duration {
	timeout := defaultCallTimeout
	if dl, ok := ctx.Deadline(); ok {
		if rem := time.Until(dl); rem > 0 && rem < timeout {
			timeout = rem
		}
	}
	if timeout < time.Second {
		timeout = time.Second
	}
	return timeout
}

func serverRequestTimeout(timeoutMs int) time.Duration {
	if timeoutMs <= 0 {
		return defaultCallTimeout
	}
	d := time.Duration(timeoutMs) * time.Millisecond
	if d > 2*time.Minute {
		return 2 * time.Minute
	}
	return d
}

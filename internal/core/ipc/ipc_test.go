package ipc

import (
	"context"
	"errors"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/moinulmoin/cutclip/internal/core/queue"
)

func TestIPCRoundTrip(t *testing.T) {
	// Keep temp directory short so Unix domain socket paths stay well under macOS's 104-byte sun_path limit.
	dir, err := os.MkdirTemp("", "ccipc-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	var (
		mu       sync.Mutex
		received Request
	)
	srv, err := Listen(dir, func(ctx context.Context, req Request) Response {
		mu.Lock()
		received = req
		mu.Unlock()
		switch req.Method {
		case "ping":
			return Response{OK: true, Message: "pong"}
		case "set_timeline_clips":
			if req.Payload == nil || len(req.Payload.Clips) == 0 {
				return Response{OK: false, Message: "no clips"}
			}
			return Response{OK: true, Message: "synced"}
		default:
			return Response{OK: false, Message: "unknown"}
		}
	})
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	if runtime.GOOS != "windows" {
		info, err := os.Stat(SocketPath(dir))
		if err != nil {
			t.Fatalf("stat socket: %v", err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Fatalf("expected socket mode 0600, got %#o", mode)
		}
	}

	// Second instance must not hijack or disconnect the primary listener
	if _, err := Listen(dir, func(ctx context.Context, req Request) Response { return Response{OK: true} }); !errors.Is(err, ErrAlreadyListening) {
		t.Fatalf("expected ErrAlreadyListening for second instance, got %v", err)
	}

	ctx := context.Background()
	pingResp, err := Call(ctx, dir, Request{Method: "ping"})
	if err != nil {
		t.Fatalf("Call(ping): %v", err)
	}
	if !pingResp.OK || pingResp.Message != "pong" {
		t.Fatalf("unexpected ping response: %+v", pingResp)
	}

	syncResp, err := Call(ctx, dir, Request{
		Method: "set_timeline_clips",
		Payload: &TimelineSyncPayload{
			Source:     "/tmp/demo.mp4",
			SourceType: "local",
			Clips: []queue.ClipSpec{
				{Name: "Hook", StartTime: 5, EndTime: 20, Mode: queue.ModePreciseCut},
			},
		},
	})
	if err != nil {
		t.Fatalf("Call(set_timeline_clips): %v", err)
	}
	mu.Lock()
	got := received
	mu.Unlock()
	if !syncResp.OK || got.Payload == nil || len(got.Payload.Clips) != 1 || got.Payload.Clips[0].Name != "Hook" {
		t.Fatalf("unexpected sync result: resp=%+v received=%+v", syncResp, got)
	}

	if err := srv.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := Call(ctx, dir, Request{Method: "ping"}); err == nil {
		t.Fatal("expected Call after Close to fail")
	}
}

func TestIPCCancelPropagatesToHandler(t *testing.T) {
	dir, err := os.MkdirTemp("", "ccipc-cancel-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	handlerCanceled := make(chan struct{}, 1)
	srv, err := Listen(dir, func(ctx context.Context, req Request) Response {
		select {
		case <-ctx.Done():
			handlerCanceled <- struct{}{}
			return Response{OK: false, Message: "canceled"}
		case <-time.After(5 * time.Second):
			return Response{OK: true}
		}
	})
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := Call(ctx, dir, Request{Method: "ping"}); err == nil {
		t.Fatal("expected timed-out Call to fail")
	}

	select {
	case <-handlerCanceled:
	case <-time.After(2 * time.Second):
		t.Fatal("expected server handler context to cancel promptly when IPC client disconnected")
	}
}

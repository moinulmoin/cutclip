package media

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/moinulmoin/cutclip/internal/core/engine"
)

func TestMediaServerAuthAndRangeSecurity(t *testing.T) {
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.mp4")
	if err := os.WriteFile(sample, []byte("0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}

	eng := engine.NewManager(filepath.Join(dir, "bin"), nil)
	srv, err := NewServer(eng, filepath.Join(dir, "cache"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close(context.Background())

	// Register synthetic item directly to test HTTP layer without ffprobe
	srv.mu.Lock()
	srv.registry["test123"] = &RegisteredMedia{
		ID:           "test123",
		SourcePath:   sample,
		PlaybackPath: sample,
		Probe:        &ProbeInfo{Duration: 5},
	}
	srv.mu.Unlock()

	// 1. Missing token -> 401
	resp, err := http.Get(srv.BaseURL() + "/media/test123/stream")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}

	// 2. Foreign Origin -> 403
	req, _ := http.NewRequest(http.MethodGet, srv.StreamURL("test123"), nil)
	req.Header.Set("Origin", "https://evil.example")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for foreign origin, got %d", resp.StatusCode)
	}

	// 2b. Lookalike Origin -> 403
	req, _ = http.NewRequest(http.MethodGet, srv.StreamURL("test123"), nil)
	req.Header.Set("Origin", "http://wails.localhost.attacker.example")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for lookalike origin, got %d", resp.StatusCode)
	}

	// 3. Valid token + Range request -> 206 Partial Content
	req, _ = http.NewRequest(http.MethodGet, srv.StreamURL("test123"), nil)
	req.Header.Set("Range", "bytes=0-3")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206 for Range request, got %d", resp.StatusCode)
	}
}

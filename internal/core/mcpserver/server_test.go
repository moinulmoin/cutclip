package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/moinulmoin/cutclip/internal/core/engine"
	"github.com/moinulmoin/cutclip/internal/core/license"
	"github.com/moinulmoin/cutclip/internal/core/paths"
	"github.com/moinulmoin/cutclip/internal/core/ytdlp"
)

func TestMCPProGatingLiveReloadAndCaptionValidation(t *testing.T) {
	root := t.TempDir()
	dirs := paths.AppDirs{
		DataDir:    filepath.Join(root, "data"),
		CacheDir:   filepath.Join(root, "cache"),
		BinDir:     filepath.Join(root, "bin"),
		LogsDir:    filepath.Join(root, "logs"),
		ExportsDir: filepath.Join(root, "exports"),
	}
	for _, d := range []string{dirs.DataDir, dirs.CacheDir, dirs.BinDir, dirs.LogsDir, dirs.ExportsDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	eng := engine.NewManager(dirs.BinDir, nil)
	cooldown := ytdlp.NewCooldownTracker(dirs.DataDir, nil)
	ytdlpSvc := ytdlp.NewService(eng, cooldown, dirs.CacheDir, nil)
	licenseMgr := license.NewManager(dirs.DataDir, "org-test", "", nil)

	srv := newServer(dirs, "2.0.0-test", eng, cooldown, ytdlpSvc, nil, licenseMgr, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	t1, t2 := mcp.NewInMemoryTransports()
	srvSession, err := srv.Connect(ctx, t1, nil)
	if err != nil {
		t.Fatalf("srv.Connect: %v", err)
	}
	defer srvSession.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	cliSession, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client.Connect: %v", err)
	}
	defer cliSession.Close()

	// 1. Free user: find_highlights and get_transcript must be gated by Pro
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"find_highlights", map[string]any{"source": "/tmp/nonexistent.mp4"}},
		{"get_transcript", map[string]any{"url": "https://www.youtube.com/watch?v=dQw4w9WgXcQ"}},
		{"set_timeline_clips", map[string]any{"source": "/tmp/nonexistent.mp4", "clips": []map[string]any{{"name": "A", "start_time": 0, "end_time": 5}}}},
	} {
		res, err := cliSession.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if err != nil {
			t.Fatalf("CallTool(%s) transport error: %v", tc.tool, err)
		}
		if !res.IsError || !strings.Contains(firstText(res), "CutClip Pro") {
			t.Fatalf("expected Pro gate error for %s while free, got isError=%v text=%q", tc.tool, res.IsError, firstText(res))
		}
	}

	// 2. Simulate GUI activating Pro while MCP server is STILL running (no restart!)
	licPath := filepath.Join(dirs.DataDir, "license.json")
	licJSON, _ := json.Marshal(map[string]any{
		"licenseKey":      "CUTCLIP-TEST-1234-5678",
		"activationId":    "act-123",
		"lastValidatedAt": time.Now().UTC(),
	})
	if err := os.WriteFile(licPath, licJSON, 0o600); err != nil {
		t.Fatal(err)
	}

	// Create a dummy local video file & .srt file to verify caption validation now passes Pro gate
	dummyVideo := filepath.Join(root, "sample.mp4")
	if err := os.WriteFile(dummyVideo, []byte("not-a-real-mp4"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Request burn_captions on local video WITHOUT subtitle_path -> must fail explicitly (not silently drop captions!)
	resNoSub, err := cliSession.CallTool(ctx, &mcp.CallToolParams{
		Name: "export_clips",
		Arguments: map[string]any{
			"source": dummyVideo,
			"clips": []map[string]any{
				{"name": "Hook", "start_time": 0, "end_time": 5, "burn_captions": true},
			},
		},
	})
	if err != nil {
		t.Fatalf("CallTool(export_clips) transport err: %v", err)
	}
	if !resNoSub.IsError || !strings.Contains(firstText(resNoSub), "subtitle_path") {
		t.Fatalf("expected explicit subtitle_path error after live Pro activation, got isError=%v text=%q", resNoSub.IsError, firstText(resNoSub))
	}

	// 3. Simulate GUI deactivating/revoking Pro while MCP server is STILL running -> must re-gate immediately!
	if err := os.Remove(licPath); err != nil {
		t.Fatal(err)
	}
	resRevoked, err := cliSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      "find_highlights",
		Arguments: map[string]any{"source": dummyVideo},
	})
	if err != nil {
		t.Fatalf("CallTool(find_highlights) transport err: %v", err)
	}
	if !resRevoked.IsError || !strings.Contains(firstText(resRevoked), "CutClip Pro") {
		t.Fatalf("expected immediate Pro gate after revocation, got isError=%v text=%q", resRevoked.IsError, firstText(resRevoked))
	}
}

func firstText(res *mcp.CallToolResult) string {
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			return tc.Text
		}
	}
	return ""
}

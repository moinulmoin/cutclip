package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	if CompareSemver("2.0.1", "2.0.0") != 1 {
		t.Fatal("expected 2.0.1 > 2.0.0")
	}
	if CompareSemver("2.0.0", "2.0.0") != 0 {
		t.Fatal("expected 2.0.0 == 2.0.0")
	}
	if CompareSemver("1.1.2", "2.0.0") != -1 {
		t.Fatal("expected 1.1.2 < 2.0.0")
	}
	if CompareSemver("2.10.0", "2.2.9") != 1 {
		t.Fatal("expected 2.10.0 > 2.2.9")
	}
	if CompareSemver("2.1.0", "2.1.0-rc.1") != 1 {
		t.Fatal("expected stable 2.1.0 > prerelease 2.1.0-rc.1")
	}
	if CompareSemver("2.1.0-rc.1", "2.1.0") != -1 {
		t.Fatal("expected prerelease 2.1.0-rc.1 < stable 2.1.0")
	}
}

func TestCheckLatestAndAllowedURLValidation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v2.1.0",
			"html_url": "https://github.com/moinulmoin/cutclip/releases/tag/v2.1.0",
			"body":     "New release notes",
			"assets": []map[string]any{
				{
					"name":                 "CutClip-2.1.0-macos-universal.dmg",
					"browser_download_url": "https://github.com/moinulmoin/cutclip/releases/download/v2.1.0/CutClip-2.1.0-macos-universal.dmg",
				},
				{
					"name":                 "CutClip-2.1.0-windows-amd64-setup.exe",
					"browser_download_url": "https://github.com/moinulmoin/cutclip/releases/download/v2.1.0/CutClip-2.1.0-windows-amd64-setup.exe",
				},
			},
		})
	}))
	defer srv.Close()

	info, err := CheckLatest(context.Background(), "2.0.0", srv.URL)
	if err != nil {
		t.Fatalf("CheckLatest: %v", err)
	}
	if !info.Available || info.LatestVersion != "2.1.0" || info.DownloadURL == "" {
		t.Fatalf("unexpected update info: %+v", info)
	}
	if IsAllowedReleaseURL("https://evil.example/cutclip.dmg") {
		t.Fatal("must reject untrusted update URL")
	}
	if IsAllowedReleaseURL("https://github.com/moinulmoin/cutclip/../../other/project/releases/tag/v9.9.9") {
		t.Fatal("must reject path-traversal GitHub URL")
	}
	if IsAllowedReleaseURL("https://github.com/moinulmoin/cutclip/issues/1") {
		t.Fatal("must reject non-release repo URL")
	}
	if !IsAllowedReleaseURL("https://github.com/moinulmoin/cutclip/releases/tag/v2.1.0") {
		t.Fatal("must accept official GitHub release URL")
	}
}

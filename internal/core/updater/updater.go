package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultLatestReleaseAPI = "https://api.github.com/repos/moinulmoin/cutclip/releases/latest"
	AllowedRepoPrefix       = "https://github.com/moinulmoin/cutclip/"
)

type Info struct {
	Available      bool   `json:"available"`
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	ReleaseURL     string `json:"releaseUrl,omitempty"`
	DownloadURL    string `json:"downloadUrl,omitempty"`
	Notes          string `json:"notes,omitempty"`
}

type ghRelease struct {
	TagName    string    `json:"tag_name"`
	Draft      bool      `json:"draft"`
	Prerelease bool      `json:"prerelease"`
	HTMLURL    string    `json:"html_url"`
	Body       string    `json:"body"`
	Assets     []ghAsset `json:"assets"`
}

type ghAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// CheckLatest queries GitHub Releases and reports whether a newer stable version is available.
func CheckLatest(ctx context.Context, currentVersion, apiURL string) (Info, error) {
	if apiURL == "" {
		apiURL = DefaultLatestReleaseAPI
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return Info{CurrentVersion: currentVersion}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "CutClip/"+currentVersion)

	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return Info{CurrentVersion: currentVersion}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Info{CurrentVersion: currentVersion}, fmt.Errorf("update check returned HTTP %d", resp.StatusCode)
	}

	var rel ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return Info{CurrentVersion: currentVersion}, err
	}
	if rel.Draft || rel.Prerelease || rel.TagName == "" {
		return Info{Available: false, CurrentVersion: currentVersion, LatestVersion: currentVersion}, nil
	}

	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	cur := strings.TrimPrefix(strings.TrimSpace(currentVersion), "v")
	newer := CompareSemver(latest, cur) > 0

	downloadURL := pickAssetForOS(rel.Assets, runtime.GOOS)
	if downloadURL == "" {
		downloadURL = rel.HTMLURL
	}

	// Only expose verified GitHub repo URLs
	if !IsAllowedReleaseURL(rel.HTMLURL) {
		rel.HTMLURL = ""
	}
	if !IsAllowedReleaseURL(downloadURL) {
		downloadURL = rel.HTMLURL
	}

	return Info{
		Available:      newer,
		CurrentVersion: cur,
		LatestVersion:  latest,
		ReleaseURL:     rel.HTMLURL,
		DownloadURL:    downloadURL,
		Notes:          strings.TrimSpace(rel.Body),
	}, nil
}

// IsAllowedReleaseURL ensures we only open official CutClip GitHub Release links,
// rejecting path traversal, userinfo, or non-release paths.
func IsAllowedReleaseURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if strings.Contains(trimmed, "\\") {
		return false
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.User != nil {
		return false
	}
	if strings.Contains(u.EscapedPath(), "..") || strings.Contains(u.Path, "..") {
		return false
	}
	cleanPath := path.Clean(u.Path)
	return strings.HasPrefix(cleanPath, "/moinulmoin/cutclip/releases/")
}

func pickAssetForOS(assets []ghAsset, goos string) string {
	for _, a := range assets {
		low := strings.ToLower(a.Name)
		switch goos {
		case "darwin":
			if strings.HasSuffix(low, ".dmg") {
				return a.BrowserDownloadURL
			}
		case "windows":
			if strings.HasSuffix(low, ".exe") && (strings.Contains(low, "setup") || strings.Contains(low, "installer")) {
				return a.BrowserDownloadURL
			}
		}
	}
	return ""
}

// CompareSemver returns 1 if a > b, -1 if a < b, 0 if equal.
// A stable release (no prerelease suffix) ranks higher than a prerelease of the same X.Y.Z.
func CompareSemver(a, b string) int {
	pa, preA := parseSemver(a)
	pb, preB := parseSemver(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	switch {
	case !preA && preB:
		return 1
	case preA && !preB:
		return -1
	default:
		return 0
	}
}

func parseSemver(v string) ([3]int, bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.Index(v, "+"); idx >= 0 {
		v = v[:idx]
	}
	hasPre := false
	if idx := strings.Index(v, "-"); idx >= 0 {
		hasPre = true
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		if n, err := strconv.Atoi(parts[i]); err == nil && n >= 0 {
			out[i] = n
		}
	}
	return out, hasPre
}

package engine

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/moinulmoin/cutclip/internal/core/logging"
	"github.com/moinulmoin/cutclip/internal/core/proc"
)

type ToolStatus struct {
	Name      ToolName `json:"name"`
	Installed bool     `json:"installed"`
	Path      string   `json:"path"`
	Version   string   `json:"version"`
}

type Status struct {
	Ready  bool         `json:"ready"`
	BinDir string       `json:"binDir"`
	Tools  []ToolStatus `json:"tools"`
}

type Progress struct {
	Percent float64 `json:"percent"`
	Message string  `json:"message"`
	Tool    string  `json:"tool"`
}

// Manager handles verified installation, rollback, and discovery of ffmpeg, ffprobe, yt-dlp, and deno.
type Manager struct {
	mu         sync.RWMutex
	binDir     string
	logger     *logging.Logger
	httpClient *http.Client
	paths      map[ToolName]string
}

func NewManager(binDir string, logger *logging.Logger) *Manager {
	m := &Manager{
		binDir:     binDir,
		logger:     logger,
		httpClient: &http.Client{Timeout: 10 * time.Minute},
		paths:      make(map[ToolName]string),
	}
	m.Refresh()
	return m
}

func (m *Manager) BinDir() string {
	return m.binDir
}

// Refresh scans managed AppData binDir first, then PATH fallback for any missing tools.
func (m *Manager) Refresh() Status {
	m.mu.Lock()
	defer m.mu.Unlock()

	allTools := []ToolName{ToolFFmpeg, ToolFFprobe, ToolYtDlp, ToolDeno}
	statuses := make([]ToolStatus, 0, len(allTools))
	ready := true

	for _, tool := range allTools {
		managedPath := filepath.Join(m.binDir, BinaryFilename(tool))
		resolved := ""
		if info, err := os.Stat(managedPath); err == nil && !info.IsDir() {
			resolved = managedPath
		} else if sysPath, err := exec.LookPath(BinaryFilename(tool)); err == nil {
			resolved = sysPath
		}

		if resolved != "" {
			m.paths[tool] = resolved
			statuses = append(statuses, ToolStatus{
				Name:      tool,
				Installed: true,
				Path:      resolved,
			})
		} else {
			delete(m.paths, tool)
			ready = false
			statuses = append(statuses, ToolStatus{
				Name:      tool,
				Installed: false,
			})
		}
	}

	return Status{
		Ready:  ready,
		BinDir: m.binDir,
		Tools:  statuses,
	}
}

func (m *Manager) Path(tool ToolName) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.paths[tool]
}

// Environment returns a safe process environment with CutClip's binDir prepended to PATH.
func (m *Manager) Environment() []string {
	sep := ":"
	if runtime.GOOS == "windows" {
		sep = ";"
	}
	curPath := os.Getenv("PATH")
	newPath := m.binDir
	if curPath != "" {
		newPath = m.binDir + sep + curPath
	}

	env := make([]string, 0, len(os.Environ())+1)
	replaced := false
	for _, kv := range os.Environ() {
		if strings.HasPrefix(strings.ToUpper(kv), "PATH=") {
			env = append(env, "PATH="+newPath)
			replaced = true
			continue
		}
		env = append(env, kv)
	}
	if !replaced {
		env = append(env, "PATH="+newPath)
	}
	return env
}

// InstallAll downloads, SHA-256 verifies, smoke-tests, and atomically activates all pinned engines.
func (m *Manager) InstallAll(ctx context.Context, onProgress func(Progress)) error {
	if err := os.MkdirAll(m.binDir, 0o755); err != nil {
		return err
	}
	artifacts := PinnedManifest(runtime.GOOS, runtime.GOARCH)
	if len(artifacts) == 0 {
		return fmt.Errorf("no pinned engine manifest for %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	emit := func(pct float64, tool, msg string) {
		if onProgress != nil {
			onProgress(Progress{Percent: pct, Tool: tool, Message: msg})
		}
	}

	total := float64(len(artifacts))
	for i, art := range artifacts {
		basePct := (float64(i) / total) * 100.0
		stepSpan := 100.0 / total
		emit(basePct+2, string(art.Name), fmt.Sprintf("Downloading %s %s...", art.Name, art.Version))

		if err := m.installArtifact(ctx, art, func(frac float64) {
			emit(basePct+frac*stepSpan*0.75, string(art.Name), fmt.Sprintf("Downloading %s %s (%d%%)...", art.Name, art.Version, int(frac*100)))
		}); err != nil {
			return fmt.Errorf("%s setup failed: %w", art.Name, err)
		}

		emit(basePct+stepSpan*0.85, string(art.Name), fmt.Sprintf("Verifying %s...", art.Name))
	}

	m.Refresh()
	emit(100, "", "All engines verified and ready!")
	return nil
}

func (m *Manager) installArtifact(ctx context.Context, art Artifact, onDownload func(float64)) error {
	stageDir, err := os.MkdirTemp(m.binDir, ".stage-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stageDir)

	downloadPath := filepath.Join(stageDir, "download.bin")
	if err := m.downloadAndVerify(ctx, art.URL, downloadPath, art.SHA256, onDownload); err != nil {
		return err
	}

	var stagedBins []string
	if art.IsZip {
		stagedBins, err = extractZipBinaries(downloadPath, stageDir, art.ExtractBin)
		if err != nil {
			return err
		}
	} else {
		binPath := filepath.Join(stageDir, BinaryFilename(art.Name))
		if err := os.Rename(downloadPath, binPath); err != nil {
			return err
		}
		stagedBins = []string{binPath}
	}

	// Prepare, strip quarantine, smoke-test, then atomically activate with rollback
	for _, binPath := range stagedBins {
		if runtime.GOOS != "windows" {
			if err := os.Chmod(binPath, 0o755); err != nil {
				return err
			}
		}
		if runtime.GOOS == "darwin" {
			_ = exec.Command("/usr/bin/xattr", "-d", "com.apple.quarantine", binPath).Run()
		}

		toolName := ToolName(strings.TrimSuffix(filepath.Base(binPath), ".exe"))
		if err := m.smokeTest(ctx, toolName, binPath); err != nil {
			if runtime.GOOS == "windows" {
				if _, statErr := os.Stat(binPath); os.IsNotExist(statErr) {
					return fmt.Errorf("%s was removed by antivirus/Windows Defender after verified download; allow CutClip's bin folder in Windows Security", toolName)
				}
			}
			return fmt.Errorf("smoke test failed for %s: %w", toolName, err)
		}

		destPath := filepath.Join(m.binDir, filepath.Base(binPath))
		backupPath := destPath + ".prev"
		hadPrev := false
		if _, err := os.Stat(destPath); err == nil {
			_ = os.Remove(backupPath)
			if err := os.Rename(destPath, backupPath); err == nil {
				hadPrev = true
			}
		}

		if err := os.Rename(binPath, destPath); err != nil {
			if hadPrev {
				_ = os.Rename(backupPath, destPath)
			}
			return fmt.Errorf("failed to activate %s: %w", toolName, err)
		}

		if m.logger != nil {
			m.logger.Info("engine", "activated %s (%s) at %s", toolName, art.Version, destPath)
		}
	}

	return nil
}

func (m *Manager) downloadAndVerify(ctx context.Context, rawURL, destPath, expectedSHA256 string, onProgress func(float64)) error {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if attempt > 1 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * 2 * time.Second):
			}
		}

		err := m.downloadOnce(ctx, rawURL, destPath, expectedSHA256, onProgress)
		if err == nil {
			return nil
		}
		lastErr = err
		if m.logger != nil {
			m.logger.Warn("engine", "download attempt %d/3 failed: %v", attempt, err)
		}
	}
	return lastErr
}

func (m *Manager) downloadOnce(ctx context.Context, rawURL, destPath, expectedSHA256 string, onProgress func(float64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "CutClip/2.0")

	resp, err := m.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d from download mirror", resp.StatusCode)
	}

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer out.Close()

	hasher := sha256.New()
	total := resp.ContentLength
	var written int64
	buf := make([]byte, 64*1024)

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := out.Write(buf[:n]); wErr != nil {
				return wErr
			}
			_, _ = hasher.Write(buf[:n])
			written += int64(n)
			if total > 0 && onProgress != nil {
				onProgress(float64(written) / float64(total))
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}

	if err := out.Sync(); err != nil {
		return err
	}

	if expectedSHA256 == "" {
		return fmt.Errorf("refusing to install unverified artifact without pinned SHA-256")
	}

	actual := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(actual, expectedSHA256) {
		return fmt.Errorf("SHA-256 mismatch: expected %s, got %s", expectedSHA256, actual)
	}
	return nil
}

func (m *Manager) smokeTest(ctx context.Context, tool ToolName, binPath string) error {
	tctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	flag := "--version"
	if tool == ToolFFmpeg || tool == ToolFFprobe {
		flag = "-version"
	}

	cmd := exec.Command(binPath, flag)
	cmd.Env = m.Environment()
	if err := proc.StartAndWait(tctx, cmd); err != nil {
		return err
	}
	return nil
}

func extractZipBinaries(zipPath, destDir string, targets []string) ([]string, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	wanted := make(map[string]bool, len(targets))
	for _, t := range targets {
		wanted[strings.ToLower(t)] = true
	}

	found := make([]string, 0, len(targets))
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := filepath.Base(f.Name)
		if !wanted[strings.ToLower(base)] {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		outPath := filepath.Join(destDir, base)
		out, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			rc.Close()
			return nil, err
		}
		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		rc.Close()
		if copyErr != nil {
			return nil, copyErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		found = append(found, outPath)
		delete(wanted, strings.ToLower(base))
	}

	if len(wanted) > 0 {
		missing := make([]string, 0, len(wanted))
		for k := range wanted {
			missing = append(missing, k)
		}
		return nil, fmt.Errorf("missing expected binaries in archive: %s", strings.Join(missing, ", "))
	}
	return found, nil
}

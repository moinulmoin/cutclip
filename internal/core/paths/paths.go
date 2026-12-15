package paths

import (
	"os"
	"path/filepath"
	"runtime"
)

// AppDirs holds all OS-appropriate directories used by CutClip v2.
type AppDirs struct {
	DataDir    string
	BinDir     string
	CacheDir   string
	LogsDir    string
	ExportsDir string
}

// Resolve computes and ensures all CutClip v2 directories exist.
func Resolve() (AppDirs, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return AppDirs{}, err
	}

	var dataDir, logsDir, exportsDir string
	switch runtime.GOOS {
	case "darwin":
		dataDir = filepath.Join(home, "Library", "Application Support", "CutClip")
		logsDir = filepath.Join(home, "Library", "Logs", "CutClip")
		exportsDir = filepath.Join(home, "Movies", "CutClip")
	case "windows":
		localAppData := os.Getenv("LOCALAPPDATA")
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		dataDir = filepath.Join(localAppData, "CutClip")
		logsDir = filepath.Join(dataDir, "logs")
		exportsDir = filepath.Join(home, "Videos", "CutClip")
	default:
		configHome := os.Getenv("XDG_DATA_HOME")
		if configHome == "" {
			configHome = filepath.Join(home, ".local", "share")
		}
		dataDir = filepath.Join(configHome, "CutClip")
		logsDir = filepath.Join(dataDir, "logs")
		exportsDir = filepath.Join(home, "Videos", "CutClip")
	}

	dirs := AppDirs{
		DataDir:    dataDir,
		BinDir:     filepath.Join(dataDir, "bin"),
		CacheDir:   filepath.Join(dataDir, "cache"),
		LogsDir:    logsDir,
		ExportsDir: exportsDir,
	}

	for _, dir := range []string{dirs.DataDir, dirs.BinDir, dirs.CacheDir, dirs.LogsDir, dirs.ExportsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return AppDirs{}, err
		}
	}

	return dirs, nil
}

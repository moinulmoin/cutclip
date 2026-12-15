package engine

import "runtime"

type ToolName string

const (
	ToolFFmpeg  ToolName = "ffmpeg"
	ToolFFprobe ToolName = "ffprobe"
	ToolYtDlp   ToolName = "yt-dlp"
	ToolDeno    ToolName = "deno"
)

// Artifact describes a pinned, verifiable downloadable tool artifact.
type Artifact struct {
	Name       ToolName
	Version    string
	URL        string
	SHA256     string   // Lowercase hex SHA-256 of the downloaded file (zip or binary)
	IsZip      bool     // True if URL points to a zip archive
	ExtractBin []string // Binary filenames to extract from zip (empty if direct binary)
}

// PinnedManifest returns the verified artifact list for the given GOOS/GOARCH.
func PinnedManifest(goos, goarch string) []Artifact {
	switch goos {
	case "darwin":
		if goarch == "arm64" {
			return []Artifact{
				{
					Name:    ToolYtDlp,
					Version: "2026.12.12",
					URL:     "https://github.com/yt-dlp/yt-dlp/releases/download/2026.12.12/yt-dlp_macos",
					SHA256:  "1f5896e8d8f6a29c97ce1b9831923284cbe852d086a52b9d7286065e5bbed619",
					IsZip:   false,
				},
				{
					Name:       ToolFFmpeg,
					Version:    "9.1",
					URL:        "https://ffmpeg.martin-riedl.de/download/macos/arm64/1795207104_9.1/ffmpeg.zip",
					SHA256:     "1f66e9a690a7f1c9e60b012379f8869c11818d1797f45b21dbb2f2564ba61ae1",
					IsZip:      true,
					ExtractBin: []string{"ffmpeg"},
				},
				{
					Name:       ToolFFprobe,
					Version:    "9.1",
					URL:        "https://ffmpeg.martin-riedl.de/download/macos/arm64/1795207104_9.1/ffprobe.zip",
					SHA256:     "6ef2df5f575042923a28537ab37adf936f28bf3e7b85de23a1447ed447ec1dbd",
					IsZip:      true,
					ExtractBin: []string{"ffprobe"},
				},
				{
					Name:       ToolDeno,
					Version:    "2.9.9",
					URL:        "https://github.com/denoland/deno/releases/download/v2.9.9/deno-aarch64-apple-darwin.zip",
					SHA256:     "09a92f9c78ae8f6215631156dd5585f038aa81f9e20d185d6f8a7dcfe925e17f",
					IsZip:      true,
					ExtractBin: []string{"deno"},
				},
			}
		}
		return []Artifact{
			{
				Name:    ToolYtDlp,
				Version: "2026.12.12",
				URL:     "https://github.com/yt-dlp/yt-dlp/releases/download/2026.12.12/yt-dlp_macos",
				SHA256:  "1f5896e8d8f6a29c97ce1b9831923284cbe852d086a52b9d7286065e5bbed619",
				IsZip:   false,
			},
			{
				Name:       ToolFFmpeg,
				Version:    "9.1",
				URL:        "https://ffmpeg.martin-riedl.de/download/macos/amd64/1795212433_9.1/ffmpeg.zip",
				SHA256:     "35b3d82cccc2c1d644d49d15f5e57eb913a08ef68f798042c90eecec62c51f1e",
				IsZip:      true,
				ExtractBin: []string{"ffmpeg"},
			},
			{
				Name:       ToolFFprobe,
				Version:    "9.1",
				URL:        "https://ffmpeg.martin-riedl.de/download/macos/amd64/1795212433_9.1/ffprobe.zip",
				SHA256:     "41ca7b7cba7992e33f1da3f1bf54db8ec103a4d387b1bfac3162062e8b1074ad",
				IsZip:      true,
				ExtractBin: []string{"ffprobe"},
			},
			{
				Name:       ToolDeno,
				Version:    "2.9.9",
				URL:        "https://github.com/denoland/deno/releases/download/v2.9.9/deno-x86_64-apple-darwin.zip",
				SHA256:     "a9b39ef1fb1839eb3a5c37573f3967ce43be4ea0cc0592cacec7a924b2f9e6cb",
				IsZip:      true,
				ExtractBin: []string{"deno"},
			},
		}

	case "windows":
		return []Artifact{
			{
				Name:    ToolYtDlp,
				Version: "2026.12.12",
				URL:     "https://github.com/yt-dlp/yt-dlp/releases/download/2026.12.12/yt-dlp.exe",
				SHA256:  "4ecf269cf8d492df9a1e5c8b52658a2b531bb18cb7739045229707fa3d8c76b6",
				IsZip:   false,
			},
			{
				Name:       ToolFFmpeg,
				Version:    "9.1",
				URL:        "https://www.gyan.dev/ffmpeg/builds/packages/ffmpeg-9.1-essentials_build.zip",
				SHA256:     "b9bbbb3acece000cbeec994f856649354e52c773807841e78908374b24d658fd",
				IsZip:      true,
				ExtractBin: []string{"ffmpeg.exe", "ffprobe.exe"},
			},
				{
					Name:       ToolDeno,
					Version:    "2.9.9",
					URL:        "https://github.com/denoland/deno/releases/download/v2.9.9/deno-x86_64-pc-windows-msvc.zip",
					SHA256:     "efdeb5d780faba02b4af2dddaaae6b360c188f97f0e43774df56e0240b7aeade",
					IsZip:      true,
					ExtractBin: []string{"deno.exe"},
				},
		}

	default:
		return nil
	}
}

func BinaryFilename(name ToolName) string {
	if runtime.GOOS == "windows" {
		return string(name) + ".exe"
	}
	return string(name)
}

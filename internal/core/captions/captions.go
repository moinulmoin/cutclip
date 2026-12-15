package captions

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/moinulmoin/cutclip/internal/core/engine"
	"github.com/moinulmoin/cutclip/internal/core/proc"
	"github.com/moinulmoin/cutclip/internal/core/ytdlp"
)

type Cue struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

type Transcript struct {
	Language string `json:"language"`
	Cues     []Cue  `json:"cues"`
	Plain    string `json:"plain"`
}

var (
	timeRangeRegex = regexp.MustCompile(`(\d{1,2}:)?\d{2}:\d{2}[.,]\d{3}\s*-->\s*(\d{1,2}:)?\d{2}:\d{2}[.,]\d{3}`)
	htmlTagRegex   = regexp.MustCompile(`<[^>]+>`)
)

// ParseSubtitles parses either WebVTT (.vtt) or SubRip (.srt) into clean, deduplicated cues.
func ParseSubtitles(content string) []Cue {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(content, "\n")

	cues := make([]Cue, 0, 128)
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if !timeRangeRegex.MatchString(line) {
			continue
		}
		parts := strings.Split(line, "-->")
		if len(parts) != 2 {
			continue
		}
		start := parseTimestamp(strings.Fields(parts[0])[0])
		end := parseTimestamp(strings.Fields(parts[1])[0])
		if end <= start {
			continue
		}

		var textLines []string
		for i+1 < len(lines) {
			i++
			next := strings.TrimSpace(lines[i])
			if next == "" {
				break
			}
			// Clean VTT inline word-timing tags & HTML entities
			cleaned := htmlTagRegex.ReplaceAllString(next, "")
			cleaned = strings.ReplaceAll(cleaned, "&nbsp;", " ")
			cleaned = strings.ReplaceAll(cleaned, "&amp;", "&")
			cleaned = strings.ReplaceAll(cleaned, "&quot;", "\"")
			cleaned = strings.ReplaceAll(cleaned, "&#39;", "'")
			cleaned = strings.TrimSpace(cleaned)
			if cleaned != "" {
				textLines = append(textLines, cleaned)
			}
		}

		text := strings.TrimSpace(strings.Join(textLines, " "))
		if text == "" {
			continue
		}

		// Deduplicate YouTube rolling auto-caption overlap
		if len(cues) > 0 && cues[len(cues)-1].Text == text {
			if end > cues[len(cues)-1].End {
				cues[len(cues)-1].End = end
			}
			continue
		}
		cues = append(cues, Cue{Start: start, End: end, Text: text})
	}
	return cues
}

// SliceAndShift filters cues overlapping [startSec, endSec] and shifts timestamps relative to 0.
func SliceAndShift(cues []Cue, startSec, endSec float64) []Cue {
	clipDur := endSec - startSec
	if clipDur <= 0 {
		return nil
	}
	out := make([]Cue, 0)
	for _, c := range cues {
		if c.End <= startSec || c.Start >= endSec {
			continue
		}
		s := c.Start - startSec
		e := c.End - startSec
		if s < 0 {
			s = 0
		}
		if e > clipDur {
			e = clipDur
		}
		if e-s < 0.05 {
			continue
		}
		out = append(out, Cue{Start: s, End: e, Text: c.Text})
	}
	return out
}

// FormatSRT renders cues as a standard SubRip (.srt) file.
func FormatSRT(cues []Cue) string {
	var b strings.Builder
	for i, c := range cues {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, formatSRTTime(c.Start), formatSRTTime(c.End), c.Text)
	}
	return b.String()
}

// FormatCreatorASS renders bold, high-contrast creator-style ASS subtitles sized for 16:9 or 9:16
// with balanced word wrapping so lines stay comfortably inside safe margins.
func FormatCreatorASS(cues []Cue, vertical bool) string {
	playResX, playResY := 1920, 1080
	fontSize, marginLR, marginV, maxChars := 56, 80, 90, 44
	if vertical {
		playResX, playResY = 1080, 1920
		fontSize, marginLR, marginV, maxChars = 52, 72, 300, 22
	}

	var b strings.Builder
	fmt.Fprintf(&b, `[Script Info]
ScriptType: v4.00+
PlayResX: %d
PlayResY: %d
WrapStyle: 0
ScaledBorderAndShadow: yes

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: Creator,Arial,%d,&H00FFFFFF,&H0000FFFF,&H00000000,&H96000000,-1,0,0,0,100,100,0,0,1,4,2,2,%d,%d,%d,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
`, playResX, playResY, fontSize, marginLR, marginLR, marginV)

	for _, c := range cues {
		wrapped := wrapCaptionLines(c.Text, maxChars)
		txt := escapeASSText(wrapped)
		fmt.Fprintf(&b, "Dialogue: 0,%s,%s,Creator,,0,0,0,,%s\n", formatASSTime(c.Start), formatASSTime(c.End), txt)
	}
	return b.String()
}

// wrapCaptionLines breaks long subtitle cues into short, balanced lines so burned-in text
// never clips off horizontal margins on 9:16 or 16:9 canvases.
func wrapCaptionLines(s string, maxChars int) string {
	words := strings.Fields(s)
	if len(words) == 0 || maxChars <= 0 {
		return strings.TrimSpace(s)
	}
	var lines []string
	cur := words[0]
	for _, w := range words[1:] {
		if len(cur)+1+len(w) <= maxChars {
			cur += " " + w
		} else {
			lines = append(lines, cur)
			cur = w
		}
	}
	lines = append(lines, cur)
	return strings.Join(lines, "\n")
}

// FormatTimestampedPlain returns a compact LLM/agent-friendly timestamped transcript.
func FormatTimestampedPlain(cues []Cue) string {
	var b strings.Builder
	for _, c := range cues {
		mins := int(c.Start) / 60
		secs := int(c.Start) % 60
		fmt.Fprintf(&b, "[%02d:%02d] %s\n", mins, secs, c.Text)
	}
	return b.String()
}

// FetchRemoteTranscript downloads YouTube/web subtitles via yt-dlp without downloading the video.
func FetchRemoteTranscript(
	ctx context.Context,
	engines *engine.Manager,
	cooldown *ytdlp.CooldownTracker,
	cacheDir string,
	rawURL string,
	lang string,
) (*Transcript, error) {
	return FetchRemoteTranscriptWithProxy(ctx, engines, cooldown, cacheDir, rawURL, lang, "")
}

// FetchRemoteTranscriptWithProxy downloads YouTube/web subtitles optionally routed through an app-scoped proxy.
func FetchRemoteTranscriptWithProxy(
	ctx context.Context,
	engines *engine.Manager,
	cooldown *ytdlp.CooldownTracker,
	cacheDir string,
	rawURL string,
	lang string,
	proxyURL string,
) (*Transcript, error) {
	return FetchRemoteTranscriptWithNetwork(ctx, engines, cooldown, cacheDir, rawURL, lang, proxyURL, "")
}

// FetchRemoteTranscriptWithNetwork downloads YouTube/web subtitles with optional app-scoped proxy and browser cookies.
func FetchRemoteTranscriptWithNetwork(
	ctx context.Context,
	engines *engine.Manager,
	cooldown *ytdlp.CooldownTracker,
	cacheDir string,
	rawURL string,
	lang string,
	proxyURL string,
	cookiesSpec string,
) (*Transcript, error) {
	if err := ytdlp.ValidateURL(rawURL); err != nil {
		return nil, err
	}
	if cooldown != nil {
		if st := cooldown.Status(); st.Active {
			return nil, fmt.Errorf("remote downloads cooling down (%ds remaining)", st.RemainingSeconds)
		}
	}
	ytDlpBin := engines.Path(engine.ToolYtDlp)
	if ytDlpBin == "" {
		return nil, fmt.Errorf("yt-dlp is not installed")
	}
	if lang == "" {
		lang = "en"
	}

	subDir, err := os.MkdirTemp(cacheDir, ".subs-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(subDir)

	args := []string{
		"--skip-download",
		"--write-sub",
		"--write-auto-sub",
		"--sub-langs", lang + ".*,en.*,en",
		"--sub-format", "vtt/srt/best",
		"--no-playlist",
		"--ignore-config",
		"--output", filepath.Join(subDir, "sub.%(ext)s"),
	}
	if denoPath := engines.Path(engine.ToolDeno); denoPath != "" {
		args = append(args, "--js-runtimes", "deno:"+denoPath)
	}
	if strings.TrimSpace(proxyURL) != "" {
		args = append(args, "--proxy", strings.TrimSpace(proxyURL))
	}
	if strings.TrimSpace(cookiesSpec) != "" {
		args = append(args, "--cookies-from-browser", strings.TrimSpace(cookiesSpec))
	}
	args = append(args, rawURL)

	tctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	cmd := exec.Command(ytDlpBin, args...)
	cmd.Env = engines.Environment()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := proc.StartAndWait(tctx, cmd); err != nil {
		classified := ytdlp.ClassifyStderr(stderr.String())
		if classified.TriggersCooldown && cooldown != nil {
			cooldown.Trip(classified.Kind, classified.Summary, classified.RetryAfter)
		}
		return nil, fmt.Errorf("failed to fetch subtitles: %s", classified.Summary)
	}

	entries, _ := os.ReadDir(subDir)
	selectedFile, selectedLang := selectBestSubtitleFile(entries, lang)
	if selectedFile != "" {
		raw, err := os.ReadFile(filepath.Join(subDir, selectedFile))
		if err == nil {
			cues := ParseSubtitles(string(raw))
			if len(cues) > 0 {
				if selectedLang == "" {
					selectedLang = lang
				}
				return &Transcript{
					Language: selectedLang,
					Cues:     cues,
					Plain:    FormatTimestampedPlain(cues),
				}, nil
			}
		}
	}

	return nil, fmt.Errorf("no captions found for this video")
}

// selectBestSubtitleFile picks the downloaded subtitle file matching the requested language
// (exact match > regional variant > English fallback > any) and returns the filename and actual language tag.
func selectBestSubtitleFile(entries []os.DirEntry, requestedLang string) (string, string) {
	req := strings.ToLower(strings.TrimSpace(requestedLang))
	if req == "" {
		req = "en"
	}

	type candidate struct {
		name     string
		lang     string
		priority int
	}
	var best *candidate
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".vtt" && ext != ".srt" {
			continue
		}
		fileLang := extractSubtitleLang(e.Name())
		lowLang := strings.ToLower(fileLang)

		prio := 4
		switch {
		case lowLang == req:
			prio = 1
		case strings.HasPrefix(lowLang, req+"-") || strings.HasPrefix(lowLang, req+"_"):
			prio = 2
		case lowLang == "en" || strings.HasPrefix(lowLang, "en-") || strings.HasPrefix(lowLang, "en_"):
			prio = 3
		}
		// Prefer .vtt slightly over .srt at equal language priority if both exist
		if best == nil || prio < best.priority || (prio == best.priority && e.Name() < best.name) {
			best = &candidate{name: e.Name(), lang: fileLang, priority: prio}
		}
	}
	if best == nil {
		return "", ""
	}
	return best.name, best.lang
}

// extractSubtitleLang parses yt-dlp's "sub.<lang>.vtt" naming format into "<lang>".
func extractSubtitleLang(filename string) string {
	base := strings.TrimSuffix(filename, filepath.Ext(filename))
	parts := strings.Split(base, ".")
	if len(parts) < 2 {
		return ""
	}
	return strings.TrimSpace(parts[len(parts)-1])
}

func parseTimestamp(ts string) float64 {
	ts = strings.ReplaceAll(strings.TrimSpace(ts), ",", ".")
	parts := strings.Split(ts, ":")
	var h, m, s float64
	switch len(parts) {
	case 3:
		h, _ = strconv.ParseFloat(parts[0], 64)
		m, _ = strconv.ParseFloat(parts[1], 64)
		s, _ = strconv.ParseFloat(parts[2], 64)
	case 2:
		m, _ = strconv.ParseFloat(parts[0], 64)
		s, _ = strconv.ParseFloat(parts[1], 64)
	}
	return h*3600 + m*60 + s
}

func formatSRTTime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	ms := int(sec*1000 + 0.5)
	h := ms / 3_600_000
	ms %= 3_600_000
	m := ms / 60_000
	ms %= 60_000
	s := ms / 1000
	ms %= 1000
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}

func formatASSTime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	cs := int(sec*100 + 0.5)
	h := cs / 360_000
	cs %= 360_000
	m := cs / 6_000
	cs %= 6_000
	s := cs / 100
	cs %= 100
	return fmt.Sprintf("%d:%02d:%02d.%02d", h, m, s, cs)
}

func escapeASSText(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "{", "(")
	s = strings.ReplaceAll(s, "}", ")")
	s = strings.ReplaceAll(s, "\n", "\\N")
	return s
}

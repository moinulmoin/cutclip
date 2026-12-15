package captions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSliceAndFormatCaptions(t *testing.T) {
	vtt := `WEBVTT

00:00:05.000 --> 00:00:08.500
Hello <00:00:06.000><c>world</c>

00:00:08.500 --> 00:00:12.000
Second line &amp; test

00:00:12.000 --> 00:00:14.000
Second line &amp; test

00:00:25.000 --> 00:00:28.000
Outside clip
`
	cues := ParseSubtitles(vtt)
	if len(cues) != 3 {
		t.Fatalf("expected 3 deduplicated cues, got %d: %+v", len(cues), cues)
	}
	if cues[0].Text != "Hello world" {
		t.Fatalf("expected cleaned VTT tag text 'Hello world', got %q", cues[0].Text)
	}
	if cues[1].End != 14.0 {
		t.Fatalf("expected deduplicated cue end 14.0, got %.2f", cues[1].End)
	}

	sliced := SliceAndShift(cues, 6.0, 13.0)
	if len(sliced) != 2 {
		t.Fatalf("expected 2 sliced cues, got %d", len(sliced))
	}
	if sliced[0].Start != 0 || sliced[0].End != 2.5 {
		t.Fatalf("unexpected shifted first cue: %+v", sliced[0])
	}

	srt := FormatSRT(sliced)
	if !strings.Contains(srt, "00:00:00,000 --> 00:00:02,500") {
		t.Fatalf("unexpected SRT output:\n%s", srt)
	}

	ass := FormatCreatorASS(sliced, true)
	if !strings.Contains(ass, "PlayResX: 1080") || !strings.Contains(ass, "WrapStyle: 0") || !strings.Contains(ass, "Hello world") {
		t.Fatalf("unexpected ASS output:\n%s", ass)
	}

	longASS := FormatCreatorASS([]Cue{{Start: 0, End: 3, Text: "I will tell you some wild stuff then. Do you think it flattens out?"}}, true)
	if !strings.Contains(longASS, `\N`) {
		t.Fatalf("expected long 9:16 caption to wrap with \\N breaks, got:\n%s", longASS)
	}
}

func TestSelectBestSubtitleFileLanguagePriority(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"sub.en.vtt", "sub.es-419.vtt", "sub.es.vtt", "sub.fr.srt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("WEBVTT\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	// Exact language beats English even though "en" sorts alphabetically first
	file, lang := selectBestSubtitleFile(entries, "es")
	if file != "sub.es.vtt" || lang != "es" {
		t.Fatalf("expected sub.es.vtt / es, got %q / %q", file, lang)
	}

	// Missing requested language falls back to English and reports "en" (not requested "ja")
	file, lang = selectBestSubtitleFile(entries, "ja")
	if file != "sub.en.vtt" || lang != "en" {
		t.Fatalf("expected fallback sub.en.vtt / en, got %q / %q", file, lang)
	}

	// Regional variant beats English when exact language absent
	if err := os.Remove(filepath.Join(dir, "sub.es.vtt")); err != nil {
		t.Fatal(err)
	}
	entries, _ = os.ReadDir(dir)
	file, lang = selectBestSubtitleFile(entries, "es")
	if file != "sub.es-419.vtt" || lang != "es-419" {
		t.Fatalf("expected regional sub.es-419.vtt / es-419, got %q / %q", file, lang)
	}
}

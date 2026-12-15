package highlights

import (
	"testing"

	"github.com/moinulmoin/cutclip/internal/core/ytdlp"
)

func TestDetectCombinesHeatmapAudioAndDeduplicates(t *testing.T) {
	heatmap := []ytdlp.HeatmapPoint{
		{StartTime: 0, EndTime: 10, Value: 0.2},
		{StartTime: 10, EndTime: 20, Value: 0.92}, // Strong peak around 15s
		{StartTime: 20, EndTime: 30, Value: 0.3},
		{StartTime: 100, EndTime: 110, Value: 0.4},
		{StartTime: 110, EndTime: 120, Value: 0.85}, // Second peak around 115s
		{StartTime: 120, EndTime: 130, Value: 0.2},
	}

	peaks := make([]float64, 200)
	for i := range peaks {
		peaks[i] = 0.2
	}
	// Create a loud audio peak around 160s (buckets 160..170 out of 200s video)
	for i := 158; i <= 170; i++ {
		peaks[i] = 0.95
	}

	chapters := []ytdlp.Chapter{
		{Title: "Intro", StartTime: 0, EndTime: 40},
		{Title: "Big Reveal", StartTime: 100, EndTime: 150},
	}

	got := Detect(200, heatmap, chapters, peaks, 5)
	if len(got) < 3 {
		t.Fatalf("expected at least 3 highlights, got %d: %+v", len(got), got)
	}
	if got[0].Source != SourceHeatmap {
		t.Fatalf("expected top highlight from heatmap, got %+v", got[0])
	}
	if got[1].SuggestedTitle != "Big Reveal" {
		t.Fatalf("expected second highlight to inherit chapter title 'Big Reveal', got %q", got[1].SuggestedTitle)
	}
	foundAudio := false
	for _, c := range got {
		if c.Source == SourceAudioPeak {
			foundAudio = true
		}
	}
	if !foundAudio {
		t.Fatalf("expected audio_peak highlight around 160s, got %+v", got)
	}

	// Unbounded maxResults must clamp safely without excessive allocation
	clamped := Detect(200, heatmap, chapters, peaks, 1_000_000_000)
	if len(clamped) > MaxHighlightResults || len(clamped) == 0 {
		t.Fatalf("expected bounded non-empty highlights, got %d", len(clamped))
	}

	// Compressed studio podcast (steady levels around 0.55..0.64, no heatmap/chapters) must still yield highlights
	podcastPeaks := make([]float64, 240)
	for i := range podcastPeaks {
		podcastPeaks[i] = 0.54
	}
	for i := 60; i < 72; i++ {
		podcastPeaks[i] = 0.64
	}
	for i := 150; i < 162; i++ {
		podcastPeaks[i] = 0.62
	}
	podCands := Detect(240, nil, nil, podcastPeaks, 5)
	if len(podCands) < 2 {
		t.Fatalf("expected compressed studio podcast fallback to return >=2 highlights, got %d: %+v", len(podCands), podCands)
	}
}

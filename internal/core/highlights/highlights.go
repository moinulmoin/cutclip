package highlights

import (
	"fmt"
	"math"
	"sort"

	"github.com/moinulmoin/cutclip/internal/core/ytdlp"
)

type SourceKind string

const (
	SourceHeatmap   SourceKind = "heatmap"
	SourceAudioPeak SourceKind = "audio_peak"
	SourceChapter   SourceKind = "chapter"

	// MaxHighlightResults caps allocation and result count even if callers request an unbounded value.
	MaxHighlightResults = 50
)

type Candidate struct {
	ID             string     `json:"id"`
	StartTime      float64    `json:"startTime"`
	EndTime        float64    `json:"endTime"`
	Score          float64    `json:"score"` // 0..100
	Source         SourceKind `json:"source"`
	SuggestedTitle string     `json:"suggestedTitle"`
	Reason         string     `json:"reason"`
}

// Detect combines YouTube Most Replayed heatmap peaks, audio-energy hype spikes,
// and chapters into non-overlapping, ranked clip candidates.
func Detect(
	duration float64,
	heatmap []ytdlp.HeatmapPoint,
	chapters []ytdlp.Chapter,
	audioPeaks []float64,
	maxResults int,
) []Candidate {
	if duration <= 2 {
		return nil
	}
	if maxResults <= 0 {
		maxResults = 6
	}

	raw := make([]Candidate, 0, 24)

	// 1. YouTube Most Replayed Heatmap local maxima
	if len(heatmap) >= 3 {
		for i := 1; i < len(heatmap)-1; i++ {
			cur := heatmap[i]
			if cur.Value < 0.62 {
				continue
			}
			if cur.Value >= heatmap[i-1].Value && cur.Value >= heatmap[i+1].Value {
				center := (cur.StartTime + cur.EndTime) / 2
				start := math.Max(0, center-12)
				end := math.Min(duration, center+20)
				if end-start < 5 {
					continue
				}
				score := math.Min(99, 60+cur.Value*38)
				raw = append(raw, Candidate{
					StartTime:      round2(start),
					EndTime:        round2(end),
					Score:          round1(score),
					Source:         SourceHeatmap,
					SuggestedTitle: chapterTitleAt(chapters, center, "Most Replayed Moment"),
					Reason:         fmt.Sprintf("High viewer replay spike (%d%% intensity)", int(cur.Value*100)),
				})
			}
		}
	}

	// 2. Audio-energy hype / laughter / volume spikes (works on local files and remote streams without heatmaps)
	if len(audioPeaks) >= 20 {
		mean := 0.0
		for _, p := range audioPeaks {
			mean += p
		}
		mean /= float64(len(audioPeaks))

		variance := 0.0
		for _, p := range audioPeaks {
			d := p - mean
			variance += d * d
		}
		stddev := math.Sqrt(variance / float64(len(audioPeaks)))

		secPerBucket := duration / float64(len(audioPeaks))
		winBuckets := max(3, int(math.Round(6.0/math.Max(0.1, secPerBucket))))
		step := max(2, winBuckets/2)

		type audioWindow struct {
			center float64
			avg    float64
			peak   float64
		}
		var windows []audioWindow
		for i := 0; i+winBuckets <= len(audioPeaks); i += step {
			sum := 0.0
			peak := 0.0
			for j := i; j < i+winBuckets; j++ {
				sum += audioPeaks[j]
				if audioPeaks[j] > peak {
					peak = audioPeaks[j]
				}
			}
			avg := sum / float64(winBuckets)
			center := (float64(i) + float64(winBuckets)/2) * secPerBucket
			windows = append(windows, audioWindow{center: center, avg: avg, peak: peak})

			// Strong spike threshold (or relative spike for compressed studio podcasts)
			strongSpike := avg > math.Max(0.45, mean*1.35) && peak > 0.72
			relativeSpike := stddev > 0.02 && avg > mean+0.65*stddev && peak > mean+stddev
			if strongSpike || relativeSpike {
				start := math.Max(0, center-10)
				end := math.Min(duration, center+18)
				if end-start < 5 {
					continue
				}
				boost := math.Min(1.0, (avg-mean)/math.Max(0.08, 1.0-mean))
				score := 55 + boost*35
				raw = append(raw, Candidate{
					StartTime:      round2(start),
					EndTime:        round2(end),
					Score:          round1(score),
					Source:         SourceAudioPeak,
					SuggestedTitle: chapterTitleAt(chapters, center, "High-Energy Peak"),
					Reason:         "Sustained audio energy spike above track baseline",
				})
			}
		}

		// Fallback for heavily leveled studio podcasts with no heatmap/chapters: rank top relative energy windows
		if len(raw) == 0 && len(windows) > 0 {
			sort.Slice(windows, func(i, j int) bool {
				if windows[i].avg != windows[j].avg {
					return windows[i].avg > windows[j].avg
				}
				return windows[i].peak > windows[j].peak
			})
			topAvg := windows[0].avg
			if topAvg > 0.02 {
				for _, w := range windows {
					start := math.Max(0, w.center-10)
					end := math.Min(duration, w.center+18)
					if end-start < 5 {
						continue
					}
					rel := math.Min(1.0, w.avg/topAvg)
					raw = append(raw, Candidate{
						StartTime:      round2(start),
						EndTime:        round2(end),
						Score:          round1(50 + rel*30),
						Source:         SourceAudioPeak,
						SuggestedTitle: chapterTitleAt(chapters, w.center, "Strongest Vocal Moment"),
						Reason:         "Top vocal intensity window in track",
					})
					if len(raw) >= maxResults*3 {
						break
					}
				}
			}
		}
	}

	// 3. Chapters (strong structural clip anchors when heatmap/audio are sparse)
	for _, ch := range chapters {
		if ch.EndTime <= ch.StartTime+4 {
			continue
		}
		end := math.Min(ch.EndTime, ch.StartTime+45)
		raw = append(raw, Candidate{
			StartTime:      round2(ch.StartTime),
			EndTime:        round2(end),
			Score:          62.0,
			Source:         SourceChapter,
			SuggestedTitle: ch.Title,
			Reason:         "Video chapter opening segment",
		})
	}

	// Sort highest score first
	sort.Slice(raw, func(i, j int) bool {
		if raw[i].Score != raw[j].Score {
			return raw[i].Score > raw[j].Score
		}
		return raw[i].StartTime < raw[j].StartTime
	})

	// Deduplicate overlapping windows (require >40% separation)
	if maxResults > MaxHighlightResults {
		maxResults = MaxHighlightResults
	}
	capHint := maxResults
	if len(raw) < capHint {
		capHint = len(raw)
	}
	selected := make([]Candidate, 0, capHint)
	for _, cand := range raw {
		if overlapsExisting(cand, selected) {
			continue
		}
		cand.ID = fmt.Sprintf("hl-%d", len(selected)+1)
		selected = append(selected, cand)
		if len(selected) >= maxResults {
			break
		}
	}

	return selected
}

func overlapsExisting(cand Candidate, existing []Candidate) bool {
	candDur := cand.EndTime - cand.StartTime
	if candDur <= 0 {
		return true
	}
	for _, e := range existing {
		overlap := math.Min(cand.EndTime, e.EndTime) - math.Max(cand.StartTime, e.StartTime)
		if overlap > 0 && overlap/candDur > 0.35 {
			return true
		}
	}
	return false
}

func chapterTitleAt(chapters []ytdlp.Chapter, t float64, fallback string) string {
	for _, ch := range chapters {
		if t >= ch.StartTime && t <= ch.EndTime && ch.Title != "" {
			return ch.Title
		}
	}
	return fallback
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

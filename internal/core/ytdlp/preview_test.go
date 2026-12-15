package ytdlp

import "testing"

func TestSelectPreviewStreamPrefersProgressiveAVCWithAudio(t *testing.T) {
	formats := []rawFormat{
		{URL: "https://manifest.googlevideo.com/vp9.m3u8", Protocol: "m3u8_native", Height: 360, VCodec: "vp09.00.20", ACodec: "none", Ext: "mp4"},
		{URL: "https://manifest.googlevideo.com/avc.m3u8", Protocol: "m3u8_native", Height: 360, VCodec: "avc1.4D401E", ACodec: "none", Ext: "mp4"},
		{URL: "https://rr1.googlevideo.com/videoplayback?itag=18", Protocol: "https", Height: 360, VCodec: "avc1.42001E", ACodec: "mp4a.40.2", Ext: "mp4"},
		{URL: "https://rr1.googlevideo.com/videoplayback?itag=137", Protocol: "https", Height: 1080, VCodec: "avc1.640028", ACodec: "none", Ext: "mp4"},
	}

	url, mode := selectPreviewStream(formats)
	if mode != "progressive" || url != "https://rr1.googlevideo.com/videoplayback?itag=18" {
		t.Fatalf("expected progressive H.264+AAC format 18, got mode=%q url=%q", mode, url)
	}

	// Fallback to H.264 HLS when no muxed progressive format exists
	hlsOnly := formats[:2]
	url2, mode2 := selectPreviewStream(hlsOnly)
	if mode2 != "hls" || url2 != "https://manifest.googlevideo.com/avc.m3u8" {
		t.Fatalf("expected H.264 HLS fallback, got mode=%q url=%q", mode2, url2)
	}
}

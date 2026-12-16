# CutClip

Any video in. Ready-to-post clips out. All local.

CutClip is a desktop clipping studio for macOS and Windows. Paste a YouTube link or drop in a local video, pick your moments, frame them 9:16 or Split L/R, burn in captions, and export, all on your own machine. No uploads, no watermarks, no monthly bill.

**Website & downloads:** [cutclip.moinulmoin.com](https://cutclip.moinulmoin.com)

## What it does

- **Clip anything:** YouTube links or local files, with section-only downloads so a 15-second clip doesn't pull a 2-hour video
- **Reframe for Shorts/Reels/TikTok:** draggable 9:16 / 1:1 crop, Blur BG, and Podcast Split L/R
- **Auto-captions:** one-click burned-in captions plus `.srt` export
- **Auto-Highlights:** surfaces peak moments and chapters to clip
- **Export presets:** MP4, 320 kbps MP3, GIF, ProRes, Discord <10 MB
- **Native MCP server:** drive CutClip from Claude, Cursor, and other AI agents via `cutclip --mcp`
- **Network Shield:** app-only HTTP/SOCKS5 proxy and browser cookies to avoid YouTube rate limits

Everything runs locally with managed FFmpeg, yt-dlp, and Deno binaries.

## Plans

- **Free:** unlimited single-clip MP4 and MP3 exports in the original aspect ratio, with a live preview of Pro features
- **CutClip v2 Pro:** one-time purchase, 2 devices, every v2.x update
- **CutClip v2 Team:** one-time purchase, 5 devices, every v2.x update

CutClip v1 owners get 50% off v2 Pro. See the [website](https://cutclip.moinulmoin.com) for pricing.

## Requirements

- macOS 12 or later (Apple Silicon and Intel), or Windows 10/11 64-bit
- Internet connection for downloading from YouTube

## Building from source

Requires Go 1.26, Node.js 22, [Wails v3](https://v3.wails.io), and [Task](https://taskfile.dev).

```sh
task dev     # run in development mode
task build   # build the app
```

The website lives in [`web/`](web) (Next.js).

## License

CutClip is **fair source**, licensed under the [Functional Source License, Version 1.1, MIT Future License](LICENSE.md) (FSL-1.1-MIT).

In short: you can read, study, and modify the code, build it for your own use, and contribute back. You may not use it to make a competing product or service, which includes redistributing or selling CutClip (or a modified copy with paid features unlocked). Two years after each version is released, that version becomes available under the MIT license.

### Trademark

The license covers the code only. The **CutClip** name, logo, and app icon are not licensed for use in forks or derivative products. If you distribute a modified version, give it a different name and icon.

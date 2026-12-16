# Changelog

All notable changes to CutClip will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [2.0.2] - 2026-12-16

Licensing reliability and security update. Recommended for everyone on 2.0.1.

### Fixed
- A license key that has reached its device limit can no longer unlock Pro on additional computers
- Switching to a different license key activates the new key before releasing the old device, so a typo or network error never removes a working license
- Re-entering the same key no longer uses up or releases a device slot
- Temporary network errors, timeouts or Polar outages never remove a saved license (30-day offline grace still applies)
- Pro and Team plans are always read from the license itself, not from the saved local file
- The MCP server (`cutclip --mcp`) applies the same v2 license rules as the app
- The app re-checks the license periodically while it stays open, not only at startup

## [2.0.1] - 2026-12-16

First public release of CutClip v2, a ground-up rebuild for macOS and Windows. (2.0.0 was withdrawn before launch.)

### Added
- Windows 10/11 64-bit support (installer and portable zip), alongside a universal macOS build (Apple Silicon + Intel)
- Creator Studio: draggable 9:16 / 1:1 crop, Blur BG, and Podcast Split L/R framing
- One-click auto-captions, burned in or exported as `.srt`
- Auto-Highlights to find peak moments and chapters
- Batch multi-clip exports with MP4, MP3, GIF, ProRes, and Discord <10 MB presets
- Native MCP server (`cutclip --mcp`) for Claude, Cursor, and other AI agents
- Section-only downloads, so short clips from long videos download in seconds
- Network Shield: app-only HTTP/SOCKS5 proxy, browser cookies, batch pacing, and one-click recovery from YouTube rate limits

### Changed
- Licensing is now version-based: CutClip v2 Pro (`CCV2P-`, 2 devices) and Team (`CCV2T-`, 5 devices) keys unlock v2. v1 keys keep working in v1 and get a 50% upgrade offer in v2.
- Source is now licensed under FSL-1.1-MIT

## [1.1.0] - 2025-07-08

### Added
- 24-hour transparent video caching system to avoid re-downloading videos
- Video metadata caching for faster video information retrieval
- Architecture-aware FFmpeg downloads (automatically selects ARM64 for Apple Silicon or Intel builds)
- Auto-update functionality via Sparkle framework
- New Clean UI/UX
- Restore license
- Popular aspect ratios cropping
- Improvements on Codebase and architecture
- Unit and integration tests

### Changed
- Time input fields now only accept numeric input with automatic HH:MM:SS formatting
- Improved error messages throughout the app for better user feedback
- Video cache service now uses singleton pattern to ensure proper cache sharing across services
- Increased default free credits from 3 to 5 for new users
- Clean architecture with separated services

## [1.0.0] - 2025-06-28

### Added
- Initial release of CutClip
- YouTube video downloading and clipping functionality
- Quality selection support (720p, 1080p, 1440p, 2160p)
- Freemium model with 3 free credits

For more information about CutClip, visit [cutclip](https://dub.sh/cutclip)
export const siteConfig = {
  url: process.env.NEXT_PUBLIC_SITE_URL || "https://cutclip.moinulmoin.com",
  name: "CutClip",
  version: "v2.0",
  title: "CutClip v2 — Local Video Clipping Studio for macOS & Windows",
  description:
    "Any video in. Ready-to-post clips out. Three clicks, all local. Frame 9:16 or Split L/R, burn in captions, detect highlights, and automate with MCP on macOS & Windows. No uploads, no watermarks, no monthly bill.",
  keywords: [
    "CutClip",
    "video clipper",
    "YouTube clipper",
    "Reels clipper",
    "Shorts maker",
    "TikTok video clipper",
    "macOS video editor",
    "Windows video clipper",
    "local video processing",
    "auto captions",
    "MCP video server",
    "FFmpeg studio",
  ],
  author: "Moinul Moin",
  company: "Ideaplexa",
  twitter: "@imoinulmoin",
  contactEmail: "contact@moinulmoin.com",
  githubUrl: "https://github.com/moinulmoin/cutclip",
  releasesUrl: "https://github.com/moinulmoin/cutclip/releases/tag/v2.0.1",
  changelogUrl: "https://github.com/moinulmoin/cutclip/releases",
  macosDmgUrl:
    "https://github.com/moinulmoin/cutclip/releases/download/v2.0.1/CutClip-2.0.1-macos-universal.dmg",
  windowsDownloadUrl:
    "https://github.com/moinulmoin/cutclip/releases/download/v2.0.1/CutClip-2.0.1-windows-amd64-setup.exe",
  v1UpgradeUrl:
    "mailto:contact@moinulmoin.com?subject=CutClip%20v1%20to%20v2%20Pro%2050%25%20Off%20Upgrade&body=Hi%2C%20I%20own%20CutClip%20v1%20and%20would%20like%20my%2050%25%20off%20upgrade%20code%20for%20CutClip%20v2%20Pro.%0A%0APurchase%20email%20or%20v1%20Polar%20license%20key%3A%20",
} as const;

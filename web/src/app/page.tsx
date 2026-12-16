import { BuyButton } from "@/components/buy-button";
import { FaqAccordion, type FaqItem } from "@/components/faq-accordion";
import { siteConfig } from "@/lib/site-config";
import {
  Apple,
  ArrowRight,
  Check,
  Download,
  Flame,
  Github,
  KeyRound,
  Layers,
  Lock,
  Monitor,
  Scissors,
  Shield,
  Sparkles,
  Subtitles,
  Terminal,
  Zap,
} from "lucide-react";
import Image from "next/image";
import Link from "next/link";

const COMPARISON_ROWS = [
  {
    capability: "Platform",
    v1: "macOS (Apple Silicon + Intel)",
    v2: "macOS + Windows 64-bit",
  },
  {
    capability: "Timeline preview",
    v1: "Type start & end timestamps",
    v2: "Live player · I/O marks · scrubbable timeline",
  },
  {
    capability: "Vertical reframing",
    v1: "Original aspect only",
    v2: "9:16 / 1:1 draggable crop · Blur BG · Split L/R",
  },
  {
    capability: "Auto-captions & burn-in",
    v1: "Not available",
    v2: "YouTube subs or .srt · burn-in + .srt sidecar",
  },
  {
    capability: "Auto-Highlights",
    v1: "Not available",
    v2: "Most Replayed · chapters · RMS vocal spikes",
  },
  {
    capability: "Export presets",
    v1: "MP4 / MP3",
    v2: "Reels · Discord <10MB · GIF · ProRes · MP3 320k",
  },
  {
    capability: "Batch multi-clip export",
    v1: "One clip at a time",
    v2: "Queue many ranges, export in one pass",
  },
  {
    capability: "Native MCP server",
    v1: "Not available",
    v2: "cutclip --mcp · Claude Code, Cursor, Codex",
  },
  {
    capability: "Section downloads & proxy",
    v1: "Full video download",
    v2: "Segment-only download · app-scoped HTTP/SOCKS5",
  },
] as const;

const HEATMAP_BARS = [
  16, 22, 18, 26, 30, 24, 34, 62, 86, 94, 72, 48, 32, 24, 28, 36, 29, 22, 26,
  38, 44, 31, 25, 42, 76, 88, 64, 38, 28, 24, 30, 22, 18,
];

const FAQ_ITEMS: FaqItem[] = [
  {
    question: "I bought CutClip v1. How does the v2 upgrade work?",
    answer:
      "Your CutClip v1.x license keeps working forever. When you're ready for the v2 Creator Studio (macOS + Windows, 9:16 framing, Split L/R, captions, Auto-Highlights, and MCP), existing v1 buyers get 50% off CutClip v2 Pro ($14.50 instead of $29). Once purchased, paste your Polar license key inside CutClip to unlock Pro. Licenses are version-wise: one payment covers every v2.x update, and v3 will always be an optional upgrade.",
  },
  {
    question: "Do my videos get uploaded anywhere?",
    answer:
      "Never. Downloading, cutting, reframing, caption burn-in, and encoding all run locally on your machine using managed FFmpeg, yt-dlp, and Deno binaries. There is no cloud render queue, no upload wait, and no account required to clip.",
  },
  {
    question: "Is the Network Shield (Proxy & Browser Cookies) safe for my IP and system?",
    answer:
      "Yes. App-Scoped Proxy Shield routes only CutClip's own traffic (yt-dlp, captions, and stream previews) through your HTTP, HTTPS, or SOCKS5/socks5h proxy — your browser and OS stay untouched. Optional local Browser Cookies fix YouTube bot-checks without leaving your machine, and section-only downloads + batch pacing minimize request load.",
  },
  {
    question: "Is it notarized on macOS, and which Windows versions work?",
    answer:
      "Yes. CutClip v2 for macOS is signed with our Ideaplexa LLC Developer ID and Apple notarized as a Universal binary (Apple Silicon + Intel) for macOS 13+. Windows builds target 64-bit Windows 10 and Windows 11 with WebView2.",
  },
  {
    question: "What can I do on the Free tier, and what is your refund policy?",
    answer:
      "Free includes unlimited single-clip MP4 video exports and 320 kbps MP3 audio exports in Original aspect ratio from both local files and YouTube URLs on macOS and Windows — with Fast Cut, Precise Cut, live preview of 9:16 framing, and zero watermarks. Because you can install and test CutClip on your own machine for free before buying, all Pro and Team license sales are strictly final and non-refundable.",
  },
];

function WindowsIcon({ className = "h-4 w-4" }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 16 16"
      fill="currentColor"
      aria-hidden="true"
      className={className}
    >
      <path d="M0 2.3 6.5 1.4v6.2H0V2.3zm7.3-1L16 0v7.6H7.3V1.3zM0 8.4h6.5v6.2L0 13.7V8.4zm7.3 0H16V16l-8.7-1.3V8.4z" />
    </svg>
  );
}

export default function HomePage() {
  return (
    <div className="min-h-screen bg-[#090B10] text-[#F4F5F8] overflow-x-clip">
      {/* Sticky Navigation */}
      <header className="sticky top-0 z-50 border-b border-white/[0.07] bg-[#090B10]/80 backdrop-blur-xl">
        <div className="mx-auto flex h-16 max-w-[1160px] items-center justify-between px-4 sm:px-6">
          <Link href="/" className="flex items-center gap-2.5 group">
            <Image
              src="/v2/appicon.png"
              alt="CutClip"
              width={28}
              height={28}
              className="rounded-lg shadow-sm ring-1 ring-white/15"
              priority
            />
            <span className="font-display text-[15px] font-semibold tracking-tight text-white">
              CutClip
            </span>
            <span className="rounded-md border border-white/10 bg-white/[0.05] px-1.5 py-0.5 font-mono text-[11px] font-medium text-[#94A3B8]">
              {siteConfig.version}
            </span>
          </Link>

          <nav
            aria-label="Primary"
            className="hidden items-center gap-7 text-[13px] font-medium text-[#94A3B8] md:flex"
          >
            <a
              href="#features"
              className="transition-colors hover:text-white"
            >
              Features
            </a>
            <a
              href="#compare"
              className="transition-colors hover:text-white"
            >
              v1 vs v2
            </a>
            <a href="#mcp" className="transition-colors hover:text-white">
              MCP
            </a>
            <a
              href="#pricing"
              className="transition-colors hover:text-white"
            >
              Pricing
            </a>
          </nav>

          <div className="flex items-center gap-3">
            <a
              href={siteConfig.githubUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="hidden items-center gap-1.5 text-[13px] font-medium text-[#94A3B8] transition-colors hover:text-white sm:inline-flex"
            >
              <Github className="h-4 w-4" />
              GitHub
            </a>
            <a
              href={siteConfig.macosDmgUrl}
              className="inline-flex items-center gap-1.5 rounded-lg bg-[#6366F1] px-3.5 py-2 text-[13px] font-medium text-white shadow-[0_6px_20px_-4px_rgba(99,102,241,0.55)] transition-colors hover:bg-[#5558E6]"
            >
              <Download className="h-3.5 w-3.5" />
              Download Free
            </a>
          </div>
        </div>
      </header>

      <main>
        {/* Hero Section */}
        <section className="hero-glow relative pt-14 pb-20 sm:pt-20 sm:pb-28">
          <div className="mx-auto max-w-[1160px] px-4 sm:px-6">
            <div className="mx-auto max-w-3xl text-center">
              <div className="mb-6 inline-flex items-center gap-2 rounded-full border border-white/10 bg-[#0E111A]/90 px-3 py-1 text-xs text-[#CBD5E1] shadow-sm">
                <span className="rounded-full bg-[#F59E0B] px-1.5 py-0.5 font-mono text-[10px] font-bold tracking-wider text-[#090B10]">
                  NEW
                </span>
                <span>
                  CutClip 2.0 — macOS &amp; Windows, auto-captions, Split L/R &amp; native MCP
                </span>
              </div>

              <h1 className="font-display text-4xl font-bold tracking-[-0.03em] text-white sm:text-6xl sm:leading-[1.05]">
                Any video in.
                <br />
                Ready-to-post clips out.
                <br />
                <span className="bg-gradient-to-b from-white via-white to-[#A5B4FC] bg-clip-text text-transparent">
                  Three clicks, all local.
                </span>
              </h1>

              <p className="mx-auto mt-5 max-w-2xl text-[15px] leading-relaxed text-[#94A3B8] sm:text-[17px]">
                Paste a YouTube link or drop any local video—streams, tutorials,
                demos, or podcasts. Frame it 9:16, burn in captions, and export
                on your own Mac or Windows PC. No uploads, no watermarks, no
                monthly bill.
              </p>

              {/* Download CTAs */}
              <div className="mt-8 flex flex-col items-center justify-center gap-3 sm:flex-row">
                <a
                  href={siteConfig.macosDmgUrl}
                  className="inline-flex w-full items-center justify-center gap-2.5 rounded-xl bg-[#6366F1] px-6 py-3.5 text-sm font-semibold text-white shadow-[0_12px_32px_-8px_rgba(99,102,241,0.65)] transition-all hover:bg-[#5558E6] sm:w-auto"
                >
                  <Apple className="h-4 w-4" />
                  Download for macOS — Free
                </a>
                <a
                  href={siteConfig.windowsDownloadUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="inline-flex w-full items-center justify-center gap-2.5 rounded-xl border border-white/12 bg-[#0E111A] px-6 py-3.5 text-sm font-medium text-white transition-colors hover:border-white/25 hover:bg-[#141826] sm:w-auto"
                >
                  <WindowsIcon className="h-3.5 w-3.5 text-[#94A3B8]" />
                  <span>Windows 64-bit</span>
                  <span className="rounded bg-white/[0.06] px-1.5 py-0.5 font-mono text-[10px] text-[#94A3B8]">
                    Installer
                  </span>
                </a>
              </div>

              {/* Trust Strip */}
              <div className="mt-6 flex flex-wrap items-center justify-center gap-x-5 gap-y-2 text-xs text-[#94A3B8]">
                <span className="inline-flex items-center gap-1.5">
                  <Shield className="h-3.5 w-3.5 text-[#F59E0B]" />
                  Apple Notarized
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <Sparkles className="h-3.5 w-3.5 text-[#F59E0B]" />
                  No watermark
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <Scissors className="h-3.5 w-3.5 text-[#F59E0B]" />
                  Unlimited Free single clips
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <Monitor className="h-3.5 w-3.5 text-[#F59E0B]" />
                  Apple Silicon · Intel · Win 64-bit
                </span>
              </div>
            </div>

            {/* Hero Product Composition: Studio Window -> Export Flow -> 9:16 Reel */}
            <div className="relative mt-14 sm:mt-16">
              {/* Desktop Export Flow Callout */}
              <div className="pointer-events-none hidden lg:flex items-center justify-end pr-[17%] mb-3">
                <div className="inline-flex items-center gap-2 rounded-full border border-[#F59E0B]/30 bg-[#0E111A]/95 px-3 py-1 font-mono text-[11px] text-[#F59E0B] shadow-lg">
                  <span>Export Selection (15s)</span>
                  <ArrowRight className="h-3 w-3" />
                </div>
              </div>

              <div className="grid grid-cols-1 items-center gap-6 lg:grid-cols-12 lg:gap-7">
                {/* Main Studio Window */}
                <div className="lg:col-span-9">
                  <div className="overflow-hidden rounded-2xl border border-white/10 bg-[#0E111A] shadow-[0_30px_90px_-20px_rgba(0,0,0,0.9)]">
                    <Image
                      src="/v2/studio-captions-crop.png"
                      alt="CutClip v2 Studio showing live 9:16 crop overlay, auto-fetched captions, and one-click clipper presets"
                      width={1440}
                      height={900}
                      className="h-auto w-full object-cover"
                      priority
                    />
                  </div>
                  <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1 font-mono text-[11px] text-[#64748B] tabular-timecode">
                    <span className="text-[#F59E0B]">IN 00:00.0</span>
                    <span className="text-[#F59E0B]">OUT 00:15.0</span>
                    <span>Studio — YouTube URL, 60 caption cues auto-fetched</span>
                  </div>
                </div>

                {/* Vertical 9:16 Output Phone Frame */}
                <div className="mx-auto w-full max-w-[260px] lg:col-span-3 lg:max-w-none">
                  <div className="relative rounded-[28px] border border-white/15 bg-[#0E111A] p-2.5 shadow-[0_28px_80px_-18px_rgba(0,0,0,0.95)] ring-1 ring-white/5">
                    <div className="mb-2 flex items-center justify-between px-3 pt-1 font-mono text-[10px] text-[#64748B]">
                      <span>9:16</span>
                      <span>SPLIT L/R · 1080×1920</span>
                    </div>
                    <div className="overflow-hidden rounded-[20px] border border-white/10 bg-black">
                      <Image
                        src="/v2/exported-reel-split.png"
                        alt="Exported 1080x1920 vertical Split L/R clip with wrapped burned-in captions"
                        width={540}
                        height={960}
                        className="h-auto w-full object-cover"
                        priority
                      />
                    </div>
                  </div>
                  <p className="mt-3 text-center font-mono text-[11px] text-[#64748B]">
                    Exported 1080×1920 MP4 + .srt
                  </p>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* 00:15 — Features Bento */}
        <section
          id="features"
          className="scroll-mt-20 border-t border-white/[0.06] py-20 sm:py-28"
        >
          <div className="mx-auto max-w-[1160px] px-4 sm:px-6">
            <div className="mb-10 flex flex-col justify-between gap-4 md:flex-row md:items-end">
              <div>
                <p className="font-mono text-[11px] font-medium tracking-[0.12em] text-[#F59E0B] uppercase tabular-timecode">
                  00:15 — The 3-click clipper
                </p>
                <h2 className="mt-2 font-display text-3xl font-bold tracking-[-0.025em] text-white sm:text-4xl">
                  Load. Frame. Export. Everything
                  <br className="hidden sm:inline" /> between is already done for you.
                </h2>
              </div>
              <p className="max-w-xs text-sm leading-relaxed text-[#94A3B8] md:text-right">
                Every feature runs on-device with managed FFmpeg + yt-dlp.
                Nothing leaves your machine.
              </p>
            </div>

            <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
              {/* Bento 1: Draggable 9:16 Framing & Split L/R */}
              <div className="studio-card flex flex-col justify-between rounded-2xl p-6 lg:col-span-7">
                <div>
                  <div className="flex items-center gap-2">
                    <Layers className="h-4 w-4 text-[#F59E0B]" />
                    <h3 className="font-display text-lg font-semibold text-white">
                      Draggable 9:16 framing &amp; Split L/R
                    </h3>
                    <span className="rounded bg-[#F59E0B]/15 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[#F59E0B]">
                      PRO
                    </span>
                  </div>
                  <p className="mt-2 text-sm leading-relaxed text-[#94A3B8]">
                    Drag the focus box onto any subject or snap Left / Center /
                    Right. Switch to Full-Width Blur BG for tutorials &amp;
                    gaming, or Split L/R to stack two speakers Top / Bottom.
                  </p>
                </div>

                <div className="mt-6 grid grid-cols-2 gap-3 sm:grid-cols-4">
                  {/* Focus Left */}
                  <div className="space-y-2 text-center">
                    <div className="relative aspect-[9/14] overflow-hidden rounded-xl border border-white/10 bg-[#090B10]">
                      <Image
                        src="/v2/studio-playback.png"
                        alt="Focus Left crop mode"
                        fill
                        sizes="(max-width: 768px) 45vw, 150px"
                        className="object-cover object-[20%_48%] scale-125"
                      />
                    </div>
                    <div>
                      <p className="text-xs font-medium text-white">Focus Left</p>
                      <p className="font-mono text-[10px] text-[#64748B]">
                        CROP · LEFT
                      </p>
                    </div>
                  </div>

                  {/* Focus Right */}
                  <div className="space-y-2 text-center">
                    <div className="relative aspect-[9/14] overflow-hidden rounded-xl border border-white/10 bg-[#090B10]">
                      <Image
                        src="/v2/studio-playback.png"
                        alt="Focus Right crop mode"
                        fill
                        sizes="(max-width: 768px) 45vw, 150px"
                        className="object-cover object-[54%_48%] scale-125"
                      />
                    </div>
                    <div>
                      <p className="text-xs font-medium text-white">Focus Right</p>
                      <p className="font-mono text-[10px] text-[#64748B]">
                        CROP · RIGHT
                      </p>
                    </div>
                  </div>

                  {/* Blur BG */}
                  <div className="space-y-2 text-center">
                    <div className="relative aspect-[9/14] overflow-hidden rounded-xl border border-white/10 bg-[#090B10]">
                      <Image
                        src="/v2/studio-playback.png"
                        alt="Full-width Blur BG backdrop"
                        fill
                        sizes="(max-width: 768px) 45vw, 150px"
                        className="object-cover object-[36%_48%] blur-md scale-125 opacity-60"
                      />
                      <div className="absolute inset-x-1.5 top-1/2 -translate-y-1/2 aspect-video overflow-hidden rounded-md border border-white/15 shadow-lg">
                        <Image
                          src="/v2/studio-playback.png"
                          alt="Full-width foreground frame"
                          fill
                          sizes="140px"
                          className="object-cover object-[35%_48%]"
                        />
                      </div>
                    </div>
                    <div>
                      <p className="text-xs font-medium text-white">Blur BG</p>
                      <p className="font-mono text-[10px] text-[#64748B]">
                        FULL · WIDTH
                      </p>
                    </div>
                  </div>

                  {/* Split L/R */}
                  <div className="space-y-2 text-center">
                    <div className="relative aspect-[9/14] overflow-hidden rounded-xl border border-[#F59E0B]/50 bg-[#090B10] shadow-[0_0_24px_-8px_rgba(245,158,11,0.45)]">
                      <Image
                        src="/v2/exported-reel-split.png"
                        alt="Split L/R stacked vertical frame"
                        fill
                        sizes="(max-width: 768px) 45vw, 150px"
                        className="object-cover"
                      />
                    </div>
                    <div>
                      <p className="text-xs font-medium text-[#F59E0B]">
                        Split L/R
                      </p>
                      <p className="font-mono text-[10px] text-[#F59E0B]/80">
                        TOP / BOTTOM
                      </p>
                    </div>
                  </div>
                </div>
              </div>

              {/* Bento 2: 1-Click Auto-Captions */}
              <div className="studio-card flex flex-col justify-between rounded-2xl p-6 lg:col-span-5">
                <div>
                  <div className="flex items-center gap-2">
                    <Subtitles className="h-4 w-4 text-[#F59E0B]" />
                    <h3 className="font-display text-lg font-semibold text-white">
                      1-click captions, burned in
                    </h3>
                    <span className="rounded bg-[#F59E0B]/15 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[#F59E0B]">
                      PRO
                    </span>
                  </div>
                  <p className="mt-2 text-sm leading-relaxed text-[#94A3B8]">
                    Auto-fetch YouTube subtitles or drop your own{" "}
                    <code className="font-mono text-xs text-white/90">.srt</code>.
                    CutClip wraps them cleanly for 9:16 margins and exports a
                    matching sidecar file.
                  </p>
                </div>

                <div className="mt-6 space-y-3">
                  <div className="flex items-center justify-center rounded-xl border border-white/10 bg-[#090B10] px-5 py-7 text-center">
                    <p
                      className="font-display text-lg font-extrabold leading-tight tracking-tight text-white sm:text-xl"
                      style={{
                        textShadow:
                          "0 2px 10px rgba(0,0,0,0.95), 0 0 2px rgba(0,0,0,1)",
                      }}
                    >
                      Okay, let me ask you
                      <br />
                      some wild stuff then.
                    </p>
                  </div>

                  <div className="rounded-xl border border-white/[0.07] bg-[#090B10] p-3.5 font-mono text-[11px] leading-relaxed text-[#94A3B8]">
                    <div className="mb-1.5 flex items-center justify-between text-[10px] text-[#64748B]">
                      <span>clip-001.srt</span>
                      <span className="text-[#10B981]">UTF-8 · Wrapped</span>
                    </div>
                    <p className="text-[#64748B]">12</p>
                    <p className="text-[#F59E0B]">00:00:12,420 --&gt; 00:00:15,000</p>
                    <p className="text-[#E2E8F0]">Okay, let me ask you</p>
                    <p className="text-[#E2E8F0]">some wild stuff then.</p>
                  </div>
                </div>
              </div>

              {/* Bento 3: Auto-Highlights */}
              <div className="studio-card flex flex-col justify-between rounded-2xl p-6 lg:col-span-6">
                <div>
                  <div className="flex items-center gap-2">
                    <Flame className="h-4 w-4 text-[#F59E0B]" />
                    <h3 className="font-display text-lg font-semibold text-white">
                      Auto-Highlights
                    </h3>
                    <span className="rounded bg-[#F59E0B]/15 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[#F59E0B]">
                      PRO
                    </span>
                  </div>
                  <p className="mt-2 text-sm leading-relaxed text-[#94A3B8]">
                    Finds the moments worth clipping before you scrub: YouTube
                    Most Replayed heatmaps, chapter markers, and RMS
                    vocal-energy spikes, ranked as Peaks.
                  </p>
                </div>

                <div className="mt-6 rounded-xl border border-white/[0.07] bg-[#090B10] p-4">
                  <div className="mb-3 flex items-center justify-between font-mono text-[10px]">
                    <span className="rounded bg-[#F59E0B]/15 px-2 py-0.5 text-[#F59E0B]">
                      Peak 1 · 07:17
                    </span>
                    <span className="rounded bg-[#F59E0B]/15 px-2 py-0.5 text-[#F59E0B]">
                      Peak 2 · 21:58
                    </span>
                  </div>

                  <div className="flex h-24 items-end gap-1">
                    {HEATMAP_BARS.map((height, index) => {
                      const isPeak =
                        index === 8 || index === 9 || index === 24 || index === 25;
                      const isWarm =
                        index === 7 || index === 10 || index === 23 || index === 26;
                      return (
                        <div
                          key={index}
                          style={{ height: `${height}%` }}
                          className={`flex-1 rounded-t-sm transition-all ${
                            isPeak
                              ? "bg-[#F59E0B]"
                              : isWarm
                                ? "bg-[#F59E0B]/45"
                                : "bg-white/15"
                          }`}
                        />
                      );
                    })}
                  </div>

                  <div className="mt-3 flex items-center justify-between border-t border-white/[0.06] pt-2.5 font-mono text-[10px] text-[#64748B] tabular-timecode">
                    <span>00:00</span>
                    <span>Intro</span>
                    <span>Key Moment</span>
                    <span>Q&amp;A</span>
                  </div>

                  <div className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-[11px] text-[#94A3B8]">
                    <span className="inline-flex items-center gap-1.5">
                      <span className="h-2 w-2 rounded-full bg-[#F59E0B]" />
                      Most Replayed peak
                    </span>
                    <span className="inline-flex items-center gap-1.5">
                      <span className="h-2 w-2 rounded-full bg-white/30" />
                      Chapter marker
                    </span>
                    <span className="inline-flex items-center gap-1.5">
                      <span className="h-2 w-2 rounded-full bg-[#6366F1]" />
                      RMS vocal spike
                    </span>
                  </div>
                </div>
              </div>

              {/* Bento 4: Section Downloads & Proxy Shield */}
              <div className="studio-card flex flex-col justify-between rounded-2xl p-6 lg:col-span-6">
                <div>
                  <div className="flex items-center gap-2">
                    <Zap className="h-4 w-4 text-[#F59E0B]" />
                    <h3 className="font-display text-lg font-semibold text-white">
                      10× faster section downloads
                    </h3>
                  </div>
                  <p className="mt-2 text-sm leading-relaxed text-[#94A3B8]">
                    CutClip pulls only the seconds you marked instead of the
                    full multi-hour video — then routes it through an app-scoped
                    proxy if you need one.
                  </p>
                </div>

                <div className="mt-6 space-y-3">
                  <div className="rounded-xl border border-white/[0.07] bg-[#090B10] p-4 space-y-4">
                    <div>
                      <div className="mb-1.5 flex items-center justify-between text-xs">
                        <span className="text-[#94A3B8]">Full video download</span>
                        <span className="font-mono text-[11px] text-[#64748B] tabular-timecode">
                          2h video · full stream
                        </span>
                      </div>
                      <div className="h-2 w-full overflow-hidden rounded-full bg-white/[0.06]">
                        <div className="h-full w-full rounded-full bg-white/20" />
                      </div>
                    </div>

                    <div>
                      <div className="mb-1.5 flex items-center justify-between text-xs">
                        <span className="font-medium text-white">
                          CutClip section download
                        </span>
                        <span className="font-mono text-[11px] text-[#A5B4FC] tabular-timecode">
                          00:15 marked · segment only
                        </span>
                      </div>
                      <div className="h-2 w-full overflow-hidden rounded-full bg-white/[0.06]">
                        <div className="h-full w-[14%] rounded-full bg-[#6366F1]" />
                      </div>
                    </div>
                  </div>

                  {/* Proxy Shield Status Row */}
                  <div className="flex items-center justify-between gap-3 rounded-xl border border-[#6366F1]/25 bg-[#6366F1]/[0.07] px-4 py-3">
                    <div className="flex items-center gap-3 min-w-0">
                      <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[#6366F1]/15 text-[#A5B4FC]">
                        <Lock className="h-4 w-4" />
                      </div>
                      <div className="min-w-0">
                        <p className="text-xs font-semibold text-white">
                          App-Scoped Proxy Shield
                        </p>
                        <p className="truncate font-mono text-[11px] text-[#94A3B8]">
                          socks5h://127.0.0.1:1080 — CutClip only, system untouched
                        </p>
                      </div>
                    </div>
                    <span className="inline-flex h-5 w-9 shrink-0 items-center rounded-full bg-[#6366F1] p-0.5 justify-end">
                      <span className="h-4 w-4 rounded-full bg-white shadow" />
                    </span>
                  </div>
                </div>
              </div>

              {/* Bento 5: Full-Width Native MCP Server */}
              <div
                id="mcp"
                className="studio-card scroll-mt-24 grid grid-cols-1 items-center gap-6 rounded-2xl p-6 sm:p-7 lg:col-span-12 lg:grid-cols-12"
              >
                <div className="lg:col-span-5">
                  <div className="inline-flex items-center gap-1.5 rounded-full border border-[#6366F1]/30 bg-[#6366F1]/10 px-2.5 py-1 font-mono text-[11px] text-[#A5B4FC]">
                    <Terminal className="h-3 w-3" />
                    Native MCP server
                  </div>
                  <h3 className="mt-4 font-display text-2xl font-bold tracking-tight text-white">
                    Let your agent find the clips. You approve the cut.
                  </h3>
                  <p className="mt-3 text-sm leading-relaxed text-[#94A3B8]">
                    Run{" "}
                    <code className="rounded bg-white/[0.07] px-1.5 py-0.5 font-mono text-xs text-white">
                      cutclip --mcp
                    </code>{" "}
                    or click Set up inside the app. Claude Code, Cursor, and
                    Codex can inspect media, scan highlights, push clip ranges
                    onto your live timeline, and queue a batch export — while
                    you watch every edit land in the Studio.
                  </p>
                  <div className="mt-5 flex flex-wrap gap-2">
                    {["Claude Code", "Cursor", "Codex"].map((client) => (
                      <span
                        key={client}
                        className="inline-flex items-center gap-1.5 rounded-lg border border-white/10 bg-[#090B10] px-3 py-1.5 text-xs font-medium text-[#CBD5E1]"
                      >
                        <Check className="h-3 w-3 text-[#10B981]" />
                        {client}
                      </span>
                    ))}
                  </div>
                </div>

                <div className="lg:col-span-7">
                  <div className="overflow-hidden rounded-xl border border-white/10 bg-[#07090E] font-mono text-xs shadow-2xl">
                    <div className="flex items-center justify-between border-b border-white/[0.07] bg-[#0C0F17] px-4 py-2.5 text-[11px] text-[#64748B]">
                      <div className="flex items-center gap-1.5">
                        <span className="h-2.5 w-2.5 rounded-full bg-white/15" />
                        <span className="h-2.5 w-2.5 rounded-full bg-white/15" />
                        <span className="h-2.5 w-2.5 rounded-full bg-white/15" />
                      </div>
                      <span>claude — cutclip --mcp</span>
                      <span className="text-[#10B981]">stdio</span>
                    </div>
                    <div className="space-y-2.5 p-4 sm:p-5 leading-relaxed">
                      <p className="text-[#E2E8F0]">
                        <span className="text-[#64748B]">$</span> claude mcp add
                        cutclip -- cutclip --mcp
                      </p>
                      <p className="text-[#10B981]">
                        ✓ cutclip connected · 6 tools (inspect_media,
                        find_highlights, get_transcript, ...)
                      </p>
                      <p className="pt-1 text-[#A5B4FC]">
                        &gt; Find the 3 best 30s moments in this video and queue
                        Reels
                      </p>
                      <div className="space-y-2 border-l border-white/10 pl-3.5 text-[11px] sm:text-xs">
                        <div>
                          <p className="text-white">
                            <span className="text-[#F59E0B]">●</span>{" "}
                            find_highlights{" "}
                            <span className="text-[#64748B]">
                              (source: &quot;youtube:...&quot;, max_peaks: 3)
                            </span>
                          </p>
                          <p className="text-[#94A3B8]">
                            ↳ 3 peaks · 07:17 · 1:04:52 · 1:21:58
                          </p>
                        </div>
                        <div>
                          <p className="text-white">
                            <span className="text-[#F59E0B]">●</span>{" "}
                            set_timeline_clips{" "}
                            <span className="text-[#64748B]">(ranges: 3)</span>
                          </p>
                          <p className="text-[#94A3B8]">
                            ↳ Loaded 3 clips onto live Studio timeline
                          </p>
                        </div>
                        <div>
                          <p className="text-white">
                            <span className="text-[#F59E0B]">●</span>{" "}
                            export_clips{" "}
                            <span className="text-[#64748B]">
                              (aspect: &quot;9:16&quot;, burn_captions: true)
                            </span>
                          </p>
                          <p className="text-[#10B981]">
                            ↳ Queued 3 clips · 1080×1920 MP4 + .srt
                          </p>
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* 00:30 — v1 vs v2 Comparison */}
        <section
          id="compare"
          className="scroll-mt-20 border-t border-white/[0.06] py-20 sm:py-28"
        >
          <div className="mx-auto max-w-[1160px] px-4 sm:px-6">
            <div className="mb-10 flex flex-col justify-between gap-4 md:flex-row md:items-end">
              <div>
                <p className="font-mono text-[11px] font-medium tracking-[0.12em] text-[#F59E0B] uppercase tabular-timecode">
                  00:30 — v1 vs v2
                </p>
                <h2 className="mt-2 font-display text-3xl font-bold tracking-[-0.025em] text-white sm:text-4xl">
                  v1 trimmed a video. v2 is the
                  <br className="hidden sm:inline" /> whole clipping studio.
                </h2>
              </div>
              <p className="max-w-xs text-sm leading-relaxed text-[#94A3B8] md:text-right">
                Same native speed, same one-time price model. Everything below
                ships in v2.0.
              </p>
            </div>

            {/* Matrix */}
            <div className="studio-card overflow-hidden rounded-2xl">
              <div className="overflow-x-auto">
                <table className="w-full min-w-[680px] border-collapse text-left">
                  <thead>
                    <tr className="border-b border-white/[0.08] bg-white/[0.02]">
                      <th className="px-5 py-4 font-mono text-[11px] font-medium uppercase tracking-wider text-[#64748B]">
                        Capability
                      </th>
                      <th className="px-5 py-4">
                        <p className="text-sm font-semibold text-[#94A3B8]">
                          CutClip v1
                        </p>
                        <p className="font-mono text-[11px] font-normal text-[#64748B]">
                          Legacy · macOS only
                        </p>
                      </th>
                      <th className="px-5 py-4">
                        <div className="flex items-center gap-2">
                          <span className="text-sm font-semibold text-white">
                            CutClip v2
                          </span>
                          <span className="rounded bg-[#F59E0B] px-1.5 py-0.5 font-mono text-[10px] font-bold text-[#090B10]">
                            NEW
                          </span>
                        </div>
                        <p className="font-mono text-[11px] font-normal text-[#94A3B8]">
                          Creator Studio · macOS + Windows
                        </p>
                      </th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-white/[0.06] text-sm">
                    {COMPARISON_ROWS.map((row) => (
                      <tr
                        key={row.capability}
                        className="transition-colors hover:bg-white/[0.02]"
                      >
                        <td className="px-5 py-3.5 font-medium text-[#E2E8F0]">
                          {row.capability}
                        </td>
                        <td className="px-5 py-3.5 text-[#64748B]">
                          {row.v1 === "Not available" ? "— Not available" : row.v1}
                        </td>
                        <td className="px-5 py-3.5 text-white">
                          <span className="inline-flex items-center gap-2">
                            <Check className="h-4 w-4 shrink-0 text-[#10B981]" />
                            {row.v2}
                          </span>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>

            {/* Amber v1 -> v2 50% Off Upgrade Note */}
            <div className="mt-6 flex flex-col items-start justify-between gap-5 rounded-2xl border border-[#F59E0B]/30 bg-[#F59E0B]/[0.07] p-5 sm:flex-row sm:items-center sm:p-6">
              <div className="flex items-start gap-4">
                <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-[#F59E0B] text-[#090B10] shadow-md">
                  <KeyRound className="h-5 w-5" />
                </div>
                <div>
                  <h3 className="font-display text-base font-semibold text-white">
                    Own CutClip v1? Upgrade to v2 Pro for 50% off ($14.50).
                  </h3>
                  <p className="mt-1 max-w-2xl text-sm leading-relaxed text-[#CBD5E1]">
                    CutClip v1.x stays yours to use forever. Ready for the v2
                    Creator Studio on macOS &amp; Windows? Existing v1 owners get
                    50% off CutClip v2 Pro. Going forward, licenses are
                    version-wise: one payment covers every v2.x release, and v3
                    will always be an optional upgrade.
                  </p>
                </div>
              </div>
              <a
                href={siteConfig.v1UpgradeUrl}
                className="inline-flex shrink-0 items-center gap-2 rounded-lg border border-[#F59E0B]/50 bg-[#F59E0B]/15 px-4 py-2.5 text-xs font-semibold text-[#FCD34D] transition-colors hover:bg-[#F59E0B]/25"
              >
                Claim 50% off v1 upgrade
                <ArrowRight className="h-3.5 w-3.5" />
              </a>
            </div>
          </div>
        </section>

        {/* 00:45 — Version-Wise Pricing */}
        <section
          id="pricing"
          className="scroll-mt-20 border-t border-white/[0.06] py-20 sm:py-28"
        >
          <div className="mx-auto max-w-[1160px] px-4 sm:px-6">
            <div className="mx-auto max-w-2xl text-center">
              <p className="font-mono text-[11px] font-medium tracking-[0.12em] text-[#F59E0B] uppercase tabular-timecode">
                00:45 — Pricing
              </p>
              <h2 className="mt-2 font-display text-3xl font-bold tracking-[-0.025em] text-white sm:text-4xl">
                Pay once per major version.
                <br />
                No monthly SaaS tax.
              </h2>
              <p className="mt-3 text-sm leading-relaxed text-[#94A3B8] sm:text-base">
                Single clips are free forever. Pro unlocks the Creator Studio
                for every v2.x release — v3 will be an optional upgrade, never a
                forced one.
              </p>
            </div>

            <div className="mt-12 grid grid-cols-1 gap-6 lg:grid-cols-3">
              {/* Free Tier */}
              <div className="studio-card flex flex-col rounded-2xl p-6 sm:p-7">
                <div className="flex items-center justify-between">
                  <h3 className="font-display text-base font-semibold text-white">
                    Free
                  </h3>
                </div>
                <div className="mt-3 flex items-baseline gap-2">
                  <span className="font-display text-4xl font-bold tracking-tight text-white">
                    $0
                  </span>
                  <span className="font-mono text-xs text-[#64748B]">
                    forever
                  </span>
                </div>
                <p className="mt-2 text-sm text-[#94A3B8]">
                  For quick, single clips from any source.
                </p>

                <a
                  href={siteConfig.macosDmgUrl}
                  className="mt-6 inline-flex w-full items-center justify-center rounded-lg border border-white/12 bg-white/[0.04] px-4 py-2.5 text-sm font-medium text-white transition-colors hover:border-white/20 hover:bg-white/[0.08]"
                >
                  Download Free
                </a>

                <ul className="mt-6 space-y-3 border-t border-white/[0.07] pt-6 text-sm text-[#CBD5E1]">
                  {[
                    "Unlimited single-clip MP4 exports",
                    "320 kbps MP3 audio exports",
                    "Original aspect ratio + live 9:16 preview",
                    "Fast Cut & Precise Cut modes",
                    "Local files & YouTube URLs",
                    "macOS & Windows · zero watermarks",
                  ].map((item) => (
                    <li key={item} className="flex items-start gap-2.5">
                      <Check className="mt-0.5 h-4 w-4 shrink-0 text-[#64748B]" />
                      <span>{item}</span>
                    </li>
                  ))}
                </ul>
              </div>

              {/* CutClip v2 Pro */}
              <div className="relative flex flex-col rounded-2xl border border-[#6366F1]/60 bg-gradient-to-b from-[#13172A] to-[#0E111A] p-6 shadow-[0_24px_70px_-20px_rgba(99,102,241,0.38)] sm:p-7">
                <div className="flex items-center justify-between gap-2">
                  <h3 className="font-display text-base font-semibold text-white">
                    CutClip v2 Pro
                  </h3>
                  <span className="rounded-full bg-[#6366F1] px-2.5 py-0.5 text-[11px] font-semibold text-white">
                    Most popular
                  </span>
                </div>
                <div className="mt-3 flex flex-wrap items-baseline gap-x-2.5 gap-y-1">
                  <span className="font-display text-xl font-medium text-[#64748B] line-through">
                    $49
                  </span>
                  <span className="font-display text-4xl font-bold tracking-tight text-white">
                    $29
                  </span>
                  <span className="rounded-md border border-[#F59E0B]/30 bg-[#F59E0B]/10 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[#FCD34D]">
                    Launch price · Save $20
                  </span>
                </div>
                <p className="mt-1.5 font-mono text-[11px] text-[#A5B4FC]">
                  one-time · 2 devices · all v2.x updates
                </p>
                <p className="mt-2 text-sm text-[#CBD5E1]">
                  The full Creator Studio, 100% local, forever.
                </p>

                <div className="mt-6">
                  <BuyButton tier="pro" label="Get v2 Pro — $29" />
                </div>

                <ul className="mt-6 space-y-3 border-t border-white/10 pt-6 text-sm text-[#E2E8F0]">
                  {[
                    "Everything in Free",
                    "Batch multi-clip exports",
                    "9:16 / 1:1 draggable crop · Blur BG · Split L/R",
                    "1-click auto-captions · burn-in + .srt",
                    "Auto-Highlights peaks & chapters",
                    "Discord <10MB · GIF · ProRes presets",
                    "Native MCP server · Network Shield (Proxy & Cookies)",
                    "2 device activations + all v2.x updates",
                  ].map((item) => (
                    <li key={item} className="flex items-start gap-2.5">
                      <Check className="mt-0.5 h-4 w-4 shrink-0 text-[#F59E0B]" />
                      <span>{item}</span>
                    </li>
                  ))}
                </ul>
              </div>

              {/* Team / Agency */}
              <div className="studio-card flex flex-col rounded-2xl p-6 sm:p-7">
                <div className="flex items-center justify-between">
                  <h3 className="font-display text-base font-semibold text-white">
                    Team / Agency
                  </h3>
                </div>
                <div className="mt-3 flex flex-wrap items-baseline gap-x-2.5 gap-y-1">
                  <span className="font-display text-xl font-medium text-[#64748B] line-through">
                    $99
                  </span>
                  <span className="font-display text-4xl font-bold tracking-tight text-white">
                    $79
                  </span>
                  <span className="rounded-md border border-[#10B981]/30 bg-[#10B981]/10 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[#6EE7B7]">
                    Launch price · Save $20
                  </span>
                </div>
                <p className="mt-1.5 font-mono text-[11px] text-[#64748B]">
                  one-time · 5 devices · all v2.x updates
                </p>
                <p className="mt-2 text-sm text-[#94A3B8]">
                  For clipping teams, editors, and agencies.
                </p>

                <div className="mt-6">
                  <BuyButton tier="team" label="Get 5 seats — $79" />
                </div>

                <ul className="mt-6 space-y-3 border-t border-white/[0.07] pt-6 text-sm text-[#CBD5E1]">
                  {[
                    "Everything in CutClip v2 Pro",
                    "5 device activations via Polar",
                    "Priority Discord support",
                    "Shared MCP & batch clipper workflows",
                    "All v2.x updates included",
                  ].map((item) => (
                    <li key={item} className="flex items-start gap-2.5">
                      <Check className="mt-0.5 h-4 w-4 shrink-0 text-[#10B981]" />
                      <span>{item}</span>
                    </li>
                  ))}
                </ul>
              </div>
            </div>

            <div className="mt-8 flex flex-wrap items-center justify-center gap-x-6 gap-y-2 text-xs text-[#64748B]">
              <span>Checkout &amp; license keys via Polar</span>
              <span>•</span>
              <span>Try Free first — all license sales are final &amp; non-refundable</span>
              <span>•</span>
              <span>v1 owners: 50% off v2 Pro ($14.50)</span>
            </div>
          </div>
        </section>

        {/* 01:00 — FAQ */}
        <section
          id="faq"
          className="scroll-mt-20 border-t border-white/[0.06] py-20 sm:py-28"
        >
          <div className="mx-auto max-w-[1160px] px-4 sm:px-6">
            <div className="grid grid-cols-1 gap-10 lg:grid-cols-12">
              <div className="lg:col-span-4">
                <p className="font-mono text-[11px] font-medium tracking-[0.12em] text-[#F59E0B] uppercase tabular-timecode">
                  01:00 — FAQ
                </p>
                <h2 className="mt-2 font-display text-3xl font-bold tracking-[-0.025em] text-white">
                  Quick answers before you hit download.
                </h2>
                <p className="mt-3 text-sm leading-relaxed text-[#94A3B8]">
                  Something else? Reach out at{" "}
                  <a
                    href={`mailto:${siteConfig.contactEmail}`}
                    className="text-white underline decoration-white/25 underline-offset-4 hover:decoration-white"
                  >
                    {siteConfig.contactEmail}
                  </a>{" "}
                  or send feedback right inside the app.
                </p>
              </div>
              <div className="lg:col-span-8">
                <FaqAccordion items={FAQ_ITEMS} />
              </div>
            </div>
          </div>
        </section>

        {/* Closing CTA Banner */}
        <section className="pb-20 sm:pb-24">
          <div className="mx-auto max-w-[1160px] px-4 sm:px-6">
            <div className="studio-card-elevated flex flex-col items-start justify-between gap-6 rounded-2xl p-7 sm:p-10 md:flex-row md:items-center">
              <div>
                <h2 className="font-display text-2xl font-bold tracking-tight text-white sm:text-3xl">
                  Your best clips are waiting.
                  <br className="hidden sm:inline" /> Cut them locally in
                  seconds.
                </h2>
                <p className="mt-2 font-mono text-xs text-[#64748B]">
                  Free download · Apple Silicon, Intel &amp; Windows 64-bit · no
                  account needed
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-3">
                <a
                  href={siteConfig.macosDmgUrl}
                  className="inline-flex items-center gap-2 rounded-xl bg-[#6366F1] px-5 py-3 text-sm font-semibold text-white shadow-[0_10px_28px_-6px_rgba(99,102,241,0.55)] transition-colors hover:bg-[#5558E6]"
                >
                  <Apple className="h-4 w-4" />
                  Download for macOS
                </a>
                <a
                  href={siteConfig.windowsDownloadUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="inline-flex items-center gap-2 rounded-xl border border-white/12 bg-white/[0.04] px-5 py-3 text-sm font-medium text-white transition-colors hover:border-white/25 hover:bg-white/[0.08]"
                >
                  <WindowsIcon className="h-3.5 w-3.5 text-[#94A3B8]" />
                  Windows
                </a>
              </div>
            </div>
          </div>
        </section>
      </main>

      {/* Footer */}
      <footer className="border-t border-white/[0.06] py-8">
        <div className="mx-auto flex max-w-[1160px] flex-col items-center justify-between gap-4 px-4 text-xs text-[#64748B] sm:flex-row sm:px-6">
          <div className="flex items-center gap-2">
            <Image
              src="/v2/appicon.png"
              alt="CutClip"
              width={18}
              height={18}
              className="rounded"
            />
            <span>
              CutClip v2 · by {siteConfig.company} · © {new Date().getFullYear()}
            </span>
          </div>
          <div className="flex flex-wrap items-center gap-5">
            <Link href="/privacy" className="transition-colors hover:text-white">
              Privacy
            </Link>
            <Link href="/terms" className="transition-colors hover:text-white">
              Terms
            </Link>
            <a
              href={siteConfig.githubUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="transition-colors hover:text-white"
            >
              GitHub
            </a>
            <a
              href={siteConfig.changelogUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="transition-colors hover:text-white"
            >
              Changelog
            </a>
            <a
              href={`mailto:${siteConfig.contactEmail}`}
              className="transition-colors hover:text-white"
            >
              Contact
            </a>
          </div>
        </div>
      </footer>
    </div>
  );
}

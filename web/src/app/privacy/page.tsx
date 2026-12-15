import { siteConfig } from "@/lib/site-config";
import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = {
  title: "Privacy Policy",
  description: "Privacy Policy for CutClip v2 — Local Video Clipping Studio for macOS & Windows",
};

export default function PrivacyPage() {
  return (
    <div className="min-h-screen bg-[#090B10] text-[#F4F5F8]">
      <div className="mx-auto max-w-3xl px-4 py-16 sm:px-6">
        <Link
          href="/"
          className="inline-flex items-center gap-1.5 font-mono text-xs text-[#94A3B8] transition-colors hover:text-white"
        >
          ← Back to CutClip
        </Link>

        <h1 className="mt-6 font-display text-4xl font-bold tracking-tight text-white">
          Privacy Policy
        </h1>
        <p className="mt-2 font-mono text-xs text-[#64748B]">
          Last updated: 2026
        </p>

        <div className="mt-10 space-y-8 text-sm leading-relaxed text-[#94A3B8]">
          <section className="space-y-3">
            <h2 className="font-display text-xl font-semibold text-white">
              1. Local-First Processing
            </h2>
            <p>
              CutClip v2 processes all video and audio files locally on your macOS
              or Windows computer using managed FFmpeg, yt-dlp, and Deno binaries.
              We never upload, store, or inspect your videos, timelines, or exported
              clips.
            </p>
          </section>

          <section className="space-y-3">
            <h2 className="font-display text-xl font-semibold text-white">
              2. Licensing &amp; Payments (Polar)
            </h2>
            <p>
              Pro and Team purchases, license keys, and device activations are
              managed through Polar (polar.sh). When you activate a license key in
              CutClip, the app communicates directly with Polar&apos;s license API to
              validate your key and manage your device activation slot. Payment
              details are processed solely by Polar and never touch our servers.
            </p>
          </section>

          <section className="space-y-3">
            <h2 className="font-display text-xl font-semibold text-white">
              3. Optional Diagnostic Feedback
            </h2>
            <p>
              If you explicitly submit feedback from inside the app, CutClip sends
              your message, app version, OS architecture, and — only if you opt in
              — redacted local diagnostic logs (with file paths, URL query tokens,
              and proxy credentials stripped before leaving your device).
            </p>
          </section>

          <section className="space-y-3">
            <h2 className="font-display text-xl font-semibold text-white">
              4. App-Scoped Proxy Shield
            </h2>
            <p>
              If you configure an HTTP, HTTPS, or SOCKS5 proxy inside CutClip, your
              proxy settings are stored locally on your machine and applied only to
              CutClip&apos;s own download and preview requests. We do not collect or
              transmit your proxy credentials.
            </p>
          </section>

          <section className="space-y-3">
            <h2 className="font-display text-xl font-semibold text-white">
              5. Contact
            </h2>
            <p>
              Questions or privacy requests? Contact us at{" "}
              <a
                href={`mailto:${siteConfig.contactEmail}`}
                className="text-white underline decoration-white/25 underline-offset-4 hover:decoration-white"
              >
                {siteConfig.contactEmail}
              </a>
              .
            </p>
          </section>
        </div>
      </div>
    </div>
  );
}

import { siteConfig } from "@/lib/site-config";
import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = {
  title: "Terms and Conditions",
  description: "Terms and Conditions for CutClip v2 — Local Video Clipping Studio for macOS & Windows",
};

export default function TermsPage() {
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
          Terms and Conditions
        </h1>
        <p className="mt-2 font-mono text-xs text-[#64748B]">
          Last updated: 2026
        </p>

        <div className="mt-10 space-y-8 text-sm leading-relaxed text-[#94A3B8]">
          <section className="space-y-3">
            <h2 className="font-display text-xl font-semibold text-white">
              1. Acceptance of Terms
            </h2>
            <p>
              By downloading, installing, or using CutClip (&quot;the Software&quot;),
              you agree to these Terms. If you do not agree, do not use the Software.
            </p>
          </section>

          <section className="space-y-3">
            <h2 className="font-display text-xl font-semibold text-white">
              2. Version-Wise License Model
            </h2>
            <ul className="list-disc space-y-2 pl-5">
              <li>
                <strong className="text-white">Free Tier:</strong> Unlimited
                single-clip MP4 and 320 kbps MP3 exports at original aspect ratio
                on macOS and Windows with no watermarks.
              </li>
              <li>
                <strong className="text-white">
                  CutClip v2 Pro ($29 launch / $49 standard, one-time):
                </strong>{" "}
                Unlocks all v2.x Creator Studio features on up to 2 devices via
                Polar license key activation. Includes every v2.x update forever;
                future major versions (such as v3) are optional paid upgrades.
              </li>
              <li>
                <strong className="text-white">
                  Team / Agency ($79 launch / $99 standard, one-time):
                </strong>{" "}
                Includes all CutClip v2 Pro features for up to 5 device
                activations via Polar.
              </li>
              <li>
                <strong className="text-white">CutClip v1 Upgrade Policy:</strong>{" "}
                CutClip v1.x licenses remain valid for v1.x forever. Existing v1
                owners are eligible for a 50% discount ($14.50) when upgrading to
                CutClip v2 Pro.
              </li>
            </ul>
          </section>

          <section className="space-y-3">
            <h2 className="font-display text-xl font-semibold text-white">
              3. Payment &amp; No-Refund Policy (All Sales Final)
            </h2>
            <p>
              CutClip provides a permanent Free tier with unlimited single-clip
              exports so you can install, evaluate, and verify compatibility on
              your own Mac or Windows PC before purchasing. Accordingly,{" "}
              <strong className="text-white">
                all CutClip v2 Pro and Team license purchases are strictly final
                and non-refundable
              </strong>
              , except where required by applicable mandatory law. Please test the
              Free version thoroughly before completing checkout.
            </p>
          </section>

          <section className="space-y-3">
            <h2 className="font-display text-xl font-semibold text-white">
              4. Responsible Use &amp; Copyright
            </h2>
            <p>
              You are solely responsible for ensuring you have the legal right to
              download, clip, or redistribute any media you process with CutClip,
              and for complying with applicable copyright laws and third-party
              platform terms of service.
            </p>
          </section>

          <section className="space-y-3">
            <h2 className="font-display text-xl font-semibold text-white">
              5. Third-Party Components
            </h2>
            <p>
              CutClip downloads and invokes verified third-party open-source tools
              (FFmpeg, yt-dlp, and Deno) on your machine to process media locally.
              Each tool remains subject to its respective open-source license.
            </p>
          </section>

          <section className="space-y-3">
            <h2 className="font-display text-xl font-semibold text-white">
              6. Disclaimer &amp; Contact
            </h2>
            <p>
              The Software is provided &quot;as is&quot; without warranties of any
              kind. For license, billing, or support questions, email{" "}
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

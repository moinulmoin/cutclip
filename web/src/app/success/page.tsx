import { siteConfig } from "@/lib/site-config";
import { Apple, ArrowLeft, Check, KeyRound, Mail, MonitorDown } from "lucide-react";
import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";
import { redirect } from "next/navigation";

export const metadata: Metadata = {
  title: "Thanks for buying CutClip v2",
  robots: { index: false, follow: false },
};

function WindowsIcon({ className = "h-4 w-4" }: { className?: string }) {
  return (
    <svg viewBox="0 0 16 16" fill="currentColor" aria-hidden="true" className={className}>
      <path d="M0 2.3 6.5 1.4v6.2H0V2.3zm7.3-1L16 0v7.6H7.3V1.3zM0 8.4h6.5v6.2L0 13.7V8.4zm7.3 0H16V16l-8.7-1.3V8.4z" />
    </svg>
  );
}

const steps = [
  {
    icon: Mail,
    title: "Check your inbox",
    body: (
      <>
        Polar just emailed your receipt and license key. Pro keys start with{" "}
        <code className="rounded bg-white/[0.06] px-1 py-0.5 font-mono text-[11px] text-white">CCV2P-</code>
        , Team keys with{" "}
        <code className="rounded bg-white/[0.06] px-1 py-0.5 font-mono text-[11px] text-white">CCV2T-</code>
        . Not there? Check spam or search for &ldquo;Polar&rdquo;.
      </>
    ),
  },
  {
    icon: MonitorDown,
    title: "Install CutClip v2",
    body: <>Already have it? Skip ahead. Otherwise grab the build for your machine below.</>,
  },
  {
    icon: KeyRound,
    title: "Activate Pro",
    body: (
      <>
        Open CutClip, click <strong className="font-medium text-white">Upgrade</strong> in the top bar, paste your
        key and hit <strong className="font-medium text-white">Activate</strong>. Every Creator Studio feature
        unlocks instantly.
      </>
    ),
  },
];

export default async function SuccessPage({
  searchParams,
}: {
  searchParams: Promise<{ checkout_id?: string | string[] }>;
}) {
  const { checkout_id } = await searchParams;
  const checkoutId = Array.isArray(checkout_id) ? checkout_id[0] : checkout_id;
  if (!checkoutId) redirect("/");

  const orderRef = checkoutId.replace(/[^a-zA-Z0-9-]/g, "").slice(0, 8);
  const supportHref = `mailto:${siteConfig.contactEmail}?subject=${encodeURIComponent(
    `CutClip v2 license help (order ${orderRef})`,
  )}`;

  return (
    <main className="hero-glow relative flex min-h-screen items-center justify-center bg-[#090B10] px-4 py-16 text-[#F4F5F8]">
      <div className="w-full max-w-lg">
        <div className="flex flex-col items-center text-center">
          <div className="relative">
            <Image
              src="/v2/appicon.png"
              alt="CutClip"
              width={72}
              height={72}
              priority
              className="rounded-[18px] shadow-[0_18px_40px_-12px_rgba(99,102,241,0.55)]"
            />
            <span className="absolute -right-1.5 -bottom-1.5 flex h-7 w-7 items-center justify-center rounded-full border-2 border-[#090B10] bg-[#10B981] text-white">
              <Check className="h-3.5 w-3.5" strokeWidth={3} />
            </span>
          </div>
          <p className="mt-6 font-mono text-[11px] tracking-[0.18em] text-[#10B981] uppercase">Payment confirmed</p>
          <h1 className="mt-2 font-display text-3xl font-bold tracking-tight text-white sm:text-4xl">
            You&rsquo;re in. Let&rsquo;s get clipping.
          </h1>
          <p className="mt-3 max-w-sm text-sm leading-relaxed text-[#94A3B8]">
            Thanks for backing CutClip. Your license covers every v2.x update. Three quick steps and you&rsquo;re
            exporting.
          </p>
        </div>

        <ol className="studio-card-elevated mt-9 divide-y divide-white/[0.06] rounded-2xl">
          {steps.map((step, i) => (
            <li key={step.title} className="flex gap-4 p-5">
              <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[#6366F1]/12 text-[#A5B4FC]">
                <step.icon className="h-4 w-4" />
              </div>
              <div className="min-w-0">
                <h2 className="text-sm font-semibold text-white">
                  <span className="mr-2 font-mono text-[11px] text-[#64748B]">0{i + 1}</span>
                  {step.title}
                </h2>
                <p className="mt-1 text-[13px] leading-relaxed text-[#94A3B8]">{step.body}</p>
              </div>
            </li>
          ))}
        </ol>

        <div className="mt-5 grid gap-2.5 sm:grid-cols-2">
          <a
            href={siteConfig.macosDmgUrl}
            className="inline-flex items-center justify-center gap-2.5 rounded-xl bg-[#6366F1] px-5 py-3 text-sm font-semibold text-white shadow-[0_12px_32px_-8px_rgba(99,102,241,0.65)] transition-colors hover:bg-[#5558E6]"
          >
            <Apple className="h-4 w-4" />
            Download for macOS
          </a>
          <a
            href={siteConfig.windowsDownloadUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center justify-center gap-2.5 rounded-xl border border-white/12 bg-[#0E111A] px-5 py-3 text-sm font-medium text-white transition-colors hover:border-white/25 hover:bg-[#141826]"
          >
            <WindowsIcon className="h-3.5 w-3.5 text-[#94A3B8]" />
            Download for Windows
          </a>
        </div>

        <div className="mt-8 flex flex-col items-center gap-3 text-center">
          <p className="text-xs text-[#64748B]">
            Key didn&rsquo;t arrive or need to move a device?{" "}
            <a href={supportHref} className="text-[#A5B4FC] underline-offset-4 hover:underline">
              Email support
            </a>
            {orderRef && (
              <>
                {" "}
                · order <span className="font-mono text-[#94A3B8]">{orderRef}</span>
              </>
            )}
          </p>
          <Link
            href="/"
            className="inline-flex items-center gap-1.5 text-xs text-[#94A3B8] transition-colors hover:text-white"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            Back to cutclip.moinulmoin.com
          </Link>
        </div>
      </div>
    </main>
  );
}

"use client";

import { siteConfig } from "@/lib/site-config";
import { cn } from "@/lib/utils";
import { X } from "lucide-react";
import { useRef, type ReactNode } from "react";

function WindowsIcon({ className = "h-4 w-4" }: { className?: string }) {
  return (
    <svg viewBox="0 0 16 16" fill="currentColor" aria-hidden="true" className={className}>
      <path d="M0 2.3 6.5 1.4v6.2H0V2.3zm7.3-1L16 0v7.6H7.3V1.3zM0 8.4h6.5v6.2L0 13.7V8.4zm7.3 0H16V16l-8.7-1.3V8.4z" />
    </svg>
  );
}

const installerName = siteConfig.windowsDownloadUrl.split("/").pop() ?? "the installer";

const steps: { title: string; body: ReactNode }[] = [
  {
    title: "Open the installer",
    body: (
      <>
        Run <code className="break-all font-mono text-[12px] text-white">{installerName}</code> from your Downloads
        folder.
      </>
    ),
  },
  {
    title: "If Windows shows “Windows protected your PC”",
    body: (
      <>
        Click <strong className="font-medium text-white">More info</strong>, then{" "}
        <strong className="font-medium text-white">Run anyway</strong>. This SmartScreen notice appears for new apps
        that aren&rsquo;t yet widely downloaded. It&rsquo;s a one-time prompt.
      </>
    ),
  },
  {
    title: "Finish setup and launch CutClip",
    body: <>No admin rights needed. CutClip installs just for your user account.</>,
  },
];

export function WindowsDownloadButton({
  className,
  children,
}: {
  className?: string;
  children: ReactNode;
}) {
  const dialogRef = useRef<HTMLDialogElement>(null);

  return (
    <>
      <a
        href={siteConfig.windowsDownloadUrl}
        onClick={() => dialogRef.current?.showModal()}
        className={className}
      >
        {children}
      </a>

      <dialog
        ref={dialogRef}
        aria-labelledby="win-install-title"
        onClick={(e) => {
          if (e.target === e.currentTarget) e.currentTarget.close();
        }}
        className="m-auto w-[calc(100%-2rem)] max-w-md rounded-2xl text-left border border-white/10 bg-[#0E111A] p-0 text-[#F4F5F8] shadow-[0_24px_80px_-12px_rgba(0,0,0,0.8)] backdrop:bg-black/70 backdrop:backdrop-blur-sm"
      >
        <div className="p-6">
          <div className="flex items-start justify-between gap-4">
            <div className="flex items-center gap-3">
              <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-[#6366F1]/12 text-[#A5B4FC]">
                <WindowsIcon className="h-4 w-4" />
              </div>
              <div>
                <h2 id="win-install-title" className="font-display text-base font-semibold text-white">
                  Your download is starting
                </h2>
                <p className="text-xs text-[#94A3B8]">Three quick steps to install on Windows</p>
              </div>
            </div>
            <button
              type="button"
              aria-label="Close"
              onClick={() => dialogRef.current?.close()}
              className="rounded-md p-1 text-[#64748B] transition-colors hover:bg-white/[0.06] hover:text-white"
            >
              <X className="h-4 w-4" />
            </button>
          </div>

          <ol className="mt-5 space-y-4">
            {steps.map((step, i) => (
              <li key={step.title} className="flex gap-3">
                <span
                  className={cn(
                    "flex h-6 w-6 shrink-0 items-center justify-center rounded-full font-mono text-[11px]",
                    i === 1 ? "bg-[#F59E0B]/15 text-[#F59E0B]" : "bg-white/[0.06] text-[#94A3B8]",
                  )}
                >
                  {i + 1}
                </span>
                <div>
                  <p className="text-sm font-medium text-white">{step.title}</p>
                  <p className="mt-0.5 text-[13px] leading-relaxed text-[#94A3B8]">{step.body}</p>
                </div>
              </li>
            ))}
          </ol>

          <div className="mt-6 flex flex-col-reverse gap-2 sm:flex-row sm:items-center sm:justify-between">
            <a
              href={siteConfig.windowsDownloadUrl}
              className="text-center text-xs text-[#A5B4FC] underline-offset-4 hover:underline"
            >
              Download didn&rsquo;t start? Try again
            </a>
            <button
              type="button"
              onClick={() => dialogRef.current?.close()}
              className="rounded-lg bg-[#6366F1] px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-[#5558E6]"
            >
              Got it
            </button>
          </div>
        </div>
      </dialog>
    </>
  );
}

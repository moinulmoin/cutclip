import { AlertTriangle, CheckCircle2, Download, Loader2, MessageSquareWarning, ShieldCheck } from "lucide-react";
import type { Progress, Status } from "../../bindings/github.com/moinulmoin/cutclip/internal/core/engine/models.js";

interface EngineSetupViewProps {
  status: Status;
  progress: Progress | null;
  installing: boolean;
  error: string | null;
  onInstall: () => void;
  onReportIssue: () => void;
}

export function EngineSetupView({
  status,
  progress,
  installing,
  error,
  onInstall,
  onReportIssue,
}: EngineSetupViewProps) {
  return (
    <div className="flex h-full w-full flex-col items-center justify-center bg-[#0B0D12] p-8">
      <div className="w-full max-w-lg rounded-2xl border border-white/10 bg-[#121621] p-7 shadow-2xl">
        <div className="flex items-center gap-3.5">
          <img src="/logo.png" alt="CutClip" className="h-12 w-12 rounded-xl border border-white/10" />
          <div>
            <h1 className="text-xl font-semibold tracking-tight text-white">Welcome to CutClip v2</h1>
            <p className="text-sm text-zinc-400">
              One-time verified setup for local FFmpeg 9.1, FFprobe, yt-dlp, and Deno.
            </p>
          </div>
        </div>

        <div className="mt-6 grid grid-cols-2 gap-2.5">
          {(status.tools || []).map((tool) => (
            <div
              key={tool.name}
              className="flex items-center justify-between rounded-xl border border-white/8 bg-[#0D1018] px-3.5 py-2.5"
            >
              <span className="text-sm font-medium text-zinc-200">{tool.name}</span>
              {tool.installed ? (
                <span className="inline-flex items-center gap-1 text-xs font-medium text-emerald-400">
                  <CheckCircle2 className="h-3.5 w-3.5" /> Ready
                </span>
              ) : (
                <span className="text-xs text-zinc-500">Pending</span>
              )}
            </div>
          ))}
        </div>

        <div className="mt-4 flex items-center gap-2 rounded-lg bg-indigo-500/10 px-3 py-2 text-xs text-indigo-300">
          <ShieldCheck className="h-4 w-4 shrink-0" />
          <span>Pinned releases verified with SHA-256 checksums before activation.</span>
        </div>

        {installing && progress && (
          <div className="mt-5 space-y-2">
            <div className="flex items-center justify-between text-xs text-zinc-300">
              <span>{progress.message || "Installing media engines..."}</span>
              <span className="tabular-time text-indigo-400">{Math.round(progress.percent)}%</span>
            </div>
            <div className="h-2 w-full overflow-hidden rounded-full bg-white/10">
              <div
                className="h-full rounded-full bg-indigo-500 transition-all duration-300"
                style={{ width: `${Math.max(4, Math.min(100, progress.percent))}%` }}
              />
            </div>
          </div>
        )}

        {error && (
          <div className="mt-5 rounded-xl border border-red-500/30 bg-red-500/10 p-3.5 text-xs text-red-200">
            <div className="flex items-start gap-2">
              <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-red-400" />
              <div className="space-y-1">
                <p className="font-semibold text-red-300">Setup hit an error</p>
                <p className="text-red-200/90">{error}</p>
              </div>
            </div>
          </div>
        )}

        <div className="mt-6 flex items-center justify-between gap-3">
          <button
            type="button"
            onClick={onReportIssue}
            className="inline-flex items-center gap-1.5 rounded-lg border border-white/10 bg-white/5 px-3.5 py-2 text-xs font-medium text-zinc-300 transition hover:bg-white/10 hover:text-white"
          >
            <MessageSquareWarning className="h-3.5 w-3.5" />
            Report Issue
          </button>

          <button
            type="button"
            onClick={onInstall}
            disabled={installing}
            className="inline-flex items-center gap-2 rounded-lg bg-indigo-500 px-5 py-2.5 text-sm font-semibold text-white shadow-lg shadow-indigo-500/20 transition hover:bg-indigo-400 disabled:cursor-not-allowed disabled:opacity-60"
          >
            {installing ? (
              <>
                <Loader2 className="h-4 w-4 animate-spin" />
                Installing...
              </>
            ) : (
              <>
                <Download className="h-4 w-4" />
                {error ? "Retry Setup" : "Install Verified Engines"}
              </>
            )}
          </button>
        </div>
      </div>
    </div>
  );
}

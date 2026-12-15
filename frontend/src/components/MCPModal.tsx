import { useEffect, useState } from "react";
import { Bot, Check, Copy, Terminal, X } from "lucide-react";
import { GetMCPSetupInfo } from "../../bindings/github.com/moinulmoin/cutclip/cutclipservice.js";
import type { MCPSetupInfo } from "../../bindings/github.com/moinulmoin/cutclip/models.js";

interface MCPModalProps {
  isPro: boolean;
  onClose: () => void;
  onOpenLicense: () => void;
}

const TOOLS = [
  { name: "inspect_media", desc: "Read metadata, chapters, YouTube heatmap peaks & captions" },
  { name: "find_highlights", desc: "Detect ranked clip-worthy timestamps automatically" },
  { name: "get_transcript", desc: "Fetch timestamped captions for script & hook analysis" },
  { name: "set_timeline_clips", desc: "Push suggested clips onto your live CutClip timeline" },
  { name: "export_clips", desc: "Batch export MP4, 9:16 blur/crop, GIF, MP3, or ProRes" },
  { name: "get_queue_status", desc: "Inspect live export progress, outputs & cooldowns" },
];

export function MCPModal({ isPro, onClose, onOpenLicense }: MCPModalProps) {
  const [info, setInfo] = useState<MCPSetupInfo | null>(null);
  const [copied, setCopied] = useState<"cli" | "json" | null>(null);

  useEffect(() => {
    GetMCPSetupInfo().then(setInfo).catch(() => {});
  }, []);

  const copyText = async (text: string, which: "cli" | "json") => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(which);
      setTimeout(() => setCopied((cur) => (cur === which ? null : cur)), 2000);
    } catch {
      // ignore
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
      <div className="w-full max-w-xl rounded-2xl border border-white/10 bg-[#121621] p-6 shadow-2xl">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-indigo-500/20 text-indigo-300">
              <Bot className="h-4 w-4" />
            </div>
            <div>
              <h2 className="text-base font-semibold text-white">Local AI Agent (MCP Server)</h2>
              <p className="text-[11px] text-zinc-400">
                Let Claude Code, Codex, Antigravity, or Cursor drive CutClip locally via stdio + private IPC.
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1 text-zinc-400 hover:bg-white/10 hover:text-white"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="mt-4 flex items-center justify-between rounded-xl border border-white/8 bg-[#0D1018] px-3.5 py-2.5 text-xs">
          <div className="flex items-center gap-2">
            <span
              className={`h-2 w-2 rounded-full ${info?.ipcActive ? "bg-emerald-400 shadow-[0_0_8px_#34d399]" : "bg-zinc-500"}`}
            />
            <span className="text-zinc-200">
              {info?.ipcActive ? "Live Timeline IPC Ready (0600 User-Private)" : "IPC Offline"}
            </span>
          </div>
          {!isPro && (
            <button
              type="button"
              onClick={() => {
                onClose();
                onOpenLicense();
              }}
              className="rounded-md bg-amber-500/20 px-2.5 py-1 text-[11px] font-semibold text-amber-300 hover:bg-amber-500/30"
            >
              Unlock MCP with Pro
            </button>
          )}
        </div>

        {info && (
          <div className="mt-4 space-y-3">
            {/* Claude Code CLI one-liner */}
            <div className="space-y-1">
              <div className="flex items-center justify-between text-xs">
                <span className="flex items-center gap-1.5 font-medium text-zinc-300">
                  <Terminal className="h-3.5 w-3.5 text-indigo-400" />
                  Claude Code CLI
                </span>
                <button
                  type="button"
                  onClick={() => copyText(info.claudeCodeCmd, "cli")}
                  className="inline-flex items-center gap-1 text-[11px] font-medium text-indigo-400 hover:text-indigo-300"
                >
                  {copied === "cli" ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                  {copied === "cli" ? "Copied" : "Copy"}
                </button>
              </div>
              <pre className="overflow-x-auto rounded-lg border border-white/8 bg-[#090B10] p-2.5 text-[11px] text-zinc-300">
                {info.claudeCodeCmd}
              </pre>
            </div>

            {/* Generic JSON config for Cursor / Codex / Antigravity / Claude Desktop */}
            <div className="space-y-1">
              <div className="flex items-center justify-between text-xs">
                <span className="font-medium text-zinc-300">Cursor / Codex / Antigravity / Claude Desktop JSON</span>
                <button
                  type="button"
                  onClick={() => copyText(info.jsonConfigSnippet, "json")}
                  className="inline-flex items-center gap-1 text-[11px] font-medium text-indigo-400 hover:text-indigo-300"
                >
                  {copied === "json" ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                  {copied === "json" ? "Copied" : "Copy JSON"}
                </button>
              </div>
              <pre className="max-h-32 overflow-auto rounded-lg border border-white/8 bg-[#090B10] p-2.5 text-[11px] text-zinc-300">
                {info.jsonConfigSnippet}
              </pre>
            </div>
          </div>
        )}

        <div className="mt-4">
          <p className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-zinc-500">Exposed MCP Tools</p>
          <div className="grid grid-cols-2 gap-1.5">
            {TOOLS.map((t) => (
              <div key={t.name} className="rounded-lg border border-white/8 bg-[#0D1018] p-2">
                <p className="tabular-time text-[11px] font-semibold text-indigo-300">{t.name}</p>
                <p className="mt-0.5 text-[10px] text-zinc-400">{t.desc}</p>
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}

import { useState } from "react";
import { ArrowUpRight, CheckCircle2, Crown, KeyRound, Loader2, LogOut, Sparkles, X } from "lucide-react";
import type { Status } from "../../bindings/github.com/moinulmoin/cutclip/internal/core/license/models.js";

interface LicenseModalProps {
  status: Status;
  onClose: () => void;
  onActivate: (key: string) => Promise<void>;
  onDeactivate: () => Promise<void>;
}

const V1_UPGRADE_URL = "https://cutclip.moinulmoin.com/#compare";

export function LicenseModal({ status, onClose, onActivate, onDeactivate }: LicenseModalProps) {
  const [keyInput, setKeyInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [isV1UpgradePrompt, setIsV1UpgradePrompt] = useState(false);

  const handleActivate = async () => {
    if (!keyInput.trim()) return;
    setError(null);
    setIsV1UpgradePrompt(false);
    setBusy(true);
    try {
      await onActivate(keyInput.trim());
      setKeyInput("");
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      if (msg.includes("V1_UPGRADE_REQUIRED:")) {
        setIsV1UpgradePrompt(true);
        setError(msg.replace("V1_UPGRADE_REQUIRED:", "").trim());
      } else {
        setError(msg.replace("ACTIVATION_LIMIT:", "").trim());
      }
    } finally {
      setBusy(false);
    }
  };

  const handleDeactivate = async () => {
    setError(null);
    setIsV1UpgradePrompt(false);
    setBusy(true);
    try {
      await onDeactivate();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const isTeam = status.plan === "team";

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
      <div className="w-full max-w-md rounded-2xl border border-white/10 bg-[#121621] p-6 shadow-2xl">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <Crown className={`h-5 w-5 ${status.isPro ? "text-amber-400" : "text-indigo-400"}`} />
            <h2 className="text-base font-semibold text-white">CutClip v2 License</h2>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1 text-zinc-400 hover:bg-white/10 hover:text-white"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {status.isPro ? (
          <div className="mt-4 space-y-4">
            <div className="rounded-xl border border-emerald-500/30 bg-emerald-500/10 p-4">
              <div className="flex items-center gap-2 text-emerald-300">
                <CheckCircle2 className="h-5 w-5" />
                <span className="font-semibold">
                  {isTeam ? "CutClip v2 Team Active" : "CutClip v2 Pro Active"}
                </span>
              </div>
              <p className="mt-1 text-xs text-emerald-200/80">
                Key: <span className="tabular-time">{status.licenseKeyHint || "Active"}</span>
                {status.offlineGrace ? " • Offline Grace" : ""}
              </p>
            </div>

            <div className="flex items-center justify-between">
              <button
                type="button"
                onClick={handleDeactivate}
                disabled={busy}
                className="inline-flex items-center gap-1.5 rounded-lg border border-red-500/30 bg-red-500/10 px-3 py-2 text-xs font-medium text-red-300 hover:bg-red-500/20 disabled:opacity-50"
              >
                <LogOut className="h-3.5 w-3.5" />
                Deactivate This Device
              </button>
              <button
                type="button"
                onClick={onClose}
                className="rounded-lg bg-white/10 px-4 py-2 text-xs font-medium text-white hover:bg-white/15"
              >
                Done
              </button>
            </div>
          </div>
        ) : (
          <div className="mt-4 space-y-4">
            <div className="rounded-xl border border-white/10 bg-[#0D1018] p-3.5 text-xs text-zinc-300 space-y-1.5">
              <p className="font-semibold text-white flex items-center gap-1.5">
                <Sparkles className="h-3.5 w-3.5 text-indigo-400" />
                Free vs. CutClip v2 Pro
              </p>
              <p className="text-zinc-400">
                <strong className="text-zinc-200">Free:</strong> Unlimited single-clip MP4 &amp; MP3 exports + live 9:16
                preview.
              </p>
              <p className="text-zinc-400">
                <strong className="text-indigo-300">v2 Pro / Team:</strong> Batch queues, 9:16 &amp; Split L/R framing,
                1-click captions, Auto-Highlights, Discord/GIF/ProRes presets, and MCP automation.
              </p>
            </div>

            <div className="space-y-2">
              <label className="text-xs font-medium text-zinc-300">Polar License Key</label>
              <div className="flex gap-2">
                <input
                  type="text"
                  value={keyInput}
                  onChange={(e) => setKeyInput(e.target.value)}
                  onKeyDown={(e) => e.key === "Enter" && handleActivate()}
                  placeholder="CCV2P-XXXX-XXXX or CCV2T-..."
                  className="flex-1 rounded-lg border border-white/10 bg-[#0A0C12] px-3 py-2 font-mono text-xs text-white placeholder-zinc-500 focus:border-indigo-400 focus:outline-none"
                />
                <button
                  type="button"
                  onClick={handleActivate}
                  disabled={busy || !keyInput.trim()}
                  className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-500 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-400 disabled:opacity-50"
                >
                  {busy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <KeyRound className="h-3.5 w-3.5" />}
                  Activate
                </button>
              </div>
              {error && !isV1UpgradePrompt && <p className="text-xs text-red-400">{error}</p>}
              {isV1UpgradePrompt && error && (
                <div className="rounded-xl border border-amber-400/35 bg-amber-500/10 p-3 text-xs text-amber-100 space-y-2">
                  <p className="leading-relaxed">{error}</p>
                  <a
                    href={V1_UPGRADE_URL}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex items-center gap-1 font-semibold text-amber-300 hover:text-amber-200"
                  >
                    Claim 50% off v2 Pro upgrade ($14.50)
                    <ArrowUpRight className="h-3.5 w-3.5" />
                  </a>
                </div>
              )}
            </div>

            <div className="flex items-center justify-between pt-1 text-xs text-zinc-400">
              <span>Verified via Polar • 30-day offline grace</span>
              <a
                href="https://cutclip.moinulmoin.com/#pricing"
                target="_blank"
                rel="noreferrer"
                className="font-medium text-indigo-400 hover:text-indigo-300"
              >
                Get v2 Pro →
              </a>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

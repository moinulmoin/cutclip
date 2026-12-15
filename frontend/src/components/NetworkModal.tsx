import { useState } from "react";
import { CheckCircle2, Loader2, Shield, ShieldCheck, X, AlertCircle } from "lucide-react";
import * as CutClip from "../../bindings/github.com/moinulmoin/cutclip/cutclipservice.js";
import type {
  Config as ProxyConfig,
  TestResult,
} from "../../bindings/github.com/moinulmoin/cutclip/internal/core/proxycfg/models.js";

interface NetworkModalProps {
  config: ProxyConfig;
  onClose: () => void;
  onSaved: (cfg: ProxyConfig) => void;
}

export function NetworkModal({ config, onClose, onSaved }: NetworkModalProps) {
  const [enabled, setEnabled] = useState(config.enabled);
  const [proxyUrl, setProxyUrl] = useState(config.proxyUrl || "");
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<TestResult | null>(null);
  const [error, setError] = useState<string | null>(null);

  const handleTest = async () => {
    setError(null);
    setTestResult(null);
    setTesting(true);
    try {
      const res = await CutClip.TestProxyConnection(proxyUrl);
      setTestResult(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setTesting(false);
    }
  };

  const handleSave = async () => {
    setError(null);
    setSaving(true);
    try {
      const saved = await CutClip.SaveProxyConfig({
        enabled,
        proxyUrl: proxyUrl.trim(),
      });
      onSaved(saved);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-xs">
      <div className="w-full max-w-md rounded-2xl border border-white/10 bg-[#121621] p-6 shadow-2xl">
        <div className="flex items-start justify-between">
          <div className="flex items-center gap-2.5">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-emerald-500/15 text-emerald-400">
              {enabled ? <ShieldCheck className="h-5 w-5" /> : <Shield className="h-5 w-5" />}
            </div>
            <div>
              <h2 className="text-base font-semibold text-white">App-Scoped Proxy Shield</h2>
              <p className="text-xs text-zinc-400">Routes ONLY CutClip traffic — never touches your other apps.</p>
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

        <div className="mt-5 space-y-4 text-xs">
          <label className="flex cursor-pointer items-center justify-between rounded-xl border border-white/10 bg-[#0A0C12] px-3.5 py-2.5">
            <div>
              <p className="font-semibold text-white">Enable Proxy for CutClip</p>
              <p className="text-[11px] text-zinc-400">
                Applies to YouTube metadata, preview streams, captions &amp; clip downloads.
              </p>
            </div>
            <input
              type="checkbox"
              checked={enabled}
              onChange={(e) => setEnabled(e.target.checked)}
              className="h-4 w-4 accent-emerald-500"
            />
          </label>

          <div className="space-y-1.5">
            <label className="block text-[11px] font-medium text-zinc-300">Proxy URL (HTTP / HTTPS / SOCKS5)</label>
            <input
              type="text"
              value={proxyUrl}
              onChange={(e) => setProxyUrl(e.target.value)}
              placeholder="socks5h://127.0.0.1:1080 or http://user:pass@host:port"
              className="w-full rounded-xl border border-white/10 bg-[#0A0C12] px-3 py-2 text-xs text-white placeholder-zinc-500 focus:border-emerald-400 focus:outline-none"
            />
            <p className="text-[11px] text-zinc-500">
              Works with residential rotating proxies, Mullvad/Tailscale SOCKS5, or private HTTP proxies. Section-only
              downloads keep bandwidth tiny (~5–15 MB per clip).
            </p>
          </div>

          {testResult && (
            <div
              className={`flex items-center gap-2 rounded-xl border px-3 py-2 text-xs ${
                testResult.ok
                  ? "border-emerald-400/30 bg-emerald-500/10 text-emerald-200"
                  : "border-red-400/30 bg-red-500/10 text-red-200"
              }`}
            >
              {testResult.ok ? (
                <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-400" />
              ) : (
                <AlertCircle className="h-4 w-4 shrink-0 text-red-400" />
              )}
              <span>{testResult.message}</span>
            </div>
          )}

          {error && (
            <div className="rounded-xl border border-red-500/30 bg-red-500/10 px-3 py-2 text-xs text-red-200">
              {error}
            </div>
          )}

          <div className="flex items-center justify-between gap-2 pt-2">
            <button
              type="button"
              onClick={handleTest}
              disabled={testing || !proxyUrl.trim()}
              className="inline-flex items-center gap-1.5 rounded-lg border border-white/10 bg-white/5 px-3.5 py-2 text-xs font-medium text-zinc-200 hover:bg-white/10 disabled:opacity-40"
            >
              {testing ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Shield className="h-3.5 w-3.5" />}
              Test Proxy
            </button>

            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={onClose}
                className="rounded-lg border border-white/10 bg-white/5 px-3.5 py-2 text-xs font-medium text-zinc-300 hover:bg-white/10"
              >
                Cancel
              </button>
              <button
                type="button"
                onClick={handleSave}
                disabled={saving}
                className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-4 py-2 text-xs font-semibold text-white hover:bg-emerald-400 disabled:opacity-50"
              >
                {saving && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                Save Settings
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

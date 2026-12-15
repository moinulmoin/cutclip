import { useState } from "react";
import { AlertCircle, CheckCircle2, Cookie, Gauge, Loader2, Shield, ShieldCheck, X } from "lucide-react";
import * as CutClip from "../../bindings/github.com/moinulmoin/cutclip/cutclipservice.js";
import type {
  Config as ProxyConfig,
  TestResult,
} from "../../bindings/github.com/moinulmoin/cutclip/internal/core/proxycfg/models.js";

interface NetworkModalProps {
  os: string;
  config: ProxyConfig;
  onClose: () => void;
  onSaved: (cfg: ProxyConfig) => void;
}

const MAC_BROWSERS = [
  { id: "", label: "Off" },
  { id: "chrome", label: "Chrome" },
  { id: "safari", label: "Safari" },
  { id: "firefox", label: "Firefox" },
  { id: "brave", label: "Brave" },
  { id: "arc", label: "Arc" },
  { id: "edge", label: "Edge" },
];

const WIN_BROWSERS = [
  { id: "", label: "Off" },
  { id: "chrome", label: "Chrome" },
  { id: "edge", label: "Edge" },
  { id: "firefox", label: "Firefox" },
  { id: "brave", label: "Brave" },
];

const BATCH_DELAY_OPTIONS = [
  { sec: 0, label: "Off (0s)" },
  { sec: 2, label: "2s (Balanced)" },
  { sec: 5, label: "5s (Gentle)" },
  { sec: 10, label: "10s (Ultra-safe)" },
];

export function NetworkModal({ os, config, onClose, onSaved }: NetworkModalProps) {
  const [enabled, setEnabled] = useState(config.enabled);
  const [proxyUrl, setProxyUrl] = useState(config.proxyUrl || "");
  const [cookiesBrowser, setCookiesBrowser] = useState(config.cookiesBrowser || "");
  const [cookiesProfile, setCookiesProfile] = useState(config.cookiesProfile || "");
  const [batchDelaySec, setBatchDelaySec] = useState(
    typeof config.batchDelaySec === "number" ? config.batchDelaySec : 2
  );
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<TestResult | null>(null);
  const [error, setError] = useState<string | null>(null);

  const browsers = os === "darwin" ? MAC_BROWSERS : WIN_BROWSERS;
  const anyShieldActive = enabled || !!cookiesBrowser;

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
        cookiesBrowser,
        cookiesProfile: cookiesBrowser ? cookiesProfile.trim() : "",
        batchDelaySec,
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
      <div className="max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl border border-white/10 bg-[#121621] p-6 shadow-2xl">
        <div className="flex items-start justify-between">
          <div className="flex items-center gap-2.5">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-emerald-500/15 text-emerald-400">
              {anyShieldActive ? <ShieldCheck className="h-5 w-5" /> : <Shield className="h-5 w-5" />}
            </div>
            <div>
              <h2 className="text-base font-semibold text-white">Network Shield</h2>
              <p className="text-xs text-zinc-400">
                Bypass YouTube bot-checks &amp; rate limits — scoped strictly to CutClip.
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

        <div className="mt-5 space-y-5 text-xs">
          {/* 1. Browser Cookies (Bot-Check & Sign-In Fix) */}
          <div className="rounded-xl border border-white/10 bg-[#0A0C12] p-3.5 space-y-3">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Cookie className="h-4 w-4 text-amber-400" />
                <div>
                  <p className="font-semibold text-white">Browser Cookies (Bot-Check Fix)</p>
                  <p className="text-[11px] text-zinc-400">
                    Fixes &ldquo;Sign in to confirm you&apos;re not a bot&rdquo; &amp; age-restricted videos locally.
                  </p>
                </div>
              </div>
              {cookiesBrowser && (
                <span className="rounded-full border border-emerald-400/30 bg-emerald-500/15 px-2 py-0.5 text-[10px] font-semibold uppercase text-emerald-300">
                  {cookiesBrowser}
                </span>
              )}
            </div>

            <div className="flex flex-wrap gap-1.5">
              {browsers.map((b) => {
                const selected = cookiesBrowser === b.id;
                return (
                  <button
                    key={b.id || "off"}
                    type="button"
                    onClick={() => setCookiesBrowser(b.id)}
                    className={`rounded-lg border px-2.5 py-1.5 text-[11px] font-medium transition ${
                      selected
                        ? "border-amber-400/60 bg-amber-500/15 text-amber-200"
                        : "border-white/10 bg-white/5 text-zinc-300 hover:bg-white/10"
                    }`}
                  >
                    {b.label}
                  </button>
                );
              })}
            </div>

            {cookiesBrowser && (
              <div className="space-y-1">
                <label className="block text-[11px] text-zinc-400">
                  Browser Profile <span className="text-zinc-500">(optional — e.g. Default, Profile 1)</span>
                </label>
                <input
                  type="text"
                  value={cookiesProfile}
                  onChange={(e) => setCookiesProfile(e.target.value)}
                  placeholder="Leave blank for default profile"
                  className="w-full rounded-lg border border-white/10 bg-[#121621] px-2.5 py-1.5 text-xs text-white placeholder-zinc-500 focus:border-amber-400 focus:outline-none"
                />
                <p className="text-[10px] text-zinc-500">
                  Cookies stay 100% on your machine (passed directly to yt-dlp). Tip: for heavy daily batching, use a
                  secondary browser profile.
                </p>
              </div>
            )}
          </div>

          {/* 2. App-Scoped Proxy Shield */}
          <div className="rounded-xl border border-white/10 bg-[#0A0C12] p-3.5 space-y-3">
            <label className="flex cursor-pointer items-center justify-between gap-3">
              <div>
                <p className="font-semibold text-white">App-Scoped Proxy Shield</p>
                <p className="text-[11px] text-zinc-400">
                  Routes ONLY CutClip traffic through HTTP/HTTPS/SOCKS5 — system &amp; browser untouched.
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
              <input
                type="text"
                value={proxyUrl}
                onChange={(e) => setProxyUrl(e.target.value)}
                placeholder="socks5h://127.0.0.1:1080 or http://user:pass@host:port"
                className="w-full rounded-lg border border-white/10 bg-[#121621] px-3 py-2 font-mono text-[11px] text-white placeholder-zinc-500 focus:border-emerald-400 focus:outline-none"
              />
              <div className="flex items-center justify-between gap-2">
                <p className="text-[10px] text-zinc-500">
                  Section-only downloads keep proxy traffic tiny (~5–15 MB per clip).
                </p>
                <button
                  type="button"
                  onClick={handleTest}
                  disabled={testing || !proxyUrl.trim()}
                  className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-white/10 bg-white/5 px-2.5 py-1 text-[11px] font-medium text-zinc-200 hover:bg-white/10 disabled:opacity-40"
                >
                  {testing ? <Loader2 className="h-3 w-3 animate-spin" /> : <Shield className="h-3 w-3" />}
                  Test Proxy
                </button>
              </div>
            </div>

            {testResult && (
              <div
                className={`flex items-center gap-2 rounded-lg border px-3 py-2 text-xs ${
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
          </div>

          {/* 3. Batch Rate-Limit Pacing */}
          <div className="rounded-xl border border-white/10 bg-[#0A0C12] p-3.5 space-y-2.5">
            <div className="flex items-center gap-2">
              <Gauge className="h-4 w-4 text-indigo-400" />
              <div>
                <p className="font-semibold text-white">Batch Rate-Limit Pacing</p>
                <p className="text-[11px] text-zinc-400">
                  Polite pause between consecutive remote clip downloads to prevent IP 429 bursts.
                </p>
              </div>
            </div>
            <div className="grid grid-cols-4 gap-1.5">
              {BATCH_DELAY_OPTIONS.map((opt) => (
                <button
                  key={opt.sec}
                  type="button"
                  onClick={() => setBatchDelaySec(opt.sec)}
                  className={`rounded-lg border px-2 py-1.5 text-[11px] font-medium transition ${
                    batchDelaySec === opt.sec
                      ? "border-indigo-400/60 bg-indigo-500/20 text-indigo-200"
                      : "border-white/10 bg-white/5 text-zinc-300 hover:bg-white/10"
                  }`}
                >
                  {opt.label}
                </button>
              ))}
            </div>
          </div>

          {error && (
            <div className="rounded-xl border border-red-500/30 bg-red-500/10 px-3 py-2 text-xs text-red-200">
              {error}
            </div>
          )}

          <div className="flex items-center justify-end gap-2 pt-1">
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
              Save Network Shield
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}

import { useState } from "react";
import { CheckCircle2, ChevronDown, ChevronRight, Loader2, Send, X } from "lucide-react";
import { PreviewFeedbackLogs, SubmitFeedback } from "../../bindings/github.com/moinulmoin/cutclip/cutclipservice.js";

interface FeedbackModalProps {
  defaultCategory?: "setup" | "bug" | "feature" | "other";
  contextLabel?: string;
  prefilledMessage?: string;
  onClose: () => void;
}

export function FeedbackModal({
  defaultCategory = "bug",
  contextLabel = "Studio",
  prefilledMessage = "",
  onClose,
}: FeedbackModalProps) {
  const [category, setCategory] = useState<"setup" | "bug" | "feature" | "other">(defaultCategory);
  const [message, setMessage] = useState(prefilledMessage);
  const [email, setEmail] = useState("");
  const [includeLogs, setIncludeLogs] = useState(true);
  const [showLogs, setShowLogs] = useState(false);
  const [logPreview, setLogPreview] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [sent, setSent] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const toggleLogPreview = async () => {
    if (!showLogs) {
      const text = await PreviewFeedbackLogs();
      setLogPreview(text || "(No diagnostic logs recorded yet)");
    }
    setShowLogs((v) => !v);
  };

  const handleSubmit = async () => {
    if (message.trim().length < 3) return;
    setError(null);
    setSubmitting(true);
    try {
      await SubmitFeedback({
        message: message.trim(),
        email: email.trim(),
        category,
        context: contextLabel,
        includeLogs,
      });
      setSent(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
      <div className="w-full max-w-lg rounded-2xl border border-white/10 bg-[#121621] p-6 shadow-2xl">
        <div className="flex items-center justify-between">
          <h2 className="text-base font-semibold text-white">Send Feedback / Report Issue</h2>
          <button type="button" onClick={onClose} className="rounded-lg p-1 text-zinc-400 hover:bg-white/10 hover:text-white">
            <X className="h-4 w-4" />
          </button>
        </div>

        {sent ? (
          <div className="py-8 text-center space-y-3">
            <CheckCircle2 className="mx-auto h-10 w-10 text-emerald-400" />
            <h3 className="text-base font-semibold text-white">Report Sent!</h3>
            <p className="text-xs text-zinc-400">
              Your feedback was delivered straight to the CutClip team. Thank you!
            </p>
            <button
              type="button"
              onClick={onClose}
              className="mt-2 rounded-lg bg-indigo-500 px-5 py-2 text-xs font-semibold text-white hover:bg-indigo-400"
            >
              Done
            </button>
          </div>
        ) : (
          <div className="mt-4 space-y-4">
            <div className="grid grid-cols-4 gap-1.5 rounded-lg bg-[#0A0C12] p-1">
              {(["setup", "bug", "feature", "other"] as const).map((cat) => (
                <button
                  key={cat}
                  type="button"
                  onClick={() => setCategory(cat)}
                  className={`rounded-md py-1.5 text-xs font-medium capitalize transition ${
                    category === cat ? "bg-indigo-500 text-white" : "text-zinc-400 hover:text-white"
                  }`}
                >
                  {cat}
                </button>
              ))}
            </div>

            <div className="space-y-1.5">
              <label className="text-xs font-medium text-zinc-300">What happened?</label>
              <textarea
                rows={4}
                value={message}
                onChange={(e) => setMessage(e.target.value)}
                placeholder="Describe the issue or feature request..."
                className="w-full resize-none rounded-lg border border-white/10 bg-[#0A0C12] p-3 text-sm text-white placeholder-zinc-500 focus:border-indigo-400 focus:outline-none"
              />
            </div>

            <div className="space-y-1.5">
              <label className="text-xs font-medium text-zinc-300">Email (optional, so we can reply)</label>
              <input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="you@example.com"
                className="w-full rounded-lg border border-white/10 bg-[#0A0C12] px-3 py-2 text-sm text-white placeholder-zinc-500 focus:border-indigo-400 focus:outline-none"
              />
            </div>

            <div className="space-y-2 rounded-xl border border-white/8 bg-[#0D1018] p-3">
              <label className="flex cursor-pointer items-start gap-2.5 text-xs">
                <input
                  type="checkbox"
                  checked={includeLogs}
                  onChange={(e) => setIncludeLogs(e.target.checked)}
                  className="mt-0.5 rounded border-white/20 bg-black text-indigo-500"
                />
                <div>
                  <span className="font-medium text-zinc-200">Include redacted diagnostic logs</span>
                  <p className="text-[11px] text-zinc-400">
                    Strips home paths, private URLs/tokens, and license keys automatically.
                  </p>
                </div>
              </label>

              {includeLogs && (
                <div>
                  <button
                    type="button"
                    onClick={toggleLogPreview}
                    className="inline-flex items-center gap-1 text-[11px] font-medium text-indigo-400 hover:text-indigo-300"
                  >
                    {showLogs ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
                    {showLogs ? "Hide attached logs" : "Preview attached logs"}
                  </button>
                  {showLogs && (
                    <pre className="mt-2 max-h-28 overflow-auto rounded-lg bg-black/60 p-2 text-[10px] text-zinc-300 whitespace-pre-wrap">
                      {logPreview}
                    </pre>
                  )}
                </div>
              )}
            </div>

            {error && <p className="text-xs text-red-400">{error}</p>}

            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={onClose}
                className="rounded-lg border border-white/10 px-4 py-2 text-xs font-medium text-zinc-300 hover:bg-white/5"
              >
                Cancel
              </button>
              <button
                type="button"
                onClick={handleSubmit}
                disabled={submitting || message.trim().length < 3}
                className="inline-flex items-center gap-1.5 rounded-lg bg-indigo-500 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-400 disabled:opacity-50"
              >
                {submitting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Send className="h-3.5 w-3.5" />}
                Send Feedback
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

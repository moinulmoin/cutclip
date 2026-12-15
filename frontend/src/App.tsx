import { useCallback, useEffect, useRef, useState } from "react";
import Hls from "hls.js";
import { Events } from "@wailsio/runtime";
import {
  AlertCircle,
  CheckCircle2,
  Clock,
  Crown,
  Film,
  FolderOpen,
  Link2,
  Loader2,
  MessageSquareWarning,
  Pause,
  Play,
  Plus,
  RefreshCw,
  Scissors,
  SkipBack,
  SkipForward,
  Sparkles,
  Trash2,
  XCircle,
  Zap,
} from "lucide-react";

import * as CutClip from "../bindings/github.com/moinulmoin/cutclip/cutclipservice.js";
import * as AppEvents from "../bindings/events/index.js";
import type { BootstrapState, LoadedSource } from "../bindings/github.com/moinulmoin/cutclip/models.js";
import type { Progress as EngineProgress } from "../bindings/github.com/moinulmoin/cutclip/internal/core/engine/models.js";
import type { Status as LicenseStatus } from "../bindings/github.com/moinulmoin/cutclip/internal/core/license/models.js";
import type { ExportJob } from "../bindings/github.com/moinulmoin/cutclip/internal/core/queue/models.js";
import type { CooldownState } from "../bindings/github.com/moinulmoin/cutclip/internal/core/ytdlp/models.js";

import { EngineSetupView } from "./components/EngineSetupView";
import { Timeline, type StagedClipRange } from "./components/Timeline";
import { LicenseModal } from "./components/LicenseModal";
import { FeedbackModal } from "./components/FeedbackModal";
import { clamp, formatDurationCompact, formatTimecode } from "./lib/time";

export default function App() {
  const [bootstrap, setBootstrap] = useState<BootstrapState | null>(null);
  const [engineProgress, setEngineProgress] = useState<EngineProgress | null>(null);
  const [installingEngines, setInstallingEngines] = useState(false);
  const [setupError, setSetupError] = useState<string | null>(null);

  const [urlInput, setUrlInput] = useState("");
  const [loadingSource, setLoadingSource] = useState(false);
  const [sourceError, setSourceError] = useState<string | null>(null);
  const [source, setSource] = useState<LoadedSource | null>(null);

  // Media preview & timeline state
  const videoRef = useRef<HTMLVideoElement>(null);
  const hlsRef = useRef<Hls | null>(null);
  const [isPlaying, setIsPlaying] = useState(false);
  const [currentTime, setCurrentTime] = useState(0);
  const [inPoint, setInPoint] = useState(0);
  const [outPoint, setOutPoint] = useState(15);
  const [peaks, setPeaks] = useState<number[]>([]);
  const [thumbnails, setThumbnails] = useState<string[]>([]);

  // Clip staging & export settings
  const [clips, setClips] = useState<StagedClipRange[]>([]);
  const [exportMode, setExportMode] = useState<"fast_cut" | "precise_cut">("fast_cut");
  const [aspectRatio, setAspectRatio] = useState<"original" | "9:16" | "1:1">("original");
  const [quality, setQuality] = useState("1080");
  const [outputDir, setOutputDir] = useState("");
  const [rightTab, setRightTab] = useState<"clips" | "queue">("clips");
  const [jobs, setJobs] = useState<ExportJob[]>([]);
  const [licenseStatus, setLicenseStatus] = useState<LicenseStatus | null>(null);
  const [cooldown, setCooldown] = useState<CooldownState | null>(null);
  const [toast, setToast] = useState<string | null>(null);

  // Track whether newer live events arrived while GetBootstrapState() was in flight
  const liveFlags = useRef({ jobs: false, license: false, cooldown: false });

  // Modals
  const [showLicense, setShowLicense] = useState(false);
  const [feedbackModal, setFeedbackModal] = useState<{
    open: boolean;
    category: "setup" | "bug" | "feature" | "other";
    context: string;
    prefill: string;
  }>({ open: false, category: "bug", context: "Studio", prefill: "" });

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    setTimeout(() => setToast((cur) => (cur === msg ? null : cur)), 4000);
  }, []);

  // Initial bootstrap + Wails v3 event subscriptions (reconciled so stale snapshots never overwrite live events)
  useEffect(() => {
    const offEngine = Events.On(AppEvents.EngineProgress, (ev) => {
      if (ev.data) setEngineProgress(ev.data as EngineProgress);
    });
    const offQueue = Events.On(AppEvents.QueueUpdated, (ev) => {
      if (Array.isArray(ev.data)) {
        liveFlags.current.jobs = true;
        setJobs(ev.data as ExportJob[]);
      }
    });
    const offCooldown = Events.On(AppEvents.CooldownUpdated, (ev) => {
      if (ev.data) {
        liveFlags.current.cooldown = true;
        setCooldown(ev.data as CooldownState);
      }
    });
    const offLicense = Events.On(AppEvents.LicenseUpdated, (ev) => {
      if (ev.data) {
        liveFlags.current.license = true;
        setLicenseStatus(ev.data as LicenseStatus);
      }
    });

    CutClip.GetBootstrapState().then((st) => {
      setBootstrap(st);
      setOutputDir(st.outputDir);
      if (!liveFlags.current.jobs) setJobs(st.jobs || []);
      if (!liveFlags.current.cooldown) setCooldown(st.cooldown);
      if (!liveFlags.current.license) setLicenseStatus(st.license);
    });

    return () => {
      offEngine();
      offQueue();
      offCooldown();
      offLicense();
    };
  }, []);

  // Tick cooldown countdown locally every second when active
  useEffect(() => {
    if (!cooldown?.active) return;
    const id = setInterval(async () => {
      const fresh = await CutClip.GetCooldownStatus();
      setCooldown(fresh);
    }, 1000);
    return () => clearInterval(id);
  }, [cooldown?.active]);

  // Bind loaded source stream (supports native Range MP4 + hls.js for remote HLS on WebView2/WKWebView)
  useEffect(() => {
    const video = videoRef.current;
    if (hlsRef.current) {
      hlsRef.current.destroy();
      hlsRef.current = null;
    }
    if (!video || !source?.streamUrl) return;

    const isHLS = source.playbackMode === "hls" || source.streamUrl.includes(".m3u8");
    if (isHLS && Hls.isSupported()) {
      const hls = new Hls({ enableWorker: true });
      hls.loadSource(source.streamUrl);
      hls.attachMedia(video);
      hlsRef.current = hls;
    } else {
      video.src = source.streamUrl;
    }
    setIsPlaying(false);
    setCurrentTime(0);

    return () => {
      if (hlsRef.current) {
        hlsRef.current.destroy();
        hlsRef.current = null;
      }
    };
  }, [source]);

  // Fetch waveform peaks + keyframe thumbnails for local media
  useEffect(() => {
    setPeaks([]);
    setThumbnails([]);
    if (!source) return;

    let cancelled = false;
    if (source.peaksUrl) {
      fetch(source.peaksUrl)
        .then((r) => (r.ok ? r.json() : null))
        .then((data) => {
          if (!cancelled && data?.peaks) setPeaks(data.peaks);
        })
        .catch(() => {});
    }
    if (source.thumbsManifestUrl) {
      fetch(source.thumbsManifestUrl)
        .then((r) => (r.ok ? r.json() : null))
        .then((data) => {
          if (!cancelled && data?.urls) setThumbnails(data.urls);
        })
        .catch(() => {});
    }
    return () => {
      cancelled = true;
    };
  }, [source]);

  const seekTo = useCallback(
    (time: number) => {
      const dur = source?.duration || 0;
      const clamped = clamp(time, 0, dur);
      setCurrentTime(clamped);
      if (videoRef.current && Number.isFinite(clamped)) {
        videoRef.current.currentTime = clamped;
      }
    },
    [source?.duration]
  );

  const togglePlay = useCallback(() => {
    const v = videoRef.current;
    if (!v) return;
    if (v.paused) {
      v.play().catch(() => {});
    } else {
      v.pause();
    }
  }, []);

  // NLE Keyboard shortcuts: Space, I, O, Left/Right
  useEffect(() => {
    if (!source) return;
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement)?.tagName;
      if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;

      if (e.code === "Space") {
        e.preventDefault();
        togglePlay();
      } else if (e.key === "i" || e.key === "I") {
        e.preventDefault();
        setInPoint(clamp(currentTime, 0, Math.max(0, outPoint - 0.2)));
      } else if (e.key === "o" || e.key === "O") {
        e.preventDefault();
        setOutPoint(clamp(currentTime, Math.min(source.duration, inPoint + 0.2), source.duration));
      } else if (e.key === "ArrowLeft") {
        e.preventDefault();
        seekTo(currentTime - (e.shiftKey ? 5 : 0.25));
      } else if (e.key === "ArrowRight") {
        e.preventDefault();
        seekTo(currentTime + (e.shiftKey ? 5 : 0.25));
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [source, currentTime, inPoint, outPoint, togglePlay, seekTo]);

  const applyLoadedSource = (loaded: LoadedSource) => {
    setSource(loaded);
    setSourceError(null);
    setClips([]);
    setCurrentTime(0);
    setInPoint(0);
    setOutPoint(Math.min(loaded.duration || 15, 30));
  };

  const handleOpenLocalFile = async () => {
    setSourceError(null);
    setLoadingSource(true);
    try {
      const loaded = await CutClip.PickLocalFile();
      if (loaded) applyLoadedSource(loaded);
    } catch (err) {
      setSourceError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoadingSource(false);
    }
  };

  const handleLoadURL = async () => {
    if (!urlInput.trim()) return;
    setSourceError(null);
    setLoadingSource(true);
    try {
      const loaded = await CutClip.LoadRemoteURL(urlInput.trim());
      if (loaded) applyLoadedSource(loaded);
    } catch (err) {
      setSourceError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoadingSource(false);
    }
  };

  const handleAddClip = () => {
    if (!source || outPoint <= inPoint) return;
    const nextNum = clips.length + 1;
    const next: StagedClipRange = {
      id: `${Date.now()}-${nextNum}`,
      name: `Clip ${nextNum}`,
      startTime: Number(inPoint.toFixed(2)),
      endTime: Number(outPoint.toFixed(2)),
      mode: exportMode,
      aspectRatio,
      quality,
    };
    setClips((prev) => [...prev, next]);
    setRightTab("clips");
    showToast(`Added ${next.name} (${formatTimecode(next.startTime)} – ${formatTimecode(next.endTime)})`);
  };

  const handleExportClips = async () => {
    if (!source) return;
    const toExport: StagedClipRange[] =
      clips.length > 0
        ? clips
        : [
            {
              id: "single",
              name: "Clip 1",
              startTime: Number(inPoint.toFixed(2)),
              endTime: Number(outPoint.toFixed(2)),
              mode: exportMode,
              aspectRatio,
              quality,
            },
          ];

    try {
      await CutClip.EnqueueClips({
        sourceType: source.sourceType,
        sourcePath: source.sourcePath,
        videoId: source.videoId || "",
        title: source.title,
        outputDir,
        clips: toExport.map((c) => ({
          name: c.name,
          startTime: c.startTime,
          endTime: c.endTime,
          mode: c.mode as any,
          aspectRatio: c.aspectRatio as any,
          quality: c.quality,
        })),
      });
      setRightTab("queue");
      showToast(`Queued ${toExport.length} clip${toExport.length > 1 ? "s" : ""} for export`);
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      if (msg.includes("PRO_REQUIRED:")) {
        showToast(msg.replace("PRO_REQUIRED:", "").trim());
        setShowLicense(true);
      } else {
        setSourceError(msg);
      }
    }
  };

  const handleInstallEngines = async () => {
    setSetupError(null);
    setInstallingEngines(true);
    try {
      const updated = await CutClip.InstallEngines();
      setBootstrap((prev) => (prev ? { ...prev, engine: updated } : prev));
    } catch (err) {
      setSetupError(err instanceof Error ? err.message : String(err));
    } finally {
      setInstallingEngines(false);
    }
  };

  if (!bootstrap) {
    return (
      <div className="flex h-full w-full items-center justify-center bg-[#0B0D12] text-zinc-400">
        <Loader2 className="h-5 w-5 animate-spin" />
      </div>
    );
  }

  if (!bootstrap.engine.ready) {
    return (
      <>
        <EngineSetupView
          status={bootstrap.engine}
          progress={engineProgress}
          installing={installingEngines}
          error={setupError}
          onInstall={handleInstallEngines}
          onReportIssue={() =>
            setFeedbackModal({
              open: true,
              category: "setup",
              context: "EngineSetup",
              prefill: setupError ? `Engine setup failed:\n${setupError}\n\n` : "",
            })
          }
        />
        {feedbackModal.open && (
          <FeedbackModal
            defaultCategory={feedbackModal.category}
            contextLabel={feedbackModal.context}
            prefilledMessage={feedbackModal.prefill}
            onClose={() => setFeedbackModal((m) => ({ ...m, open: false }))}
          />
        )}
      </>
    );
  }

  const effectiveLicense = licenseStatus ?? bootstrap.license;
  const activeJobsCount = jobs.filter(
    (j) => j.status === "queued" || j.status === "downloading" || j.status === "exporting" || j.status === "paused_cooldown"
  ).length;

  return (
    <div className="flex h-full w-full flex-col bg-[#0B0D12] text-zinc-100">
      {/* Top Studio Header Bar */}
      <header className="drag-region flex h-13 shrink-0 items-center gap-3 border-b border-white/8 bg-[#0E111A] pl-20 pr-4">
        <div className="flex items-center gap-2">
          <img src="/logo.png" alt="CutClip" className="h-6 w-6 rounded-md" />
          <span className="text-sm font-semibold tracking-tight text-white">CutClip</span>
          <span className="rounded bg-white/8 px-1.5 py-0.5 text-[10px] font-medium text-zinc-400">
            v{bootstrap.appVersion}
          </span>
        </div>

        {/* Source Input Bar */}
        <div className="no-drag mx-auto flex w-full max-w-xl items-center gap-2">
          <div className="relative flex-1">
            <Link2 className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-zinc-500" />
            <input
              type="url"
              value={urlInput}
              onChange={(e) => setUrlInput(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && handleLoadURL()}
              placeholder="Paste YouTube or video URL and press Enter..."
              className="w-full rounded-lg border border-white/10 bg-[#090B10] py-1.5 pr-16 pl-8 text-xs text-white placeholder-zinc-500 focus:border-indigo-400 focus:outline-none"
            />
            <button
              type="button"
              onClick={handleLoadURL}
              disabled={loadingSource || !urlInput.trim()}
              className="absolute top-1/2 right-1 -translate-y-1/2 rounded-md bg-indigo-500 px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-indigo-400 disabled:opacity-40"
            >
              {loadingSource ? <Loader2 className="h-3 w-3 animate-spin" /> : "Load"}
            </button>
          </div>

          <button
            type="button"
            onClick={handleOpenLocalFile}
            disabled={loadingSource}
            className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-white/10 bg-white/5 px-3 py-1.5 text-xs font-medium text-zinc-200 hover:bg-white/10"
          >
            <FolderOpen className="h-3.5 w-3.5 text-indigo-400" />
            Local File
          </button>
        </div>

        {/* Right Controls */}
        <div className="no-drag flex items-center gap-2">
          <button
            type="button"
            onClick={() => setShowLicense(true)}
            className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-semibold transition ${
              effectiveLicense.isPro
                ? "border border-amber-400/30 bg-amber-400/10 text-amber-300 hover:bg-amber-400/20"
                : "border border-indigo-400/30 bg-indigo-500/15 text-indigo-300 hover:bg-indigo-500/25"
            }`}
          >
            <Crown className="h-3.5 w-3.5" />
            {effectiveLicense.isPro ? "Pro" : "Upgrade"}
          </button>

          <button
            type="button"
            onClick={() =>
              setFeedbackModal({ open: true, category: "bug", context: "TopBar", prefill: "" })
            }
            title="Send Feedback / Report Issue"
            className="rounded-lg border border-white/10 bg-white/5 p-1.5 text-zinc-400 hover:bg-white/10 hover:text-white"
          >
            <MessageSquareWarning className="h-4 w-4" />
          </button>
        </div>
      </header>

      {/* Remote Cooldown / Recovery Banner */}
      {cooldown?.active && (
        <div className="flex items-center justify-between border-b border-amber-500/30 bg-amber-500/10 px-4 py-2 text-xs text-amber-200">
          <div className="flex items-center gap-2">
            <Clock className="h-4 w-4 text-amber-400" />
            <span>
              <strong>Remote cooldown active ({cooldown.remainingSeconds}s remaining):</strong> {cooldown.reason}
            </span>
          </div>
          <button
            type="button"
            onClick={async () => setCooldown(await CutClip.ResetCooldown())}
            className="inline-flex items-center gap-1 rounded-md border border-amber-400/40 bg-amber-500/20 px-2.5 py-1 text-[11px] font-medium text-amber-100 hover:bg-amber-500/30"
          >
            <RefreshCw className="h-3 w-3" />
            Resume Now
          </button>
        </div>
      )}

      {/* Main Studio Body */}
      <div className="flex min-h-0 flex-1 overflow-hidden">
        {/* Left/Center Preview + Timeline Workspace */}
        <main className="flex min-w-0 flex-1 flex-col gap-3 p-4">
          {sourceError && (
            <div className="flex items-center justify-between rounded-xl border border-red-500/30 bg-red-500/10 px-3.5 py-2.5 text-xs text-red-200">
              <span className="flex items-center gap-2">
                <AlertCircle className="h-4 w-4 text-red-400" />
                {sourceError}
              </span>
              <button type="button" onClick={() => setSourceError(null)} className="text-red-300 hover:text-white">
                Dismiss
              </button>
            </div>
          )}

          {!source ? (
            <div className="flex flex-1 flex-col items-center justify-center rounded-2xl border border-dashed border-white/12 bg-[#0F131D]/60 p-8 text-center">
              <div className="flex h-14 w-14 items-center justify-center rounded-2xl bg-indigo-500/15 text-indigo-400">
                <Scissors className="h-7 w-7" />
              </div>
              <h2 className="mt-4 text-lg font-semibold text-white">Drop into CutClip v2 Studio</h2>
              <p className="mt-1 max-w-md text-xs text-zinc-400">
                Open a local video file (MP4, MOV, MKV, WebM) or paste any YouTube / web URL above to scrub, mark
                multiple clips, and export at full hardware speed.
              </p>
              <div className="mt-5 flex items-center gap-3">
                <button
                  type="button"
                  onClick={handleOpenLocalFile}
                  className="inline-flex items-center gap-2 rounded-lg bg-indigo-500 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-400"
                >
                  <FolderOpen className="h-4 w-4" />
                  Open Local Video
                </button>
              </div>
            </div>
          ) : (
            <>
              {/* Source Title & Codec Meta */}
              <div className="flex items-center justify-between gap-3">
                <div className="min-w-0">
                  <h2 className="truncate text-sm font-semibold text-white">{source.title}</h2>
                  <p className="text-[11px] text-zinc-400">
                    {source.sourceType === "local"
                      ? `${source.width}×${source.height} • ${source.videoCodec?.toUpperCase() || "VIDEO"} • ${formatDurationCompact(source.duration)}`
                      : `${source.uploader || "Remote Video"} • ${formatDurationCompact(source.duration)}${
                          source.heatmap?.length ? " • Most Replayed Peaks Loaded" : ""
                        }`}
                  </p>
                </div>
                <div className="tabular-time rounded-lg border border-white/10 bg-[#121621] px-2.5 py-1 text-xs text-amber-300">
                  {formatTimecode(currentTime)} / {formatTimecode(source.duration)}
                </div>
              </div>

              {/* Video Preview Stage */}
              <div className="relative flex min-h-0 flex-1 items-center justify-center overflow-hidden rounded-xl border border-white/10 bg-black">
                {source.streamUrl ? (
                  <video
                    ref={videoRef}
                    playsInline
                    onTimeUpdate={(e) => setCurrentTime(e.currentTarget.currentTime)}
                    onPlay={() => setIsPlaying(true)}
                    onPause={() => setIsPlaying(false)}
                    onClick={togglePlay}
                    className="max-h-full max-w-full cursor-pointer object-contain"
                  />
                ) : (
                  <div className="flex flex-col items-center gap-2 text-center p-6">
                    {source.thumbnail && (
                      <img src={source.thumbnail} alt="" className="max-h-48 rounded-lg opacity-80" />
                    )}
                    <p className="text-xs text-zinc-400">
                      Remote preview stream unavailable — use timeline & chapters below to mark clip timestamps.
                    </p>
                  </div>
                )}

                {/* Visual Crop Overlay Guide */}
                {aspectRatio !== "original" && (
                  <div className="pointer-events-none absolute inset-0 flex items-center justify-center">
                    <div
                      className={`h-[92%] border-2 border-dashed border-indigo-400/90 bg-indigo-500/5 shadow-[0_0_0_9999px_rgba(0,0,0,0.45)] ${
                        aspectRatio === "9:16" ? "aspect-[9/16]" : "aspect-square"
                      }`}
                    />
                  </div>
                )}
              </div>

              {/* Transport & Mark Controls */}
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    onClick={() => seekTo(currentTime - 5)}
                    className="rounded-lg border border-white/10 bg-white/5 p-1.5 text-zinc-300 hover:bg-white/10"
                    title="Back 5s"
                  >
                    <SkipBack className="h-3.5 w-3.5" />
                  </button>
                  <button
                    type="button"
                    onClick={togglePlay}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-white/10 px-3 py-1.5 text-xs font-semibold text-white hover:bg-white/15"
                  >
                    {isPlaying ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
                    {isPlaying ? "Pause" : "Play"}
                  </button>
                  <button
                    type="button"
                    onClick={() => seekTo(currentTime + 5)}
                    className="rounded-lg border border-white/10 bg-white/5 p-1.5 text-zinc-300 hover:bg-white/10"
                    title="Forward 5s"
                  >
                    <SkipForward className="h-3.5 w-3.5" />
                  </button>
                </div>

                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={() => setInPoint(clamp(currentTime, 0, Math.max(0, outPoint - 0.2)))}
                    className="rounded-lg border border-white/10 bg-white/5 px-2.5 py-1.5 text-xs font-medium text-zinc-200 hover:bg-white/10"
                  >
                    Set In <span className="ml-1 text-[10px] text-zinc-500">[I]</span>
                  </button>
                  <button
                    type="button"
                    onClick={() =>
                      setOutPoint(clamp(currentTime, Math.min(source.duration, inPoint + 0.2), source.duration))
                    }
                    className="rounded-lg border border-white/10 bg-white/5 px-2.5 py-1.5 text-xs font-medium text-zinc-200 hover:bg-white/10"
                  >
                    Set Out <span className="ml-1 text-[10px] text-zinc-500">[O]</span>
                  </button>
                  <button
                    type="button"
                    onClick={handleAddClip}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500/20 border border-emerald-400/40 px-3 py-1.5 text-xs font-semibold text-emerald-200 hover:bg-emerald-500/30"
                  >
                    <Plus className="h-3.5 w-3.5" />
                    Add Clip Range
                  </button>
                </div>
              </div>

              {/* Interactive Timeline */}
              <Timeline
                duration={source.duration}
                currentTime={currentTime}
                inPoint={inPoint}
                outPoint={outPoint}
                clips={clips}
                peaks={peaks}
                thumbnails={thumbnails}
                chapters={source.chapters || []}
                heatmap={source.heatmap || []}
                onSeek={seekTo}
                onChangeIn={setInPoint}
                onChangeOut={setOutPoint}
                onSelectClip={(c) => {
                  setInPoint(c.startTime);
                  setOutPoint(c.endTime);
                  seekTo(c.startTime);
                }}
              />
            </>
          )}
        </main>

        {/* Right Panel: Clips & Export Queue */}
        <aside className="flex w-84 shrink-0 flex-col border-l border-white/8 bg-[#0E111A]">
          <div className="grid grid-cols-2 border-b border-white/8 p-1.5">
            <button
              type="button"
              onClick={() => setRightTab("clips")}
              className={`rounded-lg py-1.5 text-xs font-semibold transition ${
                rightTab === "clips" ? "bg-white/10 text-white" : "text-zinc-400 hover:text-zinc-200"
              }`}
            >
              Clips ({clips.length})
            </button>
            <button
              type="button"
              onClick={() => setRightTab("queue")}
              className={`rounded-lg py-1.5 text-xs font-semibold transition ${
                rightTab === "queue" ? "bg-white/10 text-white" : "text-zinc-400 hover:text-zinc-200"
              }`}
            >
              Queue {activeJobsCount > 0 ? `(${activeJobsCount} active)` : `(${jobs.length})`}
            </button>
          </div>

          {rightTab === "clips" ? (
            <div className="flex min-h-0 flex-1 flex-col">
              {/* Export Settings */}
              <div className="space-y-3 border-b border-white/8 p-3.5 text-xs">
                <div>
                  <label className="text-[11px] font-medium text-zinc-400">Cut Engine</label>
                  <div className="mt-1 grid grid-cols-2 gap-1.5">
                    <button
                      type="button"
                      onClick={() => setExportMode("fast_cut")}
                      className={`flex items-center justify-center gap-1 rounded-lg border py-1.5 font-medium ${
                        exportMode === "fast_cut"
                          ? "border-indigo-400/60 bg-indigo-500/20 text-indigo-200"
                          : "border-white/10 bg-white/5 text-zinc-400"
                      }`}
                    >
                      <Zap className="h-3 w-3" /> Fast Cut
                    </button>
                    <button
                      type="button"
                      onClick={() => setExportMode("precise_cut")}
                      className={`flex items-center justify-center gap-1 rounded-lg border py-1.5 font-medium ${
                        exportMode === "precise_cut"
                          ? "border-indigo-400/60 bg-indigo-500/20 text-indigo-200"
                          : "border-white/10 bg-white/5 text-zinc-400"
                      }`}
                    >
                      <Film className="h-3 w-3" /> Precise Cut
                    </button>
                  </div>
                </div>

                <div>
                  <label className="flex items-center justify-between text-[11px] font-medium text-zinc-400">
                    <span>Aspect Ratio</span>
                    {!effectiveLicense.isPro && (
                      <span className="text-[10px] text-amber-400">9:16 / 1:1 = Pro</span>
                    )}
                  </label>
                  <div className="mt-1 grid grid-cols-3 gap-1.5">
                    {(["original", "9:16", "1:1"] as const).map((ar) => (
                      <button
                        key={ar}
                        type="button"
                        onClick={() => {
                          setAspectRatio(ar);
                          if (ar !== "original") setExportMode("precise_cut");
                        }}
                        className={`rounded-lg border py-1.5 font-medium capitalize ${
                          aspectRatio === ar
                            ? "border-indigo-400/60 bg-indigo-500/20 text-indigo-200"
                            : "border-white/10 bg-white/5 text-zinc-400"
                        }`}
                      >
                        {ar}
                      </button>
                    ))}
                  </div>
                </div>

                {source?.sourceType === "remote" && (
                  <div className="flex items-center justify-between">
                    <span className="text-[11px] font-medium text-zinc-400">Max Quality</span>
                    <select
                      value={quality}
                      onChange={(e) => setQuality(e.target.value)}
                      className="rounded-md border border-white/10 bg-[#0A0C12] px-2 py-1 text-xs text-white"
                    >
                      <option value="2160">4K (2160p)</option>
                      <option value="1080">1080p HD</option>
                      <option value="720">720p</option>
                    </select>
                  </div>
                )}

                <div className="flex items-center justify-between gap-2">
                  <span className="truncate text-[11px] text-zinc-500" title={outputDir}>
                    Save to: {outputDir.split(/[\\/]/).slice(-2).join("/")}
                  </span>
                  <button
                    type="button"
                    onClick={async () => {
                      const picked = await CutClip.PickOutputDir();
                      if (picked) setOutputDir(picked);
                    }}
                    className="shrink-0 text-[11px] font-medium text-indigo-400 hover:text-indigo-300"
                  >
                    Change
                  </button>
                </div>
              </div>

              {/* Staged Clips List */}
              <div className="min-h-0 flex-1 space-y-2 overflow-y-auto p-3">
                {clips.length === 0 ? (
                  <div className="rounded-xl border border-dashed border-white/10 p-4 text-center text-xs text-zinc-500">
                    Use <strong className="text-zinc-300">I / O</strong> and{" "}
                    <strong className="text-zinc-300">Add Clip Range</strong> to queue multiple clips, or hit Export
                    below to cut the current selection directly.
                  </div>
                ) : (
                  clips.map((c) => (
                    <div
                      key={c.id}
                      className="rounded-xl border border-white/8 bg-[#131722] p-2.5 text-xs transition hover:border-white/20"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <input
                          value={c.name}
                          onChange={(e) =>
                            setClips((prev) =>
                              prev.map((x) => (x.id === c.id ? { ...x, name: e.target.value } : x))
                            )
                          }
                          className="w-full bg-transparent font-semibold text-white focus:outline-none"
                        />
                        <button
                          type="button"
                          onClick={() => setClips((prev) => prev.filter((x) => x.id !== c.id))}
                          className="text-zinc-500 hover:text-red-400"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                      <div className="mt-1 flex items-center justify-between text-[11px] text-zinc-400 tabular-time">
                        <span>
                          {formatTimecode(c.startTime)} → {formatTimecode(c.endTime)}
                        </span>
                        <span className="rounded bg-white/8 px-1.5 py-0.5 text-[10px] text-zinc-300">
                          {c.aspectRatio === "original" ? (c.mode === "fast_cut" ? "Fast" : "Precise") : c.aspectRatio}
                        </span>
                      </div>
                    </div>
                  ))
                )}
              </div>

              {/* Primary Export Action */}
              <div className="border-t border-white/8 p-3">
                <button
                  type="button"
                  onClick={handleExportClips}
                  disabled={!source || outPoint <= inPoint}
                  className="flex w-full items-center justify-center gap-2 rounded-xl bg-indigo-500 py-2.5 text-xs font-semibold text-white shadow-lg shadow-indigo-500/20 transition hover:bg-indigo-400 disabled:cursor-not-allowed disabled:opacity-40"
                >
                  <Sparkles className="h-4 w-4" />
                  Export {clips.length > 0 ? `${clips.length} Clips` : "Current Selection"}
                </button>
              </div>
            </div>
          ) : (
            /* Export Queue Tab */
            <div className="flex min-h-0 flex-1 flex-col">
              <div className="flex items-center justify-between border-b border-white/8 px-3.5 py-2 text-[11px] text-zinc-400">
                <span>Persisted Export Queue</span>
                {jobs.length > 0 && (
                  <button
                    type="button"
                    onClick={() => CutClip.ClearCompletedJobs()}
                    className="text-zinc-400 hover:text-white"
                  >
                    Clear Done
                  </button>
                )}
              </div>
              <div className="min-h-0 flex-1 space-y-2 overflow-y-auto p-3">
                {jobs.length === 0 ? (
                  <p className="py-8 text-center text-xs text-zinc-500">No exports in queue yet.</p>
                ) : (
                  jobs.map((job) => (
                    <div key={job.id} className="rounded-xl border border-white/8 bg-[#131722] p-3 text-xs">
                      <div className="flex items-start justify-between gap-2">
                        <div className="min-w-0">
                          <p className="truncate font-semibold text-white">
                            {job.clip.name || job.title}
                          </p>
                          <p className="truncate text-[11px] text-zinc-400">
                            {formatTimecode(job.clip.startTime)} – {formatTimecode(job.clip.endTime)} •{" "}
                            {job.sourceType}
                          </p>
                        </div>
                        {(job.status === "queued" ||
                          job.status === "downloading" ||
                          job.status === "exporting" ||
                          job.status === "paused_cooldown") && (
                          <button
                            type="button"
                            onClick={() => CutClip.CancelJob(job.id)}
                            className="text-zinc-500 hover:text-red-400"
                            title="Cancel job"
                          >
                            <XCircle className="h-4 w-4" />
                          </button>
                        )}
                      </div>

                      {(job.status === "downloading" || job.status === "exporting") && (
                        <div className="mt-2 space-y-1">
                          <div className="flex justify-between text-[10px] text-indigo-300">
                            <span className="capitalize">{job.status}...</span>
                            <span className="tabular-time">{Math.round(job.progress)}%</span>
                          </div>
                          <div className="h-1.5 w-full overflow-hidden rounded-full bg-white/10">
                            <div
                              className="h-full bg-indigo-500 transition-all"
                              style={{ width: `${Math.max(4, Math.min(100, job.progress))}%` }}
                            />
                          </div>
                        </div>
                      )}

                      {job.status === "done" && (
                        <div className="mt-2 flex items-center justify-between">
                          <span className="inline-flex items-center gap-1 text-[11px] text-emerald-400">
                            <CheckCircle2 className="h-3.5 w-3.5" /> Saved
                          </span>
                          <button
                            type="button"
                            onClick={() => CutClip.RevealInFolder(job.outputPath || "")}
                            className="rounded-md bg-white/8 px-2 py-0.5 text-[11px] font-medium text-zinc-200 hover:bg-white/15"
                          >
                            Show File
                          </button>
                        </div>
                      )}

                      {job.status === "paused_cooldown" && (
                        <p className="mt-1.5 text-[11px] text-amber-300">Paused for cooldown — will auto-resume.</p>
                      )}

                      {job.status === "failed" && (
                        <p className="mt-1.5 text-[11px] text-red-400">{job.error || "Export failed"}</p>
                      )}

                      {job.status === "canceled" && (
                        <p className="mt-1.5 text-[11px] text-zinc-500">Canceled</p>
                      )}
                    </div>
                  ))
                )}
              </div>
            </div>
          )}
        </aside>
      </div>

      {/* Toast Notification */}
      {toast && (
        <div className="fixed bottom-4 left-1/2 z-50 -translate-x-1/2 rounded-full border border-white/15 bg-[#171C2A] px-4 py-2 text-xs font-medium text-white shadow-xl">
          {toast}
        </div>
      )}

      {/* Modals */}
      {showLicense && (
        <LicenseModal
          status={effectiveLicense}
          onClose={() => setShowLicense(false)}
          onActivate={async (key) => {
            const st = await CutClip.ActivateLicense(key);
            liveFlags.current.license = true;
            setLicenseStatus(st);
            showToast("CutClip Pro activated!");
          }}
          onDeactivate={async () => {
            const st = await CutClip.DeactivateLicense();
            liveFlags.current.license = true;
            setLicenseStatus(st);
            showToast("License deactivated on this device");
          }}
        />
      )}

      {feedbackModal.open && (
        <FeedbackModal
          defaultCategory={feedbackModal.category}
          contextLabel={feedbackModal.context}
          prefilledMessage={feedbackModal.prefill}
          onClose={() => setFeedbackModal((m) => ({ ...m, open: false }))}
        />
      )}
    </div>
  );
}

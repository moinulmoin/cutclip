import { useCallback, useEffect, useRef, useState } from "react";
import Hls from "hls.js";
import { Events } from "@wailsio/runtime";
import {
  AlertCircle,
  Bot,
  CheckCircle2,
  Clock,
  Crown,
  Film,
  Flame,
  FolderOpen,
  Link2,
  Loader2,
  MessageSquareWarning,
  Pause,
  Play,
  Plus,
  RefreshCw,
  Scissors,
  Shield,
  SkipBack,
  SkipForward,
  Sparkles,
  Subtitles,
  Trash2,
  Wand2,
  XCircle,
  Zap,
} from "lucide-react";

import * as CutClip from "../bindings/github.com/moinulmoin/cutclip/cutclipservice.js";
import * as AppEvents from "../bindings/events/index.js";
import type { BootstrapState, LoadedSource, MCPTimelinePush } from "../bindings/github.com/moinulmoin/cutclip/models.js";
import type { Cue } from "../bindings/github.com/moinulmoin/cutclip/internal/core/captions/models.js";
import type { Progress as EngineProgress } from "../bindings/github.com/moinulmoin/cutclip/internal/core/engine/models.js";
import type { Candidate as HighlightCandidate } from "../bindings/github.com/moinulmoin/cutclip/internal/core/highlights/models.js";
import type { Status as LicenseStatus } from "../bindings/github.com/moinulmoin/cutclip/internal/core/license/models.js";
import type { Config as ProxyConfig } from "../bindings/github.com/moinulmoin/cutclip/internal/core/proxycfg/models.js";
import type { ExportJob } from "../bindings/github.com/moinulmoin/cutclip/internal/core/queue/models.js";
import type { Info as UpdateInfo } from "../bindings/github.com/moinulmoin/cutclip/internal/core/updater/models.js";
import type { CooldownState } from "../bindings/github.com/moinulmoin/cutclip/internal/core/ytdlp/models.js";

import { EngineSetupView } from "./components/EngineSetupView";
import { Timeline, type StagedClipRange } from "./components/Timeline";
import { LicenseModal } from "./components/LicenseModal";
import { FeedbackModal } from "./components/FeedbackModal";
import { MCPModal } from "./components/MCPModal";
import { NetworkModal } from "./components/NetworkModal";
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
  const videoFrameRef = useRef<HTMLDivElement>(null);
  const hlsRef = useRef<Hls | null>(null);
  const [isPlaying, setIsPlaying] = useState(false);
  const [videoError, setVideoError] = useState<string | null>(null);
  const [videoDims, setVideoDims] = useState<{ w: number; h: number }>({ w: 16, h: 9 });
  const [currentTime, setCurrentTime] = useState(0);
  const [inPoint, setInPoint] = useState(0);
  const [outPoint, setOutPoint] = useState(15);
  const [peaks, setPeaks] = useState<number[]>([]);
  const [thumbnails, setThumbnails] = useState<string[]>([]);

  // Phase 2: Highlights, Captions, Reframe styles & Presets
  const [highlights, setHighlights] = useState<HighlightCandidate[]>([]);
  const [detectingHighlights, setDetectingHighlights] = useState(false);
  const [captionCues, setCaptionCues] = useState<Cue[]>([]);
  const [loadingCaptions, setLoadingCaptions] = useState(false);
  const [burnCaptions, setBurnCaptions] = useState(false);
  const [exportSrt, setExportSrt] = useState(false);

  // Clip staging & export settings
  const [clips, setClips] = useState<StagedClipRange[]>([]);
  const [exportMode, setExportMode] = useState<"fast_cut" | "precise_cut">("fast_cut");
  const [aspectRatio, setAspectRatio] = useState<"original" | "9:16" | "1:1">("original");
  const [reframeStyle, setReframeStyle] = useState<"crop" | "blur_bg" | "split_lr">("crop");
  const [cropOffset, setCropOffset] = useState<number>(0); // -1 (left) .. 0 (center) .. +1 (right)
  const [preset, setPreset] = useState<"mp4" | "discord_10mb" | "gif" | "audio_mp3" | "editing_prores">("mp4");
  const [quality, setQuality] = useState("1080");
  const [outputDir, setOutputDir] = useState("");
  const [rightTab, setRightTab] = useState<"clips" | "highlights" | "queue">("clips");
  const [jobs, setJobs] = useState<ExportJob[]>([]);
  const [licenseStatus, setLicenseStatus] = useState<LicenseStatus | null>(null);
  const [cooldown, setCooldown] = useState<CooldownState | null>(null);
  const [toast, setToast] = useState<string | null>(null);
  const [updateInfo, setUpdateInfo] = useState<UpdateInfo | null>(null);

  const [isDraggingFile, setIsDraggingFile] = useState(false);

  // Track whether newer live events arrived while GetBootstrapState() was in flight
  const liveFlags = useRef({ jobs: false, license: false, cooldown: false });
  const sourceVersionRef = useRef(0);
  const previewingSelectionRef = useRef(false);
  const handleDroppedPathRef = useRef<(filePath: string) => void>(() => {});

  // Modals
  const [showLicense, setShowLicense] = useState(false);
  const [showMCP, setShowMCP] = useState(false);
  const [showNetwork, setShowNetwork] = useState(false);
  const [proxyConfig, setProxyConfig] = useState<ProxyConfig>({
    enabled: false,
    proxyUrl: "",
    cookiesBrowser: "",
    cookiesProfile: "",
    batchDelaySec: 2,
  });
  const [showAdvancedExport, setShowAdvancedExport] = useState(false);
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
    const offMcpPush = Events.On(AppEvents.McpTimelineClips, (ev) => {
      const payload = ev.data as MCPTimelinePush | undefined;
      if (!payload?.source) return;
      sourceVersionRef.current += 1;
      setSource(payload.source);
      setSourceError(null);
      setHighlights([]);
      setDetectingHighlights(false);
      setLoadingCaptions(false);
      const firstCues = (payload.clips || []).find((c) => c.captionCues && c.captionCues.length > 0)?.captionCues || [];
      setCaptionCues(firstCues);
      const mapped: StagedClipRange[] = (payload.clips || []).map((c, idx) => ({
        id: `mcp-${Date.now()}-${idx}`,
        name: c.name || `AI Clip ${idx + 1}`,
        startTime: c.startTime,
        endTime: c.endTime,
        mode: (c.mode as any) || "precise_cut",
        aspectRatio: (c.aspectRatio as any) || "original",
        reframeStyle: (c.reframeStyle as any) || "crop",
        cropOffset: typeof c.cropOffset === "number" ? c.cropOffset : 0,
        preset: (c.preset as any) || "mp4",
        quality: c.quality || "1080",
        burnCaptions: !!c.burnCaptions,
        exportSrt: !!c.exportSrt,
      }));
      setClips(mapped);
      if (mapped.length > 0) {
        setInPoint(mapped[0].startTime);
        setOutPoint(mapped[0].endTime);
      }
      setRightTab("clips");
      showToast(`AI Agent pushed ${mapped.length} clip${mapped.length === 1 ? "" : "s"} onto your timeline!`);
    });

    const offFileDrop = Events.On(AppEvents.FileDropped, (ev) => {
      setIsDraggingFile(false);
      const dropped = typeof ev.data === "string" ? ev.data : "";
      if (dropped) {
        handleDroppedPathRef.current(dropped);
      }
    });
    const offUpdate = Events.On(AppEvents.UpdateAvailable, (ev) => {
      const info = ev.data as UpdateInfo | undefined;
      if (info?.available) {
        setUpdateInfo(info);
      }
    });

    CutClip.GetBootstrapState().then((st) => {
      setBootstrap(st);
      setOutputDir(st.outputDir);
      if (!liveFlags.current.jobs) setJobs(st.jobs || []);
      if (!liveFlags.current.cooldown) setCooldown(st.cooldown);
      if (!liveFlags.current.license) setLicenseStatus(st.license);
      if (st.update?.available) setUpdateInfo((prev) => prev ?? st.update ?? null);
      if (st.proxy) setProxyConfig(st.proxy);
    });

    return () => {
      offEngine();
      offQueue();
      offCooldown();
      offLicense();
      offMcpPush();
      offFileDrop();
      offUpdate();
    };
  }, [showToast]);

  // Tick cooldown countdown locally every second when active
  useEffect(() => {
    if (!cooldown?.active) return;
    const id = setInterval(async () => {
      const fresh = await CutClip.GetCooldownStatus();
      setCooldown(fresh);
    }, 1000);
    return () => clearInterval(id);
  }, [cooldown?.active]);

  // Bind loaded source stream (progressive H.264+AAC MP4 or native HLS on WKWebView, hls.js fallback on WebView2)
  useEffect(() => {
    const video = videoRef.current;
    if (hlsRef.current) {
      hlsRef.current.destroy();
      hlsRef.current = null;
    }
    setVideoError(null);
    setIsPlaying(false);
    setCurrentTime(0);
    if (source?.width && source?.height) {
      setVideoDims({ w: source.width, h: source.height });
    } else {
      setVideoDims({ w: 16, h: 9 });
    }
    if (!video || !source?.streamUrl) return;

    const isHLS =
      source.playbackMode === "hls" ||
      (source.playbackMode !== "progressive" &&
        (source.streamUrl.includes(".m3u8") || source.streamUrl.includes("hls_playlist")));
    const canNativeHLS = video.canPlayType("application/vnd.apple.mpegurl") !== "";

    if (isHLS && !canNativeHLS && Hls.isSupported()) {
      const hls = new Hls({ enableWorker: true });
      hls.on(Hls.Events.ERROR, (_ev, data) => {
        if (data.fatal) {
          setIsPlaying(false);
          setVideoError("Preview stream failed to load — timeline & export still work.");
        }
      });
      hls.loadSource(source.streamUrl);
      hls.attachMedia(video);
      hlsRef.current = hls;
    } else {
      video.src = source.streamUrl;
      video.load();
    }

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
    if (!v || videoError) return;
    previewingSelectionRef.current = false;
    if (v.paused) {
      v.play().catch(() => {
        setIsPlaying(false);
      });
    } else {
      v.pause();
    }
  }, [videoError]);

  const handlePlaySelection = useCallback(() => {
    const v = videoRef.current;
    if (!v || !source || videoError || outPoint <= inPoint) return;
    previewingSelectionRef.current = true;
    v.currentTime = inPoint;
    setCurrentTime(inPoint);
    v.play().catch(() => {
      previewingSelectionRef.current = false;
      setIsPlaying(false);
    });
  }, [source, videoError, inPoint, outPoint]);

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

  const handleProGateError = (err: unknown) => {
    const msg = err instanceof Error ? err.message : String(err);
    if (msg.includes("PRO_REQUIRED:")) {
      showToast(msg.replace("PRO_REQUIRED:", "").trim());
      setShowLicense(true);
    } else {
      setSourceError(msg);
    }
  };

  const applyLoadedSource = (loaded: LoadedSource) => {
    sourceVersionRef.current += 1;
    previewingSelectionRef.current = false;
    setSource(loaded);
    setSourceError(null);
    setClips([]);
    setHighlights([]);
    setCaptionCues([]);
    setDetectingHighlights(false);
    setLoadingCaptions(false);
    setCurrentTime(0);
    setInPoint(0);
    setOutPoint(Math.min(loaded.duration || 15, 30));
  };

  handleDroppedPathRef.current = async (filePath: string) => {
    const lower = filePath.toLowerCase();
    if (lower.endsWith(".srt") || lower.endsWith(".vtt")) {
      if (!source) {
        showToast("Load a video first, then drop an .SRT or .VTT file to attach captions.");
        return;
      }
      const reqVersion = sourceVersionRef.current;
      setLoadingCaptions(true);
      try {
        const cues = await CutClip.LoadSubtitleFile(filePath);
        if (sourceVersionRef.current !== reqVersion) return;
        if (cues?.length) {
          setCaptionCues(cues);
          setBurnCaptions(true);
          showToast(`Imported ${cues.length} subtitle cues from dropped file!`);
        }
      } catch (err) {
        if (sourceVersionRef.current === reqVersion) handleProGateError(err);
      } finally {
        if (sourceVersionRef.current === reqVersion) setLoadingCaptions(false);
      }
      return;
    }

    setSourceError(null);
    setLoadingSource(true);
    try {
      const loaded = await CutClip.LoadLocalFile(filePath);
      if (loaded) {
        applyLoadedSource(loaded);
        showToast(`Loaded ${loaded.title}`);
      }
    } catch (err) {
      setSourceError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoadingSource(false);
    }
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

  const handleDetectHighlights = async () => {
    if (!source) return;
    const reqVersion = sourceVersionRef.current;
    setDetectingHighlights(true);
    try {
      const found = await CutClip.DetectHighlights({
        sourceType: source.sourceType,
        mediaId: source.mediaId || "",
        duration: source.duration,
        heatmap: source.heatmap || [],
        chapters: source.chapters || [],
        maxResults: 6,
      });
      if (sourceVersionRef.current !== reqVersion) return;
      setHighlights(found || []);
      setRightTab("highlights");
      if (!found || found.length === 0) {
        showToast("No strong peaks detected — try marking ranges manually or using an AI agent via MCP.");
      } else {
        showToast(`Found ${found.length} highlight moments!`);
      }
    } catch (err) {
      if (sourceVersionRef.current !== reqVersion) return;
      handleProGateError(err);
    } finally {
      if (sourceVersionRef.current === reqVersion) {
        setDetectingHighlights(false);
      }
    }
  };

  const handleLoadCaptions = async () => {
    if (!source) return;
    const reqVersion = sourceVersionRef.current;
    setLoadingCaptions(true);
    try {
      if (source.sourceType === "remote") {
        const tr = await CutClip.FetchRemoteCaptions(source.sourcePath, "en");
        if (sourceVersionRef.current !== reqVersion) return;
        if (tr?.cues?.length) {
          setCaptionCues(tr.cues);
          setBurnCaptions(true);
          showToast(`Loaded ${tr.cues.length} caption cues (${tr.language})!`);
        }
      } else {
        const cues = await CutClip.PickSubtitleFile();
        if (sourceVersionRef.current !== reqVersion) return;
        if (cues?.length) {
          setCaptionCues(cues);
          setBurnCaptions(true);
          showToast(`Imported ${cues.length} subtitle cues!`);
        }
      }
    } catch (err) {
      if (sourceVersionRef.current !== reqVersion) return;
      handleProGateError(err);
    } finally {
      if (sourceVersionRef.current === reqVersion) {
        setLoadingCaptions(false);
      }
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
      reframeStyle,
      cropOffset,
      preset,
      quality,
      burnCaptions: burnCaptions && captionCues.length > 0,
      exportSrt: exportSrt && captionCues.length > 0,
    };
    setClips((prev) => [...prev, next]);
    setRightTab("clips");
    showToast(`Added ${next.name} (${formatTimecode(next.startTime)} – ${formatTimecode(next.endTime)})`);
  };

  const handleAddHighlight = (h: HighlightCandidate) => {
    const next: StagedClipRange = {
      id: `${Date.now()}-${h.id}`,
      name: h.suggestedTitle || `Highlight`,
      startTime: h.startTime,
      endTime: h.endTime,
      mode: exportMode,
      aspectRatio,
      reframeStyle,
      cropOffset,
      preset,
      quality,
      burnCaptions: burnCaptions && captionCues.length > 0,
      exportSrt: exportSrt && captionCues.length > 0,
    };
    setClips((prev) => [...prev, next]);
    showToast(`Added "${next.name}" to Clips`);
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
              reframeStyle,
              cropOffset,
              preset,
              quality,
              burnCaptions: burnCaptions && captionCues.length > 0,
              exportSrt: exportSrt && captionCues.length > 0,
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
          reframeStyle: c.reframeStyle as any,
          cropOffset: c.cropOffset,
          preset: c.preset as any,
          quality: c.quality,
          burnCaptions: c.burnCaptions,
          exportSrt: c.exportSrt,
          captionCues: c.burnCaptions || c.exportSrt ? captionCues : [],
        })),
      });
      setRightTab("queue");
      showToast(`Queued ${toExport.length} clip${toExport.length > 1 ? "s" : ""} for export`);
    } catch (err) {
      handleProGateError(err);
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
    (j) =>
      j.status === "queued" ||
      j.status === "downloading" ||
      j.status === "exporting" ||
      j.status === "paused_cooldown"
  ).length;
  const selectionDuration = Math.max(0, outPoint - inPoint);
  const activeCaption =
    burnCaptions && captionCues.length > 0 && preset !== "audio_mp3"
      ? captionCues.find((c) => currentTime >= c.start && currentTime <= c.end)
      : undefined;

  return (
    <div
      data-file-drop-target
      onDragOver={(e) => {
        e.preventDefault();
        if (!isDraggingFile) setIsDraggingFile(true);
      }}
      onDragLeave={(e) => {
        if (e.currentTarget === e.target) setIsDraggingFile(false);
      }}
      onDrop={() => setIsDraggingFile(false)}
      className={`relative flex h-full w-full flex-col bg-[#0B0D12] text-zinc-100 ${
        isDraggingFile ? "ring-2 ring-inset ring-indigo-400" : ""
      }`}
    >
      {/* Top Studio Header Bar */}
      <header
        className={`drag-region flex h-13 shrink-0 items-center gap-3 border-b border-white/8 bg-[#0E111A] pr-4 ${
          bootstrap.os === "darwin" ? "pl-20" : "pl-4"
        }`}
      >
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
          {updateInfo?.available && (updateInfo.downloadUrl || updateInfo.releaseUrl) && (
            <button
              type="button"
              onClick={() => CutClip.OpenUpdateURL(updateInfo.downloadUrl || updateInfo.releaseUrl || "")}
              title={`Download CutClip v${updateInfo.latestVersion}`}
              className="inline-flex items-center gap-1 rounded-full border border-emerald-400/40 bg-emerald-500/15 px-2.5 py-1 text-[11px] font-semibold text-emerald-300 hover:bg-emerald-500/25"
            >
              Update v{updateInfo.latestVersion}
            </button>
          )}
          <button
            type="button"
            onClick={() => setShowMCP(true)}
            title="Connect Claude Code, Codex, Cursor or Antigravity via MCP"
            className="inline-flex items-center gap-1.5 rounded-lg border border-white/10 bg-white/5 px-2.5 py-1 text-xs font-medium text-zinc-200 hover:bg-white/10"
          >
            <Bot className="h-3.5 w-3.5 text-indigo-400" />
            MCP
          </button>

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
            {effectiveLicense.isPro ? (effectiveLicense.plan === "team" ? "Team" : "Pro") : "Upgrade"}
          </button>

          <button
            type="button"
            onClick={() => setShowNetwork(true)}
            title={
              proxyConfig.enabled || proxyConfig.cookiesBrowser
                ? `Network Shield active (${[
                    proxyConfig.enabled ? `Proxy ${proxyConfig.displayUrl || "on"}` : "",
                    proxyConfig.cookiesBrowser ? `Cookies: ${proxyConfig.cookiesBrowser}` : "",
                  ]
                    .filter(Boolean)
                    .join(" • ")})`
                : "Network Shield (App-Scoped Proxy, Browser Cookies & Batch Pacing)"
            }
            className={`relative rounded-lg border p-1.5 transition ${
              proxyConfig.enabled || proxyConfig.cookiesBrowser
                ? "border-emerald-400/40 bg-emerald-500/15 text-emerald-300 hover:bg-emerald-500/25"
                : "border-white/10 bg-white/5 text-zinc-400 hover:bg-white/10 hover:text-white"
            }`}
          >
            <Shield className="h-4 w-4" />
            {(proxyConfig.enabled || proxyConfig.cookiesBrowser) && (
              <span className="absolute -top-0.5 -right-0.5 h-2 w-2 rounded-full bg-emerald-400 ring-2 ring-[#0E111A]" />
            )}
          </button>

          <button
            type="button"
            onClick={() => setFeedbackModal({ open: true, category: "bug", context: "TopBar", prefill: "" })}
            title="Send Feedback / Report Issue"
            className="rounded-lg border border-white/10 bg-white/5 p-1.5 text-zinc-400 hover:bg-white/10 hover:text-white"
          >
            <MessageSquareWarning className="h-4 w-4" />
          </button>
        </div>
      </header>

      {/* Remote Cooldown / Recovery Banner */}
      {cooldown?.active && (
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-amber-500/30 bg-amber-500/10 px-4 py-2 text-xs text-amber-200">
          <div className="flex items-center gap-2">
            <Clock className="h-4 w-4 shrink-0 text-amber-400" />
            <span>
              <strong>Remote cooldown active ({cooldown.remainingSeconds}s remaining):</strong> {cooldown.reason}
            </span>
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setShowNetwork(true)}
              className="inline-flex items-center gap-1 rounded-md border border-emerald-400/40 bg-emerald-500/15 px-2.5 py-1 text-[11px] font-medium text-emerald-200 hover:bg-emerald-500/25"
            >
              <Shield className="h-3 w-3" />
              Network Shield
            </button>
            <button
              type="button"
              onClick={async () => setCooldown(await CutClip.ResetCooldown())}
              className="inline-flex items-center gap-1 rounded-md border border-amber-400/40 bg-amber-500/20 px-2.5 py-1 text-[11px] font-medium text-amber-100 hover:bg-amber-500/30"
            >
              <RefreshCw className="h-3 w-3" />
              Resume Now
            </button>
          </div>
        </div>
      )}

      {/* Main Studio Body */}
      <div className="flex min-h-0 flex-1 overflow-hidden">
        {/* Left/Center Preview + Timeline Workspace */}
        <main className="flex min-w-0 flex-1 flex-col gap-3 p-4">
          {sourceError && (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-red-500/30 bg-red-500/10 px-3.5 py-2.5 text-xs text-red-200">
              <span className="flex items-center gap-2">
                <AlertCircle className="h-4 w-4 shrink-0 text-red-400" />
                {sourceError}
              </span>
              <div className="flex items-center gap-2">
                {/429|rate.?limit|bot|cookie|sign.?in|network shield|403/i.test(sourceError) && (
                  <button
                    type="button"
                    onClick={() => setShowNetwork(true)}
                    className="inline-flex items-center gap-1 rounded-md border border-emerald-400/40 bg-emerald-500/15 px-2.5 py-1 text-[11px] font-semibold text-emerald-200 hover:bg-emerald-500/25"
                  >
                    <Shield className="h-3 w-3" />
                    Open Network Shield
                  </button>
                )}
                <button type="button" onClick={() => setSourceError(null)} className="text-red-300 hover:text-white">
                  Dismiss
                </button>
              </div>
            </div>
          )}

          {!source ? (
            <div className="flex flex-1 flex-col items-center justify-center rounded-2xl border border-dashed border-white/15 bg-[#0F131D]/70 p-8 text-center transition hover:border-indigo-400/40">
              {loadingSource ? (
                <div className="flex flex-col items-center gap-3">
                  <div className="flex h-14 w-14 items-center justify-center rounded-2xl bg-indigo-500/15 text-indigo-400">
                    <Loader2 className="h-7 w-7 animate-spin" />
                  </div>
                  <h2 className="text-base font-semibold text-white">Loading video &amp; preview stream...</h2>
                  <p className="max-w-md text-xs text-zinc-400">
                    Fetching title, chapters, Most Replayed heatmap, and an instant playable preview.
                  </p>
                </div>
              ) : (
                <>
                  <div className="flex h-14 w-14 items-center justify-center rounded-2xl bg-indigo-500/15 text-indigo-400 shadow-inner">
                    <Scissors className="h-7 w-7" />
                  </div>
                  <h2 className="mt-4 text-lg font-semibold text-white">Drop a video or paste a link to start clipping</h2>
                  <p className="mt-1 max-w-lg text-xs text-zinc-400">
                    Drag any MP4, MOV, MKV, or WebM straight into this window, or paste a YouTube / web URL below.
                  </p>

                  {/* Center Hero URL Input */}
                  <div className="mt-5 flex w-full max-w-lg items-center gap-2">
                    <div className="relative flex-1">
                      <Link2 className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-zinc-500" />
                      <input
                        type="url"
                        value={urlInput}
                        onChange={(e) => setUrlInput(e.target.value)}
                        onKeyDown={(e) => e.key === "Enter" && handleLoadURL()}
                        placeholder="https://youtube.com/watch?v=..."
                        className="w-full rounded-xl border border-white/12 bg-[#090B10] py-2.5 pr-24 pl-9 text-xs text-white placeholder-zinc-500 focus:border-indigo-400 focus:outline-none"
                      />
                      <button
                        type="button"
                        onClick={handleLoadURL}
                        disabled={loadingSource || !urlInput.trim()}
                        className="absolute top-1/2 right-1.5 -translate-y-1/2 rounded-lg bg-indigo-500 px-3 py-1.5 text-xs font-semibold text-white hover:bg-indigo-400 disabled:opacity-40"
                      >
                        Load URL
                      </button>
                    </div>
                  </div>

                  <div className="mt-4 flex flex-wrap items-center justify-center gap-2.5">
                    <button
                      type="button"
                      onClick={handleOpenLocalFile}
                      disabled={loadingSource}
                      className="inline-flex items-center gap-2 rounded-lg border border-white/12 bg-white/8 px-4 py-2 text-xs font-semibold text-white hover:bg-white/12 disabled:opacity-50"
                    >
                      <FolderOpen className="h-4 w-4 text-indigo-400" />
                      Browse Local Video
                    </button>
                    <button
                      type="button"
                      onClick={() => setShowMCP(true)}
                      className="inline-flex items-center gap-2 rounded-lg border border-white/10 bg-white/5 px-4 py-2 text-xs font-medium text-zinc-300 hover:bg-white/10 hover:text-white"
                    >
                      <Bot className="h-4 w-4 text-indigo-400" />
                      Connect AI Agent (MCP)
                    </button>
                  </div>

                  <div className="mt-7 flex flex-wrap items-center justify-center gap-4 text-[11px] text-zinc-500">
                    <span>1. Drop video or paste URL</span>
                    <span className="text-zinc-700">•</span>
                    <span>2. Drag timeline or press I / O</span>
                    <span className="text-zinc-700">•</span>
                    <span>3. Reels 9:16, Podcast Split &amp; Captions</span>
                  </div>
                </>
              )}
            </div>
          ) : (
            <>
              {/* Source Title & Action Strip */}
              <div className="flex items-center justify-between gap-3">
                <div className="min-w-0">
                  <h2 className="truncate text-sm font-semibold text-white">{source.title}</h2>
                  <p className="text-[11px] text-zinc-400">
                    {source.sourceType === "local"
                      ? `${source.width}×${source.height} • ${source.videoCodec?.toUpperCase() || "VIDEO"} • ${formatDurationCompact(source.duration)}`
                      : `${source.uploader || "Remote Video"} • ${formatDurationCompact(source.duration)}${
                          source.heatmap?.length ? " • Most Replayed Loaded" : ""
                        }`}
                  </p>
                </div>

                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={handleDetectHighlights}
                    disabled={detectingHighlights}
                    className="inline-flex items-center gap-1.5 rounded-lg border border-amber-400/30 bg-amber-500/10 px-2.5 py-1 text-xs font-medium text-amber-200 hover:bg-amber-500/20 disabled:opacity-50"
                  >
                    {detectingHighlights ? (
                      <Loader2 className="h-3.5 w-3.5 animate-spin" />
                    ) : (
                      <Wand2 className="h-3.5 w-3.5 text-amber-400" />
                    )}
                    Auto-Highlights
                  </button>

                  <div className="tabular-time rounded-lg border border-white/10 bg-[#121621] px-2.5 py-1 text-xs text-amber-300">
                    {formatTimecode(currentTime)} / {formatTimecode(source.duration)}
                  </div>
                </div>
              </div>

              {/* Video Preview Stage */}
              <div className="relative flex min-h-0 flex-1 items-center justify-center overflow-hidden rounded-xl border border-white/10 bg-black">
                {source.streamUrl && !videoError ? (
                  <div
                    ref={videoFrameRef}
                    className="relative inline-flex max-h-full max-w-full items-center justify-center overflow-hidden"
                  >
                    <video
                      ref={videoRef}
                      playsInline
                      preload="auto"
                      poster={source.thumbnail || undefined}
                      onLoadedMetadata={(e) => {
                        const vw = e.currentTarget.videoWidth;
                        const vh = e.currentTarget.videoHeight;
                        if (vw > 0 && vh > 0) setVideoDims({ w: vw, h: vh });
                      }}
                      onTimeUpdate={(e) => {
                        const t = e.currentTarget.currentTime;
                        setCurrentTime(t);
                        if (previewingSelectionRef.current && t >= outPoint) {
                          e.currentTarget.pause();
                          e.currentTarget.currentTime = outPoint;
                          previewingSelectionRef.current = false;
                        }
                      }}
                      onPlaying={() => setIsPlaying(true)}
                      onPause={() => setIsPlaying(false)}
                      onEnded={() => {
                        setIsPlaying(false);
                        previewingSelectionRef.current = false;
                      }}
                      onError={() => {
                        setIsPlaying(false);
                        setVideoError("Preview stream unavailable — you can still mark clips & export in full quality.");
                      }}
                      onClick={togglePlay}
                      className="max-h-full max-w-full cursor-pointer object-contain"
                    />

                    {/* Interactive Framing Overlays aligned directly to the video frame */}
                    {aspectRatio !== "original" && reframeStyle === "crop" && (() => {
                      const natAspect = videoDims.w > 0 && videoDims.h > 0 ? videoDims.w / videoDims.h : 16 / 9;
                      const targetAspect = aspectRatio === "9:16" ? 9 / 16 : 1;
                      const widthPct = clamp((targetAspect / natAspect) * 100, 12, 100);
                      const maxLeftPct = Math.max(0, 100 - widthPct);
                      const leftPct = ((cropOffset + 1) / 2) * maxLeftPct;

                      const startCropDrag = (e: React.PointerEvent) => {
                        e.stopPropagation();
                        e.preventDefault();
                        const frameEl = videoFrameRef.current;
                        if (!frameEl || maxLeftPct <= 0.1) return;
                        const frameRect = frameEl.getBoundingClientRect();
                        const startX = e.clientX;
                        const startOffset = cropOffset;
                        const usablePx = (frameRect.width * maxLeftPct) / 100;
                        if (usablePx <= 1) return;

                        const onMove = (ev: PointerEvent) => {
                          const deltaNorm = ((ev.clientX - startX) / usablePx) * 2;
                          setCropOffset(Number(clamp(startOffset + deltaNorm, -1, 1).toFixed(2)));
                        };
                        const onUp = () => {
                          window.removeEventListener("pointermove", onMove);
                          window.removeEventListener("pointerup", onUp);
                        };
                        window.addEventListener("pointermove", onMove);
                        window.addEventListener("pointerup", onUp);
                      };

                      return (
                        <div
                          onPointerDown={startCropDrag}
                          title="Drag horizontally to choose which part of the video stays in frame"
                          style={{ left: `${leftPct}%`, width: `${widthPct}%` }}
                          className="absolute inset-y-0 cursor-ew-resize border-2 border-indigo-400 bg-indigo-500/5 shadow-[0_0_0_9999px_rgba(0,0,0,0.58)]"
                        >
                          <div className="pointer-events-none absolute top-2 left-1/2 -translate-x-1/2 whitespace-nowrap rounded-full bg-indigo-500/90 px-2 py-0.5 text-[10px] font-semibold text-white shadow">
                            ↔ Drag {aspectRatio} Focus
                          </div>
                        </div>
                      );
                    })()}

                    {aspectRatio !== "original" && reframeStyle === "split_lr" && (
                      <div className="pointer-events-none absolute inset-0 flex">
                        <div className="flex flex-1 items-start justify-center border-r-2 border-dashed border-amber-400/90 bg-amber-500/5 pt-2">
                          <span className="rounded-full bg-black/75 px-2.5 py-0.5 text-[10px] font-semibold text-amber-300 ring-1 ring-amber-400/40">
                            LEFT → TOP HALF
                          </span>
                        </div>
                        <div className="flex flex-1 items-start justify-center bg-indigo-500/5 pt-2">
                          <span className="rounded-full bg-black/75 px-2.5 py-0.5 text-[10px] font-semibold text-indigo-300 ring-1 ring-indigo-400/40">
                            RIGHT → BOTTOM HALF
                          </span>
                        </div>
                      </div>
                    )}

                    {aspectRatio !== "original" && reframeStyle === "blur_bg" && (
                      <div className="pointer-events-none absolute inset-0 border-2 border-dashed border-indigo-400/70">
                        <span className="absolute top-2 left-1/2 -translate-x-1/2 whitespace-nowrap rounded-full bg-black/75 px-2.5 py-0.5 text-[10px] font-semibold text-indigo-200 ring-1 ring-indigo-400/40">
                          {aspectRatio} Full Width + Blurred Background
                        </span>
                      </div>
                    )}
                  </div>
                ) : (
                  <div className="flex flex-col items-center gap-2 p-6 text-center">
                    {source.thumbnail && (
                      <img src={source.thumbnail} alt="" className="max-h-48 rounded-lg opacity-80" />
                    )}
                    <p className="max-w-md text-xs text-zinc-400">
                      {videoError ||
                        "Remote preview stream unavailable — use timeline, chapters & Auto-Highlights below to mark clips."}
                    </p>
                  </div>
                )}

                {loadingSource && (
                  <div className="absolute inset-0 flex items-center justify-center bg-black/70 backdrop-blur-xs">
                    <div className="flex items-center gap-2 rounded-xl border border-white/10 bg-[#121621] px-4 py-2.5 text-xs font-medium text-white shadow-xl">
                      <Loader2 className="h-4 w-4 animate-spin text-indigo-400" />
                      Loading new video...
                    </div>
                  </div>
                )}

                {/* Live Burn-in Caption Preview */}
                {activeCaption && (
                  <div className="pointer-events-none absolute right-6 bottom-5 left-6 flex justify-center">
                    <span className="max-w-md rounded-lg bg-black/75 px-3.5 py-1.5 text-center text-sm font-bold text-white shadow-lg ring-1 ring-white/10">
                      {activeCaption.text}
                    </span>
                  </div>
                )}
              </div>

              {/* Transport & Mark Controls */}
              <div className="flex flex-wrap items-center justify-between gap-2">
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
                  <button
                    type="button"
                    onClick={handlePlaySelection}
                    disabled={selectionDuration <= 0}
                    title="Preview just the selected In → Out clip"
                    className="ml-1 inline-flex items-center gap-1 rounded-lg border border-indigo-400/30 bg-indigo-500/10 px-2.5 py-1.5 text-xs font-medium text-indigo-200 hover:bg-indigo-500/20 disabled:opacity-40"
                  >
                    <Play className="h-3 w-3" />
                    Preview Clip ({formatDurationCompact(selectionDuration)})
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
                    className="inline-flex items-center gap-1.5 rounded-lg border border-emerald-400/40 bg-emerald-500/20 px-3 py-1.5 text-xs font-semibold text-emerald-200 hover:bg-emerald-500/30"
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

        {/* Right Panel: Clips / Highlights / Queue */}
        <aside className="flex w-88 shrink-0 flex-col border-l border-white/8 bg-[#0E111A]">
          <div className="grid grid-cols-3 border-b border-white/8 p-1.5 text-xs">
            <button
              type="button"
              onClick={() => setRightTab("clips")}
              className={`rounded-lg py-1.5 font-semibold transition ${
                rightTab === "clips" ? "bg-white/10 text-white" : "text-zinc-400 hover:text-zinc-200"
              }`}
            >
              Clips ({clips.length})
            </button>
            <button
              type="button"
              onClick={() => setRightTab("highlights")}
              className={`rounded-lg py-1.5 font-semibold transition ${
                rightTab === "highlights" ? "bg-white/10 text-amber-300" : "text-zinc-400 hover:text-zinc-200"
              }`}
            >
              Peaks ({highlights.length})
            </button>
            <button
              type="button"
              onClick={() => setRightTab("queue")}
              className={`rounded-lg py-1.5 font-semibold transition ${
                rightTab === "queue" ? "bg-white/10 text-white" : "text-zinc-400 hover:text-zinc-200"
              }`}
            >
              Queue {activeJobsCount > 0 ? `(${activeJobsCount})` : `(${jobs.length})`}
            </button>
          </div>

          {rightTab === "clips" ? (
            <div className="flex min-h-0 flex-1 flex-col">
              {/* Export Settings — 1-click Clipper Workflows + Collapsible Advanced */}
              <div className="space-y-3 border-b border-white/8 p-3.5 text-xs">
                {/* 1-Click Clipper Workflow Presets */}
                <div className="grid grid-cols-2 gap-1.5">
                  <button
                    type="button"
                    onClick={() => {
                      setPreset("mp4");
                      setAspectRatio("original");
                      setExportMode("fast_cut");
                    }}
                    className={`flex flex-col items-start rounded-xl border px-2.5 py-2 text-left transition ${
                      preset === "mp4" && aspectRatio === "original"
                        ? "border-indigo-400/70 bg-indigo-500/20 text-white"
                        : "border-white/10 bg-white/[0.03] text-zinc-300 hover:bg-white/8"
                    }`}
                  >
                    <span className="text-[11px] font-semibold">Quick Clip</span>
                    <span className="text-[10px] text-zinc-400">Original MP4 • Free</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setPreset("mp4");
                      setAspectRatio("9:16");
                      if (reframeStyle === "split_lr") setReframeStyle("crop");
                      setExportMode("precise_cut");
                    }}
                    className={`flex flex-col items-start rounded-xl border px-2.5 py-2 text-left transition ${
                      preset === "mp4" && aspectRatio === "9:16" && reframeStyle !== "split_lr"
                        ? "border-indigo-400/70 bg-indigo-500/20 text-white"
                        : "border-white/10 bg-white/[0.03] text-zinc-300 hover:bg-white/8"
                    }`}
                  >
                    <span className="text-[11px] font-semibold">Reels / TikTok</span>
                    <span className="text-[10px] text-indigo-300/80">9:16 Vertical • Pro</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setPreset("mp4");
                      setAspectRatio("9:16");
                      setReframeStyle("split_lr");
                      setExportMode("precise_cut");
                    }}
                    className={`flex flex-col items-start rounded-xl border px-2.5 py-2 text-left transition ${
                      preset === "mp4" && aspectRatio === "9:16" && reframeStyle === "split_lr"
                        ? "border-amber-400/70 bg-amber-500/15 text-white"
                        : "border-white/10 bg-white/[0.03] text-zinc-300 hover:bg-white/8"
                    }`}
                  >
                    <span className="text-[11px] font-semibold">Podcast Split</span>
                    <span className="text-[10px] text-amber-300/80">L/R → Top/Bot • Pro</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setPreset("discord_10mb");
                      setAspectRatio("original");
                      setExportMode("precise_cut");
                    }}
                    className={`flex flex-col items-start rounded-xl border px-2.5 py-2 text-left transition ${
                      preset === "discord_10mb"
                        ? "border-indigo-400/70 bg-indigo-500/20 text-white"
                        : "border-white/10 bg-white/[0.03] text-zinc-300 hover:bg-white/8"
                    }`}
                  >
                    <span className="text-[11px] font-semibold">Discord &lt;10MB</span>
                    <span className="text-[10px] text-zinc-400">Auto-Fit MP4 • Pro</span>
                  </button>
                </div>

                {/* Contextual Vertical Framing Controls (only when 9:16 / 1:1 active) */}
                {preset !== "audio_mp3" && aspectRatio !== "original" && (
                  <div className="space-y-1.5 rounded-xl border border-white/8 bg-[#0A0C12] p-2">
                    <div className="grid grid-cols-3 gap-1">
                      <button
                        type="button"
                        onClick={() => setReframeStyle("crop")}
                        className={`rounded-lg py-1 text-[11px] font-medium transition ${
                          reframeStyle === "crop"
                            ? "bg-indigo-500/25 text-indigo-200 ring-1 ring-indigo-400/50"
                            : "text-zinc-400 hover:bg-white/5 hover:text-zinc-200"
                        }`}
                      >
                        Crop Focus
                      </button>
                      <button
                        type="button"
                        onClick={() => setReframeStyle("blur_bg")}
                        className={`rounded-lg py-1 text-[11px] font-medium transition ${
                          reframeStyle === "blur_bg"
                            ? "bg-indigo-500/25 text-indigo-200 ring-1 ring-indigo-400/50"
                            : "text-zinc-400 hover:bg-white/5 hover:text-zinc-200"
                        }`}
                      >
                        Blur BG
                      </button>
                      <button
                        type="button"
                        onClick={() => setReframeStyle("split_lr")}
                        title="Stack left half on top and right half on bottom"
                        className={`rounded-lg py-1 text-[11px] font-medium transition ${
                          reframeStyle === "split_lr"
                            ? "bg-amber-500/20 text-amber-200 ring-1 ring-amber-400/50"
                            : "text-zinc-400 hover:bg-white/5 hover:text-zinc-200"
                        }`}
                      >
                        Split L/R
                      </button>
                    </div>

                    {reframeStyle === "crop" && (
                      <div className="flex items-center justify-between gap-1.5 px-1 pt-0.5">
                        <span className="text-[10px] text-zinc-400">Drag video or snap:</span>
                        <div className="flex items-center gap-1">
                          {[
                            { label: "Left", val: -1 },
                            { label: "Center", val: 0 },
                            { label: "Right", val: 1 },
                          ].map((pos) => (
                            <button
                              key={pos.label}
                              type="button"
                              onClick={() => setCropOffset(pos.val)}
                              className={`rounded px-2 py-0.5 text-[10px] font-medium ${
                                Math.abs(cropOffset - pos.val) < 0.15
                                  ? "bg-indigo-500/30 text-indigo-200"
                                  : "text-zinc-400 hover:bg-white/8 hover:text-white"
                              }`}
                            >
                              {pos.label}
                            </button>
                          ))}
                        </div>
                      </div>
                    )}
                  </div>
                )}

                {/* 1-Click Auto-Captions Toggle */}
                {source && preset !== "audio_mp3" && (
                  <div className="flex items-center gap-1.5">
                    <button
                      type="button"
                      disabled={loadingCaptions}
                      onClick={() => {
                        if (captionCues.length === 0) {
                          handleLoadCaptions();
                        } else {
                          setBurnCaptions((prev) => !prev);
                        }
                      }}
                      className={`flex flex-1 items-center justify-between rounded-xl border px-3 py-2 text-[11px] font-medium transition ${
                        burnCaptions && captionCues.length > 0
                          ? "border-emerald-400/50 bg-emerald-500/15 text-emerald-200"
                          : "border-white/10 bg-[#0A0C12] text-zinc-300 hover:bg-white/8"
                      }`}
                    >
                      <span className="inline-flex items-center gap-1.5">
                        {loadingCaptions ? (
                          <Loader2 className="h-3.5 w-3.5 animate-spin text-indigo-400" />
                        ) : (
                          <Subtitles className="h-3.5 w-3.5 text-indigo-400" />
                        )}
                        {loadingCaptions
                          ? "Fetching Captions..."
                          : captionCues.length > 0
                            ? burnCaptions
                              ? `Captions ON (${captionCues.length})`
                              : `Captions OFF (${captionCues.length})`
                            : source.sourceType === "remote"
                              ? "Auto-Captions (1-Click)"
                              : "Import .SRT Captions"}
                      </span>
                      <span className="text-[10px] opacity-75">
                        {captionCues.length > 0 ? (burnCaptions ? "Burn-in" : "Paused") : "Pro"}
                      </span>
                    </button>

                    {captionCues.length > 0 && (
                      <button
                        type="button"
                        onClick={() => setExportSrt((prev) => !prev)}
                        title="Also save an .SRT subtitle file alongside the exported clip"
                        className={`shrink-0 rounded-xl border px-2.5 py-2 text-[10px] font-semibold transition ${
                          exportSrt
                            ? "border-indigo-400/60 bg-indigo-500/20 text-indigo-200"
                            : "border-white/10 bg-[#0A0C12] text-zinc-400 hover:text-zinc-200"
                        }`}
                      >
                        +.SRT
                      </button>
                    )}
                  </div>
                )}

                {/* Collapsible Advanced Settings (keeps sidebar clean by default) */}
                <div className="pt-0.5">
                  <button
                    type="button"
                    onClick={() => setShowAdvancedExport((v) => !v)}
                    className="flex w-full items-center justify-between text-[11px] text-zinc-400 hover:text-zinc-200"
                  >
                    <span>
                      {showAdvancedExport ? "▾ Hide" : "▸ More options"} ({preset.toUpperCase()} • {quality}p •{" "}
                      {outputDir.split(/[\\/]/).slice(-1)[0] || "CutClip"})
                    </span>
                  </button>

                  {showAdvancedExport && (
                    <div className="mt-2.5 space-y-2.5 rounded-xl border border-white/8 bg-[#0A0C12] p-2.5">
                      <div className="flex items-center justify-between gap-2">
                        <span className="text-[11px] text-zinc-400">Format</span>
                        <select
                          value={preset}
                          onChange={(e) => setPreset(e.target.value as any)}
                          className="rounded-md border border-white/10 bg-[#121621] px-2 py-1 text-[11px] text-white"
                        >
                          <option value="mp4">MP4 Video (H.264)</option>
                          <option value="audio_mp3">Audio Only (320k MP3)</option>
                          <option value="discord_10mb">Discord Auto-Fit (&lt;10MB) ★</option>
                          <option value="gif">Animated GIF (15fps) ★</option>
                          <option value="editing_prores">ProRes 422 LT (.mov) ★</option>
                        </select>
                      </div>

                      {preset !== "audio_mp3" && (
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-[11px] text-zinc-400">Aspect</span>
                          <div className="flex items-center gap-1">
                            {(["original", "9:16", "1:1"] as const).map((ar) => (
                              <button
                                key={ar}
                                type="button"
                                onClick={() => {
                                  setAspectRatio(ar);
                                  if (ar !== "original") setExportMode("precise_cut");
                                }}
                                className={`rounded px-2 py-0.5 text-[10px] font-medium capitalize ${
                                  aspectRatio === ar
                                    ? "bg-indigo-500/30 text-indigo-200"
                                    : "bg-white/5 text-zinc-400 hover:text-white"
                                }`}
                              >
                                {ar}
                              </button>
                            ))}
                          </div>
                        </div>
                      )}

                      {preset === "mp4" && aspectRatio === "original" && (
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-[11px] text-zinc-400">Engine</span>
                          <div className="flex items-center gap-1">
                            <button
                              type="button"
                              onClick={() => setExportMode("fast_cut")}
                              className={`inline-flex items-center gap-1 rounded px-2 py-0.5 text-[10px] font-medium ${
                                exportMode === "fast_cut"
                                  ? "bg-indigo-500/30 text-indigo-200"
                                  : "bg-white/5 text-zinc-400"
                              }`}
                            >
                              <Zap className="h-2.5 w-2.5" /> Fast
                            </button>
                            <button
                              type="button"
                              onClick={() => setExportMode("precise_cut")}
                              className={`inline-flex items-center gap-1 rounded px-2 py-0.5 text-[10px] font-medium ${
                                exportMode === "precise_cut"
                                  ? "bg-indigo-500/30 text-indigo-200"
                                  : "bg-white/5 text-zinc-400"
                              }`}
                            >
                              <Film className="h-2.5 w-2.5" /> Precise
                            </button>
                          </div>
                        </div>
                      )}

                      {source?.sourceType === "remote" && (
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-[11px] text-zinc-400">Quality</span>
                          <select
                            value={quality}
                            onChange={(e) => setQuality(e.target.value)}
                            className="rounded-md border border-white/10 bg-[#121621] px-2 py-1 text-[11px] text-white"
                          >
                            <option value="2160">4K (2160p)</option>
                            <option value="1080">1080p HD</option>
                            <option value="720">720p</option>
                          </select>
                        </div>
                      )}

                      <div className="flex items-center justify-between gap-2 pt-0.5">
                        <span className="truncate text-[10px] text-zinc-500" title={outputDir}>
                          Folder: {outputDir.split(/[\\/]/).slice(-2).join("/")}
                        </span>
                        <button
                          type="button"
                          onClick={async () => {
                            const picked = await CutClip.PickOutputDir();
                            if (picked) setOutputDir(picked);
                          }}
                          className="shrink-0 text-[10px] font-medium text-indigo-400 hover:text-indigo-300"
                        >
                          Change
                        </button>
                      </div>
                    </div>
                  )}
                </div>
              </div>

              {/* Staged Clips List */}
              <div className="min-h-0 flex-1 space-y-2 overflow-y-auto p-3">
                {clips.length === 0 ? (
                  <div className="rounded-xl border border-dashed border-white/10 p-4 text-center text-xs text-zinc-500">
                    Use <strong className="text-zinc-300">I / O</strong> +{" "}
                    <strong className="text-zinc-300">Add Clip Range</strong>, click{" "}
                    <strong className="text-amber-300">Auto-Highlights</strong>, or hit Export below directly.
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
                          {c.preset !== "mp4"
                            ? c.preset.toUpperCase()
                            : c.aspectRatio === "original"
                              ? c.mode === "fast_cut"
                                ? "Fast"
                                : "Precise"
                              : `${c.aspectRatio} ${
                                  c.reframeStyle === "blur_bg"
                                    ? "Blur"
                                    : c.reframeStyle === "split_lr"
                                      ? "Split L/R"
                                      : c.cropOffset < -0.25
                                        ? "Left"
                                        : c.cropOffset > 0.25
                                          ? "Right"
                                          : "Crop"
                                }`}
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
                  {clips.length > 0
                    ? `Export ${clips.length} Clip${clips.length > 1 ? "s" : ""}`
                    : `Export Selection (${formatDurationCompact(selectionDuration)})`}
                </button>
              </div>
            </div>
          ) : rightTab === "highlights" ? (
            /* Auto-Highlights Tab */
            <div className="flex min-h-0 flex-1 flex-col">
              <div className="flex items-center justify-between border-b border-white/8 px-3.5 py-2 text-[11px] text-zinc-400">
                <span>Detected Highlight Peaks</span>
                {highlights.length > 0 && (
                  <button
                    type="button"
                    onClick={() => {
                      highlights.forEach(handleAddHighlight);
                      setRightTab("clips");
                    }}
                    className="font-semibold text-amber-300 hover:text-amber-200"
                  >
                    + Add All
                  </button>
                )}
              </div>
              <div className="min-h-0 flex-1 space-y-2 overflow-y-auto p-3">
                {highlights.length === 0 ? (
                  <div className="space-y-3 py-8 text-center text-xs text-zinc-500">
                    <p>Scan YouTube Most Replayed heatmaps, chapters, and audio hype spikes automatically.</p>
                    <button
                      type="button"
                      onClick={handleDetectHighlights}
                      disabled={!source || detectingHighlights}
                      className="inline-flex items-center gap-1.5 rounded-lg bg-amber-500/20 border border-amber-400/40 px-3.5 py-2 text-xs font-semibold text-amber-200 hover:bg-amber-500/30 disabled:opacity-40"
                    >
                      <Wand2 className="h-3.5 w-3.5" />
                      Scan for Highlights
                    </button>
                  </div>
                ) : (
                  highlights.map((h) => (
                    <div
                      key={h.id}
                      onClick={() => {
                        setInPoint(h.startTime);
                        setOutPoint(h.endTime);
                        seekTo(h.startTime);
                      }}
                      className="cursor-pointer rounded-xl border border-white/8 bg-[#131722] p-3 text-xs transition hover:border-amber-400/40"
                    >
                      <div className="flex items-start justify-between gap-2">
                        <p className="font-semibold text-white">{h.suggestedTitle}</p>
                        <span className="inline-flex shrink-0 items-center gap-0.5 rounded-full bg-amber-500/20 px-2 py-0.5 text-[10px] font-bold text-amber-300">
                          <Flame className="h-3 w-3" /> {Math.round(h.score)}
                        </span>
                      </div>
                      <p className="mt-0.5 text-[11px] text-zinc-400">{h.reason}</p>
                      <div className="mt-2 flex items-center justify-between">
                        <span className="tabular-time text-[11px] text-zinc-300">
                          {formatTimecode(h.startTime)} → {formatTimecode(h.endTime)}
                        </span>
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            handleAddHighlight(h);
                          }}
                          className="rounded-md bg-emerald-500/20 px-2 py-0.5 text-[11px] font-semibold text-emerald-300 hover:bg-emerald-500/30"
                        >
                          + Add
                        </button>
                      </div>
                    </div>
                  ))
                )}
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
                          <p className="truncate font-semibold text-white">{job.clip.name || job.title}</p>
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
                            {job.srtPath ? " + .SRT" : ""}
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
                        <div className="mt-2 space-y-1.5">
                          <p className="text-[11px] text-red-400">{job.error || "Export failed"}</p>
                          <div className="flex items-center gap-2">
                            <button
                              type="button"
                              onClick={async () => {
                                try {
                                  await CutClip.RetryJob(job.id);
                                  showToast(`Retrying ${job.clip.name || job.title}...`);
                                } catch (err) {
                                  handleProGateError(err);
                                }
                              }}
                              className="inline-flex items-center gap-1 rounded-md bg-white/8 px-2 py-0.5 text-[11px] font-medium text-zinc-200 hover:bg-white/15"
                            >
                              <RefreshCw className="h-3 w-3" />
                              Retry
                            </button>
                            <button
                              type="button"
                              onClick={() =>
                                setFeedbackModal({
                                  open: true,
                                  category: "bug",
                                  context: "ExportQueue",
                                  prefill: `Export failed for "${job.clip.name || job.title}" (${job.sourceType}, preset=${job.clip.preset || "mp4"}):\n${job.error || "Unknown error"}\n\n`,
                                })
                              }
                              className="inline-flex items-center gap-1 rounded-md border border-red-400/25 bg-red-500/10 px-2 py-0.5 text-[11px] font-medium text-red-200 hover:bg-red-500/20"
                            >
                              <MessageSquareWarning className="h-3 w-3" />
                              Report
                            </button>
                          </div>
                        </div>
                      )}

                      {job.status === "canceled" && (
                        <div className="mt-1.5 flex items-center justify-between">
                          <p className="text-[11px] text-zinc-500">Canceled</p>
                          <button
                            type="button"
                            onClick={async () => {
                              try {
                                await CutClip.RetryJob(job.id);
                                showToast(`Re-queued ${job.clip.name || job.title}`);
                              } catch (err) {
                                handleProGateError(err);
                              }
                            }}
                            className="inline-flex items-center gap-1 rounded-md bg-white/8 px-2 py-0.5 text-[11px] font-medium text-zinc-300 hover:bg-white/15"
                          >
                            <RefreshCw className="h-3 w-3" />
                            Retry
                          </button>
                        </div>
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

      {showMCP && (
        <MCPModal
          isPro={effectiveLicense.isPro}
          onClose={() => setShowMCP(false)}
          onOpenLicense={() => setShowLicense(true)}
        />
      )}

      {showNetwork && (
        <NetworkModal
          os={bootstrap.os}
          config={proxyConfig}
          onClose={() => setShowNetwork(false)}
          onSaved={(saved) => {
            setProxyConfig(saved);
            const parts = [
              saved.enabled ? "Proxy Shield" : "",
              saved.cookiesBrowser ? `${saved.cookiesBrowser} cookies` : "",
            ].filter(Boolean);
            showToast(
              parts.length > 0
                ? `Network Shield saved (${parts.join(" + ")})`
                : "Network Shield updated (direct connection)"
            );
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

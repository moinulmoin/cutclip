import React, { useEffect, useRef, useState } from "react";
import { clamp, formatTimecode } from "../lib/time";
import type { Chapter, HeatmapPoint } from "../../bindings/github.com/moinulmoin/cutclip/internal/core/ytdlp/models.js";

export interface StagedClipRange {
  id: string;
  name: string;
  startTime: number;
  endTime: number;
  mode: "fast_cut" | "precise_cut";
  aspectRatio: "original" | "9:16" | "1:1";
  reframeStyle: "crop" | "blur_bg" | "split_lr";
  cropOffset: number;
  preset: "mp4" | "discord_10mb" | "gif" | "audio_mp3" | "editing_prores";
  quality: string;
  burnCaptions: boolean;
  exportSrt: boolean;
}

interface TimelineProps {
  duration: number;
  currentTime: number;
  inPoint: number;
  outPoint: number;
  clips: StagedClipRange[];
  peaks: number[];
  thumbnails: string[];
  chapters: Chapter[];
  heatmap: HeatmapPoint[];
  onSeek: (time: number) => void;
  onChangeIn: (time: number) => void;
  onChangeOut: (time: number) => void;
  onSelectClip: (clip: StagedClipRange) => void;
}

export function Timeline({
  duration,
  currentTime,
  inPoint,
  outPoint,
  clips,
  peaks,
  thumbnails,
  chapters,
  heatmap,
  onSeek,
  onChangeIn,
  onChangeOut,
  onSelectClip,
}: TimelineProps) {
  const trackRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const [dragging, setDragging] = useState<"playhead" | "in" | "out" | null>(null);

  const safeDur = duration > 0 ? duration : 1;
  const pct = (t: number) => `${clamp((t / safeDur) * 100, 0, 100)}%`;

  // Draw waveform peaks on canvas
  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    const width = canvas.width;
    const height = canvas.height;
    ctx.clearRect(0, 0, width, height);

    if (!peaks || peaks.length === 0) return;

    const barWidth = width / peaks.length;
    ctx.fillStyle = "rgba(129, 140, 248, 0.55)";
    for (let i = 0; i < peaks.length; i++) {
      const h = Math.max(2, peaks[i] * (height - 4));
      const x = i * barWidth;
      const y = (height - h) / 2;
      ctx.fillRect(x, y, Math.max(1, barWidth - 0.5), h);
    }
  }, [peaks]);

  const timeFromClientX = (clientX: number): number => {
    const el = trackRef.current;
    if (!el || duration <= 0) return 0;
    const rect = el.getBoundingClientRect();
    const ratio = clamp((clientX - rect.left) / rect.width, 0, 1);
    return ratio * duration;
  };

  useEffect(() => {
    if (!dragging) return;
    const onMove = (e: MouseEvent) => {
      const t = timeFromClientX(e.clientX);
      if (dragging === "playhead") {
        onSeek(t);
      } else if (dragging === "in") {
        onChangeIn(clamp(t, 0, Math.max(0, outPoint - 0.2)));
      } else if (dragging === "out") {
        onChangeOut(clamp(t, Math.min(duration, inPoint + 0.2), duration));
      }
    };
    const onUp = () => setDragging(null);
    window.addEventListener("mousemove", onMove);
    window.addEventListener("mouseup", onUp);
    return () => {
      window.removeEventListener("mousemove", onMove);
      window.removeEventListener("mouseup", onUp);
    };
  }, [dragging, duration, inPoint, outPoint, onSeek, onChangeIn, onChangeOut]);

  const heatmapPath = React.useMemo(() => {
    if (!heatmap || heatmap.length < 2 || duration <= 0) return "";
    const pts = heatmap.map((h) => {
      const x = clamp(((h.start_time + h.end_time) / 2 / duration) * 100, 0, 100);
      const y = clamp((1 - h.value) * 100, 5, 100);
      return `${x.toFixed(2)},${y.toFixed(2)}`;
    });
    return `M 0,100 L ${pts.join(" L ")} L 100,100 Z`;
  }, [heatmap, duration]);

  return (
    <div className="select-none rounded-xl border border-white/10 bg-[#10131C] p-3">
      {/* Chapter bar if available */}
      {chapters && chapters.length > 0 && (
        <div className="mb-2 flex items-center gap-1.5 overflow-x-auto pb-1">
          <span className="shrink-0 text-[10px] font-semibold uppercase tracking-wider text-zinc-500">
            Chapters
          </span>
          {chapters.slice(0, 14).map((ch, idx) => (
            <button
              key={`${ch.start_time}-${idx}`}
              type="button"
              onClick={() => {
                onSeek(ch.start_time);
                onChangeIn(ch.start_time);
                if (ch.end_time > ch.start_time) {
                  onChangeOut(Math.min(duration, ch.end_time));
                }
              }}
              className="shrink-0 rounded-md border border-white/8 bg-white/5 px-2 py-0.5 text-[11px] text-zinc-300 transition hover:border-indigo-400/40 hover:bg-indigo-500/15 hover:text-white"
              title={`Jump to ${ch.title} (${formatTimecode(ch.start_time)})`}
            >
              {ch.title}
            </button>
          ))}
        </div>
      )}

      {/* Main Scrubbing Track */}
      <div
        ref={trackRef}
        onMouseDown={(e) => {
          setDragging("playhead");
          onSeek(timeFromClientX(e.clientX));
        }}
        className="relative h-24 w-full cursor-pointer overflow-hidden rounded-lg border border-white/10 bg-[#0A0C12]"
      >
        {/* Keyframe Thumbnail Strip */}
        {thumbnails.length > 0 && (
          <div className="pointer-events-none absolute inset-0 flex opacity-45">
            {thumbnails.map((url, idx) => (
              <img
                key={idx}
                src={url}
                alt=""
                className="h-full flex-1 object-cover"
                draggable={false}
              />
            ))}
          </div>
        )}

        {/* YouTube Most Replayed Heatmap Curve */}
        {heatmapPath && (
          <svg
            viewBox="0 0 100 100"
            preserveAspectRatio="none"
            className="pointer-events-none absolute inset-0 h-full w-full"
          >
            <path d={heatmapPath} fill="rgba(245, 158, 11, 0.28)" stroke="rgba(251, 191, 36, 0.7)" strokeWidth="0.6" />
          </svg>
        )}

        {/* Audio Waveform Peaks */}
        <canvas
          ref={canvasRef}
          width={960}
          height={96}
          className="pointer-events-none absolute inset-0 h-full w-full"
        />

        {/* Staged multi-clip markers */}
        {clips.map((clip) => (
          <button
            key={clip.id}
            type="button"
            onMouseDown={(e) => {
              e.stopPropagation();
              onSelectClip(clip);
            }}
            style={{
              left: pct(clip.startTime),
              width: `max(6px, ${clamp(((clip.endTime - clip.startTime) / safeDur) * 100, 0, 100)}%)`,
            }}
            className="absolute bottom-1 h-4 rounded bg-emerald-500/35 border border-emerald-400/70 px-1 text-left text-[9px] font-medium text-emerald-100 truncate hover:bg-emerald-500/50"
            title={`${clip.name}: ${formatTimecode(clip.startTime)} – ${formatTimecode(clip.endTime)}`}
          >
            {clip.name}
          </button>
        ))}

        {/* Active In/Out Selection Window */}
        <div
          style={{
            left: pct(inPoint),
            width: `${clamp(((outPoint - inPoint) / safeDur) * 100, 0, 100)}%`,
          }}
          className="pointer-events-none absolute top-0 bottom-0 border-y-2 border-indigo-400 bg-indigo-500/20"
        />

        {/* In Handle */}
        <div
          onMouseDown={(e) => {
            e.stopPropagation();
            setDragging("in");
          }}
          style={{ left: pct(inPoint) }}
          className="absolute top-0 bottom-0 -ml-1.5 flex w-3 cursor-ew-resize items-center justify-center rounded-l bg-indigo-500 shadow"
          title={`In: ${formatTimecode(inPoint)} (Press I)`}
        >
          <div className="h-5 w-0.5 rounded bg-white/90" />
        </div>

        {/* Out Handle */}
        <div
          onMouseDown={(e) => {
            e.stopPropagation();
            setDragging("out");
          }}
          style={{ left: pct(outPoint) }}
          className="absolute top-0 bottom-0 -ml-1.5 flex w-3 cursor-ew-resize items-center justify-center rounded-r bg-indigo-500 shadow"
          title={`Out: ${formatTimecode(outPoint)} (Press O)`}
        >
          <div className="h-5 w-0.5 rounded bg-white/90" />
        </div>

        {/* Playhead */}
        <div
          style={{ left: pct(currentTime) }}
          className="pointer-events-none absolute top-0 bottom-0 w-0.5 bg-amber-400 shadow-[0_0_8px_rgba(251,191,36,0.9)]"
        >
          <div className="absolute -top-0.5 -left-1.5 h-3 w-3.5 rounded-b-sm bg-amber-400" />
        </div>
      </div>

      {/* Footer Timecodes & Shortcut Hint */}
      <div className="mt-2 flex items-center justify-between text-[11px] text-zinc-400">
        <div className="flex items-center gap-3 tabular-time">
          <span>
            IN <strong className="text-indigo-300">{formatTimecode(inPoint)}</strong>
          </span>
          <span>
            OUT <strong className="text-indigo-300">{formatTimecode(outPoint)}</strong>
          </span>
          <span>
            LEN <strong className="text-zinc-200">{formatTimecode(Math.max(0, outPoint - inPoint))}</strong>
          </span>
        </div>
        <div className="flex items-center gap-2 text-[10px] text-zinc-500">
          <kbd className="rounded bg-white/8 px-1.5 py-0.5 text-zinc-300">Space</kbd> Play
          <kbd className="rounded bg-white/8 px-1.5 py-0.5 text-zinc-300">I</kbd> In
          <kbd className="rounded bg-white/8 px-1.5 py-0.5 text-zinc-300">O</kbd> Out
          <kbd className="rounded bg-white/8 px-1.5 py-0.5 text-zinc-300">←/→</kbd> Step
        </div>
      </div>
    </div>
  );
}

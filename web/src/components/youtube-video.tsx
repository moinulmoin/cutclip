"use client";

import Image from "next/image";
import { useState } from "react";

interface YoutubeVideoProps {
  videoId: string;
  title?: string;
}

export function YoutubeVideo({ videoId, title = "Video" }: YoutubeVideoProps) {
  const [isPlaying, setIsPlaying] = useState(false);
  const thumbnailUrl = `https://img.youtube.com/vi/${videoId}/maxresdefault.jpg`;

  return (
    <div className="relative overflow-hidden rounded-xl shadow-2xl shadow-primary/15 hover:shadow-primary/25 transition-all duration-300 border border-border/20 aspect-video bg-black">
      {!isPlaying ? (
        <>
          <Image
            src={thumbnailUrl}
            alt={title}
            fill
            className="object-cover"
            sizes="(max-width: 768px) 100vw, 800px"
          />
          <button
            onClick={() => setIsPlaying(true)}
            className="absolute inset-0 flex items-center justify-center bg-black/20 hover:bg-black/30 transition-colors group"
            aria-label="Play video"
          >
            <div className="bg-red-600 rounded-full size-16 flex items-center justify-center group-hover:scale-110 transition-transform shadow-2xl">
              <svg className="size-20 text-white" fill="currentColor" viewBox="0 0 24 24">
                <path d="M10 8v8l6-4z" />
              </svg>
            </div>
          </button>
        </>
      ) : (
        <iframe
          src={`https://www.youtube.com/embed/${videoId}?autoplay=1&rel=0&modestbranding=1&controls=1&showinfo=0&iv_load_policy=3&disablekb=1&fs=0&cc_load_policy=0&color=white&playsinline=1`}
          title={title}
          className="absolute inset-0 w-full h-full"
          allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture"
          allowFullScreen
        />
      )}
    </div>
  );
}
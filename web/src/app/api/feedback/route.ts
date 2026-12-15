import { NextRequest, NextResponse } from "next/server";
import { z } from "zod";

const MAX_BODY_BYTES = 128 * 1024; // 128 KB hard cap before JSON parsing

const feedbackSchema = z.object({
  message: z.string().trim().min(3, "Please enter a short description").max(4000),
  email: z
    .string()
    .trim()
    .max(200)
    .optional()
    .transform((v) => (v && v.length > 0 ? v : undefined))
    .refine((v) => !v || /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(v), {
      message: "Invalid email address",
    }),
  category: z.enum(["bug", "setup", "feature", "other"]).optional().default("bug"),
  context: z.string().trim().max(100).optional(),
  appVersion: z.string().trim().max(50).optional(),
  osVersion: z.string().trim().max(100).optional(),
  arch: z.string().trim().max(32).optional(),
  deviceId: z.string().trim().max(80).optional(),
  logs: z.string().max(100_000).optional(),
});

// Single-instance sliding-window limiter (5 requests / 10 min per client IP).
// Note: If scaled to multiple instances, move this counter to a shared store (Redis/Postgres).
const RATE_LIMIT_WINDOW_MS = 10 * 60 * 1000;
const RATE_LIMIT_MAX = 5;
const ipHits = new Map<string, number[]>();

function isRateLimited(ip: string): boolean {
  const now = Date.now();
  const timestamps = (ipHits.get(ip) ?? []).filter((t) => now - t < RATE_LIMIT_WINDOW_MS);
  if (timestamps.length >= RATE_LIMIT_MAX) {
    ipHits.set(ip, timestamps);
    return true;
  }
  timestamps.push(now);
  ipHits.set(ip, timestamps);
  if (ipHits.size > 1000) {
    for (const [key, list] of ipHits.entries()) {
      const fresh = list.filter((t) => now - t < RATE_LIMIT_WINDOW_MS);
      if (fresh.length === 0) ipHits.delete(key);
      else ipHits.set(key, fresh);
    }
  }
  return false;
}

function getClientIp(request: NextRequest): string {
  // Prefer platform-set single-value headers over spoofable x-forwarded-for chains
  const trustedHeader =
    request.headers.get("cf-connecting-ip") ||
    request.headers.get("fly-client-ip") ||
    request.headers.get("x-vercel-forwarded-for")?.split(",")[0] ||
    request.headers.get("x-real-ip") ||
    request.headers.get("x-forwarded-for")?.split(",").at(-1);

  return trustedHeader?.trim() || "unknown";
}

async function readBoundedText(request: NextRequest, maxBytes: number): Promise<string | null> {
  const contentLength = request.headers.get("content-length");
  if (contentLength) {
    const parsedLength = Number(contentLength);
    if (Number.isFinite(parsedLength) && parsedLength > maxBytes) {
      return null;
    }
  }

  const reader = request.body?.getReader();
  if (!reader) {
    const text = await request.text();
    return new TextEncoder().encode(text).byteLength <= maxBytes ? text : null;
  }

  const chunks: Uint8Array[] = [];
  let totalBytes = 0;

  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    if (!value) continue;
    totalBytes += value.byteLength;
    if (totalBytes > maxBytes) {
      await reader.cancel().catch(() => {});
      return null;
    }
    chunks.push(value);
  }

  const combined = new Uint8Array(totalBytes);
  let offset = 0;
  for (const chunk of chunks) {
    combined.set(chunk, offset);
    offset += chunk.byteLength;
  }

  return new TextDecoder("utf-8", { fatal: false }).decode(combined);
}

function redactSensitive(text: string): string {
  return text
    .replace(/Bearer\s+[A-Za-z0-9._-]+/gi, "Bearer [REDACTED]")
    .replace(/(license[_\s-]*key|api[_\s-]*key|token|secret)(["':=\s]+)([A-Za-z0-9._-]{6,})/gi, "$1$2[REDACTED]")
    .replace(/\/Users\/[^/\s]+/g, "/Users/[REDACTED]")
    .replace(/([a-zA-Z][a-zA-Z0-9+.-]*:\/\/[^/\s?#]+(?:\/[^\s?#]*)?)\?[^\s"'<>)]+/g, "$1?[REDACTED]");
}

const CATEGORY_COLORS: Record<string, number> = {
  setup: 0xef4444, // red
  bug: 0xf97316, // orange
  feature: 0x3b82f6, // blue
  other: 0x6b7280, // gray
};

export async function POST(request: NextRequest) {
  try {
    const webhookUrl = process.env.DISCORD_WEBHOOK_URL;
    if (!webhookUrl) {
      console.error("DISCORD_WEBHOOK_URL is not configured");
      return NextResponse.json(
        { success: false, message: "Feedback service is not configured on the server." },
        { status: 503 }
      );
    }

    const ip = getClientIp(request);
    if (isRateLimited(ip)) {
      return NextResponse.json(
        { success: false, message: "Too many feedback submissions. Please try again in a few minutes." },
        { status: 429 }
      );
    }

    const rawBody = await readBoundedText(request, MAX_BODY_BYTES);
    if (rawBody === null) {
      return NextResponse.json(
        { success: false, message: "Feedback payload is too large (max 128 KB)." },
        { status: 413 }
      );
    }

    let body: unknown;
    try {
      body = JSON.parse(rawBody);
    } catch {
      return NextResponse.json({ success: false, message: "Invalid JSON payload" }, { status: 400 });
    }

    const parsed = feedbackSchema.safeParse(body);
    if (!parsed.success) {
      const firstError = parsed.error.issues[0]?.message || "Invalid feedback payload";
      return NextResponse.json({ success: false, message: firstError }, { status: 400 });
    }

    const data = parsed.data;
    const fields = [
      { name: "Category", value: data.category.toUpperCase(), inline: true },
      { name: "App Version", value: data.appVersion || "Unknown", inline: true },
      { name: "Arch", value: data.arch || "Unknown", inline: true },
      { name: "OS", value: data.osVersion || "Unknown", inline: true },
      { name: "Context", value: data.context || "General", inline: true },
      { name: "Email", value: data.email || "Not provided", inline: true },
    ];

    if (data.deviceId) {
      fields.push({
        name: "Device ID",
        value: `\`${data.deviceId.slice(0, 16)}...\``,
        inline: false,
      });
    }

    const embed = {
      title: `CutClip Feedback (${data.category})`,
      description: redactSensitive(data.message).slice(0, 3900),
      color: CATEGORY_COLORS[data.category] ?? 0x6b7280,
      fields,
      footer: {
        text: data.logs ? "Diagnostic logs attached below" : "No logs attached",
      },
      timestamp: new Date().toISOString(),
    };

    const formData = new FormData();
    formData.append(
      "payload_json",
      JSON.stringify({
        username: "CutClip Feedback",
        embeds: [embed],
      })
    );

    if (data.logs && data.logs.trim().length > 0) {
      const sanitizedLogs = redactSensitive(data.logs);
      const stamp = new Date().toISOString().replace(/[:.]/g, "-");
      const fileBlob = new Blob([sanitizedLogs], { type: "text/plain;charset=utf-8" });
      formData.append("files[0]", fileBlob, `cutclip-log-${stamp}.txt`);
    }

    const discordRes = await fetch(webhookUrl, {
      method: "POST",
      body: formData,
    });

    if (!discordRes.ok) {
      const errText = await discordRes.text().catch(() => "");
      console.error("Discord webhook error:", discordRes.status, errText);
      return NextResponse.json(
        { success: false, message: "Failed to deliver feedback. Please try again later." },
        { status: 502 }
      );
    }

    return NextResponse.json({
      success: true,
      message: "Feedback received. Thank you!",
    });
  } catch (error) {
    console.error("Feedback route error:", error);
    return NextResponse.json(
      { success: false, message: "Internal server error" },
      { status: 500 }
    );
  }
}

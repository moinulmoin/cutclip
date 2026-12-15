"use client";

import { cn } from "@/lib/utils";
import Link from "next/link";

const POLAR_PRODUCTS = {
  pro:
    process.env.NEXT_PUBLIC_POLAR_V2_PRO_PRODUCT_ID ||
    process.env.NEXT_PUBLIC_POLAR_PRODUCT_ID ||
    "",
  team:
    process.env.NEXT_PUBLIC_POLAR_V2_TEAM_PRODUCT_ID ||
    process.env.NEXT_PUBLIC_POLAR_V2_PRO_PRODUCT_ID ||
    process.env.NEXT_PUBLIC_POLAR_PRODUCT_ID ||
    "",
} as const;

interface BuyButtonProps {
  tier?: "pro" | "team";
  label?: string;
  className?: string;
}

export function BuyButton({
  tier = "pro",
  label,
  className,
}: BuyButtonProps) {
  const productId = POLAR_PRODUCTS[tier];
  const href = productId
    ? `/api/checkout?products=${encodeURIComponent(productId)}`
    : "/#pricing";
  const defaultLabel = tier === "team" ? "Get 5 seats" : "Get v2 Pro";

  return (
    <Link
      href={href}
      className={cn(
        "inline-flex w-full items-center justify-center gap-2 rounded-lg px-4 py-2.5 text-sm font-medium transition-all duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#6366F1]",
        tier === "pro"
          ? "bg-[#6366F1] text-white shadow-[0_8px_28px_-6px_rgba(99,102,241,0.55)] hover:bg-[#5558E6]"
          : "border border-white/12 bg-white/[0.04] text-white hover:border-white/20 hover:bg-white/[0.08]",
        className
      )}
    >
      {label || defaultLabel}
    </Link>
  );
}

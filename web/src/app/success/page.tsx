"use client";

import { Check } from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect } from "react";

export default function SuccessPage() {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-screen items-center justify-center bg-[#090B10] text-sm text-[#94A3B8]">
          Loading...
        </div>
      }
    >
      <Success />
    </Suspense>
  );
}

function Success() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const checkoutId = searchParams.get("checkout_id");

  useEffect(() => {
    if (!checkoutId) {
      router.push("/");
      return;
    }
    const timer = setTimeout(() => {
      router.push("/");
    }, 8000);

    return () => clearTimeout(timer);
  }, [checkoutId, router]);

  return (
    <div className="flex min-h-screen items-center justify-center bg-[#090B10] px-4 text-[#F4F5F8]">
      <div className="studio-card max-w-md rounded-2xl p-8 text-center">
        <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-[#10B981]/15 text-[#10B981]">
          <Check className="h-6 w-6" />
        </div>
        <h1 className="mt-5 font-display text-2xl font-bold text-white">
          Welcome to CutClip v2 Pro
        </h1>
        <p className="mt-2 text-sm leading-relaxed text-[#94A3B8]">
          Your Polar receipt and license key are on their way to your inbox.
          Open CutClip v2, click <strong className="text-white">Activate Pro</strong>,
          and paste your license key to unlock every Creator Studio feature.
        </p>
        <div className="mt-6 flex flex-col gap-2.5">
          <Link
            href="/"
            className="inline-flex w-full items-center justify-center rounded-lg bg-[#6366F1] px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-[#5558E6]"
          >
            Back to CutClip
          </Link>
          <p className="font-mono text-[11px] text-[#64748B]">
            Redirecting automatically in a few seconds...
          </p>
        </div>
      </div>
    </div>
  );
}

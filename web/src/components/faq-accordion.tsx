"use client";

import { Minus, Plus } from "lucide-react";
import { useState } from "react";

export interface FaqItem {
  question: string;
  answer: string;
}

export function FaqAccordion({ items }: { items: FaqItem[] }) {
  const [openIndex, setOpenIndex] = useState<number | null>(0);

  return (
    <div className="divide-y divide-white/[0.08] border-y border-white/[0.08]">
      {items.map((item, idx) => {
        const isOpen = openIndex === idx;
        return (
          <div key={item.question} className="py-5">
            <button
              type="button"
              onClick={() => setOpenIndex(isOpen ? null : idx)}
              aria-expanded={isOpen}
              className="flex w-full items-center justify-between gap-6 text-left group"
            >
              <span className="text-[15px] font-medium text-white group-hover:text-[#A5B4FC] transition-colors">
                {item.question}
              </span>
              <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-[#94A3B8] group-hover:text-white transition-colors">
                {isOpen ? (
                  <Minus className="h-4 w-4" />
                ) : (
                  <Plus className="h-4 w-4" />
                )}
              </span>
            </button>
            {isOpen && (
              <p className="mt-3 pr-8 text-sm leading-relaxed text-[#94A3B8]">
                {item.answer}
              </p>
            )}
          </div>
        );
      })}
    </div>
  );
}

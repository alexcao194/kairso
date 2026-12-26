"use client";

import type { ReactNode } from "react";
import { CountBadge } from "./CountBadge";

interface TabItem<T extends string> {
  value: T;
  label: string;
  count?: number;
  icon?: ReactNode;
}

export function Tabs<T extends string>({
  tabs,
  value,
  onChange,
  label,
  className = "",
}: {
  tabs: TabItem<T>[];
  value: T;
  onChange: (v: T) => void;
  label: string;
  className?: string;
}) {
  return (
    <div role="tablist" aria-label={label} className={`flex items-center gap-6 overflow-x-auto overflow-y-hidden border-b border-line ${className}`}>
      {tabs.map((t) => {
        const active = t.value === value;
        return (
          <button
            key={t.value}
            type="button"
            role="tab"
            aria-selected={active}
            onClick={() => onChange(t.value)}
            className={`-mb-px inline-flex h-11 shrink-0 items-center gap-1.5 border-b-2 px-0.5 text-[14px] transition-colors ${
              active
                ? "border-accent font-semibold text-ink"
                : "border-transparent font-medium text-ink-muted hover:text-ink"
            }`}
          >
            {t.icon}
            {t.label}
            {t.count !== undefined && t.count > 0 && <CountBadge value={t.count} tone={active ? "accent" : "neutral"} />}
          </button>
        );
      })}
    </div>
  );
}

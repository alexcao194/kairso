"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { CountBadge } from "@/components/ui/CountBadge";

type ViewTab = { href: string; label: string; count?: number };

export function ViewTabs({ tabs }: { tabs: ViewTab[] }) {
  const pathname = usePathname();
  return (
    <div className="flex items-center gap-0.5 overflow-x-auto [scrollbar-width:none]">
      {tabs.map((t) => {
        const active = pathname === t.href;
        return (
          <Link
            key={t.href}
            href={t.href}
            aria-current={active ? "page" : undefined}
            className={`inline-flex h-ctl-sm shrink-0 items-center whitespace-nowrap gap-1.5 rounded-md px-3 text-[14px] ${
              active ? "bg-surface-sunken font-semibold text-ink" : "font-medium text-ink-muted hover:text-ink"
            }`}
          >
            {t.label}
            {t.count !== undefined && <CountBadge value={t.count} />}
          </Link>
        );
      })}
    </div>
  );
}

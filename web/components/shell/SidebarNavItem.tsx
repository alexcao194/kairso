import Link from "next/link";
import type { ReactNode } from "react";
import { CountBadge } from "@/components/ui/CountBadge";
import { hueVars, type Hue } from "@/lib/domain/hue";
import { tr } from "@/lib/i18n";

export function SidebarNavItem({
  href,
  icon,
  label,
  hue,
  count,
  countTone = "neutral",
  active = false,
  collapsed = false,
  onNavigate,
}: {
  href: string;
  icon: ReactNode;
  label: string;
  hue: Hue;
  count?: number;
  countTone?: "danger" | "neutral" | "accent";
  active?: boolean;
  collapsed?: boolean;
  onNavigate?: () => void;
}) {
  return (
    <Link
      href={href}
      onClick={onNavigate}
      aria-current={active ? "page" : undefined}
      title={collapsed ? label : undefined}
      className={`group relative flex h-9 items-center rounded-md text-[14px] transition-colors max-sm:h-11 ${
        collapsed ? "justify-center px-0" : "gap-2.5 px-2"
      } ${active ? "bg-accent-soft font-semibold text-accent-ink" : "font-medium text-ink-2 hover:bg-hover hover:text-ink"}`}
    >
      <span style={hueVars(hue)} className="inline-flex size-5 shrink-0 items-center justify-center text-(--hv) [&>svg]:size-[17px]">{icon}</span>
      {collapsed ? <span className="sr-only">{label}</span> : <span className="flex-1 truncate">{label}</span>}
      {count !== undefined &&
        (collapsed ? (
          <span className="absolute right-1 top-1 size-2 rounded-full bg-danger" aria-label={tr().ui.itemsCount(count)} />
        ) : (
          <CountBadge value={count} tone={countTone} />
        ))}
    </Link>
  );
}

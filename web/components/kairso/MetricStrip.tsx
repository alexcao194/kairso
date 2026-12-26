import type { ReactNode } from "react";
import { hueVars, type Hue } from "@/lib/domain/hue";

interface Metric {
  label: string;
  value: ReactNode;
  hint?: string;
  tone?: "default" | "danger";
  /** Colour of the icon, or of the small square standing in for it. */
  hue?: Hue;
  icon?: ReactNode;
}

/** Key figures in a row, as plain text. */
export function MetricStrip({ metrics, compact = false }: { metrics: Metric[]; compact?: boolean }) {
  return (
    <dl className={`grid shrink-0 gap-y-5 ${compact ? "grid-cols-[repeat(auto-fit,minmax(88px,1fr))] gap-x-4" : "grid-cols-[repeat(auto-fit,minmax(140px,1fr))] gap-x-8"}`}>
      {metrics.map((m) => (
        <div key={m.label} className="min-w-0">
          <dt style={m.hue && hueVars(m.hue)} className={`flex items-center gap-1.5 text-ink-muted ${compact ? "text-[13px]" : "text-[14px]"}`}>
            {m.hue && (m.icon ? <span className="shrink-0 text-(--hv)">{m.icon}</span> : <span className="size-2.5 shrink-0 rounded-[3px] bg-(--hv)" aria-hidden="true" />)}
            {m.label}
          </dt>
          <dd className={`mt-0.5 font-bold leading-tight tracking-[-0.02em] ${compact ? "text-[22px]" : "text-[26px]"} ${m.tone === "danger" ? "text-danger" : "text-ink"}`}>
            {m.value}
            {m.hint && <span className={`${compact ? "block" : "ml-1.5"} text-[13px] font-normal tracking-normal text-ink-muted`}>{m.hint}</span>}
          </dd>
        </div>
      ))}
    </dl>
  );
}

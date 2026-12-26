"use client";

import { useEffect, useRef, useState } from "react";
import { formatNumber } from "@/lib/domain/money";

export interface TimeSeries {
  key: string;
  label: string;
  color: string;
  /** null = no data at that point (a day still to come, a month nobody recorded). */
  points: Array<number | null>;
  /** Lines only: tint the space under the line and name its latest value. */
  area?: boolean;
  /** Lines only: a target rather than something measured. */
  dashed?: boolean;
}

const PAD = { l: 34, r: 10, t: 14, b: 26 };

function niceMax(v: number): number {
  if (v <= 4) return 4;
  const pow = 10 ** Math.floor(Math.log10(v));
  return [1, 2, 4, 6, 8, 10].map((m) => m * pow).find((m) => m >= v) ?? v;
}

const compact = (v: number) => (v >= 10_000 ? `${formatNumber(v / 1000, 1)}K` : formatNumber(v, 1));

/** Columns (side by side or stacked) or lines over days or months, with one tooltip for all series. */
export function TimeChart({ title, labels, longLabels, series, kind = "bars", unit = "", height = 180, min = 0 }: {
  title: string;
  labels: string[];
  /** Tooltip headings; labels when left out. */
  longLabels?: string[];
  series: TimeSeries[];
  kind?: "bars" | "stack" | "line";
  unit?: string;
  height?: number;
  /** Bottom of the axis, for lines only: columns always start at 0. */
  min?: number;
}) {
  const box = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(560);
  const [active, setActive] = useState<number | null>(null);
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const ro = new ResizeObserver(([e]) => setWidth(Math.max(220, e.contentRect.width)));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const n = labels.length;
  const base = kind === "line" ? min : 0;
  const tops = labels.map((_, i) => (kind === "stack" ? series.reduce((a, s) => a + (s.points[i] ?? 0), 0) : Math.max(0, ...series.map((s) => s.points[i] ?? 0))));
  const max = base + niceMax(Math.max(0, ...tops) - base);
  const slot = (width - PAD.l - PAD.r) / Math.max(1, n);
  const cx = (i: number) => PAD.l + slot * (i + 0.5);
  const y = (v: number) => PAD.t + (1 - (v - base) / (max - base)) * (height - PAD.t - PAD.b);
  const ticks = [0, 0.5, 1].map((f) => base + (max - base) * f);
  const every = Math.max(1, Math.ceil(n / Math.max(1, Math.floor((width - PAD.l) / 34))));
  const cols = kind === "bars" ? series.length : 1;
  const barW = Math.max(2, Math.min(24, (slot * 0.72 - 2 * (cols - 1)) / cols));
  const heading = active === null ? "" : (longLabels ?? labels)[active];

  /** A column with a rounded top and a square foot. */
  const column = (x: number, top: number, foot: number, round: boolean) => {
    const h = foot - top;
    const r = round ? Math.min(4, barW / 2, h) : 0;
    return `M${x},${foot}V${top + r}Q${x},${top} ${x + r},${top}H${x + barW - r}Q${x + barW},${top} ${x + barW},${top + r}V${foot}Z`;
  };
  const value = (v: number | null) => (v === null ? "—" : `${formatNumber(v, 1)}${unit}`);

  return (
    <figure className="min-w-0">
      <div
        ref={box}
        className="relative rounded-md outline-offset-2"
        tabIndex={0}
        role="group"
        aria-label={title}
        onPointerLeave={() => setActive(null)}
        onBlur={() => setActive(null)}
        onKeyDown={(e) => {
          if (e.key !== "ArrowRight" && e.key !== "ArrowLeft") return;
          e.preventDefault();
          setActive((a) => (a === null ? (e.key === "ArrowRight" ? 0 : n - 1) : Math.min(n - 1, Math.max(0, a + (e.key === "ArrowRight" ? 1 : -1)))));
        }}
      >
        <svg width={width} height={height} aria-hidden="true" className="block max-w-full">
          {ticks.map((t) => (
            <g key={t}>
              <line x1={PAD.l} x2={width - PAD.r} y1={y(t)} y2={y(t)} stroke="var(--chart-grid)" />
              <text x={PAD.l - 6} y={y(t) + 3.5} textAnchor="end" fontSize={12} fill="var(--chart-axis-ink)">{compact(t)}</text>
            </g>
          ))}
          {labels.map((l, i) => (i % every === 0 ? <text key={i} x={cx(i)} y={height - 6} textAnchor="middle" fontSize={12} fill="var(--chart-axis-ink)" className="tabular-nums">{l}</text> : null))}
          {active !== null && (kind === "line"
            ? <line x1={cx(active)} x2={cx(active)} y1={PAD.t} y2={height - PAD.b} stroke="var(--chart-axis-ink)" />
            : <rect x={cx(active) - slot / 2} y={PAD.t} width={slot} height={height - PAD.t - PAD.b} fill="var(--chart-grid)" opacity={0.55} />)}
          {kind === "bars" && series.map((s, k) => s.points.map((v, i) => (v ? <path key={`${s.key}${i}`} d={column(cx(i) - (barW * cols + 2 * (cols - 1)) / 2 + k * (barW + 2), y(v), y(0), true)} fill={s.color} /> : null)))}
          {kind === "stack" && labels.map((_, i) => {
            let sum = 0;
            const last = series.findLastIndex((s) => (s.points[i] ?? 0) > 0);
            return series.map((s, k) => {
              const v = s.points[i] ?? 0;
              if (!v) return null;
              const foot = y(sum) - (sum > 0 ? 2 : 0);
              sum += v;
              return <path key={`${s.key}${i}`} d={column(cx(i) - barW / 2, Math.min(y(sum), foot - 1), foot, k === last)} fill={s.color} />;
            });
          })}
          {kind === "line" && series.map((s) => {
            const runs: number[][] = [];
            s.points.forEach((v, i) => {
              if (v === null) return;
              if (i > 0 && s.points[i - 1] !== null) runs[runs.length - 1].push(i);
              else runs.push([i]);
            });
            const path = (r: number[]) => r.map((i, k) => `${k ? "L" : "M"}${cx(i)},${y(s.points[i]!)}`).join("");
            const end = s.points.findLastIndex((v) => v !== null);
            return (
              <g key={s.key}>
                {s.area && runs.map((r, i) => <path key={`a${i}`} d={`${path(r)}V${y(base)}H${cx(r[0])}Z`} fill={s.color} opacity={0.1} />)}
                {runs.map((r, i) => <path key={i} d={path(r)} fill="none" stroke={s.color} strokeWidth={s.area ? 3 : 2} strokeDasharray={s.dashed ? "1 6" : undefined} strokeLinejoin="round" strokeLinecap="round" />)}
                {s.points.map((v, i) => (v !== null && ((n <= 12 && !s.dashed) || (i === end && !s.dashed) || i === active) ? <circle key={i} cx={cx(i)} cy={y(v)} r={s.area ? 5.5 : 4} fill={s.color} stroke="var(--surface)" strokeWidth={2} /> : null))}
                {s.area && end >= 0 && active === null && (
                  <text x={cx(end)} y={Math.max(12, y(s.points[end]!) - 13)} textAnchor={cx(end) > width - 60 ? "end" : "middle"} fontSize={13} fontWeight={700} fill="var(--ink)">{formatNumber(s.points[end]!, 1)}{unit}</text>
                )}
              </g>
            );
          })}
          {labels.map((_, i) => <rect key={i} x={cx(i) - slot / 2} y={0} width={slot} height={height} fill="transparent" onPointerEnter={() => setActive(i)} onPointerDown={() => setActive(i)} />)}
        </svg>
        {active !== null && (
          <div
            role="status"
            className="pointer-events-none absolute top-0 z-10 min-w-[120px] rounded-md bg-surface px-3 py-1.5 text-[13px] shadow-overlay"
            style={cx(active) > width / 2 ? { right: width - cx(active) + slot / 2 + 4 } : { left: cx(active) + slot / 2 + 4 }}
          >
            <p className="mb-0.5 whitespace-nowrap text-[12.5px] text-ink-muted">{heading}</p>
            {series.map((s) => (
              <p key={s.key} className="flex items-center gap-1.5 whitespace-nowrap">
                <span className="h-[3px] w-3 rounded" style={{ background: s.color }} aria-hidden="true" />
                <b className="tabular-nums text-ink">{value(s.points[active])}</b>
                <span className="text-ink-muted">{s.label}</span>
              </p>
            ))}
          </div>
        )}
      </div>
      {series.length > 1 && (
        <figcaption className="mt-1.5 flex flex-wrap gap-x-4 gap-y-1">
          {series.map((s) => (
            <span key={s.key} className="flex items-center gap-1.5 text-[13px] text-ink-2">
              <span className={kind === "line" ? "h-[3px] w-4 rounded" : "size-2 rounded-[2px]"} style={s.dashed ? { background: `repeating-linear-gradient(90deg, ${s.color} 0 3px, transparent 3px 6px)` } : { background: s.color }} aria-hidden="true" />
              {s.label}
            </span>
          ))}
        </figcaption>
      )}
      <table className="sr-only">
        <caption>{title}</caption>
        <thead><tr><th />{series.map((s) => <th key={s.key}>{s.label}</th>)}</tr></thead>
        <tbody>{labels.map((l, i) => <tr key={i}><th>{(longLabels ?? labels)[i] ?? l}</th>{series.map((s) => <td key={s.key}>{value(s.points[i])}</td>)}</tr>)}</tbody>
      </table>
    </figure>
  );
}

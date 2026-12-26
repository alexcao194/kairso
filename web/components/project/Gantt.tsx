"use client";

import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { addDays, startOfWeek } from "@/lib/domain/format";
import { localDateKey } from "@/lib/domain/task";
import { SegmentedControl } from "@/components/ui/form";
import { tr } from "@/lib/i18n";
import { liveLabels } from "@/lib/i18n/live";

type Zoom = "day" | "week" | "month" | "quarter" | "year";
const PX: Record<Zoom, number> = { day: 52, week: 32, month: 8, quarter: 2.6, year: 0.6 };
const ZOOM_LABEL: Record<Zoom, string> = liveLabels(() => ({ day: tr().gantt.day, week: tr().gantt.week, month: tr().gantt.month, quarter: tr().gantt.quarter, year: tr().gantt.year }));
const ROW_H = 56;
const DAY = 86400000;

const dayIndex = (d: Date, origin: Date) => Math.round((new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime() - origin.getTime()) / DAY);

export interface GanttBar {
  start: Date;
  end: Date;
  color: string;
  /** Text colour on the bar. */
  ink: string;
  label?: string;
  hint?: string;
}
export interface GanttRow {
  id: string;
  label: ReactNode;
  bars: GanttBar[];
  onOpen?: () => void;
  title?: string;
}

export function Gantt({ rows, defaultZoom = "week", empty }: { rows: GanttRow[]; defaultZoom?: Zoom; empty?: ReactNode }) {
  const [zoom, setZoom] = useState<Zoom>(defaultZoom);
  const scroller = useRef<HTMLDivElement>(null);
  const px = PX[zoom];

  // Visible width, so the chart always fills the pane (a short date range left a narrow strip whose
  // month/year labels were cut off).
  const [viewW, setViewW] = useState(0);
  useEffect(() => {
    const el = scroller.current;
    if (!el) return;
    const ro = new ResizeObserver(() => setViewW(el.clientWidth));
    ro.observe(el);
    setViewW(el.clientWidth);
    return () => ro.disconnect();
  }, [rows.length]);

  const labelW = viewW < 640 ? 168 : 320;

  const { origin, days } = useMemo(() => {
    const all = rows.flatMap((r) => r.bars.flatMap((b) => [b.start, b.end]));
    const today = new Date();
    const min = all.length ? new Date(Math.min(...all.map((d) => d.getTime()), today.getTime())) : today;
    const max = all.length ? new Date(Math.max(...all.map((d) => d.getTime()), today.getTime())) : today;
    // Start on a whole header unit for the zoom (week / month / quarter / year) so the first cell isn't a sliver.
    let o: Date;
    let end: Date;
    if (zoom === "day" || zoom === "week") {
      o = startOfWeek(addDays(min, zoom === "day" ? -7 : -14));
      end = addDays(max, zoom === "day" ? 21 : 42);
    } else if (zoom === "month") {
      o = new Date(min.getFullYear(), min.getMonth() - 1, 1);
      end = new Date(max.getFullYear(), max.getMonth() + 4, 1);
    } else if (zoom === "quarter") {
      o = new Date(min.getFullYear(), Math.floor(min.getMonth() / 3) * 3, 1);
      end = new Date(max.getFullYear(), Math.floor(max.getMonth() / 3) * 3 + 6, 1);
    } else {
      o = new Date(min.getFullYear(), 0, 1);
      end = new Date(max.getFullYear() + 2, 0, 1);
    }
    const fill = viewW > labelW ? Math.ceil((viewW - labelW) / px) : 0;
    return { origin: o, days: Math.max(30, dayIndex(end, o), fill) };
  }, [rows, zoom, px, viewW, labelW]);

  const header = useMemo(() => {
    const top: Array<{ label: string; w: number }> = [];
    const bottom: Array<{ label: string; w: number }> = [];
    let i = 0;
    while (i < days) {
      const d = addDays(origin, i);
      const lenTo = (next: Date) => Math.max(1, Math.min(days - i, dayIndex(next, origin) - i));
      const nextMonth = new Date(d.getFullYear(), d.getMonth() + 1, 1);
      const nextYear = new Date(d.getFullYear() + 1, 0, 1);
      const topNext = zoom === "quarter" || zoom === "year" ? nextYear : nextMonth;
      const topLabel = zoom === "quarter" || zoom === "year" ? `${d.getFullYear()}` : `Th${d.getMonth() + 1}/${d.getFullYear()}`;
      const tl = lenTo(topNext);
      top.push({ label: topLabel, w: tl * px });
      let j = 0;
      while (j < tl) {
        const b = addDays(d, j);
        // The month after b (not after d): in quarter/year view one top cell spans many months.
        const bNextMonth = new Date(b.getFullYear(), b.getMonth() + 1, 1);
        let step = 1;
        let label = `${b.getDate()}`;
        if (zoom === "week") {
          step = Math.min(tl - j, 7 - ((b.getDay() + 6) % 7));
          label = `${b.getDate()}`;
        } else if (zoom === "month") {
          step = Math.min(tl - j, dayIndex(bNextMonth, b));
          label = `T${b.getMonth() + 1}`;
        } else if (zoom === "quarter") {
          const nextQuarter = new Date(b.getFullYear(), Math.floor(b.getMonth() / 3) * 3 + 3, 1);
          step = Math.min(tl - j, dayIndex(nextQuarter, b));
          label = `Q${Math.floor(b.getMonth() / 3) + 1}`;
        } else if (zoom === "year") {
          step = Math.min(tl - j, dayIndex(bNextMonth, b));
          label = `${b.getMonth() + 1}`;
        }
        // Never stall: a non-positive step would loop forever and freeze the tab.
        step = Math.max(1, step);
        bottom.push({ label, w: step * px });
        j += step;
      }
      i += tl;
    }
    return { top, bottom };
  }, [days, origin, px, zoom]);

  const todayX = dayIndex(new Date(), origin) * px + px / 2;
  const width = days * px;

  // Today sits a third of the way in: recent work on the left, what is coming on the right.
  const todayScroll = Math.max(0, todayX - Math.max(0, viewW - labelW) / 3);
  useEffect(() => {
    if (viewW) scroller.current?.scrollTo({ left: todayScroll });
  }, [todayScroll, viewW]);

  if (rows.length === 0) return <>{empty}</>;

  return (
    <div className="flex min-h-0 flex-1 flex-col bg-surface">
      <div className="flex h-toolbar shrink-0 items-center gap-2 overflow-x-auto px-5 max-sm:px-4">
        <SegmentedControl label={tr().gantt.zoom} size="sm" value={zoom} onChange={setZoom} options={(Object.keys(ZOOM_LABEL) as Zoom[]).map((z) => ({ value: z, label: ZOOM_LABEL[z] }))} />
        <button
          type="button"
          onClick={() => scroller.current?.scrollTo({ left: todayScroll, behavior: "smooth" })}
          className="h-ctl-sm shrink-0 whitespace-nowrap rounded-md bg-surface-sunken px-3 text-[14px] font-medium text-ink hover:bg-hover"
        >
          {tr().gantt.today}
        </button>
      </div>
      <div ref={scroller} className="min-h-0 flex-1 overflow-auto">
        <div style={{ width: width + labelW }} className="relative">
          <div className="sticky top-0 z-20 flex bg-surface">
            <div style={{ width: labelW }} className="sticky left-0 z-30 shrink-0 bg-surface" />
            <div style={{ width }} className="relative">
              <div className="flex h-7 items-end">
                {header.top.map((c, i) => (
                  <div key={i} style={{ width: c.w }} className="shrink-0 text-[14px] font-semibold text-ink">
                    {/* Sticks beside the names, so the month stays readable while scrolling through it. */}
                    <span className="sticky inline-block max-w-full truncate px-2 align-bottom" style={{ left: labelW }}>{c.label}</span>
                  </div>
                ))}
              </div>
              <div className="flex h-8">
                {header.bottom.map((c, i) => (
                  <div key={i} style={{ width: c.w }} className="shrink-0 overflow-hidden px-2 tabular-nums text-[13px] leading-8 text-ink-faint">
                    {c.w >= 12 ? c.label : ""}
                  </div>
                ))}
              </div>
              <span className="absolute bottom-1 -translate-x-1/2 rounded-full bg-accent px-2.5 text-[12px] font-semibold leading-6 text-accent-on" style={{ left: todayX }}>{tr().gantt.today}</span>
            </div>
          </div>

          <div className="relative">
            {/* Đường "hôm nay" */}
            <div className="pointer-events-none absolute bottom-0 top-0 w-0.5 -translate-x-1/2 rounded-full bg-accent" style={{ left: labelW + todayX }} aria-hidden="true" />
            {rows.map((r) => (
              <div key={r.id} style={{ height: ROW_H }} className="group flex border-t border-line-row">
                <div style={{ width: labelW }} className="sticky left-0 z-10 flex shrink-0 items-center overflow-hidden bg-surface px-5 text-[14px] group-hover:bg-row-hover max-sm:px-4">
                  {r.label}
                </div>
                <div className="relative" style={{ width }}>
                  {r.bars.map((b, i) => {
                    const x = dayIndex(b.start, origin) * px;
                    const w = Math.max(6, (dayIndex(b.end, origin) - dayIndex(b.start, origin) + 1) * px);
                    // A bar too short for its text carries it outside, to the right.
                    const fits = !b.label || w >= b.label.length * 7.6 + 32;
                    return (
                      <button
                        key={i}
                        type="button"
                        onClick={r.onOpen}
                        title={b.hint ?? r.title ?? b.label}
                        aria-label={b.hint ?? r.title ?? b.label}
                        className="absolute top-2 flex h-10 items-center gap-2.5 whitespace-nowrap rounded-full text-left text-[14px] font-semibold transition-[filter] hover:brightness-95"
                        style={{ left: x }}
                      >
                        <span className="flex h-10 shrink-0 items-center rounded-full px-4" style={{ width: Math.max(w, 14), background: b.color, color: b.ink, padding: fits ? undefined : 0 }}>{fits && b.label}</span>
                        {!fits && r.bars.length === 1 && <span className="font-medium text-ink-2">{b.label}</span>}
                      </button>
                    );
                  })}
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>
      <p className="sr-only">{tr().gantt.todayIs(localDateKey())}</p>
    </div>
  );
}

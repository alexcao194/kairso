"use client";

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import type { CalendarDayResponse } from "@/lib/api/schema";
import { DAY_STATE_LABEL, dayInfo, LIVE_STATE_ORDER, memberDayTimeline, timelineWindow, type LiveState } from "@/lib/domain/attendance";
import { addDays, startOfWeek } from "@/lib/domain/format";
import { localDateKey } from "@/lib/domain/task";
import { useMembersCalendar } from "@/lib/hooks/attendance";
import { useUrlState } from "@/lib/hooks/useUrlState";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { Avatar } from "@/components/ui/Avatar";
import { EmptyState, Skeleton } from "@/components/ui/feedback";
import { IconButton, Button } from "@/components/ui/Button";
import { Input, SearchInput, SegmentedControl } from "@/components/ui/form";
import { IconChevronLeft, IconChevronRight } from "@/components/icons";
import { tr } from "@/lib/i18n";
import { liveLabels } from "@/lib/i18n/live";
import { weekdayName } from "@/lib/domain/format";

const DOT = { full: "var(--success)", late: "var(--st-doing-dot)", missed: "var(--danger)", off: "transparent", extra: "var(--cyan-vivid)", upcoming: "var(--ink-disabled)", pending: "var(--st-review-dot)" } as const;
const WEEKDAY = ["CN", "T2", "T3", "T4", "T5", "T6", "T7"];

export function TeamTimeline() {
  const { can } = useWorkspace();
  const canViewTeam = can("attendance.view_all");
  const [view, setView] = useUrlState("view", "day");
  const [day, setDay] = useUrlState("day", "");
  if (!canViewTeam) return <EmptyState title={tr().teamTl.managersOnly} className="py-12" />;
  const mode = view === "week" ? "week" : "day";
  const toggle = <SegmentedControl size="sm" label={tr().teamTl.view} value={mode} onChange={(v) => setView(v)} options={[{ value: "day", label: tr().teamTl.day }, { value: "week", label: tr().teamTl.week }]} />;
  return mode === "day" ? (
    <DayTimeline dayKey={day || localDateKey()} setDay={(k) => setDay(k === localDateKey() ? null : k)} toggle={toggle} />
  ) : (
    <WeekTimeline toggle={toggle} openDay={(k) => { setDay(k === localDateKey() ? null : k); setView(null); }} />
  );
}

const STATE_TEXT: Record<LiveState, string> = {
  working: "text-success",
  absent: "text-danger",
  waiting: "text-warning",
  done: "text-ink-2",
  off: "text-ink-faint",
};

const STATE_FILTER_LABEL: Record<LiveState, string> = liveLabels(() => tr().teamTlState);

function useNow(active: boolean) {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    if (!active) return;
    const id = setInterval(() => setNow(new Date()), 30_000);
    return () => clearInterval(id);
  }, [active]);
  return now;
}

const shiftKey = (key: string, n: number) => {
  const [y, m, d] = key.split("-").map(Number);
  return localDateKey(new Date(y, m - 1, d + n));
};

function DayTimeline({ dayKey, setDay, toggle }: { dayKey: string; setDay: (k: string) => void; toggle: React.ReactNode }) {
  const { workspaceId, can } = useWorkspace();
  const canViewTeam = can("attendance.view_all");
  const [stateFilter, setStateFilter] = useUrlState("st", "");
  const [search, setSearch] = useUrlState("q", "");
  const isToday = dayKey === localDateKey();
  const now = useNow(isToday);
  const q = useMembersCalendar(workspaceId, dayKey, dayKey, canViewTeam);

  const rows = useMemo(
    () =>
      (q.data ?? [])
        .map((m) => ({ member: m, tl: memberDayTimeline(m.days?.find((d) => d.date.slice(0, 10) === dayKey), dayKey, now) }))
        .sort((a, b) => LIVE_STATE_ORDER.indexOf(a.tl.state) - LIVE_STATE_ORDER.indexOf(b.tl.state) || a.member.memberName.localeCompare(b.member.memberName, "vi")),
    [q.data, dayKey, now],
  );
  const counts = useMemo(() => {
    const c = Object.fromEntries(LIVE_STATE_ORDER.map((s) => [s, 0])) as Record<LiveState, number>;
    for (const r of rows) c[r.tl.state]++;
    return c;
  }, [rows]);
  const needle = search.trim().toLowerCase();
  const visible = rows.filter(
    (r) =>
      (!stateFilter || r.tl.state === stateFilter) &&
      (!needle || r.member.memberName.toLowerCase().includes(needle) || r.member.memberAlias?.toLowerCase().includes(needle)),
  );

  const nowMin = isToday ? now.getHours() * 60 + now.getMinutes() : undefined;
  const win = timelineWindow(rows.map((r) => r.tl), nowMin);
  const span = win.to - win.from;
  const pct = (m: number) => `${((Math.min(win.to, Math.max(win.from, m)) - win.from) / span) * 100}%`;
  const width = (a: number, b: number) => `${((Math.min(win.to, b) - Math.max(win.from, a)) / span) * 100}%`;
  const step = span > 14 * 60 ? 120 : 60;
  const ticks: number[] = [];
  for (let t = win.from; t <= win.to; t += 60) ticks.push(t);
  const [y, m, d] = dayKey.split("-").map(Number);
  const date = new Date(y, m - 1, d);

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2">
        <IconButton label={tr().teamTl.prevDay} onClick={() => setDay(shiftKey(dayKey, -1))}><IconChevronLeft size={14} /></IconButton>
        <label className="sr-only" htmlFor="team-day">{tr().teamTl.pickDay}</label>
        <Input small id="team-day" type="date" className="w-[150px] tabular-nums" value={dayKey} onChange={(e) => e.target.value && setDay(e.target.value)} />
        <IconButton label={tr().teamTl.nextDay} onClick={() => setDay(shiftKey(dayKey, 1))}><IconChevronRight size={14} /></IconButton>
        <Button size="sm" variant="ghost" disabled={isToday} onClick={() => setDay(localDateKey())}>{tr().teamTl.today}</Button>
        <span className="text-[14px] text-ink-muted">{weekdayName(date)}{isToday && tr().teamTl.todaySuffix}</span>
        <span className="flex-1" />
        <SearchInput value={search} onChange={(v) => setSearch(v || null)} placeholder={tr().teamTl.searchPh} label={tr().teamTl.search} className="w-52 max-sm:w-full" />
        {toggle}
      </div>

      <div className="-mx-3 flex flex-wrap gap-x-1 gap-y-2" role="group" aria-label={tr().teamTl.filterState}>
        <FilterChip on={!stateFilter} onClick={() => setStateFilter(null)} label={tr().teamTl.all} count={rows.length} />
        {LIVE_STATE_ORDER.map((s) => (
          <FilterChip key={s} on={stateFilter === s} onClick={() => setStateFilter(stateFilter === s ? null : s)} label={STATE_FILTER_LABEL[s]} count={counts[s]} tone={counts[s] ? STATE_TEXT[s] : "text-ink-faint"} />
        ))}
      </div>

      {q.isLoading ? <Skeleton className="h-64" /> : rows.length === 0 ? (
        <EmptyState title={tr().teamTl.noData} className="py-10" />
      ) : (
        <div className="overflow-x-auto bleed border-t border-line">
          <div className="min-w-[860px]" role="table" aria-label={tr().teamTl.dayAria(`${d}/${m}/${y}`)}>
            <div role="row" className="grid h-thead grid-cols-[240px_1fr] border-b border-line">
              <div role="columnheader" className="sticky left-0 z-10 flex items-center bg-surface px-4 text-[12px] font-medium text-ink-faint">{tr().teamTl.member}</div>
              <div role="columnheader" className="relative" aria-label={tr().teamTl.axis}>
                {ticks.map((t) => (
                  <span key={t} className="absolute top-0 flex h-full items-end pb-1.5" style={{ left: pct(t) }} aria-hidden="true">
                    <span className={`h-2 border-l ${(t - win.from) % step === 0 ? "border-line-strong" : "border-transparent"}`} />
                    {(t - win.from) % step === 0 && t < win.to && <span className="ml-1 tabular-nums text-[12px] text-ink-faint">{`${t / 60}`.padStart(2, "0")}:00</span>}
                  </span>
                ))}
              </div>
            </div>

            {visible.length === 0 && <EmptyState title={tr().teamTl.noMatch} className="py-8" />}
            {visible.map(({ member, tl }) => (
              <div key={member.memberId} role="row" className="grid grid-cols-[240px_1fr] border-b border-line-row last:border-b-0 hover:bg-row-hover">
                <div role="cell" className="sticky left-0 z-10 flex items-center gap-3 bg-surface px-4 py-2">
                  <Avatar link size="md" person={{ id: member.memberId, name: member.memberName, avatar: member.memberAvatar }} />
                  <div className="min-w-0">
                    <Link href={`/calendar?member=${member.memberId}`} className="block truncate text-[14px] font-medium text-ink hover:text-accent-ink hover:underline" title={tr().teamTl.monthOfMember}>{member.memberName}</Link>
                    <span className="flex items-center gap-1.5 text-[12.5px]">
                      <span className={`font-semibold ${STATE_TEXT[tl.state]}`}>{tl.label}</span>
                      {tl.hours > 0 && <span className="tabular-nums text-ink-muted">{tl.hours.toFixed(1)}h</span>}
                      {tl.lateMinutes > 0 && <span className="font-medium text-warning">{tr().teamTl.lateMin(tl.lateMinutes)}</span>}
                    </span>
                  </div>
                </div>
                <div role="cell" className="relative h-[72px]">
                  {ticks.map((t) => <span key={t} aria-hidden="true" className={`absolute inset-y-0 border-l ${(t - win.from) % step === 0 ? "border-line" : "border-line-subtle"}`} style={{ left: pct(t) }} />)}
                  {tl.schedule.map((b, i) => (
                    <span
                      key={`s${i}`}
                      title={tr().teamTl.scheduleTitle(!!b.pending, b.label)}
                      className={`absolute top-1.5 flex h-7 items-center overflow-hidden rounded-full px-3 tabular-nums text-[13px] font-semibold whitespace-nowrap ${b.pending ? "border border-dashed border-violet-line bg-violet-soft text-violet" : "bg-blue-soft text-blue"}`}
                      style={{ left: pct(b.start), width: width(b.start, b.end) }}
                    >
                      {b.label}
                    </span>
                  ))}
                  {tl.actual.map((b, i) =>
                    b.stray ? (
                      <span key={`a${i}`} title={tr().teamTl.strayTitle(b.label)} className="absolute top-[38px] h-7 w-2 -translate-x-1/2 rounded-full bg-danger" style={{ left: pct(b.start) }} />
                    ) : (
                      <span
                        key={`a${i}`}
                        title={tr().teamTl.actualTitle(!!b.open, b.label)}
                        className={`absolute top-[38px] flex h-7 min-w-1.5 items-center overflow-hidden bg-green-soft px-3 tabular-nums text-[13px] font-semibold whitespace-nowrap text-green ${b.open ? "rounded-l-full border-r-[3px] border-r-green-vivid" : "rounded-full"}`}
                        style={{ left: pct(b.start), width: width(b.start, b.end) }}
                      >
                        {b.label}
                      </span>
                    ),
                  )}
                  {nowMin !== undefined && <span aria-hidden="true" className="absolute inset-y-0 w-0.5 -translate-x-1/2 bg-danger" style={{ left: pct(nowMin) }} />}
                </div>
              </div>
            ))}
          </div>
        </div>
      )}

      <ul className="flex flex-wrap gap-x-4 gap-y-1 text-[13px] text-ink-muted" aria-label={tr().teamTl.legend}>
        <Legend className="border-transparent bg-blue-soft" label={tr().dayEditor.schedule} />
        <Legend className="border-dashed border-violet-line bg-violet-soft" label={tr().calPage.pending} />
        <Legend className="border-transparent bg-green-soft" label={tr().teamTl.actual} />
        <Legend className="border-transparent border-r-2 border-r-green-vivid bg-green-soft" label={tr().teamTl.openSession} />
        <Legend className="border-danger bg-danger" label={tr().teamTl.strayOut} />
        {isToday && <Legend className="w-0.5 border-0 bg-danger" label={tr().teamTl.now} />}
      </ul>
    </div>
  );
}

function FilterChip({ on, onClick, label, count, tone }: { on: boolean; onClick: () => void; label: string; count: number; tone?: string }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      className={`flex min-w-[104px] flex-col items-start rounded-md px-3 py-2 text-left transition-colors ${on ? "bg-surface-sunken" : "hover:bg-row-hover"}`}
    >
      <span className={`text-[26px] font-bold leading-tight tracking-[-0.02em] ${tone ?? "text-ink"}`}>{count}</span>
      <span className={`text-[13px] ${on ? "font-semibold text-ink" : "text-ink-muted"}`}>{label}</span>
    </button>
  );
}

function Legend({ className, label }: { className: string; label: string }) {
  return (
    <li className="flex items-center gap-1.5">
      <span aria-hidden="true" className={`inline-block h-3 rounded-sm border ${className.includes("w-0.5") ? "" : "w-4"} ${className}`} />
      {label}
    </li>
  );
}

function WeekTimeline({ toggle, openDay }: { toggle: React.ReactNode; openDay: (key: string) => void }) {
  const { workspaceId, can } = useWorkspace();
  const canViewTeam = can("attendance.view_all");
  const [anchor, setAnchor] = useState(() => startOfWeek(new Date()));
  const days = Array.from({ length: 7 }, (_, i) => addDays(anchor, i));
  const q = useMembersCalendar(workspaceId, localDateKey(anchor), localDateKey(days[6]), canViewTeam);
  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center gap-2">
        <IconButton label={tr().teamTl.prevWeek} onClick={() => setAnchor((a) => addDays(a, -7))}><IconChevronLeft size={14} /></IconButton>
        <span className="min-w-[150px] text-center tabular-nums text-[14px]">{days[0].getDate()}/{days[0].getMonth() + 1} – {days[6].getDate()}/{days[6].getMonth() + 1}</span>
        <IconButton label={tr().teamTl.nextWeek} onClick={() => setAnchor((a) => addDays(a, 7))}><IconChevronRight size={14} /></IconButton>
        <Button size="sm" variant="ghost" onClick={() => setAnchor(startOfWeek(new Date()))}>{tr().teamTl.thisWeek}</Button>
        <span className="flex-1" />
        {toggle}
      </div>
      {q.isLoading ? <Skeleton className="h-48" /> : (q.data ?? []).length === 0 ? <EmptyState title={tr().teamTl.noData} className="py-10" /> : (
        <div className="overflow-x-auto bleed border-t border-line">
          <table className="w-full min-w-[720px] text-[13px]">
            <thead className="text-[12px] font-medium text-ink-faint">
              <tr className="h-thead border-b border-line">
                <th className="px-4 text-left">{tr().teamTl.member}</th>
                {days.map((d) => (
                  <th key={d.toISOString()} className="px-1 text-center">
                    <button type="button" onClick={() => openDay(localDateKey(d))} className="rounded px-1.5 py-0.5 uppercase hover:bg-hover hover:text-ink" title={tr().teamTl.viewDay}>
                      {WEEKDAY[d.getDay()]} {d.getDate()}
                    </button>
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {(q.data ?? []).map((m) => {
                const byKey = new Map((m.days ?? []).map((d) => [d.date.slice(0, 10), d]));
                return (
                  <tr key={m.memberId} className="h-12 border-b border-line-row">
                    <td className="px-4"><span className="flex items-center gap-2"><Avatar link person={{ id: m.memberId, name: m.memberName, avatar: m.memberAvatar }} />{m.memberName}</span></td>
                    {days.map((d) => {
                      const key = localDateKey(d);
                      const info = dayInfo(byKey.get(key) as unknown as CalendarDayResponse, key);
                      return (
                        <td key={key} className="text-center" title={DAY_STATE_LABEL[info.state]}>
                          <span className="inline-flex flex-col items-center gap-0.5">
                            <span className="size-2 rounded-full" style={{ background: DOT[info.state] }} aria-label={DAY_STATE_LABEL[info.state]} />
                            <span className="tabular-nums text-[12px] text-ink-muted">{info.hours ? `${info.hours.toFixed(1)}h` : info.state === "off" ? "" : "—"}</span>
                          </span>
                        </td>
                      );
                    })}
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

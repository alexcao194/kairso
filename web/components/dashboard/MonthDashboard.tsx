"use client";

import type { ReactNode } from "react";
import Link from "next/link";
import type { DashboardGroup, DashboardMember, DashboardNumbers, DashboardResponse, DashboardTaskBrief } from "@/lib/api/schema";
import { fmtDateTime, fmtDayMonth, projectColor, round1, shortMonth } from "@/lib/domain/format";
import { formatNumber } from "@/lib/domain/money";
import { localDateKey } from "@/lib/domain/task";
import type { Hue } from "@/lib/domain/hue";
import { useDashboard, type DashboardParams } from "@/lib/hooks/dashboard";
import { useUrlState } from "@/lib/hooks/useUrlState";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { StackedBar } from "@/components/charts/StackedBar";
import { TimeChart } from "@/components/charts/TimeChart";
import { prioritySegments } from "@/components/charts/prioritySegments";
import { statusSegments } from "@/components/charts/statusSegments";
import { PriorityTag } from "@/components/kairso/PriorityTag";
import { kpiToneClass, monthLabel } from "@/components/kpi/KpiSheet";
import { Avatar } from "@/components/ui/Avatar";
import { ErrorState, Skeleton } from "@/components/ui/feedback";
import { IconTile } from "@/components/ui/IconTile";
import { IconAlert, IconArrowRight, IconCalendar, IconChart, IconChevronDown, IconCircleCheck, IconClock, IconFolder, IconLayers, IconTimeline, IconUsers, IconZap } from "@/components/icons";
import { useT, tr } from "@/lib/i18n";

const num = (v: number) => formatNumber(v, 1);
const pct = (part: number, whole: number) => (whole > 0 ? Math.round((part / whole) * 100) : null);
const present = <T,>(v: T | null | undefined): v is T => v !== null && v !== undefined;

/** Monthly figures of the workspace, one project, or the caller, compared with the month before. */
export function MonthDashboard({ params, controls }: { params: DashboardParams; controls?: (d: DashboardResponse | undefined) => ReactNode }) {
  const { workspaceId } = useWorkspace();
  const t = useT().dash;
  const q = useDashboard(workspaceId, params);
  const d = q.data;
  const running = !!d && d.month >= localDateKey().slice(0, 7);
  return (
    <div className="flex flex-col gap-4">
      {(controls || d) && (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
          {controls?.(d)}
          {d && <p className="text-[12.5px] text-ink-muted">{running ? t.running(fmtDateTime(d.asOf)) : d.trend.length > 1 && t.compared(monthLabel(d.trend[d.trend.length - 2].month))}</p>}
        </div>
      )}
      {q.isLoading ? (
        <div className="grid grid-cols-4 gap-4 max-lg:grid-cols-2">{[0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-32" />)}<Skeleton className="col-span-full h-72" /></div>
      ) : q.isError ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : d && (
        <div className={`flex flex-col gap-4 transition-opacity ${q.isPlaceholderData ? "opacity-60" : ""}`} aria-busy={q.isPlaceholderData}>
          <Headline d={d} running={running} />
          <Details d={d} running={running} project={!!params.projectId} />
          <Daily d={d} />
          <Trend d={d} />
          <div className="grid grid-cols-2 gap-4 max-lg:grid-cols-1">
            <Card title={t.status} hint={t.mixHint} icon={<IconLayers size={14} />} hue="blue"><StackedBar label={t.status} segments={statusSegments(d.status)} height={12} /></Card>
            <Card title={t.priority} hint={t.mixHint} icon={<IconAlert size={14} />} hue="orange"><StackedBar label={t.priority} segments={prioritySegments(d.priority)} height={12} /></Card>
          </div>
          {d.groups.length > 0 && <Groups groups={d.groups} modules={!!params.projectId} month={d.month} />}
          {d.members.length > 0 && <Members list={d.members} />}
          <div className="grid grid-cols-2 gap-4 max-lg:grid-cols-1">
            <Tasks title={t.overdueList} empty={t.noOverdue} list={d.overdue} late project={!!params.projectId} />
            <Tasks title={t.upcoming} empty={t.noUpcoming} list={d.upcoming} project={!!params.projectId} />
          </div>
        </div>
      )}
    </div>
  );
}

function Card({ title, hint, icon, hue, children, flush = false }: { title: string; hint?: string; icon: ReactNode; hue: Hue; children: ReactNode; flush?: boolean }) {
  return (
    <section aria-label={title} className="min-w-0 rounded-xl border border-line bg-surface shadow-sm">
      <div className="flex min-h-12 items-center gap-2.5 border-b border-line px-4 py-2">
        <IconTile hue={hue} size={26}>{icon}</IconTile>
        <div className="min-w-0"><h2 className="text-[14px] font-semibold">{title}</h2>{hint && <p className="text-[12px] text-ink-muted">{hint}</p>}</div>
      </div>
      <div className={flush ? "" : "p-4"}>{children}</div>
    </section>
  );
}

/** Change from the month before. While the month runs a drop only means it is not over, so just the old figure shows. */
function Delta({ now, before, running, unit = "", good }: { now: number | null | undefined; before: number | null | undefined; running: boolean; unit?: string; good?: "up" | "down" }) {
  const t = useT().dash;
  if (!present(before)) return <span className="text-ink-faint">{t.noBefore}</span>;
  const old = t.before(`${num(before)}${unit}`);
  if (running || !present(now)) return <span className="text-ink-muted">{old}</span>;
  const diff = round1(now - before);
  if (diff === 0) return <span className="text-ink-muted">= {old}</span>;
  const tone = !good ? "text-ink-2" : (diff > 0) === (good === "up") ? "text-success" : "text-danger";
  return <span className="text-ink-muted"><b className={`font-mono font-semibold ${tone}`}>{diff > 0 ? "↑" : "↓"} {num(Math.abs(diff))}{unit}</b> {old}</span>;
}

const onTimeRate = (n: DashboardNumbers) => pct(n.onTime, n.onTime + n.late);

function Headline({ d, running }: { d: DashboardResponse; running: boolean }) {
  const t = useT().dash;
  const c = d.current;
  const p = d.previous;
  const plan = pct(c.plannedDone, c.planned);
  const rate = onTimeRate(c);
  const tile = "min-w-0 rounded-xl border border-line bg-surface p-4 shadow-sm";
  return (
    <div className="grid grid-cols-[1.5fr_1fr_1fr_1fr] gap-4 max-lg:grid-cols-2 max-sm:grid-cols-1">
      <section className={tile} title={t.planHint}>
        <p className="text-[12.5px] font-medium text-ink-muted">{t.plan}</p>
        {plan === null ? <p className="mt-3 text-[13px] text-ink-muted">{t.planNone}</p> : (
          <>
            <p className="mt-0.5 flex items-baseline gap-2"><span className="text-[34px] font-bold leading-tight text-ink">{plan}%</span><span className="text-[13px] text-ink-muted"><b className="font-mono text-ink">{c.plannedDone}/{c.planned}</b> {t.planDone}{c.planned > c.plannedDone && `, ${t.planLeft(c.planned - c.plannedDone)}`}</span></p>
            <div role="progressbar" aria-label={t.plan} aria-valuenow={plan} aria-valuemin={0} aria-valuemax={100} className="mt-2 h-2.5 overflow-hidden rounded-full bg-accent-soft"><span className="block h-full rounded-full bg-accent" style={{ width: `${plan}%` }} /></div>
          </>
        )}
        <p className="mt-2 text-[12px]"><Delta now={plan} before={pct(p.plannedDone, p.planned)} running={running} unit="%" good="up" /></p>
      </section>
      <Tile className={tile} label={t.completed} hint={t.completedHint} icon={<IconCircleCheck size={16} />} hue="green" value={num(c.completed)} foot={<Delta now={c.completed} before={p.completed} running={running} good="up" />} />
      <Tile className={tile} label={t.onTimeRate} hint={t.onTimeHint} icon={<IconClock size={16} />} hue="blue" value={rate === null ? "—" : `${rate}%`} foot={<Delta now={rate} before={onTimeRate(p)} running={running} unit="%" good="up" />} />
      <Tile className={tile} label={t.overdue} hint={t.overdueHint} icon={<IconAlert size={16} />} hue={c.overdue ? "rose" : "teal"} danger={c.overdue > 0} value={num(c.overdue)} foot={<Delta now={c.overdue} before={p.overdue} running={running} good="down" />} />
    </div>
  );
}

function Tile({ label, hint, icon, hue, value, foot, danger, className }: { label: string; hint: string; icon: ReactNode; hue: Hue; value: string; foot: ReactNode; danger?: boolean; className: string }) {
  return (
    <section className={className} title={hint}>
      <p className="flex items-center gap-2 text-[12.5px] font-medium text-ink-muted"><span className="flex-1">{label}</span><IconTile hue={hue} size={28}>{icon}</IconTile></p>
      <p className={`text-[28px] font-bold leading-tight ${danger ? "text-danger" : "text-ink"}`}>{value}</p>
      <p className="mt-2 text-[12px]">{foot}</p>
    </section>
  );
}

interface Figure { label: string; hint?: string; value: string; extra?: string; delta?: ReactNode }

function Figures({ title, hue, icon, items }: { title: string; hue: Hue; icon: ReactNode; items: Figure[] }) {
  return (
    <section aria-label={title} className="min-w-0 rounded-xl border border-line bg-surface shadow-sm">
      <h2 className="flex h-11 items-center gap-2.5 border-b border-line px-4 text-[14px] font-semibold"><IconTile hue={hue} size={26}>{icon}</IconTile>{title}</h2>
      <dl className="grid grid-cols-[repeat(auto-fill,minmax(196px,1fr))] overflow-hidden rounded-b-xl">
        {items.map((f) => (
          <div key={f.label} title={f.hint} className="-mb-px -mr-px border-b border-r border-line-row px-4 py-3">
            <dt className="text-[12px] font-medium text-ink-muted">{f.label}</dt>
            <dd><span className="text-[20px] font-semibold leading-tight text-ink">{f.value}</span>{f.extra && <span className="ml-1 text-[12px] text-ink-muted">{f.extra}</span>}</dd>
            {f.delta && <dd className="mt-0.5 text-[11.5px]">{f.delta}</dd>}
          </div>
        ))}
      </dl>
    </section>
  );
}

function Details({ d, running, project }: { d: DashboardResponse; running: boolean; project: boolean }) {
  const t = useT().dash;
  const c = d.current;
  const p = d.previous;
  const delta = (k: "created" | "open" | "doneHours" | "avgCycleDays" | "rework" | "bugs" | "meetings", good?: "up" | "down", unit?: string) => <Delta now={c[k]} before={p[k]} running={running} good={good} unit={unit} />;
  const work: Figure[] = [
    { label: t.created, value: num(c.created), delta: delta("created") },
    { label: t.open, hint: t.openHint, value: num(c.open), delta: delta("open") },
    { label: t.doneHours, value: `${num(c.doneHours)}h`, extra: t.ofPlan(num(c.plannedHours)), delta: delta("doneHours", "up", "h") },
    { label: t.cycle, hint: t.cycleHint, value: c.completed ? num(c.avgCycleDays) : "—", extra: c.completed ? t.days : undefined, delta: <Delta now={c.completed ? c.avgCycleDays : null} before={p.completed ? p.avgCycleDays : null} running={running} good="down" /> },
    { label: t.rework, hint: t.reworkHint, value: num(c.rework), delta: delta("rework", "down") },
    { label: t.bugs, hint: t.bugsHint, value: num(c.bugs), delta: delta("bugs", "down") },
    { label: t.meetings, value: num(c.meetings), delta: delta("meetings") },
  ];
  if (d.feedback) work.push({ label: t.feedback, value: num(d.feedback.received), delta: <span className="text-ink-muted">{t.feedbackHint(d.feedback.resolved, d.feedback.open)}</span> });
  const a = c.attendance;
  const pa = p.attendance;
  const people: Figure[] = [];
  if (a) {
    const late = a.lateDays + a.earlyLeaveDays;
    people.push({ label: t.hours, value: `${num(a.hours)}h`, extra: t.ofRegistered(num(a.registeredHours)), delta: <Delta now={a.hours} before={pa?.hours} running={running} good="up" unit="h" /> });
    people.push({ label: t.late, value: num(late), extra: t.lateDays, delta: <Delta now={late} before={pa ? pa.lateDays + pa.earlyLeaveDays : null} running={running} good="down" /> });
  }
  if (present(c.avgKpi)) people.push({ label: d.scope === "mine" ? t.kpi : t.kpiAvg, hint: t.kpiHint, value: `${num(c.avgKpi)}%`, delta: <Delta now={c.avgKpi} before={p.avgKpi} running={running} good="up" unit="%" /> });
  return (
    <>
      <Figures title={t.work} hue="violet" icon={<IconChart size={14} />} items={work} />
      {!project && people.length > 0 && <Figures title={t.people} hue="orange" icon={<IconUsers size={14} />} items={people} />}
    </>
  );
}

function Daily({ d }: { d: DashboardResponse }) {
  const t = useT().dash;
  const labels = d.days.map((x) => String(Number(x.date.slice(8))));
  const long = d.days.map((x) => fmtDayMonth(x.date));
  const today = localDateKey();
  const upTo = (v: (x: DashboardResponse["days"][number]) => number) => d.days.map((x) => (x.date > today ? null : v(x)));
  return (
    <div className="grid grid-cols-[1.6fr_1fr] gap-4 max-lg:grid-cols-1">
      <Card title={t.daily} icon={<IconCalendar size={14} />} hue="cyan">
        <TimeChart title={t.daily} labels={labels} longLabels={long} height={200} series={[
          { key: "created", label: t.created, color: "var(--chart-1)", points: upTo((x) => x.created) },
          { key: "completed", label: t.completed, color: "var(--chart-2)", points: upTo((x) => x.completed) },
        ]} />
      </Card>
      <Card title={t.openDaily} icon={<IconTimeline size={14} />} hue="blue">
        <TimeChart title={t.openDaily} kind="line" labels={labels} longLabels={long} height={222} series={[{ key: "open", label: t.open, color: "var(--chart-1)", points: d.days.map((x) => x.open ?? null) }]} />
      </Card>
    </div>
  );
}

function Trend({ d }: { d: DashboardResponse }) {
  const t = useT().dash;
  const labels = d.trend.map((m) => shortMonth(m.month));
  const long = d.trend.map((m) => monthLabel(m.month));
  const kpis = d.trend.map((m) => m.avgKpi ?? null);
  const hasHours = d.trend.some((m) => present(m.hours));
  const known = kpis.filter(present);
  const block = (title: string, chart: ReactNode, hint?: string) => <div className="min-w-0"><h3 className="mb-2 text-[12.5px] font-medium text-ink-2">{title}</h3>{chart}{hint && <p className="mt-1 text-[12px] text-ink-muted">{hint}</p>}</div>;
  return (
    <Card title={t.trend} icon={<IconChart size={14} />} hue="pink">
      <div className="grid grid-cols-2 gap-x-6 gap-y-5 max-lg:grid-cols-1">
        {block(t.trendWork, <TimeChart title={t.trendWork} labels={labels} longLabels={long} height={150} series={[
          { key: "created", label: t.created, color: "var(--chart-1)", points: d.trend.map((m) => m.created) },
          { key: "completed", label: t.completed, color: "var(--chart-2)", points: d.trend.map((m) => m.completed) },
        ]} />)}
        {block(t.trendOnTime, <TimeChart title={t.trendOnTime} kind="stack" labels={labels} longLabels={long} height={150} series={[
          { key: "ontime", label: t.onTime, color: "var(--chart-1)", points: d.trend.map((m) => m.onTime) },
          { key: "late", label: t.lateTasks, color: "var(--chart-st-doing)", points: d.trend.map((m) => m.late) },
        ]} />)}
        {hasHours
          ? block(t.trendHours, <TimeChart title={t.trendHours} unit="h" labels={labels} longLabels={long} height={150} series={[{ key: "hours", label: t.trendHours, color: "var(--chart-1)", points: d.trend.map((m) => m.hours ?? null) }]} />)
          : block(t.trendWorkHours, <TimeChart title={t.trendWorkHours} unit="h" labels={labels} longLabels={long} height={150} series={[{ key: "done", label: t.trendWorkHours, color: "var(--chart-1)", points: d.trend.map((m) => m.doneHours) }]} />)}
        {known.length > 0 && block(t.trendKpi, <TimeChart title={t.trendKpi} kind="line" unit="%" min={Math.max(0, Math.floor((Math.min(...known) - 10) / 20) * 20)} labels={labels} longLabels={long} height={150} series={[{ key: "kpi", label: t.trendKpi, color: "var(--chart-1)", points: kpis }]} />, known.length < kpis.length ? t.trendKpiHint : undefined)}
      </div>
    </Card>
  );
}

/** A bar with its fraction beside it, for table cells. */
function Meter({ part, whole, color, label }: { part: number; whole: number; color: string; label: string }) {
  if (whole === 0) return <span className="text-ink-disabled">—</span>;
  return (
    <span className="flex items-center gap-2" role="img" aria-label={`${label}: ${part}/${whole}`}>
      <span className="h-1.5 min-w-[56px] flex-1 overflow-hidden rounded-full bg-hover"><span className="block h-full rounded-full" style={{ width: `${(part / whole) * 100}%`, background: color }} /></span>
      <span className="w-14 text-right font-mono text-[12px] text-ink-2">{part}/{whole}</span>
    </span>
  );
}

const TH = "h-thead whitespace-nowrap border-b border-line px-2 text-[11.5px] font-medium text-ink-muted";
const TD = "px-2 text-right font-mono tabular-nums text-ink-2";
const bad = (n: number) => (n > 0 ? "font-semibold text-danger" : "text-ink-faint");

function Groups({ groups, modules, month }: { groups: DashboardGroup[]; modules: boolean; month: string }) {
  const dict = useT();
  const t = dict.dash;
  const project = dict.analytics.projects;
  return (
    <Card title={modules ? t.modules : t.projects} icon={modules ? <IconLayers size={14} /> : <IconFolder size={14} />} hue="teal" flush>
      <div className="overflow-x-auto">
        <table className="w-full min-w-[860px] text-[13px]">
          <thead><tr>
            <th className={`${TH} pl-4 text-left`}>{modules ? tr().system.words.module : project}</th>
            <th className={`${TH} w-[180px] text-left`} title={t.planHint}>{t.planCol}</th>
            <th className={`${TH} text-right`} title={t.completedHint}>{t.completed}</th>
            <th className={`${TH} text-right`}>{t.lateTasks}</th>
            <th className={`${TH} text-right`} title={t.overdueHint}>{t.overdue}</th>
            <th className={`${TH} text-right`} title={t.openHint}>{t.open}</th>
            <th className={`${TH} text-right`}>{t.doneHours}</th>
            <th className={`${TH} w-[180px] pr-4 text-left`}>{t.progress}</th>
          </tr></thead>
          <tbody>
            {groups.map((g) => {
              const color = modules ? "var(--accent)" : projectColor(g.id);
              const name = g.name || t.noModule;
              return (
                <tr key={g.id || "none"} className="h-11 border-b border-line-row last:border-b-0 hover:bg-row-hover">
                  <td className="max-w-[260px] pl-4 pr-2">
                    {modules
                      ? <span className={`block truncate ${g.id ? "font-medium text-ink" : "text-ink-muted"}`}>{name}</span>
                      : <Link href={`/projects/${g.id}/stats?month=${month}`} className="flex items-center gap-2 font-medium text-ink hover:text-accent-ink"><span className="size-2 shrink-0 rounded-[2px]" style={{ background: color }} aria-hidden="true" /><span className="truncate">{name}</span></Link>}
                  </td>
                  <td className="px-2"><Meter part={g.plannedDone} whole={g.planned} color={color} label={t.planCol} /></td>
                  <td className={TD}>{g.completed}</td>
                  <td className={`px-2 text-right font-mono ${bad(g.late)}`}>{g.late}</td>
                  <td className={`px-2 text-right font-mono ${bad(g.overdue)}`}>{g.overdue}</td>
                  <td className={TD}>{g.open}</td>
                  <td className={TD}>{num(g.doneHours)}h</td>
                  <td className="py-2 pl-2 pr-4"><Meter part={g.done} whole={g.total} color={color} label={t.progress} /></td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </Card>
  );
}

function Members({ list }: { list: DashboardMember[] }) {
  const t = useT().dash;
  const [sort, setSort] = useUrlState("sort", "doneHours");
  const hasAtt = list.some((m) => m.attendance);
  const hasKpi = list.some((m) => present(m.kpi));
  const rate = (m: DashboardMember) => pct(m.onTime, m.onTime + m.late);
  const lates = (m: DashboardMember) => (m.attendance ? m.attendance.lateDays + m.attendance.earlyLeaveDays : null);
  const cols: Array<{ key: string; label: string; hint?: string; value: (m: DashboardMember) => number | null; show: (m: DashboardMember) => ReactNode; cls?: (m: DashboardMember) => string }> = [
    { key: "completed", label: t.completed, hint: t.completedHint, value: (m) => m.completed, show: (m) => m.completed },
    { key: "onTime", label: t.onTimeRate, hint: t.onTimeHint, value: rate, show: (m) => (rate(m) === null ? "—" : `${rate(m)}%`) },
    { key: "overdue", label: t.overdue, hint: t.overdueHint, value: (m) => m.overdue, show: (m) => m.overdue, cls: (m) => bad(m.overdue) },
    { key: "open", label: t.open, hint: t.openHint, value: (m) => m.open, show: (m) => m.open },
    { key: "rework", label: t.rework, hint: t.reworkHint, value: (m) => m.rework, show: (m) => m.rework, cls: (m) => (m.rework ? "text-ink" : "text-ink-faint") },
    { key: "doneHours", label: t.doneHours, value: (m) => m.doneHours, show: (m) => `${num(m.doneHours)}h` },
    ...(hasAtt ? [
      { key: "hours", label: t.hours, value: (m: DashboardMember) => m.attendance?.hours ?? null, show: (m: DashboardMember) => (m.attendance ? <>{num(m.attendance.hours)}<span className="text-ink-faint">/{num(m.attendance.registeredHours)}h</span></> : "—") },
      { key: "late", label: t.late, value: lates, show: (m: DashboardMember) => lates(m) ?? "—", cls: (m: DashboardMember) => bad(lates(m) ?? 0) },
    ] : []),
    ...(hasKpi ? [{ key: "kpi", label: t.kpi, hint: t.kpiHint, value: (m: DashboardMember) => m.kpi ?? null, show: (m: DashboardMember) => (present(m.kpi) ? `${num(m.kpi)}%` : "—"), cls: (m: DashboardMember) => `font-semibold ${present(m.kpi) ? kpiToneClass(m.kpi) : ""}` }] : []),
  ];
  const by = cols.find((c) => c.key === sort) ?? cols.find((c) => c.key === "doneHours")!;
  const rows = [...list].sort((a, b) => (by.value(b) ?? -1) - (by.value(a) ?? -1) || a.name.localeCompare(b.name));
  return (
    <Card title={t.members} icon={<IconUsers size={14} />} hue="violet" flush>
      <div className="overflow-x-auto">
        <table className="w-full min-w-[980px] text-[13px]">
          <thead><tr>
            <th className={`${TH} pl-4 text-left`}>{t.member}</th>
            <th className={`${TH} w-[170px] text-left`} title={t.planHint}>{t.planCol}</th>
            {cols.map((c) => (
              <th key={c.key} title={c.hint} aria-sort={c.key === by.key ? "descending" : undefined} className={`${TH} text-right last:pr-4`}>
                <button type="button" aria-label={t.sortBy(c.label)} onClick={() => setSort(c.key)} className={`inline-flex items-center gap-0.5 hover:text-ink ${c.key === by.key ? "font-semibold text-ink" : ""}`}>{c.label}{c.key === by.key && <IconChevronDown size={11} />}</button>
              </th>
            ))}
          </tr></thead>
          <tbody>
            {rows.map((m) => (
              <tr key={m.id} className="h-11 border-b border-line-row last:border-b-0 hover:bg-row-hover">
                <td className="max-w-[220px] pl-4 pr-2"><span className="flex items-center gap-2"><Avatar link person={{ id: m.id, name: m.name, avatar: m.avatar }} /><span className="truncate font-medium text-ink">{m.name}</span></span></td>
                <td className="px-2"><Meter part={m.plannedDone} whole={m.planned} color="var(--accent)" label={t.planCol} /></td>
                {cols.map((c) => <td key={c.key} className={`whitespace-nowrap px-2 text-right font-mono tabular-nums last:pr-4 ${c.cls?.(m) ?? "text-ink-2"}`}>{c.show(m)}</td>)}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Card>
  );
}

function Tasks({ title, empty, list, late = false, project }: { title: string; empty: string; list: DashboardTaskBrief[]; late?: boolean; project: boolean }) {
  const t = useT().dash;
  const { memberById } = useWorkspace();
  const today = Date.parse(localDateKey());
  return (
    <Card title={title} icon={late ? <IconAlert size={14} /> : <IconZap size={14} />} hue={late ? "rose" : "amber"} flush>
      {list.length === 0 ? <p className="px-4 py-6 text-center text-[13px] text-ink-muted">{empty}</p> : (
        <ul>
          {list.map((x) => {
            const people = x.workerIds.map((id) => memberById(id)?.userName).filter(present);
            const days = Math.round((today - Date.parse(x.endDate.slice(0, 10))) / 86_400_000);
            return (
              <li key={x.id} className="border-b border-line-row last:border-b-0">
                <Link href={`/projects/${x.projectId}/tasks?task=${x.id}`} className="flex min-h-11 items-center gap-3 px-4 py-1.5 hover:bg-row-hover">
                  <PriorityTag priority={x.priority} showLabel={false} />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-[13px] font-medium text-ink">{x.title}</span>
                    <span className="block truncate text-[12px] text-ink-muted">{people.join(", ") || t.unassigned}{!project && ` · ${x.projectName}`}</span>
                  </span>
                  <span className={`shrink-0 text-right text-[12px] ${late ? "font-semibold text-danger" : "text-ink-2"}`} title={fmtDayMonth(x.endDate)}>{late ? t.lateBy(days) : fmtDayMonth(x.endDate)}</span>
                  <IconArrowRight size={13} className="shrink-0 text-ink-faint" />
                </Link>
              </li>
            );
          })}
        </ul>
      )}
    </Card>
  );
}

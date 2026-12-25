"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useQueries } from "@tanstack/react-query";
import { getWorkspaceAttendanceStatistics, getWorkspaceKpi, getWorkspaceTaskStatistics } from "@/lib/api/endpoints";
import type { KPIMemberResponse, KPISettingsResponse } from "@/lib/api/schema";
import { qk } from "@/lib/query/keys";
import { monthKey, projectColor, recentMonths, round1 } from "@/lib/domain/format";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { useUrlState } from "@/lib/hooks/useUrlState";
import { useKpi, useKpiSettings, useMyKpi } from "@/lib/hooks/performance";
import { useMyTaskStats, useTaskStats } from "@/lib/hooks/stats";
import { useAttendanceStats } from "@/lib/hooks/attendance";
import { KpiAdjustModal } from "@/components/kpi/KpiAdjustModal";
import { KpiSheetModal, KpiSheetsTab, kpiToneClass, monthLabel } from "@/components/kpi/KpiSheet";
import { TopBar, TopBarSpacer } from "@/components/shell/TopBar";
import { Breadcrumb } from "@/components/shell/Breadcrumb";
import { Tabs } from "@/components/ui/Tabs";
import { Avatar } from "@/components/ui/Avatar";
import { Button } from "@/components/ui/Button";
import { Select } from "@/components/ui/form";
import { EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { MetricStrip } from "@/components/kairso/MetricStrip";
import { BarList } from "@/components/charts/BarList";
import { LineChart } from "@/components/charts/LineChart";
import { StackedBar } from "@/components/charts/StackedBar";
import { statusSegments } from "@/components/charts/statusSegments";
import { prioritySegments } from "@/components/charts/prioritySegments";
import { histogram, workloadBalance } from "@/lib/domain/analytics";
import { IconChart, IconDownload } from "@/components/icons";
import { tr } from "@/lib/i18n";
import { monthKeyTitle, shortMonth } from "@/lib/domain/format";


export default function AnalyticsPage() {
  const { can } = useWorkspace();
  const canViewTeam = can("attendance.view_all");
  const [tab, setTab] = useUrlState("tab", canViewTeam ? "workspace" : "mine");
  const [month, setMonth] = useUrlState("month", monthKey(new Date()));
  const [sheet, setSheet] = useUrlState("sheet");
  const tabs = [
    ...(canViewTeam
      ? [{ value: "workspace", label: "Workspace" }, { value: "members", label: tr().analytics.members }, { value: "projects", label: tr().analytics.projects }]
      : [{ value: "mine", label: tr().analytics.mine }]),
    { value: "sheets", label: tr().kpiSheet.tab },
  ];
  const t = tabs.some((x) => x.value === tab) ? tab : tabs[0].value;
  return (
    <>
      <TopBar><Breadcrumb items={[{ label: tr().analytics.title }]} /><TopBarSpacer />
        <Select small aria-label={tr().analytics.month} className="w-40" value={month} onChange={(e) => setMonth(e.target.value)}>{recentMonths(12).map((m) => <option key={m} value={m}>{monthKeyTitle(m)}</option>)}</Select>
      </TopBar>
      <Tabs label={tr().analytics.title} value={t} onChange={setTab} className="bg-surface px-3" tabs={tabs} />
      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="mx-auto flex w-full max-w-[1180px] flex-col gap-5 p-5 max-sm:p-3">
          {t === "mine" && <Mine month={month} />}
          {t === "workspace" && <WorkspaceTab month={month} />}
          {t === "members" && <MembersTab month={month} />}
          {t === "sheets" && <KpiSheetsTab month={month} openId={sheet} onOpen={setSheet} />}
          {t === "projects" && <ProjectsTab month={month} />}
        </div>
      </div>
    </>
  );
}

const Card = ({ title, children }: { title: string; children: React.ReactNode }) => (
  <section className="rounded-lg border border-line bg-surface p-4"><h2 className="mb-3 text-[13px] font-semibold">{title}</h2>{children}</section>
);

function KpiBreakdown({ k }: { k: KPIMemberResponse }) {
  return (
    <MetricStrip metrics={[
      { label: tr().analytics.totalKpi, value: `${round1(k.totalKpi)}%` },
      { label: tr().analytics.progress, value: round1(k.progress.kpi), hint: tr().analytics.lateHint(Math.round(k.progress.lateRatio * 100)) },
      { label: tr().analytics.quality, value: round1(k.quality.kpi), hint: tr().analytics.cleanHint(Math.round(k.quality.ratio * 100)) },
      { label: tr().analytics.punctuality, value: round1(k.punctuality.kpi), hint: `−${round1(k.punctuality.deduction)}` },
      { label: tr().analytics.attitude, value: round1(k.attitude.kpi) },
      { label: tr().analytics.initiative, value: round1(k.initiative.kpi) },
      { label: tr().analytics.customer, value: round1(k.customer.kpi) },
    ]} />
  );
}

function Mine({ month }: { month: string }) {
  const { workspaceId } = useWorkspace();
  const kpi = useMyKpi(workspaceId, month);
  const stats = useMyTaskStats(workspaceId, { month });
  return (
    <>
      {kpi.isLoading ? <Skeleton className="h-[58px]" /> : kpi.isError ? <ErrorState error={kpi.error} onRetry={() => kpi.refetch()} /> : kpi.data && <KpiBreakdown k={kpi.data} />}
      {kpi.data && (
        <div><Link href={`/analytics/members/${kpi.data.memberId}?month=${month}`} className="text-[12.5px] font-medium text-accent-ink hover:underline">{tr().analytics.details}</Link></div>
      )}
      {stats.data && (
        <div className="grid grid-cols-2 gap-5 max-lg:grid-cols-1">
          <Card title={tr().analytics.myByStatus}><StackedBar label={tr().analytics.myTasks} segments={statusSegments(stats.data)} height={12} /></Card>
          <Card title={tr().analytics.myByPriority}><StackedBar label={tr().analytics.myByPriority} segments={prioritySegments(stats.data)} height={12} /></Card>
        </div>
      )}
    </>
  );
}

function WorkspaceTab({ month }: { month: string }) {
  const { workspaceId } = useWorkspace();
  const kpi = useKpi(workspaceId, month);
  const stats = useTaskStats(workspaceId, { month });
  const att = useAttendanceStats(workspaceId, month);
  const list = [...(kpi.data ?? [])].sort((a, b) => b.totalKpi - a.totalKpi);
  const t = stats.data?.totals;
  const a = att.data?.totals;
  const kpiRows = list.map((k) => ({ key: k.memberId, label: k.memberName, value: round1(k.totalKpi) }));
  const kpiBalance = kpiRows.length > 1 ? workloadBalance(kpiRows) : null;
  return (
    <>
      <MetricStrip metrics={[
        { label: tr().analytics.totalTasks, value: t?.totalTasks ?? "—" },
        { label: tr().analytics.done, value: t?.done ?? "—" },
        { label: tr().analytics.overdue, value: t?.totalOverdue ?? "—", tone: (t?.totalOverdue ?? 0) > 0 ? "danger" : "default" },
        { label: tr().analytics.avgCycle, value: t && t.cycleTimeSampleSize > 0 ? round1(t.avgCycleDays) : "—", hint: t && t.cycleTimeSampleSize > 0 ? tr().analytics.days : undefined },
        { label: tr().analytics.hours, value: a ? round1(a.attendanceHours) : "—", hint: "h" },
        { label: tr().analytics.lateDays, value: a?.lateDays ?? "—" },
      ]} />
      <div className="grid grid-cols-2 gap-5 max-lg:grid-cols-1">
        {t && <Card title={tr().analytics.taskStatusDist}><StackedBar label={tr().analytics.statusDist} segments={statusSegments(t)} height={12} /></Card>}
        {t && <Card title={tr().analytics.priorityDist}><StackedBar label={tr().analytics.priorityDist} segments={prioritySegments(t)} height={12} /></Card>}
      </div>
      <Card title={tr().analytics.trend}>
        <WorkspaceTrend />
      </Card>
      <div className="grid grid-cols-2 gap-5 max-lg:grid-cols-1">
        <Card title={tr().analytics.kpiByMember}>
          {kpi.isLoading ? <Skeleton className="h-40" /> : kpi.isError ? <ErrorState error={kpi.error} onRetry={() => kpi.refetch()} /> : list.length === 0 ? <EmptyState icon={<IconChart size={26} />} title={tr().analytics.noKpi} className="py-8" /> : (
            <div className="flex flex-col gap-3">
              <BarList label={tr().analytics.totalKpiByMember} unit="%" rows={kpiRows} />
              {kpiBalance && (
                <p className="border-t border-line pt-2 text-[12px] text-ink-muted">
                  {tr().analytics.balance(String(round1(kpiBalance.mean)), String(round1(kpiBalance.stdDev)), Math.round(kpiBalance.cv * 100), kpiBalance.cv < 0.1 ? tr().analytics.even : kpiBalance.cv < 0.25 ? tr().analytics.moderate : tr().analytics.uneven)}
                </p>
              )}
            </div>
          )}
        </Card>
        <Card title={tr().analytics.kpiDist}>
          {list.length === 0 ? <EmptyState icon={<IconChart size={26} />} title={tr().analytics.noKpi} className="py-8" /> : (
            <KpiHistogram values={list.map((k) => k.totalKpi)} />
          )}
        </Card>
      </div>
    </>
  );
}

const KPI_BUCKET_EDGES = [0, 60, 70, 80, 90, 100, 1000];
const KPI_BUCKET_LABELS = ["<60", "60–70", "70–80", "80–90", "90–100", "100+"];

function KpiHistogram({ values }: { values: number[] }) {
  const counts = histogram(values, KPI_BUCKET_EDGES);
  return (
    <BarList
      label={tr().analytics.kpiDist}
      color="var(--chart-1)"
      rows={KPI_BUCKET_LABELS.map((label, i) => ({ key: label, label, value: counts[i] }))}
    />
  );
}

function WorkspaceTrend() {
  const { workspaceId } = useWorkspace();
  const ms = useMemo(() => Array.from({ length: 6 }, (_, i) => monthKey(new Date(new Date().getFullYear(), new Date().getMonth() - (5 - i), 1))), []);
  const taskRes = useQueries({ queries: ms.map((m) => ({ queryKey: qk.stats(workspaceId, "ws-trend", { m }), queryFn: () => getWorkspaceTaskStatistics(workspaceId, { month: m }) })) });
  const attRes = useQueries({ queries: ms.map((m) => ({ queryKey: qk.attStats(workspaceId, { m, trend: true }), queryFn: () => getWorkspaceAttendanceStatistics(workspaceId, { month: m }) })) });
  if (taskRes.some((r) => r.isLoading) || attRes.some((r) => r.isLoading)) return <Skeleton className="h-40" />;
  const labels = ms.map((m) => shortMonth(m));
  return (
    <div className="grid grid-cols-2 gap-5 max-lg:grid-cols-1">
      <LineChart
        title={tr().analytics.tasksByMonth}
        labels={labels}
        series={[
          { key: "total", label: tr().analytics.totalTasks, color: "var(--chart-1)", points: taskRes.map((r) => r.data?.totals?.totalTasks ?? 0) },
          { key: "done", label: tr().analytics.done, color: "var(--chart-2)", points: taskRes.map((r) => r.data?.totals?.done ?? 0) },
        ]}
      />
      <LineChart
        title={tr().analytics.hoursByMonth}
        unit="h"
        labels={labels}
        series={[{ key: "hours", label: tr().analytics.hours, color: "var(--chart-1)", points: attRes.map((r) => round1(r.data?.totals?.attendanceHours ?? 0)) }]}
      />
    </div>
  );
}

function maxima(s: KPISettingsResponse | undefined) {
  return {
    progress: s?.progressWeight ?? 35,
    quality: s?.qualityWeight ?? 30,
    punctuality: s?.punctualityWeight ?? 15,
    attitude: s?.attitudeWeight ?? 5,
    initiative: s?.initiativeWeight ?? 5,
    customer: s?.customerWeight ?? 10,
  };
}

function MembersTab({ month }: { month: string }) {
  const { workspaceId, can } = useWorkspace();
  const kpi = useKpi(workspaceId, month);
  const settings = useKpiSettings(workspaceId, can("kpi.settings"));
  const [sel, setSel] = useState<string | null>(null);
  const [bulk, setBulk] = useState(false);
  const list = [...(kpi.data ?? [])].sort((a, b) => b.totalKpi - a.totalKpi);
  const m = maxima(settings.data);

  return (
    <>
      <div className="flex items-center justify-between">
        <p className="text-[12.5px] text-ink-muted">{tr().analytics.teamHeader(list.length, monthLabel(month))}</p>
        {can("performance.manage") && <Button size="sm" variant="primary" disabled={list.length === 0} onClick={() => setBulk(true)}><IconDownload size={13} /> {tr().kpiSheet.bulk}</Button>}
      </div>
      <div className="overflow-hidden rounded-lg border border-line bg-surface">
        <table className="w-full text-[13px]">
          <thead className="text-left text-[11px] font-medium uppercase tracking-wide text-ink-faint">
            <tr className="h-thead border-b border-line">
              <th className="w-9 px-2 text-center">#</th>
              <th className="px-2">{tr().analytics.members}</th>
              <th className="px-2 text-right">{tr().analytics.progress}</th>
              <th className="px-2 text-right">{tr().analytics.quality}</th>
              <th className="px-2 text-right">{tr().analytics.punctuality}</th>
              <th className="px-2 text-right">{tr().analytics.attitude}</th>
              <th className="px-2 text-right">{tr().analytics.initiative}</th>
              <th className="px-2 text-right">{tr().analytics.customer}</th>
              <th className="px-3 text-right">{tr().analytics.totalKpi}</th>
              <th className="w-16" />
            </tr>
          </thead>
          <tbody>
            {kpi.isLoading && <tr><td colSpan={10} className="p-4"><Skeleton className="h-24" /></td></tr>}
            {!kpi.isLoading && list.length === 0 && (
              <tr><td colSpan={10}><EmptyState icon={<IconChart size={26} />} title={tr().analytics.noKpiPeriod} className="py-10" /></td></tr>
            )}
            {list.map((k, i) => (
              <tr key={k.memberId} className="h-14 border-b border-line-row last:border-b-0 hover:bg-row-hover">
                <td className="px-2 text-center font-mono text-[11.5px] text-ink-faint">{i + 1}</td>
                <td className="px-2">
                  <Link href={`/analytics/members/${k.memberId}?month=${month}`} className="flex items-center gap-2 hover:text-accent-ink">
                    <Avatar person={{ id: k.memberId, name: k.memberName, avatar: k.memberAvatar }} /><span className="truncate font-medium text-ink">{k.memberName}</span>
                  </Link>
                </td>
                <td className="px-2 text-right font-mono text-ink-2">{round1(k.progress.kpi)}<span className="text-ink-faint">/{round1(m.progress)}</span></td>
                <td className="px-2 text-right font-mono text-ink-2">{round1(k.quality.kpi)}<span className="text-ink-faint">/{round1(m.quality)}</span></td>
                <td className="px-2 text-right font-mono text-ink-2">{round1(k.punctuality.kpi)}<span className="text-ink-faint">/{round1(m.punctuality)}</span></td>
                <td className="px-2 text-right font-mono text-ink-2">{round1(k.attitude.kpi)}<span className="text-ink-faint">/{round1(m.attitude)}</span></td>
                <td className="px-2 text-right font-mono text-ink-2">{round1(k.initiative.kpi)}<span className="text-ink-faint">/{round1(m.initiative)}</span></td>
                <td className="px-2 text-right font-mono text-ink-2">{round1(k.customer.kpi)}<span className="text-ink-faint">/{round1(m.customer)}</span></td>
                <td className={`px-3 text-right font-mono text-[14px] font-bold ${kpiToneClass(k.totalKpi)}`}>{round1(k.totalKpi)}%{k.adjustedKpi !== undefined && k.adjustedKpi !== null && <span className="block text-[11px] font-normal text-ink-muted">→ {round1(k.adjustedKpi)}%</span>}</td>
                <td className="px-2 text-right"><Button size="sm" variant="ghost" onClick={() => setSel(k.memberId)}>{tr().analytics.kpiSlip}</Button></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {bulk && <KpiAdjustModal month={month} onClose={() => setBulk(false)} />}
      {sel && <KpiSheetModal memberId={sel} month={month} onClose={() => setSel(null)} />}
    </>
  );
}

function ProjectsTab({ month }: { month: string }) {
  const { workspaceId, projects } = useWorkspace();
  const res = useQueries({ queries: projects.map((p) => ({ queryKey: qk.stats(workspaceId, "project", { p: p.id, month }), queryFn: () => getWorkspaceTaskStatistics(workspaceId, { projectId: p.id, month }) })) });
  return (
    <>
      {projects.length === 0 && <EmptyState title={tr().analytics.noProjects} className="py-10" />}
      {projects.map((p, i) => {
        const t = res[i]?.data?.totals;
        return (
          <Card key={p.id} title={p.name}>
            {res[i]?.isLoading ? <Skeleton className="h-10" /> : !t || t.totalTasks === 0 ? <p className="text-[13px] text-ink-muted">{tr().analytics.noTasksPeriod}</p> : (
              <div className="flex flex-col gap-3">
                <p className="flex flex-wrap gap-x-6 text-[12.5px] text-ink-muted"><span><span className="mr-1.5 inline-block size-2 rounded-[2px]" style={{ background: projectColor(p.id) }} />{tr().analytics.total} <b className="font-mono text-ink">{t.totalTasks}</b></span><span>{tr().analytics.overdue} <b className={`font-mono ${t.totalOverdue ? "text-danger" : "text-ink"}`}>{t.totalOverdue}</b></span><span>{tr().analytics.estHours} <b className="font-mono text-ink">{round1(t.totalEstimation)}h</b></span></p>
                <StackedBar label={tr().analytics.statusOf(p.name)} segments={statusSegments(t)} height={10} />
              </div>
            )}
          </Card>
        );
      })}
    </>
  );
}

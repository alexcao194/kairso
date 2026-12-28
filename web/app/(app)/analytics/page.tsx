"use client";

import { useState } from "react";
import Link from "next/link";
import { useQueries } from "@tanstack/react-query";
import { getWorkspaceTaskStatistics } from "@/lib/api/endpoints";
import type { KPIMemberResponse, KPISettingsResponse } from "@/lib/api/schema";
import { qk } from "@/lib/query/keys";
import { monthKey, projectColor, recentMonths, round1 } from "@/lib/domain/format";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { useUrlState } from "@/lib/hooks/useUrlState";
import { useKpi, useKpiSettings, useMyKpi } from "@/lib/hooks/performance";
import { useMyTaskStats } from "@/lib/hooks/stats";
import { KpiAdjustModal } from "@/components/kpi/KpiAdjustModal";
import { KpiSheetModal, KpiSheetsTab, kpiToneClass, monthLabel } from "@/components/kpi/KpiSheet";
import { TopBar, TopBarSpacer } from "@/components/shell/TopBar";
import { Breadcrumb } from "@/components/shell/Breadcrumb";
import { Tabs } from "@/components/ui/Tabs";
import { Avatar } from "@/components/ui/Avatar";
import { Button } from "@/components/ui/Button";
import { Select } from "@/components/ui/form";
import { EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { MonthDashboard } from "@/components/dashboard/MonthDashboard";
import { MetricStrip } from "@/components/kairso/MetricStrip";
import { BarList } from "@/components/charts/BarList";
import { StackedBar } from "@/components/charts/StackedBar";
import { statusSegments } from "@/components/charts/statusSegments";
import { prioritySegments } from "@/components/charts/prioritySegments";
import { histogram, workloadBalance } from "@/lib/domain/analytics";
import { IconChart, IconDownload } from "@/components/icons";
import { tr } from "@/lib/i18n";
import { monthKeyTitle } from "@/lib/domain/format";


export default function AnalyticsPage() {
  const { can, kpiOn } = useWorkspace();
  const canViewTeam = can("attendance.view_all");
  const [tab, setTab] = useUrlState("tab", canViewTeam ? "workspace" : "mine");
  const [month, setMonth] = useUrlState("month", monthKey(new Date()));
  const [sheet, setSheet] = useUrlState("sheet");
  const tabs = [
    ...(canViewTeam
      ? [{ value: "workspace", label: tr().system.words.workspace }, ...(kpiOn ? [{ value: "members", label: tr().analytics.members }] : []), { value: "projects", label: tr().analytics.projects }]
      : [{ value: "mine", label: tr().analytics.mine }]),
    ...(kpiOn ? [{ value: "sheets", label: tr().kpiSheet.tab }] : []),
  ];
  const t = tabs.some((x) => x.value === tab) ? tab : tabs[0].value;
  return (
    <>
      <TopBar><Breadcrumb items={[{ label: tr().analytics.title }]} /><TopBarSpacer />
        <Select small aria-label={tr().analytics.month} className="w-40" value={month} onChange={(e) => setMonth(e.target.value)}>{recentMonths(12).map((m) => <option key={m} value={m}>{monthKeyTitle(m)}</option>)}</Select>
      </TopBar>
      <Tabs label={tr().analytics.title} value={t} onChange={setTab} className="px-5 max-sm:px-4" tabs={tabs} />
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
  <section className="py-2"><h2 className="mb-3 text-[14px] font-semibold">{title}</h2>{children}</section>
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
  const { workspaceId, kpiOn } = useWorkspace();
  const kpi = useMyKpi(workspaceId, month, kpiOn);
  const stats = useMyTaskStats(workspaceId, { month });
  return (
    <>
      {!kpiOn ? null : kpi.isLoading ? <Skeleton className="h-[58px]" /> : kpi.isError ? <ErrorState error={kpi.error} onRetry={() => kpi.refetch()} /> : kpi.data && <KpiBreakdown k={kpi.data} />}
      {kpiOn && kpi.data && (
        <div><Link href={`/analytics/members/${kpi.data.memberId}?month=${month}`} className="text-[13px] font-medium text-accent-ink hover:underline">{tr().analytics.details}</Link></div>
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
  const { kpiOn } = useWorkspace();
  return (
    <>
      <MonthDashboard params={{ month }} />
      {kpiOn && <TeamKpi month={month} />}
    </>
  );
}

function TeamKpi({ month }: { month: string }) {
  const { workspaceId } = useWorkspace();
  const kpi = useKpi(workspaceId, month);
  const list = [...(kpi.data ?? [])].sort((a, b) => b.totalKpi - a.totalKpi);
  const kpiRows = list.map((k) => ({ key: k.memberId, label: k.memberName, value: round1(k.totalKpi) }));
  const kpiBalance = kpiRows.length > 1 ? workloadBalance(kpiRows) : null;
  return (
    <div className="grid grid-cols-2 gap-5 max-lg:grid-cols-1">
      <Card title={tr().analytics.kpiByMember}>
        {kpi.isLoading ? <Skeleton className="h-40" /> : kpi.isError ? <ErrorState error={kpi.error} onRetry={() => kpi.refetch()} /> : list.length === 0 ? <EmptyState icon={<IconChart size={26} />} title={tr().analytics.noKpi} className="py-8" /> : (
          <div className="flex flex-col gap-3">
            <BarList label={tr().analytics.totalKpiByMember} unit="%" rows={kpiRows} />
            {kpiBalance && (
              <p className="border-t border-line pt-2 text-[13px] text-ink-muted">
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
        <p className="text-[13px] text-ink-muted">{tr().analytics.teamHeader(list.length, monthLabel(month))}</p>
        {can("performance.manage") && <Button size="sm" variant="primary" disabled={list.length === 0} onClick={() => setBulk(true)}><IconDownload size={13} /> {tr().kpiSheet.bulk}</Button>}
      </div>
      <div className="overflow-hidden bleed border-t border-line">
        <table className="w-full text-[14px]">
          <thead className="text-left text-[12px] font-medium text-ink-faint">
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
                <td className="px-2 text-center tabular-nums text-[12.5px] text-ink-faint">{i + 1}</td>
                <td className="px-2">
                  <Link href={`/analytics/members/${k.memberId}?month=${month}`} className="flex items-center gap-2 hover:text-accent-ink">
                    <Avatar person={{ id: k.memberId, name: k.memberName, avatar: k.memberAvatar }} /><span className="truncate font-medium text-ink">{k.memberName}</span>
                  </Link>
                </td>
                <td className="px-2 text-right tabular-nums text-ink-2">{round1(k.progress.kpi)}<span className="text-ink-faint">/{round1(m.progress)}</span></td>
                <td className="px-2 text-right tabular-nums text-ink-2">{round1(k.quality.kpi)}<span className="text-ink-faint">/{round1(m.quality)}</span></td>
                <td className="px-2 text-right tabular-nums text-ink-2">{round1(k.punctuality.kpi)}<span className="text-ink-faint">/{round1(m.punctuality)}</span></td>
                <td className="px-2 text-right tabular-nums text-ink-2">{round1(k.attitude.kpi)}<span className="text-ink-faint">/{round1(m.attitude)}</span></td>
                <td className="px-2 text-right tabular-nums text-ink-2">{round1(k.initiative.kpi)}<span className="text-ink-faint">/{round1(m.initiative)}</span></td>
                <td className="px-2 text-right tabular-nums text-ink-2">{round1(k.customer.kpi)}<span className="text-ink-faint">/{round1(m.customer)}</span></td>
                <td className={`px-3 text-right tabular-nums text-[15px] font-bold ${kpiToneClass(k.totalKpi)}`}>{round1(k.totalKpi)}%{k.adjustedKpi !== undefined && k.adjustedKpi !== null && <span className="block text-[12px] font-normal text-ink-muted">→ {round1(k.adjustedKpi)}%</span>}</td>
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
            {res[i]?.isLoading ? <Skeleton className="h-10" /> : !t || t.totalTasks === 0 ? <p className="text-[14px] text-ink-muted">{tr().analytics.noTasksPeriod}</p> : (
              <div className="flex flex-col gap-3">
                <p className="flex flex-wrap gap-x-6 text-[13px] text-ink-muted"><span><span className="mr-1.5 inline-block size-2 rounded-[2px]" style={{ background: projectColor(p.id) }} />{tr().analytics.total} <b className="tabular-nums text-ink">{t.totalTasks}</b></span><span>{tr().analytics.overdue} <b className={`tabular-nums ${t.totalOverdue ? "text-danger" : "text-ink"}`}>{t.totalOverdue}</b></span><span>{tr().analytics.estHours} <b className="tabular-nums text-ink">{round1(t.totalEstimation)}h</b></span></p>
                <StackedBar label={tr().analytics.statusOf(p.name)} segments={statusSegments(t)} height={10} />
              </div>
            )}
          </Card>
        );
      })}
    </>
  );
}

"use client";

import { useQuery } from "@tanstack/react-query";
import { getAdminOverview } from "@/lib/api/endpoints";
import { qk } from "@/lib/query/keys";
import { fmtBytes, fmtDayMonth } from "@/lib/domain/format";
import { useT } from "@/lib/i18n";
import { LineChart } from "@/components/charts/LineChart";
import { ErrorState, Skeleton } from "@/components/ui/feedback";
import { Card, Stat } from "./shared";

export function AdminOverview() {
  const t = useT().instanceAdmin;
  const q = useQuery({ queryKey: qk.admin("overview"), queryFn: () => getAdminOverview(), refetchInterval: 60_000 });

  if (q.error) return <ErrorState error={q.error} onRetry={() => q.refetch()} />;
  if (!q.data) {
    return (
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {Array.from({ length: 8 }, (_, i) => <Skeleton key={i} className="h-[92px]" />)}
      </div>
    );
  }
  const d = q.data;
  const labels = d.growth.map((g) => fmtDayMonth(g.week));
  const nf = (n: number) => n.toLocaleString();

  return (
    <div className="flex flex-col gap-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Stat label={t.users} value={nf(d.users)} sub={t.usersSub(d.disabledUsers, d.admins)} />
        <Stat label={t.active7d} value={nf(d.active7d)} sub={t.active30d(d.active30d)} />
        <Stat label={t.workspaces} value={nf(d.workspaces)} sub={t.workspacesSub(d.disabledWorkspaces)} />
        <Stat label={t.projects} value={nf(d.projects)} />
        <Stat label={t.tasks} value={nf(d.tasks)} sub={t.tasksSub(d.tasks7d)} />
        <Stat label={t.storage} value={fmtBytes(d.storageBytes)} />
        <Stat label={t.apiKeys} value={nf(d.apiKeys)} />
        <Stat
          label={t.webhooks24h}
          value={nf(d.webhookTotal24h)}
          sub={t.webhooksSub(d.webhookFailed24h)}
          tone={d.webhookFailed24h ? "danger" : undefined}
        />
      </div>
      <div className="grid gap-4 lg:grid-cols-2">
        <Card title={t.growth}>
          <LineChart
            title={t.growth}
            labels={labels}
            series={[
              { key: "users", label: t.growthUsers, color: "var(--chart-1)", points: d.growth.map((g) => g.users) },
              { key: "workspaces", label: t.growthWorkspaces, color: "var(--chart-2)", points: d.growth.map((g) => g.workspaces) },
            ]}
          />
        </Card>
        <Card title={t.growthTasks}>
          <LineChart
            title={t.growthTasks}
            labels={labels}
            series={[{ key: "tasks", label: t.growthTasks, color: "var(--chart-st-doing)", points: d.growth.map((g) => g.tasks) }]}
          />
        </Card>
      </div>
    </div>
  );
}

"use client";

import { useQuery } from "@tanstack/react-query";
import { getAdminFleet } from "@/lib/api/endpoints";
import type { FleetCount } from "@/lib/api/schema";
import { qk } from "@/lib/query/keys";
import { fmtDayMonth } from "@/lib/domain/format";
import { useT } from "@/lib/i18n";
import { LineChart } from "@/components/charts/LineChart";
import { EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { Card, Stat } from "./shared";

/** Kairso servers that sent the daily anonymous ping. Only on the project's own collector. */
export function AdminFleet() {
  const t = useT().instanceAdmin;
  const q = useQuery({ queryKey: qk.admin("fleet"), queryFn: () => getAdminFleet(), refetchInterval: 5 * 60_000 });

  if (q.error) return <ErrorState error={q.error} onRetry={() => q.refetch()} />;
  if (!q.data) {
    return (
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {Array.from({ length: 4 }, (_, i) => <Skeleton key={i} className="h-[92px]" />)}
      </div>
    );
  }
  const d = q.data;
  const nf = (n: number) => n.toLocaleString();

  return (
    <div className="flex flex-col gap-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Stat label={t.fleetActive1d} value={nf(d.active1d)} />
        <Stat label={t.fleetActive7d} value={nf(d.active7d)} />
        <Stat label={t.fleetActive30d} value={nf(d.active30d)} sub={t.fleetNetworks(d.networks30d)} />
        <Stat label={t.fleetVerified} value={nf(d.verified30d)} sub={t.fleetVerifiedSub} />
      </div>
      {d.registeredTotal === 0 ? (
        <EmptyState title={t.fleetEmpty} />
      ) : (
        <>
          <Card title={t.fleetDaily}>
            <LineChart
              title={t.fleetDaily}
              labels={d.daily.map((p) => fmtDayMonth(p.label))}
              series={[{ key: "instances", label: t.tabFleet, color: "var(--chart-1)", points: d.daily.map((p) => p.instances) }]}
            />
          </Card>
          <div className="grid gap-4 lg:grid-cols-2">
            <Card title={t.fleetVersions}><Bars items={d.versions} /></Card>
            <Card title={t.fleetSizes}><Bars items={d.sizes} /></Card>
          </div>
        </>
      )}
      <p className="text-[13px] text-ink-faint">
        {t.fleetNote} {t.fleetRegistered(d.registeredTotal)}.
      </p>
    </div>
  );
}

function Bars({ items }: { items: FleetCount[] }) {
  const max = Math.max(1, ...items.map((i) => i.instances));
  return (
    <ul className="flex flex-col gap-2">
      {items.map((i) => (
        <li key={i.label} className="grid grid-cols-[96px_1fr_40px] items-center gap-3 text-[14px]">
          <span className="truncate tabular-nums text-ink-muted">{i.label}</span>
          <span className="h-2 rounded-full bg-surface-sunken">
            <span className="block h-full rounded-full bg-accent" style={{ width: `${(i.instances / max) * 100}%` }} />
          </span>
          <span className="text-right tabular-nums text-ink">{i.instances}</span>
        </li>
      ))}
    </ul>
  );
}

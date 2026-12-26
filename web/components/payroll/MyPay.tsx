"use client";

import { round1 } from "@/lib/domain/format";
import { formatNumber } from "@/lib/domain/money";
import { useMyPay } from "@/lib/hooks/payroll";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { monthLabel } from "@/components/kpi/KpiSheet";
import { EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { IconWallet } from "@/components/icons";
import { AmountsToggle, useAmounts } from "./amounts";
import { useT } from "@/lib/i18n";

/** The caller's own pay of a month, with how it was worked out. */
export function MyPay({ month }: { month: string }) {
  const { workspaceId } = useWorkspace();
  const t = useT().payroll;
  const { shown, toggle, money } = useAmounts();
  const q = useMyPay(workspaceId, month);
  if (q.isLoading) return <Skeleton className="h-64" />;
  if (q.isError) return <ErrorState error={q.error} onRetry={() => q.refetch()} />;
  if (!q.data) return null;
  const { pay, settings: s } = q.data;
  const kpi = String(round1(pay.kpi));
  const steps = [
    { label: t.step1, how: t.step1How(formatNumber(pay.hours, 1), money(pay.salary ?? 0), formatNumber(s.standardHours, 1)), value: pay.hourlyPay },
    { label: t.step2, how: t.step2How(kpi, formatNumber(s.standardKpi, 1)), value: pay.gross },
    { label: t.step3, how: t.step3How(formatNumber(s.taxPercent, 2)), value: pay.gross !== undefined && pay.gross !== null && pay.net !== undefined && pay.net !== null ? pay.net - pay.gross : undefined },
  ];
  return (
    <section aria-labelledby="my-pay">
      <div className="border-b border-line px-0 py-4">
        <h2 id="my-pay" className="text-[14px] font-medium text-ink-muted">{t.myPay(monthLabel(month))}</h2>
        {pay.salary ? (
          <>
            <div className="mt-0.5 flex items-center gap-3">
              <p className="text-[32px] font-bold leading-tight tabular-nums text-ink">{money(pay.net ?? 0)}</p>
              <AmountsToggle shown={shown} onToggle={toggle} />
            </div>
            <p className="mt-1 text-[13px] text-ink-muted">{t.salary} {money(pay.salary)}{pay.salaryFrom && `, ${t.since(monthLabel(pay.salaryFrom))}`}</p>
          </>
        ) : (
          <EmptyState icon={<IconWallet size={26} />} title={t.noSalary} description={t.noSalaryMine} className="py-6" />
        )}
      </div>
      {!!pay.salary && (
        <dl>
          {steps.map((x) => (
            <div key={x.label} className="flex items-center justify-between gap-4 border-b border-line-row px-0 py-2.5">
              <dt className="min-w-0"><span className="block text-[14px] text-ink">{x.label}</span><span className="block tabular-nums text-[13px] text-ink-muted">{x.how}</span></dt>
              <dd className="shrink-0 tabular-nums text-[14px] text-ink">{money(x.value ?? 0)}</dd>
            </div>
          ))}
        </dl>
      )}
      <p className="px-0 py-2.5 text-[13px] text-ink-muted">
        {pay.kpiAdjusted && <span>{t.kpiAdjusted(String(round1(pay.realKpi)))}. </span>}
        {pay.kpiClosed ? t.kpiClosed : t.provisional}
      </p>
    </section>
  );
}

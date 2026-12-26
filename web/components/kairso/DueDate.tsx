import type { TaskStatus } from "@/lib/api/schema";
import { fmtDayMonth } from "@/lib/domain/format";
import { isDueToday, isOverdue, localDateKey } from "@/lib/domain/task";
import { tr } from "@/lib/i18n";

export function DueDate({ date, status }: { date?: string; status?: TaskStatus }) {
  if (!date) return <span className="tabular-nums text-[13px] text-ink-disabled">—</span>;
  const overdue = isOverdue({ endDate: date, status });
  const today = isDueToday({ endDate: date, status });
  const lateDays = overdue ? Math.round((Date.parse(localDateKey()) - Date.parse(localDateKey(new Date(date)))) / 86_400_000) : 0;
  return (
    <span
      className={`whitespace-nowrap tabular-nums text-[13px] ${overdue ? "font-semibold text-danger" : today ? "font-medium text-ink" : "text-ink-muted"}`}
      title={overdue ? tr().ui.overdue : undefined}
    >
      {today ? tr().ui.today : fmtDayMonth(date)}
      {overdue && <>, {tr().ui.lateDays(lateDays)}</>}
    </span>
  );
}

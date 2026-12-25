"use client";

import { monthKey, monthKeyTitle, recentMonths } from "@/lib/domain/format";
import { IconButton } from "@/components/ui/Button";
import { Select } from "@/components/ui/form";
import { IconChevronLeft, IconChevronRight } from "@/components/icons";
import { tr } from "@/lib/i18n";

/** Month picker with steps back and forward; never past the current month. */
export function MonthNav({ month, onChange, months = 24 }: { month: string; onChange: (m: string) => void; months?: number }) {
  const t = tr().calPage;
  const list = recentMonths(months);
  const all = list.includes(month) ? list : [...list, month].sort().reverse();
  const step = (n: number) => {
    const [y, m] = month.split("-").map(Number);
    onChange(monthKey(new Date(y, m - 1 + n, 1)));
  };
  return (
    <div className="flex items-center gap-1">
      <IconButton label={t.prevMonth} size="sm" onClick={() => step(-1)}><IconChevronLeft size={14} /></IconButton>
      <Select small aria-label={t.pickMonth} className="w-40" value={month} onChange={(e) => onChange(e.target.value)}>
        {all.map((m) => <option key={m} value={m}>{monthKeyTitle(m)}</option>)}
      </Select>
      <IconButton label={t.nextMonth} size="sm" disabled={month >= monthKey(new Date())} onClick={() => step(1)}><IconChevronRight size={14} /></IconButton>
    </div>
  );
}

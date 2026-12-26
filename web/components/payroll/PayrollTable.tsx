"use client";

import { useState } from "react";
import type { PayrollRowResponse, PayrollSettingsResponse } from "@/lib/api/schema";
import { monthKey, monthKeyTitle, round1 } from "@/lib/domain/format";
import { formatNumber, parseDecimal } from "@/lib/domain/money";
import { exportPayroll, useMemberBankAccounts, usePayroll, usePayrollMutations, useSalaries } from "@/lib/hooks/payroll";
import { useToast } from "@/lib/toast/ToastProvider";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { MetricStrip } from "@/components/kairso/MetricStrip";
import { monthLabel } from "@/components/kpi/KpiSheet";
import { Avatar } from "@/components/ui/Avatar";
import { Button, IconButton } from "@/components/ui/Button";
import { useConfirm } from "@/components/ui/Confirm";
import { EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { Field, Input, Select } from "@/components/ui/form";
import { Modal } from "@/components/ui/Modal";
import { IconAlert, IconDownload, IconEdit, IconLock, IconSettings, IconTrash, IconUsers } from "@/components/icons";
import { useT } from "@/lib/i18n";
import { AccountLine } from "./BankAccounts";
import { AmountsToggle, HIDDEN, useAmounts, vnd } from "./amounts";

const digits = (s: string) => Number(s.replace(/\D/g, "") || 0);

/** Months a salary may start from: a year back to three months ahead, plus the month in view. */
function startMonths(month: string): string[] {
  const now = new Date();
  const list = Array.from({ length: 16 }, (_, i) => monthKey(new Date(now.getFullYear(), now.getMonth() + 3 - i, 1)));
  return list.includes(month) ? list : [...list, month].sort().reverse();
}

/** Everyone's pay of a month (payroll.manage only): salaries, notes, settings and the Excel export. */
export function PayrollTable({ month }: { month: string }) {
  const { workspaceId } = useWorkspace();
  const t = useT().payroll;
  const { real } = useT().kpiSheet;
  const { shown, toggle: toggleAmounts, money } = useAmounts();
  const q = usePayroll(workspaceId, month);
  const { setNote } = usePayrollMutations(workspaceId);
  const toast = useToast();
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [open, setOpen] = useState<string | null>(null);
  const [settings, setSettings] = useState(false);
  const [exporting, setExporting] = useState(false);

  if (q.isLoading) return <Skeleton className="h-96" />;
  if (q.isError) return <ErrorState error={q.error} onRetry={() => q.refetch()} />;
  if (!q.data) return null;
  const { rows, totals, settings: s } = q.data;
  const chosen = rows.filter((r) => picked.has(r.memberId));
  const sel = rows.find((r) => r.memberId === open);

  const download = async () => {
    setExporting(true);
    try {
      await exportPayroll(workspaceId, month, chosen.length ? chosen.map((r) => r.memberId) : undefined);
    } catch (e) {
      toast.error(e);
    } finally {
      setExporting(false);
    }
  };
  const toggle = (id: string) => setPicked((p) => {
    const n = new Set(p);
    if (!n.delete(id)) n.add(id);
    return n;
  });
  const cell = "px-2 text-right tabular-nums";

  return (
    <div className={`flex flex-col gap-4 ${q.isPlaceholderData ? "opacity-60" : ""}`}>
      <div className="flex flex-wrap items-center gap-2">
        <p className="flex min-w-0 flex-1 items-center gap-1.5 text-[13px] max-sm:basis-full text-ink-muted"><IconLock size={13} className="shrink-0" /> {t.confidential}</p>
        <AmountsToggle shown={shown} onToggle={toggleAmounts} />
        <Button size="sm" onClick={() => setSettings(true)}><IconSettings size={13} /> {t.settings}</Button>
        <Button size="sm" variant="primary" loading={exporting} disabled={rows.length === 0} onClick={download}><IconDownload size={13} /> {chosen.length ? t.exportSome(chosen.length) : t.export}</Button>
      </div>
      <MetricStrip metrics={[
        { label: t.totalNet, value: money(totals.net), hue: "green" },
        { label: t.totalGross, value: money(totals.gross), hue: "blue" },
        { label: t.totalTax, value: money(totals.tax), hue: "violet" },
        { label: t.totalHours, value: `${formatNumber(totals.hours, 1)}h`, hue: "orange" },
        { label: t.people, value: `${totals.withSalary}/${totals.members}`, hue: "cyan" },
        { label: t.noBank, value: totals.withoutBank, tone: totals.withoutBank ? "danger" : "default", hue: "rose" },
      ]} />
      <div className="overflow-x-auto bleed border-t border-line">
        <table className="w-full min-w-[1120px] text-[14px]">
          <thead className="text-left text-[12px] font-medium text-ink-faint">
            <tr className="h-thead border-b border-line">
              <th className="w-10 pl-3"><input type="checkbox" aria-label={t.selectAll} className="size-4 accent-[var(--accent)]" checked={rows.length > 0 && chosen.length === rows.length} onChange={(e) => setPicked(new Set(e.target.checked ? rows.map((r) => r.memberId) : []))} /></th>
              <th className="px-2">{t.member}</th>
              <th className="px-2 text-right">{t.hours}</th>
              <th className="px-2 text-right">{t.salary}</th>
              <th className="px-2 text-right">{t.kpi}</th>
              <th className="px-2 text-right">{t.hourlyPay}</th>
              <th className="px-2 text-right">{t.gross}</th>
              <th className="px-2 text-right">{t.net}</th>
              <th className="px-3">{t.bank}</th>
              <th className="w-52 px-2">{t.note}</th>
            </tr>
          </thead>
          <tbody>
            {rows.length === 0 && <tr><td colSpan={10}><EmptyState icon={<IconUsers size={26} />} title={t.empty} className="py-10" /></td></tr>}
            {rows.map((r) => (
              <tr key={r.memberId} className="h-12 border-b border-line-row hover:bg-row-hover">
                <td className="pl-3"><input type="checkbox" aria-label={t.selectOne(r.memberName)} className="size-4 accent-[var(--accent)]" checked={picked.has(r.memberId)} onChange={() => toggle(r.memberId)} /></td>
                <td className="px-2"><span className="flex items-center gap-2"><Avatar link person={{ id: r.memberId, name: r.memberName, avatar: r.memberAvatar }} /><span className="truncate font-medium text-ink">{r.memberName}</span></span></td>
                <td className={`${cell} text-ink-2`}>{formatNumber(r.hours, 1)}</td>
                <td className={cell}>
                  <button type="button" onClick={() => setOpen(r.memberId)} title={t.editSalary(r.memberName)} aria-label={t.editSalary(r.memberName)} className={`inline-flex h-ctl-sm items-center gap-1.5 rounded-md px-1.5 hover:bg-hover ${r.salary ? "text-ink" : "font-sans text-accent-ink"}`}>
                    {r.salary ? money(r.salary) : t.setSalary}<IconEdit size={12} className="text-ink-faint" />
                  </button>
                </td>
                <td className={`${cell} text-ink`} title={r.kpiAdjusted ? t.kpiAdjusted(String(round1(r.realKpi))) : r.kpiClosed ? t.kpiClosed : t.kpiOpen}>
                  {formatNumber(r.kpi, 1)}%
                  {r.kpiAdjusted && <span className="block text-[12px] text-ink-faint">{real(formatNumber(r.realKpi, 1))}</span>}
                </td>
                <td className={`${cell} text-ink-2`}>{r.salary ? money(r.hourlyPay ?? 0) : "—"}</td>
                <td className={`${cell} text-ink-2`}>{r.salary ? money(r.gross ?? 0) : "—"}</td>
                <td className={`${cell} font-bold text-ink`}>{r.salary ? money(r.net ?? 0) : "—"}</td>
                <td className="max-w-[210px] px-3 text-[13px]">
                  {r.bank
                    ? <><span className="block truncate text-ink">{r.bank.bankName} <span className="tabular-nums">{r.bank.accountNumber}</span></span><span className="block truncate text-ink-muted">{r.bank.accountHolder}</span></>
                    : <span className="inline-flex items-center gap-1 text-warning"><IconAlert size={12} /> {t.noBank}</span>}
                </td>
                <td className="px-2"><Note key={`${month}|${r.note}`} row={r} onSave={(note) => setNote.mutate({ memberId: r.memberId, month, note }, { onError: (e) => toast.error(e) })} /></td>
              </tr>
            ))}
          </tbody>
          {rows.length > 0 && (
            <tfoot>
              <tr className="h-11 bg-hover font-semibold">
                <td /><td className="px-2">{t.total}</td>
                <td className={cell}>{formatNumber(totals.hours, 1)}</td><td /><td />
                <td className={cell}>{money(totals.hourlyPay)}</td><td className={cell}>{money(totals.gross)}</td><td className={cell}>{money(totals.net)}</td><td /><td />
              </tr>
            </tfoot>
          )}
        </table>
      </div>
      <p className="text-[13px] text-ink-muted">{t.formula(formatNumber(s.standardHours, 1), formatNumber(s.standardKpi, 1), formatNumber(s.taxPercent, 2))}</p>
      {sel && <MemberPayModal amountsShown={shown} row={sel} month={month} onClose={() => setOpen(null)} />}
      {settings && <SettingsModal month={month} value={s} onClose={() => setSettings(false)} />}
    </div>
  );
}

function Note({ row, onSave }: { row: PayrollRowResponse; onSave: (note: string) => void }) {
  const t = useT().payroll;
  const [v, setV] = useState(row.note);
  return <Input small aria-label={t.noteOf(row.memberName)} maxLength={500} value={v} onChange={(e) => setV(e.target.value)} onBlur={() => v.trim() !== row.note && onSave(v.trim())} onKeyDown={(e) => e.key === "Enter" && e.currentTarget.blur()} />;
}

function MemberPayModal({ amountsShown, row, month, onClose }: { amountsShown: boolean; row: PayrollRowResponse; month: string; onClose: () => void }) {
  const { workspaceId } = useWorkspace();
  const t = useT().payroll;
  const salaries = useSalaries(workspaceId, row.memberId);
  const accounts = useMemberBankAccounts(workspaceId, row.memberId);
  const { setSalary, deleteSalary } = usePayrollMutations(workspaceId);
  const toast = useToast();
  const confirm = useConfirm();
  const own = useAmounts();
  const shown = amountsShown || own.shown;
  // Until something is typed the field shows the current salary, or nothing while amounts are hidden.
  const [typed, setTyped] = useState<string | null>(null);
  const amount = typed ?? (shown && row.salary ? formatNumber(row.salary, 0) : "");
  const [from, setFrom] = useState(month);
  const save = () => setSalary.mutate({ memberId: row.memberId, fromMonth: from, amount: digits(amount) }, { onSuccess: () => (toast.success(t.saved), onClose()), onError: (e) => toast.error(e) });
  const remove = async (m: string) => {
    if (!(await confirm({ title: t.removeSalary, message: t.removeSalaryDesc(monthLabel(m)), danger: true, confirmLabel: t.remove }))) return;
    deleteSalary.mutate({ memberId: row.memberId, fromMonth: m }, { onError: (e) => toast.error(e) });
  };
  return (
    <Modal open onClose={onClose} title={t.payOf(row.memberName)} width={520}>
      <div className="flex flex-col gap-5">
        <form onSubmit={(e) => (e.preventDefault(), save())} className="flex items-start gap-3 max-sm:flex-col">
          <Field label={t.amount} className="flex-1">{(p) => <Input {...p} autoFocus inputMode="numeric" placeholder={!shown && row.salary ? HIDDEN : undefined} className="text-right tabular-nums" value={amount} onChange={(e) => { const n = digits(e.target.value); setTyped(n ? formatNumber(n, 0) : ""); }} />}</Field>
          <Field label={t.from} className="w-44" hint={t.settingsHint(monthLabel(from))}>{(p) => <Select {...p} value={from} onChange={(e) => setFrom(e.target.value)}>{startMonths(month).map((m) => <option key={m} value={m}>{monthKeyTitle(m)}</option>)}</Select>}</Field>
          <Button type="submit" variant="primary" className="mt-[22px] max-sm:mt-0" loading={setSalary.isPending} disabled={!digits(amount)}>{t.save}</Button>
        </form>
        <section>
          <div className="mb-1.5 flex items-center justify-between">
            <h3 className="text-[13px] font-semibold">{t.history}</h3>
            {!amountsShown && !!row.salary && <AmountsToggle shown={own.shown} onToggle={own.toggle} />}
          </div>
          {salaries.isLoading ? <Skeleton className="h-10" /> : (salaries.data ?? []).length === 0 ? <p className="text-[13px] text-ink-muted">{t.noSalary}</p> : (
            <ul className="border-t border-line">
              {(salaries.data ?? []).map((x) => (
                <li key={x.fromMonth} className="flex items-center gap-2 border-b border-line-row px-3 py-1.5 text-[14px] last:border-b-0">
                  <span className="flex-1 text-ink-muted">{t.since(monthLabel(x.fromMonth))}</span>
                  <span className="tabular-nums text-ink">{shown ? vnd(x.amount) : HIDDEN}</span>
                  <IconButton label={`${t.remove} ${monthLabel(x.fromMonth)}`} variant="ghost" size="sm" onClick={() => remove(x.fromMonth)}><IconTrash size={13} /></IconButton>
                </li>
              ))}
            </ul>
          )}
        </section>
        <section>
          <h3 className="mb-1.5 text-[13px] font-semibold">{t.accounts}</h3>
          {accounts.isLoading ? <Skeleton className="h-10" /> : (accounts.data ?? []).length === 0 ? <p className="text-[13px] text-ink-muted">{t.noAccounts}</p> : (
            <ul className="border-t border-line">{(accounts.data ?? []).map((a) => <li key={a.id} className="flex border-b border-line-row px-3 py-2 last:border-b-0"><AccountLine a={a} /></li>)}</ul>
          )}
        </section>
      </div>
    </Modal>
  );
}

function SettingsModal({ month, value, onClose }: { month: string; value: PayrollSettingsResponse; onClose: () => void }) {
  const { workspaceId } = useWorkspace();
  const t = useT().payroll;
  const { saveSettings } = usePayrollMutations(workspaceId);
  const toast = useToast();
  const [v, setV] = useState({ hours: String(value.standardHours), kpi: String(value.standardKpi), tax: String(value.taxPercent) });
  const n = { hours: parseDecimal(v.hours), kpi: parseDecimal(v.kpi), tax: parseDecimal(v.tax) };
  const bad = { hours: n.hours <= 0 || n.hours > 744, kpi: n.kpi <= 0 || n.kpi > 200, tax: v.tax.trim() === "" || n.tax < 0 || n.tax >= 100 };
  const save = () => {
    if (bad.hours || bad.kpi || bad.tax) return;
    saveSettings.mutate({ month, standardHours: n.hours, standardKpi: n.kpi, taxPercent: n.tax }, { onSuccess: () => (toast.success(t.saved), onClose()), onError: (e) => toast.error(e) });
  };
  return (
    <Modal open onClose={onClose} title={t.settings} description={t.settingsHint(monthLabel(month))} width={420} footer={<Button variant="primary" loading={saveSettings.isPending} disabled={bad.hours || bad.kpi || bad.tax} onClick={save}>{t.save}</Button>}>
      <form onSubmit={(e) => (e.preventDefault(), save())} className="flex flex-col gap-3">
        <Field label={t.standardHours} error={bad.hours ? t.invalid : null}>{(p) => <Input {...p} inputMode="decimal" className="tabular-nums" value={v.hours} onChange={(e) => setV({ ...v, hours: e.target.value })} />}</Field>
        <Field label={t.standardKpi} hint={t.standardKpiHint} error={bad.kpi ? t.invalid : null}>{(p) => <Input {...p} inputMode="decimal" className="tabular-nums" value={v.kpi} onChange={(e) => setV({ ...v, kpi: e.target.value })} />}</Field>
        <Field label={t.tax} error={bad.tax ? t.invalid : null}>{(p) => <Input {...p} inputMode="decimal" className="tabular-nums" value={v.tax} onChange={(e) => setV({ ...v, tax: e.target.value })} />}</Field>
        <button type="submit" className="hidden" aria-hidden="true" tabIndex={-1} />
      </form>
    </Modal>
  );
}

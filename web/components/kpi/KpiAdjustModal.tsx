"use client";

import { useMemo, useState } from "react";
import type { KPISheetResponse, SaveKPIClosingMember } from "@/lib/api/schema";
import { fmtDateTime, monthKey, round1 } from "@/lib/domain/format";
import { parseDecimal } from "@/lib/domain/money";
import { useKpiSheetsDetail, usePerformanceMutations } from "@/lib/hooks/performance";
import { useToast } from "@/lib/toast/ToastProvider";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { exportGroupKpiExcel, exportKpiPdf } from "@/lib/kpi/exportKpi";
import { Avatar } from "@/components/ui/Avatar";
import { Button, IconButton } from "@/components/ui/Button";
import { Alert, EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { Input } from "@/components/ui/form";
import { Modal } from "@/components/ui/Modal";
import { IconChart, IconDownload, IconRefresh, IconUndo } from "@/components/icons";
import { useT } from "@/lib/i18n";
import { kpiToneClass, monthLabel } from "./KpiSheet";

/** What was typed for a member. A cell left at its real figure is not in here. */
interface Draft {
  cells: Record<string, string>;
  total?: string;
  note: string;
}
const EMPTY: Draft = { cells: {}, note: "" };
const valid = (s: string) => /^\s*\d+([.,]\d+)?\s*$/.test(s) && parseDecimal(s) <= 200;

/** Real results of a sheet by criterion ("B1"). */
const realOf = (s: KPISheetResponse) => Object.fromEntries((s.groups ?? []).flatMap((g) => g.rows.map((r) => [`${g.code}${r.no}`, r.result])));

function draftOf(s: KPISheetResponse): Draft {
  if (!s.adjusted) return EMPTY;
  return {
    cells: Object.fromEntries(Object.entries(s.adjusted.results).map(([k, v]) => [k, String(round1(v))])),
    total: s.adjusted.fixedTotal === undefined || s.adjusted.fixedTotal === null ? undefined : String(round1(s.adjusted.fixedTotal)),
    note: s.adjusted.note,
  };
}

/** Edit everyone's figures before downloading their sheets. The app keeps the real ones. */
export function KpiAdjustModal({ month, onClose }: { month: string; onClose: () => void }) {
  const { workspaceId } = useWorkspace();
  const t = useT().kpiSheet;
  const q = useKpiSheetsDetail(workspaceId, month);
  return (
    <Modal open onClose={onClose} title={t.bulkTitle(monthLabel(month))} description={t.bulkHint} width={1240}>
      {q.isLoading && <Skeleton className="h-80" />}
      {q.isError && <ErrorState error={q.error} onRetry={() => q.refetch()} />}
      {q.data && (q.data.length === 0 ? <EmptyState icon={<IconChart size={26} />} title={t.unsigned} /> : <Editor key={month} month={month} sheets={q.data} />)}
    </Modal>
  );
}

function Editor({ month, sheets }: { month: string; sheets: KPISheetResponse[] }) {
  const { workspaceId } = useWorkspace();
  const dict = useT();
  const t = dict.kpiSheet;
  const a = dict.analytics;
  const { closeKpi } = usePerformanceMutations(workspaceId);
  const toast = useToast();
  const [drafts, setDrafts] = useState<Record<string, Draft>>(() => Object.fromEntries(sheets.map((s) => [s.memberId, draftOf(s)])));
  const [busy, setBusy] = useState("");
  const list = useMemo(() => [...sheets].sort((x, y) => x.memberName.localeCompare(y.memberName)), [sheets]);

  const names: Record<string, string> = { A1: a.customer, A2: a.noResponse, A3: "Claim", B1: a.progress, B2: a.quality, B3: a.initiative, C1: a.punctuality, C2: a.attitude };
  const columns = useMemo(() => {
    const seen = new Map<string, { key: string; label: string; weight: number; used: boolean }>();
    for (const s of sheets) for (const g of s.groups ?? []) for (const r of g.rows) {
      const key = `${g.code}${r.no}`;
      const c = seen.get(key) ?? { key, label: r.label, weight: r.weight, used: false };
      c.used ||= r.weight > 0 || r.result !== 0 || s.adjusted?.results[key] !== undefined;
      seen.set(key, c);
    }
    return [...seen.values()].filter((c) => c.used);
  }, [sheets]);

  const patch = (id: string, f: (d: Draft) => Draft) => setDrafts((all) => ({ ...all, [id]: f(all[id] ?? EMPTY) }));
  const setCell = (id: string, key: string, real: number, v: string) => patch(id, (d) => {
    const cells = { ...d.cells };
    if (valid(v) && parseDecimal(v) === round1(real)) delete cells[key];
    else cells[key] = v;
    return { ...d, cells };
  });
  const edited = (d: Draft) => d.total !== undefined || Object.keys(d.cells).length > 0;
  const totalOf = (s: KPISheetResponse, d: Draft) => {
    if (d.total !== undefined) return parseDecimal(d.total);
    if (Object.keys(d.cells).length === 0) return s.totalKpi;
    const real = realOf(s);
    return Object.keys(real).reduce((sum, k) => sum + (d.cells[k] === undefined ? real[k] : parseDecimal(d.cells[k])), 0);
  };
  const bad = list.some((s) => {
    const d = drafts[s.memberId] ?? EMPTY;
    return (d.total !== undefined && !valid(d.total)) || Object.values(d.cells).some((v) => !valid(v));
  });
  const count = list.filter((s) => edited(drafts[s.memberId] ?? EMPTY)).length;

  const members = (): SaveKPIClosingMember[] => list.map((s) => {
    const d = drafts[s.memberId] ?? EMPTY;
    if (!edited(d)) return { memberId: s.memberId };
    return { memberId: s.memberId, results: Object.fromEntries(Object.entries(d.cells).map(([k, v]) => [k, parseDecimal(v)])), total: d.total === undefined ? undefined : parseDecimal(d.total), note: d.note.trim() };
  });
  const run = async (kind: "save" | "xlsx" | "pdf" | "recalc") => {
    setBusy(kind);
    try {
      await closeKpi.mutateAsync({ month, members: members(), refresh: kind === "recalc" || undefined });
      if (kind === "xlsx") await exportGroupKpiExcel(workspaceId, month, true);
      if (kind === "pdf") await exportKpiPdf(workspaceId, month, undefined, true);
      toast.success(kind === "recalc" ? t.recalcOk : t.savedClosing);
    } catch (e) {
      toast.error(e);
    } finally {
      setBusy("");
    }
  };
  const box = (changed: boolean) => `text-right font-mono ${changed ? "font-semibold !border-accent !bg-accent-softer" : ""}`;

  return (
    <div className="flex flex-col gap-3">
      <p className="text-[12.5px] text-ink-muted">{month >= monthKey(new Date()) ? t.bulkRunning : t.bulkCloses}</p>
      <div className="max-h-[52vh] overflow-auto rounded-lg border border-line">
        <table className="w-full min-w-[980px] text-[13px]">
          <thead className="sticky top-0 z-10 bg-surface text-left text-[11.5px] font-medium text-ink-muted shadow-[0_1px_0_var(--line)]">
            <tr>
              <th className="px-3 py-2">{a.members}</th>
              {columns.map((c) => <th key={c.key} className="px-1.5 py-2 text-right leading-tight">{names[c.key] ?? c.label}<span className="block font-mono font-normal text-ink-faint">/{round1(c.weight)}</span></th>)}
              <th className="px-1.5 py-2 text-right">{t.total}</th>
              <th className="px-2 py-2">{t.reason}</th>
              <th className="w-9" />
            </tr>
          </thead>
          <tbody>
            {list.map((s) => {
              const d = drafts[s.memberId] ?? EMPTY;
              const real = realOf(s);
              const total = totalOf(s, d);
              const on = edited(d);
              return (
                <tr key={s.memberId} className="border-b border-line-row align-top last:border-b-0">
                  <td className="px-3 py-2">
                    <span className="flex items-center gap-2"><Avatar person={{ id: s.memberId, name: s.memberName, avatar: s.memberAvatar }} /><span className="min-w-0"><span className="block truncate font-medium text-ink">{s.memberName}</span><span className="block truncate text-[11.5px] text-ink-faint">{s.closedAt ? t.closedOn(fmtDateTime(s.closedAt), s.closedBy) : t.notClosed}</span></span></span>
                  </td>
                  {columns.map((c) => {
                    const v = d.cells[c.key];
                    return (
                      <td key={c.key} className="px-1.5 py-2 text-right">
                        <Input small inputMode="decimal" invalid={v !== undefined && !valid(v)} aria-label={t.cellOf(names[c.key] ?? c.label, s.memberName)} className={box(v !== undefined)} value={v ?? String(round1(real[c.key] ?? 0))} onChange={(e) => setCell(s.memberId, c.key, real[c.key] ?? 0, e.target.value)} />
                        {v !== undefined && <span className="block text-[11px] text-ink-faint">{t.real(String(round1(real[c.key] ?? 0)))}</span>}
                      </td>
                    );
                  })}
                  <td className="px-1.5 py-2 text-right">
                    <Input small inputMode="decimal" invalid={d.total !== undefined && !valid(d.total)} aria-label={t.cellOf(t.total, s.memberName)} className={`${box(d.total !== undefined)} !font-bold ${kpiToneClass(total)}`} value={d.total ?? String(round1(total))} onChange={(e) => patch(s.memberId, (x) => ({ ...x, total: e.target.value }))} onBlur={() => d.total?.trim() === "" && patch(s.memberId, (x) => ({ ...x, total: undefined }))} />
                    {on && <span className="block text-[11px] text-ink-faint">{t.real(String(round1(s.totalKpi)))}</span>}
                  </td>
                  <td className="min-w-[150px] px-2 py-2"><Input small disabled={!on} maxLength={500} aria-label={t.reasonOf(s.memberName)} value={d.note} onChange={(e) => patch(s.memberId, (x) => ({ ...x, note: e.target.value }))} /></td>
                  <td className="py-2 pr-2">{on && <IconButton label={t.reset(s.memberName)} variant="ghost" size="sm" onClick={() => patch(s.memberId, () => EMPTY)}><IconUndo size={13} /></IconButton>}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {bad && <Alert tone="danger">{t.badValue}</Alert>}
      <div className="flex flex-wrap items-center gap-2">
        <p className="mr-auto text-[12.5px] text-ink-muted">{t.edited(count)}</p>
        <Button title={t.recalcHint} loading={busy === "recalc"} disabled={bad || !!busy} onClick={() => run("recalc")}><IconRefresh size={13} /> {t.recalc}</Button>
        <Button loading={busy === "save"} disabled={bad || !!busy} onClick={() => run("save")}>{t.saveOnly}</Button>
        <Button loading={busy === "pdf"} disabled={bad || !!busy} onClick={() => run("pdf")}><IconDownload size={13} /> {t.dlPdf}</Button>
        <Button variant="primary" loading={busy === "xlsx"} disabled={bad || !!busy} onClick={() => run("xlsx")}><IconDownload size={13} /> {t.dlExcel}</Button>
      </div>
    </div>
  );
}

"use client";

import { useMemo, useState } from "react";
import { useQueries } from "@tanstack/react-query";
import { getWorkspaceKpi } from "@/lib/api/endpoints";
import type { KPISheetResponse } from "@/lib/api/schema";
import { qk } from "@/lib/query/keys";
import { fmtDate, fmtDateTime, monthKey, round1, shortMonth } from "@/lib/domain/format";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { useKpi, useKpiSheet, useKpiSheets, usePerformanceMutations } from "@/lib/hooks/performance";
import { useToast } from "@/lib/toast/ToastProvider";
import { exportKpiPdf, exportOneKpiExcel } from "@/lib/kpi/exportKpi";
import { Avatar } from "@/components/ui/Avatar";
import { Button } from "@/components/ui/Button";
import { useConfirm } from "@/components/ui/Confirm";
import { Alert, Badge, EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { Field, Input, Textarea } from "@/components/ui/form";
import { Modal } from "@/components/ui/Modal";
import { LineChart } from "@/components/charts/LineChart";
import { IconChart, IconCheck, IconDownload } from "@/components/icons";
import { tr } from "@/lib/i18n";
import { KpiAdjustModal } from "./KpiAdjustModal";

type Role = KPISheetResponse["signatures"][number]["role"];
const ROLES: Role[] = ["performer", "controller", "approver"];
export const monthLabel = (month: string) => `${month.slice(5)}/${month.slice(0, 4)}`;

export function kpiToneClass(v: number): string {
  return v >= 86 ? "text-success" : v >= 70 ? "text-warning" : "text-danger";
}

function signer(s: KPISheetResponse, role: Role): string {
  const sig = s.signatures.find((x) => x.role === role);
  if (sig) return sig.name;
  if (role === "performer") return s.memberName;
  return (role === "controller" ? s.controller : s.approver)?.name ?? "";
}

function StatusBadge({ s }: { s: KPISheetResponse }) {
  const t = tr().kpiSheet;
  if (s.canSign) return <Badge tone="accent">{t.waitingYou}</Badge>;
  if (s.status === "completed") return <Badge tone="success">{t.completed}</Badge>;
  if (s.status === "in_progress") return <Badge tone="warning">{s.nextRole ? t.waiting(t.roles[s.nextRole as Role]) : t.inProgress}</Badge>;
  return <Badge>{t.unsigned}</Badge>;
}

/** Month's sheets the caller may see, those waiting for their signature first. */
export function KpiSheetsTab({ month, openId, onOpen }: { month: string; openId: string; onOpen: (memberId: string | null) => void }) {
  const { workspaceId, can } = useWorkspace();
  const [bulk, setBulk] = useState(false);
  const sheets = useKpiSheets(workspaceId, month);
  const toast = useToast();
  const [exporting, setExporting] = useState(false);
  const t = tr().kpiSheet;
  const list = [...(sheets.data ?? [])].sort((a, b) => Number(b.canSign) - Number(a.canSign) || a.memberName.localeCompare(b.memberName));
  const mine = list.filter((s) => s.canSign).length;

  const exportAll = async () => {
    setExporting(true);
    try {
      await exportKpiPdf(workspaceId, month);
    } catch (e) {
      toast.error(e);
    } finally {
      setExporting(false);
    }
  };

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-[12.5px] text-ink-muted">{t.header(list.length, monthLabel(month), mine)}</p>
        <span className="flex gap-2">
          <Button size="sm" loading={exporting} disabled={list.length === 0} onClick={exportAll}><IconDownload size={13} /> {t.exportAllPdf}</Button>
          {can("performance.manage") && <Button size="sm" variant="primary" disabled={list.length === 0} onClick={() => setBulk(true)}><IconDownload size={13} /> {t.bulk}</Button>}
        </span>
      </div>
      <div className="overflow-x-auto rounded-lg border border-line bg-surface">
        <table className="w-full min-w-[760px] text-[13px]">
          <thead className="text-left text-[11px] font-medium uppercase tracking-wide text-ink-faint">
            <tr className="h-thead border-b border-line">
              <th className="px-3">{t.roles.performer}</th>
              <th className="px-2 text-right">{tr().analytics.totalKpi}</th>
              <th className="px-3">{t.roles.controller}</th>
              <th className="px-3">{t.roles.approver}</th>
              <th className="px-2">{t.status}</th>
              <th className="w-32" />
            </tr>
          </thead>
          <tbody>
            {sheets.isLoading && <tr><td colSpan={6} className="p-4"><Skeleton className="h-24" /></td></tr>}
            {sheets.isError && <tr><td colSpan={6} className="p-4"><ErrorState error={sheets.error} onRetry={() => sheets.refetch()} /></td></tr>}
            {sheets.data && list.length === 0 && <tr><td colSpan={6}><EmptyState icon={<IconChart size={26} />} title={tr().analytics.noKpiPeriod} className="py-10" /></td></tr>}
            {list.map((s) => (
              <tr key={s.memberId} className="h-12 border-b border-line-row last:border-b-0 hover:bg-row-hover">
                <td className="px-3"><span className="flex items-center gap-2"><Avatar link person={{ id: s.memberId, name: s.memberName, avatar: s.memberAvatar }} /><span className="truncate font-medium text-ink">{s.memberName}</span></span></td>
                <td className={`px-2 text-right font-mono font-bold ${kpiToneClass(s.totalKpi)}`}>{round1(s.totalKpi)}%{s.adjusted && <span className="block text-[11px] font-normal text-ink-muted">→ {round1(s.adjusted.totalKpi)}%</span>}</td>
                {(["controller", "approver"] as const).map((role) => (
                  <td key={role} className="px-3">
                    <span className="flex items-center gap-1.5">
                      {s.signatures.some((x) => x.role === role) && <span className="text-success" title={t.signed}><IconCheck size={13} /></span>}
                      {signer(s, role) ? <span className="truncate text-ink-2">{signer(s, role)}</span> : <span className="text-ink-faint">{t.notConfigured}</span>}
                    </span>
                  </td>
                ))}
                <td className="px-2"><StatusBadge s={s} /></td>
                <td className="whitespace-nowrap px-2 text-right"><Button size="sm" variant={s.canSign ? "primary" : "ghost"} onClick={() => onOpen(s.memberId)}>{s.canSign ? t.viewSign : t.view}</Button></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {bulk && <KpiAdjustModal month={month} onClose={() => setBulk(false)} />}
      {openId && <KpiSheetModal key={`${openId}-${month}`} memberId={openId} month={month} onClose={() => onOpen(null)} />}
    </>
  );
}

const ROW = "grid grid-cols-[48px_minmax(0,1.25fr)_minmax(0,1.4fr)_80px_80px_minmax(0,1.2fr)] items-stretch text-[12.5px]";

/** One member's KPI sheet: criteria, online signatures, exports, and scoring for managers. */
export function KpiSheetModal({ memberId, month, onClose }: { memberId: string; month: string; onClose: () => void }) {
  const { workspaceId, can } = useWorkspace();
  const manager = can("performance.manage");
  const q = useKpiSheet(workspaceId, memberId, month);
  const live = useKpi(workspaceId, month, memberId, manager);
  const { signSheet, unsignSheet, setAttitude } = usePerformanceMutations(workspaceId);
  const toast = useToast();
  const confirm = useConfirm();
  const [exporting, setExporting] = useState("");
  const t = tr().kpiSheet;
  const a = tr().analytics;
  const s = q.data;
  const attitude = live.data?.[0]?.attitude;

  const run = async (kind: string, fn: () => Promise<void>) => {
    setExporting(kind);
    try {
      await fn();
    } catch (e) {
      toast.error(e);
    } finally {
      setExporting("");
    }
  };
  const sign = async (role: Role) => {
    if (!s) return;
    const first = !s.frozen;
    if (!(await confirm({ title: t.confirmSign(t.roles[role]), message: first ? t.confirmFreeze : t.confirmSignDesc(s.memberName, monthLabel(month)), confirmLabel: t.sign }))) return;
    signSheet.mutate({ memberId, month, role }, { onSuccess: () => toast.success(t.signedOk), onError: (e) => toast.error(e) });
  };
  const unsign = async (role: Role) => {
    if (!(await confirm({ title: t.confirmUnsign, message: t.confirmUnsignDesc, danger: true, confirmLabel: t.unsign }))) return;
    unsignSheet.mutate({ memberId, month, role }, { onSuccess: () => toast.success(t.unsignedOk), onError: (e) => toast.error(e) });
  };
  const busy = signSheet.isPending || unsignSheet.isPending;

  // The form's own wording is Vietnamese; known rows are shown in the reader's language.
  const labels: Record<string, [string, string?]> = {
    A: [a.secCustomer], A1: [a.positive, a.positiveHow], A2: [a.noResponse], A3: ["Claim"],
    B: [a.secWork], B1: [a.progressRow, a.progressHow], B2: [a.qualityRow, a.qualityHow], B3: [a.initiativeRow, a.initiativeHow],
    C: [a.secDiscipline], C1: [a.punctualityRow, a.punctualityHow], C2: [a.attitudeRow, a.attitudeHow],
  };

  return (
    <Modal open onClose={onClose} title={s ? a.slipOf(s.memberName) : a.kpiSlip} width={960}>
      {q.isLoading && <Skeleton className="h-80" />}
      {q.isError && <ErrorState error={q.error} onRetry={() => q.refetch()} />}
      {s && (
        <div className="flex flex-col gap-4">
          {s.adjusted && (
            <Alert>
              <span className="flex flex-wrap items-center gap-2">
                <span className="flex-1">{t.adjustedTo(String(round1(s.adjusted.totalKpi)), s.adjusted.by)}{s.adjusted.note && ` ${s.adjusted.note}`}</span>
                {manager && <Button size="sm" loading={exporting === "adj"} onClick={() => run("adj", () => exportOneKpiExcel(workspaceId, month, memberId, s.memberAlias, true))}><IconDownload size={13} /> {t.dlAdjusted}</Button>}
              </span>
            </Alert>
          )}
          {s.frozen && Math.abs(s.totalKpi - s.liveTotalKpi) >= 0.05 && <Alert tone="warning">{t.liveDiffers(String(round1(s.totalKpi)), String(round1(s.liveTotalKpi)))}</Alert>}
          <div className="rounded-lg border border-line-strong bg-surface">
            <div className="border-b border-line-strong px-5 py-3 text-center"><h3 className="text-[15px] font-bold tracking-wide">{a.slipTitle}</h3></div>
            <div className="grid grid-cols-2 gap-x-8 gap-y-2 border-b border-line-strong px-5 py-3 text-[13px] max-sm:grid-cols-1">
              <p><span className="text-ink-muted">{a.slipMonth}</span> <b className="font-mono">{monthLabel(month)}</b></p>
              <p><span className="text-ink-muted">{a.approver}</span> <b>{signer(s, "approver") || "—"}</b></p>
              <p><span className="text-ink-muted">{a.assignee}</span> <b>{s.memberName}</b></p>
              <p><span className="text-ink-muted">{a.controller}</span> <b>{signer(s, "controller") || "—"}</b></p>
            </div>
            <p className="border-b border-line-strong bg-hover px-5 py-2 text-[12px] text-ink-muted"><b className="text-ink">{a.resultLabel}</b> {a.resultRule}</p>
            <div className="overflow-x-auto">
              <div className="min-w-[720px]">
                <div className={`${ROW} border-b border-line-strong bg-hover text-[11px] font-semibold uppercase tracking-wide text-ink-faint`}>
                  <span className="flex items-center justify-center px-1 py-2">{a.no}</span>
                  <span className="flex items-center px-3 py-2">{a.criteria}</span>
                  <span className="flex items-center px-3 py-2">{a.how}</span>
                  <span className="flex items-center justify-center px-1 py-2 text-center leading-tight">{a.weight}<br />(%)</span>
                  <span className="flex items-center justify-center px-1 py-2 text-center leading-tight">{a.result}<br />(%)</span>
                  <span className="flex items-center px-3 py-2">{a.note}</span>
                </div>
                {(s.groups ?? []).flatMap((g) => [
                  { key: g.code, no: g.code, label: labels[g.code]?.[0] ?? g.label, how: "", weight: sum(g.rows.map((r) => r.weight)), result: sum(g.rows.map((r) => r.result)), notes: [] as string[], section: true },
                  ...g.rows.map((r) => ({ key: `${g.code}${r.no}`, no: String(r.no), label: labels[`${g.code}${r.no}`]?.[0] ?? r.label, how: labels[`${g.code}${r.no}`]?.[1] ?? r.how, weight: r.weight, result: r.result, notes: r.notes, section: false })),
                ]).map((row) => (
                  <div key={row.key} className={`${ROW} border-b border-line-row ${row.section ? "bg-hover font-semibold" : ""}`}>
                    <span className="flex items-center justify-center px-1 py-2 font-mono">{row.no}</span>
                    <span className={`flex items-center px-3 py-2 ${row.section ? "" : "pl-5 text-ink-2"}`}>{row.label}</span>
                    <span className="flex items-center px-3 py-2 text-[11.5px] leading-snug text-ink-faint">{row.how}</span>
                    <span className="flex items-center justify-center px-1 py-2 font-mono tabular-nums">{round1(row.weight)}%</span>
                    <span className="flex items-center justify-center px-1 py-2 font-mono tabular-nums">{round1(row.result)}%</span>
                    <span className="flex flex-col justify-center gap-0.5 px-3 py-2 text-[11.5px] text-ink-muted">{row.notes.map((n, i) => <span key={i}>{n}</span>)}</span>
                  </div>
                ))}
                <div className={`${ROW} bg-accent-soft text-[13px] font-bold`}>
                  <span />
                  <span className="flex items-center px-3 py-2.5 text-accent-ink">{a.totalKpiCaps}</span>
                  <span />
                  <span className="flex items-center justify-center px-1 py-2.5 font-mono tabular-nums text-accent-ink">100%</span>
                  <span className={`flex items-center justify-center px-1 py-2.5 font-mono text-[14px] tabular-nums ${kpiToneClass(s.totalKpi)}`}>{round1(s.totalKpi)}%</span>
                  <span />
                </div>
              </div>
            </div>

            <div className="grid grid-cols-3 gap-px border-t border-line-strong bg-line max-sm:grid-cols-1">
              {ROLES.map((role) => {
                const sig = s.signatures.find((x) => x.role === role);
                const who = signer(s, role);
                return (
                  <div key={role} className="flex min-h-[128px] flex-col items-center gap-1.5 bg-surface p-4 text-center">
                    <p className="text-[12.5px] font-semibold">{t.roles[role]}</p>
                    {sig ? (
                      <>
                        <span className="grid size-7 place-items-center rounded-full bg-success-bg text-success"><IconCheck size={14} /></span>
                        <p className="text-[13.5px] font-semibold">{sig.name}</p>
                        <p className="text-[12px] text-ink-muted" title={fmtDateTime(sig.signedAt)}>{tr().docSign.signedOn(fmtDate(sig.signedAt))}</p>
                        {s.canUnsign === role && <Button size="sm" variant="ghost" disabled={busy} onClick={() => unsign(role)}>{t.unsign}</Button>}
                      </>
                    ) : (
                      <>
                        <p className="text-[13px] text-ink-2">{who || t.notConfigured}</p>
                        {s.canSign && s.nextRole === role
                          ? <Button size="sm" variant="primary" loading={busy} onClick={() => sign(role)}>{t.sign}</Button>
                          : <p className="text-[12px] text-ink-faint">{who ? t.notSigned : t.configureHint}</p>}
                      </>
                    )}
                  </div>
                );
              })}
            </div>

            <div className="flex flex-wrap items-center justify-end gap-2 border-t border-line-strong px-5 py-3">
              <span className="mr-auto text-[12px] text-ink-muted">{s.closedAt ? t.closedOn(fmtDateTime(s.closedAt), s.closedBy) : t.notClosed}</span>
              {manager && <Button size="sm" loading={exporting === "xlsx"} onClick={() => run("xlsx", () => exportOneKpiExcel(workspaceId, month, memberId, s.memberAlias))}><IconDownload size={13} /> {a.export}</Button>}
              <Button size="sm" loading={exporting === "wet"} onClick={() => run("wet", () => exportKpiPdf(workspaceId, month, { memberId, alias: s.memberAlias, wet: true }))}><IconDownload size={13} /> {t.pdfWet}</Button>
              <Button size="sm" variant="primary" loading={exporting === "pdf"} onClick={() => run("pdf", () => exportKpiPdf(workspaceId, month, { memberId, alias: s.memberAlias }))}><IconDownload size={13} /> {t.pdf}</Button>
            </div>
          </div>

          {manager && attitude && (s.frozen
            ? <p className="text-[12.5px] text-ink-muted">{t.attitudeLocked}</p>
            : <AttitudeForm key={`${attitude.score}|${attitude.comment ?? ""}`} initial={{ score: attitude.score, comment: attitude.comment ?? "" }} busy={setAttitude.isPending} onSave={(v) => setAttitude.mutate({ memberId, month, ...v }, { onSuccess: () => toast.success(a.attitudeSaved), onError: (e) => toast.error(e) })} />)}
          {manager && <Trend memberId={memberId} name={s.memberName} />}
        </div>
      )}
    </Modal>
  );
}

const sum = (v: number[]) => v.reduce((x, y) => x + y, 0);

function AttitudeForm({ initial, busy, onSave }: { initial: { score: number; comment: string }; busy: boolean; onSave: (v: { score: number; comment: string }) => void }) {
  const [score, setScore] = useState(String(initial.score));
  const [comment, setComment] = useState(initial.comment);
  const dirty = Number(score) !== initial.score || comment.trim() !== initial.comment;
  return (
    <form onSubmit={(e) => (e.preventDefault(), onSave({ score: Number(score), comment: comment.trim() }))} className="flex flex-col gap-3 rounded-lg border border-line bg-surface p-3.5">
      <p className="text-[12px] font-semibold uppercase tracking-wide text-ink-faint">{tr().analytics.attitudeTitle}</p>
      <div className="flex gap-3 max-sm:flex-col">
        <Field label={tr().analytics.score} className="w-24 shrink-0">{(p) => <Input {...p} type="number" min={0} max={100} step="0.5" className="font-mono" value={score} onChange={(e) => setScore(e.target.value)} />}</Field>
        <Field label={tr().analytics.comment} className="flex-1">{(p) => <Textarea {...p} rows={2} placeholder={tr().analytics.commentPh} value={comment} onChange={(e) => setComment(e.target.value)} />}</Field>
      </div>
      <div className="flex justify-end">
        <Button type="submit" variant="primary" loading={busy} disabled={!dirty || score === "" || Number(score) < 0}>{tr().analytics.saveAttitude}</Button>
      </div>
    </form>
  );
}

function Trend({ memberId, name }: { memberId: string; name: string }) {
  const { workspaceId } = useWorkspace();
  const ms = useMemo(() => Array.from({ length: 6 }, (_, i) => monthKey(new Date(new Date().getFullYear(), new Date().getMonth() - (5 - i), 1))), []);
  const res = useQueries({ queries: ms.map((m) => ({ queryKey: qk.kpi(workspaceId, "trend", { m, memberId }), queryFn: () => getWorkspaceKpi(workspaceId, { month: m, memberId }) })) });
  if (res.some((r) => r.isLoading)) return <Skeleton className="h-40" />;
  return <LineChart title={tr().analytics.trendOf(name)} unit="%" labels={ms.map((m) => shortMonth(m))} series={[{ key: "kpi", label: tr().analytics.totalKpiPct, color: "var(--chart-1)", points: res.map((r) => r.data?.[0]?.totalKpi ?? 0) }]} />;
}

"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { useToast } from "@/lib/toast/ToastProvider";
import { useAttendanceMutations, useAttendanceSettings, useMyDailyReports } from "@/lib/hooks/attendance";
import { fmtTime } from "@/lib/domain/format";
import { localDateKey } from "@/lib/domain/task";
import { Modal } from "@/components/ui/Modal";
import { Button } from "@/components/ui/Button";
import { Textarea } from "@/components/ui/form";
import { Alert, Skeleton } from "@/components/ui/feedback";
import { IconClock } from "@/components/icons";
import type { AttendanceStatusResponse } from "@/lib/api/schema";
import { tr } from "@/lib/i18n";

export function CheckInDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  return (
    <Modal open={open} onClose={onClose} title={tr().checkIn.title} width={440}>
      <Body onClose={onClose} />
    </Modal>
  );
}

function Body({ onClose }: { onClose: () => void }) {
  const { workspaceId } = useWorkspace();
  const toast = useToast();
  const settings = useAttendanceSettings(workspaceId);
  const m = useAttendanceMutations(workspaceId);
  const [status, setStatus] = useState<AttendanceStatusResponse | null>(null);
  const [now, setNow] = useState(new Date());

  const today = localDateKey();
  const reports = useMyDailyReports(workspaceId, today, today);
  const existing = reports.data?.[0];
  const [report, setReport] = useState({ done: "", inProgress: "", issues: "" });
  useEffect(() => {
    if (existing) setReport({ done: existing.done ?? "", inProgress: existing.inProgress ?? "", issues: existing.issues ?? "" });
  }, [existing]);

  useEffect(() => {
    const t = setInterval(() => setNow(new Date()), 1000);
    return () => clearInterval(t);
  }, []);

  const wifiRequired = !!settings.data?.validationEnabled;

  useEffect(() => {
    if (!workspaceId || wifiRequired || settings.isLoading) return;
    let alive = true;
    m.status
      .mutateAsync({ latitude: 0, longitude: 0, wifiBSSID: "" })
      .then((s) => alive && setStatus(s))
      .catch((e) => toast.error(e));
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [workspaceId, wifiRequired, settings.isLoading]);

  const doCheckout = () => {
    const body = { latitude: 0, longitude: 0, wifiBSSID: "", recordedAt: new Date().toISOString() };
    m.checkOut.mutate(body, {
      onSuccess: (r) => {
        toast.success(tr().checkIn.checkOutAt(fmtTime(r.recordedAt)));
        onClose();
      },
      onError: (e) => toast.error(e),
    });
  };

  const act = () => {
    if (!status) return;
    if (status.nextAction === "check_in") {
      const body = { latitude: 0, longitude: 0, wifiBSSID: "", recordedAt: new Date().toISOString() };
      m.checkIn.mutate(body, {
        onSuccess: (r) => {
          toast.success(tr().checkIn.checkInAt(fmtTime(r.recordedAt)));
          onClose();
        },
        onError: (e) => toast.error(e),
      });
      return;
    }
    m.saveMyDailyReport.mutate(
      { date: today, done: report.done.trim(), inProgress: report.inProgress.trim(), issues: report.issues.trim() },
      { onSuccess: doCheckout, onError: (e) => toast.error(e) },
    );
  };

  const isIn = status?.nextAction === "check_in";
  const reportValid = !!(report.done.trim() || report.inProgress.trim());
  const busy = m.checkIn.isPending || m.checkOut.isPending || m.saveMyDailyReport.isPending;

  return (
    <div className="flex flex-col items-center gap-4">
      <p className="font-mono text-[34px] font-semibold tracking-tight">{now.toLocaleTimeString("en-GB", { hour12: false })}</p>
      {settings.isLoading ? (
        <Skeleton className="h-10 w-full" />
      ) : wifiRequired ? (
        <Alert tone="warning" className="w-full">
          {tr().checkIn.wifiRequired}{" "}
          <Link href="/calendar?tab=requests" onClick={onClose} className="font-medium underline">{tr().checkIn.sendCorrection}</Link>.
        </Alert>
      ) : !status ? (
        <Skeleton className="h-10 w-full" />
      ) : (
        <>
          {!status.isConfigured && <Alert tone="info" className="w-full">{tr().checkIn.notConfigured}</Alert>}
          {!isIn && (
            <div className="flex w-full flex-col gap-3 border-t border-line pt-3">
              <p className="text-[13px] font-semibold">{tr().checkIn.report} <span className="font-normal text-ink-muted">{tr().checkIn.reportRequired}</span></p>
              <label className="flex flex-col gap-1">
                <span className="text-[12.5px] text-ink-muted">{tr().checkIn.doneQ}</span>
                <Textarea rows={2} value={report.done} onChange={(e) => setReport((x) => ({ ...x, done: e.target.value }))} placeholder={tr().checkIn.donePh} />
              </label>
              <label className="flex flex-col gap-1">
                <span className="text-[12.5px] text-ink-muted">{tr().checkIn.doingQ}</span>
                <Textarea rows={2} value={report.inProgress} onChange={(e) => setReport((x) => ({ ...x, inProgress: e.target.value }))} placeholder={tr().checkIn.doingPh} />
              </label>
              <label className="flex flex-col gap-1">
                <span className="text-[12.5px] text-ink-muted">{tr().checkIn.issuesQ} <span className="text-ink-faint">{tr().checkIn.optional}</span></span>
                <Textarea rows={2} value={report.issues} onChange={(e) => setReport((x) => ({ ...x, issues: e.target.value }))} placeholder={tr().checkIn.issuesPh} />
              </label>
              {!reportValid && <p className="text-[12px] text-ink-faint">{tr().checkIn.fillReport}</p>}
            </div>
          )}
          <Button variant="primary" className="h-11 w-full text-[14px]" loading={busy} disabled={!status.valid || (!isIn && !reportValid)} onClick={act}>
            <IconClock size={15} /> {isIn ? tr().system.words.checkIn : tr().system.words.checkOut}
          </Button>
        </>
      )}
    </div>
  );
}

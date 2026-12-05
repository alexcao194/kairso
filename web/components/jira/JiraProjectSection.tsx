"use client";

import { useState } from "react";
import type { JiraImportResponse } from "@/lib/api/schema";
import { exportJiraCsv, useJiraImports } from "@/lib/hooks/jira";
import { fmtRelative } from "@/lib/domain/format";
import { useT } from "@/lib/i18n";
import { useToast } from "@/lib/toast/ToastProvider";
import { Button } from "@/components/ui/Button";
import { Badge, Skeleton } from "@/components/ui/feedback";
import { IconDownload, IconUpload } from "@/components/icons";
import { JiraImportDialog } from "./JiraImportDialog";

const STATUS_TONE: Record<string, "neutral" | "accent" | "success" | "warning" | "danger"> = {
  fetching: "accent",
  importing: "accent",
  ready: "warning",
  done: "success",
  failed: "danger",
};

/** Project settings → Jira: export the project as a CSV for Jira, and import issues from Jira. */
export function JiraProjectSection({ workspaceId, projectId, projectName }: { workspaceId: string; projectId: string; projectName: string }) {
  const t = useT().jira;
  const toast = useToast();
  const q = useJiraImports(workspaceId, projectId);
  const [exporting, setExporting] = useState(false);
  // null: closed; "": a new import; an id: that import.
  const [open, setOpen] = useState<string | null>(null);

  const doExport = async () => {
    setExporting(true);
    try {
      await exportJiraCsv(workspaceId, projectId, projectName);
      toast.success(t.exported);
    } catch (e) {
      toast.error(e);
    } finally {
      setExporting(false);
    }
  };

  const items = q.data?.items ?? [];

  return (
    <section aria-labelledby="ps-jira" className="rounded-lg border border-line bg-surface">
      <h2 id="ps-jira" className="border-b border-line px-4 py-3 text-[14px] font-semibold">{t.sectionTitle}</h2>
      <div className="flex flex-col gap-4 p-4">
        <p className="text-[13px] text-ink-2">{t.sectionIntro}</p>

        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-[240px] flex-1">
            <h3 className="text-[13px] font-medium">{t.exportTitle}</h3>
            <p className="mt-0.5 text-[12.5px] text-ink-muted">{t.exportDesc}</p>
          </div>
          <Button loading={exporting} onClick={doExport}>
            <IconDownload size={14} /> {t.exportButton}
          </Button>
        </div>

        <div className="flex flex-wrap items-start justify-between gap-3 border-t border-line pt-4">
          <div className="min-w-[240px] flex-1">
            <h3 className="text-[13px] font-medium">{t.importTitle}</h3>
            <p className="mt-0.5 text-[12.5px] text-ink-muted">{q.data && !q.data.canImport ? t.managerOnly : t.importDesc}</p>
          </div>
          {q.data?.canImport && (
            <Button variant="primary" onClick={() => setOpen("")}>
              <IconUpload size={14} /> {t.importButton}
            </Button>
          )}
        </div>

        {q.isLoading ? (
          <Skeleton className="h-10" />
        ) : items.length > 0 ? (
          <div className="flex flex-col gap-1.5">
            <h3 className="text-[12px] font-medium text-ink-2">{t.recent}</h3>
            <ul className="divide-y divide-line rounded-md border border-line">
              {items.map((it) => (
                <ImportRow key={it.id} item={it} onOpen={() => setOpen(it.id)} />
              ))}
            </ul>
          </div>
        ) : null}
      </div>

      {open !== null && q.data && (
        <JiraImportDialog
          workspaceId={workspaceId}
          projectId={projectId}
          importId={open || null}
          members={q.data.members}
          onClose={() => setOpen(null)}
        />
      )}
    </section>
  );
}

function ImportRow({ item, onOpen }: { item: JiraImportResponse; onOpen: () => void }) {
  const t = useT().jira;
  const source = item.source === "api" ? t.sourceApi : t.sourceCsv;
  const what = item.source === "api" ? item.query : item.fileName;
  const pct = item.total > 0 ? Math.round((item.progress / item.total) * 100) : 0;
  return (
    <li className="flex min-h-row items-center gap-3 px-3 py-1.5 text-[12.5px]">
      <Badge tone={STATUS_TONE[item.status] ?? "neutral"}>
        {t.statuses[item.status] ?? item.status}
        {(item.status === "fetching" || item.status === "importing") && item.total > 0 ? ` ${pct}%` : ""}
      </Badge>
      <span className="min-w-0 flex-1 truncate">
        <span className="text-ink-muted">{source}</span>
        {what && <span className="ml-1.5 font-mono text-[12px]">{what}</span>}
      </span>
      {item.result && <span className="text-ink-2">{t.createdTasks(item.result.created)}</span>}
      <span className="whitespace-nowrap text-ink-faint">{fmtRelative(item.createdAt)}</span>
      <Button size="sm" variant="ghost" onClick={onOpen}>
        {item.status === "ready" ? t.continue : t.view}
      </Button>
    </li>
  );
}

"use client";

import { useT } from "@/lib/i18n";
import { fmtBytes } from "@/lib/upload";
import { Button, IconButton } from "@/components/ui/Button";
import { IconAlert, IconCheck, IconClose } from "@/components/icons";
import type { UploadJob } from "./useUploads";

/** Progress of the uploads, one line per file. */
export function UploadPanel({ jobs, busy, onRetry, onClose }: { jobs: UploadJob[]; busy: boolean; onRetry: () => void; onClose: () => void }) {
  const all = useT();
  const t = all.fx;
  if (!jobs.length) return null;
  const done = jobs.filter((j) => j.status === "done").length;
  const failed = jobs.some((j) => j.status === "failed");
  return (
    <section aria-label={t.uploading} className="absolute bottom-3 right-3 z-20 flex max-h-72 w-80 max-w-[calc(100%-24px)] flex-col overflow-hidden rounded-xl bg-surface shadow-overlay">
      <header className="flex h-10 shrink-0 items-center gap-2 border-b border-line pl-3 pr-1.5 text-[13px] font-semibold">
        <span className="min-w-0 flex-1 truncate" aria-live="polite">{t.uploadsTitle(done, jobs.length)}</span>
        {failed && !busy && <Button size="sm" variant="ghost" onClick={onRetry}>{t.retry}</Button>}
        <IconButton label={busy ? all.fm.cancel : all.ui.close} variant="ghost" size="sm" onClick={onClose}><IconClose size={14} /></IconButton>
      </header>
      <ul className="min-h-0 overflow-y-auto py-1">
        {jobs.map((j) => {
          const pct = j.status === "done" ? 100 : j.size ? Math.min(100, Math.round((j.sent / j.size) * 100)) : 0;
          return (
            <li key={j.id} className="px-3 py-1.5 text-[13px]">
              <div className="flex items-center gap-2">
                <span className="min-w-0 flex-1 truncate" title={j.name}>{j.name}</span>
                {j.status === "done" ? (
                  <IconCheck size={14} className="shrink-0 text-success" />
                ) : j.status === "failed" ? (
                  <span className="flex shrink-0 items-center gap-1 text-danger"><IconAlert size={13} /> {t.uploadError}</span>
                ) : (
                  <span className="shrink-0 tabular-nums text-[12px] text-ink-faint">{j.status === "waiting" ? fmtBytes(j.size) : `${pct}%`}</span>
                )}
              </div>
              {j.status === "failed" && j.error && <p className="mt-0.5 text-[12px] text-danger">{j.error}</p>}
              {j.status === "sending" && (
                <div className="mt-1 h-1 overflow-hidden rounded-full bg-surface-sunken">
                  <div className="h-full bg-accent transition-[width]" style={{ width: `${pct}%` }} />
                </div>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}

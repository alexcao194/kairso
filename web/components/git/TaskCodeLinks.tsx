"use client";

import type { TaskResponse } from "@/lib/api/schema";
import { useGitConnection, useTaskGitLinks } from "@/lib/hooks/git";
import { branchName, mrRef, plainCode, shortSha } from "@/lib/domain/git";
import { fmtDateTime, fmtRelative } from "@/lib/domain/format";
import { useT } from "@/lib/i18n";
import { IconButton } from "@/components/ui/Button";
import { Skeleton } from "@/components/ui/feedback";
import { IconCode, IconExternal, IconGitBranch, IconGitCommit, IconGitMerge } from "@/components/icons";
import { MrStateBadge, PipelineBadge, useCopy } from "./shared";

/** Header buttons: copy the task code and the suggested branch name. */
export function TaskCodeButtons({ task }: { task: TaskResponse }) {
  const t = useT().git;
  const copy = useCopy();
  const branch = branchName(task.code, task.title);
  return (
    <>
      <button
        type="button"
        title={t.copyCode}
        aria-label={t.copyCode}
        onClick={() => copy(plainCode(task.code), t.branchCopied(plainCode(task.code)))}
        className="min-w-0 truncate rounded px-1 tabular-nums text-[13px] text-ink-faint hover:bg-hover hover:text-ink"
      >
        {task.code}
      </button>
      <IconButton label={`${t.copyBranch}: ${branch}`} variant="ghost" size="sm" onClick={() => copy(branch, t.branchCopied(branch))}>
        <IconGitBranch size={14} />
      </IconButton>
    </>
  );
}

/** "Code" section of the task detail: merge/pull requests and commits that mention the task. */
export function TaskCodeLinks({ task, workspaceId }: { task: TaskResponse; workspaceId: string }) {
  const t = useT().git;
  const conn = useGitConnection(workspaceId, task.projectId);
  const provider = conn.data?.provider;
  const words = t.p(provider);
  const links = useTaskGitLinks(task.id);
  const items = links.data ?? [];
  if (!conn.data?.connected && items.length === 0) return null;

  return (
    <section aria-labelledby={`code-${task.id}`} className="flex flex-col gap-1.5">
      <p id={`code-${task.id}`} className="flex items-center gap-1.5 text-[13px] font-medium text-ink-2">
        <IconCode size={13} /> {t.codeSection}
        {items.length > 0 && <span className="text-ink-faint">({items.length})</span>}
      </p>
      {links.isLoading ? (
        <Skeleton className="h-10" />
      ) : items.length === 0 ? (
        <p className="text-[13px] text-ink-faint">{t.noLinks(words.mr)}</p>
      ) : (
        <ul className="flex flex-col border-t border-line">
          {items.map((l) => {
            const mr = l.kind === "merge_request";
            return (
              <li key={l.id} className="flex min-h-row flex-wrap items-center gap-2 border-b border-line-row px-2.5 py-1.5 text-[13px] last:border-b-0">
                {mr ? <IconGitMerge size={14} className="shrink-0 text-ink-muted" /> : <IconGitCommit size={14} className="shrink-0 text-ink-muted" />}
                {mr ? (
                  <span className="shrink-0 font-mono text-[13px] text-ink-muted">{mrRef(provider, l.externalId)}</span>
                ) : (
                  <span className="shrink-0 font-mono text-[13px] text-ink-muted">{shortSha(l.sha || l.externalId)}</span>
                )}
                <a href={l.url} target="_blank" rel="noreferrer" className="min-w-0 flex-1 truncate hover:underline" title={l.title}>
                  {l.title || l.ref}
                </a>
                {mr && <MrStateBadge state={l.state} />}
                <PipelineBadge status={l.pipelineStatus} provider={provider} />
                <span className="shrink-0 text-[12.5px] text-ink-faint" title={fmtDateTime(l.updatedAt)}>
                  {l.authorName ? `${l.authorName} · ` : ""}
                  {fmtRelative(l.updatedAt)}
                </span>
                {l.url && (
                  <a href={l.url} target="_blank" rel="noreferrer" aria-label={words.openIn} className="text-ink-faint hover:text-ink">
                    <IconExternal size={13} />
                  </a>
                )}
              </li>
            );
          })}
        </ul>
      )}
      {conn.data?.connected && (
        <p className="flex items-center gap-1 text-[12.5px] text-ink-faint">
          {t.codeHint(plainCode(task.code).replace(/-\d+$/, ""), words.mr)}
        </p>
      )}
    </section>
  );
}

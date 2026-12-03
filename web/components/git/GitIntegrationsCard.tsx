"use client";

import Link from "next/link";
import { useGitConnections } from "@/lib/hooks/git";
import { isStale, providerName, STALE_DAYS } from "@/lib/domain/git";
import { fmtRelative } from "@/lib/domain/format";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { useT } from "@/lib/i18n";
import { Badge, ErrorState, Skeleton } from "@/components/ui/feedback";
import { IconGitBranch } from "@/components/icons";
import { ProviderIcon } from "./shared";

/** Settings → Integrations: every project and the GitLab/GitHub repository it is linked to. */
export function GitIntegrationsCard() {
  const t = useT().git;
  const { workspaceId, projects, isManager } = useWorkspace();
  const q = useGitConnections(workspaceId);
  const byProject = new Map((q.data ?? []).map((c) => [c.projectId, c]));

  return (
    <section className="rounded-lg border border-line bg-surface p-4">
      <h2 className="flex items-center gap-2 text-[14px] font-semibold"><IconGitBranch size={15} /> {t.title}</h2>
      <p className="mb-3 text-[12.5px] text-ink-muted">{t.cardHint}</p>
      {q.isLoading ? (
        <Skeleton className="h-20" />
      ) : q.isError ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : (
        <ul className="divide-y divide-line-row">
          {projects.map((p) => {
            const c = byProject.get(p.id);
            let badge = <Badge tone="neutral">{t.notConnected}</Badge>;
            if (c && !c.enabled) badge = <Badge tone="neutral">{t.off}</Badge>;
            else if (c?.lastError) badge = <Badge tone="danger">{t.error}</Badge>;
            else if (c && isStale(c.lastEventAt)) badge = <Badge tone="warning">{t.stale(STALE_DAYS)}</Badge>;
            else if (c?.lastEventAt) badge = <Badge tone="success">{t.connected}</Badge>;
            else if (c) badge = <Badge tone="accent">{t.waiting}</Badge>;
            return (
              <li key={p.id} className="flex flex-wrap items-center gap-3 py-2.5">
                <span className="min-w-[140px] flex-1 text-[13px] font-medium">{p.name}</span>
                {c ? (
                  <a href={c.repoUrl} target="_blank" rel="noreferrer" className="inline-flex min-w-0 items-center gap-1.5 font-mono text-[12px] text-ink-2 hover:underline" title={c.lastError || providerName(c.provider)}>
                    <ProviderIcon provider={c.provider} size={13} className="shrink-0 text-ink-muted" />
                    <span className="truncate">{c.repoPath}</span>
                  </a>
                ) : null}
                {c?.lastEventAt && <span className="text-[11.5px] text-ink-faint">{fmtRelative(c.lastEventAt)}</span>}
                {badge}
                {isManager && (
                  <Link href={`/projects/${p.id}/settings#ps-git`} className="text-[12.5px] font-medium text-accent-ink">
                    {c ? t.manage : t.connect}
                  </Link>
                )}
              </li>
            );
          })}
          {projects.length === 0 && <li className="py-3 text-[13px] text-ink-muted">{t.noConnections}</li>}
        </ul>
      )}
    </section>
  );
}

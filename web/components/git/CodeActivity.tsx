"use client";

import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import type { GitEventResponse } from "@/lib/api/schema";
import { useGitConnection, useGitEvents, useGitSummary } from "@/lib/hooks/git";
import { useProjectTasks } from "@/lib/hooks/tasks";
import { useSetUrlParams } from "@/lib/hooks/useUrlState";
import { mrRef, pipelineTone, providerName, shortSha } from "@/lib/domain/git";
import { fmtDateTime, fmtRelative } from "@/lib/domain/format";
import { useT } from "@/lib/i18n";
import { MetricStrip } from "@/components/kairso/MetricStrip";
import { Badge, EmptyState, ErrorState, SkeletonRows } from "@/components/ui/feedback";
import { Button, LinkButton } from "@/components/ui/Button";
import { Select } from "@/components/ui/form";
import { IconExternal, IconGitCommit, IconGitMerge, IconPlay, IconSettings } from "@/components/icons";
import { ProviderIcon } from "./shared";

/** Project → Code: pushes, merge/pull requests and pipelines received from GitLab or GitHub. */
export function CodeActivity({ workspaceId, projectId }: { workspaceId: string; projectId: string }) {
  const t = useT().git;
  const sp = useSearchParams();
  const setParams = useSetUrlParams();
  const filters = { kind: sp.get("kind") ?? "", author: sp.get("author") ?? "", ref: sp.get("ref") ?? "" };

  const conn = useGitConnection(workspaceId, projectId);
  const provider = conn.data?.provider;
  const words = t.p(provider);
  const summary = useGitSummary(workspaceId, projectId);
  const events = useGitEvents(workspaceId, projectId, filters);
  const tasks = useProjectTasks(workspaceId, projectId);
  const codeById = new Map((tasks.data?.items ?? []).map((x) => [x.id, x.code]));
  const items = events.data?.pages.flatMap((p) => p.items) ?? [];
  const filtered = !!(filters.kind || filters.author || filters.ref);

  if (conn.data && !conn.data.connected && items.length === 0 && !events.isLoading && !filtered) {
    return (
      <EmptyState
        icon={<ProviderIcon provider={provider} size={28} />}
        title={t.notConnectedTitle}
        description={t.notConnectedDesc}
        action={
          <LinkButton href={`/projects/${projectId}/settings#ps-git`}>
            <IconSettings size={13} /> {t.goSettings}
          </LinkButton>
        }
        className="py-16"
      />
    );
  }

  const s = summary.data;
  return (
    <div className="flex flex-col gap-4">
      <MetricStrip
        compact
        metrics={[
          { label: t.openMrs(words.mrShort), value: s?.openMergeRequests ?? "—", hue: "blue" },
          { label: t.mergedWeek, value: s?.mergedThisWeek ?? "—", hue: "green" },
          { label: t.failingPipelines(words.pipeline), value: s?.failingPipelines ?? "—", tone: s?.failingPipelines ? "danger" : "default", hue: "orange" },
        ]}
      />

      <div className="flex flex-wrap items-center gap-2">
        <Select aria-label={t.allKinds} value={filters.kind} onChange={(e) => setParams({ kind: e.target.value })} className="w-auto">
          <option value="">{t.allKinds}</option>
          <option value="push">{t.kindPush}</option>
          <option value="merge_request">{words.mr}</option>
          <option value="pipeline">{words.pipeline}</option>
        </Select>
        <Select aria-label={t.allAuthors} value={filters.author} onChange={(e) => setParams({ author: e.target.value })} className="w-auto">
          <option value="">{t.allAuthors}</option>
          {(s?.authors ?? []).map((a) => <option key={a} value={a}>{a}</option>)}
        </Select>
        <Select aria-label={t.allRefs} value={filters.ref} onChange={(e) => setParams({ ref: e.target.value })} className="w-auto max-w-[260px]">
          <option value="">{t.allRefs}</option>
          {(s?.refs ?? []).map((r) => <option key={r} value={r}>{r}</option>)}
        </Select>
      </div>

      {events.isLoading ? (
        <SkeletonRows rows={6} />
      ) : events.isError ? (
        <ErrorState error={events.error} onRetry={() => events.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState icon={<IconGitCommit size={28} />} title={t.emptyFeed} description={t.emptyFeedDesc(providerName(provider))} className="py-12" />
      ) : (
        <ul className="overflow-hidden rounded-lg border border-line bg-surface">
          {items.map((e) => <EventRow key={e.id} e={e} provider={provider} codeById={codeById} />)}
        </ul>
      )}
      {events.hasNextPage && (
        <div className="flex justify-center">
          <Button size="sm" loading={events.isFetchingNextPage} onClick={() => events.fetchNextPage()}>{t.loadMore}</Button>
        </div>
      )}
    </div>
  );
}

function EventRow({ e, provider, codeById }: { e: GitEventResponse; provider?: string; codeById: Map<string, string> }) {
  const t = useT().git;
  const words = t.p(provider);
  const pathname = usePathname();
  const sp = useSearchParams();
  const who = e.authorName || e.authorUsername || t.someone;
  const taskHref = (id: string) => {
    const next = new URLSearchParams(sp.toString());
    next.set("task", id);
    return `${pathname}?${next.toString()}`;
  };

  let icon = <IconGitCommit size={15} />;
  let text = "";
  let badge: React.ReactNode = null;
  if (e.kind === "push") {
    text = t.pushed(who, e.commitCount, e.ref ?? "");
  } else if (e.kind === "merge_request") {
    icon = <IconGitMerge size={15} />;
    text = `${t.mrAction(who, t.mrStates[e.action] ?? e.action, words.mrShort, mrRef(provider, e.externalId ?? ""))} → ${e.ref ?? ""}`;
  } else {
    icon = <IconPlay size={15} />;
    text = t.pipelineOn(words.pipeline, e.externalId ?? "", e.ref ?? "");
    badge = <Badge tone={pipelineTone(e.action)}>{t.pipelineStates[e.action] ?? e.action}</Badge>;
  }

  return (
    <li className="flex min-h-row flex-wrap items-center gap-x-3 gap-y-1 border-b border-line-row px-4 py-2 text-[13px] last:border-b-0">
      <span className="w-[64px] shrink-0 text-[11.5px] text-ink-faint" title={fmtDateTime(e.createdAt)}>{fmtRelative(e.createdAt)}</span>
      <span className="shrink-0 text-ink-muted">{icon}</span>
      <div className="flex min-w-0 flex-1 flex-col">
        <span className="truncate">{text}</span>
        {e.title && (
          <span className="truncate text-[12px] text-ink-muted">
            {e.kind === "push" && e.sha ? <span className="mr-1.5 font-mono">{shortSha(e.sha)}</span> : null}
            {e.title}
          </span>
        )}
      </div>
      {badge}
      {e.kind === "merge_request" && e.action === "merged" && <Badge tone="success">{t.states.merged}</Badge>}
      {e.taskIds.length > 0 ? (
        e.taskIds.map((id) => (
          <Link key={id} href={taskHref(id)} scroll={false} className="rounded border border-line px-1.5 font-mono text-[11.5px] text-accent-ink hover:bg-hover">
            {codeById.get(id) ?? "#…"}
          </Link>
        ))
      ) : (
        <span className="text-[11.5px] text-ink-faint">{t.noTask}</span>
      )}
      {e.url && (
        <a href={e.url} target="_blank" rel="noreferrer" aria-label={words.openIn} className="text-ink-faint hover:text-ink">
          <IconExternal size={13} />
        </a>
      )}
    </li>
  );
}

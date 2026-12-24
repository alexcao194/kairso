"use client";

import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { getAdminAudit, getAdminSystem } from "@/lib/api/endpoints";
import { qk } from "@/lib/query/keys";
import { fmtDateTime } from "@/lib/domain/format";
import { useT } from "@/lib/i18n";
import { useToast } from "@/lib/toast/ToastProvider";
import { Button, IconButton } from "@/components/ui/Button";
import { Badge, EmptyState, ErrorState, SkeletonRows } from "@/components/ui/feedback";
import { IconCopy, IconRefresh, IconSettings } from "@/components/icons";
import { Card, Row, Table, Td } from "./shared";

// Commands match deploy/selfhost/docker-compose.yml (services postgres and minio, user and db "kairso").
const BACKUP_DB = `docker compose exec -T postgres pg_dump -U kairso -Fc kairso > kairso-$(date +%F).dump`;
const BACKUP_FILES = `docker run --rm -v "$(basename "$PWD")_minio-data:/data:ro" -v "$PWD:/backup" alpine tar czf /backup/kairso-files-$(date +%F).tgz -C /data .`;
const RESTORE_DB = `docker compose stop kairso
docker compose exec -T postgres pg_restore -U kairso -d kairso --clean --if-exists < kairso-YYYY-MM-DD.dump
docker compose start kairso`;
const UPDATE = `docker compose pull && docker compose up -d`;

function Command({ label, cmd }: { label: string; cmd: string }) {
  const t = useT().instanceAdmin;
  const toast = useToast();
  return (
    <div className="flex flex-col gap-1">
      <span className="text-[12px] font-medium text-ink-2">{label}</span>
      <div className="flex items-start gap-2 rounded-md border border-line bg-surface-sunken p-2">
        <pre className="min-w-0 flex-1 overflow-x-auto whitespace-pre font-mono text-[11.5px] text-ink">{cmd}</pre>
        <IconButton
          label={t.copy}
          size="sm"
          variant="ghost"
          onClick={() => navigator.clipboard.writeText(cmd).then(() => toast.success(t.copied))}
        >
          <IconCopy size={13} />
        </IconButton>
      </div>
    </div>
  );
}

export function AdminSystem() {
  const t = useT().instanceAdmin;
  const q = useQuery({ queryKey: qk.admin("system"), queryFn: () => getAdminSystem() });

  if (q.error) return <ErrorState error={q.error} onRetry={() => q.refetch()} />;
  if (!q.data) return <SkeletonRows rows={8} />;
  const d = q.data;

  return (
    <div className="flex flex-col gap-4">
      <div className="grid gap-4 lg:grid-cols-2">
        <Card
          title={t.version}
          action={
            <IconButton label={t.refresh} size="sm" variant="ghost" onClick={() => q.refetch()} disabled={q.isFetching}>
              <IconRefresh size={14} />
            </IconButton>
          }
        >
          <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-[13px]">
            <dt className="text-ink-muted">{t.version}</dt>
            <dd className="font-mono">{d.version}</dd>
            <dt className="text-ink-muted">{t.migration}</dt>
            <dd className="font-mono">{d.migrationVersion}</dd>
            <dt className="text-ink-muted">{t.goVersion}</dt>
            <dd className="font-mono">{d.goVersion}</dd>
            <dt className="text-ink-muted">{t.startedAt}</dt>
            <dd>{fmtDateTime(d.startedAt)}</dd>
            <dt className="text-ink-muted">{t.update}</dt>
            <dd>
              {d.updateError ? (
                <span className="text-ink-muted">{t.updateUnknown}</span>
              ) : !/^v?\d+\.\d+\.\d+$/.test(d.version) ? (
                <span className="text-ink-muted">{d.latestVersion ? t.latestIs(d.latestVersion) : t.updateUnknown}</span>
              ) : d.updateAvailable && d.latestVersion ? (
                <Badge tone="warning">{t.updateAvailable(d.latestVersion)}</Badge>
              ) : (
                <Badge tone="success">{t.upToDate}</Badge>
              )}
            </dd>
          </dl>
          {d.updateAvailable && (
            <div className="mt-3">
              <Command label={t.updateHow} cmd={UPDATE} />
            </div>
          )}
        </Card>
        <Card title={t.checks}>
          <ul className="flex flex-col divide-y divide-line">
            {d.checks.map((c) => (
              <li key={c.name} className="flex min-h-row items-center gap-3 py-1.5 text-[13px]">
                <span className="flex-1">
                  <span className="text-ink">{t.checkNames[c.name] ?? c.name}</span>
                  {c.detail && <span className="block text-[12px] text-ink-muted">{c.detail}</span>}
                </span>
                {c.latencyMs > 0 && <span className="font-mono text-[11.5px] text-ink-faint">{t.latency(c.latencyMs)}</span>}
                {c.ok ? (
                  <Badge tone="success">{t.ok}</Badge>
                ) : (
                  <Badge tone={c.name === "adminEmails" || c.name === "push" ? "neutral" : "danger"}>
                    {c.name === "adminEmails" || c.name === "push" ? t.notSet : t.problem}
                  </Badge>
                )}
              </li>
            ))}
          </ul>
        </Card>
      </div>

      <Card title={t.logs}>
        {d.recentLogs.length === 0 ? (
          <p className="text-[12.5px] text-ink-muted">{t.logsEmpty}</p>
        ) : (
          <ul className="flex max-h-[420px] flex-col divide-y divide-line overflow-y-auto">
            {d.recentLogs.map((l, i) => (
              <li key={i} className="py-1.5">
                <details>
                  <summary className="flex cursor-pointer items-center gap-2 text-[12.5px]">
                    <Badge tone={l.level === "ERROR" ? "danger" : "warning"}>{l.level}</Badge>
                    <span className="shrink-0 font-mono text-[11.5px] text-ink-faint">{l.time ? fmtDateTime(l.time) : ""}</span>
                    <span className="min-w-0 truncate text-ink">{l.message || l.raw}</span>
                  </summary>
                  <pre className="mt-1 overflow-x-auto whitespace-pre-wrap break-all rounded-md bg-surface-sunken p-2 font-mono text-[11px] text-ink-2">{l.raw}</pre>
                </details>
              </li>
            ))}
          </ul>
        )}
      </Card>

      <Card title={t.backup}>
        <p className="mb-3 text-[12.5px] text-ink-muted">{t.backupDesc}</p>
        <div className="flex flex-col gap-3">
          <Command label={t.backupDb} cmd={BACKUP_DB} />
          <Command label={t.backupFiles} cmd={BACKUP_FILES} />
          <Command label={t.restoreDb} cmd={RESTORE_DB} />
        </div>
      </Card>
    </div>
  );
}

export function AdminAudit() {
  const t = useT().instanceAdmin;
  const list = useInfiniteQuery({
    queryKey: qk.admin("audit"),
    queryFn: ({ pageParam }) => getAdminAudit({ page: pageParam, limit: 50 }),
    initialPageParam: 1,
    getNextPageParam: (last) => (last.hasMore ? last.page + 1 : undefined),
  });
  const rows = list.data?.pages.flatMap((p) => p.items) ?? [];

  if (list.error) return <ErrorState error={list.error} onRetry={() => list.refetch()} />;
  if (list.isLoading) return <SkeletonRows rows={8} />;
  if (rows.length === 0) return <EmptyState icon={<IconSettings size={24} />} title={t.auditEmpty} />;

  // An edited field is {from, to}.
  const text = (v: unknown) => {
    if (Array.isArray(v)) return v.join(", ");
    if (v && typeof v === "object" && "from" in v && "to" in v) return `${v.from || "—"} → ${v.to || "—"}`;
    return String(v);
  };
  const describe = (detail: unknown) => {
    if (!detail || typeof detail !== "object") return "";
    return Object.entries(detail as Record<string, unknown>)
      .filter(([, v]) => v !== "" && v !== null && v !== undefined)
      .map(([k, v]) => `${k}: ${text(v)}`)
      .join(" · ");
  };

  return (
    <div className="flex flex-col gap-3">
      <Table head={[t.colTime, t.colActor, t.colAction, t.colTarget]}>
        {rows.map((a) => (
          <Row key={a.id}>
            <Td className="whitespace-nowrap text-ink-muted">{fmtDateTime(a.createdAt)}</Td>
            <Td>{a.actorName ? <span>{a.actorName} <span className="text-ink-faint">@{a.actorAlias}</span></span> : <span className="text-ink-faint">{t.system}</span>}</Td>
            <Td>{t.actions[a.action] ?? a.action}</Td>
            <Td className="max-w-[420px] truncate text-ink-muted">{describe(a.detail)}</Td>
          </Row>
        ))}
      </Table>
      {list.hasNextPage && (
        <Button size="sm" className="self-center" loading={list.isFetchingNextPage} onClick={() => list.fetchNextPage()}>
          {t.loadMore}
        </Button>
      )}
    </div>
  );
}

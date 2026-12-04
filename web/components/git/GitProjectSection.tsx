"use client";

import { useEffect, useState } from "react";
import type { ConnectionResponse } from "@/lib/api/schema";
import { useGitConnection, useGitDeliveries, useGitMutations } from "@/lib/hooks/git";
import { type GitProvider, gitWebhookUrl, parseRepoUrl, providerForHost, providerName } from "@/lib/domain/git";
import { fmtDateTime, fmtRelative } from "@/lib/domain/format";
import { useT } from "@/lib/i18n";
import { useToast } from "@/lib/toast/ToastProvider";
import { useConfirm } from "@/components/ui/Confirm";
import { Button } from "@/components/ui/Button";
import { Alert, Badge, ErrorState, Skeleton } from "@/components/ui/feedback";
import { Checkbox, Field, Input, SegmentedControl, Switch } from "@/components/ui/form";
import { IconCheck, IconCopy, IconRefresh, IconTrash } from "@/components/icons";
import { ProviderIcon, useCopy } from "./shared";

/** Project settings → Git: link the project to a GitLab or GitHub repository and show how to add the webhook. */
export function GitProjectSection({ workspaceId, projectId }: { workspaceId: string; projectId: string }) {
  const t = useT().git;
  const q = useGitConnection(workspaceId, projectId);

  return (
    <section aria-labelledby="ps-git" className="rounded-lg border border-line bg-surface">
      <h2 id="ps-git" className="flex items-center gap-2 border-b border-line px-4 py-3 text-[14px] font-semibold">
        <ProviderIcon provider={q.data?.provider} size={15} /> {t.sectionTitle}
        {q.data?.connected && <Badge tone={q.data.enabled ? "success" : "neutral"}>{q.data.enabled ? t.connected : t.off}</Badge>}
      </h2>
      <div className="p-4">
        {q.isLoading ? (
          <Skeleton className="h-24" />
        ) : q.isError ? (
          <ErrorState error={q.error} onRetry={() => q.refetch()} />
        ) : q.data && !q.data.canManage ? (
          <p className="text-[13px] text-ink-2">{q.data.connected ? t.readonlyConnected(providerName(q.data.provider), q.data.repoPath ?? "") : t.managerOnly}</p>
        ) : q.data ? (
          <Editor key={q.data.id ?? "new"} workspaceId={workspaceId} projectId={projectId} conn={q.data} />
        ) : null}
      </div>
    </section>
  );
}

function Editor({ workspaceId, projectId, conn }: { workspaceId: string; projectId: string; conn: ConnectionResponse }) {
  const t = useT().git;
  const toast = useToast();
  const confirm = useConfirm();
  const { save, regenerate, remove } = useGitMutations(workspaceId, projectId);

  const savedProvider: GitProvider = conn.provider === "github" ? "github" : "gitlab";
  const [provider, setProvider] = useState<GitProvider>(savedProvider);
  const words = t.p(provider);
  const [manual, setManual] = useState(false);
  const [repoUrl, setRepoUrl] = useState(conn.connected ? `${conn.baseUrl}/${conn.repoPath}` : "");
  const [baseUrl, setBaseUrl] = useState(conn.baseUrl ?? "https://gitlab.com");
  const [repoPath, setRepoPath] = useState(conn.repoPath ?? "");
  const [mergeBranch, setMergeBranch] = useState(conn.mergeBranch ?? "");
  const [enabled, setEnabled] = useState(conn.connected ? conn.enabled : true);
  const [rules, setRules] = useState({
    ruleMrOpenedReview: conn.ruleMrOpenedReview,
    ruleMrMergedDone: conn.ruleMrMergedDone,
    rulePipelineFailedNotify: conn.rulePipelineFailedNotify,
    rulePushInProgress: conn.rulePushInProgress,
    ruleMrClosedInProgress: conn.ruleMrClosedInProgress,
  });

  const parsed = parseRepoUrl(repoUrl, provider);
  const valid = manual ? /^https?:\/\/\S+$/i.test(baseUrl.trim()) && repoPath.trim().includes("/") : !!parsed;

  // github.com and gitlab.com tell the provider; other hosts keep the current choice.
  const onRepoUrl = (v: string) => {
    setRepoUrl(v);
    const guess = parseRepoUrl(v);
    const host = guess && providerForHost(guess.baseUrl);
    if (host) setProvider(host);
  };
  const onBaseUrl = (v: string) => {
    setBaseUrl(v);
    const host = providerForHost(v.trim());
    if (host) setProvider(host);
  };

  const submit = () =>
    save.mutate(
      {
        provider,
        ...(manual ? { baseUrl: baseUrl.trim(), repoPath: repoPath.trim() } : { repoUrl: repoUrl.trim() }),
        mergeBranch: mergeBranch.trim(),
        enabled,
        ...rules,
      },
      { onSuccess: () => toast.success(t.saved), onError: (e) => toast.error(e) },
    );

  const switchToManual = () => {
    if (parsed) {
      setBaseUrl(parsed.baseUrl);
      setRepoPath(parsed.repoPath);
    }
    setManual(true);
  };

  return (
    <div className="flex flex-col gap-4">
      {!conn.connected && <p className="text-[13px] text-ink-2">{t.sectionIntro}</p>}

      <div className="flex flex-col gap-1">
        <span className="text-[12px] font-medium text-ink-2">{t.provider}</span>
        <div className="flex flex-wrap items-center gap-2">
          <SegmentedControl<GitProvider>
            label={t.provider}
            value={provider}
            onChange={setProvider}
            options={[
              { value: "gitlab", label: "GitLab" },
              { value: "github", label: "GitHub" },
            ]}
          />
          <span className="text-[12px] text-ink-faint">{t.providerHint}</span>
        </div>
      </div>

      {manual ? (
        <div className="flex flex-wrap gap-3">
          <Field label={t.baseUrl} required className="min-w-[200px] flex-1">
            {(p) => <Input {...p} value={baseUrl} onChange={(e) => onBaseUrl(e.target.value)} placeholder={words.baseUrlPlaceholder} className="font-mono" />}
          </Field>
          <Field label={t.repoPath} required className="min-w-[200px] flex-1">
            {(p) => <Input {...p} value={repoPath} onChange={(e) => setRepoPath(e.target.value)} placeholder="nhom/repo" className="font-mono" />}
          </Field>
          <div className="basis-full">
            <button type="button" className="text-[12.5px] font-medium text-accent-ink hover:underline" onClick={() => setManual(false)}>{t.useUrl}</button>
          </div>
        </div>
      ) : (
        <div className="flex flex-col gap-1.5">
          <Field label={t.repoUrl} required hint={repoUrl.trim() && !parsed ? undefined : words.repoUrlHint} error={repoUrl.trim() && !parsed ? t.repoInvalid : null}>
            {(p) => (
              <Input {...p} value={repoUrl} onChange={(e) => onRepoUrl(e.target.value)} placeholder={words.repoUrlPlaceholder} autoComplete="off" spellCheck={false} className="font-mono" />
            )}
          </Field>
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[12.5px]">
            {parsed && (
              <span className="inline-flex items-center gap-1 text-ink-2">
                <IconCheck size={13} className="text-success" />
                <span className="font-mono">{t.preview(words.name, parsed.baseUrl, parsed.repoPath)}</span>
              </span>
            )}
            <button type="button" className="font-medium text-accent-ink hover:underline" onClick={switchToManual}>{t.editManual}</button>
          </div>
        </div>
      )}

      <Field label={t.mergeBranch} hint={t.mergeBranchHint} className="max-w-[360px]">
        {(p) => <Input {...p} value={mergeBranch} onChange={(e) => setMergeBranch(e.target.value)} placeholder="main" className="font-mono" maxLength={255} />}
      </Field>

      <fieldset className="flex flex-col gap-2">
        <legend className="mb-1 text-[12px] font-medium text-ink-2">{t.rulesTitle}</legend>
        <Checkbox label={t.rulePush} checked={rules.rulePushInProgress} onChange={(e) => setRules({ ...rules, rulePushInProgress: e.target.checked })} />
        <Checkbox label={t.ruleReview(words.mr)} checked={rules.ruleMrOpenedReview} onChange={(e) => setRules({ ...rules, ruleMrOpenedReview: e.target.checked })} />
        <Checkbox label={t.ruleClosed(words.mr)} checked={rules.ruleMrClosedInProgress} onChange={(e) => setRules({ ...rules, ruleMrClosedInProgress: e.target.checked })} />
        <Checkbox label={t.ruleDone} checked={rules.ruleMrMergedDone} onChange={(e) => setRules({ ...rules, ruleMrMergedDone: e.target.checked })} />
        <Checkbox label={t.rulePipeline(words.pipeline)} checked={rules.rulePipelineFailedNotify} onChange={(e) => setRules({ ...rules, rulePipelineFailedNotify: e.target.checked })} />
      </fieldset>

      {conn.connected && (
        <div className="flex items-center gap-2 text-[13px]">
          <Switch label={words.enabled} checked={enabled} onChange={setEnabled} />
          <span>{words.enabled}</span>
        </div>
      )}

      {conn.connected && provider !== savedProvider && <Alert tone="warning">{t.providerChanged(words.name)}</Alert>}

      <div className="flex flex-wrap items-center gap-2">
        <Button variant="primary" disabled={!valid} loading={save.isPending} onClick={submit}>
          {conn.connected ? t.save : t.saveConnect}
        </Button>
        {conn.connected && (
          <Button
            variant="ghost"
            loading={remove.isPending}
            onClick={async () => {
              if (await confirm({ title: t.disconnectConfirm, message: t.disconnectDesc, danger: true }))
                remove.mutate(undefined, { onSuccess: () => toast.success(t.disconnected), onError: (e) => toast.error(e) });
            }}
          >
            <IconTrash size={13} /> {t.disconnect}
          </Button>
        )}
      </div>

      {conn.connected && conn.id && (
        <>
          <WebhookSetup
            provider={savedProvider}
            connectionId={conn.id}
            secret={conn.secret ?? ""}
            regenerating={regenerate.isPending}
            onRegenerate={async () => {
              if (await confirm({ title: t.regenerateConfirm, message: t.regenerateDesc(providerName(savedProvider)), danger: true }))
                regenerate.mutate(undefined, { onSuccess: () => toast.success(t.regenerated), onError: (e) => toast.error(e) });
            }}
          />
          <p className="text-[12.5px] text-ink-2">{t.codeHint(conn.taskCodePrefix, t.p(savedProvider).mr)}</p>
          {conn.lastError && <Alert tone="warning"><span className="font-medium">{t.lastError}:</span> {conn.lastError}</Alert>}
          <Deliveries workspaceId={workspaceId} projectId={projectId} lastEventAt={conn.lastEventAt} />
        </>
      )}
    </div>
  );
}

function WebhookSetup({
  provider,
  connectionId,
  secret,
  regenerating,
  onRegenerate,
}: {
  provider: GitProvider;
  connectionId: string;
  secret: string;
  regenerating: boolean;
  onRegenerate: () => void;
}) {
  const t = useT().git;
  const words = t.p(provider);
  const copy = useCopy();
  const [show, setShow] = useState(false);
  const [origin, setOrigin] = useState("");
  useEffect(() => setOrigin(window.location.origin), []);
  const url = origin ? gitWebhookUrl(origin, connectionId, provider) : "";

  return (
    <div className="flex flex-col gap-2 rounded-md bg-surface-sunken p-3">
      <p className="text-[12.5px] font-semibold">{words.setupTitle}</p>
      <p className="text-[12.5px] text-ink-2">{words.setupSteps}</p>
      <div className="flex flex-wrap items-center gap-2">
        <span className="w-[110px] shrink-0 text-[12px] text-ink-muted">{t.webhookUrl}</span>
        <code className="min-w-0 flex-1 truncate font-mono text-[12px]">{url}</code>
        <Button size="sm" onClick={() => copy(url)} disabled={!url}><IconCopy size={13} /> {t.copy}</Button>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <span className="w-[110px] shrink-0 text-[12px] text-ink-muted">{words.secret}</span>
        <code className="min-w-0 flex-1 truncate font-mono text-[12px]">{show ? secret : `${"•".repeat(12)}${secret.slice(-4)}`}</code>
        <Button size="sm" variant="ghost" onClick={() => setShow(!show)}>{show ? t.hide : t.show}</Button>
        <Button size="sm" onClick={() => copy(secret)}><IconCopy size={13} /> {t.copy}</Button>
        <Button size="sm" variant="ghost" loading={regenerating} onClick={onRegenerate}><IconRefresh size={13} /> {t.regenerate}</Button>
      </div>
    </div>
  );
}

function Deliveries({ workspaceId, projectId, lastEventAt }: { workspaceId: string; projectId: string; lastEventAt?: string }) {
  const t = useT().git;
  const q = useGitDeliveries(workspaceId, projectId, true);
  return (
    <div className="flex flex-col gap-1">
      <div className="flex items-baseline gap-2">
        <p className="text-[12.5px] font-semibold">{t.deliveries}</p>
        {lastEventAt && <span className="text-[12px] text-ink-faint">{t.lastEvent(fmtRelative(lastEventAt))}</span>}
      </div>
      {q.isLoading ? (
        <Skeleton className="h-16" />
      ) : q.isError ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : (q.data ?? []).length === 0 ? (
        <p className="py-3 text-[12.5px] text-ink-faint">{t.noDeliveries}</p>
      ) : (
        <ul className="max-h-[260px] overflow-y-auto rounded-md border border-line">
          {(q.data ?? []).map((d) => (
            <li key={d.id} className="flex min-h-row items-center gap-2 border-b border-line-row px-3 py-1.5 text-[12.5px] last:border-b-0">
              <Badge tone={d.success ? "success" : "danger"}>{d.success ? "OK" : d.statusCode}</Badge>
              <span className="w-[100px] shrink-0 font-mono text-[12px] text-ink-muted">{d.eventType || "—"}</span>
              <span className="min-w-0 flex-1 truncate" title={d.message}>{d.message}</span>
              <span className="shrink-0 text-[11.5px] text-ink-faint" title={fmtDateTime(d.createdAt)}>{fmtRelative(d.createdAt)}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

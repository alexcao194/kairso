"use client";

import { useRef, useState } from "react";
import type { JiraImportResponse, JiraImportSummary, JiraMemberOption, RunJiraImportRequest, TaskStatus } from "@/lib/api/schema";
import { useJiraImport, useJiraMutations } from "@/lib/hooks/jira";
import { PRIORITY_META, STATUS_META, TASK_STATUSES } from "@/lib/domain/task";
import { useT } from "@/lib/i18n";
import { useToast } from "@/lib/toast/ToastProvider";
import { Modal } from "@/components/ui/Modal";
import { Button, LinkButton } from "@/components/ui/Button";
import { Alert, ErrorState, Skeleton } from "@/components/ui/feedback";
import { Checkbox, Field, Input, SegmentedControl, Select } from "@/components/ui/form";
import { IconExternal, IconFile } from "@/components/icons";

const MAX_CSV_BYTES = 50 << 20;

type Source = "csv" | "api";
type Creds = { email: string; token: string };

/** Import from Jira: pick a source, wait for the issues to be read, map them, run, see the result. */
export function JiraImportDialog({
  workspaceId,
  projectId,
  importId: initialId,
  members,
  onClose,
}: {
  workspaceId: string;
  projectId: string;
  importId: string | null;
  members: JiraMemberOption[];
  onClose: () => void;
}) {
  const t = useT().jira;
  const [importId, setImportId] = useState(initialId);
  // Kept for copying attachments: the server does not store the token.
  const [creds, setCreds] = useState<Creds>({ email: "", token: "" });
  const q = useJiraImport(workspaceId, projectId, importId);
  const imp = q.data;

  let body: React.ReactNode;
  if (!importId) {
    body = <SourceStep workspaceId={workspaceId} projectId={projectId} onStarted={(id, c) => (setCreds(c), setImportId(id))} />;
  } else if (q.isLoading) {
    body = <Skeleton className="h-40" />;
  } else if (q.isError || !imp) {
    body = <ErrorState error={q.error} onRetry={() => q.refetch()} />;
  } else if (imp.status === "fetching" || imp.status === "importing") {
    body = <Progress imp={imp} />;
  } else if (imp.status === "ready" && imp.summary) {
    body = <MappingStep key={imp.id} workspaceId={workspaceId} projectId={projectId} imp={imp} summary={imp.summary} members={members} creds={creds} onDiscarded={onClose} />;
  } else if (imp.status === "done") {
    body = <DoneStep imp={imp} projectId={projectId} onClose={onClose} />;
  } else {
    body = (
      <div className="flex flex-col gap-3">
        <Alert tone="danger">{imp.error || t.statuses.failed}</Alert>
        <div>
          <Button variant="primary" onClick={() => setImportId(null)}>{t.retry}</Button>
        </div>
      </div>
    );
  }

  return (
    <Modal open onClose={onClose} title={t.dialogTitle} width={760}>
      {body}
    </Modal>
  );
}

function SourceStep({ workspaceId, projectId, onStarted }: { workspaceId: string; projectId: string; onStarted: (id: string, c: Creds) => void }) {
  const t = useT().jira;
  const toast = useToast();
  const { readCsv, readApi } = useJiraMutations(workspaceId, projectId);
  const [source, setSource] = useState<Source>("csv");
  const fileRef = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File | null>(null);
  const [siteUrl, setSiteUrl] = useState("");
  const [email, setEmail] = useState("");
  const [token, setToken] = useState("");
  const [query, setQuery] = useState("");
  const [error, setError] = useState<string | null>(null);

  const tooBig = !!file && file.size > MAX_CSV_BYTES;
  const fail = (e: unknown) => setError(e instanceof Error ? e.message : String(e));

  const submitCsv = async () => {
    if (!file) return;
    setError(null);
    try {
      const content = await file.text();
      readCsv.mutate({ fileName: file.name, content }, { onSuccess: (r) => onStarted(r.id, { email: "", token: "" }), onError: fail });
    } catch (e) {
      toast.error(e);
    }
  };
  const submitApi = () => {
    setError(null);
    readApi.mutate(
      { baseUrl: siteUrl.trim(), email: email.trim() || undefined, apiToken: token.trim(), query: query.trim() },
      { onSuccess: (r) => onStarted(r.id, { email: email.trim(), token: token.trim() }), onError: fail },
    );
  };

  return (
    <div className="flex flex-col gap-4">
      <SegmentedControl<Source>
        label={t.stepSource}
        value={source}
        onChange={(v) => (setSource(v), setError(null))}
        options={[
          { value: "csv", label: t.sourceCsv },
          { value: "api", label: t.sourceApi },
        ]}
      />

      {source === "csv" ? (
        <div className="flex flex-col gap-3">
          <div className="flex flex-col gap-1">
            <span className="text-[12px] font-medium text-ink-2">{t.csvFile}</span>
            <div className="flex flex-wrap items-center gap-2">
              <input
                ref={fileRef}
                type="file"
                accept=".csv,text/csv"
                className="sr-only"
                aria-label={t.csvPick}
                onChange={(e) => (setFile(e.target.files?.[0] ?? null), setError(null))}
              />
              <Button onClick={() => fileRef.current?.click()}>
                <IconFile size={14} /> {t.csvPick}
              </Button>
              {file && <span className="text-[12.5px] text-ink-2">{t.csvChosen(file.name, Math.ceil(file.size / 1024))}</span>}
            </div>
            <p className="text-[12px] text-ink-faint">{t.csvHint}</p>
          </div>
          {tooBig && <Alert tone="warning">{t.csvTooBig}</Alert>}
          {error && <Alert tone="danger">{error}</Alert>}
          <div>
            <Button variant="primary" disabled={!file || tooBig} loading={readCsv.isPending} onClick={submitCsv}>{t.read}</Button>
          </div>
        </div>
      ) : (
        <div className="flex flex-col gap-3">
          <Field label={t.siteUrl} required hint={t.siteUrlHint}>
            {(p) => <Input {...p} value={siteUrl} onChange={(e) => setSiteUrl(e.target.value)} placeholder="https://congty.atlassian.net" autoComplete="off" spellCheck={false} className="font-mono" />}
          </Field>
          <div className="flex flex-wrap gap-3">
            <Field label={t.email} hint={t.emailHint} className="min-w-[220px] flex-1">
              {(p) => <Input {...p} type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="off" />}
            </Field>
            <Field label={t.token} required className="min-w-[220px] flex-1">
              {(p) => <Input {...p} type="password" value={token} onChange={(e) => setToken(e.target.value)} autoComplete="new-password" />}
            </Field>
          </div>
          <p className="-mt-1 text-[12px] text-ink-faint">
            {t.tokenHint}{" "}
            <a href="https://id.atlassian.com/manage-profile/security/api-tokens" target="_blank" rel="noreferrer" className="inline-flex items-center gap-0.5 font-medium text-accent-ink hover:underline">
              {t.tokenLink} <IconExternal size={11} />
            </a>
          </p>
          <Field label={t.query} required hint={t.queryHint}>
            {(p) => <Input {...p} value={query} onChange={(e) => setQuery(e.target.value)} placeholder="SHOP" autoComplete="off" spellCheck={false} className="font-mono" />}
          </Field>
          {error && <Alert tone="danger">{error}</Alert>}
          <div>
            <Button variant="primary" disabled={!siteUrl.trim() || !token.trim() || !query.trim()} loading={readApi.isPending} onClick={submitApi}>
              {t.connect}
            </Button>
          </div>
        </div>
      )}
    </div>
  );
}

function Progress({ imp }: { imp: JiraImportResponse }) {
  const t = useT().jira;
  const reading = imp.status === "fetching";
  const pct = imp.total > 0 ? Math.min(100, Math.round((imp.progress / imp.total) * 100)) : 0;
  return (
    <div className="flex flex-col gap-3 py-4" aria-live="polite">
      <p className="text-[13px] font-medium">{reading ? t.reading : t.importing}</p>
      <div
        role="progressbar"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={pct}
        aria-label={reading ? t.reading : t.importing}
        className="h-2 overflow-hidden rounded-full bg-hover"
      >
        <div className={`h-full rounded-full bg-accent transition-[width] ${imp.total === 0 ? "w-1/4 animate-pulse" : ""}`} style={imp.total > 0 ? { width: `${pct}%` } : undefined} />
      </div>
      <p className="text-[12.5px] text-ink-muted">
        {reading ? t.readingCount(imp.progress, imp.total) : t.importingCount(imp.progress, imp.total)}
      </p>
      <p className="text-[12px] text-ink-faint">{t.closeHint}</p>
    </div>
  );
}

function MappingStep({
  workspaceId,
  projectId,
  imp,
  summary: s,
  members,
  creds,
  onDiscarded,
}: {
  workspaceId: string;
  projectId: string;
  imp: JiraImportResponse;
  summary: JiraImportSummary;
  members: JiraMemberOption[];
  creds: Creds;
  onDiscarded: () => void;
}) {
  const t = useT().jira;
  const toast = useToast();
  const { run, discard } = useJiraMutations(workspaceId, projectId);
  const isApi = imp.source === "api";

  const [moduleBy, setModuleBy] = useState<RunJiraImportRequest["moduleBy"]>((s.moduleBy as RunJiraImportRequest["moduleBy"]) || "none");
  const [statuses, setStatuses] = useState<Record<string, string>>(() => Object.fromEntries(s.statuses.map((x) => [x.name, x.suggested])));
  const [priorities, setPriorities] = useState<Record<string, number>>(() => Object.fromEntries(s.priorities.map((x) => [x.name, x.suggested])));
  const [people, setPeople] = useState<Record<string, string>>(() => Object.fromEntries(s.people.map((x) => [x.key, x.suggested ?? ""])));
  const [comments, setComments] = useState(s.comments > 0);
  const [attachments, setAttachments] = useState(s.attachments > 0);
  const [components, setComponents] = useState(s.components > 0);
  const [skipExisting, setSkipExisting] = useState(true);
  const [email, setEmail] = useState(creds.email);
  const [token, setToken] = useState(creds.token);

  const needToken = isApi && attachments && !token.trim();
  const epicsAsModules = moduleBy === "epic" ? s.epics : 0;
  const count = Math.max(0, s.issues - epicsAsModules - (skipExisting ? s.linked : 0));

  const start = () =>
    run.mutate(
      {
        id: imp.id,
        body: {
          moduleBy,
          statuses,
          priorities,
          people,
          comments,
          attachments,
          componentsAsLabels: components,
          skipExisting,
          ...(isApi && attachments ? { email: email.trim() || undefined, apiToken: token.trim() } : {}),
        },
      },
      { onError: (e) => toast.error(e) },
    );

  const stats = [
    s.epics && t.stats.epics(s.epics),
    s.subtasks && t.stats.subtasks(s.subtasks),
    s.sprints && t.stats.sprints(s.sprints),
    s.versions && t.stats.versions(s.versions),
    s.labels && t.stats.labels(s.labels),
    s.comments && t.stats.comments(s.comments),
    s.attachments && t.stats.attachments(s.attachments),
  ].filter(Boolean);

  const memberSelect = (key: string, label: string) => (
    <Select small aria-label={label} value={people[key] ?? ""} onChange={(e) => setPeople({ ...people, [key]: e.target.value })}>
      <option value="">{t.nobody}</option>
      {members.map((m) => (
        <option key={m.id} value={m.id}>{m.email ? `${m.name} · ${m.email}` : m.name}</option>
      ))}
    </Select>
  );

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-col gap-1">
        <p className="text-[14px] font-semibold">{t.found(s.issues)}</p>
        {stats.length > 0 && <p className="text-[12.5px] text-ink-muted">{stats.join(" · ")}</p>}
        {s.account && <p className="text-[12px] text-ink-faint">{t.account(s.account)}</p>}
      </div>
      {imp.error && <Alert tone="danger"><b>{t.lastError}:</b> {imp.error}</Alert>}
      {s.linked > 0 && <Alert tone="info">{t.linked(s.linked)}</Alert>}

      {s.sample.length > 0 && (
        <details className="rounded-md border border-line">
          <summary className="cursor-pointer px-3 py-2 text-[12.5px] font-medium text-ink-2">{t.sample}</summary>
          <ul className="divide-y divide-line border-t border-line">
            {s.sample.map((x) => (
              <li key={x.key} className="flex min-h-row items-center gap-3 px-3 py-1 text-[12.5px]">
                <span className="w-24 shrink-0 font-mono text-ink-muted">{x.key}</span>
                <span className="w-20 shrink-0 truncate text-ink-faint">{x.type}</span>
                <span className="min-w-0 flex-1 truncate">{x.summary}</span>
                <span className="shrink-0 text-ink-faint">{x.status}</span>
              </li>
            ))}
          </ul>
        </details>
      )}

      <Field label={t.moduleBy} hint={t.moduleByHint} className="max-w-[420px]">
        {(p) => (
          <Select {...p} value={moduleBy} onChange={(e) => setModuleBy(e.target.value as RunJiraImportRequest["moduleBy"])}>
            <option value="epic">{t.moduleOptions.epic(s.epics)}</option>
            <option value="sprint">{t.moduleOptions.sprint(s.sprints)}</option>
            <option value="version">{t.moduleOptions.version(s.versions)}</option>
            <option value="none">{t.moduleOptions.none}</option>
          </Select>
        )}
      </Field>

      <MapTable title={t.statusMap} hint={t.statusMapHint}>
        {s.statuses.map((x) => (
          <MapRow key={x.name} name={x.name || "—"} count={x.count}>
            <Select small aria-label={x.name} value={statuses[x.name]} onChange={(e) => setStatuses({ ...statuses, [x.name]: e.target.value })}>
              {TASK_STATUSES.map((st: TaskStatus) => (
                <option key={st} value={st}>{STATUS_META[st].label}</option>
              ))}
            </Select>
          </MapRow>
        ))}
      </MapTable>

      {s.priorities.length > 0 && (
        <MapTable title={t.priorityMap}>
          {s.priorities.map((x) => (
            <MapRow key={x.name} name={x.name} count={x.count}>
              <Select small aria-label={x.name} value={String(priorities[x.name])} onChange={(e) => setPriorities({ ...priorities, [x.name]: Number(e.target.value) })}>
                {([0, 1, 2, 3] as const).map((lv) => (
                  <option key={lv} value={PRIORITY_META[lv].api}>{`${PRIORITY_META[lv].tag} · ${PRIORITY_META[lv].label}`}</option>
                ))}
              </Select>
            </MapRow>
          ))}
        </MapTable>
      )}

      {s.people.length > 0 && (
        <MapTable title={t.peopleMap} hint={t.peopleMapHint}>
          {s.people.map((x) => (
            <MapRow key={x.key} name={x.name} sub={x.email} count={x.issues}>
              {memberSelect(x.key, x.name)}
            </MapRow>
          ))}
        </MapTable>
      )}

      <fieldset className="flex flex-col gap-2">
        <legend className="mb-1 text-[12px] font-medium text-ink-2">{t.options}</legend>
        {s.comments > 0 && <Checkbox label={t.optComments(s.comments)} checked={comments} onChange={(e) => setComments(e.target.checked)} />}
        {s.attachments > 0 && (
          <Checkbox
            label={isApi ? t.optAttachmentsApi(s.attachments) : t.optAttachmentsCsv(s.attachments)}
            checked={attachments}
            onChange={(e) => setAttachments(e.target.checked)}
          />
        )}
        {s.components > 0 && <Checkbox label={t.optComponents(s.components)} checked={components} onChange={(e) => setComponents(e.target.checked)} />}
        {s.linked > 0 && <Checkbox label={t.optSkip} checked={skipExisting} onChange={(e) => setSkipExisting(e.target.checked)} />}
      </fieldset>

      {isApi && attachments && !creds.token && (
        <div className="flex flex-wrap gap-3 rounded-md border border-line p-3">
          <p className="basis-full text-[12.5px] text-ink-2">{t.tokenAgain}</p>
          <Field label={t.email} className="min-w-[200px] flex-1">
            {(p) => <Input {...p} type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="off" />}
          </Field>
          <Field label={t.token} required className="min-w-[200px] flex-1">
            {(p) => <Input {...p} type="password" value={token} onChange={(e) => setToken(e.target.value)} autoComplete="new-password" />}
          </Field>
        </div>
      )}

      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-line pt-4">
        <Button
          variant="ghost"
          loading={discard.isPending}
          onClick={() => discard.mutate(imp.id, { onSuccess: () => (toast.success(t.discarded), onDiscarded()), onError: (e) => toast.error(e) })}
        >
          {t.discard}
        </Button>
        <Button variant="primary" disabled={needToken || count === 0} loading={run.isPending} onClick={start}>
          {t.start(count)}
        </Button>
      </div>
    </div>
  );
}

function MapTable({ title, hint, children }: { title: string; hint?: string; children: React.ReactNode }) {
  const t = useT().jira;
  return (
    <div className="flex flex-col gap-1.5">
      <div>
        <h3 className="text-[13px] font-medium">{title}</h3>
        {hint && <p className="text-[12px] text-ink-faint">{hint}</p>}
      </div>
      <div role="table" aria-label={title} className="rounded-md border border-line">
        <div role="row" className="flex h-thead items-center gap-3 border-b border-line bg-hover px-3 text-[11.5px] font-medium text-ink-muted">
          <span role="columnheader" className="flex-1">{t.jiraColumn}</span>
          <span role="columnheader" className="w-[260px] shrink-0 max-sm:w-[160px]">{t.kairsoColumn}</span>
        </div>
        <div role="rowgroup" className="max-h-[280px] divide-y divide-line overflow-y-auto">{children}</div>
      </div>
    </div>
  );
}

function MapRow({ name, sub, count, children }: { name: string; sub?: string; count: number; children: React.ReactNode }) {
  const t = useT().jira;
  return (
    <div role="row" className="flex min-h-row items-center gap-3 px-3 py-1">
      <span role="cell" className="min-w-0 flex-1 text-[12.5px]">
        <span className="font-medium">{name}</span>
        {sub && <span className="ml-1.5 text-ink-faint">{sub}</span>}
        <span className="ml-1.5 text-ink-faint">· {t.issuesCount(count)}</span>
      </span>
      <span role="cell" className="w-[260px] shrink-0 max-sm:w-[160px]">{children}</span>
    </div>
  );
}

function DoneStep({ imp, projectId, onClose }: { imp: JiraImportResponse; projectId: string; onClose: () => void }) {
  const t = useT().jira;
  const r = imp.result;
  if (!r) return null;
  const parts = [
    r.modules && t.doneParts.modules(r.modules),
    r.sprints && t.doneParts.sprints(r.sprints),
    r.labels && t.doneParts.labels(r.labels),
    r.comments && t.doneParts.comments(r.comments),
    r.attachments && t.doneParts.attachments(r.attachments),
    r.skipped && t.doneParts.skipped(r.skipped),
  ].filter(Boolean);
  return (
    <div className="flex flex-col gap-3">
      <p className="text-[14px] font-semibold">{t.doneTitle}</p>
      <p className="text-[13px]">{t.doneCreated(r.created, r.firstCode ?? "", r.lastCode ?? "")}</p>
      {parts.length > 0 && <p className="text-[12.5px] text-ink-muted">{parts.join(" · ")}</p>}
      {r.warnings && r.warnings.length > 0 && (
        <Alert tone="warning">
          <b>{t.warnings}</b>
          <ul className="mt-1 list-disc pl-4">
            {r.warnings.map((w) => <li key={w}>{w}</li>)}
          </ul>
        </Alert>
      )}
      <div className="flex flex-wrap gap-2 pt-2">
        <LinkButton variant="primary" href={`/projects/${projectId}/tasks`}>{t.openTasks}</LinkButton>
        <Button onClick={onClose}>{t.close}</Button>
      </div>
    </div>
  );
}

"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import type { TaskResponse } from "@/lib/api/schema";
import { localDateKey, isOverdue } from "@/lib/domain/task";
import { fmtDateTime, fmtRelative } from "@/lib/domain/format";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { useToast } from "@/lib/toast/ToastProvider";
import {
  endOfDayISO,
  startOfDayISO,
  useCreateLabel,
  useDeleteTask,
  useProjectLabels,
  useProjectMembers,
  useProjectModules,
  useSyncTaskFaultHolders,
  useSyncTaskLabels,
  useSyncTaskWorkers,
  useTask,
  useUpdateTask,
  type TaskPatch,
} from "@/lib/hooks/tasks";
import { useAttachmentMutations, useSubtasks, useTaskAttachments, useTaskFeedbacks, useTaskHistory } from "@/lib/hooks/taskExtras";
import { uploadFile } from "@/lib/upload";
import { Avatar } from "@/components/ui/Avatar";
import { Badge, EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { Button, IconButton } from "@/components/ui/Button";
import { Input } from "@/components/ui/form";
import { MarkdownEditor } from "@/components/ui/MarkdownEditor";
import { MarkdownView } from "@/components/ui/MarkdownView";
import { Menu } from "@/components/ui/Popover";
import { Tabs } from "@/components/ui/Tabs";
import { useConfirm } from "@/components/ui/Confirm";
import { StatusChip } from "./StatusChip";
import { PriorityTag } from "./PriorityTag";
import { DateField, LabelPicker, ModulePicker, PeoplePicker, PriorityPicker, StatusPicker } from "./pickers";
import { AttachmentLink, CommentComposer, CommentList } from "./TaskComments";
import { useDialogs } from "@/components/dialogs/DialogProvider";
import { TaskCodeButtons, TaskCodeLinks } from "@/components/git/TaskCodeLinks";
import {
  IconAlert,
  IconArchive,
  IconChevronDown,
  IconChevronUp,
  IconClose,
  IconCopy,
  IconEdit,
  IconMaximize, IconMinimize,
  IconMore,
  IconPaperclip,
  IconPlus,
  IconTrash,
} from "@/components/icons";
import { tr } from "@/lib/i18n";
import { liveLabels } from "@/lib/i18n/live";

const FIELD_LABEL: Record<string, string> = liveLabels(() => tr().taskField);

const Row = ({ label, children }: { label: string; children: React.ReactNode }) => (
  <div className="flex min-h-8 items-start gap-3 max-sm:flex-col max-sm:gap-1">
    <span className="w-[108px] shrink-0 pt-1.5 text-[12px] text-ink-muted">{label}</span>
    <div className="min-w-0 flex-1">{children}</div>
  </div>
);

const dateKey = (iso?: string) => (iso ? localDateKey(new Date(iso)) : "");

export function TaskDetailPanel({
  taskId,
  variant = "panel",
  onClose,
  onPrev,
  onNext,
}: {
  taskId: string;
  variant?: "panel" | "page";
  onClose?: () => void;
  onPrev?: () => void;
  onNext?: () => void;
}) {
  const task = useTask(taskId);
  if (task.isLoading) return <Shell variant={variant}><PanelSkeleton /></Shell>;
  if (task.isError || !task.data)
    return (
      <Shell variant={variant} onClose={onClose}>
        <ErrorState error={task.error ?? new Error(tr().taskDetail.notFound)} onRetry={() => task.refetch()} />
      </Shell>
    );
  return <Loaded task={task.data} variant={variant} onClose={onClose} onPrev={onPrev} onNext={onNext} />;
}

function Shell({ variant, children, onClose }: { variant: "panel" | "page"; children: React.ReactNode; onClose?: () => void }) {
  return (
    <aside
      aria-label={tr().taskDetail.title}
      className={
        variant === "panel"
          ? "flex h-full w-panel shrink-0 flex-col border-l border-line bg-surface max-lg:fixed max-lg:inset-y-0 max-lg:right-0 max-lg:z-40 max-lg:w-full max-lg:max-w-[480px] max-lg:shadow-overlay max-sm:max-w-none"
          : "mx-auto flex h-full w-full max-w-[760px] flex-col bg-surface"
      }
    >
      {onClose && (
        <div className="flex justify-end p-2">
          <IconButton label={tr().taskDetail.close} variant="ghost" size="sm" onClick={onClose}>
            <IconClose size={14} />
          </IconButton>
        </div>
      )}
      {children}
    </aside>
  );
}

const PanelSkeleton = () => (
  <div className="flex flex-col gap-4 p-5" role="status" aria-label={tr().taskDetail.loading}>
    <Skeleton className="h-4 w-24" />
    <Skeleton className="h-7 w-4/5" />
    <Skeleton className="h-8 w-full" />
    {[0, 1, 2, 3, 4, 5].map((i) => <Skeleton key={i} className="h-6 w-full" />)}
  </div>
);

function Loaded({
  task,
  variant,
  onClose,
  onPrev,
  onNext,
}: {
  task: TaskResponse;
  variant: "panel" | "page";
  onClose?: () => void;
  onPrev?: () => void;
  onNext?: () => void;
}) {
  const { workspaceId, isManager, projectById } = useWorkspace();
  const router = useRouter();
  const toast = useToast();
  const confirm = useConfirm();
  const { openCreateTask } = useDialogs();
  const update = useUpdateTask();
  const del = useDeleteTask();
  const syncLabels = useSyncTaskLabels();
  const syncWorkers = useSyncTaskWorkers();
  const syncFault = useSyncTaskFaultHolders();

  const members = useProjectMembers(workspaceId, task.projectId);
  const labels = useProjectLabels(workspaceId, task.projectId);
  const modules = useProjectModules(workspaceId, task.projectId);
  const createLabel = useCreateLabel(workspaceId, task.projectId);
  const project = projectById(task.projectId);

  const [tab, setTab] = useState<"comments" | "subtasks" | "history">("comments");
  const [title, setTitle] = useState(task.title);
  useEffect(() => setTitle(task.title), [task.title, task.id]);

  const people = useMemo(
    () => (members.data ?? []).map((m) => ({ id: m.userId, name: m.userName, avatar: m.userAvatar, alias: m.userAlias })),
    [members.data],
  );
  const asMap = (l: Array<{ user: { id: string }; weight: number }> | undefined) => Object.fromEntries((l ?? []).map((x) => [x.user.id, x.weight]));

  // Fields save as soon as they change; say so, since only the description has its own Save button.
  const patch = (p: TaskPatch) => update.mutate({ id: task.id, patch: p }, { onSuccess: () => toast.success(tr().taskDetail.saved), onError: (e) => toast.error(e) });
  const fail = { onError: (e: unknown) => toast.error(e) };

  const link = typeof window === "undefined" ? "" : `${window.location.origin}/projects/${task.projectId}/tasks?task=${task.id}`;
  const overdue = isOverdue(task);

  return (
    <Shell variant={variant}>
      <header className="flex h-topbar shrink-0 items-center gap-1 border-b border-line px-3">
        <TaskCodeButtons task={task} />
        {project && <span className="truncate text-[12px] text-ink-faint">· {project.name}</span>}
        <span className="flex-1" />
        {onPrev && (
          <IconButton label={tr().taskDetail.prev} variant="ghost" size="sm" onClick={onPrev}>
            <IconChevronUp size={14} />
          </IconButton>
        )}
        {onNext && (
          <IconButton label={tr().system.words.nextTask} variant="ghost" size="sm" onClick={onNext}>
            <IconChevronDown size={14} />
          </IconButton>
        )}
        <IconButton
          label={tr().taskDetail.copyLink}
          variant="ghost"
          size="sm"
          onClick={() => navigator.clipboard.writeText(link).then(() => toast.success(tr().taskDetail.copied), () => toast.error(tr().taskDetail.copyFailed))}
        >
          <IconCopy size={14} />
        </IconButton>
        {variant === "panel" ? (
          <IconButton label={tr().taskDetail.openFull} variant="ghost" size="sm" onClick={() => router.push(`/projects/${task.projectId}/tasks/${task.id}`)}>
            <IconMaximize size={14} />
          </IconButton>
        ) : (
          <IconButton label={tr().taskDetail.openPanel} variant="ghost" size="sm" onClick={() => router.push(`/projects/${task.projectId}/tasks?task=${task.id}`)}>
            <IconMinimize size={14} />
          </IconButton>
        )}
        <Menu
          align="end"
          trigger={({ ref, open: _o, ...p }) => (
            <IconButton ref={ref} label={tr().taskDetail.more} variant="ghost" size="sm" {...p}>
              <IconMore size={14} />
            </IconButton>
          )}
          items={[
            { label: tr().taskDetail.newSubtask, icon: <IconPlus size={14} />, onSelect: () => openCreateTask({ projectId: task.projectId, parentId: task.id, moduleId: task.moduleId }) },
            { label: task.archived ? tr().taskDetail.unarchive : tr().taskDetail.archive, icon: <IconArchive size={14} />, onSelect: () => patch({ archived: !task.archived }) },
            ...(isManager
              ? [{
                  label: tr().taskDetail.delete,
                  icon: <IconTrash size={14} />,
                  danger: true,
                  separated: true,
                  onSelect: async () => {
                    if (!(await confirm({ title: tr().taskDetail.confirmDelete(task.code), message: tr().taskDetail.deleteDesc, danger: true }))) return;
                    del.mutate(task.id, { onSuccess: () => { toast.success(tr().taskDetail.deleted); onClose ? onClose() : router.replace(`/projects/${task.projectId}/tasks`); }, ...fail });
                  },
                }]
              : []),
          ]}
        />
        {onClose && (
          <IconButton label={tr().taskDetail.close} variant="ghost" size="sm" onClick={onClose}>
            <IconClose size={14} />
          </IconButton>
        )}
      </header>

      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="flex flex-col gap-4 p-5">
          {task.archived && <Badge tone="warning">{tr().taskDetail.archived}</Badge>}
          <div>
            <label htmlFor="task-title" className="sr-only">
              {tr().taskDetail.taskTitle}
            </label>
            <textarea
              id="task-title"
              value={title}
              rows={1}
              onChange={(e) => setTitle(e.target.value)}
              onBlur={() => {
                const t = title.trim();
                if (!t) setTitle(task.title);
                else if (t !== task.title) patch({ title: t });
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter") (e.preventDefault(), e.currentTarget.blur());
                if (e.key === "Escape") (setTitle(task.title), e.currentTarget.blur());
              }}
              className="w-full resize-none rounded-md border border-transparent bg-transparent px-1 py-0.5 text-[18px] font-semibold leading-snug text-ink outline-none hover:border-line focus:border-accent"
              style={{ fieldSizing: "content" } as React.CSSProperties}
            />
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <StatusPicker value={task.status} onChange={(status) => patch({ status })} />
            <PriorityPicker value={task.priority} onChange={(priority) => patch({ priority })} />
            <PeoplePicker
              title={tr().taskDetail.workers}
              emptyLabel={tr().taskDetail.unassigned}
              people={people}
              value={asMap(task.workers)}
              onChange={(v) => syncWorkers.mutate({ task, people: v }, fail)}
            />
            {overdue && (
              <Badge tone="danger">
                <IconAlert size={11} /> {tr().taskDetail.overdue}
              </Badge>
            )}
            {task.returnCount > 0 && <Badge tone="warning">{tr().taskDetail.returned(task.returnCount)}</Badge>}
          </div>

          <div className="flex flex-col gap-1">
            <Row label={tr().system.words.module}>
              <ModulePicker bare modules={modules.data ?? []} value={task.moduleId} onChange={(id) => patch({ moduleId: id })} />
            </Row>
            <Row label={tr().taskDetail.labels}>
              <LabelPicker
                bare
                labels={labels.data ?? []}
                value={(task.labels ?? []).map((l) => l.id)}
                onChange={(ids) => syncLabels.mutate({ task, labelIds: ids }, fail)}
                onCreate={async (name, color) => {
                  try {
                    return await createLabel.mutateAsync({ name, color });
                  } catch (e) {
                    toast.error(e);
                  }
                }}
              />
            </Row>
            <Row label={tr().taskDetail.faultHolders}>
              <PeoplePicker
                bare
                title={tr().taskDetail.faultHolders}
                emptyLabel={tr().taskDetail.noneSet}
                people={people}
                value={asMap(task.faultHolders)}
                onChange={(v) => syncFault.mutate({ task, people: v }, fail)}
              />
            </Row>
            <Row label={tr().taskDetail.start}>
              <DateField label={tr().taskDetail.startDate} value={dateKey(task.startDate)} onChange={(v) => patch({ startDate: v ? startOfDayISO(v) : null })} />
            </Row>
            <Row label={tr().taskDetail.dueShort}>
              <DateField label={tr().taskDetail.due} value={dateKey(task.endDate)} min={dateKey(task.startDate) || undefined} onChange={(v) => patch({ endDate: v ? endOfDayISO(v) : null })} />
            </Row>
            <Row label={tr().taskDetail.estimate}>
              <EstimateField value={task.estimation} onCommit={(n) => patch({ estimation: n })} />
            </Row>
          </div>

          <Description task={task} onSave={(d) => patch({ description: d })} />
          <Attachments taskId={task.id} />
          <TaskCodeLinks task={task} workspaceId={workspaceId} />
          <LinkedFeedback task={task} />
        </div>

        <Tabs
          label={tr().taskDetail.title}
          value={tab}
          onChange={setTab}
          className="sticky top-0 z-10 bg-surface px-3"
          tabs={[
            { value: "comments", label: tr().taskDetail.comments },
            { value: "subtasks", label: tr().system.words.subtasks },
            { value: "history", label: tr().taskDetail.history },
          ]}
        />
        {tab === "comments" && <CommentList taskId={task.id} />}
        {tab === "subtasks" && <Subtasks task={task} />}
        {tab === "history" && <History taskId={task.id} />}
      </div>
      {tab === "comments" && <CommentComposer taskId={task.id} />}
    </Shell>
  );
}

function EstimateField({ value, onCommit }: { value: number; onCommit: (n: number) => void }) {
  const [v, setV] = useState(String(value || ""));
  useEffect(() => setV(String(value || "")), [value]);
  return (
    <Input
      small
      type="number"
      min={0}
      aria-label={tr().taskDetail.estimate}
      className="w-24 font-mono"
      value={v}
      placeholder="0"
      onChange={(e) => setV(e.target.value)}
      onBlur={() => {
        const n = Math.max(0, Math.round(Number(v) || 0));
        if (n !== value) onCommit(n);
      }}
      onKeyDown={(e) => e.key === "Enter" && e.currentTarget.blur()}
    />
  );
}

function Description({ task, onSave }: { task: TaskResponse; onSave: (d: string) => void }) {
  const [editing, setEditing] = useState(false);
  const [text, setText] = useState(task.description ?? "");
  useEffect(() => setText(task.description ?? ""), [task.description, task.id]);
  const save = () => (onSave(text.trim()), setEditing(false));

  if (editing)
    return (
      <div className="flex flex-col gap-2">
        <p className="text-[12px] font-medium text-ink-2">{tr().taskDetail.description}</p>
        <MarkdownEditor
          autoFocus
          label={tr().taskDetail.descriptionLabel}
          height={260}
          value={text}
          onChange={setText}
          onSubmit={save}
          placeholder={tr().taskDetail.mdHint}
          onUploadImage={async (f) => (await uploadFile(f, "task_file", task.id)).fileUrl}
        />
        <div className="flex items-center gap-2">
          <Button size="sm" variant="primary" onClick={save}>{tr().taskDetail.save}</Button>
          <Button size="sm" onClick={() => (setText(task.description ?? ""), setEditing(false))}>{tr().taskDetail.cancel}</Button>
          <span className="ml-auto text-[11px] text-ink-faint max-sm:hidden">{tr().taskDetail.saveShortcut}</span>
        </div>
      </div>
    );
  return (
    <div>
      <div className="mb-1 flex items-center">
        <p className="text-[12px] font-medium text-ink-2">{tr().taskDetail.description}</p>
        <Button size="sm" variant="ghost" className="ml-auto" onClick={() => setEditing(true)}>
          <IconEdit size={12} /> {task.description ? tr().taskDetail.edit : tr().taskDetail.addDescription}
        </Button>
      </div>
      <MarkdownView source={task.description} placeholder={tr().taskDetail.noDescription} />
    </div>
  );
}

function Attachments({ taskId }: { taskId: string }) {
  const toast = useToast();
  const confirm = useConfirm();
  const list = useTaskAttachments(taskId);
  const { add, remove } = useAttachmentMutations(taskId);
  const ref = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);

  const onFiles = async (files: FileList | null) => {
    if (!files?.length) return;
    setBusy(true);
    try {
      for (const f of files) {
        const up = await uploadFile(f, "task_file", taskId);
        await add.mutateAsync({ fileName: up.fileName, fileUrl: up.fileUrl, contentType: up.contentType, sizeBytes: up.sizeBytes });
      }
    } catch (e) {
      toast.error(e);
    } finally {
      setBusy(false);
      if (ref.current) ref.current.value = "";
    }
  };

  return (
    <div>
      <div className="mb-1.5 flex items-center gap-2">
        <p className="text-[12px] font-medium text-ink-2">{tr().taskDetail.attachments(list.data?.length ?? 0)}</p>
        <input ref={ref} type="file" multiple className="sr-only" aria-label={tr().taskDetail.pickFile} onChange={(e) => onFiles(e.target.files)} />
        <Button size="sm" variant="ghost" loading={busy} onClick={() => ref.current?.click()}>
          <IconPaperclip size={13} /> {tr().taskDetail.addFile}
        </Button>
      </div>
      {list.data && list.data.length > 0 && (
        <ul className="flex flex-wrap gap-2">
          {list.data.map((a) => (
            <li key={a.id} className="group flex items-center gap-1">
              <AttachmentLink url={a.fileUrl} name={a.fileName} type={a.contentType} size={a.sizeBytes} />
              <button
                type="button"
                aria-label={tr().taskDetail.deleteOf(a.fileName)}
                onClick={async () => {
                  if (await confirm({ title: tr().taskDetail.deleteAttachment, message: a.fileName, danger: true })) remove.mutate(a.id, { onError: (e) => toast.error(e) });
                }}
                className="text-ink-faint opacity-0 hover:text-danger focus:opacity-100 group-hover:opacity-100"
              >
                <IconClose size={12} />
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function LinkedFeedback({ task }: { task: TaskResponse }) {
  const [open, setOpen] = useState(false);
  const q = useTaskFeedbacks(task.id, open);
  if (!task.linkedFeedbackCount) return null;
  return (
    <div>
      <button type="button" aria-expanded={open} onClick={() => setOpen((o) => !o)} className="flex items-center gap-1.5 text-[12.5px] font-medium text-accent-ink">
        {open ? <IconChevronUp size={12} /> : <IconChevronDown size={12} />}
        {tr().taskDetail.linkedFeedback(task.linkedFeedbackCount)}
      </button>
      {open && (
        <ul className="mt-2 flex flex-col gap-2">
          {(q.data ?? []).map((f) => (
            <li key={f.id} className="rounded-md border border-line p-2.5 text-[12.5px]">
              <div className="flex items-center gap-2">
                <span className="font-mono text-[11px] text-ink-faint">{f.code}</span>
                <span className="font-medium">{f.featureName}</span>
                <Badge className="ml-auto">{f.submitterName}</Badge>
              </div>
              <p className="mt-1 line-clamp-3 text-ink-2">{f.content}</p>
            </li>
          ))}
          {q.isLoading && <Skeleton className="h-14" />}
        </ul>
      )}
    </div>
  );
}

function Subtasks({ task }: { task: TaskResponse }) {
  const { workspaceId } = useWorkspace();
  const { openCreateTask } = useDialogs();
  const q = useSubtasks(workspaceId, task.projectId, task.id);
  return (
    <div className="p-4">
      {q.isLoading && <Skeleton className="h-9" />}
      {q.data?.length === 0 && <EmptyState title={tr().taskDetail.noSubtasks} className="py-6" />}
      <ul className="flex flex-col">
        {(q.data ?? []).map((s) => (
          <li key={s.id}>
            <Link href={`/projects/${s.projectId}/tasks?task=${s.id}`} className="flex h-9 items-center gap-2 rounded-md px-2 hover:bg-hover">
              <span className="font-mono text-[12px] text-ink-faint">{s.code}</span>
              <span className="min-w-0 flex-1 truncate text-[13px]">{s.title}</span>
              <PriorityTag priority={s.priority} showLabel={false} />
              <StatusChip status={s.status} size="sm" />
            </Link>
          </li>
        ))}
      </ul>
      <Button size="sm" className="mt-2" onClick={() => openCreateTask({ projectId: task.projectId, parentId: task.id, moduleId: task.moduleId })}>
        <IconPlus size={13} /> {tr().taskDetail.addSubtask}
      </Button>
    </div>
  );
}

function History({ taskId }: { taskId: string }) {
  const { memberById } = useWorkspace();
  const q = useTaskHistory(taskId);
  if (q.isLoading) return <div className="p-4"><Skeleton className="h-24" /></div>;
  if (q.isError) return <ErrorState error={q.error} onRetry={() => q.refetch()} />;
  if (!q.data?.length) return <EmptyState title={tr().taskDetail.noHistory} className="py-8" />;

  const show = (field: string, v?: string) => {
    if (!v) return "—";
    if (field === "workers" || field === "fault_holders") return memberById(v)?.userName ?? tr().taskDetail.aMember;
    if (field === "status") return tr().taskStatus[v as keyof ReturnType<typeof tr>["taskStatus"]] ?? v;
    if (/date/i.test(field)) return fmtDateTime(v);
    return v.length > 60 ? `${v.slice(0, 60)}…` : v;
  };

  return (
    <ul className="flex flex-col gap-3 p-4">
      {q.data.map((h) => (
        <li key={h.id} className="flex gap-2.5 text-[12.5px]">
          <Avatar link person={{ id: h.changedBy.id, name: h.changedBy.name, avatar: h.changedBy.avatar }} />
          <div className="min-w-0 flex-1">
            <p className="text-ink-2">
              <span className="font-medium text-ink">{h.changedBy.name}</span> {tr().taskDetail.changed}{" "}
              <span className="font-medium">{FIELD_LABEL[h.field] ?? h.field}</span>
              {h.field === "workers" || h.field === "fault_holders" ? (
                <> — {h.newValue ? tr().taskDetail.added : tr().taskDetail.removed} <span className="font-medium">{show(h.field, h.newValue ?? h.oldValue)}</span></>
              ) : h.field === "description" ? null : (
                <> {tr().taskDetail.from} <span className="text-ink-muted">{show(h.field, h.oldValue)}</span> {tr().taskDetail.to} <span className="font-medium">{show(h.field, h.newValue)}</span></>
              )}
            </p>
            <p className="text-[11.5px] text-ink-faint">{fmtRelative(h.createdAt)}</p>
          </div>
        </li>
      ))}
    </ul>
  );
}

"use client";

import { useEffect, useId, useMemo, useRef, useState, type CSSProperties } from "react";
import type { ModuleResponse, TaskResponse, TaskStatus } from "@/lib/api/schema";
import { COLUMN_META, COLUMN_ORDER, type ColumnKey, type TaskGroup, type TaskSeed } from "@/lib/domain/taskView";
import { isOverdue, STATUS_META } from "@/lib/domain/task";
import { fmtDayMonth, projectColor } from "@/lib/domain/format";
import { useUpdateTask, type TaskPatch } from "@/lib/hooks/tasks";
import { useToast } from "@/lib/toast/ToastProvider";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { IconButton } from "@/components/ui/Button";
import { AvatarGroup } from "@/components/ui/Avatar";
import { Badge } from "@/components/ui/feedback";
import { DueDate } from "@/components/kairso/DueDate";
import { ModuleChip } from "@/components/kairso/ModuleChip";
import { LabelChip } from "@/components/kairso/LabelChip";
import { StatusGlyph } from "@/components/kairso/StatusChip";
import { PriorityPicker, StatusPicker } from "@/components/kairso/pickers";
import { IconAlert, IconChat, IconChevronDown, IconChevronRight, IconPlus } from "@/components/icons";
import { tr } from "@/lib/i18n";

const H_BAND = 40;
/** Blank space above every group but the first. */
const H_GAP = 28;
const H_ROW = 46;
const OVERSCAN = 8;

type Row =
  | { kind: "group"; group: TaskGroup; h: number }
  | { kind: "task"; task: TaskResponse; first: boolean; h: number }
  | { kind: "add"; key: string; seed: TaskSeed; first: boolean; h: number };

export function TaskTable({
  groups,
  columns,
  modules,
  selectedId,
  onOpen,
  onAdd,
  emptyMessage = tr().taskTable.none,
}: {
  groups: TaskGroup[];
  columns: ColumnKey[];
  modules: ModuleResponse[];
  selectedId?: string | null;
  onOpen: (task: TaskResponse) => void;
  onAdd?: (title: string, seed: TaskSeed) => Promise<void>;
  emptyMessage?: string;
}) {
  const { projectById } = useWorkspace();
  const update = useUpdateTask();
  const toast = useToast();
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
  /** Group whose empty body was opened with the + on its band. */
  const [adding, setAdding] = useState<string | null>(null);
  const scroller = useRef<HTMLDivElement>(null);
  const [scrollTop, setScrollTop] = useState(0);
  const [viewH, setViewH] = useState(800);

  const cols = COLUMN_ORDER.filter((c) => columns.includes(c));
  // Codes start with the project's prefix, which can be long: widen the column to fit (13px ≈ 8.2px a letter).
  const codeWidth = useMemo(() => {
    const longest = groups.reduce((n, g) => g.tasks.reduce((m, t) => Math.max(m, t.code.length), n), 0);
    return Math.min(200, Math.max(84, Math.ceil((longest + 1) * 8.2) + 8));
  }, [groups]);
  const widthOf = (c: ColumnKey) => (c === "code" ? `${codeWidth}px` : COLUMN_META[c].width);
  const template = cols.map(widthOf).join(" ");
  const minWidth = 40 + cols.reduce((w, c) => w + (parseInt(widthOf(c).match(/\d+/)?.[0] ?? "100", 10) + 12), 0);

  const moduleName = useMemo(() => new Map(modules.map((m) => [m.id, m.name])), [modules]);

  const rows = useMemo<Row[]>(() => {
    const out: Row[] = [];
    for (const g of groups) {
      out.push({ kind: "group", group: g, h: out.length ? H_BAND + H_GAP : H_BAND });
      if (collapsed.has(g.key)) continue;
      g.tasks.forEach((t, i) => out.push({ kind: "task", task: t, first: i === 0, h: H_ROW }));
      // An empty group is just its band until someone adds to it.
      if (onAdd && (g.tasks.length > 0 || adding === g.key)) out.push({ kind: "add", key: g.key, seed: g.seed ?? {}, first: g.tasks.length === 0, h: H_ROW });
    }
    if (onAdd && groups.length === 0) out.push({ kind: "add", key: "", seed: {}, first: true, h: H_ROW });
    return out;
  }, [groups, collapsed, onAdd, adding]);

  const offsets = useMemo(() => {
    const o: number[] = [];
    let y = 0;
    for (const r of rows) (o.push(y), (y += r.h));
    return { tops: o, total: y };
  }, [rows]);

  const virtual = rows.length > 200;
  let first = 0;
  let last = rows.length - 1;
  if (virtual) {
    const lo = scrollTop;
    const hi = scrollTop + viewH;
    first = Math.max(0, offsets.tops.findIndex((t, i) => t + rows[i].h >= lo) - OVERSCAN);
    let l = first;
    while (l < rows.length && offsets.tops[l] < hi) l++;
    last = Math.min(rows.length - 1, l + OVERSCAN);
  }

  const patch = (task: TaskResponse, p: TaskPatch) =>
    update.mutate({ id: task.id, patch: p }, { onError: (e) => toast.error(e) });

  const total = groups.reduce((n, g) => n + g.tasks.length, 0);

  return (
    <div
      ref={scroller}
      onScroll={(e) => {
        setScrollTop(e.currentTarget.scrollTop);
        setViewH(e.currentTarget.clientHeight);
      }}
      role="table"
      aria-label={tr().taskTable.list}
      aria-rowcount={total}
      className="min-h-0 flex-1 overflow-auto bg-surface"
    >
      <div style={{ minWidth }}>
        <div
          role="row"
          style={{ gridTemplateColumns: template }}
          className="sticky top-0 z-10 grid h-thead items-center gap-3 bg-surface px-5 text-[13px] font-medium text-ink-faint"
        >
          {cols.map((c) => (
            <span role="columnheader" key={c} className="truncate">
              {COLUMN_META[c].label}
            </span>
          ))}
        </div>

        {total === 0 && !onAdd && <p className="px-4 py-10 text-center text-[14px] text-ink-muted">{emptyMessage}</p>}

        <div style={virtual ? { height: offsets.total, position: "relative" } : undefined}>
          {rows.slice(first, last + 1).map((row, i) => {
            const idx = first + i;
            const pos: CSSProperties | undefined = virtual
              ? { position: "absolute", top: offsets.tops[idx], left: 0, right: 0, height: row.h }
              : undefined;
            if (row.kind === "group") {
              const isOpen = !collapsed.has(row.group.key);
              const status = row.group.key in STATUS_META ? STATUS_META[row.group.key as TaskStatus] : undefined;
              const tint = status?.dot ?? row.group.dot;
              return (
                <div
                  key={`g-${row.group.key}`}
                  style={{ height: row.h, ...pos }}
                  className="flex items-end px-3"
                >
                  <div
                    className="flex w-full items-center rounded-md bg-group-header pr-1"
                    style={{ height: H_BAND, background: tint && `color-mix(in srgb, ${tint} 13%, var(--surface))` }}
                  >
                  <button
                    type="button"
                    aria-expanded={isOpen}
                    onClick={() =>
                      setCollapsed((s) => {
                        const n = new Set(s);
                        if (n.has(row.group.key)) n.delete(row.group.key);
                        else n.add(row.group.key);
                        return n;
                      })
                    }
                    className="flex h-full min-w-0 flex-1 items-center gap-2 px-2 text-left text-[15px] font-semibold text-ink"
                  >
                    {status
                      ? <StatusGlyph status={row.group.key as TaskStatus} />
                      : row.group.dot && <span className="size-2.5 rounded-[3px]" style={{ background: row.group.dot }} aria-hidden="true" />}
                    <span style={status && { color: status.fg }}>{row.group.label}</span>
                    <span className="font-medium tabular-nums text-ink-muted">{row.group.tasks.length}</span>
                    {isOpen ? <IconChevronDown size={13} className="text-ink-muted" /> : <IconChevronRight size={13} className="text-ink-muted" />}
                  </button>
                  {onAdd && (
                    <IconButton
                      size="sm"
                      variant="ghost"
                      label={`${tr().taskTable.add}: ${row.group.label}`}
                      onClick={() => {
                        setCollapsed((s) => { const n = new Set(s); n.delete(row.group.key); return n; });
                        setAdding(row.group.key);
                      }}
                    >
                      <IconPlus size={14} />
                    </IconButton>
                  )}
                  </div>
                </div>
              );
            }
            if (row.kind === "add") {
              return (
                <div key={`add-${row.key}`} style={{ height: row.h, ...pos }} className={row.first ? "" : "border-t border-line-row"}>
                  <AddRow editing={adding === row.key} setEditing={(on) => setAdding(on ? row.key : null)} onAdd={(title) => onAdd!(title, row.seed)} />
                </div>
              );
            }
            const t = row.task;
            const selected = t.id === selectedId;
            return (
              <div
                key={t.id}
                role="row"
                aria-selected={selected}
                style={{ gridTemplateColumns: template, height: row.h, ...pos }}
                className={`relative grid items-center gap-3 px-5 text-[14px] ${row.first ? "" : "border-t border-line-row"} ${
                  selected ? "bg-accent-soft" : "hover:bg-row-hover"
                } ${t.archived ? "opacity-60" : ""}`}
              >
                {cols.map((c) => (
                  <div role="cell" key={c} className="min-w-0">
                    {renderCell(c, t, { moduleName, projectName: (id) => projectById(id)?.name, onOpen, patch, dueShown: columns.includes("due") })}
                  </div>
                ))}
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}

function renderCell(
  c: ColumnKey,
  t: TaskResponse,
  x: {
    moduleName: Map<string, string>;
    projectName: (id: string) => string | undefined;
    onOpen: (t: TaskResponse) => void;
    patch: (t: TaskResponse, p: TaskPatch) => void;
    dueShown: boolean;
  },
) {
  switch (c) {
    case "code":
      return <span className="tabular-nums text-[13px] text-ink-faint">{t.code}</span>;
    case "title":
      return (
        <span className="flex min-w-0 items-center gap-1.5">
          <button type="button" onClick={() => x.onOpen(t)} className="min-w-0 truncate text-left font-medium text-ink hover:text-accent-ink">
            {t.title}
          </button>
          {/* The due column already says how late a task is. */}
          {!x.dueShown && isOverdue(t) && <span className="shrink-0 text-[13px] font-semibold text-danger" title={tr().taskTable.overdueHint}>{tr().taskTable.overdue}</span>}
        </span>
      );
    case "status":
      return <StatusPicker bare value={t.status} onChange={(status) => x.patch(t, { status })} />;
    case "priority":
      return <PriorityPicker bare value={t.priority} onChange={(priority) => x.patch(t, { priority })} />;
    case "module":
      return <ModuleChip name={t.moduleId ? x.moduleName.get(t.moduleId) : undefined} />;
    case "workers":
      return <AvatarGroup link people={(t.workers ?? []).map((w) => ({ id: w.user.id, name: w.user.name, avatar: w.user.avatar }))} />;
    case "faultHolders":
      return <AvatarGroup link people={(t.faultHolders ?? []).map((w) => ({ id: w.user.id, name: w.user.name, avatar: w.user.avatar }))} />;
    case "due":
      return <DueDate date={t.endDate} status={t.status} />;
    case "start":
      return <span className="tabular-nums text-[13px] text-ink-muted">{t.startDate ? fmtDayMonth(t.startDate) : "—"}</span>;
    case "estimate":
      return <span className="tabular-nums text-[13px] text-ink-muted">{t.estimation ? `${t.estimation}h` : "—"}</span>;
    case "returnCount":
      return <ReturnCountCell value={t.returnCount} onCommit={(n) => x.patch(t, { returnCount: n })} />;
    case "labels":
      return (
        <span className="flex gap-1 overflow-hidden">
          {(t.labels ?? []).slice(0, 2).map((l) => (
            <LabelChip key={l.id} name={l.name} color={l.color} />
          ))}
          {(t.labels ?? []).length > 2 && <span className="text-[12px] text-ink-faint">+{t.labels.length - 2}</span>}
        </span>
      );
    case "project": {
      const name = x.projectName(t.projectId);
      return (
        <span className="flex items-center gap-1.5 truncate text-[13px] text-ink-2">
          <span className="size-2.5 shrink-0 rounded-[3px]" style={{ background: projectColor(t.projectId) }} />
          <span className="truncate">{name ?? "—"}</span>
        </span>
      );
    }
    case "alert":
      return isOverdue(t) ? (
        <Badge tone="danger">
          <IconAlert size={11} /> {tr().taskTable.overdue}
        </Badge>
      ) : (
        <span className="text-ink-disabled">—</span>
      );
    case "feedback":
      return t.linkedFeedbackCount > 0 ? <Badge tone="accent">{t.linkedFeedbackCount} feedback</Badge> : <span className="text-ink-disabled">—</span>;
    case "comments":
      return t.unreadCommentCount > 0 ? (
        <Badge tone="accent">
          <IconChat size={11} /> {tr().taskTable.newComments(t.unreadCommentCount ?? 0)}
        </Badge>
      ) : (
        <span className="text-ink-disabled">—</span>
      );
  }
}

function ReturnCountCell({ value, onCommit }: { value: number; onCommit: (n: number) => void }) {
  const [editing, setEditing] = useState(false);
  const [v, setV] = useState(String(value || ""));
  useEffect(() => setV(String(value || "")), [value]);

  const commit = () => {
    const n = Math.max(0, Math.round(Number(v) || 0));
    if (n !== value) onCommit(n);
    setEditing(false);
  };

  if (!editing) {
    return (
      <button
        type="button"
        onClick={(e) => (e.stopPropagation(), setEditing(true))}
        aria-label={tr().taskTable.editReturns}
        className="block w-full rounded px-1 -mx-1 text-left tabular-nums text-[13px] text-ink-muted hover:bg-hover hover:text-ink"
      >
        {value || "—"}
      </button>
    );
  }
  return (
    <input
      autoFocus
      type="number"
      min={0}
      aria-label={tr().taskTable.returns}
      value={v}
      onFocus={(e) => e.currentTarget.select()}
      onClick={(e) => e.stopPropagation()}
      onChange={(e) => setV(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => {
        if (e.key === "Enter") commit();
        if (e.key === "Escape") (setV(String(value || "")), setEditing(false));
      }}
      className="h-6 w-14 rounded-sm bg-surface-sunken px-1 tabular-nums text-[13px] text-ink outline-none ring-1 ring-accent"
    />
  );
}

function AddRow({ editing, setEditing, onAdd }: { editing: boolean; setEditing: (on: boolean) => void; onAdd: (title: string) => Promise<void> }) {
  const [title, setTitle] = useState("");
  const [busy, setBusy] = useState(false);
  const id = useId();

  const submit = async () => {
    if (!title.trim() || busy) return;
    setBusy(true);
    try {
      await onAdd(title.trim());
      setTitle("");
    } finally {
      setBusy(false);
    }
  };

  if (!editing) {
    return (
      <button type="button" onClick={() => setEditing(true)} className="flex h-full w-full items-center gap-2 px-5 text-left text-[14px] text-ink-faint hover:bg-row-hover hover:text-ink">
        <IconPlus size={13} /> {tr().taskTable.add}
      </button>
    );
  }
  return (
    <div className="flex h-full items-center gap-2 px-5">
      <IconPlus size={13} className="text-ink-faint" />
      <label htmlFor={id} className="sr-only">
        {tr().taskTable.newTitle}
      </label>
      <input
        id={id}
        autoFocus
        value={title}
        disabled={busy}
        onChange={(e) => setTitle(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") submit();
          if (e.key === "Escape") (setEditing(false), setTitle(""));
        }}
        onBlur={() => !title.trim() && setEditing(false)}
        placeholder={tr().taskTable.newTitlePh}
        className="h-7 min-w-0 flex-1 bg-transparent text-[14px] outline-none placeholder:text-ink-placeholder"
      />
    </div>
  );
}

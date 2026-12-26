"use client";

import { useState } from "react";
import type { ModuleResponse, TaskResponse, TaskStatus } from "@/lib/api/schema";
import { STATUS_META, TASK_STATUSES } from "@/lib/domain/task";
import { useUpdateTask } from "@/lib/hooks/tasks";
import { useToast } from "@/lib/toast/ToastProvider";
import { AvatarGroup } from "@/components/ui/Avatar";
import { StatusGlyph } from "@/components/kairso/StatusChip";
import { PriorityTag } from "@/components/kairso/PriorityTag";
import { DueDate } from "@/components/kairso/DueDate";
import { ModuleChip } from "@/components/kairso/ModuleChip";
import { StatusPicker } from "@/components/kairso/pickers";
import { Pile } from "@/components/seasonal/Cover";
import { IconPlus } from "@/components/icons";
import { useDialogs } from "@/components/dialogs/DialogProvider";
import { tr } from "@/lib/i18n";

export function BoardView({
  tasks,
  modules,
  projectId,
  selectedId,
  onOpen,
}: {
  tasks: TaskResponse[];
  modules: ModuleResponse[];
  projectId: string;
  selectedId?: string | null;
  onOpen: (t: TaskResponse) => void;
}) {
  const update = useUpdateTask();
  const toast = useToast();
  const { openCreateTask } = useDialogs();
  const [dragId, setDragId] = useState<string | null>(null);
  const [over, setOver] = useState<TaskStatus | null>(null);

  const moduleName = new Map(modules.map((m) => [m.id, m.name]));
  // Every status, "Đã huỷ" included (like the list view), so a card can be dropped there too.
  const statuses = TASK_STATUSES;

  const move = (id: string, status: TaskStatus) => {
    const t = tasks.find((x) => x.id === id);
    if (!t || t.status === status) return;
    update.mutate({ id, patch: { status } }, { onError: (e) => toast.error(e) });
  };

  return (
    <div className="flex min-h-0 flex-1 gap-3 overflow-x-auto p-4">
      {statuses.map((s) => {
        const col = tasks.filter((t) => t.status === s);
        const meta = STATUS_META[s];
        return (
          <section
            key={s}
            aria-label={meta.label}
            onDragOver={(e) => (e.preventDefault(), setOver(s))}
            onDragLeave={() => setOver((o) => (o === s ? null : o))}
            onDrop={(e) => {
              e.preventDefault();
              setOver(null);
              if (dragId) move(dragId, s);
              setDragId(null);
            }}
            style={{ background: `color-mix(in srgb, ${meta.dot} 11%, var(--surface))` }}
            className={`relative flex w-[288px] shrink-0 flex-col rounded-xl ${over === s ? "ring-2 ring-inset ring-accent" : ""}`}
          >
            <header className="flex h-12 items-center gap-2 px-3.5">
              <StatusGlyph status={s} />
              <h3 className="text-[15px] font-semibold" style={{ color: meta.fg }}>{meta.label}</h3>
              <span className="text-[14px] font-medium tabular-nums text-ink-faint">{col.length}</span>
              <span className="flex-1" />
              <button type="button" aria-label={tr().ui.addTaskTo(meta.label)} onClick={() => openCreateTask({ projectId, status: s })} className="text-ink-faint hover:text-ink">
                <IconPlus size={14} />
              </button>
            </header>
            <ul className="flex min-h-[60px] flex-1 flex-col gap-2 overflow-y-auto px-2 pb-2">
              {col.map((t) => (
                <li
                  key={t.id}
                  draggable
                  onDragStart={(e) => (e.dataTransfer.effectAllowed = "move", setDragId(t.id))}
                  onDragEnd={() => (setDragId(null), setOver(null))}
                  className={`rounded-lg bg-surface p-3 transition-colors ${t.id === selectedId ? "ring-2 ring-inset ring-accent" : ""} ${dragId === t.id ? "opacity-50" : ""}`}
                >
                  <div className="mb-1 flex items-center gap-2">
                    <span className="min-w-0 truncate tabular-nums text-[12px] text-ink-faint" title={t.code}>{t.code}</span>
                    <PriorityTag priority={t.priority} showLabel={false} />
                    <span className="flex-1" />
                    <StatusPicker bare iconOnly value={t.status} onChange={(st) => move(t.id, st)} />
                  </div>
                  <button type="button" onClick={() => onOpen(t)} className="line-clamp-3 w-full text-left text-[14px] font-medium leading-snug text-ink hover:text-accent-ink">
                    {t.title}
                  </button>
                  <div className="mt-2 flex items-center gap-2">
                    {t.moduleId && <ModuleChip name={moduleName.get(t.moduleId)} />}
                    <span className="flex-1" />
                    <DueDate date={t.endDate} status={t.status} />
                    <AvatarGroup link people={(t.workers ?? []).map((w) => ({ id: w.user.id, name: w.user.name, avatar: w.user.avatar }))} max={2} />
                  </div>
                </li>
              ))}
              {col.length === 0 && <li className="py-5 text-center text-[13px] text-ink-faint">{tr().ui.dropHere}</li>}
            </ul>
            <Pile size="sm" />
          </section>
        );
      })}
    </div>
  );
}

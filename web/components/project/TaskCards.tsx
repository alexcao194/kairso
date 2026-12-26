import type { TaskGroup } from "@/lib/domain/taskView";
import type { TaskResponse, TaskStatus } from "@/lib/api/schema";
import { AvatarGroup } from "@/components/ui/Avatar";
import { StatusChip, StatusGlyph } from "@/components/kairso/StatusChip";
import { PriorityTag } from "@/components/kairso/PriorityTag";
import { DueDate } from "@/components/kairso/DueDate";
import { EmptyState } from "@/components/ui/feedback";
import { STATUS_META } from "@/lib/domain/task";
import { tr } from "@/lib/i18n";

export function TaskCards({ groups, onOpen }: { groups: TaskGroup[]; onOpen: (t: TaskResponse) => void }) {
  const nonEmpty = groups.filter((g) => g.tasks.length > 0);
  if (nonEmpty.length === 0) return <EmptyState title={tr().ui.noTasks} className="py-16" />;
  return (
    <div>
      {nonEmpty.map((g) => (
        <section key={g.key} className="pb-5" aria-label={g.label}>
          <h3
            className="sticky top-0 z-[1] flex h-10 items-center gap-2 bg-group-header px-4 text-[15px] font-semibold text-ink"
            style={{ background: g.dot && `color-mix(in srgb, ${g.dot} 13%, var(--surface))`, color: g.key in STATUS_META ? STATUS_META[g.key as TaskStatus].fg : undefined }}
          >
            {g.key in STATUS_META ? <StatusGlyph status={g.key as TaskStatus} /> : g.dot && <span className="size-2.5 rounded-[3px]" style={{ background: g.dot }} aria-hidden="true" />}
            {g.label}
            <span className="tabular-nums text-[12px] text-ink-faint">{g.tasks.length}</span>
          </h3>
          <ul>
            {g.tasks.map((t) => (
              <li key={t.id} className="border-t border-line-row first:border-t-0">
                <button type="button" onClick={() => onOpen(t)} className="flex min-h-[56px] w-full flex-col justify-center gap-1 px-4 py-2 text-left">
                  <span className="flex items-center gap-2">
                    <span className="min-w-0 truncate tabular-nums text-[12px] text-ink-faint">{t.code}</span>
                    <PriorityTag priority={t.priority} showLabel={false} />
                    <span className="flex-1" />
                    <DueDate date={t.endDate} status={t.status} />
                  </span>
                  <span className="line-clamp-2 text-[15px] font-medium text-ink">{t.title}</span>
                  <span className="flex items-center gap-2">
                    <StatusChip status={t.status} size="sm" />
                    <span className="flex-1" />
                    <AvatarGroup people={(t.workers ?? []).map((w) => ({ id: w.user.id, name: w.user.name, avatar: w.user.avatar }))} />
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}

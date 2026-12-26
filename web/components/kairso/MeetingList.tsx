"use client";

import { useState } from "react";
import { useMeeting, useMeetingMutations, useMeetings } from "@/lib/hooks/meetings";
import type { ResourceScope } from "@/lib/hooks/resources";
import { meetingSummary } from "@/lib/domain/meeting";
import { fmtDate } from "@/lib/domain/format";
import { useUrlState } from "@/lib/hooks/useUrlState";
import { useToast } from "@/lib/toast/ToastProvider";
import { Button, IconButton } from "@/components/ui/Button";
import { Modal } from "@/components/ui/Modal";
import { EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { useConfirm } from "@/components/ui/Confirm";
import { IconCalendar, IconPlus, IconTrash } from "@/components/icons";
import { MeetingEditor } from "./MeetingEditor";
import { tr } from "@/lib/i18n";

export function MeetingList({ scope }: { scope: ResourceScope }) {
  const q = useMeetings(scope);
  const { remove } = useMeetingMutations(scope);
  const toast = useToast();
  const confirm = useConfirm();
  const [open, setOpen] = useUrlState("meeting");

  return (
    <div>
      {q.isLoading ? (
        <div className="p-3"><Skeleton className="h-9" /></div>
      ) : q.isError ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : !q.data?.length ? (
        <EmptyState title={tr().meetingList.none} description={tr().meetingList.noneDesc} className="py-8" />
      ) : (
        <ul>
          {q.data.map((m) => (
            <li key={m.id} className="group flex min-h-11 items-center gap-2.5 border-b border-line-row px-3 py-1.5 last:border-b-0">
              <IconCalendar size={14} className="shrink-0 text-ink-faint" />
              <button type="button" onClick={() => setOpen(m.id)} className="min-w-0 flex-1 text-left">
                <span className="flex items-baseline gap-2">
                  <span className="truncate text-[14px] font-medium text-ink">{m.title}</span>
                  <span className="shrink-0 tabular-nums text-[12.5px] text-ink-faint">{fmtDate(m.meetingDate)}</span>
                </span>
                <span className="block truncate text-[12.5px] text-ink-faint">{meetingSummary(m)}</span>
              </button>
              <IconButton
                label={tr().meetingList.deleteOf(m.title)}
                variant="ghost"
                size="sm"
                onClick={async () => {
                  if (await confirm({ title: tr().meetingList.confirmDelete, message: m.title, danger: true })) remove.mutate(m.id, { onError: (e) => toast.error(e) });
                }}
              >
                <IconTrash size={13} />
              </IconButton>
            </li>
          ))}
        </ul>
      )}
      <div className="border-t border-line p-2">
        <Button size="sm" variant="ghost" onClick={() => setOpen("new")}><IconPlus size={13} /> {tr().meetingList.new}</Button>
      </div>
      <MeetingDialog scope={scope} id={open || null} onOpen={setOpen} onClose={() => setOpen(null)} />
    </div>
  );
}

function MeetingDialog({ scope, id, onOpen, onClose }: { scope: ResourceScope; id: string | null; onOpen: (id: string) => void; onClose: () => void }) {
  const isNew = id === "new";
  const q = useMeeting(isNew ? null : id);
  // New minutes get their id while being typed: keep the same editor on screen, focus included.
  const [created, setCreated] = useState<string | null>(null);
  if (!id && created) setCreated(null);
  const editing = isNew || (!!created && id === created);
  return (
    <Modal open={!!id} onClose={onClose} title={isNew ? tr().meetingList.newTitle : q.data?.title ?? tr().meetingList.title} width={1180}>
      {editing ? (
        <MeetingEditor key="new" scope={scope} meeting={isNew ? null : (q.data ?? null)} onClose={onClose} onCreated={(m) => { setCreated(m); onOpen(m); }} />
      ) : q.isLoading ? (
        <Skeleton className="h-40" />
      ) : q.isError || !q.data ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : (
        <MeetingEditor key={q.data.id} scope={scope} meeting={q.data} onClose={onClose} onCreated={onOpen} />
      )}
    </Modal>
  );
}

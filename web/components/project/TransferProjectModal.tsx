"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getWorkspaceProjectTransfer, getWorkspaceProjectTransferTargets, postWorkspaceProjectTransfer } from "@/lib/api/endpoints";
import { qk } from "@/lib/query/keys";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { useToast } from "@/lib/toast/ToastProvider";
import { useT } from "@/lib/i18n";
import { Avatar } from "@/components/ui/Avatar";
import { Button } from "@/components/ui/Button";
import { ErrorState, Skeleton } from "@/components/ui/feedback";
import { Field, Select } from "@/components/ui/form";
import { Modal } from "@/components/ui/Modal";

/** Moves a project to another workspace, after showing what moves and who loses access. */
export function TransferProjectModal({ ws, projectId, onClose }: { ws: string; projectId: string; onClose: () => void }) {
  const t = useT().projSettings;
  const toast = useToast();
  const qc = useQueryClient();
  const router = useRouter();
  const { setWorkspaceId } = useWorkspace();
  const [target, setTarget] = useState("");

  const targets = useQuery({ queryKey: qk.transferTargets(ws), queryFn: async () => (await getWorkspaceProjectTransferTargets(ws)).items });
  // Always fresh: it tells who loses access.
  const preview = useQuery({
    queryKey: qk.transferPreview(ws, projectId, target),
    queryFn: () => getWorkspaceProjectTransfer(ws, projectId, { targetWorkspaceId: target }),
    enabled: !!target,
    staleTime: 0,
    gcTime: 0,
  });
  const p = target ? preview.data : undefined;

  const move = useMutation({
    mutationFn: () => postWorkspaceProjectTransfer(ws, projectId, { targetWorkspaceId: target }),
    onSuccess: () => {
      toast.success(t.transferred(targets.data?.find((w) => w.id === target)?.name ?? ""));
      onClose();
      // The page stays on the project, now in its new workspace.
      setWorkspaceId(target);
      router.replace(`/projects/${projectId}/settings`); // drops a ?ws= of the old workspace
      // Refetched as the new workspace mounts them; the old one no longer has the project.
      qc.invalidateQueries({ refetchType: "none" });
    },
    onError: (e) => toast.error(e),
  });

  return (
    <Modal
      open
      onClose={onClose}
      title={t.transferTitle}
      width={460}
      footer={
        <>
          <Button onClick={onClose}>{t.cancel}</Button>
          <Button variant="primary" disabled={!p || preview.isFetching} loading={move.isPending} onClick={() => move.mutate()}>{t.transfer}</Button>
        </>
      }
    >
      {targets.isLoading ? <Skeleton className="h-16" /> : targets.isError ? <ErrorState error={targets.error} onRetry={() => targets.refetch()} /> : !targets.data?.length ? (
        <p className="text-[14px] text-ink-muted">{t.transferNone}</p>
      ) : (
        <div className="flex flex-col gap-4">
          <Field label={t.transferTarget}>
            {(f) => (
              <Select {...f} value={target} disabled={move.isPending} onChange={(e) => setTarget(e.target.value)}>
                <option value="" />
                {targets.data.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}
              </Select>
            )}
          </Field>
          {target && preview.isLoading && <Skeleton className="h-10" />}
          {target && preview.isError && <ErrorState error={preview.error} onRetry={() => preview.refetch()} />}
          {p && (
            <div className="flex flex-col gap-3 text-[14px]">
              <p>{t.transferMoves(p.moduleCount, p.taskCount, p.fileCount, p.meetingCount, p.quoteCount)}</p>
              {p.renumberedQuoteCount > 0 && <p>{t.transferRenumbered(p.renumberedQuoteCount)}</p>}
              {p.leavingMembers.length > 0 && (
                <div>
                  <p className="mb-1 font-medium text-danger">{t.transferLeaving}</p>
                  <ul className="max-h-48 overflow-y-auto">
                    {p.leavingMembers.map((m) => (
                      <li key={m.userId} className="flex min-h-9 items-center gap-2">
                        <Avatar person={{ id: m.userId, name: m.userName, avatar: m.userAvatar }} size="sm" />
                        <span className="truncate">{m.userName}</span>
                        <span className="truncate text-[12.5px] text-ink-faint">@{m.userAlias}</span>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </div>
          )}
        </div>
      )}
    </Modal>
  );
}

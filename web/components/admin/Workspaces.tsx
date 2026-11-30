"use client";

import { useState } from "react";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { deleteAdminWorkspace, getAdminUsers, getAdminWorkspaces, patchAdminWorkspace, postAdminWorkspaceTransfer } from "@/lib/api/endpoints";
import type { AdminWorkspaceResponse } from "@/lib/api/schema";
import { qk } from "@/lib/query/keys";
import { useUrlState } from "@/lib/hooks/useUrlState";
import { fmtBytes, fmtRelative } from "@/lib/domain/format";
import { useT } from "@/lib/i18n";
import { useToast } from "@/lib/toast/ToastProvider";
import { Avatar } from "@/components/ui/Avatar";
import { Button, IconButton } from "@/components/ui/Button";
import { Badge, EmptyState, ErrorState, SkeletonRows } from "@/components/ui/feedback";
import { SearchInput } from "@/components/ui/form";
import { Menu } from "@/components/ui/Popover";
import { Modal } from "@/components/ui/Modal";
import { useConfirm } from "@/components/ui/Confirm";
import { IconFolder, IconMore } from "@/components/icons";
import { Row, Table, Td, errMsg, useDebounced } from "./shared";

const PAGE = 50;

function TransferDialog({ ws, onClose }: { ws: AdminWorkspaceResponse; onClose: () => void }) {
  const t = useT().instanceAdmin;
  const toast = useToast();
  const qc = useQueryClient();
  const [search, setSearch] = useState("");
  const [picked, setPicked] = useState<string | null>(null);
  const q = useDebounced(search);
  const users = useQuery({
    queryKey: qk.admin("users", { q, status: "active", limit: 8, pick: true }),
    queryFn: () => getAdminUsers({ q: q || undefined, status: "active", limit: 8 }),
  });
  const transfer = useMutation({
    mutationFn: (userId: string) => postAdminWorkspaceTransfer(ws.id, { userId }),
    onSuccess: () => {
      toast.success(t.transferred);
      qc.invalidateQueries({ queryKey: ["me", "admin"] });
      onClose();
    },
    onError: (e) => toast.error(errMsg(e)),
  });

  return (
    <Modal
      open
      onClose={onClose}
      title={t.transferTitle(ws.name)}
      description={t.transferDesc}
      footer={
        <Button variant="primary" disabled={!picked} loading={transfer.isPending} onClick={() => picked && transfer.mutate(picked)}>
          {t.transferDo}
        </Button>
      }
    >
      <div className="flex flex-col gap-2">
        <SearchInput value={search} onChange={setSearch} placeholder={t.transferPick} label={t.transferPick} />
        {users.isLoading ? (
          <SkeletonRows rows={4} />
        ) : (
          <ul role="listbox" aria-label={t.transferPick} className="flex flex-col divide-y divide-line rounded-md border border-line">
            {(users.data?.items ?? []).map((u) => (
              <li key={u.id}>
                <button
                  type="button"
                  role="option"
                  aria-selected={picked === u.id}
                  disabled={u.id === ws.ownerId}
                  onClick={() => setPicked(u.id)}
                  className={`flex h-row w-full items-center gap-2 px-3 text-left text-[13px] disabled:opacity-50 ${picked === u.id ? "bg-accent-soft text-accent-ink" : "hover:bg-hover"}`}
                >
                  <Avatar person={{ id: u.id, name: u.name, avatar: u.avatar }} size="sm" />
                  <span className="truncate font-medium">{u.name}</span>
                  <span className="truncate text-[11.5px] text-ink-faint">{u.email || `@${u.alias}`}</span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>
    </Modal>
  );
}

export function AdminWorkspaces() {
  const t = useT().instanceAdmin;
  const toast = useToast();
  const confirm = useConfirm();
  const qc = useQueryClient();
  const [search, setSearch] = useUrlState("q");
  const [transferFor, setTransferFor] = useState<AdminWorkspaceResponse | null>(null);
  const q = useDebounced(search);

  const query = { q: q || undefined, limit: PAGE };
  const list = useInfiniteQuery({
    queryKey: qk.admin("workspaces", query),
    queryFn: ({ pageParam }) => getAdminWorkspaces({ ...query, page: pageParam }),
    initialPageParam: 1,
    getNextPageParam: (last) => (last.hasMore ? last.page + 1 : undefined),
  });
  const rows = list.data?.pages.flatMap((p) => p.items) ?? [];
  const refresh = () => qc.invalidateQueries({ queryKey: ["me", "admin"] });

  const toggle = useMutation({
    mutationFn: (w: AdminWorkspaceResponse) => patchAdminWorkspace(w.id, { disabled: !w.disabled }),
    onSuccess: () => {
      toast.success(t.workspaceUpdated);
      refresh();
    },
    onError: (e) => toast.error(errMsg(e)),
  });
  const remove = useMutation({
    mutationFn: (w: AdminWorkspaceResponse) => deleteAdminWorkspace(w.id),
    onSuccess: () => {
      toast.success(t.workspaceDeleted);
      refresh();
    },
    onError: (e) => toast.error(errMsg(e)),
  });

  return (
    <div className="flex flex-col gap-3">
      <SearchInput value={search} onChange={(v) => setSearch(v || null)} placeholder={t.searchWorkspaces} className="w-[300px] max-w-full" />
      {list.error ? (
        <ErrorState error={list.error} onRetry={() => list.refetch()} />
      ) : list.isLoading ? (
        <SkeletonRows rows={8} />
      ) : rows.length === 0 ? (
        <EmptyState icon={<IconFolder size={24} />} title={t.noWorkspacesFound} />
      ) : (
        <Table head={[t.colWorkspace, t.colOwner, t.colMembers, t.colProjects, t.colTasks, t.colStorage, t.colActivity, ""]}>
          {rows.map((w) => (
            <Row key={w.id} muted={w.disabled}>
              <Td>
                <span className="flex min-w-0 items-center gap-2">
                  <span className="truncate font-medium text-ink">{w.name}</span>
                  {w.disabled && <Badge tone="danger">{t.disabled}</Badge>}
                </span>
              </Td>
              <Td>
                {w.ownerId ? (
                  <span className="flex min-w-0 flex-col leading-tight">
                    <span className="truncate">{w.ownerName}</span>
                    {w.ownerEmail && <span className="truncate text-[11.5px] text-ink-faint">{w.ownerEmail}</span>}
                  </span>
                ) : (
                  <span className="text-ink-faint">{t.noOwner}</span>
                )}
              </Td>
              <Td className="font-mono">{w.members}</Td>
              <Td className="font-mono">{w.projects}</Td>
              <Td className="font-mono">{w.tasks}</Td>
              <Td className="font-mono text-ink-muted">{fmtBytes(w.storageBytes)}</Td>
              <Td className="text-ink-muted">{w.lastActivity ? fmtRelative(w.lastActivity) : "—"}</Td>
              <Td className="w-10 text-right">
                <Menu
                  minWidth={210}
                  trigger={({ ref, open: _o, ...p }) => (
                    <IconButton ref={ref} label={w.name} variant="ghost" size="sm" {...p}><IconMore size={14} /></IconButton>
                  )}
                  items={[
                    { label: t.transferWorkspace, onSelect: () => setTransferFor(w) },
                    {
                      label: w.disabled ? t.enableWorkspace : t.disableWorkspace,
                      onSelect: async () => {
                        if (!w.disabled && !(await confirm({ title: t.disableWorkspaceConfirm(w.name), message: t.disableWorkspaceDesc, confirmLabel: t.disableWorkspace, danger: true }))) return;
                        toggle.mutate(w);
                      },
                    },
                    {
                      label: t.deleteWorkspace,
                      danger: true,
                      separated: true,
                      onSelect: async () => {
                        if (!(await confirm({ title: t.deleteWorkspaceConfirm(w.name), message: t.deleteWorkspaceDesc, confirmLabel: t.deleteWorkspace, danger: true }))) return;
                        remove.mutate(w);
                      },
                    },
                  ]}
                />
              </Td>
            </Row>
          ))}
        </Table>
      )}
      {list.hasNextPage && (
        <Button size="sm" className="self-center" loading={list.isFetchingNextPage} onClick={() => list.fetchNextPage()}>
          {t.loadMore}
        </Button>
      )}
      {transferFor && <TransferDialog ws={transferFor} onClose={() => setTransferFor(null)} />}
    </div>
  );
}

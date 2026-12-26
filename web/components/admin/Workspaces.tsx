"use client";

import { useState } from "react";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { deleteAdminWorkspace, getAdminUsers, getAdminWorkspaces, patchAdminWorkspace, postAdminWorkspaces, postAdminWorkspaceTransfer } from "@/lib/api/endpoints";
import type { AdminWorkspaceResponse } from "@/lib/api/schema";
import { qk } from "@/lib/query/keys";
import { useUrlState } from "@/lib/hooks/useUrlState";
import { fmtBytes, fmtRelative } from "@/lib/domain/format";
import { useT } from "@/lib/i18n";
import { useToast } from "@/lib/toast/ToastProvider";
import { Avatar } from "@/components/ui/Avatar";
import { Button, IconButton } from "@/components/ui/Button";
import { Badge, EmptyState, ErrorState, SkeletonRows } from "@/components/ui/feedback";
import { Checkbox, Field, Input, SearchInput } from "@/components/ui/form";
import { Menu } from "@/components/ui/Popover";
import { Modal } from "@/components/ui/Modal";
import { useConfirm } from "@/components/ui/Confirm";
import { IconFolder, IconMore, IconPlus } from "@/components/icons";
import { Row, Table, Td, errMsg, useDebounced } from "./shared";

const PAGE = 50;

/** Search and pick one active user. */
function UserPicker({ picked, onPick, exclude }: { picked: string | null; onPick: (id: string) => void; exclude?: string }) {
  const t = useT().instanceAdmin;
  const [search, setSearch] = useState("");
  const q = useDebounced(search);
  const users = useQuery({
    queryKey: qk.admin("users", { q, status: "active", limit: 8, pick: true }),
    queryFn: () => getAdminUsers({ q: q || undefined, status: "active", limit: 8 }),
  });

  return (
    <>
      <SearchInput value={search} onChange={setSearch} placeholder={t.searchUsers} label={t.searchUsers} />
      {users.isLoading ? (
        <SkeletonRows rows={4} />
      ) : (
        <ul role="listbox" aria-label={t.searchUsers} className="flex flex-col divide-y divide-line border-t border-line">
          {(users.data?.items ?? []).map((u) => (
            <li key={u.id}>
              <button
                type="button"
                role="option"
                aria-selected={picked === u.id}
                disabled={u.id === exclude}
                onClick={() => onPick(u.id)}
                className={`flex h-row w-full items-center gap-2 px-3 text-left text-[14px] disabled:opacity-50 ${picked === u.id ? "bg-accent-soft text-accent-ink" : "hover:bg-hover"}`}
              >
                <Avatar person={{ id: u.id, name: u.name, avatar: u.avatar }} size="sm" />
                <span className="truncate font-medium">{u.name}</span>
                <span className="truncate text-[12.5px] text-ink-faint">{u.email || `@${u.alias}`}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

/** Creates a workspace for someone, or renames one. */
function WorkspaceForm({ ws, onClose }: { ws: AdminWorkspaceResponse | "new"; onClose: () => void }) {
  const all = useT();
  const t = all.instanceAdmin;
  const toast = useToast();
  const qc = useQueryClient();
  const old = ws === "new" ? null : ws;
  const [name, setName] = useState(old?.name ?? "");
  const [owner, setOwner] = useState<string | null>(null);
  const [sample, setSample] = useState(true);
  const save = useMutation({
    mutationFn: async () => {
      if (old) await patchAdminWorkspace(old.id, { name: name.trim() });
      else await postAdminWorkspaces({ name: name.trim(), ownerId: owner!, withSampleData: sample });
    },
    onSuccess: () => {
      toast.success(old ? t.workspaceUpdated : t.workspaceCreated);
      qc.invalidateQueries({ queryKey: ["me", "admin"] });
      qc.invalidateQueries({ queryKey: ["workspaces"] });
      onClose();
    },
    onError: (e) => toast.error(errMsg(e)),
  });

  return (
    <Modal open onClose={onClose} title={old ? t.renameWorkspace : t.createWorkspace}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
        className="flex flex-col gap-4"
      >
        <Field label={all.createWs.name} required>
          {(p) => <Input {...p} autoFocus value={name} onChange={(e) => setName(e.target.value)} maxLength={120} />}
        </Field>
        {!old && (
          <>
            <div className="flex flex-col gap-2">
              <span className="text-[13px] font-medium text-ink-2">{t.colOwner}</span>
              <UserPicker picked={owner} onPick={setOwner} />
            </div>
            <Checkbox label={all.createWs.sample} checked={sample} onChange={(e) => setSample(e.target.checked)} />
          </>
        )}
        <div className="flex justify-end gap-2">
          <Button onClick={onClose}>{all.common.cancel}</Button>
          <Button type="submit" variant="primary" loading={save.isPending} disabled={!name.trim() || (!old && !owner)}>
            {old ? t.saveChanges : t.createWorkspace}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function TransferDialog({ ws, onClose }: { ws: AdminWorkspaceResponse; onClose: () => void }) {
  const t = useT().instanceAdmin;
  const toast = useToast();
  const qc = useQueryClient();
  const [picked, setPicked] = useState<string | null>(null);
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
        <UserPicker picked={picked} onPick={setPicked} exclude={ws.ownerId} />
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
  const [editing, setEditing] = useState<AdminWorkspaceResponse | "new" | null>(null);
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
      <div className="flex flex-wrap items-center gap-2">
        <SearchInput value={search} onChange={(v) => setSearch(v || null)} placeholder={t.searchWorkspaces} className="w-[300px] max-w-full" />
        <span className="flex-1" />
        <Button variant="primary" size="sm" onClick={() => setEditing("new")}><IconPlus size={13} />{t.createWorkspace}</Button>
      </div>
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
                    {w.ownerEmail && <span className="truncate text-[12.5px] text-ink-faint">{w.ownerEmail}</span>}
                  </span>
                ) : (
                  <span className="text-ink-faint">{t.noOwner}</span>
                )}
              </Td>
              <Td className="tabular-nums">{w.members}</Td>
              <Td className="tabular-nums">{w.projects}</Td>
              <Td className="tabular-nums">{w.tasks}</Td>
              <Td className="tabular-nums text-ink-muted">{fmtBytes(w.storageBytes)}</Td>
              <Td className="text-ink-muted">{w.lastActivity ? fmtRelative(w.lastActivity) : "—"}</Td>
              <Td className="w-10 text-right">
                <Menu
                  minWidth={210}
                  trigger={({ ref, open: _o, ...p }) => (
                    <IconButton ref={ref} label={w.name} variant="ghost" size="sm" {...p}><IconMore size={14} /></IconButton>
                  )}
                  items={[
                    { label: t.renameWorkspace, onSelect: () => setEditing(w) },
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
      {editing && <WorkspaceForm ws={editing} onClose={() => setEditing(null)} />}
      {transferFor && <TransferDialog ws={transferFor} onClose={() => setTransferFor(null)} />}
    </div>
  );
}

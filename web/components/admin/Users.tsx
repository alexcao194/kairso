"use client";

import { useState } from "react";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { deleteAdminUser, getAdminUser, getAdminUsers, patchAdminUser, postAdminUserPasswordLink, postAdminUsers, type GetAdminUsersQuery } from "@/lib/api/endpoints";
import type { AdminPasswordLinkResponse, AdminUpdateUserRequest, AdminUserResponse } from "@/lib/api/schema";
import { qk } from "@/lib/query/keys";
import { useAuth } from "@/lib/auth/AuthContext";
import { useUrlState } from "@/lib/hooks/useUrlState";
import { fmtDate, fmtRelative } from "@/lib/domain/format";
import { useT, tr } from "@/lib/i18n";
import { useToast } from "@/lib/toast/ToastProvider";
import { Avatar } from "@/components/ui/Avatar";
import { Button, IconButton } from "@/components/ui/Button";
import { Badge, EmptyState, ErrorState, SkeletonRows } from "@/components/ui/feedback";
import { Checkbox, Field, Input, SearchInput, SegmentedControl } from "@/components/ui/form";
import { Menu } from "@/components/ui/Popover";
import { Modal } from "@/components/ui/Modal";
import { useConfirm } from "@/components/ui/Confirm";
import { IconMore, IconPlus, IconUser } from "@/components/icons";
import { Row, Table, Td, errMsg, useDebounced } from "./shared";

type Status = "all" | "active" | "admin" | "disabled";
const PAGE = 50;

function StatusBadges({ u }: { u: Pick<AdminUserResponse, "isAdmin" | "disabled"> }) {
  const t = useT().instanceAdmin;
  return (
    <span className="flex gap-1">
      {u.isAdmin && <Badge tone="accent">{t.admin}</Badge>}
      {u.disabled ? <Badge tone="danger">{t.disabled}</Badge> : <Badge tone="success">{t.active}</Badge>}
    </span>
  );
}

type Editing = AdminUserResponse | "new" | null;

/** Creates a user, or edits name, alias and email. */
function UserForm({ user, onClose, onLink }: { user: AdminUserResponse | "new"; onClose: () => void; onLink: (l: AdminPasswordLinkResponse) => void }) {
  const t = useT();
  const a = t.instanceAdmin;
  const toast = useToast();
  const qc = useQueryClient();
  const old = user === "new" ? null : user;
  const [name, setName] = useState(old?.name ?? "");
  const [alias, setAlias] = useState(old?.alias ?? "");
  const [email, setEmail] = useState(old?.email ?? "");
  const [isAdmin, setIsAdmin] = useState(false);

  const save = useMutation({
    mutationFn: async () => {
      if (!old) return postAdminUsers({ name: name.trim(), email: email.trim(), isAdmin });
      await patchAdminUser(old.id, { name: name.trim(), alias: alias.trim(), email: email.trim() || undefined });
      return null;
    },
    onSuccess: (link) => {
      toast.success(old ? a.userUpdated : a.userCreated);
      qc.invalidateQueries({ queryKey: ["me", "admin"] });
      onClose();
      if (link) onLink(link);
    },
    onError: (e) => toast.error(errMsg(e)),
  });

  return (
    <Modal open onClose={onClose} title={old ? a.editUser : a.createUser} description={old ? undefined : a.createUserDesc} width={440}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
        className="flex flex-col gap-4"
      >
        <Field label={a.fieldName} required>
          {(p) => <Input {...p} autoFocus value={name} onChange={(e) => setName(e.target.value)} maxLength={255} />}
        </Field>
        {old && (
          <Field label={tr().system.words.alias} required>
            {(p) => <Input {...p} value={alias} onChange={(e) => setAlias(e.target.value)} maxLength={64} />}
          </Field>
        )}
        <Field label={tr().system.words.email} required={!old} hint={old ? a.emailEditHint : undefined}>
          {(p) => <Input {...p} type="email" required={!old || !!old.email} value={email} onChange={(e) => setEmail(e.target.value)} />}
        </Field>
        {!old && <Checkbox label={a.makeAdmin} checked={isAdmin} onChange={(e) => setIsAdmin(e.target.checked)} />}
        <div className="flex justify-end gap-2">
          <Button onClick={onClose}>{t.common.cancel}</Button>
          <Button type="submit" variant="primary" loading={save.isPending} disabled={!name.trim() || (old ? !alias.trim() : !email.trim())}>
            {old ? a.saveChanges : a.createUser}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

/** The one-time set-password link, for the admin to pass on. */
function PasswordLinkDialog({ link, onClose }: { link: AdminPasswordLinkResponse; onClose: () => void }) {
  const t = useT().instanceAdmin;
  const toast = useToast();
  const url = `${window.location.origin}/set-password#token=${link.token}`;
  return (
    <Modal open onClose={onClose} title={t.passwordLink} description={link.emailed ? t.passwordLinkEmailed : t.passwordLinkDesc} width={480}>
      <div className="flex gap-2">
        <Input readOnly value={url} aria-label={t.passwordLink} onFocus={(e) => e.target.select()} className="font-mono" />
        <Button
          variant="primary"
          onClick={async () => {
            try {
              await navigator.clipboard.writeText(url);
              toast.success(t.copied);
            } catch (e) {
              toast.error(errMsg(e));
            }
          }}
        >
          {t.copy}
        </Button>
      </div>
      <p className="mt-2 text-[12px] text-ink-muted">{t.passwordLinkWarn}</p>
    </Modal>
  );
}

/** Row and detail actions for one user; the server refuses self-lockout and removing the last admin. */
function useUserActions({ onEdit, onLink }: { onEdit: (u: AdminUserResponse) => void; onLink: (l: AdminPasswordLinkResponse) => void }) {
  const t = useT().instanceAdmin;
  const toast = useToast();
  const confirm = useConfirm();
  const qc = useQueryClient();
  const refresh = () => qc.invalidateQueries({ queryKey: ["me", "admin"] });

  const patch = useMutation({
    mutationFn: ({ id, body }: { id: string; body: AdminUpdateUserRequest }) => patchAdminUser(id, body),
    onSuccess: () => {
      toast.success(t.userUpdated);
      refresh();
    },
    onError: (e) => toast.error(errMsg(e)),
  });
  const remove = useMutation({
    mutationFn: (id: string) => deleteAdminUser(id),
    onSuccess: () => {
      toast.success(t.userDeleted);
      refresh();
    },
    onError: (e) => toast.error(errMsg(e)),
  });

  const link = useMutation({
    mutationFn: (id: string) => postAdminUserPasswordLink(id),
    onSuccess: onLink,
    onError: (e) => toast.error(errMsg(e)),
  });

  const items = (u: AdminUserResponse, onDone?: () => void) => [
    { label: t.editUser, onSelect: () => onEdit(u) },
    { label: t.passwordLinkMake, onSelect: () => link.mutate(u.id) },
    {
      label: u.isAdmin ? t.removeAdmin : t.makeAdmin,
      onSelect: async () => {
        if (!u.isAdmin && !(await confirm({ title: t.makeAdminConfirm(u.name), message: t.makeAdminDesc, confirmLabel: t.makeAdmin }))) return;
        patch.mutate({ id: u.id, body: { isAdmin: !u.isAdmin } });
      },
    },
    {
      label: u.disabled ? t.enableUser : t.disableUser,
      onSelect: async () => {
        if (!u.disabled && !(await confirm({ title: t.disableUserConfirm(u.name), message: t.disableUserDesc, confirmLabel: t.disableUser, danger: true }))) return;
        patch.mutate({ id: u.id, body: { disabled: !u.disabled } });
      },
    },
    {
      label: t.deleteUser,
      danger: true,
      separated: true,
      onSelect: async () => {
        if (!(await confirm({ title: t.deleteUserConfirm(u.name), message: t.deleteUserDesc, confirmLabel: t.deleteUser, danger: true }))) return;
        remove.mutate(u.id, { onSuccess: onDone });
      },
    },
  ];
  return { items, busy: patch.isPending || remove.isPending || link.isPending };
}

function UserDetail({ id, onClose, actions }: { id: string; onClose: () => void; actions: ReturnType<typeof useUserActions> }) {
  const t = useT().instanceAdmin;
  const { user: me } = useAuth();
  const q = useQuery({ queryKey: qk.admin("user", { id }), queryFn: () => getAdminUser(id) });
  const { items, busy } = actions;
  const u = q.data;

  return (
    <Modal open onClose={onClose} title={u?.name ?? "…"} description={u ? `@${u.alias}${u.email ? ` · ${u.email}` : ""}` : undefined} width={520}>
      {q.error ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : !u ? (
        <SkeletonRows rows={4} />
      ) : (
        <div className="flex flex-col gap-4">
          <div className="flex items-center gap-3">
            <Avatar person={{ id: u.id, name: u.name, avatar: u.avatar }} size="lg" />
            <div className="flex min-w-0 flex-1 flex-col gap-1 text-[12.5px] text-ink-muted">
              <StatusBadges u={{ isAdmin: !!u.isAdmin, disabled: !!u.disabled }} />
              <span>{t.colProvider}: {u.provider || "—"}{u.hasPassword ? ` · ${t.hasPassword}` : ""}</span>
              {u.email && !u.emailVerified && <span>{t.emailUnverified}</span>}
              <span>{t.colCreated}: {fmtDate(u.createdAt)} · {t.colLastSignIn}: {u.lastSignInAt ? fmtRelative(u.lastSignInAt) : t.never}</span>
            </div>
          </div>
          <div>
            <h3 className="mb-2 text-[13px] font-semibold text-ink">{t.userWorkspaces}</h3>
            {u.workspaceList.length === 0 ? (
              <p className="text-[12.5px] text-ink-muted">{t.noWorkspaces}</p>
            ) : (
              <ul className="flex flex-col divide-y divide-line rounded-md border border-line">
                {u.workspaceList.map((w) => (
                  <li key={w.id} className="flex h-row items-center justify-between px-3 text-[13px]">
                    <span className="truncate">{w.name}</span>
                    <Badge>{w.role}</Badge>
                  </li>
                ))}
              </ul>
            )}
          </div>
          {u.id !== me?.id && (
            <div className="flex flex-wrap justify-end gap-2">
              {items(
                { ...u, id: u.id!, name: u.name ?? "", alias: u.alias ?? "", isAdmin: !!u.isAdmin, disabled: !!u.disabled } as AdminUserResponse,
                onClose,
              ).map((it) => (
                <Button key={it.label} size="sm" variant={it.danger ? "danger" : "secondary"} disabled={busy} onClick={it.onSelect}>
                  {it.label}
                </Button>
              ))}
            </div>
          )}
        </div>
      )}
    </Modal>
  );
}

export function AdminUsers() {
  const t = useT().instanceAdmin;
  const { user: me } = useAuth();
  const [search, setSearch] = useUrlState("q");
  const [status, setStatus] = useUrlState("status", "all");
  const [openId, setOpenId] = useUrlState("user");
  const q = useDebounced(search);
  const [editing, setEditing] = useState<Editing>(null);
  const [link, setLink] = useState<AdminPasswordLinkResponse | null>(null);
  const actions = useUserActions({
    onEdit: (u) => {
      setOpenId(null);
      setEditing(u);
    },
    onLink: (l) => {
      setOpenId(null);
      setLink(l);
    },
  });
  const { items } = actions;

  const query: GetAdminUsersQuery = { q: q || undefined, status: status === "all" ? undefined : (status as GetAdminUsersQuery["status"]), limit: PAGE };
  const list = useInfiniteQuery({
    queryKey: qk.admin("users", query),
    queryFn: ({ pageParam }) => getAdminUsers({ ...query, page: pageParam }),
    initialPageParam: 1,
    getNextPageParam: (last) => (last.hasMore ? last.page + 1 : undefined),
  });
  const rows = list.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2">
        <SearchInput value={search} onChange={(v) => setSearch(v || null)} placeholder={t.searchUsers} className="w-[280px] max-w-full" />
        <SegmentedControl<Status>
          size="sm"
          label={t.colStatus}
          value={status as Status}
          onChange={(v) => setStatus(v === "all" ? null : v)}
          options={[
            { value: "all", label: t.filterAll },
            { value: "active", label: t.filterActive },
            { value: "admin", label: t.filterAdmin },
            { value: "disabled", label: t.filterDisabled },
          ]}
        />
        <span className="flex-1" />
        <Button variant="primary" size="sm" onClick={() => setEditing("new")}><IconPlus size={13} />{t.createUser}</Button>
      </div>

      {list.error ? (
        <ErrorState error={list.error} onRetry={() => list.refetch()} />
      ) : list.isLoading ? (
        <SkeletonRows rows={8} />
      ) : rows.length === 0 ? (
        <EmptyState icon={<IconUser size={24} />} title={t.noUsers} />
      ) : (
        <Table head={[t.colUser, t.colProvider, t.colWorkspaces, t.colLastSignIn, t.colCreated, t.colStatus, ""]}>
          {rows.map((u) => (
            <Row key={u.id} muted={u.disabled}>
              <Td>
                <button type="button" onClick={() => setOpenId(u.id)} className="flex min-w-0 items-center gap-2 text-left hover:underline">
                  <Avatar person={{ id: u.id, name: u.name, avatar: u.avatar }} size="sm" />
                  <span className="flex min-w-0 flex-col leading-tight">
                    <span className="truncate font-medium text-ink">
                      {u.name}
                      {u.id === me?.id && <span className="ml-1 text-[11px] text-ink-faint">({t.you})</span>}
                    </span>
                    <span className="truncate text-[11.5px] text-ink-faint">{u.email || `@${u.alias}`}</span>
                  </span>
                </button>
              </Td>
              <Td className="text-ink-muted">{u.provider || "—"}</Td>
              <Td className="font-mono">{u.workspaces}</Td>
              <Td className="text-ink-muted">{u.lastSignInAt ? fmtRelative(u.lastSignInAt) : t.never}</Td>
              <Td className="text-ink-muted">{fmtDate(u.createdAt)}</Td>
              <Td><StatusBadges u={u} /></Td>
              <Td className="w-10 text-right">
                {u.id === me?.id ? (
                  <Button size="sm" variant="ghost" onClick={() => setEditing(u)}>{t.edit}</Button>
                ) : (
                  <Menu
                    minWidth={200}
                    trigger={({ ref, open: _o, ...p }) => (
                      <IconButton ref={ref} label={u.name} variant="ghost" size="sm" {...p}><IconMore size={14} /></IconButton>
                    )}
                    items={items(u)}
                  />
                )}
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
      {openId && <UserDetail id={openId} actions={actions} onClose={() => setOpenId(null)} />}
      {editing && <UserForm user={editing} onClose={() => setEditing(null)} onLink={setLink} />}
      {link && <PasswordLinkDialog link={link} onClose={() => setLink(null)} />}
    </div>
  );
}

"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import type { RoleResponse } from "@/lib/api/schema";
import { getWorkspacePermissions } from "@/lib/api/endpoints";
import { qk } from "@/lib/query/keys";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { useCustomRoles, useRoleMutations } from "@/lib/hooks/org";
import { useToast } from "@/lib/toast/ToastProvider";
import { Button, IconButton } from "@/components/ui/Button";
import { Modal } from "@/components/ui/Modal";
import { Field, Input, Textarea } from "@/components/ui/form";
import { Alert } from "@/components/ui/feedback";
import { Popover } from "@/components/ui/Popover";
import { useConfirm } from "@/components/ui/Confirm";
import { IconCheck, IconEdit, IconPlus, IconTrash } from "@/components/icons";
import { HuePicker, RoleChip, RoleChips } from "@/components/org/RoleChips";
import type { Permission } from "@/lib/domain/permissions";
import { tr } from "@/lib/i18n";

/** List of the workspace's custom roles; the holder creates, edits and deletes them. */
export function CustomRolesSection({ permissions }: { permissions: string[] }) {
  const { workspaceId, isHolder } = useWorkspace();
  const roles = useCustomRoles(workspaceId);
  const m = useRoleMutations(workspaceId);
  const confirm = useConfirm();
  const t = tr().org;
  const [editing, setEditing] = useState<RoleResponse | "new" | null>(null);

  return (
    <section className="flex flex-col gap-2">
      <div className="flex flex-wrap items-end gap-2">
        <div className="mr-auto min-w-0">
          <h2 className="text-[15px] font-semibold">{t.customRoles}</h2>
          <p className="max-w-[640px] text-[13px] text-ink-muted">{t.customRolesDesc}</p>
        </div>
        {isHolder && (
          <Button size="sm" variant="primary" onClick={() => setEditing("new")}>
            <IconPlus size={13} /> {t.newRole}
          </Button>
        )}
      </div>
      <div className="overflow-hidden bleed border-t border-line">
        {(roles.data ?? []).length === 0 ? (
          <p className="px-4 py-6 text-center text-[14px] text-ink-muted">{t.noRoles}</p>
        ) : (
          <ul>
            {roles.data!.map((r) => (
              <li key={r.id} className="flex min-h-row items-center gap-3 border-b border-line-row px-4 py-2 last:border-b-0">
                <RoleChip role={r} />
                <span className="min-w-0 flex-1 truncate text-[13px] text-ink-muted">{r.description}</span>
                <span className="shrink-0 text-[13px] text-ink-faint">{t.roleMembers(r.memberIds.length)}</span>
                <span className="shrink-0 text-[13px] text-ink-faint">
                  {r.permissions.length > 0 ? r.permissions.map((p) => tr().people.perms[p]?.[0] ?? p).join(", ") : "—"}
                </span>
                {isHolder && (
                  <span className="flex shrink-0 gap-0.5">
                    <IconButton size="sm" variant="ghost" label={t.editRole} onClick={() => setEditing(r)}><IconEdit size={13} /></IconButton>
                    <IconButton
                      size="sm"
                      variant="ghost"
                      label={t.deleteRole}
                      onClick={async () => {
                        if (await confirm({ title: t.confirmDeleteRole(r.name), message: t.deleteRoleDesc, danger: true })) m.remove.mutate(r.id);
                      }}
                    >
                      <IconTrash size={13} />
                    </IconButton>
                  </span>
                )}
              </li>
            ))}
          </ul>
        )}
      </div>
      {!isHolder && <p className="text-[13px] text-ink-faint">{t.holderOnlyRoles}</p>}
      {editing && <RoleModal role={editing === "new" ? null : editing} permissions={permissions} onClose={() => setEditing(null)} />}
    </section>
  );
}

/**
 * Create or edit a custom role (holder only). Without `permissions` it loads the list itself;
 * `onSaved` gets the saved role, e.g. to assign a role made on the spot.
 */
export function RoleModal({ role, permissions: given, onClose, onSaved }: {
  role: RoleResponse | null;
  permissions?: string[];
  onClose: () => void;
  onSaved?: (role: RoleResponse) => void;
}) {
  const { workspaceId, permInUse } = useWorkspace();
  const catalog = useQuery({ queryKey: qk.permissions(workspaceId), queryFn: () => getWorkspacePermissions(workspaceId), enabled: !given && !!workspaceId });
  const permissions = given ?? catalog.data?.permissions ?? [];
  const m = useRoleMutations(workspaceId);
  const toast = useToast();
  const t = tr().org;
  const [name, setName] = useState(role?.name ?? "");
  const [description, setDescription] = useState(role?.description ?? "");
  const [color, setColor] = useState(role?.color ?? "blue");
  const [perms, setPerms] = useState<string[]>(role?.permissions ?? []);
  const pending = m.create.isPending || m.update.isPending;
  const submit = () => {
    const body = { name: name.trim(), description: description.trim(), color, permissions: perms };
    const done = { onSuccess: (r: RoleResponse) => { toast.success(t.roleSaved); onSaved?.(r); onClose(); } };
    if (role) m.update.mutate({ id: role.id, body }, done);
    else m.create.mutate(body, done);
  };
  return (
    <Modal
      open
      onClose={onClose}
      title={role ? t.editRole : t.newRole}
      width={520}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>{tr().ops.cancel}</Button>
          <Button variant="primary" loading={pending} disabled={!name.trim()} onClick={submit}>{tr().ops.save}</Button>
        </>
      }
    >
      <form className="flex flex-col gap-4" onSubmit={(e) => (e.preventDefault(), name.trim() && submit())}>
        <Field label={t.roleName}>
          {(p) => <Input {...p} autoFocus maxLength={64} placeholder={t.roleNamePh} value={name} onChange={(e) => setName(e.target.value)} />}
        </Field>
        <Field label={t.roleDesc}>
          {(p) => <Textarea {...p} rows={2} value={description} onChange={(e) => setDescription(e.target.value)} />}
        </Field>
        <div className="flex flex-col gap-1.5">
          <span className="text-[13px] font-medium text-ink-2">{t.roleColor}</span>
          <div className="flex items-center gap-3">
            <HuePicker value={color} onChange={setColor} label={t.roleColor} />
            <RoleChip role={{ name: name.trim() || t.roleNamePh, color, description }} />
          </div>
        </div>
        <fieldset className="flex flex-col gap-1">
          <legend className="text-[13px] font-medium text-ink-2">{t.rolePerms}</legend>
          <p className="mb-1 text-[13px] text-ink-muted">{t.rolePermsHint}</p>
          {permissions.filter(permInUse).map((p) => {
            const [label, desc] = tr().people.perms[p] ?? [p, ""];
            const on = perms.includes(p);
            return (
              <label key={p} className="flex cursor-pointer items-start gap-2.5 rounded-md px-1.5 py-1 hover:bg-hover">
                <input type="checkbox" className="mt-0.5 size-4 shrink-0 accent-[var(--accent)]" checked={on} onChange={(e) => setPerms(e.target.checked ? [...perms, p] : perms.filter((x) => x !== p))} />
                <span className="min-w-0">
                  <span className="block text-[14px] font-medium text-ink">{label}</span>
                  {desc && <span className="block text-[13px] text-ink-muted">{desc}</span>}
                </span>
              </label>
            );
          })}
        </fieldset>
      </form>
    </Modal>
  );
}

/**
 * The custom roles of one member as chips, with a picker for people who may assign them. Roles
 * whose permissions the caller lacks are shown but cannot be toggled (the server refuses them).
 */
export function MemberRolesCell({ userId, userName, roles, held, canAssign }: {
  userId: string;
  userName: string;
  roles: RoleResponse[];
  held: string[];
  canAssign: boolean;
}) {
  const { workspaceId, can, isHolder } = useWorkspace();
  const m = useRoleMutations(workspaceId);
  const t = tr().org;
  const allowed = (r: RoleResponse) => isHolder || r.permissions.every((p) => can(p as Permission));
  const toggle = (id: string) => m.assign.mutate({ userId, roleIds: held.includes(id) ? held.filter((x) => x !== id) : [...held, id] });

  if (!canAssign || roles.length === 0) return <RoleChips roles={roles} ids={held} max={3} />;
  return (
    <Popover
      align="end"
      minWidth={240}
      trigger={({ ref, open: _o, ...p }) => (
        <button
          ref={ref}
          type="button"
          {...p}
          aria-label={t.rolesOf(userName)}
          className="flex min-h-[26px] min-w-0 max-w-[280px] items-center gap-1 rounded-md border border-dashed border-transparent px-1 hover:border-line-strong"
        >
          {held.length > 0 ? <RoleChips roles={roles} ids={held} max={3} /> : <span className="flex items-center gap-1 text-[13px] text-ink-faint"><IconPlus size={12} /> {t.assignRoles}</span>}
        </button>
      )}
    >
      {() => (
        <div className="flex flex-col py-1" role="group" aria-label={t.rolesOf(userName)}>
          {roles.map((r) => {
            const on = held.includes(r.id);
            return (
              <button
                key={r.id}
                type="button"
                role="menuitemcheckbox"
                aria-checked={on}
                disabled={!allowed(r) || m.assign.isPending}
                onClick={() => toggle(r.id)}
                className="flex h-8 items-center gap-2 rounded-md px-2 text-left hover:bg-hover disabled:cursor-not-allowed disabled:opacity-50"
              >
                <span className={`flex size-4 shrink-0 items-center justify-center rounded border ${on ? "border-accent bg-accent text-accent-on" : "border-line-strong"}`}>
                  {on && <IconCheck size={11} />}
                </span>
                <RoleChip role={r} />
              </button>
            );
          })}
        </div>
      )}
    </Popover>
  );
}

export function NoCustomRolesHint() {
  return <Alert>{tr().org.noCustomRoles}</Alert>;
}

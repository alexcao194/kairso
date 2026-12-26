"use client";

import { useEffect, useMemo, useRef, useState, type DragEvent, type ReactNode } from "react";
import type { OrgNodeResponse, RoleResponse, WorkspaceMemberResponse } from "@/lib/api/schema";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { rolesByMember, useAcceptedMembers, useCustomRoles, useOrgChart, useOrgChartMutations, useRoleMutations } from "@/lib/hooks/org";
import type { Permission } from "@/lib/domain/permissions";
import { RoleModal } from "@/components/settings/CustomRoles";
import { hueVars } from "@/lib/domain/hue";
import { Avatar, ProfileLink } from "@/components/ui/Avatar";
import { Button, IconButton } from "@/components/ui/Button";
import { Modal } from "@/components/ui/Modal";
import { Field, Input, SearchInput, Select } from "@/components/ui/form";
import { EmptyState, SkeletonRows } from "@/components/ui/feedback";
import { Menu } from "@/components/ui/Popover";
import { useConfirm } from "@/components/ui/Confirm";
import { IconCheck, IconChevronDown, IconChevronUp, IconEdit, IconMaximize, IconMinus, IconMore, IconOrgChart, IconPlus, IconTrash, IconUser, IconUsers } from "@/components/icons";
import { asHue, HuePicker, RoleChip, RoleChips } from "./RoleChips";
import { tr } from "@/lib/i18n";

const DND = "application/x-kairso-org";
type DragData = { nodeId: string } | { userId: string };
type Zone = "before" | "inside" | "after";

type Tree = {
  byId: Map<string, OrgNodeResponse>;
  children: Map<string, OrgNodeResponse[]>; // "" = roots
};

function buildTree(nodes: OrgNodeResponse[]): Tree {
  const byId = new Map(nodes.map((n) => [n.id, n]));
  const children = new Map<string, OrgNodeResponse[]>();
  nodes.forEach((n, i) => {
    // A parent that no longer exists (stale cache) puts the card at the top level.
    const key = n.parentId && byId.has(n.parentId) ? n.parentId : "";
    const list = children.get(key) ?? [];
    list.push({ ...n, position: n.position + i / 1e6 });
    children.set(key, list);
  });
  for (const list of children.values()) list.sort((a, b) => a.position - b.position);
  return { byId, children };
}

function descendants(tree: Tree, id: string): Set<string> {
  const out = new Set<string>([id]);
  const stack = [id];
  while (stack.length) for (const c of tree.children.get(stack.pop()!) ?? []) if (!out.has(c.id)) (out.add(c.id), stack.push(c.id));
  return out;
}

function unitSigners(n: OrgNodeResponse, memberById: Map<string, WorkspaceMemberResponse>): string[] {
  const c = memberById.get(n.kpiControllerId ?? "")?.userName;
  const a = memberById.get(n.kpiApproverId ?? "")?.userName;
  return [...(c ? [tr().kpiSheet.cardController(c)] : []), ...(a ? [tr().kpiSheet.cardApprover(a)] : [])];
}

/** The KPI signer a card would take from the units above it, starting at parentId. */
function inheritedSigner(tree: Tree, parentId: string, key: "kpiControllerId" | "kpiApproverId"): { userId: string; unit: string } | null {
  const seen = new Set<string>();
  for (let n = tree.byId.get(parentId); n && !seen.has(n.id); n = tree.byId.get(n.parentId ?? "")) {
    seen.add(n.id);
    const userId = n[key];
    if (userId) return { userId, unit: n.name };
  }
  return null;
}

function countPeople(tree: Tree, id: string): number {
  let n = 0;
  for (const c of tree.children.get(id) ?? []) n += (c.kind === "person" ? 1 : 0) + countPeople(tree, c.id);
  return n;
}

export function OrgChart() {
  const { workspaceId, can } = useWorkspace();
  const canEdit = can("org.manage");
  const chart = useOrgChart(workspaceId);
  const { members } = useAcceptedMembers(workspaceId);
  const roles = useCustomRoles(workspaceId).data ?? [];
  const m = useOrgChartMutations(workspaceId);
  const t = tr().org;

  const nodes = chart.data?.nodes ?? [];
  const tree = useMemo(() => buildTree(nodes), [nodes]);
  const memberById = useMemo(() => new Map(members.map((x) => [x.userId, x])), [members]);
  const heldBy = useMemo(() => rolesByMember(roles), [roles]);
  const placed = new Set(nodes.map((n) => n.userId).filter(Boolean));
  const unplaced = members.filter((x) => !placed.has(x.userId));

  const [zoom, setZoom] = useState(1);
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
  const [dragging, setDragging] = useState<DragData | null>(null);
  const [adding, setAdding] = useState<{ kind: "unit" | "person"; parentId?: string } | null>(null);
  const [editing, setEditing] = useState<OrgNodeResponse | null>(null);
  const [query, setQuery] = useState("");
  const scroller = useRef<HTMLDivElement>(null);
  const content = useRef<HTMLDivElement>(null);

  const forbidden = useMemo(() => (dragging && "nodeId" in dragging ? descendants(tree, dragging.nodeId) : new Set<string>()), [dragging, tree]);

  const drop = (data: DragData, parentId: string | undefined, position?: number) => {
    setDragging(null);
    if ("nodeId" in data) {
      if (parentId && forbidden.has(parentId)) return;
      m.update.mutate({ id: data.nodeId, body: { parentId: parentId ?? "", position } });
    } else {
      m.create.mutate({ kind: "person", userId: data.userId, parentId, position, name: "", title: "", color: "" });
    }
  };
  const dropOn = (target: OrgNodeResponse, zone: Zone, data: DragData) => {
    if (zone === "inside") return drop(data, target.id);
    const parentId = target.parentId && tree.byId.has(target.parentId) ? target.parentId : undefined;
    drop(data, parentId, Math.floor(target.position) + (zone === "after" ? 1 : 0));
  };

  // Ctrl/⌘ + wheel zooms; plain wheel scrolls.
  useEffect(() => {
    const el = scroller.current;
    if (!el) return;
    const onWheel = (e: WheelEvent) => {
      if (!e.ctrlKey && !e.metaKey) return;
      e.preventDefault();
      setZoom((z) => clampZoom(z * (e.deltaY < 0 ? 1.1 : 0.9)));
    };
    el.addEventListener("wheel", onWheel, { passive: false });
    return () => el.removeEventListener("wheel", onWheel);
  }, []);

  // Highlight and scroll to the first person matching the search.
  const match = query.trim().toLowerCase();
  const hits = useMemo(
    () => new Set(match ? nodes.filter((n) => (n.userId ? memberById.get(n.userId)?.userName ?? "" : n.name).toLowerCase().includes(match)).map((n) => n.id) : []),
    [match, nodes, memberById],
  );
  useEffect(() => {
    const first = [...hits][0];
    if (first) document.getElementById(`org-${first}`)?.scrollIntoView({ block: "center", inline: "center", behavior: "smooth" });
  }, [hits]);

  const fit = () => {
    const s = scroller.current, c = content.current;
    if (!s || !c) return;
    const natural = c.scrollWidth / zoom;
    setZoom(clampZoom(Math.min(1, (s.clientWidth - 48) / natural)));
  };

  const renderNode = (n: OrgNodeResponse): ReactNode => {
    const kids = tree.children.get(n.id) ?? [];
    const isCollapsed = collapsed.has(n.id);
    return (
      <li key={n.id}>
        <Card
          node={n}
          member={n.userId ? memberById.get(n.userId) : undefined}
          signers={unitSigners(n, memberById)}
          roles={roles}
          held={n.userId ? heldBy.get(n.userId) : undefined}
          peopleCount={n.kind === "unit" ? countPeople(tree, n.id) : kids.length}
          canEdit={canEdit}
          highlighted={hits.has(n.id)}
          dragging={dragging}
          forbidden={forbidden.has(n.id)}
          onDragStart={(d) => setDragging(d)}
          onDragEnd={() => setDragging(null)}
          onDrop={(zone, d) => dropOn(n, zone, d)}
          onEdit={() => setEditing(n)}
          onAdd={(kind) => setAdding({ kind, parentId: n.id })}
          onDelete={() => m.remove.mutate(n.id)}
        />
        {kids.length > 0 && (
          <button
            type="button"
            onClick={() => setCollapsed((s) => { const x = new Set(s); if (x.has(n.id)) x.delete(n.id); else x.add(n.id); return x; })}
            aria-expanded={!isCollapsed}
            aria-label={isCollapsed ? t.expand : t.collapse}
            className="relative z-[1] -mt-2.5 flex h-5 min-w-5 items-center justify-center gap-0.5 rounded-full border border-line-strong bg-surface px-1.5 text-[10.5px] font-medium text-ink-muted hover:text-ink"
          >
            {isCollapsed ? <>{kids.length}<IconChevronDown size={11} /></> : <IconChevronUp size={11} />}
          </button>
        )}
        {kids.length > 0 && !isCollapsed && <ul>{kids.map(renderNode)}</ul>}
      </li>
    );
  };

  const roots = tree.children.get("") ?? [];

  return (
    <div className="flex min-h-0 flex-1">
      {canEdit && (
        <aside className="flex w-[248px] shrink-0 flex-col border-r border-line bg-surface max-md:hidden">
          <div className="flex flex-col gap-2 border-b border-line p-3">
            <Button size="sm" variant="primary" onClick={() => setAdding({ kind: "unit" })}><IconPlus size={13} /> {t.addUnit}</Button>
            <Button size="sm" onClick={() => setAdding({ kind: "person" })}><IconUser size={13} /> {t.addPerson}</Button>
          </div>
          <p className="px-3 pt-3 text-[11px] font-medium uppercase tracking-wide text-ink-faint">{t.unplaced} · {unplaced.length}</p>
          <ul className="min-h-0 flex-1 overflow-y-auto p-2">
            {unplaced.length === 0 && <li className="px-1 py-2 text-[12px] text-ink-faint">{t.allPlaced}</li>}
            {unplaced.map((x) => (
              <li
                key={x.userId}
                draggable
                onDragStart={(e) => { e.dataTransfer.setData(DND, JSON.stringify({ userId: x.userId })); e.dataTransfer.effectAllowed = "move"; setDragging({ userId: x.userId }); }}
                onDragEnd={() => setDragging(null)}
                className="flex cursor-grab items-center gap-2 rounded-md px-2 py-1.5 hover:bg-hover active:cursor-grabbing"
              >
                <Avatar link person={{ id: x.userId, name: x.userName, avatar: x.userAvatar }} size="sm" />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-[12.5px] font-medium">{x.userName}</span>
                  <RoleChips roles={roles} ids={heldBy.get(x.userId)} max={2} size="xs" />
                </span>
              </li>
            ))}
          </ul>
          <p className="border-t border-line p-3 text-[11.5px] leading-snug text-ink-faint">{t.dragHint}</p>
        </aside>
      )}

      <div className="relative flex min-w-0 flex-1 flex-col bg-canvas">
        <div className="flex h-toolbar shrink-0 items-center gap-2 border-b border-line bg-surface px-3">
          <SearchInput value={query} onChange={setQuery} placeholder={t.search} label={t.search} className="w-[220px] max-sm:w-[150px]" />
          <span className="flex-1" />
          {canEdit && (
            <span className="flex gap-1 md:hidden">
              <IconButton size="sm" label={t.addUnit} onClick={() => setAdding({ kind: "unit" })}><IconPlus size={13} /></IconButton>
              <IconButton size="sm" label={t.addPerson} onClick={() => setAdding({ kind: "person" })}><IconUser size={13} /></IconButton>
            </span>
          )}
          <IconButton size="sm" variant="ghost" label={t.zoomOut} onClick={() => setZoom((z) => clampZoom(z - 0.1))}><IconMinus size={13} /></IconButton>
          <button type="button" onClick={() => setZoom(1)} title={t.zoomReset} className="h-ctl-sm w-12 rounded-md font-mono text-[11.5px] text-ink-muted hover:bg-hover">{Math.round(zoom * 100)}%</button>
          <IconButton size="sm" variant="ghost" label={t.zoomIn} onClick={() => setZoom((z) => clampZoom(z + 0.1))}><IconPlus size={13} /></IconButton>
          <IconButton size="sm" variant="ghost" label={t.fit} onClick={fit}><IconMaximize size={13} /></IconButton>
        </div>

        <div ref={scroller} className="relative min-h-0 flex-1 overflow-auto">
          {chart.isLoading ? (
            <div className="p-6"><SkeletonRows rows={5} /></div>
          ) : roots.length === 0 ? (
            <RootDrop active={!!dragging} onDrop={(d) => drop(d, undefined)} big>
              <EmptyState icon={<IconOrgChart />} title={t.emptyChart} description={canEdit ? t.emptyChartDesc : t.emptyChartViewer} />
            </RootDrop>
          ) : (
            <div className="flex min-w-max flex-col items-center px-6 pb-16 pt-6">
              {canEdit && dragging && "nodeId" in dragging && <RootDrop active onDrop={(d) => drop(d, undefined)} />}
              <div ref={content} className="org-tree" style={{ zoom }}>
                <ul>{roots.map(renderNode)}</ul>
              </div>
            </div>
          )}
        </div>
      </div>

      {adding && <AddNodeModal kind={adding.kind} parentId={adding.parentId} tree={tree} memberById={memberById} roles={roles} heldBy={heldBy} unplaced={unplaced} onClose={() => setAdding(null)} />}
      {editing && <EditNodeModal node={editing} tree={tree} memberById={memberById} roles={roles} heldBy={heldBy} onClose={() => setEditing(null)} />}
    </div>
  );
}

const clampZoom = (z: number) => Math.min(2, Math.max(0.3, Math.round(z * 100) / 100));

function readDrag(e: DragEvent): DragData | null {
  try {
    const raw = e.dataTransfer.getData(DND);
    return raw ? (JSON.parse(raw) as DragData) : null;
  } catch {
    return null;
  }
}

function RootDrop({ active, onDrop, children, big }: { active: boolean; onDrop: (d: DragData) => void; children?: ReactNode; big?: boolean }) {
  const [over, setOver] = useState(false);
  return (
    <div
      onDragOver={(e) => { if (!active) return; e.preventDefault(); setOver(true); }}
      onDragLeave={() => setOver(false)}
      onDrop={(e) => { e.preventDefault(); setOver(false); const d = readDrag(e); if (d) onDrop(d); }}
      className={big ? `flex h-full items-center justify-center p-6 ${over ? "bg-accent-softer" : ""}` : `mb-5 flex h-12 w-full max-w-[520px] items-center justify-center rounded-lg border-2 border-dashed text-[12.5px] ${over ? "border-accent bg-accent-soft text-accent-ink" : "border-line-strong text-ink-muted"}`}
    >
      {children ?? tr().org.dropRoot}
    </div>
  );
}

function Card({
  node, member, signers, roles, held, peopleCount, canEdit, highlighted, dragging, forbidden, onDragStart, onDragEnd, onDrop, onEdit, onAdd, onDelete,
}: {
  node: OrgNodeResponse;
  member?: WorkspaceMemberResponse;
  /** The unit's own KPI signers, when it sets any. */
  signers?: string[];
  roles: RoleResponse[];
  held?: string[];
  peopleCount: number;
  canEdit: boolean;
  highlighted: boolean;
  dragging: DragData | null;
  forbidden: boolean;
  onDragStart: (d: DragData) => void;
  onDragEnd: () => void;
  onDrop: (zone: Zone, d: DragData) => void;
  onEdit: () => void;
  onAdd: (kind: "unit" | "person") => void;
  onDelete: () => void;
}) {
  const t = tr().org;
  const confirm = useConfirm();
  const [zone, setZone] = useState<Zone | null>(null);
  const isUnit = node.kind === "unit";
  const name = isUnit ? node.name : member?.userName ?? "—";
  const hue = asHue(node.color);
  const zoneAt = (e: DragEvent<HTMLDivElement>): Zone => {
    const r = e.currentTarget.getBoundingClientRect();
    const f = (e.clientX - r.left) / r.width;
    return f < 0.22 ? "before" : f > 0.78 ? "after" : "inside";
  };
  const accepts = canEdit && !!dragging && !forbidden;

  return (
    <div
      id={`org-${node.id}`}
      draggable={canEdit}
      onDragStart={(e) => {
        e.stopPropagation();
        e.dataTransfer.setData(DND, JSON.stringify({ nodeId: node.id }));
        e.dataTransfer.effectAllowed = "move";
        onDragStart({ nodeId: node.id });
      }}
      onDragEnd={onDragEnd}
      onDragOver={(e) => { if (!accepts) return; e.preventDefault(); e.stopPropagation(); setZone(zoneAt(e)); }}
      onDragLeave={() => setZone(null)}
      onDrop={(e) => { if (!accepts) return; e.preventDefault(); e.stopPropagation(); const z = zoneAt(e); setZone(null); const d = readDrag(e); if (d) onDrop(z, d); }}
      onDoubleClick={canEdit ? onEdit : undefined}
      style={isUnit ? hueVars(hue) : undefined}
      className={`group relative w-[208px] rounded-lg border bg-surface text-left shadow-sm transition-[box-shadow,opacity] ${
        canEdit ? "cursor-grab active:cursor-grabbing" : ""
      } ${dragging && "nodeId" in dragging && dragging.nodeId === node.id ? "opacity-40" : ""} ${
        zone === "inside" ? "border-accent ring-2 ring-accent" : highlighted ? "border-accent ring-2 ring-accent-border" : "border-line"
      }`}
    >
      {zone === "before" && <span className="absolute -left-[9px] top-1 bottom-1 w-[3px] rounded-full bg-accent" aria-hidden="true" />}
      {zone === "after" && <span className="absolute -right-[9px] top-1 bottom-1 w-[3px] rounded-full bg-accent" aria-hidden="true" />}
      {isUnit ? (
        <div className="overflow-hidden rounded-lg">
          <div className="h-1.5 bg-(--hv)" />
          <div className="flex items-start gap-2.5 px-3 py-2.5">
            <span className="flex size-8 shrink-0 items-center justify-center rounded-md bg-(--hs) text-(--h)"><IconUsers size={16} /></span>
            <span className="min-w-0 flex-1">
              <span className="block truncate text-[13px] font-semibold text-ink">{name}</span>
              {node.title && <span className="block truncate text-[11.5px] text-ink-muted">{node.title}</span>}
              <span className="block text-[11px] text-ink-faint">{t.people(peopleCount)}</span>
              {signers?.map((x) => <span key={x} className="block truncate text-[11px] text-ink-faint" title={x}>{x}</span>)}
            </span>
          </div>
        </div>
      ) : (
        <div className="flex flex-col items-center gap-1 px-3 pb-2.5 pt-3 text-center">
          <ProfileLink person={{ id: member?.userId, name }} className="flex w-full flex-col items-center gap-1 !rounded-md">
            <Avatar person={{ id: member?.userId, name, avatar: member?.userAvatar }} size="lg" />
            <span className="w-full truncate text-[13px] font-semibold text-ink">{name}</span>
          </ProfileLink>
          <span className="flex min-h-[18px] w-full justify-center"><RoleChips roles={roles} ids={held} max={2} size="xs" /></span>
        </div>
      )}
      {canEdit && (
        <span className="absolute right-1 top-1.5 opacity-0 focus-within:opacity-100 group-hover:opacity-100">
          <Menu
            align="end"
            trigger={({ ref, open: _o, ...p }) => (
              <button ref={ref} type="button" {...p} aria-label={t.editCard} className="flex size-6 items-center justify-center rounded-md bg-surface text-ink-faint hover:bg-hover hover:text-ink">
                <IconMore size={14} />
              </button>
            )}
            items={[
              { label: t.editCard, icon: <IconEdit size={13} />, onSelect: onEdit },
              { label: t.addUnit, icon: <IconPlus size={13} />, onSelect: () => onAdd("unit") },
              { label: t.addPerson, icon: <IconUser size={13} />, onSelect: () => onAdd("person") },
              {
                label: t.deleteCard, icon: <IconTrash size={13} />, danger: true, separated: true,
                onSelect: async () => { if (await confirm({ title: t.confirmDeleteCard(name), message: t.deleteCardDesc, danger: true })) onDelete(); },
              },
            ]}
          />
        </span>
      )}
    </div>
  );
}

/** Indented list of the cards a node may be placed under (everything but itself and below). */
function ParentSelect({ id, value, onChange, tree, memberById, exclude }: {
  id: string;
  value: string;
  onChange: (v: string) => void;
  tree: Tree;
  memberById: Map<string, WorkspaceMemberResponse>;
  exclude?: Set<string>;
}) {
  const opts: Array<{ id: string; label: string }> = [];
  const walk = (parent: string, depth: number) => {
    for (const n of tree.children.get(parent) ?? []) {
      if (exclude?.has(n.id)) continue;
      const label = n.kind === "unit" ? n.name : memberById.get(n.userId ?? "")?.userName ?? "—";
      opts.push({ id: n.id, label: `${"  ".repeat(depth)}${depth ? "└ " : ""}${label}${n.kind === "unit" && n.title ? ` · ${n.title}` : ""}` });
      walk(n.id, depth + 1);
    }
  };
  walk("", 0);
  return (
    <Select id={id} value={value} onChange={(e) => onChange(e.target.value)}>
      <option value="">{tr().org.noParent}</option>
      {opts.map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
    </Select>
  );
}

function AddNodeModal({ kind, parentId, tree, memberById, roles, heldBy, unplaced, onClose }: {
  kind: "unit" | "person";
  parentId?: string;
  tree: Tree;
  memberById: Map<string, WorkspaceMemberResponse>;
  roles: RoleResponse[];
  heldBy: Map<string, string[]>;
  unplaced: WorkspaceMemberResponse[];
  onClose: () => void;
}) {
  const { workspaceId } = useWorkspace();
  const m = useOrgChartMutations(workspaceId);
  const roleM = useRoleMutations(workspaceId);
  const t = tr().org;
  const [name, setName] = useState("");
  const [title, setTitle] = useState("");
  const [color, setColor] = useState(kind === "unit" ? "blue" : "");
  const [parent, setParent] = useState(parentId ?? "");
  const [controller, setController] = useState("");
  const [approver, setApprover] = useState("");
  const [creating, setCreating] = useState(false);
  const [userId, setUserId] = useState(unplaced[0]?.userId ?? "");
  const [picked, setPicked] = useState<string[] | null>(null); // null: unchanged
  const held = heldBy.get(userId) ?? [];
  const chosen = picked ?? held;
  const valid = kind === "unit" ? !!name.trim() : !!userId;
  const submit = () =>
    m.create.mutate(
      { kind, name: name.trim(), title: kind === "unit" ? title.trim() : "", color, parentId: parent || undefined, userId: kind === "person" ? userId : undefined, kpiControllerId: controller || undefined, kpiApproverId: approver || undefined },
      {
        onSuccess: () => {
          if (kind === "person" && picked && !sameIds(picked, held)) roleM.assign.mutate({ userId, roleIds: picked });
          onClose();
        },
      },
    );
  return (
    <Modal
      open
      onClose={onClose}
      title={kind === "unit" ? t.addUnit : t.addPerson}
      footer={<><Button variant="ghost" onClick={onClose}>{tr().ops.cancel}</Button><Button variant="primary" disabled={!valid} loading={m.create.isPending} onClick={submit}>{tr().ops.save}</Button></>}
    >
      <form className="flex flex-col gap-4" onSubmit={(e) => (e.preventDefault(), valid && submit())}>
        {kind === "unit" ? (
          <Field label={t.unitName} required>{(p) => <Input {...p} autoFocus maxLength={128} placeholder={t.unitNamePh} value={name} onChange={(e) => setName(e.target.value)} />}</Field>
        ) : (
          <Field label={t.member} required>
            {(p) => (
              <Select {...p} value={userId} onChange={(e) => (setUserId(e.target.value), setPicked(null))}>
                {unplaced.length === 0 && <option value="">{t.allPlaced}</option>}
                {unplaced.map((x) => <option key={x.userId} value={x.userId}>{x.userName} (@{x.userAlias})</option>)}
              </Select>
            )}
          </Field>
        )}
        {kind === "unit" ? (
          <Field label={t.subtitle}>{(p) => <Input {...p} maxLength={128} value={title} onChange={(e) => setTitle(e.target.value)} />}</Field>
        ) : (
          userId && <PersonRolesField target={memberById.get(userId)} roles={roles} value={chosen} onChange={setPicked} onCreate={() => setCreating(true)} />
        )}
        <Field label={t.parent}>{(p) => <ParentSelect id={p.id} value={parent} onChange={setParent} tree={tree} memberById={memberById} />}</Field>
        {kind === "unit" && <KpiSignersFields tree={tree} parentId={parent} memberById={memberById} controller={controller} approver={approver} onController={setController} onApprover={setApprover} />}
        {kind === "unit" && (
          <div className="flex flex-col gap-1.5"><span className="text-[12px] font-medium text-ink-2">{t.color}</span><HuePicker value={color} onChange={setColor} label={t.color} /></div>
        )}
      </form>
      {creating && <RoleModal role={null} onClose={() => setCreating(false)} onSaved={(r) => setPicked([...chosen, r.id])} />}
    </Modal>
  );
}

function EditNodeModal({ node, tree, memberById, roles, heldBy, onClose }: {
  node: OrgNodeResponse;
  tree: Tree;
  memberById: Map<string, WorkspaceMemberResponse>;
  roles: RoleResponse[];
  heldBy: Map<string, string[]>;
  onClose: () => void;
}) {
  const { workspaceId } = useWorkspace();
  const m = useOrgChartMutations(workspaceId);
  const roleM = useRoleMutations(workspaceId);
  const held = (node.userId && heldBy.get(node.userId)) || [];
  const [picked, setPicked] = useState<string[] | null>(null);
  const chosen = picked ?? held;
  const [creating, setCreating] = useState(false);
  const t = tr().org;
  const isUnit = node.kind === "unit";
  const [name, setName] = useState(node.name);
  const [title, setTitle] = useState(node.title);
  const [color, setColor] = useState(node.color);
  const [controller, setController] = useState(node.kpiControllerId ?? "");
  const [approver, setApprover] = useState(node.kpiApproverId ?? "");
  const currentParent = node.parentId && tree.byId.has(node.parentId) ? node.parentId : "";
  const [parent, setParent] = useState(currentParent);
  const exclude = useMemo(() => descendants(tree, node.id), [tree, node.id]);
  const valid = !isUnit || !!name.trim();
  const submit = () =>
    m.update.mutate(
      { id: node.id, body: { name: isUnit ? name.trim() : undefined, title: isUnit ? title.trim() : undefined, color, parentId: parent !== currentParent ? parent : undefined, kpiControllerId: isUnit ? controller : undefined, kpiApproverId: isUnit ? approver : undefined } },
      {
        onSuccess: () => {
          if (node.userId && picked && !sameIds(picked, held)) roleM.assign.mutate({ userId: node.userId, roleIds: picked });
          onClose();
        },
      },
    );
  const member = node.userId ? memberById.get(node.userId) : undefined;
  return (
    <Modal
      open
      onClose={onClose}
      title={t.editCard}
      footer={<><Button variant="ghost" onClick={onClose}>{tr().ops.cancel}</Button><Button variant="primary" disabled={!valid} loading={m.update.isPending} onClick={submit}>{tr().ops.save}</Button></>}
    >
      <form className="flex flex-col gap-4" onSubmit={(e) => (e.preventDefault(), valid && submit())}>
        {isUnit ? (
          <Field label={t.unitName} required>{(p) => <Input {...p} autoFocus maxLength={128} value={name} onChange={(e) => setName(e.target.value)} />}</Field>
        ) : (
          <div className="flex items-center gap-2.5">
            <Avatar person={{ id: member?.userId, name: member?.userName, avatar: member?.userAvatar }} size="md" />
            <span className="text-[13px] font-medium">{member?.userName}</span>
          </div>
        )}
        {isUnit ? (
          <Field label={t.subtitle}>{(p) => <Input {...p} maxLength={128} value={title} onChange={(e) => setTitle(e.target.value)} />}</Field>
        ) : (
          <PersonRolesField target={member} roles={roles} value={chosen} onChange={setPicked} onCreate={() => setCreating(true)} />
        )}
        <Field label={t.parent}>{(p) => <ParentSelect id={p.id} value={parent} onChange={setParent} tree={tree} memberById={memberById} exclude={exclude} />}</Field>
        {isUnit && <KpiSignersFields tree={tree} parentId={parent} memberById={memberById} controller={controller} approver={approver} onController={setController} onApprover={setApprover} />}
        {isUnit && (
          <div className="flex flex-col gap-1.5"><span className="text-[12px] font-medium text-ink-2">{t.color}</span><HuePicker value={color} onChange={setColor} label={t.color} /></div>
        )}
      </form>
      {creating && <RoleModal role={null} onClose={() => setCreating(false)} onSaved={(r) => setPicked([...chosen, r.id])} />}
    </Modal>
  );
}

const sameIds = (a: string[], b: string[]) => a.length === b.length && a.every((x) => b.includes(x));

/** Who controls and approves the KPI sheets of the people below a unit. */
function KpiSignersFields({ tree, parentId, memberById, controller, approver, onController, onApprover }: {
  tree: Tree;
  parentId: string;
  memberById: Map<string, WorkspaceMemberResponse>;
  controller: string;
  approver: string;
  onController: (id: string) => void;
  onApprover: (id: string) => void;
}) {
  const t = tr().kpiSheet;
  const members = [...memberById.values()].sort((a, b) => a.userName.localeCompare(b.userName));
  const field = (label: string, key: "kpiControllerId" | "kpiApproverId", value: string, onChange: (id: string) => void) => {
    const from = inheritedSigner(tree, parentId, key);
    const name = from && memberById.get(from.userId)?.userName;
    return (
      <Field label={label}>
        {(p) => (
          <Select {...p} value={value} onChange={(e) => onChange(e.target.value)}>
            <option value="">{name ? t.inheritFrom(name, from.unit) : t.inheritNone}</option>
            {members.map((x) => <option key={x.userId} value={x.userId}>{x.userName} (@{x.userAlias})</option>)}
          </Select>
        )}
      </Field>
    );
  };
  return (
    <fieldset className="flex flex-col gap-2 rounded-md border border-line p-3">
      <legend className="px-1 text-[12px] font-medium text-ink-2">{t.orgTitle}</legend>
      <div className="flex flex-col gap-3">
        {field(t.orgController, "kpiControllerId", controller, onController)}
        {field(t.orgApprover, "kpiApproverId", approver, onApprover)}
      </div>
      <p className="text-[12px] text-ink-faint">{t.orgHint}</p>
    </fieldset>
  );
}

/**
 * A person's role on the chart: the custom roles they hold, picked from the workspace's roles (no
 * free text). The holder can create a role on the spot; it is then ticked for this person.
 * Assigning needs members.manage, and only roles whose permissions the caller has.
 */
function PersonRolesField({ target, roles, value, onChange, onCreate }: {
  target?: WorkspaceMemberResponse;
  roles: RoleResponse[];
  value: string[];
  onChange: (ids: string[]) => void;
  onCreate: () => void;
}) {
  const { can, isHolder } = useWorkspace();
  const t = tr().org;
  const canAssign = can("members.manage") && (target?.role !== "holder" || isHolder);
  const allowed = (r: RoleResponse) => isHolder || r.permissions.every((p) => can(p as Permission));
  const toggle = (id: string) => onChange(value.includes(id) ? value.filter((x) => x !== id) : [...value, id]);

  return (
    <fieldset className="flex flex-col gap-1.5">
      <legend className="mb-1.5 text-[12px] font-medium text-ink-2">{t.personRoles}</legend>
      {!canAssign ? (
        <>
          {value.length > 0 ? <RoleChips roles={roles} ids={value} max={6} /> : <span className="text-[12.5px] text-ink-faint">—</span>}
          <p className="text-[12px] text-ink-faint">{t.personRolesReadOnly}</p>
        </>
      ) : (
        <>
          {roles.length === 0 ? (
            <p className="text-[12.5px] text-ink-muted">{t.personNoRoles}</p>
          ) : (
            <div className="flex max-h-[200px] flex-col overflow-y-auto rounded-md border border-line p-1">
              {roles.map((r) => {
                const on = value.includes(r.id);
                const ok = allowed(r);
                return (
                  <label key={r.id} title={ok ? undefined : t.roleLocked} className={`flex h-8 items-center gap-2 rounded-md px-2 has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-accent ${ok ? "cursor-pointer hover:bg-hover" : "cursor-not-allowed opacity-50"}`}>
                    <input type="checkbox" className="sr-only" checked={on} disabled={!ok} onChange={() => toggle(r.id)} />
                    <span aria-hidden="true" className={`flex size-4 shrink-0 items-center justify-center rounded border ${on ? "border-accent bg-accent text-accent-on" : "border-line-strong"}`}>
                      {on && <IconCheck size={11} />}
                    </span>
                    <RoleChip role={r} />
                  </label>
                );
              })}
            </div>
          )}
          <div className="flex flex-wrap items-center gap-2">
            <p className="mr-auto text-[12px] text-ink-faint">{t.personRolesHint}</p>
            {isHolder
              ? <Button size="sm" variant="ghost" onClick={onCreate}><IconPlus size={13} /> {t.newRole}</Button>
              : <p className="w-full text-[12px] text-ink-faint">{t.holderOnlyRoles}</p>}
          </div>
        </>
      )}
    </fieldset>
  );
}

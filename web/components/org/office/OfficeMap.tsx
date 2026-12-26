"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { FloorResponse, LayoutItem, OfficeResponse, WorkspaceMemberResponse } from "@/lib/api/schema";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { useAuth } from "@/lib/auth/AuthContext";
import { useUrlState } from "@/lib/hooks/useUrlState";
import { rolesByMember, useAcceptedMembers, useCustomRoles, useFloor, useOffice, useOfficeMutations, useSeatMutations } from "@/lib/hooks/org";
import { useToast } from "@/lib/toast/ToastProvider";
import { Avatar } from "@/components/ui/Avatar";
import { Button, IconButton } from "@/components/ui/Button";
import { Modal } from "@/components/ui/Modal";
import { Field, Input, SearchInput, Select, SegmentedControl, Switch } from "@/components/ui/form";
import { EmptyState, SkeletonRows } from "@/components/ui/feedback";
import { Menu } from "@/components/ui/Popover";
import { useConfirm } from "@/components/ui/Confirm";
import {
  IconBuilding, IconChevronDown, IconChevronRight, IconClose, IconCopy, IconCrosshair, IconEdit, IconLock, IconMaximize, IconMinus,
  IconMore, IconPlus, IconRedo, IconRotate, IconSave, IconSettings, IconTrash, IconUndo,
} from "@/components/icons";
import { RoleChips, HuePicker } from "../RoleChips";
import { CATALOG, GROUPS, isArea, isSeat, TypePreview } from "./catalog";
import { DND_ITEM, DND_PERSON, FloorCanvas, type SeatDrop } from "./FloorCanvas";
import { cornersOf, newItemId, resized, round1, snapTo } from "./geometry";
import { tr } from "@/lib/i18n";

const GRIDS = ["0", "5", "10", "20", "50"] as const;
const clampScale = (s: number) => Math.min(3, Math.max(0.15, Math.round(s * 100) / 100));

export function OfficeMap() {
  const { workspaceId, can } = useWorkspace();
  const { user } = useAuth();
  const canEdit = can("org.manage");
  const t = tr().org;
  const office = useOffice(workspaceId);
  const { members } = useAcceptedMembers(workspaceId);
  const memberById = useMemo(() => new Map(members.map((m) => [m.userId, m])), [members]);
  const [floorParam, setFloorParam] = useUrlState("floor");
  const floors = office.data?.floors ?? [];
  const buildings = office.data?.buildings ?? [];
  const floorId = floors.some((f) => f.id === floorParam) ? floorParam : orderedFloors(office.data)[0]?.id ?? null;
  const floor = useFloor(workspaceId, floorId);
  const seatM = useSeatMutations(workspaceId);
  const officeM = useOfficeMutations(workspaceId);
  const toast = useToast();
  const confirm = useConfirm();

  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState<LayoutItem[] | null>(null);
  const [past, setPast] = useState<LayoutItem[][]>([]);
  const [future, setFuture] = useState<LayoutItem[][]>([]);
  const [selection, setSelection] = useState<string[]>([]);
  const [grid, setGrid] = useState(10);
  const [scale, setScale] = useState(0.6);
  const [focusUser, setFocusUser] = useState<string | null>(null);
  const [panelUser, setPanelUser] = useState<string | null>(null);
  const [modal, setModal] = useState<null | { kind: "building"; id?: string; name?: string } | { kind: "floor"; buildingId: string } | { kind: "floorSettings"; floor: FloorResponse }>(null);
  const scroller = useRef<HTMLDivElement>(null);
  const fitted = useRef<string | null>(null);

  const saved = floor.data?.layout ?? [];
  const items = draft ?? saved;
  const dirty = editing && draft !== null && JSON.stringify(draft) !== JSON.stringify(saved);
  const width = floor.data?.width ?? 1600;
  const height = floor.data?.height ?? 1000;
  const seats = floor.data?.seats ?? [];

  const canMoveSeat = useCallback((uid: string) => uid === user?.id || canEdit, [user?.id, canEdit]);

  // Fit the floor to the view the first time it opens.
  const fit = useCallback(() => {
    const sc = scroller.current;
    if (!sc) return;
    setScale(clampScale(Math.min((sc.clientWidth - 48) / width, (sc.clientHeight - 48) / height)));
  }, [width, height]);
  useEffect(() => {
    if (floor.data && fitted.current !== floor.data.id) {
      fitted.current = floor.data.id;
      fit();
    }
  }, [floor.data, fit]);

  // Ctrl/⌘ + wheel zooms around the floor.
  useEffect(() => {
    const el = scroller.current;
    if (!el) return;
    const onWheel = (e: WheelEvent) => {
      if (!e.ctrlKey && !e.metaKey) return;
      e.preventDefault();
      setScale((s) => clampScale(s * (e.deltaY < 0 ? 1.1 : 0.9)));
    };
    el.addEventListener("wheel", onWheel, { passive: false });
    return () => el.removeEventListener("wheel", onWheel);
  }, [floorId]);

  // ---- Layout editing with undo ----
  const commit = useCallback((next: LayoutItem[]) => {
    setPast((p) => [...p.slice(-99), items]);
    setFuture([]);
    setDraft(next);
  }, [items]);
  const undo = () => {
    if (!past.length) return;
    setFuture((f) => [items, ...f]);
    setDraft(past[past.length - 1]);
    setPast((p) => p.slice(0, -1));
  };
  const redo = () => {
    if (!future.length) return;
    setPast((p) => [...p, items]);
    setDraft(future[0]);
    setFuture((f) => f.slice(1));
  };
  const resetEditor = () => {
    setDraft(null);
    setPast([]);
    setFuture([]);
    setSelection([]);
  };
  const leaveEdit = async () => {
    if (dirty && !(await confirm({ title: t.confirmDiscard, danger: true }))) return false;
    resetEditor();
    setEditing(false);
    return true;
  };
  const save = () => {
    if (!floorId || !draft) return;
    officeM.updateFloor.mutate({ id: floorId, body: { layout: draft } }, {
      onSuccess: () => { toast.success(t.layoutSaved); resetEditor(); },
    });
  };
  const switchFloor = async (id: string) => {
    if (id === floorId) return;
    if (editing && !(await leaveEdit())) return;
    setFocusUser(null);
    setFloorParam(id);
  };

  const viewCenter = () => {
    const sc = scroller.current;
    if (!sc) return { x: width / 2, y: height / 2 };
    return { x: (sc.scrollLeft + sc.clientWidth / 2 - 24) / scale, y: (sc.scrollTop + sc.clientHeight / 2 - 24) / scale };
  };
  const addItem = (type: string, at = viewCenter()) => {
    const c = CATALOG[type];
    const g = grid || 1;
    const x = Math.min(width - c.w / 2, Math.max(c.w / 2, snapTo(at.x - c.w / 2, g) + c.w / 2));
    const y = Math.min(height - c.h / 2, Math.max(c.h / 2, snapTo(at.y - c.h / 2, g) + c.h / 2));
    const it: LayoutItem = { id: newItemId(), type, x: round1(x), y: round1(y), w: c.w, h: c.h, rotation: 0 };
    commit([...items, it]);
    setSelection([it.id]);
  };
  const patchSelected = (patch: Partial<LayoutItem>) => commit(items.map((it) => (selection.includes(it.id) ? { ...it, ...patch } : it)));
  const removeSelected = () => { if (selection.length) (commit(items.filter((it) => !selection.includes(it.id))), setSelection([])); };
  const duplicateSelected = () => {
    const copies = items.filter((it) => selection.includes(it.id)).map((it) => ({ ...it, id: newItemId(), x: it.x + (grid || 10) * 2, y: it.y + (grid || 10) * 2, locked: false }));
    if (!copies.length) return;
    commit([...items, ...copies]);
    setSelection(copies.map((c) => c.id));
  };
  const reorder = (front: boolean) => {
    const zs = items.map((i) => i.z ?? 0);
    const z = front ? Math.max(...zs) + 1 : Math.min(...zs) - 1;
    patchSelected({ z });
  };

  // Keyboard shortcuts while editing.
  const keyState = useRef({ undo, redo, removeSelected, duplicateSelected, commit, items, selection, grid });
  keyState.current = { undo, redo, removeSelected, duplicateSelected, commit, items, selection, grid };
  useEffect(() => {
    if (!editing) return;
    const onKey = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement;
      if (el.closest("input, textarea, select, [contenteditable=true], dialog")) return;
      const k = keyState.current;
      const mod = e.ctrlKey || e.metaKey;
      if (mod && e.key.toLowerCase() === "z") (e.preventDefault(), e.shiftKey ? k.redo() : k.undo());
      else if (mod && e.key.toLowerCase() === "y") (e.preventDefault(), k.redo());
      else if (mod && e.key.toLowerCase() === "d") (e.preventDefault(), k.duplicateSelected());
      else if (mod && e.key.toLowerCase() === "a") (e.preventDefault(), setSelection(k.items.map((i) => i.id)));
      else if (e.key === "Delete" || e.key === "Backspace") (e.preventDefault(), k.removeSelected());
      else if (e.key === "Escape") setSelection([]);
      else if (e.key.startsWith("Arrow") && k.selection.length) {
        e.preventDefault();
        const step = e.shiftKey ? k.grid || 10 : 1;
        const dx = e.key === "ArrowLeft" ? -step : e.key === "ArrowRight" ? step : 0;
        const dy = e.key === "ArrowUp" ? -step : e.key === "ArrowDown" ? step : 0;
        k.commit(k.items.map((it) => (k.selection.includes(it.id) && !it.locked ? { ...it, x: it.x + dx, y: it.y + dy } : it)));
      } else if (e.key.toLowerCase() === "r" && !mod && k.selection.length) {
        k.commit(k.items.map((it) => (k.selection.includes(it.id) && !it.locked ? { ...it, rotation: (it.rotation + 90) % 360 } : it)));
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [editing]);

  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  const onSeat = (d: SeatDrop) => {
    if (!floorId) return;
    seatM.seat.mutate({ ...d, floorId });
  };

  const focus = (uid: string) => {
    const s = office.data?.seats.find((x) => x.userId === uid);
    if (!s) return toast.info(t.noSeat);
    setFocusUser(uid);
    if (s.floorId !== floorId) void switchFloor(s.floorId).then(() => setFocusUser(uid));
    // Centre the person once the floor is drawn.
    setTimeout(() => {
      const sc = scroller.current;
      const fs = (s.floorId === floorId ? seats : office.data?.seats ?? []).find((x) => x.userId === uid) ?? s;
      if (sc) sc.scrollTo({ left: fs.x * scale - sc.clientWidth / 2 + 24, top: fs.y * scale - sc.clientHeight / 2 + 24, behavior: "smooth" });
    }, s.floorId === floorId ? 0 : 400);
    setTimeout(() => setFocusUser((f) => (f === uid ? null : f)), 4000);
  };

  const selectedItems = items.filter((i) => selection.includes(i.id));

  if (office.isLoading) return <div className="p-6"><SkeletonRows rows={6} /></div>;

  return (
    <div className="flex min-h-0 flex-1">
      <aside className="flex w-[264px] shrink-0 flex-col border-r border-line bg-surface max-md:hidden">
        <FloorNav
          data={office.data}
          floorId={floorId}
          canEdit={canEdit}
          onPick={switchFloor}
          onAddBuilding={() => setModal({ kind: "building" })}
          onRenameBuilding={(id, name) => setModal({ kind: "building", id, name })}
          onDeleteBuilding={async (id, name) => { if (await confirm({ title: t.confirmDeleteBuilding(name), message: t.deleteBuildingDesc, danger: true })) officeM.deleteBuilding.mutate(id); }}
          onAddFloor={(buildingId) => setModal({ kind: "floor", buildingId })}
          onFloorSettings={(f) => setModal({ kind: "floorSettings", floor: f })}
        />
        <PeoplePanel
          office={office.data}
          floorId={floorId}
          members={members}
          meId={user?.id}
          canMove={canMoveSeat}
          canEdit={canEdit}
          disabled={editing || !floorId}
          onDragUser={setPanelUser}
          onFocus={focus}
          onUnseat={(uid) => seatM.unseat.mutate(uid)}
        />
      </aside>

      <div className="flex min-w-0 flex-1 flex-col bg-canvas">
        <div className="flex h-toolbar shrink-0 items-center gap-1.5 overflow-x-auto border-b border-line bg-surface px-3">
          {floor.data && (
            <span className="mr-1 truncate text-[13px] font-semibold">
              {buildings.find((b) => b.id === floor.data!.buildingId)?.name} · {floor.data.name}
            </span>
          )}
          {editing && dirty && <span className="rounded-full bg-warning-bg px-2 py-0.5 text-[11px] font-medium text-warning">{t.unsaved}</span>}
          <span className="flex-1" />
          {editing && (
            <>
              <IconButton size="sm" variant="ghost" label={t.undo} disabled={!past.length} onClick={undo}><IconUndo size={14} /></IconButton>
              <IconButton size="sm" variant="ghost" label={t.redo} disabled={!future.length} onClick={redo}><IconRedo size={14} /></IconButton>
              <span className="mx-1 flex items-center gap-1.5 text-[12px] text-ink-muted" title={t.snapHint}>
                {t.grid}
                <SegmentedControl
                  size="sm"
                  value={String(grid) as (typeof GRIDS)[number]}
                  onChange={(v) => setGrid(Number(v))}
                  options={GRIDS.map((g) => ({ value: g, label: g === "0" ? t.gridOff : g }))}
                  label={t.grid}
                />
              </span>
            </>
          )}
          {!editing && user?.id && (
            <Button size="sm" variant="ghost" onClick={() => focus(user.id)}><IconCrosshair size={13} /> {t.findMe}</Button>
          )}
          <IconButton size="sm" variant="ghost" label={t.zoomOut} onClick={() => setScale((s) => clampScale(s - 0.1))}><IconMinus size={13} /></IconButton>
          <button type="button" onClick={() => setScale(1)} title={t.zoomReset} className="h-ctl-sm w-12 shrink-0 rounded-md font-mono text-[11.5px] text-ink-muted hover:bg-hover">{Math.round(scale * 100)}%</button>
          <IconButton size="sm" variant="ghost" label={t.zoomIn} onClick={() => setScale((s) => clampScale(s + 0.1))}><IconPlus size={13} /></IconButton>
          <IconButton size="sm" variant="ghost" label={t.fit} onClick={fit}><IconMaximize size={13} /></IconButton>
          {canEdit && floorId && (editing ? (
            <>
              <Button size="sm" variant="ghost" onClick={() => void leaveEdit()}>{dirty ? t.discard : t.done}</Button>
              <Button size="sm" variant="primary" disabled={!dirty} loading={officeM.updateFloor.isPending} onClick={save}><IconSave size={13} /> {t.save}</Button>
            </>
          ) : (
            <Button size="sm" onClick={() => setEditing(true)}><IconEdit size={13} /> {t.edit}</Button>
          ))}
        </div>

        <div className="flex min-h-0 flex-1">
          <div ref={scroller} className="relative min-h-0 min-w-0 flex-1 overflow-auto">
            {!floorId ? (
              <EmptyState
                icon={<IconBuilding />}
                title={t.emptyOffice}
                description={canEdit ? (buildings.length ? t.emptyBuilding : t.emptyOfficeDesc) : t.emptyOfficeViewer}
                action={canEdit ? (buildings.length
                  ? <Button variant="primary" onClick={() => setModal({ kind: "floor", buildingId: buildings[0].id })}><IconPlus size={13} /> {t.addFloor}</Button>
                  : <Button variant="primary" onClick={() => setModal({ kind: "building" })}><IconPlus size={13} /> {t.addBuilding}</Button>) : undefined}
              />
            ) : !floor.data ? (
              <div className="p-6"><SkeletonRows rows={6} /></div>
            ) : (
              <div className="inline-block p-6">
                <div className="overflow-hidden rounded-md shadow-md">
                  <FloorCanvas
                    width={width}
                    height={height}
                    items={items}
                    editing={editing}
                    selection={selection}
                    onSelect={setSelection}
                    onChange={commit}
                    grid={grid}
                    scale={scale}
                    scroller={scroller}
                    seats={seats}
                    memberById={memberById}
                    meId={user?.id}
                    canMoveSeat={canMoveSeat}
                    onSeat={onSeat}
                    focusUser={focusUser}
                    panelUser={panelUser}
                    onAddItem={addItem}
                  />
                </div>
              </div>
            )}
          </div>

          {editing && (
            <aside className="flex w-[248px] shrink-0 flex-col overflow-y-auto border-l border-line bg-surface max-lg:w-[216px]">
              <Palette onAdd={(type) => addItem(type)} />
              <Properties
                items={selectedItems}
                onPatch={patchSelected}
                onRemove={removeSelected}
                onDuplicate={duplicateSelected}
                onFront={() => reorder(true)}
                onBack={() => reorder(false)}
              />
            </aside>
          )}
        </div>
      </div>

      {modal?.kind === "building" && (
        <NameModal
          title={modal.id ? t.renameBuilding : t.addBuilding}
          label={t.buildingName}
          placeholder={t.buildingNamePh}
          initial={modal.name ?? ""}
          pending={officeM.createBuilding.isPending || officeM.renameBuilding.isPending}
          onClose={() => setModal(null)}
          onSubmit={(name) => {
            const done = { onSuccess: () => setModal(null) };
            if (modal.id) officeM.renameBuilding.mutate({ id: modal.id, name }, done);
            else officeM.createBuilding.mutate(name, done);
          }}
        />
      )}
      {modal?.kind === "floor" && (
        <NewFloorModal
          buildingId={modal.buildingId}
          data={office.data}
          onClose={() => setModal(null)}
          onCreated={(id) => { setModal(null); void switchFloor(id); }}
        />
      )}
      {modal?.kind === "floorSettings" && (
        <FloorSettingsModal floor={modal.floor} onClose={() => setModal(null)} />
      )}
    </div>
  );
}

function orderedFloors(data?: OfficeResponse) {
  if (!data) return [];
  const bpos = new Map(data.buildings.map((b) => [b.id, b.position]));
  return [...data.floors].sort((a, b) => (bpos.get(a.buildingId) ?? 0) - (bpos.get(b.buildingId) ?? 0) || a.position - b.position);
}

function FloorNav({ data, floorId, canEdit, onPick, onAddBuilding, onRenameBuilding, onDeleteBuilding, onAddFloor, onFloorSettings }: {
  data?: OfficeResponse;
  floorId: string | null;
  canEdit: boolean;
  onPick: (id: string) => void;
  onAddBuilding: () => void;
  onRenameBuilding: (id: string, name: string) => void;
  onDeleteBuilding: (id: string, name: string) => void;
  onAddFloor: (buildingId: string) => void;
  onFloorSettings: (f: FloorResponse) => void;
}) {
  const t = tr().org;
  const [closed, setClosed] = useState<Set<string>>(new Set());
  const buildings = data?.buildings ?? [];
  return (
    <nav aria-label={t.buildings} className="flex max-h-[45%] shrink-0 flex-col border-b border-line">
      <div className="flex h-9 shrink-0 items-center gap-1 px-3">
        <span className="flex-1 text-[11px] font-medium uppercase tracking-wide text-ink-faint">{t.buildings}</span>
        {canEdit && <IconButton size="sm" variant="ghost" label={t.addBuilding} onClick={onAddBuilding}><IconPlus size={13} /></IconButton>}
      </div>
      <ul className="min-h-0 overflow-y-auto px-2 pb-2">
        {buildings.map((b) => {
          const open = !closed.has(b.id);
          const fl = (data?.floors ?? []).filter((f) => f.buildingId === b.id).sort((a, c) => a.position - c.position);
          return (
            <li key={b.id}>
              <div className="group flex h-8 items-center gap-1 rounded-md pr-1 hover:bg-hover">
                <button type="button" aria-expanded={open} onClick={() => setClosed((s) => { const x = new Set(s); if (x.has(b.id)) x.delete(b.id); else x.add(b.id); return x; })} className="flex min-w-0 flex-1 items-center gap-1.5 px-1.5 text-left text-[13px] font-medium">
                  {open ? <IconChevronDown size={12} className="text-ink-faint" /> : <IconChevronRight size={12} className="text-ink-faint" />}
                  <IconBuilding size={14} className="shrink-0 text-ink-muted" />
                  <span className="truncate">{b.name}</span>
                </button>
                {canEdit && (
                  <Menu
                    align="end"
                    trigger={({ ref, open: _o, ...p }) => (
                      <button ref={ref} type="button" {...p} aria-label={b.name} className="flex size-6 items-center justify-center rounded-md text-ink-faint opacity-0 hover:bg-surface hover:text-ink focus:opacity-100 group-hover:opacity-100">
                        <IconMore size={14} />
                      </button>
                    )}
                    items={[
                      { label: t.addFloor, icon: <IconPlus size={13} />, onSelect: () => onAddFloor(b.id) },
                      { label: t.renameBuilding, icon: <IconEdit size={13} />, onSelect: () => onRenameBuilding(b.id, b.name) },
                      { label: t.deleteBuilding, icon: <IconTrash size={13} />, danger: true, separated: true, onSelect: () => onDeleteBuilding(b.id, b.name) },
                    ]}
                  />
                )}
              </div>
              {open && (
                <ul className="ml-[18px] border-l border-line pl-1.5">
                  {fl.map((f) => (
                    <li key={f.id} className="group flex items-center">
                      <button
                        type="button"
                        onClick={() => onPick(f.id)}
                        aria-current={f.id === floorId ? "page" : undefined}
                        className={`flex h-7 min-w-0 flex-1 items-center rounded-md px-2 text-left text-[12.5px] ${f.id === floorId ? "bg-accent-soft font-medium text-accent-ink" : "text-ink-2 hover:bg-hover"}`}
                      >
                        <span className="truncate">{f.name}</span>
                      </button>
                      {canEdit && (
                        <IconButton size="sm" variant="ghost" label={t.floorSettings} onClick={() => onFloorSettings(f)}>
                          <IconSettings size={12} />
                        </IconButton>
                      )}
                    </li>
                  ))}
                  {canEdit && (
                    <li>
                      <button type="button" onClick={() => onAddFloor(b.id)} className="flex h-7 w-full items-center gap-1 rounded-md px-2 text-[12px] text-ink-faint hover:bg-hover hover:text-ink">
                        <IconPlus size={11} /> {t.addFloor}
                      </button>
                    </li>
                  )}
                </ul>
              )}
            </li>
          );
        })}
      </ul>
    </nav>
  );
}

function PeoplePanel({ office, floorId, members, meId, canMove, canEdit, disabled, onDragUser, onFocus, onUnseat }: {
  office?: OfficeResponse;
  floorId: string | null;
  members: WorkspaceMemberResponse[];
  meId?: string;
  canMove: (uid: string) => boolean;
  canEdit: boolean;
  disabled: boolean;
  onDragUser: (uid: string | null) => void;
  onFocus: (uid: string) => void;
  onUnseat: (uid: string) => void;
}) {
  const { workspaceId } = useWorkspace();
  const t = tr().org;
  const roles = useCustomRoles(workspaceId).data ?? [];
  const heldBy = useMemo(() => rolesByMember(roles), [roles]);
  const [q, setQ] = useState("");
  const seatOf = new Map((office?.seats ?? []).map((s) => [s.userId, s]));
  const floorName = (id: string) => {
    const f = office?.floors.find((x) => x.id === id);
    const b = office?.buildings.find((x) => x.id === f?.buildingId);
    return f ? `${f.name}${b ? ` · ${b.name}` : ""}` : "";
  };
  const rank = (m: WorkspaceMemberResponse) => (m.userId === meId ? 0 : seatOf.get(m.userId)?.floorId === floorId ? 1 : seatOf.has(m.userId) ? 3 : 2);
  const list = members
    .filter((m) => !q.trim() || m.userName.toLowerCase().includes(q.trim().toLowerCase()) || m.userAlias.toLowerCase().includes(q.trim().toLowerCase()))
    .sort((a, b) => rank(a) - rank(b) || a.userName.localeCompare(b.userName));

  return (
    <section aria-label={t.peopleTitle} className="flex min-h-0 flex-1 flex-col">
      <div className="flex flex-col gap-2 px-3 pt-3">
        <span className="text-[11px] font-medium uppercase tracking-wide text-ink-faint">{t.peopleTitle}</span>
        <SearchInput value={q} onChange={setQ} placeholder={t.search} label={t.search} />
        <p className="text-[11.5px] leading-snug text-ink-faint">{canEdit ? t.peopleHint : t.peopleHintSelf}</p>
      </div>
      <ul className="min-h-0 flex-1 overflow-y-auto p-2">
        {list.map((m) => {
          const seat = seatOf.get(m.userId);
          const movable = !disabled && canMove(m.userId);
          const status = !seat ? t.notSeated : seat.floorId === floorId ? t.seatedHere : t.seatedElsewhere(floorName(seat.floorId));
          return (
            <li
              key={m.userId}
              draggable={movable}
              onDragStart={(e) => { e.dataTransfer.setData(DND_PERSON, m.userId); e.dataTransfer.effectAllowed = "move"; onDragUser(m.userId); }}
              onDragEnd={() => onDragUser(null)}
              className={`group flex items-center gap-2 rounded-md px-2 py-1.5 hover:bg-hover ${movable ? "cursor-grab active:cursor-grabbing" : ""}`}
            >
              {/* Not a button: a drag cannot start on a disabled <button> (Chrome) or on any button
                  (Firefox), and people without a seat are the ones dragged in. */}
              <span className="pointer-events-none flex min-w-0 flex-1 items-center gap-2">
                <Avatar link person={{ id: m.userId, name: m.userName, avatar: m.userAvatar }} size="md" ring={m.userId === meId} />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-[12.5px] font-medium">{m.userName}{m.userId === meId && <span className="ml-1 font-normal text-ink-faint">{tr().people.you}</span>}</span>
                  <span className={`block truncate text-[11px] ${seat ? "text-ink-muted" : "text-ink-faint"}`}>{status}</span>
                  <RoleChips roles={roles} ids={heldBy.get(m.userId)} max={2} size="xs" />
                </span>
              </span>
              {seat && (
                <span className="flex shrink-0 opacity-0 focus-within:opacity-100 group-hover:opacity-100">
                  <IconButton size="sm" variant="ghost" label={t.locate} onClick={() => onFocus(m.userId)}><IconCrosshair size={13} /></IconButton>
                  {canMove(m.userId) && <IconButton size="sm" variant="ghost" label={t.unseat} onClick={() => onUnseat(m.userId)}><IconClose size={12} /></IconButton>}
                </span>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}

function Palette({ onAdd }: { onAdd: (type: string) => void }) {
  const t = tr().org;
  return (
    <section aria-label={t.palette} className="border-b border-line p-3">
      <p className="text-[11px] font-medium uppercase tracking-wide text-ink-faint">{t.palette}</p>
      <p className="mb-2 text-[11.5px] text-ink-faint">{t.paletteHint}</p>
      {GROUPS.map((g) => (
        <div key={g} className="mb-2">
          <p className="mb-1 text-[11px] font-medium text-ink-muted">{t.groups[g]}</p>
          <div className="grid grid-cols-4 gap-1">
            {Object.entries(CATALOG).filter(([, c]) => c.group === g).map(([type]) => (
              <button
                key={type}
                type="button"
                draggable
                onDragStart={(e) => { e.dataTransfer.setData(DND_ITEM, type); e.dataTransfer.effectAllowed = "copy"; }}
                onClick={() => onAdd(type)}
                title={t.types[type]}
                aria-label={t.types[type]}
                className="flex aspect-square flex-col items-center justify-center gap-0.5 rounded-md border border-line bg-surface hover:border-accent-border hover:bg-accent-softer"
              >
                <TypePreview type={type} />
                <span className="w-full truncate px-0.5 text-center text-[9.5px] leading-none text-ink-muted">{t.types[type]}</span>
              </button>
            ))}
          </div>
        </div>
      ))}
    </section>
  );
}

function NumberField({ label, value, onCommit, step = 1, min }: { label: string; value: number | ""; onCommit: (v: number) => void; step?: number; min?: number }) {
  const [v, setV] = useState(String(value));
  useEffect(() => setV(String(value)), [value]);
  const done = () => {
    const n = Number(v);
    if (v.trim() === "" || !Number.isFinite(n) || (min !== undefined && n < min)) return setV(String(value));
    if (n !== value) onCommit(n);
  };
  return (
    <Field label={label}>
      {(p) => <Input {...p} small type="number" step={step} min={min} value={v} onChange={(e) => setV(e.target.value)} onBlur={done} onKeyDown={(e) => e.key === "Enter" && done()} />}
    </Field>
  );
}

function Properties({ items, onPatch, onRemove, onDuplicate, onFront, onBack }: {
  items: LayoutItem[];
  onPatch: (p: Partial<LayoutItem>) => void;
  onRemove: () => void;
  onDuplicate: () => void;
  onFront: () => void;
  onBack: () => void;
}) {
  const t = tr().org;
  if (items.length === 0) return <p className="p-3 text-[12px] text-ink-faint">{t.nothingSelected}</p>;
  const one = items.length === 1 ? items[0] : null;
  const same = <K extends keyof LayoutItem>(k: K) => (items.every((i) => i[k] === items[0][k]) ? items[0][k] : undefined);
  const locked = items.every((i) => i.locked);
  return (
    <section aria-label={t.props} className="flex flex-col gap-3 p-3">
      <div className="flex items-center gap-2">
        <span className="flex-1 text-[11px] font-medium uppercase tracking-wide text-ink-faint">{one ? t.types[one.type] ?? one.type : t.selected(items.length)}</span>
        <IconButton size="sm" variant="ghost" label={t.duplicate} onClick={onDuplicate}><IconCopy size={13} /></IconButton>
        <IconButton size="sm" variant="ghost" label={t.remove} onClick={onRemove}><IconTrash size={13} /></IconButton>
      </div>
      {one && (
        <Field label={t.label}>
          {(p) => <LabelInput {...p} value={one.label ?? ""} onCommit={(label) => onPatch({ label: label || undefined })} />}
        </Field>
      )}
      {one && (
        <div className="grid grid-cols-2 gap-2">
          <NumberField label={t.width} value={one.w} min={4} onCommit={(w) => onPatch(resized(one, w, one.h))} />
          <NumberField label={t.height} value={one.h} min={4} onCommit={(h) => onPatch(resized(one, one.w, h))} />
          <NumberField label="X" value={one.x} onCommit={(x) => onPatch({ x })} />
          <NumberField label="Y" value={one.y} onCommit={(y) => onPatch({ y })} />
        </div>
      )}
      {one && isArea(one) && (
        <div className="flex flex-col gap-1.5">
          {one.points?.length
            ? <Button size="sm" onClick={() => onPatch({ points: undefined })}>{t.toRectangle}</Button>
            : <Button size="sm" onClick={() => onPatch({ points: cornersOf(one) })}>{t.editCorners}</Button>}
          {!!one.points?.length && <p className="text-[11.5px] text-ink-faint">{t.cornersHint}</p>}
        </div>
      )}
      <div className="flex items-end gap-2">
        <div className="flex-1">
          <NumberField label={t.rotation} value={same("rotation") ?? ""} step={15} onCommit={(r) => onPatch({ rotation: ((r % 360) + 360) % 360 })} />
        </div>
        <IconButton size="sm" label={t.rotation} onClick={() => onPatch({ rotation: (((same("rotation") ?? 0) as number) + 90) % 360 })}><IconRotate size={13} /></IconButton>
      </div>
      <div className="flex flex-col gap-1.5">
        <span className="text-[12px] font-medium text-ink-2">{t.color}</span>
        <HuePicker allowNone value={(same("color") as string | undefined) ?? ""} onChange={(c) => onPatch({ color: c || undefined })} label={t.color} />
      </div>
      <label className="flex items-center justify-between gap-2 text-[12.5px]">
        <span className="flex items-center gap-1.5"><IconLock size={13} className="text-ink-faint" /> {t.locked}</span>
        <Switch checked={locked} onChange={(v) => onPatch({ locked: v || undefined })} label={t.locked} />
      </label>
      <div className="flex gap-1.5">
        <Button size="sm" className="flex-1" onClick={onFront}>{t.bringFront}</Button>
        <Button size="sm" className="flex-1" onClick={onBack}>{t.sendBack}</Button>
      </div>
      {one && isSeat(one) && <p className="text-[11.5px] text-ink-faint">{t.peopleHint}</p>}
    </section>
  );
}

function LabelInput({ value, onCommit, ...p }: { value: string; onCommit: (v: string) => void; id: string }) {
  const [v, setV] = useState(value);
  useEffect(() => setV(value), [value]);
  return <Input {...p} small maxLength={120} value={v} onChange={(e) => setV(e.target.value)} onBlur={() => v !== value && onCommit(v.trim())} onKeyDown={(e) => e.key === "Enter" && v !== value && onCommit(v.trim())} />;
}

function NameModal({ title, label, placeholder, initial, pending, onClose, onSubmit }: {
  title: string; label: string; placeholder: string; initial: string; pending: boolean; onClose: () => void; onSubmit: (name: string) => void;
}) {
  const [name, setName] = useState(initial);
  const ok = !!name.trim();
  return (
    <Modal open onClose={onClose} title={title} width={420}
      footer={<><Button variant="ghost" onClick={onClose}>{tr().ops.cancel}</Button><Button variant="primary" disabled={!ok} loading={pending} onClick={() => onSubmit(name.trim())}>{tr().ops.save}</Button></>}>
      <form onSubmit={(e) => (e.preventDefault(), ok && onSubmit(name.trim()))}>
        <Field label={label} required>{(p) => <Input {...p} autoFocus maxLength={128} placeholder={placeholder} value={name} onChange={(e) => setName(e.target.value)} />}</Field>
      </form>
    </Modal>
  );
}

function NewFloorModal({ buildingId, data, onClose, onCreated }: { buildingId: string; data?: OfficeResponse; onClose: () => void; onCreated: (id: string) => void }) {
  const { workspaceId } = useWorkspace();
  const m = useOfficeMutations(workspaceId);
  const t = tr().org;
  const count = (data?.floors ?? []).filter((f) => f.buildingId === buildingId).length;
  const [building, setBuilding] = useState(buildingId);
  const [name, setName] = useState(t.floorNamePh.replace(/\d+$/, String(count + 1)).replace(/^(e\.g\. |VD: )/, ""));
  const [copy, setCopy] = useState("");
  const [w, setW] = useState("1600");
  const [h, setH] = useState("1000");
  const ok = !!name.trim() && Number(w) >= 200 && Number(h) >= 200;
  const submit = () => m.createFloor.mutate(
    { buildingId: building, name: name.trim(), copyFromId: copy || undefined, width: copy ? 0 : Number(w), height: copy ? 0 : Number(h) },
    { onSuccess: (f) => onCreated(f.id) },
  );
  return (
    <Modal open onClose={onClose} title={t.addFloor} width={440}
      footer={<><Button variant="ghost" onClick={onClose}>{tr().ops.cancel}</Button><Button variant="primary" disabled={!ok} loading={m.createFloor.isPending} onClick={submit}>{tr().ops.save}</Button></>}>
      <form className="flex flex-col gap-4" onSubmit={(e) => (e.preventDefault(), ok && submit())}>
        <Field label={t.buildings}>
          {(p) => <Select {...p} value={building} onChange={(e) => setBuilding(e.target.value)}>{(data?.buildings ?? []).map((b) => <option key={b.id} value={b.id}>{b.name}</option>)}</Select>}
        </Field>
        <Field label={t.floorName} required>{(p) => <Input {...p} autoFocus maxLength={128} placeholder={t.floorNamePh} value={name} onChange={(e) => setName(e.target.value)} />}</Field>
        <Field label={t.copyFrom}>
          {(p) => (
            <Select {...p} value={copy} onChange={(e) => setCopy(e.target.value)}>
              <option value="">{t.copyNone}</option>
              {orderedFloors(data).map((f) => <option key={f.id} value={f.id}>{f.name} · {data?.buildings.find((b) => b.id === f.buildingId)?.name}</option>)}
            </Select>
          )}
        </Field>
        {!copy && (
          <div className="grid grid-cols-2 gap-3">
            <Field label={`${t.floorWidth} (cm)`}>{(p) => <Input {...p} type="number" min={200} max={20000} step={50} value={w} onChange={(e) => setW(e.target.value)} />}</Field>
            <Field label={`${t.floorHeight} (cm)`}>{(p) => <Input {...p} type="number" min={200} max={20000} step={50} value={h} onChange={(e) => setH(e.target.value)} />}</Field>
          </div>
        )}
      </form>
    </Modal>
  );
}

function FloorSettingsModal({ floor, onClose }: { floor: FloorResponse; onClose: () => void }) {
  const { workspaceId } = useWorkspace();
  const m = useOfficeMutations(workspaceId);
  const confirm = useConfirm();
  const t = tr().org;
  const [name, setName] = useState(floor.name);
  const [w, setW] = useState(String(floor.width));
  const [h, setH] = useState(String(floor.height));
  const ok = !!name.trim() && Number(w) >= 200 && Number(h) >= 200;
  const submit = () => m.updateFloor.mutate({ id: floor.id, body: { name: name.trim(), width: Number(w), height: Number(h) } }, { onSuccess: onClose });
  return (
    <Modal open onClose={onClose} title={t.floorSettings} width={440}
      footer={
        <>
          <Button variant="danger" className="mr-auto" onClick={async () => { if (await confirm({ title: t.confirmDeleteFloor(floor.name), message: t.deleteFloorDesc, danger: true })) m.deleteFloor.mutate(floor.id, { onSuccess: onClose }); }}>
            <IconTrash size={13} /> {t.deleteFloor}
          </Button>
          <Button variant="ghost" onClick={onClose}>{tr().ops.cancel}</Button>
          <Button variant="primary" disabled={!ok} loading={m.updateFloor.isPending} onClick={submit}>{tr().ops.save}</Button>
        </>
      }>
      <form className="flex flex-col gap-4" onSubmit={(e) => (e.preventDefault(), ok && submit())}>
        <Field label={t.floorName} required>{(p) => <Input {...p} autoFocus maxLength={128} value={name} onChange={(e) => setName(e.target.value)} />}</Field>
        <div className="grid grid-cols-2 gap-3">
          <Field label={`${t.floorWidth} (cm)`}>{(p) => <Input {...p} type="number" min={200} max={20000} step={50} value={w} onChange={(e) => setW(e.target.value)} />}</Field>
          <Field label={`${t.floorHeight} (cm)`}>{(p) => <Input {...p} type="number" min={200} max={20000} step={50} value={h} onChange={(e) => setH(e.target.value)} />}</Field>
        </div>
      </form>
    </Modal>
  );
}

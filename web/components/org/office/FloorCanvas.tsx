"use client";

import { useMemo, useRef, useState, type DragEvent, type PointerEvent as ReactPointerEvent } from "react";
import type { LayoutItem, SeatResponse, WorkspaceMemberResponse } from "@/lib/api/schema";
import { avatarColor, avatarInk, initials } from "@/lib/domain/format";
import { tr } from "@/lib/i18n";
import { CATALOG, isArea, isSeat, ItemShape, itemText, layerOf, outline } from "./catalog";
import { aabb, cornersOf, intersects, nameCorner, nearestFreeSeat, resized, rotate, round1, snapBox, snapTo, union, withPoints, type Box, type Guide } from "./geometry";

export const DND_ITEM = "application/x-kairso-item";
export const DND_PERSON = "application/x-kairso-person";

const AVATAR_R = 20;
const SEAT_RADIUS = 56;

type Pt = { x: number; y: number };
type Handle = { hx: -1 | 0 | 1; hy: -1 | 0 | 1 };
type Drag =
  | { kind: "move"; ids: string[]; start: Pt; orig: Map<string, Pt>; others: Box[]; moved: boolean; clickedId: string; shift: boolean }
  | { kind: "resize"; id: string; handle: Handle; orig: LayoutItem }
  | { kind: "rotate"; id: string; orig: LayoutItem }
  | { kind: "corner"; id: string; index: number; orig: LayoutItem }
  | { kind: "marquee"; start: Pt; cur: Pt; additive: boolean; base: string[] }
  | { kind: "pan"; startX: number; startY: number; left: number; top: number }
  | { kind: "seat"; userId: string; start: Pt; moved: boolean };

export type SeatDrop = { userId: string; x: number; y: number; itemId?: string };

export function FloorCanvas({
  width, height, items, editing, selection, onSelect, onChange, grid, scale, scroller,
  seats, memberById, meId, canMoveSeat, onSeat, focusUser, panelUser, onAddItem,
}: {
  width: number;
  height: number;
  items: LayoutItem[];
  editing: boolean;
  selection: string[];
  onSelect: (ids: string[]) => void;
  /** A finished edit (drag end, resize, rotate): becomes one undo step. */
  onChange: (items: LayoutItem[]) => void;
  grid: number;
  scale: number;
  scroller: React.RefObject<HTMLDivElement | null>;
  seats: SeatResponse[];
  memberById: Map<string, WorkspaceMemberResponse>;
  meId?: string;
  canMoveSeat: (userId: string) => boolean;
  onSeat: (drop: SeatDrop) => void;
  focusUser?: string | null;
  /** The person being dragged from the side panel (drag data is unreadable during dragover). */
  panelUser: string | null;
  onAddItem: (type: string, at: Pt) => void;
}) {
  const t = tr().org;
  const svg = useRef<SVGSVGElement>(null);
  const drag = useRef<Drag | null>(null);
  const lastCorner = useRef({ key: "", at: 0 });
  const [preview, setPreview] = useState<LayoutItem[] | null>(null);
  const [guides, setGuides] = useState<Guide[]>([]);
  const [marquee, setMarquee] = useState<Box | null>(null);
  const [ghost, setGhost] = useState<{ userId: string; x: number; y: number; seatId?: string } | null>(null);
  const shown = preview ?? items;
  const byId = useMemo(() => new Map(shown.map((i) => [i.id, i])), [shown]);
  const sorted = useMemo(() => [...shown].sort((a, b) => layerOf(a) - layerOf(b)), [shown]);
  const chairs = useMemo(() => shown.filter(isSeat), [shown]);
  const occupied = useMemo(() => new Map(seats.filter((s) => s.itemId).map((s) => [s.itemId!, s.userId])), [seats]);
  const threshold = 8 / scale;

  const toFloor = (clientX: number, clientY: number): Pt => {
    const el = svg.current!;
    const pt = el.createSVGPoint();
    pt.x = clientX;
    pt.y = clientY;
    const p = pt.matrixTransform(el.getScreenCTM()!.inverse());
    return { x: p.x, y: p.y };
  };
  const inFloor = (p: Pt) => p.x >= 0 && p.y >= 0 && p.x <= width && p.y <= height;

  /** Where a person dropped at p ends up: a free chair nearby, else the (grid-snapped) spot. */
  const seatTarget = (userId: string, p: Pt, free: boolean) => {
    const chair = nearestFreeSeat(p, chairs, occupied, userId, SEAT_RADIUS);
    if (chair) return { userId, x: chair.x, y: chair.y, seatId: chair.id };
    const g = free ? 0 : grid;
    return { userId, x: Math.min(width, Math.max(0, snapTo(p.x, g))), y: Math.min(height, Math.max(0, snapTo(p.y, g))) };
  };

  const begin = (e: ReactPointerEvent, d: Drag) => {
    drag.current = d;
    (e.currentTarget as Element).setPointerCapture?.(e.pointerId);
    svg.current?.setPointerCapture(e.pointerId);
    e.stopPropagation();
  };

  const onItemDown = (e: ReactPointerEvent, it: LayoutItem) => {
    if (!editing || e.button !== 0) return;
    let sel = selection;
    if (e.shiftKey) sel = sel.includes(it.id) ? sel.filter((x) => x !== it.id) : [...sel, it.id];
    else if (!sel.includes(it.id)) sel = [it.id];
    onSelect(sel);
    const ids = sel.filter((id) => byId.get(id) && !byId.get(id)!.locked);
    if (ids.length === 0 || !sel.includes(it.id)) return void e.stopPropagation();
    begin(e, {
      kind: "move", ids, start: toFloor(e.clientX, e.clientY), moved: false, clickedId: it.id, shift: e.shiftKey,
      orig: new Map(ids.map((id) => [id, { x: byId.get(id)!.x, y: byId.get(id)!.y }])),
      others: items.filter((o) => !ids.includes(o.id) && o.type !== "label").map(aabb),
    });
  };

  const onBackgroundDown = (e: ReactPointerEvent) => {
    const sc = scroller.current;
    // Middle button, or the background outside edit mode, pans the view.
    if (e.button === 1 || (!editing && e.button === 0)) {
      if (!sc) return;
      e.preventDefault();
      return begin(e, { kind: "pan", startX: e.clientX, startY: e.clientY, left: sc.scrollLeft, top: sc.scrollTop });
    }
    if (e.button !== 0) return;
    const p = toFloor(e.clientX, e.clientY);
    if (!e.shiftKey) onSelect([]);
    begin(e, { kind: "marquee", start: p, cur: p, additive: e.shiftKey, base: e.shiftKey ? selection : [] });
  };

  const onPointerMove = (e: ReactPointerEvent) => {
    const d = drag.current;
    if (!d) return;
    if (d.kind === "pan") {
      const sc = scroller.current;
      if (sc) (sc.scrollLeft = d.left - (e.clientX - d.startX)), (sc.scrollTop = d.top - (e.clientY - d.startY));
      return;
    }
    const p = toFloor(e.clientX, e.clientY);
    const free = e.altKey;
    if (d.kind === "move") {
      let dx = p.x - d.start.x, dy = p.y - d.start.y;
      if (!d.moved && Math.hypot(dx, dy) * scale < 3) return;
      d.moved = true;
      const moved = items.map((it) => (d.orig.has(it.id) ? { ...it, x: d.orig.get(it.id)!.x + dx, y: d.orig.get(it.id)!.y + dy } : it));
      let g: Guide[] = [];
      if (!free) {
        const box = union(moved.filter((it) => d.orig.has(it.id)).map(aabb));
        const s = snapBox(box, d.others, grid, threshold);
        dx += s.dx;
        dy += s.dy;
        g = s.guides;
      }
      setGuides(g);
      setPreview(items.map((it) => (d.orig.has(it.id) ? { ...it, x: round1(d.orig.get(it.id)!.x + dx), y: round1(d.orig.get(it.id)!.y + dy) } : it)));
    } else if (d.kind === "resize") {
      const o = d.orig;
      const local = rotate(p.x - o.x, p.y - o.y, -o.rotation);
      const ax = (-d.handle.hx * o.w) / 2, ay = (-d.handle.hy * o.h) / 2;
      const step = free ? 0 : grid;
      const fit = (v: number) => Math.max(4, step ? Math.max(step, snapTo(v, step)) : v);
      const w = d.handle.hx ? fit(Math.abs(local.x - ax)) : o.w;
      const h = d.handle.hy ? fit(Math.abs(local.y - ay)) : o.h;
      const lc = { x: d.handle.hx ? ax + (d.handle.hx * w) / 2 : 0, y: d.handle.hy ? ay + (d.handle.hy * h) / 2 : 0 };
      const wc = rotate(lc.x, lc.y, o.rotation);
      setPreview(items.map((it) => (it.id === o.id ? { ...resized(o, round1(w), round1(h)), x: round1(o.x + wc.x), y: round1(o.y + wc.y) } : it)));
    } else if (d.kind === "rotate") {
      const o = d.orig;
      let deg = (Math.atan2(p.y - o.y, p.x - o.x) * 180) / Math.PI + 90;
      if (!free) deg = Math.round(deg / 15) * 15;
      deg = ((deg % 360) + 360) % 360;
      setPreview(items.map((it) => (it.id === o.id ? { ...it, rotation: deg } : it)));
    } else if (d.kind === "corner") {
      const o = d.orig;
      const step = free ? 0 : grid;
      const at = rotate(snapTo(p.x, step) - o.x, snapTo(p.y, step) - o.y, -o.rotation);
      const next = withPoints(o, cornersOf(o).map((c, i) => (i === d.index ? at : c)));
      setPreview(items.map((it) => (it.id === o.id ? next : it)));
    } else if (d.kind === "marquee") {
      d.cur = p;
      const box = { minX: Math.min(d.start.x, p.x), minY: Math.min(d.start.y, p.y), maxX: Math.max(d.start.x, p.x), maxY: Math.max(d.start.y, p.y) };
      setMarquee(box);
      const hit = items.filter((it) => intersects(aabb(it), box)).map((it) => it.id);
      onSelect([...new Set([...d.base, ...hit])]);
    } else if (d.kind === "seat") {
      if (!d.moved && Math.hypot(p.x - d.start.x, p.y - d.start.y) * scale < 3) return;
      d.moved = true;
      setGhost(seatTarget(d.userId, p, free));
    }
  };

  const onPointerUp = (e: ReactPointerEvent) => {
    const d = drag.current;
    drag.current = null;
    if (!d) return;
    if ((d.kind === "move" || d.kind === "resize" || d.kind === "rotate" || d.kind === "corner") && preview) {
      if (d.kind !== "move" || d.moved) onChange(preview);
    }
    if (d.kind === "corner" && !preview) {
      // The drag captures the pointer, so a double click on a corner is counted here.
      const key = `${d.id}/${d.index}`, points = byId.get(d.id)?.points ?? [];
      const twice = lastCorner.current.key === key && e.timeStamp - lastCorner.current.at < 400;
      lastCorner.current = twice ? { key: "", at: 0 } : { key, at: e.timeStamp };
      if (twice && points.length > 3 && d.orig.points?.length === points.length) {
        onChange(items.map((it) => (it.id === d.id ? withPoints(it, points.filter((_, i) => i !== d.index)) : it)));
      }
    }
    if (d.kind === "move" && !d.moved && !d.shift && selection.length > 1) onSelect([d.clickedId]);
    if (d.kind === "seat" && d.moved) {
      const p = toFloor(e.clientX, e.clientY);
      if (inFloor(p)) {
        const g = seatTarget(d.userId, p, e.altKey);
        onSeat({ userId: d.userId, x: round1(g.x), y: round1(g.y), itemId: g.seatId });
      }
    }
    setPreview(null);
    setGuides([]);
    setMarquee(null);
    setGhost(null);
  };

  // HTML5 drops: an item type from the palette, or a person from the side panel.
  const onDragOver = (e: DragEvent) => {
    const types = e.dataTransfer.types;
    if (types.includes(DND_PERSON) && panelUser) {
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      const p = toFloor(e.clientX, e.clientY);
      setGhost(inFloor(p) ? seatTarget(panelUser, p, e.altKey) : null);
    } else if (types.includes(DND_ITEM) && editing) {
      e.preventDefault();
      e.dataTransfer.dropEffect = "copy";
    }
  };
  const onDrop = (e: DragEvent) => {
    e.preventDefault();
    const p = toFloor(e.clientX, e.clientY);
    setGhost(null);
    const type = e.dataTransfer.getData(DND_ITEM);
    if (type && editing && CATALOG[type]) return onAddItem(type, p);
    const userId = e.dataTransfer.getData(DND_PERSON);
    if (userId && inFloor(p)) {
      const g = seatTarget(userId, p, e.altKey);
      onSeat({ userId, x: round1(g.x), y: round1(g.y), itemId: g.seatId });
    }
  };

  const single = editing && selection.length === 1 ? byId.get(selection[0]) : undefined;
  const hs = 9 / scale;
  const typeLabel = (k: string) => t.types[k] ?? k;
  const seatDragging = ghost?.userId;

  return (
    <svg
      ref={svg}
      width={width * scale}
      height={height * scale}
      viewBox={`0 0 ${width} ${height}`}
      className={`block select-none ${editing ? "" : "cursor-grab active:cursor-grabbing"}`}
      style={{ touchAction: "none" }}
      onPointerDown={onBackgroundDown}
      onPointerMove={onPointerMove}
      onPointerUp={onPointerUp}
      onPointerCancel={onPointerUp}
      onDragOver={onDragOver}
      onDragLeave={() => setGhost(null)}
      onDrop={onDrop}
      role="img"
      aria-label={t.officeTab}
    >
      <defs>
        {grid > 0 && (
          <pattern id="floor-grid" width={grid} height={grid} patternUnits="userSpaceOnUse">
            <path d={`M ${grid} 0 L 0 0 0 ${grid}`} fill="none" stroke="var(--border-subtle)" strokeWidth={1 / scale} />
          </pattern>
        )}
        <pattern id="floor-grid-major" width={100} height={100} patternUnits="userSpaceOnUse">
          <path d="M 100 0 L 0 0 0 100" fill="none" stroke="var(--border)" strokeWidth={1 / scale} />
        </pattern>
        <clipPath id="avatar-clip"><circle r={AVATAR_R} /></clipPath>
      </defs>

      <rect width={width} height={height} fill="var(--surface)" />
      {grid > 0 && grid < 100 && <rect width={width} height={height} fill="url(#floor-grid)" />}
      <rect width={width} height={height} fill="url(#floor-grid-major)" />
      <rect width={width} height={height} fill="none" stroke="var(--border-strong)" strokeWidth={2 / scale} />

      {sorted.map((it) => (
        <g
          key={it.id}
          transform={`translate(${it.x} ${it.y}) rotate(${it.rotation})`}
          onPointerDown={(e) => onItemDown(e, it)}
          style={{ cursor: editing ? (it.locked ? "pointer" : "move") : undefined, pointerEvents: editing ? "auto" : "none" }}
        >
          <ItemShape it={it} />
          {/* A transparent hit area keeps thin items (walls, doors) easy to grab. */}
          {editing && it.points?.length ? <polygon points={outline(it)} fill="transparent" /> : editing && <rect x={-it.w / 2 - 4 / scale} y={-it.h / 2 - 4 / scale} width={it.w + 8 / scale} height={it.h + 8 / scale} fill="transparent" />}
        </g>
      ))}

      {/* Labels stay upright whatever the rotation. */}
      <g pointerEvents="none">
        {sorted.map((it) => {
          const text = itemText(it, typeLabel);
          if (!text) return null;
          const big = it.type === "room" || it.type === "zone" || it.type === "restroom" || it.type === "kitchen";
          const corner = nameCorner(it);
          const size = it.type === "label" ? Math.max(10, it.h * 0.55) : big ? 18 : 13;
          // Rooms and zones hold furniture and people, so their name sits in the corner, out of the way.
          const at = isArea(it) ? { x: corner.x + 12, y: corner.y + 12 + size / 2, anchor: "start" as const } : { x: it.x, y: it.y, anchor: "middle" as const };
          return (
            <text key={it.id} x={at.x} y={at.y} textAnchor={at.anchor} dominantBaseline="central" fontSize={size}
              fontWeight={big || it.type === "label" ? 600 : 500} fill={it.type === "label" ? "var(--ink)" : "var(--ink-muted)"}
              stroke="var(--surface)" strokeWidth={3} paintOrder="stroke" style={{ fontFamily: "inherit" }}>
              {text}
            </text>
          );
        })}
      </g>

      {/* Free chairs light up while someone is being seated: the snap points. */}
      {seatDragging && chairs.map((c) => {
        const who = occupied.get(c.id);
        if (who && who !== seatDragging) return null;
        const target = ghost?.seatId === c.id;
        return <circle key={c.id} cx={c.x} cy={c.y} r={Math.max(c.w, c.h) / 2 + 6} fill={target ? "var(--accent-soft)" : "none"} stroke="var(--accent)" strokeWidth={target ? 3 : 1.5} strokeDasharray={target ? undefined : "5 4"} pointerEvents="none" />;
      })}

      {/* Selection outlines and handles. */}
      {editing && selection.map((id) => {
        const it = byId.get(id);
        if (!it) return null;
        return (
          <g key={`sel-${id}`} transform={`translate(${it.x} ${it.y}) rotate(${it.rotation})`} pointerEvents="none">
            {it.points?.length
              ? <polygon points={outline(it)} fill="none" stroke="var(--accent)" strokeWidth={1.5 / scale} strokeDasharray={it.locked ? `${4 / scale} ${3 / scale}` : undefined} />
              : <rect x={-it.w / 2} y={-it.h / 2} width={it.w} height={it.h} fill="none" stroke="var(--accent)" strokeWidth={1.5 / scale} strokeDasharray={it.locked ? `${4 / scale} ${3 / scale}` : undefined} />}
          </g>
        );
      })}
      {single && !single.locked && (
        <g transform={`translate(${single.x} ${single.y}) rotate(${single.rotation})`}>
          <line x1={0} y1={-single.h / 2} x2={0} y2={-single.h / 2 - 22 / scale} stroke="var(--accent)" strokeWidth={1.2 / scale} />
          <circle
            cx={0} cy={-single.h / 2 - 22 / scale} r={6 / scale} fill="var(--surface)" stroke="var(--accent)" strokeWidth={1.5 / scale}
            style={{ cursor: "grab" }}
            onPointerDown={(e) => e.button === 0 && begin(e, { kind: "rotate", id: single.id, orig: single })}
          />
          {/* A free shape has its corners to pull instead: a dot on an edge makes a new one. */}
          {single.points?.map((c, i, all) => {
            const n = all[(i + 1) % all.length];
            const mid = { x: (c.x + n.x) / 2, y: (c.y + n.y) / 2 };
            return (
              <circle key={`mid-${i}`} cx={mid.x} cy={mid.y} r={hs * 0.4} fill="var(--accent)" stroke="var(--surface)" strokeWidth={1 / scale} style={{ cursor: "copy" }}
                onPointerDown={(e) => e.button === 0 && begin(e, { kind: "corner", id: single.id, index: i + 1, orig: { ...single, points: [...all.slice(0, i + 1), mid, ...all.slice(i + 1)] } })} />
            );
          })}
          {single.points?.map((c, i, all) => (
            <rect key={`corner-${i}`} x={c.x - hs / 2} y={c.y - hs / 2} width={hs} height={hs} rx={1.5 / scale} fill="var(--surface)" stroke="var(--accent)" strokeWidth={1.5 / scale} style={{ cursor: "move" }}
              onPointerDown={(e) => e.button === 0 && begin(e, { kind: "corner", id: single.id, index: i, orig: single })} />
          ))}
          {!single.points?.length && ([-1, 0, 1] as const).flatMap((hx) => ([-1, 0, 1] as const).map((hy) => {
            if (!hx && !hy) return null;
            const cursor = hx && hy ? (hx === hy ? "nwse-resize" : "nesw-resize") : hx ? "ew-resize" : "ns-resize";
            return (
              <rect key={`${hx}${hy}`} x={(hx * single.w) / 2 - hs / 2} y={(hy * single.h) / 2 - hs / 2} width={hs} height={hs} rx={1.5 / scale}
                fill="var(--surface)" stroke="var(--accent)" strokeWidth={1.5 / scale} style={{ cursor }}
                onPointerDown={(e) => e.button === 0 && begin(e, { kind: "resize", id: single.id, handle: { hx, hy }, orig: single })} />
            );
          }))}
        </g>
      )}

      {guides.map((g, i) => g.axis === "x"
        ? <line key={i} x1={g.at} x2={g.at} y1={g.from} y2={g.to} stroke="var(--rose-vivid)" strokeWidth={1 / scale} strokeDasharray={`${4 / scale} ${3 / scale}`} pointerEvents="none" />
        : <line key={i} y1={g.at} y2={g.at} x1={g.from} x2={g.to} stroke="var(--rose-vivid)" strokeWidth={1 / scale} strokeDasharray={`${4 / scale} ${3 / scale}`} pointerEvents="none" />)}
      {marquee && <rect x={marquee.minX} y={marquee.minY} width={marquee.maxX - marquee.minX} height={marquee.maxY - marquee.minY} fill="var(--accent-softer)" stroke="var(--accent)" strokeWidth={1 / scale} pointerEvents="none" />}

      {/* People. A seated person follows their chair, even while the chair is being moved. */}
      <g opacity={editing ? 0.45 : 1} pointerEvents={editing ? "none" : "auto"}>
        {seats.map((s) => {
          if (ghost?.userId === s.userId) return null;
          const chair = s.itemId ? byId.get(s.itemId) : undefined;
          const x = chair ? chair.x : s.x, y = chair ? chair.y : s.y;
          const m = memberById.get(s.userId);
          const movable = !editing && canMoveSeat(s.userId);
          return (
            <PersonPin key={s.userId} userId={s.userId} member={m} x={x} y={y} me={s.userId === meId} focused={focusUser === s.userId} movable={movable}
              onPointerDown={(e) => {
                if (!movable || e.button !== 0) return;
                begin(e, { kind: "seat", userId: s.userId, start: toFloor(e.clientX, e.clientY), moved: false });
              }} />
          );
        })}
        {ghost && <PersonPin userId={ghost.userId} member={memberById.get(ghost.userId)} x={ghost.x} y={ghost.y} me={ghost.userId === meId} ghost movable={false} />}
      </g>
    </svg>
  );
}

function PersonPin({ userId, member, x, y, me, focused, ghost, movable, onPointerDown }: {
  userId: string;
  member?: WorkspaceMemberResponse;
  x: number;
  y: number;
  me?: boolean;
  focused?: boolean;
  ghost?: boolean;
  movable: boolean;
  onPointerDown?: (e: ReactPointerEvent) => void;
}) {
  const name = member?.userName ?? "?";
  const first = name.split(/\s+/).slice(-1)[0];
  return (
    <g transform={`translate(${x} ${y})`} onPointerDown={onPointerDown} style={{ cursor: movable ? "grab" : "default" }} opacity={ghost ? 0.85 : 1}>
      <title>{name}</title>
      {focused && <circle r={AVATAR_R + 12} fill="none" stroke="var(--accent)" strokeWidth={3} className="animate-pulse" />}
      <circle r={AVATAR_R + 3} fill="var(--surface)" stroke={me || focused ? "var(--accent)" : "var(--border-strong)"} strokeWidth={me || focused ? 3 : 1.5} />
      {member?.userAvatar ? (
        <image href={member.userAvatar} x={-AVATAR_R} y={-AVATAR_R} width={AVATAR_R * 2} height={AVATAR_R * 2} clipPath="url(#avatar-clip)" preserveAspectRatio="xMidYMid slice" />
      ) : (
        <>
          <circle r={AVATAR_R} fill={avatarColor(userId || name)} />
          <text textAnchor="middle" dominantBaseline="central" fontSize={14} fontWeight={600} fill={avatarInk(userId || name)}>{initials(name)}</text>
        </>
      )}
      <text y={AVATAR_R + 14} textAnchor="middle" fontSize={12} fontWeight={600} fill="var(--ink)" stroke="var(--surface)" strokeWidth={3} paintOrder="stroke">{first}</text>
    </g>
  );
}

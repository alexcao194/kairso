import type { ReactNode } from "react";
import type { LayoutItem } from "@/lib/api/schema";
import { asHue } from "../RoleChips";

/** Layout types the server accepts (internal/features/org LayoutTypes), with a default size. */
export const CATALOG: Record<string, { w: number; h: number; group: "structure" | "furniture" | "equipment" | "other" }> = {
  wall: { w: 300, h: 12, group: "structure" },
  room: { w: 400, h: 300, group: "structure" },
  zone: { w: 300, h: 200, group: "structure" },
  door: { w: 90, h: 90, group: "structure" },
  window: { w: 120, h: 12, group: "structure" },
  column: { w: 40, h: 40, group: "structure" },
  stairs: { w: 120, h: 240, group: "structure" },
  elevator: { w: 160, h: 160, group: "structure" },
  desk: { w: 140, h: 70, group: "furniture" },
  desk_l: { w: 160, h: 160, group: "furniture" },
  table_rect: { w: 240, h: 110, group: "furniture" },
  table_round: { w: 120, h: 120, group: "furniture" },
  chair: { w: 52, h: 52, group: "furniture" },
  sofa: { w: 180, h: 80, group: "furniture" },
  cabinet: { w: 100, h: 45, group: "furniture" },
  shelf: { w: 120, h: 35, group: "furniture" },
  locker: { w: 120, h: 45, group: "furniture" },
  bed: { w: 100, h: 200, group: "furniture" },
  printer: { w: 70, h: 55, group: "equipment" },
  tv: { w: 140, h: 12, group: "equipment" },
  whiteboard: { w: 180, h: 10, group: "equipment" },
  fridge: { w: 70, h: 70, group: "equipment" },
  server: { w: 60, h: 100, group: "equipment" },
  plant: { w: 45, h: 45, group: "other" },
  restroom: { w: 200, h: 200, group: "other" },
  kitchen: { w: 240, h: 160, group: "other" },
  label: { w: 160, h: 40, group: "other" },
};

export const GROUPS = ["structure", "furniture", "equipment", "other"] as const;
export const SEAT_TYPES = ["chair"];
/** Types whose outline may be a polygon (`points`). */
export const isArea = (it: Pick<LayoutItem, "type">) => it.type === "room" || it.type === "zone";
export const isSeat = (it: Pick<LayoutItem, "type">) => SEAT_TYPES.includes(it.type);

/** Draw order: floor-level areas first, then furniture, then chairs, labels on top. */
const LAYER: Record<string, number> = { zone: 0, room: 1, restroom: 1, kitchen: 1, wall: 3, window: 4, door: 4, column: 4, chair: 6, label: 8 };
export const layerOf = (it: LayoutItem) => (LAYER[it.type] ?? 5) * 1000 + (it.z ?? 0);

type Paint = { fill: string; stroke: string; vivid: string; soft: string };

function paint(it: LayoutItem): Paint {
  const hue = asHue(it.color);
  if (hue === "accent" || !it.color) return { fill: "var(--surface)", stroke: "var(--border-strong)", vivid: "var(--ink-faint)", soft: "var(--surface-sunken)" };
  return { fill: `var(--${hue}-soft)`, stroke: `var(--${hue}-line)`, vivid: `var(--${hue}-vivid)`, soft: `var(--${hue}-soft)` };
}

export const outline = (it: LayoutItem) => (it.points ?? []).map((p) => `${p.x},${p.y}`).join(" ");

/** The drawing of one item in its own frame: centred on 0,0, w × h, not rotated. */
export function ItemShape({ it }: { it: LayoutItem }): ReactNode {
  const { w, h } = it;
  const x = -w / 2, y = -h / 2;
  const p = paint(it);
  const sw = 1.5;
  switch (it.type) {
    case "wall":
      return <rect x={x} y={y} width={w} height={h} fill={it.color ? p.vivid : "var(--ink-muted)"} />;
    case "room":
      if (it.points?.length) return <polygon points={outline(it)} fill={it.color ? p.fill : "var(--surface-sunken)"} fillOpacity={0.55} stroke={it.color ? p.stroke : "var(--ink-faint)"} strokeWidth={4} strokeLinejoin="round" />;
      return <rect x={x} y={y} width={w} height={h} rx={2} fill={it.color ? p.fill : "var(--surface-sunken)"} fillOpacity={0.55} stroke={it.color ? p.stroke : "var(--ink-faint)"} strokeWidth={4} />;
    case "zone":
      if (it.points?.length) return <polygon points={outline(it)} fill={it.color ? p.fill : "var(--accent-softer)"} stroke={it.color ? p.stroke : "var(--accent-border)"} strokeWidth={2} strokeDasharray="10 6" strokeLinejoin="round" />;
      return <rect x={x} y={y} width={w} height={h} rx={10} fill={it.color ? p.fill : "var(--accent-softer)"} stroke={it.color ? p.stroke : "var(--accent-border)"} strokeWidth={2} strokeDasharray="10 6" />;
    case "door":
      return (
        <g fill="none" stroke="var(--ink-faint)" strokeWidth={sw}>
          <line x1={x} y1={y} x2={x + w} y2={y} stroke="var(--surface)" strokeWidth={8} />
          <line x1={x} y1={y} x2={x} y2={y + h} strokeWidth={2.5} stroke="var(--ink-muted)" />
          <path d={`M ${x + w} ${y} A ${w} ${h} 0 0 1 ${x} ${y + h}`} strokeDasharray="4 4" />
        </g>
      );
    case "window":
      return (
        <g>
          <rect x={x} y={y} width={w} height={h} fill="var(--blue-soft)" stroke="var(--blue-line)" strokeWidth={sw} />
          <line x1={x} y1={0} x2={x + w} y2={0} stroke="var(--blue-line)" strokeWidth={1} />
        </g>
      );
    case "column":
      return <rect x={x} y={y} width={w} height={h} fill="var(--ink-faint)" />;
    case "stairs": {
      const steps = Math.max(3, Math.floor(h / 24));
      return (
        <g stroke="var(--border-strong)" strokeWidth={1}>
          <rect x={x} y={y} width={w} height={h} fill={p.fill} strokeWidth={sw} />
          {Array.from({ length: steps - 1 }, (_, i) => <line key={i} x1={x} x2={x + w} y1={y + ((i + 1) * h) / steps} y2={y + ((i + 1) * h) / steps} />)}
          <path d={`M 0 ${y + h - 12} L 0 ${y + 14} M -8 ${y + 24} L 0 ${y + 12} L 8 ${y + 24}`} fill="none" stroke="var(--ink-faint)" strokeWidth={2} />
        </g>
      );
    }
    case "elevator":
      return (
        <g stroke="var(--border-strong)" strokeWidth={sw}>
          <rect x={x} y={y} width={w} height={h} fill={p.fill} />
          <line x1={x} y1={y} x2={x + w} y2={y + h} />
          <line x1={x + w} y1={y} x2={x} y2={y + h} />
        </g>
      );
    case "desk":
      return (
        <g>
          <rect x={x} y={y} width={w} height={h} rx={4} fill={p.fill} stroke={p.stroke} strokeWidth={sw} />
          <rect x={-Math.min(w * 0.3, 30)} y={y + 6} width={Math.min(w * 0.6, 60)} height={6} rx={2} fill={p.vivid} />
        </g>
      );
    case "desk_l": {
      const d = Math.min(w, h) * 0.42;
      return <path d={`M ${x} ${y} H ${x + w} V ${y + d} H ${x + d} V ${y + h} H ${x} Z`} fill={p.fill} stroke={p.stroke} strokeWidth={sw} strokeLinejoin="round" />;
    }
    case "table_rect":
      return <rect x={x} y={y} width={w} height={h} rx={Math.min(w, h) * 0.18} fill={p.fill} stroke={p.stroke} strokeWidth={sw} />;
    case "table_round":
      return <ellipse cx={0} cy={0} rx={w / 2} ry={h / 2} fill={p.fill} stroke={p.stroke} strokeWidth={sw} />;
    case "chair":
      return (
        <g>
          <rect x={x + w * 0.08} y={y + h * 0.18} width={w * 0.84} height={h * 0.76} rx={w * 0.18} fill={p.fill} stroke={p.stroke} strokeWidth={sw} />
          <rect x={x + w * 0.12} y={y} width={w * 0.76} height={h * 0.2} rx={h * 0.08} fill={it.color ? p.vivid : "var(--border-strong)"} />
        </g>
      );
    case "sofa": {
      const back = h * 0.28, arm = Math.min(w * 0.12, 22);
      return (
        <g stroke={p.stroke} strokeWidth={sw}>
          <rect x={x} y={y} width={w} height={h} rx={10} fill={p.fill} />
          <rect x={x + arm} y={y} width={w - 2 * arm} height={back} rx={6} fill={p.soft} />
          <line x1={0} y1={y + back} x2={0} y2={y + h} />
        </g>
      );
    }
    case "cabinet":
      return (
        <g stroke={p.stroke} strokeWidth={sw}>
          <rect x={x} y={y} width={w} height={h} rx={2} fill={p.fill} />
          <line x1={0} y1={y} x2={0} y2={y + h} />
          <circle cx={-5} cy={0} r={2} fill={p.stroke} />
          <circle cx={5} cy={0} r={2} fill={p.stroke} />
        </g>
      );
    case "shelf":
      return (
        <g stroke={p.stroke} strokeWidth={sw}>
          <rect x={x} y={y} width={w} height={h} fill={p.fill} />
          {[1, 2, 3].map((i) => <line key={i} x1={x + (w * i) / 4} x2={x + (w * i) / 4} y1={y} y2={y + h} strokeWidth={1} />)}
        </g>
      );
    case "locker": {
      const doors = Math.max(2, Math.round(w / 40));
      return (
        <g stroke={p.stroke} strokeWidth={sw}>
          <rect x={x} y={y} width={w} height={h} rx={2} fill={p.fill} />
          {Array.from({ length: doors }, (_, i) => {
            const dw = w / doors, left = x + i * dw;
            return (
              <g key={i} strokeWidth={1}>
                {i > 0 && <line x1={left} x2={left} y1={y} y2={y + h} />}
                <line x1={left + dw * 0.3} x2={left + dw * 0.7} y1={y + h * 0.7} y2={y + h * 0.7} />
                <line x1={left + dw * 0.3} x2={left + dw * 0.7} y1={y + h * 0.84} y2={y + h * 0.84} />
              </g>
            );
          })}
        </g>
      );
    }
    case "bed":
      return (
        <g stroke={p.stroke} strokeWidth={sw}>
          <rect x={x} y={y} width={w} height={h} rx={6} fill={p.fill} />
          <rect x={x + w * 0.14} y={y + h * 0.05} width={w * 0.72} height={h * 0.16} rx={6} fill={p.soft} />
          <path d={`M ${x} ${y + h * 0.36} H ${x + w} M ${x} ${y + h * 0.29} H ${x + w}`} fill="none" />
        </g>
      );
    case "fridge":
      return (
        <g stroke={p.stroke} strokeWidth={sw}>
          <rect x={x} y={y} width={w} height={h} rx={5} fill={p.fill} />
          <line x1={x} x2={x + w} y1={y + h * 0.8} y2={y + h * 0.8} />
          <line x1={x + w * 0.16} x2={x + w * 0.42} y1={y + h * 0.9} y2={y + h * 0.9} strokeWidth={3} strokeLinecap="round" />
          <path d={`M 0 ${y + h * 0.2} V ${y + h * 0.6} M ${-w * 0.17} ${y + h * 0.3} L ${w * 0.17} ${y + h * 0.5} M ${w * 0.17} ${y + h * 0.3} L ${-w * 0.17} ${y + h * 0.5}`} fill="none" stroke="var(--blue-vivid)" />
        </g>
      );
    case "server": {
      const units = Math.max(3, Math.floor(h / 20));
      return (
        <g stroke={p.stroke} strokeWidth={sw}>
          <rect x={x} y={y} width={w} height={h} rx={3} fill={p.fill} />
          {Array.from({ length: units }, (_, i) => {
            const uh = (h - 8) / units, top = y + 4 + i * uh;
            return (
              <g key={i}>
                <rect x={x + 5} y={top + 1.5} width={w - 10} height={uh - 3} rx={1.5} fill={p.soft} strokeWidth={1} />
                <circle cx={x + w - 12} cy={top + uh / 2} r={2} fill="var(--green-vivid)" stroke="none" />
              </g>
            );
          })}
        </g>
      );
    }
    case "printer":
      return (
        <g stroke={p.stroke} strokeWidth={sw}>
          <rect x={x} y={y} width={w} height={h} rx={5} fill={p.fill} />
          <rect x={x + w * 0.2} y={y + h * 0.15} width={w * 0.6} height={h * 0.3} rx={2} fill={p.soft} />
        </g>
      );
    case "tv":
      return <rect x={x} y={y} width={w} height={h} rx={2} fill="var(--ink-2)" />;
    case "whiteboard":
      return <rect x={x} y={y} width={w} height={h} rx={2} fill="var(--surface)" stroke="var(--ink-faint)" strokeWidth={2} />;
    case "plant":
      return (
        <g>
          <ellipse cx={0} cy={0} rx={w / 2} ry={h / 2} fill="var(--green-soft)" stroke="var(--green-line)" strokeWidth={sw} />
          <ellipse cx={-w * 0.12} cy={-h * 0.1} rx={w * 0.2} ry={h * 0.2} fill="var(--green-vivid)" opacity={0.7} />
          <ellipse cx={w * 0.15} cy={h * 0.12} rx={w * 0.16} ry={h * 0.16} fill="var(--green-vivid)" opacity={0.5} />
        </g>
      );
    case "restroom":
    case "kitchen":
      return (
        <g>
          <rect x={x} y={y} width={w} height={h} rx={2} fill={it.color ? p.fill : "var(--surface-sunken)"} stroke="var(--ink-faint)" strokeWidth={3} />
          {it.type === "kitchen" && [-1, 1].map((s) => <circle key={s} cx={s * Math.min(w, h) * 0.18} cy={y + Math.min(h * 0.22, 30)} r={Math.min(w, h) * 0.08} fill="none" stroke="var(--border-strong)" strokeWidth={sw} />)}
        </g>
      );
    case "label":
      return <rect x={x} y={y} width={w} height={h} fill="transparent" />;
    default:
      return <rect x={x} y={y} width={w} height={h} fill={p.fill} stroke={p.stroke} strokeWidth={sw} />;
  }
}

/** Text drawn on an item (kept upright whatever the item's rotation). */
export function itemText(it: LayoutItem, typeLabel: (t: string) => string): string {
  if (it.label) return it.label;
  if (it.type === "restroom") return "WC";
  if (it.type === "room" || it.type === "kitchen" || it.type === "elevator" || it.type === "label") return typeLabel(it.type);
  return "";
}

/** Small preview of a type for the palette. */
export function TypePreview({ type }: { type: string }) {
  const c = CATALOG[type];
  const pad = 6;
  const s = Math.max(c.w, c.h);
  const it: LayoutItem = { id: "p", type, x: 0, y: 0, w: c.w, h: c.h, rotation: 0 };
  return (
    <svg viewBox={`${-s / 2 - pad} ${-s / 2 - pad} ${s + 2 * pad} ${s + 2 * pad}`} width={28} height={28} aria-hidden="true">
      {type === "label" ? <text x={0} y={0} textAnchor="middle" dominantBaseline="central" fontSize={s * 0.5} fill="var(--ink-muted)" fontWeight={600}>Aa</text> : <ItemShape it={it} />}
    </svg>
  );
}

import type { LayoutItem } from "@/lib/api/schema";

export type Box = { minX: number; minY: number; maxX: number; maxY: number };
export type Guide = { axis: "x" | "y"; at: number; from: number; to: number };

const rad = (deg: number) => (deg * Math.PI) / 180;

/** Axis-aligned box around a (possibly rotated) item. */
export function aabb(it: Pick<LayoutItem, "x" | "y" | "w" | "h" | "rotation">): Box {
  const c = Math.abs(Math.cos(rad(it.rotation))), s = Math.abs(Math.sin(rad(it.rotation)));
  const hw = (it.w * c + it.h * s) / 2, hh = (it.w * s + it.h * c) / 2;
  return { minX: it.x - hw, minY: it.y - hh, maxX: it.x + hw, maxY: it.y + hh };
}

export function union(boxes: Box[]): Box {
  return boxes.reduce((a, b) => ({ minX: Math.min(a.minX, b.minX), minY: Math.min(a.minY, b.minY), maxX: Math.max(a.maxX, b.maxX), maxY: Math.max(a.maxY, b.maxY) }));
}

export const intersects = (a: Box, b: Box) => a.minX <= b.maxX && a.maxX >= b.minX && a.minY <= b.maxY && a.maxY >= b.minY;

/** Rotates a vector by deg (clockwise in screen coordinates). */
export function rotate(x: number, y: number, deg: number) {
  const c = Math.cos(rad(deg)), s = Math.sin(rad(deg));
  return { x: x * c - y * s, y: x * s + y * c };
}

export const snapTo = (v: number, step: number) => (step > 0 ? Math.round(v / step) * step : v);
export const round1 = (v: number) => Math.round(v * 10) / 10;

/**
 * Snaps a moving box: first to the edges and centres of the other items (alignment guides,
 * within `threshold`), otherwise its top-left corner to the grid. Returns the correction to add
 * to the move and the guides to draw.
 */
export function snapBox(moving: Box, others: Box[], grid: number, threshold: number): { dx: number; dy: number; guides: Guide[] } {
  const xs = [moving.minX, (moving.minX + moving.maxX) / 2, moving.maxX];
  const ys = [moving.minY, (moving.minY + moving.maxY) / 2, moving.maxY];
  let best: { x?: { d: number; at: number }; y?: { d: number; at: number } } = {};
  for (const o of others) {
    const oxs = [o.minX, (o.minX + o.maxX) / 2, o.maxX];
    const oys = [o.minY, (o.minY + o.maxY) / 2, o.maxY];
    for (const a of xs) for (const b of oxs) {
      const d = b - a;
      if (Math.abs(d) <= threshold && (!best.x || Math.abs(d) < Math.abs(best.x.d))) best = { ...best, x: { d, at: b } };
    }
    for (const a of ys) for (const b of oys) {
      const d = b - a;
      if (Math.abs(d) <= threshold && (!best.y || Math.abs(d) < Math.abs(best.y.d))) best = { ...best, y: { d, at: b } };
    }
  }
  const dx = best.x ? best.x.d : grid > 0 ? snapTo(moving.minX, grid) - moving.minX : 0;
  const dy = best.y ? best.y.d : grid > 0 ? snapTo(moving.minY, grid) - moving.minY : 0;
  const guides: Guide[] = [];
  const moved = { minX: moving.minX + dx, minY: moving.minY + dy, maxX: moving.maxX + dx, maxY: moving.maxY + dy };
  if (best.x) {
    const at = best.x.at;
    const hits = others.filter((o) => [o.minX, (o.minX + o.maxX) / 2, o.maxX].some((v) => Math.abs(v - at) < 0.5));
    const all = [moved, ...hits];
    guides.push({ axis: "x", at, from: Math.min(...all.map((b) => b.minY)) - 20, to: Math.max(...all.map((b) => b.maxY)) + 20 });
  }
  if (best.y) {
    const at = best.y.at;
    const hits = others.filter((o) => [o.minY, (o.minY + o.maxY) / 2, o.maxY].some((v) => Math.abs(v - at) < 0.5));
    const all = [moved, ...hits];
    guides.push({ axis: "y", at, from: Math.min(...all.map((b) => b.minX)) - 20, to: Math.max(...all.map((b) => b.maxX)) + 20 });
  }
  return { dx, dy, guides };
}

/** The nearest chair within `radius` of p that nobody (but `self`) sits on. */
export function nearestFreeSeat(
  p: { x: number; y: number },
  seats: LayoutItem[],
  occupied: Map<string, string>,
  self: string,
  radius: number,
): LayoutItem | null {
  let best: LayoutItem | null = null;
  let bestD = radius;
  for (const s of seats) {
    const who = occupied.get(s.id);
    if (who && who !== self) continue;
    const d = Math.hypot(s.x - p.x, s.y - p.y);
    if (d <= bestD) (best = s), (bestD = d);
  }
  return best;
}

let seq = 0;
export const newItemId = () => `i${Date.now().toString(36)}${(seq++).toString(36)}${Math.random().toString(36).slice(2, 5)}`;

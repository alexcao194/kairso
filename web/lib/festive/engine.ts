import { drawTool, HANGINGS, PIECES, type Ctx } from "./art";
import type { Material, Piece } from "./materials";

/**
 * The shared engine behind the seasonal cover on components.
 *
 * - A *pile* is a small canvas on the top edge of a component where snow, sand or loose pieces
 *   (leaves, petals…) settle. Dragging across it sweeps them off; they slowly come back.
 * - *Hangers* are pieces on threads under or inside a component; they swing when the pointer passes.
 * - A *veil* is frost, cobweb or mist over a panel, wiped away by dragging.
 *
 * The canvases never take pointer events. The engine only listens on window, so the components
 * underneath keep working: a click is swallowed only when the same gesture has swept something.
 * What is swept off flies as debris, drawn by ParticleLayer (paintLoose).
 */

const reach = (r: DOMRect, x: number, y: number, pad: number) => x > r.left - pad && x < r.right + pad && y > r.top - pad && y < r.bottom + pad;
const rand = (a: number, b: number) => a + Math.random() * (b - a);
const pick = <T,>(xs: T[]): T => xs[Math.floor(Math.random() * xs.length)];
const clamp01 = (v: number) => Math.min(1, Math.max(0, v));
const smooth = (v: number) => {
  const t = clamp01(v);
  return t * t * (3 - 2 * t);
};

// ---------- colour tokens ----------

let tokens = new Map<string, string>();
/** Reads a CSS colour token, cached until the light/dark theme changes. */
function tok(name: string): string {
  let v = tokens.get(name);
  if (v === undefined) {
    v = getComputedStyle(document.documentElement).getPropertyValue(name).trim() || "transparent";
    tokens.set(name, v);
  }
  return v;
}

// ---------- registry, loop and pointer ----------

interface Actor {
  canvas: HTMLCanvasElement;
  visible: boolean;
  dirty: boolean;
  step(dt: number, now: number): void;
  paint(): void;
  /** Drag from the previous point to x,y; returns how much was swept. */
  sweep?(x: number, y: number, dx: number, dy: number): number;
  /** The pointer passed without dragging. */
  brush?(x: number, y: number, dx: number, dy: number): void;
  near?(x: number, y: number): boolean;
  /** A click on the component itself. */
  shake?(target: Node): void;
  /** A falling particle went from y0 to y1; true when it came to rest here. */
  land?(x: number, y0: number, y1: number): boolean;
}

const actors = new Set<Actor>();
const pointer = { x: 0, y: 0, down: false, blocked: false, near: false, swept: 0, moved: 0, shown: 0, tilt: 0, tool: "broom" as Material["tool"] };
let stop: (() => void) | null = null;
let sweepListeners = new Set<() => void>();

/** Runs cb after the visitor has swept something for the first time. */
export function onFirstSweep(cb: () => void): () => void {
  sweepListeners.add(cb);
  return () => sweepListeners.delete(cb);
}

function start(): () => void {
  let raf = 0;
  let last = performance.now();
  const loop = (now: number) => {
    raf = requestAnimationFrame(loop);
    const dt = (now - last) / 1000;
    if (dt < 1 / (pointer.down ? 61 : 31)) return;
    last = now;
    for (const a of actors) {
      if (!a.visible) continue;
      a.step(Math.min(dt, 0.1), now);
      if (a.dirty) {
        a.dirty = false;
        a.paint();
      }
    }
  };
  raf = requestAnimationFrame(loop);

  /** Actors the pointer can reach: with a modal open, only those inside it. */
  const reachable = () => {
    const modals = document.querySelectorAll("dialog[open]");
    const top = modals[modals.length - 1];
    return [...actors].filter((a) => a.visible && (!top || top.contains(a.canvas)));
  };
  const moveTo = (x: number, y: number) => {
    const dx = x - pointer.x;
    const dy = y - pointer.y;
    const live = reachable();
    if (pointer.down && !pointer.blocked) {
      pointer.moved += Math.hypot(dx, dy);
      const steps = Math.min(120, Math.max(1, Math.ceil(Math.hypot(dx, dy) / 9)));
      let got = 0;
      for (let i = 1; i <= steps; i++) for (const a of live) got += a.sweep?.(pointer.x + (dx * i) / steps, pointer.y + (dy * i) / steps, dx, dy) ?? 0;
      if (got > 0) {
        if (pointer.swept === 0) {
          for (const cb of sweepListeners) cb();
          sweepListeners = new Set();
        }
        pointer.swept += got;
        // Wiping a veil is done by hand, without the tool.
        if (got > 0.05) pointer.shown = performance.now() + 500;
        pointer.tilt = pointer.tilt * 0.8 + Math.max(-0.7, Math.min(0.7, dx * 0.05)) * 0.2;
      }
    }
    for (const a of live) a.brush?.(x, y, dx, dy);
    pointer.x = x;
    pointer.y = y;
  };
  const begin = (x: number, y: number, target: EventTarget | null) => {
    pointer.x = x;
    pointer.y = y;
    pointer.down = true;
    pointer.swept = 0;
    pointer.moved = 0;
    const el = target instanceof Element ? target : null;
    // Selecting text in a field or dragging a card is not sweeping.
    pointer.blocked = !!el?.closest("input, textarea, select, [contenteditable='true'], [draggable='true']");
    pointer.near = !pointer.blocked && reachable().some((a) => a.near?.(x, y));
  };
  const end = () => {
    if (!pointer.down) return;
    pointer.down = false;
    // A stroke along an edge that is already bare counts too: it must not press the button either.
    if (pointer.swept > 0 || (pointer.near && pointer.moved > 14)) {
      // The gesture was a sweep: don't let it also press the button it ended on.
      const swallow = (e: Event) => {
        e.preventDefault();
        e.stopPropagation();
      };
      window.addEventListener("click", swallow, { capture: true, once: true });
      setTimeout(() => window.removeEventListener("click", swallow, { capture: true }), 40);
    }
  };

  const onDown = (e: PointerEvent) => {
    if (e.pointerType !== "touch" && e.button === 0) begin(e.clientX, e.clientY, e.target);
  };
  const onMove = (e: PointerEvent) => {
    if (e.pointerType !== "touch") moveTo(e.clientX, e.clientY);
  };
  // Touch goes through touchmove: it keeps firing while the page scrolls, pointermove does not.
  const onTouchStart = (e: TouchEvent) => begin(e.touches[0].clientX, e.touches[0].clientY, e.target);
  const onTouchMove = (e: TouchEvent) => moveTo(e.touches[0].clientX, e.touches[0].clientY);
  const onClick = (e: MouseEvent) => {
    if (e.target instanceof Node) for (const a of actors) if (a.visible) a.shake?.(e.target);
  };
  const keepOff = (e: Event) => {
    if (pointer.down && pointer.near) e.preventDefault();
  };
  const opts = { passive: true } as const;
  window.addEventListener("pointerdown", onDown, opts);
  window.addEventListener("pointermove", onMove, opts);
  window.addEventListener("pointerup", end, opts);
  window.addEventListener("pointercancel", end, opts);
  window.addEventListener("blur", end);
  window.addEventListener("touchstart", onTouchStart, opts);
  window.addEventListener("touchmove", onTouchMove, opts);
  window.addEventListener("touchend", end, opts);
  window.addEventListener("touchcancel", end, opts);
  document.addEventListener("click", onClick);
  document.addEventListener("selectstart", keepOff);
  document.addEventListener("dragstart", keepOff);
  const mo = new MutationObserver(() => {
    tokens = new Map();
    for (const a of actors) a.dirty = true;
  });
  mo.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });

  return () => {
    cancelAnimationFrame(raf);
    mo.disconnect();
    window.removeEventListener("pointerdown", onDown);
    window.removeEventListener("pointermove", onMove);
    window.removeEventListener("pointerup", end);
    window.removeEventListener("pointercancel", end);
    window.removeEventListener("blur", end);
    window.removeEventListener("touchstart", onTouchStart);
    window.removeEventListener("touchmove", onTouchMove);
    window.removeEventListener("touchend", end);
    window.removeEventListener("touchcancel", end);
    document.removeEventListener("click", onClick);
    document.removeEventListener("selectstart", keepOff);
    document.removeEventListener("dragstart", keepOff);
    pointer.down = false;
    loose.length = 0;
  };
}

/** Adds an actor; it only runs while on screen. Returns its cleanup. */
function register(a: Actor): () => void {
  const io = new IntersectionObserver((es) => {
    a.visible = es[es.length - 1].isIntersecting;
    if (a.visible) a.dirty = true;
  });
  io.observe(a.canvas);
  actors.add(a);
  stop ??= start();
  return () => {
    io.disconnect();
    actors.delete(a);
    if (actors.size === 0) {
      stop?.();
      stop = null;
    }
  };
}

// ---------- debris and tool (drawn by ParticleLayer) ----------

interface Loose {
  kind: Piece | "clump" | "icicle";
  x: number; y: number; vx: number; vy: number;
  rot: number; vr: number; s: number; col: string; life: number;
}
const loose: Loose[] = [];
const MAX_LOOSE = 140;

function fling(kind: Loose["kind"], x: number, y: number, s: number, col: string, dx: number, dy: number) {
  if (loose.length >= MAX_LOOSE) return;
  const light = kind !== "clump" && kind !== "icicle";
  loose.push({
    kind, x, y, s, col,
    vx: Math.max(-420, Math.min(420, dx * 16)) + rand(-50, 50),
    vy: Math.max(-260, Math.min(120, dy * 9)) - rand(30, light ? 170 : 110),
    rot: rand(0, 6.3),
    vr: rand(-6, 6),
    life: rand(1.1, 2),
  });
}

/** True while something needs a smooth frame rate. */
export const isBusy = () => loose.length > 0 || pointer.shown > performance.now();

/** Moves and draws the swept-off pieces and the tool, in viewport coordinates. */
export function paintLoose(ctx: Ctx, dt: number) {
  for (let i = loose.length - 1; i >= 0; i--) {
    const p = loose[i];
    const light = p.kind !== "clump" && p.kind !== "icicle";
    p.life -= dt;
    p.vy += (light ? 420 : 900) * dt;
    const drag = Math.pow(light ? 0.16 : 0.6, dt);
    p.vx *= drag;
    if (light) p.vy *= Math.pow(0.35, dt);
    p.x += (p.vx + (light ? Math.sin(p.life * 7) * 34 : 0)) * dt;
    p.y += p.vy * dt;
    p.rot += p.vr * dt;
    if (p.life <= 0 || p.y > window.innerHeight + 30) {
      loose.splice(i, 1);
      continue;
    }
    ctx.save();
    ctx.globalAlpha = Math.min(1, p.life * 2.5);
    ctx.translate(p.x, p.y);
    if (p.kind === "clump") {
      ctx.fillStyle = tok("--fx-snow");
      if (p.col !== "--fx-white") ctx.fillStyle = tok("--fx-sand-shade");
      ctx.beginPath();
      ctx.arc(0, 0.7, p.s + 0.7, 0, 6.3);
      ctx.fill();
      ctx.fillStyle = tok(p.col);
      ctx.beginPath();
      ctx.arc(0, 0, p.s, 0, 6.3);
      ctx.fill();
    } else {
      ctx.rotate(p.rot);
      if (p.kind === "icicle") HANGINGS.icicle(ctx, p.s, tok, "", 0);
      else PIECES[p.kind](ctx, p.s, tok, tok(p.col));
    }
    ctx.restore();
  }
  const left = pointer.shown - performance.now();
  if (left > 0) {
    ctx.save();
    ctx.globalAlpha = Math.min(1, left / 200);
    ctx.translate(pointer.x, pointer.y);
    ctx.rotate(pointer.tilt);
    drawTool(ctx, pointer.tool, tok);
    ctx.restore();
  }
}

/** Offers a falling particle to the piles; true when one of them caught it. */
export function landOnPile(x: number, y0: number, y1: number): boolean {
  for (const a of actors) if (a.visible && a.land?.(x, y0, y1)) return true;
  return false;
}

// ---------- pile ----------

export type PileSize = "xs" | "sm" | "md" | "lg" | "ground";
/** Height of the drift, radius of a loose piece, and how many layers of pieces. */
const SIZE: Record<PileSize, { h: number; s: number; layers: number; reach: number }> = {
  xs: { h: 5, s: 4.2, layers: 0.75, reach: 13 },
  sm: { h: 7, s: 5.2, layers: 0.85, reach: 15 },
  md: { h: 12, s: 7, layers: 1.05, reach: 18 },
  lg: { h: 17, s: 9, layers: 1.2, reach: 22 },
  ground: { h: 44, s: 12, layers: 3.1, reach: 32 },
};

export interface PileOptions {
  size: PileSize;
  /** Corner radius of the component; read from its style when left out. */
  radius?: number;
  /** Amount of pieces and height, 1 = default. */
  amount?: number;
  /** Reports when the stretch around `at` (0..1 of the width) is swept bare or covered again. */
  watch?: { at: number; width: number; onChange: (bare: boolean) => void };
}

interface Settled { x: number; up: number; rot: number; s: number; kind: Piece; col: string; drop: number }

const COL = 4;
const PAD = 12;

/** Lays out `canvas` for a box and scales it for the screen. */
function fit(canvas: HTMLCanvasElement, w: number, h: number): Ctx {
  const dpr = Math.min(window.devicePixelRatio || 1, 2);
  canvas.width = Math.round(w * dpr);
  canvas.height = Math.round(h * dpr);
  canvas.style.width = `${w}px`;
  canvas.style.height = `${h}px`;
  const ctx = canvas.getContext("2d")!;
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  return ctx;
}

/** The component the canvas belongs to, made a positioning parent if it isn't one. */
function hostOf(canvas: HTMLCanvasElement): HTMLElement {
  const host = canvas.parentElement!;
  if (getComputedStyle(host).position === "static") host.style.position = "relative";
  return host;
}

export function mountPile(canvas: HTMLCanvasElement, mat: Material, o: PileOptions): () => void {
  const host = hostOf(canvas);
  const { h: baseH, s: pieceS, layers, reach: R } = SIZE[o.size];
  const amount = o.amount ?? 1;
  const H = baseH * (0.7 + 0.3 * amount);
  const ground = o.size === "ground";
  // The ground spans the page: any overhang would add a horizontal scrollbar.
  const pad = ground ? 0 : PAD;
  const above = Math.ceil(H * 1.9 + PAD + pieceS);
  const phase = rand(0, 60);
  let ctx: Ctx;
  let w = 0, r = 0, below = 0;
  let heights: Float32Array = new Float32Array(0);
  let goal: Float32Array = new Float32Array(0);
  let pieces: Settled[] = [];
  let full = 0;
  let restUntil = 0;
  let settleUntil = 0;
  let nextPaint = 0;
  let nextPiece = 0;
  let bare = false;

  /** How far the top edge of the component has dropped at x because of its round corners. */
  const edge = (x: number) => {
    const d = Math.min(x, w - x);
    return d >= r ? 0 : r - Math.sqrt(Math.max(0, r * r - (r - Math.max(0, d)) ** 2));
  };
  const cover = (x: number) => (ground ? 1 : smooth((Math.min(x, w - x) - r * 0.32) / (r * 0.7 + 12)));
  const heightAt = (x: number) => heights[Math.max(0, Math.min(heights.length - 1, Math.round(x / COL)))] ?? 0;

  const newPiece = (drop: number): Settled => {
    let x = rand(0, w);
    for (let i = 0; i < 12 && cover(x) < 0.35; i++) x = rand(0, w);
    const kind = pick(mat.pieces);
    const s = pieceS * rand(0.75, 1.15);
    return {
      x, s, kind, drop,
      up: mat.powder ? s * 0.25 : Math.pow(Math.random(), 1.5) * H * cover(x) * (ground ? 1 : 0.55) + s * 0.3,
      // Loose pieces lie flat more often than not.
      rot: ground ? rand(0, 6.3) : rand(-0.7, 0.7) + (Math.random() < 0.5 ? Math.PI : 0),
      col: pick(mat.tints),
    };
  };

  const layout = () => {
    const nw = host.clientWidth;
    if (nw === w || nw < 24) return;
    const cs = getComputedStyle(host);
    w = nw;
    r = ground ? 0 : Math.min(o.radius ?? (parseFloat(cs.borderTopLeftRadius) || 0), w / 2, host.offsetHeight / 2);
    below = ground ? 0 : Math.ceil(r * 0.7 + H * 0.6 + pieceS);
    ctx = fit(canvas, w + pad * 2, above + below);
    canvas.style.left = `${-pad}px`;
    canvas.style.top = `${-above - (ground ? 0 : host.clientTop)}px`;
    const n = Math.ceil(w / COL) + 1;
    goal = new Float32Array(n);
    heights = new Float32Array(n);
    if (mat.powder) {
      const [f1, f2] = ground ? [0.007, 0.021] : [0.034, 0.083];
      for (let i = 0; i < n; i++) {
        const x = i * COL;
        const lump = 0.66 + 0.24 * Math.sin(x * f1 + phase) + 0.12 * Math.sin(x * f2 + phase * 2);
        goal[i] = H * lump * cover(x);
        heights[i] = goal[i] * 0.75;
      }
    }
    full = mat.powder ? (w < 120 ? 0 : Math.round((w / (ground ? 150 : 210)) * amount)) : Math.max(3, Math.round((w / (pieceS * 1.75)) * layers * amount));
    pieces = Array.from({ length: Math.round(full * 0.85) }, () => newPiece(0));
    actor.dirty = true;
  };

  /** Mostly bare / mostly covered in the watched stretch, with a gap between so it doesn't flicker. */
  const checkWatch = () => {
    if (!o.watch || !w) return;
    const a = o.watch.at * w - o.watch.width / 2;
    const b = a + o.watch.width;
    let f: number;
    if (mat.powder) {
      let have = 0, want = 0;
      for (let i = Math.max(0, Math.floor(a / COL)); i < Math.min(heights.length, b / COL); i++) {
        have += heights[i];
        want += goal[i];
      }
      f = want ? have / want : 1;
    } else f = pieces.filter((p) => p.x > a && p.x < b).length / Math.max(1, (full * o.watch.width) / w);
    const next = bare ? f < 0.7 : f < 0.4;
    if (next !== bare) o.watch.onChange((bare = next));
  };

  const box = () => canvas.getBoundingClientRect();

  const actor: Actor = {
    canvas,
    visible: false,
    dirty: true,
    near: (x, y) => reach(box(), x, y, 4),
    step(dt, now) {
      if (!w) return;
      if (mat.powder) {
        if (now < settleUntil) {
          // Steep walls slump.
          const steep = ground ? 5 : 2.6;
          for (let i = 1; i < heights.length; i++) {
            const d = heights[i] - heights[i - 1];
            if (Math.abs(d) > steep) {
              const m = (d - Math.sign(d) * steep) * 0.25;
              heights[i] -= m;
              heights[i - 1] += m;
            }
          }
          actor.dirty = true;
        } else if (now > restUntil && now > nextPaint) {
          nextPaint = now + 400;
          let moved = 0;
          for (let i = 0; i < heights.length; i++) {
            const d = (goal[i] - heights[i]) * 0.012;
            heights[i] += d;
            moved = Math.max(moved, Math.abs(d));
          }
          if (moved > 0.01) actor.dirty = true;
          checkWatch();
        }
      }
      if (pieces.length < full && now > restUntil && now > nextPiece) {
        nextPiece = now + 26000 / full;
        pieces.push(newPiece(above * 0.7));
        checkWatch();
      }
      for (const p of pieces)
        if (p.drop > 0) {
          p.drop = Math.max(0, p.drop - 38 * dt);
          p.rot += Math.sin(p.drop * 0.2) * dt * 2;
          actor.dirty = true;
        }
    },
    sweep(x, y, dx, dy) {
      const b = box();
      if (!reach(b, x, y, R * 0.4)) return 0;
      const lx = x - b.left - pad;
      const ly = y - b.top - above;
      let got = 0;
      if (mat.powder && ly > -H * 1.9 - R * 0.5 && ly < edge(lx) + R * 0.7 + 4) {
        const dir = Math.sign(dx) || 1;
        const from = Math.max(0, Math.floor((lx - R) / COL));
        const to = Math.min(heights.length - 1, Math.ceil((lx + R) / COL));
        let taken = 0;
        for (let i = from; i <= to; i++) {
          const k = 1 - ((i * COL - lx) / R) ** 2;
          if (k <= 0) continue;
          const m = heights[i] * Math.min(1, k * 0.75);
          heights[i] -= m;
          taken += m;
        }
        if (taken > 0.4) {
          got += taken;
          // Part of it is ploughed ahead of the tool, the rest flies off.
          const n = Math.ceil(R / COL);
          for (let i = 0; i < n; i++) {
            const at = Math.round((lx + dir * R) / COL) + dir * i;
            if (at >= 0 && at < heights.length && cover(at * COL) > 0.3) heights[at] = Math.min(goal[at] * 1.7 + 2, heights[at] + (taken * 0.45) / n);
          }
          const clumps = Math.min(5, taken / (H * 0.9) + Math.random());
          for (let i = 0; i < Math.floor(clumps); i++) fling("clump", x + rand(-R, R) * 0.6, b.top + above + edge(lx) - rand(0, H), rand(1.4, 2.4 + H * 0.09), mat.powder === "snow" ? "--fx-white" : "--fx-sand", dx, dy);
        }
      }
      pieces = pieces.filter((p) => {
        const py = edge(p.x) - p.up - (mat.powder ? heightAt(p.x) : 0) - p.drop;
        const d = Math.hypot(p.x - lx, py - ly);
        if (d > R + p.s * 0.4) return true;
        fling(p.kind, b.left + pad + p.x, b.top + above + py, p.s, p.col, dx, dy);
        got += 1;
        return false;
      });
      if (got > 0) {
        const now = performance.now();
        restUntil = now + 9000;
        settleUntil = now + 700;
        pointer.tool = mat.tool;
        actor.dirty = true;
        checkWatch();
      }
      return got;
    },
    shake(target) {
      if (!host.matches("a, button") || !host.contains(target)) return;
      const b = box();
      if (mat.powder) {
        const at = rand(0.2, 0.8) * heights.length;
        heights.forEach((v, i) => {
          const k = Math.max(0, 1 - Math.abs(i - at) / (heights.length * 0.35));
          heights[i] = v * (1 - 0.8 * k);
        });
        for (let i = 0; i < 9; i++) fling("clump", b.left + pad + at * COL + rand(-w, w) * 0.2, b.top + above, rand(1.3, 2.6), mat.powder === "snow" ? "--fx-white" : "--fx-sand", rand(-4, 4), 0);
      }
      pieces = pieces.filter((p) => {
        if (Math.random() < 0.5) return true;
        fling(p.kind, b.left + pad + p.x, b.top + above - p.up, p.s, p.col, rand(-5, 5), -4);
        return false;
      });
      restUntil = performance.now() + 5000;
      actor.dirty = true;
    },
    land(x, y0, y1) {
      const b = box();
      const lx = x - b.left - pad;
      if (lx < 0 || lx > w || cover(lx) < 0.4) return false;
      const y = b.top + above + edge(lx) - heightAt(lx);
      if (y0 > y || y1 < y || (o.size !== "ground" && Math.random() < 0.35)) return false;
      if (mat.powder) {
        const c = Math.round(lx / COL);
        for (let i = -3; i <= 3; i++) if (heights[c + i] !== undefined) heights[c + i] = Math.min(goal[c + i] * 1.25, heights[c + i] + 1.3 * (1 - Math.abs(i) / 4));
      } else if (pieces.length < full) {
        const p = newPiece(0);
        p.x = lx;
        pieces.push(p);
      }
      actor.dirty = true;
      return true;
    },
    paint() {
      if (!w) return;
      ctx.clearRect(0, 0, w + pad * 2, above + below);
      ctx.save();
      ctx.translate(pad, above);
      if (mat.powder) paintPowder();
      for (const p of pieces) {
        ctx.save();
        ctx.translate(p.x, edge(p.x) - p.up - (mat.powder ? heightAt(p.x) : 0) - p.drop);
        ctx.rotate(p.rot);
        // New pieces fade in as they drop, instead of popping up at the canvas edge.
        ctx.globalAlpha = clamp01((1 - p.drop / (above * 0.7)) * 4 + (p.drop ? 0 : 1));
        PIECES[p.kind](ctx, p.s, tok, tok(p.col));
        ctx.restore();
      }
      ctx.restore();
    },
  };

  const paintPowder = () => {
    const snow = mat.powder === "snow";
    const top = tok(snow ? "--fx-white" : "--fx-sand");
    const shade = tok(snow ? "--fx-snow" : "--fx-sand-shade");
    // One closed shape per covered run, so a swept gap is really empty.
    for (let i = 0; i < heights.length; i++) {
      if (heights[i] < 0.5) continue;
      const a = i;
      while (i < heights.length && heights[i] >= 0.5) i++;
      const b = i - 1;
      if (b - a < 2) continue;
      const outline = (sink: number) => {
        ctx.beginPath();
        for (let k = a; k <= b; k++) ctx.lineTo(k * COL, edge(k * COL) - heights[k]);
        for (let k = b; k >= a; k--) {
          const x = k * COL;
          // The lower edge sags over the front of the component in soft drips.
          const drip = ground ? 0 : heights[k] * (0.3 + 0.26 * Math.sin(x * 0.16 + phase) + 0.12 * Math.sin(x * 0.37 + phase));
          ctx.lineTo(x, edge(x) + Math.max(0, drip) + sink);
        }
        ctx.closePath();
      };
      ctx.lineJoin = "round";
      ctx.fillStyle = shade;
      outline(ground ? 0 : 1.6);
      ctx.fill();
      const g = ctx.createLinearGradient(0, -H, 0, ground ? 0 : H * 0.7);
      g.addColorStop(0, top);
      g.addColorStop(0.5, top);
      g.addColorStop(1, shade);
      ctx.fillStyle = g;
      ctx.strokeStyle = shade;
      ctx.lineWidth = 0.9;
      outline(0);
      ctx.fill();
      ctx.stroke();
      // Glints (snow) or grains (sand).
      ctx.fillStyle = shade;
      for (let k = a + 2; k < b - 1; k += ground ? 3 : 5) {
        const d = heights[k] * (((k * 37) % 10) / 14 + 0.12);
        ctx.fillRect(k * COL, edge(k * COL) - d, 1.2, 1.2);
      }
    }
  };

  layout();
  // Resizing blanks the canvas, so repaint in the same frame.
  const ro = new ResizeObserver(() => (layout(), actor.paint()));
  ro.observe(host);
  const off = register(actor);
  return () => {
    ro.disconnect();
    off();
  };
}

// ---------- hangers ----------

export interface HangerOptions {
  /** Hang under the component, or inside it from its top edge. */
  from: "bottom" | "top";
  /** Pixels between two pieces, and shortest/longest thread. */
  gap: number;
  thread: [number, number];
  size: number;
  still?: boolean;
}

export function mountHangers(canvas: HTMLCanvasElement, mat: Material, o: HangerOptions): () => void {
  const host = hostOf(canvas);
  const depth = Math.ceil(o.thread[1] + o.size * 4);
  let ctx: Ctx;
  let w = 0;
  interface Swing { x: number; len: number; a: number; v: number; s: number; kind: Material["hanging"][number]; col: string; phase: number; grown: number }
  let items: Swing[] = [];

  const layout = () => {
    const nw = host.clientWidth;
    if (nw === w || nw < 40) return;
    w = nw;
    ctx = fit(canvas, w, depth);
    canvas.style.left = "0px";
    canvas.style.top = o.from === "top" ? "0px" : "100%";
    const ice = mat.hanging[0] === "icicle";
    const n = Math.max(2, Math.round(w / (ice ? o.gap * 0.32 : o.gap)));
    items = Array.from({ length: n }, (_, i) => ({
      x: ((i + 0.5 + rand(-0.22, 0.22)) * w) / n,
      len: ice ? 0 : rand(o.thread[0], o.thread[1]),
      a: 0, v: 0,
      s: o.size * (ice ? rand(0.45, 1.05) : rand(0.85, 1.15)),
      kind: mat.hanging[i % mat.hanging.length],
      col: mat.tints[i % mat.tints.length],
      phase: rand(0, 6.3),
      grown: 1,
    }));
    actor.dirty = true;
  };

  let clock = 0;
  const actor: Actor = {
    canvas,
    visible: false,
    dirty: true,
    step(dt) {
      clock += dt;
      for (const it of items) {
        if (it.grown < 1) {
          it.grown = Math.min(1, it.grown + dt / 14);
          actor.dirty = true;
        }
        if (it.kind === "icicle") continue;
        it.v += (-26 * Math.sin(it.a) - 1.1 * it.v) * dt;
        it.a = Math.max(-1.3, Math.min(1.3, it.a + it.v * dt));
      }
      if (!o.still && mat.hanging[0] !== "icicle") actor.dirty = true;
    },
    brush(x, y, dx) {
      const b = canvas.getBoundingClientRect();
      if (!reach(b, x, y, 10)) return;
      for (const it of items) {
        if (it.kind === "icicle") continue;
        const px = b.left + it.x + Math.sin(it.a) * it.len;
        const py = b.top + Math.cos(it.a) * it.len + it.s;
        if (Math.hypot(px - x, py - y) < it.s * 1.6 + 8) it.v += Math.max(-1.6, Math.min(1.6, -dx * 0.12));
      }
      if (o.still) actor.dirty = true;
    },
    near: (x, y) => mat.hanging[0] === "icicle" && reach(canvas.getBoundingClientRect(), x, y, 2),
    // Icicles snap off when dragged across, then grow back.
    sweep(x, y, dx, dy) {
      if (mat.hanging[0] !== "icicle") return 0;
      const b = canvas.getBoundingClientRect();
      if (!reach(b, x, y, 4)) return 0;
      let got = 0;
      for (const it of items) {
        if (it.grown < 0.4 || Math.abs(b.left + it.x - x) > 9 || y > b.top + it.s * 3 * it.grown + 8) continue;
        fling("icicle", b.left + it.x, b.top, it.s * it.grown, "--fx-snow", dx * 0.3, dy * 0.3);
        it.grown = 0;
        got++;
      }
      if (got) {
        pointer.tool = mat.tool;
        actor.dirty = true;
      }
      return got;
    },
    paint() {
      if (!w) return;
      ctx.clearRect(0, 0, w, depth);
      for (const it of items) {
        if (it.grown <= 0.02) continue;
        ctx.save();
        ctx.translate(it.x, 0);
        ctx.rotate(-it.a + (o.still || it.kind === "icicle" ? 0 : Math.sin(clock * 1.1 + it.phase) * 0.05));
        if (it.len > 0) {
          ctx.strokeStyle = tok("--fx-thread");
          ctx.lineWidth = 1;
          ctx.beginPath();
          ctx.moveTo(0, 0);
          ctx.lineTo(0, it.len);
          ctx.stroke();
          ctx.translate(0, it.len);
        }
        HANGINGS[it.kind](ctx, it.s * it.grown, tok, tok(it.col), clock * 2 + it.phase);
        ctx.restore();
      }
    },
  };

  layout();
  // Resizing blanks the canvas, so repaint in the same frame.
  const ro = new ResizeObserver(() => (layout(), actor.paint()));
  ro.observe(host);
  const off = register(actor);
  return () => {
    ro.disconnect();
    off();
  };
}

// ---------- veil ----------

/** Feathery ice growing from (x,y). */
function fern(c: Ctx, x: number, y: number, a: number, len: number, deep: number) {
  const ex = x + Math.cos(a) * len;
  const ey = y + Math.sin(a) * len;
  c.lineWidth = Math.max(0.5, len / 34);
  c.beginPath();
  c.moveTo(x, y);
  c.lineTo(ex, ey);
  c.stroke();
  if (deep === 0) return;
  for (let i = 1; i <= 6; i++) {
    const k = i / 7;
    for (const side of [-1, 1]) fern(c, x + (ex - x) * k, y + (ey - y) * k, a + side * 0.95, len * 0.42 * (1 - k * 0.72), deep - 1);
  }
}

function drawVeil(c: Ctx, w: number, h: number, kind: NonNullable<Material["veil"]>) {
  c.strokeStyle = c.fillStyle = tok("--fx-white");
  c.lineCap = "round";
  const fade = (x: number, y: number, r: number, alpha: number) => {
    const g = c.createRadialGradient(x, y, 0, x, y, r);
    g.addColorStop(0, tok("--fx-white"));
    // Transparent white: canvas gradients towards plain "transparent" turn grey halfway.
    g.addColorStop(1, "rgb(255 255 255 / 0)");
    c.globalAlpha = alpha;
    c.fillStyle = g;
    c.fillRect(0, 0, w, h);
  };
  if (kind === "frost") {
    const R = Math.min(w, h) * 0.62;
    fade(w, 0, R, 0.55);
    fade(w, h, R, 0.5);
    fade(0, h, R * 0.7, 0.22);
    // Thickest in the right-hand corners, away from the text.
    for (let i = 0; i < 15; i++) {
      c.globalAlpha = rand(0.25, 0.6);
      fern(c, w + 4, rand(0, h * 0.34), Math.PI + rand(-0.5, 0.75), rand(70, 190), 2);
      c.globalAlpha = rand(0.2, 0.5);
      fern(c, w - rand(0, w * 0.6), h + 4, -Math.PI / 2 + rand(-0.6, 0.5), rand(50, 150), 2);
    }
    for (let i = 0; i < 6; i++) {
      c.globalAlpha = rand(0.12, 0.25);
      fern(c, -4, rand(h * 0.7, h), rand(-0.6, 0.3), rand(40, 100), 2);
    }
  } else if (kind === "cobweb") {
    const web = (x: number, y: number, a0: number, a1: number, r: number) => {
      const n = 7;
      c.globalAlpha = 0.65;
      c.lineWidth = 1;
      const spokes = Array.from({ length: n }, (_, i) => a0 + ((a1 - a0) * i) / (n - 1));
      for (const a of spokes) {
        c.beginPath();
        c.moveTo(x, y);
        c.lineTo(x + Math.cos(a) * r, y + Math.sin(a) * r);
        c.stroke();
      }
      for (let k = 1; k <= 9; k++) {
        const q = (r * k) / 9.5;
        c.beginPath();
        spokes.forEach((a, i) => {
          const px = x + Math.cos(a) * q;
          const py = y + Math.sin(a) * q;
          if (i === 0) return c.moveTo(px, py);
          const m = (a + spokes[i - 1]) / 2;
          c.quadraticCurveTo(x + Math.cos(m) * q * 0.86, y + Math.sin(m) * q * 0.86, px, py);
        });
        c.stroke();
      }
    };
    const R = Math.min(w, h) * 0.5;
    web(w, 0, Math.PI / 2, Math.PI, R);
    web(w, h, Math.PI, Math.PI * 1.5, R * 0.7);
    web(0, h, -Math.PI / 2, 0, R * 0.45);
  } else {
    for (let i = 0; i < 9; i++) fade(w * (0.35 + 0.1 * i), h * rand(0.78, 1.05), rand(120, 230), rand(0.1, 0.2));
    // Condensation beads.
    c.fillStyle = tok("--fx-white");
    for (let i = 0; i < 130; i++) {
      c.globalAlpha = rand(0.12, 0.4);
      c.beginPath();
      c.arc(w * (1 - Math.random() ** 1.6 * 0.9), h * (1 - Math.random() ** 1.8 * 0.55), rand(0.8, 3.4), 0, 6.3);
      c.fill();
    }
  }
  c.globalAlpha = 1;
}

export function mountVeil(canvas: HTMLCanvasElement, mat: Material): () => void {
  const kind = mat.veil;
  if (!kind) return () => {};
  const host = hostOf(canvas);
  const art = document.createElement("canvas");
  const mask = document.createElement("canvas");
  let ctx: Ctx, m: Ctx;
  let w = 0, h = 0;
  let wipedAt = -1;
  let nextRefill = 0;

  const drawArt = () => drawVeil(fit(art, w, h), w, h, kind);
  const layout = () => {
    const nw = host.clientWidth, nh = host.clientHeight;
    if ((nw === w && nh === h) || nw < 60 || nh < 60) return;
    w = nw;
    h = nh;
    ctx = fit(canvas, w, h);
    m = fit(mask, w, h);
    m.fillRect(0, 0, w, h);
    drawArt();
    actor.dirty = true;
  };

  const actor: Actor = {
    canvas,
    visible: false,
    dirty: true,
    near: (x, y) => reach(canvas.getBoundingClientRect(), x, y, 0),
    step(_dt, now) {
      if (wipedAt < 0 || now < wipedAt + 7000 || now < nextRefill) return;
      nextRefill = now + 500;
      m.globalCompositeOperation = "source-over";
      m.globalAlpha = 0.02;
      m.fillRect(0, 0, w, h);
      m.globalAlpha = 1;
      if (now > wipedAt + 120_000) wipedAt = -1;
      actor.dirty = true;
    },
    sweep(x, y) {
      const b = canvas.getBoundingClientRect();
      if (!w || !reach(b, x, y, 0)) return 0;
      const lx = x - b.left, ly = y - b.top;
      const g = m.createRadialGradient(lx, ly, 8, lx, ly, 38);
      g.addColorStop(0, "#000");
      g.addColorStop(1, "transparent");
      m.globalCompositeOperation = "destination-out";
      m.fillStyle = g;
      m.beginPath();
      m.arc(lx, ly, 38, 0, 6.3);
      m.fill();
      m.fillStyle = "#000";
      wipedAt = performance.now();
      actor.dirty = true;
      return 1e-4;
    },
    paint() {
      if (!w) return;
      ctx.globalCompositeOperation = "source-over";
      ctx.clearRect(0, 0, w, h);
      ctx.drawImage(art, 0, 0, w, h);
      ctx.globalCompositeOperation = "destination-in";
      ctx.drawImage(mask, 0, 0, w, h);
    },
  };

  layout();
  // Resizing blanks the canvas, so repaint in the same frame.
  const ro = new ResizeObserver(() => (layout(), actor.paint()));
  ro.observe(host);
  const off = register(actor);
  return () => {
    ro.disconnect();
    off();
  };
}

"use client";

import { useEffect, useRef, useState } from "react";
import type { ThemeId } from "@/lib/domain/season";
import { mountHangers, mountPile, mountVeil, onFirstSweep, type PileSize } from "@/lib/festive/engine";
import { MATERIAL } from "@/lib/festive/materials";
import { DENSITY_FACTOR, useFestiveDensity, useFestiveTheme, useReducedMotion } from "@/lib/hooks/festive";
import { Critter } from "./Critter";

/**
 * Seasonal cover for a component: put one of these inside it as its last child. All of them
 * render nothing when effects are off, are hidden from assistive tech and never take clicks.
 * The behaviour (settling, sweeping, swinging) is in lib/festive/engine.
 */

const LAYER: React.CSSProperties = { position: "absolute", pointerEvents: "none", maxWidth: "none" };

/** How much covers things, from the density setting; gentler than for falling particles. */
function useAmount(): number {
  const [density] = useFestiveDensity();
  return Math.min(1.35, 0.4 + 0.6 * DENSITY_FACTOR[density]);
}

/**
 * Snow, sand, leaves, petals… resting on the component's top edge; drag to sweep, comes back
 * slowly. The component must not clip its overflow. `radius` is for wrappers whose round corners
 * belong to a child.
 */
export function Pile({ size = "sm", radius }: { size?: Exclude<PileSize, "ground">; radius?: number }) {
  const theme = useFestiveTheme()?.id;
  const amount = useAmount();
  const ref = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    if (theme && ref.current) return mountPile(ref.current, MATERIAL[theme], { size, radius, amount });
  }, [theme, size, radius, amount]);
  return theme ? <canvas ref={ref} aria-hidden="true" className="print:hidden" style={{ ...LAYER, zIndex: 1 }} /> : null;
}

/** Baubles, lanterns, icicles… on threads: under the component, or inside it from its top edge. */
export function Hangers({ from = "bottom", gap = 90, thread = [6, 26], size = 7 }: { from?: "bottom" | "top"; gap?: number; thread?: [number, number]; size?: number }) {
  const theme = useFestiveTheme()?.id;
  const still = useReducedMotion();
  const ref = useRef<HTMLCanvasElement>(null);
  const [min, max] = thread;
  useEffect(() => {
    if (theme && ref.current) return mountHangers(ref.current, MATERIAL[theme], { from, gap, thread: [min, max], size, still });
  }, [theme, from, gap, min, max, size, still]);
  return theme ? <canvas ref={ref} aria-hidden="true" className="print:hidden" style={{ ...LAYER, zIndex: 1 }} /> : null;
}

/** Frost, cobwebs or mist over a panel (themes that have one); drag to wipe, creeps back. */
export function Veil() {
  const theme = useFestiveTheme()?.id;
  const ref = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    if (theme && ref.current) return mountVeil(ref.current, MATERIAL[theme]);
  }, [theme]);
  return theme && MATERIAL[theme].veil ? <canvas ref={ref} aria-hidden="true" style={{ ...LAYER, inset: 0 }} /> : null;
}

/**
 * A deep drift along the bottom of its (positioned) parent, with a creature buried in it that
 * pops up once the visitor digs it out. `hint` says what to do until something is swept.
 */
export function Ground({ hint, at = 0.8 }: { hint?: Record<ThemeId, string>; at?: number }) {
  const theme = useFestiveTheme()?.id;
  const amount = useAmount();
  const still = useReducedMotion();
  const ref = useRef<HTMLCanvasElement>(null);
  const [found, setFound] = useState(false);
  const [hinting, setHinting] = useState(true);
  useEffect(() => {
    if (theme && ref.current) return mountPile(ref.current, MATERIAL[theme], { size: "ground", amount, watch: { at, width: 84, onChange: setFound } });
  }, [theme, amount, at]);
  useEffect(() => onFirstSweep(() => setHinting(false)), []);
  if (!theme) return null;
  return (
    <div aria-hidden="true" className="print:hidden" style={{ ...LAYER, left: 0, right: 0, bottom: 0, height: 0, zIndex: 6 }}>
      <div style={{ position: "absolute", left: 0, right: 0, bottom: 0, height: 110, overflow: "hidden" }}>
        <div
          style={{
            position: "absolute", bottom: -4, left: `${at * 100}%`, width: 84, height: 84, marginLeft: -42,
            transform: found ? "translateY(0)" : "translateY(52px)",
            transition: still ? undefined : "transform .6s cubic-bezier(.3,1.7,.5,1)",
          }}
        >
          <Critter theme={theme} awake={found} />
        </div>
      </div>
      <canvas ref={ref} style={LAYER} />
      {hint && (
        <span
          style={{
            position: "absolute", bottom: 58, left: `clamp(120px, ${at * 100}%, calc(100% - 120px))`, transform: "translateX(-50%)", whiteSpace: "nowrap",
            padding: "5px 12px", borderRadius: 999, fontSize: 12, fontWeight: 600,
            color: "var(--fx-ink)", background: "var(--fx-cream)", boxShadow: "0 4px 14px var(--fx-line)",
            opacity: hinting ? 1 : 0, transition: "opacity .4s",
          }}
        >
          {hint[theme]}
        </span>
      )}
    </div>
  );
}

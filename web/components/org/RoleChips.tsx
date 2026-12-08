"use client";

import type { RoleResponse } from "@/lib/api/schema";
import { hueVars, type Hue } from "@/lib/domain/hue";
import { tr } from "@/lib/i18n";

export const HUES: Exclude<Hue, "accent">[] = ["blue", "violet", "pink", "rose", "orange", "amber", "green", "teal", "cyan"];

export const asHue = (c: string | undefined): Hue => (HUES as string[]).includes(c ?? "") ? (c as Hue) : "accent";

/** A custom role as a small coloured chip. */
export function RoleChip({ role, size = "sm" }: { role: Pick<RoleResponse, "name" | "color" | "description">; size?: "xs" | "sm" }) {
  return (
    <span
      style={hueVars(asHue(role.color))}
      title={role.description || role.name}
      className={`inline-flex max-w-[160px] shrink-0 items-center gap-1 truncate rounded-full border border-(--hl) bg-(--hs) font-medium text-(--h) ${
        size === "xs" ? "h-[18px] px-1.5 text-[10.5px]" : "h-[22px] px-2 text-[11.5px]"
      }`}
    >
      <span className="size-1.5 shrink-0 rounded-full bg-(--hv)" aria-hidden="true" />
      <span className="truncate">{role.name}</span>
    </span>
  );
}

/** Chips for the custom roles a member holds; `max` folds the rest into “+n”. */
export function RoleChips({ roles, ids, max = 3, size = "sm" }: { roles: RoleResponse[] | undefined; ids: string[] | undefined; max?: number; size?: "xs" | "sm" }) {
  const held = (roles ?? []).filter((r) => ids?.includes(r.id));
  if (held.length === 0) return null;
  const shown = held.slice(0, max);
  const rest = held.length - shown.length;
  return (
    <span className="flex min-w-0 flex-wrap items-center gap-1">
      {shown.map((r) => <RoleChip key={r.id} role={r} size={size} />)}
      {rest > 0 && <span className="text-[11px] text-ink-faint" title={held.slice(max).map((r) => r.name).join(", ")}>+{rest}</span>}
    </span>
  );
}

/** Nine-hue colour picker (plus an optional “default”). */
export function HuePicker({ value, onChange, allowNone = false, label }: { value: string; onChange: (v: string) => void; allowNone?: boolean; label: string }) {
  const t = tr().org;
  return (
    <div role="radiogroup" aria-label={label} className="flex flex-wrap items-center gap-1.5">
      {allowNone && (
        <button
          type="button"
          role="radio"
          aria-checked={value === ""}
          aria-label={t.noColor}
          title={t.noColor}
          onClick={() => onChange("")}
          className={`size-6 rounded-full border border-dashed border-line-strong bg-surface ${value === "" ? "ring-2 ring-accent ring-offset-2 ring-offset-surface" : ""}`}
        />
      )}
      {HUES.map((h) => (
        <button
          key={h}
          type="button"
          role="radio"
          aria-checked={value === h}
          aria-label={h}
          title={h}
          onClick={() => onChange(h)}
          style={hueVars(h)}
          className={`size-6 rounded-full border border-(--hl) bg-(--hv) ${value === h ? "ring-2 ring-accent ring-offset-2 ring-offset-surface" : ""}`}
        />
      ))}
    </div>
  );
}

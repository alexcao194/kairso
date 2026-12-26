import type { ReactNode } from "react";
import { hueVars, type Hue } from "@/lib/domain/hue";

/** An icon coloured by what it stands for (a kind of file, a folder), in a box so rows line up. */
export function IconTile({ hue, size = 28, className = "", children }: { hue: Hue; size?: number; className?: string; children: ReactNode }) {
  return (
    <span aria-hidden="true" style={{ ...hueVars(hue), width: size, height: size }} className={`inline-flex shrink-0 items-center justify-center text-(--h) ${className}`}>
      {children}
    </span>
  );
}

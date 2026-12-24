"use client";

import { DENSITY_FACTOR, useFestiveDensity, useFestiveTheme, useReducedMotion } from "@/lib/hooks/festive";
import { useFestiveMusicController } from "@/lib/music/useFestiveMusic";
import { ParticleLayer } from "./ParticleLayer";
import { Garland } from "./Decor";

/** The signed-in app's layer: today's particles plus the background music. */
export function FestiveLayer() {
  useFestiveMusicController(useFestiveTheme());
  return <FestiveParticles />;
}

/**
 * Today's drifting particles, without music; nothing when off, unsupported or reduced motion.
 * `showcase` is the bolder version for the login page.
 */
export function FestiveParticles({ showcase = false }: { showcase?: boolean }) {
  const theme = useFestiveTheme();
  const reduced = useReducedMotion();
  const [density] = useFestiveDensity();
  if (!theme?.particle || reduced) return null;
  return (
    <div className="print:hidden">
      <ParticleLayer kind={theme.particle} factor={DENSITY_FACTOR[density]} showcase={showcase} />
    </div>
  );
}

/** Holiday garland along the top of the main area. */
export function FestiveGarland() {
  const theme = useFestiveTheme();
  return theme?.holiday ? <Garland theme={theme.id} /> : null;
}

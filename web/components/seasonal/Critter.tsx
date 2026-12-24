import type { ReactNode } from "react";
import type { ThemeId } from "@/lib/domain/season";

/** Who (or what) is buried in each theme's drift. Drawn on an 84 × 84 box, standing on its bottom edge. */

const c = (v: string) => `var(--${v})`;
const INK = c("fx-ink");
const WHITE = c("fx-white");

function Eyes({ x, y, gap, awake, r = 2.6 }: { x: number; y: number; gap: number; awake: boolean; r?: number }) {
  return (
    <>
      {[x - gap, x + gap].map((cx) =>
        awake ? (
          <g key={cx}>
            <circle cx={cx} cy={y} r={r} fill={INK} />
            <circle cx={cx + r * 0.35} cy={y - r * 0.35} r={r * 0.35} fill={WHITE} />
          </g>
        ) : (
          <path key={cx} d={`M${cx - r} ${y} q${r} ${r} ${r * 2} 0`} stroke={INK} strokeWidth="1.5" fill="none" strokeLinecap="round" />
        ),
      )}
    </>
  );
}
const Cheeks = ({ x, y, gap }: { x: number; y: number; gap: number }) => (
  <>
    <ellipse cx={x - gap} cy={y} rx="3.4" ry="2.1" fill={c("fx-petal-2")} opacity="0.75" />
    <ellipse cx={x + gap} cy={y} rx="3.4" ry="2.1" fill={c("fx-petal-2")} opacity="0.75" />
  </>
);
const heart = (x: number, y: number, s: number) => <path transform={`translate(${x} ${y}) scale(${s})`} d="M0 7 C-10 -1 -6 -10 0 -5 C6 -10 10 -1 0 7 Z" fill={c("fx-heart")} />;

const ART: Record<ThemeId, (awake: boolean) => ReactNode> = {
  // Penguin in a scarf.
  winter: (a) => (
    <>
      <path d="M22 84 V48 Q22 16 42 16 Q62 16 62 48 V84 Z" fill={c("fx-bat")} />
      <path d="M22 50 Q10 58 13 72 Q20 68 24 62 Z M62 50 Q74 58 71 72 Q64 68 60 62 Z" fill={c("fx-bat")} />
      <path d="M29 84 V56 Q26 30 42 34 Q58 30 55 56 V84 Z" fill={WHITE} />
      <Eyes x={42} y={39} gap={7} awake={a} />
      <Cheeks x={42} y={45} gap={11} />
      <polygon points="37,43 47,43 42,50" fill={c("orange-vivid")} />
      <path d="M24 54 Q42 64 60 54 L60 61 Q42 71 24 61 Z" fill={c("fx-red")} />
      <path d="M49 61 L58 60 L57 77 L49 76 Z" fill={c("fx-red")} />
      <path d="M49 72 L57 73" stroke={WHITE} strokeWidth="2" />
    </>
  ),
  // Reindeer.
  christmas: (a) => (
    <>
      <path d="M28 30 Q20 24 20 10 M23 20 Q14 18 12 10 M56 30 Q64 24 64 10 M61 20 Q70 18 72 10" stroke={c("fx-bark")} strokeWidth="4" fill="none" strokeLinecap="round" />
      <path d="M24 84 Q22 66 42 64 Q62 66 60 84 Z" fill={c("fx-leaf-3")} />
      <ellipse cx="20" cy="38" rx="9" ry="5" transform="rotate(20 20 38)" fill={c("fx-leaf-3")} />
      <ellipse cx="64" cy="38" rx="9" ry="5" transform="rotate(-20 64 38)" fill={c("fx-leaf-3")} />
      <ellipse cx="42" cy="46" rx="19" ry="21" fill={c("fx-leaf-3")} />
      <ellipse cx="42" cy="57" rx="13" ry="10" fill={c("fx-cream")} />
      <Eyes x={42} y={41} gap={8} awake={a} r={3} />
      <circle cx="42" cy="53" r="6" fill={c("fx-red")} />
      <ellipse cx="40" cy="51" rx="2" ry="1.4" fill={c("fx-gloss")} />
      <path d="M26 69 Q42 78 58 69 L58 75 Q42 84 26 75 Z" fill={c("fx-red")} />
      <circle cx="42" cy="78" r="4" fill={c("fx-coin")} />
    </>
  ),
  // Crab.
  summer: (a) => (
    <>
      <path d="M20 66 L8 60 M20 74 L6 74 M64 66 L76 60 M64 74 L78 74" stroke={c("fx-leaf-2")} strokeWidth="4" strokeLinecap="round" />
      <path d="M20 56 Q8 50 12 40 M64 56 Q76 50 72 40" stroke={c("orange-vivid")} strokeWidth="5" fill="none" strokeLinecap="round" />
      <path d="M12 42 Q0 36 6 22 L12 31 L18 21 Q25 35 12 42 Z M72 42 Q84 36 78 22 L72 31 L66 21 Q59 35 72 42 Z" fill={c("orange-vivid")} />
      <path d="M34 54 V42 M50 54 V42" stroke={c("orange-vivid")} strokeWidth="4" />
      <circle cx="34" cy="40" r="6" fill={WHITE} />
      <circle cx="50" cy="40" r="6" fill={WHITE} />
      <Eyes x={42} y={40} gap={8} awake={a} r={3} />
      <ellipse cx="42" cy="67" rx="25" ry="17" fill={c("orange-vivid")} />
      <Cheeks x={42} y={68} gap={15} />
      <path d="M35 68 Q42 75 49 68" stroke={INK} strokeWidth="2.2" fill="none" strokeLinecap="round" />
    </>
  ),
  // Hedgehog with a leaf on its back.
  autumn: (a) => (
    <>
      <path d="M6 80 L10 70 L4 66 L13 61 L9 52 L19 52 L18 42 L28 45 L31 35 L39 42 L47 35 L50 45 L60 44 L58 54 L66 60 L60 80 Z" fill={c("fx-bark")} />
      <path d="M36 82 Q34 54 54 54 Q66 56 79 71 Q74 82 60 82 Z" fill={c("fx-cream")} />
      <circle cx="78" cy="70" r="4" fill={INK} />
      <Eyes x={60} y={65} gap={5} awake={a} />
      <ellipse cx="54" cy="73" rx="3.6" ry="2.2" fill={c("fx-petal-2")} opacity="0.75" />
      <circle cx="44" cy="55" r="5.5" fill={c("fx-cream")} stroke={c("fx-bark")} strokeWidth="2" />
      <g transform="translate(26 38) rotate(-24)">
        <path d="M-13 0 Q0 -13 14 -1 Q0 9 -13 0 Z" fill={c("fx-leaf-2")} />
        <path d="M-17 2 L10 -1" stroke={c("fx-line")} strokeWidth="1.4" />
      </g>
    </>
  ),
  // Chick with a flower.
  spring: (a) => (
    <>
      <ellipse cx="42" cy="62" rx="25" ry="24" fill={c("fx-gold")} />
      <path d="M42 39 Q36 30 40 26 M43 39 Q48 31 46 25" stroke={c("fx-mai")} strokeWidth="3" fill="none" strokeLinecap="round" />
      <ellipse cx="18" cy="65" rx="7" ry="11" transform="rotate(20 18 65)" fill={c("fx-mai")} />
      <ellipse cx="66" cy="65" rx="7" ry="11" transform="rotate(-20 66 65)" fill={c("fx-mai")} />
      <Eyes x={42} y={56} gap={9} awake={a} r={3} />
      <Cheeks x={42} y={62} gap={15} />
      <polygon points="37,60 47,60 42,67" fill={c("orange-vivid")} />
      <g transform="translate(60 40)">
        {[0, 72, 144, 216, 288].map((r) => <ellipse key={r} cx="0" cy="-5" rx="3.4" ry="5" transform={`rotate(${r})`} fill={c("fx-petal-2")} />)}
        <circle r="3" fill={c("fx-mai")} />
      </g>
    </>
  ),
  // Lucky cat holding a coin.
  tet: (a) => (
    <>
      <path d="M22 84 Q18 58 42 58 Q66 58 62 84 Z" fill={WHITE} stroke={c("fx-line")} />
      <path d="M22 40 L21 16 L36 27 Z M62 40 L63 16 L48 27 Z" fill={WHITE} stroke={c("fx-line")} />
      <path d="M25 32 L25 22 L32 28 Z M59 32 L59 22 L52 28 Z" fill={c("fx-dao")} />
      <ellipse cx="42" cy="43" rx="23" ry="19" fill={WHITE} stroke={c("fx-line")} />
      <Eyes x={42} y={42} gap={9} awake={a} r={3} />
      <Cheeks x={42} y={49} gap={15} />
      <path d="M38 48 Q40 51 42 48 Q44 51 46 48" stroke={INK} strokeWidth="1.6" fill="none" strokeLinecap="round" />
      <path d="M25 58 Q42 68 59 58 L59 64 Q42 73 25 64 Z" fill={c("fx-red")} />
      <circle cx="42" cy="74" r="9" fill={c("fx-coin")} />
      <rect x="39.5" y="71.5" width="5" height="5" fill={c("fx-red")} />
      <path d="M62 62 Q74 54 71 38" stroke={WHITE} strokeWidth="9" strokeLinecap="round" fill="none" />
      <circle cx="71" cy="36" r="6" fill={WHITE} stroke={c("fx-line")} />
    </>
  ),
  // Party owl.
  newyear: (a) => (
    <>
      <polygon points="42,2 53,27 31,27" fill={c("violet-vivid")} />
      <path d="M36 17 L48 14 M33 24 L51 20" stroke={c("fx-gold")} strokeWidth="2.6" />
      <circle cx="42" cy="3" r="4" fill={c("rose-vivid")} />
      <path d="M18 84 V46 Q18 24 42 24 Q66 24 66 46 V84 Z" fill={c("fx-bark")} />
      <ellipse cx="42" cy="72" rx="15" ry="16" fill={c("fx-cream")} />
      <circle cx="32" cy="44" r="10.5" fill={c("fx-cream")} />
      <circle cx="52" cy="44" r="10.5" fill={c("fx-cream")} />
      <Eyes x={42} y={44} gap={10} awake={a} r={4.4} />
      <polygon points="38,50 46,50 42,58" fill={c("orange-vivid")} />
      <path d="M36 68 q3 4 6 0 q3 4 6 0 M36 76 q3 4 6 0 q3 4 6 0" stroke={c("fx-leaf-3")} strokeWidth="1.8" fill="none" />
    </>
  ),
  // Bear hugging a heart.
  valentine: (a) => (
    <>
      <circle cx="24" cy="24" r="9" fill={c("fx-leaf-3")} />
      <circle cx="60" cy="24" r="9" fill={c("fx-leaf-3")} />
      <circle cx="24" cy="24" r="4.4" fill={c("fx-petal")} />
      <circle cx="60" cy="24" r="4.4" fill={c("fx-petal")} />
      <path d="M20 84 Q18 58 42 58 Q66 58 64 84 Z" fill={c("fx-leaf-3")} />
      <ellipse cx="42" cy="40" rx="24" ry="21" fill={c("fx-leaf-3")} />
      <ellipse cx="42" cy="48" rx="10" ry="7.5" fill={c("fx-cream")} />
      <ellipse cx="42" cy="45" rx="3.4" ry="2.4" fill={INK} />
      <Eyes x={42} y={37} gap={10} awake={a} r={3} />
      <Cheeks x={42} y={46} gap={16} />
      {heart(42, 72, 1.7)}
      <circle cx="26" cy="73" r="6" fill={c("fx-bark")} />
      <circle cx="58" cy="73" r="6" fill={c("fx-bark")} />
    </>
  ),
  // Kitten with a bouquet.
  womensday: (a) => (
    <>
      <path d="M20 40 L20 17 L35 28 Z M58 40 L58 17 L43 28 Z" fill={c("fx-leaf-1")} />
      <path d="M18 84 Q16 58 39 58 Q62 58 60 84 Z" fill={c("fx-leaf-1")} />
      <ellipse cx="39" cy="43" rx="22" ry="18" fill={c("fx-leaf-1")} />
      <path d="M39 26 V33 M33 27 L34 33 M45 27 L44 33" stroke={c("fx-bark")} strokeWidth="2.4" strokeLinecap="round" />
      <Eyes x={39} y={42} gap={9} awake={a} r={3} />
      <Cheeks x={39} y={49} gap={14} />
      <path d="M35 48 Q37 51 39 48 Q41 51 43 48" stroke={INK} strokeWidth="1.6" fill="none" strokeLinecap="round" />
      <polygon points="50,62 74,62 63,84 58,84" fill={c("fx-cream")} stroke={c("fx-petal-2")} />
      {[[53, 56, "fx-heart"], [63, 51, "fx-petal-2"], [72, 57, "violet-vivid"], [62, 60, "fx-mai"]].map(([x, y, col]) => (
        <g key={`${x}`} transform={`translate(${x} ${y})`}>
          {[0, 72, 144, 216, 288].map((r) => <ellipse key={r} cx="0" cy="-3.6" rx="2.8" ry="4" transform={`rotate(${r})`} fill={c(col as string)} />)}
          <circle r="2.2" fill={c("fx-gold")} />
        </g>
      ))}
    </>
  ),
  // Moon rabbit with a mooncake.
  midautumn: (a) => (
    <>
      <ellipse cx="32" cy="18" rx="6.5" ry="18" transform="rotate(-8 32 18)" fill={WHITE} stroke={c("fx-line")} />
      <ellipse cx="53" cy="18" rx="6.5" ry="18" transform="rotate(12 53 18)" fill={WHITE} stroke={c("fx-line")} />
      <ellipse cx="32" cy="19" rx="3" ry="12" transform="rotate(-8 32 19)" fill={c("fx-petal")} />
      <ellipse cx="53" cy="19" rx="3" ry="12" transform="rotate(12 53 19)" fill={c("fx-petal")} />
      <path d="M20 84 Q18 62 42 62 Q66 62 64 84 Z" fill={WHITE} stroke={c("fx-line")} />
      <ellipse cx="42" cy="49" rx="21" ry="18" fill={WHITE} stroke={c("fx-line")} />
      <Eyes x={42} y={47} gap={8} awake={a} r={3} />
      <Cheeks x={42} y={54} gap={14} />
      <path d="M39 53 L42 56 L45 53" stroke={c("fx-heart")} strokeWidth="1.8" fill="none" strokeLinecap="round" />
      <circle cx="42" cy="74" r="10" fill={c("fx-leaf-1")} />
      <circle cx="42" cy="74" r="6.8" fill="none" stroke={c("fx-gold")} strokeWidth="1.6" />
      <path d="M39 74 H45 M42 71 V77" stroke={c("fx-gold")} strokeWidth="1.6" />
      <circle cx="31" cy="75" r="5" fill={WHITE} stroke={c("fx-line")} />
      <circle cx="53" cy="75" r="5" fill={WHITE} stroke={c("fx-line")} />
    </>
  ),
  // Black cat in a pumpkin.
  halloween: (a) => (
    <>
      <path d="M24 42 L23 17 L37 29 Z M60 42 L61 17 L47 29 Z" fill={INK} stroke={c("fx-bat")} />
      <ellipse cx="42" cy="44" rx="21" ry="19" fill={INK} stroke={c("fx-bat")} />
      {[33, 51].map((x) =>
        a ? (
          <g key={x}>
            <circle cx={x} cy="42" r="5.6" fill={c("fx-gold")} />
            <ellipse cx={x} cy="42" rx="1.7" ry="4.6" fill={INK} />
          </g>
        ) : (
          <path key={x} d={`M${x - 5} 42 q5 4 10 0`} stroke={c("fx-gold")} strokeWidth="1.8" fill="none" strokeLinecap="round" />
        ),
      )}
      <polygon points="40,49 44,49 42,52" fill={c("fx-petal-2")} />
      <path d="M12 84 Q8 60 24 58 Q42 64 60 58 Q76 60 72 84 Z" fill={c("orange-vivid")} />
      <path d="M30 84 Q26 68 32 61 M54 84 Q58 68 52 61" stroke={c("fx-leaf-2")} strokeWidth="2.6" fill="none" />
      <path d="M12 62 Q20 54 26 60 Q34 54 42 61 Q50 54 58 60 Q66 54 72 62" stroke={c("fx-leaf-2")} strokeWidth="4" fill="none" strokeLinecap="round" />
    </>
  ),
};

export function Critter({ theme, awake }: { theme: ThemeId; awake: boolean }) {
  return <svg viewBox="0 0 84 84" width="84" height="84">{ART[theme](awake)}</svg>;
}

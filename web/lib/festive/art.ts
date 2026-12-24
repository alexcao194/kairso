import type { Hanging, Piece } from "./materials";

/** Canvas drawings of the loose and hanging pieces. Each is centred on 0,0 with "radius" s. */

export type Ctx = CanvasRenderingContext2D;
/** Reads a colour token. */
export type Tok = (name: string) => string;

const TAU = Math.PI * 2;

function dot(c: Ctx, x: number, y: number, r: number, fill: string) {
  c.fillStyle = fill;
  c.beginPath();
  c.arc(x, y, r, 0, TAU);
  c.fill();
}
function oval(c: Ctx, x: number, y: number, rx: number, ry: number, fill: string, rot = 0) {
  c.fillStyle = fill;
  c.beginPath();
  c.ellipse(x, y, rx, ry, rot, 0, TAU);
  c.fill();
}
function line(c: Ctx, pts: number[], stroke: string, w: number) {
  c.strokeStyle = stroke;
  c.lineWidth = w;
  c.lineCap = "round";
  c.lineJoin = "round";
  c.beginPath();
  c.moveTo(pts[0], pts[1]);
  for (let i = 2; i < pts.length; i += 2) c.lineTo(pts[i], pts[i + 1]);
  c.stroke();
}
function poly(c: Ctx, pts: number[], s: number, fill: string) {
  c.fillStyle = fill;
  c.beginPath();
  for (let i = 0; i < pts.length; i += 2) c.lineTo(pts[i] * s, pts[i + 1] * s);
  c.closePath();
  c.fill();
}
function flower(c: Ctx, s: number, n: number, petal: string, heart: string, width = 0.36) {
  for (let i = 0; i < n; i++) {
    c.save();
    c.rotate((TAU / n) * i);
    oval(c, 0, -s * 0.56, s * width, s * 0.5, petal);
    c.restore();
  }
  dot(c, 0, 0, s * 0.26, heart);
}
function starPath(c: Ctx, s: number, fill: string, inner = 0.45, n = 5) {
  c.fillStyle = fill;
  c.beginPath();
  for (let i = 0; i < n * 2; i++) {
    const r = i % 2 ? s * inner : s;
    const a = (Math.PI / n) * i - Math.PI / 2;
    c.lineTo(Math.cos(a) * r, Math.sin(a) * r);
  }
  c.closePath();
  c.fill();
}
function heartPath(c: Ctx, s: number, fill: string) {
  c.fillStyle = fill;
  c.beginPath();
  c.moveTo(0, s * 0.85);
  c.bezierCurveTo(-s * 1.4, -s * 0.1, -s * 0.8, -s * 1.15, 0, -s * 0.45);
  c.bezierCurveTo(s * 0.8, -s * 1.15, s * 1.4, -s * 0.1, 0, s * 0.85);
  c.fill();
}

const MAPLE = [0, -1, 0.2, -0.55, 0.52, -0.72, 0.42, -0.3, 0.95, -0.3, 0.66, 0.02, 0.8, 0.2, 0.32, 0.24, 0.36, 0.55, 0, 0.38, -0.36, 0.55, -0.32, 0.24, -0.8, 0.2, -0.66, 0.02, -0.95, -0.3, -0.42, -0.3, -0.52, -0.72, -0.2, -0.55];

const candycane = (c: Ctx, s: number, t: Tok) => {
  const hook = () => {
    c.beginPath();
    c.moveTo(-s * 0.35, s);
    c.lineTo(-s * 0.35, -s * 0.45);
    c.arc(0, -s * 0.45, s * 0.35, Math.PI, 0);
    c.lineTo(s * 0.35, -s * 0.25);
  };
  c.lineCap = "round";
  c.lineWidth = s * 0.36;
  c.strokeStyle = t("--fx-red");
  hook();
  c.stroke();
  c.lineCap = "butt";
  c.lineWidth = s * 0.3;
  c.strokeStyle = t("--fx-white");
  c.setLineDash([s * 0.24, s * 0.26]);
  hook();
  c.stroke();
  c.setLineDash([]);
};
const bauble = (c: Ctx, s: number, t: Tok, col: string) => {
  c.fillStyle = t("--fx-gold");
  c.fillRect(-s * 0.22, -s * 1.02, s * 0.44, s * 0.3);
  dot(c, 0, 0, s * 0.82, col);
  line(c, [-s * 0.74, s * 0.1, 0, s * 0.3, s * 0.74, s * 0.1], t("--fx-white"), s * 0.14);
  oval(c, -s * 0.3, -s * 0.34, s * 0.2, s * 0.13, t("--fx-white"), -0.7);
};
const acorn = (c: Ctx, s: number, t: Tok) => {
  oval(c, 0, s * 0.25, s * 0.5, s * 0.68, t("--fx-leaf-3"));
  c.fillStyle = t("--fx-bark");
  c.beginPath();
  c.arc(0, -s * 0.05, s * 0.64, Math.PI, 0);
  c.fill();
  line(c, [0, -s * 0.65, s * 0.12, -s], t("--fx-bark"), s * 0.18);
};
const coin = (c: Ctx, s: number, t: Tok) => {
  dot(c, 0, 0, s * 0.8, t("--fx-coin"));
  c.strokeStyle = t("--fx-bark");
  c.lineWidth = s * 0.08;
  c.beginPath();
  c.arc(0, 0, s * 0.62, 0, TAU);
  c.stroke();
  c.fillStyle = t("--fx-red");
  c.fillRect(-s * 0.2, -s * 0.2, s * 0.4, s * 0.4);
};
const maple = (c: Ctx, s: number, t: Tok, col: string) => {
  poly(c, MAPLE, s, col);
  line(c, [0, s * 0.9, 0, -s * 0.7], t("--fx-line"), s * 0.07);
  line(c, [s * 0.6, -s * 0.2, 0, s * 0.2, -s * 0.6, -s * 0.2], t("--fx-line"), s * 0.05);
};
const shell = (c: Ctx, s: number, t: Tok, col: string) => {
  c.fillStyle = col;
  c.beginPath();
  c.moveTo(0, s * 0.8);
  c.bezierCurveTo(-s * 1.3, -s * 0.2, -s * 0.7, -s * 0.9, 0, -s * 0.8);
  c.bezierCurveTo(s * 0.7, -s * 0.9, s * 1.3, -s * 0.2, 0, s * 0.8);
  c.fill();
  for (const k of [-0.6, -0.22, 0.22, 0.6]) line(c, [0, s * 0.68, k * s, -s * 0.6], t("--fx-line"), s * 0.07);
};
const starfish = (c: Ctx, s: number, t: Tok, col: string) => {
  c.lineJoin = "round";
  c.strokeStyle = col;
  c.lineWidth = s * 0.3;
  starPath(c, s * 0.85, col, 0.4);
  c.stroke();
  for (let i = 0; i < 5; i++) {
    const a = (TAU / 5) * i - Math.PI / 2;
    dot(c, Math.cos(a) * s * 0.45, Math.sin(a) * s * 0.45, s * 0.08, t("--fx-cream"));
  }
};
const daisy = (c: Ctx, s: number, t: Tok) => {
  flower(c, s, 9, t("--fx-petal"), t("--fx-mai"), 0.24);
  flower(c, s * 0.86, 9, t("--fx-white"), t("--fx-mai"), 0.21);
};
const tulip = (c: Ctx, s: number, t: Tok, col: string) => {
  line(c, [0, s * 0.3, 0, s], t("--fx-stem"), s * 0.14);
  poly(c, [-0.55, -0.8, -0.24, -0.4, 0, -0.9, 0.24, -0.4, 0.55, -0.8, 0.5, 0.1, 0, 0.42, -0.5, 0.1], s, col);
  oval(c, -s * 0.18, 0, s * 0.1, s * 0.3, t("--fx-gloss"));
};

export const PIECES: Record<Piece, (c: Ctx, s: number, t: Tok, col: string) => void> = {
  maple,
  acorn,
  coin,
  shell,
  starfish,
  daisy,
  tulip,
  candycane,
  bauble,
  oak: (c, s, t, col) => {
    c.fillStyle = col;
    c.beginPath();
    c.moveTo(-s, 0);
    for (const side of [-1, 1]) {
      for (let i = 0; i < 4; i++) {
        const x0 = side < 0 ? -s + i * s * 0.5 : s - i * s * 0.5;
        const x1 = x0 - side * s * 0.5;
        const top = s * (i === 0 || i === 3 ? 0.42 : 0.6) * side;
        c.quadraticCurveTo((x0 + x1) / 2, top * 1.5, x1, i === 3 ? 0 : top * 0.4);
      }
    }
    c.fill();
    line(c, [-s * 1.2, 0, s * 0.8, 0], t("--fx-line"), s * 0.09);
  },
  curl: (c, s, t, col) => {
    // A dry leaf that has rolled up: a lit side and a shaded underside.
    c.fillStyle = col;
    c.beginPath();
    c.moveTo(-s, s * 0.1);
    c.quadraticCurveTo(-s * 0.2, -s * 0.95, s, -s * 0.12);
    c.quadraticCurveTo(s * 0.1, s * 0.5, -s, s * 0.1);
    c.fill();
    c.fillStyle = t("--fx-line");
    c.beginPath();
    c.moveTo(-s, s * 0.1);
    c.quadraticCurveTo(0, -s * 0.1, s, -s * 0.12);
    c.quadraticCurveTo(s * 0.1, s * 0.5, -s, s * 0.1);
    c.fill();
    line(c, [-s * 1.3, s * 0.3, -s, s * 0.1], t("--fx-bark"), s * 0.12);
  },
  petal: (c, s, t, col) => {
    c.fillStyle = col;
    c.beginPath();
    c.moveTo(0, s * 0.85);
    c.bezierCurveTo(-s, s * 0.2, -s * 0.7, -s * 0.9, -s * 0.12, -s * 0.75);
    c.lineTo(0, -s * 0.5);
    c.lineTo(s * 0.12, -s * 0.75);
    c.bezierCurveTo(s * 0.7, -s * 0.9, s, s * 0.2, 0, s * 0.85);
    c.fill();
    line(c, [0, s * 0.6, 0, 0], t("--fx-gloss"), s * 0.1);
  },
  rose: (c, s, t, col) => {
    oval(c, 0, 0, s * 0.92, s * 0.66, col);
    oval(c, -s * 0.1, -s * 0.16, s * 0.6, s * 0.34, t("--fx-gloss"));
  },
  ladybird: (c, s, t) => {
    dot(c, s * 0.62, 0, s * 0.34, t("--fx-ink"));
    oval(c, 0, 0, s * 0.72, s * 0.6, t("--fx-red"));
    line(c, [-s * 0.7, 0, s * 0.6, 0], t("--fx-ink"), s * 0.1);
    for (const [x, y] of [[-0.3, -0.28], [0.18, -0.3], [-0.3, 0.28], [0.18, 0.3]]) dot(c, x * s, y * s, s * 0.12, t("--fx-ink"));
  },
  mai: (c, s, t) => flower(c, s, 5, t("--fx-mai"), t("--orange-vivid"), 0.38),
  dao: (c, s, t) => flower(c, s, 5, t("--fx-dao"), t("--fx-red"), 0.38),
  cracker: (c, s, t, col) => {
    // Torn firecracker paper.
    poly(c, [-0.8, -0.3, -0.2, -0.5, 0.1, -0.34, 0.75, -0.46, 0.6, 0.1, 0.8, 0.4, 0.1, 0.34, -0.3, 0.5, -0.7, 0.3], s, col);
    line(c, [-s * 0.4, -s * 0.1, s * 0.35, -s * 0.05], t("--fx-gloss"), s * 0.12);
  },
  heart: (c, s, t, col) => {
    heartPath(c, s * 0.9, col);
    oval(c, -s * 0.36, -s * 0.38, s * 0.18, s * 0.1, t("--fx-gloss"), -0.6);
  },
  candyheart: (c, s, t, col) => {
    heartPath(c, s, t("--fx-petal-2"));
    heartPath(c, s * 0.8, t("--fx-cream"));
    line(c, [-s * 0.3, -s * 0.05, s * 0.3, -s * 0.05], col, s * 0.12);
  },
  confetti: (c, s, t, col) => {
    c.fillStyle = col;
    c.fillRect(-s * 0.6, -s * 0.34, s * 1.2, s * 0.68);
    c.fillStyle = t("--fx-gloss");
    c.fillRect(-s * 0.6, -s * 0.34, s * 0.5, s * 0.68);
  },
  streamer: (c, s, t, col) => {
    c.strokeStyle = col;
    c.lineWidth = s * 0.26;
    c.lineCap = "round";
    c.beginPath();
    for (let i = 0; i <= 24; i++) {
      const x = -s * 1.2 + (i / 24) * s * 2.4;
      c.lineTo(x + Math.cos(i * 0.8) * s * 0.2, Math.sin(i * 0.8) * s * 0.42);
    }
    c.stroke();
  },
  star: (c, s, t) => {
    starPath(c, s, t("--fx-coin"));
    starPath(c, s * 0.62, t("--fx-gold"));
  },
  candycorn: (c, s, t) => {
    poly(c, [0, -1, 0.8, 0.8, -0.8, 0.8], s, t("--fx-mai"));
    poly(c, [0, -1, 0.56, 0.26, -0.56, 0.26], s, t("--orange-vivid"));
    poly(c, [0, -1, 0.27, -0.4, -0.27, -0.4], s, t("--fx-cream"));
  },
  pumpkin: (c, s, t) => {
    line(c, [0, -s * 0.5, s * 0.14, -s], t("--fx-stem"), s * 0.24);
    for (const x of [-0.48, 0.48]) oval(c, x * s, s * 0.1, s * 0.5, s * 0.66, t("--fx-leaf-2"));
    oval(c, 0, s * 0.1, s * 0.56, s * 0.72, t("--orange-vivid"));
    poly(c, [-0.5, -0.05, -0.18, -0.05, -0.34, -0.32], s, t("--fx-ink"));
    poly(c, [0.5, -0.05, 0.18, -0.05, 0.34, -0.32], s, t("--fx-ink"));
    poly(c, [-0.5, 0.22, -0.2, 0.34, 0, 0.24, 0.2, 0.34, 0.5, 0.22, 0.24, 0.56, -0.24, 0.56], s, t("--fx-ink"));
  },
  bone: (c, s, t) => {
    line(c, [-s * 0.6, 0, s * 0.6, 0], t("--fx-cream"), s * 0.32);
    for (const x of [-0.7, 0.7]) for (const y of [-0.22, 0.22]) dot(c, x * s, y * s, s * 0.26, t("--fx-cream"));
  },
  osmanthus: (c, s, t, col) => flower(c, s * 0.7, 4, col, t("--orange-vivid"), 0.42),
  mooncake: (c, s, t) => {
    flower(c, s * 1.02, 8, t("--fx-leaf-1"), t("--fx-leaf-1"), 0.42);
    dot(c, 0, 0, s * 0.72, t("--fx-leaf-1"));
    c.strokeStyle = t("--fx-gold");
    c.lineWidth = s * 0.1;
    c.beginPath();
    c.arc(0, 0, s * 0.55, 0, TAU);
    c.stroke();
    line(c, [-s * 0.26, 0, s * 0.26, 0], t("--fx-gold"), s * 0.12);
    line(c, [0, -s * 0.26, 0, s * 0.26], t("--fx-gold"), s * 0.12);
  },
  twig: (c, s, t) => {
    line(c, [-s * 1.2, s * 0.2, s * 1.2, -s * 0.25], t("--fx-bark"), s * 0.13);
    for (let i = 0; i < 7; i++) {
      const x = -s + i * s * 0.34;
      const y = s * 0.17 - i * s * 0.062;
      line(c, [x, y, x + s * 0.3, y - s * 0.55], t("--fx-stem"), s * 0.11);
      line(c, [x, y, x + s * 0.42, y + s * 0.36], t("--fx-stem"), s * 0.11);
    }
  },
  pinecone: (c, s, t) => {
    oval(c, 0, 0, s * 0.62, s * 0.92, t("--fx-bark"));
    for (let r = 0; r < 4; r++)
      for (let i = -1; i <= 1; i++) oval(c, i * s * 0.34 + (r % 2 ? s * 0.16 : 0), -s * 0.52 + r * s * 0.36, s * 0.18, s * 0.13, t("--fx-leaf-3"));
  },
};

/** Pieces that hang from a thread; 0,0 is where the thread ends. `flap` runs with time. */
export const HANGINGS: Record<Hanging, (c: Ctx, s: number, t: Tok, col: string, flap: number) => void> = {
  icicle: (c, s, t) => {
    const g = c.createLinearGradient(0, 0, 0, s * 3);
    g.addColorStop(0, t("--fx-white"));
    g.addColorStop(1, t("--fx-snow"));
    c.fillStyle = g;
    c.beginPath();
    c.moveTo(-s * 0.55, -1);
    c.quadraticCurveTo(-s * 0.22, s * 1.2, 0, s * 3);
    c.quadraticCurveTo(s * 0.26, s * 1.1, s * 0.55, -1);
    c.fill();
    line(c, [-s * 0.16, s * 0.3, -s * 0.03, s * 1.7], t("--fx-white"), s * 0.14);
  },
  bauble: (c, s, t, col) => (c.translate(0, s), bauble(c, s, t, col)),
  candycane: (c, s, t) => (c.translate(0, s * 0.8), candycane(c, s, t)),
  bell: (c, s, t) => {
    dot(c, 0, s * 1.55, s * 0.24, t("--fx-bark"));
    c.fillStyle = t("--fx-coin");
    c.beginPath();
    c.moveTo(-s * 0.95, s * 1.45);
    c.quadraticCurveTo(-s * 0.6, s * 1.1, -s * 0.55, s * 0.55);
    c.quadraticCurveTo(-s * 0.5, 0, 0, 0);
    c.quadraticCurveTo(s * 0.5, 0, s * 0.55, s * 0.55);
    c.quadraticCurveTo(s * 0.6, s * 1.1, s * 0.95, s * 1.45);
    c.fill();
    line(c, [-s * 0.28, s * 0.45, -s * 0.34, s * 1.05], t("--fx-white"), s * 0.14);
  },
  lantern: (c, s, t) => {
    c.fillStyle = t("--fx-coin");
    c.fillRect(-s * 0.45, 0, s * 0.9, s * 0.24);
    c.fillRect(-s * 0.45, s * 1.62, s * 0.9, s * 0.24);
    for (const x of [-0.28, 0, 0.28]) line(c, [x * s, s * 1.9, x * s * 1.3, s * 2.7], t("--fx-coin"), s * 0.12);
    oval(c, 0, s * 0.93, s * 1.05, s * 0.76, t("--fx-red"));
    for (const k of [0.35, 0.72]) {
      c.strokeStyle = t("--fx-gold");
      c.lineWidth = s * 0.08;
      c.beginPath();
      c.ellipse(0, s * 0.93, s * k, s * 0.76, 0, 0, TAU);
      c.stroke();
    }
  },
  envelope: (c, s, t) => {
    c.fillStyle = t("--fx-red");
    c.fillRect(-s * 0.72, 0, s * 1.44, s * 2.1);
    poly(c, [-0.72, 0, 0.72, 0, 0, 0.75], s, t("--rose-vivid"));
    dot(c, 0, s * 1.05, s * 0.42, t("--fx-coin"));
    line(c, [-s * 0.18, s * 1.05, s * 0.18, s * 1.05], t("--fx-red"), s * 0.12);
    line(c, [0, s * 0.87, 0, s * 1.23], t("--fx-red"), s * 0.12);
  },
  coin: (c, s, t) => (c.translate(0, s * 0.8), coin(c, s, t)),
  starlantern: (c, s, t) => {
    c.translate(0, s * 1.2);
    c.strokeStyle = t("--fx-coin");
    c.lineWidth = s * 0.12;
    c.beginPath();
    c.arc(0, 0, s * 1.16, 0, TAU);
    c.stroke();
    starPath(c, s * 1.12, t("--fx-red"));
    starPath(c, s * 0.62, t("--fx-mai"));
    for (const x of [-0.5, 0.5]) line(c, [x * s, s * 1.06, x * s * 1.1, s * 2], t("--fx-coin"), s * 0.12);
  },
  spider: (c, s, t) => {
    for (const side of [-1, 1])
      for (let i = 0; i < 4; i++) line(c, [0, s * 0.6, side * s * 0.95, s * (0.05 + i * 0.32), side * s * 1.25, s * (0.5 + i * 0.36)], t("--fx-bat"), s * 0.12);
    dot(c, 0, s * 0.95, s * 0.58, t("--fx-bat"));
    dot(c, 0, s * 0.35, s * 0.36, t("--fx-bat"));
    for (const x of [-0.14, 0.14]) dot(c, x * s, s * 0.3, s * 0.09, t("--fx-gold"));
  },
  bat: (c, s, t, _col, flap) => {
    const f = 0.75 + 0.25 * Math.sin(flap * 3);
    c.translate(0, s * 0.9);
    for (const side of [-1, 1]) {
      c.save();
      c.scale(side * f, 1);
      poly(c, [0, -0.35, 0.6, -0.6, 1.5, -0.15, 1.2, 0.1, 1.12, 0.42, 0.8, 0.15, 0.55, 0.5, 0.3, 0.2, 0, 0.45], s, t("--fx-bat"));
      c.restore();
    }
    oval(c, 0, 0, s * 0.32, s * 0.55, t("--fx-bat"));
    poly(c, [-0.3, -0.3, -0.24, -0.82, 0, -0.46, 0.24, -0.82, 0.3, -0.3], s, t("--fx-bat"));
    for (const x of [-0.12, 0.12]) dot(c, x * s, -s * 0.24, s * 0.07, t("--fx-gold"));
  },
  ghost: (c, s, t) => {
    c.fillStyle = t("--fx-cream");
    c.strokeStyle = t("--fx-bat");
    c.lineWidth = s * 0.07;
    c.beginPath();
    c.moveTo(-s * 0.72, s * 1.9);
    c.lineTo(-s * 0.72, s * 0.7);
    c.arc(0, s * 0.7, s * 0.72, Math.PI, 0);
    c.lineTo(s * 0.72, s * 1.9);
    for (const x of [0.36, 0, -0.36, -0.72]) c.quadraticCurveTo((x + 0.18) * s, s * 1.5, x * s, s * 1.9);
    c.fill();
    c.stroke();
    for (const x of [-0.24, 0.24]) oval(c, x * s, s * 0.7, s * 0.1, s * 0.15, t("--fx-ink"));
    oval(c, 0, s * 1.08, s * 0.13, s * 0.18, t("--fx-ink"));
  },
  maple: (c, s, t, col) => (c.translate(0, s), c.rotate(Math.PI), maple(c, s, t, col)),
  acorn: (c, s, t) => (c.translate(0, s), acorn(c, s, t)),
  daisy: (c, s, t) => (c.translate(0, s), daisy(c, s, t)),
  butterfly: (c, s, t, col, flap) => {
    const f = 0.55 + 0.45 * Math.abs(Math.sin(flap * 1.6));
    c.translate(0, s);
    for (const side of [-1, 1]) {
      c.save();
      c.scale(side * f, 1);
      oval(c, s * 0.62, -s * 0.36, s * 0.62, s * 0.5, col, -0.5);
      oval(c, s * 0.5, s * 0.4, s * 0.42, s * 0.36, t("--violet-vivid"), 0.5);
      dot(c, s * 0.7, -s * 0.4, s * 0.18, t("--fx-gold"));
      c.restore();
    }
    line(c, [0, -s * 0.6, 0, s * 0.6], t("--fx-ink"), s * 0.18);
  },
  tulip: (c, s, t, col) => (c.translate(0, s), c.rotate(Math.PI), tulip(c, s, t, col)),
  heart: (c, s, t, col) => (c.translate(0, s * 0.6), PIECES.heart(c, s, t, col)),
  shell: (c, s, t, col) => (c.translate(0, s * 0.8), shell(c, s, t, col)),
  starfish: (c, s, t, col) => (c.translate(0, s), starfish(c, s, t, col)),
  star: (c, s, t) => (c.translate(0, s), PIECES.star(c, s, t, "")),
  discoball: (c, s, t) => {
    c.translate(0, s);
    dot(c, 0, 0, s, t("--fx-steel"));
    c.save();
    c.beginPath();
    c.arc(0, 0, s, 0, TAU);
    c.clip();
    const cols = ["--fx-white", "--blue-vivid", "--fx-petal", "--fx-steel", "--violet-vivid"];
    for (let y = -3; y < 3; y++)
      for (let x = -3; x < 3; x++) {
        c.fillStyle = t(cols[(x * 7 + y * 3 + 40) % cols.length]);
        c.globalAlpha = 0.75;
        c.fillRect((x * s) / 3 + 0.5, (y * s) / 3 + 0.5, s / 3 - 1, s / 3 - 1);
      }
    c.restore();
  },
};

/** The tool that follows the pointer while sweeping; its working edge is at 0,0. */
export function drawTool(c: Ctx, tool: "shovel" | "broom", t: Tok) {
  line(c, [0, -14, 0, -52], t("--fx-bark"), 4.5);
  if (tool === "shovel") {
    line(c, [-7, -53, 7, -53], t("--fx-bark"), 4.5);
    c.fillStyle = t("--fx-steel");
    c.strokeStyle = t("--fx-line");
    c.lineWidth = 1;
    c.beginPath();
    c.moveTo(-12, -18);
    c.lineTo(12, -18);
    c.lineTo(13, 2);
    c.quadraticCurveTo(0, 9, -13, 2);
    c.closePath();
    c.fill();
    c.stroke();
    line(c, [-6, -12, -6, -2], t("--fx-white"), 2);
  } else {
    poly(c, [-5, -20, 5, -20, 15, 5, 5, 3, 0, 6, -6, 3, -15, 5], 1, t("--fx-coin"));
    for (const x of [-9, -4, 1, 6]) line(c, [x * 0.35, -16, x, 2], t("--fx-bark"), 1);
    line(c, [-6, -17, 6, -17], t("--fx-red"), 3);
  }
}

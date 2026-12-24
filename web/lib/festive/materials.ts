import type { ThemeId } from "@/lib/domain/season";

/**
 * What each theme covers the interface with: a powder (snow, sand) that forms drifts, loose
 * pieces that lie on top of components, and pieces that hang from them. Pure data.
 */

export type Piece =
  | "oak" | "maple" | "curl" | "acorn"
  | "petal" | "rose" | "daisy" | "ladybird" | "tulip"
  | "mai" | "dao" | "cracker" | "coin"
  | "heart" | "candyheart"
  | "confetti" | "streamer" | "star"
  | "candycorn" | "pumpkin" | "bone"
  | "osmanthus" | "mooncake"
  | "starfish" | "shell"
  | "twig" | "pinecone" | "candycane" | "bauble";

export type Hanging =
  | "icicle" | "bauble" | "candycane" | "bell"
  | "lantern" | "envelope" | "coin" | "starlantern"
  | "spider" | "bat" | "ghost"
  | "maple" | "acorn"
  | "daisy" | "butterfly" | "tulip" | "heart"
  | "shell" | "starfish" | "star" | "discoball";

export type Veil = "frost" | "cobweb" | "mist";

export interface Material {
  powder?: "snow" | "sand";
  /** Loose pieces; repeat a kind to make it more common. */
  pieces: Piece[];
  /** Colour tokens a piece may take (pieces with fixed colours ignore it). */
  tints: string[];
  hanging: Hanging[];
  /** What clouds a large panel until it is wiped. */
  veil?: Veil;
  tool: "shovel" | "broom";
}

export const MATERIAL: Record<ThemeId, Material> = {
  winter: { powder: "snow", pieces: ["twig", "pinecone"], tints: ["--fx-bark"], hanging: ["icicle"], veil: "frost", tool: "shovel" },
  christmas: { powder: "snow", pieces: ["candycane", "bauble", "twig"], tints: ["--rose-vivid", "--fx-gold", "--green-vivid"], hanging: ["bauble", "candycane", "bell", "bauble"], veil: "frost", tool: "shovel" },
  summer: { powder: "sand", pieces: ["starfish", "shell"], tints: ["--orange-vivid", "--fx-petal", "--fx-cream"], hanging: ["shell", "starfish", "shell"], tool: "shovel" },
  autumn: { pieces: ["oak", "curl", "maple", "curl", "oak", "maple", "acorn"], tints: ["--fx-leaf-1", "--fx-leaf-2", "--fx-leaf-3", "--fx-bark"], hanging: ["maple", "acorn", "maple"], veil: "mist", tool: "broom" },
  spring: { pieces: ["petal", "petal", "petal", "daisy", "petal", "dao", "ladybird"], tints: ["--fx-petal", "--fx-petal-2"], hanging: ["butterfly", "daisy", "butterfly"], veil: "mist", tool: "broom" },
  tet: { pieces: ["cracker", "cracker", "mai", "cracker", "dao", "cracker", "coin"], tints: ["--fx-red", "--rose-vivid", "--fx-red"], hanging: ["lantern", "envelope", "coin", "lantern"], tool: "broom" },
  newyear: { pieces: ["confetti", "confetti", "streamer", "confetti", "star"], tints: ["--rose-vivid", "--amber-vivid", "--blue-vivid", "--green-vivid", "--violet-vivid"], hanging: ["star", "discoball", "star"], tool: "broom" },
  valentine: { pieces: ["heart", "rose", "candyheart", "heart", "rose"], tints: ["--fx-heart", "--fx-petal-2", "--fx-petal"], hanging: ["heart"], tool: "broom" },
  womensday: { pieces: ["rose", "rose", "daisy", "tulip", "rose"], tints: ["--fx-heart", "--fx-petal-2", "--fx-petal", "--violet-vivid"], hanging: ["tulip", "daisy", "butterfly"], tool: "broom" },
  midautumn: { pieces: ["osmanthus", "osmanthus", "osmanthus", "mooncake", "osmanthus", "star"], tints: ["--fx-mai", "--fx-gold"], hanging: ["starlantern", "lantern"], veil: "mist", tool: "broom" },
  halloween: { pieces: ["candycorn", "curl", "pumpkin", "candycorn", "curl", "bone"], tints: ["--fx-bark", "--fx-leaf-2", "--fx-leaf-3"], hanging: ["spider", "bat", "ghost"], veil: "cobweb", tool: "broom" },
};

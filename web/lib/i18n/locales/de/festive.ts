import type { Modules } from "../../dict";

const messages: Modules["festive"] = {
  festive: {
    sweepHint: {
      winter: "Ziehen, um Schnee zu schaufeln", christmas: "Ziehen, um Schnee zu schaufeln", summer: "Ziehen, um im Sand zu graben",
      autumn: "Ziehen, um das Laub zu fegen", spring: "Ziehen, um die Blütenblätter zu fegen", tet: "Ziehen, um das Böllerpapier zu fegen",
      newyear: "Ziehen, um das Konfetti zu fegen", valentine: "Ziehen, um die Herzen zu fegen", womensday: "Ziehen, um die Blütenblätter zu fegen",
      midautumn: "Ziehen, um die Blüten zu fegen", halloween: "Ziehen, um die Süßigkeiten zu fegen",
    },
    settings: "Effekte & Musik",
    localNote: "Diese Einstellungen werden nur in diesem Browser gespeichert.",
    effects: "Saisonale Effekte",
    effectsLabel: "Saisonale Effekte anzeigen",
    today: (name: string) => `Heutiges Thema: ${name}`,
    density: "Anzahl der Partikel",
    densities: { low: "Wenige", medium: "Einige", high: "Viele", max: "Sehr viele" },
    reducedMotion: "Ihr Gerät wünscht reduzierte Bewegung, daher sind Partikel ausgeschaltet; Illustrationen werden weiterhin angezeigt.",
    music: "Hintergrundmusik",
    musicLabel: "Hintergrundmusik abspielen",
    volume: "Lautstärke",
    playlist: "Playlist zu diesem Thema",
    recording: "Aufnahme",
    source: "Quelle",
    synthNote: "Im Browser synthetisiert",
    themeName: {
      newyear: "Neujahr", tet: "Mondneujahr", valentine: "Valentinstag", womensday: "Frauentag",
      midautumn: "Mittherbstfest", halloween: "Halloween", christmas: "Weihnachten",
      spring: "Frühling", summer: "Sommer", autumn: "Herbst", winter: "Winter",
    },
    musicOn: "Hintergrundmusik abspielen",
    musicPlay: "Musik abspielen",
    musicPlaying: "Wird abgespielt",
    musicOff: "Hintergrundmusik stoppen",
    nowPlaying: (title: string, composer: string) => `Es läuft: ${title} – ${composer}`,
    greeting: {
      newyear: "Frohes neues Jahr",
      tet: "Frohes Mondneujahr",
      valentine: "Alles Liebe zum Valentinstag",
      womensday: "Alles Gute zum Internationalen Frauentag",
      midautumn: "Frohes Mittherbstfest",
      halloween: "Happy Halloween",
      christmas: "Frohe Weihnachten",
    },
  },
};
export default messages;

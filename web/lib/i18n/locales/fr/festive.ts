import type { Modules } from "../../dict";

const messages: Modules["festive"] = {
  festive: {
    sweepHint: {
      winter: "Glissez pour déblayer la neige", christmas: "Glissez pour déblayer la neige", summer: "Glissez pour creuser le sable",
      autumn: "Glissez pour balayer les feuilles", spring: "Glissez pour balayer les pétales", tet: "Glissez pour balayer les papiers de pétards",
      newyear: "Glissez pour balayer les confettis", valentine: "Glissez pour balayer les cœurs", womensday: "Glissez pour balayer les pétales",
      midautumn: "Glissez pour balayer les fleurs", halloween: "Glissez pour balayer les bonbons",
    },
    settings: "Effets et musique",
    localNote: "Ces réglages sont enregistrés dans ce navigateur uniquement.",
    effects: "Effets saisonniers",
    effectsLabel: "Afficher les effets saisonniers",
    today: (name: string) => `Thème du jour : ${name}`,
    density: "Nombre de particules",
    densities: { low: "Peu", medium: "Modéré", high: "Beaucoup", max: "Maximum" },
    reducedMotion: "Votre appareil demande de réduire les animations : les particules sont désactivées, les illustrations restent affichées.",
    music: "Musique de fond",
    musicLabel: "Jouer la musique de fond",
    volume: "Volume",
    playlist: "Playlist de ce thème",
    recording: "Enregistrement",
    source: "source",
    synthNote: "Synthétisé dans le navigateur",
    themeName: {
      newyear: "Nouvel An", tet: "Têt (Nouvel An lunaire)", valentine: "Saint-Valentin", womensday: "Journée des femmes",
      midautumn: "Mi-automne", halloween: "Halloween", christmas: "Noël",
      spring: "Printemps", summer: "Été", autumn: "Automne", winter: "Hiver",
    },
    musicOn: "Jouer la musique de fond",
    musicPlay: "Jouer la musique",
    musicPlaying: "Lecture en cours",
    musicOff: "Arrêter la musique de fond",
    nowPlaying: (title: string, composer: string) => `En cours de lecture : ${title} — ${composer}`,
    greeting: {
      newyear: "Bonne année",
      tet: "Bonne année lunaire",
      valentine: "Joyeuse Saint-Valentin",
      womensday: "Bonne Journée internationale des femmes",
      midautumn: "Joyeuse fête de la Mi-automne",
      halloween: "Joyeux Halloween",
      christmas: "Joyeux Noël",
    },
  },
};
export default messages;

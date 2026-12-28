import type { Modules } from "../../dict";

const messages: Modules["festive"] = {
  festive: {
    sweepHint: {
      winter: "Arrastra para palear la nieve", christmas: "Arrastra para palear la nieve", summer: "Arrastra para cavar en la arena",
      autumn: "Arrastra para barrer las hojas", spring: "Arrastra para barrer los pétalos", tet: "Arrastra para barrer el papel de los petardos",
      newyear: "Arrastra para barrer el confeti", valentine: "Arrastra para barrer los corazones", womensday: "Arrastra para barrer los pétalos",
      midautumn: "Arrastra para barrer las flores", halloween: "Arrastra para barrer los caramelos",
    },
    settings: "Efectos y música",
    localNote: "Esta configuración se guarda solo en este navegador.",
    effects: "Efectos de temporada",
    effectsLabel: "Mostrar efectos de temporada",
    today: (name: string) => `Tema de hoy: ${name}`,
    density: "Cantidad de partículas",
    densities: { low: "Pocas", medium: "Algunas", high: "Muchas", max: "Muchísimas" },
    reducedMotion: "Tu dispositivo pide reducir el movimiento, así que las partículas están desactivadas; las ilustraciones se siguen mostrando.",
    music: "Música de fondo",
    musicLabel: "Reproducir música de fondo",
    volume: "Volumen",
    playlist: "Lista de reproducción de este tema",
    recording: "Grabación",
    source: "fuente",
    synthNote: "Sintetizada en el navegador",
    themeName: {
      newyear: "Año Nuevo", tet: "Año Nuevo Lunar", valentine: "San Valentín", womensday: "Día de la Mujer",
      midautumn: "Medio Otoño", halloween: "Halloween", christmas: "Navidad",
      spring: "Primavera", summer: "Verano", autumn: "Otoño", winter: "Invierno",
    },
    musicOn: "Reproducir música de fondo",
    musicPlay: "Reproducir música",
    musicPlaying: "Reproduciendo",
    musicOff: "Detener música de fondo",
    nowPlaying: (title: string, composer: string) => `Sonando: ${title} — ${composer}`,
    greeting: {
      newyear: "Feliz Año Nuevo",
      tet: "Feliz Año Nuevo Lunar",
      valentine: "Feliz Día de San Valentín",
      womensday: "Feliz Día Internacional de la Mujer",
      midautumn: "Feliz Festival del Medio Otoño",
      halloween: "Feliz Halloween",
      christmas: "Feliz Navidad",
    },
  },
};
export default messages;

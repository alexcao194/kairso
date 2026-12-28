import type { Modules } from "../../dict";

const messages: Modules["festive"] = {
  festive: {
    sweepHint: {
      winter: "Arraste para remover a neve", christmas: "Arraste para remover a neve", summer: "Arraste para cavar a areia",
      autumn: "Arraste para varrer as folhas", spring: "Arraste para varrer as pétalas", tet: "Arraste para varrer os papéis dos fogos",
      newyear: "Arraste para varrer os confetes", valentine: "Arraste para varrer os corações", womensday: "Arraste para varrer as pétalas",
      midautumn: "Arraste para varrer as flores", halloween: "Arraste para varrer os doces",
    },
    settings: "Efeitos e música",
    localNote: "Estas configurações são salvas somente neste navegador.",
    effects: "Efeitos sazonais",
    effectsLabel: "Mostrar efeitos sazonais",
    today: (name: string) => `Tema de hoje: ${name}`,
    density: "Quantidade de partículas",
    densities: { low: "Poucas", medium: "Algumas", high: "Muitas", max: "Máximo" },
    reducedMotion: "Seu dispositivo está com redução de movimento ativada, então as partículas ficam desativadas; as ilustrações continuam visíveis.",
    music: "Música de fundo",
    musicLabel: "Tocar música de fundo",
    volume: "Volume",
    playlist: "Playlist deste tema",
    recording: "Gravação",
    source: "fonte",
    synthNote: "Sintetizada no navegador",
    themeName: {
      newyear: "Ano-Novo", tet: "Ano-Novo Lunar", valentine: "Dia de São Valentim", womensday: "Dia da Mulher",
      midautumn: "Festival do Meio do Outono", halloween: "Halloween", christmas: "Natal",
      spring: "Primavera", summer: "Verão", autumn: "Outono", winter: "Inverno",
    },
    musicOn: "Tocar música de fundo",
    musicPlay: "Tocar música",
    musicPlaying: "Tocando",
    musicOff: "Parar música de fundo",
    nowPlaying: (title: string, composer: string) => `Tocando agora: ${title} — ${composer}`,
    greeting: {
      newyear: "Feliz Ano-Novo",
      tet: "Feliz Ano-Novo Lunar",
      valentine: "Feliz Dia de São Valentim",
      womensday: "Feliz Dia Internacional da Mulher",
      midautumn: "Feliz Festival do Meio do Outono",
      halloween: "Feliz Halloween",
      christmas: "Feliz Natal",
    },
  },
};
export default messages;

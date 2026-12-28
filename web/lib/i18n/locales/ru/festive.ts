import type { Modules } from "../../dict";

const messages: Modules["festive"] = {
  festive: {
    sweepHint: {
      winter: "Потяните, чтобы убрать снег", christmas: "Потяните, чтобы убрать снег", summer: "Потяните, чтобы копать песок",
      autumn: "Потяните, чтобы смести листья", spring: "Потяните, чтобы смести лепестки", tet: "Потяните, чтобы смести обрывки петард",
      newyear: "Потяните, чтобы смести конфетти", valentine: "Потяните, чтобы смести сердечки", womensday: "Потяните, чтобы смести лепестки",
      midautumn: "Потяните, чтобы смести цветы османтуса", halloween: "Потяните, чтобы смести конфеты",
    },
    settings: "Эффекты и музыка",
    localNote: "Эти настройки сохраняются только в этом браузере.",
    effects: "Сезонные эффекты",
    effectsLabel: "Показывать сезонные эффекты",
    today: (name: string) => `Тема дня: ${name}`,
    density: "Количество частиц",
    densities: { low: "Мало", medium: "Средне", high: "Много", max: "Очень много" },
    reducedMotion: "На вашем устройстве включено уменьшение движения, поэтому частицы отключены; иллюстрации остаются.",
    music: "Фоновая музыка",
    musicLabel: "Включить фоновую музыку",
    volume: "Громкость",
    playlist: "Плейлист этой темы",
    recording: "Запись",
    source: "источник",
    synthNote: "Синтезируется в браузере",
    themeName: {
      newyear: "Новый год", tet: "Лунный Новый год (Тет)", valentine: "День святого Валентина", womensday: "Международный женский день",
      midautumn: "Праздник середины осени", halloween: "Хеллоуин", christmas: "Рождество",
      spring: "Весна", summer: "Лето", autumn: "Осень", winter: "Зима",
    },
    musicOn: "Включить фоновую музыку",
    musicPlay: "Включить музыку",
    musicPlaying: "Играет",
    musicOff: "Выключить фоновую музыку",
    nowPlaying: (title: string, composer: string) => `Сейчас играет: ${title} — ${composer}`,
    greeting: {
      newyear: "С Новым годом!",
      tet: "С Лунным Новым годом! Мира и процветания",
      valentine: "С Днём святого Валентина!",
      womensday: "С Международным женским днём 8 Марта!",
      midautumn: "С праздником середины осени!",
      halloween: "Счастливого Хеллоуина!",
      christmas: "Счастливого Рождества!",
    },
  },
};
export default messages;

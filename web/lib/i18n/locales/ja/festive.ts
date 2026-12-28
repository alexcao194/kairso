import type { Modules } from "../../dict";

const messages: Modules["festive"] = {
  festive: {
    sweepHint: {
      winter: "ドラッグして雪かき", christmas: "ドラッグして雪かき", summer: "ドラッグして砂を掘る",
      autumn: "ドラッグして落ち葉を掃く", spring: "ドラッグして花びらを掃く", tet: "ドラッグして爆竹の紙くずを掃く",
      newyear: "ドラッグして紙吹雪を掃く", valentine: "ドラッグしてハートを掃く", womensday: "ドラッグして花びらを掃く",
      midautumn: "ドラッグして金木犀の花を掃く", halloween: "ドラッグしてお菓子を掃く",
    },
    settings: "エフェクト・BGM",
    localNote: "これらの設定はこのブラウザにのみ保存されます。",
    effects: "季節のエフェクト",
    effectsLabel: "季節のエフェクトを表示",
    today: (name: string) => `今日のテーマ：${name}`,
    density: "粒子の量",
    densities: { low: "少なめ", medium: "普通", high: "多め", max: "とても多い" },
    reducedMotion: "お使いの端末で視差効果の軽減がオンのため、粒子は表示されません。イラストは表示されます。",
    music: "BGM",
    musicLabel: "BGMを再生",
    volume: "音量",
    playlist: "このテーマのプレイリスト",
    recording: "録音",
    source: "出典",
    synthNote: "ブラウザ内で合成した音楽",
    themeName: {
      newyear: "新年", tet: "テト（旧正月）", valentine: "バレンタインデー", womensday: "国際女性デー",
      midautumn: "中秋節", halloween: "ハロウィン", christmas: "クリスマス",
      spring: "春", summer: "夏", autumn: "秋", winter: "冬",
    },
    musicOn: "BGMをオンにする",
    musicPlay: "音楽を再生",
    musicPlaying: "再生中",
    musicOff: "BGMをオフにする",
    nowPlaying: (title: string, composer: string) => `再生中：${title} — ${composer}`,
    greeting: {
      newyear: "新年あけましておめでとうございます",
      tet: "テト（旧正月）おめでとうございます",
      valentine: "ハッピーバレンタイン",
      womensday: "国際女性デーおめでとうございます",
      midautumn: "楽しい中秋節を",
      halloween: "ハッピーハロウィン",
      christmas: "メリークリスマス",
    },
  },
};
export default messages;

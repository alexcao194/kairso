import type { Modules } from "../../dict";

const messages: Modules["festive"] = {
  festive: {
    sweepHint: {
      winter: "끌어서 눈을 치우세요", christmas: "끌어서 눈을 치우세요", summer: "끌어서 모래를 파세요",
      autumn: "끌어서 낙엽을 쓸어 내세요", spring: "끌어서 꽃잎을 쓸어 내세요", tet: "끌어서 폭죽 종이를 쓸어 내세요",
      newyear: "끌어서 색종이를 쓸어 내세요", valentine: "끌어서 하트를 쓸어 내세요", womensday: "끌어서 꽃잎을 쓸어 내세요",
      midautumn: "끌어서 꽃을 쓸어 내세요", halloween: "끌어서 사탕을 쓸어 내세요",
    },
    settings: "효과 및 음악",
    localNote: "이 설정은 이 브라우저에만 저장됩니다.",
    effects: "계절 효과",
    effectsLabel: "계절 효과 표시",
    today: (name: string) => `오늘의 테마: ${name}`,
    density: "입자 수",
    densities: { low: "적음", medium: "보통", high: "많음", max: "매우 많음" },
    reducedMotion: "기기에서 동작 줄이기가 설정되어 있어 입자는 꺼져 있으며 일러스트는 계속 표시됩니다.",
    music: "배경 음악",
    musicLabel: "배경 음악 재생",
    volume: "음량",
    playlist: "이 테마의 재생 목록",
    recording: "녹음",
    source: "출처",
    synthNote: "브라우저에서 합성",
    themeName: {
      newyear: "새해", tet: "설날", valentine: "밸런타인데이", womensday: "여성의 날",
      midautumn: "추석", halloween: "핼러윈", christmas: "크리스마스",
      spring: "봄", summer: "여름", autumn: "가을", winter: "겨울",
    },
    musicOn: "배경 음악 재생",
    musicPlay: "음악 재생",
    musicPlaying: "재생 중",
    musicOff: "배경 음악 끄기",
    nowPlaying: (title: string, composer: string) => `재생 중: ${title} — ${composer}`,
    greeting: {
      newyear: "새해 복 많이 받으세요",
      tet: "즐거운 설날 보내세요",
      valentine: "행복한 밸런타인데이 보내세요",
      womensday: "세계 여성의 날을 축하합니다",
      midautumn: "즐거운 추석 보내세요",
      halloween: "즐거운 핼러윈 보내세요",
      christmas: "메리 크리스마스",
    },
  },
};
export default messages;

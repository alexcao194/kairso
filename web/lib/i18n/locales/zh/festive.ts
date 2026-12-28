import type { Modules } from "../../dict";

const messages: Modules["festive"] = {
  festive: {
    sweepHint: {
      winter: "拖动即可铲雪", christmas: "拖动即可铲雪", summer: "拖动即可挖沙",
      autumn: "拖动即可扫落叶", spring: "拖动即可扫花瓣", tet: "拖动即可扫鞭炮纸屑",
      newyear: "拖动即可扫彩纸", valentine: "拖动即可扫爱心", womensday: "拖动即可扫花瓣",
      midautumn: "拖动即可扫落花", halloween: "拖动即可扫糖果",
    },
    settings: "特效与音乐",
    localNote: "这些设置仅保存在此浏览器中。",
    effects: "节日与季节特效",
    effectsLabel: "显示节日与季节特效",
    today: (name: string) => `今日主题：${name}`,
    density: "粒子数量",
    densities: { low: "少量", medium: "适中", high: "较多", max: "大量" },
    reducedMotion: "您的设备设置了减少动态效果，因此粒子已关闭；插画仍会显示。",
    music: "背景音乐",
    musicLabel: "播放背景音乐",
    volume: "音量",
    playlist: "此主题的播放列表",
    recording: "录音",
    source: "来源",
    synthNote: "由浏览器合成",
    themeName: {
      newyear: "元旦", tet: "春节", valentine: "情人节", womensday: "妇女节",
      midautumn: "中秋节", halloween: "万圣节", christmas: "圣诞节",
      spring: "春季", summer: "夏季", autumn: "秋季", winter: "冬季",
    },
    musicOn: "播放背景音乐",
    musicPlay: "播放音乐",
    musicPlaying: "播放中",
    musicOff: "停止背景音乐",
    nowPlaying: (title: string, composer: string) => `正在播放：${title} — ${composer}`,
    greeting: {
      newyear: "新年快乐",
      tet: "春节快乐",
      valentine: "情人节快乐",
      womensday: "国际妇女节快乐",
      midautumn: "中秋节快乐",
      halloween: "万圣节快乐",
      christmas: "圣诞快乐",
    },
  },
};
export default messages;

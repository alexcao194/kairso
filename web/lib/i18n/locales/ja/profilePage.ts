import type { Modules } from "../../dict";

const messages: Modules["profilePage"] = {
  profilePage: {
    title: "プロフィール",
    pay: "給与と銀行口座",
    viewOf: (n: string) => `${n}さんのプロフィールを表示`,
    info: "個人情報",
    menu: "アカウントと設定",
    notFound: "メンバーが見つかりません",
    notFoundDesc: "この人は現在のワークスペースに所属していません。",
    copyAccount: (n: string) => `口座番号 ${n} をコピー`,
    accountCopied: "口座番号をコピーしました",
    push: "プッシュ通知",
  },
};

export default messages;

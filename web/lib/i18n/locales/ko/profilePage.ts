import type { Modules } from "../../dict";

const messages: Modules["profilePage"] = {
  profilePage: {
    title: "프로필",
    pay: "급여 및 계좌",
    viewOf: (n: string) => `${n}님의 프로필 보기`,
    info: "개인 정보",
    menu: "계정 및 설정",
    notFound: "멤버를 찾을 수 없습니다",
    notFoundDesc: "이 사람은 현재 워크스페이스에 속해 있지 않습니다.",
    copyAccount: (n: string) => `계좌번호 ${n} 복사`,
    accountCopied: "계좌번호를 복사했습니다",
    push: "푸시 알림",
  },
};

export default messages;

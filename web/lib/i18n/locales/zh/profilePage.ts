import type { Modules } from "../../dict";

const messages: Modules["profilePage"] = {
  profilePage: {
    title: "个人资料",
    pay: "工资与银行账户",
    viewOf: (n: string) => `查看${n}的个人资料`,
    info: "个人信息",
    menu: "账户与设置",
    notFound: "找不到该成员",
    notFoundDesc: "此人不在当前工作区中。",
    copyAccount: (n: string) => `复制账号 ${n}`,
    accountCopied: "账号已复制",
    push: "推送通知",
  },
};

export default messages;

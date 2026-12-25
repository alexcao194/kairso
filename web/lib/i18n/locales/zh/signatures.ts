import type { Modules } from "../../dict";

const messages: Modules["signatures"] = {
  docSign: {
    title: "签字",
    printHint: "（签字并注明姓名）",
    preparer: "编制人",
    controller: "审核人",
    unsigned: "未签字",
    sign: "签字",
    unsign: "移除签字",
    signedOk: "已签字",
    unsignedOk: "签字已移除",
    unsignConfirm: "移除此签字？",
    unsignDesc: "文档将失去该角色的姓名和日期签章。您稍后可以重新签字。",
    signedOn: (date: string) => `签字日期 ${date}`,
    quoteHint: "编制人的姓名和日期签章会打印在 PDF 末尾。",
    onlyRecorder: "只有记录人（创建者或列出的记录人）可以签字。",
    onlyHolder: "只有工作区所有者可以签字。",
    onlyManager: "您无权以此角色签字。",
  },
};
export default messages;

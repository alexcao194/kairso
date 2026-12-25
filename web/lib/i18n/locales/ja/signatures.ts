import type { Modules } from "../../dict";

const messages: Modules["signatures"] = {
  docSign: {
    title: "署名",
    printHint: "（署名・氏名）",
    preparer: "作成者",
    controller: "確認者",
    unsigned: "未署名",
    sign: "署名する",
    unsign: "署名を取り消す",
    signedOk: "署名しました",
    unsignedOk: "署名を取り消しました",
    unsignConfirm: "この署名を取り消しますか？",
    unsignDesc: "文書からこの役割の氏名と日付の印が消えます。後でもう一度署名できます。",
    signedOn: (date: string) => `署名日 ${date}`,
    quoteHint: "作成者の氏名と日付の印がPDFの末尾に印刷されます。",
    onlyRecorder: "署名できるのは議事録作成者（作成した人または作成者欄の人）のみです。",
    onlyHolder: "署名できるのはワークスペースのオーナーのみです。",
    onlyManager: "この役割で署名する権限がありません。",
  },
};
export default messages;

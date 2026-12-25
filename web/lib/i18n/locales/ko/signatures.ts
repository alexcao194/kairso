import type { Modules } from "../../dict";

const messages: Modules["signatures"] = {
  docSign: {
    title: "서명",
    printHint: "(서명 및 성명)",
    preparer: "작성자",
    controller: "검토자",
    unsigned: "미서명",
    sign: "서명",
    unsign: "서명 제거",
    signedOk: "서명했습니다",
    unsignedOk: "서명을 제거했습니다",
    unsignConfirm: "이 서명을 제거하시겠습니까?",
    unsignDesc: "문서에서 이 역할의 이름과 날짜가 사라집니다. 나중에 다시 서명할 수 있습니다.",
    signedOn: (date: string) => `${date} 서명`,
    quoteHint: "작성자의 이름과 날짜가 PDF 끝에 인쇄됩니다.",
    onlyRecorder: "회의록 작성자(생성자 또는 지정된 작성자)만 서명할 수 있습니다.",
    onlyHolder: "워크스페이스 소유자만 서명할 수 있습니다.",
    onlyManager: "이 역할로 서명할 권한이 없습니다.",
  },
};
export default messages;

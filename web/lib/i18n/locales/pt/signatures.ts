import type { Modules } from "../../dict";

const messages: Modules["signatures"] = {
  docSign: {
    title: "Assinaturas",
    printHint: "(Assinatura e nome completo)",
    preparer: "Elaborado por",
    controller: "Revisado por",
    unsigned: "Não assinado",
    sign: "Assinar",
    unsign: "Remover assinatura",
    signedOk: "Assinado",
    unsignedOk: "Assinatura removida",
    unsignConfirm: "Remover esta assinatura?",
    unsignDesc: "O documento perderá o carimbo de nome e data desta função. Você pode assinar novamente depois.",
    signedOn: (date: string) => `Assinado em ${date}`,
    quoteHint: "O carimbo com nome e data de quem elaborou é impresso no final do PDF.",
    onlyRecorder: "Somente quem redigiu a ata (o criador ou um redator listado) pode assinar.",
    onlyHolder: "Somente o proprietário do workspace pode assinar.",
    onlyManager: "Você não tem permissão para assinar nesta função.",
  },
};
export default messages;

import type { Modules } from "../../dict";

const messages: Modules["signatures"] = {
  docSign: {
    title: "Firmas",
    printHint: "(Firma y nombre completo)",
    preparer: "Preparado por",
    controller: "Revisado por",
    unsigned: "Sin firmar",
    sign: "Firmar",
    unsign: "Quitar firma",
    signedOk: "Firmado",
    unsignedOk: "Firma quitada",
    unsignConfirm: "¿Quitar esta firma?",
    unsignDesc: "El documento perderá el sello de nombre y fecha de este rol. Puedes volver a firmar más tarde.",
    signedOn: (date: string) => `Firmado el ${date}`,
    quoteHint: "El nombre de quien la preparó y el sello de fecha se imprimen al final del PDF.",
    onlyRecorder: "Solo puede firmar quien redactó el acta (la persona que la creó o figura como redactora).",
    onlyHolder: "Solo puede firmar el propietario del espacio de trabajo.",
    onlyManager: "No tienes permiso para firmar en este rol.",
  },
};
export default messages;

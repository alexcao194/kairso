import type { Modules } from "../../dict";

const messages: Modules["signatures"] = {
  docSign: {
    title: "Unterschriften",
    printHint: "(Unterschrift & vollständiger Name)",
    preparer: "Erstellt von",
    controller: "Geprüft von",
    unsigned: "Nicht unterschrieben",
    sign: "Unterschreiben",
    unsign: "Unterschrift entfernen",
    signedOk: "Unterschrieben",
    unsignedOk: "Unterschrift entfernt",
    unsignConfirm: "Diese Unterschrift entfernen?",
    unsignDesc: "Name und Datumsstempel dieser Rolle werden aus dem Dokument entfernt. Sie können später erneut unterschreiben.",
    signedOn: (date: string) => `Unterschrieben am ${date}`,
    quoteHint: "Name und Datumsstempel des Erstellers werden am Ende des PDFs gedruckt.",
    onlyRecorder: "Nur die Protokollführung (Ersteller oder eingetragene Protokollführende) kann unterschreiben.",
    onlyHolder: "Nur der Inhaber des Workspace kann unterschreiben.",
    onlyManager: "Sie dürfen in dieser Rolle nicht unterschreiben.",
  },
};
export default messages;

import type { Modules } from "../../dict";

const messages: Modules["signatures"] = {
  docSign: {
    title: "Подписи",
    printHint: "(Подпись, расшифровка)",
    preparer: "Составил(а)",
    controller: "Проверил(а)",
    unsigned: "Не подписано",
    sign: "Подписать",
    unsign: "Снять подпись",
    signedOk: "Подписано",
    unsignedOk: "Подпись снята",
    unsignConfirm: "Снять эту подпись?",
    unsignDesc: "Из документа исчезнет отметка с именем и датой для этой роли. Позже можно подписать снова.",
    signedOn: (date: string) => `Подписано ${date}`,
    quoteHint: "Отметка с именем и датой составителя печатается в конце PDF.",
    onlyRecorder: "Подписать может только тот, кто вёл протокол (автор или указанный в списке).",
    onlyHolder: "Подписать может только владелец рабочего пространства.",
    onlyManager: "У вас нет права подписывать в этой роли.",
  },
};
export default messages;

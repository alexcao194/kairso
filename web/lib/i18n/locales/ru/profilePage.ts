import type { Modules } from "../../dict";

const messages: Modules["profilePage"] = {
  profilePage: {
    title: "Профиль",
    pay: "Зарплата и банк",
    viewOf: (n: string) => `Открыть профиль: ${n}`,
    info: "Личные данные",
    menu: "Аккаунт и настройки",
    notFound: "Участник не найден",
    notFoundDesc: "Этого человека нет в текущем рабочем пространстве.",
    copyAccount: (n: string) => `Скопировать номер счёта ${n}`,
    accountCopied: "Номер счёта скопирован",
    push: "Push-уведомления",
  },
};

export default messages;

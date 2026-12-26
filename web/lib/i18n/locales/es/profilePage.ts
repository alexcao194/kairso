import type { Modules } from "../../dict";

const messages: Modules["profilePage"] = {
  profilePage: {
    title: "Perfil",
    pay: "Salario y banco",
    viewOf: (n: string) => `Ver el perfil de ${n}`,
    info: "Información personal",
    menu: "Cuenta y ajustes",
    notFound: "No se encontró al miembro",
    notFoundDesc: "Esta persona no pertenece al espacio de trabajo actual.",
    copyAccount: (n: string) => `Copiar el número de cuenta ${n}`,
    accountCopied: "Número de cuenta copiado",
    push: "Notificaciones push",
  },
};

export default messages;

import type { Modules } from "../../dict";

const messages: Modules["profilePage"] = {
  profilePage: {
    title: "Perfil",
    pay: "Salário e banco",
    viewOf: (n: string) => `Ver o perfil de ${n}`,
    info: "Informações pessoais",
    menu: "Conta e configurações",
    notFound: "Membro não encontrado",
    notFoundDesc: "Esta pessoa não faz parte do workspace atual.",
    copyAccount: (n: string) => `Copiar o número da conta ${n}`,
    accountCopied: "Número da conta copiado",
    push: "Notificações push",
  },
};

export default messages;

import type { Modules } from "../../dict";

const messages: Modules["profilePage"] = {
  profilePage: {
    title: "Profil",
    pay: "Gehalt & Bankkonto",
    viewOf: (n: string) => `Profil von ${n} ansehen`,
    info: "Persönliche Angaben",
    menu: "Konto und Einstellungen",
    notFound: "Mitglied nicht gefunden",
    notFoundDesc: "Diese Person gehört nicht zum aktuellen Workspace.",
    copyAccount: (n: string) => `Kontonummer ${n} kopieren`,
    accountCopied: "Kontonummer kopiert",
    push: "Push-Benachrichtigungen",
  },
};

export default messages;

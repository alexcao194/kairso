import type { Modules } from "../../dict";

const messages: Modules["profilePage"] = {
  profilePage: {
    title: "Profil",
    pay: "Salaire et banque",
    viewOf: (n: string) => `Voir le profil de ${n}`,
    info: "Informations personnelles",
    menu: "Compte et paramètres",
    notFound: "Membre introuvable",
    notFoundDesc: "Cette personne ne fait pas partie de l’espace de travail actuel.",
    copyAccount: (n: string) => `Copier le numéro de compte ${n}`,
    accountCopied: "Numéro de compte copié",
    push: "Notifications push",
  },
};

export default messages;

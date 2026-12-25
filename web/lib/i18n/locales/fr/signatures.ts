import type { Modules } from "../../dict";

const messages: Modules["signatures"] = {
  docSign: {
    title: "Signatures",
    printHint: "(Signature et nom complet)",
    preparer: "Établi par",
    controller: "Vérifié par",
    unsigned: "Non signé",
    sign: "Signer",
    unsign: "Retirer la signature",
    signedOk: "Signé",
    unsignedOk: "Signature retirée",
    unsignConfirm: "Retirer cette signature ?",
    unsignDesc: "Le document perdra le nom et la date de signature pour ce rôle. Vous pourrez signer à nouveau plus tard.",
    signedOn: (date: string) => `Signé le ${date}`,
    quoteHint: "Le nom de la personne qui a établi le devis et la date s’impriment à la fin du PDF.",
    onlyRecorder: "Seul le rédacteur (le créateur ou une personne indiquée comme rédacteur) peut signer.",
    onlyHolder: "Seul le propriétaire de l’espace de travail peut signer.",
    onlyManager: "Vous n’êtes pas autorisé à signer dans ce rôle.",
  },
};
export default messages;

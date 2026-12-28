import type { Modules } from "../../dict";

const s = (n: number) => (n >= 2 ? "s" : "");

const messages: Modules["home"] = {
  home: {
    overview: "Vue d’ensemble",
    createTask: "Nouvelle tâche",
    kind: { overdue: "En retard", due: "À échéance", approval: "Approbation", feedback: "Retour", attendance: "Pointage" },
    dueOn: (date: string) => `Échéance le ${date}`,
    dueToday: "Échéance aujourd’hui",
    pendingFeedback: (n: number) => `${n} retour${s(n)} en attente`,
    pendingSchedules: (n: number) => `${n} jour${s(n)} de planning à approuver`,
    workSchedule: "Planning de travail",
    pendingCheckRequests: (n: number) => `${n} demande${s(n)} de correction de pointage à approuver`,
    checkRequests: "Corrections de pointage",
    open: "Ouvrir",
    review: "Examiner",
    hello: (name: string) => `Bonjour ${name} !`,
    you: "à vous",
    summarizing: "Récapitulatif de votre travail en cours…",
    allClear: "Rien ne requiert votre attention pour le moment.",
    todo: (n: number, overdue: number) => `Vous avez ${n} élément${s(n)} à traiter${overdue ? `, dont ${overdue} tâche${s(overdue)} en retard` : ""}.`,
    activeTasks: "Tâches actives",
    overdue: "En retard",
    doneThisWeek: "Terminées cette semaine",
    attendanceToday: "Pointage du jour",
    attFull: "Complet",
    attIn: "Arrivée pointée",
    attNone: "Pas encore",
    needsYou: "Requiert votre attention",
    nothingTitle: "Rien à traiter",
    recentActivity: "Activité récente",
    noActivity: "Aucune activité pour le moment",
    updatedField: (field: string) => `a modifié ${field}`,
    projects: "Projets",
    noProjects: "Aucun projet pour le moment",
    progressOf: (name: string) => `Avancement de ${name}`,
  },
};
export default messages;

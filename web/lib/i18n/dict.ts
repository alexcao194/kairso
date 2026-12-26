// App-wide translation dictionary, composed from per-area message modules in
// ./messages. Each module's `vi` is the source of truth for its shape and `en`
// must mirror it (enforced by defineMessages). The other languages live in
// ./locales/<lang>, one file per module, typed as Modules. Access via useT() in components
// or tr() in non-React code.
import { getLang, type Lang } from "./state";
import { analytics2 } from "./messages/analytics2";
import { analytics } from "./messages/analytics";
import { files } from "./messages/files";
import { stats } from "./messages/stats";
import { pages } from "./messages/pages";
import { settings } from "./messages/settings";
import { meetings } from "./messages/meetings";
import { tasks } from "./messages/tasks";
import { project2 } from "./messages/project2";
import { project1 } from "./messages/project1";
import { calendar2 } from "./messages/calendar2";
import { calendar1 } from "./messages/calendar1";
import { dialogs } from "./messages/dialogs";
import { authPages } from "./messages/auth";
import { core } from "./messages/core";
import { home } from "./messages/home";
import { ui } from "./messages/ui";
import { domain } from "./messages/domain";
import { quotes } from "./messages/quotes";
import { webhooks } from "./messages/webhooks";
import { filesUi } from "./messages/filesUi";
import { kpiSheet } from "./messages/kpiSheet";
import { signatures } from "./messages/signatures";
import { adminDoc } from "./messages/adminDoc";
import { apiKeys } from "./messages/apiKeys";
import { festive } from "./messages/festive";
import { instanceAdmin } from "./messages/instanceAdmin";
import { git } from "./messages/git";
import { jira } from "./messages/jira";
import { dashboard } from "./messages/dashboard";
import { payroll } from "./messages/payroll";
import { profilePage } from "./messages/profilePage";
import { org } from "./messages/org";
import { notifications } from "./messages/notifications";

const modules = { core, home, ui, domain, authPages, dialogs, calendar1, calendar2, project1, project2, tasks, meetings, settings, pages, stats, files, analytics, analytics2, quotes, webhooks, filesUi, signatures, adminDoc, apiKeys, festive, instanceAdmin, git, jira, org, kpiSheet, dashboard, payroll, profilePage, notifications } as const;

/** What a file in ./locales exports: the messages of every module, in the shape of its `vi`. */
export type Modules = { [K in keyof typeof modules]: (typeof modules)[K]["vi"] };

type Join<U> = (U extends unknown ? (x: U) => void : never) extends (x: infer I) => void ? I : never;
export type Dict = Join<Modules[keyof Modules]>;

const builtIn = (lang: "vi" | "en"): Dict => Object.assign({}, ...Object.values(modules).map((m) => m[lang])) as Dict;

/** Vietnamese and English ship with the app; the other languages are fetched when chosen. */
export const dict = { vi: builtIn("vi"), en: builtIn("en") };

const loaders: Record<Exclude<Lang, "vi" | "en">, () => Promise<{ default: Modules }>> = {
  zh: () => import("./locales/zh"),
  es: () => import("./locales/es"),
  fr: () => import("./locales/fr"),
  de: () => import("./locales/de"),
  pt: () => import("./locales/pt"),
  ru: () => import("./locales/ru"),
  ja: () => import("./locales/ja"),
  ko: () => import("./locales/ko"),
  id: () => import("./locales/id"),
  hi: () => import("./locales/hi"),
};

const loaded: Partial<Record<Lang, Dict>> = { ...dict };

/** Makes getDict(lang) complete. Rejects when the language cannot be fetched (offline). */
export async function loadDict(lang: Lang): Promise<void> {
  if (loaded[lang] || lang === "vi" || lang === "en") return;
  loaded[lang] = Object.assign({}, ...Object.values((await loaders[lang]()).default)) as Dict;
}

/** The dictionary of a language, or English while it is not loaded. */
export const getDict = (lang: Lang): Dict => loaded[lang] ?? dict.en;

/** Dictionary for the current language, for code outside React components. */
export const tr = (): Dict => getDict(getLang());

// App-wide translation dictionary, composed from per-area message modules in
// ./messages. Each module's `vi` is the source of truth for its shape and `en`
// must mirror it (enforced by defineMessages). Access via useT() in components
// or tr() in non-React code.
import { getLang } from "./state";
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
import { org } from "./messages/org";

const modules = [core, home, ui, domain, authPages, dialogs, calendar1, calendar2, project1, project2, tasks, meetings, settings, pages, stats, files, analytics, analytics2, quotes, webhooks, filesUi, signatures, adminDoc, apiKeys, festive, instanceAdmin, git, jira, org, kpiSheet, dashboard, payroll] as const;

type Merge<M extends readonly { vi: object }[]> = M extends readonly [infer H extends { vi: object }, ...infer R extends readonly { vi: object }[]]
  ? H["vi"] & Merge<R>
  : unknown;

export type Dict = Merge<typeof modules>;

function merge(lang: "vi" | "en"): Dict {
  return Object.assign({}, ...modules.map((m) => m[lang])) as Dict;
}

export const dict: Record<"vi" | "en", Dict> = { vi: merge("vi"), en: merge("en") };

/** Dictionary for the current language, for code outside React components. */
export const tr = (): Dict => dict[getLang()];

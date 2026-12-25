// Notifications are stored with a `type` + params in `data`; we render them in
// the reader's current language here, falling back to the server-rendered
// title/body (default locale) when a type is unknown.
import { getDict } from "./dict";
import type { Lang } from "./state";

function apply(s: string, p: Record<string, string>): string {
  return s.replace(/\{(\w+)\}/g, (_, k) => (k in p ? p[k] : `{${k}}`));
}

/** The session an attendance correction asks for; the server words it in Vietnamese. */
function sessionText(lang: Lang, checkIn?: string, checkOut?: string): string | undefined {
  const t = getDict(lang).notifications.session;
  const at = (v: string, part: "time" | "day") => {
    const o = { timeZone: "Asia/Ho_Chi_Minh" } as const;
    const d = new Date(v);
    return part === "time"
      ? d.toLocaleTimeString("en-GB", { ...o, hour: "2-digit", minute: "2-digit" })
      : d.toLocaleDateString("en-GB", { ...o, day: "2-digit", month: "2-digit", year: "numeric" });
  };
  const full = (v: string) => `${at(v, "time")} ${at(v, "day")}`;
  if (checkIn && checkOut) return at(checkIn, "day") === at(checkOut, "day") ? t.sameDay(at(checkIn, "time"), at(checkOut, "time"), at(checkIn, "day")) : t.range(full(checkIn), full(checkOut));
  if (checkIn) return t.checkIn(full(checkIn));
  return checkOut ? t.checkOut(full(checkOut)) : undefined;
}

/**
 * Render a notification's title/body in `lang` from its `data` (type + params).
 * Falls back to the server-provided `fallback` (default-locale title/body).
 */
export function renderNotification(
  lang: Lang,
  data: Record<string, string> | undefined,
  fallback: { title: string; body: string },
): { title: string; body: string } {
  const d = data ?? {};
  const t = getDict(lang).notifications;
  let key = d.type ?? "";
  if (d.mentioned === "true" && key === "task_comment_added") key = "task_mentioned";
  const tmpl = (t.types as Record<string, { title: string; body: string }>)[key];
  if (!tmpl) return fallback;
  const params: Record<string, string> = { ...d };
  if (d.role) {
    params.role = ((key.startsWith("project_") ? t.projectRole : t.workspaceRole) as Record<string, string>)[d.role] ?? d.role;
  }
  if (d.status) params.status = (t.taskStatus as Record<string, string>)[d.status] ?? d.status;
  if (d.session) params.session = sessionText(lang, d.checkInAt, d.checkOutAt) ?? d.session;
  // Notifications stored before params were recorded (or sent by an older
  // server) lack some fields: show the server's own text instead of "{name}".
  const needed = [...`${tmpl.title} ${tmpl.body}`.matchAll(/\{(\w+)\}/g)].map((m) => m[1]);
  if (needed.some((k) => !params[k])) return fallback;
  return { title: apply(tmpl.title, params), body: apply(tmpl.body, params) };
}

import type { MeetingItem, MeetingMinutesResponse, MeetingParticipant } from "../api/schema";

/** Meeting minutes as they are being typed. */
export interface MeetingDraft {
  title: string;
  meetingDate: string;
  location: string;
  attendees: MeetingParticipant[];
  recorders: MeetingParticipant[];
  summary: string;
  items: MeetingItem[];
  sectionNotes: Record<string, string>;
}

const SECTIONS = ["deployed", "planned", "backlog"] as const;
const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

export const draftFromServer = (m: MeetingMinutesResponse | null, today: string): MeetingDraft => ({
  title: m?.title ?? "",
  meetingDate: (m?.meetingDate ?? "").slice(0, 10) || today,
  location: m?.location ?? "",
  attendees: m?.attendees ?? [],
  recorders: m?.recorders ?? [],
  summary: m?.summary ?? "",
  items: (m?.items ?? []).map((i) => ({ ...i, tasks: i.tasks ?? [] })),
  sectionNotes: { ...(m?.sectionNotes ?? {}) },
});

const isBlank = (i: MeetingItem) => !i.content.trim() && !i.module.trim() && !i.note.trim() && !(i.tasks ?? []).length;

const people = (ps: MeetingParticipant[]): MeetingParticipant[] =>
  ps.filter((p) => p.name.trim()).map((p) => (p.userId ? { kind: "user", name: p.name.trim(), userId: p.userId } : { kind: "group", name: p.name.trim() }));

const normItem = (i: MeetingItem): MeetingItem => ({
  content: i.content.trim(),
  id: i.id,
  module: i.module.trim(),
  note: i.note.trim(),
  priority: !!i.priority,
  section: i.section,
  status: i.status === "done" ? "done" : "open",
  tasks: (i.tasks ?? []).map((t) => ({ code: t.code, id: t.id })),
});

/**
 * What can be saved right now, trimmed the way the server does so the two compare equal. The server
 * refuses an empty title and rows without content; while those are being typed, the last synced
 * version stands in (a new row is left out) and the rest still gets saved.
 */
export function savableBody(d: MeetingDraft, synced: MeetingDraft | null): MeetingDraft {
  const before = new Map((synced?.items ?? []).map((i) => [i.id, i]));
  return {
    title: d.title.trim() || (synced?.title ?? ""),
    meetingDate: d.meetingDate || (synced?.meetingDate ?? ""),
    location: d.location.trim(),
    attendees: people(d.attendees),
    recorders: people(d.recorders),
    summary: d.summary.trim(),
    items: d.items.flatMap((i) => {
      if (isBlank(i)) return [];
      if (i.content.trim()) return [normItem(i)];
      const old = before.get(i.id);
      return old ? [old] : [];
    }),
    sectionNotes: Object.fromEntries(SECTIONS.flatMap((s) => (d.sectionNotes[s]?.trim() ? [[s, d.sectionNotes[s].trim()]] : []))),
  };
}

/** Something typed that `savableBody` had to leave out. */
export const hasUnsavable = (d: MeetingDraft) => !d.title.trim() || !d.meetingDate || d.items.some((i) => !isBlank(i) && !i.content.trim());

/** Whether anything worth keeping has been typed into new minutes. */
export const isEmptyDraft = (d: MeetingDraft) =>
  ![d.title, d.location, d.summary, ...Object.values(d.sectionNotes)].some((v) => v.trim()) && !d.attendees.length && !d.recorders.length && d.items.every(isBlank);

/** Only the changed fields, so saving one never rewrites what a colleague changed in another. */
export function changedFields(body: MeetingDraft, synced: MeetingDraft): Partial<MeetingDraft> {
  return Object.fromEntries((Object.keys(body) as (keyof MeetingDraft)[]).filter((k) => !same(body[k], synced[k])).map((k) => [k, body[k]]));
}

/**
 * Three-way merge: `base` is what both sides started from. Untouched parts follow the server, edited
 * parts stay as typed (including a trailing space, so the caret never jumps while typing).
 */
export function mergeServer(draft: MeetingDraft, base: MeetingDraft, server: MeetingDraft): MeetingDraft {
  const mine = savableBody(draft, base);
  const theirs = savableBody(server, null);
  const out = { ...draft, sectionNotes: { ...draft.sectionNotes } };
  const take = <K extends keyof MeetingDraft>(k: K) => {
    if (same(mine[k], base[k]) && !same(theirs[k], mine[k])) out[k] = server[k];
  };
  take("title");
  take("meetingDate");
  take("location");
  take("attendees");
  take("recorders");
  take("summary");
  for (const s of SECTIONS) {
    const [m, b, t] = [mine.sectionNotes[s] ?? "", base.sectionNotes[s] ?? "", theirs.sectionNotes[s] ?? ""];
    if (m === b && t !== m) out.sectionNotes[s] = t;
  }
  out.items = mergeItems(draft.items, base.items, theirs.items);
  return out;
}

function mergeItems(local: MeetingItem[], base: MeetingItem[], server: MeetingItem[]): MeetingItem[] {
  const inBase = new Map(base.map((i) => [i.id, i]));
  const inServer = new Map(server.map((i) => [i.id, i]));
  const merged = new Map<string, MeetingItem>();
  for (const l of local) {
    const [b, s] = [inBase.get(l.id), inServer.get(l.id)];
    if (!s) {
      // Gone on the server: drop it unless it is new here or was edited since.
      if (!b || !same(normItem(l), b)) merged.set(l.id, l);
      continue;
    }
    if (!b) {
      merged.set(l.id, l);
      continue;
    }
    const n = normItem(l);
    const next: MeetingItem = { ...l };
    for (const k of Object.keys(n) as (keyof MeetingItem)[]) if (same(n[k], b[k]) && !same(s[k], n[k])) Object.assign(next, { [k]: s[k] });
    merged.set(l.id, next);
  }
  for (const s of server) if (!merged.has(s.id) && !inBase.has(s.id)) merged.set(s.id, s);
  // Follow the server's order unless rows were moved here.
  const kept = local.filter((l) => inBase.has(l.id)).map((l) => l.id);
  const moved = !same(kept, base.map((b) => b.id).filter((id) => kept.includes(id)));
  if (moved) return [...merged.values()];
  const ordered = server.filter((s) => merged.has(s.id)).map((s) => merged.get(s.id)!);
  return [...ordered, ...[...merged.values()].filter((m) => !inServer.has(m.id))];
}

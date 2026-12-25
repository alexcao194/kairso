"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { patchMeeting, postWorkspaceMeetings } from "@/lib/api/endpoints";
import type { MeetingMinutesResponse } from "@/lib/api/schema";
import { ApiError } from "@/lib/api/http";
import { changedFields, draftFromServer, hasUnsavable, isEmptyDraft, mergeServer, savableBody, type MeetingDraft } from "@/lib/domain/meetingDraft";
import { todayKey } from "@/lib/domain/meeting";
import { qk } from "@/lib/query/keys";
import type { ResourceScope } from "./resources";

const QUIET_MS = 1000;
/** Save at least this often while someone types without pausing. */
const MAX_WAIT_MS = 5000;
const RETRY_MS = 8000;

export type SaveState = "saved" | "pending" | "saving" | "error";

interface Stored {
  draft: MeetingDraft;
  base: MeetingDraft | null;
}

function readStored(key: string): Stored | null {
  if (typeof window === "undefined") return null;
  try {
    return JSON.parse(localStorage.getItem(key) ?? "null") as Stored | null;
  } catch {
    return null;
  }
}

function writeStored(key: string, v: Stored | null) {
  try {
    if (v) localStorage.setItem(key, JSON.stringify(v));
    else localStorage.removeItem(key);
  } catch {
    // Storage full or blocked: saving to the server still works.
  }
}

/** New-minutes drafts being created right now (the dialog may already be closed): not to be offered again. */
const creating = new Set<string>();

/**
 * Minutes that save themselves. Every change is kept on this device at once and sent to the server
 * after a short pause; closing the dialog sends what is left. New minutes are created as soon as they
 * have a title. Signed minutes are only saved on request: a signature must not end up under text
 * that changed by itself.
 */
export function useMeetingDraft({ scope, meeting, userId, onCreated }: { scope: ResourceScope; meeting: MeetingMinutesResponse | null; userId: string; onCreated: (id: string) => void }) {
  const qc = useQueryClient();
  const newKey = `kairso.meetingDraft.${userId}.new.${scope.ws}.${scope.projectId ?? "workspace"}`;
  const keyOf = (id: string | null) => (id ? `kairso.meetingDraft.${userId}.${id}` : newKey);

  const [initial] = useState(() => {
    const server = draftFromServer(meeting, todayKey());
    const stored = !meeting && creating.has(newKey) ? null : readStored(keyOf(meeting?.id ?? null));
    if (!stored) return { draft: server, restored: false };
    return { draft: meeting && stored.base ? mergeServer(stored.draft, stored.base, server) : stored.draft, restored: true };
  });
  const [draft, setState] = useState(initial.draft);
  const [restored, setRestored] = useState(initial.restored);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<unknown>(null);

  const draftRef = useRef(initial.draft);
  const idRef = useRef(meeting?.id ?? null);
  const base = useRef<MeetingDraft | null>(meeting ? savableBody(draftFromServer(meeting, ""), null) : null);
  const seenAt = useRef(meeting?.updatedAt ?? "");
  const running = useRef<Promise<boolean> | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const waitingSince = useRef(0);
  const alive = useRef(true);
  const latest = useRef({ scope, onCreated, signed: false });
  const signed = !!meeting?.signatures?.length;
  latest.current = { scope, onCreated, signed };

  const isPending = (d: MeetingDraft) => {
    if (!base.current) return !isEmptyDraft(d);
    return Object.keys(changedFields(savableBody(d, base.current), base.current)).length > 0;
  };

  /** Keep on this device whatever the server doesn't have yet. */
  const persist = () => {
    const d = draftRef.current;
    const keep = idRef.current ? isPending(d) || hasUnsavable(d) : !isEmptyDraft(d);
    writeStored(keyOf(idRef.current), keep ? { draft: d, base: base.current } : null);
  };

  const apply = (next: MeetingDraft) => {
    draftRef.current = next;
    if (alive.current) setState(next);
  };

  /** Take in a server copy; `sent` is what we had just written when it is the answer to our own save. */
  const receive = (m: MeetingMinutesResponse, sent: Partial<MeetingDraft> = {}) => {
    if (seenAt.current && Date.parse(m.updatedAt) < Date.parse(seenAt.current)) return;
    seenAt.current = m.updatedAt;
    const server = draftFromServer(m, "");
    if (base.current) apply(mergeServer(draftRef.current, { ...base.current, ...sent }, server));
    base.current = savableBody(server, null);
  };

  const cache = (m: MeetingMinutesResponse, refetch: boolean) => {
    qc.setQueryData(qk.meeting(m.id), m);
    // Lists reload when the dialog closes, not after every pause in typing.
    qc.invalidateQueries({ queryKey: ["meetings"], predicate: (q) => q.queryKey[1] !== "detail", refetchType: refetch ? "active" : "none" });
  };

  const run = (): Promise<boolean> => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
    waitingSince.current = 0;
    if (running.current) return running.current.then((ok) => (ok && isPending(draftRef.current) && (idRef.current || draftRef.current.title.trim()) ? run() : ok));
    const work = async () => {
      let wrote = false;
      await null; // so `running` is set before anything below can clear it
      try {
        for (;;) {
          const body = savableBody(draftRef.current, base.current);
          if (!idRef.current) {
            if (!body.title || !body.meetingDate) break;
            setSaving(true);
            creating.add(newKey);
            try {
              const m = await postWorkspaceMeetings(latest.current.scope.ws, { ...body, projectId: latest.current.scope.projectId });
              idRef.current = m.id;
              writeStored(newKey, null);
              base.current = body;
              receive(m);
              persist();
              cache(m, true);
              if (alive.current) latest.current.onCreated(m.id);
            } finally {
              creating.delete(newKey);
            }
          } else {
            const patch = changedFields(body, base.current!);
            if (!Object.keys(patch).length) break;
            setSaving(true);
            const m = await patchMeeting(idRef.current, patch);
            receive(m, patch);
            persist();
            cache(m, false);
          }
          wrote = true;
        }
        setError(null);
        return true;
      } catch (e) {
        persist();
        setError(e);
        const rejected = e instanceof ApiError && e.status >= 400 && e.status < 500;
        // A failed creation is not repeated by itself: it may have gone through before the connection dropped.
        if (alive.current && !rejected && idRef.current) timer.current = setTimeout(() => void run(), RETRY_MS);
        return false;
      } finally {
        running.current = null;
        setSaving(false);
        if (wrote && !alive.current) qc.invalidateQueries({ queryKey: ["meetings"] });
      }
    };
    running.current = work();
    return running.current;
  };

  const schedule = () => {
    if (latest.current.signed) return;
    const now = Date.now();
    if (!waitingSince.current) waitingSince.current = now;
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => void run(), Math.max(0, Math.min(QUIET_MS, waitingSince.current + MAX_WAIT_MS - now)));
  };

  const fns = useRef({ run, schedule, persist, receive, isPending });
  fns.current = { run, schedule, persist, receive, isPending };

  const setDraft = useCallback((fn: (d: MeetingDraft) => MeetingDraft) => {
    draftRef.current = fn(draftRef.current);
    setState(draftRef.current);
    fns.current.persist();
    fns.current.schedule();
  }, []);

  // A colleague's edit, or a task the server linked to a row.
  useEffect(() => {
    if (!meeting || meeting.id !== idRef.current) return;
    fns.current.receive(meeting);
  }, [meeting]);

  useEffect(() => {
    alive.current = true;
    const flush = () => {
      if (!latest.current.signed && fns.current.isPending(draftRef.current)) void fns.current.run();
    };
    flush();
    const onHide = () => document.visibilityState === "hidden" && flush();
    window.addEventListener("online", flush);
    document.addEventListener("visibilitychange", onHide);
    return () => {
      window.removeEventListener("online", flush);
      document.removeEventListener("visibilitychange", onHide);
      alive.current = false;
      if (timer.current) clearTimeout(timer.current);
      flush();
      qc.invalidateQueries({ queryKey: ["meetings"], refetchType: "active", predicate: (q) => q.queryKey[1] !== "detail" });
    };
  }, [qc]);

  /** Drop what the server doesn't have. */
  const discard = () => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
    writeStored(keyOf(idRef.current), null);
    apply(draftFromServer(idRef.current ? meeting : null, todayKey()));
    setError(null);
    setRestored(false);
  };

  const pending = isPending(draft);
  const state: SaveState = saving ? "saving" : error && pending ? "error" : pending ? "pending" : "saved";
  return { draft, setDraft, state, error, pending, signed, restored, save: run, discard };
}

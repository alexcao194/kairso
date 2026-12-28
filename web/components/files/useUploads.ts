"use client";

import { useCallback, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { postWorkspaceFileManager, postWorkspaceFileManagerFolders, postWorkspaceFileManagerVersions } from "@/lib/api/endpoints";
import type { FileResponse, TreeNode, TreeResponse } from "@/lib/api/schema";
import { freeName } from "@/lib/domain/files";
import { presignAndUpload } from "@/lib/hooks/files";
import { qk } from "@/lib/query/keys";

/** A picked or dropped file; `dirs` is where it sits inside a picked or dropped folder. */
export type PickedItem = { file: File; dirs: string[] };

export type UploadJob = {
  id: number;
  name: string;
  size: number;
  sent: number;
  status: "waiting" | "sending" | "done" | "failed";
  error?: string;
};

export type ConflictChoice = "both" | "version" | null;

const PARALLEL = 3;

export function pickedItems(list: FileList | File[]): PickedItem[] {
  return Array.from(list).map((file) => ({ file, dirs: (file.webkitRelativePath || "").split("/").slice(0, -1) }));
}

/** Files of a drop, including those inside dropped folders. Call it while the drop event is handled. */
export async function droppedItems(data: DataTransfer): Promise<PickedItem[]> {
  // The entries must be taken before the first await: the browser empties the list after the event.
  const entries = Array.from(data.items).map((i) => i.webkitGetAsEntry?.()).filter((e): e is FileSystemEntry => !!e);
  const files = Array.from(data.files);
  if (!entries.some((e) => e.isDirectory)) return files.map((file) => ({ file, dirs: [] }));
  const out: PickedItem[] = [];
  const walk = async (entry: FileSystemEntry, dirs: string[]): Promise<void> => {
    if (entry.isFile) {
      const file = await new Promise<File>((ok, fail) => (entry as FileSystemFileEntry).file(ok, fail));
      out.push({ file, dirs });
      return;
    }
    const reader = (entry as FileSystemDirectoryEntry).createReader();
    // readEntries gives at most 100 at a time.
    for (;;) {
      const batch = await new Promise<FileSystemEntry[]>((ok, fail) => reader.readEntries(ok, fail));
      if (!batch.length) break;
      for (const e of batch) await walk(e, [...dirs, entry.name]);
    }
  };
  for (const e of entries) await walk(e, []);
  return out;
}

const childrenAt = (tree: TreeResponse | undefined, node: TreeNode | undefined, top: boolean): { folders: TreeNode[]; files: FileResponse[] } =>
  top ? { folders: tree?.folders ?? [], files: tree?.rootFiles ?? [] } : { folders: node?.children ?? [], files: node?.files ?? [] };

function findFolder(nodes: TreeNode[], id: string): TreeNode | undefined {
  for (const n of nodes) {
    const hit = n.id === id ? n : findFolder(n.children ?? [], id);
    if (hit) return hit;
  }
  return undefined;
}

/** Uploads with progress, a few at a time, creating the folders of picked folders on the way. */
export function useUploads(ws: string, askConflict: (names: string[]) => Promise<ConflictChoice>) {
  const qc = useQueryClient();
  const [jobs, setJobs] = useState<UploadJob[]>([]);
  const nextId = useRef(1);
  const running = useRef(new Map<number, () => Promise<void>>());
  const abort = useRef(new AbortController());

  const patch = useCallback((id: number, p: Partial<UploadJob>) => setJobs((l) => l.map((j) => (j.id === id ? { ...j, ...p } : j))), []);

  const run = useCallback(async (ids: number[]) => {
    const queue = [...ids];
    const signal = abort.current.signal;
    const worker = async () => {
      for (let id = queue.shift(); id !== undefined; id = queue.shift()) {
        const job = running.current.get(id);
        if (!job || signal.aborted) continue;
        patch(id, { status: "sending", sent: 0, error: undefined });
        try {
          await job();
          running.current.delete(id);
          patch(id, { status: "done" });
        } catch (e) {
          if (!signal.aborted) patch(id, { status: "failed", error: e instanceof Error ? e.message : undefined });
        }
      }
    };
    await Promise.all(Array.from({ length: Math.min(PARALLEL, queue.length) }, worker));
    qc.invalidateQueries({ queryKey: qk.fileTree(ws) });
    qc.invalidateQueries({ queryKey: ["file-versions"] });
  }, [patch, qc, ws]);

  const upload = async (items: PickedItem[], target: string) => {
    if (!items.length) return;
    const tree = qc.getQueryData<TreeResponse>(qk.fileTree(ws));
    const start = childrenAt(tree, target ? findFolder(tree?.folders ?? [], target) : undefined, !target);

    /** What is already in a folder of the upload; undefined when the folder is new. */
    const existing = (dirs: string[]) => {
      let at: { id: string; folders: TreeNode[]; files: FileResponse[] } | undefined = { id: target, ...start };
      for (const d of dirs) {
        const next: TreeNode | undefined = at?.folders.find((f) => f.name === d);
        at = next?.id ? { id: next.id, ...childrenAt(tree, next, false) } : undefined;
        if (!at) return undefined;
      }
      return at;
    };
    const sameName = (it: PickedItem) => existing(it.dirs)?.files.find((f) => f.name.toLowerCase() === it.file.name.toLowerCase());
    const conflicts = items.filter(sameName);
    const choice = conflicts.length ? await askConflict(conflicts.map((c) => c.file.name)) : "both";
    if (!choice) return;

    // One promise per new folder, so files uploaded side by side share it.
    const folders = new Map<string, Promise<string>>([["", Promise.resolve(target)]]);
    const folderFor = (dirs: string[]): Promise<string> => {
      const key = dirs.join("/");
      const known = folders.get(key);
      if (known) return known;
      const made = (async () => {
        const have = existing(dirs);
        if (have) return have.id;
        const parentId = await folderFor(dirs.slice(0, -1));
        const f = await postWorkspaceFileManagerFolders(ws, { parentId, name: dirs[dirs.length - 1], isPublic: false });
        return f.id;
      })();
      folders.set(key, made);
      made.catch(() => folders.delete(key)); // retrying a file tries its folder again
      return made;
    };

    const taken = new Map<string, Set<string>>();
    const added: UploadJob[] = items.map((it) => {
      const id = nextId.current++;
      const old = choice === "version" ? sameName(it) : undefined;
      const key = it.dirs.join("/");
      if (!taken.has(key)) taken.set(key, new Set(existing(it.dirs)?.files.map((f) => f.name.toLowerCase())));
      const names = taken.get(key)!;
      const name = old ? old.name : freeName(it.file.name, names);
      names.add(name.toLowerCase());
      running.current.set(id, async () => {
        const signal = abort.current.signal;
        const folderId = old ? "" : await folderFor(it.dirs);
        const up = await presignAndUpload(ws, it.file, (sent) => patch(id, { sent }), signal);
        if (old) await postWorkspaceFileManagerVersions(ws, old.id, up);
        else await postWorkspaceFileManager(ws, { ...up, folderId, name, isPublic: false });
      });
      return { id, name: [...it.dirs, name].join("/"), size: it.file.size, sent: 0, status: "waiting" };
    });
    setJobs((l) => [...l.filter((j) => j.status !== "done"), ...added]);
    await run(added.map((j) => j.id));
  };

  const retry = () => run(jobs.filter((j) => j.status === "failed").map((j) => j.id));

  /** Closes the panel; what is still going is cancelled. */
  const clear = () => {
    abort.current.abort();
    abort.current = new AbortController();
    running.current.clear();
    setJobs([]);
  };

  const busy = jobs.some((j) => j.status === "waiting" || j.status === "sending");
  return { jobs, busy, upload, retry, clear };
}

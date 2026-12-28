"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import * as api from "@/lib/api/endpoints";
import type {
  CreateFileRequest,
  CreateFolderRequest,
  CreateVersionRequest,
  TrashRequest,
  UpdateFileRequest,
  UpdateFolderRequest,
  UpsertFileSettingsRequest,
} from "@/lib/api/schema";
import { qk } from "@/lib/query/keys";
import { tr } from "../i18n/dict";

export const useFileTree = (ws: string) =>
  useQuery({ queryKey: qk.fileTree(ws), queryFn: () => api.getWorkspaceFileManagerTree(ws), enabled: !!ws });

export const useFileSettings = (ws: string) =>
  useQuery({ queryKey: qk.fileSettings(ws), queryFn: () => api.getWorkspaceFileManagerSettings(ws), enabled: !!ws });

export const useFileVersions = (ws: string, fileId: string | null) =>
  useQuery({
    queryKey: qk.fileVersions(fileId ?? ""),
    queryFn: () => api.getWorkspaceFileManagerVersions(ws, fileId as string),
    enabled: !!ws && !!fileId,
  });

export const useFileTrash = (ws: string, enabled: boolean) =>
  useQuery({ queryKey: qk.fileTrash(ws), queryFn: () => api.getWorkspaceFileManagerTrash(ws), enabled: !!ws && enabled });

export type ItemRef = { kind: "file" | "folder"; id: string };

export function useFileMutations(ws: string) {
  const qc = useQueryClient();
  const refresh = () => {
    qc.invalidateQueries({ queryKey: qk.fileTree(ws) });
    qc.invalidateQueries({ queryKey: qk.fileTrash(ws) });
  };
  /** Runs one request per item; everything is refreshed once, also when one fails midway. */
  const each = (act: (it: ItemRef) => Promise<unknown>) => async (items: ItemRef[]) => {
    for (const it of items) await act(it);
  };
  const refreshVersions = () => qc.invalidateQueries({ queryKey: ["file-versions"] });
  return {
    createFolder: useMutation({ mutationFn: (b: CreateFolderRequest) => api.postWorkspaceFileManagerFolders(ws, b), onSuccess: refresh }),
    updateFolder: useMutation({ mutationFn: (v: { id: string; body: UpdateFolderRequest }) => api.patchWorkspaceFileManagerFolder(ws, v.id, v.body), onSuccess: refresh }),
    deleteFolder: useMutation({ mutationFn: (id: string) => api.deleteWorkspaceFileManagerFolder(ws, id), onSuccess: refresh }),
    createFile: useMutation({ mutationFn: (b: CreateFileRequest) => api.postWorkspaceFileManager(ws, b), onSuccess: refresh }),
    updateFile: useMutation({ mutationFn: (v: { id: string; body: UpdateFileRequest }) => api.patchWorkspaceFileManager(ws, v.id, v.body), onSuccess: refresh }),
    deleteFile: useMutation({ mutationFn: (id: string) => api.deleteWorkspaceFileManager(ws, id), onSuccess: refresh }),
    copyFile: useMutation({ mutationFn: (id: string) => api.postWorkspaceFileManagerCopy(ws, id), onSuccess: refresh }),
    moveItems: useMutation({
      mutationFn: (v: { items: ItemRef[]; target: string }) =>
        each((it) => it.kind === "file"
          ? api.patchWorkspaceFileManager(ws, it.id, { folderId: v.target })
          : api.patchWorkspaceFileManagerFolder(ws, it.id, { parentId: v.target }))(v.items),
      onSettled: refresh,
    }),
    deleteItems: useMutation({
      mutationFn: each((it) => it.kind === "file" ? api.deleteWorkspaceFileManager(ws, it.id) : api.deleteWorkspaceFileManagerFolder(ws, it.id)),
      onSettled: refresh,
    }),
    restoreTrash: useMutation({ mutationFn: (b: TrashRequest) => api.postWorkspaceFileManagerTrashRestore(ws, b), onSettled: refresh }),
    purgeTrash: useMutation({ mutationFn: (b: TrashRequest) => api.postWorkspaceFileManagerTrashPurge(ws, b), onSettled: refresh }),
    addVersion: useMutation({
      mutationFn: (v: { id: string; body: CreateVersionRequest }) => api.postWorkspaceFileManagerVersions(ws, v.id, v.body),
      onSuccess: () => { refresh(); refreshVersions(); },
    }),
    restoreVersion: useMutation({
      mutationFn: (v: { id: string; versionId: string }) => api.postWorkspaceFileManagerVersionRestore(ws, v.id, v.versionId),
      onSuccess: () => { refresh(); refreshVersions(); },
    }),
    saveSettings: useMutation({ mutationFn: (b: UpsertFileSettingsRequest) => api.putWorkspaceFileManagerSettings(ws, b), onSuccess: () => qc.invalidateQueries({ queryKey: qk.fileSettings(ws) }) }),
  };
}

/** PUTs a file and reports how much was sent (fetch cannot). */
function put(url: string, method: string, headers: Record<string, string>, body: File, onProgress?: (sent: number) => void, signal?: AbortSignal) {
  return new Promise<void>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open(method, url);
    for (const [k, v] of Object.entries(headers)) xhr.setRequestHeader(k, v);
    xhr.upload.onprogress = (e) => onProgress?.(e.loaded);
    xhr.onload = () => (xhr.status >= 200 && xhr.status < 300 ? resolve() : reject(new Error(tr().ui.uploadFailed(xhr.status))));
    xhr.onerror = () => reject(new Error(tr().ui.uploadFailed(xhr.status)));
    xhr.onabort = () => reject(new DOMException("aborted", "AbortError"));
    if (signal?.aborted) return reject(new DOMException("aborted", "AbortError"));
    signal?.addEventListener("abort", () => xhr.abort(), { once: true });
    xhr.send(body);
  });
}

export async function presignAndUpload(ws: string, file: File, onProgress?: (sent: number) => void, signal?: AbortSignal): Promise<{ objectName: string; contentType: string; sizeBytes: number }> {
  const contentType = file.type || "application/octet-stream";
  const presigned = await api.postWorkspaceFileManagerPresign(ws, { filename: file.name, contentType, sizeBytes: file.size });
  if (!presigned.uploadUrl || !presigned.objectName) throw new Error(tr().ui.uploadUrlFailed);
  const ascii = file.name.replace(/"/g, "'").replace(/[^\x20-\x7E]/g, "_");
  await put(presigned.uploadUrl, presigned.method || "PUT", {
    "Content-Type": contentType,
    "Content-Disposition": `inline; filename="${ascii}"; filename*=UTF-8''${encodeURIComponent(file.name)}`,
  }, file, onProgress, signal);
  return { objectName: presigned.objectName, contentType, sizeBytes: file.size };
}

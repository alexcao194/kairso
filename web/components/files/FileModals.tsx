"use client";

import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import type { FileResponse } from "@/lib/api/schema";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { useToast } from "@/lib/toast/ToastProvider";
import { presignAndUpload, useFileMutations, useFileVersions } from "@/lib/hooks/files";
import { fileKind, isPlainText } from "@/lib/domain/files";
import { fmtBytes } from "@/lib/upload";
import { downloadOne } from "./download";
import { dateLocale, tr } from "@/lib/i18n";
import { Button, IconButton } from "@/components/ui/Button";
import { Modal } from "@/components/ui/Modal";
import { Field, Input } from "@/components/ui/form";
import { Skeleton } from "@/components/ui/feedback";
import { IconChevronLeft, IconChevronRight, IconClock, IconDownload, IconLink, IconUpload } from "@/components/icons";

export type RenameTarget = { kind: "folder" | "file"; id: string; name: string };

export function NewFolderModal({ ws, parentId, onClose }: { ws: string; parentId: string; onClose: () => void }) {
  const m = useFileMutations(ws);
  const toast = useToast();
  const [name, setName] = useState("");
  const save = async () => {
    if (!name.trim()) return;
    try {
      await m.createFolder.mutateAsync({ parentId: parentId || "", name: name.trim(), isPublic: false });
      toast.success(tr().fm.folderCreated);
      onClose();
    } catch (e) {
      toast.error(e);
    }
  };
  return (
    <Modal open onClose={onClose} title={tr().fm.newFolder} footer={<><Button variant="ghost" onClick={onClose}>{tr().fm.cancel}</Button><Button variant="primary" loading={m.createFolder.isPending} onClick={save} disabled={!name.trim()}>{tr().fm.create}</Button></>}>
      <Field label={tr().fm.folderName}>{(p) => <Input {...p} autoFocus value={name} onChange={(e) => setName(e.target.value)} onKeyDown={(e) => e.key === "Enter" && save()} placeholder={tr().fm.folderPh} />}</Field>
    </Modal>
  );
}

export function RenameModal({ target, onClose }: { target: RenameTarget; onClose: () => void }) {
  const { workspaceId: ws } = useWorkspace();
  const m = useFileMutations(ws);
  const toast = useToast();
  const [name, setName] = useState(target.name);
  const save = async () => {
    if (!name.trim()) return;
    try {
      if (target.kind === "file") await m.updateFile.mutateAsync({ id: target.id, body: { name: name.trim() } });
      else await m.updateFolder.mutateAsync({ id: target.id, body: { name: name.trim() } });
      toast.success(tr().fm.renamed);
      onClose();
    } catch (e) {
      toast.error(e);
    }
  };
  return (
    <Modal open onClose={onClose} title={tr().fm.rename} footer={<><Button variant="ghost" onClick={onClose}>{tr().fm.cancel}</Button><Button variant="primary" onClick={save} disabled={!name.trim()}>{tr().fm.save}</Button></>}>
      <Field label={tr().fm.newName}>{(p) => <Input {...p} autoFocus value={name} onChange={(e) => setName(e.target.value)} onKeyDown={(e) => e.key === "Enter" && save()} />}</Field>
    </Modal>
  );
}

/** Shows a file; the arrows (and arrow keys) go through the other files of the list. */
export function PreviewModal({ file, siblings, onShow, onDownload, onCopyLink, onClose }: {
  file: FileResponse;
  siblings: FileResponse[];
  onShow: (f: FileResponse) => void;
  onDownload: () => void;
  onCopyLink: () => void;
  onClose: () => void;
}) {
  const t = tr().fx;
  const kind = fileKind(file);
  const name = file.name || tr().fm.file;
  const url = file.url;
  const at = siblings.findIndex((f) => f.id === file.id);
  const prev = at > 0 ? siblings[at - 1] : undefined;
  const next = at >= 0 ? siblings[at + 1] : undefined;

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // The arrows seek inside a player.
      if (e.target instanceof HTMLMediaElement) return;
      if (e.key === "ArrowLeft" && prev) onShow(prev);
      if (e.key === "ArrowRight" && next) onShow(next);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [prev, next, onShow]);

  return (
    <Modal
      open
      onClose={onClose}
      title={name}
      width={900}
      footer={
        <>
          {siblings.length > 1 && at >= 0 && (
            <span className="mr-auto flex items-center gap-1 text-[13px] tabular-nums text-ink-faint">
              <IconButton label={t.prevFile} variant="ghost" size="sm" disabled={!prev} onClick={() => prev && onShow(prev)}><IconChevronLeft size={14} /></IconButton>
              {at + 1}/{siblings.length}
              <IconButton label={t.nextFile} variant="ghost" size="sm" disabled={!next} onClick={() => next && onShow(next)}><IconChevronRight size={14} /></IconButton>
            </span>
          )}
          <Button variant="ghost" onClick={onCopyLink}><IconLink size={14} /> {t.copyLink}</Button>
          <Button variant="ghost" onClick={onDownload}><IconDownload size={14} /> {tr().fm.download}</Button>
        </>
      }
    >
      {kind === "image" ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={url} alt={name} className="mx-auto max-h-[68vh] rounded-md" />
      ) : kind === "video" ? (
        <video key={url} src={url} controls className="mx-auto max-h-[68vh] w-full rounded-md bg-surface-sunken" />
      ) : kind === "audio" ? (
        <audio key={url} src={url} controls className="w-full" />
      ) : isPlainText(file) ? (
        <TextPreview key={url} url={url} />
      ) : (
        <iframe key={url} src={url} title={name} className="h-[68vh] w-full rounded-md border border-line" />
      )}
    </Modal>
  );
}

function TextPreview({ url }: { url: string }) {
  const text = useQuery({
    queryKey: ["file-text", url],
    queryFn: async () => {
      const res = await fetch(url, { cache: "no-store" });
      if (!res.ok) throw new Error(tr().fx.textFailed);
      return res.text();
    },
  });
  if (text.isLoading) return <Skeleton className="h-40 w-full" />;
  if (text.isError) return <p className="text-[13px] text-danger">{tr().fx.textFailed}</p>;
  return <pre className="max-h-[68vh] overflow-auto whitespace-pre-wrap break-words rounded-md bg-surface-sunken p-3 font-mono text-[13px] text-ink">{text.data}</pre>;
}

/** Asks what to do with uploads whose names are taken; null cancels the upload. */
export function ConflictModal({ names, onChoose }: { names: string[]; onChoose: (c: "both" | "version" | null) => void }) {
  const t = tr().fx;
  return (
    <Modal
      open
      onClose={() => onChoose(null)}
      title={t.conflictTitle(names.length)}
      footer={
        <>
          <Button variant="ghost" onClick={() => onChoose(null)}>{tr().fm.cancel}</Button>
          <Button onClick={() => onChoose("version")}>{t.asNewVersion}</Button>
          <Button variant="primary" onClick={() => onChoose("both")}>{t.keepBoth}</Button>
        </>
      }
    >
      <p className="text-[14px] text-ink-2">{t.conflictDesc}</p>
      <ul className="mt-2 max-h-48 overflow-y-auto text-[14px] text-ink">
        {names.map((n, i) => <li key={i} className="truncate py-0.5">{n}</li>)}
      </ul>
    </Modal>
  );
}

export function VersionsModal({ ws, file, isManager, onClose }: { ws: string; file: FileResponse; isManager: boolean; onClose: () => void }) {
  const versions = useFileVersions(ws, file.id);
  const m = useFileMutations(ws);
  const toast = useToast();
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);

  const addVersion = async (f: File) => {
    setBusy(true);
    try {
      const up = await presignAndUpload(ws, f);
      await m.addVersion.mutateAsync({ id: file.id, body: { objectName: up.objectName, contentType: up.contentType, sizeBytes: up.sizeBytes } });
      toast.success(tr().fm.versionUploaded);
    } catch (e) {
      toast.error(e);
    } finally {
      setBusy(false);
    }
  };
  const restore = async (versionId: string) => {
    try {
      await m.restoreVersion.mutateAsync({ id: file.id, versionId });
      toast.success(tr().fm.versionRestored);
    } catch (e) {
      toast.error(e);
    }
  };

  return (
    <Modal
      open
      onClose={onClose}
      title={tr().fm.versionsOf(file.name)}
      width={560}
      footer={
        isManager ? (
          <>
            <input ref={input} type="file" hidden onChange={(e) => { if (e.target.files?.[0]) addVersion(e.target.files[0]); e.target.value = ""; }} />
            <Button variant="primary" loading={busy} onClick={() => input.current?.click()}><IconUpload size={14} /> {tr().fm.uploadVersion}</Button>
          </>
        ) : undefined
      }
    >
      {versions.isLoading && <Skeleton className="h-16 w-full" />}
      {versions.data && versions.data.length === 0 && <p className="text-[13px] text-ink-muted">{tr().fm.noVersions}</p>}
      <ul className="flex flex-col gap-1">
        {versions.data?.map((v, i) => (
          <li key={v.id} className="flex items-center gap-2 rounded-md bg-surface-sunken px-2.5 py-1.5">
            <IconClock size={14} className="text-ink-faint" />
            <div className="min-w-0 flex-1">
              <p className="text-[13px] text-ink">
                {tr().fm.versionN(versions.data!.length - i)}{v.isCurrent && ` · ${tr().fm.current}`} · <span className="tabular-nums text-[12px] text-ink-faint">{fmtBytes(v.sizeBytes)}</span>
              </p>
              <p className="text-[12px] text-ink-faint">{new Date(v.createdAt).toLocaleString(dateLocale())}{v.createdByName && ` · ${v.createdByName}`}</p>
            </div>
            <IconButton
              label={tr().fm.download}
              variant="ghost"
              size="sm"
              onClick={() => downloadOne({ ...file, url: v.url }).catch(() => toast.error(tr().fx.downloadFailed))}
            >
              <IconDownload size={14} />
            </IconButton>
            {isManager && !v.isCurrent && <Button size="sm" variant="ghost" onClick={() => restore(v.id)}>{tr().fm.restore}</Button>}
          </li>
        ))}
      </ul>
    </Modal>
  );
}

export function SettingsModal({ ws, current, onClose }: { ws: string; current?: { maxFileSizeMb: number; allowedTypes: string }; onClose: () => void }) {
  const m = useFileMutations(ws);
  const toast = useToast();
  const [maxMB, setMaxMB] = useState(String(current?.maxFileSizeMb ?? 50));
  const [types, setTypes] = useState(current?.allowedTypes ?? "");
  const save = async () => {
    const n = parseInt(maxMB, 10);
    if (!n || n < 1 || n > 5000) return toast.error(tr().fm.maxSizeRange);
    try {
      await m.saveSettings.mutateAsync({ maxFileSizeMb: n, allowedTypes: types.trim() });
      toast.success(tr().fm.settingsSaved);
      onClose();
    } catch (e) {
      toast.error(e);
    }
  };
  return (
    <Modal
      open
      onClose={onClose}
      title={tr().fm.uploadSettings}
      description={tr().fm.settingsDesc}
      footer={<><Button variant="ghost" onClick={onClose}>{tr().fm.cancel}</Button><Button variant="primary" loading={m.saveSettings.isPending} onClick={save}>{tr().fm.save}</Button></>}
    >
      <div className="flex flex-col gap-3">
        <Field label={tr().fm.maxSize}>{(p) => <Input {...p} type="number" min={1} max={5000} value={maxMB} onChange={(e) => setMaxMB(e.target.value)} />}</Field>
        <Field label={tr().fm.allowedTypes} hint={tr().fm.allowedHint}>{(p) => <Input {...p} value={types} onChange={(e) => setTypes(e.target.value)} placeholder="pdf,png,jpg,docx" />}</Field>
      </div>
    </Modal>
  );
}

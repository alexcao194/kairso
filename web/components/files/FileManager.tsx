"use client";

import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent, type MouseEvent, type ReactNode } from "react";
import type { FileResponse, TreeNode } from "@/lib/api/schema";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { useToast } from "@/lib/toast/ToastProvider";
import { useConfirm } from "@/components/ui/Confirm";
import { useFileMutations, useFileSettings, useFileTree, type ItemRef } from "@/lib/hooks/files";
import { useSetUrlParams, useUrlState } from "@/lib/hooks/useUrlState";
import {
  buildIndex, canPreview, FILTER_KINDS, fileKind, filesUnder, normalize, sortFiles, sortFolders, zipName,
  type FileKind, type SortDir, type SortKey,
} from "@/lib/domain/files";
import { useT } from "@/lib/i18n";
import { Button, IconButton } from "@/components/ui/Button";
import { ContextMenu, Menu } from "@/components/ui/Popover";
import { EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { SearchInput, Select } from "@/components/ui/form";
import {
  IconChevronDown, IconChevronRight, IconChevronUp, IconClock, IconColumns, IconDownload, IconEdit,
  IconClose, IconCopy, IconFile, IconFolder, IconGlobe, IconGrid, IconImage, IconLink, IconList, IconMaximize, IconPlus, IconSettings, IconTrash, IconUpload,
} from "@/components/icons";
import { FolderTree } from "./FolderTree";
import { FileDetails } from "./FileDetails";
import { GalleryView, GridView, itemKey, ListView, type ItemKind, type MenuItems, type ViewProps } from "./FileViews";
import { downloadOne, downloadZip, MAX_ZIP_MB } from "./download";
import { MoveModal } from "./MoveModal";
import { TrashView } from "./TrashView";
import { UploadPanel } from "./UploadPanel";
import { droppedItems, pickedItems, useUploads, type ConflictChoice } from "./useUploads";
import { ConflictModal, NewFolderModal, PreviewModal, RenameModal, SettingsModal, VersionsModal, type RenameTarget } from "./FileModals";

const DRAG_MIME = "application/x-kairso-file";
const VIEWS = ["grid", "list", "gallery"] as const;
type View = (typeof VIEWS)[number];
const SORTS: SortKey[] = ["name", "updated", "size", "type"];
const NONE: ReadonlySet<string> = new Set();
const refOf = (key: string): ItemRef => {
  const [kind, id] = key.split(":");
  return { kind: kind as ItemKind, id };
};
/** Kinds listed explicitly in the filter; anything else counts as "other". */
const NAMED_KINDS = new Set<FileKind>(FILTER_KINDS.filter((k) => k !== "other"));

const matchesKind = (f: FileResponse, filter: string) => {
  if (!filter) return true;
  const k = fileKind(f);
  return filter === "other" ? !NAMED_KINDS.has(k) : k === filter;
};

export function FileManager() {
  const { workspaceId: ws, can } = useWorkspace();
  const isManager = can("files.manage");
  const all = useT();
  const t = all.fx;
  const fm = all.fm;
  const toast = useToast();
  const confirm = useConfirm();
  const tree = useFileTree(ws);
  const settings = useFileSettings(ws);
  const m = useFileMutations(ws);

  // Navigation, view and filters live in the URL so reloads and shared links keep them.
  const setParams = useSetUrlParams();
  const [folderParam] = useUrlState("folder", "");
  const [viewParam] = useUrlState("view", "grid");
  const [sortParam] = useUrlState("sort", "name");
  const [dirParam] = useUrlState("dir", "asc");
  const [kindParam] = useUrlState("type", "");
  const [qParam] = useUrlState("q", "");
  const view: View = (VIEWS as readonly string[]).includes(viewParam) ? (viewParam as View) : "grid";
  const sort: SortKey = SORTS.includes(sortParam as SortKey) ? (sortParam as SortKey) : "name";
  const dir: SortDir = dirParam === "desc" ? "desc" : "asc";

  // Search box: local state, pushed to the URL after a short pause.
  const [query, setQuery] = useState(qParam);
  useEffect(() => setQuery(qParam), [qParam]);
  useEffect(() => {
    if (query === qParam) return;
    const h = setTimeout(() => setParams({ q: query.trim() ? query : null }), 250);
    return () => clearTimeout(h);
  }, [query, qParam, setParams]);

  const [fileParam] = useUrlState("file", "");
  const [trashParam] = useUrlState("trash", "");
  const trashOpen = isManager && trashParam === "1";

  const [selection, setSelection] = useState<ReadonlySet<string>>(NONE);
  /** Where a Shift+click range starts. */
  const anchor = useRef("");
  const [detailsOpen, setDetailsOpen] = useState(true);
  const [dropTarget, setDropTarget] = useState("");
  const [contentDrag, setContentDrag] = useState(false);
  const dragDepth = useRef(0);
  const fileInput = useRef<HTMLInputElement>(null);
  const folderInput = useRef<HTMLInputElement>(null);

  const [preview, setPreview] = useState<FileResponse | null>(null);
  const [versionsFor, setVersionsFor] = useState<FileResponse | null>(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [newFolderIn, setNewFolderIn] = useState<string | null>(null);
  const [rename, setRename] = useState<RenameTarget | null>(null);
  const [moving, setMoving] = useState<ItemRef[] | null>(null);
  const [context, setContext] = useState<{ x: number; y: number; items: MenuItems } | null>(null);
  const [conflict, setConflict] = useState<{ names: string[]; settle: (c: ConflictChoice) => void } | null>(null);
  const closeContext = useCallback(() => setContext(null), []);

  const uploads = useUploads(ws, (names) => new Promise((settle) => setConflict({ names, settle })));
  const upload = uploads.upload;

  const idx = useMemo(() => buildIndex(tree.data), [tree.data]);
  const current = folderParam ? idx.folders.get(folderParam) : undefined;
  const folderId = current ? folderParam : "";
  const searching = qParam.trim() !== "";

  const { folders, files } = useMemo(() => {
    let fs: TreeNode[];
    let fl: FileResponse[];
    if (searching) {
      const nq = normalize(qParam.trim());
      fs = [...idx.folders.values()].filter((i) => normalize(i.node.name ?? "").includes(nq)).map((i) => i.node);
      fl = idx.files.filter((x) => normalize(x.file.name).includes(nq)).map((x) => x.file);
    } else if (current) {
      fs = current.node.children ?? [];
      fl = current.node.files ?? [];
    } else {
      fs = tree.data?.folders ?? [];
      fl = tree.data?.rootFiles ?? [];
    }
    return {
      folders: kindParam ? [] : sortFolders(fs, sort, dir),
      files: sortFiles(fl.filter((f) => matchesKind(f, kindParam)), sort, dir),
    };
  }, [searching, qParam, idx, current, tree.data, kindParam, sort, dir]);

  // Only what is on screen counts as selected: a filter or a refresh can take items away.
  const order = useMemo(
    () => [...folders.filter((n) => n.kind === "custom").map((n) => itemKey("folder", n.id ?? "")), ...files.map((f) => itemKey("file", f.id))],
    [folders, files],
  );
  const picked = useMemo(() => new Set(order.filter((k) => selection.has(k))), [order, selection]);
  const only = picked.size === 1 ? refOf([...picked][0]) : undefined;
  const selected = only?.kind === "file" ? files.find((f) => f.id === only.id) : undefined;

  // A link to a file opens its folder with the file selected.
  const loaded = !!tree.data;
  useEffect(() => {
    if (!fileParam || !loaded) return;
    const hit = idx.files.find((x) => x.file.id === fileParam)?.file;
    if (hit) {
      setSelection(new Set([itemKey("file", hit.id)]));
      setDetailsOpen(true);
    } else toast.error(t.fileMissing);
    setParams({ file: null, trash: null, ...(hit ? { folder: hit.folderId ?? null, q: null, type: null } : {}) });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [fileParam, loaded]);

  // ---- actions ----

  const openFolder = (id: string) => {
    setSelection(NONE);
    setQuery("");
    setParams({ folder: id || null, q: null, trash: null });
  };
  const openTrash = () => {
    setSelection(NONE);
    setQuery("");
    setParams({ trash: "1", folder: null, q: null, type: null });
  };

  const openFile = (f: FileResponse) => {
    if (canPreview(f)) setPreview(f);
    else window.open(f.url, "_blank", "noopener");
  };

  const copy = (text: string, done: string) =>
    navigator.clipboard.writeText(text).then(() => toast.success(done), () => toast.error(t.copyFailed));
  const copyLink = (kind: ItemKind, id: string) =>
    copy(`${window.location.origin}/files?${new URLSearchParams({ ws, [kind]: id })}`, t.linkCopied);
  const copyDirectLink = (f: FileResponse) => copy(new URL(f.url, window.location.origin).href, t.directLinkCopied);

  const download = async (items: ItemRef[], name: string) => {
    const list = items.flatMap(({ kind, id }) => {
      if (kind === "folder") {
        const node = idx.folders.get(id)?.node;
        return node ? filesUnder(node) : [];
      }
      const file = idx.files.find((x) => x.file.id === id)?.file;
      return file ? [{ file, path: zipName(file.name) }] : [];
    });
    if (!list.length) return toast.info(t.emptyFolder);
    if (items.length === 1 && items[0].kind === "file") {
      // Without access to the bytes (a storage server that refuses it) the browser still opens the file.
      return downloadOne(list[0].file).catch(() => { window.open(list[0].file.url, "_blank", "noopener"); });
    }
    if (list.reduce((n, x) => n + x.file.sizeBytes, 0) > MAX_ZIP_MB * 1024 * 1024) return toast.error(t.zipTooBig(MAX_ZIP_MB));
    toast.info(t.preparingDownload);
    try {
      await downloadZip(list, zipName(name));
    } catch {
      toast.error(t.downloadFailed);
    }
  };

  const duplicate = async (id: string) => {
    try {
      const f = await m.copyFile.mutateAsync(id);
      toast.success(t.duplicated);
      setSelection(new Set([itemKey("file", f.id)]));
    } catch (e) {
      toast.error(e);
    }
  };

  const togglePublic = async (kind: "folder" | "file", id: string, val: boolean) => {
    try {
      if (kind === "file") await m.updateFile.mutateAsync({ id, body: { isPublic: val } });
      else await m.updateFolder.mutateAsync({ id, body: { isPublic: val } });
    } catch (e) {
      toast.error(e);
    }
  };

  const remove = async (items: ItemRef[], name = "") => {
    const withFolder = items.some((i) => i.kind === "folder");
    const ok = await confirm({
      title: items.length === 1 ? fm.confirmDelete(items[0].kind === "file", name) : t.confirmDeleteMany(items.length),
      message: `${withFolder ? `${fm.deleteFolderDesc} ` : ""}${t.trashNote}`,
      danger: true,
    });
    if (!ok) return;
    try {
      await m.deleteItems.mutateAsync(items);
      setSelection(NONE);
      if (items.some((i) => i.kind === "folder" && i.id === folderId)) openFolder(current?.node.parentId ?? "");
      toast.success(t.movedToTrash);
    } catch (e) {
      toast.error(e);
    }
  };

  const nameOf = (it: ItemRef) => (it.kind === "file" ? idx.files.find((x) => x.file.id === it.id)?.file.name : idx.folders.get(it.id)?.node.name) ?? "";
  const removePicked = () => {
    const items = [...picked].map(refOf);
    return remove(items, nameOf(items[0]));
  };

  // ---- selection ----

  const toggle = (kind: ItemKind, id: string) => {
    const key = itemKey(kind, id);
    const next = new Set(picked);
    if (!next.delete(key)) next.add(key);
    anchor.current = key;
    setSelection(next);
  };

  const pick = (e: MouseEvent, kind: ItemKind, id: string) => {
    const key = itemKey(kind, id);
    const can = order.includes(key);
    if (can && (e.metaKey || e.ctrlKey)) return toggle(kind, id);
    if (can && e.shiftKey) {
      const from = order.indexOf(anchor.current);
      const to = order.indexOf(key);
      return setSelection(new Set(order.slice(Math.min(from < 0 ? to : from, to), Math.max(from, to) + 1)));
    }
    if (kind === "folder") return openFolder(id);
    anchor.current = key;
    setSelection(new Set([key]));
    setDetailsOpen(true);
    // No double tap on touch screens, and small ones have no details panel.
    if (window.matchMedia("(hover: none)").matches) {
      const f = files.find((x) => x.id === id);
      if (f) openFile(f);
    }
  };

  const toggleAll = () => setSelection(picked.size === order.length ? NONE : new Set(order));

  // Keyboard: Ctrl/Cmd+A, Delete, F2, Esc.
  const keys = useRef<(e: KeyboardEvent) => void>(() => {});
  useEffect(() => {
    keys.current = (e) => {
      const el = e.target as HTMLElement | null;
      const typing = el?.isContentEditable || el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement || (el instanceof HTMLInputElement && el.type !== "checkbox");
      if (typing || trashOpen || context || document.querySelector("dialog[open], [role=menu]")) return;
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "a" && order.length) {
        e.preventDefault();
        setSelection(new Set(order));
      } else if (e.key === "Escape" && picked.size) setSelection(NONE);
      else if (isManager && (e.key === "Delete" || (e.metaKey && e.key === "Backspace")) && picked.size) {
        e.preventDefault();
        removePicked();
      } else if (isManager && e.key === "F2" && only) {
        e.preventDefault();
        setRename({ ...only, name: nameOf(only) });
      }
    };
  });
  useEffect(() => {
    const on = (e: KeyboardEvent) => keys.current(e);
    window.addEventListener("keydown", on);
    return () => window.removeEventListener("keydown", on);
  }, []);

  // ---- drag & drop: OS files upload, internal items move ----

  const isFileDrag = (e: DragEvent) => Array.from(e.dataTransfer.types).includes("Files");

  const dropInto = async (e: DragEvent, target: string) => {
    e.preventDefault();
    e.stopPropagation();
    setDropTarget("");
    setContentDrag(false);
    dragDepth.current = 0;
    if (!isManager) return;
    if (isFileDrag(e)) return upload(await droppedItems(e.dataTransfer), target);
    const raw = e.dataTransfer.getData(DRAG_MIME);
    if (!raw) return;
    try {
      const items = (JSON.parse(raw) as ItemRef[]).filter((it) => it.id !== target);
      if (!items.length) return;
      await m.moveItems.mutateAsync({ items, target });
      setSelection(NONE);
      toast.success(fm.moved);
    } catch (err) {
      toast.error(err);
    }
  };

  const folderDragOver = (e: DragEvent, id: string) => {
    if (!isManager) return;
    e.preventDefault();
    e.stopPropagation();
    setDropTarget(id || "__root__");
  };

  const startDrag = (e: DragEvent, kind: ItemKind, id: string) => {
    if (!isManager) return;
    // Dragging one of the selected items moves them all.
    const items = picked.has(itemKey(kind, id)) ? [...picked].map(refOf) : [{ kind, id }];
    e.dataTransfer.setData(DRAG_MIME, JSON.stringify(items));
    e.dataTransfer.effectAllowed = "move";
  };

  // ---- menus ----

  const fileMenu = (f: FileResponse): MenuItems => [
    { label: canPreview(f) ? fm.preview : t.open, icon: <IconMaximize size={14} />, onSelect: () => openFile(f) },
    { label: fm.download, icon: <IconDownload size={14} />, onSelect: () => download([{ kind: "file", id: f.id }], f.name) },
    { label: t.copyLink, icon: <IconLink size={14} />, onSelect: () => copyLink("file", f.id) },
    ...(isManager ? [{ label: t.copyDirectLink, icon: <IconGlobe size={14} />, onSelect: () => copyDirectLink(f) }] : []),
    { label: fm.versions, icon: <IconClock size={14} />, onSelect: () => setVersionsFor(f) },
    ...(isManager
      ? [
          { label: f.isPublic ? t.private : t.public, icon: <IconGlobe size={14} />, onSelect: () => togglePublic("file", f.id, !f.isPublic) },
          { label: fm.rename, icon: <IconEdit size={14} />, onSelect: () => setRename({ kind: "file" as const, id: f.id, name: f.name }) },
          { label: t.move, icon: <IconFolder size={14} />, onSelect: () => setMoving([{ kind: "file", id: f.id }]) },
          { label: t.duplicate, icon: <IconCopy size={14} />, onSelect: () => duplicate(f.id) },
          { label: fm.delete, icon: <IconTrash size={14} />, danger: true, separated: true, onSelect: () => remove([{ kind: "file", id: f.id }], f.name) },
        ]
      : []),
  ];

  const folderMenu = (n: TreeNode): MenuItems => {
    const id = n.id ?? "";
    const custom = n.kind === "custom";
    return [
      { label: t.open, icon: <IconFolder size={14} />, onSelect: () => openFolder(id) },
      { label: fm.download, icon: <IconDownload size={14} />, onSelect: () => download([{ kind: "folder", id }], n.name ?? "") },
      { label: t.copyLink, icon: <IconLink size={14} />, onSelect: () => copyLink("folder", id) },
      ...(isManager
        ? [
            { label: fm.newSubfolder, icon: <IconPlus size={14} />, onSelect: () => setNewFolderIn(id) },
            { label: n.isPublic ? t.private : t.public, icon: <IconGlobe size={14} />, onSelect: () => togglePublic("folder", id, !n.isPublic) },
            ...(custom
              ? [
                  { label: fm.rename, icon: <IconEdit size={14} />, onSelect: () => setRename({ kind: "folder" as const, id, name: n.name ?? "" }) },
                  { label: t.move, icon: <IconFolder size={14} />, onSelect: () => setMoving([{ kind: "folder" as const, id }]) },
                  { label: fm.delete, icon: <IconTrash size={14} />, danger: true, separated: true, onSelect: () => remove([{ kind: "folder", id }], n.name ?? "") },
                ]
              : []),
          ]
        : []),
    ];
  };

  const currentName = current?.node.name ?? t.allFiles;

  const pickedMenu = (): MenuItems => {
    const items = [...picked].map(refOf);
    return [
      { label: fm.download, icon: <IconDownload size={14} />, onSelect: () => download(items, currentName) },
      ...(isManager
        ? [
            { label: t.move, icon: <IconFolder size={14} />, onSelect: () => setMoving(items) },
            { label: fm.delete, icon: <IconTrash size={14} />, danger: true, separated: true, onSelect: removePicked },
          ]
        : []),
    ];
  };

  const openContext = (e: MouseEvent, kind: ItemKind, id: string) => {
    e.preventDefault();
    const key = itemKey(kind, id);
    let items: MenuItems = [];
    if (picked.size > 1 && picked.has(key)) items = pickedMenu();
    else {
      setSelection(order.includes(key) ? new Set([key]) : NONE);
      const f = kind === "file" ? files.find((x) => x.id === id) : undefined;
      const n = kind === "folder" ? idx.folders.get(id)?.node : undefined;
      if (f) items = fileMenu(f);
      else if (n) items = folderMenu(n);
    }
    if (items.length) setContext({ x: e.clientX, y: e.clientY, items });
  };

  // ---- render ----

  if (tree.isLoading) {
    return (
      <div className="flex flex-col gap-2 p-4">
        {[0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-row w-full" />)}
      </div>
    );
  }
  if (tree.isError) return <ErrorState error={tree.error} onRetry={() => tree.refetch()} />;

  const viewProps: ViewProps = {
    folders, files, idx, selection: picked, showPath: searching, isManager, dropTarget, sort, dir,
    onSort: (k) => setParams(k === sort ? { dir: dir === "asc" ? "desc" : null } : { sort: k === "name" ? null : k, dir: null }),
    onPick: pick,
    onToggle: toggle,
    onToggleAll: toggleAll,
    onContext: openContext,
    onOpen: openFile,
    onOpenFolder: openFolder,
    fileMenu,
    folderMenu,
    onFileDragStart: (e, f) => startDrag(e, "file", f.id),
    onFolderDragStart: (e, n) => n.kind === "custom" && startDrag(e, "folder", n.id ?? ""),
    onFolderDragOver: folderDragOver,
    onFolderDragLeave: () => setDropTarget(""),
    onFolderDrop: dropInto,
  };

  const crumbs = current?.path ?? [];
  const nothingHere = folders.length === 0 && files.length === 0;
  const showDetails = detailsOpen && !!selected && !trashOpen;

  return (
    <div className="flex h-full min-h-0">
      {/* Folder tree */}
      <div className={`w-[240px] shrink-0 overflow-y-auto border-r border-line bg-surface p-2 ${showDetails ? "max-xl:hidden" : "max-md:hidden"}`}>
        <FolderTree
          folders={tree.data?.folders ?? []}
          idx={idx}
          current={folderId}
          dropTarget={dropTarget}
          onOpen={openFolder}
          onDragOver={folderDragOver}
          onDragLeave={() => setDropTarget("")}
          onDrop={dropInto}
          onOpenTrash={isManager ? openTrash : undefined}
          trashOpen={trashOpen}
        />
      </div>

      <div className="flex min-w-0 flex-1 flex-col bg-surface">
        {/* Header: breadcrumb + primary actions */}
        <div className="flex min-h-toolbar flex-wrap items-center gap-2 border-b border-line px-4 py-1.5">
          <nav aria-label={t.location} className="flex min-w-0 flex-1 items-center gap-1 text-[14px]">
            <CrumbButton onClick={() => openFolder("")} current={!searching && !trashOpen && crumbs.length === 0}>{t.allFiles}</CrumbButton>
            {trashOpen && (
              <span className="flex min-w-0 items-center gap-1">
                <IconChevronRight size={12} className="shrink-0 text-ink-faint" />
                <CrumbButton onClick={openTrash} current>{t.trash}</CrumbButton>
              </span>
            )}
            {crumbs.map((n, i) => (
              <span key={n.id} className="flex min-w-0 items-center gap-1">
                <IconChevronRight size={12} className="shrink-0 text-ink-faint" />
                <CrumbButton onClick={() => openFolder(n.id ?? "")} current={!searching && i === crumbs.length - 1}>{n.name}</CrumbButton>
              </span>
            ))}
          </nav>
          {isManager && !trashOpen && (
            <div className="flex items-center gap-1.5">
              <input ref={fileInput} type="file" multiple hidden onChange={(e) => { if (e.target.files) upload(pickedItems(e.target.files), folderId); e.target.value = ""; }} />
              <input
                ref={(el) => { folderInput.current = el; el?.setAttribute("webkitdirectory", ""); }}
                type="file"
                multiple
                hidden
                onChange={(e) => { if (e.target.files) upload(pickedItems(e.target.files), folderId); e.target.value = ""; }}
              />
              <IconButton label={t.trash} variant="ghost" size="sm" className="md:hidden" onClick={openTrash}><IconTrash size={15} /></IconButton>
              <Button size="sm" variant="ghost" onClick={() => setNewFolderIn(folderId)}><IconPlus size={14} /> {fm.folder}</Button>
              <Menu
                align="end"
                trigger={({ ref, onClick, open, ...p }) => <Button size="sm" variant="primary" ref={ref} onClick={onClick} data-open={open || undefined} {...p}><IconUpload size={14} /> {fm.upload} <IconChevronDown size={12} /></Button>}
                items={[
                  { label: t.uploadFiles, icon: <IconFile size={14} />, onSelect: () => fileInput.current?.click() },
                  { label: t.uploadFolder, icon: <IconFolder size={14} />, onSelect: () => folderInput.current?.click() },
                ]}
              />
              <IconButton label={fm.uploadSettings} variant="ghost" size="sm" onClick={() => setSettingsOpen(true)}><IconSettings size={15} /></IconButton>
            </div>
          )}
        </div>

        {/* Toolbar: search, type, sort, view; with items selected, what can be done with them */}
        {!trashOpen && (picked.size > 1 || only?.kind === "folder") && (
          <div role="toolbar" aria-label={t.selected(picked.size)} className="flex min-h-toolbar flex-wrap items-center gap-1.5 border-b border-line bg-accent-soft px-4 py-1.5">
            <IconButton label={t.clearSelection} variant="ghost" size="sm" onClick={() => setSelection(NONE)}><IconClose size={14} /></IconButton>
            <span className="mr-2 text-[14px] font-semibold text-accent-ink" aria-live="polite">{t.selected(picked.size)}</span>
            {picked.size < order.length && <Button size="sm" variant="ghost" onClick={toggleAll}>{t.selectAll}</Button>}
            <span className="flex-1" />
            <Button size="sm" variant="ghost" onClick={() => download([...picked].map(refOf), currentName)}><IconDownload size={13} /> {fm.download}</Button>
            {isManager && (
              <>
                <Button size="sm" variant="ghost" onClick={() => setMoving([...picked].map(refOf))}><IconFolder size={13} /> {t.move}</Button>
                <Button size="sm" variant="ghost" className="text-danger!" loading={m.deleteItems.isPending} onClick={removePicked}><IconTrash size={13} /> {fm.delete}</Button>
              </>
            )}
          </div>
        )}
        {!trashOpen && !(picked.size > 1 || only?.kind === "folder") && <div className="flex min-h-toolbar flex-wrap items-center gap-2 border-b border-line px-4 py-1.5">
          <SearchInput value={query} onChange={setQuery} placeholder={t.search} label={t.search} className="w-64 max-sm:w-full" />
          <Select small aria-label={t.type} value={kindParam} onChange={(e) => setParams({ type: e.target.value || null })} className="w-40">
            <option value="">{t.typeAll}</option>
            {FILTER_KINDS.map((k) => <option key={k} value={k}>{t.kind[k]}</option>)}
          </Select>
          <div className="flex items-center gap-1">
            <Select small aria-label={t.sort} value={sort} onChange={(e) => setParams({ sort: e.target.value === "name" ? null : e.target.value })} className="w-48">
              {/* "Sắp xếp: …" so the control says what it is (a bare "Tên" + chevron read as a filter). */}
              <option value="name">{t.sort}: {t.sortName}</option>
              <option value="updated">{t.sort}: {t.sortUpdated}</option>
              <option value="size">{t.sort}: {t.sortSize}</option>
              <option value="type">{t.sort}: {t.sortType}</option>
            </Select>
            <Button size="sm" variant="ghost" aria-label={dir === "asc" ? t.asc : t.desc} onClick={() => setParams({ dir: dir === "asc" ? "desc" : null })}>
              {dir === "asc" ? <IconChevronUp size={14} /> : <IconChevronDown size={14} />} {dir === "asc" ? t.asc : t.desc}
            </Button>
          </div>
          <span className="flex-1" />
          <span className="text-[13px] text-ink-faint max-sm:hidden">
            {searching ? t.searchResults(folders.length + files.length, qParam.trim()) : t.items(folders.length, files.length)}
          </span>
          <div role="group" aria-label={t.view} className="flex items-center gap-0.5">
            <ViewButton active={view === "grid"} label={t.viewGrid} onClick={() => setParams({ view: null })}><IconGrid size={14} /></ViewButton>
            <ViewButton active={view === "list"} label={t.viewList} onClick={() => setParams({ view: "list" })}><IconList size={14} /></ViewButton>
            <ViewButton active={view === "gallery"} label={t.viewGallery} onClick={() => setParams({ view: "gallery" })}><IconImage size={14} /></ViewButton>
          </div>
          {selected && !detailsOpen && (
            <IconButton label={t.showDetails} variant="ghost" size="sm" onClick={() => setDetailsOpen(true)}><IconColumns size={15} /></IconButton>
          )}
        </div>}

        {/* Content: drop OS files anywhere to upload into the current folder */}
        {trashOpen ? <div className="min-h-0 flex-1 overflow-auto"><TrashView ws={ws} /></div> : (
        <div className="relative flex min-h-0 flex-1 flex-col">
        <div
          className="relative min-h-0 flex-1 overflow-auto"
          onDragEnter={(e) => {
            if (!isManager || !isFileDrag(e)) return;
            dragDepth.current += 1;
            setContentDrag(true);
          }}
          onDragLeave={(e) => {
            if (!isManager || !isFileDrag(e)) return;
            dragDepth.current = Math.max(0, dragDepth.current - 1);
            if (dragDepth.current === 0) setContentDrag(false);
          }}
          onDragOver={(e) => {
            if (isManager && isFileDrag(e)) e.preventDefault();
          }}
          onDrop={(e) => dropInto(e, folderId)}
          onClick={(e) => {
            if (e.target === e.currentTarget) setSelection(NONE);
          }}
        >
          <div className={view === "list" ? "" : "p-4"}>
            {nothingHere ? (
              <EmptyState
                className="py-16"
                icon={<IconFolder size={28} />}
                title={searching ? t.emptySearch : kindParam ? t.emptyFiltered : t.emptyFolder}
                description={searching || kindParam ? undefined : isManager ? t.emptyFolderManager : t.emptyFolderMember}
                action={isManager && !searching && !kindParam ? <Button variant="primary" onClick={() => fileInput.current?.click()}><IconUpload size={14} /> {fm.upload}</Button> : undefined}
              />
            ) : view === "list" ? (
              <ListView {...viewProps} />
            ) : view === "gallery" ? (
              <div className="flex flex-col gap-5">
                {folders.length > 0 && <GridView {...viewProps} files={[]} />}
                <GalleryView {...viewProps} />
              </div>
            ) : (
              <GridView {...viewProps} />
            )}
          </div>

          {contentDrag && (
            <div className="pointer-events-none absolute inset-2 grid place-items-center rounded-xl border-2 border-dashed border-accent bg-accent-soft/80">
              <p className="flex items-center gap-2 text-[15px] font-semibold text-accent-ink">
                <IconUpload size={18} /> {t.dropHere(currentName)}
              </p>
            </div>
          )}
        </div>
        <UploadPanel jobs={uploads.jobs} busy={uploads.busy} onRetry={uploads.retry} onClose={uploads.clear} />
        </div>
        )}
      </div>

      {showDetails && selected && (
        <FileDetails
          file={selected}
          idx={idx}
          isManager={isManager}
          onClose={() => setDetailsOpen(false)}
          onOpen={() => openFile(selected)}
          onVersions={() => setVersionsFor(selected)}
          onRename={() => setRename({ kind: "file", id: selected.id, name: selected.name })}
          onDelete={() => remove([{ kind: "file", id: selected.id }], selected.name)}
          onDownload={() => download([{ kind: "file", id: selected.id }], selected.name)}
          onCopyLink={() => copyLink("file", selected.id)}
          onCopyDirectLink={() => copyDirectLink(selected)}
          onMove={() => setMoving([{ kind: "file", id: selected.id }])}
          onDuplicate={() => duplicate(selected.id)}
          onTogglePublic={(v) => togglePublic("file", selected.id, v)}
          onOpenFolder={openFolder}
        />
      )}

      {newFolderIn !== null && <NewFolderModal ws={ws} parentId={newFolderIn} onClose={() => setNewFolderIn(null)} />}
      {rename && <RenameModal target={rename} onClose={() => setRename(null)} />}
      {preview && (
        <PreviewModal
          file={preview}
          siblings={files.filter(canPreview)}
          onShow={setPreview}
          onDownload={() => download([{ kind: "file", id: preview.id }], preview.name)}
          onCopyLink={() => copyLink("file", preview.id)}
          onClose={() => setPreview(null)}
        />
      )}
      {moving && <MoveModal ws={ws} folders={tree.data?.folders ?? []} items={moving} onClose={() => setMoving(null)} onMoved={() => setSelection(NONE)} />}
      {conflict && <ConflictModal names={conflict.names} onChoose={(c) => { setConflict(null); conflict.settle(c); }} />}
      {context && <ContextMenu at={context} items={context.items} onClose={closeContext} />}
      {versionsFor && <VersionsModal ws={ws} file={versionsFor} isManager={isManager} onClose={() => setVersionsFor(null)} />}
      {settingsOpen && <SettingsModal ws={ws} current={settings.data} onClose={() => setSettingsOpen(false)} />}
    </div>
  );
}

function CrumbButton({ children, onClick, current }: { children: ReactNode; onClick: () => void; current: boolean }) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-current={current ? "page" : undefined}
      className={`max-w-56 truncate rounded px-1 py-0.5 ${current ? "font-semibold text-ink" : "text-ink-muted hover:bg-hover hover:text-ink"}`}
    >
      {children}
    </button>
  );
}

function ViewButton({ active, label, onClick, children }: { active: boolean; label: string; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={active}
      aria-label={label}
      title={label}
      onClick={onClick}
      className={`grid h-6 w-7 place-items-center rounded ${active ? "bg-accent-soft text-accent-ink" : "text-ink-muted hover:bg-hover hover:text-ink"}`}
    >
      {children}
    </button>
  );
}

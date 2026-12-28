"use client";

import type { TrashItemResponse, TrashRequest } from "@/lib/api/schema";
import { fmtRelative } from "@/lib/domain/format";
import { useFileMutations, useFileTrash } from "@/lib/hooks/files";
import { useToast } from "@/lib/toast/ToastProvider";
import { useT } from "@/lib/i18n";
import { fmtBytes } from "@/lib/upload";
import { Button, IconButton } from "@/components/ui/Button";
import { useConfirm } from "@/components/ui/Confirm";
import { EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { IconTile } from "@/components/ui/IconTile";
import { IconFolder, IconTrash, IconUndo } from "@/components/icons";
import { FileGlyph } from "./FileViews";

const request = (items: TrashItemResponse[]): TrashRequest => ({
  fileIds: items.filter((i) => i.kind === "file").map((i) => i.id),
  folderIds: items.filter((i) => i.kind === "folder").map((i) => i.id),
});

/** Deleted files and folders: restore them or delete them for good. */
export function TrashView({ ws }: { ws: string }) {
  const all = useT();
  const t = all.fx;
  const toast = useToast();
  const confirm = useConfirm();
  const trash = useFileTrash(ws, true);
  const m = useFileMutations(ws);
  const items = trash.data ?? [];
  const busy = m.restoreTrash.isPending || m.purgeTrash.isPending;

  const restore = async (list: TrashItemResponse[]) => {
    try {
      await m.restoreTrash.mutateAsync(request(list));
      toast.success(t.restored);
    } catch (e) {
      toast.error(e);
    }
  };
  const purge = async (list: TrashItemResponse[]) => {
    const title = list.length === 1 ? `${t.deleteForever}: ${list[0].name}?` : t.confirmPurge(list.length);
    if (!(await confirm({ title, message: t.purgeDesc, confirmLabel: t.deleteForever, danger: true }))) return;
    try {
      await m.purgeTrash.mutateAsync(request(list));
      toast.success(all.fm.deleted);
    } catch (e) {
      toast.error(e);
    }
  };

  if (trash.isLoading) return <div className="p-4"><Skeleton className="h-row w-full" /></div>;
  if (trash.isError) return <ErrorState error={trash.error} onRetry={() => trash.refetch()} />;
  if (!items.length) return <EmptyState className="py-16" icon={<IconTrash size={28} />} title={t.trashEmpty} />;
  return (
    <>
      <div className="flex justify-end px-4 py-2">
        <Button size="sm" variant="ghost" className="text-danger!" disabled={busy} onClick={() => purge(items)}><IconTrash size={13} /> {t.emptyTrash}</Button>
      </div>
      <table className="w-full min-w-[520px] border-collapse text-[14px]">
        <thead className="text-left text-[12px] font-medium text-ink-faint">
          <tr className="h-thead border-b border-line">
            <th className="pl-4 pr-2">{t.colName}</th>
            <th className="w-40 px-2 max-xl:hidden">{t.originalLocation}</th>
            <th className="w-28 whitespace-nowrap px-2 text-right">{t.colSize}</th>
            <th className="w-36 px-2 max-xl:hidden">{t.deletedBy}</th>
            <th className="w-32 px-2">{t.deletedAt}</th>
            <th className="w-40 px-2" />
          </tr>
        </thead>
        <tbody>
          {items.map((it) => (
            <tr key={it.id} className="h-row border-b border-line-row hover:bg-row-hover">
              <td className="max-w-0 pl-4 pr-2">
                <span className="flex items-center gap-2.5">
                  {it.kind === "folder" ? <IconTile hue="amber" size={24}><IconFolder size={13} /></IconTile> : <FileGlyph file={it} size={24} />}
                  <span className="min-w-0">
                    <span className="block truncate text-ink" title={it.name}>{it.name}</span>
                    {it.kind === "folder" && <span className="block text-[12px] text-ink-faint">{t.fileCount(it.fileCount)}</span>}
                  </span>
                </span>
              </td>
              <td className="max-w-40 truncate px-2 text-ink-2 max-xl:hidden">{it.location || t.allFiles}</td>
              <td className="px-2 text-right tabular-nums text-[13px] text-ink-2">{fmtBytes(it.sizeBytes)}</td>
              <td className="max-w-36 truncate px-2 text-ink-2 max-xl:hidden">{it.deletedByName || "—"}</td>
              <td className="px-2 text-ink-2">{fmtRelative(it.deletedAt)}</td>
              <td className="px-2">
                <span className="flex items-center justify-end gap-1">
                  <Button size="sm" variant="ghost" disabled={busy} onClick={() => restore([it])}><IconUndo size={13} /> {all.fm.restore}</Button>
                  <IconButton label={t.deleteForever} variant="ghost" size="sm" disabled={busy} onClick={() => purge([it])}><IconTrash size={14} /></IconButton>
                </span>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}

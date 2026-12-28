"use client";

import { useMemo, useState } from "react";
import type { TreeNode } from "@/lib/api/schema";
import { normalize } from "@/lib/domain/files";
import { useFileMutations, type ItemRef } from "@/lib/hooks/files";
import { useToast } from "@/lib/toast/ToastProvider";
import { useT } from "@/lib/i18n";
import { Button } from "@/components/ui/Button";
import { Modal } from "@/components/ui/Modal";
import { SearchInput } from "@/components/ui/form";
import { IconCheck, IconFolder, IconLayers } from "@/components/icons";

type Row = { id: string; name: string; depth: number; path: string };

/** Picks the folder to move items into. */
export function MoveModal({ ws, folders, items, onClose, onMoved }: { ws: string; folders: TreeNode[]; items: ItemRef[]; onClose: () => void; onMoved: () => void }) {
  const all = useT();
  const t = all.fx;
  const toast = useToast();
  const m = useFileMutations(ws);
  const [target, setTarget] = useState<string | null>(null);
  const [query, setQuery] = useState("");

  const rows = useMemo(() => {
    // A folder cannot go into itself or anything below it.
    const moving = new Set(items.filter((i) => i.kind === "folder").map((i) => i.id));
    const out: Row[] = [{ id: "", name: t.allFiles, depth: 0, path: "" }];
    const walk = (nodes: TreeNode[], depth: number, path: string[]) => {
      for (const n of nodes) {
        if (!n.id || moving.has(n.id)) continue;
        out.push({ id: n.id, name: n.name ?? "", depth, path: path.join(" / ") });
        walk(n.children ?? [], depth + 1, [...path, n.name ?? ""]);
      }
    };
    walk(folders, 1, []);
    return out;
  }, [folders, items, t.allFiles]);
  const q = normalize(query.trim());
  const shown = q ? rows.filter((r) => normalize(r.name).includes(q)) : rows;

  const move = async () => {
    if (target === null) return;
    try {
      await m.moveItems.mutateAsync({ items, target });
      toast.success(all.fm.moved);
      onMoved();
      onClose();
    } catch (e) {
      toast.error(e);
    }
  };

  return (
    <Modal
      open
      onClose={onClose}
      title={t.moveTitle(items.length)}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>{all.fm.cancel}</Button>
          <Button variant="primary" disabled={target === null} loading={m.moveItems.isPending} onClick={move}>{t.moveHere}</Button>
        </>
      }
    >
      <SearchInput value={query} onChange={setQuery} placeholder={t.findFolder} label={t.findFolder} />
      <ul role="listbox" aria-label={t.folderTree} className="mt-2 h-72 overflow-y-auto">
        {shown.map((r) => (
          <li key={r.id} role="none">
            <button
              type="button"
              role="option"
              aria-selected={target === r.id}
              onClick={() => setTarget(r.id)}
              style={{ paddingLeft: 8 + (q ? 0 : r.depth * 16) }}
              className={`flex min-h-9 w-full items-center gap-2 rounded-md pr-2 text-left text-[14px] ${target === r.id ? "bg-accent-soft text-accent-ink" : "text-ink hover:bg-hover"}`}
            >
              {r.id ? <IconFolder size={15} className="shrink-0 text-ink-faint" /> : <IconLayers size={15} className="shrink-0 text-ink-faint" />}
              <span className="min-w-0 flex-1 truncate">
                {r.name}
                {q && r.path && <span className="ml-2 text-[12px] text-ink-faint">{r.path}</span>}
              </span>
              {target === r.id && <IconCheck size={14} className="shrink-0" />}
            </button>
          </li>
        ))}
      </ul>
      {!shown.length && <p className="text-[13px] text-ink-faint">{t.noMoveTarget}</p>}
    </Modal>
  );
}

import type { FileResponse } from "@/lib/api/schema";
import { freeName } from "@/lib/domain/files";
import { triggerDownload } from "@/lib/download";
import { makeZip, type ZipEntry } from "@/lib/zip";

/** A ZIP is put together in memory. */
export const MAX_ZIP_MB = 1000;

// no-store: a copy cached by <img> has no CORS header, and reading it would be refused.
async function fetchFile(f: FileResponse): Promise<Blob> {
  const res = await fetch(f.url, { cache: "no-store" });
  if (!res.ok) throw new Error(String(res.status));
  return res.blob();
}

/** Saves one file under its own name (the storage names objects by ID). */
export async function downloadOne(f: FileResponse) {
  triggerDownload(await fetchFile(f), f.name);
}

export async function downloadZip(files: Array<{ file: FileResponse; path: string }>, name: string) {
  const taken = new Set<string>();
  const entries: ZipEntry[] = [];
  for (const { file, path } of files) {
    const cut = path.lastIndexOf("/") + 1;
    const dir = path.slice(0, cut);
    const names = new Set([...taken].filter((p) => p.startsWith(dir.toLowerCase())).map((p) => p.slice(dir.length)));
    const unique = dir + freeName(path.slice(cut), names);
    taken.add(unique.toLowerCase());
    entries.push({ path: unique, data: new Uint8Array(await (await fetchFile(file)).arrayBuffer()), date: new Date(file.updatedAt) });
  }
  triggerDownload(makeZip(entries), `${name}.zip`);
}

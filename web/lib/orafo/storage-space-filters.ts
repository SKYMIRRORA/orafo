/** Session keep for StorageSpace filter/search across #editor unmount (W06). */
import type { StorageFileFilter } from "./storage-space";

export type StorageSpaceFilterKeep = {
  filter: StorageFileFilter;
  search: string;
};

const ORDERS = new Set<StorageFileFilter["order"]>(["size", "newest", "name"]);
const MEDIA = new Set(["all", "image", "video", "audio", "text", "other"]);

export function emptyStorageFileFilter(): StorageFileFilter {
  return { media: "all", query: "", order: "size" };
}

function key(scopeKey: string) {
  return `orafo:storage-space-filters:v1:${scopeKey}`;
}

export function parseStorageSpaceFilterKeep(raw: unknown): StorageSpaceFilterKeep | null {
  if (!raw || typeof raw !== "object") return null;
  const value = raw as { filter?: unknown; search?: unknown };
  if (typeof value.search !== "string") return null;
  const filter = value.filter;
  if (!filter || typeof filter !== "object") return null;
  const { media, query, order } = filter as { media?: unknown; query?: unknown; order?: unknown };
  if (typeof media !== "string" || !MEDIA.has(media)) return null;
  if (typeof query !== "string") return null;
  if (typeof order !== "string" || !ORDERS.has(order as StorageFileFilter["order"])) return null;
  return { filter: { media, query, order: order as StorageFileFilter["order"] }, search: value.search };
}

export function rememberStorageSpaceFilters(scopeKey: string, keep: StorageSpaceFilterKeep) {
  if (!scopeKey || !parseStorageSpaceFilterKeep(keep)) return;
  try { sessionStorage.setItem(key(scopeKey), JSON.stringify(keep)); } catch { /* private mode */ }
}

export function readStorageSpaceFilters(scopeKey: string): StorageSpaceFilterKeep | null {
  if (!scopeKey) return null;
  try {
    const raw = sessionStorage.getItem(key(scopeKey));
    if (!raw) return null;
    return parseStorageSpaceFilterKeep(JSON.parse(raw));
  } catch { /* private mode / bad JSON */ }
  return null;
}

export function clearStorageSpaceFilters(scopeKey: string) {
  if (!scopeKey) return;
  try { sessionStorage.removeItem(key(scopeKey)); } catch { /* private mode */ }
}

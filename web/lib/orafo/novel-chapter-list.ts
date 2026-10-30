/** Client-side chapter directory filter + paging for long novels (D5-09). */
export const NOVEL_CHAPTER_PAGE_SIZE = 40;

export type NovelChapterListItem = { id: string; title: string; kind?: string; start: number; end: number };

export function filterNovelChapters<T extends NovelChapterListItem>(chapters: readonly T[], query: string): { item: T; index: number }[] {
  const needle = query.trim().toLowerCase();
  const out: { item: T; index: number }[] = [];
  for (let index = 0; index < chapters.length; index++) {
    const item = chapters[index];
    if (!needle || item.title.toLowerCase().includes(needle) || String(index + 1).includes(needle)) out.push({ item, index });
  }
  return out;
}

export function pageNovelChapters<T>(filtered: readonly T[], page: number, pageSize = NOVEL_CHAPTER_PAGE_SIZE): {
  items: T[];
  page: number;
  pageCount: number;
  total: number;
} {
  const total = filtered.length;
  const pageCount = Math.max(1, Math.ceil(total / Math.max(1, pageSize)));
  const safe = Number.isFinite(page) ? Math.min(Math.max(0, Math.floor(page)), pageCount - 1) : 0;
  const start = safe * pageSize;
  return { items: filtered.slice(start, start + pageSize) as T[], page: safe, pageCount, total };
}

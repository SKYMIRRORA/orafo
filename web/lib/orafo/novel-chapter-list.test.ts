import { describe, expect, it } from "vitest";
import { filterNovelChapters, pageNovelChapters, NOVEL_CHAPTER_PAGE_SIZE } from "./novel-chapter-list";

const chapters = Array.from({ length: 95 }, (_, i) => ({ id: `c${i}`, title: `第${i + 1}章 标题`, start: i * 10, end: i * 10 + 9 }));

describe("novel-chapter-list (D5-09)", () => {
  it("filters by title or 1-based ordinal", () => {
    expect(filterNovelChapters(chapters, "第12章").map(x => x.index)).toEqual([11]);
    expect(filterNovelChapters(chapters, "12").some(x => x.index === 11)).toBe(true);
    expect(filterNovelChapters(chapters, "").length).toBe(95);
  });

  it("pages filtered results without dropping original indexes", () => {
    const filtered = filterNovelChapters(chapters, "");
    const first = pageNovelChapters(filtered, 0);
    expect(first.items).toHaveLength(NOVEL_CHAPTER_PAGE_SIZE);
    expect(first.pageCount).toBe(3);
    expect(first.items[0].index).toBe(0);
    const last = pageNovelChapters(filtered, 2);
    expect(last.items).toHaveLength(95 - NOVEL_CHAPTER_PAGE_SIZE * 2);
    expect(last.page).toBe(2);
  });
});

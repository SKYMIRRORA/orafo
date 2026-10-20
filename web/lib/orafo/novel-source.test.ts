import { describe, expect, it } from "vitest";
import { buildNovelChunks, decodeNovelUtf8, isNovelSourcePinCurrent, novelSourceQuote, parseNovelSource, pinNovelChunk, rawNovelRange, reviseNovelChapters, verifyNovelCoverage } from "./novel-source";

const utf8 = (text: string) => new TextEncoder().encode(text);
const scalarQuote = (text: string, start: number, end: number) => Array.from(text).slice(start, end).join("");

describe("novel source normalization and complete chapters", () => {
  it("preserves raw bytes, emoji, blank front matter and CRLF mapping without conflating UTF-16 offsets", async () => {
    const raw = "\uFEFF前言😀\r\n\r\n第一卷 雨夜\r\n第一章 门\r\n她开门。\r第二章 信\n结束😀";
    const source = await parseNovelSource(decodeNovelUtf8(utf8(raw)), { fileName: "雨夜.txt" });
    expect(source.rawText).toBe(raw);
    expect(source.rawByteLength).toBe(utf8(raw).length);
    expect(source.normalizedText).toBe("前言😀\n\n第一卷 雨夜\n第一章 门\n她开门。\n第二章 信\n结束😀");
    expect(source.rawHash).not.toBe(source.normalizedHash);
    expect(source.offsetUnit).toBe("unicode_scalar");
    expect(source.scalarLength).toBe(Array.from(source.normalizedText).length);
    expect(source.chapters.map((chapter) => chapter.kind)).toEqual(["frontmatter", "volume", "chapter", "chapter"]);
    expect(source.chapters[1].parentId).toBeUndefined();
    expect(source.chapters[2].parentId).toBe(source.chapters[1].id);
    expect(source.chapters.map((chapter) => novelSourceQuote(source, chapter)).join("")).toBe(source.normalizedText);
    for (const chapter of source.chapters) {
      const original = rawNovelRange(source, chapter);
      expect(scalarQuote(raw, original.start, original.end).replace(/\r\n?/g, "\n")).toBe(novelSourceQuote(source, chapter));
    }
    expect(verifyNovelCoverage(source, source.paragraphs).complete).toBe(true);
  });

  it("recognizes Chinese, English and Markdown boundaries, skips fenced examples and inline mentions", async () => {
    const source = await parseNovelSource("# 雨夜\n书里提到第一章 门，但这不是标题。\n```txt\n第九章 假标题\n```\n第一卷 雨\n第一章门\n正文\n第二节 信\n内容\nChapter 2: The Gate\nText\n## 尾声\n终");
    expect(source.chapters.map((chapter) => chapter.title)).toEqual(["雨夜", "第一卷 雨", "第一章门", "第二节 信", "Chapter 2: The Gate", "尾声"]);
    expect(source.chapters[0].start).toBe(0);
    expect(source.chapters.at(-1)?.end).toBe(source.scalarLength);
  });

  it("keeps duplicate titles distinct and stable; flags numbering gaps without inventing a chapter", async () => {
    const text = "第一章 门\n甲\n第一章 门\n乙\n第三章 终\n丙";
    const first = await parseNovelSource(text), second = await parseNovelSource(text);
    expect(first.chapters.map((chapter) => chapter.id)).toEqual(second.chapters.map((chapter) => chapter.id));
    expect(new Set(first.chapters.map((chapter) => chapter.id)).size).toBe(3);
    expect(first.issues.some((issue) => issue.code === "duplicate-title")).toBe(true);
    expect(first.issues.some((issue) => issue.code === "numbering-gap")).toBe(true);
    expect(first.chapters).toHaveLength(3);
  });

  it("keeps a Markdown book title as front matter before eight numbered story chapters", async () => {
    const text = "# 夜班钥匙😀\n\n" + Array.from({ length: 8 }, (_, index) => `## 第${index + 1}章 夜班\n第${index + 1}段完整正文😀。\n\n`).join("");
    const source = await parseNovelSource(text, { fileName: "夜班钥匙.md" });
    expect(source.chapters.filter((chapter) => chapter.kind === "chapter")).toHaveLength(8);
    expect(source.chapters.filter((chapter) => chapter.kind === "frontmatter")).toHaveLength(1);
    expect(source.chapters[0]).toMatchObject({ title: "夜班钥匙😀", kind: "frontmatter", start: 0 });
    expect(source.chapters[1].parentId).toBeUndefined();
    const chunks = buildNovelChunks(source, { maxScalars: 24, maxUtf8Bytes: 60 });
    expect(chunks.map((chunk) => chunk.quote).join("")).toBe(text);
    expect(verifyNovelCoverage(source, chunks).coveredScalars).toBe(Array.from(text).length);
  });

  it("retains an untitled novel as a whole and explicitly requests manual chapter confirmation", async () => {
    const text = "\n\n😀没有标题的开头\n\n相同段落。\n\n相同段落。\n";
    const source = await parseNovelSource(text);
    expect(source.needsManualChaptering).toBe(true);
    expect(source.chapters[0]).toMatchObject({ start: 0, end: Array.from(text).length, kind: "untitled" });
    expect(source.paragraphs.map((paragraph) => novelSourceQuote(source, paragraph)).join("")).toBe(text);
    expect(new Set(source.paragraphs.map((paragraph) => paragraph.id)).size).toBe(source.paragraphs.length);
  });

  it("rejects invalid UTF-8, unsupported formats, unpaired surrogates and limits before using partial text", async () => {
    expect(() => decodeNovelUtf8(new Uint8Array([0xe4, 0xb8]))).toThrow("UTF-8");
    expect(() => decodeNovelUtf8(new Uint8Array([0xff]))).toThrow("UTF-8");
    expect(() => decodeNovelUtf8(utf8("😀"), { maxBytes: 3 })).toThrow("字节上限");
    expect(() => decodeNovelUtf8(utf8("正文"), { fileName: "book.pdf" })).toThrow("只支持");
    await expect(parseNovelSource("😀", { maxScalars: 1 })).resolves.toMatchObject({ scalarLength: 1 });
    await expect(parseNovelSource("😀中", { maxScalars: 1 })).rejects.toThrow("字符上限");
    await expect(parseNovelSource("😀", { maxBytes: 3 })).rejects.toThrow("字节上限");
    await expect(parseNovelSource("\ud800正文")).rejects.toThrow("Unicode");
    await expect(parseNovelSource("\uFEFF\r\n \t")).rejects.toThrow("正文为空");
    for (const fileName of ["book.TXT", "book.md", "book.markdown", "book.fountain"]) await expect(parseNovelSource("正文", { fileName })).resolves.toMatchObject({ fileName });
  });
});

describe("novel chunks and coverage", () => {
  it("respects both budgets, prefers paragraphs and chapters, and safely splits long emoji paragraphs", async () => {
    const source = await parseNovelSource("序章\n甲😀。\n\n乙。\n\n第一章 长段\n" + "中😀".repeat(75) + "\n\n尾段😀。");
    const chunks = buildNovelChunks(source, { maxScalars: 17, maxUtf8Bytes: 32 });
    expect(chunks.map((chunk) => chunk.quote).join("")).toBe(source.normalizedText);
    for (const chunk of chunks) {
      expect(Array.from(chunk.quote).length).toBeLessThanOrEqual(17);
      expect(utf8(chunk.quote).length).toBeLessThanOrEqual(32);
      expect(chunk.utf8Bytes).toBe(utf8(chunk.quote).length);
      expect(chunk.quote).toBe(scalarQuote(source.normalizedText, chunk.start, chunk.end));
      expect(source.chapters.find((chapter) => chapter.id === chunk.chapterId)?.end).toBeGreaterThanOrEqual(chunk.end);
      expect(chunk.paragraphIds.length).toBeGreaterThan(0);
      expect(() => decodeNovelUtf8(utf8(chunk.quote))).not.toThrow();
    }
    const boundaries = new Set(source.paragraphs.map((paragraph) => paragraph.end));
    expect(chunks.some((chunk) => boundaries.has(chunk.end))).toBe(true);
    expect(() => buildNovelChunks(source, { maxScalars: 1, maxUtf8Bytes: 1 })).toThrow("完整 Unicode");
  });

  it("rejects holes, overlap, duplicate/unsorted ranges and missing tail rather than reporting completion", async () => {
    const source = await parseNovelSource("第一章\n甲\n第二章\n乙");
    const ranges = source.chapters;
    for (const wrong of [ranges.slice(1), ranges.slice(0, 1), [ranges[0], ranges[0], ranges[1]], [...ranges].reverse(), [{ start: 0, end: ranges[0].end - 1 }, ranges[1]]]) expect(() => verifyNovelCoverage(source, wrong)).toThrow();
    expect(() => verifyNovelCoverage(source)).not.toThrow();
  });

  it("handles one million scalars without truncating a long paragraph or counting UTF-16 units", async () => {
    const text = "中😀".repeat(500_000);
    const source = await parseNovelSource(text);
    expect(source.scalarLength).toBe(1_000_000);
    const chunks = buildNovelChunks(source, { maxScalars: 6000, maxUtf8Bytes: 16000 });
    expect(chunks[0].start).toBe(0);
    expect(chunks.at(-1)?.end).toBe(1_000_000);
    expect(chunks.map((chunk) => chunk.quote).join("")).toBe(text);
    expect(chunks.every((chunk) => chunk.utf8Bytes <= 16000)).toBe(true);
  }, 20_000);
});

describe("manual chapter revisions and analysis input pins", () => {
  it("renames, splits at Unicode boundaries and merges adjacent chapters without editing source text", async () => {
    const original = await parseNovelSource("前😀半\n\n后半正文");
    const split = await reviseNovelChapters(original, [{ type: "split", chapterId: original.chapters[0].id, at: 2, title: "第二段" }]);
    expect(split.chapters[0].end).toBe(2);
    expect(novelSourceQuote(split, split.chapters[0])).toBe("前😀");
    expect(split.needsManualChaptering).toBe(false);
    const renamed = await reviseNovelChapters(split, [{ type: "rename", chapterId: split.chapters[0].id, title: "第一段" }]);
    expect(renamed.chapters[0].id).toBe(split.chapters[0].id);
    const merged = await reviseNovelChapters(renamed, [{ type: "merge", chapterIds: renamed.chapters.map((chapter) => chapter.id), title: "整章" }]);
    expect(merged.chapterRevision).toBe(4);
    expect(merged.rawText).toBe(original.rawText);
    expect(merged.rawHash).toBe(original.rawHash);
    expect(merged.normalizedText).toBe(original.normalizedText);
    expect(merged.normalizedHash).toBe(original.normalizedHash);
    expect(merged.chapters).toHaveLength(1);
    expect(original.chapterRevision).toBe(1);
    expect(() => verifyNovelCoverage(merged, merged.paragraphs)).not.toThrow();
  });

  it("rejects invalid manual boundaries or nonadjacent merges atomically", async () => {
    const source = await parseNovelSource("第一章\n甲\n第二章\n乙\n第三章\n丙");
    await expect(reviseNovelChapters(source, [{ type: "split", chapterId: source.chapters[0].id, at: 0 }])).rejects.toThrow("章节内部");
    await expect(reviseNovelChapters(source, [{ type: "merge", chapterIds: [source.chapters[0].id, source.chapters[2].id] }])).rejects.toThrow("相邻");
    await expect(reviseNovelChapters(source, [{ type: "rename", chapterId: source.chapters[0].id, title: "" }])).rejects.toThrow("章节名");
    expect(source.chapterRevision).toBe(1);
    expect(source.chapters).toHaveLength(3);
  });

  it("pins exact source and directory versions; tampered source, wrong chunk, and later edits expire results", async () => {
    const source = await parseNovelSource("第一章\n甲😀\n第二章\n乙");
    const chunk = buildNovelChunks(source, { maxScalars: 20, maxUtf8Bytes: 60 })[0];
    const pin = await pinNovelChunk(source, chunk);
    expect(await isNovelSourcePinCurrent(source, pin)).toBe(true);
    expect(await isNovelSourcePinCurrent({ ...source, normalizedText: source.normalizedText.replace("甲", "丙") }, pin)).toBe(false);
    expect(await isNovelSourcePinCurrent(source, { ...pin, chunkId: "fake" })).toBe(false);
    expect(await isNovelSourcePinCurrent(source, { ...pin, quoteHash: "fake" })).toBe(false);
    await expect(pinNovelChunk(source, { ...chunk, quote: "伪造正文" })).rejects.toThrow("不属于");
    await expect(pinNovelChunk(source, { ...chunk, id: "fake" })).rejects.toThrow("不属于");
    const revised = await reviseNovelChapters(source, [{ type: "rename", chapterId: source.chapters[0].id, title: "新标题" }]);
    expect(await isNovelSourcePinCurrent(revised, pin)).toBe(false);
    expect(() => verifyNovelCoverage(revised)).not.toThrow();
  });
});

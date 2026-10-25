import type { NovelImportOrigin } from './novel-import-origin';
/** Local, deterministic source preparation. No model, storage, or media execution. */
export const NOVEL_SOURCE_MAX_BYTES = 8 * 1024 * 1024;
export const NOVEL_SOURCE_MAX_SCALARS = 1_000_000;
export const NOVEL_OFFSET_UNIT = "unicode_scalar" as const;

export class NovelSourceError extends Error {
  constructor(message: string) { super(message); this.name = "NovelSourceError"; }
}

export type NovelRange = { start: number; end: number };
export type NovelNormalizationSpan = NovelRange & {
  rawStart: number; rawEnd: number; kind: "identity" | "crlf" | "cr" | "bom";
};
export type NovelChapter = NovelRange & {
  id: string; title: string; kind: "volume" | "chapter" | "heading" | "frontmatter" | "untitled" | "manual";
  level: number; parentId?: string; headingEnd?: number; number?: number;
};
export type NovelParagraph = NovelRange & { id: string; chapterId: string };
export type NovelSourceIssue = {
  code: "duplicate-title" | "numbering-gap" | "manual-chapters-needed";
  message: string; chapterIds: string[];
};
export type NovelSource = {
  importOrigin?: NovelImportOrigin;
  schemaVersion: 1; id: string; fileName: string; revision: number; chapterRevision: number;
  offsetUnit: typeof NOVEL_OFFSET_UNIT;
  rawText: string; rawHash: string; rawByteLength: number; rawScalarLength: number;
  normalizedText: string; normalizedHash: string; scalarLength: number; normalizedByteLength: number;
  normalization: { version: 1; rules: readonly string[]; spans: NovelNormalizationSpan[] };
  chapters: NovelChapter[]; paragraphs: NovelParagraph[]; needsManualChaptering: boolean; issues: NovelSourceIssue[];
};
export type NovelSourceOptions = { fileName?: string; revision?: number; maxBytes?: number; maxScalars?: number };
export type NovelChunkBudget = { maxScalars: number; maxUtf8Bytes: number };
export type NovelChunk = NovelRange & {
  id: string; chapterId: string; paragraphIds: string[]; quote: string; utf8Bytes: number;
  sourceHash: string; chapterRevision: number; offsetUnit: typeof NOVEL_OFFSET_UNIT;
};
/** This pins input only. A pin is never evidence of a successful AI analysis. */
export type NovelSourcePin = NovelRange & {
  version: 1; sourceId: string; sourceRevision: number; rawHash: string; normalizedHash: string;
  chapterRevision: number; chapterId: string; chunkId: string; quoteHash: string; offsetUnit: typeof NOVEL_OFFSET_UNIT;
};
export type NovelChapterOperation =
  | { type: "rename"; chapterId: string; title: string }
  | { type: "merge"; chapterIds: string[]; title?: string }
  | { type: "split"; chapterId: string; at: number; title?: string };

const encoder = new TextEncoder();
const scalarSize = (point: string) => point.codePointAt(0)! <= 0x7f ? 1 : point.codePointAt(0)! <= 0x7ff ? 2 : point.length === 2 ? 4 : 3;
const positiveInteger = (value: number, label: string) => {
  if (!Number.isSafeInteger(value) || value < 1) throw new NovelSourceError(`${label}必须是正整数。`);
  return value;
};
function sourceIdentity(hash: string, kind: string, start: number, end: number) { return `${kind}-${hash.slice(0, 24)}-${start}-${end}`; }
async function sha256(bytes: Uint8Array): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", new Uint8Array(bytes));
  return [...new Uint8Array(digest)].map((byte) => byte.toString(16).padStart(2, "0")).join("");
}

/** Invalid UTF-8 is rejected, rather than silently replaced with U+FFFD. BOM is preserved for normalization. */
export function decodeNovelUtf8(bytes: Uint8Array, options: Pick<NovelSourceOptions, "fileName" | "maxBytes"> = {}): string {
  checkFileName(options.fileName);
  if (bytes.byteLength > positiveInteger(options.maxBytes ?? NOVEL_SOURCE_MAX_BYTES, "文件字节上限")) throw new NovelSourceError("小说文件超过字节上限，请拆分来源；没有截断正文。");
  try { return new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(bytes); }
  catch { throw new NovelSourceError("文件不是完整有效的 UTF-8 文本，请转换编码后重新导入。"); }
}
function checkFileName(name?: string) {
  if (name && !/\.(?:txt|md|markdown|fountain)$/i.test(name)) throw new NovelSourceError("当前小说来源只支持 UTF-8 TXT、Markdown 和 Fountain。");
}

function normalize(rawText: string) {
  const spans: NovelNormalizationSpan[] = [];
  const pieces: string[] = [];
  let raw = 0, normalized = 0, runRaw = 0, runNormalized = 0, runUtf16 = 0;
  const flush = (utf16: number) => {
    if (raw > runRaw) {
      pieces.push(rawText.slice(runUtf16, utf16));
      spans.push({ start: runNormalized, end: normalized, rawStart: runRaw, rawEnd: raw, kind: "identity" });
    }
  };
  for (let utf16 = 0; utf16 < rawText.length;) {
    const code = rawText.charCodeAt(utf16);
    const pair = code >= 0xd800 && code <= 0xdbff && rawText.charCodeAt(utf16 + 1) >= 0xdc00 && rawText.charCodeAt(utf16 + 1) <= 0xdfff;
    if ((code >= 0xd800 && code <= 0xdfff) && !pair) throw new NovelSourceError("文本含不完整的 Unicode 字符，未创建来源。");
    const bom = utf16 === 0 && code === 0xfeff;
    if (bom || code === 13) {
      flush(utf16);
      const crlf = code === 13 && rawText.charCodeAt(utf16 + 1) === 10;
      const width = crlf ? 2 : 1;
      spans.push({ start: normalized, end: normalized + (bom ? 0 : 1), rawStart: raw, rawEnd: raw + width, kind: bom ? "bom" : crlf ? "crlf" : "cr" });
      if (!bom) { pieces.push("\n"); normalized++; }
      raw += width; utf16 += width;
      runRaw = raw; runNormalized = normalized; runUtf16 = utf16;
    } else { utf16 += pair ? 2 : 1; raw++; normalized++; }
  }
  flush(rawText.length);
  return { text: pieces.join(""), spans, rawScalarLength: raw, scalarLength: normalized };
}

/** The arrays are built once per operation, so long paragraphs never cause repeated prefix scans. */
function textIndex(text: string) {
  let count = 0;
  for (const _point of text) count++;
  const utf16 = new Uint32Array(count + 1), bytes = new Uint32Array(count + 1);
  let scalar = 0, codeUnit = 0, byte = 0;
  for (const point of text) { codeUnit += point.length; byte += scalarSize(point); scalar++; utf16[scalar] = codeUnit; bytes[scalar] = byte; }
  return { utf16, bytes, length: count };
}
function lowerBound(values: Uint32Array | number[], target: number) {
  let low = 0, high = values.length;
  while (low < high) { const middle = (low + high) >>> 1; if (values[middle] < target) low = middle + 1; else high = middle; }
  return low;
}
function assertRange(length: number, range: NovelRange) {
  if (!Number.isSafeInteger(range.start) || !Number.isSafeInteger(range.end) || range.start < 0 || range.end <= range.start || range.end > length) throw new NovelSourceError("来源区间必须是有效的 Unicode 字符半开区间。");
}
export function novelSourceQuote(source: NovelSource, range: NovelRange): string {
  assertRange(source.scalarLength, range);
  const index = textIndex(source.normalizedText);
  return source.normalizedText.slice(index.utf16[range.start], index.utf16[range.end]);
}

/** Range boundaries map to raw Unicode scalar offsets, not raw byte or UTF-16 offsets. */
export function rawNovelRange(source: NovelSource, range: NovelRange): NovelRange {
  assertRange(source.scalarLength, range);
  const spans = source.normalization.spans.filter((span) => span.kind !== "bom");
  const boundary = (offset: number, isEnd: boolean) => {
    if (offset === source.scalarLength) return source.rawScalarLength;
    let low = 0, high = spans.length;
    while (low < high) { const middle = (low + high) >>> 1; if (spans[middle].end <= offset) low = middle + 1; else high = middle; }
    const span = spans[low];
    if (!span) throw new NovelSourceError("规范化映射不完整。");
    if (span.kind === "identity") return span.rawStart + offset - span.start;
    return offset === span.start ? span.rawStart : isEnd ? span.rawEnd : span.rawStart;
  };
  return { start: boundary(range.start, false), end: boundary(range.end, true) };
}

type SourceLine = NovelRange & { text: string };
function linesOf(text: string): SourceLine[] {
  const lines: SourceLine[] = [];
  let start = 0, scalar = 0, utf16 = 0, lineUtf16 = 0;
  for (const point of text) {
    scalar++; utf16 += point.length;
    if (point === "\n") { lines.push({ start, end: scalar, text: text.slice(lineUtf16, utf16 - 1) }); start = scalar; lineUtf16 = utf16; }
  }
  if (scalar > start) lines.push({ start, end: scalar, text: text.slice(lineUtf16) });
  return lines;
}
function numeral(value: string): number | undefined {
  if (/^\d+$/.test(value)) return Number(value);
  const digits: Record<string, number> = { 零: 0, 〇: 0, 一: 1, 二: 2, 两: 2, 三: 3, 四: 4, 五: 5, 六: 6, 七: 7, 八: 8, 九: 9 };
  const units: Record<string, number> = { 十: 10, 百: 100, 千: 1000, 万: 10000 };
  let total = 0, section = 0, digit = 0;
  for (const char of value) {
    if (char in digits) { digit = digits[char]; continue; }
    const unit = units[char]; if (!unit) return undefined;
    if (unit === 10000) { total += (section + digit || 1) * unit; section = 0; }
    else section += (digit || 1) * unit;
    digit = 0;
  }
  return total + section + digit;
}
function headingOf(line: string): Pick<NovelChapter, "title" | "kind" | "level" | "number"> | undefined {
  const markdown = /^\s{0,3}(#{1,6})\s+(.+?)(?:\s+#+)?\s*$/.exec(line);
  const title = (markdown?.[2] ?? line.trim()).trim();
  if (!title || title.length > 160) return undefined;
  const chinese = /^第([零〇一二两三四五六七八九十百千万\d]+)([卷部章节回])([^。！？!?；;]*)$/.exec(title);
  const english = /^(Chapter|Part|Book)\s+(\d+|[IVXLCDM]+)(?:\b[\s:：.\-—]*.*)$/i.exec(title);
  const special = /^(?:序章|序言|前言|楔子|引子|尾声|后记|番外)(?:\s.*|[：:、].*|[一二三四五六七八九十\d]+)?$/.test(title);
  if (chinese) return { title, kind: /[卷部]/.test(chinese[2]) ? "volume" : "chapter", level: markdown?.[1].length ?? (/[卷部]/.test(chinese[2]) ? 1 : chinese[2] === "节" ? 3 : 2), number: numeral(chinese[1]) };
  if (english) return { title, kind: /^chapter$/i.test(english[1]) ? "chapter" : "volume", level: markdown?.[1].length ?? (/^chapter$/i.test(english[1]) ? 2 : 1), number: /^\d+$/.test(english[2]) ? Number(english[2]) : undefined };
  if (markdown || special) return { title, kind: special ? "chapter" : "heading", level: markdown?.[1].length ?? 2 };
  return undefined;
}

function identifyChapters(text: string, hash: string, length: number): NovelChapter[] {
  const headings: (Pick<NovelChapter, "title" | "kind" | "level" | "number"> & { start: number; headingEnd: number })[] = [];
  let fence = "", fenceLength = 0;
  for (const line of linesOf(text)) {
    const marker = /^\s{0,3}(`{3,}|~{3,})/.exec(line.text)?.[1];
    if (marker) { if (!fence) { fence = marker[0]; fenceLength = marker.length; } else if (marker[0] === fence && marker.length >= fenceLength) fence = ""; continue; }
    if (fence) continue;
    const heading = headingOf(line.text);
    if (heading) headings.push({ ...heading, start: line.start, headingEnd: line.end });
  }
  // A book title above explicit numbered chapters is source front matter,
  // rather than an additional story chapter. Its full range still participates
  // in paragraph/chunk coverage and remains available to source analysis.
  const firstHeading = headings[0];
  if (firstHeading?.kind === "heading" && headings.some((heading) => heading.kind === "chapter" && heading.number !== undefined && heading.level > firstHeading.level)) {
    firstHeading.kind = "frontmatter";
    firstHeading.level = 0;
  }
  const chapters: NovelChapter[] = [];
  if (!headings.length) return [{ id: sourceIdentity(hash, "chapter", 0, length), title: "未分章正文", kind: "untitled", level: 1, start: 0, end: length }];
  if (headings[0].start > 0) chapters.push({ id: sourceIdentity(hash, "chapter", 0, headings[0].start), title: "卷章前文本", kind: "frontmatter", level: 0, start: 0, end: headings[0].start });
  headings.forEach((heading, index) => {
    const end = headings[index + 1]?.start ?? length;
    chapters.push({ ...heading, id: sourceIdentity(hash, "chapter", heading.start, end), end });
  });
  return parentChapters(chapters);
}
function parentChapters(chapters: NovelChapter[]): NovelChapter[] {
  const stack: NovelChapter[] = [];
  return chapters.map((original) => {
    const chapter = { ...original }; delete chapter.parentId;
    if (chapter.kind === "frontmatter") return chapter;
    while (stack.length && stack[stack.length - 1].level >= chapter.level) stack.pop();
    if (stack.length) chapter.parentId = stack[stack.length - 1].id;
    stack.push(chapter); return chapter;
  });
}
function paragraphsOf(source: Pick<NovelSource, "normalizedText" | "normalizedHash" | "chapters">): NovelParagraph[] {
  const index = textIndex(source.normalizedText), paragraphs: NovelParagraph[] = [];
  for (const chapter of source.chapters) {
    let start = chapter.start;
    const chapterStart = index.utf16[chapter.start];
    const text = source.normalizedText.slice(chapterStart, index.utf16[chapter.end]);
    const separator = /\n[\t \n]*\n/g;
    let match: RegExpExecArray | null;
    while ((match = separator.exec(text))) {
      const end = lowerBound(index.utf16, chapterStart + match.index + match[0].length);
      if (end > start) paragraphs.push({ id: sourceIdentity(source.normalizedHash, "paragraph", start, end), chapterId: chapter.id, start, end });
      start = end;
    }
    if (chapter.end > start) paragraphs.push({ id: sourceIdentity(source.normalizedHash, "paragraph", start, chapter.end), chapterId: chapter.id, start, end: chapter.end });
  }
  return paragraphs;
}
function chapterIssues(chapters: NovelChapter[]): NovelSourceIssue[] {
  const issues: NovelSourceIssue[] = [], titles = new Map<string, string[]>();
  let previous: NovelChapter | undefined;
  for (const chapter of chapters) {
    const sameTitle = titles.get(chapter.title);
    if (sameTitle) sameTitle.push(chapter.id); else titles.set(chapter.title, [chapter.id]);
    if (chapter.kind === "volume") previous = undefined;
    if (chapter.kind === "chapter" && chapter.number !== undefined) {
      if (previous?.number !== undefined && chapter.number !== previous.number + 1) issues.push({ code: "numbering-gap", message: "章节编号不连续，请核对原文；系统没有补写缺章。", chapterIds: [previous.id, chapter.id] });
      previous = chapter;
    }
  }
  for (const ids of titles.values()) if (ids.length > 1) issues.push({ code: "duplicate-title", message: "存在同名标题，已按原文位置保留为独立章节。", chapterIds: ids });
  if (chapters.some((chapter) => chapter.kind === "untitled")) issues.push({ code: "manual-chapters-needed", message: "未识别到章标题，全文已保留，请确认目录或手动分章。", chapterIds: chapters.map((chapter) => chapter.id) });
  return issues;
}

export async function parseNovelSource(rawText: string, options: NovelSourceOptions = {}): Promise<NovelSource> {
  checkFileName(options.fileName);
  const maxBytes = positiveInteger(options.maxBytes ?? NOVEL_SOURCE_MAX_BYTES, "文件字节上限");
  if (rawText.length > maxBytes) throw new NovelSourceError("小说超过字节上限，没有截断正文。");
  const bytes = encoder.encode(rawText);
  if (bytes.length > maxBytes) throw new NovelSourceError("小说超过字节上限，没有截断正文。");
  const normalized = normalize(rawText);
  if (!normalized.text.trim()) throw new NovelSourceError("小说正文为空，请加入完整文本。");
  if (normalized.scalarLength > positiveInteger(options.maxScalars ?? NOVEL_SOURCE_MAX_SCALARS, "小说字符上限")) throw new NovelSourceError("小说超过 Unicode 字符上限，没有截断正文。");
  const [rawHash, normalizedHash] = await Promise.all([sha256(bytes), sha256(encoder.encode(normalized.text))]);
  const chapters = identifyChapters(normalized.text, normalizedHash, normalized.scalarLength);
  const source: NovelSource = {
    schemaVersion: 1, id: `novel-${rawHash}`, fileName: options.fileName ?? "粘贴文本.txt", revision: positiveInteger(options.revision ?? 1, "来源修订"), chapterRevision: 1,
    offsetUnit: NOVEL_OFFSET_UNIT, rawText, rawHash, rawByteLength: bytes.length, rawScalarLength: normalized.rawScalarLength,
    normalizedText: normalized.text, normalizedHash, scalarLength: normalized.scalarLength, normalizedByteLength: encoder.encode(normalized.text).length,
    normalization: { version: 1, rules: ["仅去除文件起始 BOM", "CRLF 与 CR 统一为 LF", "不做 Unicode NFC/NFKC、正文裁剪或空白删除"], spans: normalized.spans },
    chapters, paragraphs: [], needsManualChaptering: chapters.some((chapter) => chapter.kind === "untitled"), issues: chapterIssues(chapters),
  };
  source.paragraphs = paragraphsOf(source);
  verifyNovelCoverage(source); verifyNovelCoverage(source, source.paragraphs);
  return source;
}

/** Exact partition: whitespace, headings and front matter count, so neither gaps nor overlap can look complete. */
export function verifyNovelCoverage(source: Pick<NovelSource, "scalarLength" | "chapters">, ranges: readonly NovelRange[] = source.chapters) {
  let covered = 0;
  for (const range of ranges) {
    assertRange(source.scalarLength, range);
    if (range.start !== covered) throw new NovelSourceError("小说来源覆盖有遗漏、重复或顺序错误。");
    covered = range.end;
  }
  if (covered !== source.scalarLength) throw new NovelSourceError("小说来源覆盖不完整。");
  return { coveredScalars: covered, totalScalars: source.scalarLength, complete: true as const };
}

export function buildNovelChunks(source: NovelSource, budget: NovelChunkBudget): NovelChunk[] {
  const maxScalars = positiveInteger(budget.maxScalars, "分块字符预算"), maxBytes = positiveInteger(budget.maxUtf8Bytes, "分块字节预算");
  verifyNovelCoverage(source); verifyNovelCoverage(source, source.paragraphs);
  const index = textIndex(source.normalizedText), chunks: NovelChunk[] = [];
  let paragraphCursor = 0;
  for (const chapter of source.chapters) {
    const paragraphs: NovelParagraph[] = [];
    while (paragraphCursor < source.paragraphs.length && source.paragraphs[paragraphCursor].start < chapter.end) paragraphs.push(source.paragraphs[paragraphCursor++]);
    const ends = paragraphs.map((paragraph) => paragraph.end);
    let start = chapter.start, overlapCursor = 0;
    while (start < chapter.end) {
      let end = Math.min(chapter.end, start + maxScalars);
      // Last scalar whose cumulative bytes fit. Four-byte code points remain indivisible.
      let low = start, high = end + 1;
      while (low < high) { const middle = (low + high) >>> 1; if (index.bytes[middle] - index.bytes[start] <= maxBytes) low = middle + 1; else high = middle; }
      end = low - 1;
      if (end <= start) throw new NovelSourceError("分块字节预算无法容纳一个完整 Unicode 字符。");
      const nextParagraph = lowerBound(ends, end + 1) - 1;
      if (nextParagraph >= 0 && ends[nextParagraph] > start) end = ends[nextParagraph];
      while (overlapCursor < paragraphs.length && paragraphs[overlapCursor].end <= start) overlapCursor++;
      const paragraphIds: string[] = [];
      for (let cursor = overlapCursor; cursor < paragraphs.length && paragraphs[cursor].start < end; cursor++) paragraphIds.push(paragraphs[cursor].id);
      chunks.push({ id: sourceIdentity(source.normalizedHash, "chunk", start, end), chapterId: chapter.id, paragraphIds, start, end, quote: source.normalizedText.slice(index.utf16[start], index.utf16[end]), utf8Bytes: index.bytes[end] - index.bytes[start], sourceHash: source.normalizedHash, chapterRevision: source.chapterRevision, offsetUnit: NOVEL_OFFSET_UNIT });
      start = end;
    }
  }
  verifyNovelCoverage(source, chunks);
  return chunks;
}

export async function reviseNovelChapters(source: NovelSource, operations: readonly NovelChapterOperation[]): Promise<NovelSource> {
  verifyNovelCoverage(source);
  if (!operations.length) return source;
  let chapters = source.chapters.map((chapter) => ({ ...chapter }));
  const title = (value: string) => { if (!value.trim() || value.trim().length > 160) throw new NovelSourceError("章节名须为 1–160 个字符。"); return value.trim(); };
  for (const operation of operations) {
    if (operation.type === "merge") {
      const positions = operation.chapterIds.map((id) => chapters.findIndex((chapter) => chapter.id === id));
      if (positions.length < 2 || positions.some((position, index) => position < 0 || (index > 0 && position !== positions[index - 1] + 1))) throw new NovelSourceError("只能按目录顺序合并相邻的不同章节。");
      const first = chapters[positions[0]], last = chapters[positions[positions.length - 1]];
      chapters.splice(positions[0], positions.length, { id: sourceIdentity(source.normalizedHash, "chapter", first.start, last.end), title: title(operation.title ?? first.title), kind: "manual", level: first.level, start: first.start, end: last.end });
    } else {
      const position = chapters.findIndex((chapter) => chapter.id === operation.chapterId);
      if (position < 0) throw new NovelSourceError("章节已变化，请重新选择当前目录。");
      const chapter = chapters[position];
      if (operation.type === "rename") chapters[position] = { ...chapter, title: title(operation.title) };
      else {
        if (!Number.isSafeInteger(operation.at) || operation.at <= chapter.start || operation.at >= chapter.end) throw new NovelSourceError("拆分位置须在当前章节内部，单位为 Unicode 字符。");
        const first: NovelChapter = { ...chapter, id: sourceIdentity(source.normalizedHash, "chapter", chapter.start, operation.at), end: operation.at, kind: "manual" };
        if ((first.headingEnd ?? 0) > operation.at) delete first.headingEnd;
        const second: NovelChapter = { id: sourceIdentity(source.normalizedHash, "chapter", operation.at, chapter.end), title: title(operation.title ?? `${chapter.title}（续）`), kind: "manual", level: chapter.level, start: operation.at, end: chapter.end };
        chapters.splice(position, 1, first, second);
      }
    }
  }
  chapters = parentChapters(chapters);
  const revised: NovelSource = { ...source, chapters, chapterRevision: source.chapterRevision + 1, needsManualChaptering: chapters.some((chapter) => chapter.kind === "untitled"), issues: chapterIssues(chapters), paragraphs: [] };
  revised.paragraphs = paragraphsOf(revised);
  verifyNovelCoverage(revised); verifyNovelCoverage(revised, revised.paragraphs);
  return revised;
}

export async function pinNovelChunk(source: NovelSource, chunk: NovelChunk): Promise<NovelSourcePin> {
  assertRange(source.scalarLength, chunk);
  const chapter = source.chapters.find((candidate) => candidate.id === chunk.chapterId);
  if (!chapter || chunk.start < chapter.start || chunk.end > chapter.end || chunk.sourceHash !== source.normalizedHash || chunk.chapterRevision !== source.chapterRevision || chunk.offsetUnit !== NOVEL_OFFSET_UNIT || chunk.id !== sourceIdentity(source.normalizedHash, "chunk", chunk.start, chunk.end) || novelSourceQuote(source, chunk) !== chunk.quote) throw new NovelSourceError("分块已不属于当前来源或目录修订。");
  return { version: 1, sourceId: source.id, sourceRevision: source.revision, rawHash: source.rawHash, normalizedHash: source.normalizedHash, chapterRevision: source.chapterRevision, chapterId: chunk.chapterId, chunkId: chunk.id, start: chunk.start, end: chunk.end, quoteHash: await sha256(encoder.encode(chunk.quote)), offsetUnit: NOVEL_OFFSET_UNIT };
}
export async function isNovelSourcePinCurrent(source: NovelSource, pin: NovelSourcePin): Promise<boolean> {
  if (pin.version !== 1 || pin.offsetUnit !== NOVEL_OFFSET_UNIT || pin.sourceId !== source.id || pin.sourceRevision !== source.revision || pin.rawHash !== source.rawHash || pin.normalizedHash !== source.normalizedHash || pin.chapterRevision !== source.chapterRevision) return false;
  try {
    const chapter = source.chapters.find((candidate) => candidate.id === pin.chapterId);
    if (!chapter || pin.start < chapter.start || pin.end > chapter.end || pin.chunkId !== sourceIdentity(source.normalizedHash, "chunk", pin.start, pin.end)) return false;
    const quote = novelSourceQuote(source, pin);
    return pin.quoteHash === await sha256(encoder.encode(quote)) && source.rawHash === await sha256(encoder.encode(source.rawText)) && source.normalizedHash === await sha256(encoder.encode(source.normalizedText));
  } catch { return false; }
}

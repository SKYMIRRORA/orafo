import { z } from 'zod';

const scalar = z.number().int().min(0).max(1_000_000);
const fingerprint = z.string().regex(/^[0-9a-f]{64}$/);
export const novelDocxOriginSchema = z.object({
  schemaVersion: z.literal(1), format: z.literal('docx_main_text'),
  originalName: z.string().refine(name => Array.from(name).length > 0 && Array.from(name).length <= 200 && /\.docx$/i.test(name) && !/[\\/:\u0000-\u001f\u007f]/.test(name) && !Array.from(name).some(c => { const n = c.codePointAt(0)!; return n >= 0xd800 && n <= 0xdfff; })),
  originalByteLength: z.number().int().min(1).max(8 * 1024 * 1024), binarySHA256: fingerprint, textSHA256: fingerprint,
  extractorVersion: z.literal('docx-main-text-v1'), part: z.literal('word/document.xml'),
  paragraphs: z.array(z.object({ ordinal: z.number().int().min(1).max(100_000), start: scalar, end: scalar }).strict()).min(1).max(100_000),
  originalStored: z.literal(false),
}).strict();
const epubPart = z.string().refine(value => Array.from(value).length > 0 && Array.from(value).length <= 512 && !/^\/|[\\:%?#\u0000-\u001f\u007f]/.test(value) && value.split('/').every(segment => !!segment && segment !== '.' && segment !== '..') && !Array.from(value).some(point => { const n = point.codePointAt(0)!; return n >= 0xd800 && n <= 0xdfff; }));
const epubId = z.string().refine(value => Array.from(value).length <= 200 && /^[\p{L}_][\p{L}\p{N}\p{M}_.-]*$/u.test(value));
// Match Go strings.ToLower's simple per-scalar lowercase, without JS's
// contextual final sigma or expanding U+0130 into i + combining dot.
const epubIdentity = (value: string) => Array.from(value, point => point === '\u0130' ? 'i' : point.toLowerCase()).join('');
export const novelEpubOriginSchema = z.object({
  schemaVersion: z.literal(1), format: z.literal('epub_spine_text'),
  originalName: z.string().refine(name => Array.from(name).length > 0 && Array.from(name).length <= 200 && /\.epub$/i.test(name) && !/[\\/:\u0000-\u001f\u007f]/.test(name) && !Array.from(name).some(c => { const n = c.codePointAt(0)!; return n >= 0xd800 && n <= 0xdfff; })),
  originalByteLength: z.number().int().min(1).max(8 * 1024 * 1024), binarySHA256: fingerprint, textSHA256: fingerprint,
  extractorVersion: z.literal('epub-spine-text-v1'), part: epubPart,
  paragraphs: z.array(z.object({ ordinal: z.number().int().min(1).max(100_000), start: scalar, end: scalar }).strict()).min(1).max(100_000),
  spine: z.array(z.object({ ordinal: z.number().int().min(1).max(128), idref: epubId, part: epubPart, linear: z.boolean(), start: scalar, end: scalar, firstParagraph: z.number().int().min(1).max(100_000), lastParagraph: z.number().int().min(1).max(100_000) }).strict()).min(1).max(128),
  excludedNavigation: z.array(epubPart).length(1), originalStored: z.literal(false),
}).strict();
export const novelImportOriginSchema = z.discriminatedUnion('format', [novelDocxOriginSchema, novelEpubOriginSchema]);
export type NovelImportOrigin = z.infer<typeof novelImportOriginSchema>;

function validateEpubOrigin(value: unknown, rawText: string, rawHash: string): z.infer<typeof novelEpubOriginSchema> {
  const parsed = novelEpubOriginSchema.safeParse(value);
  if (!parsed.success) throw new Error('EPUB 来源指纹或处理范围无法核对，旧记录保持不变。');
  const origin = parsed.data, points = Array.from(rawText);
  if (origin.textSHA256 !== rawHash) throw new Error('EPUB 提取文本与原著指纹不一致，没有保存。');
  let previous = -2;
  for (const [index, paragraph] of origin.paragraphs.entries()) {
    if (paragraph.ordinal !== index + 1 || paragraph.start !== previous + 2 || paragraph.end < paragraph.start || paragraph.end > points.length || index > 0 && points.slice(previous, paragraph.start).join('') !== '\n\n') throw new Error('EPUB 段落出处无法覆盖当前提取文本，没有保存。');
    previous = paragraph.end;
  }
  if (previous !== points.length) throw new Error('EPUB 段落出处缺失，未截断或保存。');
  const identities = new Set<string>(), parts = new Set([epubIdentity(origin.part), ...origin.excludedNavigation.map(epubIdentity)]);
  if (parts.size !== 2 || [...parts].some(part => part === 'mimetype' || part.startsWith('meta-inf/'))) throw new Error('EPUB 包与导航出处重叠，没有保存。');
  let lastParagraph = 0, lastEnd = -2;
  for (const [index, entry] of origin.spine.entries()) {
    const first = origin.paragraphs[entry.firstParagraph - 1], last = origin.paragraphs[entry.lastParagraph - 1], id = epubIdentity(entry.idref), part = epubIdentity(entry.part);
    if (entry.ordinal !== index + 1 || identities.has(id) || parts.has(part) || part === 'mimetype' || part.startsWith('meta-inf/') || entry.firstParagraph !== lastParagraph + 1 || entry.lastParagraph < entry.firstParagraph || !first || !last || entry.start !== lastEnd + 2 || entry.start !== first.start || entry.end !== last.end) throw new Error('EPUB spine 顺序、范围或原文件出处无法核对，没有保存。');
    identities.add(id); parts.add(part); lastParagraph = entry.lastParagraph; lastEnd = entry.end;
  }
  if (lastParagraph !== origin.paragraphs.length || lastEnd !== points.length || !origin.spine.some(entry => entry.linear)) throw new Error('EPUB spine 没有完整覆盖提取文本，没有保存。');
  return origin;
}

/** Closed provenance only; the original binary is intentionally not a second body. */
export function validateNovelImportOrigin(value: unknown, rawText: string, rawHash: string): NovelImportOrigin | undefined {
  if (value === undefined) return undefined;
  if (value && typeof value === 'object' && 'format' in value && value.format === 'epub_spine_text') return validateEpubOrigin(value, rawText, rawHash);
  const parsed = novelDocxOriginSchema.safeParse(value);
  if (!parsed.success) throw new Error('Word 来源指纹或处理范围无法核对，旧记录保持不变。');
  const origin = parsed.data, points = Array.from(rawText);
  if (origin.textSHA256 !== rawHash) throw new Error('Word 提取文本与原著指纹不一致，没有保存。');
  let previous = -2;
  for (const [index, paragraph] of origin.paragraphs.entries()) {
    if (paragraph.ordinal !== index + 1 || paragraph.start !== previous + 2 || paragraph.end < paragraph.start || paragraph.end > points.length || index > 0 && points.slice(previous, paragraph.start).join('') !== '\n\n') throw new Error('Word 段落出处无法覆盖当前提取文本，没有保存。');
    previous = paragraph.end;
  }
  if (previous !== points.length) throw new Error('Word 段落出处缺失，未截断或保存。');
  return origin;
}

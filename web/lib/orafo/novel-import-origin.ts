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
export type NovelImportOrigin = z.infer<typeof novelDocxOriginSchema>;

/** Closed provenance only; the original binary is intentionally not a second body. */
export function validateNovelImportOrigin(value: unknown, rawText: string, rawHash: string): NovelImportOrigin | undefined {
  if (value === undefined) return undefined;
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

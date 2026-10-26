import { z } from 'zod';
import { domEmotionSelection, sameEmotionSource, type EmotionAnchor, type EmotionContext, type EmotionSource } from './emotion-design';

export const EMOTION_COMPARISON_LIMIT = 4000;
const validText = (value: string) => !value.includes('\0') && !/[\uD800-\uDFFF]/u.test(value);
const id = z.string().uuid(), revision = z.number().int().positive().safe(), sha = z.string().regex(/^[a-f0-9]{64}$/);
const source = z.object({ kind: z.enum(['entity','script']), id, revision, sha256: sha }).strict();
const anchor = z.object({ sourceKind: z.enum(['entity','script']), sourceId: id, sourceRevision: revision, blockId: id.optional(), blockRevision: revision.optional(), blockSHA256: sha.optional(), start: z.number().int().nonnegative(), end: z.number().int().positive(), quote: z.string().refine(validText).refine(x => Array.from(x).length <= EMOTION_COMPARISON_LIMIT), sha256: sha }).strict();
const baseSchema = z.object({ source, anchor, beatId: id, recordId: id, recordRevision: revision, findingId: id.optional() }).strict();
const draftSchema = z.object({ base: baseSchema, candidate: z.string().max(64000), protectionText: z.string().max(64000).optional(), protected: z.array(z.object({ start: z.number().int().nonnegative(), end: z.number().int().positive(), quote: z.string() }).strict()).max(32) }).strict();
export type EmotionComparisonBase = { source: EmotionSource; anchor: EmotionAnchor; beatId: string; recordId: string; recordRevision: number; findingId?: string };
export type EmotionComparisonDraft = z.infer<typeof draftSchema>;
export type EmotionTextChange = { kind: 'equal' | 'add' | 'remove'; text: string; start: number; end: number };

/** The textarea supplies display-LF text, not a new manuscript. Match that
 * exact visible phrase once, then recover the original CR/LF/scalar quote. */
export function findEmotionProtection(original: string, phrase: string): { start: number; end: number; quote: string } {
  if (!phrase.trim() || ![original,phrase].every(value => validText(value) && Array.from(value).length <= EMOTION_COMPARISON_LIMIT)) throw new Error('请填写4,000字符以内的有效原句；不能含空字符或无效Unicode，当前输入保留。');
  const displayed = original.replace(/\r\n?/g,'\n'), first = displayed.indexOf(phrase);
  if (first < 0) throw new Error('当前引用原文没有完全匹配的原句，填写内容已保留。请逐字核对原文与空白。');
  if (displayed.indexOf(phrase,first + 1) >= 0) throw new Error('原句在当前引用中出现多处，填写内容已保留。请补充上下文，不会自动选择第一处。');
  const range = domEmotionSelection(original,displayed,first,first + phrase.length);
  return { ...range, quote: Array.from(original).slice(range.start,range.end).join('') };
}

/** Local user input, never a manuscript, approval or command receipt. Invalid
 * candidate text remains a draft so a failed comparison cannot destroy input. */
export function parseEmotionComparisonDraft(value: unknown): EmotionComparisonDraft | null {
  const result = draftSchema.safeParse(value);
  if (!result.success) return null;
  const { base, protected: ranges } = result.data, chars = Array.from(base.anchor.quote);
  if (!chars.length || base.anchor.end - base.anchor.start !== chars.length || ranges.some(p => p.end <= p.start || p.end > chars.length || chars.slice(p.start,p.end).join('') !== p.quote)) return null;
  return result.data;
}
export function assertComparisonCurrent(base: EmotionComparisonBase, context: EmotionContext): void {
  const record = context.record, beat = record?.design.beats.find(x => x.id === base.beatId);
  const block = base.source.kind === 'script' ? context.blocks.find(x => x.id === base.anchor.blockId) : context.blocks[0];
  if (!record || record.foreignOwner || record.id !== base.recordId || record.revision !== base.recordRevision || !sameEmotionSource(base.source,context.source) || !sameEmotionSource(base.source,record.design.source)
    || !beat || Object.keys(beat.anchor).length !== Object.keys(base.anchor).length || Object.entries(base.anchor).some(([key,value]) => (beat.anchor as unknown as Record<string,unknown>)[key] !== value) || !block || Array.from(block.text).slice(base.anchor.start,base.anchor.end).join('') !== base.anchor.quote
    || base.source.kind === 'script' && (block.revision !== base.anchor.blockRevision || block.sha256 !== base.anchor.blockSHA256)
    || base.findingId && (record.design.review?.noteRevision !== record.revision || !sameEmotionSource(record.design.review?.source ?? null,base.source) || !record.design.review?.findings.some(x => x.id === base.findingId && x.beatId === base.beatId))) {
    throw new Error('原稿或创作意图已更新，候选和保护范围已保留。请核对当前原文后另开比较。');
  }
}
export function emotionComparisonBase(context: EmotionContext, beatId: string, findingId?: string): EmotionComparisonBase {
  const record = context.record, beat = record?.design.beats.find(x => x.id === beatId);
  if (!record || !beat) throw new Error('请先保存带有真实原文引用的节拍，再比较局部修改。');
  const base = { source: { ...context.source }, anchor: { ...beat.anchor }, beatId, recordId: record.id, recordRevision: record.revision, ...(findingId ? { findingId } : {}) };
  assertComparisonCurrent(base,context); return base;
}
/** CRLF is one display token but retains two scalar offsets. Nothing is
 * normalized: both exact strings can be reconstructed from the output. */
function tokens(value: string) { return value.match(/\r\n|[\s\S]/gu) ?? []; }
export function compareEmotionText(before: string, after: string): EmotionTextChange[] {
  if (![before,after].every(x => validText(x) && Array.from(x).length <= EMOTION_COMPARISON_LIMIT)) throw new Error('比较范围最多4,000个字符，且不能含空字符或无效Unicode；原输入保留。');
  const a = tokens(before), b = tokens(after); let prefix = 0, suffix = 0;
  while (prefix < a.length && prefix < b.length && a[prefix] === b[prefix]) prefix++;
  while (suffix < a.length - prefix && suffix < b.length - prefix && a[a.length-1-suffix] === b[b.length-1-suffix]) suffix++;
  const left = a.slice(prefix,a.length-suffix), right = b.slice(prefix,b.length-suffix), width = right.length+1;
  if ((left.length+1)*width > 1_000_000) throw new Error('改动范围过大，请缩小本次比较选段；候选原输入保留。');
  const lcs = new Uint16Array((left.length+1)*width);
  for (let i=left.length-1;i>=0;i--) for (let j=right.length-1;j>=0;j--) lcs[i*width+j] = left[i] === right[j] ? 1+lcs[(i+1)*width+j+1] : Math.max(lcs[(i+1)*width+j],lcs[i*width+j+1]);
  const result: EmotionTextChange[] = []; let offset = 0;
  const push = (kind: EmotionTextChange['kind'], text: string) => {
    if (!text) return;
    const end = offset + (kind === 'add' ? 0 : Array.from(text).length), last = result.at(-1);
    if (last?.kind === kind && last.end === offset) { last.text += text; last.end = end; } else result.push({ kind,text,start:offset,end });
    offset = end;
  };
  push('equal',a.slice(0,prefix).join(''));
  let i=0,j=0;
  while(i<left.length || j<right.length) {
    if (i<left.length && j<right.length && left[i] === right[j]) { push('equal',left[i++]); j++; }
    else if (i<left.length && (j===right.length || lcs[(i+1)*width+j] >= lcs[i*width+j+1])) push('remove',left[i++]);
    else push('add',right[j++]);
  }
  push('equal',a.slice(a.length-suffix).join('')); return result;
}
export function protectionChanged(diff: EmotionTextChange[], range: { start: number; end: number }): boolean {
  return diff.some(x => x.kind === 'remove' && x.start < range.end && x.end > range.start || x.kind === 'add' && x.start > range.start && x.start < range.end);
}

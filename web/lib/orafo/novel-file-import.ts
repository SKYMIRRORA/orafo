import { z } from 'zod';
import { api, type Http } from './http';
import { getSessionScope } from './session-scope';
import { preparationHash } from './script-source';
import { assertNovelScope, type NovelScope } from './novel-store';
import { decodeNovelUtf8, NOVEL_SOURCE_MAX_BYTES, parseNovelSource, type NovelSource } from './novel-source';
import { novelImportOriginSchema, validateNovelImportOrigin } from './novel-import-origin';

const previewSchema = z.object({ schemaVersion: z.literal(1), scope: z.object({ projectId: z.string().uuid(), branchId: z.string().uuid(), scriptId: z.string().uuid() }).strict(), text: z.string().max(2_000_000), origin: novelImportOriginSchema }).strict();
const aborted = () => new DOMException('文件读取已取消；旧预览和未保存内容保持不变。', 'AbortError');
async function binaryHash(bytes: Uint8Array) { return [...new Uint8Array(await crypto.subtle.digest('SHA-256', new Uint8Array(bytes)))].map(n => n.toString(16).padStart(2, '0')).join(''); }

/** DOCX/EPUB are explicitly sent to this ORAFO service; text formats stay local. */
export async function importNovelFile(file: File, scope: NovelScope, options: { signal?: AbortSignal; isCurrent?: () => boolean; http?: Pick<Http, 'request'> } = {}): Promise<NovelSource> {
  const session = getSessionScope();
  const check = () => { const now = getSessionScope(); if (options.signal?.aborted || options.isCurrent?.() === false || now.generation !== session.generation || now.identity !== session.identity || now.phase !== session.phase) throw aborted(); };
  check();
  if (file.size > NOVEL_SOURCE_MAX_BYTES) throw new Error('小说文件超过 8 MiB，请拆分来源；没有读取或截断正文。');
  const docx = /\.docx$/i.test(file.name), epub = /\.epub$/i.test(file.name), container = docx || epub;
  if (!container && !/\.(txt|md|markdown|fountain)$/i.test(file.name)) throw new Error('支持 UTF-8 TXT、Markdown、Fountain、DOCX 纯段落与无 CSS 依赖的纯文字 EPUB；PDF、DOC、DOCM 请先转为纯文本。');
  const bytes = new Uint8Array(await file.arrayBuffer()); check();
  if (bytes.byteLength !== file.size || bytes.byteLength > NOVEL_SOURCE_MAX_BYTES) throw new Error('文件字节无法核对，没有替换旧预览。');
  if (!container) { const source = await parseNovelSource(decodeNovelUtf8(bytes, { fileName: file.name }), { fileName: file.name }); check(); return source; }
  assertNovelScope(scope);
  if (session.phase !== 'active') throw new Error('请先核对当前登录账号，再发送原著文件解析。');
  const fingerprint = await binaryHash(bytes); check();
  const form = new FormData(); form.append('file', new Blob([new Uint8Array(bytes)], { type: epub ? 'application/epub+zip' : 'application/vnd.openxmlformats-officedocument.wordprocessingml.document' }), file.name);
  const packet = previewSchema.parse(await (options.http ?? api).request('POST', `/projects/${encodeURIComponent(scope.projectId)}/novel-source-preview?branchId=${encodeURIComponent(scope.branchId)}&scriptId=${encodeURIComponent(scope.scriptId)}`, form, undefined, { signal: options.signal })); check();
  if (packet.origin.format !== (epub ? 'epub_spine_text' : 'docx_main_text') || Object.keys(scope).some(key => packet.scope[key as keyof NovelScope] !== scope[key as keyof NovelScope]) || packet.origin.originalName !== file.name || packet.origin.originalByteLength !== bytes.length || packet.origin.binarySHA256 !== fingerprint || await preparationHash(packet.text) !== packet.origin.textSHA256) throw new Error('原著文件回执不属于本次格式、文件、工程或原文，旧预览保持不变。');
  check();
  const source = await parseNovelSource(packet.text, { fileName: file.name.replace(/\.(docx|epub)$/i, '.txt') }); check();
  const origin = validateNovelImportOrigin(packet.origin, source.rawText, source.rawHash)!;
  return { ...source, importOrigin: origin };
}

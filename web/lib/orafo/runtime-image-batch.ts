import { z } from 'zod';
import { api } from './http';
import { IMAGE_PROVIDER_IDS, type ImageGenerationBody } from './runtime';
import type { GenerationQuote } from './generation-quote';

const uuid = z.string().regex(/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/).refine(id => id !== '00000000-0000-0000-0000-000000000000');
const integer = z.number().int().min(0).max(Number.MAX_SAFE_INTEGER);
const scalar = z.string();
const validScalar = (value: string) => !Array.from(value).some(c => { const n = c.codePointAt(0)!; return n >= 0xd800 && n <= 0xdfff; });
export const imageBatchQuoteSchema = z.object({ version: scalar.min(1), credits: integer.min(1), estimate: z.boolean(), lines: z.array(z.object({ sku: scalar.min(1), model: scalar.min(1), calls: integer.min(1), perCall: integer.min(1), credits: integer.min(1) }).strict()).min(1).max(4) }).strict();
const fence = z.object({ references: z.array(z.object({ entityId: uuid, takeId: uuid, assetId: uuid, sourceVersion: z.object({ entityRevision: integer.min(1), takeRevision: integer.min(1), sha256: z.string().regex(/^[0-9a-f]{64}$/), bindingId: uuid.optional(), bindingRevision: integer.min(1).optional(), legacyBoardItemId: uuid.optional(), legacyBoardItemRevision: integer.min(1).optional() }).strict() }).strict()).max(3), target: z.object({ entityId: uuid, entityRevision: integer.min(1), propBindings: z.array(z.object({ bindingId: uuid, bindingRevision: integer.min(1) }).strict()).max(256) }).strict().optional() }).strict();
const itemSchema = z.object({ id: uuid, sessionId: uuid.optional(), projectId: uuid, branchId: uuid, targetObjectId: uuid, goal: scalar.min(1).max(16000), modality: z.literal('image'), mode: z.literal('delegate'), size: scalar.min(1).max(40), budget: z.object({ maxSteps: z.literal(1), maxImages: z.literal(1) }).strict(), referenceAssetIds: z.array(uuid).max(3).optional(), referenceFence: fence.optional(), imageCapabilityId: z.enum(['image.generate', 'image.multireference']).optional(), imageProvider: z.enum(IMAGE_PROVIDER_IDS).optional() }).strict();
export type ImageBatchRequest = { schemaVersion: 1; batchId: string; projectId: string; branchId: string; targetObjectId: string; items: (ImageGenerationBody & { sessionId?: string })[]; expectedQuote: GenerationQuote; executionPolicy?: 'sequential-v1' };
export type ImageBatchReceipt = { schemaVersion: 1; batchId: string; requestDigest: string; state: 'accepted' | 'rejected'; code?: string; message?: string; request: ImageBatchRequest; quote: GenerationQuote; children: { ordinal: number; runId: string; operationId: string }[] };
const requestSchema = z.object({ schemaVersion: z.literal(1), batchId: uuid, projectId: uuid, branchId: uuid, targetObjectId: uuid, items: z.array(itemSchema).min(2).max(4), expectedQuote: imageBatchQuoteSchema, executionPolicy: z.literal('sequential-v1').optional() }).strict();

// Protocol v1 hashes the original raw JSON body, not a Go struct with defaults.
// Object keys use UTF-16 order; arrays/presence are retained. JSON.stringify
// string escaping intentionally leaves HTML and U+2028/U+2029 literal.
export function canonicalImageBatchJSON(value: unknown, depth = 0): string {
  if (depth > 32) throw new Error('批次正文嵌套过深，没有发送请求。');
  if (value === null || typeof value === 'boolean') return JSON.stringify(value);
  if (typeof value === 'number') { if (!Number.isSafeInteger(value)) throw new Error('批次数值无法精确核对。'); return JSON.stringify(value); }
  if (typeof value === 'string') { if (!validScalar(value)) throw new Error('批次正文含孤立代理字符。'); return JSON.stringify(value); }
  if (Array.isArray(value)) { if (Array.from({ length: value.length }, (_, i) => i).some(i => !Object.hasOwn(value, i))) throw new Error('批次不能含空数组槽位。'); return '[' + value.map(item => canonicalImageBatchJSON(item, depth + 1)).join(',') + ']'; }
  if (value && typeof value === 'object' && Object.getPrototypeOf(value) === Object.prototype) return '{' + Object.keys(value).sort().map(key => { if (!validScalar(key)) throw new Error('批次字段含孤立代理字符。'); return JSON.stringify(key) + ':' + canonicalImageBatchJSON((value as Record<string, unknown>)[key], depth + 1); }).join(',') + '}';
  throw new Error('批次正文含无法原样保存的字段。');
}
export async function imageBatchRequestDigest(request: ImageBatchRequest) {
  const raw = canonicalImageBatchJSON(request);
  if (new TextEncoder().encode(raw).length > 256 * 1024) throw new Error('批次正文超过安全保存范围。');
  return Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(raw))), n => n.toString(16).padStart(2, '0')).join('');
}
export function sameImageBatchQuote(a: GenerationQuote, b: GenerationQuote) { return canonicalImageBatchJSON(a) === canonicalImageBatchJSON(b); }
export function validateImageBatchRequest(value: unknown): ImageBatchRequest {
  const body = requestSchema.parse(value) as ImageBatchRequest;
  const common = (item: ImageBatchRequest['items'][number]) => { const { id: _id, sessionId: _sessionId, ...rest } = item; return canonicalImageBatchJSON(rest); };
  if (new Set(body.items.map(item => item.id)).size !== body.items.length || new Set(body.items.map(item => item.sessionId ?? item.id)).size !== body.items.length) throw new Error('原子任务编号重复，没有发送请求。');
  if (body.items.some(item => item.projectId !== body.projectId || item.branchId !== body.branchId || item.targetObjectId !== body.targetObjectId || common(item) !== common(body.items[0]) || item.imageProvider && item.imageCapabilityId || item.imageCapabilityId === 'image.generate' && item.referenceAssetIds?.length || new Set(item.referenceAssetIds ?? []).size !== (item.referenceAssetIds?.length ?? 0))) throw new Error('本批必须是同一卡片、同一完整普通图像请求。');
  if (body.expectedQuote.lines.reduce((sum, line) => sum + line.calls, 0) !== body.items.length || body.expectedQuote.lines.some(line => !Number.isSafeInteger(line.perCall * line.calls) || line.credits !== line.perCall * line.calls) || body.expectedQuote.lines.reduce((sum, line) => sum + line.credits, 0) !== body.expectedQuote.credits) throw new Error('整批完整报价与张数不一致，没有发送请求。');
  canonicalImageBatchJSON(body); return body;
}
const receiptSchema = z.object({ schemaVersion: z.literal(1), batchId: uuid, requestDigest: z.string().regex(/^[0-9a-f]{64}$/), state: z.enum(['accepted', 'rejected']), code: scalar.max(200).optional(), message: scalar.max(2000).optional(), request: requestSchema, quote: imageBatchQuoteSchema, children: z.array(z.object({ ordinal: integer, runId: uuid, operationId: scalar.min(1).max(100) }).strict()).max(4) }).strict();
export async function validateImageBatchReceipt(value: unknown, request: ImageBatchRequest, digest?: string): Promise<ImageBatchReceipt> {
  const receipt = receiptSchema.parse(value) as ImageBatchReceipt;
  canonicalImageBatchJSON(receipt);
  validateImageBatchRequest(receipt.request);
  if (receipt.batchId !== request.batchId || receipt.requestDigest !== (digest ?? await imageBatchRequestDigest(request)) || canonicalImageBatchJSON(receipt.request) !== canonicalImageBatchJSON(request) || !sameImageBatchQuote(receipt.quote, request.expectedQuote)) throw new Error('原批次回执与冻结正文、报价或摘要不符，原编号已保留。');
  if (receipt.state === 'accepted' ? receipt.children.length !== request.items.length || receipt.children.some((child, i) => child.ordinal !== i || child.runId !== request.items[i].id || child.operationId !== `${child.runId}-step-0001`) : receipt.children.length !== 0 || !receipt.code) throw new Error('原批次子任务顺序或接单状态无法核对，原编号已保留。');
  return receipt;
}
export async function createImageBatch(request: ImageBatchRequest): Promise<ImageBatchReceipt> {
  validateImageBatchRequest(request);
  return validateImageBatchReceipt(await api.request('POST', '/runtime/image-batches', request, undefined, { keepalive: true }), request);
}
export async function getImageBatch(batchId: string, projectId: string, branchId: string): Promise<unknown> {
  uuid.parse(batchId); uuid.parse(projectId); uuid.parse(branchId);
  return api.request('GET', `/runtime/image-batches/${batchId}?${new URLSearchParams({ projectId, branchId })}`);
}

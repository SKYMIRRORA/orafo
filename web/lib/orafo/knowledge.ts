import { captureSessionOperation, sessionOperationHttp } from './session-operation';
import { api, OrafoApiError, type Http } from './http';
import type { DramaMemeSelection } from './drama-creative';
import { z } from 'zod';

export type MemeStatus = 'candidate' | 'verified' | 'expired' | 'archived';
export type MemeSource = { title: string; url: string; publishedAt?: string; checkedAt?: string };
export type KnowledgeMeme = {
 id: string; title: string; summary: string; status: MemeStatus;
 observedAt: string; lastObservedAt?: string; verifiedAt?: string; expiresAt: string; revision: number;
 tags: string[]; mechanism: string; characters: string[]; uses: string[]; pitfalls: string[]; sources: MemeSource[];
 modelInputPermission?: ModelInputPermission | null;
};
export type ModelInputPermission = { status: 'allowed' | 'revoked' | 'unknown'; revision: number; basis?: string; validUntil?: string | null; grantedBy?: string; grantedAt?: string | null; sourceDigest?: string };
export const knowledgePermissionState = (meme: KnowledgeMeme) => meme.modelInputPermission?.status ?? 'unknown';
export type KnowledgeLibrary = {
 items: KnowledgeMeme[]; updatedAt: string;
 refresh: { state: 'idle' | 'running' | 'failed' | 'completed'; lastAttemptAt?: string; lastSuccessAt?: string; message: string };
 sources: { id: string; title: string; url: string; enabled: boolean; intervalMinutes: number; lastAttemptAt?: string; lastSuccessAt?: string; lastError?: string; sourceUpdatedAt?: string; freshness?: 'current' | 'observed_only' | 'stale' | 'unavailable' }[];
 automation: { enabled: boolean; intervalMinutes: number; nextRefreshAt?: string };
 truncated?: boolean;
 nextCursor?: string;
 pageSize?: number;
};
export type MemeImport = Omit<KnowledgeMeme, 'status' | 'revision' | 'verifiedAt' | 'lastObservedAt' | 'modelInputPermission'>;
export type MemeFilter = 'all' | 'verified' | 'candidate' | 'expired' | 'archived';
export type KnowledgeListQuery = { q?: string; status?: MemeFilter; cursor?: string; limit?: number };

export function createKnowledgeClient(http: Http = api) {
 return {
  list: (query: KnowledgeListQuery = {}) => {
   const params = new URLSearchParams();
   if (query.q?.trim()) params.set('q', query.q.trim());
   if (query.status && query.status !== 'all') params.set('status', query.status);
   if (query.cursor) params.set('cursor', query.cursor);
   if (query.limit !== undefined) params.set('limit', String(query.limit));
   return http.request<KnowledgeLibrary>('GET', `/knowledge/memes${params.size ? `?${params}` : ''}`);
  },
  get: (id: string) => http.request<KnowledgeMeme>('GET', `/knowledge/memes/${encodeURIComponent(id)}`),
  refresh: () => http.request<KnowledgeLibrary>('POST', '/knowledge/memes/refresh', {}),
  automation: (enabled: boolean) => http.request<KnowledgeLibrary>('POST', '/knowledge/memes/automation', { enabled }),
  import: (meme: MemeImport) => http.request<KnowledgeMeme>('POST', '/knowledge/memes/import', meme),
  review: (meme: KnowledgeMeme, status: 'candidate' | 'verified' | 'archived', content?: MemeImport) => http.request<KnowledgeMeme>('PATCH', `/knowledge/memes/${encodeURIComponent(meme.id)}`, { expectedRevision: meme.revision, status, ...(content ? { content } : {}) }),
 };
}
export const knowledge = createKnowledgeClient();

export function knowledgeSourceStatus(data: Pick<KnowledgeLibrary, "refresh" | "sources"> | null, notice: string) {
  const refreshFailed = data?.refresh.state === "failed";
  const partial = !!data?.sources.some(source => source.lastError);
  const text = notice || (refreshFailed ? "来源检查暂未成功，保留原有记录与时间。" : partial ? "部分来源暂时未读到，已有记录保留。" : "");
  return { text, reread: Boolean(text) };
}

export function effectiveMemeStatus(meme: Pick<KnowledgeMeme, 'status' | 'expiresAt'>, now = Date.now()): MemeStatus {
 if (meme.status === 'archived') return 'archived';
 const expiry = Date.parse(meme.expiresAt);
 return meme.status === 'expired' || !Number.isFinite(expiry) || expiry <= now ? 'expired' : meme.status;
}
export const memeStatusNames: Record<MemeStatus, string> = { candidate: '待核验', verified: '已核验', expired: '已过期', archived: '已归档' };

export function knowledgeSingleLineList(values: string[]): string { return values.join('，'); }
export function parseKnowledgeSingleLineList(value: string): string[] { return value.split(/[\n，,]/).map(item => item.trim()).filter(Boolean); }

export function mergeKnowledgeCatalog(current: Record<string, KnowledgeMeme>, incoming: KnowledgeMeme[]): Record<string, KnowledgeMeme> {
 let next = current;
 const statusFence = (status: MemeStatus) => status === 'archived' ? 2 : status === 'expired' ? 1 : 0;
 for (const item of incoming) {
  const previous = next[item.id];
  if (previous && (item.revision < previous.revision || item.revision === previous.revision && statusFence(item.status) <= statusFence(previous.status))) continue;
  if (next === current) next = { ...current };
  next[item.id] = item;
 }
 return next;
}

export function filterKnowledgeMemes(items: KnowledgeMeme[], query: string, filter: MemeFilter, now = Date.now()) {
 const terms = query.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean);
 return items.filter(item => {
  const status = effectiveMemeStatus(item, now);
  if (filter === 'all' ? status === 'archived' : status !== filter) return false;
  const text = [item.title, item.summary, item.mechanism, ...item.tags, ...item.characters, ...item.uses, ...item.pitfalls].join(' ').toLocaleLowerCase();
  return terms.every(term => text.includes(term));
 });
}

export function safeKnowledgeSourceUrl(value: string): string | undefined {
 try {
  const url = new URL(value);
  if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) return undefined;
  return url.href;
 } catch { return undefined; }
}

export function knowledgeMemeSelection(meme: KnowledgeMeme, now = Date.now()): DramaMemeSelection | null {
 const status = effectiveMemeStatus(meme, now);
 if (status === 'expired' || status === 'archived') return null;
 return { id: meme.id, title: meme.title, mechanism: meme.mechanism, uses: meme.uses, pitfalls: meme.pitfalls,
  sourceUrls: meme.sources.flatMap(source => { const url = safeKnowledgeSourceUrl(source.url); return url ? [url] : []; }), status, verifiedAt: meme.verifiedAt, expiresAt: meme.expiresAt, revision: meme.revision, observedAt: meme.observedAt };
}

/** Local inspiration previews remain readable; sending their body needs a separate current grant. */
export function knowledgeMemeModelSelection(meme: KnowledgeMeme, now = Date.now()): DramaMemeSelection | null {
 const permission = meme.modelInputPermission;
 const deadline = permission?.validUntil ? Date.parse(permission.validUntil) : NaN;
 if (effectiveMemeStatus(meme, now) !== 'verified' || permission?.status !== 'allowed' || !Number.isFinite(deadline) || deadline <= now) return null;
 return knowledgeMemeSelection(meme, now);
}

export function knowledgeContentMatches(meme: KnowledgeMeme, input: MemeImport, status?: MemeStatus): boolean {
 if (status && meme.status !== status) return false;
 const project = (value: MemeImport) => ({ id: value.id, title: value.title, summary: value.summary, observedAt: Date.parse(value.observedAt), expiresAt: Date.parse(value.expiresAt), tags: value.tags, mechanism: value.mechanism, characters: value.characters, uses: value.uses, pitfalls: value.pitfalls, sources: value.sources.map(source => ({ title: source.title, url: source.url, publishedAt: source.publishedAt ? Date.parse(source.publishedAt) : null })) });
 return JSON.stringify(project(meme)) === JSON.stringify(project(input));
}

export function isCertainKnowledgeRejection(error: unknown): error is OrafoApiError {
 return error instanceof OrafoApiError && [400, 401, 403, 404, 409, 413, 415, 422, 429].includes(error.status);
}

export function validateKnowledgeInput(input: MemeImport, now = Date.now(), serverLastObservedAt?: string): string | null {
 const count = (value: string) => Array.from(value).length;
 if (!input.title.trim() || count(input.title) > 120) return '名称需填写，最多 120 字。';
 if (count(input.summary) > 2000 || count(input.mechanism) > 1000) return '简述最多 2000 字，剧情机制最多 1000 字。';
 for (const entries of [input.tags, input.characters, input.uses, input.pitfalls]) {
  if (entries.length > 16 || entries.some(value => !value.trim() || count(value) > 500)) return '每组最多 16 项，每项最多 500 字，请用换行分隔。';
 }
 if (input.sources.length < 1 || input.sources.length > 8 || input.sources.some(source => !safeKnowledgeSourceUrl(source.url) || source.url.length > 2048 || count(source.title) > 200)) return '需提供 1 至 8 个完整的出处链接，每个不超过 2048 字。';
 const observed = Date.parse(input.observedAt); const expires = Date.parse(input.expiresAt);
 if (!Number.isFinite(observed) || observed > now + 300_000) return '发现时间不能超过当前时间 5 分钟。';
 const serverObserved = serverLastObservedAt ? Date.parse(serverLastObservedAt) : observed;
 const anchor = Number.isFinite(serverObserved) ? Math.max(observed, serverObserved) : observed;
 if (!Number.isFinite(expires) || expires <= observed || expires > anchor + 7 * 86400_000) return '有效期需晚于发现时间，最长为最近一次真实发现后的 7 天。';
 return null;
}

export function formatKnowledgeTime(value?: string): string {
 if (!value || !Number.isFinite(Date.parse(value))) return '未记录';
 return new Intl.DateTimeFormat('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false }).format(new Date(value));
}

const permissionUUID = z.string().uuid(), permissionSHA = z.string().regex(/^[a-f0-9]{64}$/);
const permissionReceiptSchema = z.object({ commandId: permissionUUID, knowledgeId: permissionUUID, action: z.enum(['grant', 'withdraw']), sourceRevision: z.number().int().positive(), permissionRevision: z.number().int().positive(), status: z.enum(['allowed', 'revoked']), sourceDigest: permissionSHA, createdAt: z.string() }).strict();
export type KnowledgePermissionReceipt = z.infer<typeof permissionReceiptSchema>;
const permissionOperationSchema = z.object({ commandId: permissionUUID, knowledgeId: permissionUUID, action: z.enum(['grant', 'withdraw']), expectedRevision: z.number().int().positive(), expectedPermissionRevision: z.number().int().nonnegative(), requestDigest: permissionSHA, state: z.enum(['pending', 'accepted', 'rejected']), createdAt: z.string(), receipt: permissionReceiptSchema.optional() }).strict();
export type KnowledgePermissionOperation = z.infer<typeof permissionOperationSchema>;
export const knowledgePermissionOperationsForCard = (operations: KnowledgePermissionOperation[], knowledgeId: string) => operations.filter(operation => operation.knowledgeId === knowledgeId || operation.state === 'pending');
const permissionJournalSchema = z.object({ version: z.literal(1), namespace: z.string(), operations: z.array(permissionOperationSchema).max(200) }).strict();
export class KnowledgePermissionError extends Error {
 constructor(readonly code: 'scope' | 'storage' | 'pending' | 'invalid', message: string) { super(message); this.name = 'KnowledgePermissionError'; }
}
const permissionStorageError = () => new KnowledgePermissionError('storage', '原许可操作身份未能安全保存，尚未发送。请恢复浏览器存储后再试。');
const permissionIdentityError = () => new KnowledgePermissionError('scope', '原知识许可身份无法核对；保留原 ID，不在当前账户恢复。');
const permissionInvalid = () => new KnowledgePermissionError('invalid', '许可回执无法核对，请查询原操作，不要重新提交。');
async function permissionDigest(value: string) { return Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(value))), byte => byte.toString(16).padStart(2, '0')).join(''); }
/** Only body-free command metadata is durable. Permission explanations remain in the original page's RAM. */
export class KnowledgePermissionClient {
 private readonly http: Pick<Http, 'request'>;
 private readonly storage: Pick<Storage, 'getItem' | 'setItem'> | undefined;
 private readonly current: () => string;
 private readonly slot: string;
 private busy = false;
 private operationGuard: (() => void) | null = null;
 private readonly enforceSession: boolean;
 constructor(readonly namespace: string, deps: { http?: Pick<Http, 'request'>; storage?: Pick<Storage, 'getItem' | 'setItem'>; current?: () => string } = {}) {
  if (namespace.split(':').length !== 2 || namespace.split(':').some(value => !permissionUUID.safeParse(value).success)) throw permissionIdentityError();
  this.enforceSession = !deps.http; this.http = deps.http ?? sessionOperationHttp({workspaceId:namespace.split(':')[0],userId:namespace.split(':')[1]},()=>this.operationGuard); this.current = deps.current ?? (() => namespace); this.slot = `orafo:knowledge-model-input:v1:${namespace}`;
  try { this.storage = deps.storage ?? (typeof localStorage === 'undefined' ? undefined : localStorage); } catch { this.storage = undefined; }
 }
 private assertCurrent() { if (this.current() !== this.namespace) throw permissionIdentityError(); }
 operations(): KnowledgePermissionOperation[] {
  this.assertCurrent();
  try { if (!this.storage) throw permissionStorageError(); const raw = this.storage.getItem(this.slot); if (raw === null) return []; const value = permissionJournalSchema.parse(JSON.parse(raw)); if (value.namespace !== this.namespace) throw permissionIdentityError(); return value.operations; } catch { throw permissionStorageError(); }
 }
 private save(operation: KnowledgePermissionOperation) {
  this.operationGuard?.();
  this.assertCurrent(); const previous = this.operations(), old = previous.find(row => row.commandId === operation.commandId);
  if (old && (old.requestDigest !== operation.requestDigest || old.knowledgeId !== operation.knowledgeId || old.action !== operation.action)) throw permissionIdentityError();
  const operations = [...previous.filter(row => row.commandId !== operation.commandId), permissionOperationSchema.parse(operation)];
  while (operations.length > 200) { const index = operations.findIndex(row => row.state !== 'pending'); if (index < 0) throw permissionStorageError(); operations.splice(index, 1); }
  const raw = JSON.stringify({ version: 1, namespace: this.namespace, operations });
  try { if (!this.storage) throw permissionStorageError(); this.storage.setItem(this.slot, raw); if (this.storage.getItem(this.slot) !== raw) throw permissionStorageError(); } catch { throw permissionStorageError(); }
 }
 private check(raw: unknown, op: KnowledgePermissionOperation) {
  const parsed = permissionReceiptSchema.safeParse(raw); if (!parsed.success) throw permissionInvalid(); const value = parsed.data;
  if (value.commandId !== op.commandId || value.knowledgeId !== op.knowledgeId || value.action !== op.action || value.sourceRevision !== op.expectedRevision + 1 || value.permissionRevision !== op.expectedPermissionRevision + 1 || value.status !== (op.action === 'grant' ? 'allowed' : 'revoked')) throw permissionInvalid();
  return value;
 }
 async command(meme: KnowledgeMeme, action: 'grant' | 'withdraw', grant?: { basis: string; validUntil: string }) {
  this.assertCurrent(); if (this.busy || this.operations().some(row => row.state === 'pending')) throw new KnowledgePermissionError('pending', '原许可操作结果待核对，请先查询原 ID；没有发送新操作。');
  if (!permissionUUID.safeParse(meme.id).success || !Number.isSafeInteger(meme.revision) || meme.revision < 1) throw permissionInvalid();
  if (action === 'grant' && (!grant || effectiveMemeStatus(meme) !== 'verified' || !grant.basis.trim() || Array.from(grant.basis.trim()).length > 1000 || grant.basis.includes('\0') || !Number.isFinite(Date.parse(grant.validUntil)) || Date.parse(grant.validUntil) <= Date.now() || Date.parse(grant.validUntil) > Date.parse(meme.expiresAt))) throw new KnowledgePermissionError('invalid', '允许模型输入前，请核验条目，填写不超过1000字的依据及未来有效期；许可不得晚于条目有效期。');
  const guard = captureSessionOperation({ workspaceId: this.namespace.split(':')[0], userId: this.namespace.split(':')[1] }, this.enforceSession); guard();
  this.busy = true; this.operationGuard = guard;
  try {
   const request = { commandId: crypto.randomUUID(), action, expectedRevision: meme.revision, expectedPermissionRevision: meme.modelInputPermission?.revision ?? 0, ...(action === 'grant' ? { basis: grant!.basis.trim(), validUntil: grant!.validUntil } : {}) };
   const op: KnowledgePermissionOperation = { commandId: request.commandId, knowledgeId: meme.id, action, expectedRevision: request.expectedRevision, expectedPermissionRevision: request.expectedPermissionRevision, requestDigest: await permissionDigest(JSON.stringify(request)), state: 'pending', createdAt: new Date().toISOString() };
   this.save(op);
   try { const receipt = this.check(await this.http.request('POST', `/knowledge/memes/${meme.id}/model-input/commands`, request), op); this.assertCurrent(); this.save({ ...op, state: 'accepted', receipt }); return receipt; }
   catch (error) { if (error instanceof OrafoApiError && error.code !== 'auth_scope_changed' && error.status >= 400 && error.status < 500 && ![408, 425, 429].includes(error.status)) this.save({ ...op, state: 'rejected' }); throw error; }
  } finally { this.busy = false; this.operationGuard = null; }
 }
 async recover(operation: KnowledgePermissionOperation) {
  this.assertCurrent(); const original = this.operations().find(row => row.commandId === operation.commandId); if (!original || JSON.stringify(original) !== JSON.stringify(operation)) throw permissionIdentityError();
  try { const receipt = this.check(await this.http.request('GET', `/knowledge/memes/${original.knowledgeId}/model-input/commands/${original.commandId}`), original); this.assertCurrent(); this.save({ ...original, state: 'accepted', receipt }); return receipt; }
  catch (error) { if (error instanceof OrafoApiError && error.status === 404) throw new KnowledgePermissionError('pending', '暂未读到原许可回执，不能证明请求未受理；保留原 ID，仅查询原操作。'); throw error; }
 }
}

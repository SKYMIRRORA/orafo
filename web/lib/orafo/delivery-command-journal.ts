import { z } from 'zod';
import { api, OrafoApiError, type Http } from './http';
import { shownError } from './shown-error';
import { getSessionScope } from './session-scope';
import { isPreparedCommandNotDispatched, prepareLeasedCommand, sendPreparedLeasedCommand } from './projects';
import type { PlannedCommand } from './diff';
import { sameDeliveryValue, type DeliveryScope } from './delivery-workbench';

const uuid = z.string().uuid(), object = z.record(z.string(), z.unknown());
const kinds = ['brief.updateDocument', 'delivery.saveDraft', 'delivery.freeze', 'review.decide', 'delivery.seal'] as const;
const scopeSchema = z.object({ namespace: z.string().min(1), workspaceId: uuid, actorId: uuid, projectId: uuid, branchId: uuid }).strict();
const requestSchema = z.object({ commandId: uuid, type: z.enum(kinds), schemaVersion: z.literal(1), workspaceId: uuid, projectId: uuid, branchId: uuid, actor: z.object({ kind: z.literal('user'), id: uuid }).strict(), scope: z.object({ entityIds: z.array(uuid), assetIds: z.array(uuid).optional(), usageIds: z.array(uuid).optional(), boardItemIds: z.array(uuid).optional() }).strict(), expectedRevisions: z.record(z.string(), z.number().int().nonnegative()), payload: object, correlationId: z.string().min(1), causationId: z.string().optional() }).strict();
const resultSchema = z.object({ commandId: uuid, branchId: uuid, projectRevision: z.number().int().positive(), revisions: z.record(z.string(), z.number().int().nonnegative()), eventId: z.number().int().positive(), changes: z.array(object) }).passthrough();
const resultSummarySchema = resultSchema.omit({ changes: true }).strict();
const operationSchema = z.object({ schemaVersion: z.literal(1), scope: scopeSchema, id: uuid, request: requestSchema, state: z.enum(['pending', 'accepted', 'not_sent', 'rejected']), createdAt: z.number().finite(), result: resultSummarySchema.optional(), error: z.string().optional(), code: z.string().optional() }).strict();
export type DeliveryOperation = z.infer<typeof operationSchema>;
type StorageLike = Pick<Storage, 'getItem' | 'setItem' | 'removeItem' | 'length' | 'key'>;
const sending = new Set<string>();
const blocked = () => Error('原交付提交仍待核对。请只查询原命令，不要换身份重复发送。');
const invalid = () => Error('原交付完整请求、来源或回执无法核对，原提交身份仍保留。');
function summarizeResult(value: z.infer<typeof resultSchema>): z.infer<typeof resultSummarySchema> { return { commandId: value.commandId, branchId: value.branchId, projectRevision: value.projectRevision, revisions: value.revisions, eventId: value.eventId }; }
export class DeliveryCommandJournal {
  private readonly prefix: string;
  private readonly generation = getSessionScope().generation;
  private readonly storage?: StorageLike;
  private readonly http: Pick<Http, 'request'>;
  private readonly send: typeof sendPreparedLeasedCommand;
  private readonly namespaceCurrent: () => boolean;
  constructor(readonly scope: DeliveryScope, deps: { storage?: StorageLike; http?: Pick<Http, 'request'>; sendPrepared?: typeof sendPreparedLeasedCommand; isNamespaceCurrent?: () => boolean } = {}) {
    scopeSchema.parse(scope); this.prefix = `orafo:delivery-command:v1:${encodeURIComponent(scope.namespace)}:${scope.projectId}:${scope.branchId}:`;
    this.http = deps.http ?? api; this.send = deps.sendPrepared ?? sendPreparedLeasedCommand; this.namespaceCurrent = deps.isNamespaceCurrent ?? (() => false);
    try { this.storage = deps.storage ?? (typeof localStorage === 'undefined' ? undefined : localStorage); } catch { this.storage = undefined; }
  }
  private current() { const session = getSessionScope(); return this.namespaceCurrent() && session.phase === 'active' && session.generation === this.generation && session.identity === `${this.scope.workspaceId}:${this.scope.actorId}`; }
  private validate(operation: DeliveryOperation) {
    if (!sameDeliveryValue(operation.scope, this.scope) || operation.id !== operation.request.commandId || operation.request.workspaceId !== this.scope.workspaceId || operation.request.projectId !== this.scope.projectId || operation.request.branchId !== this.scope.branchId || operation.request.actor.id !== this.scope.actorId || operation.state === 'accepted' && (!operation.result || operation.result.commandId !== operation.id || operation.result.branchId !== this.scope.branchId)) throw invalid();
    return operation;
  }
  entries(): DeliveryOperation[] {
    if (!this.storage) throw Error('本机原提交记录无法保存；本次不会发送修改。');
    const rows: DeliveryOperation[] = [];
    for (let index = 0; index < this.storage.length; index++) { const key = this.storage.key(index); if (!key?.startsWith(this.prefix)) continue; try { const operation = this.validate(operationSchema.parse(JSON.parse(this.storage.getItem(key) ?? 'null'))); if (key !== this.prefix + operation.id) throw invalid(); rows.push(operation); } catch { throw invalid(); } }
    return rows.sort((a, b) => b.createdAt - a.createdAt || a.id.localeCompare(b.id));
  }
  private persist(operation: DeliveryOperation) {
    this.validate(operation); if (!this.storage) throw invalid(); const key = this.prefix + operation.id, text = JSON.stringify(operation); this.storage.setItem(key, text); if (this.storage.getItem(key) !== text) throw invalid();
  }
  private original(operation: DeliveryOperation) { const rows = this.entries(), stored = rows.find(row => row.id === operation.id); if (!stored || stored.state !== 'pending' || !sameDeliveryValue(stored, operation) || rows.some(row => row.id !== operation.id && row.state === 'pending')) throw blocked(); }
  async execute(planned: PlannedCommand): Promise<DeliveryOperation> {
    if (!this.current()) throw Error('账号或数据来源已变化，没有发送交付修改。');
    if (sending.has(this.prefix) || this.entries().some(row => row.state === 'pending')) throw blocked();
    const request = requestSchema.parse(prepareLeasedCommand(this.scope, { projectId: this.scope.projectId, branchId: this.scope.branchId }, planned));
    const operation: DeliveryOperation = { schemaVersion: 1, scope: this.scope, id: request.commandId, request, state: 'pending', createdAt: Date.now() };
    // The original command ID and full request must survive before preflight,
    // file staging, lease acquisition, or the final HTTP write can begin.
    this.persist(operation); this.original(operation); sending.add(this.prefix);
    try {
      const action = request.type === 'delivery.freeze' ? 'freeze' as const : request.type === 'delivery.seal' ? 'seal' as const : undefined;
      const raw = await this.send(request, { isCurrent: () => this.current(), beforePost: () => { if (!this.current()) throw invalid(); this.original(operation); }, ...(action ? { deliveryAction: action } : {}) });
      if (!this.current()) throw blocked(); const result = resultSchema.parse(raw); if (result.commandId !== operation.id || result.branchId !== this.scope.branchId) throw invalid();
      const accepted: DeliveryOperation = { ...operation, state: 'accepted', result: summarizeResult(result) }; this.persist(accepted); return accepted;
    } catch (error) {
      if (isPreparedCommandNotDispatched(error)) { const known: DeliveryOperation = { ...operation, state: 'not_sent', code: 'LOCAL_NOT_DISPATCHED', error: shownError(error, '交付尚未派发。') }; this.persist(known); throw Error(known.error); }
      if (error instanceof OrafoApiError && [400, 409, 422].includes(error.status) && /^(invalid_argument|revision_conflict|brief_changed|delivery_incomplete|delivery_review_required|already_packaged|source_changed|checksum_mismatch|use_context_changed|delivery_use_|asset_use_)/.test(error.code)) { this.persist({ ...operation, state: 'rejected', code: error.code, error: shownError(error, '交付请求未通过核对，原提交已保留。') }); throw error; }
      throw Error(`${shownError(error, '交付响应尚待核对。')} 原提交 ${operation.id} 已保留，请只查询原命令。`);
    } finally { sending.delete(this.prefix); }
  }
  async recover(id: string): Promise<DeliveryOperation> {
    if (!this.current()) throw Error('当前账号或数据来源不属于原交付提交。');
    const operation = this.entries().find(row => row.id === id); if (!operation) throw invalid();
    const raw = await this.http.request<unknown>('GET', `/projects/${this.scope.projectId}/delivery/commands/${uuid.parse(id)}?branchId=${this.scope.branchId}`);
    if (!this.current() || !raw || typeof raw !== 'object') throw invalid(); const reply = raw as Record<string, unknown>;
    if (reply.schemaVersion !== 1 || reply.state !== 'accepted' || reply.commandId !== operation.id || reply.type !== operation.request.type || reply.actorId !== this.scope.actorId || typeof reply.canonicalRequest !== 'string' || typeof reply.requestHash !== 'string') throw invalid();
    const digest = Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(reply.canonicalRequest))), byte => byte.toString(16).padStart(2, '0')).join('');
    if (!this.current() || digest !== reply.requestHash || !sameDeliveryValue(JSON.parse(reply.canonicalRequest), operation.request) || !sameDeliveryValue(reply.request, operation.request)) throw invalid();
    const result = resultSchema.parse(reply.result); if (result.commandId !== operation.id || result.branchId !== this.scope.branchId) throw invalid();
    const accepted: DeliveryOperation = { ...operation, state: 'accepted', result: summarizeResult(result) }; this.persist(accepted); return accepted;
  }
}

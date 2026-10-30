import { teamRecipeSelectionSchema, type TeamRecipeSelection } from './team-recipe-selection';
import { captureSessionOperation, sessionOperationHttp } from './session-operation';
import { z } from 'zod';
import { api, OrafoApiError, type Http } from './http';
import type { DramaScope } from './drama-production';
import { requireProjectContextTask, type ProjectContextTaskType } from './drama-context-task';

const uuid = z.string().uuid(), sha = z.string().regex(/^[a-f0-9]{64}$/);
const array = <T extends z.ZodTypeAny>(schema: T) => z.array(schema).nullable().transform(value => value ?? []);
export const projectKnowledgePolicySchema = z.object({ mode: z.enum(['disabled', 'confirmed_workspace']), maxEntries: z.number().int().min(1).max(3).optional(), maxCharacters: z.number().int().min(1).max(12000).optional() }).strict();
export const projectKnowledgeReferenceSchema = z.object({ knowledgeId: uuid, revision: z.number().int().positive(), documentDigest: sha, permissionRevision: z.number().int().positive(), permissionDigest: sha }).strict();
export type ProjectKnowledgeReference = z.infer<typeof projectKnowledgeReferenceSchema>;
export const projectKnowledgePinSchema = z.object({ id: uuid, digest: sha }).strict();
export const projectKnowledgeSelectionSchema = z.object({ schemaVersion: z.literal(1), pin: projectKnowledgePinSchema, entries: array(projectKnowledgeReferenceSchema).refine(entries => entries.length >= 1 && entries.length <= 3 && new Set(entries.map(entry => entry.knowledgeId)).size === entries.length), inherited: z.boolean() }).strict();
export type ProjectKnowledgeSelection = z.infer<typeof projectKnowledgeSelectionSchema>;
const permissionSchema = z.object({ status: z.enum(['allowed', 'revoked', 'unknown']), revision: z.number().int().nonnegative(), basis: z.string().optional(), validUntil: z.string().nullable().optional(), grantedBy: z.string().optional(), grantedAt: z.string().nullable().optional(), sourceDigest: sha.optional() }).strict();
const documentSchema = z.object({ id: uuid, title: z.string(), summary: z.string(), status: z.enum(['candidate', 'verified', 'expired', 'archived']), revision: z.number().int().positive(), observedAt: z.string(), lastObservedAt: z.string().optional(), verifiedAt: z.string().optional(), expiresAt: z.string(), tags: array(z.string()), mechanism: z.string(), characters: array(z.string()), uses: array(z.string()), pitfalls: array(z.string()), sources: array(z.object({ title: z.string(), url: z.string(), publishedAt: z.string().optional(), checkedAt: z.string().optional() })), modelInputPermission: permissionSchema.nullable().optional() });
const sourceSchema = z.object({ reference: projectKnowledgeReferenceSchema, document: documentSchema });
export type ProjectKnowledgeSource = z.infer<typeof sourceSchema>;
const capsSchema = z.object({ maxEntries: z.number().int().min(1).max(3), maxCharacters: z.number().int().min(1).max(12000) });
const scopeFields = { projectId: uuid, branchId: uuid, targetObjectId: uuid, taskType: z.string() };
const sourcePageSchema = z.object({ ...scopeFields, sources: array(sourceSchema), truncated: z.boolean(), hasMore: z.boolean(), nextCursor: uuid.optional(), caps: capsSchema });
export type ProjectKnowledgeSourcePage = z.infer<typeof sourcePageSchema>;
const previewSchema = z.object({ ...scopeFields, queryDigest: sha, usable: z.boolean(), selection: projectKnowledgeSelectionSchema, sources: array(sourceSchema), caps: capsSchema, blockingCodes: array(z.string()), createdAt: z.string() });
export type ProjectKnowledgePreview = z.infer<typeof previewSchema>;
const previewMetadataSchema = z.object({ teamRecipeSelection:teamRecipeSelectionSchema.optional(), pin: projectKnowledgePinSchema, taskType: z.string(), queryDigest: sha, targetObjectId: uuid, usable: z.boolean() }).strict();
export type ProjectKnowledgePreviewMetadata = z.infer<typeof previewMetadataSchema>;
const usageSchema = z.object({ planId: uuid, taskId: uuid, generation: z.number().int().positive(), runId: uuid, knowledgeSelections: array(projectKnowledgeSelectionSchema), knowledgeInvalidated: z.boolean(), knowledgePayloadDeleted: z.boolean(), previews: array(previewMetadataSchema), usages: array(z.object({ operationId: z.string().min(1).max(500), step: z.number().int().min(1).max(64), attemptStatus: z.string(), usageCertainty: z.string(), selections: array(projectKnowledgeSelectionSchema), knowledgeIds: array(uuid) })) });
export type ProjectKnowledgeUsage = z.infer<typeof usageSchema>;
const operationSchema = z.object({ teamRecipeSelection:teamRecipeSelectionSchema.optional(), id: uuid, taskType: z.string(), queryDigest: sha, entries: z.array(projectKnowledgeReferenceSchema).min(1).max(3), requestDigest: sha, state: z.enum(['pending', 'accepted', 'rejected']), createdAt: z.string(), pinDigest: sha.optional() }).strict();
export type ProjectKnowledgeOperation = z.infer<typeof operationSchema>;
const journalSchema = z.object({ version: z.literal(1), scope: z.string(), operations: z.array(operationSchema).max(200) }).strict();
export class ProjectKnowledgeError extends Error {
  constructor(readonly code: 'scope' | 'journal' | 'pending' | 'invalid' | 'stale', message: string) { super(message); this.name = 'ProjectKnowledgeError'; }
}
const invalid = () => new ProjectKnowledgeError('invalid', '原知识参考回执无法核对，请查询原 ID；没有使用新的来源替代。');
const scopeError = () => new ProjectKnowledgeError('scope', '知识参考不属于当前作者、工程、分支或文稿。');
const journalError = () => new ProjectKnowledgeError('journal', '原知识参考身份未能安全保存或读取，没有发送新请求。');
export const projectKnowledgeAccessDenied = (error: unknown) => error instanceof OrafoApiError && [401, 403, 404].includes(error.status);
export const projectKnowledgeGoalKey = (taskType: string, goal: string) => JSON.stringify([taskType, goal.trim()]);
export const projectKnowledgeFrameKey = (scope: DramaScope, taskType: string, goal: string, basis: string) => JSON.stringify([scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId, taskType, goal, basis]);
export async function projectKnowledgeDigest(value: string) { return Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(value))), byte => byte.toString(16).padStart(2, '0')).join(''); }
export function sameKnowledgeReference(left: ProjectKnowledgeReference, right: ProjectKnowledgeReference) { return left.knowledgeId === right.knowledgeId && left.revision === right.revision && left.documentDigest === right.documentDigest && left.permissionRevision === right.permissionRevision && left.permissionDigest === right.permissionDigest; }
/** Preview journals store original request metadata only, never goal text, source bodies or permission explanations. */
export class DramaProjectKnowledgeClient {
  private readonly http: Pick<Http, 'request'>;
  private readonly storage: Pick<Storage, 'getItem' | 'setItem'> | undefined;
  private readonly identity: string;
  private readonly slot: string;
  private busy = false;
  private operationGuard: (() => void) | null = null;
  private readonly enforceSession: boolean;
 private readonly recipeSelection?:TeamRecipeSelection;
  constructor(readonly scope: DramaScope, deps: { http?: Pick<Http, 'request'>; storage?: Pick<Storage, 'getItem' | 'setItem'>; teamRecipeSelection?:TeamRecipeSelection } = {}) {
    if (Object.values(scope).some(value => !uuid.safeParse(value).success)) throw scopeError();
 this.recipeSelection=deps.teamRecipeSelection?teamRecipeSelectionSchema.parse(deps.teamRecipeSelection):undefined;
    this.identity = [scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId].join(':'); this.slot = `orafo:drama-project-knowledge:v1:${this.identity}`;
    this.enforceSession = !deps.http; this.http = deps.http ?? sessionOperationHttp(scope,()=>this.operationGuard); try { this.storage = deps.storage ?? (typeof localStorage === 'undefined' ? undefined : localStorage); } catch { this.storage = undefined; }
  }
  private query(selection:TeamRecipeSelection|null=this.recipeSelection??null) { const params=new URLSearchParams({ projectId: this.scope.projectId, branchId: this.scope.branchId, targetObjectId: this.scope.targetId }); if(selection)params.set('teamRecipeSelection',JSON.stringify(selection));return params; }
  operations(): ProjectKnowledgeOperation[] {
    try { if (!this.storage) throw journalError(); const raw = this.storage.getItem(this.slot); if (raw === null) return []; const parsed = journalSchema.parse(JSON.parse(raw)); if (parsed.scope !== this.identity) throw scopeError(); return parsed.operations; } catch { throw journalError(); }
  }
  private save(operation: ProjectKnowledgeOperation) {
    this.operationGuard?.();
    const previous = this.operations(), old = previous.find(value => value.id === operation.id);
    if (old && (old.requestDigest !== operation.requestDigest || old.taskType !== operation.taskType || old.queryDigest !== operation.queryDigest || old.pinDigest && old.pinDigest !== operation.pinDigest)) throw scopeError();
    const operations = [...previous.filter(value => value.id !== operation.id), operationSchema.parse(operation)];
    while (operations.length > 200) { const index = operations.findIndex(value => value.state !== 'pending'); if (index < 0) throw journalError(); operations.splice(index, 1); }
    const raw = JSON.stringify({ version: 1, scope: this.identity, operations });
    try { if (!this.storage) throw journalError(); this.storage.setItem(this.slot, raw); if (this.storage.getItem(this.slot) !== raw) throw journalError(); } catch { throw journalError(); }
  }
  private checkScope(value: { projectId: string; branchId: string; targetObjectId: string; taskType: string }, taskType: string) { if (value.projectId !== this.scope.projectId || value.branchId !== this.scope.branchId || value.targetObjectId !== this.scope.targetId || value.taskType !== taskType) throw scopeError(); }
  private checkSource(source: ProjectKnowledgeSource) {
    const { reference, document } = source, permission = document.modelInputPermission;
    if (document.id !== reference.knowledgeId || document.revision !== reference.revision || document.status !== 'verified' || !document.verifiedAt || !permission || permission.status !== 'allowed' || permission.revision !== reference.permissionRevision || !permission.basis?.trim() || !permission.sourceDigest || !uuid.safeParse(permission.grantedBy).success || !permission.grantedAt || Date.parse(document.expiresAt) <= Date.now() || !Number.isFinite(Date.parse(document.expiresAt)) || permission.validUntil && (!Number.isFinite(Date.parse(permission.validUntil)) || Date.parse(permission.validUntil) <= Date.now())) throw new ProjectKnowledgeError('stale', '原知识或模型输入许可已变化、过期或尚未确认；请重新读取来源，没有自动替换引用。');
  }
  async sources(taskType: ProjectContextTaskType, query = '', after = '') {
    requireProjectContextTask(taskType);
    const params = this.query(); params.set('taskType', taskType); if (query.trim()) params.set('query', query.trim()); if (after.trim()) params.set('after', after.trim());
    const parsed = sourcePageSchema.safeParse(await this.http.request('GET', `/runtime/drama-agents/v1/knowledge-sources?${params}`)); if (!parsed.success) throw invalid(); const value = parsed.data; this.checkScope(value, taskType); value.sources.forEach(source => this.checkSource(source)); if (new Set(value.sources.map(source => source.reference.knowledgeId)).size !== value.sources.length) throw invalid(); return value;
  }
  private checkPreview(raw: unknown, op: ProjectKnowledgeOperation) {
    const parsed = previewSchema.safeParse(raw); if (!parsed.success) throw invalid(); const value = parsed.data; this.checkScope(value, op.taskType);
    if (value.queryDigest !== op.queryDigest || value.selection.pin.id !== op.id || op.pinDigest && value.selection.pin.digest !== op.pinDigest || value.selection.inherited || value.selection.entries.length !== op.entries.length || value.selection.entries.some(ref => !op.entries.some(original => sameKnowledgeReference(ref, original)))) throw scopeError();
    if (value.usable) {
      if (value.blockingCodes.length || value.sources.length !== op.entries.length || value.sources.some(source => !op.entries.some(ref => sameKnowledgeReference(ref, source.reference)))) throw invalid(); value.sources.forEach(source => this.checkSource(source));
    } else if (value.sources.length) throw invalid();
    return value;
  }
  async preview(taskType: ProjectContextTaskType, goal: string, entries: ProjectKnowledgeReference[]) {
    requireProjectContextTask(taskType);
    if (this.busy || this.operations().some(value => value.state === 'pending')) throw new ProjectKnowledgeError('pending', '原知识预览结果待核对，请查询原 ID，没有发送新预览。');
    const normalized = goal.trim(); if (!normalized || Array.from(normalized).length > 4000 || normalized.includes('\0') || entries.length < 1 || entries.length > 3 || entries.some(value => !projectKnowledgeReferenceSchema.safeParse(value).success) || new Set(entries.map(value => value.knowledgeId)).size !== entries.length) throw invalid();
    const guard = captureSessionOperation(this.scope, this.enforceSession); guard();
    this.busy = true; this.operationGuard = guard;
    try {
      const request = { ...(this.recipeSelection?{teamRecipeSelection:this.recipeSelection}:{}), id: crypto.randomUUID(), projectId: this.scope.projectId, branchId: this.scope.branchId, targetObjectId: this.scope.targetId, taskType, goal: normalized, entries };
      const op: ProjectKnowledgeOperation = { ...(this.recipeSelection?{teamRecipeSelection:this.recipeSelection}:{}), id: request.id, taskType, queryDigest: await projectKnowledgeDigest(normalized), entries, requestDigest: await projectKnowledgeDigest(JSON.stringify(request)), state: 'pending', createdAt: new Date().toISOString() }; this.save(op);
      try { const value = this.checkPreview(await this.http.request('POST', '/runtime/drama-agents/v1/knowledge-preview', request), op); this.save({ ...op, state: 'accepted', pinDigest: value.selection.pin.digest }); return value; }
      catch (error) { if (error instanceof OrafoApiError && error.code !== 'auth_scope_changed' && error.status >= 400 && error.status < 500 && ![408, 425, 429].includes(error.status)) this.save({ ...op, state: 'rejected' }); throw error; }
    } finally { this.busy = false; this.operationGuard=null; }
  }
  async recover(operation: ProjectKnowledgeOperation) {
    const op = this.operations().find(value => value.id === operation.id); if (!op || op.requestDigest !== operation.requestDigest || op.taskType !== operation.taskType || op.queryDigest !== operation.queryDigest) throw scopeError();
    const params = this.query(op.teamRecipeSelection??null); params.set('taskType', op.taskType); params.set('queryDigest', op.queryDigest);
    try { const value = this.checkPreview(await this.http.request('GET', `/runtime/drama-agents/v1/knowledge-previews/${op.id}?${params}`), op); this.save({ ...op, state: 'accepted', pinDigest: value.selection.pin.digest }); return value; }
    catch (error) { if (error instanceof OrafoApiError && error.status === 404) throw new ProjectKnowledgeError('pending', '暂未读到原知识预览，不能证明请求未受理；保留原 ID，仅查询原操作。'); throw error; }
  }
  async usage(planId: string, taskId: string, generation: number, runId: string) {
    if (![planId, taskId, runId].every(value => uuid.safeParse(value).success) || !Number.isInteger(generation) || generation < 1) throw scopeError();
    const parsed = usageSchema.safeParse(await this.http.request('GET', `/runtime/drama-agents/v1/plans/${planId}/tasks/${taskId}/generations/${generation}/knowledge-usage?projectId=${this.scope.projectId}&branchId=${this.scope.branchId}`)); if (!parsed.success) throw invalid(); const value = parsed.data;
    if (value.planId !== planId || value.taskId !== taskId || value.generation !== generation || value.runId !== runId || value.usages.some(usage => usage.operationId !== `${runId}-step-${String(usage.step).padStart(4, '0')}`) || value.previews.some(preview => preview.targetObjectId !== this.scope.targetId || !value.knowledgeSelections.some(selection => selection.pin.id === preview.pin.id && selection.pin.digest === preview.pin.digest))) throw scopeError(); return value;
  }
  async originalPreview(metadata: ProjectKnowledgePreviewMetadata, selection: ProjectKnowledgeSelection) {
    if (!previewMetadataSchema.safeParse(metadata).success || !projectKnowledgeSelectionSchema.safeParse(selection).success || metadata.targetObjectId !== this.scope.targetId || metadata.pin.id !== selection.pin.id || metadata.pin.digest !== selection.pin.digest) throw scopeError();
    const params = this.query(metadata.teamRecipeSelection??null); params.set('taskType', metadata.taskType); params.set('queryDigest', metadata.queryDigest);
    const op: ProjectKnowledgeOperation = { id: metadata.pin.id, taskType: metadata.taskType, queryDigest: metadata.queryDigest, entries: selection.entries, pinDigest: metadata.pin.digest, state: 'accepted', requestDigest: '0'.repeat(64), createdAt: '' };
    return this.checkPreview(await this.http.request('GET', `/runtime/drama-agents/v1/knowledge-previews/${metadata.pin.id}?${params}`), op);
  }
}

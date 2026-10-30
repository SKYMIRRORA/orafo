import { captureSessionOperation, sessionOperationHttp } from './session-operation';
import { z } from 'zod';
import { api, OrafoApiError, type Http } from './http';
import { teamJSON, teamMediaLimitsSchema } from './creative-team-center';

export const AGENT_MEDIA_BASE = '/runtime/developer-agent-media/v1';
export type AgentMediaModality = 'image' | 'speech' | 'video';
export type AgentMediaScope = { userId: string; workspaceId: string; projectId: string; branchId: string; personaId: string; targetId: string };
const uuid = z.string().uuid(), digest = z.string().regex(/^[a-f0-9]{64}$/);
const modalitySchema = z.enum(['image', 'speech', 'video']);
const refSchema = z.object({ kind: z.literal('definition'), id: z.string(), revision: z.number().int().positive(), digest });
export const agentMediaLimitsSchema = teamMediaLimitsSchema;
export type AgentMediaLimits = z.infer<typeof agentMediaLimitsSchema>;
const parameterSchema = z.object({ type: z.string().optional(), required: z.boolean().optional(), default: z.union([z.string(), z.number(), z.boolean()]).optional(), minimum: z.number().optional(), maximum: z.number().optional(), maxLength: z.number().optional(), options: z.array(z.union([z.string(), z.number()])).optional() }).passthrough();
const capabilitySchema = z.object({ modality: modalitySchema, operationId: z.string().min(1), configured: z.boolean(), enabled: z.boolean(), reason: z.string(), model: z.string(), videoModes: z.array(z.enum(['text', 'first_frame'])).optional(), parameters: z.record(z.string(), parameterSchema).nullable().transform(value => value ?? {}) }).passthrough();
const policySchema = z.object({ personaId: z.string(), definitionRef: refSchema.nullable(), enabled: z.boolean(), limits: agentMediaLimitsSchema.nullable(), capabilities: z.array(capabilitySchema).nullable().transform(value => value ?? []) }).passthrough();
export type AgentMediaPolicy = z.infer<typeof policySchema>;
export type AgentMediaCapability = z.infer<typeof capabilitySchema>;
export type AgentMediaSpeech = { text: string; voice: string; language?: 'Chinese' | 'English'; sampleRate?: number; format?: string };
export type AgentMediaVideo = { durationSeconds: number; resolution: string; ratio: string };
export type AgentMediaInput = { expectedRevision: number; modality: AgentMediaModality; goal: string; size?: string; speech?: AgentMediaSpeech; video?: AgentMediaVideo; referenceInputs?: { bindingId: string; expectedRevision: number }[]; expectedBriefDigest?: string; expectedReferenceModel?: string; referenceAssetIds?: string[] };
const quoteSchema = z.object({ version: z.string().min(1), sku: z.string().min(1), model: z.string().min(1), credits: z.number().int().positive() }).passthrough();
const quoteSummarySchema = quoteSchema.pick({ version: true, sku: true, model: true, credits: true }).strip();
const canonicalRequestSchema = z.object({ id: uuid, projectId: uuid, branchId: uuid, targetObjectId: uuid, modality: modalitySchema, goal: z.string() }).passthrough();
const preparedSchema = z.object({ kind: z.literal('agent_media/v1'), commandId: uuid, runId: uuid, inputDigest: digest, quoteDigest: digest, definitionRef: refSchema, model: z.string().min(1), configurationId: z.string().min(1), quote: quoteSchema, request: canonicalRequestSchema }).passthrough();
export type AgentMediaPrepared = z.infer<typeof preparedSchema>;
const runSchema = z.object({ id: uuid, state: z.string(), modality: modalitySchema, reason: z.string().optional(), planRevision: z.number().int().positive(), scope: z.object({ projectId: uuid, branchId: uuid, objectIds: z.array(uuid) }).passthrough() }).passthrough();
const fileSchema = z.object({ assetId: uuid, takeId: uuid, mimeType: z.string().min(1), runId: uuid.optional(), entityId: uuid.optional(), projectId: uuid.optional(), name: z.string().optional(), size: z.number().nonnegative().optional(), sha256: digest.optional(), width: z.number().nonnegative().optional(), height: z.number().nonnegative().optional(), durationMs: z.number().nonnegative().optional() }).passthrough();
export type AgentMediaFile = z.infer<typeof fileSchema>;
const executionSchema = z.object({ run: runSchema, files: z.array(fileSchema).nullable().transform(value => value ?? []), retrievalAvailable: z.boolean().optional().default(false) }).passthrough();
export type AgentMediaExecution = z.infer<typeof executionSchema>;
const retrievalSchema = z.object({ messageId: uuid, expectedPlanRevision: z.number().int().positive(), state: z.enum(['submitting', 'accepted', 'unknown', 'applied', 'rejected']) });
const operationSchema = z.object({ commandId: uuid, runId: uuid, modality: modalitySchema, sourceRevision: z.number().int().positive(), state: z.enum(['preparing', 'prepare_unknown', 'prepared', 'admitting', 'admit_unknown', 'accepted', 'rejected']), createdAt: z.string(), inputDigest: digest.optional(), quoteDigest: digest.optional(), definitionRef: refSchema.optional(), model: z.string().optional(), configurationId: z.string().optional(), quote: quoteSummarySchema.optional(), retrieval: retrievalSchema.optional(), runState: z.string().max(64).optional(), fileProduced: z.boolean().optional() }).strict();
export type AgentMediaOperation = z.infer<typeof operationSchema>;
const journalSchema = z.object({ version: z.literal(1), scope: z.string(), operations: z.array(operationSchema).max(200) }).strict();
export type AgentMediaDraft = { goal: string; size: string; voice: string; language: 'Chinese' | 'English'; sampleRate: string; format: string; videoMode: 'text' | 'first_frame'; durationSeconds: string; resolution: string; ratio: string; referenceAssetIds: string[] };
const draftSchema = z.object({ goal: z.string().max(12000), size: z.string(), voice: z.string(), language: z.enum(['Chinese', 'English']), sampleRate: z.string(), format: z.string(), videoMode: z.enum(['text', 'first_frame']), durationSeconds: z.string(), resolution: z.string(), ratio: z.string(), referenceAssetIds: z.array(uuid).max(3) }).strict();
type Store = Pick<Storage, 'getItem' | 'setItem'>;
export const agentMediaScopeKey = (scope: AgentMediaScope) => [scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId, scope.personaId].map(encodeURIComponent).join(':');
export const mediaUnresolved = (operation: AgentMediaOperation) => ['preparing', 'prepare_unknown', 'admitting', 'admit_unknown'].includes(operation.state) || !!operation.retrieval && ['submitting', 'accepted', 'unknown'].includes(operation.retrieval.state);
const retainOriginal = (operation: AgentMediaOperation) => mediaUnresolved(operation) || operation.state === 'accepted' && !operation.fileProduced && !['failed', 'cancelled'].includes(operation.runState ?? '');
export class AgentMediaError extends Error { constructor(readonly code: 'identity' | 'storage' | 'invalid' | 'pending' | 'access' | 'policy', message: string) { super(message); this.name = 'AgentMediaError'; } }
const invalid = () => new AgentMediaError('invalid', '原媒体回执无法核对，请保留要求并查询原身份。');
const storageError = () => new AgentMediaError('storage', '媒体原身份暂时无法可靠读写。请保留要求和原编号，恢复浏览器存储后只查询原操作；不会自动重新发送。');
const pending = () => new AgentMediaError('pending', '原媒体操作结果仍待核对；只查询原身份，没有重新派发。');
const definite = (error: unknown) => error instanceof OrafoApiError && error.code !== 'auth_scope_changed' && error.status >= 400 && error.status < 500 && ![408, 425, 429].includes(error.status);
export const agentMediaError = (error: unknown) => error instanceof Error ? error.message : '媒体制作暂时无法核对，请保留当前要求。';
export const mediaFileURL = (file: AgentMediaFile) => `/api/v1/assets/${encodeURIComponent(file.assetId)}/file`;
export function mediaParameterOptions(capability: AgentMediaCapability, key: string): string[] { return (capability.parameters[key]?.options ?? []).map(String); }
export function mediaParameterDefault(capability: AgentMediaCapability, key: string): string { const value = capability.parameters[key]?.default; return value === undefined ? mediaParameterOptions(capability, key)[0] ?? '' : String(value); }

/** The durable journal contains only original IDs and digests, never source text or a prepared body. */
export class DeveloperAgentMediaClient {
  private readonly http: Pick<Http, 'request'>;
  private readonly storage: Store | undefined;
  private readonly key: string;
  private busy = false;
  private operationGuard: (() => void) | null = null;
  private readonly enforceSession: boolean;
  constructor(readonly scope: AgentMediaScope, private readonly options: { current: () => AgentMediaScope | null; authorize: () => Promise<boolean>; onDenied?: () => void; storage?: Store; http?: Pick<Http, 'request'> }) {
    for (const [key, value] of Object.entries(scope)) if (key === 'personaId' ? !/^[a-z][a-z0-9_]*$/.test(value) : !uuid.safeParse(value).success) throw invalid();
    this.enforceSession = !options.http; this.http = options.http ?? sessionOperationHttp(scope,()=>this.operationGuard);
    try { this.storage = options.storage ?? (typeof localStorage === 'undefined' ? undefined : localStorage); } catch { /* Queries remain possible; writes need reliable storage. */ }
    this.key = `orafo:developer-agent-media:v1:${agentMediaScopeKey(scope)}`;
  }
  private current() { this.operationGuard?.(); const current = this.options.current(); if (!current || agentMediaScopeKey(current) !== agentMediaScopeKey(this.scope)) throw new AgentMediaError('identity', '当前账号、岗位或来源已变化，原媒体身份与草稿保留。'); }
  private read(key: string) { try { return this.storage?.getItem(key) ?? null; } catch { throw storageError(); } }
  private write(key: string, value: string) { try { if (!this.storage) throw storageError(); this.storage.setItem(key, value); if (this.storage.getItem(key) !== value) throw storageError(); } catch { throw storageError(); } }
  operations(): AgentMediaOperation[] {
    this.current(); const raw = this.read(this.key); if (raw === null) return [];
    try { const value = journalSchema.parse(JSON.parse(raw)); if (value.scope !== agentMediaScopeKey(this.scope) || new Set(value.operations.map(row => row.commandId)).size !== value.operations.length || new Set(value.operations.map(row => row.runId)).size !== value.operations.length) throw invalid(); return value.operations; } catch { throw storageError(); }
  }
  private save(operation: AgentMediaOperation) {
    this.current(); const rows = this.operations().filter(row => row.commandId !== operation.commandId), unresolved = rows.filter(retainOriginal), complete = rows.filter(row => !retainOriginal(row)).slice(-150);
    if (unresolved.length + complete.length >= 200) throw storageError();
    const operations = [...unresolved, ...complete, operationSchema.parse(operation)];
    this.write(this.key, JSON.stringify({ version: 1, scope: agentMediaScopeKey(this.scope), operations }));
    if (teamJSON(this.operations().find(row => row.commandId === operation.commandId)) !== teamJSON(operation)) throw storageError();
  }
  draft(modality: AgentMediaModality): AgentMediaDraft | null { this.current(); const raw = this.read(`${this.key}:draft:${modality}`); if (raw === null) return null; try { return draftSchema.parse(JSON.parse(raw)); } catch { throw storageError(); } }
  saveDraft(modality: AgentMediaModality, draft: AgentMediaDraft) { this.current(); this.write(`${this.key}:draft:${modality}`, JSON.stringify(draftSchema.parse(draft))); }
  private query() { return new URLSearchParams({ projectId: this.scope.projectId, branchId: this.scope.branchId }).toString(); }
  private async request(method: 'GET' | 'POST', path: string, body?: unknown) {
    const guard=captureSessionOperation(this.scope,this.enforceSession); guard();
    this.current();
    try { const value = await this.http.request(method, path, body); guard(); this.current(); return value; }
    catch (error) { guard(); this.current(); if (error instanceof OrafoApiError && error.code !== 'auth_scope_changed' && [401, 403].includes(error.status)) this.options.onDenied?.(); throw error; }
  }
  private async authorize() { this.current(); if (!await this.options.authorize()) throw new AgentMediaError('access', '开发者权限已失效，原媒体身份与草稿已保留。'); this.current(); }
  private async exclusive<T>(work: () => Promise<T>) { if (this.busy) throw pending(); const guard=captureSessionOperation(this.scope,this.enforceSession); guard(); this.operationGuard=guard; this.busy = true; try { return await work(); } finally { this.busy = false; this.operationGuard=null; } }
  async policy(): Promise<AgentMediaPolicy> {
    const guard=captureSessionOperation(this.scope,this.enforceSession); guard();
    const value = policySchema.safeParse(await this.request('GET', `${AGENT_MEDIA_BASE}/policy?${this.query()}&personaId=${encodeURIComponent(this.scope.personaId)}`));
    if (!value.success || value.data.personaId !== this.scope.personaId || value.data.definitionRef && value.data.definitionRef.id !== this.scope.personaId || new Set(value.data.capabilities.map(row => row.modality)).size !== value.data.capabilities.length) throw invalid();
    guard(); return value.data;
  }
  private prepared(raw: unknown, operation: AgentMediaOperation): AgentMediaPrepared {
    const result = preparedSchema.safeParse(raw); if (!result.success) throw invalid(); const value = result.data, request = value.request, scope = this.scope;
    if (value.commandId !== operation.commandId || value.runId !== operation.runId || request.id !== operation.runId || request.projectId !== scope.projectId || request.branchId !== scope.branchId || request.targetObjectId !== scope.targetId || request.modality !== operation.modality || value.definitionRef.id !== scope.personaId || value.quote.model !== value.model || operation.model && value.model !== operation.model || operation.inputDigest && operation.inputDigest !== value.inputDigest || operation.quoteDigest && operation.quoteDigest !== value.quoteDigest || operation.definitionRef && teamJSON(operation.definitionRef) !== teamJSON(value.definitionRef) || operation.quote && teamJSON(operation.quote) !== teamJSON(quoteSummarySchema.parse(value.quote))) throw invalid();
    return value;
  }
  private summary(operation: AgentMediaOperation, value: AgentMediaPrepared): AgentMediaOperation { return { ...operation, state: 'prepared', inputDigest: value.inputDigest, quoteDigest: value.quoteDigest, definitionRef: value.definitionRef, model: value.model, configurationId: value.configurationId, quote: quoteSummarySchema.parse(value.quote) }; }
  private execution(raw: unknown, operation: AgentMediaOperation): AgentMediaExecution {
    const value = executionSchema.safeParse(raw); if (!value.success) throw invalid(); const result = value.data, run = result.run, scope = this.scope;
    if (run.id !== operation.runId || run.modality !== operation.modality || run.scope.projectId !== scope.projectId || run.scope.branchId !== scope.branchId || run.scope.objectIds.length !== 1 || run.scope.objectIds[0] !== scope.targetId) throw invalid();
    const mime = operation.modality === 'speech' ? 'audio/' : `${operation.modality}/`;
    if (result.files.some(file => !file.mimeType.startsWith(mime) || file.runId && file.runId !== run.id || file.entityId && file.entityId !== scope.targetId || file.projectId && file.projectId !== scope.projectId)) throw invalid();
    return result;
  }
  async prepare(input: AgentMediaInput, expectedPolicy: AgentMediaPolicy): Promise<AgentMediaPrepared> {
    return this.exclusive(async () => {
      if (this.operations().some(mediaUnresolved)) throw pending();
      if (!Number.isSafeInteger(input.expectedRevision) || input.expectedRevision < 1 || !input.goal.trim()) throw new AgentMediaError('policy', '先选择真实来源并填写本次媒体要求。');
      await this.authorize(); const policy = await this.policy(), capability = policy.capabilities.find(row => row.modality === input.modality), previous = expectedPolicy.capabilities.find(row => row.modality === input.modality);
      if (!policy.enabled || !policy.definitionRef || !policy.limits || !capability?.configured || !capability.enabled) throw new AgentMediaError('policy', capability?.reason || '此岗位尚未明确启用本项媒体制作。');
      if (teamJSON(policy.definitionRef) !== teamJSON(expectedPolicy.definitionRef) || capability.model !== previous?.model || teamJSON(capability.parameters) !== teamJSON(previous.parameters) || teamJSON(capability.videoModes) !== teamJSON(previous.videoModes)) throw new AgentMediaError('policy', '岗位版本或媒体模型参数已变化，请重新读取后核对。');
      const operation: AgentMediaOperation = { commandId: crypto.randomUUID(), runId: crypto.randomUUID(), modality: input.modality, sourceRevision: input.expectedRevision, state: 'preparing', createdAt: new Date().toISOString(), definitionRef: policy.definitionRef, model: capability.model };
      const request = { ...input, schemaVersion: 1, kind: 'agent_media/v1', commandId: operation.commandId, runId: operation.runId, personaId: this.scope.personaId, projectId: this.scope.projectId, branchId: this.scope.branchId, targetObjectId: this.scope.targetId };
      this.save(operation);
      try { const prepared = this.prepared(await this.request('POST', `${AGENT_MEDIA_BASE}/prepare`, request), operation); this.save(this.summary(operation, prepared)); return prepared; }
      catch (error) { this.current(); this.save({ ...operation, state: definite(error) ? 'rejected' : 'prepare_unknown' }); if (definite(error)) throw error; throw error instanceof AgentMediaError && ['identity', 'storage'].includes(error.code) ? error : pending(); }
    });
  }
  async admit(prepared: AgentMediaPrepared): Promise<AgentMediaExecution> {
    return this.exclusive(async () => {
      const original = this.operations().find(row => row.commandId === prepared.commandId && row.runId === prepared.runId); if (!original || original.state !== 'prepared') throw pending(); this.prepared(prepared, original);
      if (this.operations().some(mediaUnresolved)) throw pending();
      await this.authorize(); const operation: AgentMediaOperation = { ...original, state: 'admitting' }; this.save(operation);
      try {
        const raw = await this.request('POST', `${AGENT_MEDIA_BASE}/admit?${this.query()}`, { prepareCommandId: prepared.commandId, inputDigest: prepared.inputDigest, quoteDigest: prepared.quoteDigest });
        const wrapped = raw && typeof raw === 'object' && 'run' in raw ? raw : { run: raw, files: [] };
        const value = this.execution(wrapped && typeof wrapped === 'object' && !('files' in wrapped) ? { ...wrapped, files: [] } : wrapped, operation);
        this.save({ ...operation, state: 'accepted', runState: value.run.state, fileProduced: value.files.length > 0 }); return value;
      } catch (error) { this.current(); this.save({ ...operation, state: definite(error) ? 'rejected' : 'admit_unknown' }); if (definite(error)) throw error; throw error instanceof AgentMediaError && ['identity', 'storage'].includes(error.code) ? error : pending(); }
    });
  }
  async readRun(operation: AgentMediaOperation): Promise<AgentMediaExecution> {
    const guard=captureSessionOperation(this.scope,this.enforceSession); guard();
    const original = this.operations().find(row => row.commandId === operation.commandId && row.runId === operation.runId); if (!original) throw invalid();
    try { const value = this.execution(await this.request('GET', `${AGENT_MEDIA_BASE}/runs/${original.runId}?${this.query()}`), original); const retrieval = original.retrieval && ['submitting', 'accepted', 'unknown'].includes(original.retrieval.state) ? await this.readRetrieval(original) : original.retrieval; guard(); this.save({ ...original, state: 'accepted', runState: value.run.state, fileProduced: value.files.length > 0, ...(retrieval ? { retrieval } : {}) }); return value; }
    catch (error) { if (error instanceof OrafoApiError && error.status === 404) throw pending(); throw error; }
  }
  private async readRetrieval(operation: AgentMediaOperation): Promise<AgentMediaOperation['retrieval']> {
    const prior = operation.retrieval; if (!prior) return undefined;
    const body = await this.request('GET', `/runtime/runs/${operation.runId}/inputs`);
    const inputs = z.object({ inputs: z.array(z.object({ messageId: uuid, runId: uuid, kind: z.string(), expectedPlanRevision: z.number().int().positive(), receipt: z.string() })).nullable().transform(value => value ?? []) }).safeParse(body);
    if (!inputs.success) throw invalid();
    const receipt = inputs.data.inputs.find(row => row.messageId === prior.messageId); if (!receipt) return prior;
    if (receipt.runId !== operation.runId || receipt.kind !== 'resume' || receipt.expectedPlanRevision !== prior.expectedPlanRevision || !['received', 'applied', 'rejected', 'superseded'].includes(receipt.receipt)) throw invalid();
    return { ...prior, state: receipt.receipt === 'applied' ? 'applied' : receipt.receipt === 'received' ? 'accepted' : 'rejected' };
  }
  async recover(operation: AgentMediaOperation): Promise<{ prepared?: AgentMediaPrepared; execution?: AgentMediaExecution }> {
    return this.exclusive(async () => {
      const original = this.operations().find(row => row.commandId === operation.commandId && row.runId === operation.runId); if (!original || original.state === 'rejected') throw invalid();
      if (['admitting', 'admit_unknown', 'accepted'].includes(original.state)) return { execution: await this.readRun(original) };
      try { const prepared = this.prepared(await this.request('GET', `${AGENT_MEDIA_BASE}/prepares/${original.commandId}?${this.query()}`), original); this.save(this.summary(original, prepared)); return { prepared }; }
      catch (error) { if (error instanceof OrafoApiError && error.status === 404) throw pending(); throw error; }
    });
  }
  async retrieve(operation: AgentMediaOperation, execution: AgentMediaExecution): Promise<AgentMediaExecution> {
    return this.exclusive(async () => {
      const original = this.operations().find(row => row.commandId === operation.commandId && row.runId === operation.runId); if (!original) throw invalid();
      this.execution(execution, original);
      if (original.retrieval && (!['applied', 'rejected'].includes(original.retrieval.state) || execution.run.planRevision <= original.retrieval.expectedPlanRevision || !execution.retrievalAvailable)) {
        const retrieval = await this.readRetrieval(original);
        if (!retrieval || ['submitting', 'unknown'].includes(retrieval.state)) throw pending();
        this.save({ ...original, retrieval });
        return this.readRun(original);
      }
      if (!execution.retrievalAvailable) throw new AgentMediaError('policy', '原运行没有可取回的已保存票据；不会重新派发。');
      await this.authorize();
      const retrieval: NonNullable<AgentMediaOperation['retrieval']> = { messageId: crypto.randomUUID(), expectedPlanRevision: execution.run.planRevision, state: 'submitting' };
      const stored = { ...original, retrieval }; this.save(stored);
      try {
        const raw = await this.request('POST', `/runtime/runs/${original.runId}/inputs`, { messageId: retrieval.messageId, kind: 'resume', expectedPlanRevision: retrieval.expectedPlanRevision });
        const receipt = z.object({ messageId: uuid, runId: uuid, kind: z.literal('resume'), expectedPlanRevision: z.number().int().positive(), receipt: z.enum(['received', 'applied']) }).safeParse(raw);
        if (!receipt.success || receipt.data.messageId !== retrieval.messageId || receipt.data.runId !== original.runId || receipt.data.expectedPlanRevision !== retrieval.expectedPlanRevision) throw invalid();
        this.save({ ...stored, retrieval: { ...retrieval, state: receipt.data.receipt === 'applied' ? 'applied' : 'accepted' } });
      } catch (error) { this.current(); this.save({ ...stored, retrieval: { ...retrieval, state: definite(error) ? 'rejected' : 'unknown' } }); if (definite(error)) throw error; throw pending(); }
      return this.readRun(stored);
    });
  }
  /** H-04: pause/cancel via GET run → require planRevision → POST /runtime/runs/{id}/inputs. Terminal runs return false，不重派。 */
  async control(operation: AgentMediaOperation, kind: "pause" | "cancel"): Promise<boolean> {
    const guard=captureSessionOperation(this.scope,this.enforceSession); guard();
    const original = this.operations().find(row => row.commandId === operation.commandId && row.runId === operation.runId); if (!original) throw invalid();
    const runRaw = await this.request('GET', `/runtime/runs/${original.runId}`);
    const run = z.object({ id: uuid, state: z.string(), planRevision: z.number().int().positive().optional(), scope: z.object({ projectId: uuid, branchId: uuid }).passthrough() }).passthrough().safeParse(runRaw);
    if (!run.success || run.data.id !== original.runId || run.data.scope.projectId !== this.scope.projectId || run.data.scope.branchId !== this.scope.branchId) throw invalid();
    if (["succeeded", "failed", "cancelled"].includes(run.data.state)) return false;
    if (run.data.planRevision == null) throw invalid();
    try {
      await this.request('POST', `/runtime/runs/${encodeURIComponent(original.runId)}/inputs`, { messageId: crypto.randomUUID(), kind, expectedPlanRevision: run.data.planRevision });
      return true;
    } catch (error) {
      if (definite(error)) throw error;
      throw pending();
    }
  }

}

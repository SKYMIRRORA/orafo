import { api, OrafoApiError, type Http } from './http';
import { shownError } from './shown-error';
import { captureSessionOperation, sessionOperationHttp } from './session-operation';
import { memberToolRegistered, loadRegisteredMemberTools } from './member-tools';
import { z } from 'zod';

export const CREATIVE_TEAM_BASE = '/developer/creative-team';
export type TeamDocumentKind = 'definition' | 'recipe';
export type TeamDraftKind = TeamDocumentKind | 'evaluation';
export type TeamIdentity = { userId: string; workspaceId: string };
export type TeamRef = { kind: string; id: string; revision: number; digest: string };
export type TeamAction = 'validate' | 'stage' | 'activate' | 'disable' | 'retire';
export type TeamOperation = { commandId: string; kind: TeamDocumentKind | 'evaluation'; key: string; path: string; request: Record<string, unknown>; state: 'pending' | 'unknown' | 'confirmed' | 'rejected'; createdAt: string; receipt?: unknown };
export type TeamDraft = { schemaVersion: 1; kind: TeamDraftKind; key: string; baseRevision: number; text: string; serial: string; savedAt: string };
type LocalStore = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;
export class CreativeTeamError extends Error {
  constructor(readonly code: 'identity' | 'storage' | 'pending' | 'invalid', message: string) { super(message); this.name = 'CreativeTeamError'; }
}
export const teamError = (error: unknown) => shownError(error, '团队资料暂时无法读取，请重新核对。');
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value);
const canonical = (value: unknown): unknown => Array.isArray(value) ? value.map(canonical) : object(value) ? Object.fromEntries(Object.keys(value).sort().map(key => [key, canonical(value[key])])) : value;
export const teamJSON = (value: unknown) => JSON.stringify(canonical(value));
const sameIdentity = (left: TeamIdentity, right: TeamIdentity | null) => !!right && left.userId === right.userId && left.workspaceId === right.workspaceId;
const noStorage = () => new CreativeTeamError('storage', '本机未能可靠保存草稿或原操作身份；本次没有发送。请恢复浏览器存储后重试。');
const invalid = () => new CreativeTeamError('invalid', '团队管理回执无法核对，请保留草稿并查询原操作。');
const refSchema = z.object({ kind: z.string(), id: z.string().min(1), revision: z.number().int().positive(), digest: z.string().regex(/^[a-f0-9]{64}$/) });
const contextSchema = z.object({ mode: z.string(), includeRequiredInputs: z.boolean(), includeAcceptedHandoffs: z.boolean() });
export const teamMemoryPolicySchema = z.object({ mode: z.enum(['disabled', 'confirmed_project']), maxEntries: z.number().int().min(1).max(20).optional(), maxCharacters: z.number().int().min(1).max(8000).optional() });
export const teamKnowledgePolicySchema = z.object({ mode: z.enum(['disabled', 'confirmed_workspace']), maxEntries: z.number().int().min(1).max(3).optional(), maxCharacters: z.number().int().min(1).max(12000).optional() }).strict();
export const teamMediaLimitsSchema = z.object({ maxImages: z.number().int().min(0).max(1), maxSpeechCharacters: z.number().int().min(0).max(600), maxVideoSeconds: z.number().int().min(0).max(30), maxDurationSeconds: z.number().int().min(0).max(1800) });
export const MEMBER_CONVERSATION_TOOLS = [
  { id: 'project_list', name: '查找项目', description: '查找当前账号可以访问的项目。' },
  { id: 'current_project_read', name: '读取项目', description: '核对当前项目资料和版本。' },
  { id: 'current_objects_list', name: '查找创作内容', description: '查找当前项目里的创作对象。' },
  { id: 'current_object_read', name: '读取创作内容', description: '读取选定对象的完整内容。' },
  { id: 'conversation_history_read', name: '读取本次对话历史', description: '补读这段对话前面的内容。' },
  { id: 'current_runs_read', name: '查看任务进展', description: '核对当前范围内的运行记录。' },
  { id: 'sandbox_report_read', name: '读取素材检查报告', description: '查看已完成的素材检查结果。' },
  { id: 'sandbox_inspect', name: '检查素材', description: '按已确认的范围启动素材检查。' },
  { id: 'image_propose', name: '提出图像制作方案', description: '提出制作方案，用户另行确认输入与精确报价。' },
] as const;
export const teamConversationPolicySchema = z.object({ toolIds: z.array(z.string().min(1).max(120)).refine(ids => new Set(ids).size === ids.length && ids.every(memberToolRegistered), '工具不能重复或未注册'), maxSteps: z.number().int().min(1).max(6) }).strict();
export const teamDefinitionSchema = z.object({ personaId: z.string(), roleId: z.string().nullable(), displayName: z.string(), purpose: z.string(), professionalPrompt: z.string(), operationIds: z.array(z.string()), limits: z.record(z.string(), z.number().int()), conversationPolicy: teamConversationPolicySchema.optional(), mediaLimits: teamMediaLimitsSchema.optional(), modelPolicy: z.object({ mode: z.string(), method: z.string() }), contextPolicy: contextSchema, knowledgePolicy: teamKnowledgePolicySchema, memoryPolicy: teamMemoryPolicySchema, qualityChecklist: z.array(z.string()) });
const slotSchema = z.object({ slotId: z.string(), personaId: z.string(), memberName: z.string(), definitionRef: refSchema, taskTypes: z.array(z.string()), handoffStrategy: z.string() });
export const teamRecipeSchema = z.object({ workType: z.string(), displayName: z.string(), description: z.string(), slots: z.array(slotSchema) });
export type TeamDefinition = z.infer<typeof teamDefinitionSchema>;
export type TeamRecipe = z.infer<typeof teamRecipeSchema>;
export type TeamSlot = TeamRecipe['slots'][number];
const array = <T extends z.ZodTypeAny>(schema: T) => z.array(schema).nullable().transform(value => value ?? []);
const reportSchema = z.object({ valid: z.boolean(), executable: z.boolean(), issues: array(z.object({ code: z.string(), path: z.string(), message: z.string() })) });
const revisionSchema = z.object({ kind: z.enum(['definition', 'recipe']), key: z.string(), revision: z.number().int().positive(), digest: refSchema.shape.digest, document: z.unknown(), state: z.string(), createdBy: z.string(), createdAt: z.string() });
const documentSchema = z.object({ kind: z.enum(['definition', 'recipe']), key: z.string(), workspaceId: z.string(), headRevision: z.number().int().nonnegative(), activationRevision: z.number().int().nonnegative(), activeRef: refSchema.nullable(), enabled: z.boolean(), versions: array(revisionSchema), nextCursor: z.string().optional(), coverage: z.string() });
const operationSchema = z.object({ operationId: z.string(), inputSchema: z.record(z.string(), z.unknown()), outputSchema: z.record(z.string(), z.unknown()), sideEffect: z.string(), idempotency: z.string(), allowedRoles: z.array(z.string()), available: z.boolean(), availabilityReason: z.string() });
const catalogSchema = z.object({ personas: z.array(z.object({ personaId: z.string(), name: z.string(), title: z.string(), available: z.boolean(), availabilityReason: z.string().optional(), definition: teamDefinitionSchema })), specialtyProfiles: array(z.object({ id: z.string(), personaId: z.string(), title: z.string(), professionalPrompt: z.string(), qualityChecklist: z.array(z.string()) })), recipeTemplates: z.array(teamRecipeSchema), runtime: z.object({ profile: z.string(), revision: z.number().int(), digest: z.string(), roles: z.array(z.object({ roleId: z.string(), roleRevision: z.number().int(), available: z.boolean(), availabilityReason: z.string() })), tasks: z.array(z.object({ taskType: z.string(), roleId: z.string(), executionKind: z.string().optional(), outputType: z.string(), reviewerRoleId: z.string(), validatorIds: z.array(z.string()), operationIds: z.array(z.string()), available: z.boolean(), availabilityReason: z.string() })), operations: z.array(operationSchema) }), policy: z.string() });
const previewSchema = z.object({ kind: z.enum(['definition', 'recipe']), key: z.string(), digest: z.string(), report: reportSchema, publicPolicy: z.string(), professionalPrompt: z.string().optional(), taskTypes: array(z.string()), operationIds: array(z.string()), contextPolicy: contextSchema.optional(), slots: array(slotSchema).optional(), modelCalled: z.literal(false), evidence: z.string() });
const coverageSchema = z.object({ returned: z.number().int().nonnegative(), limit: z.number().int().positive(), hasMore: z.boolean(), nextCursor: z.string().optional(), scope: z.literal('original_author_project_branch'), completeForQuery: z.boolean() });
const usageSchema = z.object({ inputTokens: z.number(), outputTokens: z.number(), reportedAttempts: z.number(), unknownAttempts: z.number(), costStatus: z.string(), heldCredits: z.number().optional(), settledCredits: z.number().optional(), heldOperations: z.number().optional(), settledOperations: z.number().optional(), releasedOperations: z.number().optional() });
const traceSchema = z.object({ specialtyProfileRef:z.object({kind:z.literal('specialty_profile'),id:z.string(),revision:z.number().int().positive(),digest:z.string().regex(/^[a-f0-9]{64}$/)}).optional(), planId: z.string(), taskId: z.string(), generation: z.number().int().positive(), currentGeneration: z.number().int().positive(), planRevision: z.number(), taskRevision: z.number(), runId: z.string(), taskType: z.string(), roleId: z.string(), roleRevision: z.number(), gatewayConfigurationId: z.string().optional(), memberId: z.string().optional(), memberName: z.string().optional(), definitionRef: refSchema.optional(), recipeRef: refSchema.optional(), definitionSource: z.string(), sourceDigest: z.string(), inputDigest: z.string(), state: z.string(), control: z.string().optional(), createdAt: z.string(), updatedAt: z.string(), counts: z.object({ attempts: z.number(), tools: z.number(), reads: z.number(), handoffs: z.number(), findings: z.number(), reworks: z.number(), artifacts: z.number(), adoptions: z.number() }), usage: usageSchema });
const traceListSchema = z.object({ traces: array(traceSchema), coverage: coverageSchema, observedAt: z.string() });
const entrySchema = z.object({ id: z.string(), kind: z.string(), at: z.string(), state: z.string().optional(), operationId: z.string().optional(), operationType: z.string().optional(), step: z.number().optional(), artifactId: z.string().optional(), findingId: z.string().optional(), offerId: z.string().optional(), producerTaskId: z.string().optional(), recipientTaskId: z.string().optional(), purpose: z.string().optional(), inputDigest: z.string().optional(), readReceiptId: z.string().optional(), coveredCount: z.number().optional(), omittedCount: z.number().optional(), complete: z.boolean().optional(), contractPassed: z.boolean().optional(), inputTokens: z.number().optional(), outputTokens: z.number().optional(), usageCertainty: z.string().optional(), eventType: z.string().optional(), sequence: z.number().optional(), memoryIds: z.array(z.string()).optional(), retrievalIds: z.array(z.string()).optional(), memoryInvalidated: z.boolean().optional(), memoryPayloadDeleted: z.boolean().optional(), knowledgeIds: z.array(z.string()).optional(), knowledgePreviewIds: z.array(z.string()).optional(), knowledgeInvalidated: z.boolean().optional(), knowledgePayloadDeleted: z.boolean().optional(), payloadDeleted: z.boolean().optional() });
const traceDetailSchema = z.object({ trace: traceSchema, entries: array(entrySchema), coverage: coverageSchema, observedAt: z.string() });
const evaluationSchema = z.object({ commandId: z.string(), projectId: z.string(), branchId: z.string(), taskId: z.string(), generation: z.number(), definitionRef: refSchema, artifactId: z.string().optional(), score: z.number().int().min(0).max(5), verdict: z.enum(['pass', 'needs_revision', 'reject']), comment: z.string(), runId: z.string(), planId: z.string(), sourceDigest: z.string(), inputDigest: z.string(), createdAt: z.string() });
const evaluationsSchema = z.object({ evaluations: array(evaluationSchema), coverage: coverageSchema, observedAt: z.string() });
const sideSchema = z.object({ ref: refSchema, observedGenerations: z.number(), succeeded: z.number(), failed: z.number(), unknownAttempts: z.number(), evaluations: z.number(), scoreTotal: z.number(), sourceDigests: array(z.string()), usage: usageSchema });
const comparisonSchema = z.object({ left: sideSchema, right: sideSchema, differences: array(z.object({ field: z.string(), left: z.unknown(), right: z.unknown() })), coverage: coverageSchema, sameObservedInputs: z.boolean(), causalComparisonAllowed: z.boolean(), notice: z.string(), observedAt: z.string() });
function parse<S extends z.ZodTypeAny>(schema: S, value: unknown): z.output<S> { const parsed = schema.safeParse(value); if (!parsed.success) throw invalid(); return parsed.data; }
export const parseTeamCatalog = (value: unknown) => parse(catalogSchema, value);
export const parseTeamDocument = (value: unknown, identity: TeamIdentity, kind: TeamDocumentKind, key: string) => { const result = parse(documentSchema, value); if (result.workspaceId !== identity.workspaceId || result.kind !== kind || result.key !== key || result.versions.some(row => row.kind !== kind || row.key !== key)) throw invalid(); return result; };
export const parseTeamPreview = (value: unknown) => parse(previewSchema, value);
export const parseTeamTraces = (value: unknown) => parse(traceListSchema, value);
export const parseTeamTrace = (value: unknown) => parse(traceDetailSchema, value);
export const parseTeamEvaluations = (value: unknown) => parse(evaluationsSchema, value);
export const parseTeamComparison = (value: unknown) => parse(comparisonSchema, value);
export type TeamCatalog = ReturnType<typeof parseTeamCatalog>;
export type TeamDocumentView = ReturnType<typeof parseTeamDocument>;
export type TeamRevision = TeamDocumentView['versions'][number];
export type TeamPreview = ReturnType<typeof parseTeamPreview>;
export type TeamTraceList = ReturnType<typeof parseTeamTraces>;
export type TeamTraceDetail = ReturnType<typeof parseTeamTrace>;
export type TeamEvaluations = ReturnType<typeof parseTeamEvaluations>;
export type TeamComparison = ReturnType<typeof parseTeamComparison>;

function checkReceipt(value: unknown, operation: TeamOperation) {
  if (!object(value) || value.commandId !== operation.commandId) throw invalid();
  if (operation.kind === 'evaluation') {
    const receipt = z.object({ commandId: z.string(), kind: z.literal('evaluation.create'), status: z.literal('recorded'), evaluation: evaluationSchema }).safeParse(value);
    if (!receipt.success || Object.entries(operation.request).some(([key, expected]) => teamJSON((receipt.data.evaluation as Record<string, unknown>)[key]) !== teamJSON(expected))) throw invalid();
    return receipt.data;
  } else {
    const receipt = z.object({ commandId: z.string(), kind: z.enum(['definition', 'recipe']), key: z.string(), action: z.string(), ref: refSchema, state: z.string(), headRevision: z.number().int(), activationRevision: z.number().int(), enabled: z.boolean(), report: reportSchema.optional() }).safeParse(value);
    if (!receipt.success || receipt.data.kind !== operation.kind || receipt.data.key !== operation.key || receipt.data.action !== (operation.request.action ?? 'save') || receipt.data.ref.kind !== operation.kind || receipt.data.ref.id !== operation.key || operation.request.revision !== undefined && receipt.data.ref.revision !== operation.request.revision || operation.request.digest !== undefined && receipt.data.ref.digest !== operation.request.digest) throw invalid();
    return receipt.data;
  }
}

/** Local storage is a draft/journal only. The server remains the definition authority. */
export class CreativeTeamClient {
  private readonly http: Pick<Http, 'request'>;
  private readonly storage: LocalStore | undefined;
  private readonly prefix: string;
  private readonly enforceSession: boolean;
  constructor(readonly identity: TeamIdentity, private readonly options: { current: () => TeamIdentity | null; http?: Pick<Http, 'request'>; storage?: LocalStore; onDenied?: () => void }) {
    this.enforceSession = !options.http;
    this.http = options.http ?? sessionOperationHttp(identity,()=>null);
    void loadRegisteredMemberTools();
    try { this.storage = options.storage ?? (typeof localStorage === 'undefined' ? undefined : localStorage); } catch { /* Reads remain available; mutations require storage. */ }
    this.prefix = `orafo:creative-team:v1:${encodeURIComponent(identity.workspaceId)}:${encodeURIComponent(identity.userId)}`;
  }
  assertCurrent() {
    if (!sameIdentity(this.identity, this.options.current())) throw new CreativeTeamError('identity', '当前维护者身份或工作室已变化，原草稿仍保留；没有继续旧操作。');
  }
  private localRead(key: string): string | null { try { return this.storage?.getItem(key) ?? null; } catch { throw noStorage(); } }
  private localWrite(key: string, value: string) {
    try { if (!this.storage) throw noStorage(); this.storage.setItem(key, value); if (this.storage.getItem(key) !== value) throw noStorage(); } catch { throw noStorage(); }
  }
  private draftKey(kind: TeamDraftKind, key: string) { return `${this.prefix}:draft:${kind}:${encodeURIComponent(key)}`; }
  draft(kind: TeamDraftKind, key: string): TeamDraft | null {
    this.assertCurrent(); const raw = this.localRead(this.draftKey(kind, key));
    if (raw === null) return null;
    try { const value: unknown = JSON.parse(raw); if (!object(value) || value.schemaVersion !== 1 || value.kind !== kind || value.key !== key || !Number.isSafeInteger(value.baseRevision) || Number(value.baseRevision) < 0 || typeof value.text !== 'string' || typeof value.serial !== 'string' || typeof value.savedAt !== 'string') throw invalid(); return value as TeamDraft; } catch { throw noStorage(); }
  }
  saveDraft(kind: TeamDraftKind, key: string, baseRevision: number, text: string): TeamDraft {
    this.assertCurrent(); const value: TeamDraft = { schemaVersion: 1, kind, key, baseRevision, text, serial: crypto.randomUUID(), savedAt: new Date().toISOString() };
    this.localWrite(this.draftKey(kind, key), JSON.stringify(value)); return value;
  }
  clearDraft(saved: TeamDraft): boolean {
    this.assertCurrent(); if (this.draft(saved.kind, saved.key)?.serial !== saved.serial) return false;
    try { if (!this.storage) throw noStorage(); this.storage.removeItem(this.draftKey(saved.kind, saved.key)); if (this.storage.getItem(this.draftKey(saved.kind, saved.key)) !== null) throw noStorage(); } catch { throw noStorage(); } return true;
  }
  operations(): TeamOperation[] {
    this.assertCurrent(); const raw = this.localRead(`${this.prefix}:commands`); if (raw === null) return [];
    try { const rows: unknown = JSON.parse(raw); if (!Array.isArray(rows) || rows.some(value => !object(value) || typeof value.commandId !== 'string' || !['definition', 'recipe', 'evaluation'].includes(String(value.kind)) || typeof value.key !== 'string' || typeof value.path !== 'string' || !value.path.startsWith(CREATIVE_TEAM_BASE + '/') || !object(value.request) || value.request.commandId !== value.commandId || !['pending', 'unknown', 'confirmed', 'rejected'].includes(String(value.state)) || typeof value.createdAt !== 'string')) throw invalid(); return rows as TeamOperation[]; } catch { throw noStorage(); }
  }
  private storeOperation(operation: TeamOperation) {
    const previous = this.operations().filter(row => row.commandId !== operation.commandId);
    const unresolved = previous.filter(row => ['pending', 'unknown'].includes(row.state));
    const completed = previous.filter(row => !['pending', 'unknown'].includes(row.state)).slice(-49);
    const rows = [...unresolved, ...completed, operation].sort((a, b) => a.createdAt.localeCompare(b.createdAt));
    this.localWrite(`${this.prefix}:commands`, JSON.stringify(rows));
    if (teamJSON(this.operations().find(row => row.commandId === operation.commandId)) !== teamJSON(operation)) throw noStorage();
  }
  async read<T>(path: string): Promise<T> {
    const guard=captureSessionOperation(this.identity,this.enforceSession); guard();
    this.assertCurrent();
    try { const value = await this.http.request<T>('GET', CREATIVE_TEAM_BASE + path); guard(); this.assertCurrent(); return value; }
    catch (error) { guard(); this.assertCurrent(); if (error instanceof OrafoApiError && error.code !== 'auth_scope_changed' && [401, 403].includes(error.status)) this.options.onDenied?.(); throw error; }
  }
  async preview<T>(request: Record<string, unknown>): Promise<T> {
    const guard=captureSessionOperation(this.identity,this.enforceSession); guard();
    this.assertCurrent();
    try { const value = await this.http.request<T>('POST', CREATIVE_TEAM_BASE + '/preview', request); guard(); this.assertCurrent(); return value; }
    catch (error) { guard(); this.assertCurrent(); if (error instanceof OrafoApiError && error.code !== 'auth_scope_changed' && [401, 403].includes(error.status)) this.options.onDenied?.(); throw error; }
  }
  async mutate<T>(kind: TeamOperation['kind'], key: string, path: string, body: Record<string, unknown>): Promise<{ value: T; operation: TeamOperation }> {
    const guard=captureSessionOperation(this.identity,this.enforceSession); guard();
    this.assertCurrent();
    if (this.operations().some(row => row.kind === kind && row.key === key && ['pending', 'unknown'].includes(row.state))) throw new CreativeTeamError('pending', '原操作仍待核对，请先查询原操作；不会换身份再次提交。');
    const commandId = crypto.randomUUID();
    const operation: TeamOperation = { commandId, kind, key, path: CREATIVE_TEAM_BASE + path, request: { ...body, commandId }, state: 'pending', createdAt: new Date().toISOString() };
    this.storeOperation(operation); this.assertCurrent();
    let value: T;
    try { value = await this.http.request<T>('POST', operation.path, operation.request, undefined, {assertCurrent:guard}); guard(); }
    catch (error) {
      guard(); this.assertCurrent();
      if (error instanceof OrafoApiError && error.code !== 'auth_scope_changed' && [401, 403].includes(error.status)) this.options.onDenied?.();
      if (sameIdentity(this.identity, this.options.current())) this.storeOperation({ ...operation, state: error instanceof OrafoApiError && error.code !== 'auth_scope_changed' && error.status >= 400 && error.status < 500 && ![408, 429].includes(error.status) ? 'rejected' : 'unknown' });
      throw error;
    }
    this.assertCurrent();
    let checked: unknown;
    try { checked = checkReceipt(value, operation); } catch { this.storeOperation({ ...operation, state: 'unknown' }); throw invalid(); }
    const confirmed: TeamOperation = { ...operation, state: 'confirmed', receipt: checked }; this.storeOperation(confirmed);
    return { value: checked as T, operation: confirmed };
  }
  async recover(operation: TeamOperation): Promise<unknown> {
    const guard=captureSessionOperation(this.identity,this.enforceSession); guard();
    this.assertCurrent(); const saved = this.operations().find(row => row.commandId === operation.commandId);
    if (!saved || teamJSON(saved.request) !== teamJSON(operation.request) || saved.path !== operation.path) throw invalid();
    const value = await this.read<unknown>(`/commands/${encodeURIComponent(operation.commandId)}`);
    guard();
    const checked = checkReceipt(value, saved);
    this.storeOperation({ ...saved, state: 'confirmed', receipt: checked }); return checked;
  }
}

export const teamQuery = (values: Record<string, string | number | undefined>) => { const query = new URLSearchParams(); for (const [key, value] of Object.entries(values)) if (value !== undefined && value !== '') query.set(key, String(value)); return query.toString(); };

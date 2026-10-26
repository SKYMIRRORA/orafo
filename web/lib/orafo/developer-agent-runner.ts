import { z } from 'zod';
import { api, OrafoApiError, type Http } from './http';
import { parseTeamCatalog, type TeamRef } from './creative-team-center';
import type { EntityRow, Snapshot } from './types';

export const AGENT_RUN_BASE = '/runtime/drama-agents/v1';
export const professionalTextBudget = { maxSteps: 3, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens: 4000, maxDurationSeconds: 600 } as const;
export const professionalTextLimits = { inputTokenLimit: 200000, outputTokenLimit: professionalTextBudget.maxOutputTokens, maxModelSteps: professionalTextBudget.maxSteps, maxToolCalls: 8, maxContextBytes: 1000000, maxContextItems: 16, maxObservationFrames: 0, maxAudioSeconds: 0, deadlineMs: professionalTextBudget.maxDurationSeconds * 1000, maxSchemaRepairRounds: 0, maxSemanticReworkRounds: 1 } as const;
export type AgentRunIdentity = { userId: string; workspaceId: string };
export type AgentRunScope = AgentRunIdentity & { projectId: string; branchId: string; targetId: string; personaId: string };
export type AgentRunNavigation = { id: string; personaId: string };
type Store = Pick<Storage, 'getItem' | 'setItem'>;
const uuid = z.string().uuid(), digest = z.string().regex(/^[a-f0-9]{64}$/);
const refSchema = z.object({ kind: z.literal('definition'), id: z.string(), revision: z.number().int().positive(), digest });
const taskSchema = z.object({ taskType: z.string(), roleId: z.string(), displayName: z.string().optional(), executionKind: z.string().optional(), targetKinds: z.array(z.string()).optional(), requiredInputs: z.array(z.string()).optional(), outputType: z.string(), available: z.boolean(), availabilityReason: z.string(), outputSchema: z.record(z.string(), z.unknown()).optional() }).passthrough();
export type AgentRunTask = z.infer<typeof taskSchema>;
export function parseAgentRunCatalog(raw: unknown) {
  const catalog = parseTeamCatalog(raw);
  const extended = z.object({ runtime: z.object({ tasks: z.array(taskSchema) }) }).safeParse(raw);
  if (!extended.success) throw invalid();
  return { ...catalog, runtime: { ...catalog.runtime, tasks: extended.data.runtime.tasks } };
}
export type AgentRunCatalog = ReturnType<typeof parseAgentRunCatalog>;
export function professionalTask(catalog: AgentRunCatalog, personaId: string): AgentRunTask | undefined {
  return catalog.runtime.tasks.find(task => task.taskType === `professional.${personaId}` && task.roleId === personaId && task.executionKind === 'professional_text' && task.targetKinds?.includes('entity') && task.requiredInputs?.includes('frozen-source') && task.requiredInputs.includes('task-instruction'));
}

const limitsSchema = z.object({ inputTokenLimit: z.number().int().nonnegative(), outputTokenLimit: z.number().int().nonnegative(), maxModelSteps: z.number().int().nonnegative(), maxToolCalls: z.number().int().nonnegative(), maxContextBytes: z.number().int().nonnegative(), maxContextItems: z.number().int().nonnegative(), maxObservationFrames: z.literal(0), maxAudioSeconds: z.literal(0), deadlineMs: z.number().int().nonnegative(), maxSchemaRepairRounds: z.literal(0), maxSemanticReworkRounds: z.number().int().nonnegative() });
const budgetSchema = z.object({ maxSteps: z.number().int().positive(), maxImages: z.literal(0), maxAudio: z.literal(0), maxVideos: z.literal(0), maxOutputTokens: z.number().int().positive(), maxDurationSeconds: z.number().int().positive() });
const policySchema = z.object({ projectId: uuid, branchId: uuid, targetObjectId: uuid, taskType: z.string(), roleId: z.string(), roleRevision: z.number().int().positive(), available: z.boolean(), availabilityReason: z.string().optional(), policyDigest: digest, definitionSource: z.literal('creative_team'), definitionRef: refSchema, recipeRef: z.object({ kind: z.literal('recipe'), id: z.string(), revision: z.number().int().positive(), digest }).optional(), memberName: z.string().optional(), model: z.string().optional(), provider: z.string().optional(), configurationId: z.string().optional(), limits: limitsSchema }).passthrough();
export type AgentRunPolicy = z.infer<typeof policySchema>;
const preparedSchema = z.object({ commandId: uuid, request: z.object({ commandId: uuid, taskType: z.string(), targetObjectId: uuid, expectedObjectRevision: z.number().int().positive(), expectedPolicyDigest: digest, goal: z.string(), budget: budgetSchema, limits: limitsSchema }).passthrough(), roleId: z.string(), inputDigest: digest, configurationId: z.string().min(1), model: z.string().optional(), priceVersion: z.string().optional(), resources: z.array(z.object({ inputRefId: z.string(), kind: z.string(), id: z.string(), revision: z.number().int().positive(), digest, data: z.unknown() })).min(1), frozen: z.object({ objectId: uuid, objectRevision: z.number().int().positive(), title: z.string(), type: z.string(), content: z.string(), properties: z.record(z.string(), z.unknown()).nullable().optional(), asset: z.record(z.string(), z.unknown()).optional() }).passthrough(), preparationPolicy: policySchema }).passthrough();
export type AgentRunPrepared = z.infer<typeof preparedSchema>;
const admissionSchema = z.object({ commandId: uuid, planId: uuid, taskId: uuid, generation: z.number().int().positive(), runId: uuid, inputDigest: digest });
export type AgentRunAdmission = z.infer<typeof admissionSchema>;
const operationSchema = z.object({ id: uuid, kind: z.enum(['prepare', 'admit']), state: z.enum(['pending', 'unknown', 'accepted', 'rejected']), request: z.record(z.string(), z.unknown()), createdAt: z.string(), receipt: z.unknown().optional() });
export type AgentRunOperation = z.infer<typeof operationSchema>;
function journalOperation(operation: AgentRunOperation): AgentRunOperation {
  if (operation.kind !== 'prepare' || !operation.receipt || typeof operation.receipt !== 'object') return operation;
  const receipt = operation.receipt as Record<string, unknown>;
  return { ...operation, receipt: Object.fromEntries(['commandId', 'inputDigest', 'roleId', 'configurationId'].filter(key => key in receipt).map(key => [key, receipt[key]])) };
}
const journalSchema = z.object({ version: z.literal(1), scope: z.string(), operations: z.array(operationSchema).max(200) });
const draftSchema = z.object({ goal: z.string(), serial: uuid });
const resultSchema = z.object({ schemaVersion: z.literal(1), taskType: z.string(), inputDigest: digest, payload: z.unknown(), unresolved: z.array(z.string()).nullable().transform(value => value ?? []) }).passthrough();
export type AgentRoleResult = z.infer<typeof resultSchema>;
const taskRowSchema = z.object({ id: uuid, generation: z.number().int().positive(), runId: uuid, state: z.string(), reason: z.string().optional(), spec: z.object({ roleId: z.string(), targetObjectId: uuid }).passthrough() }).passthrough();
const artifactSchema = z.object({ id: uuid, taskId: uuid, generation: z.number().int().positive(), runId: uuid, kind: z.string(), report: z.record(z.string(), z.unknown()), contractPassed: z.boolean(), disposition: z.string() }).passthrough();
const planSchema = z.object({ id: uuid, scope: z.object({ workspaceId: uuid, actorId: uuid, projectId: uuid, branchId: uuid }).passthrough(), domainProfile: z.object({ kind: z.literal('drama-agents-v1') }).passthrough(), tasks: z.array(taskRowSchema), artifacts: z.array(artifactSchema).nullable().transform(value => value ?? []) }).passthrough();
const runSchema = z.object({ id: uuid, state: z.string(), reason: z.string().optional(), scope: z.object({ projectId: uuid, branchId: uuid }).passthrough(), result: z.unknown().optional() }).passthrough();
export type AgentRunExecution = { admission: AgentRunAdmission; run: z.infer<typeof runSchema>; task: z.infer<typeof taskRowSchema>; reports: { artifactId: string; contractPassed: boolean; report: Record<string, unknown> }[]; results: { artifactId: string; result: AgentRoleResult }[] };

export class AgentRunnerError extends Error {
  constructor(readonly code: 'identity' | 'storage' | 'invalid' | 'pending' | 'scope' | 'rejected' | 'access', message: string) { super(message); this.name = 'AgentRunnerError'; }
}
const invalid = () => new AgentRunnerError('invalid', '原服务回执无法核对，请保留要求并查询原操作。');
const noStorage = () => new AgentRunnerError('storage', '原操作身份未能可靠保存，本次没有发送。请恢复浏览器存储后再试。');
const pending = () => new AgentRunnerError('pending', '原操作结果仍待核对，请查询原操作；没有重新派发。');
const same = (left: unknown, right: unknown) => JSON.stringify(left) === JSON.stringify(right);
const scopeKey = (scope: AgentRunScope) => [scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId, scope.personaId].map(encodeURIComponent).join(':');
const rejected = (error: unknown) => error instanceof OrafoApiError && error.status >= 400 && error.status < 500 && ![408, 425, 429].includes(error.status);
export const agentRunError = (error: unknown) => error instanceof Error ? error.message : '原任务暂时无法读取，请保留当前要求。';
export function agentExecutionBounds(policy: AgentRunPolicy) {
  const limits = Object.fromEntries(Object.entries(professionalTextLimits).map(([key, value]) => [key, Math.min(value, policy.limits[key as keyof typeof policy.limits])])) as z.infer<typeof limitsSchema>;
  const budget = { ...professionalTextBudget, maxSteps: limits.maxModelSteps, maxOutputTokens: limits.outputTokenLimit, maxDurationSeconds: Math.floor(limits.deadlineMs / 1000) };
  limits.deadlineMs = budget.maxDurationSeconds * 1000;
  if (!policy.available || !budgetSchema.safeParse(budget).success || limits.inputTokenLimit < 1024 || limits.maxContextBytes < 1024 || limits.maxContextItems < 1 || limits.maxToolCalls < 1) throw new AgentRunnerError('rejected', policy.availabilityReason || '当前生效配置的执行限额不足，请先核对岗位配置。');
  return { limits, budget };
}

/** Original requests and identity receipts persist without source bodies. Never a retry queue. */
export class DeveloperAgentRunClient {
  private readonly http: Pick<Http, 'request'>;
  private readonly storage: Store | undefined;
  private readonly key: string;
  private busy = false;
  constructor(readonly scope: AgentRunScope, private readonly options: { current: () => AgentRunScope | null; authorize: () => Promise<boolean>; onDenied?: () => void; http?: Pick<Http, 'request'>; storage?: Store }) {
    for (const [key, value] of Object.entries(scope)) if (key === 'personaId' ? !/^[a-z][a-z0-9_]*$/.test(value) : !uuid.safeParse(value).success) throw invalid();
    this.http = options.http ?? api;
    try { this.storage = options.storage ?? (typeof localStorage === 'undefined' ? undefined : localStorage); } catch { /* Reads remain possible. Dispatch requires a reliable journal. */ }
    this.key = `orafo:developer-agent-run:v1:${scopeKey(scope)}`;
  }
  private current() { if (!this.options.current() || scopeKey(this.options.current()!) !== scopeKey(this.scope)) throw new AgentRunnerError('identity', '当前账号、工程或岗位已变化，原操作身份与要求保留。'); }
  private readLocal(key: string) { try { return this.storage?.getItem(key) ?? null; } catch { throw noStorage(); } }
  private writeLocal(key: string, text: string) { try { if (!this.storage) throw noStorage(); this.storage.setItem(key, text); if (this.storage.getItem(key) !== text) throw noStorage(); } catch { throw noStorage(); } }
  draft() { this.current(); const text = this.readLocal(this.key + ':draft'); if (text === null) return null; try { return draftSchema.parse(JSON.parse(text)); } catch { throw noStorage(); } }
  saveDraft(goal: string) { this.current(); const draft = { goal, serial: crypto.randomUUID() }; this.writeLocal(this.key + ':draft', JSON.stringify(draft)); return draft; }
  operations(): AgentRunOperation[] {
    this.current(); const raw = this.readLocal(this.key);
    if (raw === null) return [];
    try {
      const data = journalSchema.parse(JSON.parse(raw)); if (data.scope !== scopeKey(this.scope) || data.operations.some(row => row.request.commandId !== row.id)) throw invalid();
      const operations = data.operations.map(journalOperation);
      if (!same(operations, data.operations)) this.writeLocal(this.key, JSON.stringify({ ...data, operations }));
      return operations;
    } catch { throw noStorage(); }
  }
  private save(operation: AgentRunOperation) {
    operation = journalOperation(operation);
    const original = this.operations().filter(row => row.id !== operation.id);
    const unresolved = original.filter(row => ['pending', 'unknown'].includes(row.state));
    const complete = original.filter(row => !['pending', 'unknown'].includes(row.state)).slice(-150);
    if (unresolved.length + complete.length >= 200) throw noStorage();
    const operations = [...unresolved, ...complete, operation];
    this.writeLocal(this.key, JSON.stringify({ version: 1, scope: scopeKey(this.scope), operations }));
    if (!same(this.operations().find(row => row.id === operation.id), operation)) throw noStorage();
  }
  private query() { return new URLSearchParams({ projectId: this.scope.projectId, branchId: this.scope.branchId }).toString(); }
  private async request<T>(method: 'GET' | 'POST', path: string, body?: unknown): Promise<T> {
    this.current();
    try { const value = await this.http.request<T>(method, path, body); this.current(); return value; }
    catch (error) { if (error instanceof OrafoApiError && [401, 403].includes(error.status)) this.options.onDenied?.(); throw error; }
  }
  private async exclusive<T>(work: () => Promise<T>) { if (this.busy) throw pending(); this.busy = true; try { return await work(); } finally { this.busy = false; } }
  private policyValue(raw: unknown): AgentRunPolicy {
    const value = policySchema.safeParse(raw);
    if (!value.success) throw invalid(); const p = value.data, s = this.scope;
    if (p.projectId !== s.projectId || p.branchId !== s.branchId || p.targetObjectId !== s.targetId || p.taskType !== `professional.${s.personaId}` || p.roleId !== s.personaId || p.definitionRef.id !== s.personaId) throw invalid();
    return p;
  }
  async policy() { return this.policyValue(await this.request('GET', `${AGENT_RUN_BASE}/prepare-policy?${this.query()}&targetObjectId=${this.scope.targetId}&taskType=${encodeURIComponent(`professional.${this.scope.personaId}`)}`)); }
  private checkPrepared(raw: unknown, operation: AgentRunOperation): AgentRunPrepared {
    const parsed = preparedSchema.safeParse(raw); if (!parsed.success) throw invalid(); const p = parsed.data;
    this.policyValue(p.preparationPolicy);
    if (p.commandId !== operation.id || p.request.commandId !== operation.id || p.roleId !== this.scope.personaId || p.frozen.objectId !== this.scope.targetId || p.frozen.objectRevision !== operation.request.expectedObjectRevision || p.preparationPolicy.policyDigest !== operation.request.expectedPolicyDigest) throw invalid();
    for (const key of ['taskType', 'targetObjectId', 'expectedObjectRevision', 'expectedPolicyDigest', 'goal', 'budget', 'limits']) if (!same(p.request[key as keyof typeof p.request], operation.request[key])) throw invalid();
    return p;
  }
  private checkAdmission(raw: unknown, operation: AgentRunOperation) {
    const parsed = admissionSchema.safeParse(raw);
    if (!parsed.success || parsed.data.commandId !== operation.id || parsed.data.planId !== operation.id || parsed.data.inputDigest !== operation.request.expectedInputDigest) throw invalid();
    return parsed.data;
  }
  private async submit<T>(operation: AgentRunOperation, path: string, check: (raw: unknown) => T) {
    this.current(); if (!await this.options.authorize()) throw new AgentRunnerError('access', '开发者权限已失效，原要求与操作身份已保留。'); this.current();
    this.save(operation);
    try { const value = check(await this.request('POST', path, operation.request)); this.save({ ...operation, state: 'accepted', receipt: value }); return value; }
    catch (error) {
      this.current();
      this.save({ ...operation, state: rejected(error) ? 'rejected' : 'unknown' });
      if (rejected(error)) throw error;
      throw error instanceof AgentRunnerError && ['identity', 'storage'].includes(error.code) ? error : pending();
    }
  }
  async prepare(basis: Snapshot, goal: string, activeRef: TeamRef): Promise<AgentRunPrepared> {
    return this.exclusive(async () => {
      if (this.operations().some(row => ['pending', 'unknown'].includes(row.state))) throw pending();
      const entity: EntityRow | undefined = basis.entities.find(row => row.id === this.scope.targetId);
      if (basis.project.id !== this.scope.projectId || basis.project.branchId !== this.scope.branchId || !entity || !goal.trim() || goal.length > 4000) throw new AgentRunnerError('scope', '请先选择真实工程、来源对象并填写本次要求。');
      const policy = await this.policy();
      if (activeRef.kind !== 'definition' || activeRef.id !== this.scope.personaId || policy.definitionRef.id !== activeRef.id || policy.definitionRef.revision !== activeRef.revision || policy.definitionRef.digest !== activeRef.digest) throw new AgentRunnerError('rejected', '生效配置已变化，请重新读取该岗位后准备。');
      const { budget, limits } = agentExecutionBounds(policy);
      const request = { commandId: crypto.randomUUID(), projectId: this.scope.projectId, branchId: this.scope.branchId, targetObjectId: this.scope.targetId, expectedObjectRevision: entity.revision, taskType: `professional.${this.scope.personaId}`, expectedPolicyDigest: policy.policyDigest, goal: goal.trim(), budget, limits };
      const operation: AgentRunOperation = { id: request.commandId, kind: 'prepare', state: 'pending', request, createdAt: new Date().toISOString() };
      return this.submit(operation, `${AGENT_RUN_BASE}/plans/prepare`, raw => this.checkPrepared(raw, operation));
    });
  }
  async admit(prepared: AgentRunPrepared): Promise<AgentRunAdmission> {
    return this.exclusive(async () => {
      const original = this.operations().find(row => row.kind === 'prepare' && row.id === prepared.commandId && row.state === 'accepted');
      if (!original) throw invalid(); this.checkPrepared(prepared, original);
      if (this.operations().some(row => ['pending', 'unknown'].includes(row.state) || row.kind === 'admit' && row.request.prepareCommandId === prepared.commandId && row.state !== 'rejected')) throw pending();
      const request = { commandId: crypto.randomUUID(), projectId: this.scope.projectId, branchId: this.scope.branchId, prepareCommandId: prepared.commandId, expectedInputDigest: prepared.inputDigest, approveTextCalls: prepared.request.budget.maxSteps, approveOutputTokensPerCall: prepared.request.budget.maxOutputTokens };
      const operation: AgentRunOperation = { id: request.commandId, kind: 'admit', state: 'pending', request, createdAt: new Date().toISOString() };
      return this.submit(operation, `${AGENT_RUN_BASE}/plans`, raw => this.checkAdmission(raw, operation));
    });
  }
  async recover(operation: AgentRunOperation): Promise<{ prepared?: AgentRunPrepared; admission?: AgentRunAdmission }> {
    return this.exclusive(async () => {
      const saved = this.operations().find(row => row.id === operation.id && row.kind === operation.kind && same(row.request, operation.request));
      if (!saved || saved.state === 'rejected') throw invalid();
      try {
        if (operation.kind === 'prepare') {
          const value = this.checkPrepared(await this.request('GET', `${AGENT_RUN_BASE}/prepares/${operation.id}?${this.query()}`), operation);
          this.save({ ...saved, state: 'accepted', receipt: value }); return { prepared: value };
        }
        const reply = z.object({ method: z.literal('admit'), receipt: z.unknown() }).parse(await this.request('GET', `${AGENT_RUN_BASE}/commands/${operation.id}?${this.query()}`));
        const value = this.checkAdmission(reply.receipt, operation); this.save({ ...saved, state: 'accepted', receipt: value }); return { admission: value };
      } catch (error) { if (error instanceof OrafoApiError && [401, 403].includes(error.status) || error instanceof AgentRunnerError && ['identity', 'storage'].includes(error.code)) throw error; throw pending(); }
    });
  }
  async execution(admission: AgentRunAdmission): Promise<AgentRunExecution> {
    const [planRaw, runRaw] = await Promise.all([this.request('GET', `${AGENT_RUN_BASE}/plans/${admission.planId}`), this.request('GET', `/runtime/runs/${admission.runId}`)]);
    const parsed = planSchema.safeParse(planRaw), run = runSchema.safeParse(runRaw); if (!parsed.success || !run.success) throw invalid();
    const plan = parsed.data, s = this.scope;
    if (plan.id !== admission.planId || plan.scope.actorId !== s.userId || plan.scope.workspaceId !== s.workspaceId || plan.scope.projectId !== s.projectId || plan.scope.branchId !== s.branchId || run.data.id !== admission.runId || run.data.scope.projectId !== s.projectId || run.data.scope.branchId !== s.branchId) throw invalid();
    const task = plan.tasks.find(row => row.id === admission.taskId && row.runId === admission.runId && row.generation === admission.generation && row.spec.roleId === s.personaId && row.spec.targetObjectId === s.targetId); if (!task) throw invalid();
    const results: AgentRunExecution['results'] = [], reports: AgentRunExecution['reports'] = [];
    for (const artifact of plan.artifacts.filter(row => row.taskId === task.id && row.generation === task.generation && row.runId === task.runId && row.kind === 'drama.role.result')) {
      reports.push({ artifactId: artifact.id, contractPassed: artifact.contractPassed, report: artifact.report });
      if (!artifact.contractPassed) continue;
      const result = resultSchema.safeParse(artifact.report);
      if (!result.success || result.data.taskType !== `professional.${s.personaId}` || result.data.inputDigest !== admission.inputDigest) throw invalid();
      results.push({ artifactId: artifact.id, result: result.data });
    }
    return { admission, run: run.data, task, results, reports };
  }
}

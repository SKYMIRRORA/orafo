import { storySeriesSelectionSchema, type StorySeriesSelection } from './story-series';
import { captureSessionOperation, sessionOperationHttp } from './session-operation';
import { z } from "zod";
import type { components } from "./generated/api";
import { api, OrafoApiError, type Http } from "./http";
import type { CommandResult, Session, Snapshot } from "./types";
import { projectMemoryGoalKey, projectMemoryPinSchema, projectMemoryPolicySchema, projectMemorySelectionSchema, type ProjectMemorySelection } from "./drama-project-memory";
import { projectKnowledgeGoalKey, projectKnowledgePinSchema, projectKnowledgePolicySchema, projectKnowledgeSelectionSchema, type ProjectKnowledgeSelection } from "./drama-project-knowledge";
import type { DramaPlanSelection } from "./drama-task-plan";
import { parseProfessionalWritingArtifact, professionalArtifactCurrent, writingPlanContextSchema, writingPlanSelector, type ProfessionalArtifactRead, type ProfessionalWritingTask, type WritingPlanContext } from './drama-professional';

export type DramaPlan = components["schemas"]["DramaProductionPlan"];
export type DramaTask = NonNullable<DramaPlan["tasks"]>[number];
export type DramaArtifact = NonNullable<DramaPlan["artifacts"]>[number];
export type DramaPrepared = Omit<components["schemas"]["DramaProductionPrepared"], "request" | "preparationPolicy" | "writingPlan" | "memorySelections" | "memoryInvalidated" | "memoryPayloadDeleted" | "knowledgeSelections" | "knowledgeInvalidated" | "knowledgePayloadDeleted"> & { storySeries?: {selection: StorySeriesSelection;count:number;contextDigest:string}; writingPlan?: WritingPlanContext; request: Omit<components["schemas"]["DramaProductionPrepared"]["request"], 'taskType'> & { taskType: DramaWorkflowTaskType; expectedPolicyDigest?: string; memoryRetrieval?: { id: string; digest: string }; knowledgePreview?: { id: string; digest: string }; planSelection?: DramaPlanSelection; writingPlanContext?: WritingPlanContext; storySeriesSelection?: StorySeriesSelection }; preparationPolicy?: DramaPreparePolicy; memorySelections?: ProjectMemorySelection[]; memoryInvalidated?: boolean; memoryPayloadDeleted?: boolean; knowledgeSelections?: ProjectKnowledgeSelection[]; knowledgeInvalidated?: boolean; knowledgePayloadDeleted?: boolean };
export type DramaAdmission = components["schemas"]["DramaProductionAdmissionReceipt"];
export type DramaTaskType = import('./drama-context-task').LegacyContextTaskType;
export type DramaWorkflowTaskType = DramaTaskType | ProfessionalWritingTask;
export type DramaScope = { workspaceId: string; userId: string; projectId: string; branchId: string; targetId: string };
type PrepareRequest = Omit<components["schemas"]["DramaProductionPrepareRequest"], "taskType"> & { taskType: DramaWorkflowTaskType; recheckFindingIds?: string[]; expectedPolicyDigest?: string; memoryRetrieval?: { id: string; digest: string }; knowledgePreview?: { id: string; digest: string }; planSelection?: DramaPlanSelection; writingPlanContext?: WritingPlanContext; storySeriesSelection?: StorySeriesSelection };
export type DramaPrepareInput = { storySeriesSelection?: StorySeriesSelection; taskType: DramaWorkflowTaskType; goal: string; basis: Snapshot; plan?: DramaPlan; candidate?: DramaCandidate; shotCandidate?: DramaShotCandidate; professionalCandidate?: ProfessionalArtifactRead; writingPlanContext?: WritingPlanContext; recheckFindingIds?: string[]; rework?: { task: DramaTask; receipt: DramaRework }; memory?: { key: string; selection: ProjectMemorySelection }; knowledge?: { key: string; selection: ProjectKnowledgeSelection }; planSelection?: DramaPlanSelection };
export type DramaFinding = { id: string; taskId: string; generation: number; artifactId: string; finding: Record<string, unknown>; resolved: boolean; targetTaskId?: string; targetGeneration?: number; targetInputDigest?: string };
export type DramaRework = Omit<components["schemas"]["DramaProductionReworkReceipt"], "writingPlan"> & { writingPlan?: WritingPlanContext };
export type DramaHandoff = components["schemas"]["DramaProductionHandoffReceipt"];

const uuid = z.string().uuid();
const digest = z.string().regex(/^[a-f0-9]{64}$/);
const block = z.object({ blockId: z.string().min(1), kind: z.string(), sceneId: z.string(), speakerId: z.string().nullable(), text: z.string() }).passthrough();
const candidateSchema = z.object({
  artifactId: uuid, taskId: uuid, generation: z.number().int().positive(), runId: uuid,
  inputDigest: digest, artifactDigest: digest, baseRefId: z.string().min(1),
  baseSource: z.object({ kind: z.string(), id: z.string(), revision: z.number().int().positive(), digest }),
  baseDocumentDigest: z.string().optional(), contentDigest: digest,
  memoryInvalidated: z.boolean().optional(), memoryPayloadDeleted: z.boolean().optional(),
  knowledgeInvalidated: z.boolean().optional(), knowledgePayloadDeleted: z.boolean().optional(),
  knowledgeSourceUnavailable: z.boolean().optional(),
  baseView: z.object({ blocks: z.array(block) }).passthrough(),
  view: z.object({ scriptRefId: z.string(), scriptRevision: z.number().int().positive(), documentDigest: digest, blocks: z.array(block) }).passthrough(),
  mode: z.enum(["create", "patch"]).optional(), patches: z.array(z.record(z.string(), z.unknown())),
  changes: z.array(z.object({ op: z.enum(["replace_block", "insert_after", "retire_block"]), blockId: z.string(), resultBlockIds: z.array(z.string()) })), retiredBlockIds: z.array(z.string()).default([]), findingIds: z.array(uuid).default([]),
}).passthrough();
export type DramaCandidate = z.infer<typeof candidateSchema>;
export type DramaReview = { artifactId: string; taskId: string; generation: number; runId: string; candidateArtifactId: string; eligible: boolean; reason: string; report: Record<string, unknown> };
const reviewSchema = z.object({ artifactId: uuid, taskId: uuid, generation: z.number().int().positive(), runId: uuid, candidateArtifactId: uuid, eligible: z.boolean(), reason: z.string(), report: z.record(z.string(), z.unknown()) });
const commandResultSchema = z.object({ commandId: uuid, projectRevision: z.number().int().nonnegative(), revisions: z.record(z.string(), z.number().int().nonnegative()), replayed: z.boolean().optional() }).passthrough();
const adoptionSchema = z.object({ artifactId: uuid, commandId: uuid, reviewArtifactId: uuid, result: commandResultSchema, appliedAt: z.string().datetime({ offset: true }) });
export type DramaAdoption = z.infer<typeof adoptionSchema>;
export type DramaCandidateRead = { candidate: DramaCandidate; reviews: DramaReview[]; adoption: DramaAdoption | null };
const shotCandidateSchema = z.object({
  planId: uuid, artifactId: uuid, taskId: uuid, generation: z.number().int().positive(), runId: uuid,
  sourceEntityId: uuid, sourceDocumentId: uuid, expectedEntityRevision: z.number().int().positive(), expectedDocumentRevision: z.number().int().positive(), expectedDocumentDigest: digest,
  requirementChoices: z.array(z.object({ id: uuid, revision: z.number().int().positive(), text: z.string(), disposition: z.string(), anchor: z.record(z.string(), z.unknown()) }).passthrough()).nullable().transform(value => value ?? []),
  payload: z.object({ kind: z.literal("shot_plan"), shots: z.array(z.record(z.string(), z.unknown())).min(1).max(200) }).passthrough(),
  shots: z.array(z.object({ shotId: z.string().min(1), proposalId: uuid, title: z.string(), description: z.string(), durationSeconds: z.number().positive() })).min(1).max(200),
  adoptable: z.boolean(), blockers: z.array(z.string()), adoption: z.object({ commandId: uuid, result: commandResultSchema }).nullable(),
  memoryInvalidated: z.boolean().optional(), memoryPayloadDeleted: z.boolean().optional(),
  knowledgeInvalidated: z.boolean().optional(), knowledgePayloadDeleted: z.boolean().optional(),
}).passthrough();
export type DramaShotCandidate = z.infer<typeof shotCandidateSchema>;

const operationSchema = z.object({
  id: uuid, kind: z.enum(["prepare", "admit", "adopt", "shot_adopt", "rework", "handoff"]), state: z.enum(["pending", "accepted", "rejected"]),
  request: z.record(z.string(), z.unknown()), planId: z.string().optional(), artifactId: z.string().optional(), sourceDocumentId: uuid.optional(), createdAt: z.string().datetime(),
  receipt: z.record(z.string(), z.unknown()).optional(),
}).strict();
export type DramaOperation = z.infer<typeof operationSchema>;
const journalSchema = z.object({ version: z.literal(1), scope: z.string(), operations: z.array(operationSchema).max(200) }).strict();
function bodyFreeDramaOperation(operation: DramaOperation): DramaOperation {
  if (!["adopt", "shot_adopt"].includes(operation.kind) || !operation.receipt) return operation;
  const receipt = operation.receipt;
  return { ...operation, receipt: Object.fromEntries(["commandId", "projectRevision", "revisions", "replayed", "memoryPayloadDeleted", "knowledgePayloadDeleted"].filter(key => key in receipt).map(key => [key, receipt[key]])) };
}
export const dramaBudget = { maxSteps: 3, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens: 4096, maxDurationSeconds: 900 } as const;
export const dramaLimits = { inputTokenLimit: 200000, outputTokenLimit: dramaBudget.maxOutputTokens, maxModelSteps: dramaBudget.maxSteps, maxToolCalls: 8, maxContextBytes: 1000000, maxContextItems: 16, maxObservationFrames: 0, maxAudioSeconds: 0, deadlineMs: dramaBudget.maxDurationSeconds * 1000, maxSchemaRepairRounds: 0, maxSemanticReworkRounds: 1 } as const;
export const dramaDirectorBudget = { ...dramaBudget, maxSteps: 6 } as const;
export const dramaTaskBudget = (type: string, writingPlan = false) => type.startsWith("shot.") || type === 'episode.revise' && writingPlan ? dramaDirectorBudget : type.startsWith('professional.') ? { ...dramaBudget, maxSteps: 4 } : dramaBudget;
const preparePolicyLimitsSchema = z.object({ inputTokenLimit: z.number().int().nonnegative(), outputTokenLimit: z.number().int().nonnegative(), maxModelSteps: z.number().int().nonnegative(), maxToolCalls: z.number().int().nonnegative(), maxContextBytes: z.number().int().nonnegative(), maxContextItems: z.number().int().nonnegative(), maxObservationFrames: z.literal(0), maxAudioSeconds: z.literal(0), deadlineMs: z.number().int().nonnegative(), maxSchemaRepairRounds: z.literal(0), maxSemanticReworkRounds: z.number().int().nonnegative() }).strict();
const definitionRefSchema = z.object({ kind: z.string(), id: z.string().min(1), revision: z.number().int().positive(), digest });
const preparePolicySchema = z.object({ projectId: uuid, branchId: uuid, targetObjectId: uuid, taskType: z.enum(["episode.draft", "episode.revise", "script.audit", "script.recheck", "shot.plan", "shot.revise", "professional.episode_writer", "professional.script_reviewer"]), roleId: z.string().min(1), roleRevision: z.number().int().positive(), available: z.boolean(), availabilityReason: z.string().optional(), policyDigest: digest, definitionSource: z.enum(["legacy_builtin", "creative_team"]), definitionRef: definitionRefSchema.optional(), recipeRef: definitionRefSchema.optional(), memberName: z.string().optional(), model: z.string().optional(), configurationId: z.string().optional(), limits: preparePolicyLimitsSchema, memoryPolicy: projectMemoryPolicySchema.optional(), knowledgePolicy: projectKnowledgePolicySchema.optional() }).strict();
export type DramaPreparePolicy = z.infer<typeof preparePolicySchema>;
export function parseDramaPreparePolicy(value: unknown): DramaPreparePolicy { return preparePolicySchema.parse(value); }

function orderedPlanValue(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(orderedPlanValue);
  if (value && typeof value === "object") return Object.fromEntries(Object.entries(value).sort(([a], [b]) => a.localeCompare(b)).map(([key, item]) => [key, orderedPlanValue(item)]));
  return value;
}
function samePlanSelection(a: unknown, b: unknown) { return JSON.stringify(orderedPlanValue(a)) === JSON.stringify(orderedPlanValue(b)); }
export function dramaExecutionForPolicy(policy: DramaPreparePolicy, writingPlan = false) {
  const cap = preparePolicyLimitsSchema.safeParse(policy.limits);
  if (!cap.success || !policy.available) throw new DramaProductionError("rejected", policy.availabilityReason || "当前岗位配置不可执行，请联系维护者核对原配置；没有提交任务。");
  const ceiling = { ...dramaLimits, maxModelSteps: dramaTaskBudget(policy.taskType, writingPlan).maxSteps };
  const values = Object.fromEntries(Object.entries(ceiling).map(([key, value]) => [key, Math.min(value, cap.data[key as keyof typeof cap.data])])) as { -readonly [K in keyof typeof dramaLimits]: number };
  const budget = { ...dramaTaskBudget(policy.taskType, writingPlan), maxSteps: values.maxModelSteps, maxOutputTokens: values.outputTokenLimit, maxDurationSeconds: Math.floor(values.deadlineMs / 1000) };
  values.deadlineMs = budget.maxDurationSeconds * 1000;
  if (budget.maxSteps < 1 || budget.maxOutputTokens < 1 || budget.maxDurationSeconds < 1 || values.inputTokenLimit < 1024 || values.maxContextBytes < 1024 || values.maxContextItems < 1 || values.maxToolCalls < 1) throw new DramaProductionError("rejected", "当前专业配置的执行限额不足，不能准备本任务；没有增加额度或发送制作请求。");
  const limits: PrepareRequest["limits"] = { ...values, maxObservationFrames: 0, maxAudioSeconds: 0, maxSchemaRepairRounds: 0 };
  return { budget, limits, reduced: Object.entries(values).some(([key, value]) => value < ceiling[key as keyof typeof ceiling]) };
}
const base = "/runtime/drama-agents/v1";
const record = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);
const denied = (error: unknown) => error instanceof OrafoApiError && [401, 403, 404].includes(error.status);
export { denied as dramaAccessDenied };

export class DramaProductionError extends Error {
  constructor(readonly code: "scope" | "journal" | "pending" | "stale" | "review" | "invalid" | "rejected", message: string) { super(message); this.name = "DramaProductionError"; }
}
export type DramaPurgedCandidate = { planId: string; artifactId: string; taskId: string; generation: number; runId: string; sourceEntityId: string; memoryPayloadDeleted?: boolean; memoryInvalidated?: boolean; knowledgePayloadDeleted?: boolean; knowledgeInvalidated?: boolean; adoptionCommandId?: string };
export class DramaPayloadDeletedError extends Error {
  constructor(readonly metadata: DramaPurgedCandidate) { super(metadata.knowledgePayloadDeleted && !metadata.memoryPayloadDeleted ? "原候选的知识参考派生正文已清除，仅保留历史身份；不能重建正文或重新采用。" : "原候选的制作记忆正文已遗忘，仅保留历史身份；不能重建正文或重新采用。"); this.name = "DramaPayloadDeletedError"; }
}
const mismatch = () => new DramaProductionError("scope", "原计划、任务或候选身份无法核对，当前文稿没有改动。");
const invalid = () => new DramaProductionError("invalid", "原服务回执不完整，请核对原任务；当前文稿没有改动。");
const journalError = () => new DramaProductionError("journal", "原操作身份无法安全保存或读取，没有发送新请求。请恢复浏览器存储后再试。");
const pendingError = () => new DramaProductionError("pending", "原操作结果仍待核对，可能已经受理。请查询原操作，不要重新提交。");
function definitelyRejected(error: unknown) { return error instanceof OrafoApiError && error.code !== 'auth_scope_changed' && error.status >= 400 && error.status < 500 && ![408, 425, 429].includes(error.status); }

export function dramaTaskLabel(type: string) { return ({ "episode.draft": "草拟全文", "episode.revise": "局部返工", "script.audit": "剧本审校", "script.recheck": "独立复验", "shot.plan": "导演分镜规划", "shot.revise": "导演分镜修订", "professional.episode_writer": "专业写作方案", "professional.script_reviewer": "专业方案独审" } as Record<string, string>)[type] ?? type; }
export function dramaArtifactType(artifact: DramaArtifact): string { return typeof artifact.report?.taskType === "string" ? artifact.report.taskType : ""; }
export function dramaPurgedCandidateRoute(scope: DramaScope, plan: DramaPlan, artifact: DramaArtifact): "candidates" | "shot-candidates" | null {
  if (artifact.kind !== "drama.role.result" || artifact.report?.memoryPayloadDeleted !== true && artifact.report?.knowledgePayloadDeleted !== true || !plan.artifacts?.some(value => value.id === artifact.id && value.taskId === artifact.taskId && value.generation === artifact.generation && value.runId === artifact.runId)) return null;
  const original = plan.tasks?.find(task => task.id === artifact.taskId && task.spec.targetObjectId === scope.targetId);
  return original?.spec.roleId === "episode_writer" ? "candidates" : original?.spec.roleId === "director" ? "shot-candidates" : null;
}
export function dramaArtifactCurrent(plan: DramaPlan, artifact: DramaArtifact): boolean {
  const task = plan.tasks?.find(task => task.id === artifact.taskId);
  return !!task && task.generation === artifact.generation && task.runId === artifact.runId && artifact.contractPassed && ["delivered", "accepted"].includes(artifact.disposition);
}
export function dramaAdoptionProblem(scope: DramaScope, basis: Snapshot, candidate: DramaCandidate, review?: DramaReview): string | null {
  if (candidate.memoryInvalidated || candidate.memoryPayloadDeleted || candidate.knowledgeInvalidated || candidate.knowledgePayloadDeleted || candidate.knowledgeSourceUnavailable) return "这份候选的制作记忆或知识参考已失效或当前不可用，不能继续采用；历史身份保留。";
  if (basis.project.id !== scope.projectId || basis.project.branchId !== scope.branchId) return "工程或分支已切换，请重新打开原计划。";
  if (!review?.eligible || review.candidateArtifactId !== candidate.artifactId) return "请先完成这份候选的独立复验，处理所有阻断问题。";
  if (candidate.mode === "create") return "全文草拟候选仅供审校；请先沿原问题返工形成可核对的差异候选。";
  if (candidate.baseSource.kind !== "script" || !digest.safeParse(candidate.baseDocumentDigest).success) return "这份候选没有可核对的结构化原稿，本入口暂不能采用。";
  const entity = basis.entities.find(entity => entity.id === scope.targetId);
  const document = basis.scripts?.find(row => row.id === candidate.baseSource.id) as { id: string; entityId?: string | null; revision?: number } | undefined;
  if (!entity || !document || document.entityId !== scope.targetId || document.revision !== candidate.baseSource.revision) return "原文稿已换版或已移除，请按最新原稿重新准备；旧候选保留。";
  return null;
}
export function dramaShotAdoptionProblem(scope: DramaScope, basis: Snapshot, candidate: DramaShotCandidate, requirementId: string): string | null {
  if (candidate.memoryInvalidated || candidate.memoryPayloadDeleted || candidate.knowledgeInvalidated || candidate.knowledgePayloadDeleted) return "这份分镜的制作记忆或知识参考已失效，不能继续采用；历史身份保留。";
  if (basis.project.id !== scope.projectId || basis.project.branchId !== scope.branchId || candidate.sourceEntityId !== scope.targetId) return "工程、分支或原稿已切换，请重新打开原候选。";
  if (!candidate.adoptable || candidate.blockers.length) return candidate.blockers.join("；") || "这份规划暂不可采用，请核对来源与前置。";
  const entity = basis.entities.find(value => value.id === scope.targetId);
  const document = basis.scripts?.find(value => value.id === candidate.sourceDocumentId) as { entityId?: string | null; revision?: number } | undefined;
  if (!entity || entity.revision !== candidate.expectedEntityRevision || !document || document.entityId !== scope.targetId || document.revision !== candidate.expectedDocumentRevision) return "原稿或分镜需求已换版，请按最新稿核对；旧规划保留。";
  if (!candidate.requirementChoices.some(value => value.id === requirementId && value.disposition === "active")) return "请明确选择这份原稿中的有效分镜需求。";
  return null;
}
export function dramaAdoptionReadbackMatches(scope: DramaScope, saved: Snapshot, revisions: Record<string, number>, sourceDocumentId?: string): boolean {
  if (saved.project.id !== scope.projectId || saved.project.branchId !== scope.branchId) return false;
  const entity = saved.entities.find(value => value.id === scope.targetId);
  if (!entity) return false;
  if (!sourceDocumentId) return !!revisions[scope.targetId] && entity.revision >= revisions[scope.targetId];
  const document = saved.scripts?.find(value => value.id === sourceDocumentId) as { entityId?: string | null; revision?: number } | undefined;
  return !!revisions[sourceDocumentId] && document?.entityId === scope.targetId && typeof document.revision === "number" && document.revision >= revisions[sourceDocumentId];
}

/** The journal stores original operation identities, never an executable retry queue. */
export class DramaProductionClient {
  private readonly http: Pick<Http, "request">;
  private readonly storage: Pick<Storage, "getItem" | "setItem"> | undefined;
  private readonly identity: string;
  private readonly slot: string;
  private lock = false;
  private operationGuard: (() => void) | null = null;
  private readonly enforceSession: boolean;
  private restrictedPlanCount = 0;
  get restrictedProfessionalPlansCount() { return this.restrictedPlanCount; }
  constructor(readonly scope: DramaScope, deps: { http?: Pick<Http, "request">; storage?: Pick<Storage, "getItem" | "setItem"> } = {}) {
    if (Object.values(scope).some(value => !uuid.safeParse(value).success)) throw mismatch();
    this.enforceSession = !deps.http; this.http = deps.http ?? sessionOperationHttp(scope,()=>this.operationGuard);
    try { this.storage = deps.storage ?? (typeof localStorage !== "undefined" ? localStorage : undefined); } catch { this.storage = undefined; }
    this.identity = [scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId].join(":");
    this.slot = `orafo:drama-production:v1:${this.identity}`;
  }
  operations(): DramaOperation[] {
    try {
      if (!this.storage) throw journalError();
      const raw = this.storage.getItem(this.slot);
      if (raw === null) return [];
      const saved = journalSchema.parse(JSON.parse(raw));
      if (saved.scope !== this.identity) throw journalError();
      const operations = saved.operations.map(bodyFreeDramaOperation);
      if (JSON.stringify(operations) !== JSON.stringify(saved.operations)) {
        const clean = JSON.stringify({ ...saved, operations });
        this.storage.setItem(this.slot, clean); if (this.storage.getItem(this.slot) !== clean) throw journalError();
      }
      return operations;
    } catch { throw journalError(); }
  }
  private save(operation: DramaOperation) {
    this.operationGuard?.();
    const operations = this.operations();
    const current = operations.find(value => value.id === operation.id);
    if (current && (current.kind !== operation.kind || JSON.stringify(current.request) !== JSON.stringify(operation.request))) throw mismatch();
    const next = operations.filter(value => value.id !== operation.id);
    next.push(operationSchema.parse(bodyFreeDramaOperation(operation)));
    while (next.length > 200) { const index = next.findIndex(value => value.state !== "pending"); if (index === -1) throw journalError(); next.splice(index, 1); }
    const raw = JSON.stringify({ version: 1, scope: this.identity, operations: next });
    try { if (!this.storage) throw journalError(); this.storage.setItem(this.slot, raw); if (this.storage.getItem(this.slot) !== raw) throw journalError(); }
    catch { throw journalError(); }
  }
  private query() { return new URLSearchParams({ projectId: this.scope.projectId, branchId: this.scope.branchId }).toString(); }
  private checkPreparePolicy(raw: unknown, taskType: DramaWorkflowTaskType): DramaPreparePolicy {
    const parsed = preparePolicySchema.safeParse(raw);
    if (!parsed.success) throw invalid();
    const value = parsed.data, roleId = taskType.startsWith('professional.') ? taskType.slice('professional.'.length) : taskType.startsWith("shot.") ? "director" : taskType.startsWith("script.") ? "script_reviewer" : "episode_writer";
    if (value.projectId !== this.scope.projectId || value.branchId !== this.scope.branchId || value.targetObjectId !== this.scope.targetId || value.taskType !== taskType || value.roleId !== roleId || value.definitionRef && (value.definitionRef.kind !== "definition" || value.definitionRef.id !== roleId) || value.recipeRef && value.recipeRef.kind !== "recipe" || value.definitionSource === "creative_team" && !value.definitionRef || value.definitionSource === "legacy_builtin" && (value.definitionRef || value.recipeRef)) throw mismatch();
    return value;
  }
  async preparePolicy(taskType: DramaWorkflowTaskType): Promise<DramaPreparePolicy> {
    try { return this.checkPreparePolicy(await this.http.request<unknown>("GET", `${base}/prepare-policy?${this.query()}&targetObjectId=${encodeURIComponent(this.scope.targetId)}&taskType=${encodeURIComponent(taskType)}`), taskType); }
    catch (error) { if (definitelyRejected(error) && !denied(error)) throw new DramaProductionError("rejected", (error as OrafoApiError).message); throw error; }
  }
  private checkPlan(plan: DramaPlan, id?: string): DramaPlan {
    if (!plan || !uuid.safeParse(plan.id).success || id && plan.id !== id || plan.scope?.workspaceId !== this.scope.workspaceId || plan.scope.actorId !== this.scope.userId || plan.scope.projectId !== this.scope.projectId || plan.scope.branchId !== this.scope.branchId || plan.domainProfile?.kind !== "drama-agents-v1" || !plan.tasks?.some(task => task.spec.targetObjectId === this.scope.targetId)) throw mismatch();
    return plan;
  }
  async list(): Promise<DramaPlan[]> {
    this.restrictedPlanCount = 0;
    const result = await this.http.request<{ plans: DramaPlan[]; restrictedProfessionalPlans?: number }>("GET", `/runtime/plans?${this.query()}`);
    if (!Array.isArray(result?.plans) || result.plans.length > 100 || result.restrictedProfessionalPlans !== undefined && (!Number.isSafeInteger(result.restrictedProfessionalPlans) || result.restrictedProfessionalPlans < 0)) throw invalid();
    // The generic list contains spec/scope summaries, not hydrated task or
    // artifact rows. Resolve only this author's matching original plans through
    // their dedicated read route, with bounded parallelism and no writes.
    const summaries = result.plans.filter(plan => plan.domainProfile?.kind === "drama-agents-v1" && plan.scope?.workspaceId === this.scope.workspaceId && plan.scope.actorId === this.scope.userId && plan.scope.projectId === this.scope.projectId && plan.scope.branchId === this.scope.branchId && plan.spec?.tasks?.some(task => task.targetObjectId === this.scope.targetId));
    const plans: DramaPlan[] = [];
    for (let index = 0; index < summaries.length; index += 8) {
      const batch = await Promise.all(summaries.slice(index, index + 8).map(async summary => {
        try { return await this.readPlan(summary.id); }
        catch (error) { if (error instanceof OrafoApiError && error.status === 403 && error.code === 'DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED') return null; throw error; }
      }));
      plans.push(...batch.filter((plan): plan is DramaPlan => plan !== null));
    }
    this.restrictedPlanCount = (result.restrictedProfessionalPlans ?? 0) + summaries.length - plans.length;
    return plans;
  }
  async readBasis(): Promise<Snapshot> {
    const basis = await this.http.request<Snapshot>("GET", `/projects/${this.scope.projectId}`);
    if (basis.project?.id !== this.scope.projectId || basis.project.branchId !== this.scope.branchId || !basis.entities?.some(entity => entity.id === this.scope.targetId)) throw mismatch();
    return basis;
  }
  async readPlan(id: string): Promise<DramaPlan> {
    uuid.parse(id);
    return this.checkPlan(await this.http.request<DramaPlan>("GET", `${base}/plans/${id}`), id);
  }
  async findings(plan: DramaPlan): Promise<DramaFinding[]> {
    this.checkPlan(plan);
    const raw = await this.http.request<unknown>("GET", `${base}/plans/${plan.id}/findings`);
    const parsed = z.object({ findings: z.array(z.object({ id: uuid, taskId: uuid, generation: z.number().int().positive(), artifactId: uuid, finding: z.record(z.string(), z.unknown()), resolved: z.boolean(), targetTaskId: z.string().optional(), targetGeneration: z.number().int().optional(), targetInputDigest: z.string().optional() })) }).safeParse(raw);
    if (!parsed.success || parsed.data.findings.some(finding => !plan.tasks?.some(task => task.id === finding.taskId))) throw invalid();
    return parsed.data.findings;
  }
  async readCandidate(plan: DramaPlan, artifact: DramaArtifact): Promise<DramaCandidateRead> {
    this.checkPlan(plan);
    if (!plan.artifacts?.some(value => value.id === artifact.id) || !["episode.draft", "episode.revise"].includes(dramaArtifactType(artifact))) throw mismatch();
    const raw = await this.http.request<unknown>("GET", `${base}/plans/${plan.id}/candidates/${artifact.id}`);
    this.checkPurgedCandidate(raw, plan, artifact);
    const parsed = z.object({ candidate: candidateSchema, reviews: z.array(reviewSchema), findingIds: z.array(uuid), adoption: adoptionSchema.nullable() }).safeParse(raw);
    if (!parsed.success) throw invalid();
    const { candidate, reviews, adoption } = parsed.data;
    candidate.findingIds = parsed.data.findingIds;
    candidate.retiredBlockIds = candidate.changes.filter(change => change.op === "retire_block").map(change => change.blockId);
    if (candidate.artifactId !== artifact.id || candidate.taskId !== artifact.taskId || candidate.generation !== artifact.generation || candidate.runId !== artifact.runId || candidate.inputDigest !== artifact.report?.inputDigest || reviews.some(review => review.candidateArtifactId !== artifact.id || !plan.artifacts?.some(value => value.id === review.artifactId && value.taskId === review.taskId && value.generation === review.generation && value.runId === review.runId))) throw mismatch();
    if (adoption && (adoption.artifactId !== candidate.artifactId || adoption.commandId !== adoption.result.commandId || !reviews.some(review => review.artifactId === adoption.reviewArtifactId && review.candidateArtifactId === candidate.artifactId) || !adoption.result.revisions[this.scope.targetId] || !adoption.result.revisions[candidate.baseSource.id])) throw mismatch();
    return { candidate, reviews, adoption };
  }
  async readProfessionalArtifact(plan: DramaPlan, artifact: DramaArtifact): Promise<{ plan: DramaPlan; read: ProfessionalArtifactRead }> {
    this.checkPlan(plan);
    const current = await this.readPlan(plan.id);
    const read = parseProfessionalWritingArtifact(current, artifact.id);
    if (read.artifact.taskId !== artifact.taskId || read.artifact.generation !== artifact.generation || read.artifact.runId !== artifact.runId) throw mismatch();
    return { plan: current, read };
  }
  async readShotCandidate(plan: DramaPlan, artifact: DramaArtifact): Promise<DramaShotCandidate> {
    this.checkPlan(plan);
    if (!plan.artifacts?.some(value => value.id === artifact.id) || !["shot.plan", "shot.revise"].includes(dramaArtifactType(artifact)) || !artifact.contractPassed) throw mismatch();
    const raw = await this.http.request<unknown>("GET", `${base}/plans/${plan.id}/shot-candidates/${artifact.id}?${this.query()}`);
    this.checkPurgedCandidate(raw, plan, artifact);
    const parsed = z.object({ candidate: shotCandidateSchema }).safeParse(raw);
    if (!parsed.success) throw invalid();
    const candidate = parsed.data.candidate;
    if (candidate.planId !== plan.id || candidate.artifactId !== artifact.id || candidate.taskId !== artifact.taskId || candidate.generation !== artifact.generation || candidate.runId !== artifact.runId || candidate.sourceEntityId !== this.scope.targetId || candidate.adoption && (candidate.adoption.commandId !== candidate.adoption.result.commandId || !candidate.adoption.result.revisions[candidate.sourceDocumentId])) throw mismatch();
    return candidate;
  }
  async readPurgedCandidate(plan: DramaPlan, artifact: DramaArtifact): Promise<DramaPurgedCandidate> {
    this.checkPlan(plan);
    const route = dramaPurgedCandidateRoute(this.scope, plan, artifact);
    if (!route) throw mismatch();
    const raw = await this.http.request("GET", `${base}/plans/${plan.id}/${route}/${artifact.id}?${this.query()}`);
    try { this.checkPurgedCandidate(raw, plan, artifact); }
    catch (error) { if (error instanceof DramaPayloadDeletedError) return error.metadata; throw error; }
    // A forgotten-identity entry must never fall through to a newly returned body.
    throw invalid();
  }
  private checkPurgedCandidate(raw: unknown, plan: DramaPlan, artifact: DramaArtifact) {
    if (!record(raw) || !record(raw.candidate) || raw.candidate.memoryPayloadDeleted !== true && raw.candidate.knowledgePayloadDeleted !== true) return;
    const parsed = z.object({ artifactId: uuid, taskId: uuid, generation: z.number().int().positive(), runId: uuid, sourceEntityId: uuid, memoryPayloadDeleted: z.boolean().optional(), memoryInvalidated: z.boolean().optional(), knowledgePayloadDeleted: z.boolean().optional(), knowledgeInvalidated: z.boolean().optional(), planId: uuid.optional() }).safeParse(raw.candidate);
    if (!parsed.success) throw invalid(); const value = parsed.data;
    if (value.memoryPayloadDeleted && !value.memoryInvalidated || value.knowledgePayloadDeleted && !value.knowledgeInvalidated) throw invalid();
    if (value.artifactId !== artifact.id || value.taskId !== artifact.taskId || value.generation !== artifact.generation || value.runId !== artifact.runId || value.sourceEntityId !== this.scope.targetId || value.planId && value.planId !== plan.id) throw mismatch();
    const adoption = record(raw.candidate.adoption) ? raw.candidate.adoption : record(raw.adoption) ? raw.adoption : null;
    if (adoption && (!uuid.safeParse(adoption.commandId).success || !record(adoption.result) || adoption.result.commandId !== adoption.commandId)) throw mismatch();
    throw new DramaPayloadDeletedError({ ...value, planId: plan.id, ...(adoption ? { adoptionCommandId: String(adoption.commandId) } : {}) });
  }
  private begin(kind: DramaOperation["kind"], request: Record<string, unknown>, extra: Partial<DramaOperation> = {}): DramaOperation {
    if (this.operations().some(value => value.state === "pending")) throw pendingError();
    const operation: DramaOperation = { id: String(request.commandId), kind, state: "pending", request, createdAt: new Date().toISOString(), ...extra };
    this.save(operation);
    return operation;
  }
  private async mutation<T>(operation: DramaOperation, path: string, check: (value: unknown) => T): Promise<T> {
    try {
      const value = check(await this.http.request<unknown>("POST", path, operation.request, {}, { keepalive: true }));
      const writingPlan = record(value) && operation.kind === 'prepare' ? writingPlanSelector(value.writingPlan) ?? writingPlanSelector(record(value.request) ? value.request.writingPlanContext : undefined) : undefined;
      this.save({ ...operation, state: "accepted", ...(operation.kind !== "prepare" && record(value) ? { receipt: value } : writingPlan ? { receipt: { writingPlanContext: writingPlan } } : {}) });
      return value;
    } catch (error) {
      if (definitelyRejected(error)) { this.save({ ...operation, state: "rejected" }); throw new DramaProductionError("rejected", error instanceof OrafoApiError ? error.message : "请求已被拒绝，原稿没有改动。"); }
      throw error instanceof DramaProductionError && error.code === "journal" ? error : pendingError();
    }
  }
  private async exclusive<T>(action: () => Promise<T>): Promise<T> {
    if (this.lock) throw pendingError();
    const guard=captureSessionOperation(this.scope,this.enforceSession); guard(); this.operationGuard=guard; this.lock = true;
    try { return await action(); } finally { this.lock = false; this.operationGuard=null; }
  }
  async prepare(input: DramaPrepareInput): Promise<DramaPrepared> {
    return this.exclusive(async () => {
      if (this.operations().some(value => value.state === "pending")) throw pendingError();
      const entity = input.basis.entities.find(entity => entity.id === this.scope.targetId);
      if (input.basis.project.id !== this.scope.projectId || input.basis.project.branchId !== this.scope.branchId || !entity || !input.goal.trim() || (input.planSelection ? new TextEncoder().encode(input.goal).byteLength > 8000 : input.goal.length > 4000)) throw mismatch();
      if (input.plan) this.checkPlan(input.plan);
      if (input.planSelection) {
        const selection = input.planSelection, proposal = selection.proposal, selected = proposal.steps.find(step => step.localId === selection.selectedLocalId);
        if (!digest.safeParse(selection.validationDigest).success || !selected || selected.taskType !== input.taskType || selected.goal !== input.goal.trim() || proposal.projectId !== this.scope.projectId || proposal.branchId !== this.scope.branchId || proposal.targetObjectId !== this.scope.targetId || proposal.expectedObjectRevision !== entity.revision || (proposal.planId || undefined) !== input.plan?.id || proposal.expectedPlanRevision !== input.plan?.revision) throw new DramaProductionError("stale", "选中工序与本次目标、原计划或要求不同，请重新核对计划；没有准备任务。");
      }
      if (input.candidate && !input.plan?.artifacts?.some(artifact => artifact.id === input.candidate!.artifactId && dramaArtifactCurrent(input.plan!, artifact))) throw mismatch();
      if (input.shotCandidate) {
        if (!input.plan || input.candidate || input.professionalCandidate || input.writingPlanContext || input.rework || input.taskType !== 'shot.revise') throw mismatch();
        const artifact = input.plan.artifacts?.find(value => value.id === input.shotCandidate!.artifactId);
        if (!artifact || !dramaArtifactCurrent(input.plan, artifact) || !['shot.plan', 'shot.revise'].includes(dramaArtifactType(artifact))) throw mismatch();
        if (input.shotCandidate.planId !== input.plan.id || input.shotCandidate.taskId !== artifact.taskId || input.shotCandidate.generation !== artifact.generation || input.shotCandidate.runId !== artifact.runId || input.shotCandidate.sourceEntityId !== this.scope.targetId) throw mismatch();
      }
      if (input.taskType === 'shot.revise' && !input.shotCandidate) throw new DramaProductionError('invalid', '先明确打开当前导演分镜候选，再准备修订；没有执行。');
      if (input.professionalCandidate) {
        if (!input.plan || input.candidate || input.shotCandidate || !['professional.episode_writer', 'professional.script_reviewer'].includes(input.taskType)) throw mismatch();
        const fixed = parseProfessionalWritingArtifact(input.plan, input.professionalCandidate.artifact.id);
        if (!professionalArtifactCurrent(input.plan, fixed) || fixed.report.taskType !== 'professional.episode_writer' || fixed.report.inputDigest !== input.professionalCandidate.report.inputDigest) throw mismatch();
        if (input.taskType === 'professional.episode_writer' && !input.rework) throw mismatch();
      }
      if (input.taskType === 'professional.script_reviewer' && !input.professionalCandidate) throw new DramaProductionError('invalid', '先明确打开当前专业写作方案，再准备独审；没有执行。');
      if (input.writingPlanContext) {
        const context = writingPlanContextSchema.parse(input.writingPlanContext);
        if (!input.plan || input.taskType !== 'episode.revise' || input.rework || input.candidate || input.shotCandidate || input.professionalCandidate || input.planSelection || context.artifactId === context.reviewArtifactId) throw mismatch();
        const writer = parseProfessionalWritingArtifact(input.plan, context.artifactId), reviewer = parseProfessionalWritingArtifact(input.plan, context.reviewArtifactId);
        if (writer.report.taskType !== 'professional.episode_writer' || reviewer.report.taskType !== 'professional.script_reviewer' || !reviewer.report.payload.candidateReview || !professionalArtifactCurrent(input.plan, writer) || !professionalArtifactCurrent(input.plan, reviewer)) throw mismatch();
      }
      if (input.candidate?.memoryInvalidated || input.candidate?.memoryPayloadDeleted || input.candidate?.knowledgeInvalidated || input.candidate?.knowledgePayloadDeleted || input.candidate?.knowledgeSourceUnavailable || input.shotCandidate?.memoryInvalidated || input.shotCandidate?.memoryPayloadDeleted || input.shotCandidate?.knowledgeInvalidated || input.shotCandidate?.knowledgePayloadDeleted) throw new DramaProductionError("stale", "原候选的制作记忆或知识参考已失效或当前不可用，不能继续派发；请保留原身份。");
      if (input.rework && (!input.plan?.tasks?.some(task => task.id === input.rework!.task.id && task.generation === input.rework!.receipt.generation) || input.rework.receipt.targetTaskId !== input.rework.task.id || input.rework.receipt.targetTaskType !== input.taskType)) throw mismatch();
      const inheritedWritingPlan = writingPlanSelector(input.rework?.receipt.writingPlan);
      if (inheritedWritingPlan && (input.taskType !== 'episode.revise' || input.writingPlanContext)) throw mismatch();
      const policy = await this.preparePolicy(input.taskType), execution = dramaExecutionForPolicy(policy, !!input.writingPlanContext || !!inheritedWritingPlan);
      if (input.memory && (input.memory.key !== projectMemoryGoalKey(input.taskType, input.goal) || !projectMemorySelectionSchema.safeParse(input.memory.selection).success || policy.memoryPolicy?.mode !== "confirmed_project")) throw new DramaProductionError("stale", "整组制作记忆尚未按当前要求确认，或岗位策略已变化；请重新检索，没有提交准备请求。");
      if (input.knowledge && (input.knowledge.key !== projectKnowledgeGoalKey(input.taskType, input.goal) || !projectKnowledgeSelectionSchema.safeParse(input.knowledge.selection).success || input.knowledge.selection.inherited || !input.knowledge.selection.entries.length || input.knowledge.selection.entries.length > (policy.knowledgePolicy?.maxEntries ?? 3) || policy.knowledgePolicy?.mode !== "confirmed_workspace")) throw new DramaProductionError("stale", "知识参考尚未按当前要求明确确认，或岗位策略已变化；请重新核对原知识组，没有提交准备请求。");
      const request: PrepareRequest = { commandId: crypto.randomUUID(), projectId: this.scope.projectId, branchId: this.scope.branchId, targetObjectId: this.scope.targetId, expectedObjectRevision: entity.revision, taskType: input.taskType, goal: input.goal.trim(), budget: execution.budget, limits: execution.limits, expectedPolicyDigest: policy.policyDigest, ...(input.plan ? { planId: input.plan.id, expectedPlanRevision: input.plan.revision } : {}), ...(input.candidate ? { candidateArtifactId: input.candidate.artifactId } : {}), ...(input.recheckFindingIds?.length ? { recheckFindingIds: [...input.recheckFindingIds] } : {}), ...(input.rework ? { replaceTaskId: input.rework.task.id, expectedTaskRevision: input.rework.task.revision, reworkReceiptId: input.rework.receipt.id } : {}) };
      if (input.memory) request.memoryRetrieval = { ...input.memory.selection.pin };
      if (input.knowledge) request.knowledgePreview = { ...input.knowledge.selection.pin };
      if (input.planSelection) request.planSelection = structuredClone(input.planSelection);
      if (input.professionalCandidate) request.candidateArtifactId = input.professionalCandidate.artifact.id;
      if (input.shotCandidate) request.candidateArtifactId = input.shotCandidate.artifactId;
      if (input.writingPlanContext) request.writingPlanContext = writingPlanContextSchema.parse(input.writingPlanContext);
      if (input.storySeriesSelection) request.storySeriesSelection = storySeriesSelectionSchema.parse(input.storySeriesSelection);
      const operation = this.begin("prepare", request, input.plan ? { planId: input.plan.id } : {});
      return this.mutation(operation, `${base}/plans/prepare`, raw => this.checkPrepared(raw, operation));
    });
  }
  private checkPrepared(raw: unknown, operation: DramaOperation): DramaPrepared {
    if (!record(raw) || raw.commandId !== operation.id || !digest.safeParse(raw.inputDigest).success || !record(raw.request) || raw.request.targetObjectId !== this.scope.targetId || raw.request.commandId !== operation.id || raw.request.expectedObjectRevision !== operation.request.expectedObjectRevision || raw.request.taskType !== operation.request.taskType || raw.request.goal !== operation.request.goal || raw.request.planId !== operation.request.planId && !!(raw.request.planId || operation.request.planId) || !record(raw.request.budget) || !record(operation.request.budget) || ["maxSteps", "maxOutputTokens", "maxDurationSeconds"].some(key => (raw.request as Record<string, Record<string, unknown>>).budget[key] !== (operation.request.budget as Record<string, unknown>)[key]) || !record(raw.frozen) || raw.frozen.objectId !== this.scope.targetId || raw.frozen.objectRevision !== operation.request.expectedObjectRevision || !Array.isArray(raw.resources)) throw invalid();
    const request = raw.request;
    if (!samePlanSelection(request.planSelection, operation.request.planSelection) || !samePlanSelection(request.storySeriesSelection, operation.request.storySeriesSelection)) throw mismatch();
    if (request.storySeriesSelection && !storySeriesSelectionSchema.safeParse(request.storySeriesSelection).success) throw invalid();
    if (raw.storySeries !== undefined) {
      const summary=z.object({selection:storySeriesSelectionSchema,count:z.number().int().min(1).max(8),contextDigest:digest}).strict().safeParse(raw.storySeries);
      if (!summary.success || request.storySeriesSelection && !samePlanSelection(summary.data.selection,request.storySeriesSelection)) throw mismatch();
    } else if (request.storySeriesSelection) throw mismatch();
    if (!samePlanSelection(request.writingPlanContext, operation.request.writingPlanContext) || request.candidateArtifactId !== operation.request.candidateArtifactId && !!(request.candidateArtifactId || operation.request.candidateArtifactId) || !samePlanSelection(request.recheckFindingIds, operation.request.recheckFindingIds)) throw mismatch();
    const writingPlan = writingPlanSelector(raw.writingPlan) ?? writingPlanSelector(request.writingPlanContext);
    if (writingPlan && request.writingPlanContext && !samePlanSelection(writingPlan, request.writingPlanContext) || operation.receipt?.writingPlanContext && !samePlanSelection(writingPlan, operation.receipt.writingPlanContext)) throw mismatch();
    const originalMemory = operation.request.memoryRetrieval;
    if (request.memoryRetrieval || originalMemory) {
      if (!projectMemoryPinSchema.safeParse(request.memoryRetrieval).success || !projectMemoryPinSchema.safeParse(originalMemory).success || (request.memoryRetrieval as { id: string; digest: string }).id !== (originalMemory as { id: string; digest: string }).id || (request.memoryRetrieval as { id: string; digest: string }).digest !== (originalMemory as { id: string; digest: string }).digest) throw mismatch();
    }
    const memorySelections = raw.memorySelections === undefined ? undefined : z.array(projectMemorySelectionSchema).nullable().transform(value => value ?? []).safeParse(raw.memorySelections);
    if (request.memoryRetrieval && !projectMemoryPinSchema.safeParse(request.memoryRetrieval).success || memorySelections && !memorySelections.success || raw.memoryInvalidated !== undefined && typeof raw.memoryInvalidated !== "boolean" || raw.memoryPayloadDeleted !== undefined && typeof raw.memoryPayloadDeleted !== "boolean") throw invalid();
    if (record(request.memoryRetrieval) && (!memorySelections?.success || !memorySelections.data.some(value => value.pin.id === (request.memoryRetrieval as Record<string, unknown>).id && value.pin.digest === (request.memoryRetrieval as Record<string, unknown>).digest))) throw mismatch();
    const originalKnowledge = operation.request.knowledgePreview;
    if (request.knowledgePreview || originalKnowledge) {
      if (!projectKnowledgePinSchema.safeParse(request.knowledgePreview).success || !projectKnowledgePinSchema.safeParse(originalKnowledge).success || (request.knowledgePreview as { id: string; digest: string }).id !== (originalKnowledge as { id: string; digest: string }).id || (request.knowledgePreview as { id: string; digest: string }).digest !== (originalKnowledge as { id: string; digest: string }).digest) throw mismatch();
    }
    const knowledgeSelections = raw.knowledgeSelections === undefined ? undefined : z.array(projectKnowledgeSelectionSchema).nullable().transform(value => value ?? []).safeParse(raw.knowledgeSelections);
    if (knowledgeSelections && !knowledgeSelections.success || raw.knowledgeInvalidated !== undefined && typeof raw.knowledgeInvalidated !== 'boolean' || raw.knowledgePayloadDeleted !== undefined && typeof raw.knowledgePayloadDeleted !== 'boolean') throw invalid();
    if (record(request.knowledgePreview) && (!knowledgeSelections?.success || !knowledgeSelections.data.some(value => !value.inherited && value.pin.id === (request.knowledgePreview as Record<string, unknown>).id && value.pin.digest === (request.knowledgePreview as Record<string, unknown>).digest))) throw mismatch();
    if (record(operation.request.limits) && (!record(request.limits) || Object.entries(operation.request.limits).some(([key, value]) => (request.limits as Record<string, unknown>)[key] !== value))) throw invalid();
    if (operation.request.expectedPolicyDigest !== undefined) {
      const policy = this.checkPreparePolicy(raw.preparationPolicy, operation.request.taskType as DramaWorkflowTaskType);
      if (policy.policyDigest !== operation.request.expectedPolicyDigest || raw.request.expectedPolicyDigest !== policy.policyDigest || raw.roleId !== policy.roleId) throw mismatch();
      const execution = dramaExecutionForPolicy(policy, policy.taskType === 'episode.revise' && !!writingPlan);
      if (Object.entries(execution.limits).some(([key, value]) => !record(raw.request) || !record(raw.request.limits) || raw.request.limits[key] !== value) || Object.entries(execution.budget).some(([key, value]) => !record(raw.request) || !record(raw.request.budget) || raw.request.budget[key] !== value)) throw invalid();
    }
    return { ...raw, ...(memorySelections?.success ? { memorySelections: memorySelections.data } : {}), ...(knowledgeSelections?.success ? { knowledgeSelections: knowledgeSelections.data } : {}) } as unknown as DramaPrepared;
  }
  async admit(prepared: DramaPrepared): Promise<DramaAdmission> {
    return this.exclusive(async () => {
      if (prepared.memoryInvalidated || prepared.memoryPayloadDeleted || prepared.knowledgeInvalidated || prepared.knowledgePayloadDeleted) throw new DramaProductionError("stale", "原准备的制作记忆或知识参考已失效，不能继续执行；原身份保留。");
      const original = this.operations().find(value => value.id === prepared.commandId && value.kind === "prepare" && value.state === "accepted");
      if (!original) throw mismatch();
      if (this.operations().some(value => value.kind === "admit" && value.request.prepareCommandId === prepared.commandId && value.state !== "rejected")) throw pendingError();
      this.checkPrepared(prepared, original);
      const request = { commandId: crypto.randomUUID(), prepareCommandId: prepared.commandId, expectedInputDigest: prepared.inputDigest, projectId: this.scope.projectId, branchId: this.scope.branchId, approveTextCalls: prepared.request.budget.maxSteps, approveOutputTokensPerCall: prepared.request.budget.maxOutputTokens };
      const operation = this.begin("admit", request, prepared.request.planId ? { planId: prepared.request.planId } : {});
      return this.mutation(operation, `${base}/plans`, raw => this.checkAdmission(raw, operation));
    });
  }
  private checkAdmission(raw: unknown, operation: DramaOperation): DramaAdmission {
    const parsed = z.object({ commandId: uuid, planId: uuid, taskId: uuid, generation: z.number().int().positive(), runId: uuid, inputDigest: digest }).safeParse(raw);
    if (!parsed.success || parsed.data.commandId !== operation.id || parsed.data.inputDigest !== operation.request.expectedInputDigest || operation.planId && parsed.data.planId !== operation.planId || !operation.planId && parsed.data.planId !== operation.id) throw invalid();
    return parsed.data;
  }
  async prepareRework(plan: DramaPlan, task: DramaTask, findings: DramaFinding[], reason: string): Promise<DramaRework> {
    return this.exclusive(async () => {
      this.checkPlan(plan);
      if (!reason.trim() || !findings.length || !plan.tasks?.some(value => value.id === task.id && value.revision === task.revision) || findings.some(finding => finding.resolved || finding.targetTaskId !== task.id || finding.targetGeneration !== task.generation || !digest.safeParse(finding.targetInputDigest).success || finding.targetInputDigest !== findings[0].targetInputDigest)) throw mismatch();
      const request = { commandId: crypto.randomUUID(), targetTaskId: task.id, generation: task.generation, expectedPlanRevision: plan.revision, expectedTaskRevision: task.revision, inputDigest: findings[0].targetInputDigest!, findingIds: findings.map(finding => finding.id), reason: reason.trim() };
      const operation = this.begin("rework", request, { planId: plan.id });
      return this.mutation(operation, `${base}/plans/${plan.id}/reworks/prepare`, raw => this.checkRework(raw, operation));
    });
  }
  private checkRework(raw: unknown, operation: DramaOperation): DramaRework {
    if (!record(raw) || !uuid.safeParse(raw.id).success || raw.targetTaskId !== operation.request.targetTaskId || raw.generation !== operation.request.generation || raw.inputDigest !== operation.request.inputDigest || !Array.isArray(raw.findingIds) || JSON.stringify(raw.findingIds) !== JSON.stringify(operation.request.findingIds) || typeof raw.targetTaskType !== "string") throw invalid();
    if (record(raw) && raw.writingPlan && (raw.targetTaskType !== 'episode.revise' || !writingPlanSelector(raw.writingPlan))) throw invalid();
    return raw as DramaRework;
  }
  pendingHandoff(plan: DramaPlan): { artifact: DramaArtifact; recipient: DramaTask; inputDigest: string; purpose: 'candidate_for_review' | 'reviewed_writing_plan_v1' } | null {
    this.checkPlan(plan);
    const operations = this.operations();
    for (const admission of [...operations].reverse()) {
      if (admission.kind !== "admit" || admission.state !== "accepted" || !admission.receipt || admission.receipt.planId !== plan.id) continue;
      const prepare = operations.find(value => value.id === admission.request.prepareCommandId && value.kind === "prepare");
      if (!prepare) continue;
      const originalContext = prepare.request.taskType === 'episode.revise' ? prepare.request.writingPlanContext ?? prepare.receipt?.writingPlanContext : undefined;
      const context = originalContext ? writingPlanContextSchema.safeParse(originalContext) : null;
      if (context && !context.success) throw mismatch();
      const purpose = context?.success ? 'reviewed_writing_plan_v1' : 'candidate_for_review';
      if (!context && !["script.audit", "script.recheck", 'professional.script_reviewer'].includes(String(prepare.request.taskType))) continue;
      const recipient = plan.tasks?.find(value => value.id === admission.receipt!.taskId && value.generation === admission.receipt!.generation);
      if (!recipient || recipient.state !== "queued") continue;
      const artifactIds = context?.success ? [context.data.artifactId, context.data.reviewArtifactId] : [prepare.request.candidateArtifactId];
      for (const id of artifactIds) {
        const artifact = plan.artifacts?.find(value => value.id === id);
        if (!artifact) throw mismatch();
        if (operations.some(value => value.kind === "handoff" && value.state === "accepted" && value.request.action === "accept_for_context" && value.request.recipientTaskId === recipient.id && value.request.recipientGeneration === recipient.generation && value.request.artifactId === artifact.id && value.request.purpose === purpose)) continue;
        return { artifact, recipient, inputDigest: String(admission.receipt.inputDigest), purpose };
      }
    }
    return null;
  }
  /** A single explicit handoff action completes only the remaining original steps; it grants no model budget. */
  async handoff(plan: DramaPlan, artifact: DramaArtifact, recipient: DramaTask, inputDigest: string, purpose: 'candidate_for_review' | 'reviewed_writing_plan_v1' = 'candidate_for_review'): Promise<void> {
    return this.exclusive(async () => {
      this.checkPlan(plan);
      if (!dramaArtifactCurrent(plan, artifact) || !plan.tasks?.some(task => task.id === recipient.id && task.generation === recipient.generation) || !digest.safeParse(inputDigest).success) throw mismatch();
      let offerId = "";
      for (const action of ["offer", "validate", "accept_for_context"] as const) {
        const original = this.operations().find(operation => operation.kind === "handoff" && operation.request.action === action && operation.request.recipientTaskId === recipient.id && operation.request.recipientGeneration === recipient.generation && operation.request.artifactId === artifact.id && operation.request.purpose === purpose && operation.state !== "rejected");
        if (original?.state === "pending") throw pendingError();
        if (original?.receipt) { const receipt = this.checkHandoff(original.receipt, original); offerId = receipt.offerId; continue; }
        const request = { commandId: crypto.randomUUID(), action, producerTaskId: artifact.taskId, producerGeneration: artifact.generation, artifactId: artifact.id, recipientTaskId: recipient.id, recipientGeneration: recipient.generation, purpose, expectedPlanRevision: plan.revision, expectedRecipientRevision: recipient.revision, expectedInputDigest: inputDigest, ...(offerId ? { offerId } : {}) };
        const operation = this.begin("handoff", request, { planId: plan.id, artifactId: artifact.id });
        const receipt = await this.mutation(operation, `${base}/plans/${plan.id}/handoffs`, raw => this.checkHandoff(raw, operation));
        offerId = receipt.offerId;
      }
    });
  }
  private checkHandoff(raw: unknown, operation: DramaOperation): DramaHandoff {
    if (!record(raw) || !uuid.safeParse(raw.offerId).success || raw.action !== operation.request.action || raw.artifactId !== operation.request.artifactId || raw.recipientTaskId !== operation.request.recipientTaskId || raw.recipientGeneration !== operation.request.recipientGeneration || raw.inputDigest !== operation.request.expectedInputDigest || raw.purpose !== operation.request.purpose || !['candidate_for_review', 'reviewed_writing_plan_v1'].includes(String(raw.purpose)) || operation.request.action !== "offer" && raw.validationPassed !== true) throw invalid();
    return raw as DramaHandoff;
  }
  async adopt(plan: DramaPlan, read: DramaCandidateRead, review: DramaReview, basis: Snapshot): Promise<CommandResult> {
    return this.exclusive(async () => {
      this.checkPlan(plan);
      if (read.adoption) throw new DramaProductionError("stale", "这份候选已有成功采用的原回执；请保留当前稿件，查看原采用记录。");
      if (this.operations().some(operation => operation.kind === "adopt" && operation.planId === plan.id && operation.artifactId === read.candidate.artifactId && operation.state !== "rejected")) throw pendingError();
      const artifact = plan.artifacts?.find(artifact => artifact.id === read.candidate.artifactId);
      const problem = dramaAdoptionProblem(this.scope, basis, read.candidate, review);
      if (problem) throw new DramaProductionError("stale", problem);
      if (!artifact || !dramaArtifactCurrent(plan, artifact) || !read.reviews.some(value => value.artifactId === review.artifactId && value.eligible)) throw mismatch();
      const entity = basis.entities.find(entity => entity.id === this.scope.targetId)!;
      const request = { commandId: crypto.randomUUID(), reviewArtifactId: review.artifactId, expectedEntityRevision: entity.revision, expectedDocumentRevision: read.candidate.baseSource.revision, expectedDocumentDigest: read.candidate.baseDocumentDigest, editLeases: [] };
      const operation = this.begin("adopt", request, { planId: plan.id, artifactId: artifact.id });
      return this.mutation(operation, `${base}/plans/${plan.id}/candidates/${artifact.id}/adopt`, raw => this.checkCommand(raw, operation));
    });
  }
  async adoptShots(plan: DramaPlan, candidate: DramaShotCandidate, basis: Snapshot, requirementId: string): Promise<CommandResult> {
    return this.exclusive(async () => {
      this.checkPlan(plan);
      if (candidate.adoption) throw new DramaProductionError("stale", "这份分镜已有成功采用回执，请查看原记录，保留当前镜头。");
      if (this.operations().some(operation => operation.kind === "shot_adopt" && operation.planId === plan.id && operation.artifactId === candidate.artifactId && operation.state !== "rejected")) throw pendingError();
      const problem = dramaShotAdoptionProblem(this.scope, basis, candidate, requirementId);
      if (problem) throw new DramaProductionError("stale", problem);
      const artifact = plan.artifacts?.find(value => value.id === candidate.artifactId);
      if (candidate.planId !== plan.id || !artifact || !dramaArtifactCurrent(plan, artifact) || candidate.taskId !== artifact.taskId || candidate.generation !== artifact.generation || candidate.runId !== artifact.runId || !["shot.plan", "shot.revise"].includes(dramaArtifactType(artifact))) throw mismatch();
      const request = { commandId: crypto.randomUUID(), mode: "initial_only", confirmed: true, requirementId, expectedEntityRevision: candidate.expectedEntityRevision, expectedDocumentRevision: candidate.expectedDocumentRevision, expectedDocumentDigest: candidate.expectedDocumentDigest, editLeases: [] };
      const operation = this.begin("shot_adopt", request, { planId: plan.id, artifactId: artifact.id, sourceDocumentId: candidate.sourceDocumentId });
      return this.mutation(operation, `${base}/plans/${plan.id}/shot-candidates/${artifact.id}/adopt?${this.query()}`, raw => this.checkCommand(raw, operation));
    });
  }
  private checkCommand(raw: unknown, operation: DramaOperation): CommandResult {
    if (!record(raw) || raw.commandId !== operation.id || !record(raw.revisions)) throw invalid();
    if (operation.kind === "shot_adopt" && (!operation.sourceDocumentId || !Number.isInteger(raw.revisions[operation.sourceDocumentId]) || Number(raw.revisions[operation.sourceDocumentId]) < 1)) throw invalid();
    return raw as CommandResult;
  }
  async recover(operation: DramaOperation): Promise<{ prepared?: DramaPrepared; admission?: DramaAdmission; adopted?: CommandResult; rework?: DramaRework; handoff?: DramaHandoff }> {
    return this.exclusive(async () => {
      const saved = this.operations().find(value => value.id === operation.id && value.kind === operation.kind && JSON.stringify(value.request) === JSON.stringify(operation.request));
      if (!saved || saved.state === "rejected") throw mismatch();
      try {
        if (operation.kind === "prepare") {
          const prepared = this.checkPrepared(await this.http.request<unknown>("GET", `${base}/prepares/${operation.id}?${this.query()}`), operation);
          const writingPlan = writingPlanSelector(prepared.writingPlan) ?? writingPlanSelector(prepared.request.writingPlanContext);
          this.save({ ...saved, state: "accepted", ...(writingPlan ? { receipt: { writingPlanContext: writingPlan } } : {}) });
          return { prepared };
        }
        if (operation.kind === "adopt" || operation.kind === "shot_adopt") {
          if (!operation.planId || !operation.artifactId) throw invalid();
          const collection = operation.kind === "shot_adopt" ? "shot-candidates" : "candidates";
          const adopted = this.checkCommand(await this.http.request<unknown>("GET", `${base}/plans/${operation.planId}/${collection}/${operation.artifactId}/adoptions/${operation.id}${operation.kind === "shot_adopt" ? `?${this.query()}` : ""}`), operation);
          this.save({ ...saved, state: "accepted" });
          return { adopted };
        }
        const raw = await this.http.request<{ method: string; receipt: unknown }>("GET", `${base}/commands/${operation.id}?${this.query()}`);
        if (raw.method !== (operation.kind === "rework" ? "rework.prepare" : operation.kind)) throw invalid();
        const result = operation.kind === "admit" ? { admission: this.checkAdmission(raw.receipt, operation) } : operation.kind === "handoff" ? { handoff: this.checkHandoff(raw.receipt, operation) } : { rework: this.checkRework(raw.receipt, operation) };
        this.save({ ...saved, state: "accepted", ...(record(raw.receipt) ? { receipt: raw.receipt } : {}) });
        return result;
      } catch (error) { if (denied(error) && error instanceof OrafoApiError && error.status !== 404) throw error; throw pendingError(); }
    });
  }
}

export function dramaScope(session: Session, projectId: string, branchId: string, targetId: string): DramaScope { return { workspaceId: session.workspace.id, userId: session.user.id, projectId, branchId, targetId }; }

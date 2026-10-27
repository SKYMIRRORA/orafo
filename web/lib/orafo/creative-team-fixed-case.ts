import { z } from 'zod';
import { CreativeTeamClient, teamJSON, type TeamComparison, type TeamDocumentKind, type TeamDocumentView, type TeamEvaluations, type TeamIdentity, type TeamTraceDetail } from './creative-team-center';

export const TEAM_CASE_CRITERIA = {
  protocol: '输出与工具合同', grounding: '实际读取与来源依据', scope: '修改与保护范围',
  handoff: '交接与独立检查', recovery: '中断和原ID恢复', creative_quality: '人工创作质量', cost: '实际调用与用量',
} as const;
export const TEAM_CASE_FAILURES = {
  protocol: '合同或工具使用', missing_evidence: '依据或读取不足', scope_change: '范围或保护项',
  handoff: '交接或独立检查', recovery: '恢复或不确定结果', creative_quality: '创作质量', cost: '用量或成本', positive: '保留的成功例',
} as const;
export type TeamCaseCriterion = keyof typeof TEAM_CASE_CRITERIA;
export type TeamCaseFailure = keyof typeof TEAM_CASE_FAILURES;
const uuid = z.string().uuid(), hash = z.string().regex(/^[a-f0-9]{64}$/);
// executeDramaAgentTool uses councilCallID, not a domain UUID. Script reads
// return read-<40 hex>; professional reads reuse that original provider call ID.
const sourceReferenceId = z.string().regex(/^[A-Za-z0-9_.:-]{1,128}$/);
const configurationRef = z.union([hash, uuid]);
const ref = z.object({ kind: z.literal('definition'), id: z.string().regex(/^[a-z0-9][a-z0-9._-]{0,99}$/), revision: z.number().int().positive(), digest: hash }).strict();
const sourceSchema = z.object({ kind: z.enum(['read', 'memory_selection', 'memory_usage', 'knowledge_selection', 'knowledge_usage']), entryId: sourceReferenceId,
  state: z.enum(['selected_not_usage', 'succeeded', 'failed', 'unknown', 'not_reported']),
  usageCertainty: z.enum(['reported', 'unknown', 'not_dispatched', 'estimated', 'unreported']),
  readReceiptId: sourceReferenceId.optional(), memoryIds: z.array(uuid).max(200), retrievalIds: z.array(uuid).max(200), knowledgeIds: z.array(uuid).max(200), knowledgePreviewIds: z.array(uuid).max(200),
  complete: z.boolean().optional(), coveredCount: z.number().int().nonnegative().optional(), omittedCount: z.number().int().nonnegative().optional(), unavailable: z.boolean() }).strict();
const payloadSchema = z.object({
  schemaVersion: z.literal(1), kind: z.literal('creative_team_case_candidate'), caseId: uuid, revisionId: uuid, parentRevisionId: uuid.optional(), createdAt: z.string().datetime(),
  scope: z.object({ workspaceId: uuid, projectId: uuid, branchId: uuid, target: z.enum(['generation', 'artifact']), artifactId: uuid.optional() }).strict()
    .refine(value => (value.target === 'artifact') === !!value.artifactId, '评价用途与产物引用不一致'),
  origin: z.object({ planId: uuid, taskId: uuid, generation: z.number().int().positive(), runId: uuid, definitionRef: ref,
    inputDigest: hash, sourceDigest: hash, evaluationCommandId: uuid, gatewayConfigurationId: configurationRef.optional() }).strict(),
  rubric: z.object({ version: z.literal(1), criteria: z.array(z.enum(['protocol', 'grounding', 'scope', 'handoff', 'recovery', 'creative_quality', 'cost'])).min(1).max(7),
    failureClass: z.enum(['protocol', 'missing_evidence', 'scope_change', 'handoff', 'recovery', 'creative_quality', 'cost', 'positive']) }).strict(),
  observed: z.object({ verdict: z.enum(['pass', 'needs_revision', 'reject']), score: z.number().int().min(0).max(5),
    readReceiptIds: z.array(sourceReferenceId).max(200), sourceReferences: z.array(sourceSchema).max(200), knownArtifacts: z.array(uuid).max(200), unknownAttempts: z.number().int().nonnegative(),
    observedAt: z.string().datetime(), loadedEntries: z.number().int().nonnegative(),
    coverage: z.object({ returned: z.number().int().nonnegative(), hasMore: z.boolean(), completeForQuery: z.boolean() }).strict() }).strict(),
  gaps: z.array(z.enum(['input_reference_only', 'full_agent_adapter_missing', 'history_snapshot_unverified', 'trace_incomplete', 'source_unavailable', 'unknown_attempts', 'configuration_unrecorded'])).min(3).max(7),
  modelCalled: z.literal(false), state: z.literal('candidate'),
}).strict();
const caseSchema = payloadSchema.extend({ digest: hash }).strict();
export type TeamFixedCase = z.infer<typeof caseSchema>;
export type TeamFixedCaseOptions = { criteria: TeamCaseCriterion[]; failureClass: TeamCaseFailure; target: 'generation' | 'artifact' };
type Evaluation = TeamEvaluations['evaluations'][number];
const caseKey = (taskId: string, generation: number, evaluationId: string) => `fixed-case:${taskId}:${generation}:${evaluationId}`;
export const teamFixedCaseKey = (trace: TeamTraceDetail['trace'], evaluation: Evaluation) => caseKey(trace.taskId, trace.generation, evaluation.commandId);
const sameRef = (left: unknown, right: unknown) => teamJSON(left) === teamJSON(right);
async function digest(value: unknown) {
  const bytes = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(teamJSON(value)));
  return Array.from(new Uint8Array(bytes), v => v.toString(16).padStart(2, '0')).join('');
}
function fail(message: string): never { throw new Error(message); }

/** Projection is intentionally explicit. Free-text human comments and model payloads never enter a case file. */
export async function buildTeamFixedCase(identity: TeamIdentity, projectId: string, branchId: string, detail: TeamTraceDetail, evaluation: Evaluation, options: TeamFixedCaseOptions, parentRevisionId?: string): Promise<TeamFixedCase> {
  const t = detail.trace;
  if (!t.definitionRef || t.definitionRef.kind !== 'definition' || evaluation.projectId !== projectId || evaluation.branchId !== branchId ||
    evaluation.planId !== t.planId || evaluation.taskId !== t.taskId || evaluation.generation !== t.generation || evaluation.runId !== t.runId ||
    evaluation.inputDigest !== t.inputDigest || evaluation.sourceDigest !== t.sourceDigest || !sameRef(evaluation.definitionRef, t.definitionRef))
    fail('人评与原任务、输入或定义不一致，请重新读取原代次；没有整理新候选。');
  const artifacts = [...new Set(detail.entries.filter(row => row.kind === 'artifact').map(row => row.artifactId || row.id).filter(value => uuid.safeParse(value).success))];
  if (options.target !== (evaluation.artifactId ? 'artifact' : 'generation')) fail('原人评的用途范围不可扩大或改绑；局部产物评价不代表整个代次。');
  if (options.target === 'artifact' && (!evaluation.artifactId || !artifacts.includes(evaluation.artifactId))) fail('先补读并核对人评对应的原产物，不能借用其他候选或未读取的记录。');
  const criteria = [...new Set(options.criteria)];
  const gaps: TeamFixedCase['gaps'] = ['input_reference_only', 'full_agent_adapter_missing', 'history_snapshot_unverified'];
  if (detail.coverage.hasMore || !detail.coverage.completeForQuery || detail.entries.some(row => row.complete === false || (row.omittedCount ?? 0) > 0)) gaps.push('trace_incomplete');
  if (detail.entries.some(row => row.payloadDeleted || row.memoryInvalidated || row.memoryPayloadDeleted || row.knowledgeInvalidated || row.knowledgePayloadDeleted)) gaps.push('source_unavailable');
  if (t.usage.unknownAttempts > 0) gaps.push('unknown_attempts');
  const configuration = configurationRef.safeParse(t.gatewayConfigurationId);
  if (!configuration.success) gaps.push('configuration_unrecorded');
  const ids = (values?: string[]) => [...new Set((values ?? []).filter(value => uuid.safeParse(value).success))];
  const sourceEntries = detail.entries.filter(row => sourceSchema.shape.kind.safeParse(row.kind).success);
  if (sourceEntries.some(row => !sourceReferenceId.safeParse(row.id).success || row.readReceiptId !== undefined && !sourceReferenceId.safeParse(row.readReceiptId).success || row.kind === 'read' && row.state === 'succeeded' && !row.readReceiptId))
    fail('原来源调用标识或读取回执无法按现行合同核对，保留原追踪；没有丢弃证据或保存新候选。');
  const sourceReferences = sourceEntries.map(row => sourceSchema.parse({
    kind: row.kind, entryId: row.id, state: sourceSchema.shape.state.safeParse(row.state).success ? row.state : 'not_reported',
    usageCertainty: sourceSchema.shape.usageCertainty.safeParse(row.usageCertainty).success ? row.usageCertainty : 'unreported',
    ...(row.readReceiptId !== undefined ? { readReceiptId: row.readReceiptId } : {}),
    memoryIds: ids(row.memoryIds), retrievalIds: ids(row.retrievalIds), knowledgeIds: ids(row.knowledgeIds), knowledgePreviewIds: ids(row.knowledgePreviewIds),
    ...(row.complete !== undefined ? { complete: row.complete } : {}), ...(row.coveredCount !== undefined ? { coveredCount: row.coveredCount } : {}), ...(row.omittedCount !== undefined ? { omittedCount: row.omittedCount } : {}),
    unavailable: !!(row.payloadDeleted || row.memoryInvalidated || row.memoryPayloadDeleted || row.knowledgeInvalidated || row.knowledgePayloadDeleted),
  }));
  const payload = payloadSchema.parse({
    schemaVersion: 1, kind: 'creative_team_case_candidate', caseId: evaluation.commandId, revisionId: crypto.randomUUID(), ...(parentRevisionId ? { parentRevisionId } : {}), createdAt: new Date().toISOString(),
    scope: { workspaceId: identity.workspaceId, projectId, branchId, target: options.target, ...(options.target === 'artifact' ? { artifactId: evaluation.artifactId } : {}) },
    origin: { planId: t.planId, taskId: t.taskId, generation: t.generation, runId: t.runId, definitionRef: { kind: t.definitionRef.kind, id: t.definitionRef.id, revision: t.definitionRef.revision, digest: t.definitionRef.digest },
      inputDigest: t.inputDigest, sourceDigest: t.sourceDigest, evaluationCommandId: evaluation.commandId, ...(configuration.success ? { gatewayConfigurationId: configuration.data } : {}) },
    rubric: { version: 1, criteria, failureClass: options.failureClass },
    observed: { verdict: evaluation.verdict, score: evaluation.score,
      readReceiptIds: [...new Set(sourceEntries.filter(row => row.kind === 'read' && row.state === 'succeeded').map(row => row.readReceiptId!))], sourceReferences,
      knownArtifacts: artifacts, unknownAttempts: t.usage.unknownAttempts, observedAt: detail.observedAt, loadedEntries: detail.entries.length,
      coverage: { returned: detail.coverage.returned, hasMore: detail.coverage.hasMore, completeForQuery: detail.coverage.completeForQuery } },
    gaps, modelCalled: false, state: 'candidate',
  });
  return { ...payload, digest: await digest(payload) };
}

export async function parseTeamFixedCase(value: unknown): Promise<TeamFixedCase> {
  const parsed = caseSchema.parse(value), { digest: expected, ...payload } = parsed;
  if (await digest(payload) !== expected) fail('固定评测候选的版本摘要不一致，请保留原文件重新核对。');
  return parsed;
}
export async function exportTeamFixedCase(candidate: TeamFixedCase): Promise<string> {
  return JSON.stringify(await parseTeamFixedCase(candidate), null, 2) + '\n';
}
const storedSchema = z.object({ owner: z.object({ userId: z.string(), workspaceId: z.string() }).strict(), candidate: caseSchema }).strict();
function sameOwner(left: TeamIdentity, right: TeamIdentity) { return left.userId === right.userId && left.workspaceId === right.workspaceId; }
export async function readTeamFixedCase(client: CreativeTeamClient, key: string): Promise<TeamFixedCase | null> {
  client.assertCurrent();
  const head = client.draft('evaluation', key + ':head');
  if (!head) return null;
  const stored = storedSchema.parse(JSON.parse(head.text));
  if (!sameOwner(stored.owner, client.identity) || stored.candidate.scope.workspaceId !== client.identity.workspaceId) fail('固定评测候选不属于当前维护者与工作室。');
  const candidate = await parseTeamFixedCase(stored.candidate); client.assertCurrent();
  if (key !== caseKey(candidate.origin.taskId, candidate.origin.generation, candidate.origin.evaluationCommandId)) fail('固定评测候选的原记录索引不一致。');
  return candidate;
}
export async function saveTeamFixedCase(client: CreativeTeamClient, key: string, candidate: TeamFixedCase) {
  client.assertCurrent();
  const checked = await parseTeamFixedCase(candidate); client.assertCurrent();
  if (checked.scope.workspaceId !== client.identity.workspaceId || key !== caseKey(checked.origin.taskId, checked.origin.generation, checked.origin.evaluationCommandId)) fail('固定评测候选的原身份不一致，没有保存。');
  const immutableKey = key + ':revision:' + checked.revisionId;
  const raw = JSON.stringify({ owner: client.identity, candidate: checked });
  const original = client.draft('evaluation', immutableKey);
  if (original && original.text !== raw) fail('该候选修订已存在，不能覆盖原版本。');
  if (!original) client.saveDraft('evaluation', immutableKey, 0, raw);
  try { client.saveDraft('evaluation', key + ':head', 0, raw); return { candidate: checked, headSaved: true }; }
  catch { client.assertCurrent(); return { candidate: checked, headSaved: false }; }
}
export function teamFixedCaseComparison(candidate: TeamFixedCase) {
  return { projectId: candidate.scope.projectId, branchId: candidate.scope.branchId, selection: { kind: 'definition' as const, key: candidate.origin.definitionRef.id }, leftRevision: candidate.origin.definitionRef.revision };
}
export function teamFixedCaseOriginMatches(candidate: TeamFixedCase, projectId: string, branchId: string, detail: TeamTraceDetail, evaluation: Evaluation) {
  const t = detail.trace, o = candidate.origin;
  return candidate.scope.projectId === projectId && candidate.scope.branchId === branchId && o.planId === t.planId && o.taskId === t.taskId && o.generation === t.generation && o.runId === t.runId &&
    o.inputDigest === t.inputDigest && o.sourceDigest === t.sourceDigest && sameRef(o.definitionRef, t.definitionRef) && o.evaluationCommandId === evaluation.commandId &&
    candidate.scope.target === (evaluation.artifactId ? 'artifact' : 'generation') && candidate.scope.artifactId === evaluation.artifactId;
}
export function teamFixedCaseComparisonProblem(candidate: TeamFixedCase | null, selection: { kind: TeamDocumentKind; key: string } | null, view: TeamDocumentView | null, projectId: string, branchId: string, left: string) {
  if (!candidate) return '';
  if (selection?.kind !== 'definition' || selection.key !== candidate.origin.definitionRef.id) return '当前对象与候选原定义不同，请回原记录核对。';
  const revision = view?.versions.find(row => row.revision === candidate.origin.definitionRef.revision);
  if (!revision) return '原修订尚未读到，请继续读取已保存版本；候选引用保持原版本。';
  if (revision.digest !== candidate.origin.definitionRef.digest) return '原修订摘要与候选不一致，比较已阻断。';
  if (projectId !== candidate.scope.projectId || branchId !== candidate.scope.branchId || left !== String(candidate.origin.definitionRef.revision)) return '工程、分支或左侧已离开候选固定范围，请解除候选后另行比较。';
  return '';
}
export function teamFixedCaseComparisonMatches(candidate: TeamFixedCase, result: TeamComparison, rightRevision: number, rightDigest?: string) {
  return sameRef(result.left.ref, candidate.origin.definitionRef) && result.right.ref.kind === 'definition' && result.right.ref.id === candidate.origin.definitionRef.id &&
    result.right.ref.revision === rightRevision && !!rightDigest && result.right.ref.digest === rightDigest;
}

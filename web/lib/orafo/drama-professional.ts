import { z } from 'zod';
import type { DramaArtifact, DramaPlan } from './drama-production';

export const professionalWritingTasks = ['professional.episode_writer', 'professional.script_reviewer'] as const;
export type ProfessionalWritingTask = typeof professionalWritingTasks[number];
export const writingPlanContextSchema = z.object({ schemaVersion: z.literal(1), artifactId: z.string().uuid(), reviewArtifactId: z.string().uuid() }).strict();
export type WritingPlanContext = z.infer<typeof writingPlanContextSchema>;
export function writingPlanSelector(value: unknown): WritingPlanContext | undefined {
  if (value === undefined || value === null) return undefined;
  if (typeof value !== 'object' || Array.isArray(value)) throw new Error('原写作方案上下文身份无法核对。');
  const pin = value as Record<string, unknown>;
  return writingPlanContextSchema.parse({ schemaVersion: pin.schemaVersion, artifactId: pin.artifactId, reviewArtifactId: pin.reviewArtifactId });
}
const text = z.string().max(4000), short = z.string().max(400);
const evidence = z.object({ sourceRefIds: z.array(z.string()).max(16), readReceiptIds: z.array(z.string()).max(64) }).strict();
const common = { summary: text, evidence, limitations: z.array(text).max(32) };
const writer = z.object({ kind: z.literal('professional_episode_writing_plan'), ...common, episodeObjective: text, sceneBeats: z.array(z.object({ scene: short, goal: text, turn: text }).strict()).min(1).max(32), dialogueNotes: z.array(z.object({ speaker: short, intent: text, suggestedLine: text }).strict()).min(1).max(32) }).strict();
const reviewer = z.object({ kind: z.literal('professional_script_review'), ...common, reviewCriteria: z.array(short).max(32), findings: z.array(z.object({ sourceRefId: z.string(), location: short, severity: z.enum(['info', 'warning', 'blocker']), issue: text, suggestedRevision: text, findingId: z.string().optional(), code: z.literal('PROFESSIONAL_EPISODE_REVISION').optional(), path: short.optional(), recheckRule: text.optional() }).strict()).max(32), recheckPlan: z.array(text).max(32), candidateReview: z.object({ schemaVersion: z.literal(1), reviewerTaskType: z.literal('professional.script_reviewer'), subjectTaskType: z.literal('professional.episode_writer'), reviewedRefId: z.literal('candidate-source'), resolutions: z.array(z.object({ findingId: z.string(), path: short, outcome: z.enum(['supported', 'needs_revision', 'unverified']), evidence: text }).strict()).max(32) }).strict().optional() }).strict();
const reportSchema = z.discriminatedUnion('taskType', [
  z.object({ schemaVersion: z.literal(1), taskType: z.literal('professional.episode_writer'), inputDigest: z.string().regex(/^[a-f0-9]{64}$/), payload: writer, unresolved: z.array(text).max(32) }).passthrough(),
  z.object({ schemaVersion: z.literal(1), taskType: z.literal('professional.script_reviewer'), inputDigest: z.string().regex(/^[a-f0-9]{64}$/), payload: reviewer, unresolved: z.array(text).max(32) }).passthrough(),
]);
export type ProfessionalWritingReport = z.infer<typeof reportSchema>;
export type ProfessionalArtifactRead = { artifact: DramaArtifact; report: ProfessionalWritingReport };

/** A readable report is advisory. Only original prepare can prove the whole bridge. */
export function parseProfessionalWritingArtifact(plan: DramaPlan, artifactId: string): ProfessionalArtifactRead {
  const artifact = plan.artifacts?.find(row => row.id === artifactId);
  const task = artifact && plan.tasks?.find(row => row.id === artifact.taskId);
  if (!artifact || !task || artifact.kind !== 'drama.role.result' || !artifact.contractPassed || !['delivered', 'accepted'].includes(artifact.disposition)) throw new Error('原专业文字报告不可用，请核对原任务；没有准备或执行。');
  const report = artifact.report;
  if (report?.memoryPayloadDeleted || report?.knowledgePayloadDeleted || report?.payloadDeleted || report?.memoryInvalidated || report?.knowledgeInvalidated || report?.knowledgeSourceUnavailable) throw new Error('原专业方案来源已失效或正文已清除，不能重新选用；原身份保留。');
  const parsed = reportSchema.safeParse(report);
  if (!parsed.success || task.spec.roleId !== parsed.data.taskType.slice('professional.'.length)) throw new Error('原专业文字报告的合同或岗位无法核对；没有把方案转成正文。');
  return { artifact, report: parsed.data };
}

export function professionalArtifactCurrent(plan: DramaPlan, read: ProfessionalArtifactRead): boolean {
  const task = plan.tasks?.find(row => row.id === read.artifact.taskId);
  return !!task && task.generation === read.artifact.generation && task.runId === read.artifact.runId && ['delivered', 'accepted'].includes(task.state);
}

/** Candidate list only. Matching, complete closure and source validity are server checks. */
export function professionalReviewChoices(plan: DramaPlan, writerTaskId: string): ProfessionalArtifactRead[] {
  const writerTask = plan.tasks?.find(task => task.id === writerTaskId);
  if (!writerTask) return [];
  return (plan.artifacts ?? []).flatMap(artifact => {
    try {
      const read = parseProfessionalWritingArtifact(plan, artifact.id);
      const task = plan.tasks?.find(row => row.id === artifact.taskId);
      return read.report.taskType === 'professional.script_reviewer' && read.report.payload.candidateReview && professionalArtifactCurrent(plan, read) && task?.spec.dependsOn?.includes(writerTask.spec.localId) ? [read] : [];
    } catch { return []; }
  });
}

export const DRAMA_PROFESSIONAL_INPUT_READ = 'drama.professional.input.read';
export const DRAMA_PROFESSIONAL_SOURCE_REF = 'professional-source';
export const DRAMA_PROFESSIONAL_CANDIDATE_SOURCE_REF = 'candidate-source';

export type ProfessionalWritingEvidenceLists = {
  sourceRefIds: string[];
  readReceiptIds: string[];
};

/** Required sourceRefIds for panel soft-check; server remains authoritative. */
export function professionalWritingRequiredSources(taskType: ProfessionalWritingTask | string): string[] {
  if (taskType === 'professional.script_reviewer') {
    return [DRAMA_PROFESSIONAL_SOURCE_REF, DRAMA_PROFESSIONAL_CANDIDATE_SOURCE_REF];
  }
  return [DRAMA_PROFESSIONAL_SOURCE_REF];
}

export function professionalWritingEvidenceLists(read: ProfessionalArtifactRead): ProfessionalWritingEvidenceLists {
  const evidence = read.report.payload.evidence;
  return {
    sourceRefIds: Array.isArray(evidence?.sourceRefIds) ? evidence.sourceRefIds.filter((id): id is string => typeof id === 'string' && id.length > 0) : [],
    readReceiptIds: Array.isArray(evidence?.readReceiptIds) ? evidence.readReceiptIds.filter((id): id is string => typeof id === 'string' && id.length > 0) : [],
  };
}

/** Soft-check: required sources cited and at least one readReceiptId present. */
export function professionalWritingResultCitesSources(read: ProfessionalArtifactRead): boolean {
  const required = professionalWritingRequiredSources(read.report.taskType);
  const lists = professionalWritingEvidenceLists(read);
  return required.every(id => lists.sourceRefIds.includes(id)) && lists.readReceiptIds.length > 0;
}

export function professionalWritingResultEvidenceNote(read: ProfessionalArtifactRead, cites: boolean): string {
  const required = professionalWritingRequiredSources(read.report.taskType).join(' + ');
  if (cites) {
    return `面板软校验：结果已引用 ${required} 与读取回执。正式门禁仍以服务端 ${DRAMA_PROFESSIONAL_INPUT_READ} 收据为准；不扩媒体或 DAG。`;
  }
  return `面板软校验：结果未同时引用 ${required} 与 readReceiptIds。签收或打开摘要不是已读；正式门禁仍以服务端实际 ${DRAMA_PROFESSIONAL_INPUT_READ} 为准。不扩媒体或 DAG。`;
}

/** Bridge/select-into-revise UX reminder when soft-check failed; never blocks the server gate. */
export function professionalWritingAdoptEvidenceWarning(cites: boolean): string | null {
  if (cites) return null;
  return `选入前提示：面板软校验未同时引用所需来源与 readReceiptIds。这不是服务端门禁，仍可选入修稿上下文；正式结果以实际 ${DRAMA_PROFESSIONAL_INPUT_READ} 为准。不扩媒体或 DAG。`;
}


/** Prepare UX: professional freeze is not yet an actual professional.input.read. */
export function professionalWritingPrepareNote(taskType: ProfessionalWritingTask | string): string {
  if (taskType === 'professional.script_reviewer') {
    return `准备专业方案独审时会冻结 ${DRAMA_PROFESSIONAL_SOURCE_REF} 与 ${DRAMA_PROFESSIONAL_CANDIDATE_SOURCE_REF}。绑定不等于实际读取——执行中须通过 ${DRAMA_PROFESSIONAL_INPUT_READ} 真实读取；签收、打开摘要或仅可提交采用都不是证据。不扩媒体、DAG 或交接。`;
  }
  return `准备专业写作方案时会冻结 ${DRAMA_PROFESSIONAL_SOURCE_REF}。绑定不等于实际读取——执行中须通过 ${DRAMA_PROFESSIONAL_INPUT_READ} 真实读取；打开摘要或仅可提交采用都不是证据。不扩媒体、DAG 或交接。`;
}

/** Prepare/confirm reminder: binding is not a read; server tool receipts remain authoritative. */
export function professionalWritingInputReadGuidance(taskType: ProfessionalWritingTask | string): string {
  const required = professionalWritingRequiredSources(taskType).join(' + ');
  return `准备绑定不等于实际读取。执行中须通过 ${DRAMA_PROFESSIONAL_INPUT_READ} 真实读取冻结的 ${required}；签收、打开摘要或仅可提交采用都不是证据。不扩媒体、DAG 或交接。`;
}

export function professionalWritingRequiresInputRead(prepared: { request?: { taskType?: string } } | null | undefined): boolean {
  const taskType = prepared?.request?.taskType;
  return !!taskType && (professionalWritingTasks as readonly string[]).includes(taskType);
}

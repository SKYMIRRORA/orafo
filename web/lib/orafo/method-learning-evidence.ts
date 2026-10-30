import { z } from 'zod';
import { parseTeamFixedCase } from './creative-team-fixed-case';

const uuid = z.string().uuid(), hash = z.string().regex(/^[a-f0-9]{64}$/), revision = z.number().int().positive().safe();
const definitionRef = z.object({ kind: z.literal('definition'), id: z.string().min(1).max(100), revision, digest: hash }).strict();
export const methodLearningSourcePinSchema = z.object({ evaluationId: uuid, taskId: uuid, generation: revision, runId: uuid, definitionRef, inputDigest: hash, sourceDigest: hash, artifactId: uuid.optional() }).strict();
export const methodLearningEvidenceSchema = z.object({ schemaVersion: z.literal(1), scope: z.literal('original_author_project'), authorId: uuid, projectId: uuid, branchId: uuid, sources: z.array(methodLearningSourcePinSchema).min(1).max(4), deidentifiedConfirmed: z.boolean(), reuseRightsConfirmed: z.boolean() }).strict().superRefine((evidence, context) => {
  if (new Set(evidence.sources.map(source => source.evaluationId)).size !== evidence.sources.length) context.addIssue({ code: 'custom', message: '同一原评价不能重复计算。' });
});
export const methodLearningEvidenceRefSchema = z.object({ schemaVersion: z.literal(1), operationId: uuid, digest: hash }).strict();
export const methodLearningCheckSchema = z.object({ verification: z.literal('zero_provider_deterministic_contract_validation_only'), sourceCount: z.number().int().min(1).max(4), evidenceDigest: hash, validationDigest: hash }).strict();
export type MethodLearningEvidence = z.infer<typeof methodLearningEvidenceSchema>;
export type MethodLearningSourcePin = z.infer<typeof methodLearningSourcePinSchema>;
export type MethodLearningEvidenceRef = z.infer<typeof methodLearningEvidenceRefSchema>;
export type MethodLearningCheck = z.infer<typeof methodLearningCheckSchema>;

const sorted = (value: unknown): unknown => Array.isArray(value) ? value.map(sorted) : value && typeof value === 'object' ? Object.fromEntries(Object.entries(value).filter(([, item]) => item !== undefined).sort(([left], [right]) => left < right ? -1 : left > right ? 1 : 0).map(([key, item]) => [key, sorted(item)])) : value;
/** Explicit digest contract shared with MethodLearningEvidenceReference in Go. */
export async function methodLearningEvidenceReference(operationId: string, value?: MethodLearningEvidence): Promise<MethodLearningEvidenceRef | undefined> {
  if (!value) return undefined;
  uuid.parse(operationId); const evidence = methodLearningEvidenceSchema.parse(value);
  if (!evidence.deidentifiedConfirmed || !evidence.reuseRightsConfirmed) throw Error('须明确确认去敏与本项目复用权利。');
  const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(JSON.stringify(sorted(evidence))));
  return { schemaVersion: 1, operationId, digest: Array.from(new Uint8Array(digest), byte => byte.toString(16).padStart(2, '0')).join('') };
}

/** A local case contributes only a proposed reference. The server resolves the
 * actual original evaluation again; its local digest is never source authority. */
export async function methodLearningEvidenceFromCase(raw: string, actorId: string, projectId: string, current?: MethodLearningEvidence): Promise<MethodLearningEvidence> {
  uuid.parse(actorId); uuid.parse(projectId);
  if (raw.length > 1024 * 1024) throw Error('候选元数据超过1MiB，未截断或选入。');
  const candidate = await parseTeamFixedCase(JSON.parse(raw));
  if (candidate.scope.projectId !== projectId) throw Error('学习来源须是本工程的原作者评价，不能改绑其他工程。');
  const old = current ? methodLearningEvidenceSchema.parse(current) : undefined;
  if (old && (old.authorId !== actorId || old.projectId !== projectId || old.branchId !== candidate.scope.branchId)) throw Error('不能混入其他作者、工程或分支的原评价。');
  const source = methodLearningSourcePinSchema.parse({ evaluationId: candidate.origin.evaluationCommandId, taskId: candidate.origin.taskId, generation: candidate.origin.generation, runId: candidate.origin.runId, definitionRef: candidate.origin.definitionRef, inputDigest: candidate.origin.inputDigest, sourceDigest: candidate.origin.sourceDigest, ...(candidate.scope.artifactId ? { artifactId: candidate.scope.artifactId } : {}) });
  if (old?.sources.some(item => item.evaluationId === source.evaluationId)) throw Error('此原评价已选入；需要变更时请先明确移除原来源。');
  return methodLearningEvidenceSchema.parse({ schemaVersion: 1, scope: 'original_author_project', authorId: actorId, projectId, branchId: candidate.scope.branchId, sources: [...(old?.sources ?? []), source], deidentifiedConfirmed: false, reuseRightsConfirmed: false });
}

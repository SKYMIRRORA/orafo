import { z } from 'zod';
import type { Http } from './http';
import type { DramaScope } from './drama-production';
import { captureSessionOperation, sessionOperationHttp } from './session-operation';

const id = z.string().uuid(), generation = z.number().int().positive(), state = z.string().min(1).max(120);
const review = z.object({ artifactId: id, taskId: id, generation, runId: id, taskType: state, runState: state.nullable(), contractPassed: z.boolean(), openFindingIds: z.array(id), closedFindingIds: z.array(id) }).strict();
const artifact = z.object({ artifactId: id, contractPassed: z.boolean(), disposition: state, reviews: z.array(review), adoptions: z.array(z.object({ commandId: id, kind: z.enum(['script','shots']), state: z.enum(['applied','pending']) }).strict()), consumers: z.array(z.object({ taskId: id, generation, kind: z.enum(['context_accepted','read']), receiptId: z.string().min(1).max(500) }).strict()) }).strict();
const task = z.object({ taskId: id, generation, runId: id, taskType: state, taskState: state, runState: state.nullable(), artifacts: z.array(artifact), gaps: z.array(z.enum(['run_not_recorded','run_not_succeeded','artifact_not_recorded','artifact_contract_not_passed','independent_review_not_recorded','review_has_open_findings','review_run_not_succeeded','review_contract_not_passed','review_eligibility_not_checked','adoption_not_recorded','downstream_read_not_recorded','specialty_independent_review_not_recorded'])) }).strict();
const report = z.object({ schemaVersion: z.literal(1), planId: id, planRevision: z.number().int().positive().safe(), coverage: z.literal('current_generations'), tasks: z.array(task).max(16) }).strict();
export type DramaCompletion = z.infer<typeof report>;
export function parseDramaCompletion(value: unknown, planId: string): DramaCompletion {
  const parsed = report.parse(value);
  if (parsed.planId !== planId || new Set(parsed.tasks.map(t => t.taskId)).size !== parsed.tasks.length) throw new Error('完成证据与所选原计划不符，请重新读取。');
  const artifacts = parsed.tasks.flatMap(t => t.artifacts.map(a => a.artifactId));
  if (new Set(artifacts).size !== artifacts.length) throw new Error('原产物身份重复，完成证据暂不能核对。');
  return parsed;
}
export async function readDramaCompletion(scope: DramaScope, planId: string, http?: Pick<Http,'request'>): Promise<DramaCompletion> {
  id.parse(planId);
  const current = captureSessionOperation({ workspaceId: scope.workspaceId, userId: scope.userId }, !http);
  const client = http ?? sessionOperationHttp({ workspaceId: scope.workspaceId, userId: scope.userId }, () => current);
  current();
  const raw = await client.request('GET', `/runtime/drama-agents/v1/plans/${encodeURIComponent(planId)}/completion`);
  current();
  return parseDramaCompletion(raw, planId);
}

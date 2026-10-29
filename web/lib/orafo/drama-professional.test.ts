import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { DramaProfessionalAdoptEvidenceNote, DramaProfessionalWritingPreview } from '@/components/canvas/drama-professional-writing';
import { DramaProductionClient, dramaLimits, type DramaArtifact, type DramaPlan, type DramaPrepared, type DramaScope } from './drama-production';
import { parseProfessionalWritingArtifact, professionalArtifactCurrent, professionalReviewChoices, professionalWritingAdoptEvidenceWarning, professionalWritingInputReadGuidance, professionalWritingPrepareNote, professionalWritingRequiredSources, professionalWritingRequiresInputRead, professionalWritingResultCitesSources, professionalWritingResultEvidenceNote, DRAMA_PROFESSIONAL_CANDIDATE_SOURCE_REF, DRAMA_PROFESSIONAL_INPUT_READ, DRAMA_PROFESSIONAL_SOURCE_REF, type WritingPlanContext } from './drama-professional';
import { parseDramaEditorDraft } from './drama-editor-draft';
import { ids, snapshotFixture } from './fixtures';
import { OrafoApiError } from './http';
import { professionalResponseFixture } from './professional-response.fixture';

const id = (n: number) => `b3020000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const digest = 'a'.repeat(64);
const scope: DramaScope = { workspaceId: id(1), userId: id(2), projectId: ids.project, branchId: ids.branch, targetId: ids.story };
function fixture() {
  const evidence = { sourceRefIds: ['professional-source'], readReceiptIds: ['actual-read-1'] };
  const writerReport = { schemaVersion: 1, taskType: 'professional.episode_writer', inputDigest: digest, unresolved: ['一项原文待作者核对'], payload: { kind: 'professional_episode_writing_plan', summary: '方案摘要<script>不执行</script>', evidence, limitations: ['原文之外的意图不能推定'], episodeObjective: '保留原稿目标', sceneBeats: [{ scene: '门前', goal: '核对钥匙', turn: '用可见刻痕推进' }], dialogueNotes: [{ speaker: '周', intent: '确认钥匙来源', suggestedLine: '这道刻痕是怎么来的？' }] } };
  const reviewReport = { schemaVersion: 1, taskType: 'professional.script_reviewer', inputDigest: digest, unresolved: [], payload: { kind: 'professional_script_review', summary: '完整复验报告', evidence: { sourceRefIds: ['professional-source', 'candidate-source'], readReceiptIds: ['actual-read-2', 'actual-read-3'] }, limitations: [], reviewCriteria: ['对白动机'], findings: [], recheckPlan: ['核对全部原问题'], candidateReview: { schemaVersion: 1, reviewerTaskType: 'professional.script_reviewer', subjectTaskType: 'professional.episode_writer', reviewedRefId: 'candidate-source', resolutions: [{ findingId: id(30), path: '/dialogueNotes/0/suggestedLine', outcome: 'supported', evidence: '当前对白已有可见线索依据' }] } } };
  const task = { id: id(4), generation: 2, revision: 3, runId: id(5), state: 'delivered', spec: { localId: 'writer', roleId: 'episode_writer', targetObjectId: ids.story, goal: '形成专业方案', dependsOn: [] }, frozen: { objectId: ids.story, objectRevision: 1 } };
  const reviewer = { ...task, id: id(6), generation: 1, runId: id(7), spec: { ...task.spec, localId: 'reviewer', roleId: 'script_reviewer', dependsOn: [task.spec.localId] } };
  const artifact = { id: id(8), taskId: task.id, generation: task.generation, runId: task.runId, kind: 'drama.role.result', contractPassed: true, disposition: 'delivered', sourceRevision: 1, report: writerReport };
  const reviewArtifact = { ...artifact, id: id(9), taskId: reviewer.id, generation: reviewer.generation, runId: reviewer.runId, report: reviewReport };
  const plan = { id: id(3), revision: 9, scope: { ...scope, actorId: scope.userId }, domainProfile: { kind: 'drama-agents-v1' }, tasks: [task, reviewer], artifacts: [artifact, reviewArtifact], spec: { goal: '原专业计划', tasks: [task.spec, reviewer.spec] }, handoffs: [], inputs: [] } as unknown as DramaPlan;
  return { plan, artifact: artifact as unknown as DramaArtifact, reviewArtifact: reviewArtifact as unknown as DramaArtifact, context: { schemaVersion: 1, artifactId: artifact.id, reviewArtifactId: reviewArtifact.id } as WritingPlanContext };
}
function clientFixture() {
  const f = fixture(), storage = new Map<string, string>(), requests: { method: string; path: string; body?: Record<string, unknown> }[] = [];
  const basis = snapshotFixture();
  const policy = { projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId, taskType: 'episode.revise', roleId: 'episode_writer', roleRevision: 1, available: true, policyDigest: digest, definitionSource: 'legacy_builtin', limits: { ...dramaLimits, maxModelSteps: 6 } };
  let prepared: unknown, lostAck = false, badSelector = false, restrictedCode: string | null = null, inheritedPin = false, serverRestrictedCount = 0;
  const http = { async request<T>(method: string, path: string, body?: unknown): Promise<T> {
    const value = body as Record<string, unknown> | undefined;
    requests.push({ method, path, body: value });
    if (path.startsWith('/runtime/plans?')) return { plans: restrictedCode ? [f.plan, { ...f.plan, id: id(99) }] : [f.plan], restrictedProfessionalPlans: serverRestrictedCount } as T;
    if (path === `/runtime/drama-agents/v1/plans/${f.plan.id}`) return f.plan as T;
    if (path === `/runtime/drama-agents/v1/plans/${id(99)}`) throw new OrafoApiError(restrictedCode === 'database_unavailable' ? 503 : 403, { code: restrictedCode!, message: '原专业计划需开发者' });
    if (path.includes('/prepare-policy?')) return { ...policy, taskType: new URL('http://local' + path).searchParams.get('taskType') } as T;
    if (path.includes('/prepares/')) return prepared as T;
    if (path.endsWith('/plans/prepare')) {
      if (badSelector) throw new OrafoApiError(409, { code: 'DRAMA_WRITING_PLAN_STALE', message: '原专业方案代次已变化' });
      prepared = { commandId: value!.commandId, inputDigest: digest, roleId: 'episode_writer', configurationId: 'fixture-only', request: value, preparationPolicy: policy, resources: [], frozen: { objectId: scope.targetId, objectRevision: value!.expectedObjectRevision }, ...(inheritedPin ? { writingPlan: { ...f.context, writer: { taskId: f.artifact.taskId }, reviewer: { taskId: f.reviewArtifact.taskId } } } : {}) };
      if (lostAck) throw new Error('response lost');
      return prepared as T;
    }
    if (path.endsWith('/plans')) return { commandId: value!.commandId, planId: f.plan.id, taskId: id(20), generation: 1, runId: id(21), inputDigest: digest } as T;
    if (path.endsWith('/handoffs')) return { offerId: id(value!.artifactId === f.artifact.id ? 40 : 41), action: value!.action, artifactId: value!.artifactId, recipientTaskId: value!.recipientTaskId, recipientGeneration: value!.recipientGeneration, inputDigest: digest, purpose: value!.purpose, validationPassed: value!.action !== 'offer' } as T;
    throw new Error(`Unhandled ${method} ${path}`);
  } };
  const deps = { http, storage: { getItem: (key: string) => storage.get(key) ?? null, setItem: (key: string, value: string) => { storage.set(key, value); } } };
  return { ...f, basis, requests, deps, client: new DramaProductionClient(scope, deps), loseAck: () => { lostAck = true; }, rejectStale: () => { badSelector = true; }, restrictOld: (code: string) => { restrictedCode = code; }, inheritPin: () => { inheritedPin = true; }, serverRestricted: (count: number) => { serverRestrictedCount = count; } };
}

describe('professional writing workflow boundaries', () => {
  it('consumes an actual synthetic PG response with delivered current tasks and localId dependencies', () => {
    const plan = professionalResponseFixture();
    const task = plan.tasks!.find(row => row.spec.roleId === 'episode_writer')!;
    const current = plan.artifacts!.find(row => row.taskId === task.id && row.generation === task.generation)!;
    const read = parseProfessionalWritingArtifact(plan, current.id);
    expect(professionalArtifactCurrent(plan, read)).toBe(true);
    const choices = professionalReviewChoices(plan, task.id);
    expect(choices).toHaveLength(1); expect(choices[0].report.taskType).toBe('professional.script_reviewer');
    const html = renderToStaticMarkup(createElement(DramaProfessionalWritingPreview, { read }));
    for (const value of ['雨夜门廊', '看到钥匙上与门锁相同的刻痕', '告诉我是谁交给你的', 'professional-previous']) expect(html).toContain(value);
    expect(task.state).toBe('delivered'); expect(plan.tasks!.find(row => row.id === choices[0].artifact.taskId)!.spec.dependsOn).toContain(task.spec.localId);
    expect(task.spec.localId).not.toBe(task.id);
  });
  it('renders every typed plan field, evidence and unresolved issue safely', () => {
    const f = fixture(), read = parseProfessionalWritingArtifact(f.plan, f.artifact.id);
    const html = renderToStaticMarkup(createElement(DramaProfessionalWritingPreview, { read }));
    for (const value of ['保留原稿目标', '核对钥匙', '可见刻痕', '确认钥匙来源', '这道刻痕', 'actual-read-1', '原文之外', '一项原文待作者核对', '&lt;script&gt;', '来源读取软校验', 'professional-source', 'drama.professional.input.read']) expect(html).toContain(value);
    expect(html).not.toContain('<script>'); expect(html).not.toContain('已人工采用');
  });

  it('soft-checks professional writing and review results for required sources', () => {
    const f = fixture();
    const writer = parseProfessionalWritingArtifact(f.plan, f.artifact.id);
    const review = parseProfessionalWritingArtifact(f.plan, f.reviewArtifact.id);
    expect(professionalWritingRequiredSources('professional.episode_writer')).toEqual([DRAMA_PROFESSIONAL_SOURCE_REF]);
    expect(professionalWritingRequiredSources('professional.script_reviewer')).toEqual([DRAMA_PROFESSIONAL_SOURCE_REF, 'candidate-source']);
    expect(professionalWritingResultCitesSources(writer)).toBe(true);
    expect(professionalWritingResultCitesSources(review)).toBe(true);
    expect(professionalWritingResultEvidenceNote(writer, true)).toContain(DRAMA_PROFESSIONAL_INPUT_READ);
    const missingWriter = {
      ...writer,
      report: {
        ...writer.report,
        payload: { ...writer.report.payload, evidence: { sourceRefIds: [], readReceiptIds: [] } },
      },
    };
    expect(professionalWritingResultCitesSources(missingWriter as typeof writer)).toBe(false);
    const note = professionalWritingResultEvidenceNote(missingWriter as typeof writer, false);
    expect(note).toContain('未同时引用');
    expect(note).toContain('不是已读');
    expect(note).toContain('不扩媒体');
    const missingReview = {
      ...review,
      report: {
        ...review.report,
        payload: {
          ...review.report.payload,
          evidence: { sourceRefIds: [DRAMA_PROFESSIONAL_SOURCE_REF], readReceiptIds: ['only-one'] },
        },
      },
    };
    expect(professionalWritingResultCitesSources(missingReview as typeof review)).toBe(false);
    const missingHtml = renderToStaticMarkup(createElement(DramaProfessionalWritingPreview, { read: missingWriter as typeof writer }));
    expect(missingHtml).toContain('professional-read-evidence');
    expect(missingHtml).toContain('未同时引用');
  });

  it('reminds before selecting into manuscript revise when soft-check failed without blocking', () => {
    expect(professionalWritingAdoptEvidenceWarning(true)).toBeNull();
    const warn = professionalWritingAdoptEvidenceWarning(false);
    expect(warn).toContain('选入前提示');
    expect(warn).toContain('不是服务端门禁');
    expect(warn).toContain(DRAMA_PROFESSIONAL_INPUT_READ);
    expect(warn).toContain('不扩媒体');
    const missing = renderToStaticMarkup(createElement(DramaProfessionalAdoptEvidenceNote, { cites: false }));
    expect(missing).toContain('professional-adopt-evidence-warning');
    expect(missing).toContain('选入前提示');
    const ok = renderToStaticMarkup(createElement(DramaProfessionalAdoptEvidenceNote, { cites: true }));
    expect(ok).toBe('');
  });
  it('renders original field pointers and genuine nonpass resolution outcomes', () => {
    const f = fixture();
    const report = f.reviewArtifact.report as Record<string, unknown>, payload = report.payload as { candidateReview: { resolutions: { outcome: string }[] } };
    payload.candidateReview.resolutions[0].outcome = 'needs_revision';
    const html = renderToStaticMarkup(createElement(DramaProfessionalWritingPreview, { read: parseProfessionalWritingArtifact(f.plan, f.reviewArtifact.id) }));
    expect(html).toContain('仍需修订'); expect(html).toContain('/dialogueNotes/0/suggestedLine'); expect(html).toContain('原问题'); expect(html).not.toContain('可提交人工采用');
  });
  it('does not treat a historical successful report as a current candidate', () => {
    const f = fixture(); f.plan.tasks![0].generation++;
    const read = parseProfessionalWritingArtifact(f.plan, f.artifact.id);
    expect(professionalArtifactCurrent(f.plan, read)).toBe(false);
  });
  it.each(['delivered', 'accepted', 'running', 'succeeded'])('uses actual ProductionTask state %s rather than Run success', state => {
    const f = fixture(); f.plan.tasks![0].state = state;
    expect(professionalArtifactCurrent(f.plan, parseProfessionalWritingArtifact(f.plan, f.artifact.id))).toBe(['delivered', 'accepted'].includes(state));
  });
  it.each(['memoryPayloadDeleted', 'knowledgePayloadDeleted', 'memoryInvalidated', 'knowledgeInvalidated', 'knowledgeSourceUnavailable'])('rejects invalidated report %s', flag => {
    const f = fixture(); f.artifact.report![flag] = true;
    expect(() => parseProfessionalWritingArtifact(f.plan, f.artifact.id)).toThrow('失效');
  });
  it('requires exact registered contract, real evidence and dependent review candidates', () => {
    const f = fixture(); expect(professionalReviewChoices(f.plan, f.artifact.taskId)).toHaveLength(1);
    expect(professionalReviewChoices(f.plan, id(100))).toEqual([]);
    f.artifact.report!.taskType = 'professional.arbitrary';
    expect(() => parseProfessionalWritingArtifact(f.plan, f.artifact.id)).toThrow('合同');
  });
  it('persists only the two professional task drafts and never restores approval', () => {
    expect(parseDramaEditorDraft({ taskType: 'professional.episode_writer', instruction: ' 保留原要求\n' })).toEqual({ taskType: 'professional.episode_writer', instruction: ' 保留原要求\n' });
    expect(parseDramaEditorDraft({ taskType: 'professional.arbitrary', instruction: 'x' })).toBeNull();
  });
  it('loads the ordinary plan beside a restricted old professional plan and reports the gap', async () => {
    const f = clientFixture(); f.restrictOld('DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED');
    expect(await f.client.list()).toEqual([f.plan]); expect(f.client.restrictedProfessionalPlansCount).toBe(1);
    expect(f.requests.every(request => request.method === 'GET')).toBe(true);
  });
  it('includes the server restricted count without needing protected plan summaries', async () => {
    const f = clientFixture(); f.serverRestricted(2);
    expect(await f.client.list()).toEqual([f.plan]); expect(f.client.restrictedProfessionalPlansCount).toBe(2);
    expect(f.requests).toHaveLength(2);
  });
  it.each(['AUTH_REVOKED', 'forbidden', 'database_unavailable'])('does not hide global permission or storage failure %s as a restricted historical plan', async code => {
    const f = clientFixture(); f.restrictOld(code); await expect(f.client.list()).rejects.toBeInstanceOf(OrafoApiError);
    expect(f.client.restrictedProfessionalPlansCount).toBe(0);
  });
  it('stores exact bridge identities before POST and keeps independent explicit budget', async () => {
    const f = clientFixture();
    const prepared = await f.client.prepare({ taskType: 'episode.revise', goal: '据已审方案修订原稿', basis: f.basis, plan: f.plan, writingPlanContext: f.context });
    const writes = f.requests.filter(request => request.method === 'POST');
    expect(writes).toHaveLength(1); expect(writes[0].body?.writingPlanContext).toEqual(f.context); expect(writes[0].body?.candidateArtifactId).toBeUndefined();
    expect(prepared.request.budget.maxSteps).toBe(6); expect(f.client.operations()[0].request.writingPlanContext).toEqual(f.context);
  });
  it.each([false, true])('preserves original native rework budget unless its server receipt inherits a bridge: %s', async inherited => {
    const f = clientFixture();
    if (inherited) f.inheritPin();
    const task = { ...f.plan.tasks![0], id: id(20), generation: 1, runId: id(21), spec: { ...f.plan.tasks![0].spec, recipe: 'provider.text', localId: 'native-writer' } };
    f.plan.tasks!.push(task);
    const receipt = { id: id(60), targetTaskId: task.id, generation: 1, inputDigest: digest, targetTaskType: 'episode.revise', findingIds: [id(61)], retainTaskIds: [], invalidateTaskIds: [], requiresAdmission: true, reason: '沿原正文问题返工', ...(inherited ? { writingPlan: f.context } : {}) };
    const prepared = await f.client.prepare({ taskType: 'episode.revise', goal: '只返工原正文问题', basis: f.basis, plan: f.plan, rework: { task, receipt } });
    expect(prepared.request.budget.maxSteps).toBe(inherited ? 6 : 3); expect(prepared.request.writingPlanContext).toBeUndefined();
    const operation = f.client.operations()[0];
    expect(operation.receipt?.writingPlanContext).toEqual(inherited ? f.context : undefined);
    expect(JSON.stringify(operation.receipt ?? {})).not.toContain('payload');
    const recovered = new DramaProductionClient(scope, f.deps);
    expect((await recovered.recover(operation)).prepared?.request.budget.maxSteps).toBe(inherited ? 6 : 3);
    expect(f.requests.filter(request => request.method === 'POST')).toHaveLength(1);
  });
  it('keeps a lost prepare ACK under the original identity and only GET recovers it', async () => {
    const f = clientFixture(); f.loseAck();
    const input = { taskType: 'episode.revise' as const, goal: '据已审方案修订原稿', basis: f.basis, plan: f.plan, writingPlanContext: f.context };
    await expect(f.client.prepare(input)).rejects.toThrow('原操作');
    const original = f.client.operations()[0]; expect(original.state).toBe('pending');
    const recovered = new DramaProductionClient(scope, f.deps);
    await expect(recovered.prepare(input)).rejects.toThrow('原操作');
    const result = await recovered.recover(original); expect(result.prepared?.request.writingPlanContext).toEqual(f.context);
    expect(f.requests.filter(request => request.method === 'POST')).toHaveLength(1); expect(f.requests.at(-1)?.method).toBe('GET');
  });
  it('stops a stale server refusal and does not admit, dispatch or adopt', async () => {
    const f = clientFixture(); f.rejectStale();
    await expect(f.client.prepare({ taskType: 'episode.revise', goal: '修稿', basis: f.basis, plan: f.plan, writingPlanContext: f.context })).rejects.toThrow('代次已变化');
    expect(f.client.operations()[0].state).toBe('rejected'); expect(f.requests.filter(request => request.method === 'POST')).toHaveLength(1);
  });
  it('signs each immutable bridge artifact separately and reuses original handoff receipts', async () => {
    const f = clientFixture();
    const prepared: DramaPrepared = await f.client.prepare({ taskType: 'episode.revise', goal: '修稿', basis: f.basis, plan: f.plan, writingPlanContext: f.context });
    await f.client.admit(prepared);
    f.plan.tasks!.push({ ...f.plan.tasks![0], id: id(20), generation: 1, runId: id(21), state: 'queued' });
    const writer = f.client.pendingHandoff(f.plan)!;
    expect(writer.artifact.id).toBe(f.artifact.id); expect(writer.purpose).toBe('reviewed_writing_plan_v1');
    await f.client.handoff(f.plan, writer.artifact, writer.recipient, writer.inputDigest, writer.purpose);
    const review = f.client.pendingHandoff(f.plan)!; expect(review.artifact.id).toBe(f.reviewArtifact.id);
    await f.client.handoff(f.plan, review.artifact, review.recipient, review.inputDigest, review.purpose);
    expect(f.client.pendingHandoff(f.plan)).toBeNull();
    const count = f.requests.length;
    await f.client.handoff(f.plan, review.artifact, review.recipient, review.inputDigest, review.purpose);
    expect(f.requests).toHaveLength(count);
    const handoffs = f.requests.filter(request => request.path.endsWith('/handoffs'));
    expect(handoffs).toHaveLength(6); expect(handoffs.every(request => request.body?.purpose === 'reviewed_writing_plan_v1')).toBe(true);
  });

  it('guides professional prepare that freeze is not yet an input read', () => {
    expect(professionalWritingPrepareNote('professional.episode_writer')).toContain(DRAMA_PROFESSIONAL_SOURCE_REF);
    expect(professionalWritingPrepareNote('professional.episode_writer')).toContain(DRAMA_PROFESSIONAL_INPUT_READ);
    expect(professionalWritingPrepareNote('professional.episode_writer')).toContain('不等于实际读取');
    expect(professionalWritingPrepareNote('professional.script_reviewer')).toContain(DRAMA_PROFESSIONAL_CANDIDATE_SOURCE_REF);
    expect(professionalWritingInputReadGuidance('professional.episode_writer')).toContain(DRAMA_PROFESSIONAL_INPUT_READ);
    expect(professionalWritingInputReadGuidance('professional.script_reviewer')).toContain(DRAMA_PROFESSIONAL_CANDIDATE_SOURCE_REF);
    expect(professionalWritingRequiresInputRead({ request: { taskType: 'professional.episode_writer' } })).toBe(true);
    expect(professionalWritingRequiresInputRead({ request: { taskType: 'shot.plan' } })).toBe(false);
  });

});

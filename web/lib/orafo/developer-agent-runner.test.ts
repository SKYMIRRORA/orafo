import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AGENT_RUN_BASE, agentRunContextScope, agentExecutionBounds, DeveloperAgentRunClient, professionalTextBudget, professionalTextLimits, type AgentRunPolicy, type AgentRunScope, type AgentRunReviewSource } from './developer-agent-runner';
import { OrafoApiError } from './http';
import type { Snapshot } from './types';
import { projectMemoryGoalKey } from './drama-project-memory';
import { projectKnowledgeGoalKey } from './drama-project-knowledge';

const id = (n: number) => `00000000-0000-4000-8000-${n.toString().padStart(12, '0')}`;
const scope: AgentRunScope = { userId: id(1), workspaceId: id(2), projectId: id(3), branchId: id(4), targetId: id(5), personaId: 'producer' };
const ref = { kind: 'definition', id: 'producer', revision: 2, digest: 'a'.repeat(64) };
const policy = () => ({ projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId, taskType: 'professional.producer', roleId: 'producer', roleRevision: 1, available: true, policyDigest: 'b'.repeat(64), definitionSource: 'creative_team', definitionRef: ref, limits: { ...professionalTextLimits }, model: 'actual-text-model' });
const basis = () => ({ project: { id: scope.projectId, branchId: scope.branchId }, entities: [{ id: scope.targetId, revision: 7, title: '实际来源', type: 'script', content: '原文资料' }] }) as Snapshot;
function prepared(request: Record<string, unknown>) { return { commandId: request.commandId, request, roleId: scope.personaId, inputDigest: 'c'.repeat(64), configurationId: 'original-text-config', preparationPolicy: policy(), frozen: { objectId: scope.targetId, objectRevision: 7, title: '实际来源', type: 'script', content: '原文资料', properties: {} }, resources: [{ inputRefId: 'professional-source', id: scope.targetId, kind: 'entity', revision: 7, digest: 'd'.repeat(64), data: { content: '原文资料' } }] }; }
function admission(request: Record<string, unknown>) { return { commandId: request.commandId, planId: request.commandId, taskId: id(11), generation: 1, runId: id(12), inputDigest: request.expectedInputDigest }; }
let memory: Map<string, string>, current: AgentRunScope | null;
const storage = { getItem: (key: string) => memory.get(key) ?? null, setItem: (key: string, value: string) => { memory.set(key, value); } };
const deferred = <T>() => { let resolve!: (value: T) => void; const promise = new Promise<T>(done => { resolve = done; }); return { promise, resolve }; };
beforeEach(() => { memory = new Map(); current = { ...scope }; });

const memorySelection = () => ({ schemaVersion: 1 as const, pin: { id: id(31), digest: 'e'.repeat(64) }, scopeDigest: 'f'.repeat(64), entries: [{ memoryId: id(32), revision: 2, valueSHA256: '1'.repeat(64) }], inherited: false });
const knowledgeSelection = () => ({ schemaVersion: 1 as const, pin: { id: id(33), digest: '2'.repeat(64) }, entries: [{ knowledgeId: id(34), revision: 3, documentDigest: '3'.repeat(64), permissionRevision: 1, permissionDigest: '4'.repeat(64) }], inherited: false });
const selectedContext = () => ({ memory: { key: projectMemoryGoalKey('professional.producer', '要求'), selection: memorySelection() }, knowledge: { key: projectKnowledgeGoalKey('professional.producer', '要求'), selection: knowledgeSelection() } });
const contextPolicy = () => ({ ...policy(), memoryPolicy: { mode: 'confirmed_project', maxEntries: 20, maxCharacters: 8000 }, knowledgePolicy: { mode: 'confirmed_workspace', maxEntries: 3, maxCharacters: 12000 } });
function contextPrepared(body: Record<string, unknown>) { return { ...prepared(body), preparationPolicy: contextPolicy(), memorySelections: [memorySelection()], knowledgeSelections: [knowledgeSelection()] }; }

describe('professional text fixed context selections', () => {
  it('maps a professional scope into the exact five UUID context fields', () => { expect(Object.keys(agentRunContextScope(scope)).sort()).toEqual(['branchId', 'projectId', 'targetId', 'userId', 'workspaceId']); expect(agentRunContextScope(scope)).not.toHaveProperty('personaId'); });
  it('sends only the two confirmed pins and verifies the public direct selections without depending on JSON key order', async () => {
    const request = vi.fn(async (method: string, path: string, body?: unknown) => {
      if (path.includes('/prepare-policy')) return contextPolicy();
      const raw = contextPrepared(body as Record<string, unknown>);
      return { ...raw, request: { ...raw.request, memoryRetrieval: { digest: memorySelection().pin.digest, id: memorySelection().pin.id }, knowledgePreview: { digest: knowledgeSelection().pin.digest, id: knowledgeSelection().pin.id } } };
    });
    const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
    const result = await client.prepare(basis(), '要求', ref, selectedContext());
    expect(result.memorySelections?.[0].pin).toEqual(memorySelection().pin); expect(result.knowledgeSelections?.[0].pin).toEqual(knowledgeSelection().pin);
    expect(request.mock.calls[1][2]).toMatchObject({ memoryRetrieval: memorySelection().pin, knowledgePreview: knowledgeSelection().pin });
    expect(Object.keys(request.mock.calls[1][2] as object)).not.toContain('memorySelections');
    const journal = [...memory.values()].join(''); expect(journal).not.toContain('frozen'); expect(journal).not.toContain('原文资料'); expect(journal).not.toContain('permissionBasis');
  });
  it('keeps lost double-pin preparation on the original journal and recovers only that GET', async () => {
    let original: Record<string, unknown>;
    const request = vi.fn(async (method: string, path: string, body?: unknown) => { if (path.includes('/prepare-policy')) return contextPolicy(); if (method === 'POST') { original = body as Record<string, unknown>; throw new OrafoApiError(0, { code: 'network', message: 'lost' }); } return contextPrepared(original!); });
    const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
    await expect(client.prepare(basis(), '要求', ref, selectedContext())).rejects.toThrow('原操作'); const operation = client.operations()[0];
    expect(operation.request.memoryRetrieval).toEqual(memorySelection().pin); expect(operation.request.knowledgePreview).toEqual(knowledgeSelection().pin);
    const restored = await client.recover(operation); expect(restored.prepared?.commandId).toBe(operation.id);
    expect(request.mock.calls.filter(row => row[0] === 'POST')).toHaveLength(1); expect(request.mock.calls.at(-1)?.[1]).toContain(`/prepares/${operation.id}?`);
  });
  it.each(['changed-goal', 'disabled-policy', 'inherited-selection', 'unknown-task-body', 'private-body'])('refuses stale or invalid direct selection before a new POST: %s', async variant => {
    const context = selectedContext(); let currentPolicy: unknown = contextPolicy();
    if (variant === 'changed-goal') context.memory.key = projectMemoryGoalKey('professional.producer', '另一要求');
    if (variant === 'disabled-policy') currentPolicy = policy();
    if (variant === 'inherited-selection') context.knowledge.selection.inherited = true;
    if (variant === 'unknown-task-body') context.knowledge.key = projectKnowledgeGoalKey('professional.fake', '要求');
    if (variant === 'private-body') Object.assign(context.memory.selection, { value: 'PRIVATE_CANARY_MUST_NOT_PERSIST' });
    const request = vi.fn(async () => currentPolicy);
    const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
    await expect(client.prepare(basis(), '要求', ref, context)).rejects.toThrow(); expect(request).toHaveBeenCalledTimes(1); expect(client.operations()).toEqual([]); expect([...memory.values()].join('')).not.toContain('PRIVATE_CANARY');
  });
  it('does not accept a missing, replaced or inherited public pin as the confirmed direct group', async () => {
    for (const change of [(raw: ReturnType<typeof contextPrepared>) => { raw.memorySelections = []; }, (raw: ReturnType<typeof contextPrepared>) => { raw.knowledgeSelections[0].pin.digest = '9'.repeat(64); }, (raw: ReturnType<typeof contextPrepared>) => { raw.knowledgeSelections[0].inherited = true; }]) {
      memory.clear(); const request = vi.fn(async (method: string, path: string, body?: unknown) => { if (path.includes('/prepare-policy')) return contextPolicy(); const raw = contextPrepared(body as Record<string, unknown>); change(raw); return raw; });
      const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
      await expect(client.prepare(basis(), '要求', ref, selectedContext())).rejects.toThrow('原操作'); expect(client.operations()[0].state).toBe('unknown');
    }
  });
  it('keeps invalidated history readable but blocks a new admission', async () => {
    const request = vi.fn(async (method: string, path: string, body?: unknown) => path.includes('/prepare-policy') ? contextPolicy() : { ...contextPrepared(body as Record<string, unknown>), knowledgeInvalidated: true });
    const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
    const original = await client.prepare(basis(), '要求', ref, selectedContext()); await expect(client.admit(original)).rejects.toThrow('失效'); expect(request.mock.calls.filter(row => row[0] === 'POST')).toHaveLength(1);
  });
});

describe('same-author professional writer to independent reviewer', () => {
  const reviewerScope = { ...scope, personaId: 'script_reviewer' };
  const reviewerRef = { ...ref, id: 'script_reviewer' };
  const reviewSource = (): AgentRunReviewSource => ({ projectId: scope.projectId, branchId: scope.branchId, targetId: scope.targetId, planId: id(60), artifactId: id(63), producerTaskId: id(61), producerGeneration: 1, producerRunId: id(62), inputDigest: '8'.repeat(64) });
  const reviewerPolicy = () => ({ ...policy(), taskType: 'professional.script_reviewer', roleId: 'script_reviewer', definitionRef: reviewerRef });
  const plan = () => ({ id: id(60), revision: 7, scope: { workspaceId: scope.workspaceId, actorId: scope.userId, projectId: scope.projectId, branchId: scope.branchId }, domainProfile: { kind: 'drama-agents-v1' }, tasks: [{ id: id(61), revision: 1, generation: 1, runId: id(62), state: 'delivered', spec: { roleId: 'episode_writer', targetObjectId: scope.targetId } }], artifacts: [{ id: id(63), taskId: id(61), generation: 1, runId: id(62), kind: 'drama.role.result', report: { schemaVersion: 1, taskType: 'professional.episode_writer', inputDigest: '8'.repeat(64), payload: { summary: '原候选' }, unresolved: [] }, contractPassed: true, disposition: 'delivered' }] });
  it('prepares against the exact current original candidate and admits into the same plan', async () => {
    current = reviewerScope;
    const request = vi.fn(async (method: string, path: string, body?: unknown) => {
      if (path.includes('/prepare-policy')) return reviewerPolicy();
      if (method === 'GET') return plan();
      if (path.endsWith('/plans/prepare')) return { ...prepared(body as Record<string, unknown>), roleId: 'script_reviewer', preparationPolicy: reviewerPolicy() };
      return { ...admission(body as Record<string, unknown>), planId: id(60) };
    });
    const client = new DeveloperAgentRunClient(reviewerScope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
    const ready = await client.prepare(basis(), '独立审稿', reviewerRef, { reviewSource: reviewSource() });
    expect(ready.request).toMatchObject({ planId: id(60), expectedPlanRevision: 7, candidateArtifactId: id(63), taskType: 'professional.script_reviewer' });
    const accepted = await client.admit(ready); expect(accepted.planId).toBe(id(60)); expect(client.operations().at(-1)?.planId).toBe(id(60));
  });
  it.each(['foreign-actor', 'new-generation', 'wrong-producer-task', 'replaced-artifact'])('refuses stale or unrelated upstream context before prepare POST: %s', async variant => {
    current = reviewerScope; const value = plan();
    if (variant === 'foreign-actor') value.scope.actorId = id(99);
    if (variant === 'new-generation') value.tasks[0].generation = 2;
    if (variant === 'wrong-producer-task') value.artifacts[0].report.taskType = 'professional.producer';
    if (variant === 'replaced-artifact') value.artifacts[0].id = id(99);
    const request = vi.fn(async (_method: string, path: string) => path.includes('/prepare-policy') ? reviewerPolicy() : value);
    const client = new DeveloperAgentRunClient(reviewerScope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
    await expect(client.prepare(basis(), '独立审稿', reviewerRef, { reviewSource: reviewSource() })).rejects.toThrow('核对'); expect(request.mock.calls.every(row => row[0] === 'GET')).toBe(true); expect(client.operations()).toEqual([]);
  });
  it('recovers a lost validate receipt by original GET and only explicitly completes the remaining handoff action', async () => {
    current = reviewerScope; const value = plan(), accepted = { commandId: id(70), planId: id(60), taskId: id(71), generation: 1, runId: id(72), inputDigest: '9'.repeat(64) };
    value.tasks.push({ id: accepted.taskId, revision: 1, generation: 1, runId: accepted.runId, state: 'queued', spec: { roleId: 'script_reviewer', targetObjectId: scope.targetId } });
    let lostValidate: Record<string, unknown> | null = null;
    const receipt = (body: any) => ({ offerId: id(73), action: body.action, artifactId: body.artifactId, recipientTaskId: body.recipientTaskId, recipientGeneration: body.recipientGeneration, inputDigest: body.expectedInputDigest, purpose: 'candidate_for_review', validationPassed: body.action !== 'offer' });
    const request = vi.fn(async (method: string, path: string, body?: any) => {
      if (method === 'GET' && path.includes('/commands/')) return { method: 'handoff', receipt: receipt(lostValidate) };
      if (method === 'GET') return value;
      if (body.action === 'validate') { lostValidate = body; throw new OrafoApiError(0, { code: 'network', message: 'lost validate' }); }
      return receipt(body);
    });
    const client = new DeveloperAgentRunClient(reviewerScope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
    await expect(client.completeReviewHandoff(accepted, reviewSource())).rejects.toThrow('原操作');
    const unresolved = client.handoffOperations(accepted).find(row => row.state === 'pending')!; expect(unresolved.request.action).toBe('validate');
    await client.recoverHandoff(accepted, unresolved); expect(request.mock.calls.at(-1)?.[0]).toBe('GET'); expect(request.mock.calls.at(-1)?.[1]).toContain(unresolved.id);
    await client.completeReviewHandoff(accepted, reviewSource()); expect(request.mock.calls.filter(row => row[0] === 'POST').map(row => row[2].action)).toEqual(['offer', 'validate', 'accept_for_context']);
    expect(client.handoffOperations(accepted).every(row => row.state === 'accepted')).toBe(true);
  });
});

describe('developer professional execution original identity', () => {
  it('caps professional text at three calls, 4000 output tokens and 600 seconds while honoring narrower server policy', () => {
    const high = { ...policy(), limits: { ...professionalTextLimits, outputTokenLimit: 16000, maxModelSteps: 9, deadlineMs: 1200000 } } as AgentRunPolicy;
    expect(agentExecutionBounds(high).budget).toEqual({ maxSteps: 3, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens: 4000, maxDurationSeconds: 600 });
    const narrow = { ...high, limits: { ...high.limits, outputTokenLimit: 2000, maxModelSteps: 2, deadlineMs: 120000 } };
    expect(agentExecutionBounds(narrow).budget).toMatchObject({ maxSteps: 2, maxOutputTokens: 2000, maxDurationSeconds: 120 });
  });
  it('freezes the selected real source and active definition before explicitly admitting one original Run', async () => {
    const request = vi.fn(async (method: string, path: string, body?: unknown) => {
      if (method === 'GET') return policy();
      const original = client.operations().at(-1)!; expect(original.request).toEqual(body); expect(original.state).toBe('pending');
      return path.endsWith('/prepare') ? prepared(body as Record<string, unknown>) : admission(body as Record<string, unknown>);
    });
    const authorize = vi.fn(async () => true);
    const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize, http: { request: request as never }, storage });
    client.saveDraft('按原来源给出制作建议');
    const ready = await client.prepare(basis(), '按原来源给出制作建议', ref);
    expect(request).toHaveBeenCalledTimes(2); expect(ready.request.expectedObjectRevision).toBe(7); expect(ready.preparationPolicy.definitionRef.revision).toBe(2);
    expect(client.operations()[0].receipt).toEqual({ commandId: ready.commandId, inputDigest: ready.inputDigest, roleId: scope.personaId, configurationId: ready.configurationId });
    expect([...memory.values()].join('')).not.toContain('原文资料');
    const result = await client.admit(ready);
    expect(result.runId).toBe(id(12)); expect(authorize).toHaveBeenCalledTimes(2);
    expect(request.mock.calls.filter(row => row[0] === 'POST').map(row => row[1])).toEqual([`${AGENT_RUN_BASE}/plans/prepare`, `${AGENT_RUN_BASE}/plans`]);
    expect(client.operations()[1].request).toMatchObject({ prepareCommandId: ready.commandId, expectedInputDigest: ready.inputDigest, approveTextCalls: professionalTextBudget.maxSteps, approveOutputTokensPerCall: professionalTextBudget.maxOutputTokens });
    expect(client.draft()?.goal).toBe('按原来源给出制作建议');
    await expect(client.admit(ready)).rejects.toThrow('原操作'); expect(request).toHaveBeenCalledTimes(3);
  });
  it('keeps a lost admission unknown, recovers only its original GET, and never creates a replacement Run', async () => {
    let lost = false;
    const request = vi.fn(async (method: string, path: string, body?: unknown): Promise<unknown> => {
      if (path.includes('/prepare-policy')) return policy();
      if (path.endsWith('/prepare')) return prepared(body as Record<string, unknown>);
      if (method === 'POST') { lost = true; throw new OrafoApiError(0, { code: 'network', message: 'lost' }); }
      expect(lost).toBe(true); return { method: 'admit', receipt: admission(client.operations().at(-1)!.request) };
    });
    const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
    const ready = await client.prepare(basis(), '要求', ref);
    await expect(client.admit(ready)).rejects.toThrow('原操作'); const original = client.operations().at(-1)!;
    expect(original.state).toBe('unknown'); await expect(client.admit(ready)).rejects.toThrow('原操作');
    const recovered = await client.recover(original); expect(recovered.admission?.commandId).toBe(original.id);
    expect(request.mock.calls.at(-1)?.slice(0, 2)).toEqual(['GET', `${AGENT_RUN_BASE}/commands/${original.id}?projectId=${scope.projectId}&branchId=${scope.branchId}`]);
    expect(request.mock.calls.filter(row => row[0] === 'POST')).toHaveLength(2);
  });
  it('leaves not-found recovery unknown without submitting a fresh prepare', async () => {
    const request = vi.fn(async (method: string) => { if (method === 'GET') return policy(); throw new OrafoApiError(0, { code: 'network', message: 'lost' }); });
    const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
    await expect(client.prepare(basis(), '要求', ref)).rejects.toThrow();
    const original = client.operations()[0]; request.mockImplementation(async () => { throw new OrafoApiError(404, { code: 'not_found', message: 'not observed' }); });
    await expect(client.recover(original)).rejects.toThrow('原操作'); expect(client.operations()[0].state).toBe('unknown'); expect(request).toHaveBeenCalledTimes(3);
    await expect(client.prepare(basis(), '新要求', ref)).rejects.toThrow('原操作'); expect(request).toHaveBeenCalledTimes(3);
  });
  it.each(['throws', 'drops', 'alters'] as const)('refuses the first POST if journal storage %s the request', async fault => {
    const request = vi.fn(async () => policy());
    const broken = { ...storage, setItem: (key: string, value: string) => { if (fault === 'throws') throw Error('quota'); if (fault === 'alters') storage.setItem(key, value.replace('要求', '篡改')); } };
    const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage: broken });
    await expect(client.prepare(basis(), '要求', ref)).rejects.toThrow('没有发送'); expect(request.mock.calls).toHaveLength(1);
  });
  it('requires fresh developer authorization and preserves the local request on denial', async () => {
    const request = vi.fn(async () => policy());
    const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => false, http: { request: request as never }, storage });
    client.saveDraft('撤权前的完整要求'); await expect(client.prepare(basis(), '撤权前的完整要求', ref)).rejects.toThrow('权限');
    expect(client.draft()?.goal).toBe('撤权前的完整要求'); expect(request).toHaveBeenCalledOnce();
  });
  it('rejects a different active revision, role or target without sending a prepare', async () => {
    for (const patch of [{ definitionRef: { ...ref, revision: 3 } }, { roleId: 'director' }, { targetObjectId: id(50) }]) {
      const request = vi.fn(async () => ({ ...policy(), ...patch }));
      const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
      await expect(client.prepare(basis(), '要求', ref)).rejects.toThrow(); expect(request).toHaveBeenCalledOnce();
    }
  });
  it('does not apply a late response after the current project or identity changes', async () => {
    const reply = deferred<unknown>(); let body: Record<string, unknown> = {};
    const request = vi.fn(async (method: string, _path: string, value?: unknown) => { if (method === 'GET') return policy(); body = value as Record<string, unknown>; return reply.promise; });
    const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
    const work = client.prepare(basis(), '原要求', ref); await vi.waitFor(() => expect(request).toHaveBeenCalledTimes(2));
    current = { ...scope, userId: id(99) }; reply.resolve(prepared(body)); await expect(work).rejects.toThrow('变化');
    current = { ...scope }; expect(client.operations()[0].state).toBe('pending'); expect(request).toHaveBeenCalledTimes(2);
  });
  it('matches full original RoleResult by task, generation, Run and input digest; keeps failed reports distinct', async () => {
    const accepted = { commandId: id(20), planId: id(20), taskId: id(11), generation: 1, runId: id(12), inputDigest: 'c'.repeat(64) };
    const task = { id: accepted.taskId, runId: accepted.runId, generation: 1, state: 'delivered', spec: { roleId: scope.personaId, targetObjectId: scope.targetId } };
    const report = { schemaVersion: 1, taskType: 'professional.producer', inputDigest: accepted.inputDigest, payload: { summary: '完整原专业方案', steps: [{ text: '正文末尾' }] }, unresolved: ['需要人工核对'] };
    let artifact = { id: id(30), taskId: task.id, runId: task.runId, generation: 1, kind: 'drama.role.result', contractPassed: true, disposition: 'delivered', report };
    const request = vi.fn(async (_method: string, path: string) => path.includes('/plans/') ? { id: accepted.planId, scope: { ...scope, actorId: scope.userId }, domainProfile: { kind: 'drama-agents-v1' }, tasks: [task], artifacts: [artifact, { ...artifact, id: id(31), generation: 2 }] } : { id: accepted.runId, state: 'succeeded', scope });
    const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
    const value = await client.execution(accepted); expect(value.results).toEqual([{ artifactId: artifact.id, result: report }]); expect(value.reports).toHaveLength(1);
    artifact = { ...artifact, report: { ...report, inputDigest: 'f'.repeat(64) } }; await expect(client.execution(accepted)).rejects.toThrow('回执');
    artifact = { ...artifact, contractPassed: false, report: { failure: '原结构检查失败' } as never }; const failed = await client.execution(accepted); expect(failed.results).toEqual([]); expect(failed.reports[0].report).toEqual({ failure: '原结构检查失败' });
    expect(request.mock.calls.every(row => row[0] === 'GET')).toBe(true);
  });
  it('does not expose another account draft after identity switching', () => {
    const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, storage });
    client.saveDraft('原账号要求'); current = { ...scope, userId: id(40) };
    expect(() => client.draft()).toThrow('变化');
    const other = new DeveloperAgentRunClient(current, { current: () => current, authorize: async () => true, storage }); expect(other.draft()).toBeNull();
    current = { ...scope }; expect(client.draft()?.goal).toBe('原账号要求');
  });
  it('removes frozen source bodies from an older prepare receipt without losing its request identity', async () => {
    const request = vi.fn(async (method: string, _path: string, body?: unknown) => method === 'GET' ? policy() : prepared(body as Record<string, unknown>));
    const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
    const ready = await client.prepare(basis(), '原要求', ref);
    const [key, raw] = [...memory.entries()].find(([key]) => !key.endsWith(':draft'))!;
    const old = JSON.parse(raw); old.operations[0].receipt = ready; memory.set(key, JSON.stringify(old));
    expect(memory.get(key)).toContain('原文资料');
    expect(client.operations()[0]).toMatchObject({ id: ready.commandId, state: 'accepted', request: { commandId: ready.commandId, goal: '原要求' } });
    expect(memory.get(key)).not.toContain('原文资料');
    expect(request).toHaveBeenCalledTimes(2);
  });
  it('sends pause/cancel inputs with the read plan revision and refuses finished runs (H-04)', async () => {
    const ad = { commandId: id(60), planId: id(60), taskId: id(11), generation: 1, runId: id(12), inputDigest: '5'.repeat(64) };
    const run = (state: string, planRevision = 3) => ({ id: ad.runId, state, scope: { projectId: scope.projectId, branchId: scope.branchId }, planRevision });
    const request = vi.fn(async (method: string, path: string, body?: unknown) => {
      if (method === 'GET' && path === `/runtime/runs/${ad.runId}`) return run('running');
      if (method === 'POST' && path === `/runtime/runs/${ad.runId}/inputs`) return { inputs: [body] };
      return {};
    });
    const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
    await expect(client.control(ad, 'pause')).resolves.toBe(true);
    await expect(client.control(ad, 'cancel')).resolves.toBe(true);
    const posts = request.mock.calls.filter(([method, path]) => method === 'POST' && path.endsWith('/inputs'));
    expect(posts).toHaveLength(2);
    expect(posts[0][2]).toMatchObject({ kind: 'pause', expectedPlanRevision: 3 });
    expect(posts[1][2]).toMatchObject({ kind: 'cancel', expectedPlanRevision: 3 });
    const finished = vi.fn(async (method: string, path: string) => method === 'GET' && path === `/runtime/runs/${ad.runId}` ? run('succeeded') : {});
    const done = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, http: { request: finished as never }, storage });
    await expect(done.control(ad, 'cancel')).resolves.toBe(false);
    expect(finished.mock.calls.every(row => row[0] === 'GET')).toBe(true);
  });
  it('refuses control when planRevision is missing (H-04)', async () => {
    const ad = { commandId: id(60), planId: id(60), taskId: id(11), generation: 1, runId: id(12), inputDigest: '5'.repeat(64) };
    const request = vi.fn(async (_method: string, _path: string) => ({ id: ad.runId, state: 'running', scope: { projectId: scope.projectId, branchId: scope.branchId } }));
    const client = new DeveloperAgentRunClient(scope, { current: () => current, authorize: async () => true, http: { request: request as never }, storage });
    await expect(client.control(ad, 'pause')).rejects.toThrow('回执');
    expect(request.mock.calls.every(row => row[0] === 'GET')).toBe(true);
  });
});

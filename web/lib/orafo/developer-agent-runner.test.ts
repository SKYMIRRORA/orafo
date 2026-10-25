import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AGENT_RUN_BASE, agentExecutionBounds, DeveloperAgentRunClient, professionalTextBudget, professionalTextLimits, type AgentRunPolicy, type AgentRunScope } from './developer-agent-runner';
import { OrafoApiError } from './http';
import type { Snapshot } from './types';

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
});

import { afterEach, describe, expect, it, vi } from 'vitest';
import { z } from 'zod';
import { SpecialtyRunnerClient, type SpecialtyScope, type SpecialtySelection } from './specialty-runner';
import { operationSlotFake } from './browser-operation-slots.test-support';
import { ids, snapshotFixture } from './fixtures';
import { OrafoApiError, type Http } from './http';
import { activateSessionScope, clearSessionScope } from './session-scope';

const id = (n: number) => `bbbbbbbb-bbbb-4bbb-8bbb-${String(n).padStart(12, '0')}`;
const scope: SpecialtyScope = { namespace: `${id(1)}:1:${id(2)}:${id(3)}`, workspaceId: id(2), userId: id(3), projectId: ids.project, branchId: ids.branch, targetId: ids.story, personaId: 'continuity' };
const profile = { kind: 'specialty_profile' as const, id: 'continuity/canon_epistemic' as const, revision: 1, digest: 'a'.repeat(64) };
const selection: SpecialtySelection = { profileRef: profile, canon: { storyPoint: { blockId: id(4), order: 0 }, factIds: [] } };
const hardLimits = { inputTokenLimit: 200000, outputTokenLimit: 4000, maxModelSteps: 3, maxToolCalls: 8, maxContextBytes: 1000000, maxContextItems: 16, maxObservationFrames: 0, maxAudioSeconds: 0, deadlineMs: 600000, maxSchemaRepairRounds: 0, maxSemanticReworkRounds: 1 };
const policy = () => ({ projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId, taskType: 'canon.knowledge.audit', roleId: scope.personaId, available: true, policyDigest: 'b'.repeat(64), definitionSource: 'creative_team', definitionRef: { kind: 'definition', id: 'continuity', revision: 2, digest: 'c'.repeat(64) }, specialtyProfileRef: { ...profile }, limits: { ...hardLimits }, configurationId: 'fixed-configuration' });
function prepared(body: Record<string, unknown>) {
  const { projectId: _, branchId: __, ...original } = body;
  return { commandId: body.commandId, request: original, roleId: scope.personaId, inputDigest: 'd'.repeat(64), configurationId: 'fixed-configuration', approvalRequired: '最多三次文字调用', frozen: { objectId: scope.targetId, objectRevision: 2 }, preparationPolicy: policy(), resources: [{ data: { raw: 'PRIVATE_ORIGINAL_REPORT' } }] };
}
type Reply = Omit<ReturnType<typeof prepared>, 'preparationPolicy'> & { preparationPolicy: Omit<ReturnType<typeof policy>, 'configurationId'> & { configurationId?: string } };
const session = { role: 'owner', csrfToken: 'specialty-fixture-only', workspace: { id: scope.workspaceId, name: '测试工作室', role: 'owner' }, user: { id: scope.userId, name: '原作者', role: 'owner' } };
function fixture(options: { productionBind?: boolean } = {}) {
  const slots = operationSlotFake(); let next = 10, reply: Reply | null = null, mutation = (value: Reply) => value;
  let prepareError: Error | null = null, admitError: Error | null = null, prepareGate: Promise<void> | null = null;
  let policyMutation = (value: ReturnType<typeof policy>) => value;
  let planMutation = (value: { id: string; scope: { workspaceId: string; projectId: string; branchId: string; actorId: string }; tasks: { id: string; generation: number; runId: string }[] }) => value;
  const request = vi.fn(async (method: string, path: string, body?: unknown) => {
    if (method === 'GET' && path === '/cache/bootstrap') return { schemaVersion: 1, authorityId: id(1), dataEpoch: '1', workspaceId: scope.workspaceId, actorId: scope.userId, accessEpoch: '1', serverTime: '2026-10-29T08:00:00Z' };
    if (method === 'GET' && path.includes('/specialty-sources?')) return { projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId, taskType: 'canon.knowledge.audit', profileRef: profile, sourceKind: 'canon', available: true, blockingCodes: [], coverage: { complete: false, limit: 64, returned: 1 }, canon: { blocks: [{ blockId: id(4), label: '原稿块' }], facts: [] } };
    if (method === 'GET' && path.includes('/prepare-policy?')) return policyMutation(policy());
    if (method === 'POST' && path.endsWith('/plans/prepare')) {
      const original = mutation(prepared(z.record(z.string(), z.unknown()).parse(body))); reply = original;
      if (prepareError) throw prepareError;
      if (prepareGate) await prepareGate;
      return original;
    }
    if (method === 'GET' && path.includes('/prepares/')) return reply;
    if (method === 'POST' && path.endsWith('/plans')) {
      if (admitError) throw admitError;
      const input = z.object({ commandId: z.string(), expectedInputDigest: z.string() }).parse(body);
      return { commandId: input.commandId, planId: input.commandId, taskId: id(31), generation: 1, runId: id(32), inputDigest: input.expectedInputDigest };
    }
    if (method === 'GET' && path.includes('/plans/')) {
      const originalId = path.split('/plans/')[1].split('?')[0];
      return planMutation({ id: originalId, scope: { workspaceId: scope.workspaceId, projectId: scope.projectId, branchId: scope.branchId, actorId: scope.userId }, tasks: [{ id: id(31), generation: 1, runId: id(32) }] });
    }
    throw Error(`unexpected specialty request ${method} ${path}`);
  });
  const deps = { http: { request: request as Http['request'] }, slots: slots.slots, ...(!options.productionBind ? { bind: async () => () => {} } : {}), id: () => id(next++) };
  return { slots, request, deps, client: new SpecialtyRunnerClient(scope, deps), mutate: (value: typeof mutation) => { mutation = value; }, mutatePolicy: (value: typeof policyMutation) => { policyMutation = value; }, mutatePlan: (value: typeof planMutation) => { planMutation = value; }, setReply: (value: Reply) => { reply = value; }, reply: () => reply!, prepareError: (value: Error) => { prepareError = value; }, admitError: (value: Error) => { admitError = value; }, waitPrepare: (value: Promise<void>) => { prepareGate = value; }, posts: () => request.mock.calls.filter(([method]) => method === 'POST') };
}
afterEach(() => { clearSessionScope(); vi.restoreAllMocks(); });

describe('specialty preparation fixed policy proof', () => {
  const variants: [string, (value: Reply) => Reply][] = [
    ['foreign project', value => ({ ...value, preparationPolicy: { ...value.preparationPolicy, projectId: id(91) } })],
    ['foreign branch', value => ({ ...value, preparationPolicy: { ...value.preparationPolicy, branchId: id(91) } })],
    ['foreign target', value => ({ ...value, preparationPolicy: { ...value.preparationPolicy, targetObjectId: id(91) } })],
    ['another task', value => ({ ...value, preparationPolicy: { ...value.preparationPolicy, taskType: 'canon.change_impact' } })],
    ['changed policy digest', value => ({ ...value, preparationPolicy: { ...value.preparationPolicy, policyDigest: 'e'.repeat(64) } })],
    ['changed fixed definition', value => ({ ...value, preparationPolicy: { ...value.preparationPolicy, definitionRef: { ...value.preparationPolicy.definitionRef, revision: 3 } } })],
    ['changed profile revision', value => ({ ...value, preparationPolicy: { ...value.preparationPolicy, specialtyProfileRef: { ...profile, revision: 2 } } })],
    ['unavailable configuration', value => ({ ...value, preparationPolicy: { ...value.preparationPolicy, available: false } })],
    ['changed policy limits', value => ({ ...value, preparationPolicy: { ...value.preparationPolicy, limits: { ...hardLimits, maxToolCalls: 99 } } })],
    ['changed outer configuration', value => ({ ...value, configurationId: 'another-configuration' })],
    ['changed nested configuration', value => ({ ...value, preparationPolicy: { ...value.preparationPolicy, configurationId: 'another-configuration' } })],
  ];
  it.each(variants)('retains the original pending ID for %s', async (_, change) => {
    const f = fixture(); f.mutate(change);
    await expect(f.client.prepare('canon.knowledge.audit', selection, '固定来源核对', snapshotFixture())).rejects.toThrow();
    const operations = await f.client.operations(); expect(operations).toHaveLength(1); expect(operations[0].state).toBe('pending');
    await expect(f.client.recover(operations[0].id)).rejects.toThrow(); expect(f.posts()).toHaveLength(1);
  });
  it('requires a real configuration ID from an available GET policy before any POST', async () => {
    const f = fixture(); f.mutatePolicy(value => ({ ...value, configurationId: '' }));
    await expect(f.client.prepare('canon.knowledge.audit', selection, '原要求', snapshotFixture())).rejects.toThrow();
    expect(f.posts()).toHaveLength(0); expect(await f.client.operations()).toEqual([]);
  });
  it('accepts the actual DTO with configuration only on GET policy and prepared outer receipt', async () => {
    const f = fixture(); f.mutate(value => { const { configurationId: _, ...nested } = value.preparationPolicy; return { ...value, preparationPolicy: nested }; });
    const p = await f.client.prepare('canon.knowledge.audit', selection, '原要求', snapshotFixture());
    expect(p.configurationId).toBe('fixed-configuration'); expect((await f.client.operations())[0]).toMatchObject({ state: 'accepted' });
    expect([...f.slots.values.values()].join('')).not.toContain('PRIVATE_ORIGINAL_REPORT');
  });
  it('binds recovered accepted preparation to the original configuration', async () => {
    const f = fixture(), p = await f.client.prepare('canon.knowledge.audit', selection, '原要求', snapshotFixture());
    f.setReply({ ...f.reply(), configurationId: 'another-configuration' });
    await expect(f.client.recover(p.commandId)).rejects.toThrow(); expect(f.posts()).toHaveLength(1);
  });
  it('keeps legacy rows readable but never invents missing original policy metadata to approve a Run', async () => {
    const f = fixture(), p = await f.client.prepare('canon.knowledge.audit', selection, '原要求', snapshotFixture());
    const [key, raw] = [...f.slots.values.entries()][0], stored = z.object({ operations: z.array(z.record(z.string(), z.unknown())) }).passthrough().parse(JSON.parse(raw));
    delete stored.operations[0].expectedPolicySnapshot; f.slots.values.set(key, JSON.stringify(stored));
    expect((await f.client.operations())[0].id).toBe(p.commandId);
    await expect(f.client.admit(p)).rejects.toThrow('缺固定配置核对记录');
    await expect(f.client.recover(p.commandId)).rejects.toThrow('缺固定配置核对记录'); expect(f.posts()).toHaveLength(1);
  });
  it('rejects stored policy metadata inconsistent with the original request before reading any receipt', async () => {
    const f = fixture(); await f.client.prepare('canon.knowledge.audit', selection, '原要求', snapshotFixture());
    const [key, raw] = [...f.slots.values.entries()][0], stored = z.object({ operations: z.array(z.record(z.string(), z.unknown())) }).passthrough().parse(JSON.parse(raw));
    const original = z.record(z.string(), z.unknown()).parse(stored.operations[0].expectedPolicySnapshot);
    stored.operations[0].expectedPolicySnapshot = { ...original, projectId: id(99) }; f.slots.values.set(key, JSON.stringify(stored));
    f.request.mockClear(); await expect(f.client.operations()).rejects.toThrow('固定策略与原请求不符'); expect(f.request).not.toHaveBeenCalled();
  });
  it('keeps a winning accepted input digest immutable when the original POST completes later', async () => {
    const f = fixture(); let finish = () => {}; f.waitPrepare(new Promise<void>(resolve => { finish = resolve; }));
    f.mutate(value => ({ ...value, inputDigest: 'e'.repeat(64) }));
    const outgoing = f.client.prepare('canon.knowledge.audit', selection, '原要求', snapshotFixture());
    const final = outgoing.then(() => 'accepted', () => 'blocked');
    await vi.waitFor(() => expect(f.posts()).toHaveLength(1));
    const original = (await f.client.operations())[0]; f.setReply({ ...f.reply(), inputDigest: 'd'.repeat(64) });
    await f.client.recover(original.id); finish(); expect(await final).toBe('blocked');
    expect((await f.client.operations())[0]).toMatchObject({ state: 'accepted', inputDigest: 'd'.repeat(64) }); expect(f.posts()).toHaveLength(1);
  });
});

describe('specialty uncertain HTTP errors preserve original intentions', () => {
  const uncertain: [number, string][] = [[401, 'unauthorized'], [403, 'DRAMA_SCOPE_DENIED'], [404, 'not_found'], [409, 'DRAMA_IDEMPOTENCY_CONFLICT'], [400, 'unknown_validation'], [503, 'unavailable']];
  it.each(uncertain)('keeps prepare %s/%s pending instead of allowing a new POST', async (status, code) => {
    const f = fixture(); f.prepareError(new OrafoApiError(status, { code, message: 'original response uncertain' }));
    await expect(f.client.prepare('canon.knowledge.audit', selection, '原要求', snapshotFixture())).rejects.toThrow();
    const operations = await f.client.operations(); expect(operations[0].state).toBe('pending');
    await expect(f.client.prepare('canon.knowledge.audit', selection, '不能借此再派', snapshotFixture())).rejects.toThrow('原操作结果待核对'); expect(f.posts()).toHaveLength(1);
  });
  it.each(uncertain)('keeps admit %s/%s pending instead of admitting twice', async (status, code) => {
    const f = fixture(), p = await f.client.prepare('canon.knowledge.audit', selection, '原要求', snapshotFixture());
    f.admitError(new OrafoApiError(status, { code, message: 'original response uncertain' }));
    await expect(f.client.admit(p)).rejects.toThrow(); expect((await f.client.operations()).at(-1)?.state).toBe('pending');
    await expect(f.client.admit(p)).rejects.toThrow('原操作结果待核对'); expect(f.posts()).toHaveLength(2);
  });
  it.each([[409, 'DRAMA_POLICY_CHANGED'], [400, 'DRAMA_SPECIALTY_SOURCE_INVALID'], [400, 'DRAMA_SPECIALTY_INVALID'], [409, 'DRAMA_SOURCE_CONFLICT']] as const)('only records an explicit native rejection %s/%s as rejected', async (status, code) => {
    const f = fixture(); f.prepareError(new OrafoApiError(status, { code, message: 'explicit original rejection' }));
    await expect(f.client.prepare('canon.knowledge.audit', selection, '原要求', snapshotFixture())).rejects.toThrow(); expect((await f.client.operations())[0].state).toBe('rejected');
  });
});

describe('specialty client lifetime and original Run identity', () => {
  it('rejects an old same-actor ABA client before any request but permits a fresh authorized client', async () => {
    clearSessionScope(); activateSessionScope(session); const f = fixture({ productionBind: true });
    clearSessionScope(); activateSessionScope({ ...session, user: { ...session.user, id: id(99) } });
    clearSessionScope(); activateSessionScope({ ...session, csrfToken: 'new-original-login' });
    await expect(f.client.sources('canon.knowledge.audit')).rejects.toThrow('账号或工作室已变化'); expect(f.request).not.toHaveBeenCalled();
    const current = new SpecialtyRunnerClient(scope, f.deps); const source = await current.sources('canon.knowledge.audit');
    expect(source.coverage.complete).toBe(false); expect(source.coverage.returned).toBe(1); expect(f.posts()).toHaveLength(0);
  });
  it('allows an explicitly reopened current actor to GET the old pending ID without a new POST', async () => {
    clearSessionScope(); activateSessionScope(session); const f = fixture({ productionBind: true }); f.prepareError(Error('ack lost'));
    await expect(f.client.prepare('canon.knowledge.audit', selection, '原要求', snapshotFixture())).rejects.toThrow('ack lost');
    const original = (await f.client.operations())[0]; clearSessionScope(); activateSessionScope({ ...session, csrfToken: 'new-login' });
    await expect(f.client.recover(original.id)).rejects.toThrow('账号或工作室已变化');
    const reloaded = new SpecialtyRunnerClient(scope, f.deps); expect((await reloaded.recover(original.id)).prepared?.commandId).toBe(original.id); expect(f.posts()).toHaveLength(1);
  });
  it.each(['scope', 'run', 'generation', 'task', 'empty'] as const)('does not display a plan with a mismatched %s', async mismatch => {
    const f = fixture(), p = await f.client.prepare('canon.knowledge.audit', selection, '原要求', snapshotFixture()), admission = await f.client.admit(p);
    f.mutatePlan(value => ({ ...value, ...(mismatch === 'scope' ? { scope: { ...value.scope, actorId: id(99) } } : {}), tasks: mismatch === 'empty' ? [] : value.tasks.map(task => ({ ...task, ...(mismatch === 'run' ? { runId: id(99) } : {}), ...(mismatch === 'generation' ? { generation: 2 } : {}), ...(mismatch === 'task' ? { id: id(99) } : {}) })) }));
    await expect(f.client.plan(admission.planId)).rejects.toThrow('原计划、任务、代次和运行身份不符'); expect(f.posts()).toHaveLength(2);
  });
});

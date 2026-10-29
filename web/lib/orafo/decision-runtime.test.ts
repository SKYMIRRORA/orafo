import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api, OrafoApiError } from './http';
import { activateSessionScope, clearSessionScope } from './session-scope';
import { buildDecisionIntent, parseDecisionInput, parseDecisionIntent, quoteDecision, readDecision, submitDecision, type DecisionIntent } from './decision-runtime';

const workspace = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', actor = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
const identity = `${workspace}:${actor}`;
const projectId = '11111111-1111-4111-8111-111111111111', branchId = '22222222-2222-4222-8222-222222222222';
const quote = { configurationId: 'a'.repeat(64), version: 'test-only-price-v1', model: 'decision-model-preview', credits: 12, inputTokenBound: 1200, inputCreditsPerMillion: 10000 };
const session = { csrfToken: 'fixture', role: 'owner', user: { id: actor, name: 'fixture', role: 'owner' }, workspace: { id: workspace, name: 'fixture', role: 'owner' } };
function intent() { return buildDecisionIntent({ identity, modelId: quote.model, projectId, branchId, goal: '判断材料', decision: parseDecisionInput('{"candidate":"one"}', '{"q":{"type":"noul"}}'), quote }); }
function run(original: DecisionIntent) { return { id: original.id, sessionId: original.sessionId, modality: 'decision', state: 'running', goal: original.goal, decision: original.decision, scope: { workspaceId: workspace, actorId: actor, projectId, branchId } }; }
const offline = () => new OrafoApiError(0, { code: 'network', message: '连接中断' });
describe('explicit decision Runtime', () => {
  beforeEach(() => {
    activateSessionScope(session);
    vi.stubGlobal('navigator', { locks: { request: async (_name: string, _options: unknown, action: (lock: unknown) => Promise<unknown>) => action({ name: 'fixture-lock' }) } });
  });
  afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); clearSessionScope(); });
  it('validates structured questions and refuses empty, mixed or oversized input', () => {
    expect(parseDecisionInput('{}', '{"q":{"type":"choice","criteria":{"a":"A","b":"B"}}}').questions.q.type).toBe('choice');
    for (const questions of ['{}', '{"q":{"type":"score","criteria":["only"]}}', '{"q":{"type":"choice","criteria":{}}}', '{"q":{"type":"generate"}}', '{"q":{"type":"noul","hidden":"tool"}}']) expect(() => parseDecisionInput('{}', questions)).toThrow();
    expect(() => parseDecisionInput(JSON.stringify('a'.repeat(64000)), '{"q":{"type":"noul"}}')).toThrow();
  });
  it('requests a quote without creating a Run or recording a pending dispatch', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue(quote);
    expect(await quoteDecision(identity, projectId, branchId, parseDecisionInput('{}', '{"q":{"type":"noul"}}'))).toEqual(quote);
    expect(request.mock.calls).toHaveLength(1); expect(request.mock.calls[0].slice(0, 2)).toEqual(['POST', '/runtime/decision-quotes']);
  });
  it('persists and verifies the marker before exactly one POST; reload only reads the original', async () => {
    const original = intent(); let saved: string | null = null;
    const journal = { read: () => saved, write: (value: string) => { saved = value; } };
    const request = vi.spyOn(api, 'request').mockImplementation(async (method, path) => {
      if (method === 'POST') { expect(saved).not.toBeNull(); expect(parseDecisionIntent(saved!).id).toBe(original.id); return run(original); }
      if (path.endsWith('/attempts')) return { attempts: [] };
      return run(original);
    });
    await submitDecision(original, journal);
    await submitDecision(parseDecisionIntent(saved!), journal);
    expect(request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(1);
    expect(request.mock.calls.filter(([method]) => method === 'GET')).toHaveLength(4);
  });
  it('a lost response and missing original Run remain pending and never trigger another POST', async () => {
    const original = intent(); let saved: string | null = null;
    const journal = { read: () => saved, write: (value: string) => { saved = value; } };
    const request = vi.spyOn(api, 'request').mockRejectedValue(offline());
    await expect(submitDecision(original, journal)).rejects.toThrow();
    expect(saved).not.toBeNull();
    await expect(submitDecision(original, journal)).rejects.toThrow();
    expect(request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(1);
    expect(request.mock.calls.filter(([method]) => method === 'GET')).toHaveLength(2);
  });
  it('a failed storage write or another tab lock blocks all requests', async () => {
    const request = vi.spyOn(api, 'request');
    await expect(submitDecision(intent(), { read: () => null, write: () => { throw new Error('quota'); } })).rejects.toThrow('本次没有发送');
    vi.stubGlobal('navigator', { locks: { request: async (_n: string, _o: unknown, action: (lock: null) => Promise<unknown>) => action(null) } });
    await expect(submitDecision(intent(), { read: () => null, write: () => {} })).rejects.toThrow('另一个标签页');
    expect(request).not.toHaveBeenCalled();
  });
  it('refuses a mismatched original receipt and an account change without writes', async () => {
    const original = intent(); const request = vi.spyOn(api, 'request').mockResolvedValue({ ...run(original), decision: { ...original.decision, state: { candidate: 'different' } } });
    await expect(readDecision(original)).rejects.toThrow('不一致');
    activateSessionScope({ ...session, user: { ...session.user, id: 'cccccccc-cccc-4ccc-8ccc-cccccccccccc' } });
    await expect(readDecision(original)).rejects.toThrow('账号或工作室');
    expect(request.mock.calls).toHaveLength(1);
  });
  it('does not accept an attempt from another operation or silently fall back to a different model', async () => {
    const original = intent();
    vi.spyOn(api, 'request').mockImplementation(async (_method, path) => path.endsWith('/attempts') ? { attempts: [{ runId: original.id, step: 1, operationId: 'other-operation', request: { decision: original.decision } }] } : run(original));
    await expect(readDecision(original)).rejects.toThrow('执行回执不一致');
    expect(() => parseDecisionIntent(JSON.stringify({ ...original, decision: { ...original.decision, quoteCredits: 1 } }))).toThrow('无法完整读取');
  });
  it('does not submit an old confirmation after same-account login while waiting for the native lock', async () => {
    const original = intent(); let saved: string | null = null; let release!: () => void;
    const gate = new Promise<void>(resolve => { release = resolve; });
    vi.stubGlobal('navigator', { locks: { request: async (_name: string, _options: unknown, action: (lock: unknown) => unknown) => { await gate; return action({}); } } });
    const request = vi.spyOn(api, 'request').mockImplementation(async (_method, path) => path.endsWith('/attempts') ? { attempts: [] } : run(original));
    const submitting = submitDecision(original, { read: () => saved, write: value => { saved = value; } });
    clearSessionScope(); activateSessionScope({ ...session, csrfToken: 'new-session' }); release();
    await expect(submitting).rejects.toThrow(/账号|会话/);
    expect(request).not.toHaveBeenCalled(); expect(saved).toBeNull();
  });
  it('does not use a replacement session for fallback GET after the original dispatch lost its reply', async () => {
    const original = intent(); let saved: string | null = null;
    const request = vi.spyOn(api, 'request').mockImplementation(async (method, path) => {
      if (method === 'POST') { clearSessionScope(); activateSessionScope({ ...session, csrfToken: 'replacement-session' }); throw offline(); }
      return path.endsWith('/attempts') ? { attempts: [] } : run(original);
    });
    await expect(submitDecision(original, { read: () => saved, write: value => { saved = value; } })).rejects.toThrow(/账号|会话/);
    expect(saved).not.toBeNull(); expect(request.mock.calls.map(([method]) => method)).toEqual(['POST']);
  });
});

import { afterEach, describe, expect, it, vi } from 'vitest';
import { OrafoApiError, type Http } from './http';
import { personalImageQuote, PersonalAgentRuntimeClient, type PersonalConversation, type PersonalConversationDetail, type PersonalImageProposal, type PersonalRun, type PersonalTurn } from './personal-agent-runtime';

const C = '11111111-1111-4111-8111-111111111111';
const T = '22222222-2222-4222-8222-222222222222';
const R = '33333333-3333-4333-8333-333333333333';
const P = '44444444-4444-4444-8444-444444444444';
const B = '55555555-5555-4555-8555-555555555555';
const O = '66666666-6666-4666-8666-666666666666';
const Q = '77777777-7777-4777-8777-777777777777';
const CHILD = '88888888-8888-4888-8888-888888888888';
const QUOTE = 'a'.repeat(64);
const NOW = '2026-10-18T00:00:00Z';
const ROOT = '/runtime/personal/conversations';
const head = (id = C): PersonalConversation => ({ id, title: '创作想法', revision: 1, createdAt: NOW, updatedAt: NOW });
const run = (state = 'running'): PersonalRun => ({ id: R, state, planRevision: 3, scope: {}, createdAt: NOW, updatedAt: NOW });
const turn = (state = 'running'): PersonalTurn => ({ id: T, text: '讨论一个创作想法', run: run(state), createdAt: NOW, proposals: [] });
const proposal = (): PersonalImageProposal => ({ id: Q, revision: 2, runId: R, kind: 'image', projectId: P, branchId: B, targetObjectId: O, targetRevision: 4, prompt: '晴天的海边', size: '1024x1024', model: 'image-01', count: 1, quote: { version: 'api-cost-2026-10-19', credits: 25, estimate: false, lines: [{ sku: 'image.01', model: 'image-01', calls: 1, perCall: 25, credits: 25 }] }, quoteToken: QUOTE, state: 'pending', childRunId: CHILD, deliveryState: 'waiting_approval', artifactRefs: [], createdAt: NOW });
function deferred<T>() { let resolve!: (value: T) => void, reject!: (reason: unknown) => void; const promise = new Promise<T>((a, b) => { resolve = a; reject = b; }); return { promise, resolve, reject }; }
function storage() { const data = new Map<string, string>(); return { getItem: (key: string) => data.get(key) ?? null, setItem: (key: string, value: string) => { data.set(key, value); }, removeItem: (key: string) => { data.delete(key); }, data }; }
function server(initial?: PersonalConversationDetail) {
  const conversations = new Map<string, PersonalConversationDetail>();
  if (initial) conversations.set(initial.conversation.id, structuredClone(initial));
  const request = vi.fn(async (method: string, path: string, body?: unknown): Promise<unknown> => {
    const value = body as Record<string, unknown>;
    if (path === ROOT && method === 'GET') return { conversations: [...conversations.values()].map(row => row.conversation) };
    if (path === ROOT && method === 'POST') { const conversation = head(value.id as string); conversations.set(conversation.id, { conversation, turns: [] }); return { conversation }; }
    const message = new RegExp(`^${ROOT}/([^/]+)/messages$`).exec(path);
    if (message && method === 'POST') {
      const detail = conversations.get(message[1])!;
      const next: PersonalTurn = { id: value.id as string, text: value.text as string, run: { ...run('queued'), id: value.runId as string, scope: { ...(value.projectId ? { projectId: value.projectId as string, branchId: value.branchId as string, objectIds: value.targetObjectId ? [value.targetObjectId as string] : [] } : {}) } }, createdAt: NOW, proposals: [] };
      detail.turns.push(next); return { turn: structuredClone(next) };
    }
    const view = new RegExp(`^${ROOT}/([^/]+)$`).exec(path);
    if (view && method === 'GET') {
      const found = conversations.get(view[1]);
      if (!found) throw new OrafoApiError(404, { code: 'not_found', message: 'missing' });
      return structuredClone(found);
    }
    if (path.includes('/events')) return { events: [] };
    if (path.endsWith('/inputs') && method === 'GET') return { inputs: [] };
    if (method === 'POST') return { accepted: true };
    throw new Error('Unexpected read');
  });
  return { conversations, request, http: { request } as Pick<Http, 'request'> };
}
function client(backend: ReturnType<typeof server>, options: ConstructorParameters<typeof PersonalAgentRuntimeClient>[2] = {}) {
  const values = [C, T, R, Q, CHILD]; let index = 0;
  return new PersonalAgentRuntimeClient('workspace:user', backend.http, { storage: null, id: () => values[index++] ?? crypto.randomUUID(), ...options });
}
afterEach(() => vi.useRealTimers());

describe('server personal agent runtime', () => {
  it('creates a workspace conversation and sends explicit memory opt-out without a fabricated project', async () => {
    const backend = server(), agent = client(backend);
    await agent.initialize();
    await agent.send({ text: '自由讨论', useMemories: false });
    expect(backend.request.mock.calls.filter(([method]) => method === 'POST')).toEqual([
      ['POST', ROOT, { id: C }],
      ['POST', `${ROOT}/${C}/messages`, { id: T, runId: R, text: '自由讨论', useMemories: false }],
    ]);
    expect(agent.getSnapshot().detail?.turns[0].run.state).toBe('queued');
    expect(backend.request.mock.calls.some(([method]) => method === 'PUT')).toBe(false);
    agent.dispose();
  });

  it('freezes explicit project, branch and target scope in the admitted request', async () => {
    const backend = server(), agent = client(backend);
    await agent.initialize(); await agent.send({ text: '看看这个对象', scope: { projectId: P, branchId: B, targetObjectId: O } });
    expect(backend.request.mock.calls.find(([, path]) => path.endsWith('/messages'))?.[2]).toEqual({ id: T, runId: R, text: '看看这个对象', projectId: P, branchId: B, targetObjectId: O, useMemories: true });
    agent.dispose();
  });

  it('refuses duplicate synchronous submissions before React can render busy', async () => {
    const backend = server(), pending = deferred<unknown>();
    const handler = backend.request.getMockImplementation()!;
    backend.request.mockImplementation((method, path, body) => method === 'POST' && path === ROOT ? pending.promise : handler(method, path, body));
    const agent = client(backend); await agent.initialize();
    const first = agent.send({ text: '一次请求' });
    await expect(agent.send({ text: '一次请求' })).rejects.toThrow();
    backend.conversations.set(C, { conversation: head(), turns: [] }); pending.resolve({ conversation: head() });
    await first;
    expect(backend.request.mock.calls.filter(([method, path]) => method === 'POST' && path.endsWith('/messages'))).toHaveLength(1);
    agent.dispose();
  });

  it('finds an accepted message by its original IDs after a lost response and never repeats POST', async () => {
    const backend = server(), handler = backend.request.getMockImplementation()!;
    backend.request.mockImplementation(async (method, path, body) => { const result = await handler(method, path, body); if (method === 'POST' && path.endsWith('/messages')) throw new OrafoApiError(0, { code: 'network', message: 'lost' }); return result; });
    const agent = client(backend); await agent.initialize();
    await expect(agent.send({ text: '只提交一次' })).resolves.toBeUndefined();
    expect(agent.getSnapshot().unknownSubmission).toBeNull();
    expect(agent.getSnapshot().detail?.turns[0].run.id).toBe(R);
    expect(backend.request.mock.calls.filter(([method, path]) => method === 'POST' && path.endsWith('/messages'))).toHaveLength(1);
    agent.dispose();
  });

  it('persists only unknown IDs across reload and blocks resubmission until a read resolves admission', async () => {
    const pointers = storage(), backend = server(), handler = backend.request.getMockImplementation()!;
    backend.request.mockImplementation(async (method, path, body) => { if (method === 'POST' && path.endsWith('/messages')) throw new OrafoApiError(0, { code: 'network', message: 'lost' }); return handler(method, path, body); });
    const agent = client(backend, { storage: pointers }); await agent.initialize();
    await expect(agent.send({ text: 'PRIVATE_UNCERTAIN_TEXT', useMemories: false })).rejects.toThrow('已保留原编号');
    expect([...pointers.data.values()].join('')).not.toContain('PRIVATE_UNCERTAIN_TEXT');
    expect(agent.getSnapshot().unknownSubmission).toMatchObject({ conversationId: C, turnId: T, runId: R });
    agent.dispose();
    backend.request.mockClear();
    const recovered = client(backend, { storage: pointers }); await recovered.initialize();
    await expect(recovered.send({ text: '不得重派' })).rejects.toThrow('已保留原编号');
    await recovered.refresh();
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true);
    backend.conversations.get(C)!.turns.push(turn('succeeded'));
    await recovered.refresh(); expect(recovered.getSnapshot().unknownSubmission).toBeNull();
    recovered.dispose();
  });

  it('does not retain unknown admission for a definite permission refusal or expose server detail', async () => {
    const backend = server(), handler = backend.request.getMockImplementation()!;
    backend.request.mockImplementation((method, path, body) => method === 'POST' && path.endsWith('/messages') ? Promise.reject(new OrafoApiError(403, { code: 'forbidden', message: 'https://provider.invalid/token=SECRET' })) : handler(method, path, body));
    const agent = client(backend); await agent.initialize();
    await expect(agent.send({ text: '讨论' })).rejects.toThrow('权限');
    expect(agent.getSnapshot().unknownSubmission).toBeNull();
    expect(agent.getSnapshot().error).not.toContain('SECRET');
    expect(backend.request.mock.calls.filter(([method, path]) => method === 'POST' && path.endsWith('/messages'))).toHaveLength(1);
    agent.dispose();
  });

  it('keeps an unresolved original submission when the user starts a different conversation', async () => {
    const pointers = storage(), backend = server(), handler = backend.request.getMockImplementation()!;
    backend.request.mockImplementation((method, path, body) => method === 'POST' && path.endsWith('/messages') ? Promise.reject(new OrafoApiError(0, { code: 'network', message: 'lost' })) : handler(method, path, body));
    const agent = client(backend, { storage: pointers }); await agent.initialize();
    await expect(agent.send({ text: '原请求' })).rejects.toThrow();
    await agent.newConversation();
    expect(agent.getSnapshot().currentConversationId).toBe(Q);
    expect(agent.getSnapshot().unknownSubmission).toBeNull();
    expect(agent.getSnapshot().unresolvedSubmissions).toEqual([{ kind: 'message', conversationId: C, turnId: T, runId: R }]);
    await agent.openConversation(C);
    expect(agent.getSnapshot().unknownSubmission?.runId).toBe(R);
    agent.dispose();
    const restored = client(backend, { storage: pointers }); await restored.initialize();
    expect(restored.getSnapshot().unknownSubmission?.runId).toBe(R); restored.dispose();
  });

  it('does not mutate while the initial server list is still loading', async () => {
    const backend = server(), response = deferred<unknown>(); backend.request.mockReturnValue(response.promise);
    const agent = client(backend), initial = agent.initialize();
    await expect(agent.newConversation()).rejects.toThrow('正在读取');
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true);
    response.resolve({ conversations: [] }); await initial; agent.dispose();
  });

  it('reloads original conversation and run with GET and displays the server state without marking it unknown', async () => {
    const backend = server({ conversation: head(), turns: [turn('running')] }), pointers = storage();
    pointers.setItem('orafo:personal-runtime:v1:workspace:user', JSON.stringify({ conversationId: C, pending: null }));
    const agent = client(backend, { storage: pointers }); await agent.initialize();
    expect(agent.getSnapshot().detail?.turns[0].run.state).toBe('running');
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true);
    agent.dispose();
  });

  it('drops late account responses and leaves the next account blank', async () => {
    const response = deferred<unknown>(), backend = server(); backend.request.mockReturnValue(response.promise);
    const agent = client(backend); const pending = agent.initialize(); agent.dispose();
    response.resolve({ conversations: [head()] }); await pending;
    expect(agent.getSnapshot().conversations).toEqual([]);
    const other = new PersonalAgentRuntimeClient('workspace:other', backend.http, { storage: null });
    expect(other.getSnapshot().detail).toBeNull(); other.dispose();
  });

  it('stops recursive polling after a terminal projection and does not poll completed history', async () => {
    vi.useFakeTimers();
    const backend = server({ conversation: head(), turns: [turn('running')] }), agent = client(backend, { pollMs: 50 });
    await agent.initialize();
    backend.conversations.get(C)!.turns[0].run.state = 'succeeded';
    await vi.advanceTimersByTimeAsync(50);
    const count = backend.request.mock.calls.length;
    await vi.advanceTimersByTimeAsync(500);
    expect(backend.request.mock.calls).toHaveLength(count);
    expect(agent.getSnapshot().detail?.turns[0].run.state).toBe('succeeded'); agent.dispose();
  });

  it('invalidates an in-flight poll on dispose and schedules no further reads', async () => {
    vi.useFakeTimers();
    const backend = server({ conversation: head(), turns: [turn()] }), agent = client(backend, { pollMs: 50 });
    await agent.initialize();
    const response = deferred<unknown>(), handler = backend.request.getMockImplementation()!;
    backend.request.mockImplementation((method, path, body) => path === `${ROOT}/${C}` ? response.promise : handler(method, path, body));
    await vi.advanceTimersByTimeAsync(50); agent.dispose();
    response.resolve({ conversation: head(), turns: [turn('succeeded')] });
    await vi.advanceTimersByTimeAsync(500);
    expect(agent.getSnapshot().detail?.turns[0].run.state).toBe('running');
    expect(backend.request.mock.calls.filter(([, path]) => path === `${ROOT}/${C}`)).toHaveLength(2);
  });

  it('does not let a delayed poll roll back a newer explicit refresh', async () => {
    vi.useFakeTimers();
    const backend = server({ conversation: head(), turns: [turn()] }), agent = client(backend, { pollMs: 50 });
    await agent.initialize();
    const oldRead = deferred<unknown>(), handler = backend.request.getMockImplementation()!;
    let delayFirst = true;
    backend.request.mockImplementation((method, path, body) => {
      if (path === `${ROOT}/${C}` && delayFirst) { delayFirst = false; return oldRead.promise; }
      return handler(method, path, body);
    });
    await vi.advanceTimersByTimeAsync(50);
    backend.conversations.get(C)!.turns[0].run.state = 'succeeded';
    await agent.refresh();
    oldRead.resolve({ conversation: head(), turns: [turn('running')] });
    await vi.advanceTimersByTimeAsync(100);
    expect(agent.getSnapshot().detail?.turns[0].run.state).toBe('succeeded'); agent.dispose();
  });

  it('reads after a control command without optimistically changing the run', async () => {
    const backend = server({ conversation: head(), turns: [turn()] }), response = deferred<unknown>(), handler = backend.request.getMockImplementation()!;
    backend.request.mockImplementation((method, path, body) => method === 'POST' && path.endsWith('/inputs') ? response.promise : handler(method, path, body));
    const agent = client(backend); await agent.initialize();
    const command = agent.controlRun(T, 'pause');
    expect(agent.getSnapshot().detail?.turns[0].run.state).toBe('running');
    expect(backend.request.mock.calls.find(([, path]) => path.endsWith('/inputs'))).toEqual(['POST', `/runtime/runs/${R}/inputs`, { messageId: C, kind: 'pause', expectedPlanRevision: 3 }]);
    backend.conversations.get(C)!.turns[0].run.state = 'paused'; response.resolve({ accepted: true }); await command;
    expect(agent.getSnapshot().detail?.turns[0].run.state).toBe('paused'); agent.dispose();
  });

  it('continues an interrupted run on the original id and still blocks an unknown result', async () => {
    const backend = server({ conversation: head(), turns: [turn('interrupted')] }), agent = client(backend);
    await agent.initialize();
    await agent.controlRun(T, 'resume');
    expect(backend.request.mock.calls.find(([method, path]) => method === 'POST' && String(path).endsWith('/inputs'))).toEqual(['POST', `/runtime/runs/${R}/inputs`, { messageId: C, kind: 'resume', expectedPlanRevision: 3 }]);
    expect(agent.getSnapshot().pendingRunIds).toEqual([R]);
    await expect(agent.controlRun(T, 'resume')).rejects.toThrow('原操作还在核对');
    expect(backend.request.mock.calls.filter(([method, path]) => method === 'POST' && String(path).endsWith('/inputs'))).toHaveLength(1);
    agent.dispose();
    const unknown = server({ conversation: head(), turns: [turn('waiting_external')] }), blocked = client(unknown);
    await blocked.initialize();
    await expect(blocked.controlRun(T, 'resume')).rejects.toThrow('先核对');
    expect(unknown.request.mock.calls.every(([method]) => method === 'GET')).toBe(true);
    blocked.dispose();
  });

  it('follows a received resume through stale paused, applied-but-paused, running and succeeded projections', async () => {
    vi.useFakeTimers();
    const original = turn('paused'); original.run.revision = 5;
    const backend = server({ conversation: head(), turns: [original] }), handler = backend.request.getMockImplementation()!;
    let receipt: Record<string, unknown> | null = null;
    backend.request.mockImplementation(async (method, path, body) => {
      if (path.endsWith('/inputs') && method === 'POST') { receipt = { ...(body as object), runId: R, receipt: 'received', receivedAt: NOW }; return receipt; }
      if (path.endsWith('/inputs') && method === 'GET') return { inputs: receipt ? [receipt] : [] };
      return handler(method, path, body);
    });
    const agent = client(backend, { pollMs: 50 }); await agent.initialize(); await agent.controlRun(T, 'resume');
    expect(agent.getSnapshot().detail?.turns[0].run.state).toBe('paused'); expect(agent.getSnapshot().pendingRunIds).toEqual([R]);
    await expect(agent.controlRun(T, 'resume')).rejects.toThrow('原操作还在核对');
    receipt = { ...(receipt ?? {}), receipt: 'applied', appliedAt: NOW };
    await vi.advanceTimersByTimeAsync(50); expect(agent.getSnapshot().pendingRunIds).toEqual([R]);
    Object.assign(backend.conversations.get(C)!.turns[0].run, { state: 'running', revision: 6 });
    await vi.advanceTimersByTimeAsync(50); expect(agent.getSnapshot().pendingRunIds).toEqual([]);
    Object.assign(backend.conversations.get(C)!.turns[0].run, { state: 'succeeded', revision: 7, result: { text: '真实完成' } });
    await vi.advanceTimersByTimeAsync(50);
    expect(agent.getSnapshot().detail?.turns[0].run.result?.text).toBe('真实完成');
    const reads = backend.request.mock.calls.length; await vi.advanceTimersByTimeAsync(500); expect(backend.request.mock.calls).toHaveLength(reads);
    expect(backend.request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(1); agent.dispose();
  });

  it('discovers a pre-reload pending resume from original server inputs without local pointers or another POST', async () => {
    vi.useFakeTimers();
    const original = turn('paused'); original.run.revision = 5;
    const backend = server({ conversation: head(), turns: [original] }), handler = backend.request.getMockImplementation()!;
    let receipt = { messageId: Q, runId: R, kind: 'resume', receipt: 'received', receivedAt: NOW };
    backend.request.mockImplementation((method, path, body) => path.endsWith('/inputs') && method === 'GET' ? Promise.resolve({ inputs: [receipt] }) : handler(method, path, body));
    const agent = client(backend, { pollMs: 50 }); await agent.initialize();
    expect(agent.getSnapshot().pendingRunIds).toEqual([R]);
    receipt = { ...receipt, receipt: 'applied' };
    await vi.advanceTimersByTimeAsync(50); expect(agent.getSnapshot().pendingRunIds).toEqual([R]);
    Object.assign(backend.conversations.get(C)!.turns[0].run, { state: 'succeeded', revision: 6, result: { text: '刷新后原运行完成' } });
    await vi.advanceTimersByTimeAsync(50);
    expect(agent.getSnapshot().detail?.turns[0].run.result?.text).toBe('刷新后原运行完成'); expect(agent.getSnapshot().pendingRunIds).toEqual([]);
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); agent.dispose();
  });

  it('preserves a lost control response ID across reload and only reads the same original input', async () => {
    vi.useFakeTimers();
    const original = turn('paused'); original.run.revision = 5;
    const backend = server({ conversation: head(), turns: [original] }), handler = backend.request.getMockImplementation()!, pointers = storage();
    let receipt: Record<string, unknown> | null = null;
    backend.request.mockImplementation((method, path, body) => {
      if (path.endsWith('/inputs') && method === 'POST') { receipt = { ...(body as object), runId: R, receipt: 'received', receivedAt: NOW }; return Promise.reject(new OrafoApiError(0, { code: 'network', message: 'lost' })); }
      if (path.endsWith('/inputs') && method === 'GET') return Promise.resolve({ inputs: receipt ? [receipt] : [] });
      return handler(method, path, body);
    });
    const agent = client(backend, { storage: pointers, pollMs: 50 }); await agent.initialize(); await expect(agent.controlRun(T, 'resume')).rejects.toThrow(); agent.dispose();
    backend.request.mockClear();
    const restored = client(backend, { storage: pointers, pollMs: 50 }); await restored.initialize(); expect(restored.getSnapshot().pendingRunIds).toEqual([R]);
    receipt = { ...(receipt ?? {}), receipt: 'applied', appliedAt: NOW }; Object.assign(backend.conversations.get(C)!.turns[0].run, { state: 'running', revision: 6 });
    await vi.advanceTimersByTimeAsync(50); expect(restored.getSnapshot().pendingRunIds).toEqual([]);
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); restored.dispose();
  });

  it('bounds unresolved control polling while keeping original IDs for explicit reconciliation', async () => {
    vi.useFakeTimers();
    const backend = server({ conversation: head(), turns: [turn('paused')] }), agent = client(backend, { pollMs: 50 }); await agent.initialize(); await agent.controlRun(T, 'resume');
    await vi.advanceTimersByTimeAsync(2000); const reads = backend.request.mock.calls.length;
    await vi.advanceTimersByTimeAsync(2000); expect(backend.request.mock.calls).toHaveLength(reads);
    expect(agent.getSnapshot().pendingRunIds).toEqual([R]); expect(agent.getSnapshot().error).toContain('原编号已保留');
    expect(backend.request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(1);
    backend.conversations.get(C)!.turns[0].run.state = 'succeeded'; await agent.refresh();
    expect(agent.getSnapshot().pendingRunIds).toEqual([]); expect(agent.getSnapshot().error).toBeNull(); agent.dispose();
  });

  it('bounds a retained control pointer whose run is outside the server history window', async () => {
    vi.useFakeTimers();
    const pointers = storage(), backend = server({ conversation: head(), turns: [] });
    pointers.setItem('orafo:personal-runtime:v1:workspace:user', JSON.stringify({ conversationId: C, pendingControls: [{ conversationId: C, runId: R, messageId: Q, kind: 'resume', baselineRevision: 5 }] }));
    const agent = client(backend, { storage: pointers, pollMs: 50 }); await agent.initialize();
    await vi.advanceTimersByTimeAsync(2000); const reads = backend.request.mock.calls.length;
    await vi.advanceTimersByTimeAsync(2000); expect(backend.request.mock.calls).toHaveLength(reads);
    expect(agent.getSnapshot().pendingRunIds).toEqual([R]); expect(agent.getSnapshot().error).toContain('不在当前历史范围');
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); agent.dispose();
  });

  it('bounds the entire receipt read when the conversation endpoint stays unavailable after admission', async () => {
    vi.useFakeTimers();
    const backend = server({ conversation: head(), turns: [turn('paused')] }), handler = backend.request.getMockImplementation()!;
    const agent = client(backend, { pollMs: 50 }); await agent.initialize();
    backend.request.mockImplementation((method, path, body) => method === 'GET' && path === `${ROOT}/${C}` ? Promise.reject(new OrafoApiError(503, { code: 'unavailable', message: 'offline' })) : handler(method, path, body));
    await expect(agent.controlRun(T, 'resume')).rejects.toThrow();
    await vi.advanceTimersByTimeAsync(2000); const reads = backend.request.mock.calls.length;
    await vi.advanceTimersByTimeAsync(2000); expect(backend.request.mock.calls).toHaveLength(reads);
    expect(agent.getSnapshot().pendingRunIds).toEqual([R]); expect(agent.getSnapshot().error).toContain('原编号已保留');
    expect(backend.request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(1); agent.dispose();
  });

  it('continues observing a server cancellation even if a delayed projection is still paused', async () => {
    vi.useFakeTimers();
    const paused = turn('paused'); paused.run.control = 'cancel';
    const backend = server({ conversation: head(), turns: [paused] }), agent = client(backend, { pollMs: 50 }); await agent.initialize();
    backend.conversations.get(C)!.turns[0].run.state = 'cancelled';
    await vi.advanceTimersByTimeAsync(50); expect(agent.getSnapshot().detail?.turns[0].run.state).toBe('cancelled');
    const reads = backend.request.mock.calls.length; await vi.advanceTimersByTimeAsync(500); expect(backend.request.mock.calls).toHaveLength(reads); agent.dispose();
  });

  it('does not apply a late control receipt after account disposal', async () => {
    const original = turn('paused'); original.run.revision = 5;
    const backend = server({ conversation: head(), turns: [original] }), handler = backend.request.getMockImplementation()!, response = deferred<unknown>();
    let delay = false;
    backend.request.mockImplementation((method, path, body) => { if (path.endsWith('/inputs') && method === 'GET' && delay) return response.promise; return handler(method, path, body); });
    const agent = client(backend); await agent.initialize(); delay = true; const command = agent.controlRun(T, 'resume');
    const result = command.catch(error => error);
    await Promise.resolve(); await Promise.resolve(); agent.dispose();
    response.resolve({ inputs: [{ messageId: C, runId: R, kind: 'resume', receipt: 'applied', appliedAt: NOW }] });
    expect((await result).message).toContain('账户已切换'); expect(agent.getSnapshot().detail?.turns[0].run.state).toBe('paused');
    const other = new PersonalAgentRuntimeClient('other-account', backend.http, { storage: null }); expect(other.getSnapshot().pendingRunIds).toEqual([]); other.dispose();
  });

  it('confirms the exact proposal revision and reads producing rather than inventing completion', async () => {
    const original = turn('succeeded'); original.proposals = [proposal()];
    const backend = server({ conversation: head(), turns: [original] }), handler = backend.request.getMockImplementation()!;
    backend.request.mockImplementation(async (method, path, body) => {
      if (path.endsWith('/confirm')) { const next = backend.conversations.get(C)!.turns[0].proposals[0]; next.state = 'confirmed'; next.deliveryState = 'producing'; next.childRun = { ...run('queued'), id: CHILD }; return { proposal: next }; }
      return handler(method, path, body);
    });
    const agent = client(backend); await agent.initialize(); await agent.reviewProposal(T, Q, 'confirm');
    expect(backend.request.mock.calls.find(([, path]) => path.endsWith('/confirm'))).toEqual(['POST', `${ROOT}/${C}/proposals/${Q}/confirm`, { messageId: C, expectedRevision: 2, quoteToken: QUOTE }]);
    expect(agent.getSnapshot().detail?.turns[0].proposals[0].deliveryState).toBe('producing');
    await expect(agent.reviewProposal(T, Q, 'confirm')).rejects.toThrow('已改变');
    expect(backend.request.mock.calls.filter(([, path]) => path.endsWith('/confirm'))).toHaveLength(1); agent.dispose();
  });

  it('refuses missing, inconsistent or unbound frozen prices before any confirmation POST', async () => {
    const valid = proposal(); expect(personalImageQuote(valid)).toEqual(valid.quote);
    for (const invalid of [{ ...valid, quote: undefined }, { ...valid, quoteToken: undefined }, { ...valid, model: 'other' }, { ...valid, count: 2 }, { ...valid, quote: { ...valid.quote!, credits: 1 } }, { ...valid, quote: { ...valid.quote!, estimate: true } }]) {
      const original = turn('succeeded'); original.proposals = [invalid];
      const backend = server({ conversation: head(), turns: [original] }), agent = client(backend);
      await agent.initialize(); await expect(agent.reviewProposal(T, Q, 'confirm')).rejects.toThrow('费用报价');
      expect(backend.request.mock.calls.some(([method]) => method === 'POST')).toBe(false); agent.dispose();
    }
  });

  it('keeps only original approval IDs after an unknown POST, restores them on reload and never resubmits', async () => {
    const original = turn('succeeded'); original.proposals = [proposal()];
    const backend = server({ conversation: head(), turns: [original] }), handler = backend.request.getMockImplementation()!, pointers = storage();
    backend.request.mockImplementation((method, path, body) => path.endsWith('/confirm') ? Promise.reject(new OrafoApiError(0, { code: 'network', message: 'lost' })) : handler(method, path, body));
    const agent = client(backend, { storage: pointers }); await agent.initialize();
    await expect(agent.reviewProposal(T, Q, 'confirm')).rejects.toThrow();
    expect(agent.getSnapshot().unknownSubmission).toMatchObject({ kind: 'proposal', conversationId: C, turnId: T, proposalId: Q, runId: CHILD, messageId: C, decision: 'confirm' });
    await expect(agent.reviewProposal(T, Q, 'confirm')).rejects.toThrow('已保留原编号');
    await expect(agent.send({ text: '不得新建制作' })).rejects.toThrow('已保留原编号');
    const saved = [...pointers.data.values()].join(''); expect(saved).not.toContain('晴天的海边'); expect(saved).not.toContain('credits'); expect(saved).not.toContain(QUOTE);
    expect(backend.request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(1); agent.dispose(); backend.request.mockClear();
    const recovered = client(backend, { storage: pointers }); await recovered.initialize(); await recovered.refresh();
    expect(recovered.getSnapshot().unknownSubmission?.messageId).toBe(C); expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true);
    const accepted = backend.conversations.get(C)!.turns[0].proposals[0]; accepted.state = 'confirmed'; accepted.deliveryState = 'producing'; accepted.childRun = { ...run('queued'), id: CHILD };
    await recovered.refresh(); expect(recovered.getSnapshot().unknownSubmission).toBeNull(); expect(recovered.getSnapshot().detail?.turns[0].proposals[0].childRunId).toBe(CHILD);
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); recovered.dispose();
  });

  it('clears a definitively rejected quote approval without changing the original proposal or dispatching again', async () => {
    const original = turn('succeeded'); original.proposals = [proposal()];
    const backend = server({ conversation: head(), turns: [original] }), handler = backend.request.getMockImplementation()!;
    backend.request.mockImplementation((method, path, body) => path.endsWith('/confirm') ? Promise.reject(new OrafoApiError(409, { code: 'PERSONAL_QUOTE_CONFLICT', message: 'PRIVATE_PROVIDER_DETAIL' })) : handler(method, path, body));
    const agent = client(backend); await agent.initialize(); await expect(agent.reviewProposal(T, Q, 'confirm')).rejects.toThrow();
    expect(agent.getSnapshot().unknownSubmission).toBeNull(); expect(agent.getSnapshot().detail?.turns[0].proposals[0].state).toBe('pending');
    expect(agent.getSnapshot().error).toContain('报价未核实或已失效'); expect(agent.getSnapshot().error).not.toContain('PRIVATE_PROVIDER_DETAIL');
    await agent.refresh(); expect(backend.request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(1); agent.dispose();
  });

  it('can reject a legacy unpriced proposal while keeping confirmation closed', async () => {
    const original = turn('succeeded'); original.proposals = [{ ...proposal(), quote: undefined, quoteToken: undefined }];
    const backend = server({ conversation: head(), turns: [original] }), handler = backend.request.getMockImplementation()!;
    backend.request.mockImplementation((method, path, body) => { if (path.endsWith('/reject')) { const stored = backend.conversations.get(C)!.turns[0].proposals[0]; stored.state = 'rejected'; stored.deliveryState = 'rejected'; return Promise.resolve({ proposal: stored }); } return handler(method, path, body); });
    const agent = client(backend); await agent.initialize(); await agent.reviewProposal(T, Q, 'reject');
    expect(backend.request.mock.calls.find(([, path]) => path.endsWith('/reject'))?.[2]).toEqual({ messageId: C, expectedRevision: 2 });
    expect(agent.getSnapshot().unknownSubmission).toBeNull(); agent.dispose();
  });

  it('does not let a late approval response write to a disposed or different account', async () => {
    const original = turn('succeeded'); original.proposals = [proposal()];
    const backend = server({ conversation: head(), turns: [original] }), handler = backend.request.getMockImplementation()!, response = deferred<unknown>(), pointers = storage();
    backend.request.mockImplementation((method, path, body) => path.endsWith('/confirm') ? response.promise : handler(method, path, body));
    const agent = client(backend, { storage: pointers }); await agent.initialize();
    const submitting = agent.reviewProposal(T, Q, 'confirm').catch(error => error as Error);
    agent.dispose(); const other = new PersonalAgentRuntimeClient('other-account', backend.http, { storage: pointers });
    expect(other.getSnapshot().unknownSubmission).toBeNull();
    response.resolve({ proposal: { ...proposal(), state: 'confirmed' } });
    const outcome = await submitting; expect(outcome).toBeInstanceOf(Error); expect((outcome as Error).message).toContain('账户已切换');
    expect(other.getSnapshot().detail).toBeNull(); expect(other.getSnapshot().unknownSubmission).toBeNull();
    expect(backend.request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(1); other.dispose();
  });

  it('deduplicates ordered original-run events and never exposes an unrelated run', async () => {
    const backend = server({ conversation: head(), turns: [turn('succeeded')] }), handler = backend.request.getMockImplementation()!;
    backend.request.mockImplementation((method, path, body) => path.includes('/events') ? Promise.resolve({ events: [{ eventId: 'a', eventType: 'run.started', runId: R, seq: 1, occurredAt: NOW }, { eventId: 'b', eventType: 'run.succeeded', runId: R, seq: 2, occurredAt: NOW }, { eventId: 'x', eventType: 'private', runId: CHILD, seq: 3, occurredAt: NOW }] }) : handler(method, path, body));
    const agent = client(backend); await agent.initialize(); await agent.loadEvents(R); await agent.loadEvents(R);
    expect(agent.getSnapshot().events[R].map(event => event.seq)).toEqual([1, 2]);
    expect(backend.request.mock.calls.some(([, path]) => path.endsWith('/events?after=2'))).toBe(true);
    await expect(agent.loadEvents(CHILD)).rejects.toThrow('不在当前对话'); agent.dispose();
  });
});

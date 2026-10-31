import { afterEach, describe, expect, it, vi } from 'vitest';
import { OrafoApiError, type Http } from './http';
import { LocalConversationDraftStore } from './local-conversation-draft';
import { computePersonalForkSourceDigest, normalizeReadRelativeOffset, personalImageQuote, PersonalAgentRuntimeClient, shouldSkipSameSeqReadStatePut, turnIdForReadSeq, type PersonalConversation, type PersonalConversationDetail, type PersonalImageProposal, type PersonalRun, type PersonalTurn } from './personal-agent-runtime';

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

describe('private server history search', () => {
  it('switches query generations without changing the selected conversation, original pointers or issuing writes', async () => {
    const backend = server({ conversation: head(), turns: [turn('succeeded')] }), fallback = backend.request.getMockImplementation()!, slow = deferred<unknown>(), pointers = storage();
    backend.request.mockImplementation((method, path, body) => {
      const q = path.includes('?') ? new URL(path, 'http://local').searchParams.get('q') : null;
      if (q === 'old') return slow.promise;
      if (q === 'body match') return Promise.resolve({ q, conversations: [head(Q)], nextCursor: path.includes('cursor=') ? null : 'search-next' });
      return fallback(method, path, body);
    });
    const agent = client(backend, { storage: pointers }); await agent.initialize(); const selected = agent.getSnapshot().detail, originalPointers = [...pointers.data];
    const old = agent.searchConversations('old'); await agent.searchConversations(' body match '); await agent.loadMoreConversations();
    expect(backend.request.mock.calls.at(-1)?.[1]).toContain('cursor=search-next&q=body%20match');
    slow.resolve({ q: 'old', conversations: [], nextCursor: 'stale' }); await old;
    expect(agent.getSnapshot()).toMatchObject({ conversationQuery: 'body match', conversationResultQuery: 'body match', currentConversationId: C, nextConversationsCursor: null });
    expect(agent.getSnapshot().detail).toBe(selected); expect(agent.getSnapshot().conversations.map(row => row.id)).toEqual([Q]);
    await agent.refresh(); expect(agent.getSnapshot().conversations.map(row => row.id)).toEqual([Q]);
    expect([...pointers.data]).toEqual(originalPointers); expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); agent.dispose();
  });

  it('retains old results and current input scope after timeout, rejects a wrong q echo and clears via a fresh GET', async () => {
    const backend = server({ conversation: head(), turns: [turn('succeeded')] }), fallback = backend.request.getMockImplementation()!;
    backend.request.mockImplementation((method, path, body) => path.includes('q=wrong') ? Promise.resolve({ q: 'different', conversations: [] }) : path.includes('q=missing') ? Promise.resolve({ conversations: [] }) : path.includes('q=') ? Promise.reject(new OrafoApiError(503, { code: 'HISTORY_SEARCH_UNAVAILABLE', message: '搜索暂不可用' })) : fallback(method, path, body));
    const agent = client(backend); await agent.initialize(); const selected = agent.getSnapshot().detail;
    await agent.searchConversations('slow'); expect(agent.getSnapshot().conversations).toHaveLength(1); expect(agent.getSnapshot().conversationsError).toContain('搜索暂不可用'); expect(agent.getSnapshot().nextConversationsCursor).toBeNull();
    await agent.searchConversations('wrong'); expect(agent.getSnapshot().conversationsError).toContain('搜索范围'); expect(agent.getSnapshot().detail).toBe(selected);
    await agent.searchConversations('missing'); expect(agent.getSnapshot().conversationsError).toContain('搜索范围'); expect(agent.getSnapshot().conversations).toHaveLength(1); expect(agent.getSnapshot().conversationResultQuery).toBe('');
    await agent.searchConversations(''); expect(agent.getSnapshot()).toMatchObject({ conversationQuery: '', conversationResultQuery: '', currentConversationId: C, conversationsError: null }); agent.dispose();
  });

  it('rejects late successful search data after permission loss', async () => {
    const backend = server({ conversation: head(), turns: [turn('succeeded')] }), fallback = backend.request.getMockImplementation()!, slow = deferred<unknown>();
    backend.request.mockImplementation((method, path, body) => path.includes('q=slow') ? slow.promise : path.includes('q=revoked') ? Promise.reject(new OrafoApiError(403, { code: 'AUTH_REVOKED', message: '撤权' })) : fallback(method, path, body));
    const agent = client(backend); await agent.initialize(); const old = agent.searchConversations('slow'); await agent.searchConversations('revoked'); slow.resolve({ q: 'slow', conversations: [head()] }); await old;
    expect(agent.getSnapshot()).toMatchObject({ accessRevoked: true, conversations: [], detail: null, nextConversationsCursor: null }); agent.dispose();
  });
});
const head = (id = C): PersonalConversation => ({ id, title: '创作想法', revision: 1, createdAt: NOW, updatedAt: NOW });
const run = (state = 'running'): PersonalRun => ({ id: R, state, planRevision: 3, scope: {}, createdAt: NOW, updatedAt: NOW });
const turn = (state = 'running'): PersonalTurn => ({ id: T, text: '讨论一个创作想法', run: run(state), createdAt: NOW, proposals: [] });
const proposal = (): PersonalImageProposal => ({ id: Q, revision: 2, runId: R, kind: 'image', projectId: P, branchId: B, targetObjectId: O, targetRevision: 4, prompt: '晴天的海边', size: '1024x1024', model: 'image-01', count: 1, quote: { version: 'api-cost-2026-10-19', credits: 25, estimate: false, lines: [{ sku: 'image.01', model: 'image-01', calls: 1, perCall: 25, credits: 25 }] }, quoteToken: QUOTE, state: 'pending', childRunId: CHILD, deliveryState: 'waiting_approval', artifactRefs: [], createdAt: NOW });
function deferred<T>() { let resolve!: (value: T) => void, reject!: (reason: unknown) => void; const promise = new Promise<T>((a, b) => { resolve = a; reject = b; }); return { promise, resolve, reject }; }
function storage() { const data = new Map<string, string>(); return { getItem: (key: string) => data.get(key) ?? null, setItem: (key: string, value: string) => { data.set(key, value); }, removeItem: (key: string) => { data.delete(key); }, data }; }
function server(initial?: PersonalConversationDetail) {
  const conversations = new Map<string, PersonalConversationDetail>();
  const readStates = new Map<string, { deviceId: string; anchorItemId: string; relativeOffset: number; lastReadSeq: number; revision: number; updatedAt: string }>();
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
    const forks = new RegExp(`^${ROOT}/([^/]+)/forks$`).exec(path);
    if (forks && method === 'POST') {
      const sourceId = forks[1];
      const source = conversations.get(sourceId);
      if (!source) throw new OrafoApiError(404, { code: 'not_found', message: 'missing' });
      const throughTurnId = String(value.throughTurnId);
      const through = source.turns.find(row => row.id === throughTurnId);
      if (!through) throw new OrafoApiError(404, { code: 'PERSONAL_FORK_TURN_NOT_FOUND', message: 'missing turn' });
      if (!['succeeded', 'failed', 'cancelled'].includes(through.run.state)) throw new OrafoApiError(409, { code: 'PERSONAL_FORK_BOUNDARY_CONFLICT', message: 'active' });
      const conversation = head(value.id as string);
      conversations.set(conversation.id, { conversation, turns: [] });
      return {
        conversation,
        fork: {
          requestId: value.requestId,
          conversationId: conversation.id,
          sourceConversationId: sourceId,
          forkThroughTurnId: throughTurnId,
          forkThroughSeq: Number(through.historyOrder ?? 1),
          sourceDigest: String(value.expectedSourceDigest),
        },
      };
    }
    const view = new RegExp(`^${ROOT}/([^/]+)$`).exec(path);
    if (view && method === 'DELETE') {
      const found = conversations.get(view[1]);
      if (!found) throw new OrafoApiError(404, { code: 'not_found', message: 'missing' });
      const expected = Number(value.expectedRevision);
      if (found.conversation.revision !== expected) throw new OrafoApiError(409, { code: 'PERSONAL_CONVERSATION_REVISION_CONFLICT', message: 'revision' });
      conversations.delete(view[1]);
      return { deletion: { conversationId: view[1], deleted: true, deletionEpoch: 1, revision: expected + 1, deletedAt: NOW } };
    }
    if (view && method === 'GET') {
      const found = conversations.get(view[1]);
      if (!found) throw new OrafoApiError(404, { code: 'not_found', message: 'missing' });
      return structuredClone(found);
    }
    const readState = new RegExp(`^${ROOT}/([^/]+)/read-state`).exec(path.split('?')[0]);
    if (readState) {
      const conversationId = readState[1];
      if (!conversations.has(conversationId)) throw new OrafoApiError(404, { code: 'not_found', message: 'missing' });
      const url = new URL(path, 'http://local');
      if (method === 'GET') {
        const deviceId = url.searchParams.get('deviceId') ?? '';
        const key = `${conversationId}:${deviceId}`;
        const row = readStates.get(key);
        const tip = [...readStates.entries()].filter(([k]) => k.startsWith(`${conversationId}:`)).map(([, v]) => v).sort((a, b) => b.lastReadSeq - a.lastReadSeq || b.updatedAt.localeCompare(a.updatedAt) || a.deviceId.localeCompare(b.deviceId))[0];
        return {
          readState: row ? { conversationId, deviceId: row.deviceId, anchorItemId: row.anchorItemId, relativeOffset: row.relativeOffset, lastReadSeq: row.lastReadSeq, revision: row.revision, updatedAt: row.updatedAt } : null,
          tip: tip ? { lastReadSeq: tip.lastReadSeq, deviceId: tip.deviceId, updatedAt: tip.updatedAt } : null,
        };
      }
      if (method === 'PUT') {
        const value = body as Record<string, unknown>;
        const deviceId = String(value.deviceId);
        const key = `${conversationId}:${deviceId}`;
        const existing = readStates.get(key);
        const expected = Number(value.expectedRevision);
        if (!existing && expected !== 0) throw new OrafoApiError(409, { code: 'PERSONAL_READ_STATE_REVISION_CONFLICT', message: '阅读位置修订已变化，请核对后再写入' });
        if (existing && existing.revision !== expected) throw new OrafoApiError(409, { code: 'PERSONAL_READ_STATE_REVISION_CONFLICT', message: '阅读位置修订已变化，请核对后再写入' });
        const next = { deviceId, anchorItemId: String(value.anchorItemId ?? ''), relativeOffset: Number(value.relativeOffset ?? 0), lastReadSeq: Number(value.lastReadSeq), revision: (existing?.revision ?? 0) + 1, updatedAt: NOW };
        readStates.set(key, next);
        return { readState: { conversationId, ...next } };
      }
    }
    if (path.includes('/events')) return { events: [] };
    if (path.endsWith('/inputs') && method === 'GET') return { inputs: [] };
    if (method === 'POST') return { accepted: true };
    throw new Error('Unexpected read');
  });
  return { conversations, readStates, request, http: { request } as Pick<Http, 'request'> };
}
function client(backend: ReturnType<typeof server>, options: ConstructorParameters<typeof PersonalAgentRuntimeClient>[2] = {}) {
  const values = [C, T, R, Q, CHILD]; let index = 0;
  return new PersonalAgentRuntimeClient('workspace:user', backend.http, { storage: storage(), id: () => values[index++] ?? crypto.randomUUID(), ...options });
}
afterEach(() => vi.useRealTimers());

const historyId = (index: number) => `99999999-9999-4999-8999-${index.toString(16).padStart(12, '0')}`;
const historyTurn = (index: number, state = 'succeeded'): PersonalTurn => ({ ...turn(state), id: historyId(index * 2 + 1000), text: `第${index}条原始请求`, createdAt: new Date(Date.UTC(2026, 9, 21, 0, 0, index)).toISOString(), run: { ...run(state), id: historyId(index * 2 + 1001) } });

describe('personal history pagination', () => {
  it.each(['disabled', 'quota'] as const)('blocks all admission before POST if the original pointer storage is %s, including after reconstruction', async kind => {
    const backend = server(), blocked = kind === 'disabled' ? null : { ...storage(), setItem: () => { throw new Error('quota'); } };
    const first = client(backend, { storage: blocked }); await first.initialize(); await expect(first.send({ text: '保留的首发' })).rejects.toThrow('没有提交请求'); first.dispose();
    const restored = client(backend, { storage: blocked }); await restored.initialize(); await expect(restored.send({ text: '保留的首发' })).rejects.toThrow('没有提交请求');
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); expect(backend.conversations.size).toBe(0); restored.dispose();
  });
  it('holds one controller preparation lock across compact/full views and freezes the original thread and scope', async () => {
    const backend = server({ conversation: head(C), turns: [] }); backend.conversations.set(Q, { conversation: head(Q), turns: [] });
    const agent = client(backend); await agent.initialize(); const prepared = deferred<void>(), scope = { projectId: P, branchId: B, targetObjectId: O };
    const sending = agent.send({ text: 'A话题原输入', scope }, () => prepared.promise);
    expect(agent.getSnapshot().working).toBe(true);
    await expect(agent.openConversation(Q)).rejects.toThrow('准备或提交');
    await expect(agent.newConversation()).rejects.toThrow('上一项操作');
    await expect(agent.send({ text: '另一个视图不应穿透' })).rejects.toThrow('上一项操作');
    scope.targetObjectId = Q; prepared.resolve(); await sending;
    const writes = backend.request.mock.calls.filter(([method, path]) => method === 'POST' && path.endsWith('/messages'));
    expect(writes).toHaveLength(1); expect(writes[0][1]).toBe(`${ROOT}/${C}/messages`); expect(writes[0][2]).toMatchObject({ targetObjectId: O, text: 'A话题原输入' });
    expect(backend.conversations.get(Q)?.turns).toHaveLength(0); agent.dispose();
  });
  it('does not dispatch after its preparing account is disposed', async () => {
    const backend = server({ conversation: head(), turns: [] }), agent = client(backend), prepared = deferred<void>(); await agent.initialize();
    const sending = agent.send({ text: '等待保存的原输入' }, () => prepared.promise).catch(error => error); agent.dispose(); prepared.resolve();
    expect((await sending).message).toContain('账户已切换'); expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true);
  });
  it('restores a first personal draft after thread creation while the message POST is blocked and reload never replays it', async () => {
    const pointers = storage(), base = storage(), drafts = { ...base, get length() { return base.data.size; }, key: (i: number) => [...base.data.keys()][i] ?? null };
    const scope = { namespace: 'workspace:user', threadId: 'new', surface: 'personal' as const }, text = '创建话题后尚未受理的完整原文🙂';
    const draft = new LocalConversationDraftStore(scope, drafts, 'first-page'); draft.setText(text);
    const backend = server(), fallback = backend.request.getMockImplementation()!, blocked = deferred<unknown>();
    backend.request.mockImplementation((m, p, body) => {
      if (m === 'POST' && p === ROOT) expect(new LocalConversationDraftStore({ ...scope, threadId: (body as { id: string }).id }, drafts, 'inspect').getSnapshot().text).toBe(text);
      return m === 'POST' && p.endsWith('/messages') ? blocked.promise : fallback(m, p, body);
    });
    const first = client(backend, { storage: pointers, beforeCreate: id => draft.copyToThread(id) }); await first.initialize();
    const sending = first.send({ text }).catch(() => undefined);
    await vi.waitFor(() => expect(backend.request.mock.calls.some(([m, p]) => m === 'POST' && p.endsWith('/messages'))).toBe(true));
    first.dispose(); const beforeReload = backend.request.mock.calls.length;
    const reloaded = client(backend, { storage: pointers }); await reloaded.initialize();
    expect(reloaded.getSnapshot().currentConversationId).toBe(C); expect(reloaded.getSnapshot().detail?.turns).toEqual([]);
    expect(new LocalConversationDraftStore({ ...scope, threadId: C }, drafts, 'reload').getSnapshot().text).toBe(text);
    expect(backend.request.mock.calls.slice(beforeReload).every(([method]) => method === 'GET')).toBe(true);
    expect(backend.conversations.get(C)?.turns).toHaveLength(0); reloaded.dispose(); blocked.reject(new Error('page closed')); await sending;
  });
  it('keeps the personal pointer unchanged if its first-draft copy cannot be saved', async () => {
    const backend = server(), pointers = storage(), agent = client(backend, { storage: pointers, beforeCreate: () => { throw new Error('draft unavailable'); } });
    await agent.initialize(); await expect(agent.send({ text: '原文' })).rejects.toThrow('draft unavailable');
    expect(agent.getSnapshot().currentConversationId).toBeNull(); expect(backend.request.mock.calls.every(([m]) => m === 'GET')).toBe(true); agent.dispose();
  });
  it('reads more than 100 conversations with opaque cursors, stable order and no repeated heads or writes', async () => {
    const heads = [head(), ...Array.from({ length: 125 }, (_, index) => ({ ...head(historyId(index + 1)), title: `旧对话${index}` }))];
    const backend = server({ conversation: head(), turns: [] }), fallback = backend.request.getMockImplementation()!;
    backend.request.mockImplementation(async (method, path, body) => {
      if (method === 'GET' && path === ROOT) return { conversations: heads.slice(0, 30), nextCursor: 'list/older?' };
      if (path === `${ROOT}?cursor=list%2Folder%3F`) return { conversations: [heads[0], ...heads.slice(30, 100)], nextCursor: 'last' };
      if (path === `${ROOT}?cursor=last`) return { conversations: heads.slice(100), nextCursor: null };
      return fallback(method, path, body);
    });
    const agent = client(backend); await agent.initialize();
    await agent.loadMoreConversations(); await agent.loadMoreConversations(); await agent.loadMoreConversations();
    expect(agent.getSnapshot().conversations.map(row => row.id)).toEqual(heads.map(row => row.id));
    expect(agent.getSnapshot().nextConversationsCursor).toBeNull();
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); agent.dispose();
  });

  it('retains all loaded old turns while refreshing the latest page and does not put message content in browser storage', async () => {
    const all = Array.from({ length: 131 }, (_, index) => historyTurn(index));
    const pointers = storage(), backend = server({ conversation: head(), turns: [] }), fallback = backend.request.getMockImplementation()!;
    let latest = all.slice(-50);
    backend.request.mockImplementation(async (method, path, body) => {
      if (path === `${ROOT}/${C}`) return { conversation: head(), turns: latest, olderCursor: 'older-1' };
      if (path === `${ROOT}/${C}?cursor=older-1`) return { conversation: head(), turns: all.slice(31, 82), olderCursor: 'older-2' };
      if (path === `${ROOT}/${C}?cursor=older-2`) return { conversation: head(), turns: all.slice(0, 32), olderCursor: null };
      return fallback(method, path, body);
    });
    const agent = client(backend, { storage: pointers }); await agent.initialize();
    await agent.loadOlderTurns(); await agent.loadOlderTurns();
    expect(agent.getSnapshot().detail?.turns.map(row => row.id)).toEqual(all.map(row => row.id));
    latest = [...all.slice(-49), historyTurn(131)]; await agent.refresh();
    expect(agent.getSnapshot().detail?.turns.map(row => row.id)).toEqual([...all, historyTurn(131)].map(row => row.id));
    expect(agent.getSnapshot().olderTurnsCursor).toBeNull();
    expect([...pointers.data.values()].join('')).not.toContain('原始请求');
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); agent.dispose();
  });

  it('opens a saved old conversation even when it is outside the first list page', async () => {
    const pointers = storage(), backend = server({ conversation: head(C), turns: [turn('succeeded')] }), fallback = backend.request.getMockImplementation()!;
    pointers.setItem('orafo:personal-runtime:v1:workspace:user', JSON.stringify({ conversationId: C }));
    backend.request.mockImplementation((method, path, body) => method === 'GET' && path === ROOT ? Promise.resolve({ conversations: [head(Q)], nextCursor: 'older' }) : fallback(method, path, body));
    const agent = client(backend, { storage: pointers }); await agent.initialize();
    expect(agent.getSnapshot().currentConversationId).toBe(C);
    expect(agent.getSnapshot().detail?.turns[0].id).toBe(T);
    expect(backend.request.mock.calls.some(([, path]) => path === `${ROOT}/${Q}`)).toBe(false); agent.dispose();
  });

  it('keeps prior pages after a failure, retries only the same cursor, and does not duplicate a concurrent page click', async () => {
    const backend = server({ conversation: head(), turns: [historyTurn(2)] }), fallback = backend.request.getMockImplementation()!, page = deferred<unknown>();
    let attempts = 0;
    backend.request.mockImplementation((method, path, body) => {
      if (path === `${ROOT}/${C}`) return Promise.resolve({ conversation: head(), turns: [historyTurn(2)], olderCursor: 'retry' });
      if (path === `${ROOT}/${C}?cursor=retry`) { attempts++; return attempts === 1 ? Promise.reject(new Error('offline')) : page.promise; }
      return fallback(method, path, body);
    });
    const agent = client(backend); await agent.initialize(); await agent.loadOlderTurns();
    expect(agent.getSnapshot().detail?.turns.map(row => row.id)).toEqual([historyTurn(2).id]);
    expect(agent.getSnapshot().olderTurnsError).toContain('已保留');
    const pending = agent.loadOlderTurns(); await agent.loadOlderTurns();
    expect(attempts).toBe(2); page.resolve({ conversation: head(), turns: [historyTurn(1)], olderCursor: null }); await pending;
    expect(agent.getSnapshot().detail?.turns.map(row => row.id)).toEqual([historyTurn(1).id, historyTurn(2).id]);
    expect(agent.getSnapshot().loadingOlderTurns).toBe(false); agent.dispose();
  });

  it('preserves content on expired history, requires an explicit fresh read and never joins a new snapshot automatically', async () => {
    const backend = server({ conversation: head(), turns: [] }), fallback = backend.request.getMockImplementation()!;
    let latestCursor = 'expired';
    backend.request.mockImplementation(async (method, path, body) => {
      if (path === `${ROOT}/${C}`) return { conversation: head(), turns: [historyTurn(4)], olderCursor: latestCursor };
      if (path.endsWith('?cursor=expired')) throw new OrafoApiError(410, { code: 'PERSONAL_HISTORY_CURSOR_EXPIRED', message: 'PRIVATE https://invalid' });
      if (path.endsWith('?cursor=fresh')) return { conversation: head(), turns: [historyTurn(3)], olderCursor: null };
      return fallback(method, path, body);
    });
    const agent = client(backend); await agent.initialize(); await agent.loadOlderTurns();
    const count = backend.request.mock.calls.length; await agent.loadOlderTurns();
    expect(backend.request.mock.calls).toHaveLength(count);
    expect(agent.getSnapshot().turnsCursorExpired).toBe(true);
    expect(agent.getSnapshot().olderTurnsError).not.toContain('PRIVATE');
    expect(agent.getSnapshot().detail?.turns[0].id).toBe(historyTurn(4).id);
    latestCursor = 'fresh'; await agent.refresh();
    expect(agent.getSnapshot().turnsCursorExpired).toBe(false);
    expect(agent.getSnapshot().olderTurnsCursor).toBe('fresh'); await agent.loadOlderTurns();
    expect(agent.getSnapshot().detail?.turns.map(row => row.id)).toEqual([historyTurn(3).id, historyTurn(4).id]); agent.dispose();
  });

  it('cannot append a late old page to another conversation or a disposed account', async () => {
    const backend = server({ conversation: head(), turns: [] }), fallback = backend.request.getMockImplementation()!, page = deferred<unknown>();
    backend.conversations.set(Q, { conversation: head(Q), turns: [] });
    backend.request.mockImplementation((method, path, body) => {
      if (path === `${ROOT}/${C}`) return Promise.resolve({ conversation: head(), turns: [historyTurn(4)], olderCursor: 'late' });
      if (path.endsWith('?cursor=late')) return page.promise;
      return fallback(method, path, body);
    });
    const agent = client(backend); await agent.initialize(); const pending = agent.loadOlderTurns(); await agent.openConversation(Q);
    page.resolve({ conversation: head(), turns: [historyTurn(1)], olderCursor: null }); await pending;
    expect(agent.getSnapshot().detail?.conversation.id).toBe(Q); expect(agent.getSnapshot().detail?.turns).toEqual([]);
    await agent.openConversation(C); const otherPage = deferred<unknown>();
    backend.request.mockImplementation((method, path, body) => path.endsWith('?cursor=late') ? otherPage.promise : fallback(method, path, body));
    const accountRead = agent.loadOlderTurns(); agent.dispose(); otherPage.resolve({ conversation: head(), turns: [historyTurn(0)] }); await accountRead;
    expect(agent.getSnapshot().detail?.turns.map(row => row.id)).toEqual([historyTurn(4).id]);
  });

  it('does not let a stale older-page duplicate roll back a newer refresh of that turn', async () => {
    const backend = server({ conversation: head(), turns: [] }), fallback = backend.request.getMockImplementation()!, page = deferred<unknown>();
    let projected = historyTurn(2, 'running');
    backend.request.mockImplementation((method, path, body) => {
      if (path === `${ROOT}/${C}`) return Promise.resolve({ conversation: head(), turns: [projected], olderCursor: 'older' });
      if (path.endsWith('?cursor=older')) return page.promise;
      return fallback(method, path, body);
    });
    const agent = client(backend); await agent.initialize(); const pending = agent.loadOlderTurns();
    projected = historyTurn(2, 'succeeded'); await agent.refresh();
    page.resolve({ conversation: head(), turns: [historyTurn(1), historyTurn(2, 'running')], olderCursor: null }); await pending;
    expect(agent.getSnapshot().detail?.turns.find(row => row.id === projected.id)?.run.state).toBe('succeeded');
    expect(agent.getSnapshot().detail?.turns).toHaveLength(2); agent.dispose();
  });

  it('ignores a delayed list page after explicitly refreshing the list and rejects a non-advancing cursor', async () => {
    const backend = server({ conversation: head(), turns: [] }), fallback = backend.request.getMockImplementation()!, page = deferred<unknown>();
    let listCursor: string | null = 'old-list';
    backend.request.mockImplementation((method, path, body) => {
      if (path === ROOT) return Promise.resolve({ conversations: [head()], nextCursor: listCursor });
      if (path.endsWith('?cursor=old-list')) return page.promise;
      if (path.endsWith('?cursor=stuck')) return Promise.resolve({ conversations: [head(Q)], nextCursor: 'stuck' });
      return fallback(method, path, body);
    });
    const agent = client(backend); await agent.initialize(); const pending = agent.loadMoreConversations(); listCursor = 'stuck'; await agent.refreshConversations();
    page.resolve({ conversations: [head(Q)], nextCursor: null }); await pending;
    expect(agent.getSnapshot().conversations.map(row => row.id)).toEqual([C]); await agent.loadMoreConversations();
    expect(agent.getSnapshot().conversations.map(row => row.id)).toEqual([C]);
    expect(agent.getSnapshot().conversationsError).toContain('没有前进'); agent.dispose();
  });

  it.each(['revision', 'updatedAt'] as const)('keeps a newer run and candidate read from an older page when a stale tail arrives later: %s', async (versionKind) => {
    const initial = historyTurn(2), backend = server({ conversation: head(), turns: [] }), fallback = backend.request.getMockImplementation()!, tail = deferred<unknown>();
    const earlier = '2026-10-21T00:00:00.000Z', later = '2026-10-21T00:01:00.000Z';
    const stale = { ...initial, run: { ...initial.run, state: 'running', updatedAt: earlier, ...(versionKind === 'revision' ? { revision: 2 } : {}) }, proposals: [{ ...proposal(), state: 'confirmed' as const, childRun: { ...run('running'), id: CHILD, updatedAt: earlier, ...(versionKind === 'revision' ? { revision: 4 } : {}) }, deliveryState: 'producing' as const }] };
    const fresh = { ...stale, run: { ...stale.run, state: 'succeeded', updatedAt: later, ...(versionKind === 'revision' ? { revision: 3 } : {}) }, proposals: [{ ...stale.proposals[0], childRun: { ...stale.proposals[0].childRun, state: 'succeeded', updatedAt: later, ...(versionKind === 'revision' ? { revision: 5 } : {}) }, deliveryState: 'candidate_ready' as const, artifactRefs: ['asset:retained-original'] }] };
    let tailRead = false;
    backend.request.mockImplementation((method, path, body) => {
      if (path === `${ROOT}/${C}`) return tailRead ? tail.promise : Promise.resolve({ conversation: head(), turns: [stale], olderCursor: 'fresh-page' });
      if (path.endsWith('?cursor=fresh-page')) return Promise.resolve({ conversation: head(), turns: [historyTurn(1), fresh], olderCursor: null });
      return fallback(method, path, body);
    });
    const agent = client(backend); await agent.initialize(); tailRead = true; const pending = agent.refresh(); await agent.loadOlderTurns();
    tail.resolve({ conversation: head(), turns: [stale], olderCursor: 'unused-new-snapshot' }); await pending;
    const retained = agent.getSnapshot().detail?.turns.find(row => row.id === initial.id)!;
    expect(retained.run.state).toBe('succeeded'); expect(retained.proposals[0].deliveryState).toBe('candidate_ready');
    expect(retained.proposals[0].childRun?.state).toBe('succeeded'); expect(retained.proposals[0].artifactRefs).toEqual(['asset:retained-original']); agent.dispose();
  });

  it('reconciles an unknown original submission outside the latest page by its exact turn ID without sending it again', async () => {
    const pointers = storage(), backend = server({ conversation: head(), turns: [historyTurn(100)] }), fallback = backend.request.getMockImplementation()!;
    pointers.setItem('orafo:personal-runtime:v1:workspace:user', JSON.stringify({ conversationId: C, pendingSubmissions: [{ kind: 'message', conversationId: C, turnId: T, runId: R }] }));
    backend.request.mockImplementation((method, path, body) => path === `${ROOT}/${C}/turns/${T}` ? Promise.resolve({ turn: turn('succeeded') }) : fallback(method, path, body));
    const agent = client(backend, { storage: pointers }); await agent.initialize();
    expect(agent.getSnapshot().unknownSubmission).toBeNull();
    expect(agent.getSnapshot().detail?.turns.some(row => row.id === T && row.run.id === R)).toBe(true);
    expect(backend.request.mock.calls.some(([, path]) => path === `${ROOT}/${C}/turns/${T}`)).toBe(true);
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); agent.dispose();
  });

  it('keeps unknown admission on missing or mismatched single-turn receipts instead of interpreting a page gap as failure', async () => {
    const pointers = storage(), backend = server({ conversation: head(), turns: [historyTurn(100)] }), fallback = backend.request.getMockImplementation()!;
    pointers.setItem('orafo:personal-runtime:v1:workspace:user', JSON.stringify({ conversationId: C, pendingSubmissions: [{ kind: 'message', conversationId: C, turnId: T, runId: R }] }));
    let receipt: unknown = null;
    backend.request.mockImplementation((method, path, body) => path === `${ROOT}/${C}/turns/${T}` ? receipt ? Promise.resolve({ turn: receipt }) : Promise.reject(new OrafoApiError(404, { code: 'not_found', message: 'missing' })) : fallback(method, path, body));
    const agent = client(backend, { storage: pointers }); await agent.initialize();
    expect(agent.getSnapshot().unknownSubmission?.runId).toBe(R); receipt = { ...turn('failed'), run: { ...run('failed'), id: CHILD } };
    await agent.refresh(); expect(agent.getSnapshot().unknownSubmission?.runId).toBe(R);
    expect(agent.getSnapshot().detail?.turns.some(row => row.id === T)).toBe(false);
    await expect(agent.send({ text: '不可重派' })).rejects.toThrow('已保留原编号');
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); agent.dispose();
  });

  it('finds the parent turn of an old image control through the exact child Run and reads only the original control receipt', async () => {
    const pointers = storage(), backend = server({ conversation: head(), turns: [historyTurn(100)] }), fallback = backend.request.getMockImplementation()!;
    pointers.setItem('orafo:personal-runtime:v1:workspace:user', JSON.stringify({ conversationId: C, pendingControls: [{ conversationId: C, runId: CHILD, messageId: Q, kind: 'pause', baselineRevision: 4 }] }));
    const original = { ...turn('succeeded'), proposals: [{ ...proposal(), state: 'confirmed' as const, childRun: { ...run('paused'), id: CHILD, revision: 5 }, deliveryState: 'producing' as const }] };
    backend.request.mockImplementation((method, path, body) => {
      if (path === `${ROOT}/${C}/turns/by-run/${CHILD}`) return Promise.resolve({ turn: original });
      if (path === `/runtime/runs/${CHILD}/inputs`) return Promise.resolve({ inputs: [{ runId: CHILD, messageId: Q, kind: 'pause', receipt: 'applied' }] });
      return fallback(method, path, body);
    });
    const agent = client(backend, { storage: pointers }); await agent.initialize();
    expect(agent.getSnapshot().pendingRunIds).toEqual([]);
    expect(agent.getSnapshot().detail?.turns.find(row => row.id === T)?.proposals[0].childRun?.id).toBe(CHILD);
    expect(backend.request.mock.calls.some(([, path]) => path === `/runtime/runs/${CHILD}/inputs`)).toBe(true);
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); agent.dispose();
  });

  it.each(['refresh', 'open'] as const)('can explicitly reconcile an original control outside the tail after automatic reads are exhausted: %s', async (action) => {
    vi.useFakeTimers();
    const pointers = storage(), backend = server({ conversation: head(), turns: [historyTurn(100)] }), fallback = backend.request.getMockImplementation()!;
    pointers.setItem('orafo:personal-runtime:v1:workspace:user', JSON.stringify({ conversationId: C, pendingControls: [{ conversationId: C, runId: R, messageId: Q, kind: 'pause', baselineRevision: 5 }] }));
    let available = false;
    const originalPath = `${ROOT}/${C}/turns/by-run/${R}`;
    backend.request.mockImplementation((method, path, body) => {
      if (path === originalPath) return available ? Promise.resolve({ turn: { ...turn('paused'), run: { ...run('paused'), revision: 6 } } }) : Promise.reject(new OrafoApiError(404, { code: 'not_found', message: 'missing' }));
      if (path === `/runtime/runs/${R}/inputs`) return Promise.resolve({ inputs: [{ runId: R, messageId: Q, kind: 'pause', receipt: 'applied' }] });
      return fallback(method, path, body);
    });
    const agent = client(backend, { storage: pointers, pollMs: 50 }); await agent.initialize();
    await vi.advanceTimersByTimeAsync(2000);
    const reads = backend.request.mock.calls.length, exactReads = backend.request.mock.calls.filter(([, path]) => path === originalPath).length;
    expect(exactReads).toBe(20); expect(agent.getSnapshot().pendingRunIds).toEqual([R]);
    await vi.advanceTimersByTimeAsync(2000); expect(backend.request.mock.calls).toHaveLength(reads);
    available = true;
    if (action === 'refresh') await agent.refresh(); else await agent.openConversation(C);
    expect(backend.request.mock.calls.filter(([, path]) => path === originalPath)).toHaveLength(exactReads + 1);
    expect(agent.getSnapshot().pendingRunIds).toEqual([]); expect(agent.getSnapshot().error).toBeNull();
    expect(agent.getSnapshot().detail?.turns.find(row => row.id === T)?.run.state).toBe('paused');
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); agent.dispose();
  });

  it('uses only actual page IDs to detect a tail gap even when both tails hydrate the same older control turn', async () => {
    const pointers = storage(), backend = server({ conversation: head(), turns: [] }), fallback = backend.request.getMockImplementation()!;
    const all = Array.from({ length: 150 }, (_, index) => historyTurn(index));
    pointers.setItem('orafo:personal-runtime:v1:workspace:user', JSON.stringify({ conversationId: C, pendingControls: [{ conversationId: C, runId: R, messageId: Q, kind: 'resume', baselineRevision: 5 }] }));
    let latest = all.slice(0, 50), cursor = 'before-first';
    backend.request.mockImplementation((method, path, body) => {
      if (path === `${ROOT}/${C}`) return Promise.resolve({ conversation: head(), turns: latest, olderCursor: cursor });
      if (path === `${ROOT}/${C}/turns/by-run/${R}`) return Promise.resolve({ turn: { ...turn('paused'), run: { ...run('paused'), revision: 5 } } });
      if (path === `/runtime/runs/${R}/inputs`) return Promise.resolve({ inputs: [{ runId: R, messageId: Q, kind: 'resume', receipt: 'received' }] });
      if (path.endsWith('?cursor=missing-middle')) return Promise.resolve({ conversation: head(), turns: all.slice(50, 100), olderCursor: 'before-first' });
      return fallback(method, path, body);
    });
    const agent = client(backend, { storage: pointers }); agent.setPolling(false); await agent.initialize();
    expect(agent.getSnapshot().detail?.turns).toHaveLength(51);
    latest = all.slice(100); cursor = 'missing-middle'; await agent.refresh();
    expect(agent.getSnapshot().olderTurnsCursor).toBe('missing-middle');
    expect(agent.getSnapshot().detail?.turns).toHaveLength(101);
    await agent.loadOlderTurns();
    expect(agent.getSnapshot().detail?.turns.filter(row => row.id !== T).map(row => row.id)).toEqual(all.map(row => row.id));
    expect(agent.getSnapshot().pendingRunIds).toEqual([R]);
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); agent.dispose();
  });

  it('does not count an accepted message receipt as loaded page coverage when the next tail skips intervening turns', async () => {
    const backend = server({ conversation: head(), turns: [] }), fallback = backend.request.getMockImplementation()!;
    const all = Array.from({ length: 150 }, (_, index) => historyTurn(index));
    let latest = all.slice(0, 50), cursor = 'before-first';
    backend.request.mockImplementation((method, path, body) => {
      if (path === `${ROOT}/${C}`) return Promise.resolve({ conversation: head(), turns: latest, olderCursor: cursor });
      if (path.endsWith('?cursor=missing-middle')) return Promise.resolve({ conversation: head(), turns: all.slice(50, 100), olderCursor: 'before-first' });
      return fallback(method, path, body);
    });
    const messageIds = [all[149].id, all[149].run.id];
    const agent = client(backend, { id: () => messageIds.shift()! }); agent.setPolling(false); await agent.initialize();
    await agent.send({ text: '新的一轮' }); expect(agent.getSnapshot().olderTurnsCursor).toBe('before-first');
    latest = all.slice(100); cursor = 'missing-middle'; await agent.refresh();
    expect(agent.getSnapshot().olderTurnsCursor).toBe('missing-middle'); await agent.loadOlderTurns();
    expect(agent.getSnapshot().detail?.turns.map(row => row.id)).toEqual(all.map(row => row.id)); agent.dispose();
  });

  it('orders RFC3339Nano page turns by the instant with microseconds, nanoseconds and stable ID ties', async () => {
    const backend = server({ conversation: head(), turns: [] }), fallback = backend.request.getMockImplementation()!;
    const zero = { ...historyTurn(4), createdAt: '2026-10-21T00:00:00Z' };
    const micro = { ...historyTurn(3), createdAt: '2026-10-21T00:00:00.000001Z' };
    const nano = { ...historyTurn(2), createdAt: '2026-10-21T00:00:00.000001001Z' };
    const tiedByOffset = { ...historyTurn(1), createdAt: '2026-10-20T17:00:00.000001001-07:00' };
    backend.request.mockImplementation((method, path, body) => {
      if (path === `${ROOT}/${C}`) return Promise.resolve({ conversation: head(), turns: [nano], olderCursor: 'precise' });
      if (path.endsWith('?cursor=precise')) return Promise.resolve({ conversation: head(), turns: [zero, micro, tiedByOffset], olderCursor: null });
      return fallback(method, path, body);
    });
    const agent = client(backend); await agent.initialize(); await agent.loadOlderTurns();
    expect(agent.getSnapshot().detail?.turns.map(row => row.id)).toEqual([zero.id, micro.id, tiedByOffset.id, nano.id]); agent.dispose();
  });

  it('places a newly accepted turn after prior turns by immutable history order even if its transaction timestamp is older', async () => {
    const original = { ...historyTurn(0), historyOrder: '10' };
    const backend = server({ conversation: head(), turns: [original] }), fallback = backend.request.getMockImplementation()!;
    backend.request.mockImplementation(async (method, path, body) => {
      const result = await fallback(method, path, body);
      return method === 'POST' && path.endsWith('/messages') ? { ...result as object, turn: { ...(result as { turn: PersonalTurn }).turn, historyOrder: '11' } } : result;
    });
    const agent = client(backend); agent.setPolling(false); await agent.initialize(); await agent.send({ text: '后受理但事务更早开始' });
    const turns = agent.getSnapshot().detail!.turns;
    expect(turns.map(row => row.text)).toEqual([original.text, '后受理但事务更早开始']);
    expect(turns[1].createdAt < turns[0].createdAt).toBe(true); agent.dispose();
  });

  it('compares history order as decimal strings beyond the JavaScript safe integer range and across digit lengths', async () => {
    const backend = server({ conversation: head(), turns: [] }), fallback = backend.request.getMockImplementation()!;
    const rows = [
      { ...historyTurn(4), historyOrder: '9007199254740992' },
      { ...historyTurn(3), historyOrder: '9007199254740993' },
      { ...historyTurn(2), historyOrder: '9999999999999999' },
      { ...historyTurn(1), historyOrder: '10000000000000000' },
    ];
    backend.request.mockImplementation((method, path, body) => {
      if (path === `${ROOT}/${C}`) return Promise.resolve({ conversation: head(), turns: rows.slice(-1), olderCursor: 'ordered' });
      if (path.endsWith('?cursor=ordered')) return Promise.resolve({ conversation: head(), turns: rows.slice(0, -1), olderCursor: null });
      return fallback(method, path, body);
    });
    const agent = client(backend); await agent.initialize(); await agent.loadOlderTurns();
    expect(agent.getSnapshot().detail?.turns.map(row => row.id)).toEqual(rows.map(row => row.id)); agent.dispose();
  });

  it.each(['0', '01', '-1', '+1', '1e3', '', 1, null])('rejects an invalid optional history order while retaining the loaded page: %j', async (historyOrder) => {
    const backend = server({ conversation: head(), turns: [historyTurn(2)] }), fallback = backend.request.getMockImplementation()!;
    let invalid = false;
    backend.request.mockImplementation((method, path, body) => path === `${ROOT}/${C}` && invalid ? Promise.resolve({ conversation: head(), turns: [{ ...historyTurn(1), historyOrder }] }) : fallback(method, path, body));
    const agent = client(backend); await agent.initialize(); invalid = true; await agent.refresh();
    expect(agent.getSnapshot().detail?.turns.map(row => row.id)).toEqual([historyTurn(2).id]);
    expect(agent.getSnapshot().error).toContain('顺序'); agent.dispose();
  });

  it('rejects a different immutable order for the same turn and preserves the prior identity and cursor', async () => {
    const original = { ...historyTurn(2), historyOrder: '20' };
    const backend = server({ conversation: head(), turns: [] }), fallback = backend.request.getMockImplementation()!;
    backend.request.mockImplementation((method, path, body) => {
      if (path === `${ROOT}/${C}`) return Promise.resolve({ conversation: head(), turns: [original], olderCursor: 'same-turn' });
      if (path.endsWith('?cursor=same-turn')) return Promise.resolve({ conversation: head(), turns: [{ ...original, historyOrder: '21', run: { ...original.run, state: 'failed' } }], olderCursor: null });
      return fallback(method, path, body);
    });
    const agent = client(backend); await agent.initialize(); await agent.loadOlderTurns();
    expect(agent.getSnapshot().detail?.turns[0]).toMatchObject(original);
    expect(agent.getSnapshot().olderTurnsError).toContain('顺序'); expect(agent.getSnapshot().olderTurnsCursor).toBe('same-turn'); agent.dispose();
  });

  it('retains a known history order when a legacy response omits it and still merges its fresh Run receipt', async () => {
    const original = { ...historyTurn(2, 'running'), historyOrder: '20' };
    const backend = server({ conversation: head(), turns: [original] });
    const agent = client(backend); agent.setPolling(false); await agent.initialize();
    backend.conversations.get(C)!.turns = [historyTurn(2, 'succeeded')]; await agent.refresh();
    expect(agent.getSnapshot().detail?.turns[0]).toMatchObject({ historyOrder: '20', run: { state: 'succeeded' } }); agent.dispose();
  });

  it.each(['2026-10-21T00:00:00.000001Z', '2026-10-21T00:00:00.000000001Z'])('does not roll back a newer sub-millisecond Run or child receipt when a stale tail arrives: %s', async (updatedAt) => {
    const initial = historyTurn(2), backend = server({ conversation: head(), turns: [] }), fallback = backend.request.getMockImplementation()!, tail = deferred<unknown>();
    const stale = { ...initial, run: { ...initial.run, state: 'running', updatedAt: '2026-10-21T00:00:00Z' }, proposals: [{ ...proposal(), state: 'confirmed' as const, childRun: { ...run('running'), id: CHILD, updatedAt: '2026-10-21T00:00:00Z' }, deliveryState: 'producing' as const }] };
    const fresh = { ...stale, run: { ...stale.run, state: 'succeeded', updatedAt }, proposals: [{ ...stale.proposals[0], childRun: { ...stale.proposals[0].childRun, state: 'succeeded', updatedAt }, deliveryState: 'candidate_ready' as const, artifactRefs: ['asset:precise-receipt'] }] };
    let refreshing = false;
    backend.request.mockImplementation((method, path, body) => {
      if (path === `${ROOT}/${C}`) return refreshing ? tail.promise : Promise.resolve({ conversation: head(), turns: [stale], olderCursor: 'precise-state' });
      if (path.endsWith('?cursor=precise-state')) return Promise.resolve({ conversation: head(), turns: [fresh], olderCursor: null });
      return fallback(method, path, body);
    });
    const agent = client(backend); agent.setPolling(false); await agent.initialize(); refreshing = true;
    const pending = agent.refresh(); await agent.loadOlderTurns(); tail.resolve({ conversation: head(), turns: [stale], olderCursor: 'unused' }); await pending;
    const retained = agent.getSnapshot().detail?.turns.find(row => row.id === initial.id)!;
    expect(retained.run.state).toBe('succeeded'); expect(retained.proposals[0].childRun?.state).toBe('succeeded');
    expect(retained.proposals[0].deliveryState).toBe('candidate_ready'); expect(retained.proposals[0].artifactRefs).toEqual(['asset:precise-receipt']); agent.dispose();
  });

  it.each([{ status: 401, code: 'unauthorized' }, { status: 403, code: 'forbidden' }, { status: 409, code: 'AUTH_REVOKED' }])('clears private history on access loss and cannot resurrect it with a late old page: $code', async ({ status, code }) => {
    vi.useFakeTimers();
    const pointers = storage(), backend = server({ conversation: head(), turns: [] }), fallback = backend.request.getMockImplementation()!, page = deferred<unknown>();
    pointers.setItem('orafo:personal-runtime:v1:workspace:user', JSON.stringify({ conversationId: C, pendingSubmissions: [{ kind: 'message', conversationId: C, turnId: T, runId: R }], pendingControls: [{ conversationId: C, runId: R, messageId: Q, kind: 'resume', baselineRevision: 1 }] }));
    let denied = false;
    backend.request.mockImplementation((method, path, body) => {
      if (path === `${ROOT}/${C}`) return denied ? Promise.reject(new OrafoApiError(status, { code, message: 'PRIVATE_SERVER_DETAIL' })) : Promise.resolve({ conversation: { ...head(), title: 'PRIVATE_TITLE' }, turns: [{ ...historyTurn(100, 'running'), text: 'PRIVATE_BODY' }], olderCursor: 'private-old-page' });
      if (path.endsWith('?cursor=private-old-page')) return page.promise;
      if (path.includes('/turns/')) return Promise.reject(new OrafoApiError(404, { code: 'not_found', message: 'missing' }));
      return fallback(method, path, body);
    });
    const agent = client(backend, { storage: pointers, pollMs: 50 }); await agent.initialize();
    const pending = agent.loadOlderTurns(); denied = true; await agent.refresh();
    expect(agent.getSnapshot().accessRevoked).toBe(true); expect(agent.getSnapshot().detail).toBeNull();
    expect(agent.getSnapshot().conversations).toEqual([]); expect(agent.getSnapshot().events).toEqual({});
    expect(agent.getSnapshot().unknownSubmission?.runId).toBe(R); expect(agent.getSnapshot().pendingRunIds).toEqual([R]);
    page.resolve({ conversation: head(), turns: [{ ...historyTurn(1), text: 'PRIVATE_LATE_BODY' }], olderCursor: null }); await pending;
    expect(JSON.stringify(agent.getSnapshot())).not.toContain('PRIVATE_');
    const count = backend.request.mock.calls.length;
    await vi.advanceTimersByTimeAsync(1000); await agent.refresh(); await agent.refreshConversations(); await agent.openConversation(C); await agent.loadOlderTurns();
    expect(backend.request.mock.calls).toHaveLength(count);
    await expect(agent.newConversation()).rejects.toThrow('权限已失效');
    expect([...pointers.data.values()].join('')).toContain(R); expect([...pointers.data.values()].join('')).not.toContain('PRIVATE_');
    denied = false; await agent.initialize(); expect(agent.getSnapshot().accessRevoked).toBe(false);
    expect(agent.getSnapshot().detail?.conversation.id).toBe(C);
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); agent.dispose();
  });

  it('does not let an older list page refill private titles after a current read revokes access', async () => {
    const backend = server({ conversation: head(), turns: [] }), fallback = backend.request.getMockImplementation()!, page = deferred<unknown>();
    let denied = false;
    backend.request.mockImplementation((method, path, body) => {
      if (path === ROOT) return Promise.resolve({ conversations: [head()], nextCursor: 'late-private-list' });
      if (path.endsWith('?cursor=late-private-list')) return page.promise;
      if (path === `${ROOT}/${C}` && denied) return Promise.reject(new OrafoApiError(403, { code: 'forbidden', message: 'revoked' }));
      return fallback(method, path, body);
    });
    const agent = client(backend); await agent.initialize(); const pending = agent.loadMoreConversations(); denied = true; await agent.refresh();
    page.resolve({ conversations: [{ ...head(Q), title: 'PRIVATE_LATE_TITLE' }], nextCursor: null }); await pending;
    expect(agent.getSnapshot().conversations).toEqual([]); expect(agent.getSnapshot().detail).toBeNull(); expect(agent.getSnapshot().accessRevoked).toBe(true); agent.dispose();
  });
});

describe('server personal agent runtime', () => {
  it('creates a workspace conversation and sends explicit memory opt-out without a fabricated project', async () => {
    const backend = server(), agent = client(backend);
    await agent.initialize();
    await agent.send({ text: '自由讨论', useMemories: false });
    expect(backend.request.mock.calls.filter(([method]) => method === 'POST')).toEqual([
      ['POST', ROOT, { id: C }, {}, { keepalive: true }],
      ['POST', `${ROOT}/${C}/messages`, { id: T, runId: R, text: '自由讨论', useMemories: false }, {}, { keepalive: true }],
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


describe('personal conversation read-state hooks', () => {
  const DEVICE = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';

  it('GETs read-state after open with stable deviceId and exposes tip without forcing scroll', async () => {
    const other = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
    const backend = server({ conversation: head(), turns: [{ ...turn('succeeded'), historyOrder: '3' }] });
    backend.readStates.set(`${C}:${other}`, { deviceId: other, anchorItemId: T, relativeOffset: 0, lastReadSeq: 7, revision: 2, updatedAt: NOW });
    const agent = client(backend, { deviceId: DEVICE });
    await agent.initialize();
    expect(agent.getSnapshot().readTip).toEqual({ lastReadSeq: 7, deviceId: other, updatedAt: NOW });
    expect(agent.getSnapshot().readState).toBeNull();
    const get = backend.request.mock.calls.find(([method, path]) => method === 'GET' && String(path).includes('/read-state'));
    expect(get?.[1]).toBe(`${ROOT}/${C}/read-state?deviceId=${DEVICE}`);
    agent.dispose();
  });

  it('PUTs device tip through latest historyOrder with CAS and skips duplicate advances', async () => {
    const backend = server({ conversation: head(), turns: [{ ...turn('succeeded'), historyOrder: '4' }] });
    const agent = client(backend, { deviceId: DEVICE });
    await agent.initialize();
    await agent.reportReadThrough(T);
    expect(agent.getSnapshot().readState).toMatchObject({ conversationId: C, deviceId: DEVICE, anchorItemId: T, lastReadSeq: 4, revision: 1 });
    const put = backend.request.mock.calls.find(([method, path]) => method === 'PUT' && String(path).endsWith('/read-state'));
    expect(put?.[2]).toEqual({ expectedRevision: 0, deviceId: DEVICE, anchorItemId: T, lastReadSeq: 4, relativeOffset: 0 });
    const putsBefore = backend.request.mock.calls.filter(([method, path]) => method === 'PUT' && String(path).endsWith('/read-state')).length;
    await agent.reportReadThrough(T);
    const putsAfter = backend.request.mock.calls.filter(([method, path]) => method === 'PUT' && String(path).endsWith('/read-state')).length;
    expect(putsAfter).toBe(putsBefore);
    agent.dispose();
  });

  it('retries PUT once after PERSONAL_READ_STATE_REVISION_CONFLICT', async () => {
    const backend = server({ conversation: head(), turns: [{ ...turn('succeeded'), historyOrder: '5' }] });
    const agent = client(backend, { deviceId: DEVICE });
    await agent.initialize();
    const fallback = backend.request.getMockImplementation()!;
    let puts = 0;
    backend.request.mockImplementation((method, path, body) => {
      if (method === 'PUT' && String(path).endsWith('/read-state')) {
        puts += 1;
        if (puts === 1) {
          backend.readStates.set(`${C}:${DEVICE}`, { deviceId: DEVICE, anchorItemId: T, relativeOffset: 0, lastReadSeq: 2, revision: 9, updatedAt: NOW });
          return Promise.reject(new OrafoApiError(409, { code: 'PERSONAL_READ_STATE_REVISION_CONFLICT', message: '阅读位置修订已变化，请核对后再写入' }));
        }
      }
      return fallback(method, path, body);
    });
    await agent.reportReadThrough(T);
    expect(puts).toBe(2);
    expect(agent.getSnapshot().readState).toMatchObject({ lastReadSeq: 5, revision: 10, deviceId: DEVICE });
    agent.dispose();
  });

  it('does not invent lastReadSeq when historyOrder is missing', async () => {
    const backend = server({ conversation: head(), turns: [turn('succeeded')] });
    const agent = client(backend, { deviceId: DEVICE });
    await agent.initialize();
    await agent.reportReadThrough(T);
    expect(backend.request.mock.calls.some(([method, path]) => method === 'PUT' && String(path).endsWith('/read-state'))).toBe(false);
    agent.dispose();
  });
});



describe('personal read-state same-seq continuous persist PUT (Batch P)', () => {
  const DEVICE = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';

  it('PUTs same lastReadSeq when relativeOffset changes', async () => {
    const backend = server({ conversation: head(), turns: [{ ...turn('succeeded'), historyOrder: '4' }] });
    const agent = client(backend, { deviceId: DEVICE });
    await agent.initialize();
    await agent.reportReadThrough(T, 0.1);
    const putsBefore = backend.request.mock.calls.filter(([method, path]) => method === 'PUT' && String(path).endsWith('/read-state')).length;
    const result = await agent.reportReadThrough(T, 0.55);
    const putsAfter = backend.request.mock.calls.filter(([method, path]) => method === 'PUT' && String(path).endsWith('/read-state')).length;
    expect(putsAfter).toBe(putsBefore + 1);
    expect(result).toMatchObject({ status: 'applied', sameSeq: true, relativeOffset: 0.55, lastReadSeq: 4 });
    expect(agent.getSnapshot().readState).toMatchObject({ lastReadSeq: 4, relativeOffset: 0.55 });
    const lastPut = [...backend.request.mock.calls].reverse().find(([method, path]) => method === 'PUT' && String(path).endsWith('/read-state'));
    expect(lastPut?.[2]).toMatchObject({ lastReadSeq: 4, relativeOffset: 0.55, expectedRevision: 1 });
    agent.dispose();
  });

  it('skips true duplicate same-seq same-offset PUT (honest skipped)', async () => {
    const backend = server({ conversation: head(), turns: [{ ...turn('succeeded'), historyOrder: '4' }] });
    const agent = client(backend, { deviceId: DEVICE });
    await agent.initialize();
    await agent.reportReadThrough(T, 0.25);
    const putsBefore = backend.request.mock.calls.filter(([method, path]) => method === 'PUT' && String(path).endsWith('/read-state')).length;
    const result = await agent.reportReadThrough(T, 0.25);
    const putsAfter = backend.request.mock.calls.filter(([method, path]) => method === 'PUT' && String(path).endsWith('/read-state')).length;
    expect(putsAfter).toBe(putsBefore);
    expect(result).toEqual({ status: 'skipped', reason: 'duplicate' });
    agent.dispose();
  });

  it('retries same-seq offset PUT after PERSONAL_READ_STATE_REVISION_CONFLICT', async () => {
    const backend = server({ conversation: head(), turns: [{ ...turn('succeeded'), historyOrder: '5' }] });
    const agent = client(backend, { deviceId: DEVICE });
    await agent.initialize();
    await agent.reportReadThrough(T, 0.1);
    const fallback = backend.request.getMockImplementation()!;
    let puts = 0;
    backend.request.mockImplementation((method, path, body) => {
      if (method === 'PUT' && String(path).endsWith('/read-state')) {
        puts += 1;
        if (puts === 1) {
          backend.readStates.set(`${C}:${DEVICE}`, { deviceId: DEVICE, anchorItemId: T, relativeOffset: 0.1, lastReadSeq: 5, revision: 9, updatedAt: NOW });
          return Promise.reject(new OrafoApiError(409, { code: 'PERSONAL_READ_STATE_REVISION_CONFLICT', message: 'revision conflict' }));
        }
      }
      return fallback(method, path, body);
    });
    const result = await agent.reportReadThrough(T, 0.7);
    expect(puts).toBe(2);
    expect(result).toMatchObject({ status: 'applied', sameSeq: true, relativeOffset: 0.7, lastReadSeq: 5 });
    expect(agent.getSnapshot().readState).toMatchObject({ lastReadSeq: 5, relativeOffset: 0.7, revision: 10 });
    agent.dispose();
  });

  it('returns conflict remote_ahead without overwriting older seq', async () => {
    const backend = server({ conversation: head(), turns: [{ ...turn('succeeded'), historyOrder: '3' }] });
    const agent = client(backend, { deviceId: DEVICE });
    await agent.initialize();
    const fallback = backend.request.getMockImplementation()!;
    let puts = 0;
    backend.request.mockImplementation((method, path, body) => {
      if (method === 'PUT' && String(path).endsWith('/read-state')) {
        puts += 1;
        if (puts === 1) {
          backend.readStates.set(`${C}:${DEVICE}`, { deviceId: DEVICE, anchorItemId: T, relativeOffset: 0, lastReadSeq: 9, revision: 4, updatedAt: NOW });
          return Promise.reject(new OrafoApiError(409, { code: 'PERSONAL_READ_STATE_REVISION_CONFLICT', message: 'revision conflict' }));
        }
      }
      return fallback(method, path, body);
    });
    const result = await agent.reportReadThrough(T, 0.4);
    expect(puts).toBe(1);
    expect(result).toEqual({ status: 'conflict', reason: 'remote_ahead' });
    expect(agent.getSnapshot().readState).toMatchObject({ lastReadSeq: 9, revision: 4 });
    agent.dispose();
  });

  it('classifies shouldSkipSameSeqReadStatePut gate', () => {
    const base = { conversationId: C, lastReadSeq: 4, revision: 2, deviceId: DEVICE, anchorItemId: T, relativeOffset: 0.2 };
    expect(shouldSkipSameSeqReadStatePut({ report: base, conversationId: C, lastReadSeq: 4, anchorItemId: T, relativeOffset: 0.2 })).toBe('skip_duplicate');
    expect(shouldSkipSameSeqReadStatePut({ report: base, conversationId: C, lastReadSeq: 4, anchorItemId: T, relativeOffset: 0.8 })).toBe('put');
    expect(shouldSkipSameSeqReadStatePut({ report: base, conversationId: C, lastReadSeq: 3, anchorItemId: T, relativeOffset: 0.8 })).toBe('skip_ahead');
    expect(shouldSkipSameSeqReadStatePut({ report: base, conversationId: C, lastReadSeq: 5, anchorItemId: T, relativeOffset: 0 })).toBe('put');
    expect(shouldSkipSameSeqReadStatePut({ report: null, conversationId: C, lastReadSeq: 4, anchorItemId: T, relativeOffset: 0.2 })).toBe('put');
  });
});

describe('personal read-state soft jump helpers + relativeOffset (Batch F)', () => {
  it('normalizes relativeOffset and maps lastReadSeq to turn id without hard-scroll', () => {
    expect(normalizeReadRelativeOffset(12.5)).toBe(12.5);
    expect(normalizeReadRelativeOffset(Number.NaN)).toBe(0);
    expect(normalizeReadRelativeOffset(Number.POSITIVE_INFINITY)).toBe(0);
    expect(normalizeReadRelativeOffset('x')).toBe(0);
    const turns = [
      { id: '11111111-1111-4111-8111-111111111111', historyOrder: '1' },
      { id: '22222222-2222-4222-8222-222222222222', historyOrder: '3' },
    ];
    expect(turnIdForReadSeq(turns, 3)).toBe('22222222-2222-4222-8222-222222222222');
    expect(turnIdForReadSeq(turns, 2)).toBeNull();
    expect(turnIdForReadSeq(turns, 0)).toBeNull();
  });

  it('PUTs caller-supplied relativeOffset (still not hard scroll sync)', async () => {
    const DEVICE = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
    const backend = server({ conversation: head(), turns: [{ ...turn('succeeded'), historyOrder: '4' }] });
    const agent = client(backend, { deviceId: DEVICE });
    await agent.initialize();
    await agent.reportReadThrough(T, 42.5);
    const put = backend.request.mock.calls.find(([method, path]) => method === 'PUT' && String(path).endsWith('/read-state'));
    expect(put?.[2]).toEqual({ expectedRevision: 0, deviceId: DEVICE, anchorItemId: T, lastReadSeq: 4, relativeOffset: 42.5 });
    agent.dispose();
  });

  it('soft-refuses open for an in-session deleted conversation', async () => {
    const backend = server({ conversation: { ...head(), revision: 2 }, turns: [{ ...turn('succeeded'), historyOrder: '1' }] });
    const agent = client(backend);
    await agent.initialize();
    await agent.deleteConversation(C);
    await expect(agent.openConversation(C)).rejects.toThrow(/已删除/);
    agent.dispose();
  });
});

describe('personal conversation delete and fork (R16)', () => {
  it('deletes with CAS expectedRevision, prunes list, and opens the next conversation', async () => {
    const other = head(Q);
    const backend = server({ conversation: { ...head(), revision: 2 }, turns: [{ ...turn('succeeded'), historyOrder: '1' }] });
    backend.conversations.set(Q, { conversation: other, turns: [] });
    const agent = client(backend);
    await agent.initialize();
    expect(agent.getSnapshot().currentConversationId).toBe(C);
    await agent.deleteConversation(C);
    expect(backend.request.mock.calls.some(([method, path, body]) => method === 'DELETE' && path === `${ROOT}/${C}` && (body as { expectedRevision: number }).expectedRevision === 2)).toBe(true);
    expect(agent.getSnapshot().conversations.map(row => row.id)).toEqual([Q]);
    expect(agent.getSnapshot().currentConversationId).toBe(Q);
    expect(backend.conversations.has(C)).toBe(false);
    agent.dispose();
  });

  it('rejects member-mode delete and fork without writing', async () => {
    const backend = server({ conversation: head(), turns: [{ ...turn('succeeded'), historyOrder: '1' }] });
    const agent = client(backend, { personaId: 'episode_writer' });
    await agent.initialize();
    const writesBefore = backend.request.mock.calls.filter(([method]) => method !== 'GET').length;
    await expect(agent.deleteConversation(C)).rejects.toThrow(/成员对话/);
    await expect(agent.forkConversation(T)).rejects.toThrow(/成员对话/);
    expect(backend.request.mock.calls.filter(([method]) => method !== 'GET')).toHaveLength(writesBefore);
    expect(backend.request.mock.calls.some(([, path]) => String(path).includes('/personal-agent/'))).toBe(false);
    expect(backend.request.mock.calls.some(([method, path]) => method === 'DELETE' || String(path).endsWith('/forks'))).toBe(false);
    agent.dispose();
  });

  it('forks from a completed turn with digest and opens the fork without posting a new Run', async () => {
    const sourceTurns = [{ ...turn('succeeded'), historyOrder: '1' }];
    const backend = server({ conversation: head(), turns: sourceTurns });
    const forkId = 'cccccccc-cccc-4ccc-8ccc-cccccccccccc';
    const requestId = 'dddddddd-dddd-4ddd-8ddd-dddddddddddd';
    const values = [forkId, requestId];
    let index = 0;
    const agent = new PersonalAgentRuntimeClient('workspace:user', backend.http, {
      storage: storage(),
      id: () => values[index++] ?? crypto.randomUUID(),
    });
    await agent.initialize();
    if (agent.getSnapshot().currentConversationId !== C) await agent.openConversation(C);
    const { digest } = await computePersonalForkSourceDigest(C, T, agent.getSnapshot().detail!.turns);
    await agent.forkConversation(T);
    const forkCall = backend.request.mock.calls.find(([method, path]) => method === 'POST' && path === `${ROOT}/${C}/forks`);
    expect(forkCall?.[2]).toMatchObject({ id: forkId, requestId, throughTurnId: T, expectedSourceDigest: digest });
    expect(backend.request.mock.calls.some(([method, path]) => method === 'POST' && String(path).endsWith('/messages'))).toBe(false);
    expect(agent.getSnapshot().currentConversationId).toBe(forkId);
    agent.dispose();
  });

  it('loads older prefix before forking when an older-turns cursor remains', async () => {
    const backend = server({ conversation: head(), turns: [{ ...turn('succeeded'), historyOrder: '2' }] });
    const fallback = backend.request.getMockImplementation()!;
    backend.request.mockImplementation((method, path, body) => {
      if (method === 'GET' && path === `${ROOT}/${C}`) return Promise.resolve({ conversation: head(), turns: [{ ...turn('succeeded'), historyOrder: '2' }], olderCursor: 'older-prefix' });
      if (method === 'GET' && path === `${ROOT}/${C}?cursor=older-prefix`) {
        return Promise.resolve({
          conversation: head(),
          turns: [{ id: Q, text: '更早一轮', run: { ...run('succeeded'), id: CHILD }, createdAt: NOW, historyOrder: '1', proposals: [] }],
          olderCursor: null,
        });
      }
      return fallback(method, path, body);
    });
    const forkId = 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee';
    const requestId = 'ffffffff-ffff-4fff-8fff-ffffffffffff';
    const values = [forkId, requestId];
    let index = 0;
    const agent = new PersonalAgentRuntimeClient('workspace:user', backend.http, {
      storage: storage(),
      id: () => values[index++] ?? crypto.randomUUID(),
    });
    await agent.initialize();
    expect(agent.getSnapshot().olderTurnsCursor).toBe('older-prefix');
    await agent.forkConversation(T);
    expect(backend.request.mock.calls.some(([method, path]) => method === 'GET' && String(path).includes('cursor=older-prefix'))).toBe(true);
    expect(backend.request.mock.calls.some(([method, path]) => method === 'POST' && String(path).endsWith('/forks'))).toBe(true);
    expect(agent.getSnapshot().currentConversationId).toBe(forkId);
    agent.dispose();
  });
});

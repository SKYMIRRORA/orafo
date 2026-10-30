import { afterEach, describe, expect, it, vi } from 'vitest';
import { OrafoApiError, type Http } from './http';
import { LocalConversationDraftStore } from './local-conversation-draft';
import { NodeConversationHistoryClient, mergeNodeConversationTurns, nodeConversationContext, nodeConversationMessages, type NodeConversation, type NodeConversationDetail, type NodeConversationTurn } from './node-conversation-history';

const id = (n: number) => `11111111-1111-4111-8111-${n.toString(16).padStart(12, '0')}`;
const P = id(1), B = id(2), O = id(3), C = id(4), W = id(5), C2 = id(6), O2 = id(7), ROOT = '/runtime/node-conversations';
const NOW = '2026-10-21T00:00:00Z';
const head = (patch: Partial<NodeConversation> = {}): NodeConversation => ({ id: C, workspaceId: W, projectId: P, branchId: B, targetObjectId: O, targetTitle: '镜头', targetKind: 'shot', title: 'PRIVATE_TITLE', headOrder: '150', sourceAvailable: true, readOnly: false, coverage: 'complete', createdAt: NOW, updatedAt: NOW, ...patch });
const turn = (n: number, patch: Partial<NodeConversationTurn> = {}): NodeConversationTurn => ({ id: id(n + 100), conversationId: C, historyOrder: String(n + 1), kind: 'run', instruction: `PRIVATE_INPUT_${n}`, creativeMode: 'general', createdAt: NOW, runId: id(n + 100), run: { id: id(n + 100), state: 'succeeded', planRevision: 1, modality: 'text', goal: '', scope: { projectId: P, branchId: B, objectIds: [O] }, result: { text: JSON.stringify({ reply: `PRIVATE_REPLY_${n}`, proposal: null, issues: [] }) }, createdAt: NOW, updatedAt: NOW }, ...patch });
const page = (turns: NodeConversationTurn[], olderCursor: string | null = null, conversation = head()): NodeConversationDetail => ({ conversation, turns, olderCursor });
function deferred<T>() { let resolve!: (v: T) => void; const promise = new Promise<T>(r => { resolve = r; }); return { promise, resolve }; }
function storage() { const data = new Map<string, string>(); return { data, getItem: (key: string) => data.get(key) ?? null, setItem: (key: string, value: string) => { data.set(key, value); } }; }
function server(initial = page([])) {
  let latest = initial;
  const request = vi.fn(async (method: string, path: string, body?: unknown): Promise<unknown> => {
    if (method === 'GET' && path.startsWith(`${ROOT}?`)) return { conversations: [latest.conversation] };
    if (method === 'GET' && path === `${ROOT}/${C}`) return structuredClone(latest);
    if (method === 'POST' && path === ROOT) return { conversation: head({ id: (body as { id: string }).id, headOrder: '0' }) };
    throw new OrafoApiError(404, { code: 'not_found', message: 'private server detail' });
  });
  return { request, http: { request } as Pick<Http, 'request'>, set: (next: NodeConversationDetail) => { latest = next; } };
}
afterEach(() => vi.useRealTimers());

describe('exact original Run conversation navigation', () => {
  const target = { threadId: C2, turnId: id(101), runId: id(101), targetObjectId: O2 };
  const original = () => {
    const row = turn(1, { conversationId: C2 });
    row.run = { ...row.run!, scope: { projectId: P, branchId: B, objectIds: [O2] }, nodeConversation: { threadId: C2, turnId: row.id } } as typeof row.run;
    return row;
  };
  function fixture() {
    const backend = server(page([turn(50)])), fallback = backend.request.getMockImplementation()!, saved = storage();
    backend.request.mockImplementation((method, path, body) => path === `${ROOT}/${C2}` ? Promise.resolve(page([], 'original-older', head({ id: C2, targetObjectId: O2 }))) : path === `${ROOT}/${C2}/turns/by-run/${target.runId}` ? Promise.resolve({ turn: original() }) : fallback(method, path, body));
    return { backend, saved, client: new NodeConversationHistoryClient(P, B, 'original', backend.http, saved) };
  }
  it('reads the exact older turn by original Run and keeps the current view until all proofs arrive', async () => {
    const h = fixture(); await h.client.initialize(O); const previous = h.client.getSnapshot().detail, slow = deferred<unknown>(), fallback = h.backend.request.getMockImplementation()!, preserve = vi.fn();
    h.backend.request.mockImplementation((method, path, body) => path.includes('/turns/by-run/') ? slow.promise : fallback(method, path, body));
    const opening = h.client.openOriginalRun(target, () => true, preserve);
    await vi.waitFor(() => expect(h.backend.request.mock.calls.some(([, path]) => path.includes('/turns/by-run/'))).toBe(true));
    expect(h.client.getSnapshot().detail).toBe(previous); expect(preserve).not.toHaveBeenCalled();
    slow.resolve({ turn: original() }); expect(await opening).toBe(true);
    expect(h.client.getSnapshot().detail).toMatchObject({ conversation: { id: C2, targetObjectId: O2 }, turns: [{ id: target.turnId, runId: target.runId }], olderCursor: 'original-older' });
    expect(preserve).toHaveBeenCalledOnce(); expect(h.backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); h.client.dispose();
  });
  it.each(['turn', 'run', 'binding', 'target', 'unavailable', 'archived'] as const)('rejects mismatched %s without replacing current private text or drafts', async kind => {
    const h = fixture(); await h.client.initialize(O); const previous = h.client.getSnapshot().detail, pointers = [...h.saved.data], fallback = h.backend.request.getMockImplementation()!;
    h.backend.request.mockImplementation((method, path, body) => {
      if (path === `${ROOT}/${C2}`) return Promise.resolve(page([], null, head({ id: C2, targetObjectId: kind === 'target' ? O : O2, sourceAvailable: kind !== 'unavailable', archived: kind === 'archived' })));
      if (path.includes('/turns/by-run/')) { const row = original(); if (kind === 'turn') row.id = id(999); if (kind === 'run') row.runId = id(999); if (kind === 'binding') (row.run as any).nodeConversation.turnId = id(999); return Promise.resolve({ turn: row }); }
      return fallback(method, path, body);
    });
    expect(await h.client.openOriginalRun(target)).toBe(false); expect(h.client.getSnapshot().detail).toBe(previous); expect([...h.saved.data]).toEqual(pointers); h.client.dispose();
  });
  it('drops a late original reply after its owner leaves and preserves a failed local draft checkpoint', async () => {
    const h = fixture(); await h.client.initialize(O); const previous = h.client.getSnapshot().detail, slow = deferred<unknown>(), fallback = h.backend.request.getMockImplementation()!; let current = true;
    h.backend.request.mockImplementation((method, path, body) => path.includes('/turns/by-run/') ? slow.promise : fallback(method, path, body));
    const pending = h.client.openOriginalRun(target, () => current); await vi.waitFor(() => expect(h.backend.request.mock.calls.some(([, path]) => path.includes('/turns/by-run/'))).toBe(true)); current = false; slow.resolve({ turn: original() }); expect(await pending).toBe(false); expect(h.client.getSnapshot().detail).toBe(previous);
    h.backend.request.mockImplementation(fallback); expect(await h.client.openOriginalRun(target, () => true, () => { throw new Error('草稿尚未保存'); })).toBe(false); expect(h.client.getSnapshot().detail).toBe(previous); expect(h.client.getSnapshot().error).toContain('草稿尚未保存'); h.client.dispose();
  });
  it.each([401, 403, 404])('clears old private projections on original-turn %s without changing stored draft records', async status => {
    const h = fixture(); await h.client.initialize(O); const pointers = [...h.saved.data], fallback = h.backend.request.getMockImplementation()!;
    h.backend.request.mockImplementation((method, path, body) => path.includes('/turns/by-run/') ? Promise.reject(new OrafoApiError(status, { code: 'AUTH_REVOKED', message: 'private' })) : fallback(method, path, body));
    expect(await h.client.openOriginalRun(target)).toBe(false); expect(h.client.getSnapshot()).toMatchObject({ detail: null, conversations: [], accessRevoked: true }); expect([...h.saved.data]).toEqual(pointers); h.client.dispose();
  });
});

describe('server node history search', () => {
  it('binds query/cursor and rejects late pages while preserving the selected original thread', async () => {
    const backend = server(page([turn(1)])), fallback = backend.request.getMockImplementation()!, slow = deferred<unknown>(), pointers = storage(), beforeCreate = vi.fn();
    backend.request.mockImplementation((method, path, body) => {
      const q = path.includes('?') ? new URL(path, 'http://local').searchParams.get('q') : null;
      if (q === '旧词') return slow.promise;
      if (q === '新词') return Promise.resolve({ q, conversations: [head({ id: C2, title: '不在标题中的正文匹配' })], nextCursor: path.includes('cursor=') ? null : 'new-query-cursor' });
      return fallback(method, path, body);
    });
    const client = new NodeConversationHistoryClient(P, B, 'search', backend.http, pointers, 1800, beforeCreate); await client.initialize(O);
    const selected = client.getSnapshot().detail, retained = [...pointers.data];
    const old = client.searchList(' 旧词 '); expect(client.getSnapshot()).toMatchObject({ listOnlyRead: true, loadingList: true }); await client.searchList('新词');
    expect(client.getSnapshot().detail).toBe(selected); expect(client.getSnapshot().conversations.map(row => row.id)).toEqual([C2]);
    await client.loadMore(); expect(backend.request.mock.calls.at(-1)?.[1]).toContain('cursor=new-query-cursor&q=');
    slow.resolve({ q: '旧词', conversations: [head()], nextCursor: 'stale' }); await old;
    expect(client.getSnapshot().resultQuery).toBe('新词'); expect(client.getSnapshot().nextCursor).toBeNull();
    await client.refresh(); expect(client.getSnapshot().conversations.map(row => row.id)).toEqual([C2]);
    expect([...pointers.data]).toEqual(retained); expect(beforeCreate).not.toHaveBeenCalled(); expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); client.dispose();
  });

  it('keeps the old list on unavailable or mismatched search and clears its cursor instead of claiming zero results', async () => {
    const backend = server(page([turn(1)])), fallback = backend.request.getMockImplementation()!;
    backend.request.mockImplementation((method, path, body) => {
      if (path.includes('q=')) return path.includes('wrong') ? Promise.resolve({ q: 'other', conversations: [] }) : path.includes('missing') ? Promise.resolve({ conversations: [] }) : Promise.reject(new OrafoApiError(503, { code: 'HISTORY_SEARCH_UNAVAILABLE', message: '搜索暂不可用' }));
      return fallback(method, path, body);
    });
    const client = new NodeConversationHistoryClient(P, B, 'search', backend.http, storage()); await client.initialize(O); const selected = client.getSnapshot().detail;
    await client.searchList('slow'); expect(client.getSnapshot()).toMatchObject({ listQuery: 'slow', resultQuery: '', nextCursor: null, conversations: [head()] }); expect(client.getSnapshot().listError).toContain('搜索暂不可用');
    await client.searchList('wrong'); expect(client.getSnapshot().listError).toContain('搜索范围'); expect(client.getSnapshot().detail).toBe(selected); expect(client.getSnapshot().conversations).toHaveLength(1);
    await client.searchList('missing'); expect(client.getSnapshot().listError).toContain('搜索范围'); expect(client.getSnapshot().conversations).toHaveLength(1); expect(client.getSnapshot().resultQuery).toBe('');
    await client.searchList(''); expect(client.getSnapshot().listQuery).toBe(''); expect(client.getSnapshot().listError).toBeNull(); client.dispose();
  });

  it('clears private projections on search revocation and drops an older successful reply', async () => {
    const backend = server(page([turn(1)])), fallback = backend.request.getMockImplementation()!, slow = deferred<unknown>();
    backend.request.mockImplementation((method, path, body) => path.includes('q=slow') ? slow.promise : path.includes('q=revoked') ? Promise.reject(new OrafoApiError(403, { code: 'AUTH_REVOKED', message: '撤权' })) : fallback(method, path, body));
    const client = new NodeConversationHistoryClient(P, B, 'search', backend.http, storage()); await client.initialize(O);
    const old = client.searchList('slow'); await client.searchList('revoked'); slow.resolve({ q: 'slow', conversations: [head()] }); await old;
    expect(client.getSnapshot()).toMatchObject({ accessRevoked: true, conversations: [], detail: null, nextCursor: null }); client.dispose();
  });
});

describe('independent node conversation history', () => {
  it.each(['disabled', 'quota'] as const)('blocks thread creation and Run/notice pointers when identity storage is %s', async kind => {
    const backend = server(), blocked = kind === 'disabled' ? null : { ...storage(), setItem: () => { throw new Error('quota'); } };
    const client = new NodeConversationHistoryClient(P, B, 'author', backend.http, blocked); await client.initialize(O);
    expect(() => client.noteRun(C, id(901))).toThrow('没有提交请求');
    await expect(client.saveNotice({ threadId: C, baseHead: '0' }, { id: id(902), instruction: '提示', creativeMode: 'general', section: 'outline', notice: { kind: 'score', text: '未存的提示', issues: [] } })).rejects.toThrow('没有提交请求');
    await expect(client.create(O)).rejects.toThrow('没有提交请求'); client.dispose();
    const restored = new NodeConversationHistoryClient(P, B, 'author', backend.http, blocked); await restored.initialize(O); await expect(restored.create(O)).rejects.toThrow('没有提交请求');
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); restored.dispose();
  });
  it('clears inaccessible thread text on a 404 and rejects a late private old page while local draft storage remains untouched', async () => {
    const old = deferred<unknown>(), backend = server(page([turn(100)], 'older')), fallback = backend.request.getMockImplementation()!; let missing = false;
    backend.request.mockImplementation((m, p, b) => p.endsWith('?cursor=older') ? old.promise : missing && p === `${ROOT}/${C}` ? Promise.reject(new OrafoApiError(404, { code: 'NOT_FOUND', message: 'private' })) : fallback(m, p, b));
    const client = new NodeConversationHistoryClient(P, B, 'author', backend.http, storage()); await client.initialize(O); const late = client.loadOlder(); missing = true;
    await expect(client.refresh()).rejects.toThrow(); old.resolve(page([turn(1)])); await late;
    expect(client.getSnapshot().detail).toBeNull(); expect(JSON.stringify(client.getSnapshot())).not.toContain('PRIVATE_'); expect(client.getSnapshot().accessRevoked).toBe(true); client.dispose();
  });
  it.each(['canvas', 'script', 'poster'] as const)('recovers the %s first draft after create and before any Run POST, with reload issuing only GET', async surface => {
    const pointers = storage(), base = storage(), drafts = { ...base, get length() { return base.data.size; }, key: (i: number) => [...base.data.keys()][i] ?? null };
    const scope = { namespace: `${W}:user`, projectId: P, branchId: B, targetId: O, threadId: 'new', surface };
    const draft = new LocalConversationDraftStore(scope, drafts, 'first-page'); draft.setText('线程已建但首发尚未受理🙂');
    const backend = server(), fallback = backend.request.getMockImplementation()!; let created = '';
    backend.request.mockImplementation((m, p, body) => {
      if (m === 'POST' && p === ROOT) {
        created = (body as { id: string }).id;
        expect(new LocalConversationDraftStore({ ...scope, threadId: created }, drafts, 'reload').getSnapshot().text).toBe(draft.getSnapshot().text);
      }
      if (m === 'GET' && p === `${ROOT}/${created}`) return Promise.resolve(page([], null, head({ id: created, headOrder: '0' })));
      return fallback(m, p, body);
    });
    const first = new NodeConversationHistoryClient(P, B, scope.namespace, backend.http, pointers, 1800, id => draft.copyToThread(id));
    await first.create(O); first.dispose(); const beforeReload = backend.request.mock.calls.length;
    const reloaded = new NodeConversationHistoryClient(P, B, scope.namespace, backend.http, pointers); await reloaded.initialize(O);
    expect(reloaded.getSnapshot().detail?.conversation.id).toBe(created);
    expect(new LocalConversationDraftStore({ ...scope, threadId: created }, drafts, 'new-page').getSnapshot().text).toBe('线程已建但首发尚未受理🙂');
    expect(backend.request.mock.calls.slice(beforeReload).every(([method]) => method === 'GET')).toBe(true);
    expect(backend.request.mock.calls.filter(([method]) => method === 'POST').map(([, path]) => path)).toEqual([ROOT]); reloaded.dispose();
  });
  it('does not persist a new pointer or create a thread when the first-draft preservation fails', async () => {
    const pointers = storage(), backend = server();
    const client = new NodeConversationHistoryClient(P, B, 'account', backend.http, pointers, 1800, () => { throw new Error('draft unavailable'); });
    await expect(client.create(O)).rejects.toThrow('draft unavailable');
    expect(backend.request).not.toHaveBeenCalled(); expect(pointers.data.size).toBe(0); expect(client.getSnapshot().working).toBe(false); client.dispose();
  });
  it('reads 150 turns with stable IDs and keeps old pages across refresh while storage contains pointers only', async () => {
    const all = Array.from({ length: 150 }, (_, index) => turn(index)), backend = server(page(all.slice(100), 'older')), fallback = backend.request.getMockImplementation()!, pointers = storage();
    backend.request.mockImplementation((method, path, body) => path.endsWith('?cursor=older') ? Promise.resolve(page(all.slice(50, 100), 'first')) : path.endsWith('?cursor=first') ? Promise.resolve(page(all.slice(0, 50))) : fallback(method, path, body));
    const client = new NodeConversationHistoryClient(P, B, `${W}:user`, backend.http, pointers); await client.initialize(O); await client.loadOlder(); await client.loadOlder(); await client.refresh();
    expect(client.getSnapshot().detail?.turns.map(v => v.id)).toEqual(all.map(v => v.id));
    expect(nodeConversationMessages(client.getSnapshot().detail)).toHaveLength(300);
    expect(nodeConversationContext(client.getSnapshot().detail)).toEqual(all.slice(-4).flatMap(v => [{ role: 'user', text: v.instruction }, { role: 'agent', text: `PRIVATE_REPLY_${Number(v.historyOrder) - 1}` }]));
    expect([...pointers.data.values()].join('')).not.toContain('PRIVATE_'); expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true); client.dispose();
  });

  it('keeps a complete long script reply for reading and only bounds the separate model context by Unicode scalars', () => {
    const text = '🙂'.repeat(5000), row = turn(1); row.run!.result = { text: JSON.stringify({ reply: text, document: null, issues: [] }) };
    const detail = page([row], null, head({ targetKind: 'script' }));
    expect(nodeConversationMessages(detail)[1].text).toBe(text); expect(Array.from(nodeConversationContext(detail)[1].text)).toHaveLength(4000);
  });

  it('keeps failed requests and client notices in the canonical context without inventing model replies', () => {
    const failed = turn(1); failed.run!.state = 'failed';
    const notice: NodeConversationTurn = { id: id(400), conversationId: C, historyOrder: '3', kind: 'client_notice', instruction: '评分', createdAt: NOW, notice: { kind: 'score', text: '规则评分', issues: [] } };
    expect(nodeConversationContext(page([failed, notice]))).toEqual([{ role: 'user', text: failed.instruction }, { role: 'user', text: '评分' }, { role: 'agent', text: '[本地规则提示，非模型执行回执] 规则评分' }]);
    expect(nodeConversationMessages(page([failed, notice]))[1]).toMatchObject({ status: 'failed', text: '' });
  });

  it.each(['0', '01', 1])('rejects an invalid turn order: %j', async historyOrder => {
    const backend = server(page([{ ...turn(1), historyOrder } as NodeConversationTurn]));
    const client = new NodeConversationHistoryClient(P, B, 'user', backend.http, null); await client.initialize(O);
    expect(client.getSnapshot().detail).toBeNull(); expect(client.getSnapshot().error).toContain('顺序'); client.dispose();
  });

  it('uses decimal admission order beyond safe integers despite transaction timestamps running backwards', async () => {
    const first = turn(2, { historyOrder: '9007199254740992', createdAt: '2026-10-22T00:00:00Z' }), second = turn(1, { historyOrder: '9007199254740993' });
    const backend = server(page([second], 'old')), fallback = backend.request.getMockImplementation()!;
    backend.request.mockImplementation((m, p, b) => p.endsWith('?cursor=old') ? Promise.resolve(page([first])) : fallback(m, p, b));
    const client = new NodeConversationHistoryClient(P, B, 'user', backend.http, null); await client.initialize(O); await client.loadOlder(); expect(client.getSnapshot().detail?.turns.map(v => v.id)).toEqual([first.id, second.id]); client.dispose();
  });

  it('does not let a stale old page roll back a fresh Run even when only nanoseconds distinguish timestamps', async () => {
    const stale = turn(2), fresh = structuredClone(stale), old = deferred<unknown>(); stale.run!.state = 'running'; fresh.run!.updatedAt = '2026-10-21T00:00:00.000000001Z';
    const backend = server(page([stale], 'old')), fallback = backend.request.getMockImplementation()!;
    backend.request.mockImplementation((m, p, b) => p.endsWith('?cursor=old') ? old.promise : fallback(m, p, b));
    const client = new NodeConversationHistoryClient(P, B, 'user', backend.http, null); await client.initialize(O); const pending = client.loadOlder(); backend.set(page([fresh], 'old')); await client.refresh(); old.resolve(page([turn(1), stale])); await pending;
    expect(client.getSnapshot().detail?.turns.find(v => v.id === fresh.id)?.run?.state).toBe('succeeded'); client.dispose();
  });

  it('rejects same-turn order mutations without replacing already read history', async () => {
    const row = turn(1), backend = server(page([row])); const client = new NodeConversationHistoryClient(P, B, 'user', backend.http, null); await client.initialize(O);
    backend.set(page([{ ...row, historyOrder: '99' }])); await expect(client.refresh()).rejects.toThrow('身份'); expect(client.getSnapshot().detail?.turns[0]).toEqual(row); client.dispose();
  });

  it.each([401, 403])('clears private history on authorization loss and rejects a delayed old page: %i', async status => {
    const old = deferred<unknown>(), backend = server(page([turn(100)], 'late')), fallback = backend.request.getMockImplementation()!; let revoked = false;
    backend.request.mockImplementation((m, p, b) => p.endsWith('?cursor=late') ? old.promise : revoked && p === `${ROOT}/${C}` ? Promise.reject(new OrafoApiError(status, { code: 'AUTH_REVOKED', message: 'PRIVATE_SERVER_DETAIL' })) : fallback(m, p, b));
    const client = new NodeConversationHistoryClient(P, B, 'user', backend.http, null); await client.initialize(O); const pending = client.loadOlder(); revoked = true; await expect(client.refresh()).rejects.toThrow(); old.resolve(page([turn(1)])); await pending;
    expect(client.getSnapshot().accessRevoked).toBe(true); expect(JSON.stringify(client.getSnapshot())).not.toContain('PRIVATE_'); const count = backend.request.mock.calls.length; await client.loadOlder(); await client.open(C); expect(backend.request.mock.calls).toHaveLength(count); client.dispose();
  });

  it('preserves prior pages on network failure and requires explicit reread after cursor expiration', async () => {
    const backend = server(page([turn(2)], 'expired')), fallback = backend.request.getMockImplementation()!; let offline = false;
    backend.request.mockImplementation((m, p, b) => p.endsWith('?cursor=expired') ? Promise.reject(new OrafoApiError(410, { code: 'NODE_CONVERSATION_CURSOR_EXPIRED', message: 'expired' })) : offline && p === `${ROOT}/${C}` ? Promise.reject(new Error('offline')) : fallback(m, p, b));
    const client = new NodeConversationHistoryClient(P, B, 'user', backend.http, null); await client.initialize(O); await client.loadOlder(); expect(client.getSnapshot().olderExpired).toBe(true);
    const count = backend.request.mock.calls.length; await client.loadOlder(); expect(backend.request.mock.calls).toHaveLength(count); offline = true; await expect(client.refresh()).rejects.toThrow(); expect(client.getSnapshot().detail?.turns).toHaveLength(1);
    offline = false; backend.set(page([turn(3)], 'fresh')); await client.refresh(); expect(client.getSnapshot().olderCursor).toBe('fresh'); expect(client.getSnapshot().detail?.turns).toHaveLength(2); client.dispose();
  });

  it('ignores a late old page after switching thread or disposing its account', async () => {
    const old = deferred<unknown>(), backend = server(page([turn(2)], 'late')), fallback = backend.request.getMockImplementation()!;
    backend.request.mockImplementation((m, p, b) => p.endsWith('?cursor=late') ? old.promise : p === `${ROOT}/${C2}` ? Promise.resolve(page([], null, head({ id: C2, targetObjectId: O2 }))) : fallback(m, p, b));
    const client = new NodeConversationHistoryClient(P, B, 'user', backend.http, null); await client.initialize(O); const pending = client.loadOlder(); await client.open(C2); old.resolve(page([turn(1)])); await pending; expect(client.getSnapshot().detail?.conversation.id).toBe(C2); expect(client.getSnapshot().detail?.turns).toEqual([]); client.dispose();
  });

  it('keeps an original Run pointer outside the tail after 20 reads and permits explicit exact recovery without POST', async () => {
    vi.useFakeTimers(); const pointers = storage(), original = turn(0), backend = server(page([turn(100)])), fallback = backend.request.getMockImplementation()!; let available = false;
    const path = `${ROOT}/${C}/turns/by-run/${original.id}`;
    backend.request.mockImplementation((m, p, b) => p === path && available ? Promise.resolve({ turn: original }) : fallback(m, p, b));
    const client = new NodeConversationHistoryClient(P, B, 'user', backend.http, pointers, 1); await client.initialize(O); client.noteRun(C, original.id); await vi.advanceTimersByTimeAsync(100); expect(client.getSnapshot().pending).toHaveLength(1); const reads = backend.request.mock.calls.length; await vi.advanceTimersByTimeAsync(100); expect(backend.request.mock.calls).toHaveLength(reads);
    available = true; await client.refresh(); expect(client.getSnapshot().pending).toEqual([]); expect(client.getSnapshot().detail?.turns[0].id).toBe(original.id); expect(backend.request.mock.calls.every(([m]) => m === 'GET')).toBe(true); expect([...pointers.data.values()].join('')).not.toContain('PRIVATE_'); client.dispose();
  });

  it('restarts pagination from the genuine tail rather than an exact original pointer shared by both pages', async () => {
    const all = Array.from({ length: 150 }, (_, n) => turn(n)), pointer = turn(200), backend = server(page(all.slice(0, 50), 'before')), fallback = backend.request.getMockImplementation()!;
    pointer.run!.state = 'paused';
    backend.request.mockImplementation((m, p, b) => p.endsWith(`/by-run/${pointer.id}`) ? Promise.resolve({ turn: pointer }) : p.endsWith('?cursor=middle') ? Promise.resolve(page(all.slice(50, 100), 'before')) : fallback(m, p, b));
    const client = new NodeConversationHistoryClient(P, B, 'user', backend.http, storage()); await client.initialize(O); client.noteRun(C, pointer.id); await client.refresh(); backend.set(page(all.slice(100), 'middle')); await client.refresh(); expect(client.getSnapshot().olderCursor).toBe('middle'); await client.loadOlder(); expect(client.getSnapshot().detail?.turns.filter(v => v.id !== pointer.id).map(v => v.id)).toEqual(all.map(v => v.id)); client.dispose();
  });

  it('rereads the newest baseHead before sending and does not create a thread while merely opening history', async () => {
    const backend = server(page([], null, head({ headOrder: '9007199254740992' }))); const client = new NodeConversationHistoryClient(P, B, 'user', backend.http, null); await client.initialize(O);
    backend.set(page([], null, head({ headOrder: '9007199254740993' }))); expect(await client.prepare(O)).toEqual({ threadId: C, baseHead: '9007199254740993' }); expect(backend.request.mock.calls.every(([m]) => m === 'GET')).toBe(true); client.dispose();
  });

  it('imports only a server source reference on explicit request, retaining unknown legacy authors and full text', async () => {
    const backend = server(page([])), fallback = backend.request.getMockImplementation()!;
    const legacy = { id: id(800), conversationId: C, historyOrder: '1', kind: 'legacy' as const, instruction: '', createdAt: NOW, legacy: { messages: [{ role: 'agent' as const, text: '旧'.repeat(5000) }], author: 'unknown' as const, sourceEntityId: id(9), sourceRevision: 12, legacyTopicId: 'old-topic' } };
    backend.request.mockImplementation((m, p, b) => p.endsWith('/import-legacy') ? Promise.resolve({ conversation: head({ coverage: 'legacy_partial' }) }) : p === `${ROOT}/${C}` ? Promise.resolve(page([legacy], null, head({ coverage: 'legacy_partial' }))) : fallback(m, p, b));
    const client = new NodeConversationHistoryClient(P, B, 'user', backend.http, null); await client.initialize(O); expect(backend.request.mock.calls.every(([m]) => m === 'GET')).toBe(true);
    await client.importLegacy(O, { sourceEntityId: id(9), expectedSourceRevision: 12, legacyTopicId: 'old-topic' });
    expect(backend.request.mock.calls.find(([m]) => m === 'POST')?.[2]).toEqual({ projectId: P, branchId: B, targetObjectId: O, sourceEntityId: id(9), expectedSourceRevision: 12, legacyTopicId: 'old-topic' }); expect(nodeConversationMessages(client.getSnapshot().detail)[0]).toMatchObject({ text: '旧'.repeat(5000), source: 'legacy' }); client.dispose();
  });

  it('keeps a lost notice response as an original ID and recovers it outside the latest page using only GET', async () => {
    const pointers = storage(), backend = server(page([turn(100)])), fallback = backend.request.getMockImplementation()!, noticeId = id(900);
    const notice: NodeConversationTurn = { id: noticeId, conversationId: C, historyOrder: '1', kind: 'client_notice', instruction: 'PRIVATE_NOTICE_INPUT', createdAt: NOW, notice: { kind: 'score', text: 'PRIVATE_NOTICE_BODY', issues: [] } };
    let available = false;
    backend.request.mockImplementation((m, p, b) => p.endsWith('/notices') ? Promise.reject(new Error('lost response')) : p === `${ROOT}/${C}/turns/${noticeId}` && available ? Promise.resolve({ turn: notice }) : fallback(m, p, b));
    const client = new NodeConversationHistoryClient(P, B, 'user', backend.http, pointers); await client.initialize(O);
    await expect(client.saveNotice({ threadId: C, baseHead: '150' }, { id: noticeId, instruction: notice.instruction, creativeMode: 'screenwriter', section: 'outline', notice: notice.notice! })).rejects.toThrow();
    expect([...pointers.data.values()].join('')).toContain(noticeId); expect([...pointers.data.values()].join('')).not.toContain('PRIVATE_');
    client.dispose(); const restored = new NodeConversationHistoryClient(P, B, 'user', backend.http, pointers); backend.request.mockClear(); available = true; await restored.initialize(O);
    expect(nodeConversationMessages(restored.getSnapshot().detail).some(v => v.source === 'client_notice' && v.text === notice.notice!.text)).toBe(true); expect(backend.request.mock.calls.every(([m]) => m === 'GET')).toBe(true); restored.dispose();
  });

  it.each([400, 409, 422])('releases only a definitively rejected notice pointer so an explicit later send can use a fresh head: %i', async status => {
    const pointers = storage(), backend = server(page([], null, head({ headOrder: '8' }))), fallback = backend.request.getMockImplementation()!, noticeId = id(901), input = { id: noticeId, instruction: '原草稿保留', creativeMode: 'screenwriter' as const, section: 'outline', notice: { kind: 'score' as const, text: '规则结果', issues: [] } };
    backend.request.mockImplementation((m, p, b) => p.endsWith('/notices') ? Promise.reject(new OrafoApiError(status, { code: 'NODE_CONVERSATION_HEAD_CONFLICT', message: 'head changed' })) : fallback(m, p, b));
    const client = new NodeConversationHistoryClient(P, B, 'user', backend.http, pointers); await client.initialize(O);
    await expect(client.saveNotice({ threadId: C, baseHead: '7' }, input)).rejects.toThrow();
    expect(input.instruction).toBe('原草稿保留'); expect([...pointers.data.values()].join('')).not.toContain(noticeId);
    expect(await client.prepare(O)).toEqual({ threadId: C, baseHead: '8' }); expect(backend.request.mock.calls.filter(([m]) => m === 'POST')).toHaveLength(1); client.dispose();
  });

  it('keeps an interrupted original Run unresolved and refuses to start another execution', async () => {
    const original = turn(2); original.run!.state = 'interrupted'; const backend = server(page([original]));
    const client = new NodeConversationHistoryClient(P, B, 'user', backend.http, storage()); await client.initialize(O); client.noteRun(C, original.id); await client.refresh();
    expect(client.getSnapshot().pending).toHaveLength(1); await expect(client.prepare(O)).rejects.toThrow('尚待核对'); expect(backend.request.mock.calls.every(([m]) => m === 'GET')).toBe(true); client.dispose();
  });
});

describe('mergeNodeConversationTurns (CH2 reconnect idempotency)', () => {
  it('dedupes identical reconnect payloads by turn id without growing history', () => {
    const a = turn(1), b = turn(2);
    const once = mergeNodeConversationTurns([a], [a, b]);
    expect(once.map(row => row.id)).toEqual([a.id, b.id]);
    const again = mergeNodeConversationTurns(once, [a, b, a]);
    expect(again.map(row => row.id)).toEqual([a.id, b.id]);
    expect(again).toHaveLength(2);
  });

  it('keeps the fresher run on equal id and prefers previous when preferIncoming is false on a tie', () => {
    const older = turn(1); older.run!.state = 'running'; older.run!.updatedAt = '2026-10-21T00:00:00.000Z';
    const newer = structuredClone(older); newer.run!.state = 'succeeded'; newer.run!.updatedAt = '2026-10-21T00:00:01.000Z';
    expect(mergeNodeConversationTurns([older], [newer])[0].run?.state).toBe('succeeded');
    expect(mergeNodeConversationTurns([newer], [older])[0].run?.state).toBe('succeeded');
    const sameStamp = structuredClone(newer); sameStamp.run!.result = { text: JSON.stringify({ reply: 'OTHER' }) };
    expect(mergeNodeConversationTurns([newer], [sameStamp], false)[0].run?.result?.text).toBe(newer.run!.result!.text);
    expect(mergeNodeConversationTurns([newer], [sameStamp], true)[0].run?.result?.text).toBe(sameStamp.run!.result!.text);
  });

  it('throws when the same turn id mutates historyOrder, conversationId, runId, or kind', () => {
    const row = turn(1);
    expect(() => mergeNodeConversationTurns([row], [{ ...row, historyOrder: '99' }])).toThrow('身份');
    expect(() => mergeNodeConversationTurns([row], [{ ...row, conversationId: C2 }])).toThrow('身份');
    expect(() => mergeNodeConversationTurns([row], [{ ...row, runId: id(999) }])).toThrow('身份');
    expect(() => mergeNodeConversationTurns([row], [{ ...row, kind: 'client_notice', notice: { kind: 'score', text: 'x', issues: [] } }])).toThrow('身份');
  });

  it('sorts merged pages by historyOrder then id so reconnect gaps fill without reordering chaos', () => {
    const late = turn(3, { historyOrder: '3' }), early = turn(1, { historyOrder: '1' }), mid = turn(2, { historyOrder: '2' });
    expect(mergeNodeConversationTurns([late], [early, mid]).map(row => row.historyOrder)).toEqual(['1', '2', '3']);
  });
});


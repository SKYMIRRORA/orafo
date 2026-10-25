import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { OrafoApiError, type Http } from '../http';
import { activateSessionScope, clearSessionScope, suspendSessionScope } from '../session-scope';
import type { Session } from '../types';
import { cacheScopeKey, cacheScopeNamespace, compareCacheRevision, parseCacheScope, readCacheScope, type CacheScope } from './scope';
import { InputDraftClient, inputDraftTargetKey, normalizeInputDraftTarget, type InputDraft, type InputDraftTarget } from './input-draft';
import { ProtectedStorageError, readProtected, writeProtected, type ProtectedStorage } from './protected-storage';

const id = (n: number) => `10000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const scope: CacheScope = { schemaVersion: 1, authorityId: id(1), dataEpoch: '1', workspaceId: id(2), actorId: id(3), accessEpoch: '1', serverTime: '2026-10-24T01:00:00Z' };
const home: InputDraftTarget = { kind: 'personal' };
const node: InputDraftTarget = { kind: 'node', projectId: id(4), branchId: id(5), targetObjectId: id(6), threadId: id(7) };
const session = (actor = scope.actorId, csrfToken = 'credential-a'): Session => ({ role: 'owner', csrfToken, user: { id: actor, name: '测试', role: 'owner' }, workspace: { id: scope.workspaceId, name: '隔离测试', role: 'owner' } });
function storage() {
  const rows = new Map<string, string>();
  return { rows, getItem: (key: string) => rows.get(key) ?? null, setItem: (key: string, value: string) => { rows.set(key, value); } };
}
function draft(text: string, revision = '1', target = home, overrides: Partial<InputDraft> = {}): InputDraft {
  return { id: id(20), ...scope, revision, scope: target, text, classification: 'user_input', sourceRefs: [], deviceId: id(21), updatedAt: scope.serverTime, ...overrides };
}
function deferred<T>() {
  let resolve!: (value: T) => void, reject!: (error: unknown) => void;
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
}
type Call = { method: string; path: string; body?: unknown };
function server(handler: (call: Call) => unknown | Promise<unknown>) {
  const calls: Call[] = [];
  const request = vi.fn(async (method: string, path: string, body?: unknown) => { const call = { method, path, body }; calls.push(call); return handler(call); });
  return { calls, http: { request } as unknown as Pick<Http, 'request'> };
}
const clients: InputDraftClient[] = [];
function client(http: Pick<Http, 'request'>, local: ProtectedStorage | null = storage(), target = home, currentScope = scope) {
  let serial = 100;
  const value = new InputDraftClient(currentScope, target, { http, storage: local, deviceId: id(21), debounceMs: -1, pollMs: -1, uuid: () => id(serial++) });
  clients.push(value); value.activate(); return value;
}
beforeEach(() => { clearSessionScope(); activateSessionScope(session()); });
afterEach(() => { clients.splice(0).forEach(value => value.dispose()); clearSessionScope(); vi.restoreAllMocks(); });

describe('verified cache scope and protected storage', () => {
  it('requires a bootstrap belonging to the exact user and workspace', async () => {
    const fake = server(() => scope);
    expect(await readCacheScope({ workspaceId: scope.workspaceId, userId: scope.actorId }, fake.http)).toEqual(scope);
    expect(fake.calls).toEqual([{ method: 'GET', path: '/cache/bootstrap', body: undefined }]);
    expect(() => parseCacheScope(scope, { workspaceId: scope.workspaceId, userId: id(99) })).toThrow(/当前账号/);
    expect(() => parseCacheScope({ ...scope, authorityId: 'legacy-server' }, { workspaceId: scope.workspaceId, userId: scope.actorId })).toThrow();
    expect(() => parseCacheScope({ ...scope, dataEpoch: 1 }, { workspaceId: scope.workspaceId, userId: scope.actorId })).toThrow();
    expect(() => parseCacheScope({ ...scope, dataEpoch: '0' }, { workspaceId: scope.workspaceId, userId: scope.actorId })).toThrow();
  });
  it('separates authority, restored data, workspace, actor and permission revisions', () => {
    for (const patch of [{ authorityId: id(80) }, { dataEpoch: '2' }, { workspaceId: id(80) }, { actorId: id(80) }, { accessEpoch: '2' }]) expect(cacheScopeKey({ ...scope, ...patch })).not.toBe(cacheScopeKey(scope));
    expect(cacheScopeNamespace({ ...scope, accessEpoch: '2' })).toBe(cacheScopeNamespace(scope));
    expect(cacheScopeNamespace({ ...scope, dataEpoch: '2' })).not.toBe(cacheScopeNamespace(scope));
    expect(compareCacheRevision('9007199254740993', '9007199254740992')).toBeGreaterThan(0);
    expect(compareCacheRevision('10', '9')).toBeGreaterThan(0);
  });
  it('requires durable readback and never treats failed storage as an empty cache', () => {
    expect(() => readProtected(null, 'identity')).toThrow(ProtectedStorageError);
    expect(() => readProtected({ getItem: () => { throw Error('denied'); }, setItem: () => {} }, 'identity')).toThrow(ProtectedStorageError);
    expect(() => writeProtected({ getItem: () => null, setItem: () => {} }, 'identity', 'original')).toThrow(ProtectedStorageError);
    const local = storage(); writeProtected(local, 'identity', 'original'); expect(readProtected(local, 'identity')).toBe('original');
  });
  it('keeps home, personal thread and node/project/branch/thread drafts distinct', () => {
    const targets = [home, { kind: 'personal' as const, threadId: id(10) }, node, { ...node, threadId: id(11) }, { ...node, targetObjectId: id(12) }, { ...node, branchId: id(12) }];
    expect(new Set(targets.map(inputDraftTargetKey)).size).toBe(targets.length);
    expect(() => normalizeInputDraftTarget({ kind: 'node' })).toThrow();
    expect(() => normalizeInputDraftTarget({ kind: 'personal', targetObjectId: id(6) })).toThrow();
  });
});

describe('persistent input drafts', () => {
  it('preserves exact whitespace, CRLF, emoji and empty clearing in server CAS bodies', async () => {
    let revision = 0;
    const fake = server(call => call.method === 'GET' ? { draft: null } : { draft: draft((call.body as { text: string }).text, String(++revision)) });
    const value = client(fake.http); await value.initialize();
    const text = '  原文\r\n\n🪁\t  ';
    value.setText(text); expect(await value.flush()).toBe(true);
    expect(value.getSnapshot()).toMatchObject({ text, revision: '1', status: 'saved', canSubmit: true });
    expect(fake.calls[1].body).toMatchObject({ text, expectedRevision: '0', classification: 'user_input', sourceRefs: [] });
    value.clearAfterAccepted(text.trim()); expect(value.getSnapshot().text).toBe(text);
    value.clearAfterAccepted(text); expect(value.getSnapshot().text).toBe('');
    expect(await value.flush()).toBe(true); expect(fake.calls[2].body).toMatchObject({ text: '', expectedRevision: '1' });
    expect(fake.calls.every(call => call.path.startsWith('/cache/'))).toBe(true);
  });
  it('restores unsent local text after client disposal without sending automatically', async () => {
    const local = storage(), fake = server(() => ({ draft: null }));
    const first = client(fake.http, local, node); await first.initialize(); first.setText('节点未发送草稿\n  '); first.dispose();
    const second = client(fake.http, local, node); await second.initialize();
    expect(second.getSnapshot()).toMatchObject({ text: '节点未发送草稿\n  ', status: 'local', dirty: true, canSubmit: true });
    expect(fake.calls.every(call => call.method === 'GET')).toBe(true);
    const other = client(fake.http, local, { ...node, threadId: id(30) }); await other.initialize(); expect(other.getSnapshot().text).toBe('');
  });
  it('does not load legacy unqualified keys or another authority data epoch', async () => {
    const local = storage(), fake = server(() => ({ draft: null })); local.rows.set(`orafo:draft:${scope.workspaceId}:${scope.actorId}`, '旧来源私密原文');
    const first = client(fake.http, local); await first.initialize(); first.setText('A库本机内容'); first.dispose();
    for (const changed of [{ ...scope, authorityId: id(50) }, { ...scope, dataEpoch: '2' }, { ...scope, accessEpoch: '2' }]) {
      const next = client(fake.http, local, home, changed); await next.initialize(); expect(next.getSnapshot().text).toBe('');
    }
    expect([...local.rows.values()].some(value => value.includes('A库本机内容'))).toBe(true);
  });
  it('shows both versions after a remote CAS conflict and saves local only after explicit choice', async () => {
    let latest = draft('服务端基线', '5'), fail = true;
    const fake = server(call => {
      if (call.method === 'GET') return { draft: latest };
      if (fail) { latest = draft('另一设备新稿', '6'); throw new OrafoApiError(409, { code: 'draft_revision_conflict', message: '冲突' }); }
      return { draft: draft((call.body as { text: string }).text, '7') };
    });
    const value = client(fake.http); await value.initialize(); value.setText('本机未发送原稿'); expect(await value.flush()).toBe(false);
    expect(value.getSnapshot()).toMatchObject({ text: '本机未发送原稿', status: 'conflict', canSubmit: false, conflict: { text: '另一设备新稿', revision: '6' } });
    const count = fake.calls.length; expect(await value.flush()).toBe(false); expect(fake.calls).toHaveLength(count);
    fail = false; value.chooseLocal(); await vi.waitFor(() => expect(value.getSnapshot().status).toBe('saved'));
    expect(fake.calls.at(-1)?.body).toMatchObject({ text: '本机未发送原稿', expectedRevision: '6' });
  });
  it('allows explicit remote choice without overwriting the server', async () => {
    const local = storage(); let latest: InputDraft | null = draft('旧稿', '1'); const fake = server(() => ({ draft: latest }));
    const first = client(fake.http, local); await first.initialize(); first.setText('本机稿'); first.dispose(); latest = draft('服务端新稿', '2');
    const next = client(fake.http, local); await next.initialize(); expect(next.getSnapshot().status).toBe('conflict'); next.chooseRemote();
    expect(next.getSnapshot()).toMatchObject({ text: '服务端新稿', revision: '2', status: 'saved', dirty: false });
    expect(fake.calls.every(call => call.method === 'GET')).toBe(true);
  });
  it('preserves edits typed while the original save is in flight', async () => {
    const pending = deferred<unknown>(); const fake = server(call => call.method === 'GET' ? { draft: null } : pending.promise);
    const value = client(fake.http); await value.initialize(); value.setText('已派发保存的输入'); const saving = value.flush();
    value.setText('保存期间后续输入'); pending.resolve({ draft: draft('已派发保存的输入', '1') }); await saving;
    expect(value.getSnapshot()).toMatchObject({ text: '保存期间后续输入', revision: '1', status: 'local', dirty: true });
  });
  it('recovers a dropped save response by GET of exactly the original request and never resends PUT', async () => {
    const local = storage(); let accepted: InputDraft | null = null, originalId = '';
    const fake = server(call => {
      if (call.method === 'PUT') { const body = call.body as { requestId: string; text: string }; originalId = body.requestId; accepted = draft(body.text, '1'); throw Error('response lost'); }
      if (call.path.includes('/requests/')) { expect(call.path).toContain(`/requests/${originalId}?`); return { draft: accepted }; }
      return { draft: accepted };
    });
    const first = client(fake.http, local); await first.initialize(); first.setText('已受理但丢回执'); await first.flush(); expect(first.getSnapshot().status).toBe('uncertain'); first.dispose();
    const second = client(fake.http, local); await second.initialize();
    expect(second.getSnapshot()).toMatchObject({ text: '已受理但丢回执', revision: '1', status: 'saved' });
    expect(fake.calls.filter(call => call.method === 'PUT')).toHaveLength(1);
  });
  it('keeps an absent original receipt uncertain and never retries a write', async () => {
    const fake = server(call => {
      if (call.method === 'PUT') throw Error('connection lost');
      if (call.path.includes('/requests/')) throw new OrafoApiError(404, { code: 'not_found', message: '尚未查到原保存' });
      return { draft: null };
    });
    const value = client(fake.http); await value.initialize(); value.setText('保留原身份'); await value.flush(); await value.refresh(); await value.flush();
    expect(value.getSnapshot()).toMatchObject({ text: '保留原身份', status: 'uncertain', canSubmit: false });
    expect(fake.calls.filter(call => call.method === 'PUT')).toHaveLength(1);
  });
  it.each([false, true])('reconciles the original receipt against a newer remote draft (new edits: %s)', async edited => {
    let accepted: InputDraft | null = null, latest: InputDraft | null = null;
    const fake = server(call => {
      if (call.method === 'PUT') { accepted = draft((call.body as { text: string }).text, '1'); throw Error('response lost'); }
      return { draft: call.path.includes('/requests/') ? accepted : latest };
    });
    const value = client(fake.http); await value.initialize(); value.setText('本次保存原文'); await value.flush();
    if (edited) value.setText('保存丢响应后继续打的字');
    latest = draft('另一设备后来的版本', '2'); await value.refresh();
    expect(value.getSnapshot()).toMatchObject(edited ? { status: 'conflict', text: '保存丢响应后继续打的字', conflict: { revision: '2', text: '另一设备后来的版本' }, canSubmit: false } : { status: 'saved', revision: '2', text: '另一设备后来的版本', conflict: null });
    expect(fake.calls.filter(call => call.method === 'PUT')).toHaveLength(1);
  });
  it('does not let an old reconciliation failure turn a later confirmed save uncertain', async () => {
    const receipt = deferred<unknown>(), save = deferred<unknown>();
    const fake = server(call => call.method === 'PUT' ? save.promise : call.path.includes('/requests/') ? receipt.promise : { draft: null });
    const value = client(fake.http); await value.initialize(); value.setText('原内容'); const pendingSave = value.flush(), refresh = value.refresh();
    save.resolve({ draft: draft('原内容', '1') }); await pendingSave; receipt.reject(Error('late failed read')); await refresh;
    expect(value.getSnapshot().status).toBe('saved');
  });
  it('rejects a malformed successful save receipt while retaining the original request', async () => {
    const fake = server(call => call.method === 'GET' ? { draft: null } : { draft: draft('被截断的回复', '1') });
    const value = client(fake.http); await value.initialize(); value.setText('完整原输入'); await value.flush();
    expect(value.getSnapshot()).toMatchObject({ text: '完整原输入', status: 'uncertain', canSubmit: false });
    expect(await value.flush()).toBe(false); expect(fake.calls.filter(call => call.method === 'PUT')).toHaveLength(1);
  });
  it('preserves source-only edits and avoids duplicate writes for identical text and provenance', async () => {
    const fake = server(call => call.method === 'GET' ? { draft: null } : { draft: draft((call.body as { text: string }).text, '1', home, { classification: 'mixed', sourceRefs: [{ kind: 'conversation_manifest_v1', id: 'original-target', revision: 'digest-v1' }] }) });
    const value = client(fake.http); await value.initialize();
    const provenance = { classification: 'mixed' as const, sourceRefs: [{ kind: 'conversation_manifest_v1', id: 'original-target', revision: 'digest-v1' }] };
    value.setText('包含来源的输入', provenance); expect(await value.flush()).toBe(true);
    value.setText('包含来源的输入', provenance); expect(await value.flush()).toBe(true);
    expect(fake.calls.filter(call => call.method === 'PUT')).toHaveLength(1);
    value.setText('包含来源的输入', { ...provenance, sourceRefs: [{ ...provenance.sourceRefs[0], revision: 'digest-v2' }] });
    expect(value.getSnapshot().dirty).toBe(true);
  });
  it('does not accept a same-text receipt that downgrades mixed provenance', async () => {
    const fake = server(call => call.method === 'GET' ? { draft: null } : { draft: draft((call.body as { text: string }).text) });
    const value = client(fake.http); await value.initialize(); value.setText('带原来源的文字', { classification: 'mixed', sourceRefs: [{ kind: 'conversation_manifest_v1', id: 'target', revision: 'digest' }] }); await value.flush();
    expect(value.getSnapshot()).toMatchObject({ text: '带原来源的文字', status: 'uncertain', canSubmit: false });
    expect(await value.flush()).toBe(false); expect(fake.calls.filter(call => call.method === 'PUT')).toHaveLength(1);
  });
  it.each([{ actorId: id(80) }, { workspaceId: id(80) }, { authorityId: id(80) }, { dataEpoch: '2' }, { scope: { kind: 'personal', threadId: id(80) } as InputDraftTarget }, { revision: '0' }, { updatedAt: 'not-a-date' }])('rejects a foreign or unverified server projection %j', async overrides => {
    const fake = server(() => ({ draft: draft('不得显示的正文', '1', home, overrides) })), value = client(fake.http); await value.initialize();
    expect(value.getSnapshot().text).toBe(''); expect(value.getSnapshot().canSubmit).toBe(false); expect(await value.flush()).toBe(false);
    expect(fake.calls.filter(call => call.method !== 'GET')).toHaveLength(0);
  });
  it.each([401, 403])('clears private projections after HTTP %s while retaining original local data', async status => {
    const local = storage(); let denied = false;
    const fake = server(() => { if (denied) throw new OrafoApiError(status, { code: 'forbidden', message: '权限已变化' }); return { draft: null }; });
    const value = client(fake.http, local); await value.initialize(); value.setText('私有原输入'); denied = true; await value.refresh();
    expect(value.getSnapshot()).toMatchObject({ text: '', conflict: null, status: 'restricted', canSubmit: false });
    expect([...local.rows.values()].some(raw => raw.includes('私有原输入'))).toBe(true);
  });
  it('does not expose old read results or send through an old client after A to B to A login', async () => {
    const result = deferred<unknown>(), fake = server(() => result.promise), value = client(fake.http), loading = value.initialize();
    activateSessionScope(session(id(88), 'credential-b')); activateSessionScope(session(scope.actorId, 'credential-c'));
    result.resolve({ draft: draft('晚到的A私密输入') }); await loading;
    expect(value.getSnapshot()).toMatchObject({ text: '', status: 'restricted', canSubmit: false });
    const calls = fake.calls.length; await value.refresh(); value.setText('不能借新会话派发'); expect(await value.flush()).toBe(false); expect(fake.calls).toHaveLength(calls);
  });
  it('rejects late save replies after same-account session renewal', async () => {
    const result = deferred<unknown>(), fake = server(call => call.method === 'GET' ? { draft: null } : result.promise), local = storage(), value = client(fake.http, local);
    await value.initialize(); value.setText('旧会话原输入'); const saving = value.flush();
    suspendSessionScope(); activateSessionScope(session(scope.actorId, 'renewed-credential')); result.resolve({ draft: draft('旧会话原输入', '1') }); await saving;
    expect(value.getSnapshot()).toMatchObject({ text: '', status: 'restricted', canSubmit: false });
    expect([...local.rows.values()].some(raw => raw.includes('旧会话原输入'))).toBe(true);
  });
  it('does not expose protected local text before the target is authorized after bootstrap', async () => {
    const local = storage(), healthy = server(() => ({ draft: null }));
    const first = client(healthy.http, local); await first.initialize(); first.setText('尚未同步的输入\n'); first.dispose();
    const failed = server(() => { throw Error('offline'); }), next = client(failed.http, local); await next.initialize();
    expect(next.getSnapshot()).toMatchObject({ text: '', status: 'error', dirty: true, canSubmit: false });
    expect([...local.rows.values()].some(raw => raw.includes('尚未同步的输入'))).toBe(true);
  });
  it.each([false, true])('ignores a stale delayed GET after a successful PUT (old response null: %s)', async missing => {
    const delayed = deferred<unknown>(); let reads = 0;
    const fake = server(call => {
      if (call.method === 'PUT') return { draft: draft((call.body as { text: string }).text, '2') };
      return ++reads === 1 ? { draft: draft('原基线', '1') } : delayed.promise;
    });
    const value = client(fake.http); await value.initialize(); const refresh = value.refresh();
    value.setText('刚保存成功的新稿'); expect(await value.flush()).toBe(true);
    delayed.resolve({ draft: missing ? null : draft('原基线', '1') }); await refresh;
    expect(value.getSnapshot()).toMatchObject({ text: '刚保存成功的新稿', revision: '2', status: 'saved', dirty: false, canSubmit: true });
  });
  it('keeps a server version regression blocked when no concurrent save explains it', async () => {
    let latest: InputDraft | null = draft('曾确认的版本', '5'); const local = storage(), fake = server(() => ({ draft: latest }));
    const first = client(fake.http, local); await first.initialize(); first.dispose(); latest = draft('意外回退的版本', '4');
    const next = client(fake.http, local); await next.initialize();
    expect(next.getSnapshot()).toMatchObject({ text: '曾确认的版本', revision: '5', status: 'error', canSubmit: false });
    expect(await next.flush()).toBe(false); expect(fake.calls.every(call => call.method === 'GET')).toBe(true);
  });
  it('blocks dispatch when storage quota, readback or protected journal retention fails', async () => {
    let fail = false; const local = storage(); const protectedLocal = { getItem: local.getItem, setItem: (key: string, text: string) => { if (fail) throw Error('quota'); local.setItem(key, text); } };
    const fake = server(() => ({ draft: null })), value = client(fake.http, protectedLocal); await value.initialize(); fail = true; value.setText('尚未安全保留');
    expect(value.getSnapshot()).toMatchObject({ text: '尚未安全保留', storageReady: false, canSubmit: false }); expect(await value.flush()).toBe(false);
    expect(fake.calls.filter(call => call.method !== 'GET')).toHaveLength(0);
  });
  it('preserves corrupt protected drafts without overwriting or posting them', async () => {
    const local = storage(), key = `orafo:input-draft:v1:${cacheScopeKey(scope)}:${inputDraftTargetKey(home)}`; local.rows.set(key, '{broken journal');
    const fake = server(() => ({ draft: null })), value = client(fake.http, local); await value.initialize(); value.setText('新输入'); await value.flush();
    expect(value.getSnapshot()).toMatchObject({ status: 'error', canSubmit: false, storageReady: false }); expect(fake.calls).toHaveLength(0); expect(local.rows.get(key)).toBe('{broken journal');
  });
  it('counts Unicode scalar values without truncating the previous input', async () => {
    const value = client(server(() => ({ draft: null })).http); await value.initialize(); value.setText('🪁'.repeat(32000)); expect(value.getSnapshot().text).toHaveLength(64000);
    value.setText('🪁'.repeat(32001)); expect(value.getSnapshot().text).toHaveLength(64000); expect(value.getSnapshot().error).toMatch(/32000/);
  });
  it('rejects lone UTF-16 surrogates before JSON can replace the original characters', async () => {
    const value = client(server(() => ({ draft: null })).http); await value.initialize(); value.setText('保留正常原文'); value.setText('不能原样传输\ud800');
    expect(value.getSnapshot().text).toBe('保留正常原文'); expect(value.getSnapshot().error).toMatch(/原样保存/);
  });
});

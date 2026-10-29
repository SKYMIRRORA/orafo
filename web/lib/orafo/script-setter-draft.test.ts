import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { createHttp, OrafoApiError, type Http } from './http';
import { ScriptSetterDraftClient, scriptSetterDraftKey, type ScriptSetterDraftContext, type ScriptSetterDraftReceipt } from './script-setter-draft';
import { emptyScriptSetterSelection, type ScriptSetterSelectionV2 } from './script-setter-v2';
import { activateSessionScope, clearSessionScope, getSessionScope } from './session-scope';
import type { Session } from './types';

const uuids = Array.from({ length: 12 }, (_, index) => `${String(index + 1).padStart(8, '0')}-1111-4111-8111-111111111111`);
const context: ScriptSetterDraftContext = { cacheScope: { schemaVersion: 1, authorityId: uuids[0], workspaceId: uuids[1], actorId: uuids[2], dataEpoch: '1', accessEpoch: '1', serverTime: '2026-10-28T00:00:00Z' }, projectId: uuids[3], branchId: uuids[4], nodeId: uuids[5] };
class MemoryStorage {
  rows = new Map<string, string>(); fail = false;
  get length() { return this.rows.size; }
  key(index: number) { return [...this.rows.keys()][index] ?? null; }
  getItem(key: string) { return this.rows.get(key) ?? null; }
  setItem(key: string, value: string) { if (this.fail) throw new Error('QuotaExceededError'); this.rows.set(key, value); }
}
const selection = (text: string): ScriptSetterSelectionV2 => ({ ...emptyScriptSetterSelection(), creativeIdea: text, keywords: ['武侠', '仙侠'] });
function receipt(body: Record<string, unknown>, selected = body.selection as ScriptSetterSelectionV2): ScriptSetterDraftReceipt {
  return { id: uuids[10], commandId: body.commandId as string, projectId: body.projectId as string, branchId: body.branchId as string, scriptEntityId: body.scriptEntityId as string, actorId: context.cacheScope.actorId, authorityId: body.authorityId as string, dataEpoch: body.dataEpoch as string, revision: Number(body.expectedRevision) + 1, selection: selected, updatedAt: '2026-10-28T01:00:00Z' };
}
const transport = (fn: (method: string, path: string, body?: Record<string, unknown>, options?: unknown) => Promise<unknown>): Pick<Http, 'request'> => ({ request: ((method, path, body, _headers, options) => fn(method, path, body as Record<string, unknown> | undefined, options)) as Http['request'] });
function make(storage: MemoryStorage, http: Pick<Http, 'request'>, ctx = context, writerId = uuids[8]) { return new ScriptSetterDraftClient(ctx, { storage, http, writerId, uuid: () => uuids[9], debounceMs: -1 }); }
const notFound = () => new OrafoApiError(404, { code: 'not_found', message: '原回执未找到' });

describe('private script setter drafts', () => {
  it('does not create a draft or claim a server save when opening an untouched empty setter', async () => {
    const storage = new MemoryStorage(), calls: string[] = [], http = transport(async method => { calls.push(method); return { draft: null }; });
    const client = make(storage, http); await client.start();
    expect(client.getSnapshot().status).toBe('ready'); expect(storage.rows.size).toBe(0); expect(calls).toEqual(['GET']); client.dispose();
  });
  it('restores exact multiselect order and unfinished Unicode after a fresh client, without sending a Run', async () => {
    const storage = new MemoryStorage(); const calls: string[] = [];
    const http = transport(async (method, path) => { calls.push(`${method} ${path}`); return { draft: null }; });
    const first = make(storage, http); await first.start(); first.setSelection(selection('  药铺🙂\n还没写完\n'));
    const reopened = make(storage, http, context, uuids[7]);
    expect(reopened.getSnapshot().selection).toEqual(selection('  药铺🙂\n还没写完\n'));
    expect(calls.every(call => call.startsWith('GET '))).toBe(true); first.dispose(); reopened.dispose();
  });
  it.each(['authorityId', 'workspaceId', 'actorId', 'dataEpoch'] as const)('isolates changed %s before any remote read', key => {
    const storage = new MemoryStorage(), http = transport(async () => ({ draft: null }));
    const first = make(storage, http); first.setSelection(selection('原账号稿'));
    const changed = { ...context, cacheScope: { ...context.cacheScope, [key]: key === 'dataEpoch' ? '2' : uuids[11] } };
    expect(make(storage, http, changed).getSnapshot().selection.creativeIdea).toBe('');
  });
  it.each(['projectId', 'branchId', 'nodeId'] as const)('isolates changed %s', key => {
    const storage = new MemoryStorage(), http = transport(async () => ({ draft: null }));
    make(storage, http).setSelection(selection('原节点稿'));
    expect(make(storage, http, { ...context, [key]: uuids[11] }).getSnapshot().selection.creativeIdea).toBe('');
  });
  it('uses keepalive and exact command/scope/CAS receipts while preserving later edits', async () => {
    const storage = new MemoryStorage(); let finish!: (value: unknown) => void; let sent: Record<string, unknown> | undefined; let options: unknown;
    const http = transport(async (method, _path, body, extra) => { if (method === 'GET') return { draft: null }; sent = body; options = extra; return new Promise(resolve => { finish = resolve; }); });
    const client = make(storage, http); await client.start(); client.setSelection(selection('发送的稿'));
    const pending = client.flush(); client.setSelection(selection('发送后继续写'));
    finish({ draft: receipt(sent!) }); await pending;
    expect(options).toEqual({ keepalive: true, assertCurrent: expect.any(Function) }); expect(client.getSnapshot()).toMatchObject({ status: 'local', revision: 1, selection: { creativeIdea: '发送后继续写' } });
    expect(new ScriptSetterDraftClient(context, { storage, http, debounceMs: -1 }).getSnapshot().selection.creativeIdea).toBe('发送后继续写'); client.dispose();
  });
  it('recovers a lost save only by its original GET even when the original receipt is temporarily missing', async () => {
    const storage = new MemoryStorage(), calls: { method: string; path: string }[] = [];
    const http = transport(async (method, path) => { calls.push({ method, path }); if (method === 'PUT') throw new OrafoApiError(0, { code: 'network', message: '失响' }); if (path.includes('/operations/')) throw notFound(); return { draft: null }; });
    const first = make(storage, http); await first.start(); first.setSelection(selection('原请求')); await first.flush(); first.dispose();
    const reopened = make(storage, http, context, uuids[7]); await reopened.start(); await reopened.flush(); await reopened.refresh();
    expect(calls.filter(call => call.method === 'PUT')).toHaveLength(1); expect(calls.filter(call => call.path.includes(`/operations/${uuids[9]}`))).toHaveLength(2);
    expect(reopened.getSnapshot()).toMatchObject({ status: 'uncertain', selection: { creativeIdea: '原请求' } }); reopened.dispose();
  });
  it('rejects an ACK for another actor or a different selection, retaining the original pending identity', async () => {
    for (const wrong of ['actor', 'selection'] as const) {
      const storage = new MemoryStorage(), http = transport(async (method, _path, body) => method === 'GET' ? { draft: null } : { draft: { ...receipt(body!), ...(wrong === 'actor' ? { actorId: uuids[11] } : { selection: selection('被替换的稿') }) } });
      const client = make(storage, http); await client.start(); client.setSelection(selection('我的稿')); expect(await client.flush()).toBe(false);
      expect(client.getSnapshot()).toMatchObject({ status: 'uncertain', selection: { creativeIdea: '我的稿' } });
      expect([...storage.rows.values()].some(raw => JSON.parse(raw).value.pending?.body.commandId === uuids[9])).toBe(true); client.dispose();
    }
  });
  it('keeps both simultaneous windows and both sides of a server CAS conflict', async () => {
    const storage = new MemoryStorage(); const remote = receipt({ commandId: uuids[6], projectId: context.projectId, branchId: context.branchId, scriptEntityId: context.nodeId, authorityId: context.cacheScope.authorityId, dataEpoch: '1', expectedRevision: 0, selection: selection('服务器版本') }); let reads = 0;
    const http = transport(async method => { if (method === 'GET') return { draft: reads++ === 0 ? null : remote }; throw new OrafoApiError(409, { code: 'SCRIPT_SETTER_REVISION_CONFLICT', message: '版本冲突' }); });
    const left = make(storage, http); await left.start(); const right = make(storage, http, context, uuids[7]);
    left.setSelection(selection('本机版本')); right.setSelection(selection('另一个窗口')); left.refreshLocal();
    expect(left.getSnapshot().alternatives.some(row => row.value.selection.creativeIdea === '另一个窗口')).toBe(true);
    await left.flush(); expect(left.getSnapshot().status).toBe('conflict'); left.chooseLocal();
    expect(left.getSnapshot().selection.creativeIdea).toBe('本机版本');
    const all = [...storage.rows.values()].map(raw => JSON.parse(raw).value.selection.creativeIdea);
    expect(all).toContain('服务器版本'); expect(all).toContain('另一个窗口'); expect(all).toContain('本机版本'); left.dispose(); right.dispose();
  });
  it('does not send a save when the exact pending marker cannot be persisted', async () => {
    const storage = new MemoryStorage(), calls: string[] = [], http = transport(async method => { calls.push(method); return { draft: null }; });
    const client = make(storage, http); await client.start(); storage.fail = true; client.setSelection(selection('RAM里最新的稿')); await client.flush();
    expect(client.getSnapshot().localSaved).toBe(false); expect(calls).toEqual(['GET']); expect(client.getSnapshot().selection.creativeIdea).toBe('RAM里最新的稿'); client.dispose();
  });
  it('can restart the same client after an effect cleanup, as React StrictMode does', async () => {
    const storage = new MemoryStorage(), http = transport(async (method, _path, body) => method === 'GET' ? { draft: null } : { draft: receipt(body!) });
    const client = make(storage, http); await client.start(); client.dispose(); await client.start(); client.setSelection(selection('重新挂载后')); expect(await client.flush()).toBe(true); expect(client.getSnapshot().status).toBe('saved'); client.dispose();
  });
  it('compares object semantics without erasing ordered author choices', () => {
    expect(scriptSetterDraftKey({ b: 2, a: ['武侠', '仙侠'] })).toBe(scriptSetterDraftKey({ a: ['武侠', '仙侠'], b: 2 }));
    expect(scriptSetterDraftKey(['武侠', '仙侠'])).not.toBe(scriptSetterDraftKey(['仙侠', '武侠']));
  });
  it('accepts the exact JSON roundtrip after an optional structure axis or entity binding is cleared', async () => {
    const storage = new MemoryStorage(), http = transport(async (method, _path, body) => method === 'GET' ? { draft: null } : { draft: receipt(JSON.parse(JSON.stringify(body))) });
    const client = make(storage, http); await client.start();
    client.setSelection({ ...selection('取消一个轴'), structure: { scopes: [{ scopeId: 'scene', plotArc: undefined }] }, characters: [{ localId: 'person1', displayName: '林岚', entityRef: undefined, tagIds: ['doctor'] }] });
    expect(await client.flush()).toBe(true); expect(client.getSnapshot().status).toBe('saved'); client.dispose();
  });
});

describe('draft PUT stays inside its original view during real HTTP authentication recovery', () => {
  beforeEach(() => activateSessionScope({ workspace: { id: context.cacheScope.workspaceId }, user: { id: context.cacheScope.actorId }, csrfToken: 'owned-draft-fixture-csrf' } as Session));
  afterEach(() => clearSessionScope());
  const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  function authFixture(status: number) {
    let enter!: () => void, release!: (value: boolean) => void;
    const entered = new Promise<void>(resolve => { enter = resolve; }), recovery = new Promise<boolean>(resolve => { release = resolve; });
    const wires: { method: string; path: string; body?: Record<string, unknown>; keepalive?: boolean }[] = [];
    const http = createHttp({ base: '/api/v1', guardSessionScope: true, retryDelayMs: 0, recoverUnauthorized: async () => { enter(); return recovery; }, fetchImpl: async (url, init) => {
      const wire = { method: init?.method ?? 'GET', path: String(url).replace('/api/v1', ''), body: typeof init?.body === 'string' ? JSON.parse(init.body) as Record<string, unknown> : undefined, keepalive: init?.keepalive };
      wires.push(wire);
      if (wire.method === 'PUT' && wires.filter(item => item.method === 'PUT').length === 1) return json({ code: status === 403 ? 'csrf_failed' : 'unauthorized', message: '首次鉴权拒绝，业务尚未执行' }, status);
      if (wire.method === 'PUT') return json({ draft: receipt(wire.body!) });
      if (wire.path.includes('/operations/')) return json({ code: 'not_found', message: '原保存仍待核对' }, 404);
      return json({ draft: null });
    } });
    http.setCsrf('owned-draft-fixture-csrf'); return { http, wires, entered, release };
  }
  const cases = [401, 403].flatMap(status => (['projectId', 'nodeId'] as const).map(change => ({ status, change })));
  it.each(cases)('blocks a second PUT after $status recovery spans a same-actor $change change and keeps the original GET identity', async ({ status, change }) => {
    const storage = new MemoryStorage(), f = authFixture(status), original = make(storage, f.http); await original.start(); original.setSelection(selection('原入口的未发送设定'));
    const session = getSessionScope(), pending = original.flush(); await f.entered;
    original.dispose(); const next = make(storage, f.http, { ...context, [change]: uuids[11] }, uuids[7]); await next.start();
    expect(getSessionScope()).toEqual(session); expect(next.getSnapshot().selection.creativeIdea).toBe('');
    f.release(true); expect(await pending).toBe(false);
    expect(f.wires.filter(wire => wire.method === 'PUT')).toHaveLength(1); expect(f.wires.find(wire => wire.method === 'PUT')).toMatchObject({ keepalive: true, body: { commandId: uuids[9], projectId: context.projectId, scriptEntityId: context.nodeId } });
    expect([...storage.rows.values()].some(raw => JSON.parse(raw).value.pending?.body.commandId === uuids[9])).toBe(true); next.dispose();
    const offset = f.wires.length, reopened = make(storage, f.http, context, uuids[6]); await reopened.start(); await reopened.flush();
    expect(f.wires.slice(offset).map(wire => [wire.method, wire.path.split('?')[0]])).toEqual([['GET', `/runtime/script-setter/v2/operations/${uuids[9]}`]]);
    expect(reopened.getSnapshot()).toMatchObject({ status: 'uncertain', selection: { creativeIdea: '原入口的未发送设定' } }); expect(f.wires.filter(wire => wire.method === 'PUT')).toHaveLength(1); reopened.dispose();
  });
  it.each([401, 403])('allows an unchanged keepalive flush to finish after %s recovery without replacing its pending command', async status => {
    const storage = new MemoryStorage(), f = authFixture(status), client = make(storage, f.http); await client.start(); client.setSelection(selection('合法离页保稿'));
    const work = client.flush(); await f.entered; f.http.setCsrf('recovered-csrf'); f.release(true);
    expect(await work).toBe(true); const puts = f.wires.filter(wire => wire.method === 'PUT'); expect(puts).toHaveLength(2); expect(puts[0].body).toEqual(puts[1].body); expect(puts.every(wire => wire.keepalive)).toBe(true); expect(client.getSnapshot()).toMatchObject({ status: 'saved', revision: 1 }); client.dispose();
  });
  it.each([401, 403])('does not revive an old pending HTTP dispatch when the same client restarts during %s recovery', async status => {
    const storage = new MemoryStorage(), f = authFixture(status), client = make(storage, f.http); await client.start(); client.setSelection(selection('清理前的原保稿'));
    const work = client.flush(); await f.entered; client.dispose(); await client.start(); f.release(true); expect(await work).toBe(false);
    expect(f.wires.filter(wire => wire.method === 'PUT')).toHaveLength(1); expect([...storage.rows.values()].some(raw => JSON.parse(raw).value.pending?.body.commandId === uuids[9])).toBe(true); client.dispose();
  });
});

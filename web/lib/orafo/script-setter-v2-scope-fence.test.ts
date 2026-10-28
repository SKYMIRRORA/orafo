import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Project } from '@/lib/studio';
import { api, createHttp, OrafoApiError, type Http } from './http';
import { requestScriptReply, type ScriptReplyInput } from './script-assistant';
import { emptyScriptSetterSelection, type ScriptSetterRunBinding, type ScriptSetterScope } from './script-setter-v2';
import type { RunRow } from './runtime';
import { saveScriptSetterBrief, readScriptSetterOperation, isScriptSetterDefiniteRejection, type ScriptSetterSavedBrief, type ScriptSetterApplication, type ScriptSetterApplyInput } from './script-setter-client';
import { ScriptSetterApplicationJournal } from './script-setter-application';
import { ScriptSetterSubmissionJournal } from './script-setter-submission';
import type { CacheScope } from './cache/scope';

vi.mock('./http', async importOriginal => {
  const actual = await importOriginal<typeof import('./http')>();
  return { ...actual, api: { ...actual.api, request: vi.fn() } };
});

const scope: ScriptSetterScope = { projectId: '11111111-1111-4111-8111-111111111111', branchId: '22222222-2222-4222-8222-222222222222', scriptEntityId: '44444444-4444-4444-8444-444444444441' };
const briefRef = { id: 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee1', revision: 3, digest: 'a'.repeat(64) };
const commandId = 'cccccccc-cccc-4ccc-8ccc-ccccccccccc1';
const runId = 'ffffffff-ffff-4fff-8fff-fffffffffff1';
const cache: CacheScope = { schemaVersion: 1, authorityId: 'dddddddd-dddd-4ddd-8ddd-ddddddddddd1', dataEpoch: '1', workspaceId: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1', actorId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1', accessEpoch: '1', serverTime: '2026-10-28T00:00:00Z' };
const project: Project = { id: scope.projectId, title: '恢复期间范围切换', kind: 'agent', style: '写实', ratio: '16:9', prompt: '', cover: '', updatedAt: 0, favorite: false, script: { id: scope.scriptEntityId, title: '原脚本', prompt: '', image: '', messages: [] }, characters: [], scenes: [], shots: [] };
const answer = { reply: '只读取原结果。', document: null, issues: [] };
const matrix = [401, 403].flatMap(status => ['project', 'node'].map(change => ({ status, change })));
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
function deferred<T>() { let resolve!: (value: T) => void; const promise = new Promise<T>(yes => { resolve = yes; }); return { promise, resolve }; }
type Wire = { method: string; path: string; body: Record<string, unknown> | undefined };
function fixture(status: number, successful: (wire: Wire) => Response) {
  let rejected = false;
  const wires: Wire[] = [], entered = deferred<void>(), release = deferred<boolean>();
  const recoverUnauthorized = vi.fn(async () => { entered.resolve(); return release.promise; });
  const http = createHttp({ base: '/api/v1', recoverUnauthorized, retryDelayMs: 0, fetchImpl: vi.fn(async (url: string | URL | Request, init?: RequestInit) => {
    const wire: Wire = { method: init?.method ?? 'GET', path: String(url).replace('/api/v1', ''), body: typeof init?.body === 'string' ? JSON.parse(init.body) : undefined };
    wires.push(wire);
    if (wire.method !== 'GET' && !rejected) { rejected = true; return json({ code: status === 403 ? 'csrf_failed' : 'unauthorized', message: '首次鉴权拒绝，尚未执行业务' }, status); }
    return successful(wire);
  }) });
  http.setCsrf('fixture-csrf');
  return { http, wires, entered, release, recoverUnauthorized };
}
function logicalView() {
  const original = { actorId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1', projectId: scope.projectId, nodeId: scope.scriptEntityId };
  let current = { ...original };
  return {
    stillCurrent: () => current.actorId === original.actorId && current.projectId === original.projectId && current.nodeId === original.nodeId,
    change: (kind: string) => { current = { ...current, ...(kind === 'project' ? { projectId: '11111111-1111-4111-8111-111111111119' } : { nodeId: '44444444-4444-4444-8444-444444444449' }) }; },
    restore: () => { current = { ...original }; },
    assertCurrent: () => { if (current.actorId !== original.actorId || current.projectId !== original.projectId || current.nodeId !== original.nodeId) throw new OrafoApiError(0, { code: 'script_setter_scope_changed', message: '同账号已切换到另一个工程或节点' }); },
  };
}
class MemoryStorage {
  readonly values = new Map<string, string>();
  readonly getItem = vi.fn((key: string) => this.values.get(key) ?? null);
  readonly setItem = vi.fn((key: string, value: string) => { this.values.set(key, value); });
}
const locks = { request: async <T>(_name: string, callback: () => Promise<T>) => callback() };
const saveInput = () => ({ commandId, expectedRevision: 2, expectedId: briefRef.id, actorId: cache.actorId, previewDigest: briefRef.digest, selection: emptyScriptSetterSelection() });
const savedBrief = (): ScriptSetterSavedBrief => ({ ...scope, ...briefRef, commandId, actorId: cache.actorId, selection: emptyScriptSetterSelection(), compilerVersion: 'script-setter-compiler-v2.1', compiledText: '原命令保存的一场设定', constraints: [], sourcePins: [{ kind: 'script', id: scope.scriptEntityId, revision: 1, digest: 'd'.repeat(64) }], updatedAt: '2026-10-28T00:00:00Z' });
const applyInput = (): ScriptSetterApplyInput => ({ ...scope, commandId, runId, briefRef });
const application = (): ScriptSetterApplication => ({ ...applyInput(), actorId: cache.actorId, result: { commandId, projectRevision: 2, revisions: { [scope.scriptEntityId]: 2 }, changes: [], eventId: 1, branchId: scope.branchId, branchHeadRevision: 2 } });
function runtimeRow(id: string, goal: string): RunRow {
  const binding: ScriptSetterRunBinding = { schemaVersion: 2, briefRef, brief: { ...briefRef, selection: emptyScriptSetterSelection(), compilerVersion: 'script-setter-compiler-v2.1', compiledText: '一场分镜', constraints: [], sourcePins: [], updatedAt: '2026-10-28T00:00:00Z' }, sources: [{ kind: 'script', id: scope.scriptEntityId, revision: 1, title: '原脚本', content: '', properties: {} }], requestGoal: goal, requestDigest: 'b'.repeat(64), inputDigest: 'c'.repeat(64) };
  return { id, state: 'succeeded', planRevision: 1, modality: 'text', goal: '服务器编译原输入', scope: { projectId: scope.projectId, branchId: scope.branchId, objectIds: [scope.scriptEntityId] }, scriptSetter: binding, result: { text: JSON.stringify(answer) }, createdAt: '2026-10-28T00:00:00Z', updatedAt: '2026-10-28T00:00:00Z' };
}

beforeEach(() => { vi.mocked(api.request).mockReset(); });

describe('same-actor view scope fences survive real HTTP authentication recovery', () => {
  it.each(matrix)('does not re-POST a prepared Run after $status recovery spans a $change change', async ({ status, change }) => {
    const view = logicalView(); let id = '', goal = '';
    const f = fixture(status, wire => wire.path === '/runtime/capabilities' ? json({ capabilities: [{ id: 'text.generate', available: true }] }) : json(runtimeRow(id, goal)));
    vi.mocked(api.request).mockImplementation(f.http.request as Http['request']);
    const prepared = vi.fn((runId: string) => { id = runId; });
    const rejected = vi.fn(), started = vi.fn();
    const input: ScriptReplyInput = { project, branchId: scope.branchId, instruction: '按确认设定写一场分镜。', mode: 'general', section: 'outline', scriptSetter: { schemaVersion: 2, briefRef }, signal: new AbortController().signal, stillCurrent: view.stillCurrent, onRunPrepared: prepared, onRunRejected: rejected, onRunStarted: started };
    const work = requestScriptReply(input); const failed = expect(work).rejects.toBeDefined();
    await f.entered.promise;
    goal = String(f.wires.find(wire => wire.method === 'POST')?.body?.goal);
    view.change(change); f.release.resolve(true); await failed;
    expect(f.wires.filter(wire => wire.method === 'POST')).toHaveLength(1);
    expect(prepared).toHaveBeenCalledOnce(); expect(rejected).not.toHaveBeenCalled(); expect(started).not.toHaveBeenCalled();
    view.restore(); const offset = f.wires.length;
    await expect(requestScriptReply({ ...input, resumeId: id, signal: new AbortController().signal })).resolves.toMatchObject({ ...answer, scriptSetterRef: briefRef });
    expect(f.wires.slice(offset).map(wire => [wire.method, wire.path])).toEqual([['GET', `/runtime/runs/${id}`]]);
    expect(f.wires.filter(wire => wire.method === 'POST')).toHaveLength(1);
  });

  it.each(matrix)('keeps the original Brief saving marker after $status recovery spans a $change change', async ({ status, change }) => {
    const view = logicalView(), storage = new MemoryStorage(); let visible = false;
    const marker = new ScriptSetterSubmissionJournal(cache, scope, storage, locks);
    const original = marker.write({ schemaVersion: 1, scopeKey: marker.scopeKey, commandId, selectionDigest: 'b'.repeat(64), previewDigest: briefRef.digest, expectedRevision: 2, expectedId: briefRef.id, state: 'saving', updatedAt: 1 });
    const f = fixture(status, wire => wire.method === 'GET' && !visible ? json({ code: 'not_found', message: '原回执暂不可读' }, 404) : json({ brief: savedBrief() }));
    const work = saveScriptSetterBrief(scope, { ...saveInput(), assertCurrent: view.assertCurrent }, f.http);
    const failed = expect(work).rejects.toSatisfy((error: unknown) => !isScriptSetterDefiniteRejection(error));
    await f.entered.promise; view.change(change); f.release.resolve(true); await failed;
    expect(f.wires.filter(wire => wire.method === 'POST')).toHaveLength(1);
    expect(marker.read()).toEqual(original);
    view.restore(); visible = true; const offset = f.wires.length;
    await expect(readScriptSetterOperation(scope, original.commandId, 'brief', f.http)).resolves.toMatchObject({ commandId, id: briefRef.id });
    expect(f.wires.slice(offset).map(wire => wire.method)).toEqual(['GET']);
    expect(f.wires.filter(wire => wire.method === 'GET').every(wire => wire.path.includes(`/operations/${commandId}?`))).toBe(true);
    expect(f.wires.filter(wire => wire.method === 'POST')).toHaveLength(1);
  });

  it.each(matrix)('keeps application pending after $status recovery spans a $change change, then reads only its original command', async ({ status, change }) => {
    const view = logicalView(), storage = new MemoryStorage(); let visible = false;
    const f = fixture(status, wire => wire.method === 'GET' && !visible ? json({ code: 'not_found', message: '原回执暂不可读' }, 404) : json({ application: application() }));
    const uuid = vi.fn(() => commandId);
    const journal = new ScriptSetterApplicationJournal(cache, scope, runId, { storage, locks, http: f.http, uuid, assertCurrent: view.assertCurrent });
    const work = journal.apply(briefRef); const failed = expect(work).rejects.toSatisfy((error: unknown) => !isScriptSetterDefiniteRejection(error));
    await f.entered.promise; view.change(change); f.release.resolve(true); await failed;
    expect(f.wires.filter(wire => wire.method === 'POST')).toHaveLength(1);
    expect(journal.read()).toMatchObject({ state: 'pending', request: applyInput() });
    view.restore(); visible = true; const offset = f.wires.length;
    await expect(journal.apply(briefRef)).resolves.toMatchObject({ commandId, runId });
    expect(f.wires.slice(offset).map(wire => wire.method)).toEqual(['GET']);
    expect(f.wires.filter(wire => wire.method === 'GET').every(wire => wire.path.includes(`/operations/${commandId}?`))).toBe(true);
    expect(f.wires.filter(wire => wire.method === 'POST')).toHaveLength(1); expect(uuid).toHaveBeenCalledOnce();
  });

  it.each([401, 403].flatMap(status => ['runtime', 'brief', 'application'].map(kind => ({ status, kind }))))('allows one ordinary $status recovery replay while the original $kind scope remains current', async ({ status, kind }) => {
    const view = logicalView(); let id = runId, goal = '';
    const f = fixture(status, wire => {
      if (wire.path === '/runtime/capabilities') return json({ capabilities: [{ id: 'text.generate', available: true }] });
      if (kind === 'runtime') { goal = String(wire.body?.goal ?? goal); return json(runtimeRow(id, goal)); }
      return json(kind === 'brief' ? { brief: savedBrief() } : { application: application() });
    });
    let work: Promise<unknown>;
    if (kind === 'runtime') {
      vi.mocked(api.request).mockImplementation(f.http.request as Http['request']);
      work = requestScriptReply({ project, branchId: scope.branchId, instruction: '按确认设定写一场。', mode: 'general', section: 'outline', scriptSetter: { schemaVersion: 2, briefRef }, signal: new AbortController().signal, stillCurrent: view.stillCurrent, onRunPrepared: prepared => { id = prepared; } });
    } else if (kind === 'brief') work = saveScriptSetterBrief(scope, { ...saveInput(), assertCurrent: view.assertCurrent }, f.http);
    else work = new ScriptSetterApplicationJournal(cache, scope, runId, { storage: new MemoryStorage(), locks, http: f.http, uuid: () => commandId, assertCurrent: view.assertCurrent }).apply(briefRef);
    await f.entered.promise; f.release.resolve(true); await expect(work).resolves.toBeDefined();
    const writes = f.wires.filter(wire => wire.method === 'POST');
    expect(writes).toHaveLength(2); expect(writes[1]).toEqual(writes[0]); expect(f.recoverUnauthorized).toHaveBeenCalledOnce();
  });

  it('checks the current view again after an application waits for the cross-window lock, before creating a marker or ID', async () => {
    const view = logicalView(), storage = new MemoryStorage(), entered = deferred<void>(), release = deferred<void>();
    const fetchImpl = vi.fn(async () => json({ application: application() }));
    const http = createHttp({ fetchImpl }), uuid = vi.fn(() => commandId);
    const queuedLocks = { request: async <T>(_name: string, callback: () => Promise<T>) => { entered.resolve(); await release.promise; return callback(); } };
    const journal = new ScriptSetterApplicationJournal(cache, scope, runId, { storage, locks: queuedLocks, http, uuid, assertCurrent: view.assertCurrent });
    const work = journal.apply(briefRef), failed = expect(work).rejects.toBeDefined();
    await entered.promise; view.change('node'); release.resolve(); await failed;
    expect(fetchImpl).not.toHaveBeenCalled(); expect(uuid).not.toHaveBeenCalled(); expect(storage.setItem).not.toHaveBeenCalled(); expect(journal.read()).toBeNull();
  });

  it('does not reopen a definite refusal while a same-actor view changes waiting for its retry lock', async () => {
    const view = logicalView(), storage = new MemoryStorage(), entered = deferred<void>(), release = deferred<void>(); let lockCount = 0;
    const fetchImpl = vi.fn(async () => json({ code: 'unauthorized', message: '服务端明确拒绝' }, 401));
    const http = createHttp({ fetchImpl }), uuid = vi.fn(() => commandId);
    const queuedLocks = { request: async <T>(_name: string, callback: () => Promise<T>) => { if (++lockCount === 2) { entered.resolve(); await release.promise; } return callback(); } };
    const journal = new ScriptSetterApplicationJournal(cache, scope, runId, { storage, locks: queuedLocks, http, uuid, assertCurrent: view.assertCurrent });
    await expect(journal.apply(briefRef)).rejects.toMatchObject({ status: 401 });
    expect(journal.read()?.state).toBe('retryable_refusal'); const writes = storage.setItem.mock.calls.length;
    const work = journal.apply(briefRef), failed = expect(work).rejects.toBeDefined();
    await entered.promise; view.change('project'); release.resolve(); await failed;
    expect(fetchImpl).toHaveBeenCalledOnce(); expect(storage.setItem).toHaveBeenCalledTimes(writes); expect(journal.read()?.state).toBe('retryable_refusal'); expect(uuid).toHaveBeenCalledOnce();
  });

  it('checks view scope after the original refusal receipt GET and before reopening pending or retrying its POST', async () => {
    const view = logicalView(), storage = new MemoryStorage(), entered = deferred<void>(), release = deferred<Response>(); let getCount = 0;
    const methods: string[] = [];
    const http = createHttp({ fetchImpl: vi.fn(async (_url: string | URL | Request, init?: RequestInit) => {
      methods.push(init?.method ?? 'GET');
      if (init?.method === 'POST') return json({ code: 'unauthorized', message: '服务端明确拒绝' }, 401);
      if (++getCount === 1) { entered.resolve(); return release.promise; }
      return json({ application: application() });
    }) });
    const journal = new ScriptSetterApplicationJournal(cache, scope, runId, { storage, locks, http, uuid: () => commandId, assertCurrent: view.assertCurrent });
    await expect(journal.apply(briefRef)).rejects.toMatchObject({ status: 401 }); const writes = storage.setItem.mock.calls.length;
    const work = journal.apply(briefRef), failed = expect(work).rejects.toBeDefined();
    await entered.promise; view.change('node'); release.resolve(json({ code: 'not_found', message: '未找到原操作' }, 404)); await failed;
    expect(methods).toEqual(['POST', 'GET']); expect(journal.read()?.state).toBe('retryable_refusal'); expect(storage.setItem).toHaveBeenCalledTimes(writes);
    view.restore(); await expect(journal.apply(briefRef)).resolves.toMatchObject({ commandId });
    expect(methods).toEqual(['POST', 'GET', 'GET']); expect(journal.read()?.state).toBe('applied');
  });
});

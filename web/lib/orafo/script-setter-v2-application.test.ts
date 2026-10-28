import { describe, expect, it, vi } from 'vitest';
import { ScriptSetterApplicationJournal } from './script-setter-application';
import { createHttp, OrafoApiError, type Http } from './http';
import { ScriptSetterProtocolError, type ScriptSetterApplication, type ScriptSetterApplyInput } from './script-setter-client';
import type { CacheScope } from './cache/scope';
import type { ScriptSetterScope } from './script-setter-v2';

const cache: CacheScope = { schemaVersion: 1, authorityId: 'dddddddd-dddd-4ddd-8ddd-ddddddddddd1', dataEpoch: '1', workspaceId: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1', actorId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1', accessEpoch: '1', serverTime: '2026-10-28T00:00:00Z' };
const scope: ScriptSetterScope = { projectId: '11111111-1111-4111-8111-111111111111', branchId: '22222222-2222-4222-8222-222222222222', scriptEntityId: '44444444-4444-4444-8444-444444444441' };
const runId = 'ffffffff-ffff-4fff-8fff-fffffffffff1', commandId = 'cccccccc-cccc-4ccc-8ccc-ccccccccccc1';
const briefRef = { id: 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee1', revision: 3, digest: 'a'.repeat(64) };
const input = (): ScriptSetterApplyInput => ({ ...scope, runId, commandId, briefRef });
const receipt = (): ScriptSetterApplication => ({ ...input(), actorId: cache.actorId, result: { commandId, projectRevision: 2, revisions: { [scope.scriptEntityId]: 4 }, changes: [], eventId: 1, branchId: scope.branchId, branchHeadRevision: 2 } });
class MemoryStorage {
  readonly values = new Map<string, string>();
  readonly getItem = vi.fn((key: string) => this.values.get(key) ?? null);
  readonly setItem = vi.fn((key: string, value: string) => { this.values.set(key, value); });
}
class SerialLocks {
  private tails = new Map<string, Promise<unknown>>();
  request<T>(name: string, work: () => Promise<T>): Promise<T> {
    const result = (this.tails.get(name) ?? Promise.resolve()).catch(() => undefined).then(work);
    this.tails.set(name, result.catch(() => undefined)); return result;
  }
}
const transport = (implementation: (method: string, path: string, body?: unknown) => unknown) => ({ request: vi.fn(async (method: string, path: string, body?: unknown) => implementation(method, path, body)) } as unknown as Pick<Http, 'request'>);
const setup = (http: Pick<Http, 'request'>, storage = new MemoryStorage(), locks: SerialLocks | null = new SerialLocks()) => {
  const uuid = vi.fn(() => commandId);
  const journal = new ScriptSetterApplicationJournal(cache, scope, runId, { storage, locks, http, uuid });
  return { journal, storage, uuid };
};
const fault = (status: number) => new OrafoApiError(status, { code: status === 0 ? 'network' : status === 404 ? 'not_found' : `fixture_${status}`, message: `隔离状态${status}` });

describe('result application journals preserve original operations through known refusals and unknown outcomes', () => {
  it('persists pending before POST and applied before reporting success, then performs only GET', async () => {
    let current: ScriptSetterApplicationJournal;
    const http = transport(method => { if (method === 'POST') expect(current.read()?.state).toBe('pending'); return { application: receipt() }; });
    const f = setup(http); current = f.journal;
    await expect(current.apply(briefRef)).resolves.toMatchObject({ commandId });
    expect(current.read()?.state).toBe('applied');
    await expect(current.apply(briefRef)).resolves.toMatchObject({ commandId });
    expect(vi.mocked(http.request).mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
    expect(f.uuid).toHaveBeenCalledOnce();
  });

  it.each([401, 403, 429])('explicitly recovers a proven temporary %i refusal using GET then the same original command only after 404', async status => {
    let phase = 'first'; let current: ScriptSetterApplicationJournal;
    const http = transport(method => {
      if (phase === 'first') throw fault(status);
      if (method === 'GET') throw fault(404);
      expect(current.read()?.state).toBe('pending');
      return { application: receipt() };
    });
    const f = setup(http); current = f.journal;
    await expect(current.apply(briefRef)).rejects.toBeInstanceOf(OrafoApiError);
    expect(current.read()?.state).toBe('retryable_refusal');
    phase = 'explicit-retry';
    await expect(current.apply(briefRef)).resolves.toMatchObject({ commandId, runId });
    const calls = vi.mocked(http.request).mock.calls;
    expect(calls.map(call => call[0])).toEqual(['POST', 'GET', 'POST']);
    expect(calls[0][2]).toEqual(input()); expect(calls[2][2]).toEqual(calls[0][2]);
    expect(f.uuid).toHaveBeenCalledOnce(); expect(current.read()?.state).toBe('applied');
  });

  it.each([401, 403, 429, 500, 0])('never repeats a temporarily refused application while the original receipt GET returns %i', async status => {
    let phase = 'first';
    const http = transport(() => { throw fault(phase === 'first' ? 401 : status); });
    const { journal, uuid } = setup(http);
    await expect(journal.apply(briefRef)).rejects.toBeDefined(); phase = 'receipt-unavailable';
    await expect(journal.apply(briefRef)).rejects.toBeDefined();
    expect(vi.mocked(http.request).mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
    expect(journal.read()?.state).toBe('retryable_refusal'); expect(uuid).toHaveBeenCalledOnce();
  });

  it.each([0, 503])('keeps an uncertain %i write pending and later reads only its original receipt', async status => {
    let recovered = false;
    const http = transport(method => {
      if (method === 'POST') throw fault(status);
      if (!recovered) throw fault(404);
      return { application: receipt() };
    });
    const { journal, uuid } = setup(http);
    await expect(journal.apply(briefRef)).rejects.toBeDefined();
    expect(journal.read()?.state).toBe('pending'); recovered = true;
    await expect(journal.apply(briefRef)).resolves.toMatchObject({ commandId });
    expect(vi.mocked(http.request).mock.calls.map(call => call[0])).toEqual(['POST', 'GET', 'GET']);
    expect(uuid).toHaveBeenCalledOnce();
  });

  it('keeps a locally synthesized auth_scope_changed 401 pending even when a later original GET returns 404', async () => {
    let recovered = false;
    const http = transport(method => {
      if (method === 'POST') throw new OrafoApiError(401, { code: 'auth_scope_changed', message: '原写可能已提交，不能当确定拒绝' });
      if (!recovered) throw fault(404);
      return { application: receipt() };
    });
    const { journal, uuid } = setup(http);
    await expect(journal.apply(briefRef)).rejects.toBeDefined();
    expect(journal.read()?.state).toBe('pending');
    await expect(journal.apply(briefRef)).rejects.toBeDefined();
    expect(journal.read()?.state).toBe('pending');
    recovered = true;
    await expect(journal.apply(briefRef)).resolves.toMatchObject({ commandId, runId });
    expect(vi.mocked(http.request).mock.calls.filter(call => call[0] === 'POST')).toHaveLength(1);
    expect(vi.mocked(http.request).mock.calls.filter(call => call[0] === 'GET').every(call => call[1].includes(`/operations/${commandId}?`))).toBe(true);
    expect(uuid).toHaveBeenCalledOnce();
  });

  it.each([200, 202])('keeps an unreadable successful HTTP %i application pending and recovers only its original receipt', async status => {
    let recovered = false;
    const fetchImpl = vi.fn(async (_url: string | URL | Request, init?: RequestInit) => {
      if (init?.method === 'POST') return new Response('{broken-json', { status, headers: { 'Content-Type': 'application/json' } });
      return new Response(JSON.stringify(recovered ? { application: receipt() } : { code: 'not_found', message: '尚未核到原回执' }), {
        status: recovered ? 200 : 404, headers: { 'Content-Type': 'application/json' },
      });
    });
    const http = createHttp({ base: '/api/v1', fetchImpl });
    const { journal, uuid } = setup(http);
    await expect(journal.apply(briefRef)).rejects.toMatchObject({ status, code: 'bad_response' });
    expect(journal.read()).toMatchObject({ state: 'pending', request: input() });
    await expect(journal.apply(briefRef)).rejects.toMatchObject({ status: 404 });
    expect(journal.read()).toMatchObject({ state: 'pending', request: input() });
    recovered = true;
    await expect(journal.apply(briefRef)).resolves.toMatchObject({ commandId, runId });
    expect(fetchImpl.mock.calls.map(call => call[1]?.method)).toEqual(['POST', 'GET', 'GET', 'GET']);
    expect(fetchImpl.mock.calls.slice(1).every(call => String(call[0]).includes(`/operations/${commandId}?`))).toBe(true);
    expect(uuid).toHaveBeenCalledOnce();
    expect(journal.read()?.state).toBe('applied');
  });

  it('allows a legacy or permanent refused record to be reconciled by a valid original receipt, without another POST', async () => {
    let recovered = false;
    const http = transport(method => {
      if (method === 'POST') throw new OrafoApiError(409, { code: 'SCRIPT_SETTER_SOURCE_CONFLICT', message: '原稿已变更' });
      if (recovered) return { application: receipt() };
      throw fault(404);
    });
    const { journal } = setup(http);
    await expect(journal.apply(briefRef)).rejects.toBeDefined(); expect(journal.read()?.state).toBe('refused');
    recovered = true;
    await expect(journal.apply(briefRef)).resolves.toMatchObject({ commandId });
    expect(vi.mocked(http.request).mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
    expect(journal.read()?.state).toBe('applied');
  });

  it('never converts a permanent source/CAS rejection and an absent receipt into a new application', async () => {
    const http = transport(method => { throw method === 'POST' ? new OrafoApiError(409, { code: 'SCRIPT_SETTER_SOURCE_CONFLICT', message: '原稿已变更' }) : fault(404); });
    const { journal, uuid } = setup(http);
    await expect(journal.apply(briefRef)).rejects.toBeDefined();
    await expect(journal.apply(briefRef)).rejects.toBeDefined();
    expect(journal.read()?.state).toBe('refused');
    expect(vi.mocked(http.request).mock.calls.filter(call => call[0] === 'POST')).toHaveLength(1);
    expect(uuid).toHaveBeenCalledOnce();
  });

  it('does not undo an applied marker or repeat a write when a later receipt read is temporarily unauthorized', async () => {
    let authorized = true;
    const http = transport(() => { if (!authorized) throw fault(401); return { application: receipt() }; });
    const { journal } = setup(http);
    await journal.apply(briefRef); authorized = false;
    await expect(journal.apply(briefRef)).rejects.toBeDefined();
    expect(journal.read()?.state).toBe('applied');
    expect(vi.mocked(http.request).mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
  });

  it.each(['bad-json', 'unknown-version', 'wrong-namespace'])('preserves a damaged or foreign %s record and performs no HTTP', async kind => {
    const http = transport(() => ({ application: receipt() }));
    const { journal, storage } = setup(http);
    const raw = kind === 'bad-json' ? '{broken' : JSON.stringify({ schemaVersion: kind === 'unknown-version' ? 99 : 1, namespace: kind === 'wrong-namespace' ? 'another-principal' : journal.namespace, request: input(), state: 'pending' });
    storage.values.set(journal.key, raw);
    await expect(journal.apply(briefRef)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    expect(storage.values.get(journal.key)).toBe(raw); expect(storage.setItem).not.toHaveBeenCalled(); expect(http.request).not.toHaveBeenCalled();
  });

  it('does not POST without readable, durable, confirmed local storage', async () => {
    const http = transport(() => ({ application: receipt() }));
    const missing = new ScriptSetterApplicationJournal(cache, scope, runId, { storage: null, locks: new SerialLocks(), http });
    await expect(missing.apply(briefRef)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    const unreadable = new MemoryStorage(); unreadable.getItem.mockImplementation(() => { throw new Error('denied'); });
    await expect(setup(http, unreadable).journal.apply(briefRef)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    const full = new MemoryStorage(); full.setItem.mockImplementation(() => { throw new Error('quota'); });
    await expect(setup(http, full).journal.apply(briefRef)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    const unconfirmed = new MemoryStorage(); unconfirmed.getItem.mockImplementation(() => null);
    await expect(setup(http, unconfirmed).journal.apply(briefRef)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    expect(http.request).not.toHaveBeenCalled();
  });

  it('serializes two windows so the later one only reads the first original application', async () => {
    let release!: () => void;
    const gate = new Promise<void>(resolve => { release = resolve; });
    const http = transport(async method => { if (method === 'POST') await gate; return { application: receipt() }; });
    const storage = new MemoryStorage(), locks = new SerialLocks();
    const a = setup(http, storage, locks), b = setup(http, storage, locks);
    const first = a.journal.apply(briefRef), second = b.journal.apply(briefRef);
    await vi.waitFor(() => expect(vi.mocked(http.request).mock.calls.map(call => call[0])).toEqual(['POST']));
    release(); await Promise.all([first, second]);
    expect(vi.mocked(http.request).mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
    expect(a.uuid).toHaveBeenCalledOnce(); expect(b.uuid).not.toHaveBeenCalled();
  });

  it('rejects a changed brief on recovery and a missing browser lock before any new HTTP request', async () => {
    const http = transport(() => ({ application: receipt() }));
    const { journal } = setup(http); await journal.apply(briefRef); vi.mocked(http.request).mockClear();
    await expect(journal.apply({ ...briefRef, revision: 4 })).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    await expect(setup(http, new MemoryStorage(), null).journal.apply(briefRef)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    expect(http.request).not.toHaveBeenCalled();
  });
});

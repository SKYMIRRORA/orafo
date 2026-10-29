import { describe, expect, it } from 'vitest';
import { createHttp } from './http';
import { ScriptSetterApplicationJournal } from './script-setter-application';
import { ScriptSetterProtocolError, type ScriptSetterApplication } from './script-setter-client';
import type { CacheScope } from './cache/scope';

const cache: CacheScope = { schemaVersion: 1, authorityId: 'dddddddd-dddd-4ddd-8ddd-ddddddddddd1', dataEpoch: '1', workspaceId: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1', actorId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1', accessEpoch: '1', serverTime: '2026-10-28T00:00:00Z' };
const scope = { projectId: '11111111-1111-4111-8111-111111111111', branchId: '22222222-2222-4222-8222-222222222222', scriptEntityId: '44444444-4444-4444-8444-444444444441' };
const runId = 'ffffffff-ffff-4fff-8fff-fffffffffff1', commandId = 'cccccccc-cccc-4ccc-8ccc-ccccccccccc1';
const briefRef = { id: 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee1', revision: 3, digest: 'a'.repeat(64) };
const application: ScriptSetterApplication = { ...scope, commandId, runId, briefRef, actorId: cache.actorId, result: { commandId, projectRevision: 2, revisions: { [scope.scriptEntityId]: 4 }, changes: [], eventId: 1, branchId: scope.branchId } };
const json = (value: unknown, status = 200) => new Response(JSON.stringify(value), { status, headers: { 'Content-Type': 'application/json' } });
function deferred() { let resolve!: () => void; const promise = new Promise<void>(done => { resolve = done; }); return { promise, resolve }; }

describe('a completed server write cannot authorize refreshing a newer local document', () => {
  it.each(['new-write', 'pending-read', 'refused-read'] as const)('records the original ACK but rejects the stale %s consumer, then recovers only that command', async phase => {
    const values = new Map<string, string>(), methods: string[] = [];
    const entered = deferred(), release = deferred();
    let localDocument = 'original', delay = false, first = true, acknowledged = false;
    const assertCurrent = () => { if (localDocument !== 'original') throw new ScriptSetterProtocolError('原稿已变化，保留新稿和原写回结果。'); };
    const http = createHttp({ base: '/api/v1', fetchImpl: async (url, init) => {
      const method = init?.method ?? 'GET'; methods.push(method);
      if (phase !== 'new-write' && first) {
        first = false;
        return json({ code: phase === 'refused-read' ? 'unauthorized' : 'unavailable', message: '保留原操作' }, phase === 'refused-read' ? 401 : 503);
      }
      if (phase === 'pending-read' && !delay && !acknowledged) return json({ code: 'not_found', message: '尚未核到' }, 404);
      expect(String(url)).toContain(method === 'POST' ? '/apply' : `/operations/${commandId}?`);
      if (delay) { entered.resolve(); await release.promise; }
      acknowledged = true; return json({ application });
    } });
    const journal = new ScriptSetterApplicationJournal(cache, scope, runId, {
      storage: { getItem: key => values.get(key) ?? null, setItem: (key, value) => { values.set(key, value); } },
      locks: { request: async (_name, callback) => callback() }, http, uuid: () => commandId, assertCurrent,
    });
    if (phase !== 'new-write') await expect(journal.apply(briefRef)).rejects.toBeDefined();
    delay = true;
    const work = journal.apply(briefRef);
    const rejected = expect(work).rejects.toThrow('原稿已变化');
    await entered.promise;
    localDocument = 'new unsaved document'; release.resolve();
    await rejected;
    expect(journal.read()).toMatchObject({ state: 'applied', request: { commandId, runId, briefRef } });
    const writesBeforeRecovery = methods.filter(method => method === 'POST').length;
    localDocument = 'original'; delay = false;
    await expect(journal.apply(briefRef)).resolves.toEqual(application);
    expect(methods.at(-1)).toBe('GET');
    expect(methods.filter(method => method === 'POST')).toHaveLength(writesBeforeRecovery);
    expect(writesBeforeRecovery).toBe(1);
  });
});

import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest';
import { RunDiagnosticsReader, parseRunDiagnostics } from './run-diagnostics';
import { activateSessionScope, clearSessionScope } from './session-scope';
import { OrafoApiError, type Http } from './http';
import type { Session } from './types';

const scope = { workspaceId: '11111111-1111-4111-8111-111111111111', actorId: '22222222-2222-4222-8222-222222222222', projectId: '33333333-3333-4333-8333-333333333333', branchId: '44444444-4444-4444-8444-444444444444', runId: '55555555-5555-4555-8555-555555555555' };
const time = '2026-10-28T14:00:00Z';
const operationId = scope.runId + '-step-0001';
function response() { return { schemaVersion: 1, identity: { ...scope }, run: { revision: 2, state: 'waiting_external', modality: 'image', createdAt: time }, updatedAt: time, sourceAvailable: true, parameters: [{ key: 'size', value: 'small', source: 'run_snapshot' }], attempts: [{ operationId, step: 1, status: 'unknown_outcome', createdAt: time, updatedAt: time, providerModel: 'original-model', providerAdapter: 'original-adapter', certainty: 'unknown', parameters: [{ key: 'size', value: 'small', source: 'attempt_request' }], fee: { priceVersion: 'original-price', sku: 'original-image', reservedCredits: '10', status: 'held', createdAt: time, updatedAt: time } }], events: [{ seq: 1, type: 'attempt.intent_saved', occurredAt: time, operationId }], omissions: ['HTTP耗时和配置层级未记录。'] }; }
function active(actor = scope.actorId, csrf = 'original') { activateSessionScope({ user: { id: actor }, workspace: { id: scope.workspaceId }, csrfToken: csrf } as Session); }
function deferred<T>() { let resolve!: (value: T) => void; const promise = new Promise<T>(done => { resolve = done; }); return { resolve, promise }; }

describe('private original Run diagnostics', () => {
  beforeEach(() => { clearSessionScope(); active(); });
  afterEach(() => { clearSessionScope(); });

  it('keeps held unknown settlement absent and missing ledger distinct from zero', () => {
    const value = parseRunDiagnostics(response(), scope);
    expect(value.attempts[0].fee?.reservedCredits).toBe('10');
    expect(value.attempts[0].fee?.settledCredits).toBeUndefined();
    const missing = response(); delete (missing.attempts[0] as { fee?: unknown }).fee;
    expect(parseRunDiagnostics(missing, scope).attempts[0].fee).toBeUndefined();
  });

  it('rejects another identity, private bodies and impossible ledger totals', () => {
    const foreign = response(); foreign.identity.actorId = '66666666-6666-4666-8666-666666666666';
    expect(() => parseRunDiagnostics(foreign, scope)).toThrow();
    expect(() => parseRunDiagnostics({ ...response(), prompt: 'PRIVATE' }, scope)).toThrow();
    const bad = response(); Object.assign(bad.attempts[0].fee, { settledCredits: '0' });
    expect(() => parseRunDiagnostics(bad, scope)).toThrow();
    const changed = response(); Object.assign(changed.attempts[0].fee, { status: 'settled', settledCredits: '3', releasedCredits: '8' });
    expect(() => parseRunDiagnostics(changed, scope)).toThrow();
  });

  it('preserves int64 credit precision and rejects numeric or noncanonical money', () => {
    const exact = response(); exact.attempts[0].fee.reservedCredits = '9007199254740993';
    expect(parseRunDiagnostics(exact, scope).attempts[0].fee?.reservedCredits).toBe('9007199254740993');
    for (const value of [9007199254740992, '01', '9223372036854775808', '-1']) {
      const invalid = response(); Object.assign(invalid.attempts[0].fee, { reservedCredits: value }); expect(() => parseRunDiagnostics(invalid, scope)).toThrow();
    }
  });

  it('rejects duplicate attempts, reversed events and invented operation links', () => {
    const repeated = response(); repeated.attempts.push({ ...repeated.attempts[0] }); expect(() => parseRunDiagnostics(repeated, scope)).toThrow();
    const step = response(); step.attempts.push({ ...step.attempts[0], operationId: operationId + '-other' }); expect(() => parseRunDiagnostics(step, scope)).toThrow();
    const reversed = response(); reversed.events = [{ ...reversed.events[0], seq: 2 }, reversed.events[0]]; expect(() => parseRunDiagnostics(reversed, scope)).toThrow();
    const unrelated = response(); unrelated.events[0].operationId += '-other'; expect(() => parseRunDiagnostics(unrelated, scope)).toThrow();
  });

  it('issues one exact GET and never dispatches or changes an unknown hold', async () => {
    const request = vi.fn().mockResolvedValue(response()); const reader = new RunDiagnosticsReader(scope, { request } as Pick<Http, 'request'>);
    await reader.load(); expect(request).toHaveBeenCalledTimes(1);
    const [method, path, body, , options] = request.mock.calls[0];
    expect(method).toBe('GET'); expect(body).toBeUndefined();
    expect(path).toBe(`/runtime/runs/${scope.runId}/diagnostics?projectId=${scope.projectId}&branchId=${scope.branchId}`);
    expect(options.assertCurrent).toBeTypeOf('function'); expect(reader.getSnapshot().value?.attempts[0].fee?.status).toBe('held');
  });

  it('retires A to B to A, including the HTTP auth-recovery guard and late reply', async () => {
    const pending = deferred<unknown>(), request = vi.fn().mockReturnValue(pending.promise);
    const reader = new RunDiagnosticsReader(scope, { request } as Pick<Http, 'request'>), load = reader.load();
    active('66666666-6666-4666-8666-666666666666', 'other'); active(scope.actorId, 'original');
    expect(() => request.mock.calls[0][4].assertCurrent()).toThrow();
    pending.resolve(response()); await load;
    expect(reader.getSnapshot().value).toBeNull(); expect(reader.getSnapshot().loading).toBe(false); expect(request).toHaveBeenCalledTimes(1);
  });

  it('does not let an older refresh replace a newer response', async () => {
    const first = deferred<unknown>(), second = deferred<unknown>(), request = vi.fn().mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise);
    const reader = new RunDiagnosticsReader(scope, { request } as Pick<Http, 'request'>), old = reader.load(), latest = reader.load();
    const newer = response(); newer.run.revision = 3; second.resolve(newer); await latest; first.resolve(response()); await old;
    expect(reader.getSnapshot().value?.run.revision).toBe(3); expect(request).toHaveBeenCalledTimes(2);
  });

  it('cancels closed readers and makes no request for malformed original scope', async () => {
    const pending = deferred<unknown>(), request = vi.fn().mockReturnValue(pending.promise), reader = new RunDiagnosticsReader(scope, { request } as Pick<Http, 'request'>);
    const load = reader.load(); reader.cancel(); pending.resolve(response()); await load; expect(reader.getSnapshot().value).toBeNull();
    const invalidRequest = vi.fn(); await new RunDiagnosticsReader({ ...scope, runId: '../billing' }, { request: invalidRequest } as Pick<Http, 'request'>).load(); expect(invalidRequest).not.toHaveBeenCalled();
  });

  it('hides denied records and never queues a replay after an error', async () => {
    const request = vi.fn().mockRejectedValue(new OrafoApiError(403, { code: 'AUTH_REVOKED', message: 'not authorized' }));
    const reader = new RunDiagnosticsReader(scope, { request } as Pick<Http, 'request'>); await reader.load();
    expect(reader.getSnapshot().value).toBeNull(); expect(reader.getSnapshot().error).toContain('当前不可访问'); expect(request).toHaveBeenCalledTimes(1);
  });
});

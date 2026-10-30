import { describe, expect, it, vi } from 'vitest';
import { OrafoApiError, type Http } from './http';
import { followRunTraceLink, parseRunTrace, readRunTrace, requireRunTraceCandidate, RunTraceReader, type RunTrace, type RunTraceScope } from './run-trace';

const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const scope: RunTraceScope = { workspaceId: id(1), actorId: id(2), projectId: id(3), branchId: id(4), runId: id(5) };
function trace(): RunTrace {
  return { schemaVersion: 1, identity: { ...scope }, run: { revision: 2, state: 'succeeded', modality: 'image', createdAt: '2026-10-26T08:12:30.123456+08:00' }, source: { available: true, readOnly: false, targets: [{ entityId: id(6), revision: 3 }] }, production: { planId: id(18), runId: id(19), taskId: id(20), generation: 1 }, outputs: [{ entityId: id(6), takeId: id(7), takeRevision: 2, assetId: id(8), sha256: 'a'.repeat(64), selected: false, status: 'candidate', registration: { commandId: id(9), eventId: 10 }, usages: [{ usageId: id(11), revision: 3, targetEntityId: id(6), takeId: id(7), trackId: id(12), kind: 'media', startTick: 1000, sourceInTick: 0, durationTick: 2000, timebase: 1000, sourceTimebase: 1000, playbackRate: { numerator: 1, denominator: 1 } }] }], omissions: [] };
}
function deferred<T>() { let resolve!: (value: T) => void; const promise = new Promise<T>(yes => { resolve = yes; }); return { promise, resolve }; }
const client = (request: ReturnType<typeof vi.fn>) => ({ request }) as unknown as Pick<Http, 'request'>;

describe('original Run trace proof reader', () => {
  it.each(['thread', 'turn', 'target', 'missing', 'multiple', 'unchanged'] as const)('freshly verifies every original conversation pointer: %s', async change => {
    const initial = trace(); initial.nodeConversation = { threadId: id(30), turnId: id(31) };
    const next = structuredClone(initial);
    if (change === 'thread') next.nodeConversation!.threadId = id(32);
    if (change === 'turn') next.nodeConversation!.turnId = id(32);
    if (change === 'target') next.source.targets[0].entityId = id(32);
    if (change === 'multiple') next.source.targets.push({ entityId: id(32), revision: 1 });
    if (change === 'missing') delete next.nodeConversation;
    const request = vi.fn().mockResolvedValueOnce(initial).mockResolvedValueOnce(next), reader = new RunTraceReader(scope, client(request)), action = vi.fn();
    await reader.load();
    const follow = followRunTraceLink(reader, { kind: 'conversation', target: { threadId: id(30), turnId: id(31), targetObjectId: id(6) } }, () => true, action);
    if (change === 'unchanged') { await follow; expect(action).toHaveBeenCalledOnce(); }
    else { await expect(follow).rejects.toThrow('无法核实'); expect(action).not.toHaveBeenCalled(); }
    expect(request.mock.calls.every(call => call[0] === 'GET')).toBe(true);
  });
  it('uses only the exact GET with no body and accepts real RFC3339 offsets and independent Production identity', async () => {
    const request = vi.fn().mockResolvedValue(trace()), signal = new AbortController().signal;
    expect(await readRunTrace(scope, { http: client(request), signal })).toEqual(trace());
    expect(request.mock.calls).toEqual([['GET', `/runtime/runs/${scope.runId}/trace?projectId=${scope.projectId}&branchId=${scope.branchId}`, undefined, { 'Cache-Control': 'no-store' }, { signal }]]);
  });
  it.each(['workspaceId', 'actorId', 'projectId', 'branchId', 'runId'] as const)('rejects a response from another %s', field => {
    const value = trace(); value.identity[field] = id(90);
    expect(() => parseRunTrace(value, scope)).toThrow('身份或证明');
  });
  it('rejects an unverified scope before any HTTP request', async () => {
    const request = vi.fn(); await expect(readRunTrace({ ...scope, actorId: 'not-a-uuid' }, { http: client(request) })).rejects.toThrow('身份或证明'); expect(request).not.toHaveBeenCalled();
  });
  it('does not invent outputs from a successful Run or a provenance object', () => {
    const value = trace(); value.outputs = []; value.omissions = ['缺少原产物登记证明'];
    expect(parseRunTrace(value, scope).outputs).toEqual([]);
    expect(() => parseRunTrace({ ...value, provenance: { runId: scope.runId } }, scope)).toThrow('身份或证明');
  });
  it('refuses absent command/event/SHA proofs, an unrelated Take usage, and duplicate usages', () => {
    for (const mutate of [
      (value: RunTrace) => { delete (value.outputs[0] as Partial<RunTrace['outputs'][number]>).registration; },
      (value: RunTrace) => { value.outputs[0].sha256 = 'x'.repeat(64); },
      (value: RunTrace) => { value.outputs[0].usages[0].takeId = id(90); },
      (value: RunTrace) => { value.outputs[0].usages.push({ ...value.outputs[0].usages[0] }); },
    ]) { const value = trace(); mutate(value); expect(() => parseRunTrace(value, scope)).toThrow('身份或证明'); }
  });
  it('keeps current selection independent of verifiable adoption and clip usage', () => {
    const value = trace(); value.outputs[0].adoption = { commandId: id(13), eventId: 14 };
    const parsed = parseRunTrace(value, scope); expect(parsed.outputs[0].selected).toBe(false); expect(parsed.outputs[0].adoption?.commandId).toBe(id(13)); expect(parsed.outputs[0].usages).toHaveLength(1);
  });
  it.each([id(10), 0, -1, 1.5, Number.MAX_SAFE_INTEGER + 1])('rejects an event identity that is not a positive exact safe sequence: %s', eventId => {
    const value = trace(); expect(() => parseRunTrace({ ...value, outputs: [{ ...value.outputs[0], registration: { commandId: id(9), eventId } }] }, scope)).toThrow('身份或证明');
  });
  it('allows metadata for unavailable sources but forbids residual navigation or outputs', () => {
    const value = trace(); value.source = { available: false, readOnly: true, targets: [] }; value.outputs = []; delete value.production;
    expect(parseRunTrace(value, scope).source.available).toBe(false);
    expect(() => parseRunTrace({ ...value, nodeConversation: { threadId: id(21), turnId: id(22) } }, scope)).toThrow('身份或证明');
    expect(() => parseRunTrace({ ...value, outputs: trace().outputs }, scope)).toThrow('身份或证明');
  });
  it('rejects private body or prompt fields rather than presenting a second conversation', () => {
    const value = trace(); expect(() => parseRunTrace({ ...value, run: { ...value.run, goal: 'PRIVATE_PROMPT' } }, scope)).toThrow('身份或证明');
  });
  it('invalidates a cancelled read and accepts a later explicit read without re-dispatching', async () => {
    const old = deferred<RunTrace>(), request = vi.fn().mockReturnValueOnce(old.promise).mockResolvedValueOnce(trace()), reader = new RunTraceReader(scope, client(request));
    const first = reader.load(); reader.cancel(); await reader.load(); old.resolve({ ...trace(), omissions: ['OLD_RESPONSE'] }); await first;
    expect(reader.getSnapshot()).toEqual({ loading: false, trace: trace(), error: null }); expect(request.mock.calls.every(call => call[0] === 'GET')).toBe(true); expect(request).toHaveBeenCalledTimes(2);
  });
  it('drops a late response after route or account validation fails, without sticking in loading', async () => {
    const old = deferred<RunTrace>(), request = vi.fn().mockReturnValue(old.promise), reader = new RunTraceReader(scope, client(request)); let current = true;
    const reading = reader.load(() => current); current = false; old.resolve(trace()); await reading;
    expect(reader.getSnapshot()).toEqual({ loading: false, trace: null, error: null }); expect(request).toHaveBeenCalledTimes(1);
  });
  it.each([401, 403, 404])('clears prior private results on %s and never treats absence as dispatch permission', async status => {
    const request = vi.fn().mockResolvedValueOnce(trace()).mockRejectedValueOnce(new OrafoApiError(status, { code: 'not_found', message: 'PRIVATE_SERVER_DETAIL' })), reader = new RunTraceReader(scope, client(request));
    await reader.load(); expect(reader.getSnapshot().trace).not.toBeNull(); await reader.load();
    expect(reader.getSnapshot().trace).toBeNull(); expect(reader.getSnapshot().error).toContain('关联'); expect(reader.getSnapshot().error).not.toContain('PRIVATE_SERVER_DETAIL'); expect(request.mock.calls.map(call => call[0])).toEqual(['GET', 'GET']);
  });
  it('freshly reads the exact usage proof before invoking navigation, independently of node adoption', async () => {
    const request = vi.fn().mockResolvedValue(trace()), reader = new RunTraceReader(scope, client(request)); await reader.load();
    const action = vi.fn(() => { expect(request).toHaveBeenCalledTimes(2); expect(reader.getSnapshot().trace?.outputs[0].selected).toBe(false); });
    await followRunTraceLink(reader, { kind: 'usage', target: { usageId: id(11), takeId: id(7), revision: 3 } }, () => true, action);
    expect(action).toHaveBeenCalledTimes(1); expect(request.mock.calls.every(call => call[0] === 'GET')).toBe(true);
  });
  it.each(['deleted', 'replaced', 'revised', 'unavailable'] as const)('does not follow a %s usage from an old open dialog', async condition => {
    const fresh = trace();
    if (condition === 'deleted') fresh.outputs[0].usages = [];
    if (condition === 'replaced') fresh.outputs[0].usages[0].usageId = id(99);
    if (condition === 'revised') fresh.outputs[0].usages[0].revision++;
    if (condition === 'unavailable') { fresh.source = { available: false, readOnly: true, targets: [] }; fresh.outputs = []; delete fresh.production; }
    const request = vi.fn().mockResolvedValueOnce(trace()).mockResolvedValueOnce(fresh), reader = new RunTraceReader(scope, client(request)), action = vi.fn();
    await reader.load(); await expect(followRunTraceLink(reader, { kind: 'usage', target: { usageId: id(11), takeId: id(7), revision: 3 } }, () => true, action)).rejects.toThrow('无法核实');
    expect(action).not.toHaveBeenCalled(); expect(reader.getSnapshot().trace).toEqual(fresh); expect(request.mock.calls.map(call => call[0])).toEqual(['GET', 'GET']);
  });
  it.each([403, 404])('clears old sensitive associations when navigation fresh-check returns %s', async status => {
    const request = vi.fn().mockResolvedValueOnce(trace()).mockRejectedValueOnce(new OrafoApiError(status, { code: 'not_found', message: 'private' })), reader = new RunTraceReader(scope, client(request)), action = vi.fn();
    await reader.load(); await expect(followRunTraceLink(reader, { kind: 'entity', entityId: id(6) }, () => true, action)).rejects.toThrow('无法核实');
    expect(reader.getSnapshot().trace).toBeNull(); expect(action).not.toHaveBeenCalled();
  });
  it('does not pull the user back after a pending navigation check loses its current scope', async () => {
    const late = deferred<RunTrace>(), request = vi.fn().mockResolvedValueOnce(trace()).mockReturnValueOnce(late.promise), reader = new RunTraceReader(scope, client(request)), action = vi.fn(); let current = true;
    await reader.load(); const following = followRunTraceLink(reader, { kind: 'entity', entityId: id(6) }, () => current, action);
    expect(reader.getSnapshot().trace).toBeNull(); current = false; late.resolve(trace());
    await expect(following).rejects.toThrow('范围已改变'); expect(action).not.toHaveBeenCalled(); expect(reader.getSnapshot().trace).toBeNull();
  });
  it('only locates entities that the fresh server proof still names', async () => {
    const request = vi.fn().mockResolvedValue(trace()), reader = new RunTraceReader(scope, client(request)), action = vi.fn();
    await expect(followRunTraceLink(reader, { kind: 'entity', entityId: id(99) }, () => true, action)).rejects.toThrow('无法核实'); expect(action).not.toHaveBeenCalled();
    await followRunTraceLink(reader, { kind: 'entity', entityId: id(6) }, () => true, action); expect(action).toHaveBeenCalledTimes(1);
  });
  it('accepts the exact candidate Take only when this Run proves it, without constraining generic Run reads', async () => {
    const request = vi.fn().mockResolvedValue(trace());
    expect(await readRunTrace(scope, { http: client(request), expectedTakeId: id(7) })).toEqual(trace());
    expect(() => requireRunTraceCandidate(trace())).not.toThrow();
    expect(() => requireRunTraceCandidate(trace(), id(7))).not.toThrow();
  });
  it('does not display another legitimate Run output for a fake provenance Take hint', async () => {
    const request = vi.fn().mockResolvedValue(trace()), reader = new RunTraceReader(scope, client(request), id(90));
    await reader.load();
    expect(reader.getSnapshot().trace).toBeNull(); expect(reader.getSnapshot().error).toContain('这条候选尚不能与原任务产物核对');
    const action = vi.fn(); await expect(followRunTraceLink(reader, { kind: 'usage', target: { usageId: id(11), takeId: id(7), revision: 3 } }, () => true, action)).rejects.toThrow('无法核实');
    expect(action).not.toHaveBeenCalled(); expect(reader.getSnapshot().trace).toBeNull(); expect(request.mock.calls.every(call => call[0] === 'GET')).toBe(true);
  });
  it.each(['not-a-uuid', '', '/another/take'])('refuses an invalid candidate context without issuing a query: %s', async expectedTakeId => {
    const request = vi.fn(); await expect(readRunTrace(scope, { http: client(request), expectedTakeId })).rejects.toThrow('候选'); expect(request).not.toHaveBeenCalled();
  });
  it.each(['unavailable', 'other-take'] as const)('clears a previously verified candidate after fresh source becomes %s', async condition => {
    const fresh = trace();
    if (condition === 'unavailable') { fresh.source = { available: false, readOnly: true, targets: [] }; fresh.outputs = []; delete fresh.production; }
    else { fresh.outputs[0].takeId = id(91); fresh.outputs[0].usages[0].takeId = id(91); }
    const request = vi.fn().mockResolvedValueOnce(trace()).mockResolvedValueOnce(fresh), reader = new RunTraceReader(scope, client(request), id(7)), action = vi.fn();
    await reader.load(); expect(reader.getSnapshot().trace?.outputs[0].takeId).toBe(id(7));
    await expect(followRunTraceLink(reader, { kind: 'entity', entityId: id(6) }, () => true, action)).rejects.toThrow('无法核实');
    expect(action).not.toHaveBeenCalled(); expect(reader.getSnapshot().trace).toBeNull(); expect(reader.getSnapshot().error).toContain('候选');
  });
  it('rejects a late candidate read after its context is replaced, leaving the new context independent', async () => {
    const late = deferred<RunTrace>(), request = vi.fn().mockReturnValueOnce(late.promise).mockResolvedValue(trace());
    const original = new RunTraceReader(scope, client(request), id(7)), changed = new RunTraceReader(scope, client(request), id(90));
    const first = original.load(); original.cancel(); await changed.load(); late.resolve(trace()); await first;
    expect(original.getSnapshot().trace).toBeNull(); expect(changed.getSnapshot().trace).toBeNull(); expect(changed.getSnapshot().error).toContain('候选');
  });
});

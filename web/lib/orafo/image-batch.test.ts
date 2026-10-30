import { beforeEach, afterEach, expect, it, vi } from 'vitest';
import { canonicalImageBatchJSON, imageBatchRequestDigest, validateImageBatchRequest, validateImageBatchReceipt, type ImageBatchRequest, type ImageBatchReceipt } from './runtime-image-batch';
import { ImageBatchJournal, imageBatchStorageKey, imageBatchProjectionKey } from './image-batch-journal';
import { activateSessionScope, clearSessionScope } from './session-scope';
import { OrafoApiError } from './http';
import type { CacheScope } from './cache/scope';
import type { Session } from './types';
import { ProjectProduction } from './production';
import { ids, snapshotFixture } from './fixtures';
import type { RunRow } from './runtime';
import { BrowserOperationSlotUnavailable } from './browser-operation-slots';
import { imageRequestJournalKey } from './image-request-journal';

const id = (n: number) => `10000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const session = { role: 'owner', csrfToken: 'A', user: { id: id(1), name: 'A', role: 'owner' }, workspace: { id: id(2), name: 'W', role: 'owner' } } as Session;
const scope: CacheScope = { schemaVersion: 1, authorityId: id(3), dataEpoch: '1', accessEpoch: '1', workspaceId: id(2), actorId: id(1), serverTime: '2026-10-25T00:00:00Z' };
const quote = { version: 'api-cost-2026-10-19', credits: 50, estimate: false, lines: [{ sku: 'image.01', model: 'image-01', calls: 2, perCall: 25, credits: 50 }] };
const request = (): ImageBatchRequest => ({ schemaVersion: 1, batchId: id(4), projectId: id(5), branchId: id(6), targetObjectId: id(7), items: [8, 9].map(n => ({ id: id(n), projectId: id(5), branchId: id(6), targetObjectId: id(7), goal: '<>& 中英😀\r\n\u2028\u2029', modality: 'image', mode: 'delegate', size: '1024x1024', budget: { maxSteps: 1, maxImages: 1 }, imageCapabilityId: 'image.generate' })), expectedQuote: structuredClone(quote) });
async function receipt(input = request(), state: 'accepted' | 'rejected' = 'accepted'): Promise<ImageBatchReceipt> { return { schemaVersion: 1, batchId: input.batchId, requestDigest: await imageBatchRequestDigest(input), state, request: structuredClone(input), quote: structuredClone(input.expectedQuote), children: state === 'accepted' ? input.items.map((item, ordinal) => ({ ordinal, runId: item.id, operationId: `${item.id}-step-0001` })) : [], ...(state === 'rejected' ? { code: 'insufficient_credits', message: '整批余额不足' } : {}) }; }
function nativeLocks() {
  const tails = new Map<string, Promise<void>>();
  return { request: vi.fn(async (name: string, _options: unknown, run: (lock: unknown) => unknown) => {
    const previous = tails.get(name) ?? Promise.resolve(); let release!: () => void;
    const gate = new Promise<void>(resolve => { release = resolve; }); tails.set(name, previous.then(() => gate)); await previous;
    const callback = typeof _options === 'function' ? _options as typeof run : run;
    try { return await callback({ name, mode: 'exclusive' }); } finally { release(); }
  }) };
}
beforeEach(() => { clearSessionScope(); activateSessionScope(session); vi.stubGlobal('isSecureContext', true); vi.stubGlobal('navigator', { locks: nativeLocks() }); });
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });
function harness() {
  let current: CacheScope | null = scope;
  const values = new Map<string, string>(), writes: string[] = [];
  const primary = new Map<string, string | null>(), commits: string[] = [];
  const atomicSlot = {
    read: vi.fn(async (key: string, assertCurrent: () => void = () => {}) => { assertCurrent(); return { initialized: primary.has(key), raw: primary.get(key) ?? null }; }),
    compareAndSet: vi.fn(async (key: string, expected: { initialized: boolean; raw: string | null }, next: string | null, assertCurrent: () => void = () => {}) => { assertCurrent(); if (expected.initialized !== primary.has(key) || expected.raw !== (primary.get(key) ?? null)) return false; primary.set(key, next); commits.push(next!); assertCurrent(); return true; }),
  };
  const storage = { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { writes.push(value); values.set(key, value); } };
  const create = vi.fn(async (_input: ImageBatchRequest): Promise<unknown> => { throw new OrafoApiError(0, { code: 'network', message: 'lost ACK' }); });
  const read = vi.fn(async (_id: string, _project: string, _branch: string): Promise<unknown> => receipt());
  const deps = { projectId: id(5), branchId: id(6), targetObjectId: id(7), getScope: () => current, storage, atomicSlot, create, read };
  const key = imageBatchStorageKey(scope, id(5), id(6), id(7));
  return { journal: new ImageBatchJournal(deps), deps, values, writes, primary, commits, atomicSlot, storage, create, read, setScope(next: CacheScope | null) { current = next; }, key, projectionKey: imageBatchProjectionKey(key) };
}

// Independent actual Go ImageBatchRequestDigest vectors; not derived from this
// JS implementation. Go must implement literal separators and UTF-16 key order.
for (const [value, expected] of [
  [{ z: null, text: '<>& 中英😀\u2028\u2029', n: 1, a: [null, 0, 'x'] }, '1397951b3eeb6bee1382a99e94037e58e2ad03c18d8c12e19a3a9d158eeb482c'],
  [{ '\ue000': 'BMP', '\ud800\udc00': 'astral', empty: '', present: null, items: [{ b: 2, a: 1 }] }, 'e85096f0402590ab7609394689b4138ae544eb9eba4cea85d97ffc53d157209f'],
  [{ literal: '\\u003c\\u2028\\n', actual: '<\u2028' }, '28ccd308a5e966bf15bbe049102ed4f957af7bb723c9421c44c430f4d21a4aed'],
] as const) it('matches the independent actual Go raw JSON canonical golden', async () => {
  const raw = canonicalImageBatchJSON(value), hash = Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(raw))), n => n.toString(16).padStart(2, '0')).join(''); expect(hash).toBe(expected);
});
for (const value of [NaN, Infinity, 1.5, 9007199254740992, '\ud800', { bad: undefined }, Array(2)]) it('rejects values JSON cannot safely bind rather than silently normalizing them', () => { expect(() => canonicalImageBatchJSON(value)).toThrow(); });
it('preserves exact presence/null in canonical JSON and distinguishes object ordering from child order', async () => {
  expect(canonicalImageBatchJSON({ n: null })).not.toBe(canonicalImageBatchJSON({}));
  expect(canonicalImageBatchJSON({ b: 1, a: 2 })).toBe(canonicalImageBatchJSON({ a: 2, b: 1 }));
  const a = request(), b = structuredClone(a); b.items.reverse(); expect(await imageBatchRequestDigest(a)).not.toBe(await imageBatchRequestDigest(b));
});
for (const change of ['unknown', 'null', 'different-target', 'different-body', 'duplicate-child', 'quote-line', 'too-many', 'unsafe'] as const) it(`rejects unsupported batch variant ${change} before admission`, () => {
  const body = request();
  if (change === 'unknown') Object.assign(body.items[0], { prompt: {} });
  if (change === 'null') Object.assign(body.items[0], { referenceFence: null });
  if (change === 'different-target') body.items[1].targetObjectId = id(99);
  if (change === 'different-body') body.items[1].goal = '别的正文';
  if (change === 'duplicate-child') body.items[1].id = body.items[0].id;
  if (change === 'quote-line') body.expectedQuote.lines[0].calls = 1;
  if (change === 'too-many') body.items.push(...body.items, body.items[0]);
  if (change === 'unsafe') body.expectedQuote.credits = Number.MAX_SAFE_INTEGER + 1;
  expect(() => validateImageBatchRequest(body)).toThrow();
});
for (const change of ['digest', 'request', 'quote', 'order', 'operation', 'partial', 'rejected-children'] as const) it(`keeps a receipt with changed ${change} unconfirmed`, async () => {
  const body = request(), r = await receipt(body);
  if (change === 'digest') r.requestDigest = '0'.repeat(64);
  if (change === 'request') r.request.items[0].goal = 'changed';
  if (change === 'quote') r.quote.lines[0].model = 'same-price-wrong-model';
  if (change === 'order') r.children.reverse();
  if (change === 'operation') r.children[0].operationId = `${id(99)}-step-0001`;
  if (change === 'partial') r.children.pop();
  if (change === 'rejected-children') { r.state = 'rejected'; r.code = 'insufficient_credits'; }
  await expect(validateImageBatchReceipt(r, body)).rejects.toThrow();
});
it('persists and reads back original batch/all child IDs/body/quote before one POST; reopen uses GET only', async () => {
  const h = harness(); h.create.mockImplementationOnce(async body => { expect(h.journal.read().pending?.request).toEqual(body); expect(h.journal.read().pending?.request.items.map(x => x.id)).toEqual([id(8), id(9)]); throw new Error('lost'); });
  await expect(h.journal.execute(request(), async () => {})).rejects.toThrow('lost');
  const original = h.values.get(h.projectionKey)!; expect(original).toContain('中英'); const reopened = new ImageBatchJournal(h.deps);
  await reopened.recover(); expect(h.create).toHaveBeenCalledTimes(1); expect(h.read).toHaveBeenCalledExactlyOnceWith(id(4), id(5), id(6));
  expect(reopened.read().pending).toBeNull(); expect(reopened.read().tracked).toHaveLength(1);
  const saved = h.commits.map(raw => JSON.parse(raw)); expect(saved.at(-2).pending.request.batchId).toBe(id(4)); expect(saved.at(-2).tracked[0].children).toHaveLength(2); expect(saved.at(-1).pending).toBeNull();
});
it('failed non-runtime target preparation leaves no claimed batch and permits a later explicit generation', async () => {
  const h = harness(), prepare = vi.fn(async () => { throw new OrafoApiError(503, { code: 'target_unavailable', message: 'target not saved' }); });
  await expect(h.journal.execute(request(), prepare)).rejects.toThrow('target not saved');
  expect(h.journal.read().pending).toBeNull(); expect(h.values.size).toBe(0); expect(h.create).not.toHaveBeenCalled();
  h.create.mockImplementationOnce(body => receipt(body)); await h.journal.execute(request(), async () => {});
  expect(h.create).toHaveBeenCalledTimes(1); expect(h.journal.read().tracked).toHaveLength(1);
});
for (const status of [403, 404, 409, 503]) it(`POST ${status} and subsequent failed GET preserve original pointer without rePOST`, async () => {
  const h = harness(); h.create.mockRejectedValueOnce(new OrafoApiError(status, { code: 'refused_or_unknown', message: 'original requires query' }));
  await expect(h.journal.execute(request(), async () => {})).rejects.toThrow(); const original = h.values.get(h.projectionKey);
  h.read.mockRejectedValueOnce(new OrafoApiError(status, { code: 'unavailable', message: 'no absence proof' })); await expect(h.journal.recover()).rejects.toThrow(); expect(h.values.get(h.projectionKey)).toBe(original);
  await expect(h.journal.execute({ ...request(), batchId: id(20) }, async () => {})).rejects.toThrow('原图片批次'); expect(h.create).toHaveBeenCalledTimes(1);
});
for (const mode of ['quota', 'readback'] as const) it(`authoritative storage ${mode} causes zero batch POST`, async () => {
  const h = harness(); h.atomicSlot.compareAndSet.mockImplementation(mode === 'quota' ? async () => { throw new BrowserOperationSlotUnavailable(); } : async () => false);
  await expect(h.journal.execute(request(), async () => {})).rejects.toThrow(); expect(h.create).not.toHaveBeenCalled();
});
it('an unavailable localStorage mirror cannot lose the authoritative original IDs and complete receipt', async () => {
  const h = harness(); h.storage.setItem = () => { throw Error('projection quota'); }; h.create.mockImplementationOnce(body => receipt(body));
  await h.journal.execute(request(), async () => {}); expect(h.values.size).toBe(0); expect(h.create).toHaveBeenCalledTimes(1);
  const reopened = new ImageBatchJournal(h.deps), slot = await reopened.snapshot(); expect(slot.pending).toBeNull(); expect(slot.tracked[0].children.map(child => child.runId)).toEqual([id(8), id(9)]);
});
it('missing native gate rejects new POST but original GET can prove receipt while retaining pointer', async () => {
  const h = harness(); await expect(h.journal.execute(request(), async () => {})).rejects.toThrow(); const original = h.values.get(h.projectionKey);
  vi.stubGlobal('navigator', {}); await expect(h.journal.execute(request(), async () => {})).rejects.toThrow('多个标签页'); expect(h.create).toHaveBeenCalledTimes(1);
  const r = await h.journal.recover(); expect(r.receipt.state).toBe('accepted'); expect(r.localPendingRetained).toBe(true); expect(h.values.get(h.projectionKey)).toBe(original);
});
it('native same-slot admission permits one of two concurrent instances and never overwrites a pending batch', async () => {
  const h = harness(), second = new ImageBatchJournal(h.deps);
  const outcomes = await Promise.allSettled([h.journal.execute(request(), async () => {}), second.execute({ ...request(), batchId: id(22), items: request().items.map((item, i) => ({ ...item, id: id(30 + i) })) }, async () => {})]);
  expect(outcomes.every(x => x.status === 'rejected')).toBe(true); expect(h.create).toHaveBeenCalledTimes(1); expect(h.journal.read().pending?.request.batchId).toBe(h.create.mock.calls[0][0].batchId);
});
it('two renderer projections both reading stale empty cannot claim two authoritative original batches', async () => {
  const h = harness(), staleProjection = { getItem: () => null, setItem: () => {} }, second = new ImageBatchJournal({ ...h.deps, storage: staleProjection });
  const outcomes = await Promise.allSettled([h.journal.execute(request(), async () => {}), second.execute({ ...request(), batchId: id(22), items: request().items.map((item, i) => ({ ...item, id: id(30 + i) })) }, async () => {})]);
  expect(outcomes.every(x => x.status === 'rejected')).toBe(true); expect(h.create).toHaveBeenCalledTimes(1);
  expect(JSON.parse(h.primary.get(h.key)!).pending.request.batchId).toBe(h.create.mock.calls[0][0].batchId);
});
it('IDB outage preserves the legacy projection for GET only and never clears or resubmits it', async () => {
  const h = harness(); await expect(h.journal.execute(request(), async () => {})).rejects.toThrow(); const original = h.values.get(h.projectionKey), primary = h.primary.get(h.key);
  h.atomicSlot.read.mockRejectedValue(new BrowserOperationSlotUnavailable());
  await expect(h.journal.execute(request(), async () => {})).rejects.toThrow(); expect(h.create).toHaveBeenCalledTimes(1);
  const result = await h.journal.recover(); expect(result.localPendingRetained).toBe(true); expect(result.receipt.state).toBe('accepted'); expect(h.read).toHaveBeenCalledTimes(1); expect(h.values.get(h.projectionKey)).toBe(original); expect(h.primary.get(h.key)).toBe(primary);
});
it('an authoritative cleared tombstone cannot resurrect an older localStorage unknown projection', async () => {
  const h = harness(); await expect(h.journal.execute(request(), async () => {})).rejects.toThrow(); h.primary.set(h.key, null);
  const slot = await h.journal.snapshot(); expect(slot.pending).toBeNull(); expect(slot.tracked).toEqual([]); expect(h.create).toHaveBeenCalledTimes(1);
});
it('an initialized authority never overwrites a newer unknown legacy string while mirroring or creating a new batch', async () => {
  const h = harness(), legacy = h.journal.read(), old = { ...request(), batchId: id(55) };
  legacy.pending = { request: old, requestDigest: await imageBatchRequestDigest(old), preparedAt: '2026-10-25T00:00:00Z' }; const raw = JSON.stringify(legacy, null, 2);
  h.values.set(h.key, raw); h.primary.set(h.key, null);
  expect((await h.journal.snapshot()).pending).toBeNull(); expect(h.values.get(h.key)).toBe(raw);
  h.create.mockImplementationOnce(body => receipt(body)); await h.journal.execute(request(), async () => {});
  expect(h.values.get(h.key)).toBe(raw); expect(h.primary.get(h.key)).toContain('accepted'); expect(h.create).toHaveBeenCalledTimes(1);
});
it('unavailable authority cannot choose between conflicting original legacy and new projection pointers', async () => {
  const h = harness(); await expect(h.journal.execute(request(), async () => {})).rejects.toThrow();
  const legacy = h.journal.read(), other = { ...request(), batchId: id(56) }; legacy.pending = { request: other, requestDigest: await imageBatchRequestDigest(other), preparedAt: '2026-10-25T00:00:00Z' };
  h.values.set(h.key, JSON.stringify(legacy)); const preserved = new Map(h.values); h.atomicSlot.read.mockRejectedValue(new BrowserOperationSlotUnavailable());
  await expect(h.journal.recover()).rejects.toThrow('两份原记录均已保留'); await expect(h.journal.execute(request(), async () => {})).rejects.toThrow();
  expect(h.values).toEqual(preserved); expect(h.read).not.toHaveBeenCalled(); expect(h.create).toHaveBeenCalledTimes(1);
});
it('first verified legacy import retains its original bytes through GET recovery and never resurrects it after clearing', async () => {
  const h = harness(), slot = h.journal.read(); slot.pending = { request: request(), requestDigest: await imageBatchRequestDigest(request()), preparedAt: '2026-10-25T00:00:00Z' };
  const legacy = JSON.stringify(slot, null, 2); h.values.set(h.key, legacy);
  await expect(h.journal.execute(request(), async () => {})).rejects.toThrow('原图片批次'); expect(h.create).not.toHaveBeenCalled();
  await h.journal.recover(); expect(h.values.get(h.key)).toBe(legacy); expect((await h.journal.snapshot()).pending).toBeNull(); expect(JSON.parse(h.primary.get(h.key)!).tracked[0].batchId).toBe(id(4));
});
it('missing native gate and an absent projection still permit original GET from IDB without consuming the pointer', async () => {
  const h = harness(); h.storage.setItem = () => { throw Error('projection quota'); };
  await expect(h.journal.execute(request(), async () => {})).rejects.toThrow('lost ACK'); const primary = h.primary.get(h.key); expect(h.values.size).toBe(0);
  vi.stubGlobal('navigator', {}); const result = await h.journal.recover();
  expect(result.receipt.state).toBe('accepted'); expect(result.localPendingRetained).toBe(true); expect(h.read).toHaveBeenCalledTimes(1); expect(h.primary.get(h.key)).toBe(primary); expect(h.create).toHaveBeenCalledTimes(1);
});
it('accepted tracking failure retains original pointer and later GET completes without rePOST', async () => {
  const h = harness(), compare = h.atomicSlot.compareAndSet.getMockImplementation()!; h.create.mockImplementationOnce(body => receipt(body));
  h.atomicSlot.compareAndSet.mockImplementation(async (key, expected, raw, assert) => { if (raw && JSON.parse(raw).tracked.length) throw new BrowserOperationSlotUnavailable(); return compare(key, expected, raw, assert); });
  const first = await h.journal.execute(request(), async () => {}); expect(first.localPendingRetained).toBe(true); expect(h.journal.read().pending?.request.batchId).toBe(id(4));
  h.atomicSlot.compareAndSet.mockImplementation(compare); await h.journal.recover(); expect(h.create).toHaveBeenCalledTimes(1); expect(h.journal.read().tracked[0].children.map(x => x.runId)).toEqual([id(8), id(9)]);
});
it('a rejected receipt has no children, is retained as proof, and consumes only its pending pointer', async () => {
  const h = harness(); h.create.mockImplementationOnce(body => receipt(body, 'rejected')); const result = await h.journal.execute(request(), async () => {});
  expect(result.receipt.children).toEqual([]); expect(h.journal.read().pending).toBeNull(); expect(h.journal.read().tracked[0].state).toBe('rejected');
});
for (const change of ['actor', 'authority', 'data', 'access', 'CSRF', 'closed', 'A-B-A'] as const) it(`late response after ${change} cannot clear the original or another scope`, async () => {
  const h = harness(); let finish!: (r: unknown) => void; h.create.mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
  const work = h.journal.execute(request(), async () => {}); await vi.waitFor(() => expect(finish).toBeTypeOf('function')); const original = h.values.get(h.projectionKey), accepted = await receipt();
  if (change === 'actor' || change === 'A-B-A') { activateSessionScope({ ...session, user: { ...session.user, id: id(40) }, csrfToken: 'B' }); h.setScope({ ...scope, actorId: id(40) }); }
  if (change === 'A-B-A') { activateSessionScope({ ...session, csrfToken: 'A-new' }); h.setScope(scope); }
  if (change === 'authority') h.setScope({ ...scope, authorityId: id(40) });
  if (change === 'data') h.setScope({ ...scope, dataEpoch: '2' });
  if (change === 'access') h.setScope({ ...scope, accessEpoch: '2' });
  if (change === 'CSRF') activateSessionScope({ ...session, csrfToken: 'A-new' });
  if (change === 'closed') h.setScope(null);
  finish(accepted); await expect(work).rejects.toThrow('变化'); expect(h.values.get(h.projectionKey)).toBe(original); expect(h.create).toHaveBeenCalledTimes(1);
});
it('old GET cannot clear a newer same-slot pointer', async () => {
  const h = harness(); await expect(h.journal.execute(request(), async () => {})).rejects.toThrow();
  const old = await receipt(), next = { ...request(), batchId: id(44) }, slot = h.journal.read(); slot.pending = { request: next, requestDigest: await imageBatchRequestDigest(next), preparedAt: '2026-10-25T00:00:00Z' };
  h.read.mockImplementationOnce(async () => { h.values.set(h.projectionKey, JSON.stringify(slot)); h.primary.set(h.key, JSON.stringify(slot)); return old; });
  await expect(h.journal.recover()).rejects.toThrow('原图片批次'); expect(h.journal.read().pending?.request.batchId).toBe(id(44));
});

function productionHarness(lost = false) {
  const h = harness(); let rows: RunRow[] = []; let original: ImageBatchReceipt;
  const row = (item: ImageBatchRequest['items'][number]): RunRow => ({ id: item.id, modality: 'image', state: 'queued', planRevision: 1, goal: item.goal, size: item.size, scope: { projectId: item.projectId, branchId: item.branchId, objectIds: [item.targetObjectId] }, referenceAssetIds: item.referenceAssetIds ?? [], ...(item.referenceFence ? { referenceFence: item.referenceFence } : {}), ...(item.imageCapabilityId ? { imageCapabilityId: item.imageCapabilityId } : {}), createdAt: '2026-10-25T00:00:00Z', updatedAt: '2026-10-25T00:00:00Z' });
  const api = { createImageRun: vi.fn(async (): Promise<RunRow> => { throw Error('unexpected individual POST'); }), createImageBatch: vi.fn(async (body: ImageBatchRequest) => { original = await receipt(body); rows = body.items.map(row); if (lost) throw Error('lost batch ACK'); return original; }), getImageBatch: vi.fn(async () => original), listRuns: vi.fn(async () => rows), getRun: vi.fn(async (runId: string) => { const value = rows.find(run => run.id === runId); if (!value) throw Error('not found'); return value; }), cancelRun: vi.fn(async () => {}), resumeRun: vi.fn(async () => {}) };
  const ensure = vi.fn(async () => {});
  const production = new ProjectProduction({ projectId: id(5), branchId: id(6), journalOwner: { userId: scope.actorId, workspaceId: scope.workspaceId }, storage: h.storage, batchAtomicSlot: h.atomicSlot, api, ensure, refresh: async () => {} });
  const snapshot = JSON.parse(JSON.stringify(snapshotFixture()).replaceAll(ids.project, id(5)).replaceAll(ids.branch, id(6)).replaceAll(ids.char1, id(7)));
  production.setSnapshot(snapshot); production.setImageBatchScope(scope);
  const input = { cardId: id(7), goal: '新原始画面', size: '1024x1024', referenceAssetIds: [] as string[], imageCapabilityId: 'image.generate' as const, count: 2, generationQuote: structuredClone(quote) };
  return { ...h, production, api, input, ensure, snapshot };
}
for (const count of [2, 3, 4]) it(`a retained original single-image unknown cannot be bypassed with a fresh ${count}-image quote`, async () => {
  const h = productionHarness(), key = imageRequestJournalKey({ userId: scope.actorId, workspaceId: scope.workspaceId, projectId: id(5), branchId: id(6) });
  try {
    await h.production.generate({ ...h.input, count: 1 }); const original = h.values.get(key)!;
    expect(JSON.parse(original)[0]).toMatchObject({ state: 'waiting_external', imageSubmissionState: 'unknown' });
    const outcome = await Promise.allSettled([h.production.generate({ ...h.input, count, generationQuote: { ...quote, credits: count * 25, lines: [{ ...quote.lines[0], calls: count, credits: count * 25 }] } })]);
    expect(h.api.createImageBatch).not.toHaveBeenCalled(); expect(h.api.createImageRun).toHaveBeenCalledTimes(1); expect(h.values.get(key)).toBe(original); expect(outcome[0].status).toBe('rejected');
  } finally { h.production.dispose(); }
});
function reopenedProduction(h: ReturnType<typeof productionHarness>) {
  const production = new ProjectProduction({ projectId: id(5), branchId: id(6), journalOwner: { userId: scope.actorId, workspaceId: scope.workspaceId }, storage: h.storage, batchAtomicSlot: h.atomicSlot, api: h.api, ensure: h.ensure, refresh: async () => {} });
  production.setSnapshot(h.snapshot); production.setImageBatchScope(scope); return production;
}
it('new bounded batches freeze sequential dispatch and the approved total in their durable original request', async () => {
  const h = productionHarness();
  try {
    await h.production.generate(h.input);
    const sent = h.api.createImageBatch.mock.calls[0][0];
    expect(sent.executionPolicy).toBe('sequential-v1');
    expect(sent.expectedQuote).toEqual(h.input.generationQuote);
    const tracked = (await h.journal.snapshot()).tracked[0];
    expect(tracked.request.executionPolicy).toBe('sequential-v1');
    expect(tracked.requestDigest).toBe(await imageBatchRequestDigest(sent));
    const tampered = structuredClone(tracked); delete tampered.request.executionPolicy;
    await expect(validateImageBatchReceipt(tampered, sent)).rejects.toThrow();
    expect(h.api.createImageBatch).toHaveBeenCalledTimes(1);
    expect(h.api.createImageRun).not.toHaveBeenCalled();
  } finally { h.production.dispose(); }
});
it('legacy scheduling omission remains valid while invalid sequential policy values are rejected', async () => {
  const legacy = request(); expect(validateImageBatchRequest(legacy).executionPolicy).toBeUndefined();
  const sequential = { ...legacy, executionPolicy: 'sequential-v1' as const };
  expect(await imageBatchRequestDigest(sequential)).not.toBe(await imageBatchRequestDigest(legacy));
  for (const executionPolicy of [null, 'parallel-v2', true]) expect(() => validateImageBatchRequest({ ...legacy, executionPolicy })).toThrow();
});
it('an already tracked original batch cannot be POSTed again by a stale plan approval',async()=>{
 const h=harness();h.create.mockImplementation(body=>receipt(body));await h.journal.execute(request(),async()=>{});
 await expect(new ImageBatchJournal(h.deps).execute(request(),async()=>{})).rejects.toThrow('只能核对原编号');expect(h.create).toHaveBeenCalledTimes(1);
});
for(const count of [2,3,4])it(`bounded automation freezes ${count} original child IDs and one total quote, then uses one atomic original POST`,async()=>{
 const h=productionHarness();try{
  const target=h.snapshot.entities.find((entity:{id:string})=>entity.id===id(7));target.type='shot';h.snapshot.relationships=[];h.snapshot.referenceBindings=[];h.production.setSnapshot(h.snapshot);
  const input={...h.input,count,generationQuote:{...quote,credits:25*count,lines:[{...quote.lines[0],calls:count,credits:25*count}]}};
  const fixed=h.production.freezeAutomationBatch(input),original=structuredClone(fixed),before=vi.fn(async()=>{});expect(h.api.createImageBatch).not.toHaveBeenCalled();expect(fixed.items).toHaveLength(count);expect(fixed.executionPolicy).toBe('sequential-v1');expect(fixed.items[0].referenceFence?.target?.entityRevision).toBe(target.revision);
  await h.production.executeAutomationBatch(fixed,before);expect(h.api.createImageBatch).toHaveBeenCalledExactlyOnceWith(original);expect(h.api.createImageRun).not.toHaveBeenCalled();expect(before).toHaveBeenCalledOnce();
 }finally{h.production.dispose();}
});
for(const change of ['quote','target'] as const)it(`bounded automation ${change} change is confirmed not sent with no child fallback`,async()=>{
 const h=productionHarness();try{
  const target=h.snapshot.entities.find((entity:{id:string})=>entity.id===id(7));target.type='shot';h.snapshot.relationships=[];h.snapshot.referenceBindings=[];h.production.setSnapshot(h.snapshot);const fixed=h.production.freezeAutomationBatch(h.input);
  if(change==='target'){target.revision++;h.production.setSnapshot(h.snapshot);}
  await expect(h.production.executeAutomationBatch(fixed,async()=>{if(change==='quote')throw Error('complete quote changed');})).rejects.toThrow(change==='target'?'节点或引用版本':'complete quote changed');expect(h.api.createImageBatch).not.toHaveBeenCalled();expect(h.api.createImageRun).not.toHaveBeenCalled();
 }finally{h.production.dispose();}
});
it('startup synchronously retains an old single pointer and refuses count2 without starting any legacy lookup', async () => {
  const h = productionHarness(); let reopened: ProjectProduction | undefined;
  try {
    await h.production.generate({ ...h.input, count: 1 }); const originalId = h.production.pendingImageRuns()[0].id, saved = new Map(h.values); h.production.dispose(); h.api.listRuns.mockClear(); h.api.getRun.mockClear();
    reopened = reopenedProduction(h); expect(reopened.pendingImageRuns().map(run => run.id)).toEqual([originalId]);
    await expect(reopened.generate(h.input)).rejects.toThrow('原图片任务待核对'); expect(h.api.createImageBatch).not.toHaveBeenCalled(); expect(h.api.createImageRun).toHaveBeenCalledTimes(1); expect(h.api.listRuns).not.toHaveBeenCalled(); expect(h.api.getRun).not.toHaveBeenCalled(); expect(h.values).toEqual(saved);
  } finally { reopened?.dispose(); h.production.dispose(); }
});
it('a single pointer written after this instance starts still blocks a new batch without importing its body', async () => {
  const h = productionHarness(); let other: ProjectProduction | undefined;
  try {
    other = reopenedProduction(h); await other.generate({ ...h.input, count: 1 }); other.dispose();
    expect(h.production.pendingImageRuns()).toEqual([]); const saved = new Map(h.values); h.api.listRuns.mockClear(); h.api.getRun.mockClear();
    await expect(h.production.generate(h.input)).rejects.toThrow('原图片任务待核对'); expect(h.api.createImageBatch).not.toHaveBeenCalled(); expect(h.api.createImageRun).toHaveBeenCalledTimes(1); expect(h.api.listRuns).not.toHaveBeenCalled(); expect(h.api.getRun).not.toHaveBeenCalled(); expect(h.values).toEqual(saved); expect(h.production.pendingImageRuns()).toEqual([]);
  } finally { other?.dispose(); h.production.dispose(); }
});
it('an old pointer observed during target preparation blocks before the batch claims durable IDs', async () => {
  const h = productionHarness(), key = imageRequestJournalKey({ userId: scope.actorId, workspaceId: scope.workspaceId, projectId: id(5), branchId: id(6) }); let other: ProjectProduction | undefined, original: string | undefined;
  try {
    h.ensure.mockImplementationOnce(async () => { other = reopenedProduction(h); await other.generate({ ...h.input, count: 1 }); original = h.values.get(key); other.dispose(); });
    await expect(h.production.generate(h.input)).rejects.toThrow('原图片任务待核对'); expect(h.api.createImageBatch).not.toHaveBeenCalled(); expect(h.api.createImageRun).toHaveBeenCalledTimes(1); expect((await h.journal.snapshot()).pending).toBeNull();
    expect(h.api.listRuns).not.toHaveBeenCalled(); expect(h.api.getRun).not.toHaveBeenCalled(); expect(h.values.get(key)).toBe(original);
  } finally { other?.dispose(); h.production.dispose(); }
});
for (const status of [503, 409]) it(`production ensure ${status} sends zero runtime requests and a later explicit generation can succeed`, async () => {
  const h = productionHarness();
  try {
    h.ensure.mockRejectedValueOnce(new OrafoApiError(status, { code: 'target_not_saved', message: 'target not saved' }));
    await expect(h.production.generate(h.input)).rejects.toThrow('target not saved');
    expect(h.api.createImageBatch).not.toHaveBeenCalled(); expect(h.api.createImageRun).not.toHaveBeenCalled(); expect(h.journal.read().pending).toBeNull(); expect(h.production.imageBatchRecoveries()).toEqual([]);
    await h.production.generate(h.input); expect(h.api.createImageBatch).toHaveBeenCalledTimes(1); expect(h.api.createImageRun).not.toHaveBeenCalled();
  } finally { h.production.dispose(); }
});
it('production sends a multi-image card as one batch and follows every accepted original run', async () => {
  const h = productionHarness();
  try { const result = await h.production.generate(h.input); expect(h.api.createImageBatch).toHaveBeenCalledTimes(1); expect(h.api.createImageRun).not.toHaveBeenCalled(); expect(result.map(run => run?.id)).toEqual(h.api.createImageBatch.mock.calls[0][0].items.map(item => item.id)); expect(h.production.card(id(7))).toMatchObject({ status: 'queued', active: 2 }); expect(h.journal.read().tracked[0].children).toHaveLength(2); }
  finally { h.production.dispose(); }
});
for (const condition of ['no-quote', 'no-scope', 'too-many'] as const) it(`production ${condition} never falls back to child POSTs`, async () => {
  const h = productionHarness();
  try { if (condition === 'no-scope') h.production.setImageBatchScope(null); await expect(h.production.generate({ ...h.input, ...(condition === 'no-quote' ? { generationQuote: undefined } : {}), ...(condition === 'too-many' ? { count: 5 } : {}) })).rejects.toThrow(); expect(h.api.createImageBatch).not.toHaveBeenCalled(); expect(h.api.createImageRun).not.toHaveBeenCalled(); }
  finally { h.production.dispose(); }
});
it('production reloads unknown whole batch, blocks count1 bypass and recovers all original children through GET', async () => {
  const h = productionHarness(true);
  try { await expect(h.production.generate(h.input)).rejects.toThrow('lost batch'); const original = h.api.createImageBatch.mock.calls[0][0]; await vi.waitFor(() => expect(h.production.imageBatchRecoveries()[0]?.batchId).toBe(original.batchId)); await expect(h.production.generate({ ...h.input, count: 1 })).rejects.toThrow('原图片批次'); await h.production.recoverImageBatch(id(7)); expect(h.api.getImageBatch).toHaveBeenCalledTimes(1); expect(h.api.createImageBatch).toHaveBeenCalledTimes(1); expect(h.api.createImageRun).not.toHaveBeenCalled(); expect(h.production.card(id(7)).active).toBe(2); }
  finally { h.production.dispose(); }
});
it('tampered persisted accepted tracking blocks new batch rather than acknowledging a forged receipt', async () => {
  const h = harness(); h.create.mockImplementationOnce(body => receipt(body)); await h.journal.execute(request(), async () => {});
  const slot = h.journal.read(); slot.tracked[0].children[0].operationId = `${id(99)}-step-0001`; h.values.set(h.projectionKey, JSON.stringify(slot)); h.primary.set(h.key, JSON.stringify(slot));
  await expect(h.journal.execute({ ...request(), batchId: id(50) }, async () => {})).rejects.toThrow(); expect(h.create).toHaveBeenCalledTimes(1);
});

it('late accepted-child polling cannot repopulate a different verified data authority', async () => {
  const h = productionHarness();
  try {
    await h.production.generate(h.input);
    const oldRows = await h.api.listRuns(), original = new Map(h.values);
    let release!: (rows: RunRow[]) => void;
    h.api.listRuns.mockImplementationOnce(() => new Promise(resolve => { release = resolve; }));
    const polling = h.production.start(); await vi.waitFor(() => expect(release).toBeTypeOf('function'));
    h.production.setImageBatchScope({ ...scope, authorityId: id(88) });
    release(oldRows); await polling;
    expect(h.production.card(id(7)).active).toBe(0);
    expect(h.values).toEqual(original); expect(h.api.createImageBatch).toHaveBeenCalledTimes(1); expect(h.api.createImageRun).not.toHaveBeenCalled();
  } finally { h.production.dispose(); }
});

async function seedTracking(h: ReturnType<typeof harness>, count: number, state: 'accepted' | 'rejected') {
  const slot = h.journal.read();
  slot.tracked = await Promise.all(Array.from({ length: count }, (_, i) => receipt({ ...request(), batchId: id(1000 + i), items: request().items.map((item, j) => ({ ...item, id: id(2000 + i * 2 + j) })) }, state)));
  h.read.mockImplementation(async batchId => structuredClone(slot.tracked.find(receipt => receipt.batchId === batchId)));
  h.values.set(h.projectionKey, JSON.stringify(slot)); h.primary.set(h.key, JSON.stringify(slot)); return slot;
}
it('200 confirmed rejections can be explicitly exported and safely retired, allowing a later explicit batch', async () => {
  const h = harness(); await seedTracking(h, 200, 'rejected');
  await expect(h.journal.execute(request(), async () => {})).rejects.toThrow('200批'); expect(h.create).not.toHaveBeenCalled();
  const exported = await h.journal.exportTracking(), terminal = vi.fn(); expect(exported.slot.tracked).toHaveLength(200);
  expect(await h.journal.retireTracking(exported, terminal)).toEqual({ retired: 200, remaining: 0 }); expect(terminal).not.toHaveBeenCalled();
  expect(h.read).toHaveBeenCalledTimes(200);
  expect(exported.slot.tracked).toHaveLength(200); expect(h.journal.read().tracked).toEqual([]);
  h.create.mockImplementationOnce(body => receipt(body)); await h.journal.execute(request(), async () => {}); expect(h.create).toHaveBeenCalledTimes(1);
});
it('a local accepted receipt forged into a rejected zero-child receipt cannot retire the original identity', async () => {
  const h = harness(), slot = await seedTracking(h, 1, 'accepted'), server = structuredClone(slot.tracked[0]);
  Object.assign(slot.tracked[0], { state: 'rejected', code: 'insufficient_credits', children: [] }); h.values.set(h.projectionKey, JSON.stringify(slot)); h.primary.set(h.key, JSON.stringify(slot));
  h.read.mockResolvedValue(server); const original = h.values.get(h.projectionKey), exported = await h.journal.exportTracking(), terminal = vi.fn();
  await expect(h.journal.retireTracking(exported, terminal)).rejects.toThrow('没有可安全清理'); expect(h.read).toHaveBeenCalledTimes(1); expect(terminal).not.toHaveBeenCalled(); expect(h.values.get(h.projectionKey)).toBe(original);
});
for (const status of [403, 404, 503]) it(`even confirmed zero-child local rejection requires fresh parent GET and retains the original on ${status}`, async () => {
  const h = harness(); await seedTracking(h, 1, 'rejected'); h.read.mockRejectedValue(new OrafoApiError(status, { code: 'unavailable', message: 'parent not observable' }));
  const original = h.values.get(h.projectionKey), exported = await h.journal.exportTracking(); await expect(h.journal.retireTracking(exported, async () => true)).rejects.toThrow('没有可安全清理'); expect(h.values.get(h.projectionKey)).toBe(original); expect(h.read).toHaveBeenCalledTimes(1);
});
it('history retirement retains the complete unknown pending pointer and every active accepted batch', async () => {
  const h = harness(), slot = await seedTracking(h, 2, 'accepted');
  slot.pending = { request: request(), requestDigest: await imageBatchRequestDigest(request()), preparedAt: '2026-10-25T00:00:00Z' }; h.values.set(h.projectionKey, JSON.stringify(slot)); h.primary.set(h.key, JSON.stringify(slot));
  const exported = await h.journal.exportTracking(), terminal = vi.fn(async (r: ImageBatchReceipt) => r.batchId === slot.tracked[0].batchId);
  expect(await h.journal.retireTracking(exported, terminal)).toEqual({ retired: 1, remaining: 1 });
  expect(h.journal.read().pending).toEqual(slot.pending); expect(h.journal.read().tracked).toEqual([slot.tracked[1]]); expect(h.create).not.toHaveBeenCalled();
});
for (const condition of ['no-terminal-proof', 'changed-slot', 'new-authority', 'no-gate', 'quota'] as const) it(`history retirement ${condition} never drops unresolved identities`, async () => {
  const h = harness(); await seedTracking(h, 1, 'accepted'); const exported = await h.journal.exportTracking(); let original = h.values.get(h.projectionKey);
  const terminal = vi.fn(async () => {
    if (condition === 'changed-slot') { const slot = h.journal.read(); slot.pending = { request: request(), requestDigest: await imageBatchRequestDigest(request()), preparedAt: '2026-10-25T00:00:00Z' }; h.values.set(h.projectionKey, JSON.stringify(slot)); h.primary.set(h.key, JSON.stringify(slot)); original = h.values.get(h.projectionKey); }
    if (condition === 'new-authority') h.setScope({ ...scope, authorityId: id(99) });
    if (condition === 'no-gate') vi.stubGlobal('navigator', {});
    if (condition === 'quota') h.atomicSlot.compareAndSet.mockRejectedValue(new BrowserOperationSlotUnavailable());
    return condition !== 'no-terminal-proof';
  });
  await expect(h.journal.retireTracking(exported, terminal)).rejects.toThrow(); expect(h.values.get(h.projectionKey)).toBe(original); expect(h.create).not.toHaveBeenCalled();
});
it('production retirement requires fresh matching terminal observations of every original child', async () => {
  const h = productionHarness();
  try {
    await h.production.generate(h.input); const exported = await h.production.exportImageBatchTracking(id(7));
    const get = h.api.getRun.getMockImplementation()!;
    h.api.getRun.mockImplementation(async runId => ({ ...await get(runId), state: 'succeeded', goal: 'different body' }));
    await expect(h.production.retireImageBatchTracking(id(7), exported)).rejects.toThrow('没有可安全清理');
    for (const state of ['waiting_external', 'interrupted', 'queued']) {
      h.api.getRun.mockImplementation(async runId => ({ ...await get(runId), state: runId === exported.slot.tracked[0].children[0].runId ? 'succeeded' : state }));
      await expect(h.production.retireImageBatchTracking(id(7), exported)).rejects.toThrow('没有可安全清理');
    }
    h.api.getRun.mockImplementation(async runId => ({ ...await get(runId), state: 'failed', reason: 'PROVIDER_OUTCOME_UNKNOWN' }));
    await expect(h.production.retireImageBatchTracking(id(7), exported)).rejects.toThrow('没有可安全清理');
    h.api.getRun.mockImplementation(async runId => ({ ...await get(runId), state: 'failed' }));
    expect(await h.production.retireImageBatchTracking(id(7), exported)).toEqual({ retired: 1, remaining: 0 }); expect(h.api.createImageBatch).toHaveBeenCalledTimes(1); expect(h.api.createImageRun).not.toHaveBeenCalled();
  } finally { h.production.dispose(); }
});
it('a durable capacity failure before 200 batches exposes explicit export and safe retirement rather than a dead end', async () => {
  const h = productionHarness();
  try {
    await h.production.generate(h.input); const original = h.primary.get(h.key), compare = h.atomicSlot.compareAndSet.getMockImplementation()!;
    h.atomicSlot.compareAndSet.mockImplementation(async (key, expected, next, assert) => { if (key === h.key && next && JSON.parse(next).pending) throw new BrowserOperationSlotUnavailable(); return compare(key, expected, next, assert); });
    await expect(h.production.generate(h.input)).rejects.toThrow('无法持久核对');
    await vi.waitFor(() => expect(h.production.imageBatchRecoveries().some(row => row.archiveCount === 1)).toBe(true));
    expect(h.primary.get(h.key)).toBe(original); expect(h.api.createImageBatch).toHaveBeenCalledTimes(1); expect(h.api.createImageRun).not.toHaveBeenCalled();
  } finally { h.production.dispose(); }
});
it('an immediate count1 click cannot bypass an original IDB batch before asynchronous UI restoration', async () => {
  const h = productionHarness(true);
  try {
    await expect(h.production.generate(h.input)).rejects.toThrow('lost batch'); h.values.clear();
    h.production.setImageBatchScope(null); h.production.setImageBatchScope(scope);
    await expect(h.production.generate({ ...h.input, count: 1 })).rejects.toThrow('原图片批次'); expect(h.api.createImageRun).not.toHaveBeenCalled(); expect(h.api.createImageBatch).toHaveBeenCalledTimes(1);
  } finally { h.production.dispose(); }
});
it('count1 cannot use an unreadable authority slot as proof of no prior batch', async () => {
  const h = productionHarness();
  try { h.atomicSlot.read.mockRejectedValue(new BrowserOperationSlotUnavailable()); await expect(h.production.generate({ ...h.input, count: 1 })).rejects.toThrow('无法持久核对'); expect(h.api.createImageRun).not.toHaveBeenCalled(); expect(h.api.createImageBatch).not.toHaveBeenCalled(); }
  finally { h.production.dispose(); }
});

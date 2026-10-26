import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Session } from './types';
import { activateSessionScope, clearSessionScope } from './session-scope';
import { readConsoleObservations, assetVerificationText, validAssetVerification, type AssetVerificationObservation, type ConsoleObservationData } from './console-observations';
import type { CacheScope } from './cache/scope';

const request = vi.hoisted(() => vi.fn());
vi.mock('./http', () => ({ api: { request } }));
const session = { user: { id: 'fa417fb5-0d37-482d-851f-991adbf98511' }, workspace: { id: 'be5a394e-780c-4c2a-b8c1-c96ddf2b9459' }, csrfToken: 'fixture-only' } as Session;
const proof: CacheScope = { schemaVersion: 1, authorityId: 'df417fb5-0d37-482d-851f-991adbf98511', dataEpoch: '1', accessEpoch: '1', actorId: session.user.id, workspaceId: session.workspace.id, serverTime: '2026-10-25T00:00:05Z' };
const receipt: AssetVerificationObservation = { receiptId: 'aa417fb5-0d37-482d-851f-991adbf98511', authorityId: proof.authorityId, dataEpoch: proof.dataEpoch, workspaceId: proof.workspaceId, kind: 'provided_index_local_bytes', coverage: 'provided_index', state: 'verified', recordCount: 2, objectCount: 1, totalBytes: '25', startedAt: '2026-10-25T00:00:00Z', finishedAt: '2026-10-25T00:00:01Z', errorCode: null };
const data = (): ConsoleObservationData => ({ coverage: 'bounded_sample', serverObservedAt: proof.serverTime, heartbeatStaleSeconds: 60, runLimit: 100, attemptLimit: 1000, workers: [], runs: [], backupStatus: 'uncollected', assetVerifications: [{ ...receipt }] });
beforeEach(() => { clearSessionScope(); activateSessionScope(session); request.mockReset(); });
describe('provided-index console verification observations', () => {
  it('reads only GET with fresh full proof and preserves legacy observations without receipts', async () => {
    request.mockImplementation(async (_method: string, path: string) => path === '/cache/bootstrap' ? { ...proof } : data());
    const out = await readConsoleObservations(); expect(out?.data.assetVerifications?.[0]).toEqual(receipt);
    expect(request.mock.calls.map(([method, path]) => [method, path])).toEqual([['GET', '/cache/bootstrap'], ['GET', '/developer/console/observations'], ['GET', '/cache/bootstrap']]);
    request.mockImplementation(async (_method: string, path: string) => { const legacy = data(); delete legacy.assetVerifications; return path === '/cache/bootstrap' ? { ...proof } : legacy; });
    expect((await readConsoleObservations())?.data.backupStatus).toBe('uncollected');
  });
  it.each(['authorityId', 'dataEpoch', 'accessEpoch'] as const)('drops a %s change before a late response can become current', async key => {
    let boot = 0; request.mockImplementation(async (_method: string, path: string) => path === '/cache/bootstrap' ? { ...proof, ...(boot++ === 0 ? {} : { [key]: key === 'authorityId' ? 'ee417fb5-0d37-482d-851f-991adbf98511' : '2' }) } : data());
    expect(await readConsoleObservations()).toBeNull();
  });
  it('stops an old actor before starting another proof read and never renders the old receipt', async () => {
    let release!: (value: ConsoleObservationData) => void;
    request.mockImplementation(async (_method: string, path: string) => path === '/cache/bootstrap' ? { ...proof } : new Promise(resolve => { release = resolve; }));
    const pending = readConsoleObservations(); await vi.waitFor(() => expect(request).toHaveBeenCalledTimes(2));
    activateSessionScope({ ...session, user: { ...session.user, id: 'bb417fb5-0d37-482d-851f-991adbf98511' }, csrfToken: 'second' }); release(data());
    expect(await pending).toBeNull(); expect(request).toHaveBeenCalledTimes(2);
  });
  it('refuses failed proof and malformed or foreign summaries as unknown, never empty success', async () => {
    request.mockRejectedValue(new Error('503')); expect(await readConsoleObservations()).toBeNull();
    for (const bad of [{ ...receipt, workspaceId: 'foreign' }, { ...receipt, kind: 'database_backup' }, { ...receipt, totalBytes: '9007199254740993' }, { ...receipt, errorCode: 'PRIVATE_PATH' }, { ...receipt, objectCount: 3 }]) expect(validAssetVerification(bad as AssetVerificationObservation, proof)).toBe(false);
  });
  it('keeps failed and pending evidence distinct from verified bytes or a complete backup', () => {
    expect(assetVerificationText(receipt)).toBe('已核验所提供清单的本地素材字节');
    expect(assetVerificationText({ ...receipt, state: 'pending', finishedAt: null })).toContain('结果未知');
    expect(assetVerificationText({ ...receipt, state: 'failed', errorCode: 'HASH_MISMATCH' })).toContain('摘要不符');
    expect(assetVerificationText({ ...receipt, state: 'failed', errorCode: 'HASH_MISMATCH' })).toContain('原回执保留');
  });
});

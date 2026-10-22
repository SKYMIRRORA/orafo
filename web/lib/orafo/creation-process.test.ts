import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, OrafoApiError } from './http';
import { ids, snapshotFixture } from './fixtures';
import {
  appendCreationProcess, compareCreationVersions, copyCreationVersion, creationShareUrl,
  downloadCreationSharePackage, downloadCreationVersionArchive, getCreationProcess, getCreationVersion,
  listCreationShares, listCreationVersions, prepareCreationShare, prepareCreationVersionSave,
  publicCreationPreview, publishCreationShare, revokeCreationShare, saveCreationVersion,
  isDefinitiveCreationRefusal,
  type CreationShare, type CreationVersion, type ProcessCoverage, type ProcessPage, type ProcessStep,
} from './creation-process';

export const coverage: ProcessCoverage = { asOf: '2026-10-21T08:00:00Z', projectRevision: 14, commandCount: 70, runCount: 2, eventCount: 30, attemptCount: 5, privateScope: 'current-author', complete: true, omissions: [], runSequences: {} };
export const step: ProcessStep = { id: 'event-1', kind: 'event', sourceId: 'receipt-1', runId: 'original-run', sequence: 7, time: '2026-10-21T07:00:00Z', title: '读取剧本', state: 'succeeded', objectIds: [ids.shot1], artifactIds: [ids.asset], operation: 'script.read', step: 2 };
export const version: CreationVersion = { id: 'version-1', branchId: ids.branch, name: '第一版粗剪', projectRevision: 14, digest: 'version-digest', createdAt: coverage.asOf, entryCount: 107, assetCount: 1, coverage };
export const share: CreationShare = { id: 'share-1', versionId: version.id, mode: 'process', state: 'prepared', digest: 'share-digest', expiresAt: '2026-10-28T08:00:00Z', createdAt: coverage.asOf, manifest: { schemaVersion: 1, title: '第一版粗剪', mode: 'process', versionDigest: version.digest, createdAt: coverage.asOf, steps: [step], media: [{ id: ids.asset, name: '候选画面.png', mimeType: 'image/png', size: 1024, sha256: 'original-hash', path: `media/${ids.asset}.png` }], omissions: ['私有会话正文未公开'] } };
const page = (items: ProcessStep[], nextCursor?: string): ProcessPage => ({ items, watermark: coverage, ...(nextCursor ? { nextCursor } : {}) });

describe('creation process reads and scope', () => {
  afterEach(() => vi.restoreAllMocks());
  it('reads a frozen history across pages without dispatching or adopting anything', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValueOnce(page([step], 'page+2')).mockResolvedValueOnce(page([{ ...step, id: 'event-2', sequence: 8 }]));
    const first = await getCreationProcess(ids.project, ids.branch, { versionId: version.id });
    const second = await getCreationProcess(ids.project, ids.branch, { versionId: version.id, cursor: first.nextCursor });
    expect(appendCreationProcess(first, second).items.map(row => row.sequence)).toEqual([7, 8]);
    expect(request.mock.calls.map(call => call.slice(0, 2))).toEqual([
      ['GET', `/projects/${ids.project}/creation-process?branchId=${ids.branch}&limit=50&versionId=version-1`],
      ['GET', `/projects/${ids.project}/creation-process?branchId=${ids.branch}&limit=50&cursor=page%2B2&versionId=version-1`],
    ]);
  });
  it('refuses mixed read watermarks, duplicate receipts, and a cursor that does not advance', () => {
    expect(() => appendCreationProcess(page([step], 'next'), { ...page([]), watermark: { ...coverage, projectRevision: 15 } })).toThrow('范围已变化');
    expect(() => appendCreationProcess(page([step], 'next'), page([step]))).toThrow('重复身份');
    expect(() => appendCreationProcess(page([step], 'next'), page([], 'next'))).toThrow('没有推进');
  });
  it('does not hide a later read failure or accept malformed and foreign private versions', async () => {
    const request = vi.spyOn(api, 'request').mockRejectedValueOnce(new Error('original read failed'));
    await expect(getCreationProcess(ids.project, ids.branch, { cursor: 'next' })).rejects.toThrow('original read failed');
    request.mockResolvedValueOnce({ items: null, watermark: coverage });
    await expect(getCreationProcess(ids.project, ids.branch)).rejects.toThrow('响应无效');
    request.mockResolvedValueOnce({ items: [{ ...version, branchId: 'another-branch' }] });
    await expect(listCreationVersions(ids.project, ids.branch)).rejects.toThrow('响应无效');
    request.mockResolvedValueOnce({ version: { ...version, id: 'foreign' }, items: [], objects: [], assets: [] });
    await expect(getCreationVersion(ids.project, version.id, ids.branch)).rejects.toThrow('响应无效');
  });
  it('validates paging before the network request', async () => {
    const request = vi.spyOn(api, 'request');
    for (const limit of [0, 101, 1.5, NaN]) await expect(getCreationProcess(ids.project, ids.branch, { limit })).rejects.toThrow('参数无效');
    await expect(getCreationProcess(ids.project, '', {})).rejects.toThrow('参数无效');
    expect(request).not.toHaveBeenCalled();
  });
});

describe('save versions only from an acknowledged fresh project basis', () => {
  afterEach(() => vi.restoreAllMocks());
  it('distinguishes an explicit refusal from an ambiguous lost write response', () => {
    expect(isDefinitiveCreationRefusal(new OrafoApiError(409, { code: 'revision_conflict', message: '项目已变化' }))).toBe(true);
    expect(isDefinitiveCreationRefusal(new OrafoApiError(403, { code: 'delivery_use_blocked', message: '公开分发条件尚未满足' }))).toBe(true);
    for (const status of [0, 408, 500, 502, 504]) expect(isDefinitiveCreationRefusal(new OrafoApiError(status, { code: 'unknown', message: '结果未核对' }))).toBe(false);
    expect(isDefinitiveCreationRefusal(new Error('lost response'))).toBe(false);
  });
  it('waits for save and uses its real GET revision, not the rendered snapshot', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue(version);
    const snapshot = snapshotFixture(); snapshot.project.revision = 14;
    const flushAndRead = vi.fn(async () => snapshot);
    const body = await prepareCreationVersionSave(ids.project, ids.branch, ' 第一版粗剪 ', 'operation-1', flushAndRead, () => true);
    expect(body).toEqual({ operationId: 'operation-1', name: '第一版粗剪', branchId: ids.branch, expectedRevision: 14 });
    expect(request).not.toHaveBeenCalled();
    await saveCreationVersion(ids.project, body);
    expect(request).toHaveBeenCalledWith('POST', `/projects/${ids.project}/creation-versions`, body);
  });
  it('never sends a version write after a failed save, foreign basis, or late project switch', async () => {
    const request = vi.spyOn(api, 'request');
    await expect(prepareCreationVersionSave(ids.project, ids.branch, '粗剪', 'op', async () => { throw new Error('save refused'); }, () => true)).rejects.toThrow('save refused');
    const snapshot = snapshotFixture();
    await expect(prepareCreationVersionSave(ids.project, 'foreign-branch', '粗剪', 'op', async () => snapshot, () => true)).rejects.toThrow('范围不匹配');
    let resolve!: (value: typeof snapshot) => void;
    let current = true;
    const pending = prepareCreationVersionSave(ids.project, ids.branch, '粗剪', 'op', () => new Promise(done => { resolve = done; }), () => current);
    current = false; resolve(snapshot);
    await expect(pending).rejects.toThrow('项目已切换');
    expect(request).not.toHaveBeenCalled();
  });
  it('retains the caller operation identity and exact frozen body for an ambiguous retry', async () => {
    const body = { operationId: 'original-op', name: '粗剪', branchId: ids.branch, expectedRevision: 14 };
    const request = vi.spyOn(api, 'request').mockRejectedValueOnce(new Error('lost response')).mockResolvedValueOnce(version);
    await expect(saveCreationVersion(ids.project, body)).rejects.toThrow('lost response');
    await saveCreationVersion(ids.project, body);
    expect(request.mock.calls[0]).toEqual(request.mock.calls[1]);
  });
  it('compares immutable versions with a read only request', async () => {
    const value = { leftId: 'left', rightId: 'right', added: [ids.shot1], removed: [], changed: [], processAdded: 4 };
    const request = vi.spyOn(api, 'request').mockResolvedValue(value);
    expect(await compareCreationVersions(ids.project, 'left', 'right')).toEqual(value);
    expect(request).toHaveBeenCalledWith('GET', `/projects/${ids.project}/creation-versions/compare?left=left&right=right`);
  });
});

describe('explicit frozen share preview and publication', () => {
  afterEach(() => vi.restoreAllMocks());
  it('prepares only the selected media and never publishes as part of preparation', async () => {
    const body = { operationId: 'prepare-op', versionId: version.id, mode: 'process' as const, assetIds: [ids.asset], expiresAt: share.expiresAt };
    const request = vi.spyOn(api, 'request').mockResolvedValueOnce(share);
    await expect(prepareCreationShare(ids.project, body)).resolves.toEqual(share);
    expect(request).toHaveBeenCalledExactlyOnceWith('POST', `/projects/${ids.project}/creation-shares/prepare`, body);
    request.mockResolvedValueOnce(share);
    await expect(prepareCreationShare(ids.project, { ...body, assetIds: [] })).rejects.toThrow('响应无效');
  });
  it('projects public fields without raw requests, private details, object IDs, or extra accidental fields', () => {
    const leaking = { ...share.manifest, prompt: 'SECRET_PROMPT', steps: [{ ...step, detail: 'SECRET_PRIVATE_BODY', request: { token: 'SECRET_TOKEN' }, goal: 'SECRET_GOAL' }] };
    const result = JSON.stringify(publicCreationPreview(leaking));
    expect(result).toContain('script.read'); expect(result).toContain('候选画面.png');
    for (const value of ['SECRET_', ids.shot1, 'original-run', 'receipt-1', 'original-hash']) expect(result).not.toContain(value);
    expect(publicCreationPreview({ ...leaking, mode: 'result' }).steps).toEqual([]);
  });
  it('binds explicit publish to the reviewed digest and revokes the exact original share', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValueOnce({ ...share, state: 'published', url: '/api/v1/creation-shares/public-token' }).mockResolvedValueOnce({ ...share, state: 'revoked' });
    await publishCreationShare(ids.project, share.id, share.digest, 'publish-op');
    await revokeCreationShare(ids.project, share.id, 'revoke-op');
    expect(request.mock.calls).toEqual([
      ['POST', `/projects/${ids.project}/creation-shares/share-1/publish`, { operationId: 'publish-op', digest: share.digest }],
      ['POST', `/projects/${ids.project}/creation-shares/share-1/revoke`, { operationId: 'revoke-op' }],
    ]);
    request.mockResolvedValueOnce({ ...share, digest: 'unreviewed', state: 'published' });
    await expect(publishCreationShare(ids.project, share.id, share.digest, 'publish-op')).rejects.toThrow('响应无效');
  });
  it('downloads real read only packages and complete private archives through authenticated GET', async () => {
    const blob = new Blob(['zip fixture']); const request = vi.spyOn(api, 'requestBlob').mockResolvedValue(blob);
    expect(await downloadCreationSharePackage(ids.project, share.id)).toBe(blob);
    expect(await downloadCreationVersionArchive(ids.project, version.id)).toBe(blob);
    expect(request.mock.calls).toEqual([['GET', `/projects/${ids.project}/creation-shares/share-1/package`], ['GET', `/projects/${ids.project}/creation-versions/version-1/archive`]]);
  });
  it('makes a separate project only after an explicit copy and preserves the original operation', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({ project: { id: 'new-project', branchId: 'new-branch' }, idMap: {}, warnings: [], replayed: false });
    expect((await copyCreationVersion(ids.project, version.id, '新方案', 'original-copy')).project.id).toBe('new-project');
    expect(request).toHaveBeenCalledExactlyOnceWith('POST', `/projects/${ids.project}/creation-versions/version-1/copy`, { name: '新方案', operationId: 'original-copy' });
    request.mockResolvedValueOnce({ project: { id: ids.project, branchId: ids.branch }, idMap: {}, warnings: [], replayed: false });
    await expect(copyCreationVersion(ids.project, version.id, '新方案', 'original-copy')).rejects.toThrow('响应无效');
  });
  it('accepts only a same origin public share path and lists shares without writes', async () => {
    expect(creationShareUrl('/api/v1/creation-shares/token_123-456')).toBe('/api/v1/creation-shares/token_123-456');
    for (const url of ['javascript:alert(1)', 'https://external.invalid/share', '//external.invalid/share', '/api/v1/creation-shares/x?token=secret', '/api/v1/assets/private/file']) expect(creationShareUrl(url)).toBeNull();
    const request = vi.spyOn(api, 'request').mockResolvedValue({ items: [share] });
    await expect(listCreationShares(ids.project, ids.branch)).resolves.toEqual([share]);
    expect(request).toHaveBeenCalledWith('GET', `/projects/${ids.project}/creation-shares?branchId=${ids.branch}`);
  });
});

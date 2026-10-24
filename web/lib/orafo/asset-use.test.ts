import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, OrafoApiError } from './http';
import { ids } from './fixtures';
import { assetUseCommand, assetUseInstant, assetUseIntentKey, displayAssetUseInstant, readAssetUse, readAssetUseIntent, readAssetUseReceipt, saveAssetUse, unknownAssetUseValues, type AssetUseRecord, type AssetUseScope } from './asset-use';

const scope: AssetUseScope = { workspaceId: 'workspace', userId: 'real-user', projectId: ids.project, branchId: ids.branch, assetId: ids.asset };
const record: AssetUseRecord = { id: 'record-id', workspaceId: scope.workspaceId, projectId: ids.project, assetId: ids.asset, sha256: 'original-sha', size: 1024, revision: 3, values: { ...unknownAssetUseValues(), sourceNotes: '原说明保持', restrictionsText: '仅限获准范围', proofs: [{ id: ids.shot1, title: '原许可', text: '原始条款', url: 'https://example.org/terms' }] }, valuesDigest: 'values-digest', registeredBy: 'old-author', registeredAt: '2026-10-21T00:00:00Z', updatedAt: '2026-10-21T00:00:00Z', importedPending: true, sourceAudit: [{ sourceAssetId: 'origin-asset' }] };

describe('exact original asset use declarations', () => {
  afterEach(() => vi.restoreAllMocks());
  it('keeps every permission unknown by default and never invents an allowance', () => {
    expect(unknownAssetUseValues()).toMatchObject({ purposes: { mode: 'unspecified', values: [] }, commercialUse: 'unspecified', originalDistribution: 'unspecified', expiry: { mode: 'unspecified', at: '' }, validFrom: '', proofs: [] });
  });
  it('loads only the selected asset identity and rejects a foreign project or workspace', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValueOnce({ record });
    expect(await readAssetUse(scope)).toEqual(record);
    expect(request).toHaveBeenCalledExactlyOnceWith('GET', `/projects/${ids.project}/assets/${ids.asset}/use-record?branchId=${ids.branch}`);
    for (const patch of [{ projectId: 'foreign' }, { workspaceId: 'foreign' }, { assetId: 'foreign' }, { values: { ...record.values, schemaVersion: 2 } }]) {
      request.mockResolvedValueOnce({ record: { ...record, ...patch } });
      await expect(readAssetUse(scope)).rejects.toThrow('响应无效');
    }
  });
  it('uses the session actor and original record revision, preserves unedited values and does not confirm imported rights', async () => {
    const values = { ...record.values, sourceName: '用户修改来源名' };
    const command = assetUseCommand(scope, record, values, ' 依许可条款登记 ', false, 'original-command', 'original-correlation');
    expect(command).toMatchObject({ commandId: 'original-command', correlationId: 'original-correlation', type: 'assetUse.save', actor: { kind: 'user', id: scope.userId }, scope: { assetIds: [ids.asset], entityIds: [] }, expectedRevisions: { [record.id]: 3 }, payload: { assetId: ids.asset, reason: '依许可条款登记', confirmImported: false, values: { sourceName: '用户修改来源名', sourceNotes: '原说明保持', restrictionsText: '仅限获准范围', proofs: record.values.proofs, commercialUse: 'unspecified', originalDistribution: 'unspecified' } } });
    expect(record.values.sourceName).toBe('');
    const request = vi.spyOn(api, 'request').mockResolvedValue({ commandId: command.commandId });
    await saveAssetUse(scope, command);
    expect(request).toHaveBeenCalledExactlyOnceWith('POST', `/projects/${ids.project}/assets/${ids.asset}/use-record/commands`, command);
    expect(JSON.stringify(command)).not.toContain('sourceAudit');
  });
  it('requires a real reason and refuses mismatched record and outgoing scopes before writing', async () => {
    const request = vi.spyOn(api, 'request');
    expect(() => assetUseCommand(scope, record, record.values, ' ', false, 'id', 'corr')).toThrow('修改原因');
    expect(() => assetUseCommand(scope, { ...record, assetId: 'foreign' }, record.values, '原因', false, 'id', 'corr')).toThrow('核对当前素材');
    const command = assetUseCommand(scope, record, record.values, '原因', false, 'id', 'corr');
    await expect(saveAssetUse({ ...scope, userId: 'other-user' }, command)).rejects.toThrow('范围已变化');
    expect(request).not.toHaveBeenCalled();
  });
  it('persists only a scoped original command identity and recovers ambiguous saves using GET only', async () => {
    const intent = { ...scope, commandId: ids.shot1 };
    const serialized = JSON.stringify(intent);
    expect(serialized).not.toContain('原始条款'); expect(serialized).not.toContain('password');
    expect(readAssetUseIntent(serialized, scope)).toEqual(intent);
    expect(readAssetUseIntent(serialized, { ...scope, userId: 'different' })).toBeNull();
    expect(readAssetUseIntent('{broken', scope)).toBeNull();
    expect(assetUseIntentKey(scope)).not.toBe(assetUseIntentKey({ ...scope, assetId: 'different' }));
    const command = assetUseCommand(scope, record, record.values, '原因', false, intent.commandId, 'corr');
    const request = vi.spyOn(api, 'request').mockRejectedValueOnce(new Error('lost response')).mockResolvedValueOnce({ commandId: intent.commandId, type: 'assetUse.save', actorId: scope.userId, branchId: scope.branchId, assetId: scope.assetId, result: {} });
    await expect(saveAssetUse(scope, command)).rejects.toThrow('lost response');
    await readAssetUseReceipt(intent);
    expect(request.mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
    expect(request.mock.calls[1][1]).toBe(`/projects/${ids.project}/assets/${ids.asset}/use-record/commands/${ids.shot1}?branchId=${ids.branch}`);
  });
  it('does not turn an absent or foreign receipt into permission for another save', async () => {
    const intent = { ...scope, commandId: ids.shot1 };
    const request = vi.spyOn(api, 'request').mockRejectedValueOnce(new OrafoApiError(404, { code: 'not_found', message: '尚未查到原命令回执；不代表请求未执行' })).mockResolvedValueOnce({ commandId: intent.commandId, type: 'assetUse.save', actorId: 'foreign', branchId: scope.branchId, assetId: scope.assetId });
    await expect(readAssetUseReceipt(intent)).rejects.toMatchObject({ status: 404 });
    await expect(readAssetUseReceipt(intent)).rejects.toThrow('回执范围不符');
    expect(request.mock.calls.every(call => call[0] === 'GET')).toBe(true);
  });
});

describe('explicit permission date and timezone boundaries', () => {
  it('records the exact selected zone offset and preserves an empty start', () => {
    expect(assetUseInstant('', 'America/Los_Angeles')).toBe('');
    expect(assetUseInstant('2026-10-21T10:30', 'America/Los_Angeles')).toBe('2026-10-21T10:30:00-07:00');
    expect(assetUseInstant('2026-12-21T10:30', 'America/Los_Angeles')).toBe('2026-12-21T10:30:00-08:00');
    expect(assetUseInstant('2026-10-21T10:30', 'Asia/Shanghai')).toBe('2026-10-21T10:30:00+08:00');
    expect(displayAssetUseInstant('2026-10-21T17:30:00Z', 'America/Los_Angeles')).toBe('2026-10-21T10:30');
  });
  it('refuses a nonexistent or ambiguous daylight saving time instead of guessing', () => {
    expect(() => assetUseInstant('2026-03-08T02:30', 'America/Los_Angeles')).toThrow('夏令时');
    expect(() => assetUseInstant('2026-11-01T01:30', 'America/Los_Angeles')).toThrow('夏令时');
  });
});

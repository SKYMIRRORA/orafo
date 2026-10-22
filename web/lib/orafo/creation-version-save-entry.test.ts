import { afterEach, describe, expect, it, vi } from 'vitest';
import { CreationVersionSaveEntry } from './creation-version-save-entry';
import { api, OrafoApiError } from './http';
import { ids, snapshotFixture } from './fixtures';
import type { CreationVersion, SaveCreationVersion } from './creation-process';

const snapshot = () => { const value = snapshotFixture(); value.project.revision = 14; return value; };
const version: CreationVersion = { id: 'saved-version', name: '粗剪', branchId: ids.branch, projectRevision: 14, digest: 'fixed-version-digest', createdAt: '2026-10-21T08:00:00Z', entryCount: 0, assetCount: 0, coverage: { asOf: '2026-10-21T08:00:00Z', projectRevision: 14, commandCount: 0, runCount: 0, eventCount: 0, attemptCount: 0, privateScope: 'current-author', complete: true, omissions: [], runSequences: {} } };
function deferred<T>() { let resolve!: (value: T) => void; const promise = new Promise<T>(yes => { resolve = yes; }); return { promise, resolve }; }
const input = () => ({ name: '粗剪', onSave: vi.fn(async () => snapshot()), isCurrent: () => true, onChange: vi.fn() });

describe('the explicit version save entry used by WorkspaceActivity', () => {
  afterEach(() => vi.restoreAllMocks());

  it('does not automatically retry a refused preflight; only the next click opts into retry and waits for its ACK', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue(version);
    const entry = new CreationVersionSaveEntry(ids.project, ids.branch), props = input();
    props.onSave.mockRejectedValueOnce(new Error('edits refused'));
    await expect(entry.save(props)).rejects.toThrow('edits refused');
    expect(props.onSave.mock.calls).toEqual([[]]); expect(request).not.toHaveBeenCalled();
    expect(entry.state).toEqual({ pendingSave: null, retryRefusedEdits: true });
    await Promise.resolve(); expect(props.onSave).toHaveBeenCalledTimes(1);
    const ack = deferred<ReturnType<typeof snapshot>>(); props.onSave.mockImplementationOnce(() => ack.promise);
    const nextClick = entry.save(props);
    expect(props.onSave.mock.calls[1]).toEqual([{ retryRefusedEdits: true }]); expect(request).not.toHaveBeenCalled();
    ack.resolve(snapshot()); await expect(nextClick).resolves.toEqual(version);
    expect(request).toHaveBeenCalledOnce(); expect(request.mock.calls[0][2]).toMatchObject({ expectedRevision: 14, branchId: ids.branch });
    expect(entry.state).toEqual({ pendingSave: null, retryRefusedEdits: false });
    await entry.save(props); expect(props.onSave.mock.calls[2]).toEqual([]);
  });

  it.each([401, 403])('keeps a %i preflight refusal authoritative even on an explicit retry click', async status => {
    const request = vi.spyOn(api, 'request'), entry = new CreationVersionSaveEntry(ids.project, ids.branch), props = input();
    props.onSave.mockRejectedValue(new OrafoApiError(status, { code: 'save_blocked', message: '保存检查未通过' }));
    await expect(entry.save(props)).rejects.toThrow('保存检查未通过');
    await expect(entry.save(props)).rejects.toThrow('保存检查未通过');
    expect(props.onSave.mock.calls).toEqual([[], [{ retryRefusedEdits: true }]]);
    expect(request).not.toHaveBeenCalled(); expect(entry.state.pendingSave).toBeNull();
  });

  it('holds a synchronous lock across two save clicks before React can update the button', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue(version), entry = new CreationVersionSaveEntry(ids.project, ids.branch), props = input();
    const ack = deferred<ReturnType<typeof snapshot>>(); props.onSave.mockImplementationOnce(() => ack.promise);
    const first = entry.save(props), second = entry.save({ ...props, name: '另一份版本' });
    await expect(second).resolves.toBeNull(); expect(props.onSave).toHaveBeenCalledOnce(); expect(request).not.toHaveBeenCalled();
    ack.resolve(snapshot()); await first;
    expect(request).toHaveBeenCalledOnce(); expect((request.mock.calls[0][2] as SaveCreationVersion).name).toBe('粗剪');
  });

  it('retains an unknown POST identity without a new preflight, UUID, name or revision', async () => {
    const request = vi.spyOn(api, 'request').mockRejectedValueOnce(new Error('response lost')).mockResolvedValueOnce(version);
    const uuid = vi.spyOn(crypto, 'randomUUID'), entry = new CreationVersionSaveEntry(ids.project, ids.branch), props = input();
    await expect(entry.save(props)).rejects.toThrow('response lost');
    const original = request.mock.calls[0][2];
    expect(entry.state.pendingSave).toEqual(original); expect(entry.state.retryRefusedEdits).toBe(false);
    const forbiddenPreflight = vi.fn(async () => { throw new Error('must not flush again'); });
    await expect(entry.save({ ...props, name: '后来输入的名称', onSave: forbiddenPreflight })).resolves.toEqual(version);
    expect(forbiddenPreflight).not.toHaveBeenCalled(); expect(props.onSave).toHaveBeenCalledOnce(); expect(uuid).toHaveBeenCalledOnce();
    expect(request.mock.calls[1]).toEqual(request.mock.calls[0]);
  });

  it('discards a late preflight after a scope epoch change even if a new scope is alive', async () => {
    const request = vi.spyOn(api, 'request'), entry = new CreationVersionSaveEntry(ids.project, ids.branch), props = input();
    let epoch = 1; const ack = deferred<ReturnType<typeof snapshot>>(); props.onSave.mockImplementationOnce(() => ack.promise);
    const first = entry.save({ ...props, isCurrent: () => epoch === 1 });
    props.onChange.mockClear(); epoch = 2; ack.resolve(snapshot());
    await expect(first).rejects.toThrow('项目已切换'); expect(request).not.toHaveBeenCalled(); expect(props.onChange).not.toHaveBeenCalled();
    const nextScope = new CreationVersionSaveEntry(ids.project, 'another-branch');
    expect(nextScope.state).toEqual({ pendingSave: null, retryRefusedEdits: false });
  });

  it('does not publish a late version acknowledgement back into a replaced scope', async () => {
    const ack = deferred<unknown>(), request = vi.spyOn(api, 'request').mockImplementationOnce(() => ack.promise);
    const entry = new CreationVersionSaveEntry(ids.project, ids.branch), props = input(); let current = true;
    const save = entry.save({ ...props, isCurrent: () => current });
    await vi.waitFor(() => expect(request).toHaveBeenCalledOnce()); props.onChange.mockClear(); current = false; ack.resolve(version);
    await expect(save).resolves.toBeNull(); expect(props.onChange).not.toHaveBeenCalled();
  });

  it('does not turn a POST revision refusal into permission to retry editor commands', async () => {
    const request = vi.spyOn(api, 'request').mockRejectedValueOnce(new OrafoApiError(409, { code: 'revision_conflict', message: '项目已变化' })).mockResolvedValueOnce(version);
    const entry = new CreationVersionSaveEntry(ids.project, ids.branch), props = input();
    await expect(entry.save(props)).rejects.toThrow('项目已变化');
    expect(entry.state).toEqual({ pendingSave: null, retryRefusedEdits: false });
    await entry.save(props); expect(props.onSave.mock.calls).toEqual([[], []]);
    expect((request.mock.calls[0][2] as SaveCreationVersion).operationId).not.toBe((request.mock.calls[1][2] as SaveCreationVersion).operationId);
  });
});

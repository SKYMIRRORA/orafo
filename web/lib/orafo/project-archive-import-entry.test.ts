import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ProjectArchiveImportEntry } from './project-archive-import-entry';
import { createArchiveImportIntent, readArchiveImportIntent, rememberArchiveImportIntent } from './project-archive-import';
import { api, OrafoApiError } from './http';

const scope = 'user-1:workspace-1';
const file = () => new File(['synthetic archive bytes'], '粗剪-完整工程.zip', { type: 'application/zip' });
const receipt = { project: { id: '00000000-0000-4000-8000-000000000001', branchId: '00000000-0000-4000-8000-000000000002' }, replayed: false };
function memoryStorage() {
  const map = new Map<string, string>();
  return { getItem: vi.fn((key: string) => map.get(key) ?? null), setItem: vi.fn((key: string, value: string) => { map.set(key, value); }), removeItem: vi.fn((key: string) => { map.delete(key); }), map };
}
function deferred<T>() { let resolve!: (value: T) => void; const promise = new Promise<T>(yes => { resolve = yes; }); return { promise, resolve }; }

describe('the complete ZIP dialog upload entry', () => {
  let storage: ReturnType<typeof memoryStorage>;
  beforeEach(() => { storage = memoryStorage(); vi.stubGlobal('sessionStorage', storage); });
  afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); });

  it('recovers a committed unknown operation with GET only and opens the original project', async () => {
    const original = createArchiveImportIntent(file(), '原名称'); rememberArchiveImportIntent(scope, original);
    const entry = new ProjectArchiveImportEntry(scope); entry.restore();
    const request = vi.spyOn(api, 'request').mockResolvedValue({ operationId: original.operationId, name: original.name, state: 'committed', reservedBytes: 0, projectId: receipt.project.id, branchId: receipt.project.branchId });
    await entry.inspect(() => true, vi.fn());
    expect(request.mock.calls).toEqual([['GET', `/projects/import-operations/${original.operationId}`]]);
    expect(entry.state.receipt).toEqual({ projectId: receipt.project.id, branchId: receipt.project.branchId, replayed: true });
    expect(readArchiveImportIntent(scope)).toBeNull();
  });

  it('preserves the original identity and hold after 404 or an unresolved GET without submitting bytes', async () => {
    const original = createArchiveImportIntent(file(), '原名称'); rememberArchiveImportIntent(scope, original);
    const entry = new ProjectArchiveImportEntry(scope); entry.restore();
    const request = vi.spyOn(api, 'request').mockRejectedValueOnce(new OrafoApiError(404, { code: 'not_found', message: '未知' })).mockResolvedValueOnce({ operationId: original.operationId, name: original.name, state: 'awaiting_reconciliation', reservedBytes: 123, projectId: null, branchId: null });
    await expect(entry.inspect(() => true, vi.fn())).rejects.toThrow();
    expect(readArchiveImportIntent(scope)).toEqual(original);
    await entry.inspect(() => true, vi.fn());
    expect(entry.state.operation).toMatchObject({ state: 'awaiting_reconciliation', reservedBytes: 123 });
    expect(entry.state.pending).toEqual(original); expect(request.mock.calls.every(call => call[0] === 'GET')).toBe(true);
  });

  it('rejects a mismatched operation receipt and drops a stale GET without clearing the stored ID', async () => {
    const original = createArchiveImportIntent(file(), '原名称'); rememberArchiveImportIntent(scope, original);
    const entry = new ProjectArchiveImportEntry(scope); entry.restore();
    const request = vi.spyOn(api, 'request').mockResolvedValueOnce({ operationId: crypto.randomUUID(), name: original.name, state: 'committed', reservedBytes: 0, projectId: receipt.project.id, branchId: receipt.project.branchId });
    await expect(entry.inspect(() => true, vi.fn())).rejects.toThrow('原导入身份');
    const wait = deferred<unknown>(); request.mockImplementationOnce(() => wait.promise); let current = true; const changed = vi.fn();
    const task = entry.inspect(() => current, changed); current = false;
    wait.resolve({ operationId: original.operationId, name: original.name, state: 'committed', reservedBytes: 0, projectId: receipt.project.id, branchId: receipt.project.branchId });
    await task; expect(changed).not.toHaveBeenCalled(); expect(readArchiveImportIntent(scope)).toEqual(original); expect(entry.state.receipt).toBeNull();
  });

  it('restores only metadata without an upload; a fresh explicit confirmation persists it before sending', async () => {
    const request = vi.spyOn(api, 'request').mockImplementation(async (method, path, body, headers) => {
      const saved = readArchiveImportIntent(scope);
      expect(saved).toMatchObject({ name: '第一版', fileName: file().name, fileSize: file().size });
      expect(headers).toEqual({ 'Idempotency-Key': saved!.operationId });
      expect(method).toBe('POST'); expect(path).toBe('/projects/import'); expect((body as FormData).get('name')).toBe('第一版');
      return receipt;
    });
    const entry = new ProjectArchiveImportEntry(scope);
    entry.restore(); expect(request).not.toHaveBeenCalled();
    await expect(entry.submit(file(), ' 第一版 ', () => true, vi.fn())).resolves.toMatchObject({ projectId: receipt.project.id });
    expect(request).toHaveBeenCalledOnce(); expect(readArchiveImportIntent(scope)).toBeNull(); expect(entry.state.receipt?.projectId).toBe(receipt.project.id);
  });

  it('keeps an unknown operation/name/file metadata through remount and rechecks only after an explicit click', async () => {
    const request = vi.spyOn(api, 'request').mockRejectedValueOnce(new Error('lost response')).mockResolvedValueOnce({ ...receipt, replayed: true });
    const uuid = vi.spyOn(crypto, 'randomUUID'), first = new ProjectArchiveImportEntry(scope);
    first.restore(); await expect(first.submit(file(), '原名称', () => true, vi.fn())).rejects.toThrow('lost response');
    const original = readArchiveImportIntent(scope)!;
    expect(Object.keys(original).sort()).toEqual(['fileName', 'fileSize', 'name', 'operationId']);
    const reopened = new ProjectArchiveImportEntry(scope); reopened.restore();
    expect(request).toHaveBeenCalledOnce(); expect(reopened.state.pending).toEqual(original);
    await reopened.submit(file(), '不能替换原名称', () => true, vi.fn());
    expect(uuid).toHaveBeenCalledOnce(); expect(request.mock.calls[1][3]).toEqual(request.mock.calls[0][3]);
    expect((request.mock.calls[1][2] as FormData).get('name')).toBe('原名称'); expect(reopened.state.receipt?.replayed).toBe(true);
  });

  it('never clears a prior unknown import after a same-name/size hash-conflict 409', async () => {
    const request = vi.spyOn(api, 'request').mockRejectedValueOnce(new Error('lost response')).mockRejectedValueOnce(new OrafoApiError(409, { code: 'idempotency_conflict', message: '原文件内容不同' }));
    const entry = new ProjectArchiveImportEntry(scope); entry.restore();
    await expect(entry.submit(file(), '原名称', () => true, vi.fn())).rejects.toThrow(); const original = readArchiveImportIntent(scope);
    await expect(entry.submit(new File(['different archive data!'], file().name), '新名称', () => true, vi.fn())).rejects.toThrow('原文件内容不同');
    expect(readArchiveImportIntent(scope)).toEqual(original); expect(entry.state.pending).toEqual(original); expect(request.mock.calls[1][3]).toEqual(request.mock.calls[0][3]);
  });

  it('allows correction after an initial definitive refusal, but leaves the caller file intact', async () => {
    vi.spyOn(api, 'request').mockRejectedValueOnce(new OrafoApiError(422, { code: 'invalid_archive', message: '这不是完整工程包' })).mockResolvedValueOnce(receipt);
    const archive = file(), entry = new ProjectArchiveImportEntry(scope); entry.restore();
    await expect(entry.submit(archive, '第一版', () => true, vi.fn())).rejects.toThrow('这不是完整工程包');
    expect(entry.state.pending).toBeNull(); expect(readArchiveImportIntent(scope)).toBeNull(); expect(await archive.text()).toBe('synthetic archive bytes');
    await expect(entry.submit(archive, '修正名称', () => true, vi.fn())).resolves.toMatchObject({ projectId: receipt.project.id });
  });

  it('blocks new POSTs when metadata is unreadable or cannot be persisted', async () => {
    const request = vi.spyOn(api, 'request'), entry = new ProjectArchiveImportEntry(scope);
    storage.setItem('orafo.project-archive-import.v1:' + encodeURIComponent(scope), '{invalid');
    expect(() => entry.restore()).toThrow('原导入记录');
    await expect(entry.submit(file(), '第一版', () => true, vi.fn())).rejects.toThrow('核对原导入记录'); expect(request).not.toHaveBeenCalled();
    storage.map.clear(); entry.restore(); storage.setItem.mockImplementation(() => { throw new Error('quota'); });
    await expect(entry.submit(file(), '第一版', () => true, vi.fn())).rejects.toThrow('身份未能保存'); expect(request).not.toHaveBeenCalled();
  });

  it('retains a partially written identity when storage verification fails before POST', async () => {
    const request = vi.spyOn(api, 'request'), entry = new ProjectArchiveImportEntry(scope); entry.restore();
    const write = storage.setItem.getMockImplementation()!;
    storage.setItem.mockImplementationOnce((key, value) => { write(key, value); throw new Error('write verification failed'); });
    await expect(entry.submit(file(), '第一版', () => true, vi.fn())).rejects.toThrow('身份未能保存');
    expect(entry.state.pending).toEqual(readArchiveImportIntent(scope)); expect(entry.state.pending).not.toBeNull(); expect(request).not.toHaveBeenCalled();
  });

  it('rejects a duplicate click before the first await and never uploads again after success', async () => {
    const ack = deferred<unknown>(), request = vi.spyOn(api, 'request').mockImplementationOnce(() => ack.promise);
    const entry = new ProjectArchiveImportEntry(scope); entry.restore();
    const first = entry.submit(file(), '第一版', () => true, vi.fn());
    await expect(entry.submit(file(), '第二版', () => true, vi.fn())).resolves.toBeNull(); expect(request).toHaveBeenCalledOnce();
    ack.resolve(receipt); await first;
    await expect(entry.submit(file(), '第三版', () => true, vi.fn())).resolves.toBeNull(); expect(request).toHaveBeenCalledOnce();
  });

  it('keeps a valid success receipt if local pending cleanup fails', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue(receipt), entry = new ProjectArchiveImportEntry(scope); entry.restore();
    storage.removeItem.mockImplementationOnce(() => { throw new Error('storage unavailable'); });
    await expect(entry.submit(file(), '第一版', () => true, vi.fn())).resolves.toMatchObject({ projectId: receipt.project.id });
    expect(entry.state).toMatchObject({ pending: null, cleanupWarning: true, receipt: { projectId: receipt.project.id } });
    await entry.submit(file(), '第二版', () => true, vi.fn()); expect(request).toHaveBeenCalledOnce(); expect(readArchiveImportIntent(scope)).not.toBeNull();
  });

  it('drops a stale scope response without clearing that scope or another scope pending record', async () => {
    const ack = deferred<unknown>(), request = vi.spyOn(api, 'request').mockImplementationOnce(() => ack.promise);
    const entry = new ProjectArchiveImportEntry(scope); entry.restore(); let epoch = 1; const changed = vi.fn();
    const first = entry.submit(file(), '第一版', () => epoch === 1, changed), original = readArchiveImportIntent(scope);
    const otherScope = 'user-2:workspace-2', other = createArchiveImportIntent(file(), '另一个工作室'); rememberArchiveImportIntent(otherScope, other);
    changed.mockClear(); epoch = 2; ack.resolve(receipt);
    await expect(first).resolves.toBeNull(); expect(changed).not.toHaveBeenCalled(); expect(readArchiveImportIntent(scope)).toEqual(original); expect(readArchiveImportIntent(otherScope)).toEqual(other); expect(request).toHaveBeenCalledOnce();
  });
});

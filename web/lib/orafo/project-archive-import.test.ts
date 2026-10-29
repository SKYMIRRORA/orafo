import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, OrafoApiError } from './http';
import { ids } from './fixtures';
import { createArchiveImportIntent, forgetArchiveImportIntent, importProjectArchive, isDefinitiveArchiveImportRefusal, readArchiveImportIntent, readArchiveImportOperationById, rememberArchiveImportIntent } from './project-archive-import';

const file = () => new File(['archive fixture bytes'], '粗剪.zip', { type: 'application/zip' });
function storage() {
  const data = new Map<string, string>();
  const local = { getItem: vi.fn((key: string) => data.get(key) ?? null), setItem: vi.fn((key: string, value: string) => { data.set(key, value); }), removeItem: vi.fn((key: string) => { data.delete(key); }) };
  vi.stubGlobal('sessionStorage', local);
  return { data, local };
}
describe('editable project ZIP import', () => {
  afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); });
  it('sends the original archive and name under a stable operation key, with no model or command call', async () => {
    const archive = file(), intent = createArchiveImportIntent(archive, '  回开的粗剪  ');
    const request = vi.spyOn(api, 'request').mockResolvedValue({ project: { id: ids.project, branchId: ids.branch }, replayed: false });
    await expect(importProjectArchive(archive, intent)).resolves.toEqual({ projectId: ids.project, branchId: ids.branch, replayed: false });
    expect(request).toHaveBeenCalledOnce();
    const [method, path, body, headers] = request.mock.calls[0];
    expect([method, path]).toEqual(['POST', '/projects/import']);
    const uploaded = (body as FormData).get('file') as File;
    expect(uploaded.name).toBe(archive.name);
    expect(await uploaded.arrayBuffer()).toEqual(await archive.arrayBuffer());
    expect((body as FormData).get('name')).toBe('回开的粗剪');
    expect(headers).toEqual({ 'Idempotency-Key': intent.operationId });
  });
  it('retains only scoped metadata and refuses to replace another pending operation', () => {
    const { data } = storage(), intent = createArchiveImportIntent(file(), '粗剪');
    expect(readArchiveImportIntent('workspace:user')).toBeNull();
    rememberArchiveImportIntent('workspace:user', intent);
    expect(readArchiveImportIntent('workspace:user')).toEqual(intent);
    expect(readArchiveImportIntent('other:user')).toBeNull();
    expect([...data.values()].join('')).not.toContain('archive fixture bytes');
    expect(() => rememberArchiveImportIntent('workspace:user', { ...intent, operationId: crypto.randomUUID() })).toThrow('没有开始新的导入');
    forgetArchiveImportIntent('workspace:user', { ...intent, operationId: crypto.randomUUID() });
    expect(readArchiveImportIntent('workspace:user')).toEqual(intent);
    forgetArchiveImportIntent('workspace:user', intent);
    expect(readArchiveImportIntent('workspace:user')).toBeNull();
  });
  it('preserves a corrupt or unwritable pending record instead of silently making a fresh identity', () => {
    const { data, local } = storage();
    data.set('orafo.project-archive-import.v1:scope', '{bad json');
    expect(() => readArchiveImportIntent('scope')).toThrow('没有开始新的导入');
    expect(data.get('orafo.project-archive-import.v1:scope')).toBe('{bad json');
    local.setItem.mockImplementation(() => { throw new Error('storage denied'); });
    expect(() => rememberArchiveImportIntent('new-scope', createArchiveImportIntent(file(), '粗剪'))).toThrow('没有开始新的导入');
  });
  it('does not dispatch a different file under an unresolved import identity', async () => {
    const request = vi.spyOn(api, 'request'), archive = file(), intent = createArchiveImportIntent(archive, '粗剪');
    await expect(importProjectArchive(new File(['different'], '其他.zip'), intent)).rejects.toThrow('原来同名、同大小');
    expect(request).not.toHaveBeenCalled();
  });
  it('treats malformed success as unknown and allows only the caller to explicitly replay the same key', async () => {
    const archive = file(), intent = createArchiveImportIntent(archive, '粗剪');
    const request = vi.spyOn(api, 'request').mockResolvedValueOnce({ project: { id: 'wrong' }, replayed: false }).mockResolvedValueOnce({ project: { id: ids.project, branchId: ids.branch }, replayed: true });
    await expect(importProjectArchive(archive, intent)).rejects.toThrow('同一次导入');
    expect(request).toHaveBeenCalledOnce();
    await expect(importProjectArchive(archive, intent)).resolves.toMatchObject({ replayed: true });
    expect(request.mock.calls[1][3]).toEqual(request.mock.calls[0][3]);
  });
  it('rejects unsupported files and distinguishes a current refusal from an unknown response', () => {
    for (const archive of [new File(['{}'], '草稿.json'), new File([], '空包.zip')]) expect(() => createArchiveImportIntent(archive, '导入')).toThrow('完整工程 ZIP');
    expect(() => createArchiveImportIntent(file(), ' '.repeat(2))).toThrow('1–80');
    for (const status of [400, 401, 403, 409, 422]) expect(isDefinitiveArchiveImportRefusal(new OrafoApiError(status, { code: 'refused', message: '拒绝' }))).toBe(true);
    for (const status of [0, 408, 500]) expect(isDefinitiveArchiveImportRefusal(new OrafoApiError(status, { code: 'unknown', message: '未知' }))).toBe(false);
  });

  it('reads the original import operation from a storage row with GET only and never fabricates file metadata', async () => {
    const operationId = ids.project, name = '原工程';
    const request = vi.spyOn(api, 'request').mockResolvedValue({ operationId, name, state: 'awaiting_reconciliation', reservedBytes: 2048, projectId: null, branchId: null });
    await expect(readArchiveImportOperationById(operationId, name)).resolves.toMatchObject({ operationId, name, state: 'awaiting_reconciliation', reservedBytes: 2048 });
    expect(request).toHaveBeenCalledOnce();
    expect(request.mock.calls[0][0]).toBe('GET');
    expect(request.mock.calls[0][1]).toBe(`/projects/import-operations/${operationId}`);
  });

  it('refuses a mismatched or malformed import receipt and a committed row without a project', async () => {
    const operationId = ids.project;
    const request = vi.spyOn(api, 'request').mockResolvedValueOnce({ operationId, name: '别人', state: 'reserved', reservedBytes: 0 }).mockResolvedValueOnce({ operationId, name: '原工程', state: 'committed', reservedBytes: 0 });
    await expect(readArchiveImportOperationById(operationId, '原工程')).rejects.toThrow('无法核对');
    await expect(readArchiveImportOperationById(operationId, '原工程')).rejects.toThrow('无法核对');
    expect(request).toHaveBeenCalledTimes(2);
  });
});

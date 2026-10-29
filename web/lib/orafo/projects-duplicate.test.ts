import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from './http';
import { activateSessionScope, clearSessionScope } from './session-scope';
import { duplicateProjectRemote } from './projects';
import type { Session } from './types';

const session: Session = { role: 'owner', user: { id: '11111111-1111-4111-8111-111111111111', name: '本人', role: 'owner' }, workspace: { id: '22222222-2222-4222-8222-222222222222', name: '当前工作室', role: 'owner' }, csrfToken: 'fixture' };
beforeEach(() => activateSessionScope(session));
afterEach(() => { clearSessionScope(); vi.restoreAllMocks(); });

describe('duplicateProjectRemote', () => {
  it('reuses the caller operationId as the import idempotency key', async () => {
    const archive = new Blob(['archive'], { type: 'application/zip' });
    const get = vi.spyOn(api, 'requestBlob').mockResolvedValue(archive);
    const post = vi.spyOn(api, 'request').mockResolvedValue({ project: { id: 'copy-id' }, idMap: {} });
    const result = await duplicateProjectRemote('source-id', '副本', 'fixed-op');
    expect(result.id).toBe('copy-id');
    expect(get.mock.calls[0][1]).toBe('/projects/source-id/export?format=zip');
    expect(post.mock.calls[0][0]).toBe('POST');
    expect(post.mock.calls[0][1]).toBe('/projects/import');
    expect((post.mock.calls[0][3] as Record<string, string>)?.['Idempotency-Key']).toBe('fixed-op');
    expect(((post.mock.calls[0][2] as FormData).get('name'))).toBe('副本');
  });

  it('generates a fresh key per attempt when the caller provides none', async () => {
    vi.spyOn(api, 'requestBlob').mockResolvedValue(new Blob(['archive'], { type: 'application/zip' }));
    const post = vi.spyOn(api, 'request').mockResolvedValue({ project: { id: 'copy-id' }, idMap: {} });
    await duplicateProjectRemote('source-id', '副本');
    await duplicateProjectRemote('source-id', '副本');
    const first = (post.mock.calls[0][3] as Record<string, string>)?.['Idempotency-Key'];
    const second = (post.mock.calls[1][3] as Record<string, string>)?.['Idempotency-Key'];
    expect(first).toMatch(/^[0-9a-f-]{36}$/);
    expect(second).toMatch(/^[0-9a-f-]{36}$/);
    expect(second).not.toBe(first);
  });

  it('rejects a response without a new project id', async () => {
    vi.spyOn(api, 'requestBlob').mockResolvedValue(new Blob(['archive'], { type: 'application/zip' }));
    vi.spyOn(api, 'request').mockResolvedValue({ idMap: {} });
    await expect(duplicateProjectRemote('source-id', '副本', 'op')).rejects.toThrow('复制完成但没有拿到新项目编号');
  });
});

import { describe, expect, it, vi } from 'vitest';
import { OrafoApiError, type Http } from '../http';
import { CommunityMutationQueue, communityError, createCommunityClient, queryString, type CommunityClient } from './client';
import type { CommunityMutation } from './types';
import { activateSessionScope } from '../session-scope';

const storage = () => { const data = new Map<string, string>(); return { getItem: (key: string) => data.get(key) ?? null, setItem: (key: string, value: string) => { data.set(key, value); }, removeItem: (key: string) => { data.delete(key); } }; };
function fixture() {
  const request = vi.fn(async (_method: string, _path: string, body?: unknown) => ({ mutationId: (body as { clientMutationId: string }).clientMutationId, objectId: 'post', revision: 1 }));
  const receipt = vi.fn<(_id: string) => Promise<CommunityMutation>>();
  const client = { request, receipt, journalScope: () => ({ authorityId: 'test-authority', dataEpoch: '1', actorId: 'a' }) } as unknown as CommunityClient;
  return { request, receipt, client };
}

describe('community client identity and receipt recovery', () => {
  it('encodes filters and omits empty values without losing zero', () => {
    expect(queryString({ q: '雨夜 & 城市', topic: '', limit: 0, cursor: undefined })).toBe('?q=%E9%9B%A8%E5%A4%9C+%26+%E5%9F%8E%E5%B8%82&limit=0');
  });
  it('uses an account-specific CSRF client and the community API prefix', async () => {
    const transport = { setCsrf: vi.fn(), request: vi.fn(async () => ({ items: [] })) } as unknown as Http;
    const session = { user: { id: 'a', name: 'A', role: 'owner' as const }, workspace: { id: 'w', name: 'W', role: 'owner' as const }, role: 'owner' as const, csrfToken: 'account-a' };
    activateSessionScope(session);
    const client = createCommunityClient(session, transport);
    await client.profile('name/with space');
    expect(transport.setCsrf).toHaveBeenCalledWith('account-a');
    expect(transport.request).toHaveBeenCalledWith('GET', '/community/profiles/name%2Fwith%20space');
  });
  it('never retries an ambiguous write automatically and freezes its object', async () => {
    const f = fixture(); f.request.mockRejectedValueOnce(new OrafoApiError(0, { code: 'network', message: 'offline' }));
    const queue = new CommunityMutationQueue(f.client, 'a', storage());
    await expect(queue.run('like:p', 'PUT', '/posts/p/like', { expectedStateRevision: 0 })).rejects.toThrow();
    expect(f.request).toHaveBeenCalledTimes(1); expect(queue.snapshot()[0].phase).toBe('unknown');
    await expect(queue.run('like:p', 'DELETE', '/posts/p/like', { expectedStateRevision: 0 })).rejects.toThrow('community_mutation_pending');
    expect(() => queue.retry(queue.snapshot()[0].id)).toThrow('community_retry_not_ready');
    expect(f.request).toHaveBeenCalledTimes(1);
  });
  it('retries only after a missing receipt and preserves the original ID and request bytes', async () => {
    const f = fixture(); f.request.mockRejectedValueOnce(new OrafoApiError(504, { code: 'gateway', message: 'unknown' }));
    const queue = new CommunityMutationQueue(f.client, 'a', storage()); const folderIds = ['one'];
    await queue.run('folders:p', 'PUT', '/me/bookmarks/p/folders', { folderIds, assignmentRevision: 1 }).catch(() => undefined);
    const pending = queue.snapshot()[0]; folderIds.push('changed-later');
    f.receipt.mockRejectedValueOnce(new OrafoApiError(404, { code: 'not_found', message: 'missing' }));
    expect(await queue.check(pending.id)).toBeNull(); expect(queue.snapshot()[0].phase).toBe('missing');
    await queue.retry(pending.id);
    expect(f.request.mock.calls[0][2]).toEqual(f.request.mock.calls[1][2]);
    expect((f.request.mock.calls[1][2] as { folderIds: string[] }).folderIds).toEqual(['one']); expect(queue.snapshot()).toEqual([]);
  });
  it('clears a confirmed rejection without marking it unknown or replaying it', async () => {
    const f = fixture(); f.request.mockRejectedValueOnce(new OrafoApiError(409, { code: 'revision_conflict', message: 'conflict' }));
    const queue = new CommunityMutationQueue(f.client, 'a', storage()); await queue.run('p', 'PUT', '/posts/p/like', { expectedStateRevision: 0 }).catch(() => undefined);
    expect(queue.snapshot()).toEqual([]); expect(f.request).toHaveBeenCalledTimes(1);
  });
  it('restores unresolved operations only within their original account namespace', async () => {
    const f = fixture(); const journal = storage(); f.request.mockRejectedValueOnce(new Error('lost response'));
    const original = new CommunityMutationQueue(f.client, 'a', journal); await original.run('comment:p', 'POST', '/posts/p/comments', { body: '私人的草稿' }).catch(() => undefined);
    expect(new CommunityMutationQueue(f.client, 'b', journal).snapshot()).toEqual([]);
    const restored = new CommunityMutationQueue(f.client, 'a', journal); expect(restored.snapshot()[0].phase).toBe('unknown'); expect(restored.snapshot()[0].id).toBe(original.snapshot()[0].id);
  });
  it('treats a mismatching receipt as unknown and never clears the pending operation', async () => {
    const f = fixture(); f.request.mockResolvedValueOnce({ mutationId: 'wrong', objectId: 'post', revision: 1 });
    const queue = new CommunityMutationQueue(f.client, 'a', storage()); await queue.run('p', 'PUT', '/posts/p/like', {}).catch(() => undefined);
    expect(queue.snapshot()[0].phase).toBe('unknown');
    f.receipt.mockResolvedValueOnce({ mutationId: 'also-wrong', objectId: 'post', revision: 1 });
    await expect(queue.check(queue.snapshot()[0].id)).rejects.toThrow(); expect(queue.snapshot()).toHaveLength(1);
  });
  it('does not deliver an old account response after the queue is disposed', async () => {
    const f = fixture(); let finish!: (result: CommunityMutation) => void;
    f.request.mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
    const queue = new CommunityMutationQueue(f.client, 'a', storage()); const request = queue.run('p', 'PUT', '/posts/p/like', {}); const id = queue.snapshot()[0].id;
    queue.dispose(); finish({ mutationId: id, objectId: 'post', revision: 1 });
    await expect(request).rejects.toThrow('community_session_changed'); expect(queue.snapshot()).toHaveLength(1);
  });
  it('recovers the exact confirmed receipt without sending another write', async () => {
    const f = fixture(); f.request.mockRejectedValueOnce(new Error('unknown')); const queue = new CommunityMutationQueue(f.client, 'a', storage());
    await queue.run('p', 'POST', '/posts', { title: '作品' }).catch(() => undefined); const id = queue.snapshot()[0].id;
    f.receipt.mockResolvedValueOnce({ mutationId: id, objectId: 'p', revision: 1 });
    expect((await queue.check(id))?.objectId).toBe('p'); expect(queue.snapshot()).toEqual([]); expect(f.request).toHaveBeenCalledTimes(1);
  });
  it('does not expose remote error messages, file paths or credentials', () => {
    expect(communityError(new OrafoApiError(500, { code: 'internal', message: 'C:\\secrets token=secret' }))).not.toContain('secret');
    expect(communityError(new OrafoApiError(409, { code: 'conflict', message: 'private object' }))).toContain('重新读取');
  });
});

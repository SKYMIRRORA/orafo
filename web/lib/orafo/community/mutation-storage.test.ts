import { describe, expect, it, vi } from 'vitest';
import { CommunityMutationQueue, type CommunityClient, type MutationStorage } from './client';
import { OrafoApiError } from '../http';

const client = () => ({ request: vi.fn(async (_method: string, _path: string, body: { clientMutationId: string }) => ({ mutationId: body.clientMutationId, objectId: 'post', revision: 1 })), receipt: vi.fn(), journalScope: () => ({ authorityId: 'test-authority', dataEpoch: '1', actorId: 'account' }) }) as unknown as CommunityClient;
describe('community write identity admission', () => {
 it.each(['unavailable', 'quota', 'readback'] as const)('does not send when durable operation storage is %s', async failure => {
  const http = client();
  const storage: MutationStorage | undefined = failure === 'unavailable' ? undefined : { setItem() { if (failure === 'quota') throw new Error('quota'); }, getItem: () => null, removeItem() {} };
  const queue = new CommunityMutationQueue(http, 'account', storage);
  if (failure === 'unavailable') expect(queue.notice).toContain('原操作记录');
  await expect(queue.run('profile', 'PUT', '/me/profile', { displayName: '原输入必须保留' })).rejects.toMatchObject({ code: 'community_operation_not_stored' });
  expect(http.request).not.toHaveBeenCalled(); expect(queue.snapshot()).toEqual([]);
 });
 it('does not upload original file bytes when the operation identity cannot be stored', async () => {
  const http = client(), file = new File(['own test media'], 'own.png', { type: 'image/png' });
  const queue = new CommunityMutationQueue(http, 'account', { getItem: () => null, setItem() { throw new Error('quota'); }, removeItem() {} });
  await expect(queue.upload('media', file)).rejects.toMatchObject({ code: 'community_operation_not_stored' });
  expect(http.request).not.toHaveBeenCalled(); expect(queue.snapshot()).toEqual([]); expect(await file.text()).toBe('own test media');
 });
 it('does not retry an unresolved operation after its identity storage becomes unavailable', async () => {
  const values = new Map<string, string>(); let writable = true;
  const storage: MutationStorage = { setItem: (key, value) => { if (!writable) throw new Error('quota'); values.set(key, value); }, getItem: key => values.get(key) ?? null, removeItem: key => { values.delete(key); } };
  const http = client(); vi.mocked(http.request).mockRejectedValueOnce(new Error('ACK lost'));
  const queue = new CommunityMutationQueue(http, 'account', storage);
  await queue.run('profile', 'PUT', '/me/profile', { displayName: '原输入必须保留' }).catch(() => undefined);
  const original = queue.snapshot()[0];
  vi.mocked(http.receipt).mockRejectedValueOnce(new OrafoApiError(404, { code: 'not_found', message: 'missing' }));
  await queue.check(original.id); writable = false;
  await expect(queue.retry(original.id)).rejects.toMatchObject({ code: 'community_operation_not_stored' });
  expect(http.request).toHaveBeenCalledTimes(1); expect(queue.snapshot()[0].id).toBe(original.id);
 });
 it.each(['not JSON', '{}', '[{"id":"invalid-original"}]'])('preserves an unreadable original journal and refuses new dispatch: %s', async raw => {
  const http = client(), write = vi.fn();
  const queue = new CommunityMutationQueue(http, 'account', { getItem: () => raw, setItem: write, removeItem() {} });
  await expect(queue.run('profile', 'PUT', '/me/profile', { displayName: '保原要求' })).rejects.toMatchObject({ code: 'community_operation_not_stored' });
  expect(http.request).not.toHaveBeenCalled(); expect(write).not.toHaveBeenCalled();
 });
 it('retains an unresolved original ID when a locally stale account refuses its explicit retry', async () => {
  const values = new Map<string, string>();
  const storage: MutationStorage = { setItem: (key, value) => { values.set(key, value); }, getItem: key => values.get(key) ?? null, removeItem: key => { values.delete(key); } };
  const http = client(); vi.mocked(http.request).mockRejectedValueOnce(new Error('ACK lost'));
  const queue = new CommunityMutationQueue(http, 'account', storage);
  await queue.run('profile', 'PUT', '/me/profile', { displayName: '原内容' }).catch(() => undefined);
  const original = queue.snapshot()[0];
  vi.mocked(http.receipt).mockRejectedValueOnce(new OrafoApiError(404, { code: 'not_found', message: 'missing' })); await queue.check(original.id);
  vi.mocked(http.request).mockRejectedValueOnce(new OrafoApiError(401, { code: 'auth_scope_changed', message: 'local account changed before send' }));
  await expect(queue.retry(original.id)).rejects.toMatchObject({ code: 'auth_scope_changed' });
  expect(queue.snapshot()[0]?.id).toBe(original.id); expect(queue.snapshot()[0]?.phase).toBe('unknown');
  expect(new CommunityMutationQueue(http, 'account', storage).snapshot()[0]?.id).toBe(original.id);
 });
});

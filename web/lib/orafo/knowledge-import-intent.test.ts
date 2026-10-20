import { describe, expect, it } from 'vitest';
import { createKnowledgeImportIntents, type KnowledgeIntentStorage } from './knowledge-import-intent';
import { createKnowledgeClient, type MemeImport } from './knowledge';
import { createHttp } from './http';

const content: MemeImport = { id: '33001940-76bd-4ac2-a2f2-62adfe5f2273', title: '一条待核对的灵感', summary: '人物把一句客套话当真。', observedAt: '2026-10-17T10:00:00Z', expiresAt: '2026-10-24T10:00:00Z', tags: ['职场'], mechanism: '说场面话的人遇到按字面执行的人。', characters: ['新人'], uses: ['任务执行过头，让说话的人承担后果。'], pitfalls: ['给人物真实动机。'], sources: [{ title: '原始出处', url: 'https://example.com/source' }] };
function memoryStorage() {
 const values = new Map<string, string>();
 const storage: KnowledgeIntentStorage = { getItem: key => values.get(key) ?? null, setItem: (key, value) => { values.set(key, value); }, removeItem: key => { values.delete(key); } };
 return { values, storage };
}

describe('durable knowledge import intent', () => {
 it('restores the original request after a page reload and clears it only after confirmation', () => {
  const { storage } = memoryStorage();
  const beforeReload = createKnowledgeImportIntents('workspace:owner-a', storage);
  expect(beforeReload.save(content)).toBe(true);
  const afterReload = createKnowledgeImportIntents('workspace:owner-a', storage);
  expect(afterReload.read()).toEqual(content);
  afterReload.clear('another-id');
  expect(afterReload.read()).toEqual(content);
  afterReload.clear(content.id);
  expect(afterReload.read()).toBeNull();
 });
 it('does not restore a previous owner or workspace, including a copied payload under the wrong key', () => {
  const { storage, values } = memoryStorage();
  createKnowledgeImportIntents('workspace:owner-a', storage).save(content);
  expect(createKnowledgeImportIntents('workspace:owner-b', storage).read()).toBeNull();
  expect(createKnowledgeImportIntents('other:owner-a', storage).read()).toBeNull();
  const raw = [...values.values()][0];
  values.set('orafo.knowledge.import.v1:workspace%3Aowner-b', raw);
  expect(createKnowledgeImportIntents('workspace:owner-b', storage).read()).toBeNull();
  expect(createKnowledgeImportIntents('workspace:owner-a', storage).read()).toEqual(content);
 });
 it('discards corrupt, unexpected or invalid data instead of turning it into a request', () => {
  const { storage, values } = memoryStorage();
  const key = 'orafo.knowledge.import.v1:workspace%3Aowner-a';
  const store = createKnowledgeImportIntents('workspace:owner-a', storage);
  for (const value of ['{invalid', JSON.stringify({ version: 9, namespace: 'workspace:owner-a', content }), JSON.stringify({ version: 1, namespace: 'workspace:owner-a', content: { ...content, sources: [{ title: 'bad', url: 'javascript:alert(1)' }] } }), JSON.stringify({ version: 1, namespace: 'workspace:owner-a', content: { ...content, token: 'unexpected' } })]) {
   values.set(key, value);
   expect(store.read()).toBeNull();
   expect(values.has(key)).toBe(false);
  }
 });
 it('reports a storage failure before the caller can send an unrecorded request', () => {
  const failing: KnowledgeIntentStorage = { getItem: () => null, setItem: () => { throw Error('quota'); }, removeItem: () => {} };
  expect(createKnowledgeImportIntents('workspace:owner-a', failing).save(content)).toBe(false);
  expect(createKnowledgeImportIntents('workspace:owner-a', null).save(content)).toBe(false);
 });
 it('retries the same UUID and complete body after an ambiguous network outcome and a reload', async () => {
  const { storage } = memoryStorage();
  const bodies: string[] = [];
  const client = createKnowledgeClient(createHttp({ fetchImpl: async (_input, init) => { bodies.push(String(init?.body)); throw Error('connection lost'); } }));
  const beforeReload = createKnowledgeImportIntents('workspace:owner-a', storage);
  expect(beforeReload.save(content)).toBe(true);
  await expect(client.import(content)).rejects.toThrow();
  const restored = createKnowledgeImportIntents('workspace:owner-a', storage).read()!;
  expect(bodies).toHaveLength(1); // Restoring an intent itself never sends a request.
  await expect(client.import(restored)).rejects.toThrow();
  expect(bodies).toHaveLength(2);
  expect(bodies[1]).toBe(bodies[0]);
  expect(JSON.parse(bodies[1]).id).toBe(content.id);
 });
});

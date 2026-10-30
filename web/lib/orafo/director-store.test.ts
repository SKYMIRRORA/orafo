import { describe, expect, it, vi } from 'vitest';
import { cacheScopeNamespace, type CacheScope } from './cache/scope';
import { createBox, DIRECTOR_BOXES_KEY, removeActors } from './director-stage';
import { decodeDirectorStore, DirectorStore, directorStorageKey, isDirectorBoxes, type DirectorLocks } from './director-store';
import { importDirectorOBJ } from './director-imports';

const scope: CacheScope = { schemaVersion: 1, authorityId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', dataEpoch: '1', workspaceId: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb', actorId: 'cccccccc-cccc-4ccc-8ccc-cccccccccccc', accessEpoch: '1', serverTime: '2026-10-28T00:00:00Z' };
const namespace = cacheScopeNamespace(scope), key = directorStorageKey(scope);
const boxes = () => [createBox('duel', 50)];
const envelope = (value = boxes(), revision = '1') => JSON.stringify({ version: 2, namespace, revision, boxes: value });
const current = () => {};
function memory(initial: [string, string][] = []) {
 const values = new Map(initial);
 return { values, getItem: vi.fn((name: string) => values.get(name) ?? null), setItem: vi.fn((name: string, raw: string) => { values.set(name, raw); }) };
}
function serialLocks() {
 let queue: Promise<unknown> = Promise.resolve();
 const locks: DirectorLocks = { request: (_key, callback) => { const pending = queue.catch(() => {}).then(callback); queue = pending; return pending; } };
 return locks;
}

describe('director scoped local store', () => {
 it('persists geometry and panorama in the original scoped CAS without dropping source fields', async () => {
  const source = boxes(), stage = source[0];
  stage.actors[0].mesh = { ...importDirectorOBJ('v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3', '原模型.obj'), sourceSha256: 'a'.repeat(64) };
  stage.environment = { dataUrl: 'data:image/jpeg;base64,YQ==', name: '原全景', width: 1024, height: 512, yaw: 12.25 };
  const storage = memory(), store = new DirectorStore(scope, storage, serialLocks());
  store.read(current); await store.save(source, current);
  expect(new DirectorStore(scope, storage, serialLocks()).read(current).boxes).toEqual(source);
  expect(decodeDirectorStore(storage.values.get(key)!, namespace).boxes).toEqual(source);
 });
 it('rejects partial geometry and future extension fields without normalizing away the original bytes', () => {
  const stage = boxes()[0], geometry = importDirectorOBJ('v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3', 'mesh.obj');
  for (const mesh of [{ ...geometry, future: '保留' }, { ...geometry, faces: [[0, 1, 99]] }, { ...geometry, vertices: geometry.vertices.map(point => ({ ...point, future: 1 })) }]) {
   const source = [{ ...stage, actors: [{ ...stage.actors[0], mesh }] }];
   const raw = envelope(source as ReturnType<typeof boxes>), storage = memory([[key, raw]]), store = new DirectorStore(scope, storage, serialLocks());
   expect(store.read(current).kind).toBe('blocked'); expect(storage.values.get(key)).toBe(raw); expect(storage.setItem).not.toHaveBeenCalled();
  }
 });
 it('does not write on read and leaves unowned legacy bytes untouched', async () => {
  const legacy = '  {"version":1,"boxes":[],"privateOriginal":"旧稿\r\n全文"}  ';
  const storage = memory([[DIRECTOR_BOXES_KEY, legacy]]), store = new DirectorStore(scope, storage, serialLocks());
  expect(store.read(current)).toEqual({ kind: 'missing', boxes: [], raw: null });
  expect(store.legacyRaw).toBe(legacy); expect(storage.setItem).not.toHaveBeenCalled();
  await store.save(boxes(), current);
  expect(storage.values.get(DIRECTOR_BOXES_KEY)).toBe(legacy);
  expect([...storage.values.keys()]).toEqual([DIRECTOR_BOXES_KEY, key]);
 });

 it('separates actors, workspaces, authorities and data epochs, with access epoch reauthorization in one namespace', async () => {
  const storage = memory(), locks = serialLocks();
  const variants = [scope, { ...scope, actorId: 'dddddddd-dddd-4ddd-8ddd-dddddddddddd' }, { ...scope, workspaceId: 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee' }, { ...scope, authorityId: 'ffffffff-ffff-4fff-8fff-ffffffffffff' }, { ...scope, dataEpoch: '2' }];
  for (const [index, variant] of variants.entries()) {
   const store = new DirectorStore(variant, storage, locks); expect(store.read(current).kind).toBe('missing');
   await store.save([{ ...boxes()[0], name: `片场${index}` }], current);
  }
  expect(storage.values.size).toBe(5);
  const original = new DirectorStore({ ...scope, accessEpoch: '2' }, storage, locks).read(current);
  expect(original.boxes[0].name).toBe('片场0');
 });

 it.each(['{', '', '{"version":3,"namespace":"future","revision":"1","boxes":[]}', '{"version":2,"boxes":[]}'])('blocks unsupported or damaged raw without replacing it: %s', async raw => {
  const storage = memory([[key, raw]]), store = new DirectorStore(scope, storage, serialLocks());
  expect(store.read(current).kind).toBe('blocked'); expect(store.originalRaw).toBe(raw);
  await expect(store.save(boxes(), current)).rejects.toThrow('不能覆盖');
  expect(storage.setItem).not.toHaveBeenCalled(); expect(storage.values.get(key)).toBe(raw);
 });

 it('blocks a whole mixed document, extra fields and duplicate IDs rather than silently normalizing it', () => {
  const stage = boxes()[0];
  const variants: unknown[] = [[stage, { id: 'bad', actors: [] }], [{ ...stage, future: '保留' }], [{ ...stage, actors: [...stage.actors, { ...stage.actors[0] }] }], [stage, stage], [{ ...stage, actors: [{ ...stage.actors[0], position: { ...stage.actors[0].position, future: 1 } }] }]];
  for (const value of variants) {
   const raw = JSON.stringify({ version: 2, namespace, revision: '1', boxes: value });
   const storage = memory([[key, raw]]), store = new DirectorStore(scope, storage, serialLocks());
   expect(store.read(current).kind).toBe('blocked'); expect(storage.setItem).not.toHaveBeenCalled();
  }
 });

 it('round-trips an empty stage and long native names/path without geometry-parser truncation', async () => {
  const base = boxes()[0];
  const stage = { ...removeActors(base, base.actors.map(actor => actor.id)), name: '长片场名'.repeat(20), path: Array.from({ length: 18 }, (_, i) => ({ x: i, y: 0, z: 0 })) };
  expect(isDirectorBoxes([stage])).toBe(true);
  const storage = memory(), store = new DirectorStore(scope, storage, serialLocks()); store.read(current);
  await store.save([stage], current);
  expect(new DirectorStore(scope, storage, serialLocks()).read(current).boxes).toEqual([stage]);
 });

 it('denies persistence when original read throws and never turns failure into an empty saved shelf', async () => {
  const storage = memory([[key, envelope()]]); storage.getItem.mockImplementation(() => { throw new Error('denied'); });
  const store = new DirectorStore(scope, storage, serialLocks());
  expect(store.read(current).kind).toBe('blocked');
  await expect(store.save(boxes(), current)).rejects.toThrow('不能覆盖'); expect(storage.setItem).not.toHaveBeenCalled();
 });

 it('retains the old original and permits an explicit same-scope retry after quota failure', async () => {
  const raw = envelope(), storage = memory([[key, raw]]), store = new DirectorStore(scope, storage, serialLocks()); store.read(current);
  const draft = [{ ...boxes()[0], name: '配额满后仍在本页的新稿' }];
  storage.setItem.mockImplementationOnce(() => { throw new DOMException('quota', 'QuotaExceededError'); });
  await expect(store.save(draft, current)).rejects.toThrow('空间不足');
  expect(storage.values.get(key)).toBe(raw); expect(store.originalRaw).toBe(raw);
  expect(JSON.parse(store.exportCurrent(draft)).boxes).toEqual(draft);
  await expect(store.save(draft, current)).resolves.toBe('saved');
  expect(decodeDirectorStore(storage.values.get(key)!, namespace).boxes).toEqual(draft);
 });

 it('recovers only its exact uncertain write after readback failure, without discarding a later local edit', async () => {
  const storage = memory(), store = new DirectorStore(scope, storage, serialLocks()); store.read(current);
  const get = storage.getItem.getMockImplementation()!;
  storage.setItem.mockImplementationOnce((name, raw) => { storage.values.set(name, raw); storage.getItem.mockImplementationOnce(() => { throw new Error('readback'); }); });
  await expect(store.save(boxes(), current)).rejects.toThrow('回读失败');
  storage.getItem.mockImplementation(get);
  const later = [{ ...boxes()[0], name: '回读失败后继续改的新稿' }];
  await store.save(later, current);
  expect(decodeDirectorStore(storage.values.get(key)!, namespace).boxes).toEqual(later);
 });

 it('will not overwrite another window after an uncertain write or ordinary stale read', async () => {
  const storage = memory(), locks = serialLocks();
  const first = new DirectorStore(scope, storage, locks), second = new DirectorStore(scope, storage, locks);
  first.read(current); second.read(current);
  const a = [{ ...boxes()[0], name: '窗口甲' }], b = [{ ...boxes()[0], name: '窗口乙' }];
  await first.save(a, current);
  await expect(second.save(b, current)).rejects.toThrow('其他窗口');
  expect(decodeDirectorStore(storage.values.get(key)!, namespace).boxes).toEqual(a);
  expect(JSON.parse(second.exportCurrent(b)).boxes).toEqual(b);
 });

 it('uses a native lock and rechecks the captured scope after waiting, including A to B to A retirement', async () => {
  let release!: () => void, entered!: () => void;
  const waiting = new Promise<void>(resolve => { entered = resolve; }), hold = new Promise<void>(resolve => { release = resolve; });
  const locks: DirectorLocks = { request: async (_name, run) => { entered(); await hold; return run(); } };
  const storage = memory(), store = new DirectorStore(scope, storage, locks); store.read(current);
  let generation = 1;
  const captured = generation, assert = () => { if (generation !== captured) throw new Error('retired'); };
  const save = store.save(boxes(), assert); await waiting;
  generation = 3; // Returning to the same IDs does not revive an old session ticket.
  release(); await expect(save).rejects.toThrow('retired'); expect(storage.setItem).not.toHaveBeenCalled();
 });

 it('coalesces local edits waiting for the lock and never lets an older body replace the newer one', async () => {
  let release!: () => void, entered!: () => void;
  const waiting = new Promise<void>(resolve => { entered = resolve; }), hold = new Promise<void>(resolve => { release = resolve; });
  const locks: DirectorLocks = { request: async (_name, run) => { entered(); await hold; return run(); } };
  const storage = memory(), store = new DirectorStore(scope, storage, locks); store.read(current);
  const older = store.save([{ ...boxes()[0], name: '旧输入' }], current); await waiting;
  const newer = store.save([{ ...boxes()[0], name: '最新输入' }], current); release();
  await expect(older).resolves.toBe('superseded'); await expect(newer).resolves.toBe('saved');
  expect(storage.setItem).toHaveBeenCalledTimes(1);
  expect(decodeDirectorStore(storage.values.get(key)!, namespace).boxes[0].name).toBe('最新输入');
 });

 it('fails closed when native locking is unavailable', async () => {
  const storage = memory(), store = new DirectorStore(scope, storage, null); store.read(current);
  await expect(store.save(boxes(), current)).rejects.toThrow('不支持安全保存'); expect(storage.setItem).not.toHaveBeenCalled();
 });
});

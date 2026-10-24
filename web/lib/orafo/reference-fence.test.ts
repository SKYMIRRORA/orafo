import { describe, expect, it } from 'vitest';
import { ids, snapshotFixture } from './fixtures';
import { buildReferenceFence } from './reference-fence';
import type { ProjectReference } from '@/lib/studio';

const sha = 'a'.repeat(64);
function fixture() { const snapshot = snapshotFixture(); snapshot.assets.forEach(asset => { asset.sha256 = sha.toUpperCase(); }); return snapshot; }
describe('exact confirmed image reference versions', () => {
 it('preserves reference order with selected take IDs, revisions and original hashes', () => {
  expect(buildReferenceFence(fixture(), [ids.assetRef, ids.asset], [])).toEqual({ references: [
   { entityId: ids.reference, takeId: ids.takeRef, assetId: ids.assetRef, sourceVersion: { entityRevision: 1, takeRevision: 2, sha256: sha } },
   { entityId: ids.shot1, takeId: ids.take, assetId: ids.asset, sourceVersion: { entityRevision: 4, takeRevision: 2, sha256: sha } },
  ] });
 });
 it('keeps a fixed confirmed binding and clones its original version instead of resolving a newer selection', () => {
  const snapshot = fixture(), confirmed: ProjectReference = { entityId: ids.reference, takeId: ids.takeRef, assetId: ids.assetRef, url: '/original', sourceVersion: { entityRevision: 1, takeRevision: 2, sha256: sha, bindingId: 'binding', bindingRevision: 7 } };
  snapshot.entities.find(row => row.id === ids.reference)!.revision = 99;
  snapshot.takes.find(row => row.id === ids.takeRef)!.selected = false;
  const result = buildReferenceFence(snapshot, [ids.assetRef], [confirmed]);
  expect(result.references[0]).toEqual({ entityId: ids.reference, takeId: ids.takeRef, assetId: ids.assetRef, sourceVersion: confirmed.sourceVersion });
  confirmed.sourceVersion!.bindingRevision = 8; expect(result.references[0].sourceVersion.bindingRevision).toBe(7);
 });
 it.each([['duplicate', [ids.assetRef, ids.assetRef]], ['fourth', [ids.assetRef, ids.asset, ids.assetNew, ids.assetOld]]])('rejects %s references without dropping or reordering them', (_case, references) => {
  expect(() => buildReferenceFence(fixture(), references, [])).toThrow('超过3张或存在重复');
 });
 it.each(['missing hash', 'invalid hash', 'unselected', 'rejected', 'not image', 'missing entity'] as const)('rejects %s instead of silently using another source', change => {
  const snapshot = fixture(), asset = snapshot.assets.find(row => row.id === ids.assetRef)!, take = snapshot.takes.find(row => row.id === ids.takeRef)!;
  if (change === 'missing hash') delete asset.sha256;
  if (change === 'invalid hash') asset.sha256 = 'short';
  if (change === 'unselected') take.selected = false;
  if (change === 'rejected') take.status = 'rejected';
  if (change === 'not image') asset.mimeType = 'video/mp4';
  if (change === 'missing entity') snapshot.entities = snapshot.entities.filter(row => row.id !== ids.reference);
  expect(() => buildReferenceFence(snapshot, [ids.assetRef], [])).toThrow('已不再是可核对');
 });
 it('requires the confirmed version to carry a valid original hash', () => {
  const confirmed: ProjectReference = { entityId: ids.reference, takeId: ids.takeRef, assetId: ids.assetRef, url: '/original' };
  expect(() => buildReferenceFence(fixture(), [ids.assetRef], [confirmed])).toThrow('原件版本');
 });
});

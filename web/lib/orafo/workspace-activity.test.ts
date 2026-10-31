import { describe, expect, it } from 'vitest';
import { snapshotFixture, ids } from './fixtures';
import { collectWorkspaceActivity, type ActivitySnapshot } from './workspace-activity';
import type { RunRow } from './runtime';

const run = (extra: Partial<RunRow> = {}): RunRow => ({ id: 'r1', state: 'succeeded', planRevision: 1, modality: 'image', goal: 'internal prompt', scope: { projectId: ids.project }, createdAt: '2026-10-16T01:00:00Z', updatedAt: '2026-10-16T01:01:00Z', ...extra });
describe('actual project activity', () => {
 it('resolves command rows to actual objects and preserves undo state', () => {
  const snapshot: ActivitySnapshot = { ...snapshotFixture(), history: [{ commandId: 'c1', type: 'entity.update', createdAt: '2026-10-16T00:59:00Z', undoneBy: 'c2', changes: [{ resourceType: 'entities', resourceId: ids.char1 }] }] };
  const result = collectWorkspaceActivity(snapshot, []);
  expect(result[0]).toMatchObject({ title: '修改内容', state: 'undone', targets: [{ id: ids.char1, title: '老人', located: true }] });
 });
 it('rejects foreign projects and branches and does not invent a result asset', () => {
  const result = collectWorkspaceActivity(snapshotFixture(), [run({ scope: { projectId: 'foreign' } }), run({ scope: { projectId: ids.project, branchId: 'foreign' } }), run({ state: 'waiting_external', result: { artifactRefs: ['asset:unknown'] } })]);
  expect(result).toHaveLength(1);
  expect(result[0]).toMatchObject({ state: 'waiting_external', artifacts: [] });
  expect(JSON.stringify(result)).not.toContain('internal prompt');
 });
 it('resolves exact take artifacts and deduplicates repeated references', () => {
  const result = collectWorkspaceActivity(snapshotFixture(), [run({ scope: { projectId: ids.project, objectIds: [ids.shot1, ids.shot1] }, result: { artifactRefs: [`take:${ids.take}`, `asset:${ids.asset}`] } })]);
  expect(result[0].artifacts).toHaveLength(1);
  expect(result[0].artifacts[0]).toMatchObject({ assetId: ids.asset, media: 'image' });
  expect(result[0].targets).toHaveLength(1);
 });
 it('retains deleted targets as nonlocatable and exposes bounded history honestly', () => {
  const result = collectWorkspaceActivity(snapshotFixture(), [run({ scope: { projectId: ids.project, objectIds: ['removed'] } })]);
  expect(result[0].targets[0]).toMatchObject({ title: '原节点已移除', located: false });
  expect(collectWorkspaceActivity({ ...snapshotFixture(), history: Array.from({ length: 65 }, (_, i) => ({ commandId: String(i), type: 'entity.update', createdAt: '' })) }, [])).toHaveLength(50);
 });
});

it('A22-N05: missing createdAt stays undefined (not 0 / Date.now stand-in)', () => {
  const result = collectWorkspaceActivity({
    ...snapshotFixture(),
    history: [{ commandId: 'c-missing', type: 'entity.update', createdAt: '' }],
  }, []);
  expect(result).toHaveLength(1);
  expect(result[0].time).toBeUndefined();
  expect(result[0].updated).toBeUndefined();
});

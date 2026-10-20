import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createCommand, freezeScope, createSelection, toggleSelection, clearSelection, canvasToScreen, screenToCanvas, zoomAt, inspectChanges, ProjectionStore, projectBoard, interactionReducer, idleInteraction, inspectTake, CommandQueue, SpatialIndex } from '../src/index.ts';
import type { CreativeEntity, ProjectSnapshot, PendingOperation } from '../src/index.ts';

const entity: CreativeEntity = { id: 'e1', workspaceId: 'w', projectId: 'p', branchId: 'b', type: 'image', title: 'Original', content: '', properties: {}, revision: 1, createdAt: '', updatedAt: '' };
const snapshot = (): ProjectSnapshot => ({ project: { id: 'p', workspaceId: 'w', branchId: 'b', boardId: 'board', timelineId: 'timeline', name: 'Project', kind: 'visual', description: '', status: 'active', revision: 1, createdAt: '', updatedAt: '' }, brief: null, entities: [structuredClone(entity)], boardItems: [{ id: 'placement1', boardId: 'board', entityId: 'e1', x: 0, y: 0, width: 200, height: 100, zIndex: 0, revision: 1 }, { id: 'placement2', boardId: 'board', entityId: 'e1', x: 500, y: 0, width: 200, height: 100, zIndex: 1, revision: 1 }], relations: [], assets: [], takes: [], clips: [], captions: [] });

test('CV01: moving one projection changes no entity or other placement', () => {
  const store = new ProjectionStore(snapshot()); let notified = 0; let unrelated = 0;
  store.subscribe(() => notified++, 'placement1'); store.subscribe(() => unrelated++, 'placement2');
  const event = { id: 'event1', commandId: 'move1', projectId: 'p', type: 'board.moved', revision: 2, payload: { boardItems: [{ ...snapshot().boardItems[0]!, x: 90, revision: 2 }] } };
  assert.equal(store.apply(event), 'applied'); assert.equal(store.apply(event), 'duplicate');
  assert.equal(store.getSnapshot().boardItems[0]!.x, 90); assert.equal(store.getSnapshot().boardItems[1]!.x, 500);
  assert.deepEqual(store.getSnapshot().entities[0], entity); assert.equal(notified, 1); assert.equal(unrelated, 0);
  assert.equal(projectBoard(store.getSnapshot()).length, 2);
});
test('C02/CV02: submission freezes identity/version independently of later selection', () => {
  const context = { projectId: 'p', branchId: 'b', surface: 'canvas' as const, entityId: 'e1' };
  const selected = createSelection('canvas', ['e1']); const frozen = freezeScope(context, selected.ids, [entity], ['clip2']);
  const next = toggleSelection(selected, 'e2'); context.entityId = 'e2';
  assert.deepEqual(clearSelection(next).ids, []); assert.deepEqual(frozen.entityIds, ['e1']); assert.equal(frozen.context.entityId, 'e1');
  assert.equal(frozen.expectedRevisions.e1, 1); assert.ok(Object.isFrozen(frozen.context));
  assert.throws(() => freezeScope({ ...context, projectId: 'other' }, ['e1'], [entity]));
});
test('Camera anchor is invariant across zoom and coordinate roundtrip', () => {
  const camera = { x: 105, y: -30, zoom: 0.7 }; const anchor = { x: 417, y: 381, space: 'screen' as const };
  const world = screenToCanvas(anchor, camera); const roundtrip = canvasToScreen(world, camera);
  assert.ok(Math.abs(roundtrip.x - anchor.x) < 1e-10);
  assert.deepEqual(screenToCanvas(anchor, zoomAt(camera, anchor, 1.4)), world);
});
test('V04: conditional undo preserves independently arrived candidates and reports overlapping edit', () => {
  const changes = [{ objectId: 'placement1', path: ['x'], before: 0, after: 90 }];
  const current = { placement1: { x: 90 }, result: { takeId: 'new-arrival' } };
  assert.deepEqual(inspectChanges(changes, current, 'undo').safe[0], { ...changes[0], before: 90, after: 0 });
  assert.equal(current.result.takeId, 'new-arrival');
  assert.equal(inspectChanges(changes, { placement1: { x: 120 } }, 'undo').conflicts.length, 1);
});
test('CV15: pointer cancellation and IME preserve editor ownership', () => {
  let state = interactionReducer(idleInteraction(), { type: 'begin', mode: 'dragging', pointerId: 2, point: { x: 0, y: 0, space: 'screen' } });
  state = interactionReducer(state, { type: 'move', pointerId: 2, point: { x: 2, y: 0, space: 'screen' } }); assert.equal(state.moved, false);
  state = interactionReducer(state, { type: 'pointercancel' }); assert.equal(state.mode, 'idle'); assert.equal(state.cancelled, true);
  const composing = interactionReducer(idleInteraction(), { type: 'composition', active: true }); assert.equal(interactionReducer(composing, { type: 'begin', mode: 'panning' }).mode, 'idle');
});
test('Pixel selection does not migrate to an unrelated Take', () => {
  const next = inspectTake({ projectId: 'p', branchId: 'b', surface: 'image', takeId: 'b', draftRef: 'draft-b', localSelection: { kind: 'region', sourceTakeId: 'b', sourceRevision: 1, coordinateSpace: 'source-pixels', rect: { x: 0, y: 0, width: 10, height: 10 } } }, 'c', 2);
  assert.equal(next.localSelection, undefined); assert.equal(next.draftRef, 'draft-b');
});
test('C07: restored command retry keeps id and halts at a version conflict', async () => {
  let disk: PendingOperation[] = []; const storage = { async load() { return structuredClone(disk); }, async save(ops: readonly PendingOperation[]) { disk = structuredClone([...ops]); } };
  const queue = new CommandQueue(storage); const command = createCommand({ project: snapshot().project, actor: { kind: 'user', id: 'u' }, scope: { entityIds: ['e1'] }, type: 'entity.update', payload: { id: 'e1', title: 'Edited' }, expectedRevisions: { e1: 1 }, commandId: 'stable-op' });
  await queue.enqueue(command); await queue.enqueue(command); assert.equal(disk.length, 1);
  const restored = new CommandQueue(storage); await restored.restore(); let sent = '';
  await restored.flush(async value => { sent = value.commandId; return 'conflict'; });
  assert.equal(sent, 'stable-op'); assert.equal(disk[0]!.status, 'conflict');
});
test('Spatial index moves placements without retaining stale cells', () => {
  const index = new SpatialIndex(100); index.upsert({ id: 'one', x: 0, y: 0, width: 40, height: 40 });
  index.upsert({ id: 'one', x: 500, y: 500, width: 40, height: 40 });
  assert.equal(index.query({ x: 0, y: 0, width: 100, height: 100 }).length, 0);
  assert.equal(index.query({ x: 450, y: 450, width: 200, height: 200 }).length, 1);
});
test('Late replay cannot resurrect a placement deleted by a newer event', () => {
  const store = new ProjectionStore(snapshot());
  store.apply({ id: 'delete', commandId: 'delete', projectId: 'p', type: 'board.deleted', revision: 10, payload: { deletedBoardItemIds: ['placement1'] } });
  store.apply({ id: 'late', commandId: 'late', projectId: 'p', type: 'board.moved', revision: 9, payload: { boardItems: [{ ...snapshot().boardItems[0]!, revision: 2 }] } });
  assert.equal(store.getSnapshot().boardItems.some(item => item.id === 'placement1'), false);
});

import { expect, it } from 'vitest';
import { addActor, createBox, groupActors } from './director-stage';
import { deleteDirectorActors, deleteDirectorStage, restoreDirectorDeletion } from './director-undo';

it('restores one removed stage without rewinding later edits or a newly created stage', () => {
 const first = createBox('duel', 5), second = createBox('line', 6), later = createBox('blank', 7);
 const deleted = deleteDirectorStage([first, second], first.id, 'scope-a');
 const current = [{ ...second, name: '删除后改的名字' }, later];
 const restored = restoreDirectorDeletion(current, deleted.deletion!, 'scope-a');
 expect(restored).toEqual([first, current[0], later]); expect(deleted.boxes).toEqual([second]);
});

it('restores removed actors and pruned groups while keeping later stage, actor and group edits', () => {
 const initial = createBox('duel', 5), people = initial.actors.filter(actor => actor.kind === 'figure');
 const grouped = groupActors(initial, people.map(actor => actor.id));
 const removed = people[0].id, deleted = deleteDirectorActors([grouped], grouped.id, [removed], 'scope-a');
 const current = addActor({ ...deleted.boxes[0], name: '后改片场名', groups: deleted.boxes[0].groups.map(group => ({ ...group, name: '后改组名' })), actors: deleted.boxes[0].actors.map(actor => ({ ...actor, rotationY: 45 })) }, 'box');
 const restored = restoreDirectorDeletion([current], deleted.deletion!, 'scope-a', 10)[0];
 expect(restored.name).toBe(current.name); expect(restored.groups).toEqual(current.groups);
 expect(restored.actors.find(actor => actor.id === removed)).toEqual(grouped.actors.find(actor => actor.id === removed));
 for (const actor of current.actors) expect(restored.actors.find(item => item.id === actor.id)).toEqual(actor);
});

it('preserves an all-deleted group in the one deletion and restores its exact metadata', () => {
 const initial = createBox('duel', 5), people = initial.actors.filter(actor => actor.kind === 'figure');
 const stage = groupActors(initial, people.map(actor => actor.id));
 const deleted = deleteDirectorActors([stage], stage.id, people.map(actor => actor.id), 'scope-a');
 expect(deleted.boxes[0].groups).toEqual([]);
 const restored = restoreDirectorDeletion(deleted.boxes, deleted.deletion!, 'scope-a', stage.updatedAt)[0];
 expect(restored).toEqual(stage);
});

it('retains the last deleted camera even when the live stage becomes intentionally empty', () => {
 const stage = createBox('blank', 5), deleted = deleteDirectorActors([stage], stage.id, stage.actors.map(actor => actor.id), 'scope-a');
 expect(deleted.boxes[0].actors).toEqual([]);
 const restored = restoreDirectorDeletion(deleted.boxes, deleted.deletion!, 'scope-a', 5)[0];
 expect(restored.actors).toEqual(stage.actors); expect(restored.activeCameraId).toBe(stage.activeCameraId);
});

it('rejects foreign scopes, missing parents and ID collisions without mutating the current draft', () => {
 const stage = createBox('duel', 5), deleted = deleteDirectorStage([stage], stage.id, 'scope-a');
 const before = structuredClone(stage);
 expect(() => restoreDirectorDeletion([], deleted.deletion!, 'scope-b')).toThrow('范围已变化');
 expect(() => restoreDirectorDeletion([stage], deleted.deletion!, 'scope-a')).toThrow('编号已存在');
 const actors = deleteDirectorActors([stage], stage.id, [stage.actors[0].id], 'scope-a');
 expect(() => restoreDirectorDeletion([], actors.deletion!, 'scope-a')).toThrow('另一片场');
 expect(() => restoreDirectorDeletion([stage], actors.deletion!, 'scope-a')).toThrow('编号已存在');
 expect(stage).toEqual(before);
});

it('does not replace the previous undo entry when a delete command removed nothing', () => {
 const stage = createBox('blank', 5);
 expect(deleteDirectorActors([stage], stage.id, ['missing'], 'scope-a').deletion).toBeNull();
 expect(deleteDirectorStage([stage], 'missing', 'scope-a').deletion).toBeNull();
});

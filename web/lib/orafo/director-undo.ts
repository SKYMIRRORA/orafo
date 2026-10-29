import { removeActors, type Actor, type Stage, type StageGroup } from './director-stage';

export type DirectorDeletion = { namespace: string; label: string } & (
 | { kind: 'stage'; stage: Stage; index: number }
 | { kind: 'actors'; stageId: string; actors: { actor: Actor; index: number }[]; groups: StageGroup[] }
);
type Deleted = { boxes: Stage[]; deletion: DirectorDeletion | null };

export function deleteDirectorStage(boxes: Stage[], stageId: string, namespace: string): Deleted {
 const index = boxes.findIndex(stage => stage.id === stageId);
 if (index < 0) return { boxes, deletion: null };
 const stage = structuredClone(boxes[index]);
 return { boxes: boxes.filter(item => item.id !== stageId), deletion: { kind: 'stage', namespace, label: `片场「${stage.name}」`, stage, index } };
}

export function deleteDirectorActors(boxes: Stage[], stageId: string, ids: string[], namespace: string): Deleted {
 const stage = boxes.find(item => item.id === stageId), selected = new Set(ids);
 if (!stage) return { boxes, deletion: null };
 const actors = stage.actors.flatMap((actor, index) => selected.has(actor.id) ? [{ actor: structuredClone(actor), index }] : []);
 if (!actors.length) return { boxes, deletion: null };
 const groupIds = new Set(actors.map(item => item.actor.groupId));
 const deletion: DirectorDeletion = { kind: 'actors', namespace, label: `${actors.length} 个物体或机位`, stageId, actors, groups: structuredClone(stage.groups.filter(group => groupIds.has(group.id))) };
 return { boxes: boxes.map(item => item.id === stageId ? removeActors(item, ids) : item), deletion };
}

/** Restore only the removed objects. Never rewind edits made after deletion. */
export function restoreDirectorDeletion(boxes: Stage[], deletion: DirectorDeletion, namespace: string, now = Date.now()): Stage[] {
 if (namespace !== deletion.namespace) throw new Error('片场范围已变化，不能在当前账号撤销原范围删除。');
 if (deletion.kind === 'stage') {
  if (boxes.some(stage => stage.id === deletion.stage.id)) throw new Error('原片场编号已存在，未覆盖当前片场。请导出本页片场后比对。');
  const restored = [...boxes]; restored.splice(Math.min(deletion.index, boxes.length), 0, structuredClone(deletion.stage)); return restored;
 }
 const stage = boxes.find(item => item.id === deletion.stageId);
 if (!stage) throw new Error('原片场已不在本页，不能把物体放进另一片场。');
 if (deletion.actors.some(item => stage.actors.some(actor => actor.id === item.actor.id))) throw new Error('原物体编号已存在，未覆盖当前物体。请导出本页片场后比对。');
 const actors = [...stage.actors];
 for (const item of deletion.actors) actors.splice(Math.min(item.index, actors.length), 0, structuredClone(item.actor));
 const groups = [...stage.groups, ...structuredClone(deletion.groups.filter(group => !stage.groups.some(item => item.id === group.id)))];
 const activeCameraId = stage.activeCameraId ?? actors.find(actor => actor.kind === 'camera')?.id ?? null;
 return boxes.map(item => item.id === stage.id ? { ...item, actors, groups, activeCameraId, updatedAt: now } : item);
}

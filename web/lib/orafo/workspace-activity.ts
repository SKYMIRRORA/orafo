import { parseEventOccurrenceTime } from './event-time-vs-read-refresh-honesty';
import type { Snapshot } from './types';
import type { RunRow } from './runtime';

type Change = { resourceType?: string; resourceId?: string; before?: Record<string, unknown> | null; after?: Record<string, unknown> | null };
export type HistoryRow = { commandId: string; branchId?: string; type: string; createdAt: string; undoneBy?: string; changes?: Change[] };
export type ActivitySnapshot = Snapshot & { history?: HistoryRow[] };
export type WorkspaceActivityEntry = {
 id: string; kind: 'edit' | 'run'; title: string; time: number | undefined; updated: number | undefined;
 state: string; targets: { id: string; title: string; located: boolean }[];
 artifacts: { assetId: string; name: string; media: 'image' | 'audio' | 'video' | 'text' | 'file'; url: string }[];
 count: number; runId?: string;
};

const TITLES: Record<string, string> = {
 'entity.create': '创建节点', 'entity.update': '修改内容', 'entity.delete': '删除节点',
 'board.item.move': '移动节点', 'board.items.move': '移动节点', 'board.item.delete': '移出画布',
 'take.select': '采用候选', 'take.clear': '取消采用', 'relation.create': '关联节点', 'relation.delete': '解除关联',
 'reference.bind': '添加参考', 'reference.update': '更新参考', 'reference.confirm': '确认参考', 'reference.delete': '解除参考',
 'speech.initialize': '建立声音文稿', 'speech.voice.create': '保存声线版本', 'speech.voice.save': '保存声线版本',
 'speech.save': '保存声音文稿', 'speech.adopt': '采用声音候选', 'speech.segment.adopt': '采用声音候选',
 'clip.upsert': '更新片段', 'timeline.edit': '编辑时间线', 'clip.replaceTake': '替换片段候选',
 'caption.upsert': '更新字幕', 'caption.delete': '删除字幕', 'clip.audio.fades.set': '调整声音淡入淡出',
 'assetMetadata.organize': '整理素材', 'project.rename': '重命名项目', 'brief.update': '更新创作要求',
};
const MODALITIES: Record<string, string> = { text: '文字创作', image: '图片生成', video: '视频生成', speech: '声音生成', audio: '声音生成' };
const date = (value: string) => parseEventOccurrenceTime(value);
const str = (value: unknown) => typeof value === 'string' ? value : '';

/** A read projection of authoritative receipts. It never infers success from chat. */
export function collectWorkspaceActivity(snapshot: ActivitySnapshot, runs: RunRow[]): WorkspaceActivityEntry[] {
 const entities = new Map(snapshot.entities.map(entity => [entity.id, entity]));
 const located = new Set(snapshot.boardItems.map(item => item.entityId));
 const takes = new Map(snapshot.takes.map(take => [take.id, take]));
 const assets = new Map(snapshot.assets.map(asset => [asset.id, asset]));
 const target = (id: string) => ({ id, title: entities.get(id)?.title || '原节点已移除', located: entities.has(id) && located.has(id) });
 const commandTargets = (changes: Change[]) => {
  const ids = new Set<string>();
  for (const change of changes) {
   if (change.resourceType === 'entities' || change.resourceType === 'entity') { if (change.resourceId) ids.add(change.resourceId); }
   for (const row of [change.after, change.before]) {
    if (!row) continue;
    for (const key of ['entityId', 'entity_id', 'sourceId', 'source_id', 'targetId', 'target_id']) if (str(row[key])) ids.add(str(row[key]));
    for (const key of ['takeId', 'take_id']) { const take = takes.get(str(row[key])); if (take) ids.add(take.entityId); }
   }
  }
  return [...ids].map(target);
 };
 const edits = (snapshot.history ?? []).slice(0, 50).filter(row => row.commandId && row.type && (!row.branchId || row.branchId === snapshot.project.branchId)).map(row => {
  const changes = Array.isArray(row.changes) ? row.changes : [];
  const targets = commandTargets(changes);
  return { id: `command:${row.commandId}`, kind: 'edit' as const, title: TITLES[row.type] || '保存项目修改', time: date(row.createdAt), updated: date(row.createdAt), state: row.undoneBy ? 'undone' : 'saved', targets, artifacts: [], count: targets.length || changes.length || 1 };
 });
 const tasks = runs.filter(run => run.scope.projectId === snapshot.project.id && (!run.scope.branchId || run.scope.branchId === snapshot.project.branchId)).map(run => {
  const artifacts: WorkspaceActivityEntry['artifacts'] = [];
  for (const ref of run.result?.artifactRefs ?? []) {
   const take = ref.startsWith('take:') ? takes.get(ref.slice(5)) : undefined;
   const assetId = take?.assetId || (ref.startsWith('asset:') ? ref.slice(6) : '');
   const asset = assets.get(assetId);
   if (!asset || artifacts.some(item => item.assetId === assetId)) continue;
   const mime = asset.mimeType ?? '';
   const media = mime.startsWith('image/') ? 'image' : mime.startsWith('audio/') ? 'audio' : mime.startsWith('video/') ? 'video' : mime.startsWith('text/') ? 'text' : 'file';
   artifacts.push({ assetId, name: asset.name || '生成素材', media, url: `/api/v1/assets/${assetId}/file` });
  }
  const ids = [...new Set(run.scope.objectIds ?? [])];
  return { id: `run:${run.id}`, runId: run.id, kind: 'run' as const, title: MODALITIES[run.modality] || '创作任务', time: date(run.createdAt), updated: date(run.updatedAt), state: run.state, targets: ids.map(target), artifacts, count: Math.max(1, artifacts.length, ids.length) };
 });
 return [...edits, ...tasks].sort((a, b) => (b.time ?? Number.NEGATIVE_INFINITY) - (a.time ?? Number.NEGATIVE_INFINITY) || a.id.localeCompare(b.id));
}

export const activityState: Record<string, string> = {
 saved: '已保存', undone: '已撤销', queued: '排队中', running: '进行中', succeeded: '已完成', failed: '未完成', cancelled: '已取消', interrupted: '已中断',
 waiting_external: '结果待核对', waiting_input: '等待补充', waiting_approval: '等待确认', paused: '已暂停',
};

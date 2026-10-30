import type { AssetRow, EntityRow, Snapshot, TakeRow } from './types';

export type RelationGroup = 'upstream' | 'downstream' | 'results' | 'shared';
export type RelationStatus = 'recorded' | 'planned' | 'current' | 'review' | 'inactive';
export type RelationEndpoint = { id: string; kind: 'entity' | 'asset' | 'take' | 'clip' | 'project'; title: string; entityIds: string[]; locateId?: string; revision?: number };
export type NodeRelation = {
  id: string; group: RelationGroup; kind: 'association' | 'reference' | 'candidate-source' | 'adoption' | 'timeline' | 'shared';
  label: string; status: RelationStatus; reason: string; from: RelationEndpoint; to: RelationEndpoint;
  evidence: { label: string; value: string }[];
};
export type NodeRelations = { target: RelationEndpoint | null; projectId: string; branchId: string; projectRevision: number; rows: NodeRelation[] };
export const RELATION_GROUPS: { id: RelationGroup; title: string }[] = [
  { id: 'upstream', title: '上游来源' }, { id: 'downstream', title: '下游去向' },
  { id: 'results', title: '候选与采用' }, { id: 'shared', title: '共同原件' },
];
export const RELATION_STATUS: Record<RelationStatus, string> = { recorded: '有记录', planned: '计划', current: '当前有效', review: '待核对', inactive: '已停用' };
export function relationNeighborIds(data: NodeRelations): string[] {
  return [...new Set(data.rows.flatMap(row => [...row.from.entityIds, ...row.to.entityIds]))].filter(id => id !== data.target?.id);
}

/** C17: honest reason when an endpoint cannot be located on the current canvas. */
export function relationUnlocatableHint(endpoint: RelationEndpoint, side: string, locatableIds: readonly string[]): string {
  if (endpoint.kind === 'project') return `${side}为工程范围，不是画布上的节点`;
  if (endpoint.locateId && locatableIds.includes(endpoint.locateId)) {
    return `${side}可定位`;
  }
  if (!endpoint.locateId) {
    if (endpoint.kind === 'asset' && endpoint.entityIds.length > 1) {
      return `${side}原件关联多个节点，无法单一定位`;
    }
    if (endpoint.kind === 'asset' && endpoint.entityIds.length === 0) {
      return `${side}原件没有挂接节点，无法定位画布`;
    }
    if (endpoint.kind === 'clip' && endpoint.entityIds.length === 0) {
      return `${side}片段未挂节点，无法定位画布`;
    }
    return `${side}没有可定位的画布对象`;
  }
  // locateId known but not on the current canvas board
  return `${side}未在当前画布显示（对象仍在本工程快照中）`;
}


const object = (value: unknown): Record<string, unknown> | null => value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : null;
const positive = (value: unknown): value is number => typeof value === 'number' && Number.isSafeInteger(value) && value > 0;
const text = (value: unknown) => typeof value === 'string' ? value : '';
const hash = (value: unknown) => typeof value === 'string' && /^[a-f0-9]{64}$/i.test(value) ? value.toLowerCase() : '';
const idEvidence = (label: string, value: string) => ({ label, value });
const relationNames: Record<string, string> = { character_in_shot: '角色关联', location_in_shot: '场景关联', prop_in_shot: '道具关联', precedes: '顺序关联', reference: '参考关联' };

/** Derive one hop exclusively from an already authorized, current-branch project
 * snapshot. Missing endpoints are omitted, including their IDs and counts. Never
 * fetch a provenance ID or promote a plan/asset list into provider consumption. */
export function projectNodeRelations(snapshot: Snapshot, scope: { projectId: string; branchId: string; entityId: string }): NodeRelations {
  if (snapshot.project.id !== scope.projectId || !scope.branchId || snapshot.project.branchId !== scope.branchId) throw new Error('关系快照与当前工程或方案不一致，请重新读取。');
  const entities = new Map(snapshot.entities.map(row => [row.id, row]));
  const assets = new Map(snapshot.assets.filter(row => !row.projectId || row.projectId === scope.projectId).map(row => [row.id, row]));
  const takes = new Map(snapshot.takes.filter(row => entities.has(row.entityId) && assets.has(row.assetId)).map(row => [row.id, row]));
  const result: NodeRelations = { target: null, projectId: scope.projectId, branchId: scope.branchId, projectRevision: snapshot.project.revision, rows: [] };
  const entityEndpoint = (entity: EntityRow): RelationEndpoint => ({ id: entity.id, kind: 'entity', title: entity.title || '未命名对象', entityIds: [entity.id], locateId: entity.id, revision: entity.revision });
  const selected = entities.get(scope.entityId);
  if (!selected) return result;
  result.target = entityEndpoint(selected);
  const ownerSets = new Map<string, Set<string>>();
  for (const take of takes.values()) {
    const set = ownerSets.get(take.assetId) ?? new Set<string>(); set.add(take.entityId); ownerSets.set(take.assetId, set);
  }
  const owners = new Map([...ownerSets].map(([assetId, ids]) => [assetId, [...ids]]));
  const assetEndpoint = (asset: AssetRow): RelationEndpoint => {
    const ids = owners.get(asset.id) ?? [];
    return { id: asset.id, kind: 'asset', title: asset.name || '原件', entityIds: ids, ...(ids.length === 1 ? { locateId: ids[0] } : {}) };
  };
  const takeEndpoint = (take: TakeRow): RelationEndpoint => ({ id: take.id, kind: 'take', title: take.label || '候选', entityIds: [take.entityId], locateId: take.entityId, revision: take.revision });
  const touches = (endpoint: RelationEndpoint) => endpoint.entityIds.includes(scope.entityId);
  const seen = new Set<string>();
  const add = (row: NodeRelation) => { if ((touches(row.from) || touches(row.to)) && !seen.has(row.id)) { seen.add(row.id); result.rows.push(row); } };
  const direction = (source: RelationEndpoint): RelationGroup => touches(source) ? 'downstream' : 'upstream';

  for (const relation of snapshot.relations) {
    const source = entities.get(relation.sourceId), target = entities.get(relation.targetId);
    if (!source || !target) continue;
    const from = entityEndpoint(source);
    add({ id: `relation:${relation.id}`, group: direction(from), kind: 'association', label: Object.hasOwn(relationNames, relation.type) ? relationNames[relation.type] : '已记录关联', status: 'recorded', from, to: entityEndpoint(target),
      reason: '结构关系记录；不据此判断已用于生成、采用或入片。',
      evidence: [idEvidence('关系记录', relation.id), idEvidence('原类型', relation.type), idEvidence('关系修订', String(relation.revision))] });
  }

  for (const binding of snapshot.referenceBindings ?? []) {
    const spec = binding.spec;
    if (!spec) continue;
    const source = entities.get(spec.sourceEntityId), target = spec.targetEntityId ? entities.get(spec.targetEntityId) : null;
    if (!source || spec.targetEntityId && !target) continue;
    const from = entityEndpoint(source), to: RelationEndpoint = target ? entityEndpoint(target) : { id: snapshot.project.id, kind: 'project', title: '当前工程参考', entityIds: [] };
    const frozen = object(binding.sourceSnapshot), frozenAsset = object(frozen?.asset);
    const take = spec.takeId ? takes.get(spec.takeId) : null;
    const asset = take ? assets.get(take.assetId) : null;
    let status: RelationStatus = spec.status === 'proposed' ? 'planned' : spec.status === 'confirmed' ? 'recorded' : spec.status === 'rejected' || spec.status === 'removed' ? 'inactive' : 'review';
    let reason = status === 'planned' ? '尚未确认的参考计划，不是制作输入。' : status === 'inactive' ? '这条引用已移除或拒绝，不代表当前使用。' : '已确认的参考绑定；仍需原运行回执证明实际提交。';
    if (status === 'review' || !['fixed', 'current'].includes(spec.versionPolicy) || !positive(spec.sourceRevision)) {
      status = 'review'; reason = '引用状态或来源版本记录不完整，请核对原绑定。';
    } else if (status === 'recorded' && (spec.takeId && (!take || take.entityId !== source.id || take.status === 'rejected') || frozenAsset && asset && (frozenAsset.id !== asset.id || hash(frozenAsset.sha256) && hash(frozenAsset.sha256) !== hash(asset.sha256)))) {
      status = 'review'; reason = '固定来源与当前可读候选或原件不一致，请核对引用。';
    } else if (status === 'recorded' && positive(spec.sourceRevision) && spec.sourceRevision !== source.revision) {
      status = 'review'; reason = spec.versionPolicy === 'fixed' ? '引用固定在较早修订；来源已更新，请检查是否仍适用。' : '来源修订已变化，请重新核对当前引用。';
    }
    add({ id: `binding:${binding.id}`, group: direction(from), kind: 'reference', from, to, status, label: spec.polarity === 'exclude' ? '排除参考' : status === 'planned' ? '计划参考' : '参考绑定', reason,
      evidence: [idEvidence('绑定记录', binding.id), idEvidence('绑定修订', String(binding.revision)), idEvidence('版本方式', spec.versionPolicy === 'fixed' ? '固定版本' : '跟随当前'), idEvidence('记录来源修订', String(spec.sourceRevision)), idEvidence('当前来源修订', String(source.revision))] });
  }

  for (const take of takes.values()) {
    const provenance = object(take.provenance);
    // Cross-branch historical payloads do not become this branch's input graph.
    const sameBranch = !provenance?.branchId || provenance.branchId === scope.branchId;
    const referenceIds = sameBranch && Array.isArray(provenance?.referenceAssetIds) ? provenance.referenceAssetIds.filter((id): id is string => typeof id === 'string') : [];
    for (const [index, assetId] of referenceIds.entries()) {
      const source = assets.get(assetId);
      if (!source) continue;
      const submitted = Array.isArray(provenance?.submittedReferences) ? object(provenance.submittedReferences[index]) : null;
      const submittedHash = hash(submitted?.sha256), originalHash = hash(source.sha256);
      const hasSubmission = !!text(provenance?.runId) && !!text(provenance?.providerAdapter) && submitted?.index === index + 1 && positive(submitted?.bytes) && !!submittedHash && submittedHash === originalHash;
      const status: RelationStatus = submittedHash && originalHash && submittedHash !== originalHash ? 'review' : 'recorded';
      const from = assetEndpoint(source);
      add({ id: `source:${take.id}:${index}:${assetId}`, group: touches(takeEndpoint(take)) ? 'upstream' : direction(from), kind: 'candidate-source', from, to: takeEndpoint(take), status,
        label: hasSubmission ? '回执记录的提交参考' : '产物记录的参考',
        reason: status === 'review' ? '回执中的原件摘要与当前原件不同，请核对原来源。' : hasSubmission ? '原产物回执包含顺序、字节与摘要；不据此宣称模型实际读取效果。' : '仅有产物来源记录，尚不足以证明供应商实际消费。',
        evidence: [idEvidence('原候选', take.id), idEvidence('原件', source.id), ...(originalHash ? [idEvidence('当前原件 SHA256', originalHash)] : []), ...(submittedHash ? [idEvidence('提交记录 SHA256', submittedHash)] : [])] });
    }
    if (take.selected && take.status !== 'rejected') add({ id: `adoption:${take.id}`, group: 'results', kind: 'adoption', label: '当前采用', status: 'current', from: takeEndpoint(take), to: entityEndpoint(entities.get(take.entityId)!),
      reason: '当前方案快照将这份候选标为采用；采用不代表已放入时间线。', evidence: [idEvidence('候选', take.id), idEvidence('候选修订', String(take.revision)), idEvidence('采用标记', 'selected = true')] });
  }

  const tracks = new Map((snapshot.tracks ?? []).map(track => [track.id, track]));
  for (const clip of snapshot.clips ?? []) {
    const take = clip.takeId ? takes.get(clip.takeId) : null;
    if (!take || clip.entityId && !entities.has(clip.entityId)) continue;
    const track = clip.trackId ? tracks.get(clip.trackId) : null;
    const timed = !!track && (!clip.entityId || clip.entityId === take.entityId) && clip.kind !== 'placeholder' && take.status !== 'rejected' && Number.isSafeInteger(clip.startTick) && clip.startTick! >= 0 && positive(clip.durationTick) && positive(clip.timebase) && Number.isSafeInteger(clip.startTick! + clip.durationTick);
    const to: RelationEndpoint = { id: clip.id, kind: 'clip', title: track?.name || '时间线片段', entityIds: clip.entityId ? [clip.entityId] : [], ...(clip.entityId ? { locateId: clip.entityId } : {}), revision: clip.revision };
    add({ id: `clip:${clip.id}`, group: 'downstream', kind: 'timeline', label: timed ? '已入时间线' : '时间线记录待核对', status: timed ? 'current' : 'review', from: takeEndpoint(take), to,
      reason: timed ? '依据当前时间线的候选、轨道和时段；不代表已渲染或交付。' : '候选、轨道或时段记录尚待核对，未判断已入片。',
      evidence: [idEvidence('片段', clip.id), idEvidence('片段修订', String(clip.revision)), ...(timed ? [idEvidence('时间范围', `${clip.startTick}–${clip.startTick! + clip.durationTick!} / ${clip.timebase} ticks`)] : [])] });
  }

  for (const [assetId, ids] of owners) {
    if (!ids.includes(scope.entityId)) continue;
    const asset = assets.get(assetId)!;
    for (const otherId of ids.filter(id => id !== scope.entityId).sort()) add({ id: `shared:${assetId}:${scope.entityId}:${otherId}`, group: 'shared', kind: 'shared', label: '同一原件', status: 'recorded', from: entityEndpoint(selected), to: entityEndpoint(entities.get(otherId)!),
      reason: '两个对象的候选引用同一原件，不等于共同用于生成或均已采用。', evidence: [idEvidence('原件', asset.id), ...(hash(asset.sha256) ? [idEvidence('原件 SHA256', hash(asset.sha256))] : [])] });
  }
  result.rows.sort((a, b) => RELATION_GROUPS.findIndex(group => group.id === a.group) - RELATION_GROUPS.findIndex(group => group.id === b.group) || a.id.localeCompare(b.id));
  return result;
}

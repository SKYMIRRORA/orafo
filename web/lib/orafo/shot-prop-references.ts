import type { ProjectReference } from '@/lib/studio';
import type { Snapshot } from './types';

export type ShotPropTarget = { entityId: string; entityRevision: number; propBindings: { bindingId: string; bindingRevision: number }[] };
const record = (value: unknown): Record<string, unknown> => value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : {};
const changed = (): never => { throw new Error('本镜道具引用已变化或尚未采用，请打开“道具参考”核对原图并重新确认固定引用；没有发送制作请求。'); };

function novelSourceBases(snapshot: Snapshot, entity: Snapshot['entities'][number]) {
  const selected = snapshot.takes.filter(take => take.entityId === entity.id && take.selected);
  const selectedAsset = snapshot.assets.find(asset => asset.id === selected[0]?.assetId);
  const foreign = selectedAsset && selectedAsset.projectId !== undefined && selectedAsset.projectId !== snapshot.project.id;
  const stored = entity.properties?.novelCanonSources;
  if (foreign) {
    if (selected.length !== 1) return null;
    const matches = (snapshot.propAssetReferences ?? []).filter(row => row.entityId === entity.id && row.takeId === selected[0].id && row.assetId === selectedAsset.id);
    if (matches.length !== 1 || matches[0].fresh !== true) return null;
    const grant = matches[0], origin = record(grant.origin), current = record(grant.current), pins = record(origin.basisRevisions);
    const expectedNotes = Object.keys(pins).length;
    if (origin.assetId !== selectedAsset.id || origin.sourceProjectId !== selectedAsset.projectId || typeof origin.sha256 !== 'string' || origin.sha256.toLowerCase() !== selectedAsset.sha256?.toLowerCase() || ![0, 3].includes(expectedNotes) || !Array.isArray(current.basis) || current.basis.length !== expectedNotes) return null;
    const notes = current.basis.map(value => {
      const note = record(value);
      return { id: String(note.id ?? ''), pinned: pins[String(note.id)], revision: note.revision, type: note.type };
    });
    if (new Set(notes.map(note => note.id)).size !== expectedNotes) return null;
    return [{ scriptId: String(origin.sourceScriptId), expectedNotes, notes, episodeOrigin: { id: grant.id, origin, currentDigest: grant.currentDigest } }];
  }
  if (stored === undefined) return [];
  if (!Array.isArray(stored)) return null;
  if (!stored.length) return [];
  const current = new Map<string, Record<string, unknown>>();
  for (const value of stored) {
    const source = record(value), scope = record(source.scope);
    if (scope.projectId === snapshot.project.id && scope.branchId === snapshot.project.branchId && typeof scope.scriptId === 'string') current.set(scope.scriptId, source);
  }
  if (!current.size) return null;
  return [...current].sort(([a], [b]) => a.localeCompare(b)).map(([scriptId, source]) => ({
    scriptId,
    expectedNotes: 3,
    notes: Object.entries(record(source.basisRevisions)).sort(([a], [b]) => a.localeCompare(b)).map(([id, pinned]) => {
      const note = snapshot.entities.find(row => row.id === id);
      return { id, pinned, revision: note?.revision, type: note?.type };
    }),
  }));
}

function bindings(snapshot: Snapshot, targetId: string) {
  return (snapshot.referenceBindings ?? []).filter(row => {
    const s = row.spec;
    if (s.targetEntityId !== targetId || s.role !== 'object' || s.polarity !== 'include' || ['removed', 'rejected'].includes(s.status)) return false;
    const entity = snapshot.entities.find(entity => entity.id === s.sourceEntityId);
    // A missing source is an error, never permission to silently drop an image.
    return !entity || entity.type === 'prop';
  }).sort((a, b) => b.spec.priority - a.spec.priority || a.id.localeCompare(b.id));
}

/** Read-only projection of the original target-specific bindings, not a second relationship list. */
export function shotPropReferences(snapshot: Snapshot, targetId: string): { references: ProjectReference[]; target?: ShotPropTarget } {
  const target = snapshot.entities.find(row => row.id === targetId);
  if (target?.type !== 'shot') return { references: [] };
  const rows = bindings(snapshot, targetId);
  if (rows.length > 3) throw new Error('本镜道具参考超过3张，请明确调整引用；没有裁剪或发送。');
  const sources = new Set<string>(), assets = new Set<string>();
  const references = rows.map(binding => {
    const spec = binding.spec, frozen = record(binding.sourceSnapshot), image = record(frozen.asset);
    const entity = snapshot.entities.find(row => row.id === spec.sourceEntityId);
    const selected = snapshot.takes.filter(row => row.entityId === spec.sourceEntityId && row.selected);
    const take = selected[0], asset = snapshot.assets.find(row => row.id === take?.assetId);
    if (!entity || selected.length !== 1 || !take || take.status !== 'accepted' || !asset || !['image/png', 'image/jpeg'].includes(asset.mimeType ?? '') || !/^[a-f0-9]{64}$/i.test(asset.sha256 ?? '')) return changed();
    const bases = novelSourceBases(snapshot, entity);
    if (!bases || bases.some(basis => basis.notes.length !== basis.expectedNotes || basis.notes.some(note => note.type !== 'note' || !Number.isSafeInteger(note.pinned) || Number(note.pinned) < 1 || note.revision !== note.pinned))) return changed();
    if (spec.status !== 'confirmed' || spec.versionPolicy !== 'fixed' || spec.range.kind !== 'whole' || spec.takeId !== take.id || spec.sourceRevision !== entity.revision || frozen.entityId !== entity.id || frozen.entityRevision !== entity.revision || frozen.takeId !== take.id || frozen.takeRevision !== take.revision || image.id !== asset.id || typeof image.sha256 !== 'string' || image.sha256.toLowerCase() !== asset.sha256!.toLowerCase() || sources.has(entity.id) || assets.has(asset.id)) return changed();
    sources.add(entity.id); assets.add(asset.id);
    return { entityId: entity.id, takeId: take.id, assetId: asset.id, url: `/api/v1/assets/${asset.id}/file`, sourceVersion: { entityRevision: entity.revision, takeRevision: take.revision, sha256: asset.sha256!.toLowerCase(), bindingId: binding.id, bindingRevision: binding.revision } };
  });
  return { references, ...(snapshot.referenceBindings !== undefined ? { target: { entityId: target.id, entityRevision: target.revision, propBindings: rows.map(row => ({ bindingId: row.id, bindingRevision: row.revision })) } } : {}) };
}

/** Includes invalid/pending selections so a local draft or proposal detects their later change too. */
export function shotPropReferenceFingerprint(snapshot: Snapshot, targetId: string): string | undefined {
  const rows = bindings(snapshot, targetId);
  if (!rows.length) return undefined;
  return JSON.stringify(rows.map(row => {
    const entity = snapshot.entities.find(entity => entity.id === row.spec.sourceEntityId);
    const takes = snapshot.takes.filter(take => take.entityId === row.spec.sourceEntityId && take.selected).map(take => ({ id: take.id, revision: take.revision, status: take.status, assetId: take.assetId, sha256: snapshot.assets.find(asset => asset.id === take.assetId)?.sha256 })).sort((a, b) => a.id.localeCompare(b.id));
    const selectedIds = new Set(takes.map(take => take.id));
    const originReferences = (snapshot.propAssetReferences ?? []).filter(grant => grant.entityId === row.spec.sourceEntityId && (!selectedIds.size || selectedIds.has(String(grant.takeId)))).sort((a, b) => String(a.id).localeCompare(String(b.id))).map(grant => ({ id: grant.id, takeId: grant.takeId, assetId: grant.assetId, fresh: grant.fresh, reason: grant.reason, origin: grant.origin, currentDigest: grant.currentDigest }));
    return { id: row.id, revision: row.revision, sourceId: row.spec.sourceEntityId, sourceRevision: entity?.revision, status: row.spec.status, polarity: row.spec.polarity, policy: row.spec.versionPolicy, takeId: row.spec.takeId, takes, ...(entity ? { novelSourceBases: novelSourceBases(snapshot, entity) } : {}), ...(originReferences.length ? { originReferences } : {}) };
  }));
}

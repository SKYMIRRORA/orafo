import type { ProjectReference } from "@/lib/studio";
import type { Snapshot } from "./types";

export const PROJECT_REFERENCE_NAME = "项目参考 · ";
type RecordValue = Record<string, unknown>;
const record = (value: unknown): RecordValue | null => value && typeof value === "object" && !Array.isArray(value) ? value as RecordValue : null;
const revision = (value: unknown): value is number => typeof value === "number" && Number.isSafeInteger(value) && value > 0;
const timestamp = (value?: string) => { const time = Date.parse(value ?? ""); return Number.isFinite(time) ? time : 0; };

export type ProjectAssetBinding = { id: string; revision: number; sourceId: string; sourceRevision: number; takeId: string; assetId: string };
export function legacyProjectImageReferenceOrigins(snapshot: Snapshot) {
  return snapshot.entities.filter(entity => entity.type === "reference" && Array.isArray(entity.properties?.tags) && entity.properties.tags.includes("orafo:reference"))
    .sort((a, b) => timestamp(a.createdAt) - timestamp(b.createdAt))
    .flatMap(entity => {
      const item = snapshot.boardItems.find(row => row.entityId === entity.id);
      const take = snapshot.takes.find(row => row.entityId === entity.id && row.selected && row.status !== "rejected" && snapshot.assets.some(asset => asset.id === row.assetId && asset.mimeType?.startsWith("image/")));
      return item && take ? [{ entityId: entity.id, takeId: take.id, assetId: take.assetId, boardItemId: item.id, boardItemRevision: item.revision }] : [];
    });
}

export function projectReferenceRemovalPlan(snapshot: Snapshot, sourceId: string, assetId?: string) {
  const bindings = projectAssetBindings(snapshot), legacy = legacyProjectImageReferenceOrigins(snapshot);
  const assets = new Set([...bindings.filter(row => row.sourceId === sourceId).map(row => row.assetId), ...legacy.filter(row => row.entityId === sourceId).map(row => row.assetId), ...(assetId ? [assetId] : [])]);
  return { assetIds: [...assets], bindings: bindings.filter(row => row.sourceId === sourceId || assets.has(row.assetId)), legacy: legacy.filter(row => assets.has(row.assetId)) };
}

// Only the explicit project-image action is projected into the legacy image
// composer. Other reference roles/targets retain their own compilation rules.
export function projectAssetBindings(snapshot: Snapshot): ProjectAssetBinding[] {
  return (snapshot.referenceBindings ?? []).flatMap(raw => {
    const binding = record(raw), spec = record(binding?.spec);
    if (!binding || !spec || typeof binding.id !== "string" || !revision(binding.revision)
      || typeof spec.name !== "string" || !spec.name.startsWith(PROJECT_REFERENCE_NAME)
      || spec.targetEntityId || spec.status !== "confirmed" || spec.polarity !== "include"
      || spec.versionPolicy !== "fixed" || spec.role !== "object" || record(spec.range)?.kind !== "whole"
      || typeof spec.sourceEntityId !== "string" || !revision(spec.sourceRevision) || typeof spec.takeId !== "string") return [];
    const entity = snapshot.entities.find(row => row.id === spec.sourceEntityId);
    const take = snapshot.takes.find(row => row.id === spec.takeId && row.entityId === spec.sourceEntityId && row.status !== "rejected");
    const asset = snapshot.assets.find(row => row.id === take?.assetId && (row.mimeType === "image/png" || row.mimeType === "image/jpeg"));
    const frozen = record(binding.sourceSnapshot), frozenAsset = record(frozen?.asset);
    if (!entity || !take || !asset || !frozen || frozen.entityId !== entity.id || frozen.entityRevision !== spec.sourceRevision || frozen.takeId !== take.id || frozenAsset?.id !== asset.id) return [];
    return [{ id: binding.id, revision: binding.revision, sourceId: entity.id, sourceRevision: spec.sourceRevision, takeId: take.id, assetId: asset.id }];
  });
}

export function projectReferenceVersion(snapshot: Snapshot, entityId: string, takeId: string, assetId: string, binding?: Pick<ProjectAssetBinding, "id" | "revision">): ProjectReference["sourceVersion"] {
  const entity = snapshot.entities.find(row => row.id === entityId);
  const take = snapshot.takes.find(row => row.id === takeId && row.entityId === entityId && row.assetId === assetId && row.status !== "rejected");
  const asset = snapshot.assets.find(row => row.id === assetId && (row.mimeType === "image/png" || row.mimeType === "image/jpeg"));
  if (!entity || !take || !asset || !revision(entity.revision) || !revision(take.revision) || !/^[a-f0-9]{64}$/i.test(asset.sha256 ?? "")) return;
  if (binding) {
    const row = snapshot.referenceBindings?.find(row => row.id === binding.id && row.revision === binding.revision);
    const frozen = record(row?.sourceSnapshot), frozenAsset = record(frozen?.asset);
    if (frozenAsset?.sha256 !== asset.sha256) return;
  }
  return { entityRevision: entity.revision, takeRevision: take.revision, sha256: asset.sha256!.toLowerCase(), ...(binding ? { bindingId: binding.id, bindingRevision: binding.revision } : {}) };
}

export function boundProjectImageReferences(snapshot: Snapshot): ProjectReference[] {
  const seen = new Set<string>();
  return projectAssetBindings(snapshot).flatMap(binding => {
    if (seen.has(binding.assetId)) return [];
    seen.add(binding.assetId);
    const sourceVersion = projectReferenceVersion(snapshot, binding.sourceId, binding.takeId, binding.assetId, binding);
    return [{ entityId: binding.sourceId, takeId: binding.takeId, assetId: binding.assetId, url: `/api/v1/assets/${binding.assetId}/file`, ...(sourceVersion ? { sourceVersion } : {}) }];
  });
}

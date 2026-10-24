import type { ProjectReference } from "@/lib/studio";
import type { Snapshot } from "./types";
import { shotPropReferences, type ShotPropTarget } from './shot-prop-references';

export type ReferenceFence = { references: { entityId: string; takeId: string; assetId: string; sourceVersion: NonNullable<ProjectReference["sourceVersion"]> }[]; target?: ShotPropTarget };

// Preserve the exact sources seen at confirmation. This never resolves an old
// asset ID to a newer selection or drops excess references to fit a model.
export function buildReferenceFence(snapshot: Snapshot, ids: readonly string[], confirmed: readonly ProjectReference[], targetId?: string): ReferenceFence {
  if (ids.length > 3 || new Set(ids).size !== ids.length) throw new Error("实际参考超过3张或存在重复，请重新确认；没有提交请求。");
  const props: ReturnType<typeof shotPropReferences> = targetId ? shotPropReferences(snapshot, targetId) : { references: [] };
  if (props.references.some(ref => !ids.includes(ref.assetId))) throw new Error('本镜已确认的道具参考不能遗漏，请重新核对；没有提交请求。');
  return { references: ids.map(assetId => {
    const prop = props.references.find(ref => ref.assetId === assetId);
    const fixed = confirmed.find(ref => ref.assetId === assetId);
    if (prop) {
      if (fixed && (fixed.entityId !== prop.entityId || fixed.takeId !== prop.takeId || JSON.stringify(fixed.sourceVersion) !== JSON.stringify(prop.sourceVersion))) throw new Error('道具原件或固定引用版本已变化，请重新确认；没有提交请求。');
      const { entityId, takeId, sourceVersion } = prop;
      return { entityId, takeId, assetId, sourceVersion: structuredClone(sourceVersion!) };
    }
    if (fixed) {
      if (!fixed.sourceVersion || !/^[a-f0-9]{64}$/i.test(fixed.sourceVersion.sha256)) throw new Error("参考图缺少可核对的原件版本，请刷新并重新确认。");
      return { entityId: fixed.entityId, takeId: fixed.takeId, assetId, sourceVersion: structuredClone(fixed.sourceVersion) };
    }
    const take = snapshot.takes.find(row => row.assetId === assetId && row.selected && row.status !== "rejected");
    const entity = snapshot.entities.find(row => row.id === take?.entityId);
    const asset = snapshot.assets.find(row => row.id === assetId && ["image/png", "image/jpeg"].includes(row.mimeType ?? ""));
    if (!take || !entity || !asset?.sha256 || !/^[a-f0-9]{64}$/i.test(asset.sha256)) throw new Error("实际参考已不再是可核对的已采用图片，请刷新并重新确认。");
    return { entityId: entity.id, takeId: take.id, assetId, sourceVersion: { entityRevision: entity.revision, takeRevision: take.revision, sha256: asset.sha256.toLowerCase() } };
  }), ...(props.target ? { target: props.target } : {}) };
}

import type { GraphNode, Point } from "@/lib/studio";
import type { PlannedCommand } from "./diff";
import { snapshotToProject } from "./mapping";
import { sendCommand } from "./projects";
import type { AssetRow, Session, Snapshot, TakeRow } from "./types";
import type { ReferenceBindingRow } from "./workspace-anchors";

export type AuxiliaryType = "prop" | "reference" | "audio" | "video" | "image";
export type AuxiliaryMedia = { kind: "image" | "audio" | "video"; asset: AssetRow; take: TakeRow; url: string; adopted: boolean };
export type AuxiliaryNode = {
  id: string; title: string; type: AuxiliaryType; description: string; position: Point;
  width: number; height: number; boardItemId: string; boardItemRevision: number;
  anchor: boolean; media?: AuxiliaryMedia;
};
export type AuxiliaryReferenceLine = { id: string; sourceId: string; targetId: string; from: Point; to: Point; label: string };
const types = new Set(["prop", "reference", "audio", "video", "image"]);
export const auxiliaryLabels: Record<AuxiliaryType, string> = { prop: "道具", reference: "参考资料", audio: "音频", video: "视频", image: "图片" };
const dimension = (value: number | undefined, fallback: number) => value && Number.isFinite(value) && value > 0 ? value : fallback;
const mediaKind = (asset: AssetRow): AuxiliaryMedia["kind"] | null => asset.mimeType?.startsWith("image/") ? "image" : asset.mimeType?.startsWith("audio/") ? "audio" : asset.mimeType?.startsWith("video/") ? "video" : null;

export function collectAuxiliaryNodes(snapshot: Snapshot): AuxiliaryNode[] {
  return snapshot.entities.flatMap(entity => {
    if (!types.has(entity.type)) return [];
    const item = snapshot.boardItems.find(row => row.entityId === entity.id && Number.isFinite(row.x) && Number.isFinite(row.y));
    if (!item) return [];
    const tags = Array.isArray(entity.properties?.tags) ? entity.properties.tags : [];
    if (entity.type === "reference" && tags.includes("orafo:reference") && item.x === -100000 && item.y === -100000) return [];
    const type = entity.type as AuxiliaryType;
    const candidates = snapshot.takes.filter(take => take.entityId === entity.id && take.status !== "rejected").flatMap(take => {
      const asset = snapshot.assets.find(asset => asset.id === take.assetId);
      const kind = asset && mediaKind(asset);
      if (!asset || !kind || (type === "audio" && kind !== "audio") || (type === "video" && kind !== "video") || ((type === "image" || type === "prop") && kind !== "image")) return [];
      return [{ kind, asset, take, url: `/api/v1/assets/${encodeURIComponent(asset.id)}/file`, adopted: take.selected }];
    }).sort((a, b) => Number(b.adopted) - Number(a.adopted) || b.take.createdAt.localeCompare(a.take.createdAt));
    return [{ id: entity.id, title: entity.title || auxiliaryLabels[type], type, description: typeof entity.content === "string" ? entity.content : "", position: { x: item.x, y: item.y }, width: dimension(item.width, 260), height: dimension(item.height, type === "audio" ? 190 : 264), boardItemId: item.id, boardItemRevision: item.revision, anchor: type === "prop" || (type === "reference" && tags.includes("orafo:anchor:pose")) || (type === "audio" && tags.includes("orafo:anchor:voice")), ...(candidates[0] ? { media: candidates[0] } : {}) }];
  });
}

/** A line means a saved, confirmed binding. It makes no claim about a provider request. */
export function collectAuxiliaryReferenceLines(snapshot: Snapshot, nodes = collectAuxiliaryNodes(snapshot), targets: GraphNode[] = []): AuxiliaryReferenceLine[] {
  const placed = new Set(snapshot.boardItems.filter(item => Number.isFinite(item.x) && Number.isFinite(item.y)).map(item => item.entityId));
  const entities = new Set(snapshot.entities.map(entity => entity.id));
  const all = new Map([...targets, ...nodes].map(node => [node.id, node]));
  const bindings = (snapshot as Snapshot & { referenceBindings?: ReferenceBindingRow[] }).referenceBindings ?? [];
  return bindings.flatMap(binding => {
    const spec = binding.spec;
    if (!spec || spec.status !== "confirmed" || !spec.sourceEntityId || !spec.targetEntityId) return [];
    if (binding.sourceEntityId && binding.sourceEntityId !== spec.sourceEntityId || binding.targetEntityId && binding.targetEntityId !== spec.targetEntityId) return [];
    const source = all.get(spec.sourceEntityId); const target = all.get(spec.targetEntityId);
    if (!source || !target || !nodes.some(node => node.id === source.id || node.id === target.id) || !entities.has(source.id) || !entities.has(target.id) || !placed.has(source.id) || !placed.has(target.id)) return [];
    return [{ id: binding.id, sourceId: source.id, targetId: target.id, from: { x: source.position.x + source.width / 2, y: source.position.y + source.height }, to: { x: target.position.x + target.width / 2, y: target.position.y }, label: spec.name || "已确认参考关系" }];
  });
}

export function auxiliaryDragPosition(position: Point, clientDelta: Point, zoom: number): Point {
  const scale = Number.isFinite(zoom) && zoom > 0 ? zoom / 100 : 1;
  return { x: Math.round(position.x + clientDelta.x / scale), y: Math.round(position.y + clientDelta.y / scale) };
}

export function auxiliaryMoveCommand(node: AuxiliaryNode, position: Point): PlannedCommand | null {
  if (!node.boardItemId || !Number.isSafeInteger(node.boardItemRevision) || node.boardItemRevision < 1 || !Number.isFinite(position.x) || !Number.isFinite(position.y)) return null;
  return { type: "board.move", payload: { items: [{ id: node.boardItemId, x: position.x, y: position.y }] }, entityIds: [node.id], expected: { [node.boardItemId]: node.boardItemRevision }, refetchAfter: true };
}

/** Calls POST synchronously before its promise is returned; never GETs or retries a write. */
export function submitAuxiliaryMove(session: Session, snapshot: Snapshot, node: AuxiliaryNode, position: Point) {
  const item = snapshot.boardItems.find(item => item.id === node.boardItemId && item.entityId === node.id);
  const command = auxiliaryMoveCommand(node, position);
  if (!item || item.revision !== node.boardItemRevision || !command) return Promise.reject(new Error("位置版本已变化，请刷新后再移动。"));
  return sendCommand(session, snapshotToProject(snapshot).index, command);
}

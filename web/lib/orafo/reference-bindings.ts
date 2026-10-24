import { api } from "./http";
import { AnchorError, readAnchorSnapshot, requireAnchor, submitAnchorCommand, type AnchorContext, type AnchorSnapshot, type ReferenceBindingRow, type ReferenceSpec } from "./workspace-anchors";

export type ResolvedAnchorReference = { bindingId: string; revision: number; status: string; message?: string; source?: { title?: string; entityRevision?: number; takeId?: string; asset?: { id?: string; mimeType?: string } } };
export type ReferenceState = { bindings: ReferenceBindingRow[]; resolved: ResolvedAnchorReference[]; unavailable: boolean };
export function shotPropReferenceRows(snapshot: AnchorSnapshot, bindings: ReferenceBindingRow[], targetId: string) {
  return bindings.flatMap(binding => {
    if (binding.spec.targetEntityId !== targetId) return [];
    const entity = snapshot.entities.find(entity => entity.id === binding.spec.sourceEntityId);
    const fixed = binding.sourceSnapshot && typeof binding.sourceSnapshot === "object" && !Array.isArray(binding.sourceSnapshot) ? binding.sourceSnapshot as Record<string, unknown> : null;
    if (entity?.type !== "prop" && fixed?.type !== "prop") return [];
    const asset = fixed?.asset && typeof fixed.asset === "object" && !Array.isArray(fixed.asset) ? fixed.asset as Record<string, unknown> : null;
    const sameSource = fixed?.entityId === binding.spec.sourceEntityId && fixed?.takeId === binding.spec.takeId;
    return [{ binding, sourceTitle: entity?.title || (typeof fixed?.title === "string" ? fixed.title : "道具来源已移除"), sourceExists: entity?.type === "prop", takeId: binding.spec.takeId, assetId: sameSource && typeof asset?.id === "string" ? asset.id : undefined, sha256: sameSource && typeof asset?.sha256 === "string" ? asset.sha256 : undefined }];
  });
}
export async function readAnchorReferences(ctx: AnchorContext, snapshot?: AnchorSnapshot): Promise<ReferenceState> {
  const saved = snapshot ?? await readAnchorSnapshot(ctx);
  try {
    const result = await api.request<{ input: { branchId: string; references: ResolvedAnchorReference[] }; bindings: ReferenceBindingRow[] }>("GET", `/projects/${ctx.projectId}/brief-context?branchId=${ctx.branchId}`);
    if (result.input?.branchId !== ctx.branchId || !Array.isArray(result.input.references) || !Array.isArray(result.bindings)) throw new Error("scope");
    return { bindings: result.bindings, resolved: result.input.references, unavailable: false };
  } catch { return { bindings: saved.referenceBindings ?? [], resolved: [], unavailable: true }; }
}
export const referenceStatusLabel = (binding: ReferenceBindingRow, state: ReferenceState) => {
  if (binding.spec.status === "removed") return "已解除";
  if (binding.spec.status === "proposed") return "尚未确认";
  if (binding.spec.status === "rejected") return "已否认";
  const resolved = state.resolved.find(item => item.bindingId === binding.id);
  if (!resolved) return "解析状态暂未取到";
  return ({ valid: "来源有效", fixed_older: "固定沿用旧版本", current_changed: "来源已变化，请核对", missing: "来源不可用", detail_invalid: "资料版本需核对" } as Record<string, string>)[resolved.status] ?? "解析状态待核对";
};
export async function saveAnchorReference(ctx: AnchorContext, input: { sourceId: string; sourceRevision: number; targetId: string; role: "object" | "composition" | "audio" | "text"; policy: "fixed" | "current"; name: string; explanation: string; takeId?: string; bindingId?: string; bindingRevision?: number }) {
  if (!input.name.trim() || input.name.length > 100 || input.explanation.length > 4000 || new TextEncoder().encode(input.explanation).length > 5000) throw new AnchorError("引用名称需为1至100字；说明过长时请缩短后再保存。");
  const snapshot = await readAnchorSnapshot(ctx, true);
  const anchor = requireAnchor(snapshot, input.sourceId);
  if (anchor.revision !== input.sourceRevision) throw new AnchorError("来源资料已更新，请先查看当前版本再保存引用。");
  if (input.targetId === input.sourceId || !snapshot.entities.some(entity => entity.id === input.targetId)) throw new AnchorError("请选择当前方案中另一个已保存的目标节点。");
  const allowed = input.role === "text" && anchor.kind !== "voice" || input.role === ({ prop: "object", pose: "composition", voice: "audio" } as const)[anchor.kind];
  if (!allowed) throw new AnchorError("参考用途与当前道具、站位图或音频类型不匹配。");
  const selected = anchor.takes.find(take => take.selected);
  if (input.role !== "text" && (!selected || input.takeId !== selected.id)) throw new AnchorError("请先采用并核对当前参考素材，来源变更后不能沿用旧选择。");
  if (input.role === "text" && !anchor.content.trim()) throw new AnchorError("文本引用需要先保存具体说明。");
  if (!["fixed", "current"].includes(input.policy)) throw new AnchorError("请选择固定版本或跟随当前版本。");
  const prior = input.bindingId ? snapshot.referenceBindings?.find(binding => binding.id === input.bindingId && binding.spec.sourceEntityId === anchor.id) : undefined;
  if (input.bindingId && (!prior || prior.revision !== input.bindingRevision || prior.spec.status === "removed")) throw new AnchorError("这条引用已变化，请刷新后核对。");
  const id = prior?.id ?? crypto.randomUUID();
  const spec: ReferenceSpec = { sourceEntityId: anchor.id, targetEntityId: input.targetId, name: input.name.trim(), role: input.role, versionPolicy: input.policy, ...(input.policy === "fixed" && selected ? { takeId: selected.id } : {}), sourceRevision: anchor.revision, polarity: "include", origin: "manual", status: "confirmed", explanation: input.explanation, priority: 50, range: { kind: "whole" } };
  await submitAnchorCommand(ctx, { type: prior ? "reference.update" : "reference.bind", targetId: anchor.id, entityIds: [anchor.id, input.targetId], expected: { [anchor.id]: anchor.revision, ...(prior ? { [prior.id]: prior.revision } : {}) }, payload: { id, spec } });
  return id;
}
export async function removeAnchorReference(ctx: AnchorContext, sourceId: string, bindingId: string, revision: number) {
  const snapshot = await readAnchorSnapshot(ctx, true);
  requireAnchor(snapshot, sourceId);
  const binding = snapshot.referenceBindings?.find(binding => binding.id === bindingId && binding.spec.sourceEntityId === sourceId);
  if (!binding || binding.revision !== revision) throw new AnchorError("引用已变化，请刷新后核对。");
  if (binding.spec.status === "removed") return;
  await submitAnchorCommand(ctx, { type: "reference.delete", targetId: sourceId, entityIds: [sourceId, ...(binding.spec.targetEntityId ? [binding.spec.targetEntityId] : [])], expected: { [bindingId]: binding.revision }, payload: { id: bindingId } });
}

/** Target-side removal remains available after the source prop has been deleted. */
export async function removeShotPropReference(ctx: AnchorContext, targetId: string, bindingId: string, revision: number) {
  const snapshot = await readAnchorSnapshot(ctx, true);
  const target = snapshot.entities.find(entity => entity.id === targetId && entity.type === "shot");
  const row = shotPropReferenceRows(snapshot, snapshot.referenceBindings ?? [], targetId).find(row => row.binding.id === bindingId);
  if (!target || !row || row.binding.revision !== revision) throw new AnchorError("本镜或道具引用已变化，请重新读取后核对。");
  if (row.binding.spec.status === "removed") return;
  await submitAnchorCommand(ctx, { type: "reference.delete", targetId, entityIds: [targetId], expected: { [bindingId]: revision, [targetId]: target.revision }, payload: { id: bindingId } });
}

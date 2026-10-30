import type { Session } from "./types";
import { libraryAssetSourceProject, loadLibrarySnapshot } from "./media-library";
import { snapshotCandidates, snapshotReferences, snapshotToProject } from "./mapping";
import { PROJECT_REFERENCE_NAME, projectAssetBindings, projectReferenceRemovalPlan } from "./project-asset-references";
import { inspectAnchorOperation, listAnchorOperations, submitAnchorCommand, type AnchorContext } from "./workspace-anchors";
import type { WorkspaceAsset } from "./workspace-assets";
import type { ProjectReference } from "@/lib/studio";
import type { ProjectStore } from "./store";
import type { Project } from "@/lib/studio";

export const projectLibraryHash = (projectId?: string) => projectId ? `#assets/${encodeURIComponent(projectId)}` : "#assets";
export async function projectAssetReferenceId(projectId: string, branchId: string, sourceId: string): Promise<string> {
  const hash = new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(`orafo:project-image-reference:v1:${projectId}:${branchId}:${sourceId}`)));
  hash[6] = (hash[6] & 15) | 128;
  hash[8] = (hash[8] & 63) | 128;
  const hex = [...hash.slice(0, 16)].map(value => value.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}
export function projectLibraryHashId(hash: string): string | null {
  if (hash === "#assets" || hash === "#assets/") return "";
  const found = hash.match(/^#assets\/([a-f0-9-]{36})$/i);
  return found ? found[1] : null;
}

/** Fixed nav entry for 项目素材库 (explore+mine). Empty id opens the picker via #assets/. */
export function projectAssetLibraryEntryHash(projectId?: string): string {
  const id = (projectId || "").trim();
  if (/^[a-f0-9-]{36}$/i.test(id)) return projectLibraryHash(id);
  return "#assets/";
}

export async function loadProjectAssetLibrary(projectId: string, allowedIds: readonly string[], isCurrent: () => boolean = () => true) {
  if (!isCurrent()) throw new Error("账号、工作室或素材来源已切换，请重新读取。");
  if (!allowedIds.includes(projectId)) throw new Error("请先选择当前工作室中有权查看的项目。");
  const snapshot = await loadLibrarySnapshot(projectId);
  if (!isCurrent()) throw new Error("账号、工作室或素材来源已切换，请重新读取。");
  if (snapshot.project.id !== projectId) throw new Error("素材来源项目无法核对，请重新选择项目。");
  return { snapshot, project: snapshotToProject(snapshot).project, candidates: snapshotCandidates(snapshot) };
}

export async function openProjectAssetCanvas(store: Pick<ProjectStore, "refresh" | "load">, projectId: string, isCurrent: () => boolean, onOpen: (project: Project) => void): Promise<void> {
  const assertScope = () => { if (!isCurrent()) throw new Error("素材来源或页面已切换，本次打开已结束。"); };
  assertScope();
  await store.refresh(projectId);
  assertScope();
  const project = await store.load(projectId);
  assertScope();
  if (project.id !== projectId) throw new Error("返回的项目无法核对，本次没有打开。");
  onOpen(project);
}

// Call immediately before dispatch with the complete references captured for the
// user's current confirmation. A new snapshot may invalidate that confirmation;
// it must never silently replace its source assets or fixed binding versions.
export async function assertCurrentProjectReferences(projectId: string, branchId: string, expectedRefs: readonly ProjectReference[]): Promise<void> {
  if (expectedRefs.length > 3) throw new Error("当前项目超过3张参考图，请先解除多余参考，再重新确认。");
  const snapshot = await loadLibrarySnapshot(projectId);
  if (snapshot.project.id !== projectId || snapshot.project.branchId !== branchId) throw new Error("项目方案或素材权限已变化，请刷新并重新确认参考图。");
  const current = snapshotReferences(snapshot);
  if (current.length > 3) throw new Error("当前项目超过3张参考图，请先解除多余参考，再重新确认。");
  const identity = (refs: readonly ProjectReference[]) => refs.map(row => {
    const version = row.sourceVersion;
    if (!version || !Number.isSafeInteger(version.entityRevision) || version.entityRevision < 1 || !Number.isSafeInteger(version.takeRevision) || version.takeRevision < 1 || !/^[a-f0-9]{64}$/i.test(version.sha256)
      || (!!version.bindingId !== (Number.isSafeInteger(version.bindingRevision) && (version.bindingRevision ?? 0) > 0))
      || (!!version.legacyBoardItemId !== (Number.isSafeInteger(version.legacyBoardItemRevision) && (version.legacyBoardItemRevision ?? 0) > 0)) || !!version.bindingId === !!version.legacyBoardItemId) throw new Error("参考图缺少可核对的原件版本，请刷新并重新确认。");
    return [row.entityId, row.takeId, row.assetId, version.entityRevision, version.takeRevision, version.sha256.toLowerCase(), version.bindingId ?? "", version.bindingRevision ?? 0, version.legacyBoardItemId ?? "", version.legacyBoardItemRevision ?? 0];
  });
  if (JSON.stringify(identity(current)) !== JSON.stringify(identity(expectedRefs))) throw new Error("参考图、固定绑定版本或原件已变化，请刷新并重新确认；本次没有发送。");
}

export async function setProjectAssetReference(input: { session: Session; projectId: string; branchId: string; asset: WorkspaceAsset; enabled: boolean }) {
  const snapshot = await loadLibrarySnapshot(input.projectId);
  if (snapshot.project.id !== input.projectId || snapshot.project.branchId !== input.branchId) throw new Error("项目方案已切换，请重新读取素材后再操作。");
  const take = snapshot.takes.find(row => row.id === input.asset.takeId && row.entityId === input.asset.cardId && row.assetId === input.asset.assetId && row.status !== "rejected");
  const entity = snapshot.entities.find(row => row.id === input.asset.cardId);
  const asset = snapshot.assets.find(row => row.id === take?.assetId && (row.mimeType === "image/png" || row.mimeType === "image/jpeg"));
  if (!take || !entity || !asset) throw new Error("请选择当前项目中可核对原件和版本的 PNG 或 JPEG 图片。");
  const owner = libraryAssetSourceProject(snapshot, asset.id);
  if (input.enabled && owner && owner !== input.projectId) throw new Error("原著跨工程原件仅支持本集具体镜头的固定道具引用，不能设为子工程全局参考。请在创作参考中核对原著来源。");
  const ctx: AnchorContext = { session: input.session, projectId: input.projectId, branchId: input.branchId };
  const bindings = projectAssetBindings(snapshot);
  const sameSource = bindings.filter(row => row.sourceId === entity.id);
  if (!input.enabled) {
    const plan = projectReferenceRemovalPlan(snapshot, entity.id, asset.id);
    if (!plan.bindings.length && !plan.legacy.length) throw new Error("这条项目参考已变化，请刷新后核对。");
    await deleteProjectAssetReferences(ctx, plan);
    return;
  }
  if (sameSource.length > 1) throw new Error(`这个来源存在${sameSource.length}条重复参考，请先明确解除这些参考，再重新选择。`);
  const stableId = await projectAssetReferenceId(input.projectId, input.branchId, entity.id);
  const slot = snapshot.referenceBindings?.find(row => row.id === stableId);
  if (slot && (slot.spec.sourceEntityId !== entity.id || slot.spec.targetEntityId || !slot.spec.name.startsWith(PROJECT_REFERENCE_NAME) || slot.spec.role !== "object" || slot.spec.range.kind !== "whole")) throw new Error("项目参考身份无法核对，本次没有修改。");
  const existing = sameSource[0] ?? (slot ? { id: slot.id, revision: slot.revision, assetId: "", takeId: "" } : undefined);
  if (existing?.assetId === asset.id && existing.takeId === take.id) return;
  const others = snapshotReferences(snapshot).filter(row => row.entityId !== entity.id);
  if (others.length >= 3) throw new Error("当前项目已有3张参考图，请先解除一张后再选择。");
  await submitAnchorCommand(ctx, {
    type: existing ? "reference.update" : "reference.bind", targetId: entity.id, entityIds: [entity.id],
    expected: { [entity.id]: entity.revision, ...(existing ? { [existing.id]: existing.revision } : {}) },
    payload: { id: existing?.id ?? stableId, spec: { sourceEntityId: entity.id, name: `${PROJECT_REFERENCE_NAME}${(asset.name || entity.title).slice(0, 70)}`, role: "object", versionPolicy: "fixed", takeId: take.id, sourceRevision: entity.revision, polarity: "include", origin: "manual", status: "confirmed", explanation: "明确选用这份原件及版本作为项目图片参考；不改变候选采用，不调用模型。", priority: 50, range: { kind: "whole" } } },
  });
}

export async function removeProjectAssetReference(session: Session, projectId: string, branchId: string, sourceId: string) {
  const snapshot = await loadLibrarySnapshot(projectId);
  if (snapshot.project.id !== projectId || snapshot.project.branchId !== branchId) throw new Error("项目方案已切换，请刷新后再解除参考。");
  const plan = projectReferenceRemovalPlan(snapshot, sourceId);
  if (!plan.bindings.length && !plan.legacy.length) return false;
  await deleteProjectAssetReferences({ session, projectId, branchId }, plan);
  return true;
}

async function deleteProjectAssetReferences(ctx: AnchorContext, plan: ReturnType<typeof projectReferenceRemovalPlan>) {
  for (const binding of plan.bindings) await submitAnchorCommand(ctx, { type: "reference.delete", targetId: binding.sourceId, entityIds: [binding.sourceId], expected: { [binding.id]: binding.revision }, payload: { id: binding.id } });
  for (const legacy of plan.legacy) await submitAnchorCommand(ctx, { type: "board.item.delete", targetId: legacy.entityId, entityIds: [legacy.entityId], expected: { [legacy.boardItemId]: legacy.boardItemRevision }, payload: { id: legacy.boardItemId } });
  const latest = await loadLibrarySnapshot(ctx.projectId);
  if (latest.project.id !== ctx.projectId || latest.project.branchId !== ctx.branchId) throw new Error("项目方案已切换，请重新核对解除结果。");
  if (snapshotReferences(latest).some(row => plan.assetIds.includes(row.assetId))) throw new Error("这份原件仍有项目参考，尚未全部解除。请刷新后继续核对。");
}

export async function recoverProjectAssetOperations(session: Session, projectId: string, branchId: string) {
  const ctx = { session, projectId, branchId };
  const pending = listAnchorOperations(ctx).filter(row => row.kind === "command" && (row.type.startsWith("reference.") || row.type === "board.item.delete") && (row.state === "submitting" || row.state === "unknown"));
  for (const operation of pending) await inspectAnchorOperation(ctx, operation);
  return pending.length;
}

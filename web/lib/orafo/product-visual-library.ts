import type { ProductSourceSnapshot } from "./product-visual-source";
import type { ProductVisualScope } from "./product-visual";

export type ProductVisualLibraryChoice = { sourceEntityId: string; sourceTakeId: string; assetId: string; sha256: string; title: string; name: string; selected: boolean };
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
function rowInScope(row: object, scope: ProductVisualScope) {
  const fields = row as Record<string, unknown>;
  return (["workspaceId", "projectId", "branchId"] as const).every(key => fields[key] === undefined || fields[key] === scope[key]);
}

/** The Snapshot is branch-scoped; Assets additionally retain their real project owner. */
export function productVisualLibraryChoices(scope: ProductVisualScope, snapshot: ProductSourceSnapshot | null, productId: string): ProductVisualLibraryChoice[] {
  if (!snapshot || snapshot.project.id !== scope.projectId || snapshot.project.branchId !== scope.branchId || !rowInScope(snapshot.project, scope)) return [];
  const target = snapshot.entities.find(row => row.id === productId && row.type === "product" && rowInScope(row, scope));
  if (!target) return [];
  const existing = new Set(snapshot.takes.filter(row => row.entityId === productId && row.status !== "rejected").map(row => row.assetId));
  return snapshot.takes.flatMap(take => {
    if (!uuid.test(take.id) || take.entityId === productId || take.status === "rejected" || !rowInScope(take, scope) || existing.has(take.assetId)) return [];
    const source = snapshot.entities.find(row => row.id === take.entityId && rowInScope(row, scope));
    const asset = snapshot.assets.find(row => row.id === take.assetId);
    if (!source || !asset || asset.projectId !== scope.projectId || !rowInScope(asset, scope) || !uuid.test(asset.id) || !["image/png", "image/jpeg"].includes(asset.mimeType ?? "") || !/^[a-f0-9]{64}$/i.test(asset.sha256 ?? "")) return [];
    return [{ sourceEntityId: source.id, sourceTakeId: take.id, assetId: asset.id, sha256: asset.sha256!, title: source.title, name: take.label || asset.name || "项目原件", selected: take.selected }];
  });
}

/** The only write is the explicit original Take reuse; adoption remains another user action. */
export async function associateProductVisualLibraryCandidate(input: { scope: ProductVisualScope; snapshot: ProductSourceSnapshot | null; productId: string; sourceTakeId: string; current: () => boolean; reuse: (productId: string, sourceTakeId: string) => Promise<unknown>; refresh: () => Promise<unknown> }): Promise<void> {
  const check = () => { if (!input.current()) throw new Error("已离开原商品来源，没有继续更新其他工程。"); };
  check();
  if (!productVisualLibraryChoices(input.scope, input.snapshot, input.productId).some(row => row.sourceTakeId === input.sourceTakeId)) throw new Error("原选择不再是本项目可关联的原件，请刷新后明确重新选择。");
  await input.reuse(input.productId, input.sourceTakeId); check();
  await input.refresh(); check();
}

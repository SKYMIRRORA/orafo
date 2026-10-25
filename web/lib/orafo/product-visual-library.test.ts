import { describe, expect, it, vi } from "vitest";
import { associateProductVisualLibraryCandidate, productVisualLibraryChoices } from "./product-visual-library";
import type { ProductSourceSnapshot } from "./product-visual-source";
import type { ProductVisualScope } from "./product-visual";
const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const scope: ProductVisualScope = { workspaceId: id(1), actorId: id(2), projectId: id(3), branchId: id(4) };
const target = id(5), source = id(6), take = id(7), asset = id(8), sha = "a".repeat(64);
function fixture(): ProductSourceSnapshot {
  return { project: { id: scope.projectId, branchId: scope.branchId }, entities: [{ id: target, type: "product", title: "目标商品", revision: 1 }, { id: source, type: "reference", title: "已上传原图", revision: 1 }], takes: [{ id: take, entityId: source, assetId: asset, selected: false, status: "candidate", revision: 1 }], assets: [{ id: asset, workspaceId: scope.workspaceId, projectId: scope.projectId, mimeType: "image/png", sha256: sha, name: "original.png" }] } as unknown as ProductSourceSnapshot;
}
describe("same-project product originals", () => {
  it("offers a real unselected source Take without copying or treating it as adopted", () => {
    const snap = fixture(); expect(productVisualLibraryChoices(scope, snap, target)).toEqual([{ sourceEntityId: source, sourceTakeId: take, assetId: asset, sha256: sha, title: "已上传原图", name: "original.png", selected: false }]); expect(snap.takes[0].selected).toBe(false);
  });
  it.each(["foreign-project", "foreign-workspace", "foreign-branch", "rejected", "missing-source", "bad-sha", "wrong-media", "no-owner"])("excludes %s originals", reason => {
    const snap = fixture();
    if (reason === "foreign-project") snap.assets[0].projectId = id(90);
    if (reason === "foreign-workspace") snap.assets[0].workspaceId = id(90);
    if (reason === "foreign-branch") Object.assign(snap.takes[0], { branchId: id(90) });
    if (reason === "rejected") snap.takes[0].status = "rejected";
    if (reason === "missing-source") snap.entities = snap.entities.filter(row => row.id !== source);
    if (reason === "bad-sha") snap.assets[0].sha256 = "";
    if (reason === "wrong-media") snap.assets[0].mimeType = "image/webp";
    if (reason === "no-owner") delete snap.assets[0].projectId;
    expect(productVisualLibraryChoices(scope, snap, target)).toEqual([]);
  });
  it("never borrows the first original for a stale target or another branch", () => {
    const snap = fixture(); expect(productVisualLibraryChoices(scope, snap, id(90))).toEqual([]); expect(productVisualLibraryChoices({ ...scope, branchId: id(90) }, snap, target)).toEqual([]);
  });
  it("omits assets already available as a candidate or adopted Take on this product", () => {
    const snap = fixture(); snap.takes.push({ ...snap.takes[0], id: id(10), entityId: target }); expect(productVisualLibraryChoices(scope, snap, target)).toEqual([]);
  });
  it("keeps only the explicit original reuse, with no upload or adoption callback", async () => {
    const reuse = vi.fn(async () => {}), refresh = vi.fn(async () => {});
    await associateProductVisualLibraryCandidate({ scope, snapshot: fixture(), productId: target, sourceTakeId: take, current: () => true, reuse, refresh });
    expect(reuse).toHaveBeenCalledExactlyOnceWith(target, take); expect(refresh).toHaveBeenCalledOnce();
  });
  it("rejects a disappeared selected source instead of silently taking another one", async () => {
    const reuse = vi.fn(async () => {}), refresh = vi.fn(async () => {});
    await expect(associateProductVisualLibraryCandidate({ scope, snapshot: fixture(), productId: target, sourceTakeId: id(90), current: () => true, reuse, refresh })).rejects.toThrow("重新选择"); expect(reuse).not.toHaveBeenCalled(); expect(refresh).not.toHaveBeenCalled();
  });
  it("does not refresh a new project after the old reuse was already accepted", async () => {
    let finish!: () => void, current = true; const pending = new Promise<void>(resolve => { finish = resolve; }), refresh = vi.fn(async () => {});
    const task = associateProductVisualLibraryCandidate({ scope, snapshot: fixture(), productId: target, sourceTakeId: take, current: () => current, reuse: () => pending, refresh });
    current = false; finish(); await expect(task).rejects.toThrow("已离开"); expect(refresh).not.toHaveBeenCalled();
  });
});

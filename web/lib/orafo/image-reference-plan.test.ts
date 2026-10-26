import { afterEach, describe, expect, it, vi } from "vitest";
import { ids, posterIds, snapshotFixture, withPoster } from "./fixtures";
import { ProjectProduction, type ProductionDeps } from "./production";
import { assertSameImageReferencePlan, imageReferencePlanQuoteItems } from "./image-reference-plan";
import { PROMPT_RECIPES, writeRecipe } from "./node-look";
import type { Snapshot } from "./types";

const producers: ProjectProduction[] = [];
afterEach(() => { for (const producer of producers.splice(0)) producer.dispose(); });
function harness(snapshot: Snapshot) {
  snapshot.assets.forEach(asset => { asset.sha256 = "a".repeat(64); });
  const api = { createImageRun: vi.fn(async (input: Parameters<ProductionDeps["api"]["createImageRun"]>[0]) => ({ id: input.id, state: "queued", planRevision: 1, modality: "image", goal: input.goal, size: input.size, referenceAssetIds: input.referenceAssetIds, referenceFence: input.referenceFence, scope: { projectId: ids.project, branchId: ids.branch, objectIds: [input.targetObjectId] }, createdAt: "2026-10-23T00:00:00Z", updatedAt: "2026-10-23T00:00:00Z" })), listRuns: vi.fn(async () => []), cancelRun: vi.fn(), resumeRun: vi.fn() } satisfies ProductionDeps["api"];
  const ensure = vi.fn(async () => undefined);
  const producer = new ProjectProduction({ projectId: ids.project, branchId: ids.branch, api, ensure, refresh: vi.fn(), storage: { getItem: () => null, setItem: vi.fn() } });
  producer.setSnapshot(snapshot); producers.push(producer);
  return { producer, api, ensure };
}

describe("one actual reference plan for quote, confirmation and dispatch", () => {
  it("does not silently replace confirmed global G with legacy shot linked C", async () => {
    const snapshot = snapshotFixture();
    Object.assign(snapshot.takes.find(row => row.id === ids.takeUpload)!, { entityId: ids.char1, selected: true });
    const { producer, api, ensure } = harness(snapshot);
    const global = producer.references();
    expect(global.map(row => row.assetId)).toEqual([ids.assetRef]);
    await expect(producer.generate({ cardId: ids.shot1, goal: "测试", size: "1024x1024", count: 1, referenceAssetIds: [ids.assetRef], referenceSnapshot: global })).rejects.toThrow("本批确认");
    expect(ensure).not.toHaveBeenCalled();
    expect(api.createImageRun).not.toHaveBeenCalled();
    const plan = producer.planImageReferences(ids.shot1, "拆信", true);
    expect(plan.assetIds).toEqual([ids.assetUpload]);
    const quote = imageReferencePlanQuoteItems({ ratio: "1:1", count: 1, cards: [{ id: ids.shot1, kind: "shot" }], plans: { [ids.shot1]: plan } });
    expect(quote[0].referenceImages).toBe(plan.assetIds.length);
    await producer.generate({ cardId: ids.shot1, goal: "测试", size: "1024x1024", count: 1, referenceAssetIds: plan.assetIds, referenceSnapshot: plan.sourceSnapshot });
    expect(api.createImageRun.mock.calls[0][0].referenceAssetIds).toEqual([ids.assetUpload]);
    expect(() => producer.planImageReferences(ids.shot1, "拆信", false)).toThrow("需要已采用");
    await expect(producer.generate({ cardId: ids.shot1, goal: "不使用参考", size: "1024x1024", count: 1, referenceAssetIds: [], referenceSnapshot: [] })).rejects.toThrow("本批确认");
    expect(api.createImageRun).toHaveBeenCalledTimes(1);
  });

  it("keeps the five-image reference quote but refuses unsupported single-card admission without child fallback", async () => {
    const snapshot = withPoster(snapshotFixture());
    const prompt = writeRecipe("夜里。", PROMPT_RECIPES.find(row => row.id === "after3")!, 400).text;
    const { producer, api } = harness(snapshot);
    const pendingPlan = structuredClone(producer.planImageReferences(posterIds.id, prompt, true));
    expect(pendingPlan.assetIds).toEqual([posterIds.asset, ids.assetRef]);
    const quote = imageReferencePlanQuoteItems({ ratio: "1:1", count: 5, cards: [{ id: posterIds.id, kind: "shot" }], plans: { [posterIds.id]: pendingPlan } });
    expect(quote.map(row => row.calls)).toEqual([4, 1]);
    expect(quote.every(row => row.referenceImages === 2)).toBe(true);
    const another = producer.planImageReferences(ids.char1, "普通人物", true);
    const perCard = imageReferencePlanQuoteItems({ ratio: "1:1", count: 2, cards: [{ id: posterIds.id, kind: "shot" }, { id: ids.char1, kind: "character" }], plans: { [posterIds.id]: pendingPlan, [ids.char1]: another } });
    expect(perCard.map(row => row.referenceImages)).toEqual([2, 1]);
    assertSameImageReferencePlan(pendingPlan, producer.planImageReferences(posterIds.id, prompt, true));
    await expect(producer.generate({ cardId: posterIds.id, goal: "测试", size: "1024x1024", count: 5, referenceAssetIds: pendingPlan.assetIds, referenceSnapshot: pendingPlan.sourceSnapshot })).rejects.toThrow("只支持2至4张");
    expect(api.createImageRun).not.toHaveBeenCalled();
    // Single-image routing still freezes both own A and global G.
    await producer.generate({ cardId: posterIds.id, goal: "测试", size: "1024x1024", count: 1, referenceAssetIds: pendingPlan.assetIds, referenceSnapshot: pendingPlan.sourceSnapshot });
    expect(api.createImageRun).toHaveBeenCalledTimes(1);
    for (const [sent] of api.createImageRun.mock.calls) {
      expect(sent.referenceAssetIds).toEqual([posterIds.asset, ids.assetRef]);
      expect(sent.referenceFence?.references.map(row => row.assetId)).toEqual(pendingPlan.assetIds);
    }
    snapshot.takes.find(row => row.id === posterIds.take)!.revision++;
    producer.setSnapshot(snapshot);
    expect(() => assertSameImageReferencePlan(pendingPlan, producer.planImageReferences(posterIds.id, prompt, true))).toThrow("来源版本已改变");
  });
});

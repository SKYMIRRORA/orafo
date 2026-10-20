import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ProjectProduction, type ProductionDeps } from "./production";
import { OrafoApiError } from "./http";
import { ids, snapshotFixture } from "./fixtures";
import { imageRequestJournalKey, readImageRequestJournal } from "./image-request-journal";
import type { RunRow } from "./runtime";

const owner = { userId: "10000000-0000-4000-8000-000000000001", workspaceId: "20000000-0000-4000-8000-000000000001" };
const scope = { ...owner, projectId: ids.project, branchId: ids.branch };
const request = { cardId: ids.char1, goal: "同一角色，单横向方窗", size: "16:9", referenceAssetIds: [] as string[], imageCapabilityId: "image.multireference" as const, count: 1 };
const active: ProjectProduction[] = [];
const at = "2026-10-18T10:00:00Z";
type Input = Parameters<ProductionDeps["api"]["createImageRun"]>[0];
function server(input: Input): RunRow { return { id: input.id, state: "queued", planRevision: 1, modality: "image", scope: { projectId: input.projectId, branchId: input.branchId, objectIds: [input.targetObjectId] }, goal: input.goal, size: input.size, referenceAssetIds: input.referenceAssetIds, imageCapabilityId: input.imageCapabilityId, createdAt: at, updatedAt: at, result: null }; }
function fixture(storageOverride?: Pick<Storage, "getItem" | "setItem">) {
  const values = new Map<string, string>();
  const storage = storageOverride ?? { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); } };
  const api = { createImageRun: vi.fn(async (input: Input) => server(input)), listRuns: vi.fn(async () => [] as RunRow[]), getRun: vi.fn(async (_id: string): Promise<RunRow> => { throw new OrafoApiError(404, { code: "NOT_FOUND", message: "not yet visible" }); }), cancelRun: vi.fn(async (): Promise<void> => undefined), resumeRun: vi.fn(async (): Promise<void> => undefined) };
  const ensure = vi.fn(async (_id: string) => undefined), refresh = vi.fn(async () => undefined);
  const deps: ProductionDeps = { projectId: ids.project, branchId: ids.branch, journalOwner: owner, api, storage, ensure, refresh };
  const production = new ProjectProduction(deps); active.push(production);
  return { production, deps, api, storage, values, ensure, refresh };
}
beforeEach(() => vi.useFakeTimers());
afterEach(() => { for (const production of active.splice(0)) production.dispose(); vi.useRealTimers(); });

describe("explicit image channel durable identity", () => {
  it("persists owner/project/branch and submitting intent before the exact one create call", async () => {
    const f = fixture();
    f.api.createImageRun.mockImplementation(async input => {
      const rows = readImageRequestJournal(scope, f.storage);
      expect(rows).toHaveLength(1); expect(rows[0]).toMatchObject({ id: input.id, referenceAssetIds: [], imageSubmissionState: "submitting", imageCapabilityId: "image.multireference", imageJournalScope: scope, imageRequest: { id: input.id, modality: "image", mode: "delegate", budget: { maxSteps: 1, maxImages: 1 } } });
      expect(rows[0].imageRequest).not.toHaveProperty("referenceAssetIds");
      return server(input);
    });
    await f.production.generate(request);
    expect(f.api.createImageRun).toHaveBeenCalledOnce(); expect(f.ensure).toHaveBeenCalledWith(ids.char1);
    expect(f.api.createImageRun.mock.calls[0][0]).toMatchObject({ imageCapabilityId: "image.multireference", referenceAssetIds: [], targetObjectId: ids.char1, goal: request.goal });
    expect(readImageRequestJournal(scope, f.storage)[0].imageSubmissionState).toBe("accepted");
    expect(f.values.has(imageRequestJournalKey(scope))).toBe(true);
  });
  it.each([0, 500, 503])("keeps status%s unknown on the original UUID; retry/reload use GET only", async status => {
    const f = fixture(); f.api.createImageRun.mockRejectedValue(new OrafoApiError(status, { code: "UNAVAILABLE", message: "ambiguous response" }));
    await f.production.generate(request); const original = f.api.createImageRun.mock.calls[0][0];
    expect(readImageRequestJournal(scope, f.storage)[0]).toMatchObject({ id: original.id, imageSubmissionState: "unknown", state: "waiting_external" });
    await f.production.retry(original.id);
    expect(f.api.cancelRun).not.toHaveBeenCalled(); expect(f.api.createImageRun).toHaveBeenCalledOnce(); expect(f.api.getRun).toHaveBeenCalledWith(original.id);
    f.production.dispose(); const restored = new ProjectProduction(f.deps); active.push(restored); await restored.start();
    expect(restored.pendingImageRuns().map(run => run.id)).toEqual([original.id]);
    expect(f.api.createImageRun).toHaveBeenCalledOnce(); expect(f.api.cancelRun).not.toHaveBeenCalled();
    await expect(restored.generate(request)).rejects.toThrow("待核对"); expect(f.api.createImageRun).toHaveBeenCalledOnce();
  });
  it("does not reinterpret a mismatched original GET as permission to send again", async () => {
    const f = fixture(); f.api.createImageRun.mockRejectedValue(new Error("receipt lost")); await f.production.generate(request);
    const original = f.api.createImageRun.mock.calls[0][0]; f.api.getRun.mockResolvedValue({ ...server(original), imageCapabilityId: "image.generate" });
    await f.production.retry(original.id); expect(f.api.createImageRun).toHaveBeenCalledOnce(); expect(f.api.cancelRun).not.toHaveBeenCalled();
    expect(readImageRequestJournal(scope, f.storage)[0].imageCapabilityId).toBe("image.multireference");
  });
  it("records preparation failure as not_sent and sends zero requests", async () => {
    const f = fixture(); f.ensure.mockRejectedValue(new Error("entity was not saved")); await f.production.generate(request);
    expect(f.api.createImageRun).not.toHaveBeenCalled(); expect(readImageRequestJournal(scope, f.storage)[0]).toMatchObject({ state: "failed", imageSubmissionState: "not_sent" });
  });
  it("rejects a failed initial durable write before ensure or POST", async () => {
    const f = fixture({ getItem: () => null, setItem: () => { throw new Error("quota"); } });
    await expect(f.production.generate(request)).rejects.toThrow("quota"); expect(f.ensure).not.toHaveBeenCalled(); expect(f.api.createImageRun).not.toHaveBeenCalled();
  });
  it("does not POST when the durable submitting barrier fails", async () => {
    const data = new Map<string, string>(); const f = fixture({ getItem: key => data.get(key) ?? null, setItem: (key, value) => { if (value.includes('"imageSubmissionState":"submitting"')) throw new Error("lost durable barrier"); data.set(key, value); } });
    await f.production.generate(request); expect(f.api.createImageRun).not.toHaveBeenCalled(); expect(readImageRequestJournal(scope, f.storage)[0].imageSubmissionState).toBe("not_sent");
  });
  it("rejects linked first-frame references on explicit ordinary image.generate instead of stripping them", async () => {
    const f = fixture(), snapshot = snapshotFixture();
    snapshot.takes.push({ id: ids.takeRef, entityId: ids.char1, assetId: ids.assetRef, selected: true, revision: 1, createdAt: at });
    snapshot.assets.push({ id: ids.assetRef, mimeType: "image/png" }); f.production.setSnapshot(snapshot);
    await expect(f.production.generate({ ...request, cardId: ids.shot1, referenceAssetIds: [ids.assetRef], imageCapabilityId: "image.generate" })).rejects.toThrow("通道与实际参考");
    expect(f.api.createImageRun).not.toHaveBeenCalled();
    await f.production.generate({ ...request, cardId: ids.shot1, referenceAssetIds: [ids.assetRef] });
    expect(f.api.createImageRun.mock.calls[0][0]).toMatchObject({ imageCapabilityId: "image.multireference", referenceAssetIds: [ids.assetRef] });
  });
  it("freezes all three confirmed references in order and rejects drift before POST", async () => {
    const f = fixture(), snapshot = snapshotFixture();
    const u = (n: number) => `d0000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
    const refs = [u(1), u(2), u(3)];
    for (const [index, entityId] of [ids.char1, ids.char2, ids.scene].entries()) {
      snapshot.assets.push({ id: refs[index], mimeType: "image/png" }); snapshot.takes.push({ id: u(index + 11), entityId, assetId: refs[index], selected: true, revision: 1, createdAt: at });
    }
    snapshot.relations.push({ id: u(21), sourceId: ids.char2, targetId: ids.shot1, type: "character_in_shot", revision: 1 }, { id: u(22), sourceId: ids.scene, targetId: ids.shot1, type: "location_in_shot", revision: 1 });
    f.production.setSnapshot(snapshot);
    await expect(f.production.generate({ ...request, cardId: ids.shot1, referenceAssetIds: [...refs].reverse() })).rejects.toThrow();
    expect(f.api.createImageRun).not.toHaveBeenCalled();
    await f.production.generate({ ...request, cardId: ids.shot1, referenceAssetIds: refs });
    const input = f.api.createImageRun.mock.calls[0][0]; expect(input.referenceAssetIds).toEqual(refs);
    expect(readImageRequestJournal(scope, f.storage)[0]).toMatchObject({ referenceAssetIds: refs, imageRequest: { referenceAssetIds: refs } });
    f.api.getRun.mockResolvedValue(server(input)); await f.production.start();
    expect(f.api.getRun).toHaveBeenCalledWith(input.id); expect(readImageRequestJournal(scope, f.storage)[0].referenceAssetIds).toEqual(refs); expect(f.api.createImageRun).toHaveBeenCalledOnce();
  });
  it("serializes concurrent same-card explicit generation into one original identity", async () => {
    const f = fixture(); const result = await Promise.allSettled([f.production.generate(request), f.production.generate(request)]);
    expect(result.filter(row => row.status === "fulfilled")).toHaveLength(1); expect(f.api.createImageRun).toHaveBeenCalledOnce(); expect(readImageRequestJournal(scope, f.storage)).toHaveLength(1);
  });
});

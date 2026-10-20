import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from "vitest";
import { api, OrafoApiError } from "./http";
import { ids, snapshotFixture } from "./fixtures";
import { ensureFirstFrameVideoBinding, firstFrameVideoControls, readFirstFrameVideoReadiness, startFirstFrameVideoRun, type FirstFrameVideoReview } from "./first-frame-video";
import type { RunRow } from "./runtime";
import type { AnchorContext, ReferenceBindingRow } from "./workspace-anchors";

const scope = { projectId: ids.project, branchId: ids.branch, targetObjectId: ids.shot1 };
const ctx: AnchorContext = { projectId: ids.project, branchId: ids.branch, session: { role: "owner", csrfToken: "fixture", workspace: { id: ids.char1, name: "fixture", role: "owner" }, user: { id: ids.char2, name: "fixture", role: "owner" } } };
let snapshot = snapshotFixture();
let bindings: ReferenceBindingRow[];
let response: ReturnType<typeof reviewResponse>;
const created: RunRow = { id: ids.runNew, modality: "video", state: "queued", planRevision: 1, goal: "机器人等女孩", scope: { projectId: ids.project, branchId: ids.branch, objectIds: [ids.shot1] }, createdAt: "2026-10-18T00:00:00Z", updatedAt: "2026-10-18T00:00:00Z" };
function binding(): ReferenceBindingRow {
  return { id: ids.rel, revision: 3, spec: { sourceEntityId: ids.shot1, targetEntityId: ids.shot1, name: "本镜首帧", role: "firstFrame", versionPolicy: "fixed", takeId: ids.take, sourceRevision: 2, polarity: "include", origin: "manual", status: "confirmed", explanation: "作者选择", priority: 50, range: { kind: "whole" } } };
}
function reviewResponse() {
  return { ...scope, ready: true, briefDigest: "a".repeat(64), capability: { id: "video.first_frame", model: "MiniMax-H3", available: true, parameters: { prompt: { maxLength: 7000 }, durationSeconds: { minimum: 4, maximum: 15 }, resolution: { options: ["768P", "2K"] }, ratio: { options: ["adaptive"] } } }, unsupported: [] as unknown[], references: [{ selection: { bindingId: ids.rel, expectedRevision: 3 }, sourceMap: { bindingId: ids.rel, bindingRevision: 3, role: "firstFrame", versionPolicy: "fixed", sourceEntityId: ids.shot1, sourceEntityRevision: 2, takeId: ids.take, takeRevision: 2, assetId: ids.asset, sha256: "b".repeat(64), mimeType: "image/png", size: 1024, width: 1536, height: 864 } }] };
}
let request: MockInstance<typeof api.request>;
const posts = () => request.mock.calls.filter(call => call[0] === "POST");
const ready = async (): Promise<FirstFrameVideoReview> => {
  const value = await readFirstFrameVideoReadiness(scope);
  if (!value.ready) throw new Error(value.code);
  return value.review;
};
beforeEach(() => {
  const values = new Map<string, string>();
  vi.stubGlobal("localStorage", { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => values.set(key, value) });
  snapshot = snapshotFixture(); bindings = [binding()]; response = reviewResponse();
  request = vi.spyOn(api, "request").mockImplementation(async (method, path, body) => {
    if (method === "GET" && path.startsWith(`/projects/${ids.project}?`)) return snapshot as never;
    if (method === "GET" && path.startsWith("/runtime/reference-inputs?")) return response as never;
    if (method === "GET" && path.includes("/brief-context?")) return { input: { branchId: ids.branch }, bindings } as never;
    if (method === "POST" && path.endsWith("/commands")) {
      const command = body as { commandId: string; payload: ReferenceBindingRow };
      const next = { ...command.payload, revision: 1 };
      bindings = [next]; response.references[0].selection = { bindingId: next.id, expectedRevision: 1 }; response.references[0].sourceMap.bindingId = next.id; response.references[0].sourceMap.bindingRevision = 1;
      return { commandId: command.commandId, projectRevision: 3, revisions: {} } as never;
    }
    if (method === "POST" && path === "/runtime/runs") return created as never;
    throw new Error(`Unexpected fixture request ${method} ${path}`);
  });
});
afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); });

describe("adopted first-frame video tool", () => {
  it("reads the exact target/branch and refuses an unadopted image without a confirmed fixed binding", async () => {
    snapshot.takes.find(take => take.id === ids.take)!.selected = false;
    response.references = [];
    expect(await readFirstFrameVideoReadiness(scope)).toMatchObject({ ready: false, code: "FIRST_FRAME_NOT_ADOPTED" });
    expect(request).toHaveBeenCalledTimes(2); expect(posts()).toHaveLength(0);
    expect(request.mock.calls[0][1]).toBe(`/projects/${ids.project}?branchId=${ids.branch}`);
    snapshot.takes.find(take => take.id === ids.take)!.selected = true;
    snapshot.assets.find(asset => asset.id === ids.asset)!.mimeType = "video/mp4";
    expect(await ensureFirstFrameVideoBinding(ctx, ids.shot1)).toMatchObject({ ready: false, code: "FIRST_FRAME_NOT_ADOPTED" });
    expect(posts()).toHaveLength(0);
  });
  it("does not reinterpret a foreign branch, an old take binding, an unsupported input or an incomplete review", async () => {
    snapshot.project.branchId = ids.char1;
    await expect(readFirstFrameVideoReadiness(scope)).rejects.toMatchObject({ code: "SCOPE_CHANGED" });
    snapshot.project.branchId = ids.branch;
    response.references[0].sourceMap.takeId = ids.takeOld;
    expect(await readFirstFrameVideoReadiness(scope)).toMatchObject({ ready: false, code: "FIRST_FRAME_BINDING_REQUIRED" });
    response = reviewResponse(); response.unsupported = [{ reason: "fixture" }];
    expect(await readFirstFrameVideoReadiness(scope)).toMatchObject({ ready: false, code: "FIRST_FRAME_REVIEW_REQUIRED" });
    response = reviewResponse(); response.references[0].sourceMap.sha256 = "";
    expect(await readFirstFrameVideoReadiness(scope)).toMatchObject({ ready: false, code: "FIRST_FRAME_REVIEW_INVALID" });
    expect(posts()).toHaveLength(0);
  });
  it("creates an explicit fixed self binding from the adopted take, never from a URL or a new adoption", async () => {
    bindings = [];
    const flush = vi.fn().mockResolvedValue(undefined);
    expect(await ensureFirstFrameVideoBinding({ ...ctx, onBeforeMutation: flush }, ids.shot1)).toMatchObject({ ready: true });
    expect(flush).toHaveBeenCalledOnce();
    expect(posts()).toHaveLength(1);
    const command = posts()[0][2] as { type: string; expectedRevisions: Record<string, number>; payload: { spec: Record<string, unknown> } };
    expect(command.type).toBe("reference.bind");
    expect(command.expectedRevisions).toEqual({ [ids.shot1]: snapshot.entities.find(entity => entity.id === ids.shot1)!.revision });
    expect(command.payload.spec).toMatchObject({ sourceEntityId: ids.shot1, targetEntityId: ids.shot1, role: "firstFrame", takeId: ids.take, status: "confirmed", origin: "manual", versionPolicy: "fixed" });
    expect(JSON.stringify(command)).not.toContain("url");
    request.mockClear();
    await ensureFirstFrameVideoBinding(ctx, ids.shot1);
    expect(posts()).toHaveLength(0);
  });
  it("updates only its existing firstFrame binding with revision CAS, and refuses multiple candidates", async () => {
    bindings[0].spec.takeId = ids.takeOld;
    await ensureFirstFrameVideoBinding(ctx, ids.shot1);
    expect(posts()[0][2]).toMatchObject({ type: "reference.update", payload: { id: ids.rel, spec: { takeId: ids.take } }, expectedRevisions: { [ids.rel]: 3, [ids.shot1]: snapshot.entities.find(entity => entity.id === ids.shot1)!.revision } });
    request.mockClear(); bindings = [binding(), { ...binding(), id: ids.char1 }];
    expect(await ensureFirstFrameVideoBinding(ctx, ids.shot1)).toMatchObject({ ready: false, code: "FIRST_FRAME_BINDING_AMBIGUOUS" });
    expect(posts()).toHaveLength(0);
  });
  it("passes exact firstFrame selections, reviewed model/digest, adaptive and one-video budget", async () => {
    const review = await ready();
    await expect(startFirstFrameVideoRun({ id: ids.runNew, review, goal: "机器人等女孩", durationSeconds: 5 })).resolves.toEqual(created);
    expect(posts()).toHaveLength(1);
    expect(posts()[0]).toEqual(["POST", "/runtime/runs", { id: ids.runNew, ...scope, goal: "机器人等女孩", modality: "video", mode: "delegate", budget: { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 1, maxOutputTokens: 500, maxDurationSeconds: 900 }, video: { durationSeconds: 5, resolution: "768P", ratio: "adaptive" }, referenceInputs: [{ bindingId: ids.rel, expectedRevision: 3 }], expectedReferenceModel: "MiniMax-H3", expectedBriefDigest: "a".repeat(64) }]);
  });
  it("reuses the explicitly fixed image when the shot has adopted a video, without changing the default take", async () => {
    const image = snapshot.takes.find(take => take.id === ids.take)!;
    image.selected = false; image.revision += 1;
    snapshot.takes.find(take => take.id === ids.takeNew)!.selected = true;
    snapshot.assets.find(asset => asset.id === ids.assetNew)!.mimeType = "video/mp4";
    const value = await ensureFirstFrameVideoBinding(ctx, ids.shot1);
    expect(value).toMatchObject({ ready: true, review: { sourceSelection: "confirmed_fixed_binding", source: { takeId: ids.take, assetId: ids.asset }, sourceMap: { takeRevision: 2 } } });
    if (!value.ready) throw new Error("fixture");
    expect(posts()).toHaveLength(0);
    await startFirstFrameVideoRun({ id: ids.runNew, review: value.review, goal: "机器人只在第三镜回头", durationSeconds: 5 });
    expect(posts()).toHaveLength(1);
    expect(posts()[0][2]).toHaveProperty("targetObjectId", ids.shot1);
    expect(posts()[0][2]).toHaveProperty("referenceInputs", [{ bindingId: ids.rel, expectedRevision: 3 }]);
    expect(snapshot.takes.find(take => take.id === ids.takeNew)!.selected).toBe(true);
    expect(posts().some(call => (call[2] as { type?: string })?.type === "take.select")).toBe(false);
  });
  it("does not round or raise requested duration, and does not invent a supported resolution", async () => {
    const review = await ready();
    for (const seconds of [3, 5.1, 16, Number.NaN]) expect(() => firstFrameVideoControls(review, seconds)).toThrow();
    expect(() => firstFrameVideoControls(review, 5, "1080P")).toThrow();
    expect(firstFrameVideoControls(review, 6)).toEqual({ durationSeconds: 6, resolution: "768P", ratio: "adaptive" });
    expect(posts()).toHaveLength(0);
  });
  it.each(["source", "model", "digest", "binding"])("rejects a changed %s review before any POST", async change => {
    const review = await ready();
    if (change === "source") snapshot.entities.find(entity => entity.id === ids.shot1)!.revision += 1;
    if (change === "model") response.capability.model = "MiniMax-H3-Max";
    if (change === "digest") response.briefDigest = "c".repeat(64);
    if (change === "binding") { response.references[0].selection.expectedRevision += 1; response.references[0].sourceMap.bindingRevision += 1; }
    await expect(startFirstFrameVideoRun({ id: ids.runNew, review, goal: "机器人等女孩", durationSeconds: 5 })).rejects.toMatchObject({ code: "FIRST_FRAME_REVIEW_CHANGED" });
    expect(posts()).toHaveLength(0);
  });
  it("coalesces the same in-flight request but refuses a different body with the same identity", async () => {
    const review = await ready();
    const input = { id: ids.runNew, review, goal: "机器人等女孩", durationSeconds: 5 };
    const first = startFirstFrameVideoRun(input);
    expect(startFirstFrameVideoRun(input)).toBe(first);
    await expect(startFirstFrameVideoRun({ ...input, goal: "另一个动作" })).rejects.toMatchObject({ code: "RUN_REQUEST_CHANGED" });
    await first; expect(posts()).toHaveLength(1);
  });
  it("never retries an unknown submission or falls back to text video", async () => {
    const review = await ready();
    const fallback = request.getMockImplementation()!;
    request.mockImplementation(async (method, path, ...args) => {
      if (method === "POST") throw new OrafoApiError(0, { code: "network", message: "fixture" });
      return fallback(method, path, ...args);
    });
    await expect(startFirstFrameVideoRun({ id: ids.runNew, review, goal: "机器人等女孩", durationSeconds: 5 })).rejects.toMatchObject({ code: "network" });
    expect(posts()).toHaveLength(1); expect(posts()[0][2]).toHaveProperty("referenceInputs");
  });
});

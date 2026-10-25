import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ids, posterIds, snapshotFixture as baseSnapshotFixture, withPoster } from "./fixtures";
import { OrafoApiError } from "./http";
import { snapshotCandidates } from "./mapping";
import { ProjectProduction, type ProductionDeps } from "./production";
import type { RunRow } from "./runtime";
import type { Snapshot } from "./types";

type Input = Parameters<ProductionDeps["api"]["createImageRun"]>[0];

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const request = { goal: "手绘动画风格。老人拆信", size: "864x1536", referenceAssetIds: [ids.assetRef] };
const unknownText = "原请求结果待核对，可能已经计费。只读取原任务回执，不要重复提交或更换任务编号。";
const offline = () => new OrafoApiError(0, { code: "network", message: "连不上" });
const scope = (cardId: string) => ({ projectId: ids.project, branchId: ids.branch, objectIds: [cardId] });
const run = (id: string, state: string, patch: Partial<RunRow> = {}): RunRow => ({ id, state, planRevision: 1, modality: "image", goal: request.goal, size: request.size, scope: scope(ids.shot1), result: null, createdAt: "2026-10-14T08:00:00Z", updatedAt: "2026-10-14T08:00:00Z", ...patch });
const picture = {
  charTake: "66666666-6666-4666-8666-666666666671",
  charAsset: "77777777-7777-4777-8777-777777777781",
  sceneTake: "66666666-6666-4666-8666-666666666672",
  sceneAsset: "77777777-7777-4777-8777-777777777782",
  sceneRel: "55555555-5555-4555-8555-555555555552",
  char2Take: "66666666-6666-4666-8666-666666666673",
  char2Asset: "77777777-7777-4777-8777-777777777783",
  char2Rel: "55555555-5555-4555-8555-555555555553",
  scene2: "44444444-4444-4444-8444-44444444444c",
  scene2Take: "66666666-6666-4666-8666-666666666674",
  scene2Asset: "77777777-7777-4777-8777-777777777784",
  scene2Rel: "55555555-5555-4555-8555-555555555554",
};
const sha = (assetId: string) => assetId.replace(/-/g, '').padEnd(64, '0');
function snapshotFixture() { const snapshot = baseSnapshotFixture(); snapshot.assets.forEach(asset => { asset.sha256 = sha(asset.id); }); return snapshot; }
const sentImage = (cardId: string, referenceAssetIds: string[], fenced = true) => ({ id: expect.stringMatching(UUID), projectId: ids.project, branchId: ids.branch, targetObjectId: cardId, goal: request.goal, size: request.size, referenceAssetIds, ...(fenced ? { referenceFence: { references: referenceAssetIds.map(assetId => ({ assetId, entityId: expect.stringMatching(UUID), takeId: expect.stringMatching(UUID), sourceVersion: { entityRevision: expect.any(Number), takeRevision: expect.any(Number), sha256: sha(assetId) } })) } } : {}) });

function adopt(snapshot: Snapshot, entityId: string, takeId: string, assetId: string, selected = true) {
  snapshot.takes.push({ id: takeId, entityId, assetId, selected, revision: 1, createdAt: "2026-10-13T08:11:00Z" });
  if (assetId && !snapshot.assets.some((asset) => asset.id === assetId)) snapshot.assets.push({ id: assetId, mimeType: "image/png", sha256: sha(assetId) });
}

function linkedShot(options: { characterSelected?: boolean; sceneSelected?: boolean } = {}): Snapshot {
  const snapshot = snapshotFixture();
  adopt(snapshot, ids.char1, picture.charTake, picture.charAsset, options.characterSelected ?? true);
  adopt(snapshot, ids.scene, picture.sceneTake, picture.sceneAsset, options.sceneSelected ?? true);
  snapshot.relations.push({ id: picture.sceneRel, sourceId: ids.scene, targetId: ids.shot1, type: "location_in_shot", revision: 1 });
  return snapshot;
}

function memory() {
  const data = new Map<string, string>();
  return { getItem: (key: string) => data.get(key) ?? null, setItem: (key: string, value: string) => void data.set(key, value) };
}

function harness(options: { runs?: RunRow[]; storage?: ReturnType<typeof memory>; create?: (input: Input) => Promise<void> | void } = {}) {
  let server = options.runs ?? [];
  let clock = Date.parse("2026-10-14T09:00:00Z");
  const api = {
    createImageRun: vi.fn(async (input: Input) => {
      await options.create?.(input);
      clock += 1000;
      const at = new Date(clock).toISOString();
      const created: RunRow = { id: input.id, state: "queued", planRevision: 1, modality: "image", goal: input.goal, size: input.size, referenceAssetIds: input.referenceAssetIds, ...(input.referenceFence ? { referenceFence: structuredClone(input.referenceFence) } : {}), scope: scope(input.targetObjectId), result: null, createdAt: at, updatedAt: at };
      server = [created, ...server];
      return created;
    }),
    listRuns: vi.fn(async (_projectId: string, _branchId: string) => server.map((item) => ({ ...item }))),
    cancelRun: vi.fn(async (_run: RunRow): Promise<void> => undefined),
    resumeRun: vi.fn(async (_run: RunRow): Promise<void> => undefined),
  };
  const refresh = vi.fn(async (): Promise<void> => undefined);
  const ensure = vi.fn(async (_cardId: string): Promise<void> => undefined);
  const storage = options.storage ?? memory();
  const production = new ProjectProduction({ projectId: ids.project, branchId: ids.branch, api, refresh, ensure, storage });
  const set = (id: string, patch: Partial<RunRow>) => {
    server = server.map((item) => (item.id === id ? { ...item, ...patch } : item));
  };
  return { production, api, refresh, ensure, storage, set, runs: () => server, created: () => api.createImageRun.mock.calls.map(([sent]) => sent) };
}

describe("ProjectProduction", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());
  it('projects only stable source identities, versions and reference order for local conversation drafts', () => {
    const h = harness(), snapshot = linkedShot(); h.production.setSnapshot(snapshot);
    const manifest = h.production.conversationReferenceManifest(ids.shot1);
    expect(manifest.references.map(row => row.assetId)).toEqual([ids.assetRef]);
    expect(manifest.attachments.map(row => row.assetId)).toEqual([ids.asset, picture.charAsset, picture.sceneAsset]);
    expect(manifest.attachments[1]).toEqual({ entityId: ids.char1, takeId: picture.charTake, assetId: picture.charAsset, sourceVersion: { entityRevision: 2, takeRevision: 1, sha256: sha(picture.charAsset) } });
    expect(JSON.stringify(manifest)).not.toContain('/file'); manifest.references[0].sourceVersion!.sha256 = 'f'.repeat(64);
    expect(h.production.conversationReferenceManifest(ids.shot1).references[0].sourceVersion!.sha256).toBe(sha(ids.assetRef));
    expect(h.api.createImageRun).not.toHaveBeenCalled(); h.production.dispose();
  });

  it("keeps the single-image path: ensures the card, submits one run and shows it queued", async () => {
    const h = harness();
    const generating = h.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    expect(h.production.card(ids.shot1)).toMatchObject({ status: "queued", active: 1 });
    await generating;
    expect(h.ensure).toHaveBeenCalledTimes(1);
    expect(h.ensure).toHaveBeenCalledWith(ids.shot1);
    expect(h.ensure.mock.invocationCallOrder[0]).toBeLessThan(h.api.createImageRun.mock.invocationCallOrder[0]);
    const [first] = h.created();
    expect(h.created()).toHaveLength(1);
    const same = { projectId: ids.project, branchId: ids.branch, targetObjectId: ids.shot1, ...request };
    expect(first).toEqual({ id: expect.stringMatching(UUID), ...same });
    expect(h.production.card(ids.shot1)).toMatchObject({ status: "queued", active: 1, failures: [] });
    expect(h.production.card(ids.shot2)).toMatchObject({ status: null, active: 0 });
  });

  it("polls while runs are unfinished, refreshes once for each finished run and stops when all are done", async () => {
    const h = harness();
    // Two separately confirmed single-image actions exercise the unchanged
    // polling lifecycle. Multi-image admission has dedicated batch tests.
    await h.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    await h.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    const [first, second] = h.created().map((sent) => sent.id);
    expect(h.api.listRuns).not.toHaveBeenCalled();
    h.set(first, { state: "running" });
    await vi.advanceTimersByTimeAsync(1500);
    expect(h.api.listRuns).toHaveBeenCalledTimes(1);
    expect(h.api.listRuns).toHaveBeenCalledWith(ids.project, ids.branch);
    expect(h.production.card(ids.shot1)).toMatchObject({ status: "running", active: 2 });
    h.set(first, { state: "succeeded", result: { artifactRefs: ["take:first-image"] } });
    await vi.advanceTimersByTimeAsync(1500);
    expect(h.refresh).toHaveBeenCalledTimes(1);
    expect(h.production.card(ids.shot1)).toMatchObject({ status: "queued", active: 1 });
    await vi.advanceTimersByTimeAsync(1500);
    expect(h.api.listRuns).toHaveBeenCalledTimes(3);
    expect(h.refresh).toHaveBeenCalledTimes(1);
    h.set(second, { state: "succeeded", result: { artifactRefs: ["take:second-image"] } });
    await vi.advanceTimersByTimeAsync(1500);
    expect(h.refresh).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(60_000);
    expect(h.api.listRuns).toHaveBeenCalledTimes(4);
    expect(h.production.card(ids.shot1)).toMatchObject({ status: null, active: 0 });
  });

  it("restores every card from one read of the run list without submitting anything", async () => {
    const runs = [
      run("r-running", "running"),
      run("r-failed", "failed", { reason: "OUTPUT_DECODE_FAILED: not a png", scope: scope(ids.char1) }),
      run(ids.runNew, "succeeded", { result: { artifactRefs: [`take:${ids.takeNew}`] } }),
      run("r-text", "running", { modality: "text" }),
    ];
    const h = harness({ runs });
    h.production.setSnapshot(snapshotFixture());
    await h.production.start();
    expect(h.api.listRuns).toHaveBeenCalledTimes(1);
    expect(h.api.createImageRun).not.toHaveBeenCalled();
    expect(h.refresh).not.toHaveBeenCalled();
    expect(h.production.card(ids.shot1)).toMatchObject({ status: "running", active: 1, failures: [] });
    expect(h.production.card(ids.char1)).toMatchObject({ status: "failed", active: 0, failures: [{ runId: "r-failed", message: "模型返回的结果不可用。请先查看原运行回执并处理原因，再明确创建新版本。" }] });
  });

  it("refreshes once for a run that finished before the list was read when its candidate is missing", async () => {
    const h = harness({ runs: [run("r-done", "succeeded", { result: { artifactRefs: ["take:not-in-snapshot"] } })] });
    h.production.setSnapshot(snapshotFixture());
    await h.production.start();
    await h.production.start();
    expect(h.refresh).toHaveBeenCalledTimes(1);
  });

  it("shows a failure next to its sibling's candidate, and a retry replaces the failure for good", async () => {
    const storage = memory();
    const h = harness({ storage });
    await h.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    await h.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    const [failed, done] = h.created().map((sent) => sent.id);
    h.set(failed, { state: "failed", reason: "PROVIDER_RESPONSE_INVALID: http://10.0.0.1:8799 said no" });
    h.set(done, { state: "succeeded", result: { artifactRefs: [`take:${ids.takeNew}`] } });
    h.refresh.mockImplementation(async () => h.production.setSnapshot(snapshotFixture()));
    await vi.advanceTimersByTimeAsync(1500);
    const view = h.production.card(ids.shot1);
    expect(view.status).toBe("failed");
    expect(view.failures).toEqual([{ runId: failed, message: "模型返回的结果不可用。请先查看原运行回执并处理原因，再明确创建新版本。" }]);
    expect(view.candidates.map((c) => c.takeId)).toContain(ids.takeNew);
    await h.production.retry(failed);
    expect(h.api.cancelRun).not.toHaveBeenCalled();
    expect(h.created()).toHaveLength(3);
    const retried = h.created()[2];
    expect(retried.id).not.toBe(failed);
    expect({ ...retried, id: failed }).toEqual(h.created()[0]);
    expect(h.production.card(ids.shot1)).toMatchObject({ status: "queued", failures: [] });
    const again = harness({ storage, runs: h.runs() });
    await again.production.start();
    expect(again.production.card(ids.shot1).failures).toEqual([]);
  });

  it("continues an interrupted run on the original id and does not create another image", async () => {
    const interrupted = run("r-interrupted", "interrupted", { planRevision: 4, reason: "Worker or provider response was interrupted" });
    const h = harness({ runs: [interrupted] });
    h.production.setSnapshot(snapshotFixture());
    await h.production.start();
    expect(h.production.card(ids.shot1).failures).toEqual([{ runId: "r-interrupted", message: "执行已中断。继续原运行；已经发出的请求只核对，不会再发一次。" }]);
    expect(h.production.summary().items.find((item) => item.cardId === ids.shot1)).toMatchObject({ continuesOriginal: true });
    h.api.resumeRun.mockImplementationOnce(async () => { h.set("r-interrupted", { state: "queued", reason: "" }); });
    await h.production.retry("r-interrupted");
    expect(h.api.resumeRun).toHaveBeenCalledTimes(1);
    expect(h.api.resumeRun.mock.calls[0][0]).toMatchObject({ id: "r-interrupted", planRevision: 4, state: "interrupted" });
    expect(h.api.createImageRun).not.toHaveBeenCalled();
    expect(h.api.cancelRun).not.toHaveBeenCalled();
    expect(h.production.card(ids.shot1)).toMatchObject({ status: "queued", failures: [] });
  });

  it("does not create an image when continuing an interrupted run fails", async () => {
    const h = harness({ runs: [run("r-interrupted", "interrupted", { planRevision: 4 })] });
    await h.production.start();
    h.api.resumeRun.mockRejectedValueOnce(offline());
    await expect(h.production.retry("r-interrupted")).rejects.toMatchObject({ code: "network" });
    expect(h.api.createImageRun).not.toHaveBeenCalled();
    expect(h.api.cancelRun).not.toHaveBeenCalled();
    expect(h.production.card(ids.shot1).failures).toHaveLength(1);
  });

  it("cancels an unknown run before retrying, and does not start another image when that cancel fails", async () => {
    const unknown = run("r-unknown", "waiting_external", { planRevision: 4, referenceAssetIds: [...request.referenceAssetIds] });
    const h = harness({ runs: [unknown] });
    await h.production.start();
    h.api.cancelRun.mockRejectedValueOnce(offline());
    await expect(h.production.retry("r-unknown")).rejects.toMatchObject({ code: "network" });
    expect(h.api.cancelRun).toHaveBeenCalledTimes(1);
    expect(h.api.cancelRun.mock.calls[0][0]).toMatchObject({ id: "r-unknown", planRevision: 4, state: "waiting_external" });
    expect(h.api.createImageRun).not.toHaveBeenCalled();
    expect(h.production.card(ids.shot1).unknown).toEqual([{ runId: "r-unknown", message: unknownText }]);

    await h.production.retry("r-unknown");
    expect(h.api.cancelRun).toHaveBeenCalledTimes(2);
    expect(h.api.createImageRun).toHaveBeenCalledTimes(1);
    expect(h.api.cancelRun.mock.invocationCallOrder[1]).toBeLessThan(h.api.createImageRun.mock.invocationCallOrder[0]);
    const created = h.created()[0];
    expect(created.id).not.toBe("r-unknown");
    expect(created).toMatchObject({ targetObjectId: ids.shot1, goal: request.goal, size: request.size, referenceAssetIds: request.referenceAssetIds });
    expect(h.production.card(ids.shot1)).toMatchObject({ status: "queued", active: 1, unknown: [] });
  });

  it("cancels only the unfinished runs of the card, then reads the list again", async () => {
    const runs = [
      run("r-running", "running", { planRevision: 2 }),
      run("r-queued", "queued"),
      run("r-unknown", "waiting_external"),
      run("r-cancelling", "cancel_requested"),
      run("r-done", "succeeded"),
      run("r-failed", "failed"),
      run("r-cancelled", "cancelled"),
      run("r-interrupted", "interrupted"),
      run("r-other", "running", { scope: scope(ids.shot2) }),
    ];
    const h = harness({ runs });
    await h.production.start();
    await h.production.cancel(ids.shot1);
    expect(h.api.cancelRun.mock.calls.map(([sent]) => sent.id).sort()).toEqual(["r-queued", "r-running", "r-unknown"]);
    expect(h.api.cancelRun.mock.calls.find(([sent]) => sent.id === "r-running")?.[0].planRevision).toBe(2);
    expect(h.api.listRuns).toHaveBeenCalledTimes(2);
  });

  it("cancels a run that is still being submitted as soon as the backend has it", async () => {
    let accept: () => void = () => undefined;
    const accepted = new Promise<void>((resolve) => {
      accept = resolve;
    });
    const h = harness({ create: () => accepted });
    const generating = h.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    const cancelling = h.production.cancel(ids.shot1);
    await vi.advanceTimersByTimeAsync(0);
    expect(h.api.cancelRun).not.toHaveBeenCalled();
    accept();
    await Promise.all([generating, cancelling]);
    expect(h.api.cancelRun).toHaveBeenCalledTimes(1);
    expect(h.api.cancelRun.mock.calls[0][0]).toMatchObject({ id: h.created()[0].id, planRevision: 1 });
  });

  it("counts unadopted candidates newer than the last look and remembers the look", () => {
    const storage = memory();
    const h = harness({ storage });
    h.production.setSnapshot(snapshotFixture());
    expect(h.production.card(ids.shot1)).toMatchObject({ status: "new", unseen: 2 });
    h.production.markSeen(ids.shot1);
    expect(h.production.card(ids.shot1)).toMatchObject({ status: null, unseen: 0 });
    expect(h.production.card(ids.shot2).unseen).toBe(1);
    const again = harness({ storage });
    again.production.setSnapshot(snapshotFixture());
    expect(again.production.card(ids.shot1).unseen).toBe(0);
    const later = snapshotFixture();
    later.takes.push({ id: "take-later", entityId: ids.shot1, assetId: ids.assetNew, selected: false, revision: 1, createdAt: "2026-10-13T09:00:00Z" });
    again.production.setSnapshot(later);
    expect(again.production.card(ids.shot1)).toMatchObject({ status: "new", unseen: 1 });
  });

  it.each(["PROVIDER_OUTCOME_UNKNOWN: The request connection ended", "PROVIDER_VIDEO_FAILED: The provider confirmed that the video task did not succeed. Provider reason: 1026: content blocked by moderation"])("keeps waiting_external authoritative over the reason and only polls: %s", async reason => {
    const h = harness({ runs: [run("r-unknown", "waiting_external", { reason }), run("r-silent", "waiting_external", { scope: scope(ids.shot2) })] });
    await h.production.start();
    expect(h.production.card(ids.shot1)).toMatchObject({ status: "unknown", active: 0, failures: [], unknown: [{ runId: "r-unknown", message: unknownText }] });
    expect(h.production.card(ids.shot2).unknown).toEqual([{ runId: "r-silent", message: unknownText }]);
    await vi.advanceTimersByTimeAsync(14_999);
    expect(h.api.listRuns).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(h.api.listRuns).toHaveBeenCalledTimes(2);
    expect(h.api.createImageRun).not.toHaveBeenCalled();
    expect(h.api.cancelRun).not.toHaveBeenCalled();
  });

  it("keeps a refused submission as a failure on that card only", async () => {
    const h = harness({
      create: (sent) => {
        if (sent.targetObjectId === ids.shot1) throw new OrafoApiError(409, { code: "CAPABILITY_UNAVAILABLE", message: "参考图出图还没有配置" });
        if (sent.targetObjectId === ids.char1) throw offline();
      },
    });
    await h.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    await h.production.generate({ cardId: ids.char1, ...request, count: 1 });
    await h.production.generate({ cardId: ids.shot2, ...request, count: 1 });
    await vi.advanceTimersByTimeAsync(1500);
    expect(h.production.card(ids.shot1)).toMatchObject({ status: "failed", active: 0, failures: [{ runId: h.created()[0].id, message: "参考图出图还没有配置，去掉参考图即可直接出图。" }] });
    expect(h.production.card(ids.char1).failures).toEqual([{ runId: h.created()[1].id, message: "暂时连不上服务。请先核对原任务状态，不要重复提交。" }]);
    expect(h.production.card(ids.shot2)).toMatchObject({ status: "queued", active: 1, failures: [] });
  });

  it("reads candidates and reference images only from the snapshot it was given", () => {
    const h = harness();
    const listener = vi.fn();
    h.production.subscribe(listener);
    h.production.setSnapshot(snapshotFixture());
    expect(listener).toHaveBeenCalledTimes(1);
    expect(h.production.references()).toEqual([{ entityId: ids.reference, takeId: ids.takeRef, assetId: ids.assetRef, url: `/api/v1/assets/${ids.assetRef}/file`, sourceVersion: { entityRevision: 1, takeRevision: 2, sha256: sha(ids.assetRef), legacyBoardItemId: snapshotFixture().boardItems.find(row => row.entityId === ids.reference)!.id, legacyBoardItemRevision: 1 } }]);
    expect(h.production.card(ids.shot1).candidates).toEqual(snapshotCandidates(snapshotFixture())[ids.shot1]);
    const later = snapshotFixture();
    later.takes = later.takes.filter((take) => take.id !== ids.takeNew);
    later.boardItems = later.boardItems.filter((item) => item.entityId !== ids.reference);
    h.production.setSnapshot(later);
    expect(h.production.references()).toEqual([]);
    expect(h.production.card(ids.shot1).candidates.map((c) => c.takeId)).toEqual([ids.takeUpload, ids.take]);
  });

  it("sums up running, failed and waiting work for the cards on the canvas", async () => {
    const runs = [
      run("r-running", "running", { createdAt: "2026-10-14T08:02:00Z" }),
      run("r-queued", "queued", { createdAt: "2026-10-14T08:01:00Z" }),
      run("r-failed", "failed", { reason: "DEV_CAP_REACHED: 已达到开发期出图上限（80 张）", scope: scope(ids.char1), createdAt: "2026-10-14T08:00:00Z" }),
      run("r-unknown", "waiting_external", { reason: "PROVIDER_OUTCOME_UNKNOWN: lost", scope: scope(ids.char1), createdAt: "2026-10-14T08:05:00Z" }),
      run("r-dismissed", "failed", { scope: scope(ids.scene) }),
      run("r-hidden", "running", { scope: scope(ids.hidden) }),
    ];
    const snapshot = snapshotFixture();
    snapshot.takes.push({ id: "take-hidden", entityId: ids.hidden, assetId: ids.assetNew, selected: false, revision: 1, createdAt: "2026-10-13T09:00:00Z" });
    const h = harness({ runs });
    h.production.setSnapshot(snapshot);
    await h.production.start();
    h.production.dismiss("r-dismissed");
    expect(h.production.summary()).toEqual({
      running: 2,
      failed: 2,
      waiting: 3,
      items: [
        { cardId: ids.char1, kind: "failed", runIds: ["r-unknown", "r-failed"], count: 2, message: unknownText, failures: [{ runId: "r-unknown", message: unknownText }, { runId: "r-failed", message: "已达到开发期图片上限，请核对已用额度与授权后再继续。" }] },
        { cardId: ids.shot2, kind: "waiting", runIds: [], count: 1 },
        { cardId: ids.shot1, kind: "running", runIds: ["r-running", "r-queued"], count: 2 },
        { cardId: ids.shot1, kind: "waiting", runIds: [], count: 2 },
      ],
    });
  });

  it("exposes only each problem run's validated attempt and target without retrying or showing successful runs", async () => {
    const execution = { schemaVersion: 1 as const, operationId: "original-step-0001", modality: "image" as const, providerModel: "original-model", providerAdapter: "original-adapter-v1", dispatchState: "attempted" as const };
    const targetSnapshot = { schemaVersion: 1 as const, entityId: ids.shot1, revision: 2 };
    const h = harness({ runs: [
      run("failed", "failed", { targetSnapshot, result: { execution, providerRequestId: "actual-receipt" } }),
      run("legacy", "waiting_external"),
      run("success", "succeeded", { result: { execution } }),
      run("foreign", "failed", { targetSnapshot: { ...targetSnapshot, entityId: ids.char1 }, result: { execution: { ...execution, modality: "text" } } }),
    ] });
    h.production.setSnapshot(snapshotFixture());
    await h.production.start();
    const failures = h.production.summary().items.find((item) => item.kind === "failed")!.failures!;
    expect(failures.map((failure) => failure.runId)).toEqual(["failed", "legacy", "foreign"]);
    expect(failures[0].source).toEqual({ targetSnapshot, execution, providerRequestId: "actual-receipt" });
    expect(failures[1].source).toBeUndefined();
    expect(failures[2].source).toBeUndefined();
    expect(h.production.card(ids.shot1).failures[0].source).toEqual(failures[0].source);
    expect(h.created()).toEqual([]);
    expect(h.api.cancelRun).not.toHaveBeenCalled();
  });

  it("reads again later when the run list or the snapshot could not be read", async () => {
    const h = harness({ runs: [run("r-1", "running")] });
    h.api.listRuns.mockRejectedValueOnce(offline());
    await h.production.start();
    expect(h.production.card(ids.shot1).status).toBeNull();
    await vi.advanceTimersByTimeAsync(15_000);
    expect(h.production.card(ids.shot1).status).toBe("running");
    h.set("r-1", { state: "succeeded", result: { artifactRefs: [`take:${ids.takeNew}`] } });
    h.refresh.mockRejectedValueOnce(offline());
    await vi.advanceTimersByTimeAsync(1500);
    expect(h.refresh).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(15_000);
    expect(h.refresh).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(60_000);
    expect(h.refresh).toHaveBeenCalledTimes(2);
    expect(h.api.listRuns).toHaveBeenCalledTimes(4);
  });

  it("does not create a run when image editing is missing or unavailable", async () => {
    const h = harness();
    h.production.setSnapshot(snapshotFixture());
    const imageEdit = { sourceAssetId: ids.asset, sourceTakeId: ids.take, maskAssetId: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" };
    const base = { cardId: ids.shot1, goal: request.goal, size: request.size, imageEdit };
    await h.production.repaint({ ...base, capabilities: [] });
    await h.production.repaint({ ...base, capabilities: [{ id: "image.generate", available: true }] });
    await h.production.repaint({ ...base, capabilities: [{ id: "image.edit", available: false }] });
    expect(h.api.createImageRun).not.toHaveBeenCalled();
  });

  it("does not create a run when the card has no adopted image", async () => {
    const h = harness();
    h.production.setSnapshot(snapshotFixture());
    const capabilities = [{ id: "image.edit", available: true }];
    await h.production.repaint({ cardId: ids.shot2, goal: request.goal, size: request.size, capabilities, imageEdit: { sourceAssetId: ids.assetOld, sourceTakeId: ids.takeOld, maskAssetId: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" } });
    await h.production.repaint({ cardId: ids.shot1, goal: request.goal, size: request.size, capabilities, imageEdit: { sourceAssetId: ids.assetNew, sourceTakeId: ids.takeNew, maskAssetId: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" } });
    expect(h.api.createImageRun).not.toHaveBeenCalled();
  });

  it("resolves false when the edit run is refused", async () => {
    const h = harness({
      create: () => {
        throw new OrafoApiError(409, { code: "IMAGE_EDIT_PROFILE_REQUIRED", message: "独立编辑服务必须使用完整受保护图像准入" });
      },
    });
    h.production.setSnapshot(snapshotFixture());
    const imageEdit = { sourceAssetId: ids.asset, sourceTakeId: ids.take, maskAssetId: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" };
    await expect(h.production.repaint({ cardId: ids.shot1, goal: request.goal, size: "864x1536", capabilities: [{ id: "image.edit", available: true }], imageEdit })).resolves.toBe(false);
    expect(h.created()).toEqual([{ id: expect.stringMatching(UUID), projectId: ids.project, branchId: ids.branch, targetObjectId: ids.shot1, goal: request.goal, size: "864x1536", referenceAssetIds: [], imageEdit }]);
  });

  it("sends imageEdit for this card when a mask is present", async () => {
    const h = harness();
    h.production.setSnapshot(snapshotFixture());
    const imageEdit = { sourceAssetId: ids.asset, sourceTakeId: ids.take, maskAssetId: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" };
    await h.production.repaint({ cardId: ids.shot1, goal: request.goal, size: "864x1536", capabilities: [{ id: "image.edit", available: true }], imageEdit });
    expect(h.created()).toEqual([{ id: expect.stringMatching(UUID), projectId: ids.project, branchId: ids.branch, targetObjectId: ids.shot1, goal: request.goal, size: "864x1536", referenceAssetIds: [], imageEdit }]);
  });

  it("stops polling, notifying and submitting once disposed", async () => {
    const h = harness();
    const listener = vi.fn();
    h.production.subscribe(listener);
    await h.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    listener.mockClear();
    h.production.dispose();
    await vi.advanceTimersByTimeAsync(60_000);
    await h.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    h.production.setSnapshot(snapshotFixture());
    h.production.markSeen(ids.shot1);
    expect(h.api.listRuns).not.toHaveBeenCalled();
    expect(h.api.createImageRun).toHaveBeenCalledTimes(1);
    expect(listener).not.toHaveBeenCalled();
    expect(h.storage.getItem(`orafo:seen:${ids.project}`)).toBeNull();
  });

  it("sends a shot's adopted character picture and then its adopted scene picture", async () => {
    const h = harness();
    h.production.setSnapshot(linkedShot());
    await h.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    const sent = h.created()[0];
    expect(sent).toEqual(sentImage(ids.shot1, [picture.charAsset, picture.sceneAsset]));
    expect(sent).not.toHaveProperty("video");
    expect(sent.referenceAssetIds).not.toContain(ids.asset);
    expect(sent.referenceAssetIds).not.toContain(ids.assetRef);
  });

  it("drops a character picture after that link is removed", async () => {
    const h = harness();
    const snapshot = linkedShot();
    h.production.setSnapshot(snapshot);
    await h.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    snapshot.relations = snapshot.relations.filter((relation) => relation.id !== ids.rel);
    h.production.setSnapshot(snapshot);
    await h.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    expect(h.created()[1]).toEqual(sentImage(ids.shot1, [picture.sceneAsset]));
    expect(h.created()[1].referenceAssetIds).not.toContain(picture.charAsset);
  });

  it("adds nothing for a linked character with no selected picture, and sends no references when nothing is adopted", async () => {
    const h = harness();
    h.production.setSnapshot(linkedShot({ characterSelected: false }));
    await h.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    expect(h.created()[0]).toEqual(sentImage(ids.shot1, [picture.sceneAsset]));

    const none = harness();
    none.production.setSnapshot(linkedShot({ characterSelected: false, sceneSelected: false }));
    await none.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    const sent = none.created()[0];
    expect(sent).toEqual(sentImage(ids.shot1, []));
    expect(sent.referenceAssetIds).not.toContain(ids.assetRef);
    expect(sent).not.toHaveProperty("video");
  });

  it("rejects a fourth adopted reference before dispatch instead of silently dropping it", async () => {
    const h = harness();
    const snapshot = linkedShot();
    adopt(snapshot, ids.char2, picture.char2Take, picture.char2Asset);
    adopt(snapshot, picture.scene2, picture.scene2Take, picture.scene2Asset);
    snapshot.relations.push(
      { id: picture.char2Rel, sourceId: ids.char2, targetId: ids.shot1, type: "character_in_shot", revision: 1 },
      { id: picture.scene2Rel, sourceId: picture.scene2, targetId: ids.shot1, type: "location_in_shot", revision: 1 },
    );
    h.production.setSnapshot(snapshot);
    await expect(h.production.generate({ cardId: ids.shot1, ...request, count: 1 })).rejects.toThrow("超过3张");
    expect(h.created()).toEqual([]);
  });

  it("keeps the first copy when the same adopted picture is linked twice", async () => {
    const h = harness();
    const snapshot = linkedShot();
    snapshot.entities.push({ ...snapshot.entities.find(entity => entity.id === ids.scene)!, id: picture.scene2 });
    adopt(snapshot, ids.char2, picture.char2Take, picture.charAsset);
    adopt(snapshot, picture.scene2, picture.scene2Take, picture.scene2Asset);
    snapshot.relations.push(
      { id: picture.char2Rel, sourceId: ids.char2, targetId: ids.shot1, type: "character_in_shot", revision: 1 },
      { id: picture.scene2Rel, sourceId: picture.scene2, targetId: ids.shot1, type: "location_in_shot", revision: 1 },
    );
    h.production.setSnapshot(snapshot);
    await h.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    expect(h.created()[0].referenceAssetIds).toEqual([picture.charAsset, picture.sceneAsset, picture.scene2Asset]);
  });

  it("skips an adopted picture whose asset id is empty", async () => {
    const h = harness();
    const snapshot = snapshotFixture();
    snapshot.assets.push({ id: "", mimeType: "image/png" });
    adopt(snapshot, ids.char1, picture.charTake, "");
    adopt(snapshot, ids.scene, picture.sceneTake, picture.sceneAsset);
    snapshot.relations.push({ id: picture.sceneRel, sourceId: ids.scene, targetId: ids.shot1, type: "location_in_shot", revision: 1 });
    h.production.setSnapshot(snapshot);
    await h.production.generate({ cardId: ids.shot1, ...request, count: 1 });
    expect(h.created()[0].referenceAssetIds).toEqual([picture.sceneAsset]);
  });

  it("keeps caller references for a character, a scene, the script, and a poster", async () => {
    const h = harness();
    h.production.setSnapshot(withPoster(linkedShot()));
    await h.production.generate({ cardId: ids.char1, ...request, count: 1 });
    await h.production.generate({ cardId: ids.scene, ...request, count: 1 });
    await h.production.generate({ cardId: ids.story, ...request, count: 1 });
    await h.production.generate({ cardId: posterIds.id, ...request, count: 1 });
    expect(h.created().map((sent) => sent.referenceAssetIds)).toEqual([[ids.assetRef], [ids.assetRef], [ids.assetRef], [ids.assetRef]]);
  });

  it("still sends no references when repainting a shot that has adopted character and scene pictures", async () => {
    const h = harness();
    h.production.setSnapshot(linkedShot());
    const imageEdit = { sourceAssetId: ids.asset, sourceTakeId: ids.take, maskAssetId: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" };
    await h.production.repaint({ cardId: ids.shot1, goal: request.goal, size: request.size, capabilities: [{ id: "image.edit", available: true }], imageEdit });
    const sent = h.created()[0];
    expect(sent).toEqual({ ...sentImage(ids.shot1, [], false), imageEdit });
    expect(sent).not.toHaveProperty("video");
  });
});

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, OrafoApiError } from "./http";
import { ids, snapshotFixture } from "./fixtures";
import { imageRequestJournalKey, readImageRequestJournal, type ImageRequestRecord } from "./image-request-journal";
import { ProjectProduction, type ProductionDeps } from "./production";
import { createImageRun, getRun, type ImageGenerationBody, type RunRow } from "./runtime";

const id = (n: number) => `b3250000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const owner = { userId: id(101), workspaceId: id(102) };
const scope = { ...owner, projectId: ids.project, branchId: ids.branch };
const at = "2026-10-24T00:00:00Z";
const active: ProjectProduction[] = [];

function fixture(withProp = true) {
  const snapshot = snapshotFixture(); snapshot.relations = []; snapshot.referenceBindings = [];
  for (const asset of snapshot.assets) asset.sha256 = "a".repeat(64);
  if (withProp) {
    snapshot.entities.push({ id: id(1), type: "prop", title: "信封", content: "旧信封", revision: 3 });
    snapshot.assets.push({ id: id(3), mimeType: "image/png", sha256: "c".repeat(64) });
    snapshot.takes.push({ id: id(2), entityId: id(1), assetId: id(3), status: "accepted", selected: true, revision: 2, createdAt: at });
    snapshot.referenceBindings.push({ id: id(4), revision: 1, sourceEntityId: id(1), targetEntityId: ids.shot1, spec: { sourceEntityId: id(1), targetEntityId: ids.shot1, sourceRevision: 3, takeId: id(2), role: "object", versionPolicy: "fixed", name: "信封", explanation: "", priority: 50, polarity: "include", origin: "manual", status: "confirmed", range: { kind: "whole" } }, sourceSnapshot: { entityId: id(1), entityRevision: 3, takeId: id(2), takeRevision: 2, asset: { id: id(3), sha256: "c".repeat(64) } } });
  }
  const values = new Map<string, string>();
  const storage = { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); } };
  const deps: ProductionDeps = { projectId: ids.project, branchId: ids.branch, journalOwner: owner, storage, ensure: vi.fn(async () => undefined), refresh: vi.fn(async () => undefined), api: { createImageRun, getRun, listRuns: vi.fn(async () => []), cancelRun: vi.fn(async () => undefined), resumeRun: vi.fn(async () => undefined) } };
  const production = new ProjectProduction(deps); active.push(production); production.setSnapshot(snapshot);
  const plan = production.planImageReferences(ids.shot1, "信封特写");
  const request = { cardId: ids.shot1, count: 1, goal: "信封特写", size: "1536x864", imageProvider: "qwen-image-3.0-pro" as const, referenceAssetIds: plan.assetIds, referenceSnapshot: plan.sourceSnapshot };
  return { production, deps, request, storage, values };
}

function receipt(body: ImageGenerationBody): RunRow {
  return { id: body.id, goal: body.goal, size: body.size, modality: "image", state: "queued", planRevision: 1, scope: { projectId: body.projectId, branchId: body.branchId, objectIds: [body.targetObjectId] }, referenceAssetIds: body.referenceAssetIds ?? [], referenceFence: structuredClone(body.referenceFence), imageProvider: body.imageProvider, imageCapabilityId: body.imageCapabilityId, result: null, createdAt: at, updatedAt: at };
}

function transport(status: number) {
  let original: ImageGenerationBody | undefined, visible: RunRow | undefined;
  const posts: ImageGenerationBody[] = [], gets: string[] = [];
  const spy = vi.spyOn(api, "request").mockImplementation((async (method: string, path: string, body?: unknown) => {
    if (method === "POST" && path === "/runtime/runs") {
      original = structuredClone(body as ImageGenerationBody); posts.push(original);
      throw new OrafoApiError(status, { code: status === 403 ? "FORBIDDEN" : "UNAVAILABLE", message: "response lost" });
    }
    if (method === "GET" && path.startsWith("/runtime/runs/")) {
      gets.push(path);
      if (!visible) throw new OrafoApiError(404, { code: "NOT_FOUND", message: "not visible" });
      return structuredClone(visible);
    }
    throw new Error(`Unexpected request ${method} ${path}`);
  }) as typeof api.request);
  return { posts, gets, spy, original: () => original!, show: (run?: RunRow) => { visible = run; } };
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => { for (const production of active.splice(0)) production.dispose(); vi.restoreAllMocks(); vi.useRealTimers(); });

describe("named provider shot requests recover only their frozen original identity", () => {
  it.each([0, 500])("keeps POST status %s unknown, persists provider and uses only GET on retry and reload", async status => {
    const f = fixture(), wire = transport(status);
    await f.production.generate(f.request);
    const sent = wire.original();
    expect(sent.imageProvider).toBe("qwen-image-3.0-pro"); expect(sent).not.toHaveProperty("imageCapabilityId");
    expect(sent.referenceAssetIds).toEqual([id(3)]); expect(sent.referenceFence?.target?.propBindings).toEqual([{ bindingId: id(4), bindingRevision: 1 }]);
    expect(readImageRequestJournal(scope, f.storage)[0]).toMatchObject({ id: sent.id, state: "waiting_external", imageSubmissionState: "unknown", imageProvider: sent.imageProvider, imageRequest: sent });
    await f.production.retry(sent.id);
    f.production.dispose(); const restored = new ProjectProduction(f.deps); active.push(restored); await restored.start();
    expect(restored.pendingImageRuns().map(run => run.id)).toEqual([sent.id]);
    await restored.retry(sent.id); await expect(restored.generate(f.request)).rejects.toThrow("待核对");
    expect(wire.posts).toHaveLength(1); expect(wire.gets.length).toBeGreaterThanOrEqual(4);
    expect(new Set(wire.gets)).toEqual(new Set([`/runtime/runs/${sent.id}`])); expect(f.deps.api.cancelRun).not.toHaveBeenCalled();
    wire.show(receipt(sent)); await restored.retry(sent.id);
    expect(readImageRequestJournal(scope, f.storage)[0]).toMatchObject({ id: sent.id, imageSubmissionState: "accepted", imageProvider: sent.imageProvider, imageRequest: sent });
    expect(wire.posts).toHaveLength(1); expect(f.deps.api.cancelRun).not.toHaveBeenCalled();
  });

  it("recovers an accepted POST whose success response was lost through the exact original GET", async () => {
    const f = fixture();
    let sent!: ImageGenerationBody;
    const requests: string[] = [];
    vi.spyOn(api, "request").mockImplementation((async (method: string, path: string, body?: unknown) => {
      requests.push(`${method} ${path}`);
      if (method === "POST") {
        sent = structuredClone(body as ImageGenerationBody);
        expect(readImageRequestJournal(scope, f.storage)[0]).toMatchObject({ imageSubmissionState: "submitting", imageProvider: sent.imageProvider, imageRequest: sent });
        throw new OrafoApiError(0, { code: "network", message: "accepted response lost" });
      }
      return receipt(sent);
    }) as typeof api.request);
    await f.production.generate(f.request);
    expect(requests).toEqual(["POST /runtime/runs", `GET /runtime/runs/${sent.id}`]);
    expect(readImageRequestJournal(scope, f.storage)[0]).toMatchObject({ id: sent.id, imageSubmissionState: "accepted", imageProvider: sent.imageProvider, imageRequest: sent });
    expect(f.production.card(ids.shot1).unknown).toEqual([]); expect(f.deps.api.cancelRun).not.toHaveBeenCalled();
  });

  it("retains an explicit complete empty prop set on the named route", async () => {
    const f = fixture(false), wire = transport(500); await f.production.generate(f.request);
    const sent = wire.original(); expect(sent.referenceAssetIds).toBeUndefined();
    expect(sent.referenceFence).toEqual({ references: [], target: { entityId: ids.shot1, entityRevision: 4, propBindings: [] } });
    expect(readImageRequestJournal(scope, f.storage)[0].imageRequest).toEqual(sent);
    await f.production.retry(sent.id); expect(wire.posts).toHaveLength(1); expect(f.deps.api.cancelRun).not.toHaveBeenCalled();
  });

  it.each(["provider", "project", "branch", "target", "fence"] as const)("rejects a mismatched original %s without clearing the frozen request or resending", async change => {
    const f = fixture(), wire = transport(0); await f.production.generate(f.request);
    const sent = wire.original(), wrong = receipt(sent);
    if (change === "provider") wrong.imageProvider = "qwen-image-2.1";
    if (change === "project") wrong.scope.projectId = id(201);
    if (change === "branch") wrong.scope.branchId = id(202);
    if (change === "target") wrong.scope.objectIds = [ids.shot2];
    if (change === "fence") wrong.referenceFence!.target!.propBindings = [];
    wire.show(wrong); await f.production.retry(sent.id);
    f.production.dispose(); const restored = new ProjectProduction(f.deps); active.push(restored); await restored.start();
    expect(readImageRequestJournal(scope, f.storage)[0]).toMatchObject({ id: sent.id, imageSubmissionState: "unknown", imageProvider: sent.imageProvider, imageRequest: sent });
    expect(restored.pendingImageRuns().map(run => run.id)).toEqual([sent.id]); expect(wire.posts).toHaveLength(1); expect(f.deps.api.cancelRun).not.toHaveBeenCalled();
  });

  it("does not read another user's, workspace's, project's or branch's journal", async () => {
    const f = fixture(), wire = transport(0); await f.production.generate(f.request); wire.gets.length = 0;
    for (const patch of [{ journalOwner: { ...owner, userId: id(201) } }, { journalOwner: { ...owner, workspaceId: id(202) } }, { projectId: id(203) }, { branchId: id(204) }]) {
      const other = new ProjectProduction({ ...f.deps, ...patch }); active.push(other); await other.start(); expect(other.pendingImageRuns()).toEqual([]);
    }
    expect(wire.gets).toEqual([]); expect(wire.posts).toHaveLength(1);
    expect(readImageRequestJournal(scope, f.storage)[0].id).toBe(wire.original().id);
  });

  it("rejects a provider changed inside the journal and a missing owner before any new POST", async () => {
    const f = fixture(), wire = transport(0); await f.production.generate(f.request);
    const saved = readImageRequestJournal(scope, f.storage); saved[0].imageProvider = "qwen-image-2.1";
    f.storage.setItem(imageRequestJournalKey(scope), JSON.stringify(saved));
    expect(() => new ProjectProduction(f.deps)).toThrow("正文或提交阶段");
    const noOwner = new ProjectProduction({ ...f.deps, journalOwner: undefined }); active.push(noOwner);
    await expect(noOwner.generate({ ...f.request, referenceFence: wire.original().referenceFence })).rejects.toThrow("持久身份");
    expect(wire.posts).toHaveLength(1);
  });

  it("keeps a definite permission refusal as refused and performs no unknown read", async () => {
    const f = fixture(), wire = transport(403); await f.production.generate(f.request);
    expect(readImageRequestJournal(scope, f.storage)[0]).toMatchObject({ id: wire.original().id, state: "failed", imageSubmissionState: "refused" });
    expect(wire.posts).toHaveLength(1); expect(wire.gets).toEqual([]); expect(f.deps.api.cancelRun).not.toHaveBeenCalled();
  });

  it.each(["cleared", "provider changed", "owner changed"] as const)("sends zero POSTs when the prepared journal is %s while ensure waits", async change => {
    const f = fixture(), wire = transport(0);
    let original!: ImageRequestRecord, damaged: string | null = null;
    vi.mocked(f.deps.ensure).mockImplementation(async () => {
      const rows = readImageRequestJournal(scope, f.storage); original = structuredClone(rows[0]);
      expect(original.imageSubmissionState).toBe("prepared");
      if (change === "cleared") f.values.delete(imageRequestJournalKey(scope));
      else {
        if (change === "provider changed") { rows[0].imageProvider = "qwen-image-2.1"; rows[0].imageRequest!.imageProvider = "qwen-image-2.1"; }
        else rows[0].imageJournalScope!.workspaceId = id(401);
        f.storage.setItem(imageRequestJournalKey(scope), JSON.stringify(rows));
      }
      damaged = f.storage.getItem(imageRequestJournalKey(scope));
    });
    await expect(f.production.generate(f.request)).resolves.toEqual([null]);
    expect(wire.spy).not.toHaveBeenCalled(); expect(wire.posts).toEqual([]); expect(f.deps.api.cancelRun).not.toHaveBeenCalled();
    const retained = f.production.pendingImageRuns()[0] as ImageRequestRecord;
    expect(retained).toMatchObject({ id: original.id, state: "failed", imageSubmissionState: "not_sent", imageProvider: original.imageProvider, imageRequest: original.imageRequest, imageJournalScope: scope });
    expect(f.production.card(ids.shot1)).toMatchObject({ status: "failed", failures: [{ runId: original.id }], unknown: [] });
    expect(f.storage.getItem(imageRequestJournalKey(scope))).toBe(damaged);
  });

  it("keeps a later GET-only history update tolerant of a removed journal row", async () => {
    const f = fixture();
    let original!: ImageGenerationBody;
    const calls: string[] = [];
    vi.spyOn(api, "request").mockImplementation((async (method: string, path: string, body?: unknown) => {
      calls.push(`${method} ${path}`);
      if (method === "POST") original = structuredClone(body as ImageGenerationBody);
      return receipt(original);
    }) as typeof api.request);
    await f.production.generate(f.request); f.values.delete(imageRequestJournalKey(scope));
    await expect(f.production.start()).resolves.toBeUndefined();
    expect(calls).toEqual(["POST /runtime/runs", `GET /runtime/runs/${original.id}`]);
    expect(f.production.pendingImageRuns()).toEqual([]); expect(f.storage.getItem(imageRequestJournalKey(scope))).toBeNull();
    expect(f.production.card(ids.shot1).active).toBe(1); expect(f.deps.api.cancelRun).not.toHaveBeenCalled();
  });

  it("preserves the existing nil-target named-provider network retry contract", async () => {
    let sent: ImageGenerationBody | undefined;
    const calls: string[] = [];
    vi.spyOn(api, "request").mockImplementation((async (method: string, path: string, body: unknown) => {
      calls.push(`${method} ${path}`);
      if (!sent) { sent = structuredClone(body as ImageGenerationBody); throw new OrafoApiError(0, { code: "network", message: "legacy path" }); }
      expect(body).toEqual(sent); return receipt(sent);
    }) as typeof api.request);
    await createImageRun({ id: id(301), projectId: ids.project, branchId: ids.branch, targetObjectId: ids.char1, goal: "角色设定", size: "864x1152", imageProvider: "qwen-image-3.0-pro", referenceAssetIds: [] });
    expect(calls).toEqual(["POST /runtime/runs", "POST /runtime/runs"]);
  });
});

import { beforeEach, describe, expect, it, vi } from "vitest";
import { ids, snapshotFixture } from "./fixtures";
import { api, OrafoApiError } from "./http";
import { getSnapshot } from "./projects";
import { ANCHOR_TAG, ANCHOR_TAGS, adoptWorkspaceAnchorTake, collectWorkspaceAnchors, createWorkspaceAnchor, inspectAnchorOperation, listAnchorOperations, prepareAnchorOperation, readAnchorSnapshot, settleAnchorOperation, updateWorkspaceAnchor, uploadWorkspaceAnchor, type AnchorContext, type AnchorSnapshot } from "./workspace-anchors";
vi.mock("./projects", () => ({ getSnapshot: vi.fn() }));
vi.mock("./http", async original => ({ ...await original<typeof import("./http")>(), api: { request: vi.fn(), requestBlob: vi.fn() } }));
const ctx: AnchorContext = { session: { role: "owner", csrfToken: "test", user: { id: ids.char1, name: "测试", role: "owner" }, workspace: { id: ids.char2, name: "测试", role: "owner" } }, projectId: ids.project, branchId: ids.branch };
let snapshot: AnchorSnapshot;
const request = vi.mocked(api.request);
const writes = () => request.mock.calls.filter(([method]) => method === "POST");
function storage() { const values = new Map<string, string>(); return { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => values.set(key, value) }; }
beforeEach(() => {
  vi.stubGlobal("localStorage", storage()); request.mockReset(); vi.mocked(getSnapshot).mockReset();
  snapshot = snapshotFixture() as AnchorSnapshot;
  snapshot.entities.push({ id: ids.note, type: "prop", title: "信封", content: "旧邮戳仍清晰", revision: 3, properties: { tags: [ANCHOR_TAG, ANCHOR_TAGS.prop] } });
  snapshot.entities = snapshot.entities.filter((entry, index, all) => entry.id !== ids.note || index === all.findLastIndex(candidate => candidate.id === ids.note));
  snapshot.takes.push({ id: ids.run, entityId: ids.note, assetId: ids.asset, selected: false, revision: 2, createdAt: "2026-10-16T00:00:00Z" });
  vi.mocked(getSnapshot).mockImplementation(async () => snapshot);
  request.mockImplementation((async (method: string, _path: string, body?: unknown) => method === "POST" ? { commandId: (body as { commandId: string }).commandId, projectRevision: 2, revisions: {} } : {}) as typeof api.request);
});
describe("native workspace anchors", () => {
  it.each(["prop", "pose", "voice"] as const)("creates a real %s entity and nearby board placement without generating media", async kind => {
    await createWorkspaceAnchor(ctx, { kind, title: "参考", content: "人工填写的说明" });
    const body = writes()[0][2] as any;
    expect(body.payload).toMatchObject({ type: { prop: "prop", pose: "reference", voice: "audio" }[kind], properties: { tags: [ANCHOR_TAG, ANCHOR_TAGS[kind]] } });
    expect(body.payload.x).toBeGreaterThan(0); expect(body.payload.x).toBeLessThan(50000); expect(body.payload.y).toBeGreaterThanOrEqual(40);
    expect(writes()).toHaveLength(1); expect(writes()[0][1]).toBe(`/projects/${ids.project}/commands`);
  });
  it("projects only marked native anchors and their own compatible takes", () => {
    const anchors = collectWorkspaceAnchors(snapshot);
    expect(anchors).toHaveLength(1); expect(anchors[0].takes.map(take => take.id)).toEqual([ids.run]);
    expect(anchors[0].takes[0].url).toBe(`/api/v1/assets/${ids.asset}/file`);
  });
  it("accepts native preparation props without private anchor tags while ordinary audio and references stay outside", async () => {
    const prop = snapshot.entities.find(entity => entity.id === ids.note)!;
    prop.properties = { tags: ["preparation", "subject"] };
    snapshot.entities.push({ id: crypto.randomUUID(), type: "audio", title: "普通录音", content: "", revision: 1, properties: {} });
    snapshot.entities.push({ id: crypto.randomUUID(), type: "reference", title: "普通资料", content: "", revision: 1, properties: {} });
    expect(collectWorkspaceAnchors(snapshot).map(anchor => anchor.id)).toEqual([ids.note]);
    await updateWorkspaceAnchor(ctx, ids.note, { title: "可编辑的准备道具", content: "原生 prop", revision: 3 });
    expect(writes()[0][2]).toMatchObject({ type: "entity.update", payload: { id: ids.note } });
  });
  it("rejects stale edits after flushing and rereading the saved entity", async () => {
    const flush = vi.fn(async () => { snapshot.entities.find(entity => entity.id === ids.note)!.revision = 4; });
    await expect(updateWorkspaceAnchor({ ...ctx, onBeforeMutation: flush }, ids.note, { title: "信封", content: "不能覆盖", revision: 3 })).rejects.toThrow("资料已更新");
    expect(flush).toHaveBeenCalledOnce(); expect(writes()).toHaveLength(0);
  });
  it("adopts only an own anchor take with both actual revisions", async () => {
    await expect(adoptWorkspaceAnchorTake(ctx, ids.note, ids.take)).rejects.toThrow("只能采用");
    await adoptWorkspaceAnchorTake(ctx, ids.note, ids.run);
    expect(writes()[0][2]).toMatchObject({ type: "take.select", scope: { entityIds: [ids.note] }, expectedRevisions: { [ids.note]: 3, [ids.run]: 2 }, payload: { id: ids.run } });
  });
  it("records the operation before a lost POST, reloads its identity and never resends it", async () => {
    request.mockImplementationOnce((async () => { expect(listAnchorOperations(ctx)).toHaveLength(1); throw new OrafoApiError(0, { code: "network", message: "private" }); }) as typeof api.request);
    await expect(createWorkspaceAnchor(ctx, { kind: "pose", title: "台上站位", content: "只是一张参考图的说明" })).rejects.toThrow("提交结果待核对");
    const operation = listAnchorOperations(ctx)[0]; expect(operation.state).toBe("unknown");
    await expect(createWorkspaceAnchor(ctx, { kind: "pose", title: "台上站位", content: "相同请求" })).rejects.toThrow("不要再次建立");
    expect(writes()).toHaveLength(1);
    const payload = operation.request.payload as any;
    snapshot.entities.push({ ...payload, revision: 1 });
    await expect(inspectAnchorOperation(ctx, operation)).resolves.toContain("没有重新提交");
    expect(listAnchorOperations(ctx)[0].state).toBe("confirmed"); expect(writes()).toHaveLength(1);
  });
  it("retains a successful command receipt when only refresh fails", async () => {
    await updateWorkspaceAnchor({ ...ctx, onRefresh: async () => { throw new Error("offline refresh"); } }, ids.note, { title: "旧信", content: "邮戳", revision: 3 });
    expect(listAnchorOperations(ctx)[0].state).toBe("accepted");
  });
  it("persists the command identity while its POST response is still pending", async () => {
    let finish!: () => void;
    request.mockImplementationOnce((async (_method: string, _path: string, body: any) => new Promise<unknown>(resolve => { expect(listAnchorOperations(ctx)[0]).toMatchObject({ id: body.commandId, state: "submitting" }); finish = () => resolve({ commandId: body.commandId, projectRevision: 2, revisions: {} }); })) as typeof api.request);
    const pending = updateWorkspaceAnchor(ctx, ids.note, { title: "信封", content: "修改邮戳", revision: 3 });
    await vi.waitFor(() => expect(writes()).toHaveLength(1));
    expect(listAnchorOperations(ctx)[0].state).toBe("submitting"); finish(); await pending;
    expect(listAnchorOperations(ctx)[0].state).toBe("accepted");
  });
  it("marks an explicit creation rejection without resending or treating it as an existing object", async () => {
    request.mockRejectedValueOnce(new OrafoApiError(422, { code: "invalid_argument", message: "private" }));
    await expect(createWorkspaceAnchor(ctx, { kind: "prop", title: "邮袋", content: "旧邮袋" })).rejects.toThrow("操作没有完成");
    expect(listAnchorOperations(ctx)[0].state).toBe("rejected"); expect(writes()).toHaveLength(1);
  });
  it("never submits when the browser cannot preserve the operation identity", async () => {
    vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => { throw new Error("quota"); } });
    await expect(updateWorkspaceAnchor(ctx, ids.note, { title: "邮袋", content: "旧邮袋", revision: 3 })).rejects.toThrow("本次没有提交");
    expect(writes()).toHaveLength(0);
  });
  it("retains an old unresolved identity when later completed records reach the history limit", () => {
    const original = prepareAnchorOperation(ctx, { id: crypto.randomUUID(), targetId: ids.note, type: "asset.upload", kind: "upload", request: { entityId: ids.note } });
    settleAnchorOperation(ctx, original, "unknown");
    for (let count = 0; count < 70; count++) {
      const operation = prepareAnchorOperation(ctx, { id: crypto.randomUUID(), targetId: crypto.randomUUID(), type: "entity.update", kind: "command", request: {} });
      settleAnchorOperation(ctx, operation, "accepted");
    }
    expect(listAnchorOperations(ctx)).toHaveLength(60);
    expect(listAnchorOperations(ctx).find(entry => entry.id === original.id)?.state).toBe("unknown");
  });
  it("refuses a foreign branch before writing", async () => {
    await expect(readAnchorSnapshot({ ...ctx, branchId: ids.char1 }, true)).rejects.toThrow("方案已变化"); expect(writes()).toHaveLength(0);
  });
  it("resolves an unknown upload by its exact backend operation provenance, without reuploading", async () => {
    request.mockRejectedValueOnce(new OrafoApiError(503, { code: "upstream", message: "private" }));
    await expect(uploadWorkspaceAnchor(ctx, ids.note, new Blob(["bytes"], { type: "image/png" }), "参考.png")).rejects.toThrow("提交结果待核对");
    const operation = listAnchorOperations(ctx)[0]; expect(writes()[0][3]).toEqual({ "Idempotency-Key": operation.id });
    snapshot.takes.push({ id: ids.runNew, entityId: ids.note, assetId: ids.asset, selected: false, revision: 1, provenance: { operationId: operation.id }, createdAt: "2026-10-16T00:00:00Z" });
    await expect(inspectAnchorOperation(ctx, operation)).resolves.toContain("没有重新提交"); expect(writes()).toHaveLength(1);
  });
});

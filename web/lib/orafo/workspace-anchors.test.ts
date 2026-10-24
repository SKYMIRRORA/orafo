import { beforeEach, describe, expect, it, vi } from "vitest";
import { ids, snapshotFixture } from "./fixtures";
import { api, OrafoApiError } from "./http";
import { getSnapshot } from "./projects";
import { ANCHOR_TAG, ANCHOR_TAGS, adoptWorkspaceAnchorTake, anchorReferenceScopeAllowed, collectWorkspaceAnchors, createWorkspaceAnchor, inspectAnchorOperation, listAnchorOperations, prepareAnchorOperation, readAnchorSnapshot, resolveWorkspaceAnchorSelection, reuseWorkspaceAnchorMedia, settleAnchorOperation, submitAnchorCommand, updateWorkspaceAnchor, uploadWorkspaceAnchor, type AnchorContext, type AnchorSnapshot } from "./workspace-anchors";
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

describe("immutable original command receipt recovery", () => {
  it("limits foreign originals to an explicit shot fixed object edge while preserving local reference roles", () => {
    expect(anchorReferenceScopeAllowed(ids.project, ids.hidden, "shot", "object", "fixed")).toBe(true);
    for (const [target, role, policy] of [[undefined, "object", "fixed"], ["script", "object", "fixed"], ["shot", "text", "fixed"], ["shot", "object", "current"]]) expect(anchorReferenceScopeAllowed(ids.project, ids.hidden, target, role!, policy!)).toBe(false);
    expect(anchorReferenceScopeAllowed(ids.project, ids.project, "script", "text", "current")).toBe(true);
    expect(anchorReferenceScopeAllowed(ids.project, undefined, "script", "text", "current")).toBe(true);
  });
  async function lostCommand(type = "reference.bind") {
    request.mockRejectedValueOnce(new OrafoApiError(0, { code: "network", message: "lost POST response" }));
    await expect(submitAnchorCommand(ctx, { type, targetId: ids.note, entityIds: [ids.note], expected: { [ids.note]: 3 }, payload: type === "take.select" ? { id: ids.run } : { id: ids.reference, ...(["reference.delete", "board.item.delete"].includes(type) ? {} : { spec: { sourceEntityId: ids.note, takeId: ids.run, name: "原件", status: "confirmed", versionPolicy: "fixed" } }) } })).rejects.toThrow("提交结果待核对");
    return listAnchorOperations(ctx)[0];
  }
  const receiptFor = (operation: Awaited<ReturnType<typeof lostCommand>>) => ({ kind: "command-receipt", schemaVersion: 1, state: "accepted", identity: { workspaceId: ctx.session.workspace.id, projectId: ids.project, branchId: ids.branch, commandId: operation.id }, request: structuredClone(operation.request), result: { commandId: operation.id, branchId: ids.branch }, code: "COMMAND_ACCEPTED" });

  it.each(["reference.bind", "reference.update", "reference.delete", "board.item.delete", "take.select", "take.reuse", "novel.episode.link", "novel.episode.prop.reuse"])("recovers %s through one GET of the exact original receipt after later edits", async type => {
    const operation = await lostCommand(type);
    snapshot.referenceBindings = [];
    snapshot.entities.find(row => row.id === ids.note)!.revision = 99;
    snapshot.takes.find(row => row.id === ids.run)!.selected = false;
    const receipt = receiptFor(operation);
    receipt.request = Object.fromEntries(Object.entries(receipt.request).reverse());
    request.mockResolvedValueOnce(receipt);
    await expect(inspectAnchorOperation(ctx, operation)).resolves.toContain("后来的修改保留");
    expect(listAnchorOperations(ctx).find(row => row.id === operation.id)?.state).toBe("confirmed");
    expect(request.mock.calls.filter(([method]) => method === "GET")).toEqual([["GET", `/projects/${ids.project}/commands/${operation.id}/receipt?branchId=${ids.branch}`]]);
    expect(getSnapshot).not.toHaveBeenCalled();
    expect(writes()).toHaveLength(1);
  });

  it("records an exact permanent rejection without posting or projecting the current binding", async () => {
    const operation = await lostCommand();
    request.mockResolvedValueOnce({ ...receiptFor(operation), state: "rejected", result: null, code: "revision_conflict" });
    await expect(inspectAnchorOperation(ctx, operation)).resolves.toContain("明确拒绝");
    expect(listAnchorOperations(ctx)[0].state).toBe("rejected");
    expect(getSnapshot).not.toHaveBeenCalled();
    expect(writes()).toHaveLength(1);
  });

  it("does not settle a contradictory rejected receipt that still contains an accepted result", async () => {
    const operation = await lostCommand();
    request.mockResolvedValueOnce({ ...receiptFor(operation), state: "rejected", code: "revision_conflict" });
    await expect(inspectAnchorOperation(ctx, operation)).resolves.toContain("保留原身份");
    expect(listAnchorOperations(ctx)[0].state).toBe("unknown");
    expect(writes()).toHaveLength(1);
  });

  it.each(["workspace", "project", "branch", "command", "actor", "payload", "revision", "extra parameter", "result command", "result branch", "old committed state", "unsupported schema"])("does not settle an original operation from a mismatched %s receipt", async mismatch => {
    const operation = await lostCommand();
    const receipt = receiptFor(operation);
    if (mismatch === "workspace") receipt.identity.workspaceId = ids.project;
    if (mismatch === "project") receipt.identity.projectId = ids.char1;
    if (mismatch === "branch") receipt.identity.branchId = ids.char1;
    if (mismatch === "command") receipt.identity.commandId = ids.runNew;
    if (mismatch === "actor") receipt.request.actor = { kind: "user", id: ids.char2 };
    if (mismatch === "payload") receipt.request.payload = { id: ids.reference, spec: { name: "后来的绑定" } };
    if (mismatch === "revision") receipt.request.expectedRevisions = { [ids.note]: 4 };
    if (mismatch === "extra parameter") receipt.request.causationId = ids.runNew;
    if (mismatch === "result command") receipt.result.commandId = ids.runNew;
    if (mismatch === "result branch") receipt.result.branchId = ids.char1;
    if (mismatch === "old committed state") receipt.state = "committed";
    if (mismatch === "unsupported schema") receipt.schemaVersion = 2;
    request.mockResolvedValueOnce(receipt);
    await expect(inspectAnchorOperation(ctx, operation)).resolves.toContain("保留原身份");
    expect(listAnchorOperations(ctx)[0].state).toBe("unknown");
    expect(getSnapshot).not.toHaveBeenCalled();
    expect(writes()).toHaveLength(1);
  });

  it("refuses an incomplete local identity before looking up any receipt", async () => {
    const operation = await lostCommand();
    operation.request = {};
    await expect(inspectAnchorOperation(ctx, operation)).rejects.toThrow("身份或范围无法核对");
    expect(request.mock.calls.some(([method]) => method === "GET")).toBe(false);
    expect(listAnchorOperations(ctx)[0].state).toBe("unknown");
    expect(writes()).toHaveLength(1);
  });

  it.each(["not_found", "legacy_unverifiable", "revoked"])("keeps %s results unresolved and never retries the original POST", async state => {
    const operation = await lostCommand();
    if (state === "revoked") request.mockRejectedValueOnce(new OrafoApiError(403, { code: "forbidden", message: "permission revoked" }));
    else request.mockResolvedValueOnce({ ...receiptFor(operation), state, request: null, result: null });
    await expect(inspectAnchorOperation(ctx, operation)).resolves.toContain("保留");
    expect(listAnchorOperations(ctx)[0].state).toBe("unknown");
    expect(getSnapshot).not.toHaveBeenCalled();
    expect(writes()).toHaveLength(1);
  });
});
describe("native workspace anchors", () => {
  it("holds a disappeared P selection instead of borrowing Q, including when every live anchor disappeared", () => {
    const p = collectWorkspaceAnchors(snapshot)[0], q = { ...p, id: ids.runNew, title: "另一个道具Q" };
    expect(resolveWorkspaceAnchorSelection([q], p.id, p)).toEqual({ anchor: p, missing: true });
    expect(resolveWorkspaceAnchorSelection([], p.id, p)).toEqual({ anchor: p, missing: true });
    expect(resolveWorkspaceAnchorSelection([q], p.id, null)).toEqual({ anchor: null, missing: true });
    expect(resolveWorkspaceAnchorSelection([q], q.id, p)).toEqual({ anchor: q, missing: false });
  });
  it.each(["create", "update"])("recovers an ordinary native prop %s from the original full receipt after later edits", async action => {
    request.mockRejectedValueOnce(new OrafoApiError(0, { code: "network", message: "lost" }));
    const work = action === "create" ? createWorkspaceAnchor(ctx, { kind: "prop", title: "原生信封", content: "原始说明" }) : updateWorkspaceAnchor(ctx, ids.note, { title: "原生信封", content: "原始说明", revision: 3 });
    await expect(work).rejects.toThrow("结果待核对");
    const operation = listAnchorOperations(ctx)[0]; expect(operation.nativeTargetType).toBe("prop");
    snapshot.entities = snapshot.entities.filter(entity => entity.id !== operation.targetId);
    request.mockResolvedValueOnce({ kind: "command-receipt", schemaVersion: 1, state: "accepted", identity: { workspaceId: ctx.session.workspace.id, projectId: ids.project, branchId: ids.branch, commandId: operation.id }, request: operation.request, result: { commandId: operation.id, branchId: ids.branch } });
    vi.mocked(getSnapshot).mockClear();
    await expect(inspectAnchorOperation(ctx, operation)).resolves.toContain("完整提交回执");
    expect(getSnapshot).not.toHaveBeenCalled(); expect(writes()).toHaveLength(1);
    expect(request.mock.calls.at(-1)).toEqual(["GET", `/projects/${ids.project}/commands/${operation.id}/receipt?branchId=${ids.branch}`]);
  });
  it("reuses one real original Take as a same-Asset prop candidate without downloading, uploading or selecting", async () => {
    const original = snapshot.takes.find(take => take.id === ids.take)!;
    const asset = snapshot.assets.find(asset => asset.id === original.assetId)!;
    asset.sha256 = "a".repeat(64);
    original.selected = false;
    await reuseWorkspaceAnchorMedia(ctx, ids.note, original.id);
    const command = writes()[0][2] as any;
    expect(command).toMatchObject({ type: "take.reuse", scope: { entityIds: [original.entityId, ids.note] }, expectedRevisions: { [original.entityId]: snapshot.entities.find(entity => entity.id === original.entityId)!.revision, [original.id]: original.revision, [ids.note]: 3 }, payload: { entityId: ids.note, sourceEntityId: original.entityId, sourceTakeId: original.id, assetId: asset.id, sha256: asset.sha256 } });
    expect(command.payload.id).not.toBe(original.id);
    expect(writes()).toHaveLength(1); expect(request.mock.calls).toHaveLength(1); expect(api.requestBlob).not.toHaveBeenCalled();
    expect(listAnchorOperations(ctx)[0]).toMatchObject({ type: "take.reuse", state: "accepted" });
  });
  it.each(["rejected", "missing-sha", "missing-source", "wrong-type"])("refuses %s source candidates before take.reuse", async kind => {
    const original = snapshot.takes.find(take => take.id === ids.take)!;
    const asset = snapshot.assets.find(asset => asset.id === original.assetId)!;
    asset.sha256 = "a".repeat(64);
    if (kind === "rejected") original.status = "rejected";
    if (kind === "missing-sha") delete asset.sha256;
    if (kind === "missing-source") snapshot.entities = snapshot.entities.filter(entity => entity.id !== original.entityId);
    if (kind === "wrong-type") asset.mimeType = "video/mp4";
    await expect(reuseWorkspaceAnchorMedia(ctx, ids.note, original.id)).rejects.toThrow("原候选与原件校验值");
    expect(writes()).toHaveLength(0);
  });
  it("does not dispatch same-Asset reuse when the original operation journal cannot persist", async () => {
    const original = snapshot.takes.find(take => take.id === ids.take)!;
    snapshot.assets.find(asset => asset.id === original.assetId)!.sha256 = "a".repeat(64);
    vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => { throw new Error("quota"); } });
    await expect(reuseWorkspaceAnchorMedia(ctx, ids.note, original.id)).rejects.toThrow("本机无法保存操作身份");
    expect(writes()).toHaveLength(0);
  });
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

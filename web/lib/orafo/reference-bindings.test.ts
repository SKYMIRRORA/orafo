import { beforeEach, describe, expect, it, vi } from "vitest";
import { ids, snapshotFixture } from "./fixtures";
import { api, OrafoApiError } from "./http";
import { getSnapshot } from "./projects";
import { ANCHOR_TAG, ANCHOR_TAGS, inspectAnchorOperation, listAnchorOperations, type AnchorContext, type AnchorSnapshot } from "./workspace-anchors";
import { readAnchorReferences, referenceStatusLabel, removeAnchorReference, removeShotPropReference, saveAnchorReference, shotPropReferenceRows } from "./reference-bindings";
vi.mock("./projects", () => ({ getSnapshot: vi.fn() }));
vi.mock("./http", async original => ({ ...await original<typeof import("./http")>(), api: { request: vi.fn() } }));
const ctx: AnchorContext = { session: { role: "owner", csrfToken: "test", user: { id: ids.char1, name: "测试", role: "owner" }, workspace: { id: ids.char2, name: "测试", role: "owner" } }, projectId: ids.project, branchId: ids.branch };
let snapshot: AnchorSnapshot;
const request = vi.mocked(api.request); const writes = () => request.mock.calls.filter(([method]) => method === "POST");
beforeEach(() => {
  const values = new Map<string, string>(); vi.stubGlobal("localStorage", { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => values.set(key, value) });
  snapshot = snapshotFixture() as AnchorSnapshot; snapshot.entities = snapshot.entities.filter(entity => entity.id !== ids.note);
  snapshot.entities.push({ id: ids.note, type: "prop", title: "信封", content: "旧邮戳", revision: 3, properties: { tags: [ANCHOR_TAG, ANCHOR_TAGS.prop] } });
  snapshot.takes.push({ id: ids.run, entityId: ids.note, assetId: ids.asset, selected: true, revision: 2, createdAt: "2026-10-16T00:00:00Z" }); snapshot.referenceBindings = [];
  vi.mocked(getSnapshot).mockReset().mockImplementation(async () => snapshot); request.mockReset().mockImplementation((async (method: string, _path: string, body?: unknown) => method === "POST" ? { commandId: (body as any).commandId, projectRevision: 2, revisions: {} } : { input: { branchId: ids.branch, references: [] }, bindings: snapshot.referenceBindings }) as typeof api.request);
});
const input = () => ({ sourceId: ids.note, sourceRevision: 3, targetId: ids.shot1, role: "object" as const, policy: "fixed" as "fixed" | "current", name: "信封连续性", explanation: "沿用旧邮戳", takeId: ids.run });
describe("versioned anchor references", () => {
  it("shows the exact fixed original Take and asset on only the bound shot, preserving a missing prop source", async () => {
    await saveAnchorReference(ctx, input());
    const payload = (writes()[0][2] as any).payload;
    const binding = { ...payload, revision: 1, sourceSnapshot: { entityId: ids.note, type: "prop", title: "原信封", takeId: ids.run, asset: { id: ids.assetOld, sha256: "a".repeat(64) } } };
    snapshot.entities = snapshot.entities.filter(entity => entity.id !== ids.note);
    const rows = shotPropReferenceRows(snapshot, [binding], ids.shot1);
    expect(rows).toEqual([{ binding, sourceTitle: "原信封", sourceExists: false, takeId: ids.run, assetId: ids.assetOld, sha256: "a".repeat(64) }]);
    expect(shotPropReferenceRows(snapshot, [binding], ids.shot2)).toEqual([]);
    expect(shotPropReferenceRows(snapshot, [{ ...binding, sourceSnapshot: { ...(binding.sourceSnapshot as any), takeId: ids.takeNew } }], ids.shot1)[0].assetId).toBeUndefined();
  });
  it("removes an expired prop reference from its surviving target without claiming the deleted source exists", async () => {
    await saveAnchorReference(ctx, input()); const payload = (writes()[0][2] as any).payload;
    snapshot.referenceBindings = [{ ...payload, revision: 4, sourceSnapshot: { entityId: ids.note, type: "prop", title: "旧信封" } }];
    snapshot.entities = snapshot.entities.filter(entity => entity.id !== ids.note);
    await removeShotPropReference(ctx, ids.shot1, payload.id, 4);
    expect(writes()[1][2]).toMatchObject({ type: "reference.delete", scope: { entityIds: [ids.shot1] }, expectedRevisions: { [payload.id]: 4, [ids.shot1]: snapshot.entities.find(entity => entity.id === ids.shot1)!.revision }, payload: { id: payload.id } });
    await expect(removeShotPropReference(ctx, ids.shot2, payload.id, 4)).rejects.toThrow("本镜或道具引用已变化");
    expect(writes()).toHaveLength(2);
  });
  it.each(["fixed", "current"] as const)("saves %s using real source and target without invoking a model", async policy => {
    await saveAnchorReference(ctx, { ...input(), policy }); const body = writes()[0][2] as any;
    expect(body.type).toBe("reference.bind"); expect(body.scope.entityIds).toEqual([ids.note, ids.shot1]); expect(body.expectedRevisions[ids.note]).toBe(3);
    expect(body.payload.spec).toMatchObject({ sourceEntityId: ids.note, targetEntityId: ids.shot1, sourceRevision: 3, role: "object", versionPolicy: policy, status: "confirmed", origin: "manual", range: { kind: "whole" } });
    if (policy === "fixed") expect(body.payload.spec.takeId).toBe(ids.run); else expect(body.payload.spec).not.toHaveProperty("takeId");
    expect(writes()).toHaveLength(1);
  });
  it("rejects stale source, foreign take and incompatible uses before submitting", async () => {
    await expect(saveAnchorReference(ctx, { ...input(), sourceRevision: 2 })).rejects.toThrow("来源资料已更新");
    await expect(saveAnchorReference(ctx, { ...input(), takeId: ids.take })).rejects.toThrow("先采用并核对");
    await expect(saveAnchorReference(ctx, { ...input(), role: "audio" })).rejects.toThrow("用途与当前"); expect(writes()).toHaveLength(0);
  });
  it("permits a saved text reference without a media take", async () => {
    snapshot.takes = snapshot.takes.filter(take => take.entityId !== ids.note);
    await saveAnchorReference(ctx, { ...input(), role: "text", takeId: undefined });
    expect((writes()[0][2] as any).payload.spec).toMatchObject({ role: "text", versionPolicy: "fixed" });
    expect((writes()[0][2] as any).payload.spec).not.toHaveProperty("takeId");
  });
  it("does not offer audio entities as backend-unsupported text sources", async () => {
    snapshot.entities.find(entity => entity.id === ids.note)!.type = "audio";
    snapshot.entities.find(entity => entity.id === ids.note)!.properties = { tags: [ANCHOR_TAG, ANCHOR_TAGS.voice] };
    await expect(saveAnchorReference(ctx, { ...input(), role: "text" })).rejects.toThrow("用途与当前");
    expect(writes()).toHaveLength(0);
  });
  it("pins the selected take on fixed text references just as the backend normalizes it", async () => {
    await saveAnchorReference(ctx, { ...input(), role: "text" });
    expect((writes()[0][2] as any).payload.spec).toMatchObject({ role: "text", takeId: ids.run });
  });
  it("can check an unknown binding with reordered server JSON keys without another POST", async () => {
    request.mockRejectedValueOnce(new OrafoApiError(0, { code: "network", message: "private" }));
    await expect(saveAnchorReference(ctx, input())).rejects.toThrow("提交结果待核对");
    const operation = listAnchorOperations(ctx)[0]; const payload = operation.request.payload as any;
    snapshot.referenceBindings = [{ id: payload.id, revision: 1, spec: Object.fromEntries(Object.entries(payload.spec).reverse()) as any }];
    await expect(inspectAnchorOperation(ctx, operation)).resolves.toContain("没有重新提交"); expect(writes()).toHaveLength(1);
  });
  it("updates and removes only the selected binding at its current revision", async () => {
    await saveAnchorReference(ctx, input()); const created = (writes()[0][2] as any).payload;
    snapshot.referenceBindings = [{ id: created.id, revision: 4, spec: created.spec }];
    await expect(saveAnchorReference(ctx, { ...input(), bindingId: created.id, bindingRevision: 3 })).rejects.toThrow("引用已变化");
    await saveAnchorReference(ctx, { ...input(), bindingId: created.id, bindingRevision: 4, policy: "current" });
    expect((writes()[1][2] as any)).toMatchObject({ type: "reference.update", expectedRevisions: { [created.id]: 4, [ids.note]: 3 } });
    await removeAnchorReference(ctx, ids.note, created.id, 4);
    expect((writes()[2][2] as any)).toMatchObject({ type: "reference.delete", payload: { id: created.id }, expectedRevisions: { [created.id]: 4 } });
    expect(writes().some(([, , body]) => (body as any).type === "entity.delete")).toBe(false);
  });
  it("shows the server's fixed historical or changed current resolution instead of claiming it was consumed", async () => {
    await saveAnchorReference(ctx, input()); const payload = (writes()[0][2] as any).payload;
    snapshot.referenceBindings = [{ ...payload, revision: 1 }];
    request.mockResolvedValueOnce({ input: { branchId: ids.branch, references: [{ bindingId: payload.id, revision: 1, status: "fixed_older" }] }, bindings: snapshot.referenceBindings });
    const state = await readAnchorReferences(ctx, snapshot); expect(referenceStatusLabel(state.bindings[0], state)).toBe("固定沿用旧版本");
    state.resolved[0].status = "current_changed"; expect(referenceStatusLabel(state.bindings[0], state)).toBe("来源已变化，请核对");
  });
});

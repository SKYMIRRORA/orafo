import { beforeEach, describe, expect, it, vi } from "vitest";
import { ids, snapshotFixture } from "./fixtures";
import { api, OrafoApiError } from "./http";
import { getSnapshot } from "./projects";
import { parseNovelSource } from "./novel-source";
import { DEFAULT_NOVEL_SETTINGS } from "./novel-adaptation";
import { loadNovelWorkspace, type NovelWorkspaceState } from "./novel-workflow";
import { collectNovelPropMaterials, establishNovelPropMaterial, NOVEL_PROP_SOURCES } from "./novel-prop-materials";
import { inspectAnchorOperation, listAnchorOperations, type AnchorContext, type AnchorSnapshot } from "./workspace-anchors";

vi.mock("./projects", () => ({ getSnapshot: vi.fn() }));
vi.mock("./novel-workflow", () => ({ loadNovelWorkspace: vi.fn() }));
vi.mock("./http", async original => ({ ...await original<typeof import("./http")>(), api: { request: vi.fn() } }));
const scope = { projectId: ids.project, branchId: ids.branch, scriptId: ids.story };
const ctx: AnchorContext = { session: { role: "owner", csrfToken: "test", user: { id: ids.char1, name: "测试", role: "owner" }, workspace: { id: ids.char2, name: "测试", role: "owner" } }, projectId: ids.project, branchId: ids.branch };
let snapshot: AnchorSnapshot, state: NovelWorkspaceState;
const request = vi.mocked(api.request);
const writes = () => request.mock.calls.filter(([method]) => method === "POST");
beforeEach(async () => {
  vi.clearAllMocks();
  const values = new Map<string, string>(); vi.stubGlobal("localStorage", { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => values.set(key, value) });
  snapshot = snapshotFixture();
  const source = await parseNovelSource("第一章\n她把信封交给他。\n第二章\n他收起信封。", { fileName: "原著.txt" });
  const entity = { id: "chunk:e:envelope", kind: "prop" as const, name: "信封", aliases: [], description: "旧信封", evidence: [{ start: 7, end: 9, quote: "信封" }] };
  state = { source, settings: DEFAULT_NOVEL_SETTINGS, analyses: [], canon: { sourceHash: source.normalizedHash, chapterRevision: source.chapterRevision, summary: "交接信封", entities: [entity], events: [], questions: [], coveredChunkIds: [], basisHash: "a".repeat(64) }, canonReviewed: true, canonBasisRevisions: { [ids.note]: 3, [ids.hidden]: 5, [ids.reference]: 7 }, outline: null, episodes: [], jobs: [] };
  vi.mocked(loadNovelWorkspace).mockImplementation(async () => structuredClone(state));
  vi.mocked(getSnapshot).mockImplementation(async () => snapshot);
  request.mockImplementation((async (method: string, _path: string, raw?: unknown) => {
    if (method !== "POST") throw new Error("Unexpected read");
    const body = raw as any;
    if (body.type === "entity.create") snapshot.entities.push({ ...body.payload, revision: 1 });
    if (body.type === "entity.update") { const old = snapshot.entities.find(entity => entity.id === body.payload.id)!; Object.assign(old, body.payload, { revision: old.revision + 1 }); }
    return { commandId: body.commandId, projectRevision: 9, revisions: { [body.payload.id]: 1 } };
  }) as typeof api.request);
});
const input = () => ({ canonEntityId: state.canon!.entities[0].id, canonHash: state.canon!.basisHash! });

describe("reviewed novel canon prop to original workspace material", () => {
  it("creates one stable native prop with exact source identities and evidence; reopening is GET only", async () => {
    const id = await establishNovelPropMaterial(ctx, scope, input());
    const command = writes()[0][2] as any;
    expect(command.payload).toMatchObject({ id, type: "prop", title: "信封", content: "旧信封", properties: { [NOVEL_PROP_SOURCES]: [{ scope, sourceHash: state.source!.normalizedHash, chapterRevision: state.source!.chapterRevision, canonHash: state.canon!.basisHash, canonEntityId: input().canonEntityId, evidence: state.canon!.entities[0].evidence, basisRevisions: state.canonBasisRevisions }] } });
    expect(command.expectedRevisions).toEqual(state.canonBasisRevisions);
    expect(command.scope.entityIds).toEqual(expect.arrayContaining([id, ids.note, ids.hidden, ids.reference]));
    await expect(establishNovelPropMaterial(ctx, scope, input())).resolves.toBe(id);
    expect(writes()).toHaveLength(1); expect(snapshot.takes).toEqual(snapshotFixture().takes);
    expect(collectNovelPropMaterials(scope, state, snapshot)[0]).toMatchObject({ status: "current", anchor: { id } });
  });
  it("keeps same-name canon identities separate rather than guessing a shared prop", async () => {
    const one = await establishNovelPropMaterial(ctx, scope, input());
    state.canon!.entities.push({ ...state.canon!.entities[0], id: "other-chunk:e:envelope" });
    const two = await establishNovelPropMaterial(ctx, scope, { canonEntityId: "other-chunk:e:envelope", canonHash: state.canon!.basisHash! });
    expect(one).not.toBe(two); expect(writes()).toHaveLength(2);
  });
  it("accepts JSONB object-key reordering after save but preserves exact ordered evidence contents", async () => {
    state.canon!.entities[0].evidence.push({ start: 0, end: 1, quote: "第" });
    const id = await establishNovelPropMaterial(ctx, scope, input());
    const source = (snapshot.entities.find(entity => entity.id === id)!.properties![NOVEL_PROP_SOURCES] as any[])[0];
    source.evidence = source.evidence.map((item: Record<string, unknown>) => Object.fromEntries(Object.entries(item).reverse()));
    expect(collectNovelPropMaterials(scope, state, snapshot)[0].status).toBe("current");
    source.evidence.reverse();
    expect(collectNovelPropMaterials(scope, state, snapshot)[0].status).toBe("stale");
    source.evidence.reverse(); source.evidence[0].quote = "不同引文";
    expect(collectNovelPropMaterials(scope, state, snapshot)[0].status).toBe("stale");
    expect(writes()).toHaveLength(1);
  });
  it.each([ids.note, ids.hidden, ids.reference])("requires explicit source refresh after same-content basis note %s changes revision", async noteId => {
    const id = await establishNovelPropMaterial(ctx, scope, input());
    const prop = snapshot.entities.find(entity => entity.id === id)!;
    prop.content = "后来保存的人工说明必须保留"; prop.revision++;
    snapshot.takes.push({ id: ids.run, entityId: id, assetId: ids.asset, selected: true, revision: 1, createdAt: "2026-10-24T00:00:00Z" });
    const takes = structuredClone(snapshot.takes), source = (prop.properties![NOVEL_PROP_SOURCES] as any[])[0];
    source.basisRevisions = Object.fromEntries(Object.entries(source.basisRevisions).reverse());
    expect(collectNovelPropMaterials(scope, state, snapshot)[0].status).toBe("current");
    state.canonBasisRevisions![noteId]++;
    expect(collectNovelPropMaterials(scope, state, snapshot)[0].status).toBe("stale");
    expect(writes()).toHaveLength(1);
    await establishNovelPropMaterial(ctx, scope, input());
    expect(collectNovelPropMaterials(scope, state, snapshot)[0].status).toBe("current");
    expect(prop.content).toBe("后来保存的人工说明必须保留"); expect(snapshot.takes).toEqual(takes);
    expect((prop.properties![NOVEL_PROP_SOURCES] as any[])).toHaveLength(2);
    expect((writes()[1][2] as any).expectedRevisions[noteId]).toBe(state.canonBasisRevisions![noteId]);
    expect((writes()[1][2] as any).payload).not.toHaveProperty("content");
  });
  it("associates only an explicitly chosen existing prop and preserves its details, metadata, Takes and selection", async () => {
    snapshot.entities.push({ id: ids.run, type: "prop", title: "人工名称", content: "人工说明", properties: { unrelated: "保留", tags: ["custom"] }, revision: 4 });
    const beforeTakes = structuredClone(snapshot.takes);
    await establishNovelPropMaterial(ctx, scope, { ...input(), targetEntityId: ids.run });
    const command = writes()[0][2] as any;
    expect(command.type).toBe("entity.update"); expect(command.payload).not.toHaveProperty("title"); expect(command.payload).not.toHaveProperty("content");
    expect(command.payload.properties).toMatchObject({ unrelated: "保留", tags: ["custom"] });
    expect(command.expectedRevisions).toEqual({ ...state.canonBasisRevisions, [ids.run]: 4 });
    expect(snapshot.takes).toEqual(beforeTakes);
  });
  it("requires an explicit new review when canon changes, keeping original material content", async () => {
    const id = await establishNovelPropMaterial(ctx, scope, input());
    state.canon!.basisHash = "b".repeat(64);
    expect(collectNovelPropMaterials(scope, state, snapshot)[0].status).toBe("stale");
    await establishNovelPropMaterial(ctx, scope, input());
    expect(snapshot.entities.find(entity => entity.id === id)?.content).toBe("旧信封");
    expect((writes()[1][2] as any).payload).toHaveProperty(`properties.${NOVEL_PROP_SOURCES}`);
    expect((writes()[1][2] as any).payload).not.toHaveProperty("content");
  });
  it.each(["unreviewed", "changed", "unresolved", "missing-basis", "other-project"])("rejects %s sources before any write", async kind => {
    const submitted = input();
    if (kind === "unreviewed") state.canonReviewed = false;
    if (kind === "changed") state.canon!.basisHash = "b".repeat(64);
    if (kind === "unresolved") state.canon!.questions.push("谁持有信封？");
    if (kind === "missing-basis") state.canonBasisRevisions = {};
    await expect(establishNovelPropMaterial(ctx, kind === "other-project" ? { ...scope, projectId: ids.shot1 } : scope, submitted)).rejects.toThrow();
    expect(writes()).toHaveLength(0);
  });
  it("journals an unknown creation and settles it only by its complete original receipt without a second POST", async () => {
    request.mockImplementationOnce((async (_method: string, _path: string, raw?: unknown) => { snapshot.entities.push({ ...(raw as any).payload, revision: 1 }); throw new OrafoApiError(0, { code: "network", message: "lost" }); }) as typeof api.request);
    await expect(establishNovelPropMaterial(ctx, scope, input())).rejects.toThrow("结果待核对");
    const operation = listAnchorOperations(ctx)[0];
    await expect(establishNovelPropMaterial(ctx, scope, input())).rejects.toThrow("查询原操作");
    request.mockResolvedValueOnce({ kind: "command-receipt", schemaVersion: 1, state: "accepted", identity: { workspaceId: ctx.session.workspace.id, projectId: ids.project, branchId: ids.branch, commandId: operation.id }, request: operation.request, result: { commandId: operation.id, branchId: ids.branch } });
    await expect(inspectAnchorOperation(ctx, operation)).resolves.toContain("完整提交回执");
    expect(writes()).toHaveLength(1); expect(listAnchorOperations(ctx)[0].state).toBe("confirmed");
    expect(request.mock.calls.at(-1)).toEqual(["GET", `/projects/${ids.project}/commands/${operation.id}/receipt?branchId=${ids.branch}`]);
  });
  it("does not auto-associate another branch or source version and rejects duplicate source mappings", async () => {
    const id = await establishNovelPropMaterial(ctx, scope, input());
    expect(collectNovelPropMaterials({ ...scope, branchId: ids.shot1 }, state, snapshot)[0].status).toBe("unlinked");
    const otherVersion = structuredClone(state); otherVersion.source!.normalizedHash = "c".repeat(64);
    expect(collectNovelPropMaterials(scope, otherVersion, snapshot)[0].status).toBe("unlinked");
    snapshot.entities.push({ ...structuredClone(snapshot.entities.find(entity => entity.id === id)!), id: ids.runNew });
    expect(collectNovelPropMaterials(scope, state, snapshot)[0].status).toBe("ambiguous");
    await expect(establishNovelPropMaterial(ctx, scope, input())).rejects.toThrow("无法唯一核对");
    expect(writes()).toHaveLength(1);
  });
  it("preserves malformed prior source data instead of silently replacing it", async () => {
    snapshot.entities.push({ id: ids.run, type: "prop", title: "人工道具", content: "保留", properties: { [NOVEL_PROP_SOURCES]: [{ damaged: "原数据" }] }, revision: 4 });
    await expect(establishNovelPropMaterial(ctx, scope, { ...input(), targetEntityId: ids.run })).rejects.toThrow("保留原资料");
    expect(writes()).toHaveLength(0);
  });
  it("blocks creation before POST if its original command identity cannot be persisted", async () => {
    vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => { throw new Error("disabled storage"); } });
    await expect(establishNovelPropMaterial(ctx, scope, input())).rejects.toThrow("本机无法保存操作身份");
    expect(writes()).toHaveLength(0);
  });
  it("keeps prior source history while only the last explicit association of a scope can claim the native prop", async () => {
    const id = await establishNovelPropMaterial(ctx, scope, input()), original = structuredClone(state);
    state.source!.normalizedHash = "c".repeat(64); state.source!.chapterRevision++;
    state.canon!.sourceHash = state.source!.normalizedHash; state.canon!.chapterRevision = state.source!.chapterRevision; state.canon!.basisHash = "d".repeat(64);
    state.canon!.entities[0].id = "new-source:e:envelope";
    await establishNovelPropMaterial(ctx, scope, { ...input(), targetEntityId: id });
    const prop = snapshot.entities.find(entity => entity.id === id)!;
    expect((prop.properties![NOVEL_PROP_SOURCES] as unknown[])).toHaveLength(2);
    expect(prop.content).toBe("旧信封");
    expect(collectNovelPropMaterials(scope, state, snapshot)[0]).toMatchObject({ status: "current", anchor: { id } });
    expect(collectNovelPropMaterials(scope, original, snapshot)[0]).toMatchObject({ status: "unlinked", anchor: null });
    expect((prop.properties![NOVEL_PROP_SOURCES] as any[])[0].sourceHash).toBe(original.source!.normalizedHash);
  });
});

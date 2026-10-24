import { beforeEach, describe, expect, it, vi } from "vitest";
import { api, OrafoApiError } from "./http";
import { getSnapshot } from "./projects";
import { ids, snapshotFixture } from "./fixtures";
import { loadNovelRecords, saveNovelRecord } from "./novel-store";
import { readNovelEpisodeDocument } from "./novel-episode-document";
import { handoffNovelEpisode } from "./novel-workflow";
import { inspectAnchorOperation, listAnchorOperations, type AnchorContext, type AnchorSnapshot } from "./workspace-anchors";
import { handoffNovelEpisodeWithProps, linkNovelEpisodeFromHandoff, linkNovelEpisodeProps, readNovelEpisodeProps, reuseNovelEpisodeProp, type NovelEpisodeProps, type ReuseNovelEpisodePropInput } from "./novel-episode-props";

vi.mock("./projects", () => ({ getSnapshot: vi.fn() }));
vi.mock("./novel-store", async original => ({ ...await original<typeof import("./novel-store")>(), loadNovelRecords: vi.fn(), saveNovelRecord: vi.fn() }));
vi.mock("./novel-episode-document", () => ({ readNovelEpisodeDocument: vi.fn() }));
vi.mock("./novel-workflow", () => ({ handoffNovelEpisode: vi.fn() }));
vi.mock("./http", async original => ({ ...await original<typeof import("./http")>(), api: { request: vi.fn() } }));
const request = vi.mocked(api.request);
const ctx: AnchorContext = { session: { role: "owner", csrfToken: "test", user: { id: ids.char1, name: "作者", role: "owner" }, workspace: { id: ids.char2, name: "工作室", role: "owner" } }, projectId: ids.project, branchId: ids.branch };
const path = `/projects/${ids.project}/novel-episode-props?branchId=${ids.branch}`;
const parent = { projectId: ids.hidden, branchId: ids.scene, scriptId: ids.char2 };
const origin = { parentProjectId: parent.projectId, parentBranchId: parent.branchId, parentScriptId: parent.scriptId, handoffNoteId: ids.reference, handoffNoteRevision: 7, childScriptId: ids.story };
let projection: NovelEpisodeProps;
let snapshot: AnchorSnapshot;
let losePost: boolean;
const posts = () => request.mock.calls.filter(([method]) => method === "POST");
const input = (): ReuseNovelEpisodePropInput => ({ linkId: ids.rel, linkRevision: 2, sourceEntityId: ids.note, sourceRevision: 3, sourceTakeId: ids.take, sourceTakeRevision: 4, assetId: ids.asset, sha256: "a".repeat(64) });
function receipt(operation: ReturnType<typeof listAnchorOperations>[number]) { return { kind: "command-receipt", schemaVersion: 1, state: "accepted", identity: { workspaceId: ctx.session.workspace.id, projectId: ctx.projectId, branchId: ctx.branchId, commandId: operation.id }, request: structuredClone(operation.request), result: { commandId: operation.id, branchId: ctx.branchId } }; }

beforeEach(() => {
  const store = new Map<string, string>();
  vi.stubGlobal("localStorage", { getItem: (key: string) => store.get(key) ?? null, setItem: (key: string, value: string) => store.set(key, value) });
  vi.clearAllMocks(); losePost = false;
  snapshot = snapshotFixture() as AnchorSnapshot;
  projection = { links: [{ id: ids.rel, revision: 2, active: true, ...origin, projectId: ctx.projectId, branchId: ctx.branchId, episodeNumber: 1, sourceHash: "b".repeat(64), outlineHash: "c".repeat(64), bodyHash: "d".repeat(64), creationCommandId: ids.run, initializeCommandId: ids.runNew, commandId: ids.takeOld }], props: [{ linkId: ids.rel, linkRevision: 2, entity: { id: ids.note, type: "prop", title: "原著铜钥匙", content: "原著证据说明", revision: 3 }, takes: [{ id: ids.take, entityId: ids.note, assetId: ids.asset, selected: false, status: "candidate", revision: 4, createdAt: "2026-10-24T00:00:00Z" }], assets: [{ id: ids.asset, mimeType: "image/png", sha256: "a".repeat(64), name: "钥匙.png" }], fresh: true, childEntityIds: [] }] };
  vi.mocked(getSnapshot).mockImplementation(async () => structuredClone(snapshot));
  request.mockImplementation((async (method: string, url: string, body?: unknown) => {
    if (method === "GET" && url === path) return structuredClone(projection);
    if (method === "POST") {
      const sent = body as { commandId: string };
      expect(listAnchorOperations(ctx).some(operation => operation.id === sent.commandId && operation.state === "submitting")).toBe(true);
      if (losePost) throw new OrafoApiError(0, { code: "network", message: "original response lost" });
      return { commandId: sent.commandId, projectRevision: 10, revisions: {} };
    }
    if (method === "GET" && url.includes("/receipt?")) return receipt(listAnchorOperations(ctx)[0]);
    throw new Error(`unexpected ${method} ${url}`);
  }) as typeof api.request);
});

describe("verified original novel to production episode props", () => {
  it("opens and refreshes only the dedicated verified projection without adding parent rows to the child snapshot", async () => {
    const before = structuredClone(snapshot);
    expect(await readNovelEpisodeProps(ctx)).toEqual(projection);
    await readNovelEpisodeProps(ctx);
    expect(request.mock.calls).toEqual([["GET", path], ["GET", path]]);
    expect(getSnapshot).not.toHaveBeenCalled();
    expect(snapshot).toEqual(before);
  });

  it.each(["branch", "link", "take-source", "missing-arrays"])("rejects a mismatched %s origin projection", async mismatch => {
    if (mismatch === "branch") projection.links[0].branchId = ids.char1;
    if (mismatch === "link") projection.props[0].linkRevision++;
    if (mismatch === "take-source") projection.props[0].takes[0].entityId = ids.char1;
    if (mismatch === "missing-arrays") (projection as unknown as { links: null }).links = null;
    await expect(readNovelEpisodeProps(ctx)).rejects.toThrow();
    expect(posts()).toHaveLength(0);
  });

  it("associates the original Asset as one unselected child candidate with explicit frozen revisions", async () => {
    const before = structuredClone(snapshot);
    const target = await reuseNovelEpisodeProp(ctx, input());
    const sent = posts()[0][2] as { type: string; scope: { entityIds: string[] }; expectedRevisions: Record<string, number>; payload: Record<string, unknown> };
    expect(sent).toMatchObject({ type: "novel.episode.prop.reuse", scope: { entityIds: [ids.note, target] }, expectedRevisions: { [ids.rel]: 2, [ids.note]: 3, [ids.take]: 4, [target]: 0 }, payload: { entityId: target, linkId: ids.rel, sourceEntityId: ids.note, sourceTakeId: ids.take, assetId: ids.asset, sha256: "a".repeat(64) } });
    expect(sent.payload).not.toHaveProperty("selected");
    expect(sent.payload).not.toHaveProperty("content");
    expect(sent.payload.id).not.toBe(ids.take);
    expect(snapshot).toEqual(before);
    expect(posts()).toHaveLength(1);
  });

  it("keeps an existing child's hand edited description and selected take outside the reuse payload", async () => {
    const priorTakeId = crypto.randomUUID();
    snapshot.entities.push({ id: ids.takeRef, type: "prop", title: "本集新名称", content: "本集手改说明", revision: 9 });
    snapshot.takes.push({ id: priorTakeId, entityId: ids.takeRef, assetId: ids.assetNew, selected: true, revision: 8, createdAt: "2026-10-24T01:00:00Z" });
    await reuseNovelEpisodeProp(ctx, { ...input(), targetEntityId: ids.takeRef, targetRevision: 9 });
    const sent = posts()[0][2] as { expectedRevisions: Record<string, number>; payload: Record<string, unknown> };
    expect(sent.expectedRevisions[ids.takeRef]).toBe(9);
    expect(sent.payload).toMatchObject({ entityId: ids.takeRef, assetId: ids.asset });
    for (const field of ["title", "content", "selected", "x", "y"]) expect(sent.payload).not.toHaveProperty(field);
    expect(snapshot.takes.find(take => take.id === priorTakeId)?.selected).toBe(true);
  });

  it.each(["link", "prop", "take", "asset", "source-note", "target"])("refuses changed %s before any reuse command rather than replacing the visible source", async changed => {
    const chosen = input();
    if (changed === "link") projection.links[0].revision++;
    if (changed === "prop") projection.props[0].entity.revision++;
    if (changed === "take") projection.props[0].takes[0].revision++;
    if (changed === "asset") projection.props[0].assets[0].sha256 = "f".repeat(64);
    if (changed === "source-note") { projection.props[0].fresh = false; projection.props[0].reason = "review note changed"; }
    if (changed === "target") { chosen.targetEntityId = ids.char1; chosen.targetRevision = 3; }
    await expect(reuseNovelEpisodeProp(ctx, chosen)).rejects.toThrow();
    expect(posts()).toHaveLength(0);
  });

  it("does not dispatch when the original command identity cannot first be stored", async () => {
    vi.stubGlobal("localStorage", { getItem: () => null, setItem: () => { throw new Error("quota"); } });
    await expect(reuseNovelEpisodeProp(ctx, input())).rejects.toThrow("本机无法保存");
    expect(posts()).toHaveLength(0);
  });

  it.each(["missing-row", "changed-request", "changed-owner"])("blocks the first POST when journal readback has %s", async fault => {
    const store = new Map<string, string>();
    vi.stubGlobal("localStorage", { getItem: (key: string) => store.get(key) ?? null, setItem: (key: string, serialized: string) => {
      if (fault === "missing-row") return;
      const rows = JSON.parse(serialized);
      if (fault === "changed-request") rows[0].request.payload.assetId = ids.assetNew;
      else rows[0].request.actor.id = ids.char2;
      store.set(key, JSON.stringify(rows));
    } });
    await expect(reuseNovelEpisodeProp(ctx, input())).rejects.toThrow("未完整保存");
    expect(posts()).toHaveLength(0);
  });

  it("recovers a lost reuse response with the exact original receipt after later source and child changes", async () => {
    losePost = true;
    await expect(reuseNovelEpisodeProp(ctx, input())).rejects.toThrow("待核对");
    const operation = listAnchorOperations(ctx)[0];
    projection.props[0].entity.revision = 99;
    snapshot.entities = [];
    await expect(reuseNovelEpisodeProp(ctx, input())).rejects.toThrow("第二份候选");
    await expect(inspectAnchorOperation(ctx, operation)).resolves.toContain("后来的修改保留");
    expect(posts()).toHaveLength(1);
    expect(request.mock.calls.at(-1)).toEqual(["GET", `/projects/${ctx.projectId}/commands/${operation.id}/receipt?branchId=${ctx.branchId}`]);
    expect(listAnchorOperations(ctx)[0].state).toBe("confirmed");
  });

  it("resumes an unknown link by its original command GET without repeating the handoff or link POST", async () => {
    projection = { links: [], props: [] }; losePost = true;
    await expect(linkNovelEpisodeProps(ctx, origin)).rejects.toThrow("待核对");
    const original = listAnchorOperations(ctx)[0];
    await expect(linkNovelEpisodeProps(ctx, origin)).resolves.toBe((original.request.payload as { id: string }).id);
    expect(posts()).toHaveLength(1);
    expect(request.mock.calls.at(-1)).toEqual(["GET", `/projects/${ctx.projectId}/commands/${original.id}/receipt?branchId=${ctx.branchId}`]);
  });

  it("explicitly refreshes a revised handoff on the same link identity with both original CAS revisions", async () => {
    await expect(linkNovelEpisodeProps(ctx, { ...origin, handoffNoteRevision: 8 })).resolves.toBe(ids.rel);
    expect(posts()).toHaveLength(1);
    expect(posts()[0][2]).toMatchObject({ type: "novel.episode.link", expectedRevisions: { [ids.reference]: 8, [ids.rel]: 2 }, payload: { id: ids.rel, handoffNoteId: ids.reference } });
  });

  it("reads an already linked origin without writing and refuses incomplete parent handoff records", async () => {
    await expect(linkNovelEpisodeProps(ctx, origin)).resolves.toBe(ids.rel);
    expect(posts()).toHaveLength(0);
    vi.mocked(loadNovelRecords).mockResolvedValue([{ id: ids.reference, revision: 7, kind: "handoff", key: `source-${"b".repeat(64)}:outline-${"c".repeat(64)}:episode-1`, value: { phase: "script-pending" } }]);
    await expect(linkNovelEpisodeFromHandoff({ ...ctx, projectId: parent.projectId, branchId: parent.branchId }, parent, { number: 1, sourceHash: "b".repeat(64), outlineHash: "c".repeat(64) })).rejects.toThrow("原交接尚未完整确认");
    expect(posts()).toHaveLength(0);
  });

  it("recovers the complete-handoff metadata window through the verified link while preserving a continued structured child", async () => {
    const episode = { number: 1, sourceHash: "b".repeat(64), outlineHash: "c".repeat(64) };
    const metadata = { id: ids.takeNew, kind: "episode", key: `${episode.outlineHash}:1`, revision: 5, value: { ...episode, title: "第一集", runId: ids.run, documentRef: { projectId: parent.projectId, branchId: parent.branchId, scriptId: ids.takeOld, documentId: ids.assetOld, contentRevision: 1, bodyHash: "d".repeat(64) } } };
    const handoff = { id: ids.reference, kind: "handoff", key: `source-${episode.sourceHash}:outline-${episode.outlineHash}:episode-1`, revision: 7, value: { version: 1, phase: "complete", ...episode, projectId: ctx.projectId, branchId: ctx.branchId, scriptId: ids.story, documentId: ids.assetRef, bodyHash: "d".repeat(64) } };
    vi.mocked(loadNovelRecords).mockResolvedValue([metadata, handoff]);
    const current = { body: "原子工程已经结构化，合法新对白与旧原稿不同", readOnly: true as const, ref: { projectId: ctx.projectId, branchId: ctx.branchId, scriptId: ids.story, documentId: ids.assetRef, contentRevision: 9, bodyHash: "f".repeat(64) } };
    vi.mocked(readNovelEpisodeDocument).mockResolvedValue(current);
    await expect(handoffNovelEpisodeWithProps({ ...ctx, projectId: parent.projectId, branchId: parent.branchId }, parent, episode)).resolves.toMatchObject({ projectId: ctx.projectId, linkId: ids.rel });
    expect(handoffNovelEpisode).not.toHaveBeenCalled();
    expect(readNovelEpisodeDocument).toHaveBeenCalledWith(expect.objectContaining({ documentId: ids.assetRef, bodyHash: "d".repeat(64) }), true);
    expect(saveNovelRecord).toHaveBeenCalledWith(parent, "episode", metadata.key, { ...metadata.value, projectId: ctx.projectId, scriptId: ids.story, documentRef: current.ref }, 5);
    expect(vi.mocked(saveNovelRecord).mock.calls[0][3]).not.toHaveProperty("body");
    expect(posts()).toHaveLength(0);
  });

  it("does not update parent metadata from a complete note until the original link has been confirmed", async () => {
    projection = { links: [], props: [] }; losePost = true;
    const episode = { number: 1, sourceHash: "b".repeat(64), outlineHash: "c".repeat(64) };
    vi.mocked(loadNovelRecords).mockResolvedValue([{ id: ids.reference, kind: "handoff", key: `source-${episode.sourceHash}:outline-${episode.outlineHash}:episode-1`, revision: 7, value: { version: 1, phase: "complete", ...episode, projectId: ctx.projectId, branchId: ctx.branchId, scriptId: ids.story, documentId: ids.assetRef, bodyHash: "d".repeat(64) } }]);
    await expect(handoffNovelEpisodeWithProps({ ...ctx, projectId: parent.projectId, branchId: parent.branchId }, parent, episode)).rejects.toThrow("待核对");
    expect(readNovelEpisodeDocument).not.toHaveBeenCalled();
    expect(saveNovelRecord).not.toHaveBeenCalled();
    expect(handoffNovelEpisode).not.toHaveBeenCalled();
    expect(posts()).toHaveLength(1);
  });
});

import { beforeEach, describe, expect, it, vi } from "vitest";
import { api, OrafoApiError } from "./http";
import { snapshotFixture, ids } from "./fixtures";
import { loadNovelRecords, novelRecordId, novelStoreHash, type NovelScope } from "./novel-store";
import { readNovelEpisodeDocument, resolveNovelEpisodeDocument, writeNovelEpisodeDocument, type NovelEpisodeDocumentInput } from "./novel-episode-document";
import type { Snapshot } from "./types";

vi.mock("./http", async (original) => ({ ...await original<typeof import("./http")>(), api: { request: vi.fn(), setCsrf: vi.fn() } }));
const request = vi.mocked(api.request);
const session = { role: "owner", user: { id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", role: "owner", name: "作者" }, workspace: { id: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", role: "owner", name: "工作室" }, csrfToken: "test" };
type Doc = { id: string; entityId: string; revision: number; document: { schemaVersion: number; blocks: { id: string; kind: string; text: string; contentRevision: number }[]; scenes: unknown[] } };
let snap: Omit<Snapshot, "scripts"> & { scripts: Doc[] };
let scope: NovelScope;
let input: NovelEpisodeDocumentInput;
let skipInitialize: boolean;
let loseInitialize: boolean;
let editBeforeInitialize: boolean;
beforeEach(() => {
  snap = { ...snapshotFixture(), scripts: [] };
  scope = { projectId: snap.project.id, branchId: ids.branch, scriptId: ids.story };
  input = { number: 1, title: "夜班钥匙", body: "第1集\n\n周宁拿起钥匙。", sourceHash: "a".repeat(64), outlineHash: "b".repeat(64) };
  skipInitialize = false; loseInitialize = false; editBeforeInitialize = false;
  request.mockReset();
  request.mockImplementation(async (method, path, body) => {
    if (path === "/auth/session") return session as never;
    if (method === "GET" && path.startsWith(`/projects/${scope.projectId}`)) {
      if (editBeforeInitialize && snap.entities.some((entity) => entity.type === "note" && typeof entity.content === "string" && entity.content.includes('"phase":"entity-ready"'))) {
        const script = snap.entities.find((entity) => entity.type === "script")!;
        script.content = "作者在初始化前写入的正文"; script.revision++; editBeforeInitialize = false;
      }
      return structuredClone(snap) as never;
    }
    if (method === "POST" && path.endsWith("/commands")) {
      const sent = body as { type: string; expectedRevisions: Record<string, number>; payload: Record<string, unknown> };
      const p = sent.payload;
      if (sent.type === "entity.create") {
        if (snap.entities.some((entity) => entity.id === p.id)) throw new OrafoApiError(409, { code: "already_exists", message: "exists" });
        snap.entities.push({ id: p.id as string, type: p.type as string, title: p.title as string, content: p.content, properties: p.properties as Record<string, unknown>, revision: 1 });
        snap.boardItems.push({ id: `board-${p.id}`, entityId: p.id as string, revision: 1, x: 0, y: 0 });
      } else if (sent.type === "entity.update") {
        const entity = snap.entities.find((entry) => entry.id === p.id)!;
        if (entity.revision !== sent.expectedRevisions[entity.id]) throw new OrafoApiError(409, { code: "revision_conflict", message: "CAS" });
        entity.content = p.content; entity.title = p.title as string; entity.revision++;
      } else if (sent.type === "board.item.delete") snap.boardItems = snap.boardItems.filter((entry) => entry.id !== p.id);
      else if (sent.type === "script.initialize") {
        if (skipInitialize) throw new OrafoApiError(0, { code: "network", message: "pending" });
        const entity = snap.entities.find((entry) => entry.id === p.entityId)!;
        if (entity.revision !== sent.expectedRevisions[entity.id]) throw new OrafoApiError(409, { code: "revision_conflict", message: "CAS" });
        const blocks = structuredClone(p.blocks) as Doc["document"]["blocks"];
        snap.scripts.push({ id: p.id as string, entityId: entity.id, revision: 1, document: { schemaVersion: 1, blocks, scenes: [] } });
        entity.content = blocks[0].text; entity.revision++;
        if (loseInitialize) throw new OrafoApiError(0, { code: "network", message: "reply lost" });
      } else if (sent.type === "script.save") {
        const document = snap.scripts.find((entry) => entry.id === p.id)!;
        const entity = snap.entities.find((entry) => entry.id === document.entityId)!;
        if (document.revision !== sent.expectedRevisions[document.id] || entity.revision !== sent.expectedRevisions[entity.id]) throw new OrafoApiError(409, { code: "revision_conflict", message: "CAS" });
        const blocks = p.blocks as Doc["document"]["blocks"];
        expect(blocks[0].id).toBe(document.document.blocks[0].id);
        document.document.blocks[0].text = blocks[0].text; document.document.blocks[0].contentRevision++; document.revision++;
        entity.content = blocks[0].text; entity.revision++;
      } else throw new Error(`unexpected command ${sent.type}`);
      return {} as never;
    }
    throw new Error(`unexpected ${method} ${path}`);
  });
});
const writes = (type: string) => request.mock.calls.filter(([method, , body]) => method === "POST" && (body as { type?: string })?.type === type);

describe("episode body exists only in its canonical ScriptDocument", () => {
  it("reads a continued structured production document without flattening or rewriting it", async () => {
    const ref = await writeNovelEpisodeDocument(scope, input);
    const doc = snap.scripts[0];
    doc.revision++;
    doc.document.blocks = [
      { id: crypto.randomUUID(), kind: "scene", text: "夜，仓库", contentRevision: 2 },
      { id: crypto.randomUUID(), kind: "action", text: "周宁把钥匙放回桌上。", contentRevision: 1 },
      { id: crypto.randomUUID(), kind: "raw", text: "", contentRevision: 1 },
    ];
    doc.document.scenes = [{ id: crypto.randomUUID(), number: "1", headingBlockId: doc.document.blocks[0].id }];
    snap.entities.find(entity => entity.id === ref.scriptId)!.content = doc.document.blocks.map(block => block.text).join("\n\n");
    const before = structuredClone(snap);
    const calls = request.mock.calls.length;
    const view = await readNovelEpisodeDocument(ref, true);
    expect(view).toMatchObject({ body: "夜，仓库\n\n周宁把钥匙放回桌上。\n\n", readOnly: true, ref: { documentId: ref.documentId, contentRevision: 2 } });
    expect(request.mock.calls.slice(calls).map(([method]) => method)).toEqual(["GET"]);
    expect(snap).toEqual(before);
    await expect(readNovelEpisodeDocument(ref)).rejects.toMatchObject({ code: "episode_document_invalid" });
    await expect(writeNovelEpisodeDocument(scope, { ...input, body: "试图扁平覆盖" }, view.ref)).rejects.toMatchObject({ code: "episode_document_invalid" });
    expect(writes("script.save")).toHaveLength(0);
  });

  it("refuses a production projection whose original document identity or content disagrees", async () => {
    const ref = await writeNovelEpisodeDocument(scope, input);
    snap.scripts[0].document.blocks[0].text = "与entity投影不一致";
    await expect(readNovelEpisodeDocument(ref, true)).rejects.toMatchObject({ code: "episode_document_invalid" });
    snap.scripts[0].id = crypto.randomUUID();
    await expect(readNovelEpisodeDocument(ref, true)).rejects.toMatchObject({ code: "episode_document_invalid" });
    expect(writes("script.save")).toHaveLength(0);
  });

  it("preserves production metadata even when the child still contains one raw block", async () => {
    const ref = await writeNovelEpisodeDocument(scope, input);
    Object.assign(snap.scripts[0].document, { requirements: [{ id: crypto.randomUUID(), revision: 1, text: "保留钥匙来源", disposition: "active" }] });
    const before = structuredClone(snap.scripts[0]);
    await expect(readNovelEpisodeDocument(ref, true)).resolves.toMatchObject({ body: input.body, readOnly: true });
    await expect(writeNovelEpisodeDocument(scope, { ...input, body: "不能清掉制作要求" }, ref)).rejects.toMatchObject({ code: "episode_document_invalid" });
    expect(snap.scripts[0]).toEqual(before);
    expect(writes("script.save")).toHaveLength(0);
  });
  it("creates a stable hidden script and stores only hashes and references in notes", async () => {
    const ref = await writeNovelEpisodeDocument(scope, input);
    expect(ref.contentRevision).toBe(1);
    expect(ref.bodyHash).toBe(await novelStoreHash(input.body));
    expect(ref.documentId).not.toBe(await novelRecordId(scope, "episode-document", "episode-1"));
    expect(snap.scripts).toHaveLength(1);
    expect(snap.entities.find((entity) => entity.id === ref.scriptId)?.type).toBe("script");
    expect(snap.boardItems.some((item) => item.entityId === ref.scriptId)).toBe(false);
    const records = await loadNovelRecords(scope);
    expect(records.every((record) => !JSON.stringify(record.value).includes("周宁拿起钥匙"))).toBe(true);
    expect((await readNovelEpisodeDocument(ref)).body).toBe(input.body);
    expect(await resolveNovelEpisodeDocument(ref.projectId, ref.scriptId)).toEqual(ref);
    await writeNovelEpisodeDocument(scope, input);
    expect(writes("script.initialize")).toHaveLength(1);
  });
  it("edits the existing raw block through script.save and rejects stale revisions", async () => {
    const first = await writeNovelEpisodeDocument(scope, input);
    const id = snap.scripts[0].document.blocks[0].id;
    const edited = await writeNovelEpisodeDocument(scope, { ...input, body: "周宁归还钥匙。" }, first);
    expect(edited.contentRevision).toBe(2);
    expect(snap.scripts[0].document.blocks[0]).toMatchObject({ id, contentRevision: 2, text: "周宁归还钥匙。" });
    await expect(writeNovelEpisodeDocument(scope, { ...input, body: "过时稿件" }, first)).rejects.toMatchObject({ code: "episode_document_conflict" });
    expect(writes("script.save")).toHaveLength(1);
    expect((await readNovelEpisodeDocument(first)).ref).toEqual(edited);
  });
  it("never blindly repeats an unconfirmed initialization", async () => {
    skipInitialize = true;
    await expect(writeNovelEpisodeDocument(scope, input)).rejects.toMatchObject({ code: "episode_document_pending" });
    await expect(writeNovelEpisodeDocument(scope, input)).rejects.toMatchObject({ code: "episode_document_pending" });
    expect(writes("script.initialize")).toHaveLength(1);
  });
  it("recovers a committed initialization after its acknowledgement was lost", async () => {
    loseInitialize = true;
    const ref = await writeNovelEpisodeDocument(scope, input);
    expect((await readNovelEpisodeDocument(ref)).body).toBe(input.body);
    expect(writes("script.initialize")).toHaveLength(1);
  });
  it("does not initialize over a legacy body edited after source entity creation", async () => {
    editBeforeInitialize = true;
    await expect(writeNovelEpisodeDocument(scope, input)).rejects.toMatchObject({ code: "episode_document_pending" });
    expect(writes("script.initialize")).toHaveLength(0);
    expect(snap.entities.find((entity) => entity.type === "script")!.content).toBe("作者在初始化前写入的正文");
  });
  it("does not use a changed body as another authoritative note or overwrite an occupied document", async () => {
    await writeNovelEpisodeDocument(scope, input);
    await expect(writeNovelEpisodeDocument(scope, { ...input, body: "第二份正文" })).rejects.toMatchObject({ code: "episode_document_conflict" });
    expect(writes("script.save")).toHaveLength(0);
    expect(snap.scripts[0].document.blocks[0].text).toBe(input.body);
  });
  it("keeps independently stable mother scripts for each source and outline version", async () => {
    const first = await writeNovelEpisodeDocument(scope, input);
    const secondInput = { ...input, outlineHash: "c".repeat(64), body: "新版总纲的正文。" };
    const second = await writeNovelEpisodeDocument(scope, secondInput);
    expect(second.documentId).not.toBe(first.documentId);
    expect(second.scriptId).not.toBe(first.scriptId);
    expect(await writeNovelEpisodeDocument(scope, secondInput)).toEqual(second);
    expect(await writeNovelEpisodeDocument(scope, input)).toEqual(first);
    expect((await readNovelEpisodeDocument(first)).body).toBe(input.body);
    const third = await writeNovelEpisodeDocument(scope, { ...input, sourceHash: "d".repeat(64), body: "新版来源的正文。" });
    expect(third.documentId).not.toBe(first.documentId);
    expect(third.documentId).not.toBe(second.documentId);
    expect(snap.scripts).toHaveLength(3);
    expect(writes("script.initialize")).toHaveLength(3);
  });
  it("blocks oversized and malformed body input before any mutation", async () => {
    await expect(writeNovelEpisodeDocument(scope, { ...input, body: "中".repeat(100001) })).rejects.toMatchObject({ code: "episode_document_input" });
    await expect(writeNovelEpisodeDocument(scope, { ...input, sourceHash: "fake" })).rejects.toMatchObject({ code: "episode_document_input" });
    expect(request.mock.calls.some(([method]) => method === "POST")).toBe(false);
  });
});

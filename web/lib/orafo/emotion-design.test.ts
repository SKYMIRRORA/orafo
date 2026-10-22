import { afterEach, describe, expect, it, vi } from "vitest";
import { currentSession } from "./auth";
import { ids, snapshotFixture } from "./fixtures";
import { api, OrafoApiError } from "./http";
import type { Snapshot } from "./types";
import { anchorEmotionSelection, assertEmotionAnchors, decodeEmotionDesign, domEmotionSelection, emotionContextFromSnapshot, emotionDraft, emotionHash, emotionSourceNeedsRefresh, emptyEmotionDraft, EMOTION_DESIGN_FORMAT, rebindEmotionDraft, reviewEmotionDesign, saveEmotionDesign, scalarEmotionSelection, type EmotionDesign, type EmotionDraft } from "./emotion-design";

vi.mock("./auth", () => ({ currentSession: vi.fn() }));
const id = (n: number) => `12345678-1234-4234-8234-${String(n).padStart(12, "0")}`;
const scope = { projectId: ids.project, branchId: ids.branch, entityId: ids.story };
const session = { user: { id: id(1) }, workspace: { id: id(2) }, csrfToken: "test" };
const auth = vi.mocked(currentSession);
function snapshot(text = "第一行\r\n😀他把信收好。\r她没有拆开。") { const snap = snapshotFixture(); snap.entities.find(e => e.id === ids.story)!.content = text; snap.scripts = []; return snap; }
async function draftFor(snap = snapshot()) {
  const context = await emotionContextFromSnapshot(scope, snap), draft = emptyEmotionDraft(context);
  draft.intent.audience = "经历离别的年轻人"; draft.intent.primary = ["温柔一刀"];
  draft.beats = [{ id: id(11), title: "收信", event: "收起信", choice: "不拆开", cost: "再也不能读信", feeling: "释然与遗憾", anchor: await anchorEmotionSelection(context, context.blocks[0], 5, 8) }];
  return { context, draft };
}
function envelope(draft: EmotionDraft): EmotionDesign { return { format: EMOTION_DESIGN_FORMAT, schemaVersion: 1, ownerProjectId: scope.projectId, ownerBranchId: scope.branchId, ownerEntityId: scope.entityId, ...structuredClone(draft) }; }
function attach(snap: Snapshot, draft: EmotionDraft, revision = 1) { const design = envelope(draft); snap.entities.push({ id: id(20), type: "note", title: "创作意图", content: JSON.stringify(design), properties: { tags: [EMOTION_DESIGN_FORMAT] }, revision }); return design; }
function requestMock(snap: Snapshot) {
  auth.mockResolvedValue(session as Awaited<ReturnType<typeof currentSession>>);
  return vi.spyOn(api, "request").mockImplementation(async (method, path, raw) => {
    if (method === "GET") return structuredClone(snap) as never;
    const command = raw as { type: string; payload: Record<string, unknown> };
    const note = snap.entities.find(e => e.id === id(20));
    if (command.type === "emotion.design.save") {
      const { entityId: _entity, recordId: _record, rebind: _rebind, ...draft } = command.payload;
      if (note) { note.content = JSON.stringify(envelope(draft as EmotionDraft)); note.revision++; } else attach(snap, draft as EmotionDraft);
    } else if (command.type === "emotion.design.review" && note) {
      const design = JSON.parse(note.content as string); note.revision++;
      design.review = { method: "deterministic", noteRevision: note.revision, source: command.payload.source, designDigest: "a".repeat(64), beatIds: command.payload.beatIds, findings: [{ id: id(40), beatId: id(11), code: "anchor_stale", message: "原文引用已过期", severity: "warning", status: "open", anchor: design.beats[0].anchor }] };
      note.content = JSON.stringify(design);
    }
    return { status: "applied" } as never;
  });
}
afterEach(() => vi.restoreAllMocks());

describe("emotion source and exact manuscript anchors", () => {
  it("uses the saved source without trimming or changing CRLF bytes", async () => {
    const text = "  开头\r\n😀结尾  ", context = await emotionContextFromSnapshot(scope, snapshot(text));
    expect(context.text).toBe(text); expect(context.source.sha256).toBe(await emotionHash(text));
    expect(context.source.kind).toBe("entity");
  });
  it("prefers all canonical blocks including a single raw block", async () => {
    const snap = snapshot("不应读取旧正文");
    snap.scripts = [{ id: id(3), entityId: ids.story, revision: 9, document: { schemaVersion: 1, blocks: [{ id: id(4), contentRevision: 2, text: " 甲😀\r\n" }, { id: id(5), contentRevision: 7, text: "乙 " }] } }] as never;
    const context = await emotionContextFromSnapshot(scope, snap);
    expect(context.text).toBe(" 甲😀\r\n\n\n乙 "); expect(context.source.kind).toBe("script");
    const anchor = await anchorEmotionSelection(context, context.blocks[1], 0, 1);
    expect(anchor).toMatchObject({ blockId: id(5), blockRevision: 7, quote: "乙", sourceRevision: 9 });
    await expect(anchorEmotionSelection(context, context.blocks[0], 0, 99)).rejects.toMatchObject({ code: "emotion_anchor_invalid" });
    (snap.scripts[0] as unknown as { document: { blocks: unknown[] } }).document.blocks = [{ id: id(4), contentRevision: 2 }];
    await expect(emotionContextFromSnapshot(scope, snap)).rejects.toMatchObject({ code: "emotion_source_changed" });
  });
  it("maps normalized textarea offsets back to raw scalars around emoji and CRLF or bare CR", () => {
    const raw = "甲\r\n😀乙\r丙", view = "甲\n😀乙\n丙";
    expect(domEmotionSelection(raw, view, 2, 4)).toEqual({ start: 3, end: 4 });
    expect(domEmotionSelection(raw, view, 4, 7)).toEqual({ start: 4, end: 7 });
    expect(scalarEmotionSelection(raw, 3, 4)).toEqual({ start: 2, end: 4 });
    expect(() => domEmotionSelection(raw, view, 3, 4)).toThrow(/选区/);
    expect(() => domEmotionSelection(raw, raw, 0, 1)).toThrow(/选区/);
    expect(() => scalarEmotionSelection(raw, 2, 3)).toThrow(/换行/);
  });
  it("hashes the original selection including CRLF rather than normalized DOM text", async () => {
    const context = await emotionContextFromSnapshot(scope, snapshot("甲\r\n😀乙"));
    const range = domEmotionSelection(context.text, "甲\n😀乙", 0, 4), anchor = await anchorEmotionSelection(context, context.blocks[0], range.start, range.end);
    expect(anchor.quote).toBe("甲\r\n😀"); expect(anchor.end).toBe(4); expect(anchor.sha256).toBe(await emotionHash(anchor.quote));
  });
  it("retains old anchors across source revisions but validates new or changed anchors", async () => {
    const snap = snapshot(), { draft } = await draftFor(snap); attach(snap, draft);
    const target = snap.entities.find(e => e.id === ids.story)!; target.revision++; target.content = `前面插入${target.content}`;
    const current = await emotionContextFromSnapshot(scope, snap); draft.source = current.source;
    expect(decodeEmotionDesign(envelope(draft)).beats[0].anchor.sourceRevision).toBe(2);
    await expect(assertEmotionAnchors(current, draft, true)).resolves.toBeUndefined();
    await expect(assertEmotionAnchors(current, draft, false)).rejects.toMatchObject({ code: "emotion_anchor_invalid" });
    const changed = structuredClone(draft); changed.beats[0].anchor.start++;
    await expect(assertEmotionAnchors(current, changed, true)).rejects.toMatchObject({ code: "emotion_anchor_invalid" });
  });
  it("can connect an emptied manuscript and preserve old markers without blocking all future saves", async () => {
    const snap = snapshot(), { draft } = await draftFor(snap); attach(snap, draft);
    const target = snap.entities.find(e => e.id === ids.story)!; target.content = ""; target.revision++;
    const current = await emotionContextFromSnapshot(scope, snap);
    expect(emotionSourceNeedsRefresh(current, draft.source)).toBe(true);
    draft.source = current.source;
    expect(emotionSourceNeedsRefresh(current, draft.source)).toBe(false);
    await expect(assertEmotionAnchors(current, draft, true)).resolves.toBeUndefined();
    expect(emotionSourceNeedsRefresh(current, null)).toBe(false);
    const withText = await emotionContextFromSnapshot(scope, snapshot("新增正文"));
    expect(emotionSourceNeedsRefresh(withText, null)).toBe(true);
  });
  it("discovers cloned attachment through its remapped relation and requires explicit rebind", async () => {
    const snap = snapshot(), { draft } = await draftFor(snap); const design = attach(snap, draft);
    design.ownerEntityId = id(99); design.ownerBranchId = id(98); snap.entities.at(-1)!.content = JSON.stringify(design);
    snap.relations.push({ id: id(21), type: "annotation", role: "emotion-design", sourceId: id(20), targetId: ids.story, revision: 1 } as never);
    const current = await emotionContextFromSnapshot(scope, snap); expect(current.record?.foreignOwner).toBe(true);
    const rebound = await rebindEmotionDraft(current, draft); expect(rebound.beats[0].anchor.quote).toBe(draft.beats[0].anchor.quote);
  });
});

describe("strict saved contracts and mutation receipts", () => {
  it("rejects unknown fields, non-UUID identities and dangling reveal references", async () => {
    const { draft } = await draftFor(), design = envelope(draft);
    for (const invalid of [{ ...design, extra: true }, { ...design, beats: [{ ...design.beats[0], id: "beat-1" }] }, { ...design, reveals: [{ id: id(30), fact: "真相", setupBeatIds: [], revealBeatId: id(90), payoffBeatIds: [], audienceBefore: "误解", audienceAfter: "醒悟" }] }, { ...design, intent: { ...design.intent, primary: ["", "治愈"] } }, { ...design, intent: { ...design.intent, primary: ["治愈", "治愈"] } }]) expect(() => decodeEmotionDesign(invalid)).toThrow();
  });
  it("accepts only the deterministic review DTO including up to 512 findings", async () => {
    const { draft } = await draftFor(), design = envelope(draft), finding = { id: id(40), code: "anchor_stale", message: "原文更新", severity: "warning", status: "open" };
    const value = { ...design, review: { method: "deterministic", noteRevision: 2, source: draft.source, designDigest: "a".repeat(64), beatIds: [id(11)], findings: Array.from({ length: 512 }, (_, i) => ({ ...finding, id: id(100 + i) })) } };
    expect(decodeEmotionDesign(value).review?.findings).toHaveLength(512);
    expect(() => decodeEmotionDesign({ ...value, review: { ...value.review, findings: [{ ...finding, id: "finding-1" }] } })).toThrow();
  });
  it("saves through a scoped command and verifies the real note instead of trusting HTTP success", async () => {
    const snap = snapshot(), { draft } = await draftFor(snap), request = requestMock(snap);
    const result = await saveEmotionDesign({ scope, recordId: id(20), expectedRevision: null, draft });
    expect(result.record?.revision).toBe(1); expect(result.record?.design.intent.primary).toEqual(["温柔一刀"]);
    const posts = request.mock.calls.filter(call => call[0] === "POST"); expect(posts).toHaveLength(1);
    expect(posts[0][2]).toMatchObject({ type: "emotion.design.save", scope: { entityIds: [ids.story, id(20)] }, expectedRevisions: { [ids.story]: 2 } });
    expect(request.mock.calls.some(call => call[1].includes("runtime"))).toBe(false);
  });
  it("does not dispatch after a record revision conflict or a changed source", async () => {
    const snap = snapshot(), { draft } = await draftFor(snap); attach(snap, draft, 3); const request = requestMock(snap);
    await expect(saveEmotionDesign({ scope, recordId: id(20), expectedRevision: 2, draft })).rejects.toMatchObject({ code: "emotion_record_conflict" });
    snap.entities.find(e => e.id === ids.story)!.revision++;
    await expect(saveEmotionDesign({ scope, recordId: id(20), expectedRevision: 3, draft })).rejects.toMatchObject({ code: "emotion_source_changed" });
    expect(request.mock.calls.filter(c => c[0] === "POST")).toHaveLength(0);
  });
  it("does not dispatch after expired auth or scope changing while auth is awaited", async () => {
    const snap = snapshot(), { draft } = await draftFor(snap), request = requestMock(snap);
    auth.mockResolvedValueOnce(null);
    await expect(saveEmotionDesign({ scope, recordId: id(20), expectedRevision: null, draft })).rejects.toMatchObject({ code: "unauthenticated" });
    let current = true; auth.mockImplementationOnce(async () => { current = false; return session as never; });
    await expect(saveEmotionDesign({ scope, recordId: id(20), expectedRevision: null, draft, isCurrent: () => current })).rejects.toMatchObject({ code: "emotion_scope_changed" });
    expect(request.mock.calls.filter(c => c[0] === "POST")).toHaveLength(0);
  });
  it("refuses a different actual session owner even if the visible project scope has not changed", async () => {
    const snap = snapshot(), { draft } = await draftFor(snap), request = requestMock(snap);
    await expect(saveEmotionDesign({ scope, recordId: id(20), expectedRevision: null, draft, owner: { userId: id(99), workspaceId: session.workspace.id } })).rejects.toMatchObject({ code: "emotion_scope_changed" });
    await expect(saveEmotionDesign({ scope, recordId: id(20), expectedRevision: null, draft, owner: { userId: session.user.id, workspaceId: id(99) } })).rejects.toMatchObject({ code: "emotion_scope_changed" });
    expect(request.mock.calls.filter(c => c[0] === "POST")).toHaveLength(0);
  });
  it("keeps an unknown POST result unknown and never retries", async () => {
    const snap = snapshot(), { draft } = await draftFor(snap), request = requestMock(snap);
    request.mockImplementation(async method => { if (method === "POST") throw new OrafoApiError(503, { code: "unavailable", message: "secret-url" }); return structuredClone(snap) as never; });
    await expect(saveEmotionDesign({ scope, recordId: id(20), expectedRevision: null, draft })).rejects.toMatchObject({ code: "emotion_save_unknown" });
    expect(request.mock.calls.filter(c => c[0] === "POST")).toHaveLength(1);
  });
  it("permits a selected stale anchor to reach the server review and reads its finding", async () => {
    const snap = snapshot(), { draft } = await draftFor(snap); attach(snap, draft);
    snap.entities.find(e => e.id === ids.story)!.revision++;
    const context = await emotionContextFromSnapshot(scope, snap), updated = emotionDraft(context.record!.design); updated.source = context.source;
    snap.entities.at(-1)!.content = JSON.stringify(envelope(updated)); const request = requestMock(snap);
    const result = await reviewEmotionDesign({ scope, recordId: id(20), expectedRevision: 1, source: context.source, beatIds: [id(11)] });
    expect(result.record?.design.review?.findings[0].code).toBe("anchor_stale");
    expect(request.mock.calls.find(c => c[0] === "POST")?.[2]).toMatchObject({ type: "emotion.design.review", payload: { beatIds: [id(11)] } });
  });
  it("rejects a success response whose note was never saved", async () => {
    const snap = snapshot(), { draft } = await draftFor(snap), request = requestMock(snap);
    request.mockImplementation(async method => method === "GET" ? structuredClone(snap) as never : { status: "applied" } as never);
    await expect(saveEmotionDesign({ scope, recordId: id(20), expectedRevision: null, draft })).rejects.toMatchObject({ code: "emotion_save_unconfirmed" });
  });
  it("accepts a verified no-change receipt only for the same existing design without a review", async () => {
    const snap = snapshot(), { draft } = await draftFor(snap); attach(snap, draft, 4); const request = requestMock(snap);
    request.mockImplementation(async method => { if (method === "GET") return structuredClone(snap) as never; throw new OrafoApiError(400, { code: "no_change", message: "command made no changes" }); });
    expect((await saveEmotionDesign({ scope, recordId: id(20), expectedRevision: 4, draft })).record?.revision).toBe(4);
    const changed = structuredClone(draft); changed.intent.audience = "已改变";
    await expect(saveEmotionDesign({ scope, recordId: id(20), expectedRevision: 4, draft: changed })).rejects.toMatchObject({ code: "no_change" });
  });
});

import { beforeEach, describe, expect, it, vi } from "vitest";
import { api, OrafoApiError } from "./http";
import { snapshotFixture, ids } from "./fixtures";
import type { Snapshot, Session } from "./types";
import { confirmNovelRecordProjection, loadNovelRecords, NOVEL_RECORD_TAG, novelRecordId, saveNovelRecord, type NovelScope } from "./novel-store";
import { importNovelSource } from "./novel-workflow";
import { parseNovelSource } from "./novel-source";

vi.mock("./http", async (original) => ({ ...await original<typeof import("./http")>(), api: { request: vi.fn(), setCsrf: vi.fn() } }));
const request = vi.mocked(api.request);
const session = { role: "owner", user: { id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", role: "owner", name: "作者" }, workspace: { id: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", role: "owner", name: "工作室" }, csrfToken: "test" };
let snap: Snapshot;
let scope: NovelScope;
const novelNote = (entity: Snapshot['entities'][number]) => entity.type === 'note' && Array.isArray(entity.properties?.tags) && entity.properties.tags.includes(NOVEL_RECORD_TAG);
beforeEach(() => {
  snap = snapshotFixture();
  scope = { projectId: snap.project.id, branchId: ids.branch, scriptId: ids.story };
  request.mockReset();
  request.mockImplementation(async (method, path, body) => {
    if (path === "/auth/session") return session as never;
    if (method === "GET" && path.startsWith(`/projects/${scope.projectId}?`)) return structuredClone(snap) as never;
    if (method === "POST" && path.endsWith("/commands")) {
      const command = body as { type: string; expectedRevisions: Record<string, number>; payload: Record<string, unknown> };
      const p = command.payload;
      if (command.type === "entity.create") {
        if (snap.entities.some((entity) => entity.id === p.id)) throw new OrafoApiError(409, { code: "already_exists", message: "exists" });
        snap.entities.push({ id: p.id as string, type: p.type as string, title: p.title as string, content: p.content, properties: p.properties as Record<string, unknown>, revision: 1 });
        snap.boardItems.push({ id: `board-${p.id}`, entityId: p.id as string, x: -100000, y: -100000, revision: 1 });
      } else if (command.type === "entity.update") {
        const entity = snap.entities.find((entry) => entry.id === p.id)!;
        if (command.expectedRevisions[entity.id] !== entity.revision) throw new OrafoApiError(409, { code: "revision_conflict", message: "conflict" });
        Object.assign(entity, { content: p.content, title: p.title, revision: entity.revision + 1 });
      } else if (command.type === "board.item.delete") {
        const item = snap.boardItems.find(row => row.id === p.id)!, entity = snap.entities.find(row => row.id === item.entityId)!;
        if (command.expectedRevisions[item.id] !== item.revision || Object.prototype.hasOwnProperty.call(command.expectedRevisions, entity.id) && command.expectedRevisions[entity.id] !== entity.revision) throw new OrafoApiError(409, { code: "revision_conflict", message: "projection or original record changed" });
        snap.boardItems = snap.boardItems.filter(row => row.id !== p.id);
      }
      return {} as never;
    }
    throw new Error(`unexpected ${method} ${path}`);
  });
});

async function stoppedSourceSave() {
  const source = await parseNovelSource('第一章 原A\n确认原段落后停止。'), implementation = request.getMockImplementation()!;
  let current = true, first = true;
  const guard = (resolved?: Session) => {
    if (!current || resolved && (resolved.user.id !== session.user.id || resolved.workspace.id !== session.workspace.id)) throw new DOMException('original source owner stopped', 'AbortError');
  };
  request.mockImplementation(async (method, path, body, ...rest) => {
    const result = await implementation(method, path, body, ...rest);
    if (method === 'POST' && (body as { type: string }).type === 'entity.create' && first) { first = false; current = false; }
    return result;
  });
  await expect(importNovelSource(scope, source, { revision: null }, guard)).rejects.toMatchObject({ name: 'AbortError' });
  const part = structuredClone(snap.entities.find(novelNote)!);
  current = true; request.mockImplementation(implementation);
  return { source, part, implementation, guard, setCurrent(value: boolean) { current = value; } };
}

describe("novel notes use canonical project commands", () => {
  it('an explicit same-value source save finishes the accepted part projection without rewriting it', async () => {
    const source = await parseNovelSource('第一章 原A\n保留同一本原著与原回执。'), implementation = request.getMockImplementation()!;
    let current = true, stopFirst = true;
    const guard = () => { if (!current) throw new DOMException('stopped original save', 'AbortError'); };
    request.mockImplementation(async (method, path, body, ...rest) => {
      const result = await implementation(method, path, body, ...rest);
      if (method === 'POST' && (body as { type: string }).type === 'entity.create' && stopFirst) { stopFirst = false; current = false; }
      return result;
    });
    await expect(importNovelSource(scope, source, { revision: null }, guard)).rejects.toMatchObject({ name: 'AbortError' });
    const part = structuredClone(snap.entities.find(novelNote)!);
    expect(JSON.parse(String(part.content)).kind).toBe('blob-part');
    expect(snap.boardItems.some(item => item.entityId === part.id)).toBe(true);
    current = true;
    await importNovelSource(scope, source, { revision: null }, guard);
    expect(snap.entities.find(entity => entity.id === part.id)).toEqual(part);
    expect(snap.boardItems.some(item => item.entityId === part.id)).toBe(false);
    const commands = request.mock.calls.filter(([method]) => method === 'POST').map(([, , body]) => body as { type: string; payload: { id: string } });
    expect(commands.filter(command => command.type === 'entity.create' && command.payload.id === part.id)).toHaveLength(1);
    expect(commands.some(command => command.type === 'entity.update')).toBe(false);
    expect(snap.entities.filter(novelNote)).toHaveLength(2);
  });
  it('reading or an old unguarded caller does not start projection recovery', async () => {
    const f = await stoppedSourceSave(), before = request.mock.calls.filter(([method]) => method === 'POST').length;
    await loadNovelRecords(scope);
    expect(request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(before);
    await importNovelSource(scope, f.source, { revision: null });
    expect(snap.boardItems.some(item => item.entityId === f.part.id)).toBe(true);
    expect(snap.entities.find(entity => entity.id === f.part.id)).toEqual(f.part);
  });
  it('a stop after projection ACK preserves the part and blocks its next manifest write', async () => {
    const f = await stoppedSourceSave();
    request.mockImplementation(async (method, path, body, ...rest) => {
      const result = await f.implementation(method, path, body, ...rest);
      if (method === 'POST' && (body as { type: string }).type === 'board.item.delete') f.setCurrent(false);
      return result;
    });
    await expect(importNovelSource(scope, f.source, { revision: null }, f.guard)).rejects.toMatchObject({ name: 'AbortError' });
    expect(snap.entities.filter(novelNote)).toEqual([f.part]);
    expect(snap.boardItems.some(item => item.entityId === f.part.id)).toBe(false);
    expect(request.mock.calls.filter(([method]) => method === 'POST').map(([, , body]) => (body as { type: string }).type)).toEqual(['entity.create', 'board.item.delete']);
    f.setCurrent(true); request.mockImplementation(f.implementation);
    await importNovelSource(scope, f.source, { revision: null }, f.guard);
    expect(snap.entities.find(entity => entity.id === f.part.id)).toEqual(f.part);
    expect(request.mock.calls.filter(([method, , body]) => method === 'POST' && (body as { type: string }).type === 'entity.update')).toEqual([]);
  });
  it('a different fresh account cannot clean up the old accepted source part', async () => {
    const f = await stoppedSourceSave(), b = { ...session, user: { ...session.user, id: 'cccccccc-cccc-4ccc-8ccc-cccccccccccc' } };
    request.mockImplementation(async (method, path, ...rest) => path === '/auth/session' ? b as never : f.implementation(method, path, ...rest));
    await expect(importNovelSource(scope, f.source, { revision: null }, f.guard)).rejects.toMatchObject({ name: 'AbortError' });
    expect(request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(1);
    expect(snap.entities.find(entity => entity.id === f.part.id)).toEqual(f.part);
    expect(snap.boardItems.some(item => item.entityId === f.part.id)).toBe(true);
  });
  it('carries the original note and placement revisions so a delete conflict cannot activate the manifest', async () => {
    const f = await stoppedSourceSave(); let changed = false;
    request.mockImplementation(async (method, path, body, ...rest) => {
      const command = body as { type: string; expectedRevisions: Record<string, number> };
      if (method === 'POST' && command.type === 'board.item.delete' && !changed) {
        changed = true;
        expect(command.expectedRevisions).toEqual({ [f.part.id]: f.part.revision, [`board-${f.part.id}`]: 1 });
        snap.entities.find(entity => entity.id === f.part.id)!.revision++;
      }
      return f.implementation(method, path, body, ...rest);
    });
    await expect(importNovelSource(scope, f.source, { revision: null }, f.guard)).rejects.toMatchObject({ status: 409 });
    expect(changed).toBe(true); expect(snap.entities.filter(novelNote)).toHaveLength(1);
    expect(snap.boardItems.some(item => item.entityId === f.part.id)).toBe(true);
    expect(request.mock.calls.filter(([method, , body]) => method === 'POST' && (body as { type: string }).type === 'entity.update')).toEqual([]);
  });
  it.each([false, true])('unknown projection ACK stops the manifest, then explicit fresh recovery preserves the original part (applied=%s)', async applied => {
    const f = await stoppedSourceSave();
    request.mockImplementation(async (method, path, body, ...rest) => {
      if (method === 'POST' && (body as { type: string }).type === 'board.item.delete') {
        if (applied) await f.implementation(method, path, body, ...rest);
        throw new OrafoApiError(503, { code: 'dependency_unavailable', message: 'cleanup ACK unknown' });
      }
      return f.implementation(method, path, body, ...rest);
    });
    await expect(importNovelSource(scope, f.source, { revision: null }, f.guard)).rejects.toMatchObject({ code: 'save_unknown' });
    expect(snap.entities.filter(novelNote)).toEqual([f.part]);
    expect(request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(2);
    await loadNovelRecords(scope);
    expect(request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(2);
    request.mockImplementation(f.implementation);
    await importNovelSource(scope, f.source, { revision: null }, f.guard);
    const commands = request.mock.calls.filter(([method]) => method === 'POST').map(([, , body]) => body as { type: string; payload: { id: string } });
    expect(commands.filter(command => command.type === 'entity.create' && command.payload.id === f.part.id)).toHaveLength(1);
    expect(commands.filter(command => command.type === 'board.item.delete' && command.payload.id === `board-${f.part.id}`)).toHaveLength(applied ? 1 : 2);
    expect(commands.some(command => command.type === 'entity.update')).toBe(false);
    expect(snap.entities.find(entity => entity.id === f.part.id)).toEqual(f.part);
    expect(snap.boardItems.some(item => item.entityId === f.part.id)).toBe(false);
  });
  it.each(['revision', 'body', 'binding', 'scope'])('fresh projection recovery refuses changed %s before any delete', async mode => {
    const f = await stoppedSourceSave(), expected = (await loadNovelRecords(scope))[0], entity = snap.entities.find(row => row.id === f.part.id)!;
    if (mode === 'revision') entity.revision++;
    if (mode === 'body') { const body = JSON.parse(String(entity.content)); body.value.text = 'a different stored part'; entity.content = JSON.stringify(body); }
    if (mode === 'binding') { const body = JSON.parse(String(entity.content)); body.scope.scriptId = ids.shot1; entity.content = JSON.stringify(body); }
    if (mode === 'scope') snap.project.branchId = ids.shot1;
    await expect(confirmNovelRecordProjection(scope, expected, f.guard)).rejects.toMatchObject({ code: mode === 'scope' ? 'scope_mismatch' : 'revision_conflict' });
    expect(request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(1);
    expect(snap.boardItems.some(item => item.entityId === f.part.id)).toBe(true);
  });
  it('source save guard rejects account B returned after preparation before any command', async () => {
    const implementation = request.getMockImplementation()!, b = { ...session, user: { ...session.user, id: 'cccccccc-cccc-4ccc-8ccc-cccccccccccc' }, csrfToken: 'B' };
    request.mockImplementation(async (method, path, ...rest) => path === '/auth/session' ? b as never : implementation(method, path, ...rest));
    const guard = (resolved?: Session) => { if (resolved && resolved.user.id !== session.user.id) throw new DOMException('original actor changed', 'AbortError'); };
    const result = saveNovelRecord(scope, 'source', 'prepared', { text: 'only account A requested this' }, null, guard);
    await expect(result).rejects.toMatchObject({ name: 'AbortError' });
    expect(request.mock.calls.filter(([method]) => method === 'POST')).toEqual([]);
  });
  it('source save guard retains an accepted original write and stops subsequent projection writes', async () => {
    const implementation = request.getMockImplementation()!; let current = true;
    request.mockImplementation(async (method, path, body, ...rest) => {
      const result = await implementation(method, path, body, ...rest);
      if (method === 'POST' && (body as { type: string }).type === 'entity.create') current = false;
      return result;
    });
    const guard = () => { if (!current) throw new DOMException('stop subsequent source writes', 'AbortError'); };
    const result = saveNovelRecord(scope, 'source', 'prepared', { text: 'accepted original A' }, null, guard);
    await expect(result).rejects.toMatchObject({ name: 'AbortError' });
    const commands = request.mock.calls.filter(([method]) => method === 'POST'); expect(commands).toHaveLength(1);
    const body = commands[0][2] as { commandId: string; actor: { id: string }; payload: { id: string } };
    expect(body.commandId).toMatch(/^[0-9a-f-]{36}$/); expect(body.actor.id).toBe(session.user.id);
    expect(snap.entities.some(entity => entity.id === body.payload.id)).toBe(true); expect(snap.boardItems.some(item => item.entityId === body.payload.id)).toBe(true);
  });
  it("creates, verifies and hides a JSON note while retaining it in the snapshot", async () => {
    const original = snap.entities.find((entity) => entity.id === scope.scriptId)!.content;
    const saved = await saveNovelRecord(scope, "source", "chapter-1", { text: "第一章\n一封信。", sourceHash: "a".repeat(64) }, null);
    expect(saved).toMatchObject({ kind: "source", key: "chapter-1", revision: 1 });
    const entity = snap.entities.find((entry) => entry.id === saved.id)!;
    expect(typeof entity.content).toBe("string");
    expect(entity.properties).toEqual({ tags: [NOVEL_RECORD_TAG] });
    expect(snap.boardItems.some((item) => item.entityId === saved.id)).toBe(false);
    expect(await loadNovelRecords(scope)).toEqual([saved]);
    expect(snap.entities.find((entry) => entry.id === scope.scriptId)!.content).toEqual(original);
  });
  it("uses stable ids scoped by branch, script, kind and key", async () => {
    const id = await novelRecordId(scope, "source", "chapter-1");
    expect(await novelRecordId(scope, "source", "chapter-1")).toBe(id);
    expect(await novelRecordId({ ...scope, scriptId: ids.shot1 }, "source", "chapter-1")).not.toBe(id);
    expect(await novelRecordId(scope, "analysis", "chapter-1")).not.toBe(id);
  });
  it("requires exact CAS and does not overwrite an independently updated note", async () => {
    const first = await saveNovelRecord(scope, "settings", "current", { count: 12 }, null);
    await expect(saveNovelRecord(scope, "settings", "current", { count: 5 }, null)).rejects.toMatchObject({ code: "revision_conflict" });
    const second = await saveNovelRecord(scope, "settings", "current", { count: 20 }, first.revision);
    expect(second.revision).toBe(2);
    await expect(saveNovelRecord(scope, "settings", "current", { count: 4 }, first.revision)).rejects.toMatchObject({ code: "revision_conflict" });
    expect((await loadNovelRecords<{ count: number }>(scope))[0].value.count).toBe(20);
  });
  it("checks UTF-8 bytes, unserializable values and scope before writes", async () => {
    await expect(saveNovelRecord(scope, "source", "huge", { text: "中".repeat(310000) }, null)).rejects.toMatchObject({ code: "record_too_large" });
    await expect(saveNovelRecord(scope, "source", "missing", undefined, null)).rejects.toThrow("JSON");
    await expect(saveNovelRecord({ ...scope, scriptId: ids.shot1 }, "source", "wrong", {}, null)).rejects.toMatchObject({ code: "scope_mismatch" });
    expect(request.mock.calls.some(([method]) => method === "POST")).toBe(false);
  });
  it("does not overwrite an occupied id or accept a forged note identity", async () => {
    const id = await novelRecordId(scope, "source", "chapter-1");
    snap.entities.push({ id, type: "note", title: "别的便签", content: "private", revision: 1 });
    await expect(saveNovelRecord(scope, "source", "chapter-1", {}, null)).rejects.toMatchObject({ code: "identity_conflict" });
    snap.entities.pop();
    snap.entities.push({ id: ids.shot1, type: "note", title: "伪造", revision: 1, properties: { tags: [NOVEL_RECORD_TAG] }, content: JSON.stringify({ format: NOVEL_RECORD_TAG, scope, kind: "source", key: "chapter-1", value: {} }) });
    await expect(loadNovelRecords(scope)).rejects.toThrow("身份");
  });
  it("preserves uncertainty after a lost save acknowledgement without retrying", async () => {
    const implementation = request.getMockImplementation()!;
    request.mockImplementation(async (method, path, body, ...rest) => {
      if (method === "POST") throw new OrafoApiError(0, { code: "network", message: "lost" });
      return implementation(method, path, body, ...rest);
    });
    await expect(saveNovelRecord(scope, "settings", "current", {}, null)).rejects.toMatchObject({ code: "save_unknown" });
    expect(request.mock.calls.filter(([method]) => method === "POST")).toHaveLength(1);
  });
});

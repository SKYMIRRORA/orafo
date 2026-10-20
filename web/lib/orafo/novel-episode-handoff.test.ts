import { beforeEach, describe, expect, it, vi } from "vitest";
import { api, OrafoApiError } from "./http";
import { ensureNovelEpisodeProject, type NovelEpisodeHandoffInput } from "./novel-episode-handoff";
import { DEFAULT_NOVEL_SETTINGS } from "./novel-adaptation";
import { loadNovelRecords, type NovelScope } from "./novel-store";
import { snapshotFixture, ids } from "./fixtures";
import type { Snapshot } from "./types";

vi.mock("./http", async (original) => ({ ...await original<typeof import("./http")>(), api: { request: vi.fn(), setCsrf: vi.fn() } }));
const request = vi.mocked(api.request);
const session = { role: "owner", user: { id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", role: "owner", name: "作者" }, workspace: { id: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", role: "owner", name: "工作室" }, csrfToken: "test" };
const childIds = { project: "dddddddd-dddd-4ddd-8ddd-ddddddddddd1", branch: "dddddddd-dddd-4ddd-8ddd-ddddddddddd2", script: "dddddddd-dddd-4ddd-8ddd-ddddddddddd3" };
let parent: Snapshot;
let child: Snapshot;
let scope: NovelScope;
let input: NovelEpisodeHandoffInput;
let receipt: unknown;
let noCreate: boolean;
let lostCreate: boolean;
let failScript: boolean;
let children: Map<string, Snapshot>;
let receipts: Map<string, unknown>;
let documentIds: Set<string>;
beforeEach(() => {
  parent = snapshotFixture();
  scope = { projectId: parent.project.id, branchId: ids.branch, scriptId: ids.story };
  child = snapshotFixture();
  child.project = { ...child.project, id: childIds.project, branchId: childIds.branch, kind: "narrative" };
  child.entities = [{ id: childIds.script, type: "script", title: "故事脚本", content: "", revision: 1 }];
  child.scripts = [];
  child.boardItems = [{ id: "dddddddd-dddd-4ddd-8ddd-ddddddddddd4", entityId: childIds.script, revision: 1, x: 80, y: 80 }];
  child.brief = { id: "dddddddd-dddd-4ddd-8ddd-ddddddddddd5", revision: 1 };
  children = new Map([[child.project.id, child]]); receipts = new Map(); documentIds = new Set();
  input = { number: 1, title: "夜班", body: "第1集\n\n周宁将钥匙放进红布袋。", sourceHash: "a".repeat(64), outlineHash: "b".repeat(64), settings: { ...DEFAULT_NOVEL_SETTINGS } };
  receipt = undefined; noCreate = false; lostCreate = false; failScript = false;
  request.mockReset();
  request.mockImplementation(async (method, path, body, headers) => {
    if (path === "/auth/session") return session as never;
    if (method === "GET" && path.startsWith(`/projects/${scope.projectId}?`)) return structuredClone(parent) as never;
    if (method === "GET" && path.startsWith("/projects/")) {
      const snapshot = children.get(path.split("/")[2].split("?")[0]);
      if (snapshot) return structuredClone(snapshot) as never;
    }
    if (method === "GET" && path.startsWith("/project-creation-requests/")) {
      const original = receipts.get(path.split("/").at(-1)!);
      if (!original) throw new OrafoApiError(404, { code: "not_found", message: "pending" });
      return structuredClone(original) as never;
    }
    if (method === "POST" && path === "/projects") {
      if (noCreate) throw new OrafoApiError(0, { code: "network", message: "lost" });
      const sent = body as { name: string; kind: string; description: string; actorId: string; workspaceId: string };
      expect(sent.actorId).toBe(session.user.id); expect(sent.workspaceId).toBe(session.workspace.id);
      expect(parent.entities.some((entity) => typeof entity.content === "string" && entity.content.includes(headers!["Idempotency-Key"]))).toBe(true);
      if (receipts.size) {
        child = { ...snapshotFixture(), project: { ...child.project, id: crypto.randomUUID(), branchId: crypto.randomUUID() }, entities: [{ id: crypto.randomUUID(), type: "script", title: "故事脚本", content: "", revision: 1 }], scripts: [], boardItems: [], brief: { id: crypto.randomUUID(), revision: 1 } };
        child.boardItems = [{ id: crypto.randomUUID(), entityId: child.entities[0].id, revision: 1, x: 80, y: 80 }];
        children.set(child.project.id, child);
      }
      child.project.name = sent.name; child.project.description = sent.description;
      receipt = { operationId: headers!["Idempotency-Key"], actorId: session.user.id, workspaceId: session.workspace.id, projectId: child.project.id, request: { name: sent.name, kind: sent.kind, description: sent.description }, project: { ...child.project } };
      receipts.set(headers!["Idempotency-Key"], receipt);
      if (lostCreate) throw new OrafoApiError(0, { code: "network", message: "reply lost" });
      return structuredClone(child.project) as never;
    }
    if (method === "POST" && path.endsWith("/commands")) {
      const snap = children.get(path.split("/")[2]) ?? parent;
      const command = body as { type: string; expectedRevisions: Record<string, number>; payload: Record<string, unknown> };
      const p = command.payload;
      if (command.type === "entity.create") {
        snap.entities.push({ id: p.id as string, type: p.type as string, title: p.title as string, content: p.content, properties: p.properties as Record<string, unknown>, revision: 1 });
        snap.boardItems.push({ id: `board-${p.id}`, entityId: p.id as string, x: 0, y: 0, revision: 1 });
      } else if (command.type === "entity.update") {
        const entity = snap.entities.find((entry) => entry.id === p.id)!;
        if (command.expectedRevisions[entity.id] !== entity.revision) throw new OrafoApiError(409, { code: "revision_conflict", message: "conflict" });
        Object.assign(entity, { content: p.content, title: p.title, revision: entity.revision + 1 });
      } else if (command.type === "board.item.delete") snap.boardItems = snap.boardItems.filter((item) => item.id !== p.id);
      else if (command.type === "brief.revise") snap.brief = { ...snap.brief, style: p.style as string, aspectRatio: p.aspectRatio as string, durationSeconds: p.durationSeconds as number, revision: snap.brief.revision + 1 };
      else if (command.type === "script.initialize") {
        if (failScript) throw new OrafoApiError(0, { code: "network", message: "lost" });
        if (documentIds.has(String(p.id))) throw new OrafoApiError(409, { code: "already_exists", message: "global document identity occupied" });
        documentIds.add(String(p.id));
        const blocks = p.blocks as { text: string }[];
        (snap.scripts as unknown[]).push({ id: p.id, entityId: p.entityId, revision: 1, document: { schemaVersion: 1, blocks, scenes: [] } });
        const entity = snap.entities.find((entry) => entry.id === p.entityId)!;
        entity.content = blocks.map((block) => block.text).join("\n\n"); entity.revision++;
      } else throw new Error(`unexpected command ${command.type}`);
      return {} as never;
    }
    throw new Error(`unexpected ${method} ${path}`);
  });
});

describe("one canonical script per episode project", () => {
  it("pins creation before POST and initializes the default script as a real ScriptDocument", async () => {
    const result = await ensureNovelEpisodeProject(scope, input);
    expect(result).toEqual({ projectId: childIds.project, scriptId: childIds.script });
    expect(child.entities).toHaveLength(1);
    expect(child.entities[0].content).toBe(input.body);
    expect(child.scripts).toHaveLength(1);
    expect(child.brief).toMatchObject({ style: input.settings.style, aspectRatio: "9:16", durationSeconds: 60 });
    const handoff = (await loadNovelRecords<Record<string, unknown>>(scope)).find((item) => item.kind === "handoff")!;
    expect(handoff.value).toMatchObject({ phase: "complete", projectId: childIds.project, scriptId: childIds.script });
    expect(handoff.value).not.toHaveProperty("body");
    expect(request.mock.calls.some(([, path]) => path.startsWith("/runtime/"))).toBe(false);
  });
  it("returns the same saved project and never creates another project or overwrites the script", async () => {
    await ensureNovelEpisodeProject(scope, input);
    const childWrites = request.mock.calls.filter(([method, path]) => method === "POST" && (path === "/projects" || path.includes(childIds.project))).length;
    await ensureNovelEpisodeProject(scope, input);
    expect(request.mock.calls.filter(([method, path]) => method === "POST" && (path === "/projects" || path.includes(childIds.project)))).toHaveLength(childWrites);
  });
  it("recovers a lost creation reply through the exact original receipt", async () => {
    lostCreate = true;
    expect(await ensureNovelEpisodeProject(scope, input)).toEqual({ projectId: childIds.project, scriptId: childIds.script });
    expect(request.mock.calls.filter(([method, path]) => method === "POST" && path === "/projects")).toHaveLength(1);
  });
  it("never sends another create when the original receipt remains 404", async () => {
    noCreate = true;
    await expect(ensureNovelEpisodeProject(scope, input)).rejects.toMatchObject({ code: "handoff_creation_pending" });
    await expect(ensureNovelEpisodeProject(scope, input)).rejects.toMatchObject({ code: "handoff_creation_pending" });
    expect(request.mock.calls.filter(([method, path]) => method === "POST" && path === "/projects")).toHaveLength(1);
  });
  it("rejects changed input and human edits to a previously handed-off script", async () => {
    await ensureNovelEpisodeProject(scope, input);
    await expect(ensureNovelEpisodeProject(scope, { ...input, body: "另一稿" })).rejects.toMatchObject({ code: "handoff_input_conflict" });
    child.entities[0].content = "作者编辑过的新稿";
    await expect(ensureNovelEpisodeProject(scope, input)).rejects.toMatchObject({ code: "handoff_script_changed" });
    expect(child.entities[0].content).toBe("作者编辑过的新稿");
  });
  it("does not repeat an unconfirmed script initialization", async () => {
    failScript = true;
    await expect(ensureNovelEpisodeProject(scope, input)).rejects.toMatchObject({ code: "handoff_script_pending" });
    await expect(ensureNovelEpisodeProject(scope, input)).rejects.toMatchObject({ code: "handoff_script_changed" });
    expect(request.mock.calls.filter(([method, , body]) => method === "POST" && (body as { type?: string })?.type === "script.initialize")).toHaveLength(1);
  });
  it("uses a separate stable child and globally distinct document for a new outline", async () => {
    const first = await ensureNovelEpisodeProject(scope, input);
    const firstSnapshot = children.get(first.projectId)!;
    const firstDocumentId = firstSnapshot.scripts![0].id;
    const nextInput = { ...input, outlineHash: "c".repeat(64), body: "第1集\n\n新版总纲的正文。" };
    const second = await ensureNovelEpisodeProject(scope, nextInput);
    expect(second.projectId).not.toBe(first.projectId);
    expect(children.get(second.projectId)!.scripts![0].id).not.toBe(firstDocumentId);
    expect(firstSnapshot.entities[0].content).toBe(input.body);
    expect(await ensureNovelEpisodeProject(scope, nextInput)).toEqual(second);
    expect(await ensureNovelEpisodeProject(scope, input)).toEqual(first);
    expect(request.mock.calls.filter(([method, path]) => method === "POST" && path === "/projects")).toHaveLength(2);
  });
});

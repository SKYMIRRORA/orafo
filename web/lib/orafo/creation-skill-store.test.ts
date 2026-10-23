import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Project } from "@/lib/studio";
import { applyCreationSkillProposal, creationSkillFingerprint, parseCreationSkillProposal, type CreationSkillId } from "./creation-skills";
import { ids, snapshotFixture } from "./fixtures";
import { OrafoApiError } from "./http";
import { getSnapshot, sendCommand } from "./projects";
import { createStore } from "./store";
import { readScriptContent } from "./script-content";
import type { PlannedCommand } from "./diff";
import type { Session, Snapshot } from "./types";

vi.mock("./projects", async importOriginal => {
  const original = await importOriginal<typeof import("./projects")>();
  return { ...original, getSnapshot: vi.fn(), sendCommand: vi.fn() };
});

const session: Session = { role: "owner", user: { id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1", name: "创作者", role: "owner" }, workspace: { id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2", name: "专项工作室", role: "owner" }, csrfToken: "fixture-only" };
const document = 'SC01 修鞋铺\n师傅：“我一直在等你回来拿鞋。”\n孩子：“我没有忘。”\n他把红鞋推过柜台。\n邻居从铺后小院探头进来。';
const originalLine = "我一直在等你回来拿鞋。";
let database: Snapshot;
let commands: PlannedCommand[];
let refuse: OrafoApiError | null;
let beforeCommand: ((command: PlannedCommand) => void) | null;
let dropAck: boolean;
const stores: ReturnType<typeof createStore>[] = [];

/** A writable, CAS-checking in-memory transport. No PostgreSQL or paid provider is used. */
function writableRemote() {
  database = structuredClone(snapshotFixture());
  database.entities.find(entity => entity.id === ids.story)!.content = document;
  database.entities.find(entity => entity.id === ids.char1)!.title = "师傅";
  database.entities.find(entity => entity.id === ids.char2)!.title = "孩子";
  database.entities.find(entity => entity.id === ids.scene)!.title = "修鞋铺";
  for (const shot of [ids.shot1, ids.shot2, ids.shot3]) database.relations.push({ id: crypto.randomUUID(), sourceId: ids.scene, targetId: shot, type: "location_in_shot", revision: 1 });
  const revision = (id: string) => id === database.project.id ? database.project.revision
    : database.entities.find(item => item.id === id)?.revision
      ?? database.boardItems.find(item => item.id === id)?.revision
      ?? database.relations.find(item => item.id === id)?.revision
      ?? database.takes.find(item => item.id === id)?.revision;
  vi.mocked(getSnapshot).mockImplementation(async projectId => {
    if (projectId !== database.project.id) throw new Error("Wrong project read");
    return structuredClone(database);
  });
  vi.mocked(sendCommand).mockImplementation(async (actor, index, command) => {
    commands.push(structuredClone(command));
    if (actor.workspace.id !== session.workspace.id || actor.user.id !== session.user.id || index.projectId !== database.project.id || index.branchId !== database.project.branchId) throw new Error("Wrong command scope");
    beforeCommand?.(command);
    if (refuse) throw refuse;
    for (const [id, expected] of Object.entries(command.expected)) if (revision(id) !== expected) throw new OrafoApiError(409, { code: "revision_conflict", message: "模拟远端修订冲突" });
    const payload = command.payload;
    const revisions: Record<string, number> = {};
    if (command.type === "entity.update") {
      const entity = database.entities.find(item => item.id === payload.id);
      if (!entity) throw new Error("Missing entity");
      if (typeof payload.title === "string") entity.title = payload.title;
      if (Object.hasOwn(payload, "content")) entity.content = structuredClone(payload.content);
      if (payload.properties) entity.properties = structuredClone(payload.properties as Record<string, unknown>);
      revisions[entity.id] = ++entity.revision;
    } else if (command.type === "entity.create") {
      const id = String(payload.id);
      if (database.entities.some(entity => entity.id === id)) throw new Error("Duplicate entity identity");
      database.entities.push({ id, type: String(payload.type), title: String(payload.title), content: structuredClone(payload.content), properties: structuredClone(payload.properties as Record<string, unknown> | undefined) ?? {}, revision: 1 });
      const placement = { id: crypto.randomUUID(), entityId: id, x: Number(payload.x), y: Number(payload.y), revision: 1 };
      database.boardItems.push(placement); revisions[id] = 1; revisions[placement.id] = 1;
    } else if (command.type === "relation.create") {
      const sourceId = String(payload.sourceId), targetId = String(payload.targetId), type = String(payload.type);
      if (![sourceId, targetId].every(id => database.entities.some(entity => entity.id === id))) throw new Error("Unbound relation");
      if (database.relations.some(item => item.sourceId === sourceId && item.targetId === targetId && item.type === type)) throw new Error("Duplicate relation");
      const relation = { id: crypto.randomUUID(), sourceId, targetId, type, revision: 1 };
      database.relations.push(relation); revisions[relation.id] = 1;
    } else if (command.type === "board.move") {
      for (const item of payload.items as { id: string; x: number; y: number }[]) {
        const placement = database.boardItems.find(row => row.id === item.id);
        if (!placement) throw new Error("Missing placement");
        placement.x = item.x; placement.y = item.y; revisions[placement.id] = ++placement.revision;
      }
    } else throw new Error(`Unexpected command in creation-skill integration: ${command.type}`);
    const result = { commandId: crypto.randomUUID(), projectRevision: ++database.project.revision, revisions };
    if (dropAck) { dropAck = false; throw new OrafoApiError(0, { code: "network", message: "模拟保存成功后丢失回执" }); }
    return result;
  });
}
async function loaded() {
  const onError = vi.fn();
  const store = createStore({ session, onRemote: () => undefined, onError });
  stores.push(store);
  return { store, project: await store.load(ids.project), onError };
}
function parsed(project: Project, skillId: CreationSkillId, fields: object) {
  return parseCreationSkillProposal(JSON.stringify({ schemaVersion: 1, skillId, reply: "原方案等待作者审阅。", issues: [], ...fields }), skillId, project);
}
function mediaState() { return structuredClone({ assets: database.assets, takes: database.takes, clips: database.clips }); }

beforeEach(() => { commands = []; refuse = null; beforeCommand = null; dropAck = false; writableRemote(); });
afterEach(() => { for (const store of stores.splice(0)) store.dispose(); vi.clearAllMocks(); });

describe("creation skills through the real store and writable simulated backend", () => {
  it("adopts exact dialogue edits through entity commands and reloads the persisted full original script", async () => {
    const { store, project } = await loaded(), originalMedia = mediaState();
    const proposal = parsed(project, "script-rewrite", { replacements: [{ before: originalLine, after: "总算记起来了。" }] });
    expect(commands).toEqual([]);
    const next = applyCreationSkillProposal(project, proposal, creationSkillFingerprint(project));
    expect(commands).toEqual([]);
    const saved = await store.adoptCreationSkill(next, creationSkillFingerprint(project));
    expect(commands.map(command => command.type)).toEqual(["entity.update"]);
    expect(commands[0].payload.id).toBe(ids.story);
    expect(readScriptContent(database.entities.find(entity => entity.id === ids.story)!.content).text).toBe(document.replace(originalLine, "总算记起来了。"));
    const reloaded = (await loaded()).project;
    expect(reloaded.script.prompt).toBe(document.replace(originalLine, "总算记起来了。"));
    expect(reloaded.prompt).toBe(project.prompt);
    expect(reloaded.characters).toEqual(project.characters); expect(reloaded.scenes).toEqual(project.scenes); expect(reloaded.shots).toEqual(project.shots);
    expect(creationSkillFingerprint(saved)).toBe(creationSkillFingerprint(next));
    expect(creationSkillFingerprint(reloaded)).toBe(creationSkillFingerprint(next));
    expect(mediaState()).toEqual(originalMedia);
  });

  it("creates editable character and scene objects with real board placements while preserving adopted media", async () => {
    const { store, project } = await loaded(), originalMedia = mediaState();
    const proposal = parsed(project, "cast-sheet", {
      characters: [{ id: ids.char1, title: "师傅", prompt: "白发，灰毛衣卷起袖口；眼镜和围裙跨镜保持。" }, { id: null, title: "邻居", prompt: "中年邻居，蓝布外套；袖口磨白，提着菜篮。" }],
      scenes: [{ id: ids.scene, title: "修鞋铺", prompt: "门在画左，柜台横向；窗光由画右照入，红鞋在柜台中央。" }, { id: null, title: "铺后小院", prompt: "门正对修鞋铺后门，水缸在左，晾衣绳靠右墙。" }],
    });
    const next = applyCreationSkillProposal(project, proposal, creationSkillFingerprint(project));
    expect(commands).toEqual([]);
    const newCharacter = next.characters.find(card => card.title === "邻居")!, newScene = next.scenes.find(card => card.title === "铺后小院")!;
    const saved = await store.adoptCreationSkill(next, creationSkillFingerprint(project)), reloaded = (await loaded()).project;
    expect(commands.filter(command => command.type === "entity.create").map(command => command.payload.type).sort()).toEqual(["character", "location"]);
    expect(commands.every(command => ["entity.create", "entity.update", "board.move"].includes(command.type))).toBe(true);
    for (const card of [newCharacter, newScene]) {
      expect(database.entities.find(entity => entity.id === card.id)?.content).toBe(card.prompt);
      expect(database.boardItems.find(item => item.entityId === card.id)).toMatchObject({ x: card.position!.x, y: card.position!.y });
    }
    expect(reloaded.characters.find(card => card.id === newCharacter.id)).toMatchObject({ title: newCharacter.title, prompt: newCharacter.prompt, image: "" });
    expect(reloaded.scenes.find(card => card.id === newScene.id)).toMatchObject({ title: newScene.title, prompt: newScene.prompt, image: "" });
    expect(reloaded.shots.find(shot => shot.id === ids.shot1)).toMatchObject({ takeId: ids.take, image: project.shots.find(shot => shot.id === ids.shot1)!.image });
    expect(mediaState()).toEqual(originalMedia); expect(reloaded.script.prompt).toBe(document);
    expect(creationSkillFingerprint(saved)).toBe(creationSkillFingerprint(next));
    expect(creationSkillFingerprint(reloaded)).toBe(creationSkillFingerprint(next));
  });

  it("persists a director's existing-shot edit and new shot with explicit character/location relations and timing", async () => {
    const { store, project } = await loaded(), originalMedia = mediaState();
    const existing = project.shots.find(shot => shot.id === ids.shot1)!;
    const proposal = parsed(project, "shot-prompt", { shots: [
      { id: existing.id, title: existing.title, prompt: "近景，师傅从画左把红鞋推向柜台中央，孩子的手在画右停住；以鞋停稳接下一镜。", duration: 7, movement: "缓慢推进", characters: existing.characters, scenes: existing.scenes },
      { id: null, title: "04 · 孩子试鞋", prompt: "中景，孩子扶住柜台，低头将脚伸进红鞋；结尾抬眼看师傅。", duration: 8, movement: "固定机位", characters: [ids.char2], scenes: [ids.scene] },
    ] });
    const next = applyCreationSkillProposal(project, proposal, creationSkillFingerprint(project));
    expect(commands).toEqual([]);
    const created = next.shots.find(shot => shot.title === "04 · 孩子试鞋")!;
    const saved = await store.adoptCreationSkill(next, creationSkillFingerprint(project)), reloaded = (await loaded()).project;
    expect(commands.some(command => command.type === "entity.create" && command.payload.id === created.id)).toBe(true);
    expect(commands.filter(command => command.type === "relation.create").map(command => command.payload)).toEqual([
      { sourceId: ids.char2, targetId: created.id, type: "character_in_shot" },
      { sourceId: ids.scene, targetId: created.id, type: "location_in_shot" },
    ]);
    expect(reloaded.shots.find(shot => shot.id === created.id)).toMatchObject({ title: created.title, prompt: created.prompt, characters: [ids.char2], scenes: [ids.scene], duration: 8, movement: "固定机位", image: "" });
    expect(reloaded.shots.find(shot => shot.id === existing.id)).toMatchObject({ title: existing.title, duration: 7, movement: "缓慢推进", takeId: existing.takeId, image: existing.image, characters: existing.characters, scenes: existing.scenes });
    expect(reloaded.script.prompt).toBe(document); expect(mediaState()).toEqual(originalMedia);
    expect(commands.every(command => !command.type.startsWith("take.") && !command.type.includes("generate"))).toBe(true);
    expect(creationSkillFingerprint(saved)).toBe(creationSkillFingerprint(next));
    expect(creationSkillFingerprint(reloaded)).toBe(creationSkillFingerprint(next));
  });

  it("rejects refused persistence instead of returning the in-memory candidate as a saved result", async () => {
    const { store, project } = await loaded();
    const proposal = parsed(project, "script-rewrite", { replacements: [{ before: originalLine, after: "总算记起来了。" }] });
    const next = applyCreationSkillProposal(project, proposal, creationSkillFingerprint(project));
    refuse = new OrafoApiError(422, { code: "save_refused", message: "模拟保存拒绝" });
    await expect(store.adoptCreationSkill(next, creationSkillFingerprint(project))).rejects.toThrow();
    expect(commands).toHaveLength(1);
    const reloaded = (await loaded()).project;
    expect(reloaded.script.prompt).toBe(document);
    expect(creationSkillFingerprint(reloaded)).not.toBe(creationSkillFingerprint(next));
  });

  it("rejects a stale adoption after a fresh remote edit rather than accepting its in-memory candidate", async () => {
    const { store, project } = await loaded();
    const proposal = parsed(project, "script-rewrite", { replacements: [{ before: originalLine, after: "总算记起来了。" }] });
    const next = applyCreationSkillProposal(project, proposal, creationSkillFingerprint(project));
    store.update(next); await store.flushAll();
    const remoteText = document.replace(originalLine, "这双鞋，给你留着。");
    const entity = database.entities.find(row => row.id === ids.story)!;
    entity.content = remoteText; entity.revision++; database.project.revision++;
    await expect(store.adoptCreationSkill(next, creationSkillFingerprint(project))).rejects.toThrow();
    const reloaded = (await loaded()).project;
    expect(reloaded.script.prompt).toBe(remoteText);
    expect(creationSkillFingerprint(reloaded)).not.toBe(creationSkillFingerprint(next));
    expect(commands).toHaveLength(1);
    expect(() => applyCreationSkillProposal(reloaded, proposal, creationSkillFingerprint(project))).toThrow("已改变");
  });

  it("does not rebase or resend an adoption after a real CAS conflict on the first write", async () => {
    const { store, project } = await loaded();
    const proposal = parsed(project, "script-rewrite", { replacements: [{ before: originalLine, after: "总算记起来了。" }] });
    const sourceFingerprint = creationSkillFingerprint(project), next = applyCreationSkillProposal(project, proposal, sourceFingerprint);
    const remoteText = document.replace(originalLine, "别急，我再给你擦一遍。");
    beforeCommand = () => {
      beforeCommand = null;
      const entity = database.entities.find(row => row.id === ids.story)!;
      entity.content = remoteText; entity.revision++; database.project.revision++;
    };
    await expect(store.adoptCreationSkill(next, sourceFingerprint)).rejects.toThrow();
    expect(commands).toHaveLength(1);
    expect(readScriptContent(database.entities.find(entity => entity.id === ids.story)!.content).text).toBe(remoteText);
    await store.flushAll();
    await expect(store.adoptCreationSkill(next, sourceFingerprint)).rejects.toThrow();
    expect(commands).toHaveLength(1);
    expect((await loaded()).project.script.prompt).toBe(remoteText);
  });

  it("confirms an already-persisted identical candidate after a lost ACK without a second write", async () => {
    const { store, project } = await loaded();
    const proposal = parsed(project, "script-rewrite", { replacements: [{ before: originalLine, after: "总算记起来了。" }] });
    const sourceFingerprint = creationSkillFingerprint(project), next = applyCreationSkillProposal(project, proposal, sourceFingerprint);
    dropAck = true;
    await expect(store.adoptCreationSkill(next, sourceFingerprint)).rejects.toThrow();
    expect(commands).toHaveLength(1);
    const saved = await store.adoptCreationSkill(next, sourceFingerprint), reloaded = (await loaded()).project;
    expect(commands).toHaveLength(1);
    expect(creationSkillFingerprint(saved)).toBe(creationSkillFingerprint(next));
    expect(creationSkillFingerprint(reloaded)).toBe(creationSkillFingerprint(next));
  });

  it("does not let an accidentally queued candidate use the ordinary rebase path before strict adoption", async () => {
    const { store, project } = await loaded();
    const proposal = parsed(project, "script-rewrite", { replacements: [{ before: originalLine, after: "总算记起来了。" }] });
    const sourceFingerprint = creationSkillFingerprint(project), next = applyCreationSkillProposal(project, proposal, sourceFingerprint);
    const remoteText = document.replace(originalLine, "拿回去试试，不合适再来。");
    beforeCommand = () => {
      beforeCommand = null;
      const entity = database.entities.find(row => row.id === ids.story)!;
      entity.content = remoteText; entity.revision++; database.project.revision++;
    };
    store.update(next);
    await expect(store.adoptCreationSkill(next, sourceFingerprint)).rejects.toThrow();
    await store.flushAll();
    expect(commands).toHaveLength(1);
    expect((await loaded()).project.script.prompt).toBe(remoteText);
  });
});

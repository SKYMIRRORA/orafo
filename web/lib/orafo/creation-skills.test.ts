import { describe, expect, it } from "vitest";
import { parseProjects, serializeProjects, type Project } from "../studio.ts";
import { applyCreationSkillProposal, buildCreationSkillGoal, creationSkillFingerprint, parseCreationSkillProposal, type CreationSkillId } from "./creation-skills";
import { planCommands, type PlannedCommand } from "./diff";
import { ids, snapshotFixture } from "./fixtures";
import { snapshotToProject } from "./mapping";
import { readScriptContent } from "./script-content";
import type { Snapshot } from "./types";

function setup() {
  const snapshot = snapshotFixture();
  snapshot.entities.find(entity => entity.id === ids.story)!.content = 'SC01 修鞋铺\n师傅：“我一直在等你回来拿鞋。”\n孩子：“我没有忘。”\n他把红鞋推过柜台。';
  return { ...snapshotToProject(snapshot), snapshot };
}
function parse(project: Project, skillId: CreationSkillId, fields: object) {
  return parseCreationSkillProposal(JSON.stringify({ schemaVersion: 1, skillId, reply: "请审阅原句与改句。", issues: [], ...fields }), skillId, project);
}
const dialogue = { replacements: [{ before: "我一直在等你回来拿鞋。", after: "总算记起来了。" }] };
function newShot(project: Project) {
  return { id: null, title: "04 · 递鞋", prompt: "中景，红鞋由左向右推过柜台；孩子的手从右伸入。", duration: 5, movement: "固定机位", characters: [project.characters[0].id], scenes: [project.scenes[0].id] };
}
/** Apply the real public command payloads to a fixture, then use the real server snapshot mapper. */
function savedSnapshot(snapshot: Snapshot, commands: PlannedCommand[]): Snapshot {
  const saved = structuredClone(snapshot);
  for (const command of commands) {
    const row = command.payload;
    if (command.type === "entity.create") {
      saved.entities.push({ id: String(row.id), type: String(row.type), title: String(row.title), content: row.content, properties: row.properties as Record<string, unknown> | undefined, revision: 1 });
      saved.boardItems.push({ id: crypto.randomUUID(), entityId: String(row.id), x: Number(row.x), y: Number(row.y), revision: 1 });
    } else if (command.type === "entity.update") {
      const entity = saved.entities.find(item => item.id === row.id)!;
      if ("title" in row) entity.title = String(row.title);
      if ("content" in row) entity.content = row.content;
      if ("properties" in row) entity.properties = row.properties as Record<string, unknown>;
      entity.revision++;
    } else if (command.type === "relation.create") {
      saved.relations.push({ id: crypto.randomUUID(), sourceId: String(row.sourceId), targetId: String(row.targetId), type: String(row.type), revision: 1 });
    } else throw new Error(`Unexpected command in this fixture: ${command.type}`);
  }
  return saved;
}

describe("creation skill source and result contract", () => {
  it("edits only exact unique original dialogue and saves through the existing script content command", () => {
    const { project, index } = setup();
    const before = JSON.stringify(project);
    const next = applyCreationSkillProposal(project, parse(project, "script-rewrite", dialogue), creationSkillFingerprint(project));
    expect(next.script.prompt).toBe(project.script.prompt.replace(dialogue.replacements[0].before, dialogue.replacements[0].after));
    expect(next.prompt).toBe(project.prompt);
    expect(next.characters).toBe(project.characters);
    expect(next.scenes).toBe(project.scenes);
    expect(next.shots).toBe(project.shots);
    expect(JSON.stringify(project)).toBe(before);
    const commands = planCommands(project, next, index);
    expect(commands).toHaveLength(1);
    expect(commands[0]).toMatchObject({ type: "entity.update", payload: { id: ids.story }, expected: { [ids.story]: 2 } });
    expect(readScriptContent(commands[0].payload.content).text).toBe(next.script.prompt);
  });

  it("applies non-overlapping replacements against the original rather than cascading new text", () => {
    const { project } = setup();
    const proposal = parse(project, "script-rewrite", { replacements: [
      { before: "我一直在等你回来拿鞋。", after: "我没有忘。" },
      { before: "我没有忘。", after: "那就试试。" },
    ] });
    const next = applyCreationSkillProposal(project, proposal, creationSkillFingerprint(project));
    expect(next.script.prompt).toContain('师傅：“我没有忘。”\n孩子：“那就试试。”');
  });

  it("rejects repeated, absent, unchanged or overlapping original text without touching the project", () => {
    const { project } = setup();
    for (const replacements of [
      [{ before: "不存在的原句", after: "改句" }],
      [{ before: "师傅", after: "师傅" }],
      [{ before: "我一直在等你回来拿鞋。", after: "等到了。" }, { before: "等你回来", after: "盼你回来" }],
    ]) expect(() => parse(project, "script-rewrite", { replacements })).toThrow();
    const repeated = { ...project, script: { ...project.script, prompt: "回来。\n回来。" } };
    expect(() => parse(repeated, "script-rewrite", { replacements: [{ before: "回来。", after: "到了。" }] })).toThrow("重复");
  });

  it("rejects model changes to actions, headings, speaker names, multiple lines and empty replacements", () => {
    const { project } = setup();
    for (const replacement of [
      { before: "他把红鞋推过柜台。", after: "他把红鞋扔到门外。" },
      { before: "SC01 修鞋铺", after: "SC01 医院" },
      { before: '师傅：“我一直在等你回来拿鞋。”', after: '孩子：“总算回来了。”' },
      { before: "我一直在等你回来拿鞋。", after: "" },
      { before: "我一直在等你回来拿鞋。", after: "回来了。\n孩子：是的。" },
    ]) expect(() => parse(project, "script-rewrite", { replacements: [replacement] })).toThrow();
    const narrative = { ...project, script: { ...project.script, prompt: '旁白：他等了很多年。\n招牌上写着“还鞋”。' } };
    for (const replacement of [{ before: "他等了很多年。", after: "只等了一天。" }, { before: "还鞋", after: "收鞋" }]) {
      expect(() => parse(narrative, "script-rewrite", { replacements: [replacement] })).toThrow();
    }
    const named = { ...project, script: { ...project.script, prompt: "林夏: 我没有生气。\n她把杯子放回桌上。" } };
    const proposal = parse(named, "script-rewrite", { replacements: [{ before: "林夏: 我没有生气。", after: "林夏: 杯子放那儿。" }] });
    expect(applyCreationSkillProposal(named, proposal, creationSkillFingerprint(named)).script.prompt).toBe("林夏: 杯子放那儿。\n她把杯子放回桌上。");
    const quoted = { ...project, script: { ...project.script, prompt: '她低声说：“我没有生气。”' } };
    expect(parse(quoted, "script-rewrite", { replacements: [{ before: "我没有生气。", after: "杯子放那儿。" }] }).skillId).toBe("script-rewrite");
  });

  it("rejects foreign response kinds, arbitrary fields, empty results and unresolved issues", () => {
    const { project } = setup();
    const valid = parse(project, "script-rewrite", dialogue);
    expect(() => parseCreationSkillProposal(JSON.stringify(valid), "cast-sheet", project)).toThrow("不一致");
    expect(() => parse(project, "script-rewrite", { ...dialogue, document: "不能返回完整替换稿" })).toThrow("结构");
    expect(() => parse(project, "cast-sheet", { characters: [], scenes: [] })).toThrow("没有");
    const held = parseCreationSkillProposal(JSON.stringify({ ...valid, issues: ["说话人需确认"], replacements: [] }), "script-rewrite", project);
    expect(() => applyCreationSkillProposal(project, held, creationSkillFingerprint(project))).toThrow("待解决");
  });

  it("freezes every creative fact including linked canon, notes, media and references while ignoring display/chat changes", () => {
    const { project } = setup();
    const fingerprint = creationSkillFingerprint(project);
    const proposal = parse(project, "script-rewrite", dialogue);
    const mutations: ((next: Project) => void)[] = [
      next => { next.script.prompt += "新正文"; },
      next => { next.characters[1].prompt = "远处角色的新事实"; },
      next => { next.scenes[0].prompt = "灯在另一边"; },
      next => { next.shots[0].notes = "新的对白"; },
      next => { next.shots[0].image = "/new-adopted.png"; },
      next => { next.shots[0].characters = [ids.char2]; },
      next => { next.references = [{ entityId: ids.reference, takeId: ids.takeRef, assetId: ids.assetRef, url: "/new-reference.png" }]; },
      next => { next.script.scriptStudio = { mode: "general", section: "outline", issues: [], sequence: [{ from: next.shots[0].id, to: next.shots[1].id }] }; },
    ];
    for (const mutate of mutations) {
      const changed = structuredClone(project); mutate(changed);
      expect(creationSkillFingerprint(changed)).not.toBe(fingerprint);
      expect(() => applyCreationSkillProposal(changed, proposal, fingerprint)).toThrow("已改变");
    }
    const display = structuredClone(project);
    display.updatedAt++;
    display.characters[0].position = { x: 999, y: 999 };
    display.script.messages = [{ role: "user", text: "新聊天" }];
    expect(creationSkillFingerprint(display)).toBe(fingerprint);
    expect(applyCreationSkillProposal(display, proposal, fingerprint).script.prompt).toContain("总算记起来了。");
  });

  it("normalizes only a bound creative card's own revision while freezing its reference authority and media", () => {
    const { project } = setup();
    project.references = [{ entityId: ids.char1, takeId: ids.take, assetId: ids.assetRef, url: "/fixed-reference.png",
      sourceVersion: { entityRevision: 2, takeRevision: 3, sha256: "a".repeat(64), bindingId: "fixed-binding", bindingRevision: 4 } }];
    const fingerprint = creationSkillFingerprint(project);
    const ownRevision = structuredClone(project); ownRevision.references![0].sourceVersion!.entityRevision++;
    expect(creationSkillFingerprint(ownRevision)).toBe(fingerprint);
    const mutations: ((next: Project) => void)[] = [
      next => { next.characters[0].prompt += "其他作者改变了角色。"; },
      next => { next.references![0].sourceVersion!.takeRevision++; },
      next => { next.references![0].sourceVersion!.sha256 = "b".repeat(64); },
      next => { next.references![0].sourceVersion!.bindingRevision!++; },
      next => { next.references![0].sourceVersion!.bindingId = "rebound-source"; },
      next => { next.references![0].sourceVersion!.legacyBoardItemId = "legacy-placement"; },
      next => { next.references![0].takeId = ids.takeNew; },
      next => { next.references![0].assetId = ids.asset; },
      next => { next.references = []; },
    ];
    for (const mutate of mutations) {
      const changed = structuredClone(project); mutate(changed);
      expect(creationSkillFingerprint(changed)).not.toBe(fingerprint);
    }
    // Sources outside the editable creative cards retain their entity revision.
    const external = structuredClone(project); external.references![0].entityId = ids.reference;
    const externalVersion = creationSkillFingerprint(external); external.references![0].sourceVersion!.entityRevision++;
    expect(creationSkillFingerprint(external)).not.toBe(externalVersion);
    // A source without an explicit binding is not treated as this projection.
    const unbound = structuredClone(project); delete unbound.references![0].sourceVersion!.bindingId;
    const unboundVersion = creationSkillFingerprint(unbound); unbound.references![0].sourceVersion!.entityRevision++;
    expect(creationSkillFingerprint(unbound)).not.toBe(unboundVersion);
  });

  it("builds a full bounded prompt without requiring outline headings or truncating Chinese/Unicode materials", () => {
    const { project } = setup();
    project.script.prompt += "\nEND🎬这是必须保留的结尾。";
    const goal = buildCreationSkillGoal(project, "script-rewrite", "只打磨师傅这句");
    expect(goal.split("\n")[0]).toBe("[[creation-skill:v1]]");
    expect(goal).toContain("END🎬这是必须保留的结尾。");
    expect(goal).toContain('"skillId":"script-rewrite"');
    const empty = { ...project, script: { ...project.script, prompt: "" } };
    expect(() => buildCreationSkillGoal(empty, "cast-sheet", "整理设定")).toThrow("真实剧本");
    const long = { ...project, script: { ...project.script, prompt: "文".repeat(11_000) } };
    expect(() => buildCreationSkillGoal(long, "cast-sheet", "整理设定")).toThrow("没有截断原文");
  });
});

describe("creation skills materialize ordinary project objects", () => {
  it("updates an existing visual card and creates new cards without replacing adopted media, names or unrelated objects", () => {
    const { project, index } = setup();
    const actor = project.characters[0];
    actor.image = "/kept.png"; actor.takeId = ids.takeUpload;
    const proposal = parse(project, "cast-sheet", { characters: [
      { id: actor.id, title: actor.title, prompt: "白发与灰毛衣保留，袖口有修补痕迹。" },
      { id: null, title: "孩子", prompt: "抱着红鞋，服装细节待设计。" },
    ], scenes: [{ id: null, title: "修鞋铺门口", prompt: "门在左，柜台在右，鞋初始放柜台。" }] });
    const next = applyCreationSkillProposal(project, proposal, creationSkillFingerprint(project));
    expect(next.characters[0]).toMatchObject({ id: actor.id, title: actor.title, image: "/kept.png", takeId: ids.takeUpload, prompt: "白发与灰毛衣保留，袖口有修补痕迹。" });
    expect(next.characters[1]).toBe(project.characters[1]);
    expect(next.script).toBe(project.script);
    expect(next.shots).toEqual(project.shots);
    expect(next.characters.at(-1)?.id).toMatch(/^[0-9a-f-]{36}$/);
    expect(next.characters.at(-1)?.position).toBeDefined();
    const restored = parseProjects(serializeProjects([next]))[0];
    expect(restored.characters.at(-1)?.prompt).toBe("抱着红鞋，服装细节待设计。");
    const commands = planCommands(project, next, index);
    expect(commands.filter(command => command.type === "entity.create").map(command => command.payload.type)).toEqual(["character", "location"]);
    expect(commands.some(command => command.type === "take.select")).toBe(false);
  });

  it("rejects cross-type IDs, same-name new objects, renamed cards and duplicate updates", () => {
    const { project } = setup();
    const row = { id: project.characters[0].id, title: project.characters[0].title, prompt: "新设定" };
    for (const fields of [
      { characters: [{ ...row, id: project.scenes[0].id }], scenes: [] },
      { characters: [{ ...row, id: null }], scenes: [] },
      { characters: [{ ...row, title: "偷偷改名" }], scenes: [] },
      { characters: [row, row], scenes: [] },
      { characters: [], scenes: [{ ...row, id: project.characters[0].id }] },
    ]) expect(() => parse(project, "cast-sheet", fields)).toThrow();
  });

  it("creates real shots and relation commands, supports establishing shots and preserves the original script", () => {
    const { project, index } = setup();
    const row = newShot(project);
    const proposal = parse(project, "shot-prompt", { shots: [row, { ...row, title: "05 · 门外", characters: [] }] });
    const next = applyCreationSkillProposal(project, proposal, creationSkillFingerprint(project));
    expect(next.script).toBe(project.script);
    expect(next.shots.slice(0, project.shots.length)).toEqual(project.shots);
    expect(next.shots.at(-1)?.characters).toEqual([]);
    expect(next.shots.at(-1)?.scenes).toEqual([ids.scene]);
    expect(next.shots.at(-1)?.position).toBeDefined();
    const restored = parseProjects(serializeProjects([next]))[0];
    expect(restored.shots.at(-2)?.prompt).toBe(row.prompt);
    const commands = planCommands(project, next, index);
    expect(commands.filter(command => command.type === "entity.create")).toHaveLength(2);
    expect(commands.filter(command => command.type === "relation.create")).toHaveLength(3);
    expect(commands.some(command => command.type === "take.select")).toBe(false);
  });

  it("keeps semantic fingerprints equal after real diff payloads are read back through snapshotToProject", () => {
    for (const kind of ["cast-sheet", "shot-prompt", "script-rewrite"] as const) {
      const { project, index, snapshot } = setup();
      const fields = kind === "cast-sheet" ? { characters: [{ id: null, title: "孩子", prompt: "红鞋是识别物。" }], scenes: [{ id: null, title: "门口", prompt: "主门在左。" }] }
        : kind === "shot-prompt" ? { shots: [newShot(project)] } : dialogue;
      const next = applyCreationSkillProposal(project, parse(project, kind, fields), creationSkillFingerprint(project));
      const commands = planCommands(project, next, index);
      const readBack = snapshotToProject(savedSnapshot(snapshot, commands)).project;
      expect(creationSkillFingerprint(readBack)).toBe(creationSkillFingerprint(next));
    }
  });

  it("updates a shot while retaining its media, notes, speaker, identity and existing association order", () => {
    const { project } = setup();
    const shot = project.shots.find(item => item.id === ids.shot1)!;
    shot.scenes = [ids.scene]; shot.notes = "原对白"; shot.dialogueSpeakerId = ids.char1; shot.video = "/kept.mp4";
    const row = { ...newShot(project), id: shot.id, title: shot.title, characters: [...shot.characters ?? []], scenes: [...shot.scenes] };
    const next = applyCreationSkillProposal(project, parse(project, "shot-prompt", { shots: [row] }), creationSkillFingerprint(project));
    const after = next.shots.find(item => item.id === shot.id)!;
    expect(after).toMatchObject({ image: shot.image, video: "/kept.mp4", takeId: shot.takeId, notes: "原对白", dialogueSpeakerId: ids.char1 });
    expect(after.characters).toBe(shot.characters);
    expect(after.scenes).toBe(shot.scenes);
  });

  it("rejects invalid references, different target kinds, changed associations and duplicate shot names", () => {
    const { project } = setup();
    const row = newShot(project);
    const invalid = [
      { ...row, characters: [ids.scene] },
      { ...row, characters: ["unknown"] },
      { ...row, characters: [ids.char1, ids.char1] },
      { ...row, scenes: [] },
      { ...row, scenes: [""] },
      { ...row, id: ids.char1 },
      { ...row, id: ids.shot1, title: project.shots.find(item => item.id === ids.shot1)!.title, scenes: [ids.scene] },
      { ...row, title: project.shots[0].title },
    ];
    for (const shot of invalid) expect(() => parse(project, "shot-prompt", { shots: [shot] })).toThrow();
  });

  it("refuses direct text replacement on a structured continuity target", () => {
    const { project } = setup();
    // A sentinel is sufficient: this boundary rejects before any continuity fields are consumed.
    project.characters[0].filmContinuity = { kind: "character" } as Project["characters"][number]["filmContinuity"];
    expect(() => parse(project, "cast-sheet", { characters: [{ id: project.characters[0].id, title: project.characters[0].title, prompt: "不绕过连续性" }], scenes: [] })).toThrow("正式制作编辑器");
    project.shots[0].filmContinuity = { kind: "shot" } as Project["shots"][number]["filmContinuity"];
    expect(() => parse(project, "shot-prompt", { shots: [{ ...newShot(project), id: project.shots[0].id, title: project.shots[0].title }] })).toThrow("正式制作编辑器");
  });
});

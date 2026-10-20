import { describe, expect, it } from "vitest";
import { reorderShots, type Project, type Shot } from "@/lib/studio";
import { createEntityCommand, planCommands, planWarnings } from "./diff";
import { boardId, ids, posterElement, posterIds, snapshotFixture, withPoster } from "./fixtures";
import { snapshotToProject, type SyncIndex } from "./mapping";
import { readScriptContent } from "./script-content";

function setup() {
  const { project, index } = snapshotToProject(snapshotFixture());
  const clone = (p: Project): Project => structuredClone(p);
  return { prev: project, next: clone(project), index };
}

const types = (cmds: { type: string }[]) => cmds.map((c) => c.type);

describe("planCommands", () => {
  it("returns nothing when nothing changed", () => {
    const { prev, next, index } = setup();
    expect(planCommands(prev, next, index)).toEqual([]);
  });

  it("updates title and text of a card with its revision", () => {
    const { prev, next, index } = setup();
    next.characters[1].title = "  新邮差  ";
    next.characters[1].prompt = "蓝色制服";
    expect(planCommands(prev, next, index)).toEqual([
      { type: "entity.update", payload: { id: ids.char2, title: "新邮差", content: "蓝色制服" }, entityIds: [ids.char2], expected: { [ids.char2]: 2 }, refetchAfter: false },
    ]);
  });

  it("saves a conversation-only script change without rewriting the brief", () => {
    const { prev, next, index } = setup();
    next.script.messages = [{ role: "user", text: "先完善故事大纲" }, { role: "agent", text: "大纲已补齐。" }];
    const commands = planCommands(prev, next, index);
    expect(commands).toHaveLength(1);
    expect(commands[0]).toMatchObject({ type: "entity.update", payload: { id: ids.story }, expected: { [ids.story]: 2 } });
    expect(readScriptContent(commands[0].payload.content)).toEqual({ text: next.script.prompt, messages: next.script.messages });
  });

  it("saves creative mode and section changes without changing the script text", () => {
    const { prev, next, index } = setup();
    next.script.scriptStudio = { mode: "screenwriter", section: "outline", issues: ["主角的动机待补充"] };
    const commands = planCommands(prev, next, index);
    expect(commands).toHaveLength(1);
    expect(readScriptContent(commands[0].payload.content).scriptStudio).toEqual(next.script.scriptStudio);
  });

  it("keeps non-script cards' existing content contract", () => {
    const { prev, next, index } = setup();
    next.characters[0].messages = [{ role: "user", text: "人物补充" }];
    next.shots[0].messages = [{ role: "user", text: "分镜补充" }];
    expect(planCommands(prev, next, index)).toEqual([]);
    next.characters[0].prompt = "穿蓝色毛衣";
    expect(planCommands(prev, next, index)[0].payload.content).toBe("穿蓝色毛衣");
  });

  it("skips empty titles and truncates long ones", () => {
    const { prev, next, index } = setup();
    next.characters[0].title = "   ";
    expect(planCommands(prev, next, index)).toEqual([]);
    next.characters[0].title = "长".repeat(100);
    expect(planCommands(prev, next, index)[0].payload).toEqual({ id: ids.char1, title: "长".repeat(80) });
  });

  it("keeps a spoken line in notes when duration, number, or movement changes", () => {
    const base = snapshotFixture();
    const entity = base.entities.find((item) => item.id === ids.shot1);
    expect(entity).toBeDefined();
    entity!.properties = { ...entity!.properties, notes: "第二句台词" };
    const { project: prev, index } = snapshotToProject(base);
    const spoken = prev.shots.find((item) => item.id === ids.shot1);
    expect(spoken?.notes).toBe("第二句台词");
    expect(spoken?.prompt).toBe("老人拆信");

    const durationNext = structuredClone(prev);
    const durationShot = durationNext.shots.find((item) => item.id === ids.shot1)!;
    durationShot.duration = 8;
    durationShot.movement = "横移";
    const durationCmd = planCommands(prev, durationNext, index)[0];
    expect(durationCmd.payload).toEqual({ id: ids.shot1, properties: { shotNumber: 2, durationSeconds: 8, movement: "横移", notes: "第二句台词" } });
    expect(durationCmd.payload).not.toHaveProperty("content");

    const lineNext = structuredClone(prev);
    lineNext.shots.find((item) => item.id === ids.shot1)!.notes = "改过的一句";
    const lineCmd = planCommands(prev, lineNext, index)[0];
    expect(lineCmd.payload).toEqual({ id: ids.shot1, properties: { shotNumber: 2, durationSeconds: 6, movement: "推镜", notes: "改过的一句" } });
    expect(lineCmd.payload).not.toHaveProperty("content");
    expect(lineNext.shots.find((item) => item.id === ids.shot1)?.prompt).toBe("老人拆信");

    const orderNext = structuredClone(prev);
    orderNext.shots = [orderNext.shots[1], orderNext.shots[0], orderNext.shots[2]];
    expect(planCommands(prev, orderNext, index).map((command) => command.payload)).toEqual([
      { id: ids.shot1, properties: { shotNumber: 1, durationSeconds: 6, movement: "推镜", notes: "第二句台词" } },
      { id: ids.shot2, properties: { shotNumber: 2, durationSeconds: 4 } },
    ]);

    const snap = snapshotFixture();
    snap.entities.find((item) => item.id === ids.shot1)!.properties = durationCmd.payload.properties as Record<string, unknown>;
    const restored = snapshotToProject(snap).project.shots.find((item) => item.id === ids.shot1);
    expect(restored?.notes).toBe("第二句台词");
    expect(restored?.prompt).toBe("老人拆信");
    expect(restored?.duration).toBe(8);
    expect(restored?.movement).toBe("横移");
  });

  it("merges shot properties when duration or movement change", () => {
    const { prev, next, index } = setup();
    next.shots[1].duration = 8;
    next.shots[1].movement = "横移";
    expect(planCommands(prev, next, index)[0]).toEqual({
      type: "entity.update",
      payload: { id: ids.shot1, properties: { shotNumber: 2, durationSeconds: 8, movement: "横移" } },
      entityIds: [ids.shot1],
      expected: { [ids.shot1]: 4 },
      refetchAfter: false,
    });
  });

  it("batches moves into one board.move", () => {
    const { prev, next, index } = setup();
    next.characters[0].position = { x: 300, y: 40 };
    next.shots[0].position = { x: 500, y: 600 };
    expect(planCommands(prev, next, index)).toEqual([
      {
        type: "board.move",
        payload: { items: [{ id: boardId(ids.char1), x: 300, y: 40 }, { id: boardId(ids.shot2), x: 500, y: 600 }] },
        entityIds: [ids.char1, ids.shot2],
        expected: { [boardId(ids.char1)]: 1, [boardId(ids.shot2)]: 1 },
        refetchAfter: false,
      },
    ]);
  });

  it("creates new cards with position and shot number", () => {
    const { prev, next, index } = setup();
    const id = "99999999-9999-4999-8999-999999999999";
    next.shots.push({ id, title: "04 · 结尾", prompt: "落日", duration: 5, movement: "拉远", image: "", position: { x: 1, y: 2 }, characters: [], scenes: [] });
    expect(planCommands(prev, next, index)).toEqual([
      { type: "entity.create", payload: { id, type: "shot", title: "04 · 结尾", content: "落日", properties: { shotNumber: 4, durationSeconds: 5, movement: "拉远" }, x: 1, y: 2 }, entityIds: [id], expected: {}, refetchAfter: true },
    ]);
  });

  it("removes cards with results or links from the canvas only, after their relations", () => {
    const { prev, next, index } = setup();
    next.characters = next.characters.filter((c) => c.id !== ids.char1);
    next.shots = next.shots.map((s) => ({ ...s, characters: (s.characters ?? []).filter((c) => c !== ids.char1) }));
    next.shots = next.shots.filter((s) => s.id !== ids.shot1);
    const cmds = planCommands(prev, next, index);
    expect(types(cmds)).toEqual(["entity.update", "relation.delete", "board.item.delete", "board.item.delete"]);
    expect(cmds[1]).toMatchObject({ payload: { id: ids.rel }, expected: { [ids.rel]: 1 } });
    expect(cmds[2]).toMatchObject({ payload: { id: boardId(ids.char1) }, entityIds: [ids.char1], expected: { [boardId(ids.char1)]: 1 }, refetchAfter: true });
    expect(cmds[3]).toMatchObject({ payload: { id: boardId(ids.shot1) }, entityIds: [ids.shot1], expected: { [boardId(ids.shot1)]: 1 }, refetchAfter: true });
  });

  it("puts a kept object back on the canvas when its card is restored", () => {
    const base = snapshotFixture();
    base.boardItems = base.boardItems.filter((item) => item.entityId !== ids.shot1);
    base.relations = [];
    const { project: prev, index } = snapshotToProject(base);
    const next = structuredClone(prev);
    next.shots.splice(1, 0, { id: ids.shot1, title: "02 · 收信", prompt: "老人拆信", duration: 6, movement: "推镜", image: "", position: { x: 40, y: 50 }, characters: [ids.char1], scenes: [] });
    expect(planCommands(prev, next, index)).toEqual([
      { type: "board.item.create", payload: { entityId: ids.shot1, x: 40, y: 50 }, entityIds: [ids.shot1], expected: {}, refetchAfter: true },
      { type: "relation.create", payload: { sourceId: ids.char1, targetId: ids.shot1, type: "character_in_shot" }, entityIds: [ids.char1, ids.shot1], expected: {}, refetchAfter: true },
    ]);
  });

  it("leaves the text of a structured script alone and says so", () => {
    const base = snapshotFixture();
    base.scripts = [{ id: "99999999-9999-4999-8999-999999999991", entityId: ids.story }];
    const { project: prev, index } = snapshotToProject(base);
    const next = structuredClone(prev);
    next.script.prompt = "改了正文";
    next.script.title = "新标题";
    expect(planCommands(prev, next, index)).toEqual([
      { type: "entity.update", payload: { id: ids.story, title: "新标题" }, entityIds: [ids.story], expected: { [ids.story]: 2 }, refetchAfter: false },
    ]);
    expect(planWarnings(prev, next, index)).toEqual(["这个剧本已开启结构化稿，正文要在剧本编辑器里修改，这次的正文改动没有保存"]);
  });

  it("adds and removes links as relations", () => {
    const { prev, next, index } = setup();
    next.shots[0].scenes = [ids.scene];
    next.shots[1].characters = [];
    const cmds = planCommands(prev, next, index);
    expect(cmds).toEqual([
      { type: "relation.create", payload: { sourceId: ids.scene, targetId: ids.shot2, type: "location_in_shot" }, entityIds: [ids.scene, ids.shot2], expected: {}, refetchAfter: true },
      { type: "relation.delete", payload: { id: ids.rel }, entityIds: [], expected: { [ids.rel]: 1 }, refetchAfter: true },
    ]);
  });

  it("renumbers only the shots whose order changed", () => {
    const { prev, next, index } = setup();
    next.shots = [next.shots[1], next.shots[0], next.shots[2]];
    const cmds = planCommands(prev, next, index);
    expect(cmds.map((c) => c.payload)).toEqual([
      { id: ids.shot1, properties: { shotNumber: 1, durationSeconds: 6, movement: "推镜" } },
      { id: ids.shot2, properties: { shotNumber: 2, durationSeconds: 4 } },
    ]);
  });

  it("updates project name, favorite and mode tags in one command", () => {
    const { prev, next, index } = setup();
    next.title = "雾岛来信（终版）";
    next.favorite = false;
    next.kind = "video";
    expect(planCommands(prev, next, index)).toEqual([
      { type: "project.update", payload: { name: "雾岛来信（终版）", tags: ["客户A", "orafo:mode:video"] }, entityIds: [], expected: { [ids.project]: 9 }, refetchAfter: false },
    ]);
  });

  it("revises the brief for style, ratio and prompt", () => {
    const { prev, next, index } = setup();
    next.style = "电影写实";
    next.ratio = "16:9";
    next.prompt = "新的方向";
    expect(planCommands(prev, next, index)).toEqual([
      { type: "brief.revise", payload: { id: ids.brief, style: "电影写实", aspectRatio: "16:9", goal: "新的方向" }, entityIds: [], expected: { [ids.brief]: 3 }, refetchAfter: false },
    ]);
  });

  it("writes workbook notes, creating hidden notes when missing", () => {
    const { prev, next, index } = setup();
    next.workbook = { design: "封面留白更多", film: "节奏放慢", comic: "", method: "" };
    const cmds = planCommands(prev, next, index);
    expect(cmds[0]).toMatchObject({ type: "entity.create", refetchAfter: true, payload: { type: "note", title: "制作说明", content: "节奏放慢", properties: { tags: ["orafo:workbook:film"] }, x: -100000, y: -100000 } });
    expect(cmds[1]).toEqual({ type: "entity.update", payload: { id: ids.note, content: "封面留白更多" }, entityIds: [ids.note], expected: { [ids.note]: 1 }, refetchAfter: false });
  });

  it("stores the project typeface as a workbook note", () => {
    const { prev, next, index } = setup();
    next.workbook = { ...next.workbook!, typeface: "serif" };
    const cmds = planCommands(prev, next, index);
    expect(cmds).toHaveLength(1);
    expect(cmds[0]).toMatchObject({ type: "entity.create", refetchAfter: true, payload: { type: "note", title: "制作说明", content: "serif", properties: { tags: ["orafo:workbook:typeface"] }, x: -100000, y: -100000 } });
  });

  it("creates placeholder cards once the user edits them", () => {
    const base = snapshotFixture();
    const { project: prev, index } = snapshotToProject({ ...base, entities: [], boardItems: [], relations: [], takes: [], clips: [] });
    const next = structuredClone(prev);
    expect(planCommands(prev, next, index)).toEqual([]);
    next.script.prompt = "补一句故事";
    const cmds = planCommands(prev, next, index);
    expect(cmds).toHaveLength(1);
    expect(cmds[0]).toMatchObject({ type: "entity.create", payload: { id: prev.script.id, type: "text", title: prev.script.title, content: "补一句故事", properties: { tags: ["orafo:story"] } }, refetchAfter: true });
  });

  it("creates a virtual story when its first edit is a conversation or mode change", () => {
    const base = snapshotFixture();
    const { project: prev, index } = snapshotToProject({ ...base, entities: [], boardItems: [], relations: [], takes: [], clips: [] });
    const next = structuredClone(prev);
    next.script.messages = [{ role: "user", text: "从世界观开始" }];
    next.script.scriptStudio = { mode: "screenwriter", section: "world", issues: [] };
    const commands = planCommands(prev, next, index);
    expect(commands).toHaveLength(1);
    expect(commands[0]).toMatchObject({ type: "entity.create", payload: { id: prev.script.id, type: "text", properties: { tags: ["orafo:story"] } } });
    expect(readScriptContent(commands[0].payload.content)).toEqual({ text: next.script.prompt, messages: next.script.messages, scriptStudio: next.script.scriptStudio });
  });

  it("adopts a candidate with the revisions of the take and its card", () => {
    const { prev, next, index } = setup();
    next.shots[1] = { ...next.shots[1], takeId: ids.takeNew, image: `/api/v1/assets/${ids.assetNew}/file` };
    expect(planCommands(prev, next, index)).toEqual([
      { type: "take.select", payload: { id: ids.takeNew }, entityIds: [ids.shot1], expected: { [ids.takeNew]: 1, [ids.shot1]: 4 }, refetchAfter: true },
    ]);
  });

  it("clears an adoption with the revisions of the card and every adopted take", () => {
    const { prev, next, index } = setup();
    next.shots[1] = { ...next.shots[1], takeId: "", image: "" };
    const clear = { type: "take.clear", payload: { entityId: ids.shot1 }, entityIds: [ids.shot1], expected: { [ids.shot1]: 4, [ids.take]: 2 }, refetchAfter: true };
    expect(planCommands(prev, next, index)).toEqual([clear]);
    index.takes[ids.takeUpload].selected = true;
    expect(planCommands(prev, next, index)).toEqual([{ ...clear, expected: { ...clear.expected, [ids.takeUpload]: 1 } }]);
  });

  it("sends nothing for a candidate of another card or a clear with nothing adopted", () => {
    const { prev, next, index } = setup();
    next.shots[0].takeId = ids.takeNew;
    expect(planCommands(prev, next, index)).toEqual([]);
    prev.shots[0].takeId = ids.takeOld;
    next.shots[0].takeId = "";
    expect(planCommands(prev, next, index)).toEqual([]);
  });

  it("sends nothing when only the image changes", () => {
    const { prev, next, index } = setup();
    next.shots[0].image = "/images/city.jpg";
    next.shots[1].image = "";
    expect(planCommands(prev, next, index)).toEqual([]);
  });

  it("saves a card's text before adopting its candidate", () => {
    const { prev, next, index } = setup();
    next.shots[1] = { ...next.shots[1], prompt: "老人拆信，窗外下雨", takeId: ids.takeNew };
    expect(types(planCommands(prev, next, index))).toEqual(["entity.update", "take.select"]);
  });

  it("orders commands project, create, update, adoption, relations, moves, deletes", () => {
    const { prev, next, index } = setup();
    const id = "99999999-9999-4999-8999-999999999999";
    next.title = "改名";
    next.scenes.push({ id, title: "灯塔", prompt: "", image: "", position: { x: 0, y: 0 } });
    next.characters[1].prompt = "新";
    next.shots[1].takeId = ids.takeNew;
    next.shots[2].characters = [ids.char2];
    next.shots[0].position = { x: 9, y: 9 };
    next.scenes = next.scenes.filter((s) => s.id !== ids.scene);
    expect(types(planCommands(prev, next, index))).toEqual(["project.update", "entity.create", "entity.update", "take.select", "relation.create", "board.move", "entity.delete"]);
    expect(planWarnings(prev, next, index)).toEqual([]);
  });
});

describe("createEntityCommand", () => {
  it("builds the create command of a placeholder card and nothing for an unknown id", () => {
    const base = snapshotFixture();
    const { project } = snapshotToProject({ ...base, entities: [], boardItems: [], relations: [], takes: [], clips: [] });
    const shot = project.shots[0];
    expect(createEntityCommand(project, shot.id)).toEqual({
      type: "entity.create",
      payload: { id: shot.id, type: "shot", title: "01", content: "", properties: { shotNumber: 1, durationSeconds: 5, movement: "固定镜头" }, x: shot.position?.x, y: shot.position?.y },
      entityIds: [shot.id],
      expected: {},
      refetchAfter: true,
    });
    expect(createEntityCommand(project, project.script.id)?.payload).toMatchObject({ type: "text", content: "老人每天收到未来的信", properties: { tags: ["orafo:story"] } });
    expect(createEntityCommand(project, "missing")).toBeNull();
  });
});

describe("poster cards", () => {
  it("creates a poster as a design entity at its board position", () => {
    const { prev, next, index } = setup();
    const id = "99999999-9999-4999-8999-999999999998";
    const elements = [{ ...posterElement }];
    next.shots.push({ id, kind: "poster", title: "主图", prompt: "雨夜橱窗", duration: 4, movement: "固定镜头", image: "", position: { x: 120, y: 240 }, layout: { width: 1080, height: 1080, background: "#141414", elements }, characters: [], scenes: [] });
    expect(planCommands(prev, next, index)).toEqual([
      { type: "entity.create", payload: { id, type: "design", title: "主图", content: "雨夜橱窗", properties: { width: 1080, height: 1080, background: "#141414", elements }, x: 120, y: 240 }, entityIds: [id], expected: {}, refetchAfter: true },
    ]);
  });

  it("updates poster text or prompt with the entity revision and without shot fields", () => {
    const { project: prev, index } = snapshotToProject(withPoster());
    expect(planCommands(prev, structuredClone(prev), index)).toEqual([]);
    const next = structuredClone(prev);
    const card = next.shots.find((shot) => shot.id === posterIds.id);
    expect(card?.kind).toBe("poster");
    card!.layout!.elements[0].text = "新标题";
    const textUpdate = planCommands(prev, next, index);
    expect(textUpdate).toEqual([
      { type: "entity.update", payload: { id: posterIds.id, properties: { width: 1080, height: 1080, background: "#141414", elements: [{ ...posterElement, text: "新标题", textAlign: "center" }] } }, entityIds: [posterIds.id], expected: { [posterIds.id]: 5 }, refetchAfter: false },
    ]);
    expect(textUpdate[0].payload.properties).not.toHaveProperty("durationSeconds");
    expect(textUpdate[0].payload.properties).not.toHaveProperty("movement");

    const promptNext = structuredClone(prev);
    promptNext.shots.find((shot) => shot.id === posterIds.id)!.prompt = "改了画面";
    expect(planCommands(prev, promptNext, index)).toEqual([
      { type: "entity.update", payload: { id: posterIds.id, content: "改了画面" }, entityIds: [posterIds.id], expected: { [posterIds.id]: 5 }, refetchAfter: false },
    ]);
  });

  it("keeps an image layer url and brandRef when another layer's text changes", () => {
    const assetId = "77777777-7777-4777-8777-77777777777a";
    const brandRef = {
      kitId: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1",
      revisionId: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2",
      revisionHash: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
      variantId: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa3",
      sourceAssetId: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa4",
      assetId: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa5",
      sha256: "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
    };
    const image = { id: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", type: "image", x: 40, y: 48, width: 320, height: 320, opacity: 1, rotation: 0, assetId, url: `/api/v1/assets/${assetId}/file`, brandRef, textAlign: "left" };
    const base = withPoster();
    const entity = base.entities.find((item) => item.id === posterIds.id);
    entity!.properties = { ...(entity!.properties ?? {}), elements: [{ ...posterElement, textAlign: "center" }, image] };
    const { project: prev, index } = snapshotToProject(base);
    const next = structuredClone(prev);
    next.shots.find((shot) => shot.id === posterIds.id)!.layout!.elements[0].text = "新标题";
    const properties = planCommands(prev, next, index)[0].payload.properties as { elements: Record<string, unknown>[] };
    expect(properties.elements[0]).toEqual({ ...posterElement, text: "新标题", textAlign: "center" });
    expect(properties.elements[0]).not.toHaveProperty("url");
    expect(properties.elements[0]).not.toHaveProperty("brandRef");
    expect(properties.elements[1]).toEqual({ id: image.id, type: "image", x: 40, y: 48, width: 320, height: 320, opacity: 1, rotation: 0, assetId, url: image.url, brandRef });
    expect(properties.elements[1]).not.toHaveProperty("textAlign");
  });

  it("keeps shot numbering unchanged when a poster card is on the board", () => {
    const { project: prev, index } = snapshotToProject(withPoster());
    const next = structuredClone(prev);
    const poster = next.shots.find((shot) => shot.kind === "poster");
    const shots = next.shots.filter((shot) => shot.kind !== "poster");
    expect(poster).toBeDefined();
    next.shots = [shots[1], shots[0], shots[2], poster!];
    expect(planCommands(prev, next, index).map((command) => command.payload)).toEqual([
      { id: ids.shot1, properties: { shotNumber: 1, durationSeconds: 6, movement: "推镜" } },
      { id: ids.shot2, properties: { shotNumber: 2, durationSeconds: 4 } },
    ]);
  });
});

function filmShot(id: string, title: string, kind?: "poster"): Shot {
  return { id, title, prompt: title, duration: 4, movement: "固定镜头", image: "", characters: [], scenes: [], ...(kind ? { kind } : {}) };
}

describe("reorderShots", () => {
  it("keeps the original ids and renumbers shots by the new order", () => {
    const shotA = filmShot("A", "收信");
    const shotB = filmShot("B", "开场");
    const poster = filmShot("P", "主图", "poster");
    const swapped = reorderShots([shotA, shotB], "A", "B");
    expect(swapped.map((shot) => shot.id)).toEqual(["B", "A"]);
    expect(swapped[0]).toBe(shotB);
    expect(swapped[1]).toBe(shotA);
    expect(shotA.title).toBe("收信");
    expect(shotB.title).toBe("开场");

    const prev: Project = {
      id: "project",
      title: "短片",
      kind: "video",
      style: "电影写实",
      ratio: "16:9",
      prompt: "",
      cover: "",
      updatedAt: 0,
      favorite: false,
      script: { id: "script", title: "故事", prompt: "", image: "" },
      characters: [],
      scenes: [],
      shots: [shotA, shotB, poster],
    };
    const index: SyncIndex = {
      projectId: "project",
      branchId: "branch",
      kind: "narrative",
      projectRevision: 1,
      tags: [],
      briefId: "brief",
      briefRevision: 1,
      entities: {
        script: { revision: 1, type: "text", properties: {}, inUse: false, structured: false },
        A: { revision: 1, type: "shot", properties: { shotNumber: 1 }, inUse: false, structured: false },
        B: { revision: 1, type: "shot", properties: { shotNumber: 2 }, inUse: false, structured: false },
        P: { revision: 1, type: "design", properties: {}, inUse: false, structured: false },
      },
      hidden: {},
      relations: {},
      takes: {},
      workbook: {},
      virtual: {},
    };
    const next = structuredClone(prev);
    next.shots = reorderShots(next.shots, "A", "B");
    expect(next.shots.map((shot) => shot.id)).toEqual(["B", "A", "P"]);
    expect(next.shots.map((shot) => shot.title)).toEqual(["开场", "收信", "主图"]);

    const commands = planCommands(prev, next, index);
    expect(commands).toEqual([
      { type: "entity.update", payload: { id: "B", properties: { shotNumber: 1 } }, entityIds: ["B"], expected: { B: 1 }, refetchAfter: false },
      { type: "entity.update", payload: { id: "A", properties: { shotNumber: 2 } }, entityIds: ["A"], expected: { A: 1 }, refetchAfter: false },
    ]);
  });
});

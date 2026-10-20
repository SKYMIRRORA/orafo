import { describe, expect, it, vi } from "vitest";
import { createProject, type Project } from "@/lib/studio";
import { applyFilmPlanObjects, filmDialogueRefs, parseFilmPlan, type FilmPlan } from "./film";
import { planCommands } from "./diff";
import { boardId, ids, snapshotFixture } from "./fixtures";
import { snapshotToProject } from "./mapping";

function project30() {
  return createProject({ title: "点灯", prompt: "暴雨停电的老街，送货机器人带迷路女孩回家，女孩为它点亮一盏灯。无旁白，三句对白。", kind: "agent", style: "手绘动画", ratio: "16:9", duration: 30 });
}
function plan30(): FilmPlan {
  const lines = ["我找不到家了。", "跟着我。", "", "", "这次，我给你照亮。", ""];
  return {
    title: "点灯", synopsis: "送货机器人带女孩回家，女孩用门内的灯照亮机器人。",
    characters: [{ name: "机器人", prompt: "白色圆角机身，蓝色侧板，双圆眼，灰色背货箱。" }, { name: "女孩", prompt: "9岁，短黑发，黄色雨衣，黑色雨靴。" }],
    scenes: [{ name: "老街", prompt: "暴雨停电，街道由左向右通往家。" }, { name: "家门口", prompt: "门在画面右，红柄电池灯初始悬在门内且关闭。" }],
    shots: Array.from({ length: 6 }, (_, i) => ({ title: `S${i + 1}`, prompt: i === 2 ? "同侧跟拍，机器人在前女孩在后，由左向右走过水洼，无红灯。" : `第${i + 1}镜完整画面动作`, characters: ["机器人", "女孩"], scenes: [i < 3 ? "老街" : "家门口"], line: lines[i], speaker: i === 1 ? "机器人" : lines[i] ? "女孩" : "旁白", duration: 5 })),
  };
}

describe("film plan domain application", () => {
  it("materializes the 30s production plan into stable cards, shot relations and three plain spoken lines", () => {
    const source = project30();
    const before = JSON.stringify(source);
    const createId = vi.fn(() => "unexpected-new-id");
    const applied = applyFilmPlanObjects(source, plan30(), { createId });
    const project = applied.project;
    expect(applied.conflicts).toEqual([]);
    expect(applied.changed).toBe(true);
    expect(project.characters.map(c => c.title)).toEqual(["机器人", "女孩"]);
    expect(project.scenes.map(c => c.title)).toEqual(["老街", "家门口"]);
    expect(project.characters.map(c => c.id)).toEqual(source.characters.map(c => c.id));
    expect(project.scenes.map(c => c.id)).toEqual(source.scenes.map(c => c.id));
    expect(project.shots.map(s => s.id)).toEqual(source.shots.map(s => s.id));
    expect(project.shots.every(s => s.movement === "按描述")).toBe(true);
    expect(project.shots.every(s => s.characters?.join() === project.characters.map(c => c.id).join())).toBe(true);
    expect(project.shots.map(s => s.scenes)).toEqual([[project.scenes[0].id], [project.scenes[0].id], [project.scenes[0].id], [project.scenes[1].id], [project.scenes[1].id], [project.scenes[1].id]]);
    expect(applied.dialogueRefs).toEqual([
      { shotId: source.shots[0].id, speakerId: project.characters[1].id, text: "我找不到家了。" },
      { shotId: source.shots[1].id, speakerId: project.characters[0].id, text: "跟着我。" },
      { shotId: source.shots[4].id, speakerId: project.characters[1].id, text: "这次，我给你照亮。" },
    ]);
    expect(project.shots[2].notes).toBeUndefined();
    expect(project.script).toBe(source.script);
    expect(createId).not.toHaveBeenCalled();
    expect(JSON.stringify(source)).toBe(before);
    const again = applyFilmPlanObjects(project, plan30(), { createId });
    expect(again.changed).toBe(false);
    expect(again.project).toBe(project);
    expect(again.conflicts).toEqual([]);
    expect(again.dialogueRefs).toEqual(applied.dialogueRefs);
    const sameReceipt = applyFilmPlanObjects(project, plan30(), { source, createId });
    expect(sameReceipt.changed).toBe(false);
    expect(sameReceipt.project).toBe(project);
    expect(sameReceipt.conflicts).toEqual([]);
  });

  it("creates missing objects once and reuses already saved named objects without overwriting their descriptions", () => {
    const seed = project30();
    const source: Project = { ...seed, characters: [{ id: ids.char1, title: "机器人", prompt: "用户设定，机身有划痕", image: "/adopted-robot.png", takeId: ids.take }], scenes: [], shots: seed.shots.map(s => ({ ...s, characters: [], scenes: [] })) };
    let counter = 0;
    const createId = vi.fn(() => `new-${++counter}`);
    const applied = applyFilmPlanObjects(source, plan30(), { createId });
    expect(createId).toHaveBeenCalledTimes(3);
    expect(applied.project.characters[0]).toBe(source.characters[0]);
    expect(applied.project.characters[0].prompt).toBe("用户设定，机身有划痕");
    expect(applied.project.characters[0].takeId).toBe(ids.take);
    const again = applyFilmPlanObjects(applied.project, plan30(), { createId });
    expect(createId).toHaveBeenCalledTimes(3);
    expect(again.project).toBe(applied.project);
  });

  it("uses described motion only when writing a new prompt into an untouched seed movement", () => {
    const seed = project30();
    const source = { ...seed, shots: seed.shots.map((shot, i) => i === 1 ? { ...shot, movement: "" } : i === 2 ? { ...shot, movement: "跟拍" } : shot) };
    const live = { ...source, shots: source.shots.map((shot, i) => i === 3 ? { ...shot, movement: "摇镜头" } : i === 4 ? { ...shot, image: "/adopted.png", takeId: ids.take } : i === 5 ? { ...shot, video: "/adopted.mp4", takeId: ids.takeNew } : shot) };
    const applied = applyFilmPlanObjects(live, plan30(), { source });
    expect(applied.project.shots.map(shot => shot.movement)).toEqual(["按描述", "按描述", "跟拍", "摇镜头", source.shots[4].movement, source.shots[5].movement]);
    expect(applied.project.shots[4]).toBe(live.shots[4]);
    expect(applied.project.shots[5]).toBe(live.shots[5]);
    expect(applyFilmPlanObjects(applied.project, plan30(), { source }).project).toBe(applied.project);
    expect(source.shots[0].movement).toBe("缓慢推进");
  });

  it("does not reinterpret a motion setting when the existing prompt was already authored", () => {
    const source = project30();
    source.shots[0] = { ...source.shots[0], prompt: plan30().shots[0].prompt, movement: "固定镜头" };
    const applied = applyFilmPlanObjects(source, plan30());
    expect(applied.project.shots[0].movement).toBe("固定镜头");
  });

  it("binds delayed results to source shot IDs after reorder and preserves a concurrent edit", () => {
    const source = project30();
    const live: Project = { ...source, shots: [source.shots[2], { ...source.shots[1], prompt: "用户在等待时重写", notes: "保留这句" }, source.shots[0], ...source.shots.slice(3)] };
    const applied = applyFilmPlanObjects(live, plan30(), { source });
    expect(applied.project.shots[0]).toMatchObject({ id: source.shots[2].id, prompt: plan30().shots[2].prompt });
    expect(applied.project.shots[2]).toMatchObject({ id: source.shots[0].id, notes: "我找不到家了。" });
    expect(applied.project.shots[1]).toBe(live.shots[1]);
    expect(applied.conflicts).toContainEqual(expect.objectContaining({ targetId: source.shots[1].id, field: "prompt" }));
  });

  it("leaves adopted pictures/video, notes and user associations intact and rejects a replaced shot grid", () => {
    const source = project30();
    const live = { ...source, shots: source.shots.map((s, i) => i === 0 ? { ...s, image: "/first.png", takeId: ids.take, notes: "保留台词" } : i === 1 ? { ...s, video: "/video.mp4", takeId: ids.takeNew } : i === 2 ? { ...s, characters: [], notes: "我的新句" } : s) };
    const applied = applyFilmPlanObjects(live, plan30(), { source });
    expect(applied.project.shots[0]).toBe(live.shots[0]);
    expect(applied.project.shots[1]).toBe(live.shots[1]);
    expect(applied.project.shots[2].characters).toEqual([]);
    expect(applied.project.shots[2].notes).toBe("我的新句");
    const replaced = { ...source, shots: source.shots.map((s, i) => i === 2 ? { ...s, id: "replacement" } : s) };
    const denied = applyFilmPlanObjects(replaced, plan30(), { source });
    expect(denied.project).toBe(replaced);
    expect(denied.changed).toBe(false);
    expect(denied.conflicts[0].field).toBe("structure");
  });

  it("reports missing or ambiguous references rather than guessing multiple people/places from text", () => {
    const source = project30();
    const legacy = plan30();
    legacy.shots = legacy.shots.map(({ characters: _c, scenes: _s, ...row }) => row);
    const result = applyFilmPlanObjects(source, legacy);
    expect(result.conflicts.filter(c => c.field === "characters")).toHaveLength(6);
    expect(result.conflicts.filter(c => c.field === "scenes")).toHaveLength(6);
    expect(result.dialogueRefs).toEqual([]);
    const duplicate = { ...source, characters: [{ ...source.characters[0], title: "机器人" }, { ...source.characters[1], title: "机器人" }] };
    expect(applyFilmPlanObjects(duplicate, plan30()).conflicts).toContainEqual(expect.objectContaining({ field: "characters", reason: expect.stringContaining("多个同名") }));
  });

  it("accepts typed references only to declared subjects and requires the speaking character to be in that shot", () => {
    const valid = plan30();
    expect(parseFilmPlan(JSON.stringify(valid), { count: 6, seconds: 5 })).toEqual(valid);
    for (const patch of [{ characters: ["不存在"] }, { characters: ["机器人"] }, { scenes: ["不存在"] }, { characters: ["女孩", "女孩"] }]) {
      const invalid = { ...valid, shots: valid.shots.map((s, i) => i === 0 ? { ...s, ...patch } : s) };
      expect(() => parseFilmPlan(JSON.stringify(invalid), { count: 6, seconds: 5 })).toThrow();
    }
    expect(() => parseFilmPlan(JSON.stringify({ ...valid, characters: [valid.characters[0], valid.characters[0]] }), { count: 6, seconds: 5 })).toThrow();
  });

  it("persists speaker identity with notes and relation commands, preserving unrelated properties across reload", () => {
    const snapshot = snapshotFixture();
    snapshot.takes = [];
    snapshot.entities.find(e => e.id === ids.shot1)!.properties = { shotNumber: 2, durationSeconds: 6, movement: "推镜", custom: "保留", notes: "已有句" };
    const { project, index } = snapshotToProject(snapshot);
    const next = structuredClone(project);
    const shot = next.shots.find(s => s.id === ids.shot1)!;
    shot.notes = "跟着我。";
    shot.dialogueSpeakerId = ids.char1;
    const commands = planCommands(project, next, index);
    expect(commands).toHaveLength(1);
    expect(commands[0]).toMatchObject({ type: "entity.update", payload: { id: ids.shot1, properties: { custom: "保留", notes: "跟着我。", dialogueSpeakerId: ids.char1, movement: "推镜", durationSeconds: 6 } } });
    snapshot.entities.find(e => e.id === ids.shot1)!.properties = commands[0].payload.properties as Record<string, unknown>;
    const restored = snapshotToProject(snapshot);
    expect(filmDialogueRefs(restored.project)).toEqual([{ shotId: ids.shot1, speakerId: ids.char1, text: "跟着我。" }]);
    expect(planCommands(restored.project, structuredClone(restored.project), restored.index)).toEqual([]);
    const narration = structuredClone(restored.project);
    narration.shots.find(s => s.id === ids.shot1)!.dialogueSpeakerId = null;
    expect(planCommands(restored.project, narration, restored.index)[0].payload.properties).toMatchObject({ custom: "保留", dialogueSpeakerId: null });
  });

  it("plans real entity.create and relation.create for new characters and scenes without selecting any take", () => {
    const snapshot = snapshotFixture();
    const shotIds = Array.from({ length: 6 }, (_, i) => `a0000000-0000-4000-8000-${String(i + 1).padStart(12, "0")}`);
    snapshot.entities = [snapshot.entities.find(e => e.id === ids.story)!, ...shotIds.map((id, i) => ({ id, type: "shot", title: `S${i + 1}`, content: "", properties: { shotNumber: i + 1, durationSeconds: 5 }, revision: 1 }))];
    snapshot.boardItems = snapshot.entities.map(e => ({ id: boardId(e.id), entityId: e.id, x: 0, y: 0, revision: 1 }));
    snapshot.takes = []; snapshot.relations = []; snapshot.clips = [];
    const { project, index } = snapshotToProject(snapshot);
    const applied = applyFilmPlanObjects(project, plan30());
    const commands = planCommands(project, applied.project, index);
    expect(commands.filter(c => c.type === "entity.create")).toHaveLength(4);
    expect(commands.filter(c => c.type === "relation.create")).toHaveLength(18);
    expect(commands.filter(c => c.type === "entity.update")).toHaveLength(6);
    expect(commands.filter(c => c.type.startsWith("take.") || c.type.startsWith("clip."))).toEqual([]);
    expect(commands.find(c => c.type === "entity.update" && c.payload.id === shotIds[0])!.payload.properties).toMatchObject({ notes: "我找不到家了。", dialogueSpeakerId: applied.project.characters[1].id });
  });
});

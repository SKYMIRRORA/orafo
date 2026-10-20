import { describe, expect, it } from "vitest";
import { createProject } from "../studio";
import { applyFilmPlanObjects, filmPlanBibleIssues, filmPrompt, filmShotSpec, parseFilmPlan, type FilmPlan } from "./film";
import { filmPlanRanges, filmShotContinuityIssues, parseFilmContinuity, type FilmCharacterContinuity, type FilmSceneContinuity, type FilmShotContinuity } from "./film-continuity";
import { compileFilmImagePrompt, compileFilmStagePrompt } from "./film-prompt";
import { creationFilmPlan } from "../../../scripts/mock-creation-chain.mjs";

const style = "统一二维平涂、深色轮廓";
const character: FilmCharacterContinuity = { schemaVersion: 1, kind: "character", visualStyle: style, identity: "同一送货机器人", silhouette: "矮胖方盒", face: "单块方形黑窗", palette: "灰白黄", clothing: "背负固定货箱", distinctiveFeatures: ["短天线"] };
const scene: FilmSceneContinuity = { schemaVersion: 1, kind: "scene", visualStyle: style, layout: "门朝街，右柱挂灯", lighting: "阴雨冷光", landmarks: ["红色门框"], fixtures: [{ id: "lamp", description: "方形黄铜壁灯", placement: "右门柱上方", movable: false, initialState: "off", allowedStates: ["off", "on"] }] };
function shot(from = "off", to = "off"): FilmShotContinuity {
  const actors = [{ actorId: "机器人", position: "门左", pose: "手尚未碰灯", facing: "向右", heldFixtureIds: [] }];
  return { schemaVersion: 1, kind: "shot", visualStyle: style, sceneId: "门廊", startState: { actors, fixtures: [{ fixtureId: "lamp", state: from }] }, endState: { actors: structuredClone(actors), fixtures: [{ fixtureId: "lamp", state: to }] }, action: { actorId: "机器人", verb: "按下开关", target: { kind: "fixture", id: "lamp" }, hand: "left", phase: from === to ? "hold" : "complete" }, camera: { framing: "中景", movement: "缓慢横移" }, screenDirection: "由左向右", timeJump: false };
}
function plan(count = 6, total = count, seconds = 5): FilmPlan {
  return { schemaVersion: 2, title: "点灯", synopsis: "回家", visualStyle: style, outline: filmPlanRanges(total, seconds).map(({ start, count }) => ({ start, count, summary: "抵达门前" })), characters: [{ name: "机器人", prompt: "机器人摘要", filmContinuity: character }], scenes: [{ name: "门廊", prompt: "门廊摘要", filmContinuity: scene }], shots: Array.from({ length: count }, (_, index) => ({ title: `镜${index + 1}`, prompt: "她随后点亮灯（摘要不会作为首帧依据）", line: "", speaker: "机器人", duration: seconds, characters: ["机器人"], scenes: ["门廊"], filmContinuity: shot() })) };
}
const references = [{ entityId: "机器人", assetId: "a", takeId: "t", sha256: "1".repeat(64), title: "机器人" }, { entityId: "门廊", assetId: "b", takeId: "u", sha256: "2".repeat(64), title: "门廊" }];

describe("film continuity contracts and stage separation", () => {
  it("rejects unknown fields, undefined fixture states and fixed fixtures held by actors", () => {
    expect(() => parseFilmContinuity({ ...character, unknown: true })).toThrow();
    expect(() => parseFilmContinuity({ ...scene, fixtures: [{ ...scene.fixtures[0], initialState: "broken" }] })).toThrow();
    expect(() => parseFilmContinuity({ ...character, distinctiveFeatures: ["重复", "重复"] })).toThrow();
    expect(() => parseFilmContinuity({ ...scene, landmarks: ["重复", "重复"] })).toThrow();
    const held = shot(); held.startState.actors[0].heldFixtureIds = ["lamp"];
    expect(filmShotContinuityIssues(held, scene, ["机器人"])).toContain("固定陈设不能变成手持道具");
  });
  it("matches persistence strictness for optional null, fixture slugs, actor sets and hold equality", () => {
    const empty = shot(); expect(parseFilmContinuity(empty).kind).toBe("shot");
    for (const key of ["actorId", "target"]) { const value = structuredClone(empty) as unknown as { action: Record<string, unknown> }; value.action[key] = null; expect(() => parseFilmContinuity(value)).toThrow(); }
    expect(() => parseFilmContinuity({ ...empty, timeJumpReason: null })).toThrow();
    const held = structuredClone(empty); held.startState.actors[0].heldFixtureIds = ["Not a fixture slug"];
    expect(() => parseFilmContinuity(held)).toThrow();
    const different = structuredClone(empty); different.endState.actors[0].actorId = "另一人";
    expect(() => parseFilmContinuity(different)).toThrow();
    const movingHold = structuredClone(empty); movingHold.endState.actors[0].pose = "伸手";
    expect(() => parseFilmContinuity(movingHold)).toThrow();
  });
  it("requires initial state, legal actor-target-hand and cross-shot fixture continuity", () => {
    expect(filmShotContinuityIssues(shot("on", "on"), scene, ["机器人"])).toContain("场景首次出现的起态与初始陈设状态不一致");
    const current = shot();
    expect(filmShotContinuityIssues(current, scene, ["机器人"], { sceneId: "门廊", state: shot("off", "on").endState, afterShot: 4 })).toContain("上一镜终态与本镜起始陈设状态不连续");
    current.timeJump = true; current.timeJumpReason = "次日";
    expect(filmShotContinuityIssues(current, scene, ["机器人"], { sceneId: "门廊", state: shot("off", "on").endState, afterShot: 4 })).toEqual([]);
    const wrong = shot("off", "on"); wrong.action.target = { kind: "actor", id: "不存在" };
    expect(filmShotContinuityIssues(wrong, scene, ["机器人"]).length).toBeGreaterThan(0);
  });
  it("forbids hold-state changes and permits a distinct switch to control another fixture", () => {
    const held = shot(); held.endState = structuredClone(held.endState); held.endState.actors[0].pose = "手臂抬起";
    expect(filmShotContinuityIssues(held, scene, ["机器人"])).toContain("保持阶段的演员状态不能发生变化");
    const fixtures = { ...scene, fixtures: [...scene.fixtures, { id: "switch", description: "开关", placement: "门柱下方", movable: false, initialState: "idle", allowedStates: ["idle"] }] };
    const controlled = shot("off", "on"); controlled.startState.fixtures.push({ fixtureId: "switch", state: "idle" }); controlled.endState.fixtures.push({ fixtureId: "switch", state: "idle" }); controlled.action.target = { kind: "fixture", id: "switch" };
    expect(filmShotContinuityIssues(controlled, fixtures, ["机器人"])).toEqual([]);
    delete controlled.action.actorId;
    expect(filmShotContinuityIssues(controlled, fixtures, ["机器人"]).some(issue => issue.includes("动作主体"))).toBe(true);
  });
  it("generates a clean character material and an empty scene, never a paper design sheet", () => {
    const actor = compileFilmStagePrompt({ stage: "character-reference", continuity: character });
    expect(actor.diagnostics).toEqual([]); expect(actor.prompt).toContain("完整全身"); expect(actor.prompt).toContain("不画纸张"); expect(actor.prompt).toContain("面向镜头"); expect(actor.prompt).toContain("清晰展示脸部");
    const empty = compileFilmStagePrompt({ stage: "scene-reference", continuity: scene });
    expect(empty.prompt).toContain("无人环境"); expect(empty.prompt).toContain("方形黄铜壁灯：off"); expect(empty.prompt).toContain("固定安装不可手持"); expect(empty.prompt).not.toContain("lamp=");
    expect(empty.prompt).toMatch(/灯具发光仅遵从当前陈设状态/);
  });
  it("does not include end state, action or camera motion in a first-frame prompt or digest", () => {
    const start = shot("off", "on"), common = { actors: [{ id: "机器人", name: "机器人", design: character }], scene: { id: "门廊", name: "门廊", design: scene }, references };
    const first = compileFilmStagePrompt({ ...common, stage: "keyframe", continuity: start });
    expect(first.diagnostics).toEqual([]); expect(first.prompt).toContain("方形黄铜壁灯=off"); expect(first.prompt).not.toContain("方形黄铜壁灯=on"); expect(first.prompt).not.toContain("按下开关");
    const changed = structuredClone(start); changed.camera.movement = "很慢地横移"; changed.action.verb = "缓慢按开关"; changed.endState.fixtures[0].state = "off";
    const second = compileFilmStagePrompt({ ...common, stage: "keyframe", continuity: changed });
    expect(second.sourceDigest).toBe(first.sourceDigest); expect(second.prompt).toBe(first.prompt);
    const video = compileFilmStagePrompt({ ...common, stage: "video", continuity: start, duration: 5 });
    expect(video.prompt).toContain("lamp=off"); expect(video.prompt).toContain("lamp=on"); expect(video.prompt).toContain("按下开关");
    expect(first.prompt).toMatch(/场景参考的旧光照.*不得覆盖本镜状态/);
    const redesigned = structuredClone(common); redesigned.actors[0].design.face = "两个圆眼";
    expect(compileFilmStagePrompt({ ...redesigned, stage: "keyframe", continuity: start }).sourceDigest).not.toBe(first.sourceDigest);
  });
  it("projects only the current image state, never the fixture's future legal states or next action", () => {
    const next = "future_state_sentinel", design = structuredClone(scene); design.fixtures[0].allowedStates.push(next);
    const current = shot("off", "on"); current.action.verb = "future_action_sentinel"; current.endState.fixtures[0].state = next;
    const reference = compileFilmStagePrompt({ stage: "scene-reference", continuity: design });
    const keyframe = compileFilmStagePrompt({ stage: "keyframe", continuity: current, actors: [{ id: "机器人", name: "机器人", design: character }], scene: { id: "门廊", name: "门廊", design }, references });
    for (const compiled of [reference, keyframe]) { expect(compiled.diagnostics).toEqual([]); expect(compiled.prompt).not.toContain(next); expect(compiled.prompt).not.toContain("future_action_sentinel"); expect(compiled.prompt).not.toContain("allowedStates"); expect(compiled.sourceDigest).toContain('"projectionVersion":2'); }
    expect(keyframe.prompt).toContain("方形黄铜壁灯=off");
  });
  it("fails rather than truncating identity or faking missing references", () => {
    const result = compileFilmStagePrompt({ stage: "keyframe", continuity: shot(), actors: [], scene: { id: "门廊", name: "门廊", design: scene }, references: [] });
    expect(result.diagnostics.length).toBeGreaterThan(0);
    const verbose = { ...character, distinctiveFeatures: Array.from({ length: 4 }, (_, i) => "长".repeat(59) + i), identity: "长".repeat(180), face: "长".repeat(100), clothing: "长".repeat(100) };
    const long = compileFilmStagePrompt({ stage: "keyframe", continuity: shot(), actors: Array.from({ length: 4 }, (_, i) => ({ id: `${i}`, name: `${i}`, design: verbose })), scene: { id: "门廊", name: "门廊", design: scene }, references });
    expect(long.diagnostics.some(issue => issue.includes("1500"))).toBe(true);
  });
});

describe("real HTTP mock planner uses the same v2 contract", () => {
  it("validates its six-shot states and compiles every paid stage within real length limits", () => {
    const p = parseFilmPlan(JSON.stringify(creationFilmPlan()), { count: 6, seconds: 5 });
    expect(p.schemaVersion).toBe(2); expect(p.shots.filter(shot => shot.line)).toHaveLength(3);
    for (const card of p.characters) expect(compileFilmStagePrompt({ stage: "character-reference", continuity: card.filmContinuity! }).diagnostics).toEqual([]);
    for (const card of p.scenes) expect(compileFilmStagePrompt({ stage: "scene-reference", continuity: card.filmContinuity! }).diagnostics).toEqual([]);
    for (const shot of p.shots) {
      const actors = p.characters.filter(card => shot.characters!.includes(card.name)).map(card => ({ id: card.name, name: card.name, design: card.filmContinuity as FilmCharacterContinuity }));
      const scene = p.scenes.find(card => card.name === shot.filmContinuity!.sceneId)!;
      const refs = [...actors.map(actor => ({ entityId: actor.id, assetId: actor.id, title: actor.name })), { entityId: scene.name, assetId: scene.name, title: scene.name }];
      const input = { continuity: shot.filmContinuity!, actors, scene: { id: scene.name, name: scene.name, design: scene.filmContinuity as FilmSceneContinuity }, references: refs, duration: 5, ...(shot.filmContinuity!.startState.fixtures.some(fixture => fixture.state === "on") ? { previousState: { sceneId: scene.name, state: shot.filmContinuity!.startState, afterShot: 4 } } : {}) };
      expect(compileFilmStagePrompt({ ...input, stage: "keyframe" }).diagnostics).toEqual([]);
      expect(compileFilmStagePrompt({ ...input, stage: "video" }).diagnostics).toEqual([]);
    }
  });
  it("keeps the same frozen Bible over all ten six-shot ranges", () => {
    let bible: import("./film").FilmPlanBible | undefined, previousState: import("./film-continuity").FilmContinuityBoundary | undefined;
    for (const range of filmPlanRanges(60, 10)) {
      const parsed = parseFilmPlan(JSON.stringify(creationFilmPlan({ ...range })), { count: 6, seconds: 10 }, { ...range, bible, previousState });
      bible ??= { visualStyle: parsed.visualStyle!, characters: parsed.characters, scenes: parsed.scenes, outline: parsed.outline! };
      const last = parsed.shots.at(-1)!.filmContinuity!; previousState = { sceneId: last.sceneId, state: last.endState, afterShot: range.start + range.count - 1 };
    }
    expect(bible!.outline).toHaveLength(10);
  });
});

describe("typed plans and frozen long-work ranges", () => {
  it("refuses a paid continuation when saved Bible identity or design diverges", () => {
    const p = plan(), bible = { visualStyle: style, characters: p.characters, scenes: p.scenes, outline: p.outline! };
    const base = createProject({ title: "十分钟", prompt: "长片", kind: "agent", style, ratio: "16:9", duration: 600 });
    const saved = applyFilmPlanObjects(base, p, { shotIds: base.shots.slice(0, 6).map(shot => shot.id) }).project;
    expect(filmPlanBibleIssues(saved, bible)).toEqual([]);
    const renamed = structuredClone(saved); renamed.characters.find(card => card.title === "机器人")!.title = "新角色名";
    expect(filmPlanBibleIssues(renamed, bible).some(issue => issue.includes("改名"))).toBe(true);
    const changed = structuredClone(saved); (changed.characters.find(card => card.title === "机器人")!.filmContinuity as FilmCharacterContinuity).face = "双圆眼";
    expect(filmPlanBibleIssues(changed, bible).some(issue => issue.includes("设计已变化"))).toBe(true);
    const missing = structuredClone(saved); delete missing.scenes.find(card => card.title === "门廊")!.filmContinuity;
    expect(filmPlanBibleIssues(missing, bible).some(issue => issue.includes("缺少"))).toBe(true);
    saved.characters.push({ id: "unused", title: "未用占位人物", prompt: "", image: "" });
    expect(filmPlanBibleIssues(saved, bible)).toEqual([]);
  });
  it("parses v2 and binds symbolic names to saved UUIDs without rewriting the script", () => {
    const p = plan(), parsed = parseFilmPlan(JSON.stringify(p), { count: 6, seconds: 5 });
    const base = createProject({ title: "原稿", prompt: "一句话", kind: "agent", style, ratio: "16:9", duration: 30 });
    const applied = applyFilmPlanObjects(base, parsed);
    expect(applied.conflicts).toEqual([]); expect(applied.project.script).toEqual(base.script);
    const bound = applied.project.shots[0].filmContinuity!;
    expect(bound.kind).toBe("shot"); if (bound.kind !== "shot") throw Error("kind");
    expect(bound.sceneId).toBe(applied.project.scenes[0].id); expect(bound.startState.actors[0].actorId).toBe(applied.project.characters[0].id);
    const image = compileFilmImagePrompt(applied.project, applied.project.shots[0].id);
    expect(image?.diagnostics.some(issue => issue.includes("参考"))).toBe(true);
  });
  it("rejects continuity gaps, fixture pre-completion, duplicate cast and renamed frozen Bible", () => {
    const p = plan(); p.shots[0].filmContinuity = shot("on", "on"); expect(() => parseFilmPlan(JSON.stringify(p), { count: 6, seconds: 5 })).toThrow();
    const original = plan(6, 60, 10), bible = { visualStyle: style, characters: original.characters, scenes: original.scenes, outline: original.outline! };
    const range = { start: 6, count: 6, total: 60, seconds: 10, bible };
    const next = plan(6, 60, 10); next.characters[0].name = "另一个机器人";
    expect(() => parseFilmPlan(JSON.stringify(next), { count: 6, seconds: 10 }, range)).toThrow();
  });
  it("resumes an earlier scene from its latest state across intervening segments", () => {
    const p = parseFilmPlan(JSON.stringify(plan(6, 60, 10)), { count: 6, seconds: 10 }, { start: 0, count: 6, total: 60, seconds: 10 });
    p.scenes.push({ name: "老街", prompt: "街道", filmContinuity: parseFilmContinuity({ ...scene, fixtures: [] }, "scene") as FilmSceneContinuity });
    p.shots = p.shots.map(row => ({ ...row, filmContinuity: shot("on", "on") }));
    const bible = { visualStyle: style, characters: p.characters, scenes: p.scenes, outline: p.outline! };
    const porchState = { sceneId: "门廊", state: shot("off", "on").endState, afterShot: 6 };
    const streetState = { sceneId: "老街", state: { actors: porchState.state.actors, fixtures: [] }, afterShot: 18 };
    const range = { start: 18, count: 6, total: 60, seconds: 10, bible, previousState: streetState, previousStates: [streetState, porchState] };
    expect(parseFilmPlan(JSON.stringify(p), { count: 6, seconds: 10 }, range).shots).toHaveLength(6);
    expect(() => parseFilmPlan(JSON.stringify(p), { count: 6, seconds: 10 }, { ...range, previousStates: undefined })).toThrow();
    const reset = structuredClone(p); reset.shots[0].filmContinuity = shot("off", "off");
    expect(() => parseFilmPlan(JSON.stringify(reset), { count: 6, seconds: 10 }, range)).toThrow();
    expect(() => parseFilmPlan(JSON.stringify(p), { count: 6, seconds: 10 }, { ...range, previousStates: [porchState, porchState] })).toThrow();
  });
  it("applies only frozen IDs after display reordering and keeps 54 other shots unchanged", () => {
    const base = createProject({ title: "十分钟", prompt: "长片", kind: "agent", style, ratio: "16:9", duration: 600 });
    expect(filmShotSpec("story", 600)).toEqual({ count: 60, seconds: 10 });
    const ids = base.shots.slice(6, 12).map(shot => shot.id), current = { ...base, shots: [...base.shots].reverse() };
    const applied = applyFilmPlanObjects(current, plan(6, 60, 10), { source: base, shotIds: ids });
    expect(applied.project.shots.filter(shot => ids.includes(shot.id) && !!shot.prompt)).toHaveLength(6);
    expect(applied.project.shots.filter(shot => !ids.includes(shot.id))).toEqual(current.shots.filter(shot => !ids.includes(shot.id)));
    expect(filmPlanRanges(60, 10)).toHaveLength(10); expect(filmPrompt("story", 600, "长片", { start: 0, count: 6, total: 60, seconds: 10 })).toContain("本次仅第1至6镜");
  });
});

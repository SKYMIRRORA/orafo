import { describe, expect, it } from "vitest";
import { filmSceneControlIssues, filmShotContinuityIssues, parseFilmContinuity, type FilmSceneContinuity, type FilmShotContinuity } from "./film-continuity";
import { compileFilmStagePrompt } from "./film-prompt";
import { filmImageSemanticSource } from "./film-image-source";

const scene = (): FilmSceneContinuity => ({ schemaVersion: 1, kind: "scene", visualStyle: "墨线淡彩", layout: "门中向内敞开", lighting: "冷灰环境光", landmarks: ["两级台阶"], fixtures: [{ id: "lamp", description: "铜底玻璃壁灯", placement: "门上正中", movable: false, initialState: "off", allowedStates: ["off", "on"] }, { id: "switch", description: "米白小方按钮", placement: "门内右门框腰高", movable: false, initialState: "released", allowedStates: ["released", "pressed"], controlsFixtureId: "lamp" }] });
const shot = (): FilmShotContinuity => ({ schemaVersion: 1, kind: "shot", visualStyle: "墨线淡彩", sceneId: "porch", startState: { actors: [], fixtures: [{ fixtureId: "lamp", state: "off" }, { fixtureId: "switch", state: "released" }] }, endState: { actors: [], fixtures: [{ fixtureId: "lamp", state: "on" }, { fixtureId: "switch", state: "pressed" }] }, action: { actorId: "girl", target: { kind: "fixture", id: "switch" }, hand: "left", verb: "actual_press_sentinel", phase: "complete" }, camera: { framing: "中景", movement: "缓慢推进" }, screenDirection: "向右", timeJump: false });
const directedShot = () => { const current = shot(); current.startState.actors = [{ actorId: "girl", position: "门内开关旁", pose: "手未接触按钮", facing: "向右" }]; current.endState.actors = [{ actorId: "girl", position: "门内开关旁", pose: "手指压住按钮", facing: "向右" }]; return current; };

describe("explicit fixture control topology", () => {
  it("round-trips controller -> controlled and preserves omitted legacy fields", () => {
    expect(parseFilmContinuity(scene(), "scene")).toEqual(scene());
    const legacy = scene(); delete legacy.fixtures[1].controlsFixtureId;
    expect(parseFilmContinuity(legacy, "scene")).toEqual(legacy);
    expect(filmSceneControlIssues(scene())).toEqual([]);
  });
  it.each(["self", "missing", "null", "uppercase", "cycle2", "cycle3"])("rejects %s in the scene before generation", condition => {
    const design = scene();
    if (condition === "self") design.fixtures[1].controlsFixtureId = "switch";
    if (condition === "missing") design.fixtures[1].controlsFixtureId = "foreign_scene_lamp";
    if (condition === "null") (design.fixtures[1] as unknown as { controlsFixtureId: null }).controlsFixtureId = null;
    if (condition === "uppercase") design.fixtures[1].controlsFixtureId = "Lamp";
    if (condition === "cycle2") design.fixtures[0].controlsFixtureId = "switch";
    if (condition === "cycle3") { design.fixtures.push({ ...design.fixtures[0], id: "relay", controlsFixtureId: "switch" }); design.fixtures[0].controlsFixtureId = "relay"; }
    expect(() => parseFilmContinuity(design, "scene")).toThrow();
  });
  it("requires the actual direct controller as action target, rather than the lamp or an arbitrary target", () => {
    const current = directedShot();
    expect(filmShotContinuityIssues(current, scene(), ["girl"])).toEqual([]);
    current.action.target = { kind: "fixture", id: "lamp" };
    expect(filmShotContinuityIssues(current, scene(), ["girl"]).some(issue => issue.includes("直接控制器switch"))).toBe(true);
    current.timeJump = true; current.timeJumpReason = "次日另一时刻";
    expect(filmShotContinuityIssues(current, scene(), ["girl"])).toEqual([]);
  });
  it("does not treat an upstream controller as the direct controller of a transitive target", () => {
    const design = scene(), current = directedShot();
    design.fixtures[1].controlsFixtureId = "relay"; design.fixtures.push({ ...design.fixtures[1], id: "relay", controlsFixtureId: "lamp" });
    current.startState.fixtures.push({ fixtureId: "relay", state: "released" }); current.endState.fixtures.push({ fixtureId: "relay", state: "released" });
    expect(filmShotContinuityIssues(current, design, ["girl"]).some(issue => issue.includes("直接控制器relay"))).toBe(true);
  });
  it("image projection contains the static relation/current states; only video contains the action and resulting state", () => {
    const design = scene(), current = directedShot(), actors = [{ id: "girl", name: "女孩", design: { schemaVersion: 1 as const, kind: "character" as const, visualStyle: design.visualStyle, identity: "小女孩", silhouette: "小个子", face: "圆脸", palette: "红黄", clothing: "红裙黄靴", distinctiveFeatures: ["双短辫"] } }];
    const reference = compileFilmStagePrompt({ stage: "scene-reference", continuity: design });
    const common = { actors, scene: { id: "porch", name: "门廊", design }, references: [{ entityId: "girl", assetId: "a", title: "女孩" }, { entityId: "porch", assetId: "b", title: "门廊" }] };
    const frame = compileFilmStagePrompt({ ...common, stage: "keyframe", continuity: current });
    for (const compiled of [reference, frame]) { expect(compiled.diagnostics).toEqual([]); expect(compiled.prompt).toContain("米白小方按钮控制铜底玻璃壁灯"); expect(compiled.prompt).not.toContain("actual_press_sentinel"); expect(compiled.prompt).not.toContain("=on"); expect(compiled.prompt).not.toContain("pressed"); }
    const video = compileFilmStagePrompt({ ...common, stage: "video", continuity: current, duration: 5 });
    expect(video.diagnostics).toEqual([]); expect(video.prompt).toContain("操作目标为switch"); expect(video.prompt).toContain("控制lamp"); expect(video.prompt).toContain("从off到on");
    const changed = structuredClone(design); delete changed.fixtures[1].controlsFixtureId;
    expect(compileFilmStagePrompt({ stage: "scene-reference", continuity: changed }).sourceDigest).not.toBe(reference.sourceDigest);
    const source = { schemaVersion: 1, projectionVersion: 2, entityId: "porch", entityType: "location", title: "门廊", subjects: [], design };
    expect(filmImageSemanticSource(source)).not.toBe(filmImageSemanticSource({ ...source, design: changed }));
  });
});

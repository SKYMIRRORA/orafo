import { describe, expect, it } from "vitest";
import { createProject, duplicateProject, normalizeProject } from "../studio";
import { seedWithUuids } from "./store";
import { planCommands } from "./diff";
import { snapshotCandidates, snapshotToProject } from "./mapping";
import { ids, snapshotFixture } from "./fixtures";
import type { FilmCharacterContinuity, FilmSceneContinuity, FilmShotContinuity } from "./film-continuity";

const character: FilmCharacterContinuity = { schemaVersion: 1, kind: "character", visualStyle: "手绘", identity: "机器人", silhouette: "方箱", face: "单方窗", palette: "灰黄", clothing: "红标", distinctiveFeatures: ["天线"] };
const scene: FilmSceneContinuity = { schemaVersion: 1, kind: "scene", visualStyle: "手绘", layout: "门右灯左", lighting: "冷光", landmarks: [], fixtures: [{ id: "lamp", description: "圆壁灯", placement: "门左", movable: false, initialState: "off", allowedStates: ["off", "on"] }] };
function shot(actorId: string, sceneId: string): FilmShotContinuity { const state = { actors: [{ actorId, position: "门左", pose: "站立", facing: "门", heldFixtureIds: [] }], fixtures: [{ fixtureId: "lamp", state: "off" }] }; return { schemaVersion: 1, kind: "shot", visualStyle: "手绘", sceneId, startState: structuredClone(state), endState: structuredClone(state), action: { actorId, verb: "等待", target: { kind: "actor", id: actorId }, hand: "none", phase: "hold" }, camera: { framing: "中景", movement: "固定" }, screenDirection: "向右", timeJump: false }; }

describe("film continuity persistence", () => {
  it("remaps every typed entity reference and preserves fixture slugs for a600s seed", () => {
    const seed = createProject({ title: "十分钟", prompt: "回家", kind: "agent", style: "手绘", ratio: "16:9", duration: 600 });
    seed.characters[0].filmContinuity = character; seed.scenes[0].filmContinuity = scene; seed.shots[0].filmContinuity = shot(seed.characters[0].id, seed.scenes[0].id);
    const original = structuredClone(seed), mapped = seedWithUuids(seed);
    expect(mapped.shots).toHaveLength(60); expect(mapped.shots.reduce((sum, shot) => sum + shot.duration, 0)).toBe(600);
    const value = mapped.shots[0].filmContinuity as FilmShotContinuity;
    expect(value.sceneId).toBe(mapped.scenes[0].id);
    expect([value.startState.actors[0].actorId, value.endState.actors[0].actorId, value.action.actorId, value.action.target?.id]).toEqual(Array(4).fill(mapped.characters[0].id));
    expect(value.startState.fixtures[0].fixtureId).toBe("lamp"); expect(seed).toEqual(original);
    expect(seedWithUuids(mapped).shots[0].filmContinuity).toEqual(value);
    const copied = duplicateProject(mapped), copyValue = copied.shots[0].filmContinuity as FilmShotContinuity;
    expect(copyValue.sceneId).toBe(copied.scenes[0].id); expect(copyValue.startState.actors[0].actorId).toBe(copied.characters[0].id); expect(copyValue.action.target?.id).toBe(copied.characters[0].id); expect(copyValue.startState.fixtures[0].fixtureId).toBe("lamp");
    seed.shots[0].filmContinuity = { ...seed.shots[0].filmContinuity as FilmShotContinuity, sceneId: crypto.randomUUID() };
    expect(() => seedWithUuids(seed)).toThrow("不在本项目种子中");
  });
  it("roundtrips character/scene/shot through real entity properties and preserves other fields", () => {
    const snapshot = snapshotFixture();
    for (const [id, value] of [[ids.char1, character], [ids.scene, scene], [ids.shot1, shot(ids.char1, ids.scene)]] as const) { const entity = snapshot.entities.find(entity => entity.id === id)!; entity.properties = { ...entity.properties, filmContinuity: value, notes: "保留" }; }
    const { project, index } = snapshotToProject(snapshot), next = structuredClone(project);
    expect(normalizeProject(project).characters[0].filmContinuity).toEqual(character);
    next.characters[0].filmContinuity = { ...character, face: "单个横向方窗" };
    const commands = planCommands(project, next, index), update = commands.find(command => command.type === "entity.update" && command.payload.id === ids.char1)!;
    expect(update.payload.properties).toMatchObject({ notes: "保留", filmContinuity: { ...character, face: "单个横向方窗" } });
    expect(commands.some(command => command.type === "take.select" || command.type === "entity.delete")).toBe(false);
    delete next.characters[0].filmContinuity;
    expect(planCommands(project, next, index).find(command => command.payload.id === ids.char1)?.payload.properties).not.toHaveProperty("filmContinuity");
    const target = next.shots.find(shot => shot.id === ids.shot1)!; target.movement = "缓慢推进";
    expect(planCommands(project, next, index).find(command => command.type === "entity.update" && command.payload.id === ids.shot1)?.payload.properties).toMatchObject({ notes: "保留", filmContinuity: shot(ids.char1, ids.scene) });
  });
  it("compares canonical requestGoal while retaining full supplier prompt in provenance", () => {
    const snapshot = snapshotFixture(), take = snapshot.takes.find(take => take.id === ids.take)!;
    take.provenance = { ...take.provenance, requestGoal: "用户需求", prompt: "服务端规范编译全文" };
    expect(snapshotCandidates(snapshot)[ids.shot1].find(candidate => candidate.takeId === ids.take)?.prompt).toBe("用户需求");
    expect(take.provenance.prompt).toBe("服务端规范编译全文");
  });
});

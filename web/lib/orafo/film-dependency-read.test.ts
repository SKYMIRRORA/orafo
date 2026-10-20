import { describe, expect, it } from "vitest";
import type { FilmCharacterContinuity, FilmSceneContinuity, FilmShotContinuity } from "./film-continuity";
import { filmProductionItems, requireFilmBatchReady } from "./film-production";
import { ids, snapshotFixture } from "./fixtures";
import { assetUrl, snapshotCandidates, snapshotToProject } from "./mapping";
import { imageCandidateReadiness, imagePrompt, imagePromptReadiness } from "./runtime";

const mismatch = "场景陈设状态缺失或超出已定义状态";
const extra = (n: number) => `e0000000-0000-4000-8000-${String(n).padStart(12, "0")}`;

/** Saved typed facts and an adopted historical image; no mock provider or API. */
function fixture() {
  const snapshot = snapshotFixture();
  const retained = new Set<string>([ids.story, ids.char1, ids.scene, ids.shot1]);
  snapshot.entities = snapshot.entities.filter(entity => retained.has(entity.id));
  snapshot.boardItems = snapshot.boardItems.filter(item => retained.has(item.entityId));
  snapshot.takes = snapshot.takes.filter(take => take.id === ids.take);
  snapshot.assets = snapshot.assets.filter(asset => asset.id === ids.asset);
  snapshot.clips = [];
  snapshot.relations.push({ id: extra(1), sourceId: ids.scene, targetId: ids.shot1, type: "location_in_shot", revision: 1 });
  const style = "二维平涂";
  const actor: FilmCharacterContinuity = { schemaVersion: 1, kind: "character", visualStyle: style, identity: "同一老人", silhouette: "固定体型", face: "固定脸型", palette: "灰黄", clothing: "灰色毛衣", distinctiveFeatures: [] };
  const scene: FilmSceneContinuity = { schemaVersion: 1, kind: "scene", visualStyle: style, layout: "壁灯在门右侧", lighting: "冷灰环境光", landmarks: [], fixtures: [{ id: "lamp", description: "固定壁灯", placement: "门右柱", movable: false, initialState: "off", allowedStates: ["off", "on"] }] };
  const state = { actors: [{ actorId: ids.char1, position: "门前", pose: "站立", facing: "向右" }], fixtures: [{ fixtureId: "lamp", state: "off" }] };
  const shot: FilmShotContinuity = { schemaVersion: 1, kind: "shot", visualStyle: style, sceneId: ids.scene, startState: state, endState: structuredClone(state), action: { actorId: ids.char1, verb: "等待", hand: "none", phase: "hold" }, camera: { framing: "中景", movement: "固定" }, screenDirection: "向右", timeJump: true, timeJumpReason: "本镜为独立场景片段" };
  for (const [id, design] of [[ids.char1, actor], [ids.scene, scene], [ids.shot1, shot]] as const) {
    const entity = snapshot.entities.find(entity => entity.id === id)!;
    entity.properties = { ...entity.properties, filmContinuity: structuredClone(design), ...(id === ids.shot1 ? { durationSeconds: 5 } : {}) };
  }
  for (const [index, entityId] of [ids.char1, ids.scene].entries()) {
    const assetId = extra(index + 10), takeId = extra(index + 20);
    snapshot.assets.push(Object.assign({ id: assetId, mimeType: "image/png" }, { sha256: String(index + 1).repeat(64) }));
    snapshot.takes.push({ id: takeId, entityId, assetId, selected: true, revision: 1, createdAt: "2026-10-20T10:00:00Z" });
  }
  let project = snapshotToProject(snapshot).project;
  const originalPrompt = imagePrompt(project, ids.shot1);
  const take = snapshot.takes.find(take => take.id === ids.take)!;
  take.provenance = { ...take.provenance, prompt: originalPrompt, requestGoal: originalPrompt };
  project = snapshotToProject(snapshot).project;
  // This is a valid scene edit. The dependent shot is intentionally still old.
  const changedScene = snapshot.entities.find(entity => entity.id === ids.scene)!.properties!.filmContinuity as FilmSceneContinuity;
  changedScene.fixtures[0].allowedStates = ["powered_off", "powered_on"];
  changedScene.fixtures[0].initialState = "powered_off";
  project = snapshotToProject(snapshot).project;
  return { snapshot, project, take, originalPrompt, candidates: snapshotCandidates(snapshot) };
}

describe("reading saved media while typed Film dependencies are inconsistent", () => {
  it("reports the precise dependency diagnostic without making the strict generation entry usable", () => {
    const f = fixture(), before = JSON.stringify(f);
    const readiness = imagePromptReadiness(f.project, ids.shot1);
    expect(readiness).toMatchObject({ blocked: true, diagnostics: [mismatch] });
    expect(imageCandidateReadiness(f.project, ids.shot1, f.originalPrompt)).toEqual({ old: true, generationDiagnostics: [mismatch] });
    expect(() => imagePrompt(f.project, ids.shot1)).toThrow(mismatch);
    expect(JSON.stringify(f)).toBe(before);
  });

  it("keeps adopted URL and Take readable in both card and saved-snapshot projections", () => {
    const f = fixture(), before = JSON.stringify(f);
    for (const assets of [collectWorkspaceAssets(f.project, f.candidates), snapshotWorkspaceMedia(f.project, f.candidates, f.snapshot)]) {
      expect(assets.find(asset => asset.takeId === ids.take)).toMatchObject({ takeId: ids.take, assetId: ids.asset, cardId: ids.shot1, url: assetUrl(ids.asset), adopted: true, old: true, generationDiagnostics: [mismatch] });
    }
    expect(f.take.selected).toBe(true);
    expect(JSON.stringify(f)).toBe(before);
  });

  it("keeps snapshot-only historical Takes readable with the same blocking diagnostic", () => {
    const f = fixture(), before = JSON.stringify(f);
    const assets = snapshotWorkspaceMedia(f.project, {}, f.snapshot);
    expect(assets.find(asset => asset.takeId === ids.take)).toMatchObject({ takeId: ids.take, url: assetUrl(ids.asset), adopted: true, old: true, generationDiagnostics: [mismatch] });
    expect(JSON.stringify(f)).toBe(before);
  });

  it("preserves the diagnostic and blocks both keyframe and video production", () => {
    const f = fixture(), before = JSON.stringify(f);
    const items = filmProductionItems(f.project, f.snapshot, []).filter(item => item.id === ids.shot1);
    for (const kind of ["keyframe", "video"] as const) {
      const item = items.find(item => item.kind === kind)!;
      expect(item.generationBlocked).toBe(true);
      expect(item.continuityIssues).toContain(mismatch);
      expect(() => requireFilmBatchReady(kind, items)).toThrow(mismatch);
    }
    expect(items.find(item => item.kind === "keyframe")!.candidates.find(candidate => candidate.takeId === ids.take)).toMatchObject({ takeId: ids.take, url: assetUrl(ids.asset), selected: true, stale: true });
    expect(JSON.stringify(f)).toBe(before);
  });

  it("clears the dependency error only after the shot is explicitly repaired and still requires reference review", () => {
    const f = fixture();
    const savedShot = f.snapshot.entities.find(entity => entity.id === ids.shot1)!.properties!.filmContinuity as FilmShotContinuity;
    for (const state of [savedShot.startState, savedShot.endState]) state.fixtures[0].state = "powered_off";
    const repaired = snapshotToProject(f.snapshot).project;
    const before = JSON.stringify({ repaired, snapshot: f.snapshot, take: f.take });
    expect(imagePromptReadiness(repaired, ids.shot1)).toMatchObject({ blocked: false, diagnostics: [] });
    expect(() => imagePrompt(repaired, ids.shot1)).not.toThrow();
    expect(imageCandidateReadiness(repaired, ids.shot1, f.originalPrompt)).toEqual({ old: true });
    const items = filmProductionItems(repaired, f.snapshot, []).filter(item => item.id === ids.shot1);
    const keyframe = items.find(item => item.kind === "keyframe")!;
    expect(keyframe.continuityIssues).not.toContain(mismatch);
    expect(keyframe.generationBlocked).toBe(true);
    expect(keyframe.unapprovedReferences).toHaveLength(2);
    expect(keyframe.continuityIssues?.some(issue => issue.startsWith("参考图尚未通过视觉审阅："))).toBe(true);
    expect(() => requireFilmBatchReady("keyframe", items)).toThrow();
    expect(items.find(item => item.kind === "video")!.generationBlocked).toBe(true);
    expect(f.take.selected).toBe(true);
    expect(JSON.stringify({ repaired, snapshot: f.snapshot, take: f.take })).toBe(before);
  });
});

import { collectWorkspaceAssets, snapshotWorkspaceMedia } from "./workspace-assets";

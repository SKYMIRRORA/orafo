import { describe, expect, it } from "vitest";
import { filmBatchFingerprint, filmImageSourceFresh, filmProductionItems, filmProductionTargets, filmVideoPrompt, requireFilmBatchReady } from "./film-production";
import { ids, snapshotFixture } from "./fixtures";
import { snapshotToProject } from "./mapping";
import type { RunRow } from "./runtime";
import type { Snapshot } from "./types";
import type { ReferenceBindingRow } from "./workspace-anchors";
import { compileFilmImagePrompt, compileFilmProjectShot, filmRetainedPromptMatches } from "./film-prompt";
import type { FilmCharacterContinuity, FilmSceneContinuity, FilmShotContinuity } from "./film-continuity";
import { filmImageCanonicalSourceFresh, filmImageCurrentSource } from "./film-image-source";

const extra = (n: number) => `d0000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
function addImage(snapshot: Snapshot, entityId: string, n: number) {
  const assetId = extra(n), id = extra(n + 100);
  snapshot.assets.push({ id: assetId, mimeType: "image/png" });
  snapshot.takes.push({ id, entityId, assetId, selected: true, revision: 1, createdAt: "2026-10-18T07:00:00Z" });
  return id;
}
function setup() {
  const snapshot = snapshotFixture();
  for (const [i, id] of [ids.char1, ids.char2, ids.scene].entries()) addImage(snapshot, id, i + 1);
  const project = snapshotToProject(snapshot).project;
  project.shots.find(shot => shot.id === ids.shot3)!.characters = [ids.char1, ids.char2];
  project.shots.find(shot => shot.id === ids.shot3)!.scenes = [ids.scene];
  project.shots.find(shot => shot.id === ids.shot3)!.notes = "跟着我。";
  return { snapshot, project };
}
function run(id: string, targetId: string, state: string, modality = "image", branchId = ids.branch, projectId = ids.project): RunRow {
  return { id, state, modality, planRevision: 1, goal: "不可用于捏造产物", scope: { projectId, branchId, objectIds: [targetId] }, createdAt: "2026-10-18T07:00:00Z", updatedAt: "2026-10-18T07:00:00Z", result: { artifactRefs: [`take:${ids.take}`] } };
}
function designed() {
  const { snapshot, project } = setup(), style = "二维平涂";
  const actor: FilmCharacterContinuity = { schemaVersion: 1, kind: "character", visualStyle: style, identity: "同一人物", silhouette: "固定体型", face: "固定脸型", palette: "灰黄", clothing: "固定衣服", distinctiveFeatures: [] };
  const scene: FilmSceneContinuity = { schemaVersion: 1, kind: "scene", visualStyle: style, layout: "门在右", lighting: "冷灰环境光", landmarks: [], fixtures: [{ id: "lamp", description: "固定壁灯", placement: "右门柱", movable: false, initialState: "off", allowedStates: ["off", "on"] }] };
  for (const card of project.characters) card.filmContinuity = structuredClone(actor);
  project.scenes[0].filmContinuity = scene;
  const shot = project.shots.find(shot => shot.id === ids.shot3)!;
  const state = { actors: [ids.char1, ids.char2].map(actorId => ({ actorId, position: "门前", pose: "站立", facing: "向右" })), fixtures: [{ fixtureId: "lamp", state: "off" }] };
  shot.duration = 5; shot.filmContinuity = { schemaVersion: 1, kind: "shot", visualStyle: style, sceneId: ids.scene, startState: state, endState: structuredClone(state), action: { actorId: ids.char1, verb: "等待", hand: "none", phase: "hold" }, camera: { framing: "中景", movement: "缓慢横移" }, screenDirection: "向右", timeJump: false };
  for (const card of [...project.characters, ...project.scenes, shot]) {
    const entity = snapshot.entities.find(entity => entity.id === card.id)!;
    entity.properties = { ...entity.properties, filmContinuity: structuredClone(card.filmContinuity), ...(card.id === shot.id ? { durationSeconds: shot.duration } : {}) };
  }
  snapshot.relations.push(...[...shot.characters!.map(sourceId => ({ sourceId, type: "character_in_shot" })), ...shot.scenes!.map(sourceId => ({ sourceId, type: "location_in_shot" }))].map((relation, i) => ({ ...relation, id: extra(880 + i), targetId: shot.id, revision: 1 })));
  const refs = [ids.char1, ids.char2, ids.scene].map((entityId, index) => {
    const take = snapshot.takes.find(take => take.entityId === entityId && take.selected)!;
    const sha256 = String(index + 1).repeat(64); Object.assign(snapshot.assets.find(asset => asset.id === take.assetId)!, { sha256 });
    take.provenance = { requestGoal: compileFilmImagePrompt(project, entityId)!.prompt, prompt: "真实服务端独立投影", filmProjectionVersion: 2, filmStageSourceDigest: String(index + 4).repeat(64), sha256 };
    take.provenance.filmStageSource = filmImageCurrentSource(snapshot, entityId);
    const entity = snapshot.entities.find(entity => entity.id === entityId)!;
    entity.properties = { ...entity.properties, filmImageReviews: [{ schemaVersion: 1, takeId: take.id, assetId: take.assetId, sha256, sourceDigest: take.provenance.filmStageSourceDigest, decision: "approved", issues: [], reviewedAt: "2026-10-18T07:00:00Z" }] };
    return { entityId, assetId: take.assetId, takeId: take.id, sha256, title: [...project.characters, ...project.scenes].find(card => card.id === entityId)!.title };
  });
  const frameId = addImage(snapshot, ids.shot3, 80), frame = snapshot.takes.find(take => take.id === frameId)!;
  Object.assign(snapshot.assets.find(asset => asset.id === frame.assetId)!, { sha256: "a".repeat(64) });
  frame.provenance = { requestGoal: compileFilmImagePrompt(project, ids.shot3, refs)!.prompt, prompt: "真实服务端首帧投影", referenceAssetIds: refs.map(ref => ref.assetId), submittedReferences: refs.map(ref => ({ sha256: ref.sha256 })), filmProjectionVersion: 2, filmStageSourceDigest: "f".repeat(64), sha256: "a".repeat(64) };
  frame.provenance.filmStageSource = filmImageCurrentSource(snapshot, ids.shot3);
  const entity = snapshot.entities.find(entity => entity.id === ids.shot3)!;
  entity.properties = { ...entity.properties, filmImageReviews: [{ schemaVersion: 1, takeId: frame.id, assetId: frame.assetId, sha256: "a".repeat(64), sourceDigest: "f".repeat(64), decision: "approved", issues: [], reviewedAt: "2026-10-18T07:00:00Z" }] };
  return { snapshot, project, shot, frame, refs };
}

// A real fork re-IDs relation rows; their physical sort may reverse actors.
// The image is no longer selected after video adoption but its fixed binding
// and explicit visual review still refer to the original immutable pixels.
function reorderedForkVideo() {
  const fixture = designed(), { snapshot, project, shot, frame } = fixture;
  frame.selected = false;
  const binding: ReferenceBindingRow = { id: extra(1700), revision: 1, spec: { sourceEntityId: shot.id, targetEntityId: shot.id, role: "firstFrame", name: "原固定首帧", versionPolicy: "fixed", takeId: frame.id, sourceRevision: 1, polarity: "include", origin: "manual", status: "confirmed", explanation: "明确采用", priority: 50, range: { kind: "whole" } } };
  snapshot.assets.push({ id: extra(1701), mimeType: "video/mp4", durationMs: 5000 });
  const video = { id: extra(1702), entityId: shot.id, assetId: extra(1701), selected: true, revision: 1, createdAt: "2026-10-18T08:00:00Z", provenance: { requestGoal: compileFilmProjectShot(project, shot.id, "video").prompt, referenceInputs: [{ role: "firstFrame", versionPolicy: "fixed", sourceEntityId: shot.id, assetId: frame.assetId, takeId: frame.id, sha256: "a".repeat(64) }] } };
  snapshot.takes.push(video); snapshot.relations.reverse();
  const fork = { ...snapshot, referenceBindings: [binding] };
  return { ...fixture, snapshot: fork, project: snapshotToProject(fork).project, video };
}

describe("film production projection and batch guards", () => {
  it("retains reviewed fixed images and selected videos after relation-order changes without changing new request order or source data", () => {
    const { snapshot, project, frame, video, refs } = reorderedForkVideo(), before = JSON.stringify({ snapshot, project });
    const items = filmProductionItems(project, snapshot, []), key = items.find(item => item.id === ids.shot3 && item.kind === "keyframe")!, clip = items.find(item => item.id === ids.shot3 && item.kind === "video")!;
    expect(key.references.map(ref => ref.entityId)).toEqual([ids.char2, ids.char1, ids.scene]);
    expect(refs.map(ref => ref.entityId)).toEqual([ids.char1, ids.char2, ids.scene]);
    expect(key.adoptedTakeId).toBe(frame.id); expect(key.imageReview).toBe("approved");
    expect(key.candidates.find(take => take.takeId === frame.id)).toMatchObject({ selected: false, stale: false, imageSourceFresh: true });
    expect(clip).toMatchObject({ adoptedTakeId: video.id, generationBlocked: false, firstFrameImageReview: "approved" });
    expect(() => requireFilmBatchReady("video", [clip])).not.toThrow();
    expect(compileFilmImagePrompt(project, ids.shot3, key.references)!.prompt).toContain('图1为「邮差」');
    expect(JSON.stringify({ snapshot, project })).toBe(before);
    expect(filmImageSourceFresh(snapshot, frame)).toBe(true);
  });
  it.each(["bytes", "owner", "order", "missing", "duplicate", "submitted-missing", "submitted-extra", "proof", "digest", "relation", "review", "design"] as const)("keeps fork video blocked on retained reference %s drift", change => {
    const { snapshot, frame } = reorderedForkVideo();
    const submitted = frame.provenance!.submittedReferences as { sha256: string }[], idsInRequest = frame.provenance!.referenceAssetIds as string[];
    if (change === "bytes") submitted[0].sha256 = "0".repeat(64);
    if (change === "owner") {
      const a = snapshot.takes.find(take => take.entityId === ids.char1 && take.selected)!, b = snapshot.takes.find(take => take.entityId === ids.char2 && take.selected)!;
      [a.assetId, b.assetId] = [b.assetId, a.assetId];
    }
    if (change === "order") submitted.reverse();
    if (change === "missing") idsInRequest.pop();
    if (change === "duplicate") idsInRequest[1] = idsInRequest[0];
    if (change === "submitted-missing") submitted.pop();
    if (change === "submitted-extra") submitted.push({ ...submitted[0] });
    if (change === "proof") delete frame.provenance!.filmStageSource;
    if (change === "digest") delete frame.provenance!.filmStageSourceDigest;
    if (change === "relation") snapshot.relations = snapshot.relations.filter(relation => relation.sourceId !== ids.char1 || relation.targetId !== ids.shot3);
    if (change === "review") Object.assign((snapshot.entities.find(entity => entity.id === ids.shot3)!.properties!.filmImageReviews as Record<string, unknown>[])[0], { decision: "rejected", issues: ["明确撤回此图的视觉许可"] });
    if (change === "design") (snapshot.entities.find(entity => entity.id === ids.char1)!.properties!.filmContinuity as FilmCharacterContinuity).face = "真正的新脸";
    const items = filmProductionItems(snapshotToProject(snapshot).project, snapshot, []), key = items.find(item => item.id === ids.shot3 && item.kind === "keyframe")!, clip = items.find(item => item.id === ids.shot3 && item.kind === "video")!;
    if (change !== "review") expect(key.candidates.find(take => take.takeId === frame.id)?.stale).toBe(true);
    expect(() => requireFilmBatchReady("video", [clip])).toThrow();
  });
  it("allows identical reference pixels in a new asset only with the same actual subject owner", () => {
    const { snapshot, frame } = reorderedForkVideo(), old = snapshot.takes.find(take => take.entityId === ids.char1 && take.selected)!, asset = snapshot.assets.find(asset => asset.id === old.assetId)!;
    old.selected = false;
    const copy = { ...structuredClone(old), id: extra(1720), assetId: extra(1721), selected: true };
    snapshot.assets.push({ ...asset, id: copy.assetId }); snapshot.takes.push(copy);
    const entity = snapshot.entities.find(entity => entity.id === ids.char1)!;
    entity.properties!.filmImageReviews = (entity.properties!.filmImageReviews as Record<string, unknown>[]).map(review => ({ ...review, takeId: copy.id, assetId: copy.assetId }));
    expect(filmImageSourceFresh(snapshot, frame)).toBe(true);
    old.entityId = ids.char2;
    expect(filmImageSourceFresh(snapshot, frame)).toBe(false);
  });
  it("rejects ambiguous historical reference ownership even when canonical designs and identical pixel hashes still match", () => {
    const { snapshot, frame } = reorderedForkVideo();
    const selected = [ids.char1, ids.char2].map(id => snapshot.takes.find(take => take.entityId === id && take.selected)!);
    const secondAsset = snapshot.assets.find(asset => asset.id === selected[1].assetId)!;
    Object.assign(secondAsset, { sha256: "1".repeat(64) }); selected[1].provenance!.sha256 = "1".repeat(64);
    (snapshot.entities.find(entity => entity.id === ids.char2)!.properties!.filmImageReviews as Record<string, unknown>[])[0].sha256 = "1".repeat(64);
    (frame.provenance!.submittedReferences as { sha256: string }[])[1].sha256 = "1".repeat(64);
    for (const [index, previous] of selected.entries()) {
      previous.selected = false;
      const copy = { ...structuredClone(previous), id: extra(1750 + index), assetId: extra(1760 + index), selected: true };
      snapshot.assets.push({ ...snapshot.assets.find(asset => asset.id === previous.assetId)!, id: copy.assetId }); snapshot.takes.push(copy);
      const entity = snapshot.entities.find(entity => entity.id === previous.entityId)!;
      entity.properties!.filmImageReviews = (entity.properties!.filmImageReviews as Record<string, unknown>[]).map(review => ({ ...review, takeId: copy.id, assetId: copy.assetId }));
    }
    frame.provenance!.filmStageSource = filmImageCurrentSource(snapshot, ids.shot3);
    expect(filmImageCanonicalSourceFresh(snapshot, frame)).toBe(true);
    expect(filmImageSourceFresh(snapshot, frame)).toBe(true);
    snapshot.takes.push({ ...structuredClone(selected[0]), id: extra(1770), entityId: ids.char2 });
    expect(filmImageCanonicalSourceFresh(snapshot, frame)).toBe(true);
    expect(filmImageSourceFresh(snapshot, frame)).toBe(false);
  });
  it("compares complete identity blocks losslessly while keeping action, camera, bytes numbering and embedded newlines exact", () => {
    const { snapshot, project, frame, video } = reorderedForkVideo(), current = compileFilmProjectShot(project, ids.shot3, "video").prompt;
    expect(filmRetainedPromptMatches(project, ids.shot3, current, video.provenance.requestGoal)).toBe(true);
    for (const retained of [video.provenance.requestGoal + "额外动作", video.provenance.requestGoal.replace("缓慢横移", "快速推进"), video.provenance.requestGoal.replace("固定脸型", "全新脸型"), "" ]) expect(filmRetainedPromptMatches(project, ids.shot3, current, retained)).toBe(false);
    const actor = snapshot.entities.find(entity => entity.id === ids.char1)!.properties!.filmContinuity as FilmCharacterContinuity;
    actor.face += "\n有意保留的完整多行描述";
    expect(filmImageSourceFresh(snapshot, frame)).toBe(false);
  });
  it("lists only references used by actual typed-film shots while preserving unused project cards and snapshot data", () => {
    const { snapshot, project } = designed();
    const blankActor = { id: extra(1601), title: "未引用人物", prompt: "", image: "" };
    const blankScene = { id: extra(1602), title: "场地1", prompt: "", image: "" };
    const unusedDesignedActor = { ...structuredClone(project.characters[0]), id: extra(1603), title: "备用角色" };
    project.characters.push(blankActor, unusedDesignedActor);
    project.scenes.push(blankScene);
    const beforeProject = JSON.stringify(project), beforeSnapshot = JSON.stringify(snapshot);
    const references = filmProductionItems(project, snapshot, []).filter(item => item.kind === "reference");
    expect(references.map(item => item.id)).toEqual([ids.char1, ids.char2, ids.scene]);
    expect(references.some(item => item.id === blankScene.id || item.id === blankActor.id || item.id === unusedDesignedActor.id)).toBe(false);
    expect(JSON.stringify(project)).toBe(beforeProject);
    expect(JSON.stringify(snapshot)).toBe(beforeSnapshot);
  });
  it("keeps an actually referenced blank card visible and blocked instead of hiding an incomplete required source", () => {
    const { snapshot, project, shot } = designed();
    const blankScene = { id: extra(1604), title: "确实引用的空场地", prompt: "", image: "" };
    project.scenes.push(blankScene);
    shot.scenes!.push(blankScene.id);
    const references = filmProductionItems(project, snapshot, []).filter(item => item.kind === "reference");
    const required = references.find(item => item.id === blankScene.id);
    expect(required).toMatchObject({ generationBlocked: true });
    expect(() => requireFilmBatchReady("reference", references)).toThrow();
  });
  it("preserves every reference card in the legacy production path even when no shot currently uses it", () => {
    const { snapshot, project } = setup();
    project.characters.push({ id: extra(1605), title: "旧人物", prompt: "", image: "" });
    project.scenes.push({ id: extra(1606), title: "旧场地", prompt: "", image: "" });
    expect(filmProductionItems(project, snapshot, []).filter(item => item.kind === "reference").map(item => item.id)).toEqual([...project.characters, ...project.scenes].map(card => card.id));
  });
  it("admits a new review using saved canonical facts independently of the prior decision or Run history", () => {
    const { snapshot, frame } = designed();
    expect(filmImageSourceFresh(snapshot, frame)).toBe(true);
    const entity = snapshot.entities.find(entity => entity.id === frame.entityId)!;
    Object.assign((entity.properties!.filmImageReviews as Record<string, unknown>[])[0], { decision: "rejected", issues: ["当前画面未通过审阅"] });
    expect(filmImageSourceFresh(snapshot, frame)).toBe(true);
    const design = entity.properties!.filmContinuity as FilmShotContinuity;
    design.camera.movement = "只改运镜";
    expect(filmImageSourceFresh(snapshot, frame)).toBe(true);
    (snapshot.entities.find(entity => entity.id === ids.char1)!.properties!.filmContinuity as FilmCharacterContinuity).face = "新脸型";
    expect(filmImageSourceFresh(snapshot, frame)).toBe(false);
  });
  it("marks a future allowed-state or saved title change stale even when the image prompt stays identical", () => {
    const { snapshot, frame, project } = designed();
    const scene = snapshot.entities.find(entity => entity.id === ids.scene)!, design = scene.properties!.filmContinuity as FilmSceneContinuity;
    const original = filmBatchFingerprint(project, ids.branch, "keyframe", filmProductionItems(project, snapshot, []));
    design.fixtures[0].allowedStates.push("broken");
    expect(filmImageSourceFresh(snapshot, frame)).toBe(false);
    const changed = snapshotToProject(snapshot).project;
    expect(compileFilmImagePrompt(changed, ids.shot3)!.prompt).toBe(compileFilmImagePrompt(project, ids.shot3)!.prompt);
    expect(filmBatchFingerprint(changed, ids.branch, "keyframe", filmProductionItems(changed, snapshot, []))).not.toBe(original);
    design.fixtures[0].allowedStates.pop();
    expect(filmImageSourceFresh(snapshot, frame)).toBe(true);
    snapshot.entities.find(entity => entity.id === ids.shot3)!.title += "新名称";
    expect(filmImageSourceFresh(snapshot, frame)).toBe(false);
  });
  it("checks the selected reference source digest as well as its unchanged actual pixels", () => {
    const { snapshot, frame } = designed();
    const reference = snapshot.takes.find(take => take.entityId === ids.char1 && take.selected)!;
    reference.provenance!.filmStageSourceDigest = "9".repeat(64);
    expect(filmImageSourceFresh(snapshot, frame)).toBe(false);
  });
  it("keeps an archive-imported image fresh when only physical entity UUIDs change and old provenance remains intact", () => {
    const { snapshot, frame } = designed();
    const replacements = new Map(snapshot.entities.map((entity, index) => [entity.id, extra(1000 + index)]));
    const remap = (value: unknown, key = ""): unknown => {
      if (key === "provenance") return structuredClone(value);
      if (typeof value === "string") return replacements.get(value) ?? value;
      if (Array.isArray(value)) return value.map(item => remap(item));
      if (value && typeof value === "object") return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, remap(item, key)]));
      return value;
    };
    const imported = remap(snapshot) as Snapshot, retained = imported.takes.find(take => take.id === frame.id)!;
    expect(retained.entityId).not.toBe(frame.entityId);
    expect(retained.provenance!.filmStageSource).toEqual(frame.provenance!.filmStageSource);
    expect(filmImageSourceFresh(imported, retained)).toBe(true);
    delete retained.provenance!.filmStageSource;
    expect(filmImageSourceFresh(imported, retained)).toBe(false);
  });
  it("requires approved reference pixels before a keyframe and approved keyframe pixels before a video", () => {
    const { snapshot, project, frame } = designed();
    const reference = snapshot.entities.find(entity => entity.id === ids.char1)!, previous = reference.properties!.filmImageReviews;
    delete reference.properties!.filmImageReviews;
    const get = () => filmProductionItems(project, snapshot, []);
    let items = get();
    const ref = items.find(item => item.kind === "reference" && item.id === ids.char1)!;
    expect(ref.imageReview).toBe("pending"); expect(ref.adoptedTakeId).toBeDefined();
    const key = items.find(item => item.kind === "keyframe" && item.id === ids.shot3)!;
    expect(key.unapprovedReferences).toContain(project.characters[0].title);
    expect(() => requireFilmBatchReady("keyframe", [key])).toThrow("视觉审阅");
    expect(() => requireFilmBatchReady("video", items.filter(item => item.id === ids.shot3))).toThrow();
    reference.properties!.filmImageReviews = previous;
    const frameEntity = snapshot.entities.find(entity => entity.id === frame.entityId)!;
    delete frameEntity.properties!.filmImageReviews;
    items = get();
    expect(items.find(item => item.kind === "keyframe" && item.id === ids.shot3)?.imageReview).toBe("pending");
    const video = items.find(item => item.kind === "video" && item.id === ids.shot3)!;
    expect(video.firstFrameImageReview).toBe("pending"); expect(() => requireFilmBatchReady("video", [video])).toThrow("首帧");
  });
  it("offers a bounded replacement for rejected/stale candidates while leaving pending new candidates for review", () => {
    const { snapshot, project } = designed(), entity = snapshot.entities.find(entity => entity.id === ids.char1)!;
    const review = (entity.properties!.filmImageReviews as Record<string, unknown>[])[0];
    review.decision = "rejected"; review.issues = ["胸前多画了脸"];
    let items = filmProductionItems(project, snapshot, []);
    const rejected = items.find(item => item.id === ids.char1 && item.kind === "reference")!;
    expect(rejected.imageReview).toBe("rejected"); expect(rejected.imageReviewReason).toContain("胸前多画了脸");
    expect(filmProductionTargets(items, "reference", []).map(item => item.id)).toEqual([ids.char1]);
    const old = snapshot.takes.find(take => take.entityId === ids.char1 && take.selected)!;
    snapshot.takes.push({ ...structuredClone(old), id: extra(999), selected: false, createdAt: "2026-10-18T09:00:00Z" });
    items = filmProductionItems(project, snapshot, []);
    expect(filmProductionTargets(items, "reference", [])).toEqual([]);
    expect(filmProductionTargets(items, "reference", [ids.char1])).toHaveLength(1);
    const blocked = filmProductionItems(project, snapshot, [run(ids.runNew, ids.char1, "waiting_input")]);
    expect(filmProductionTargets(blocked, "reference", [])).toEqual([]);
    expect(() => requireFilmBatchReady("reference", filmProductionTargets(blocked, "reference", [ids.char1]))).toThrow("待核对");
  });
  it("invalidates quantity confirmation when a visual review is withdrawn without changing image bytes", () => {
    const { snapshot, project } = designed(), entity = snapshot.entities.find(entity => entity.id === ids.char1)!;
    const before = filmProductionItems(project, snapshot, []), keyBefore = before.filter(item => item.id === ids.shot3);
    const frozen = filmBatchFingerprint(project, ids.branch, "keyframe", keyBefore);
    const review = (entity.properties!.filmImageReviews as Record<string, unknown>[])[0];
    review.decision = "rejected"; review.issues = ["有多余人物"];
    const after = filmProductionItems(project, snapshot, []).filter(item => item.id === ids.shot3);
    expect(filmBatchFingerprint(project, ids.branch, "keyframe", after)).not.toBe(frozen);
    expect(() => requireFilmBatchReady("keyframe", after)).toThrow("视觉审阅");
  });
  it("does not automatically dispatch another batch for candidates that still need review", () => {
    const { snapshot, project } = setup(), items = filmProductionItems(project, snapshot, []);
    const pending = items.map(item => item.kind === "video" ? { ...item, candidates: [{ takeId: extra(600), entityId: item.id, assetId: extra(601), url: "", selected: false, createdAt: 1 }] } : item);
    expect(filmProductionTargets(pending, "video", [])).toEqual([]);
    expect(filmProductionTargets(pending, "video", [ids.shot3])).toHaveLength(1);
  });
  it("compares v2 keyframes against source bytes and design while retaining stale candidates", () => {
    const { snapshot, project, shot, frame } = designed();
    const get = () => filmProductionItems(project, snapshot, []).find(item => item.id === ids.shot3 && item.kind === "keyframe")!;
    expect(get().adoptedTakeId).toBe(frame.id);
    const initial = filmBatchFingerprint(project, ids.branch, "keyframe", [get()]);
    (shot.filmContinuity as FilmShotContinuity).camera.movement = "缓慢推进";
    expect(get().adoptedTakeId).toBe(frame.id); expect(get().candidates[0].stale).toBe(false);
    (project.characters[0].filmContinuity as FilmCharacterContinuity).face = "不同脸型";
    expect(get().adoptedTakeId).toBeUndefined(); expect(get().candidates[0]).toMatchObject({ takeId: frame.id, stale: true });
    expect(filmBatchFingerprint(project, ids.branch, "keyframe", [get()])).not.toBe(initial);
    expect(() => requireFilmBatchReady("video", filmProductionItems(project, snapshot, []).filter(item => item.id === ids.shot3))).toThrow("首帧");
  });
  it("requires an exact reviewed first-frame source for a v2 video, including archive-only provenance", () => {
    const { snapshot, project, shot, frame } = designed(); frame.selected = false;
    const binding: ReferenceBindingRow = { id: extra(700), revision: 1, spec: { sourceEntityId: shot.id, targetEntityId: shot.id, role: "firstFrame", name: "固定首帧", versionPolicy: "fixed", takeId: frame.id, sourceRevision: 1, polarity: "include", origin: "manual", status: "confirmed", explanation: "已核对", priority: 50, range: { kind: "whole" } } };
    const withFrame = { ...snapshot, referenceBindings: [binding] };
    snapshot.assets.push({ id: extra(701), mimeType: "video/mp4", durationMs: 5000 });
    const video = { id: extra(702), entityId: shot.id, assetId: extra(701), selected: true, revision: 1, createdAt: "2026-10-18T08:00:00Z", provenance: { requestGoal: compileFilmProjectShot(project, shot.id, "video").prompt, referenceInputs: [{ role: "firstFrame", versionPolicy: "fixed", sourceEntityId: shot.id, assetId: frame.assetId, takeId: frame.id, sha256: "a".repeat(64) }] } };
    snapshot.takes.push(video);
    const get = () => filmProductionItems(project, withFrame, []).find(item => item.id === shot.id && item.kind === "video")!;
    expect(get().adoptedTakeId).toBe(video.id);
    const before = filmBatchFingerprint(project, ids.branch, "video", [get()]);
    Object.assign(snapshot.assets.find(asset => asset.id === frame.assetId)!, { sha256: "b".repeat(64) });
    expect(get().adoptedTakeId).toBeUndefined(); expect(get().candidates[0].stale).toBe(true);
    expect(filmBatchFingerprint(project, ids.branch, "video", [get()])).not.toBe(before);
    Object.assign(snapshot.assets.find(asset => asset.id === frame.assetId)!, { sha256: "a".repeat(64) });
    (shot.filmContinuity as FilmShotContinuity).camera.movement = "缓慢推进";
    expect(get().candidates[0].stale).toBe(true);
    expect(filmProductionItems(project, withFrame, []).find(item => item.id === shot.id && item.kind === "keyframe")!.adoptedTakeId).toBe(frame.id);
    expect(() => requireFilmBatchReady("video", [get()])).not.toThrow();
  });
  it("uses the current shot action without adding a contradictory seed motion in automatic mode", () => {
    const prompt = filmVideoPrompt('二维手绘', { prompt: '机器人走慢一点，停一下回头等女孩，镜头缓慢同侧跟拍。', movement: '按描述' });
    expect(prompt).toContain('走慢一点，停一下回头等女孩');
    expect(prompt).not.toContain('固定镜头');
    expect(prompt).not.toContain('按描述');
    expect(filmVideoPrompt('二维手绘', { prompt: '女孩点灯', movement: '俯拍下降' })).toContain('镜头运动：俯拍下降');
  });
  it("keeps a direct third-shot request on that modality and never broadens a stale selection", () => {
    const { snapshot, project } = setup();
    const items = filmProductionItems(project, snapshot, []);
    for (const kind of ["video", "speech"] as const) {
      const targets = filmProductionTargets(items, kind, [ids.shot3]);
      expect(targets.map(item => [item.kind, item.id])).toEqual([[kind, ids.shot3]]);
      expect(filmProductionTargets(items, kind, [extra(999)])).toEqual([]);
    }
    const adopted = items.map(item => ({ ...item, adoptedTakeId: ids.take }));
    expect(filmProductionTargets(adopted, "video", [ids.shot3]).map(item => item.id)).toEqual([ids.shot3]);
    expect(filmProductionTargets(adopted, "video", [])).toEqual([]);
  });

  it("uses only real selected takes and files, not project preview URLs or succeeded Run text", () => {
    const { snapshot, project } = setup();
    project.shots.find(shot => shot.id === ids.shot3)!.image = "/fake-selected.png";
    project.shots.find(shot => shot.id === ids.shot3)!.takeId = ids.take;
    const before = JSON.stringify(snapshot);
    const items = filmProductionItems(project, snapshot, [run(ids.run, ids.shot3, "succeeded")]);
    const key = items.find(item => item.id === ids.shot3 && item.kind === "keyframe")!;
    expect(key.adoptedTakeId).toBeUndefined();
    expect(key.candidates).toEqual([]);
    expect(key.references.map(ref => ref.entityId)).toEqual([ids.char1, ids.char2, ids.scene]);
    expect(key.missingReferences).toEqual([]);
    expect(items.filter(item => item.id === ids.shot1 && item.kind === "keyframe")[0].adoptedTakeId).toBe(ids.take);
    expect(JSON.stringify(snapshot)).toBe(before);
    expect(() => filmProductionItems(project, { ...snapshot, project: { ...snapshot.project, id: extra(900) } }, [])).toThrow("项目已变化");
  });

  it("requires all actual references and refuses a fourth image without silently dropping it", () => {
    const { snapshot, project } = setup();
    let items = filmProductionItems(project, snapshot, []);
    const third = () => items.filter(item => item.id === ids.shot3);
    expect(() => requireFilmBatchReady("keyframe", third())).not.toThrow();
    snapshot.takes = snapshot.takes.filter(take => take.entityId !== ids.char2);
    items = filmProductionItems(project, snapshot, []);
    expect(third().find(item => item.kind === "keyframe")!.missingReferences).toEqual([project.characters[1].title]);
    expect(() => requireFilmBatchReady("keyframe", third())).toThrow("缺已采用参考");
    addImage(snapshot, ids.char2, 20);
    const fourthId = extra(901);
    project.scenes.push({ id: fourthId, title: "第二场景", prompt: "门内", image: "" });
    project.shots.find(shot => shot.id === ids.shot3)!.scenes!.push(fourthId);
    addImage(snapshot, fourthId, 21);
    items = filmProductionItems(project, snapshot, []);
    expect(third().find(item => item.kind === "keyframe")!.references).toHaveLength(4);
    expect(() => requireFilmBatchReady("keyframe", third())).toThrow("最多3张");
  });

  it("blocks an unknown original operation, while a selected single-shot scope excludes other shots", () => {
    const { snapshot, project } = setup();
    const items = filmProductionItems(project, snapshot, [run(ids.run, ids.shot1, "waiting_external"), run(ids.runNew, ids.shot3, "queued", "video")]);
    expect(() => requireFilmBatchReady("keyframe", items)).toThrow("待核对运行");
    const thirdOnly = items.filter(item => item.id === ids.shot3);
    expect(() => requireFilmBatchReady("keyframe", thirdOnly)).not.toThrow();
    expect(() => requireFilmBatchReady("video", thirdOnly)).toThrow("在途");
    expect(thirdOnly.every(item => item.id === ids.shot3)).toBe(true);
  });

  it("does not mix a run from another branch or project into this production scope", () => {
    const { snapshot, project } = setup();
    const items = filmProductionItems(project, snapshot, [run(ids.run, ids.shot3, "waiting_external", "image", extra(902)), run(ids.runNew, ids.shot3, "queued", "image", ids.branch, extra(903))]);
    const third = items.filter(item => item.id === ids.shot3);
    expect(third.find(item => item.kind === "keyframe")!.unknownRunId).toBeUndefined();
    expect(third.find(item => item.kind === "keyframe")!.activeRunId).toBeUndefined();
    expect(() => requireFilmBatchReady("keyframe", third)).not.toThrow();
  });

  it.each(["waiting_input", "waiting_approval", "paused", "waiting_external"])("blocks a second video dispatch while the original Run is %s", state => {
    const { snapshot, project } = setup();
    const items = filmProductionItems(project, snapshot, [run(ids.run, ids.shot3, state, "video")]);
    expect(items.find(item => item.id === ids.shot3 && item.kind === "video")?.unknownRunId).toBe(ids.run);
    expect(() => requireFilmBatchReady("video", items.filter(item => item.id === ids.shot3))).toThrow("待核对运行");
    expect(() => requireFilmBatchReady("video", items.filter(item => item.id !== ids.shot3))).not.toThrow();
  });

  it("does not report an unplaced audio take as a sound usage and keeps the visual selection separate", () => {
    const { snapshot, project } = setup();
    snapshot.assets.push({ id: extra(50), mimeType: "audio/mpeg", durationMs: 1300 });
    snapshot.takes.push({ id: extra(51), entityId: ids.shot3, assetId: extra(50), selected: true, revision: 1, createdAt: "2026-10-18T07:00:00Z" });
    let items = filmProductionItems(project, snapshot, []);
    const speech = () => items.find(item => item.id === ids.shot3 && item.kind === "speech")!;
    expect(speech().candidates).toHaveLength(1);
    expect(speech().adoptedTakeId).toBeUndefined();
    snapshot.tracks = [{ id: extra(52), kind: "audio", name: "声音" }];
    snapshot.clips = [...snapshot.clips ?? [], { id: extra(53), revision: 1, entityId: ids.shot3, trackId: extra(52), takeId: extra(51), startTick: 10000, durationTick: 1300 }];
    items = filmProductionItems(project, snapshot, []);
    expect(speech().adoptedTakeId).toBe(extra(51));
    expect(items.find(item => item.id === ids.shot1 && item.kind === "keyframe")!.adoptedTakeId).toBe(ids.take);
  });

  it("freezes only the selected batch facts and changes the fingerprint when its inputs change", () => {
    const { snapshot, project } = setup();
    const items = filmProductionItems(project, snapshot, []);
    const third = items.filter(item => item.id === ids.shot3);
    const fingerprint = filmBatchFingerprint(project, ids.branch, "keyframe", third);
    const other = structuredClone(project);
    other.shots.find(shot => shot.id === ids.shot1)!.prompt = "只改另一镜";
    expect(filmBatchFingerprint(other, ids.branch, "keyframe", third)).toBe(fingerprint);
    const changed = structuredClone(project);
    changed.shots.find(shot => shot.id === ids.shot3)!.prompt = "只改第三镜";
    expect(filmBatchFingerprint(changed, ids.branch, "keyframe", third)).not.toBe(fingerprint);
    expect(filmBatchFingerprint(project, extra(99), "keyframe", third)).not.toBe(fingerprint);
    const updatedRefs = third.map(item => item.kind === "keyframe" ? { ...item, references: item.references.map((ref, i) => i === 0 ? { ...ref, assetId: extra(98) } : ref) } : item);
    expect(filmBatchFingerprint(project, ids.branch, "keyframe", updatedRefs)).not.toBe(fingerprint);
  });

  it("invalidates video quantity review when the explicitly adopted first picture changes", () => {
    const { snapshot, project } = setup();
    const shot = project.shots.find(item => item.id === ids.shot3)!;
    shot.takeId = extra(70); shot.image = "/first-a.png";
    const items = filmProductionItems(project, snapshot, []).filter(item => item.id === ids.shot3);
    const before = filmBatchFingerprint(project, ids.branch, "video", items);
    const changed = structuredClone(project);
    changed.shots.find(item => item.id === ids.shot3)!.takeId = extra(71);
    changed.shots.find(item => item.id === ids.shot3)!.image = "/first-b.png";
    expect(filmBatchFingerprint(changed, ids.branch, "video", items)).not.toBe(before);
  });

  it("retains the uniquely confirmed fixed first frame after video adoption clears the image selection", () => {
    const { snapshot, project } = setup();
    const frameId = addImage(snapshot, ids.shot3, 75);
    snapshot.takes.find(take => take.id === frameId)!.selected = false;
    snapshot.assets.push({ id: extra(76), mimeType: "video/mp4", durationMs: 5000 });
    snapshot.takes.push({ id: extra(77), entityId: ids.shot3, assetId: extra(76), selected: true, revision: 1, createdAt: "2026-10-18T07:01:00Z" });
    const binding: ReferenceBindingRow = { id: extra(78), revision: 1, spec: { sourceEntityId: ids.shot3, targetEntityId: ids.shot3, role: "firstFrame", name: "明确固定的首帧", versionPolicy: "fixed", takeId: frameId, sourceRevision: 1, polarity: "include", origin: "manual", status: "confirmed", explanation: "本镜图片", priority: 50, range: { kind: "whole" } } };
    const withFrame = { ...snapshot, referenceBindings: [binding] };
    const key = () => filmProductionItems(project, withFrame, []).find(item => item.id === ids.shot3 && item.kind === "keyframe")!;
    expect(key().adoptedTakeId).toBe(frameId);
    expect(filmProductionItems(project, withFrame, []).find(item => item.id === ids.shot3 && item.kind === "video")?.adoptedTakeId).toBe(extra(77));
    withFrame.referenceBindings.push({ ...binding, id: extra(79) });
    expect(key().adoptedTakeId).toBeUndefined();
    withFrame.referenceBindings = [{ ...binding, spec: { ...binding.spec, status: "proposed" } }];
    expect(key().adoptedTakeId).toBeUndefined();
    expect(filmProductionItems(project, snapshot, []).find(item => item.id === ids.shot3 && item.kind === "keyframe")?.adoptedTakeId).toBeUndefined();
  });
});

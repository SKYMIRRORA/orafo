import { describe, expect, it } from "vitest";
import { ids, snapshotFixture } from "./fixtures";
import { admitsReferenceStagingRepair, admitsReferenceControlRepair, admitsReferenceChannelRepair, admitsReferenceRepair, decisionForImage, parseImageReviewDocument, type ReferenceChannelRepairItem, type ReferenceControlRepairItem, type ReferenceStagingRepairItem, type ReferenceRepairItem } from "../../../e2e/continuity-image-policy";

function fixture() {
  const snapshot = snapshotFixture(), take = snapshot.takes.find(take => take.id === ids.take)!;
  take.entityId = ids.char1; take.selected = false;
  Object.assign(snapshot.assets.find(asset => asset.id === take.assetId)!, { sha256: "a".repeat(64) });
  take.provenance = { sha256: "a".repeat(64), filmStageSourceDigest: "b".repeat(64), runId: ids.run };
  const decision = { entityId: take.entityId, takeId: take.id, assetId: take.assetId, sha256: "a".repeat(64), sourceDigest: "b".repeat(64), decision: "rejected" as const, issues: ["灯提前点亮"], reviewedAt: "2026-10-18T10:00:00Z" };
  snapshot.entities.find(entity => entity.id === ids.char1)!.properties = { filmImageReviews: [{ schemaVersion: 1, ...decision, entityId: undefined }] };
  const item: ReferenceRepairItem = { originalRunId: ids.run, takeId: take.id, assetId: take.assetId, sha256: decision.sha256, sourceDigest: decision.sourceDigest, originalProjectionVersion: 1, newGoalSHA256: "c".repeat(64) };
  const prior = [{ id: ids.run, phase: "reference", modality: "image", state: "succeeded", targetId: ids.char1, projectId: ids.project, branchId: ids.branch }];
  const document = { schemaVersion: 1, projectId: ids.project, branchId: ids.branch, decisions: [decision] };
  return { snapshot, take, item, prior, document, decision };
}
describe("bounded image review and one-time v1-to-v2 acceptance repair", () => {
  it("accepts the task owner's exact rejected asset and one new frozen Goal", () => {
    const { snapshot, take, document, item, prior } = fixture();
    expect(decisionForImage(parseImageReviewDocument(document, ids.project, ids.branch), snapshot, take)?.decision).toBe("rejected");
    expect(admitsReferenceRepair(item, ids.char1, item.newGoalSHA256, prior, snapshot)).toBe(true);
    item.newRunId = ids.runNew;
    expect(admitsReferenceRepair(item, ids.char1, item.newGoalSHA256, prior, snapshot)).toBe(false);
  });
  it.each(["selected", "not-rejected", "version2", "wrong-goal", "unknown", "duplicate", "wrong-project", "wrong-branch", "wrong-hash"])("does not authorize a new paid reference for %s", condition => {
    const { snapshot, take, item, prior } = fixture();
    if (condition === "selected") take.selected = true;
    if (condition === "not-rejected") snapshot.entities.find(entity => entity.id === ids.char1)!.properties!.filmImageReviews = [];
    if (condition === "version2") take.provenance!.filmProjectionVersion = 2;
    if (condition === "wrong-goal") item.newGoalSHA256 = "d".repeat(64);
    if (condition === "unknown") prior[0].state = "unknown";
    if (condition === "duplicate") prior.push({ ...prior[0], id: ids.runNew });
    if (condition === "wrong-project") prior[0].projectId = ids.char2;
    if (condition === "wrong-branch") prior[0].branchId = ids.char2;
    if (condition === "wrong-hash") item.sha256 = "d".repeat(64);
    expect(admitsReferenceRepair(item, ids.char1, "c".repeat(64), prior, snapshot)).toBe(false);
  });
  it("cannot manufacture an approval, reuse another file's decision or approve legacy projection", () => {
    const { snapshot, take, document, decision } = fixture();
    expect(parseImageReviewDocument({ ...document, decisions: [] }, ids.project, ids.branch).decisions).toEqual([]);
    expect(() => parseImageReviewDocument({ ...document, branchId: ids.char2 }, ids.project, ids.branch)).toThrow();
    expect(() => parseImageReviewDocument({ ...document, decisions: [decision, decision] }, ids.project, ids.branch)).toThrow();
    const parsed = parseImageReviewDocument({ ...document, decisions: [{ ...decision, decision: "approved", issues: [] }] }, ids.project, ids.branch);
    expect(() => decisionForImage(parsed, snapshot, take)).toThrow();
    take.provenance!.filmProjectionVersion = 2;
    expect(decisionForImage(parsed, snapshot, take)?.decision).toBe("approved");
    parsed.decisions[0].sha256 = "d".repeat(64);
    expect(() => decisionForImage(parsed, snapshot, take)).toThrow();
  });
});

describe("one explicit new Seedream reference after a v2 visual rejection", () => {
  function channelFixture() {
    const f = fixture(); f.take.provenance!.filmProjectionVersion = 2;
    const prior = [{ ...f.prior[0], id: ids.runNew }, ...f.prior];
    const item: ReferenceChannelRepairItem = { ...f.item, originalProjectionVersion: 2, imageCapabilityId: "image.multireference", issues: [...f.decision.issues] };
    return { ...f, item, prior };
  }
  it("permits exactly one new explicitly selected model and retains the same canonical Goal", () => {
    const f = channelFixture();
    expect(admitsReferenceChannelRepair(f.item, ids.char1, f.item.newGoalSHA256, "image.multireference", f.prior, f.snapshot)).toBe(true);
    f.item.newRunId = ids.char2;
    expect(admitsReferenceChannelRepair(f.item, ids.char1, f.item.newGoalSHA256, "image.multireference", f.prior, f.snapshot)).toBe(false);
  });
  it.each(["ordinary-route", "missing-route", "approved", "selected", "unknown", "extra-prior", "old-version", "different-reason", "different-goal", "different-source"])("does not admit %s as a repair", condition => {
    const f = channelFixture(); let route: unknown = "image.multireference";
    if (condition === "ordinary-route") route = "image.generate";
    if (condition === "missing-route") route = undefined;
    if (condition === "approved") (f.snapshot.entities.find(entity => entity.id === ids.char1)!.properties!.filmImageReviews as { decision: string }[])[0].decision = "approved";
    if (condition === "selected") f.take.selected = true;
    if (condition === "unknown") f.prior[0].state = "unknown";
    if (condition === "extra-prior") f.prior.push({ ...f.prior[0], id: ids.char2 });
    if (condition === "old-version") f.take.provenance!.filmProjectionVersion = 1;
    if (condition === "different-reason") f.item.issues = ["invented retry reason"];
    if (condition === "different-goal") f.item.newGoalSHA256 = "d".repeat(64);
    if (condition === "different-source") f.take.provenance!.filmStageSourceDigest = "d".repeat(64);
    expect(admitsReferenceChannelRepair(f.item, ids.char1, "c".repeat(64), route, f.prior, f.snapshot)).toBe(false);
  });
});

describe("one scene candidate after an explicit saved controller topology change", () => {
  function controlFixture() {
    const f = fixture(); f.take.provenance!.filmProjectionVersion = 2; f.take.provenance!.imageCapabilityId = "image.multireference";
    const entity = f.snapshot.entities.find(entity => entity.id === ids.char1)!; entity.type = "location";
    entity.properties!.filmContinuity = { schemaVersion: 1, kind: "scene", visualStyle: "手绘", layout: "门中", lighting: "冷灰光", landmarks: [], fixtures: [{ id: "lamp", description: "灯", placement: "檐中", movable: false, initialState: "off", allowedStates: ["off", "on"] }, { id: "switch", description: "按钮", placement: "门内右框", movable: false, initialState: "released", allowedStates: ["released"], controlsFixtureId: "lamp" }] };
    const prior = [{ ...f.prior[0], id: ids.char2 }, { ...f.prior[0], id: ids.runNew }, ...f.prior];
    const item: ReferenceControlRepairItem = { ...f.item, originalProjectionVersion: 2, imageCapabilityId: "image.multireference", newSceneSourceSHA256: "e".repeat(64), issues: [...f.decision.issues] };
    return { ...f, item, prior, entity };
  }
  it("admits one new scene identity with the frozen new full source and old refusal evidence", () => {
    const f = controlFixture();
    expect(admitsReferenceControlRepair(f.item, ids.char1, f.item.newGoalSHA256, f.item.newSceneSourceSHA256, "image.multireference", f.prior, f.snapshot)).toBe(true);
    f.item.newRunId = ids.scene;
    expect(admitsReferenceControlRepair(f.item, ids.char1, f.item.newGoalSHA256, f.item.newSceneSourceSHA256, "image.multireference", f.prior, f.snapshot)).toBe(false);
  });
  it.each(["source-drift", "no-controls", "not-scene", "not-seedream-prior", "too-few-originals", "too-many-originals", "unknown-prior"])("refuses %s without a new paid identity", condition => {
    const f = controlFixture(); let source = f.item.newSceneSourceSHA256;
    if (condition === "source-drift") source = "f".repeat(64);
    if (condition === "no-controls") (f.entity.properties!.filmContinuity as { fixtures: { controlsFixtureId?: string }[] }).fixtures.forEach(fixture => { delete fixture.controlsFixtureId; });
    if (condition === "not-scene") f.entity.type = "character";
    if (condition === "not-seedream-prior") delete f.take.provenance!.imageCapabilityId;
    if (condition === "too-few-originals") f.prior.shift();
    if (condition === "too-many-originals") f.prior.unshift({ ...f.prior[0], id: ids.scene });
    if (condition === "unknown-prior") f.prior[0].state = "unknown";
    expect(admitsReferenceControlRepair(f.item, ids.char1, f.item.newGoalSHA256, source, "image.multireference", f.prior, f.snapshot)).toBe(false);
  });
  function stagingFixture() {
    const f = controlFixture(); f.prior.unshift({ ...f.prior[0], id: ids.assetRef });
    const shot = { id: ids.shot1, goalSHA256: "f".repeat(64), sourceSHA256: "1".repeat(64) };
    const target = f.snapshot.entities.find(entity => entity.id === ids.shot1)!; target.properties = { ...target.properties, filmContinuity: { kind: "shot", sceneId: ids.char1 } };
    const item: ReferenceStagingRepairItem = { ...f.item, shotId: shot.id, newShotGoalSHA256: shot.goalSHA256, newShotSourceSHA256: shot.sourceSHA256 };
    return { ...f, item, shot, target };
  }
  it("freezes one staging candidate with both exact scene and final-shot source/goal identities", () => {
    const f = stagingFixture();
    expect(admitsReferenceStagingRepair(f.item, ids.char1, f.item.newGoalSHA256, f.item.newSceneSourceSHA256, f.shot, "image.multireference", f.prior, f.snapshot)).toBe(true);
    f.item.newRunId = ids.scene;
    expect(admitsReferenceStagingRepair(f.item, ids.char1, f.item.newGoalSHA256, f.item.newSceneSourceSHA256, f.shot, "image.multireference", f.prior, f.snapshot)).toBe(false);
  });
  it.each(["shot-goal-drift", "shot-source-drift", "wrong-shot", "foreign-scene", "unplaced-shot", "prior3", "prior5", "unknown-original", "selected-original", "plain-route"])("staging revision rejects %s instead of repeating a paid request", condition => {
    const f = stagingFixture(); let route = "image.multireference";
    if (condition === "shot-goal-drift") f.shot.goalSHA256 = "2".repeat(64);
    if (condition === "shot-source-drift") f.shot.sourceSHA256 = "2".repeat(64);
    if (condition === "wrong-shot") f.shot.id = ids.shot2;
    if (condition === "foreign-scene") (f.target.properties!.filmContinuity as { sceneId: string }).sceneId = ids.scene;
    if (condition === "unplaced-shot") f.snapshot.boardItems = f.snapshot.boardItems.filter(row => row.entityId !== f.shot.id);
    if (condition === "prior3") f.prior.shift();
    if (condition === "prior5") f.prior.unshift({ ...f.prior[0], id: ids.asset });
    if (condition === "unknown-original") f.prior[0].state = "unknown";
    if (condition === "selected-original") f.take.selected = true;
    if (condition === "plain-route") route = "image.generate";
    expect(admitsReferenceStagingRepair(f.item, ids.char1, f.item.newGoalSHA256, f.item.newSceneSourceSHA256, f.shot, route, f.prior, f.snapshot)).toBe(false);
  });
});

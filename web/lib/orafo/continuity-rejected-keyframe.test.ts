import { describe, expect, it, vi } from "vitest";
import { admitsRejectedKeyframeRepair, rejectedKeyframeContextMatches, type RejectedKeyframeContext, type RejectedKeyframeRepair } from "../../../e2e/continuity-rejected-keyframe";
const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const sha = (n: number) => String(n).repeat(64);
function fixture() {
  const projectId = id(20), branchId = id(21), orderedShotIds = [1, 2, 3, 4, 5, 6].map(id);
  const runs = Array.from({ length: 19 }, (_, index) => ({ id: id(index + 100), projectId, branchId, modality: "image", phase: index < 13 ? "reference" : "keyframe", targetId: index < 13 ? id(30 + index) : orderedShotIds[index - 13], state: [14, 15, 16].includes(index) ? "waiting_external" : "succeeded", bodyHash: sha(1), reason: [14, 15, 16].includes(index) ? "PROVIDER_OUTCOME_UNKNOWN: original connection" : "complete", artifactRefs: index === 17 ? [`take:${id(501)}`] : [] }));
  const sources = orderedShotIds.slice(4).map(targetId => ({ targetId, goalSHA256: sha(2), sourceSHA256: sha(3), referencesSHA256: sha(4), referenceAssetIds: [id(300), id(301)] }));
  const rejected = { runId: runs[17].id, targetId: orderedShotIds[4], takeId: id(501), assetId: id(500), sha256: sha(5), sourceDigest: sha(6), goalSHA256: sha(7), sourceSHA256: sha(8), referencesSHA256: sha(4), referenceAssetIds: [id(300), id(301)], selected: false, decision: "rejected", issues: ["Both feet are on the upper step rather than the street below all steps."] };
  const retainedSourceSHA256 = Array.from({ length: 9 }, (_, n) => ({ entityId: id(40 + n), sha256: sha(3) }));
  const current: RejectedKeyframeContext = { projectId, branchId, orderedShotIds, runs, sources, imageCandidateTargetIds: [orderedShotIds[0], orderedShotIds[4], orderedShotIds[5]], rejected, retainedSourceSHA256 };
  const manifest: RejectedKeyframeRepair = { schemaVersion: 1, projectId, branchId, intentAt: "2026-10-18T12:30:00Z", completed: false, originalImageRuns: runs.map(run => ({ runId: run.id, bodySHA256: run.bodyHash, state: run.state })), unresolved: runs.slice(14, 17).map(run => ({ runId: run.id, targetId: run.targetId!, bodySHA256: run.bodyHash, state: "waiting_external", reason: run.reason })), original: structuredClone(rejected), item: structuredClone(sources[0]), retainedSourceSHA256: structuredClone(retainedSourceSHA256) };
  const request = { ...sources[0], id: id(999), imageCapabilityId: "image.multireference" };
  return { manifest, current, request };
}
describe("one explicit rejected fifth-keyframe repair; nineteen original identities retained", () => {
  it("admits only the refused original with a new Goal and source but the same two references", () => {
    const f = fixture(), original = structuredClone(f.current);
    expect(rejectedKeyframeContextMatches(f.manifest, f.current)).toBe(true);
    expect(admitsRejectedKeyframeRepair(f.manifest, f.current, f.request, true)).toBe(true);
    expect(f.current).toEqual(original); expect(f.manifest.completed).toBe(false);
    expect(admitsRejectedKeyframeRepair(f.manifest, f.current, f.request, false)).toBe(false);
  });
  it("persists one new identity and does not authorize another while it runs or after success", () => {
    const f = fixture(); Object.assign(f.manifest.item, { newRunId: f.request.id, requestBody: { id: f.request.id }, requestBodySHA256: sha(9) });
    f.current.runs.push({ ...f.current.runs[17], id: f.request.id, state: "running", bodyHash: sha(9), artifactRefs: [] });
    expect(rejectedKeyframeContextMatches(f.manifest, f.current)).toBe(true);
    expect(admitsRejectedKeyframeRepair(f.manifest, f.current, { ...f.request, id: id(998) }, true)).toBe(false);
    f.current.runs.at(-1)!.state = "succeeded"; expect(rejectedKeyframeContextMatches(f.manifest, f.current)).toBe(true);
    expect(admitsRejectedKeyframeRepair(f.manifest, f.current, { ...f.request, id: id(998) }, true)).toBe(false);
    f.current.runs.at(-1)!.state = "waiting_external"; expect(rejectedKeyframeContextMatches(f.manifest, f.current)).toBe(false);
  });
  it.each(["wrong-target", "existing-id", "not-rejected", "selected-refusal", "missing-issue", "refusal-take-drift", "same-goal", "same-source", "source-drift", "reference-order-drift", "reference-sha-drift", "three-references", "unknown-count-less", "unknown-count-more", "unknown-body-drift", "unknown-state-drift", "old-run-body-drift", "old-run-state-drift", "untracked-run", "retained-source-drift", "retained-source-missing", "wrong-scope", "wrong-route", "original-no-artifact", "extra-existing-target", "not-six-shots"])("sends zero POST for %s", condition => {
    const f = fixture(), post = vi.fn();
    if (condition === "wrong-target") f.request.targetId = f.current.orderedShotIds[5];
    if (condition === "existing-id") f.request.id = f.current.runs[0].id;
    if (condition === "not-rejected") f.current.rejected.decision = "approved";
    if (condition === "selected-refusal") f.current.rejected.selected = true;
    if (condition === "missing-issue") f.current.rejected.issues = [];
    if (condition === "refusal-take-drift") f.current.rejected.takeId = id(998);
    if (condition === "same-goal") { f.manifest.item.goalSHA256 = f.current.sources[0].goalSHA256 = f.manifest.original.goalSHA256; f.request.goalSHA256 = f.manifest.original.goalSHA256; }
    if (condition === "same-source") { f.manifest.item.sourceSHA256 = f.current.sources[0].sourceSHA256 = f.manifest.original.sourceSHA256; f.request.sourceSHA256 = f.manifest.original.sourceSHA256; }
    if (condition === "source-drift") f.current.sources[0].sourceSHA256 = sha(9);
    if (condition === "reference-order-drift") f.request.referenceAssetIds = [...f.request.referenceAssetIds].reverse();
    if (condition === "reference-sha-drift") f.current.sources[0].referencesSHA256 = sha(9);
    if (condition === "three-references") f.current.sources[0].referenceAssetIds.push(id(302));
    if (condition === "unknown-count-less") f.current.runs[14].state = "failed";
    if (condition === "unknown-count-more") f.current.runs[13].state = "waiting_external";
    if (condition === "unknown-body-drift") f.current.runs[14].bodyHash = sha(9);
    if (condition === "unknown-state-drift") f.current.runs[14].state = "unknown";
    if (condition === "old-run-body-drift") f.current.runs[0].bodyHash = sha(9);
    if (condition === "old-run-state-drift") f.current.runs[0].state = "failed";
    if (condition === "untracked-run") f.current.runs.push({ ...f.current.runs[0], id: id(998) });
    if (condition === "retained-source-drift") f.current.retainedSourceSHA256[0].sha256 = sha(9);
    if (condition === "retained-source-missing") f.current.retainedSourceSHA256.pop();
    if (condition === "wrong-scope") f.current.runs[0].projectId = id(998);
    if (condition === "wrong-route") f.request.imageCapabilityId = "image.generate";
    if (condition === "original-no-artifact") f.current.runs[17].artifactRefs = [];
    if (condition === "extra-existing-target") f.current.runs.push({ ...f.current.runs[17], id: id(998) });
    if (condition === "not-six-shots") f.current.orderedShotIds.pop();
    if (admitsRejectedKeyframeRepair(f.manifest, f.current, f.request, true)) post(f.request);
    expect(post).not.toHaveBeenCalled();
  });
});

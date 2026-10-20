import { describe, expect, it, vi } from "vitest";
import { admitsUntouchedKeyframe, untouchedKeyframeContextMatches, type ContinuationContext, type ContinuationRun, type UntouchedKeyframeContinuation } from "../../../e2e/continuity-keyframe-continuation";

const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const sha = (n: number) => String(n).repeat(64);
function fixture() {
  const projectId = id(20), branchId = id(21), orderedShotIds = [1, 2, 3, 4, 5, 6].map(id);
  const runs: ContinuationRun[] = Array.from({ length: 17 }, (_, index) => ({ id: id(index + 100), projectId, branchId, modality: "image", phase: index < 13 ? "reference" : "keyframe", targetId: index < 13 ? id(30 + index) : orderedShotIds[index - 13], state: index < 14 ? "succeeded" : "waiting_external", bodyHash: sha(1), ...(index >= 14 ? { reason: "PROVIDER_OUTCOME_UNKNOWN: connection ended" } : {}) }));
  const sources = orderedShotIds.slice(4).map(targetId => ({ targetId, goalSHA256: sha(2), sourceSHA256: sha(3), referencesSHA256: sha(4), referenceAssetIds: [id(300), id(301), id(302)] }));
  const current: ContinuationContext = { projectId, branchId, orderedShotIds, runs, sources, imageCandidateTargetIds: [orderedShotIds[0]] };
  const manifest: UntouchedKeyframeContinuation = { schemaVersion: 1, projectId, branchId, intentAt: "2026-10-18T11:40:00Z", originalImageRunIds: runs.map(run => run.id).sort(), unresolved: runs.slice(14).map(run => ({ runId: run.id, targetId: run.targetId!, bodySHA256: run.bodyHash, state: "waiting_external", reason: run.reason! })), items: structuredClone(sources), completed: false };
  const request = { ...sources[0], id: id(999), imageCapabilityId: "image.multireference" };
  return { manifest, current, request };
}
function recordFirst(f: ReturnType<typeof fixture>, state: string) {
  Object.assign(f.manifest.items[0], { newRunId: f.request.id, requestBody: { id: f.request.id }, requestBodySHA256: sha(5) });
  f.current.runs.push({ id: f.request.id, modality: "image", phase: "keyframe", state, projectId: f.current.projectId, branchId: f.current.branchId, targetId: f.request.targetId, bodyHash: sha(5) });
}
describe("explicit continuation of only never-submitted fifth and sixth keyframes", () => {
  it("admits one first request with three original unknown slots retained", () => {
    const f = fixture(), originals = structuredClone(f.current.runs);
    expect(untouchedKeyframeContextMatches(f.manifest, f.current)).toBe(true);
    expect(admitsUntouchedKeyframe(f.manifest, f.current, f.request, true)).toBe(true);
    expect(f.current.runs).toEqual(originals);
    expect(f.manifest.completed).toBe(false);
  });
  it("does not change the default unknown stop, even with an otherwise valid manifest", () => {
    const f = fixture(); expect(admitsUntouchedKeyframe(f.manifest, f.current, f.request, false)).toBe(false);
    expect(admitsUntouchedKeyframe(undefined, f.current, f.request, true)).toBe(false);
  });
  it("keeps the fourth slot occupied until S5 succeeds, then admits exactly one S6", () => {
    const f = fixture(), second = { ...f.current.sources[1], id: id(998), imageCapabilityId: "image.multireference" };
    expect(admitsUntouchedKeyframe(f.manifest, f.current, second, true)).toBe(false);
    recordFirst(f, "running"); expect(untouchedKeyframeContextMatches(f.manifest, f.current)).toBe(true);
    expect(admitsUntouchedKeyframe(f.manifest, f.current, second, true)).toBe(false);
    f.current.runs.at(-1)!.state = "succeeded";
    expect(admitsUntouchedKeyframe(f.manifest, f.current, second, true)).toBe(true);
    expect(admitsUntouchedKeyframe(f.manifest, f.current, { ...f.request, id: id(997) }, true)).toBe(false);
  });
  it("does not turn a fourth unknown into another candidate or retry identity", () => {
    const f = fixture(); recordFirst(f, "waiting_external"); f.current.runs.at(-1)!.reason = "PROVIDER_OUTCOME_UNKNOWN: new original also unresolved";
    expect(untouchedKeyframeContextMatches(f.manifest, f.current)).toBe(false);
    expect(admitsUntouchedKeyframe(f.manifest, f.current, { ...f.current.sources[1], id: id(998), imageCapabilityId: "image.multireference" }, true)).toBe(false);
  });
  it.each(["wrong-target", "existing-id", "already-submitted-target", "untracked-image", "stale-goal", "stale-source", "reference-sha-drift", "reference-order-drift", "candidate-without-run", "unknown-count-less", "unknown-count-more", "unknown-body-drift", "unknown-target-drift", "unknown-artifact", "unknown-reason-drift", "foreign-scope", "wrong-channel", "not-six-shots", "manifest-target-swap", "manifest-completed", "other-active-work"])("sends zero POST for %s", condition => {
    const f = fixture(), post = vi.fn();
    if (condition === "wrong-target") f.request.targetId = f.current.orderedShotIds[2];
    if (condition === "existing-id") f.request.id = f.current.runs[0].id;
    if (condition === "already-submitted-target") f.current.runs.push({ ...f.current.runs[0], id: id(998), targetId: f.request.targetId });
    if (condition === "untracked-image") f.current.runs.push({ ...f.current.runs[0], id: id(998) });
    if (condition === "stale-goal") f.current.sources[0].goalSHA256 = sha(6);
    if (condition === "stale-source") f.current.sources[0].sourceSHA256 = sha(6);
    if (condition === "reference-sha-drift") f.current.sources[0].referencesSHA256 = sha(6);
    if (condition === "reference-order-drift") f.request.referenceAssetIds = [...f.request.referenceAssetIds].reverse();
    if (condition === "candidate-without-run") f.current.imageCandidateTargetIds.push(f.request.targetId);
    if (condition === "unknown-count-less") f.current.runs[14].state = "failed";
    if (condition === "unknown-count-more") f.current.runs[13].state = "unknown";
    if (condition === "unknown-body-drift") f.current.runs[14].bodyHash = sha(6);
    if (condition === "unknown-target-drift") f.current.runs[14].targetId = f.current.orderedShotIds[4];
    if (condition === "unknown-artifact") f.current.runs[14].artifactRefs = [`take:${id(444)}`];
    if (condition === "unknown-reason-drift") f.current.runs[14].reason = "different refusal";
    if (condition === "foreign-scope") f.current.runs[0].branchId = id(999);
    if (condition === "wrong-channel") f.request.imageCapabilityId = "image.generate";
    if (condition === "not-six-shots") f.current.orderedShotIds.pop();
    if (condition === "manifest-target-swap") f.manifest.items.reverse();
    if (condition === "manifest-completed") (f.manifest as { completed: boolean }).completed = true;
    if (condition === "other-active-work") f.current.runs.push({ ...f.current.runs[0], id: id(998), modality: "video", state: "running" });
    if (admitsUntouchedKeyframe(f.manifest, f.current, f.request, true)) post(f.request);
    expect(post).not.toHaveBeenCalled();
  });
});

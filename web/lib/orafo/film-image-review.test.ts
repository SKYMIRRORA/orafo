import { describe, expect, it } from "vitest";
import { ids, snapshotFixture } from "./fixtures";
import { filmImageApproveBlockedReason, filmImageApproveSubmitBlockedReason, filmImageReviewFor } from "./film-image-review";

function setup() {
  const snapshot = snapshotFixture(), take = snapshot.takes.find(take => take.id === ids.take)!;
  const asset = snapshot.assets.find(asset => asset.id === take.assetId)!, entity = snapshot.entities.find(entity => entity.id === take.entityId)!;
  Object.assign(asset, { sha256: "1".repeat(64) });
  take.provenance = { sha256: "1".repeat(64), filmProjectionVersion: 2, filmStageSourceDigest: "2".repeat(64), requestGoal: "the client prompt is not an approval" };
  const review = { schemaVersion: 1, takeId: take.id, assetId: take.assetId, sha256: "1".repeat(64), sourceDigest: "2".repeat(64), decision: "approved", issues: [] as string[], reviewedAt: "2026-10-18T12:00:00Z" };
  entity.properties = { ...entity.properties, filmImageReviews: [review] };
  return { snapshot, take, asset, entity, review };
}

describe("exact-image visual review, separate from adoption and client prompts", () => {
  it("accepts only the matching reviewed bytes and server-owned v2 source, without Run history", () => {
    const { snapshot, take } = setup();
    take.selected = false;
    expect(filmImageReviewFor(snapshot, take, true).imageReview).toBe("approved");
    expect(filmImageReviewFor(snapshot, take, false).imageReview).toBe("stale");
  });
  it("does not infer approval from selected, succeeded or a different reviewed candidate", () => {
    const { snapshot, take, entity, review } = setup(); take.selected = true;
    entity.properties!.filmImageReviews = [];
    expect(filmImageReviewFor(snapshot, take, true).imageReview).toBe("pending");
    entity.properties!.filmImageReviews = [{ ...review, takeId: ids.run }];
    expect(filmImageReviewFor(snapshot, take, true).imageReview).toBe("pending");
  });
  it("reads provenance from the retained snapshot instead of a client replacement object", () => {
    const { snapshot, take } = setup(); take.provenance!.filmProjectionVersion = 1;
    const forged = { ...take, provenance: { ...take.provenance, filmProjectionVersion: 2 } };
    expect(filmImageReviewFor(snapshot, forged, true).imageReview).toBe("stale");
    expect(filmImageReviewFor(snapshot, { ...forged, id: ids.run }, true).imageReview).toBe("stale");
  });
  it("does not advertise WebP as ready when the typed server image-reference contract requires PNG or JPEG", () => {
    const { snapshot, take, asset } = setup(); asset.mimeType = "image/webp";
    expect(filmImageReviewFor(snapshot, take, true).imageReview).toBe("stale");
  });
  it.each(["asset-sha", "provenance-sha", "source-digest", "wrong-asset", "legacy-version", "no-source", "no-asset-sha", "malformed-review"])("fails closed when %s differs from the reviewed source", reason => {
    const { snapshot, take, asset, entity, review } = setup();
    if (reason === "asset-sha") Object.assign(asset, { sha256: "3".repeat(64) });
    if (reason === "provenance-sha") take.provenance!.sha256 = "3".repeat(64);
    if (reason === "source-digest") take.provenance!.filmStageSourceDigest = "3".repeat(64);
    if (reason === "wrong-asset") review.assetId = ids.assetNew;
    if (reason === "legacy-version") take.provenance!.filmProjectionVersion = 1;
    if (reason === "no-source") delete take.provenance!.filmStageSourceDigest;
    if (reason === "no-asset-sha") Object.assign(asset, { sha256: undefined });
    if (reason === "malformed-review") entity.properties!.filmImageReviews = [{ ...review, unknown: "untrusted" }];
    expect(filmImageReviewFor(snapshot, take, true).imageReview).toBe("stale");
  });
  it("uses the retained decision for this exact candidate and preserves rejection issues", () => {
    const { snapshot, take, entity, review } = setup();
    entity.properties!.filmImageReviews = [{ ...review, decision: "rejected", issues: ["灯提前亮了"] }];
    expect(filmImageReviewFor(snapshot, take, true)).toMatchObject({ imageReview: "rejected", imageReviewReason: expect.stringContaining("灯提前亮了") });
  });
});

describe("通过画面审阅 disable reasons", () => {
  it("explains approved and stale source without silent grey", () => {
    expect(filmImageApproveBlockedReason({ imageSourceFresh: true, imageReview: "pending" })).toBeNull();
    expect(filmImageApproveBlockedReason({ imageSourceFresh: true, imageReview: "approved" })).toMatch(/已通过/);
    expect(filmImageApproveBlockedReason({ imageSourceFresh: false, imageReview: "stale" })).toMatch(/重新制作/);
    expect(filmImageApproveBlockedReason({ busy: true, imageSourceFresh: true, imageReview: "pending" })).toMatch(/稍候/);
  });
  it("explains approve dialog submit gates", () => {
    expect(filmImageApproveSubmitBlockedReason({ imageSourceFresh: true, checksComplete: true })).toBeNull();
    expect(filmImageApproveSubmitBlockedReason({ imageSourceFresh: false, checksComplete: true })).toMatch(/不能确认通过/);
    expect(filmImageApproveSubmitBlockedReason({ imageSourceFresh: true, checksComplete: false })).toMatch(/勾选全部核对项/);
  });
});

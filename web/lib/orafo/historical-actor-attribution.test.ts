import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import {
  attributionForHistoricalActivity,
  historicalActorLabel,
  historicalActorNeverBorrowsViewer,
  historicalAttributionStableAcrossViewers,
  resolveHistoricalActorAttribution,
} from "./historical-actor-attribution";

const ACTOR = "actor-original-9f2a";
const VIEWER_A = "viewer-alice";
const VIEWER_B = "viewer-bob";

describe("A22-N04 resolveHistoricalActorAttribution — no borrow viewer", () => {
  it("uses only the original proven actor id", () => {
    const got = resolveHistoricalActorAttribution({ provenActorId: ACTOR, currentViewerId: VIEWER_A });
    expect(got.kind).toBe("proven");
    if (got.kind === "proven") {
      expect(got.actorId).toBe(ACTOR);
      expect(got.label).toContain(ACTOR);
      expect(got.label).not.toContain(VIEWER_A);
    }
  });

  it("marks missing actor as unknown — never the current viewer", () => {
    const missing = resolveHistoricalActorAttribution({ currentViewerId: VIEWER_A });
    expect(missing).toEqual({
      kind: "unknown",
      actorId: null,
      label: "行为主体未知（不借用当前查看者）",
      borrowedViewer: false,
    });
    expect(missing.actorId).not.toBe(VIEWER_A);
    expect(historicalActorLabel(missing)).not.toContain(VIEWER_A);

    const blank = resolveHistoricalActorAttribution({ provenActorId: "   ", currentViewerId: VIEWER_B });
    expect(blank.kind).toBe("unknown");
    expect(blank.actorId).toBeNull();
    expect(blank.borrowedViewer).toBe(false);
  });

  it("switching viewers does not change original attribution", () => {
    expect(historicalAttributionStableAcrossViewers(ACTOR, VIEWER_A, VIEWER_B)).toBe(true);
    expect(historicalAttributionStableAcrossViewers(null, VIEWER_A, VIEWER_B)).toBe(true);
    expect(historicalAttributionStableAcrossViewers(undefined, VIEWER_A, "")).toBe(true);

    const withA = resolveHistoricalActorAttribution({ provenActorId: ACTOR, currentViewerId: VIEWER_A });
    const withB = resolveHistoricalActorAttribution({ provenActorId: ACTOR, currentViewerId: VIEWER_B });
    expect(withA).toEqual(withB);

    const unkA = resolveHistoricalActorAttribution({ provenActorId: null, currentViewerId: VIEWER_A });
    const unkB = resolveHistoricalActorAttribution({ provenActorId: undefined, currentViewerId: VIEWER_B });
    expect(unkA).toEqual(unkB);
    expect(unkA.kind).toBe("unknown");
  });

  it("viewer alone never becomes a proven actor", () => {
    const onlyViewer = resolveHistoricalActorAttribution({ currentViewerId: VIEWER_A });
    expect(onlyViewer.kind).toBe("unknown");
    expect(JSON.stringify(onlyViewer)).not.toContain(VIEWER_A);
    expect(historicalActorNeverBorrowsViewer()).toBe(true);
  });

  it("attributionForHistoricalActivity reads record.actorId only", () => {
    expect(attributionForHistoricalActivity({ actorId: ACTOR }, VIEWER_B).kind).toBe("proven");
    expect(attributionForHistoricalActivity({ actorId: ACTOR }, VIEWER_B).actorId).toBe(ACTOR);
    expect(attributionForHistoricalActivity({}, VIEWER_A).kind).toBe("unknown");
    expect(attributionForHistoricalActivity(null, VIEWER_A).kind).toBe("unknown");
    expect(attributionForHistoricalActivity({ actorId: "" }, VIEWER_A).borrowedViewer).toBe(false);
  });

  it("lib source refuses silent viewer fallback wording", () => {
    const src = readFileSync(new URL("./historical-actor-attribution.ts", import.meta.url), "utf8");
    expect(src).toContain("must not borrow");
    expect(src).toContain("currentViewerId");
    // No assignment of viewer into proven actor id.
    expect(src).not.toMatch(/provenActorId\s*=\s*.*currentViewerId/);
    expect(src).not.toMatch(/actorId:\s*trimId\(input\.currentViewerId\)/);
    expect(src).not.toMatch(/actorId:\s*input\.currentViewerId/);
  });
});

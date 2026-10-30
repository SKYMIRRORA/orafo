import { describe, expect, it } from "vitest";
import { nextComposeRatio, ratioChangeRewritesProject } from "./compose-ratio";

describe("compose ratio isolation", () => {
  it("prefers local compose ratio without requiring a project rewrite", () => {
    expect(nextComposeRatio("16:9", "9:16")).toBe("9:16");
    expect(nextComposeRatio("16:9", "")).toBe("16:9");
    expect(nextComposeRatio("16:9", null)).toBe("16:9");
  });
  it("only settings may rewrite project ratio", () => {
    expect(ratioChangeRewritesProject("settings")).toBe(true);
    expect(ratioChangeRewritesProject("compose")).toBe(false);
    expect(ratioChangeRewritesProject("preview")).toBe(false);
  });
});

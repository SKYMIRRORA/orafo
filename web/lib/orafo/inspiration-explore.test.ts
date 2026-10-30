import { describe, expect, it } from "vitest";
import { inspirationExploreCopy } from "./inspiration-explore";

describe("inspirationExploreCopy", () => {
  it("labels built-in samples as design references, not live community posts", () => {
    const copy = inspirationExploreCopy();
    expect(copy.designSamplesHeading).toContain("设计参考");
    expect(copy.introBlurb).toContain("社区公开作品");
    expect(copy.introBlurb).toContain("内置设计参考");
    expect(copy.designSamplesCountUnit).toContain("设计参考");
    expect(copy.designSamplesEmptyTitle).toContain("设计参考");
  });
});

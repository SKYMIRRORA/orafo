import { describe, expect, it } from "vitest";
import { batchAdOpenings } from "./smart-edit";

describe("smart edit batch openings", () => {
  it("copies the current shot into empty shots and leaves posters alone", () => {
    const result = batchAdOpenings([
      { id: "a", prompt: "同一支杯子" },
      { id: "b", prompt: "" },
      { id: "c", prompt: "已经写过" },
      { id: "d", prompt: "", kind: "poster" },
    ], "a");
    expect(result.filled).toBe(1);
    expect(result.shots[1].prompt).toBe("同一支杯子\n开口：");
    expect(result.shots[2].prompt).toBe("已经写过");
    expect(result.shots[3].prompt).toBe("");
  });

  it("refuses when the current shot has no subject", () => {
    const shots = [{ id: "a", prompt: "  " }, { id: "b", prompt: "" }];
    expect(batchAdOpenings(shots, "a")).toMatchObject({ filled: 0, reason: "先在当前镜头写好主体", shots });
  });
});

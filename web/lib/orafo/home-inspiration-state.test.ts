import { describe, expect, it } from "vitest";
import { inspirationSurfaceState } from "./home-inspiration-state";

describe("inspirationSurfaceState", () => {
  it("shows loading, not empty, while inspiration is still reading", () => {
    const result = inspirationSurfaceState({ phase: "loading", totalCount: 0, visibleCount: 0 });
    expect(result?.kind).toBe("loading");
    expect(result?.title).toContain("正在读取");
  });

  it("shows load-fail copy that is not empty", () => {
    const result = inspirationSurfaceState({ phase: "error", totalCount: 0, visibleCount: 0 });
    expect(result?.kind).toBe("error");
    expect(result?.title).toContain("没有读出来");
    expect(JSON.stringify(result)).not.toMatch(/还没有|暂时没有灵感示例/);
    if (result?.kind === "error") expect(result.action).toBe("再试一次");
  });

  it("shows empty only after ready with zero ideas", () => {
    const result = inspirationSurfaceState({ phase: "ready", totalCount: 0, visibleCount: 0 });
    expect(result?.kind).toBe("empty");
    expect(result?.title).toContain("暂时没有灵感示例");
  });

  it("shows filter-empty when ideas exist but the category matches none", () => {
    const result = inspirationSurfaceState({ phase: "ready", totalCount: 4, visibleCount: 0 });
    expect(result?.kind).toBe("filter-empty");
    expect(result?.title).toContain("这个分类");
  });

  it("returns null when there are visible ideas", () => {
    expect(inspirationSurfaceState({ phase: "ready", totalCount: 5, visibleCount: 3 })).toBeNull();
    expect(inspirationSurfaceState({ phase: "loading", totalCount: 5, visibleCount: 3 })).toEqual({
      kind: "loading",
      title: "正在读取灵感",
      detail: "灵感示例正在读取，稍候就会显示。",
    });
  });
});

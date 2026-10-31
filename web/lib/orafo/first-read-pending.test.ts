import { describe, expect, it } from "vitest";
import { classifyFirstRead, firstReadShowTrueEmpty } from "./first-read-pending";

describe("classifyFirstRead (A24-N01)", () => {
  it("is pending before the first read settles", () => {
    expect(classifyFirstRead({ settled: false, count: 0, error: "" })).toBe("pending");
  });

  it("is pending while loading even after a prior settle", () => {
    expect(classifyFirstRead({ settled: true, count: 0, error: "", loading: true })).toBe("pending");
  });

  it("is empty only after settled success with zero items", () => {
    expect(classifyFirstRead({ settled: true, count: 0, error: "" })).toBe("empty");
  });

  it("is error when settled with a failure string", () => {
    expect(classifyFirstRead({ settled: true, count: 0, error: "读取失败" })).toBe("error");
  });

  it("is ready when settled with items", () => {
    expect(classifyFirstRead({ settled: true, count: 2, error: "" })).toBe("ready");
  });
});

describe("firstReadShowTrueEmpty (A24-N01)", () => {
  it("hides empty copy before first read (pending ≠ empty)", () => {
    expect(firstReadShowTrueEmpty({ settled: false, count: 0, error: "" })).toBe(false);
  });

  it("hides empty copy while loading", () => {
    expect(firstReadShowTrueEmpty({ settled: true, count: 0, error: "", loading: true })).toBe(false);
  });

  it("hides empty copy after load failure (alert owns truth)", () => {
    expect(firstReadShowTrueEmpty({ settled: true, count: 0, error: "读取失败" })).toBe(false);
  });

  it("shows true empty when settled, idle, no error, zero items", () => {
    expect(firstReadShowTrueEmpty({ settled: true, count: 0, error: "" })).toBe(true);
  });

  it("hides when items exist", () => {
    expect(firstReadShowTrueEmpty({ settled: true, count: 3, error: "" })).toBe(false);
  });
});

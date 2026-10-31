import { describe, expect, it } from "vitest";
import {
  classifyPresentNumber,
  formatPresentCount,
  isPresentNumber,
  isPresentSafeInteger,
  presentMeterWidthPercent,
  presentMeterWidthStyle,
  presentNumber,
  presentSafeInteger,
} from "./missing-not-zero";

describe("classifyPresentNumber / presentNumber (A26-N02)", () => {
  it("treats explicit 0 as present (missing ≠ 0)", () => {
    expect(classifyPresentNumber(0)).toBe("present");
    expect(presentNumber(0)).toBe(0);
    expect(isPresentNumber(0)).toBe(true);
    expect(isPresentSafeInteger(0)).toBe(true);
    expect(presentSafeInteger(0)).toBe(0);
  });

  it("treats null / undefined / NaN / non-number as absent — never coerce to 0", () => {
    for (const value of [null, undefined, Number.NaN, "", "0", false, true, {}, []]) {
      expect(classifyPresentNumber(value)).toBe("absent");
      expect(presentNumber(value)).toBeNull();
      expect(presentSafeInteger(value)).toBeNull();
    }
  });

  it("accepts finite non-integers as present numbers but not safe integers", () => {
    expect(presentNumber(12.5)).toBe(12.5);
    expect(presentSafeInteger(12.5)).toBeNull();
    expect(presentSafeInteger(42)).toBe(42);
  });
});

describe("presentMeterWidthPercent / Style (A26-N02)", () => {
  it("returns null style for absent — does not invent 0%", () => {
    expect(presentMeterWidthPercent(undefined)).toBeNull();
    expect(presentMeterWidthPercent(null)).toBeNull();
    expect(presentMeterWidthStyle(undefined)).toBeUndefined();
    expect(presentMeterWidthStyle(null)).toBeUndefined();
  });

  it("preserves explicit 0% as present zero fill", () => {
    expect(presentMeterWidthPercent(0)).toBe(0);
    expect(presentMeterWidthStyle(0)).toEqual({ width: "0%" });
  });

  it("clamps present percents and passes mid values through", () => {
    expect(presentMeterWidthPercent(37.5)).toBe(37.5);
    expect(presentMeterWidthStyle(37.5)).toEqual({ width: "37.5%" });
    expect(presentMeterWidthPercent(150)).toBe(100);
    expect(presentMeterWidthPercent(-3)).toBe(0);
  });
});

describe("formatPresentCount (A26-N02)", () => {
  it("keeps present zero as 0 with unit", () => {
    expect(formatPresentCount(0, { unit: " 字" })).toBe("0 字");
  });

  it("uses absentLabel instead of inventing 0", () => {
    expect(formatPresentCount(undefined, { unit: " 字", absentLabel: "字数未记录" })).toBe("字数未记录");
    expect(formatPresentCount(null, { absentLabel: "字数未记录" })).toBe("字数未记录");
    expect(formatPresentCount(Number.NaN)).toBe("—");
  });

  it("formats positive present counts", () => {
    expect(formatPresentCount(12, { unit: " 字" })).toBe("12 字");
    expect(formatPresentCount(7)).toBe("7");
  });
});
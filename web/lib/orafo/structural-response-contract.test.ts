import { describe, expect, it } from "vitest";
import {
  isContractArrayOk,
  readRequiredArrayField,
} from "./structural-response-contract";

describe("structural-response-contract — empty ≠ contract break", () => {
  it("treats a present empty array as legal empty", () => {
    expect(readRequiredArrayField({ runs: [] }, "runs")).toEqual({
      ok: true,
      items: [],
    });
    expect(isContractArrayOk({ runs: [] }, "runs")).toBe(true);
  });

  it("accepts a present non-empty array", () => {
    const items = [{ id: "a" }];
    expect(readRequiredArrayField({ runs: items }, "runs")).toEqual({
      ok: true,
      items,
    });
  });

  it("rejects a missing required array field (not empty success)", () => {
    expect(readRequiredArrayField({}, "runs")).toEqual({
      ok: false,
      reason: "missing_field",
    });
    expect(readRequiredArrayField({ nextCursor: "x" }, "runs")).toEqual({
      ok: false,
      reason: "missing_field",
    });
    expect(isContractArrayOk({}, "runs")).toBe(false);
  });

  it("rejects null for a required array field", () => {
    expect(readRequiredArrayField({ runs: null }, "runs")).toEqual({
      ok: false,
      reason: "null_field",
    });
  });

  it("rejects non-array shapes (string / object / number)", () => {
    expect(readRequiredArrayField({ runs: "none" }, "runs")).toEqual({
      ok: false,
      reason: "not_array",
    });
    expect(readRequiredArrayField({ runs: { length: 0 } }, "runs")).toEqual({
      ok: false,
      reason: "not_array",
    });
    expect(readRequiredArrayField({ runs: 0 }, "runs")).toEqual({
      ok: false,
      reason: "not_array",
    });
  });

  it("rejects non-object bodies", () => {
    expect(readRequiredArrayField(null, "runs")).toEqual({
      ok: false,
      reason: "missing_field",
    });
    expect(readRequiredArrayField([], "runs")).toEqual({
      ok: false,
      reason: "missing_field",
    });
    expect(readRequiredArrayField("x", "runs")).toEqual({
      ok: false,
      reason: "missing_field",
    });
  });

  it("reads capabilities the same way as runs", () => {
    expect(readRequiredArrayField({ capabilities: [] }, "capabilities")).toEqual({
      ok: true,
      items: [],
    });
    expect(readRequiredArrayField({}, "capabilities").ok).toBe(false);
  });
});

import { describe, expect, it } from "vitest";
import {
  paginationDirectionAvailable,
  runListDirectionContract,
  type PaginationDirectionContract,
} from "./pagination-direction-contract";

describe("paginationDirectionAvailable", () => {
  it("returns false for null/undefined contract on every direction", () => {
    for (const direction of ["next", "prev", "before", "after"] as const) {
      expect(paginationDirectionAvailable(null, direction)).toBe(false);
      expect(paginationDirectionAvailable(undefined, direction)).toBe(false);
    }
  });

  it("honors explicit boolean flags over missing cursors", () => {
    const contract: PaginationDirectionContract = {
      hasNext: true,
      hasPrev: false,
      hasBefore: true,
      hasAfter: false,
    };
    expect(paginationDirectionAvailable(contract, "next")).toBe(true);
    expect(paginationDirectionAvailable(contract, "prev")).toBe(false);
    expect(paginationDirectionAvailable(contract, "before")).toBe(true);
    expect(paginationDirectionAvailable(contract, "after")).toBe(false);
  });

  it("uses matching cursor tokens when booleans are omitted", () => {
    const contract: PaginationDirectionContract = {
      nextCursor: "n1",
      prevCursor: "",
      beforeCursor: "b1",
      afterCursor: null,
    };
    expect(paginationDirectionAvailable(contract, "next")).toBe(true);
    expect(paginationDirectionAvailable(contract, "prev")).toBe(false);
    expect(paginationDirectionAvailable(contract, "before")).toBe(true);
    expect(paginationDirectionAvailable(contract, "after")).toBe(false);
  });

  it("boolean false blocks even when a cursor token is present", () => {
    expect(
      paginationDirectionAvailable(
        { hasNext: false, nextCursor: "still-here" },
        "next",
      ),
    ).toBe(false);
    expect(
      paginationDirectionAvailable(
        { hasPrev: false, prevCursor: "p" },
        "prev",
      ),
    ).toBe(false);
  });

  it("does not invent a direction from an unrelated cursor or empty contract", () => {
    expect(paginationDirectionAvailable({ nextCursor: "n" }, "prev")).toBe(false);
    expect(paginationDirectionAvailable({ nextCursor: "n" }, "before")).toBe(false);
    expect(paginationDirectionAvailable({ nextCursor: "n" }, "after")).toBe(false);
    expect(paginationDirectionAvailable({ prevCursor: "p" }, "next")).toBe(false);
    expect(paginationDirectionAvailable({}, "next")).toBe(false);
  });
});

describe("runListDirectionContract", () => {
  it("publishes forward next only from nextCursor (empty page may still continue)", () => {
    expect(runListDirectionContract({ nextCursor: "page-2" })).toEqual({
      hasNext: true,
      nextCursor: "page-2",
    });
    expect(paginationDirectionAvailable(runListDirectionContract({ nextCursor: "page-2" }), "next")).toBe(true);
  });

  it("marks next unavailable when nextCursor is missing/empty — never invent from row counts", () => {
    expect(runListDirectionContract({ nextCursor: undefined })).toEqual({ hasNext: false });
    expect(runListDirectionContract({ nextCursor: "" })).toEqual({ hasNext: false });
    expect(runListDirectionContract({})).toEqual({ hasNext: false });
    expect(runListDirectionContract(null)).toEqual({ hasNext: false });
    // Honesty: a full page without nextCursor must not invent next.
    const fullWithoutCursor = { runs: Array.from({ length: 100 }, (_, i) => i), nextCursor: undefined as string | undefined };
    expect(paginationDirectionAvailable(runListDirectionContract(fullWithoutCursor), "next")).toBe(false);
  });

  it("never invents reverse directions for RuntimeRunList", () => {
    const contract = runListDirectionContract({ nextCursor: "fwd" });
    expect(paginationDirectionAvailable(contract, "prev")).toBe(false);
    expect(paginationDirectionAvailable(contract, "before")).toBe(false);
    expect(paginationDirectionAvailable(contract, "after")).toBe(false);
  });
});

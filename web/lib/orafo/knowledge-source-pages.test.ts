import { describe, expect, it } from "vitest";
import { knowledgeSourcesContinueAvailable, mergeKnowledgeSourcePages } from "./knowledge-source-pages";

const src = (id: string) => ({ reference: { knowledgeId: id }, document: { id } });

describe("knowledge-source-pages", () => {
  it("returns next page when current is null", () => {
    const page = mergeKnowledgeSourcePages(null, {
      sources: [src("a")],
      truncated: true,
      hasMore: true,
      nextCursor: "a",
    });
    expect(page.sources.map((s) => s.reference.knowledgeId)).toEqual(["a"]);
    expect(page.hasMore).toBe(true);
    expect(page.nextCursor).toBe("a");
  });

  it("appends without duplicating knowledge ids", () => {
    const first = mergeKnowledgeSourcePages(null, {
      sources: [src("a"), src("b")],
      truncated: true,
      hasMore: true,
      nextCursor: "b",
    });
    const merged = mergeKnowledgeSourcePages(first, {
      sources: [src("b"), src("c")],
      truncated: false,
      hasMore: false,
      nextCursor: undefined,
    });
    expect(merged.sources.map((s) => s.reference.knowledgeId)).toEqual(["a", "b", "c"]);
    expect(merged.hasMore).toBe(false);
    expect(knowledgeSourcesContinueAvailable(merged)).toBe(false);
  });

  it("continue available only with hasMore and nextCursor", () => {
    expect(knowledgeSourcesContinueAvailable({ sources: [], truncated: true, hasMore: true, nextCursor: "x" })).toBe(true);
    expect(knowledgeSourcesContinueAvailable({ sources: [], truncated: true, hasMore: true })).toBe(false);
    expect(knowledgeSourcesContinueAvailable({ sources: [], truncated: false, hasMore: false, nextCursor: "x" })).toBe(false);
  });
});

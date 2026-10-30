import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { NODE_CANDIDATE_PREVIEW_LIMIT, nodeCandidateMoreCount, nodeCandidateSlice } from "./canvas-node-chrome";
import { LookSettingsPanel } from "@/components/canvas/node-look";

describe("canvas node chrome helpers", () => {
  it("limits the strip until expanded (D2-08)", () => {
    const items = [1, 2, 3, 4, 5, 6, 7, 8];
    expect(nodeCandidateSlice(items, false)).toEqual([1, 2, 3, 4, 5, 6]);
    expect(nodeCandidateMoreCount(items.length, false)).toBe(2);
    expect(nodeCandidateSlice(items, true)).toEqual(items);
    expect(nodeCandidateMoreCount(items.length, true)).toBe(0);
    expect(NODE_CANDIDATE_PREVIEW_LIMIT).toBe(6);
  });
});

describe("locked look pills stay unpressed (D2-06)", () => {
  it("renders locked quality without aria-pressed selection", () => {
    const html = renderToStaticMarkup(createElement(LookSettingsPanel, {
      studio: "image",
      ratio: "16:9",
      count: 1,
      onRatio: () => undefined,
      onCount: () => undefined,
    }));
    expect(html).toContain("还不能单独改");
    expect(html).not.toMatch(/aria-pressed="true">标准画质/);
    expect(html).not.toMatch(/aria-pressed="true">2K/);
    expect(html).not.toMatch(/aria-pressed="true">自动/);
  });
});

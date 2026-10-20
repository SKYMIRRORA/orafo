import { describe, expect, it } from "vitest";
import type { PosterElement, PosterLayout } from "../studio";
import type { PosterSizes } from "./poster";
import { applyPosterTextDraft, posterTextSource } from "./poster-text-editor";
import type { XiaopaiPosterTextProposal } from "./xiaopai-protocol";

const target = { projectId: "project-one", cardId: "poster-one" };
const textLayer: PosterElement = { id: "title", type: "text", text: "原来的标题", x: 82, y: 121, width: 700, height: 180, fontFamily: "自定义字体", fontWeight: 600, fontSize: 72, lineHeight: 1.3, letterSpacing: 2, color: "#abcdef", textAlign: "right", rotation: 7, opacity: 0.8 };
const secondary: PosterElement = { id: "other", type: "text", text: "尚未保存的另一段文字", x: 80, y: 450, width: 700, height: 150 };
const square: PosterLayout = { width: 1080, height: 1080, elements: [{ ...textLayer, text: "方形标题" }] };
const sizes = (): PosterSizes => ({ ratio: "9:16", layout: { width: 1080, height: 1920, background: "#141414", elements: [{ ...textLayer }, { ...secondary }, { id: "block", type: "rect", x: 50, y: 60, width: 80, height: 90, color: "#123456" }] }, layouts: { "1:1": square } });
const proposal: XiaopaiPosterTextProposal = { kind: "poster_text", cardId: target.cardId, layerId: textLayer.id, text: "更短的新标题" };

describe("poster editor text drafts", () => {
  it("changes only the selected layer text and preserves every style, other unsaved layer and ratio", () => {
    const before = sizes();
    const source = posterTextSource(target, before, "title", "mount:1")!;
    const after = applyPosterTextDraft(target, before, "title", "mount:1", proposal, source);
    expect(after.layout.elements[0]).toEqual({ ...textLayer, text: proposal.text });
    expect(after.layout.elements[1]).toBe(before.layout.elements[1]);
    expect(after.layout.elements[2]).toBe(before.layout.elements[2]);
    expect(after.layouts).toBe(before.layouts);
    expect(after.layouts["1:1"]).toBe(square);
    expect(before.layout.elements[0].text).toBe(textLayer.text);
  });

  it("rejects stale replies even after the same layer and exact text become current again", () => {
    const before = sizes();
    const original = posterTextSource(target, before, "title", "mount:2")!;
    expect(() => applyPosterTextDraft(target, before, "title", "mount:4", proposal, original)).toThrow("草稿已变化");
    expect(() => applyPosterTextDraft(target, before, "title", "new-mount:2", proposal, original)).toThrow();
    expect(before.layout.elements[0].text).toBe(textLayer.text);
  });

  it("requires the exact project, card, selected layer, active ratio and original text", () => {
    const before = sizes();
    const original = posterTextSource(target, before, "title", "mount:2")!;
    expect(() => applyPosterTextDraft({ ...target, projectId: "another" }, before, "title", "mount:2", proposal, original)).toThrow();
    expect(() => applyPosterTextDraft(target, before, "other", "mount:2", proposal, original)).toThrow();
    expect(() => applyPosterTextDraft(target, { ...before, ratio: "1:1" }, "title", "mount:2", proposal, original)).toThrow();
    expect(() => applyPosterTextDraft(target, before, "title", "mount:2", { ...proposal, cardId: "another" }, original)).toThrow();
    expect(() => applyPosterTextDraft(target, before, "title", "mount:2", proposal, { ...original, text: "手改后的标题" })).toThrow();
  });

  it("does not offer or modify absent, hidden, locked or non-text selections", () => {
    const before = sizes();
    const original = posterTextSource(target, before, "title", "mount:2")!;
    expect(posterTextSource(undefined, before, "title", "mount:2")).toBeNull();
    expect(posterTextSource(target, before, null, "mount:2")).toBeNull();
    expect(posterTextSource(target, before, "block", "mount:2")).toBeNull();
    for (const flag of [{ hidden: true }, { locked: true }]) {
      const protectedSizes = { ...before, layout: { ...before.layout, elements: [{ ...textLayer, ...flag }] } };
      expect(posterTextSource(target, protectedSizes, "title", "mount:2")).toBeNull();
      expect(() => applyPosterTextDraft(target, protectedSizes, "title", "mount:2", proposal, original)).toThrow();
    }
  });

  it("rejects empty, blank and oversized replacements without changing the source", () => {
    const before = sizes();
    const original = posterTextSource(target, before, "title", "mount:2")!;
    const snapshot = structuredClone(before);
    for (const text of ["", " \n\t ", "字".repeat(4001)]) {
      expect(() => applyPosterTextDraft(target, before, "title", "mount:2", { ...proposal, text }, original)).toThrow();
      expect(before).toEqual(snapshot);
    }
  });

  it("fills an empty source and preserves valid replacement whitespace at the exact limit", () => {
    const before = sizes();
    before.layout.elements[0].text = "";
    const original = posterTextSource(target, before, "title", "mount:2")!;
    const text = ` ${"字".repeat(3998)}\n`;
    const after = applyPosterTextDraft(target, before, "title", "mount:2", { ...proposal, text }, original);
    expect(after.layout.elements[0]).toEqual({ ...textLayer, text });
    expect(before.layout.elements[0].text).toBe("");
  });
});

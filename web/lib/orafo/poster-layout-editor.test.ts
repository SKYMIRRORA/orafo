import { describe, expect, it } from "vitest";
import type { PosterElement, PosterLayout } from "../studio";
import type { PosterSizes } from "./poster";
import { applyPosterLayoutDraft, posterLayoutSource } from "./poster-layout-editor";
import type { XiaopaiPosterLayoutProposal } from "./poster-layout-contract";

const target = { projectId: "project-one", cardId: "poster-one" };
const title: PosterElement = { id: "title", type: "text", text: "保留手写标题", x: 82, y: 121, width: 700, height: 180, fontFamily: "自定义字体", fontWeight: 600, fontSize: 72, lineHeight: 1.3, letterSpacing: 2, color: "#abcdef", textAlign: "right", rotation: 7, opacity: 0.8 };
const body: PosterElement = { id: "body", type: "text", text: "另一段尚未保存的正文", x: 80, y: 450, width: 700, height: 150 };
const image: PosterElement = { id: "image", type: "image", x: 0, y: 0, width: 1080, height: 1920, url: "https://private.example/original?token=secret", assetId: "asset-one", brandRef: { kitId: "kit", revisionId: "revision", revisionHash: "hash", variantId: "variant", sourceAssetId: "source-asset", assetId: "asset-one", sha256: "private-hash" } };
const square: PosterLayout = { width: 1080, height: 1080, elements: [{ ...title, text: "方形草稿" }] };
const sizes = (): PosterSizes => ({ ratio: "9:16", layout: { width: 1080, height: 1920, background: "#141414", elements: [{ ...title }, { ...body }, { id: "block", type: "rect", x: 50, y: 60, width: 80, height: 90, color: "#123456" }, image] }, layouts: { "1:1": square } });
const proposal: XiaopaiPosterLayoutProposal = {
  kind: "poster_layout", cardId: target.cardId,
  changes: [
    { layerId: title.id, patch: { x: 96, y: 160, width: 800, height: 240, fontSize: 90, fontWeight: 800, fontFamily: "serif", lineHeight: 1.5, letterSpacing: 4, color: "#ffffff", textAlign: "center", opacity: 0.95, rotation: 0 } },
    { layerId: "block", patch: { x: 90, y: 420, width: 900, height: 12, color: "#66ccaa" } },
  ],
  background: "#222222",
};

describe("poster editor layout and style drafts", () => {
  it("projects only the active visible editable text and rectangle data", () => {
    const before = sizes();
    before.layout.elements.push({ ...body, id: "hidden", hidden: true }, Object.assign({ ...body, id: "locked" }, { locked: true }));
    Object.assign(before.layout.elements[0], { url: "private-text-url", brandRef: image.brandRef, arbitrary: "private-runtime-field" });
    Object.assign(target, { ignoredExtra: "private-target-field" });
    const source = posterLayoutSource(target, before, title.id, "mount:2")!;
    expect(source).toMatchObject({ projectId: "project-one", cardId: "poster-one", ratio: "9:16", width: 1080, height: 1920, background: "#141414", selectedLayerId: title.id, revision: "mount:2" });
    expect(source.layers.map((layer) => layer.id)).toEqual(["title", "body", "block"]);
    expect(source.layers[0]).toEqual(title);
    expect(JSON.stringify(source)).not.toMatch(/private|brandRef|assetId|https|url|locked|hidden|方形草稿/);
    expect(posterLayoutSource(undefined, before, title.id, "mount:2")).toBeNull();
  });

  it("atomically updates several existing layers while retaining content, media and other local sizes", () => {
    const before = sizes();
    const snapshot = structuredClone(before);
    const source = posterLayoutSource(target, before, title.id, "mount:2")!;
    const after = applyPosterLayoutDraft(target, before, title.id, "mount:2", proposal, source);
    expect(after.layout.elements[0]).toEqual({ ...title, ...proposal.changes[0].patch });
    expect(after.layout.elements[0].text).toBe(title.text);
    expect(after.layout.elements[1]).toBe(before.layout.elements[1]);
    expect(after.layout.elements[2]).toEqual({ ...before.layout.elements[2], ...proposal.changes[1].patch });
    expect(after.layout.elements[3]).toBe(image);
    expect(after.layout.background).toBe(proposal.background);
    expect(after.layout.width).toBe(before.layout.width);
    expect(after.layout.height).toBe(before.layout.height);
    expect(after.layouts).toBe(before.layouts);
    expect(after.layouts["1:1"]).toBe(square);
    expect(before).toEqual(snapshot);
  });

  it("allows a background-only draft without replacing any layer or inactive layout", () => {
    const before = sizes();
    const source = posterLayoutSource(target, before, null, "mount:2")!;
    const after = applyPosterLayoutDraft(target, before, null, "mount:2", { kind: "poster_layout", cardId: target.cardId, changes: [], background: "#000000" }, source);
    expect(after.layout.background).toBe("#000000");
    expect(after.layout.elements).toBe(before.layout.elements);
    expect(after.layouts).toBe(before.layouts);
    expect(before.layout.background).toBe("#141414");
  });

  it("keeps an empty board available for background styling", () => {
    const before = { ...sizes(), layout: { width: 1080, height: 1920, elements: [] } };
    const source = posterLayoutSource(target, before, null, "mount:2")!;
    expect(source.layers).toEqual([]);
    const after = applyPosterLayoutDraft(target, before, null, "mount:2", { kind: "poster_layout", cardId: target.cardId, changes: [], background: "#ffffff" }, source);
    expect(after.layout).toEqual({ ...before.layout, background: "#ffffff" });
  });

  it("rejects a reply after selection, ratio, scope or mount revision changes", () => {
    const before = sizes();
    const source = posterLayoutSource(target, before, title.id, "mount:2")!;
    for (const [nextTarget, nextSizes, selected, revision] of [
      [undefined, before, title.id, "mount:2"],
      [{ ...target, projectId: "another-project" }, before, title.id, "mount:2"],
      [{ ...target, cardId: "another-card" }, before, title.id, "mount:2"],
      [target, before, body.id, "mount:2"],
      [target, before, null, "mount:2"],
      [target, { ...before, ratio: "1:1" }, title.id, "mount:2"],
      [target, before, title.id, "mount:3"],
      [target, before, title.id, "reopened-mount:2"],
    ] as const) {
      expect(() => applyPosterLayoutDraft(nextTarget, nextSizes, selected, revision, proposal, source)).toThrow("草稿已变化");
    }
    expect(before.layout.elements[0]).toEqual(title);
  });

  it("detects changes in text, geometry, style, background and layer order even with a reused revision", () => {
    const source = posterLayoutSource(target, sizes(), title.id, "mount:2")!;
    const changed = [
      (draft: PosterSizes) => { draft.layout.elements[0].text = "手动改后的标题"; },
      (draft: PosterSizes) => { draft.layout.elements[0].x += 1; },
      (draft: PosterSizes) => { draft.layout.elements[1].fontFamily = "serif"; },
      (draft: PosterSizes) => { draft.layout.background = "#000000"; },
      (draft: PosterSizes) => { draft.layout.width += 1; },
      (draft: PosterSizes) => { draft.layout.elements.reverse(); },
      (draft: PosterSizes) => { draft.layout.elements[0].hidden = true; },
      (draft: PosterSizes) => { Object.assign(draft.layout.elements[0], { locked: true }); },
    ];
    for (const mutate of changed) {
      const before = sizes();
      mutate(before);
      const snapshot = structuredClone(before);
      expect(() => applyPosterLayoutDraft(target, before, title.id, "mount:2", proposal, source)).toThrow("草稿已变化");
      expect(before).toEqual(snapshot);
    }
  });

  it("rejects an entire mixed proposal before applying its valid first patch", () => {
    const before = sizes();
    const source = posterLayoutSource(target, before, title.id, "mount:2")!;
    const snapshot = structuredClone(before);
    const invalidChanges = [
      { layerId: "body", patch: { text: "偷偷改字" } },
      { layerId: "body", patch: { url: "https://example.com/replacement.png" } },
      { layerId: "image", patch: { x: 24 } },
      { layerId: "missing", patch: { x: 24 } },
      { layerId: "block", patch: { fontSize: 80 } },
      { layerId: "body", patch: { x: 1080 } },
      { layerId: "body", patch: { width: Number.NaN } },
      { layerId: "body", patch: { opacity: 2 } },
      { layerId: "body", patch: {} },
      { layerId: "title", patch: { x: 100 } },
    ];
    for (const invalid of invalidChanges) {
      expect(() => applyPosterLayoutDraft(target, before, title.id, "mount:2", { ...proposal, changes: [proposal.changes[0], invalid] }, source)).toThrow();
      expect(before).toEqual(snapshot);
    }
  });

  it("rejects content, canvas-size, layer-order and media identity keys at any proposal boundary", () => {
    const before = sizes();
    const source = posterLayoutSource(target, before, title.id, "mount:2")!;
    for (const extra of [{ width: 720 }, { height: 1280 }, { elements: [] }, { text: "新文字" }, { assetId: "new-asset" }, { url: "https://example.com" }, { order: ["block", "title"] }]) {
      expect(() => applyPosterLayoutDraft(target, before, title.id, "mount:2", { ...proposal, ...extra }, source)).toThrow();
    }
    expect(before.layout.elements[0].text).toBe(title.text);
    expect(before.layout.elements[3]).toBe(image);
  });

  it("does not create a draft for a wrong card or a proposal with no actual change", () => {
    const before = sizes();
    const source = posterLayoutSource(target, before, title.id, "mount:2")!;
    for (const invalid of [
      { ...proposal, cardId: "another-card" },
      { kind: "poster_layout", cardId: target.cardId, changes: [] },
      { kind: "poster_layout", cardId: target.cardId, changes: [], background: before.layout.background },
      { kind: "poster_layout", cardId: target.cardId, changes: [{ layerId: title.id, patch: { fontSize: title.fontSize } }] },
    ]) expect(() => applyPosterLayoutDraft(target, before, title.id, "mount:2", invalid, source)).toThrow();
  });

  it.each([
    { ...image, id: title.id },
    { ...body, id: title.id, hidden: true },
    Object.assign({ ...body, id: title.id }, { locked: true }),
    { id: title.id, type: "rect", x: 20, y: 30, width: 50, height: 60 },
    { ...body, id: "block" },
    { ...image },
    { id: title.id, type: "unknown", x: 20, y: 30, width: 50, height: 60 },
  ] as PosterElement[])("rejects duplicate ids across every real layer before applying any valid patch %#", (duplicate) => {
    const before = sizes();
    const source = posterLayoutSource(target, before, title.id, "mount:2")!;
    const originalSource = structuredClone(source);
    // The otherwise-valid first title patch must not be applied before a later
    // image, hidden layer, locked layer or rectangle reveals an id collision.
    before.layout.elements.push(duplicate);
    const snapshot = structuredClone(before);
    expect(posterLayoutSource(target, before, title.id, "mount:2")).toBeNull();
    expect(() => applyPosterLayoutDraft(target, before, title.id, "mount:2", proposal, source)).toThrow("草稿已变化");
    expect(before).toEqual(snapshot);
    expect(source).toEqual(originalSource);
  });

  it.each(["", " \n\t ", undefined, null])("rejects an empty id even on a protected non-editable layer %#", (id) => {
    const before = sizes();
    const source = posterLayoutSource(target, before, title.id, "mount:2")!;
    const originalSource = structuredClone(source);
    before.layout.elements[3] = Object.assign({ ...before.layout.elements[3] }, { id }) as PosterElement;
    const snapshot = structuredClone(before);
    expect(posterLayoutSource(target, before, title.id, "mount:2")).toBeNull();
    expect(() => applyPosterLayoutDraft(target, before, title.id, "mount:2", proposal, source)).toThrow("草稿已变化");
    expect(before).toEqual(snapshot);
    expect(source).toEqual(originalSource);
  });
});

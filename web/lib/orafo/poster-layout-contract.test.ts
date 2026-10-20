import { describe, expect, it } from "vitest";
import { posterLayoutProposalSchema, projectXiaopaiPosterLayoutSource, validateXiaopaiPosterLayoutProposal, type XiaopaiPosterLayoutProposal, type XiaopaiPosterLayoutSource } from "./poster-layout-contract";

const source: XiaopaiPosterLayoutSource = {
  projectId: "project", cardId: "poster", revision: "session:1", ratio: "3:4", width: 1080, height: 1440,
  background: "#141414", selectedLayerId: "title",
  layers: [
    { id: "title", type: "text", text: "保持这段文案", x: 80, y: 100, width: 900, height: 200, fontSize: 72, color: "#ffffff" },
    { id: "block", type: "rect", x: 80, y: 900, width: 400, height: 100, color: "#111111" },
  ],
};
const proposal: XiaopaiPosterLayoutProposal = { kind: "poster_layout", cardId: "poster", background: "#102030", changes: [{ layerId: "title", patch: { x: 100, width: 850, fontSize: 64, textAlign: "center", fontWeight: 700, letterSpacing: 2, lineHeight: 1.4 } }, { layerId: "block", patch: { color: "#00aabb", opacity: 0.5 } }] };

describe("poster layout patch contract", () => {
  it("accepts a complete bounded multi-layer change without mutating its source", () => {
    const original = structuredClone(source);
    expect(validateXiaopaiPosterLayoutProposal(proposal, source)).toEqual(proposal);
    expect(source).toEqual(original);
  });
  it("accepts a background-only proposal and rejects a no-op", () => {
    expect(() => posterLayoutProposalSchema.parse({ kind: "poster_layout", cardId: "poster", changes: [] })).toThrow();
    expect(validateXiaopaiPosterLayoutProposal({ kind: "poster_layout", cardId: "poster", changes: [], background: "#ffffff" }, source).background).toBe("#ffffff");
    for (const value of [
      { kind: "poster_layout", cardId: "poster", changes: [] },
      { kind: "poster_layout", cardId: "poster", changes: [], background: source.background },
      { kind: "poster_layout", cardId: "poster", changes: [{ layerId: "title", patch: { fontSize: 72 } }] },
    ]) expect(() => validateXiaopaiPosterLayoutProposal(value, source)).toThrow();
  });
  it.each([
    { text: "偷改文案" }, { id: "new-id" }, { type: "rect" }, { url: "https://private.invalid" }, { assetId: "new-asset" },
    { hidden: true }, { locked: false }, { brandRef: {} }, { zIndex: 3 }, { x: -1 }, { width: 0 }, { opacity: 1.1 },
    { rotation: 181 }, { fontSize: 1025 }, { fontFamily: "url(secret)" }, { fontWeight: 700.5 }, { fontWeight: 99 },
    { letterSpacing: -21 }, { lineHeight: 4.1 }, { color: "#fff" }, { textAlign: "justify" }, { fontSize: NaN },
    {}, { width: undefined },
  ])("rejects an unknown key, empty patch or invalid bound %#", (patch) => {
    expect(() => validateXiaopaiPosterLayoutProposal({ ...proposal, changes: [{ layerId: "title", patch }] }, source)).toThrow();
  });
  it.each([
    { kind: "poster_layout", cardId: "another", changes: proposal.changes },
    { ...proposal, width: 1440 }, { ...proposal, ratio: "9:16" }, { ...proposal, layers: [] },
    { ...proposal, changes: [{ layerId: "unknown", patch: { color: "#aabbcc" } }] },
    { ...proposal, changes: [{ layerId: "block", patch: { fontSize: 42 } }] },
    { ...proposal, changes: [{ layerId: "title", patch: { x: 1000 } }] },
    { ...proposal, changes: [{ layerId: "title", patch: { y: 1300 } }] },
    { ...proposal, changes: [proposal.changes[0], proposal.changes[0]] },
    { ...proposal, changes: Array.from({ length: 41 }, (_, index) => ({ layerId: `layer-${index}`, patch: { color: "#000000" } })) },
  ])("rejects incomplete, ambiguous or out-of-board changes atomically %#", (value) => {
    expect(() => validateXiaopaiPosterLayoutProposal(value, source)).toThrow();
  });
  it("checks final combined frame instead of independent changed values", () => {
    const value = { ...proposal, changes: [{ layerId: "title", patch: { x: 108, width: 972, y: 144, height: 1296 } }] };
    expect(validateXiaopaiPosterLayoutProposal(value, source)).toEqual(value);
  });
  it("allows style-only editing of an existing out-of-board frame without silently moving it", () => {
    const outside = structuredClone(source); outside.layers[0].x = -100;
    expect(validateXiaopaiPosterLayoutProposal({ ...proposal, changes: [{ layerId: "title", patch: { fontSize: 64 } }] }, outside).changes).toHaveLength(1);
    expect(() => validateXiaopaiPosterLayoutProposal({ ...proposal, changes: [{ layerId: "title", patch: { width: 850 } }] }, outside)).toThrow();
  });
  it("projects all safe fields explicitly and excludes media, image identity and runtime extras", () => {
    const unsafe = structuredClone(source);
    Object.assign(unsafe, { url: "private-layout", layouts: "other-sizes" });
    Object.assign(unsafe.layers[0], { url: "private-image", assetId: "asset", brandRef: {}, hidden: true, locked: true, script: "execute" });
    Object.assign(unsafe.layers[1], { text: "NOT-RECT-TEXT", fontFamily: "NOT-RECT-FONT" });
    expect(projectXiaopaiPosterLayoutSource(unsafe)).toEqual(source);
  });
});

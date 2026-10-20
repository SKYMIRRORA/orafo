import { describe, expect, it } from "vitest";
import type { PosterElement, PosterLayout } from "../studio";
import { addSticker, applyTypeface, STUDIO_FONTS, STUDIO_STICKERS, stickerInk, typefaceId } from "./studio-packs";

const LICENSED_SYMBOLS = new Set([0x2605, 0x2600, 0x2601, 0x2665, 0x266a, 0x2713, 0x26a0, 0x25cf, 0x25c6, 0x273f]);

function board(background = "#141414"): PosterLayout {
  return { width: 1000, height: 500, background, elements: [] };
}

describe("studio packs", () => {
  it("offers the two typefaces that export can pin", () => {
    expect(STUDIO_FONTS.map((font) => font.id)).toEqual(["sans-serif", "serif"]);
    expect(typefaceId("Noto Serif CJK SC")).toBe("serif");
    expect(typefaceId("noto-sans-sc-v1")).toBe("sans-serif");
    expect(typefaceId("monospace")).toBeNull();
  });

  it("keeps sticker glyphs inside the licensed symbol set", () => {
    expect(STUDIO_STICKERS.map((sticker) => sticker.id)).toEqual(["star", "sun", "cloud", "heart", "note", "check", "alert", "dot", "diamond", "flower"]);
    for (const sticker of STUDIO_STICKERS) {
      expect([...sticker.glyph]).toHaveLength(1);
      expect(LICENSED_SYMBOLS.has(sticker.glyph.codePointAt(0) ?? 0)).toBe(true);
    }
  });

  it("places a sticker in the first free corner and a second one apart from it", () => {
    const first = addSticker(board(), "star", "sticker-1");
    expect(first.elements[0]).toEqual({
      id: "sticker-1", type: "text", x: 37, y: 17, width: 72, height: 72, opacity: 1, rotation: 0,
      text: "★", fontSize: 40, fontFamily: "sans-serif", color: "#f2f2f2", textAlign: "center", lineHeight: 1,
    });
    const second = addSticker(first, "heart", "sticker-2");
    expect(second.elements[1]).toMatchObject({ id: "sticker-2", text: "♥", x: 724, y: 17 });
    expect(first.elements).toHaveLength(1);
  });

  it("skips a corner already covered by another layer", () => {
    const title: PosterElement = { id: "title", type: "text", x: 0, y: 0, width: 200, height: 120, text: "标题" };
    const layout = addSticker({ ...board(), elements: [title] }, "sun", "sticker-1");
    expect(layout.elements[1]).toMatchObject({ text: "☀", x: 724, y: 17 });
  });

  it("still adds a sticker when every corner is covered", () => {
    const cover: PosterElement = { id: "cover", type: "rect", x: 0, y: 0, width: 1000, height: 500 };
    const layout = addSticker({ ...board(), elements: [cover] }, "cloud", "sticker-1");
    expect(layout.elements).toHaveLength(2);
    expect(layout.elements[1]).toMatchObject({ text: "☁", x: 37, y: 17 });
  });

  it("uses dark ink on a light board and ignores an unknown sticker", () => {
    expect(stickerInk("#ffffff")).toBe("#1a1a1a");
    expect(addSticker(board("#ffffff"), "dot", "sticker-1").elements[0].color).toBe("#1a1a1a");
    const layout = board();
    expect(addSticker(layout, "missing", "sticker-1")).toBe(layout);
    expect(addSticker(layout, "star", " ")).toBe(layout);
  });

  it("changes only text layers, and only to an exportable family", () => {
    const image: PosterElement = { id: "img", type: "image", x: 0, y: 0, width: 10, height: 10, assetId: "asset" };
    const block: PosterElement = { id: "block", type: "rect", x: 0, y: 0, width: 10, height: 10, color: "#333333" };
    const layout: PosterLayout = { ...board(), elements: [{ id: "title", type: "text", x: 0, y: 0, width: 10, height: 10, text: "标题", fontFamily: "sans-serif" }, block, image] };
    const next = applyTypeface(layout, "serif");
    expect(next.elements[0].fontFamily).toBe("serif");
    expect(next.elements[1]).toBe(block);
    expect(next.elements[2]).toBe(image);
    expect(applyTypeface(next, "serif")).toBe(next);
    expect(applyTypeface(layout, "monospace")).toBe(layout);
  });
});

import { describe, expect, it } from "vitest";
import { boardFace, emptyPictureLayout, stickerCardLayout, typefaceCardLayout } from "./board-modules";
import { STUDIO_STICKERS } from "./studio-packs";

describe("canvas board modules", () => {
  it("places an authorized sticker on a new square board", () => {
    const layout = stickerCardLayout(STUDIO_STICKERS[0].id, "layer-sticker");
    expect(layout.elements).toHaveLength(1);
    expect(layout.elements[0]).toMatchObject({ id: "layer-sticker", type: "text", text: "★", fontFamily: "sans-serif" });
    expect(boardFace(layout)?.text).toBe("★");
    expect(boardFace(emptyPictureLayout())).toBeNull();
  });

  it("writes serif text with the exportable family id", () => {
    const layout = typefaceCardLayout("serif", "layer-font", "  片名字幕  ");
    expect(layout.elements[0]).toMatchObject({ text: "片名字幕", fontFamily: "serif" });
    expect(boardFace(layout)?.fontFamily).toContain("Noto Serif");
  });
});

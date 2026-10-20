import type { PosterLayout } from "@/lib/studio";
import { addSticker, STUDIO_FONTS, STUDIO_STICKERS, type StudioFontId } from "./studio-packs";

export type BoardFace = {
  text: string;
  fontFamily: string;
};

export function emptyPictureLayout(): PosterLayout {
  return { width: 1080, height: 1080, background: "#1c1c1c", elements: [] };
}

export function stickerCardLayout(stickerId: string, elementId: string): PosterLayout {
  return addSticker(emptyPictureLayout(), stickerId, elementId);
}

export function typefaceCardLayout(fontId: StudioFontId, elementId: string, text: string): PosterLayout {
  const font = STUDIO_FONTS.find((item) => item.id === fontId) ?? STUDIO_FONTS[0];
  const sample = Array.from((text.trim() || font.sample)).slice(0, 40).join("");
  return {
    width: 1080,
    height: 1080,
    background: "#1c1c1c",
    elements: [{
      id: elementId,
      type: "text",
      x: 80,
      y: 390,
      width: 920,
      height: 280,
      opacity: 1,
      rotation: 0,
      text: sample,
      fontSize: sample.length > 8 ? 72 : 112,
      fontFamily: font.id,
      fontWeight: 500,
      lineHeight: 1.2,
      color: "#f4f4f4",
      textAlign: "center",
    }],
  };
}

export function boardFace(layout?: PosterLayout | null): BoardFace | null {
  const element = layout?.elements.find((item) => item.type === "text" && item.text?.trim());
  if (!element?.text) return null;
  const font = STUDIO_FONTS.find((item) => item.id === element.fontFamily);
  const sticker = STUDIO_STICKERS.some((item) => item.glyph === element.text);
  return {
    text: element.text,
    fontFamily: font?.preview ?? (sticker ? STUDIO_FONTS[0].preview : element.fontFamily ?? "sans-serif"),
  };
}

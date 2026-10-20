import type { PosterElement, PosterLayout } from "../studio";

/** Families the poster exporter and graphic packaging can pin to licensed Noto files. */
export const STUDIO_FONTS = [
  { id: "sans-serif", label: "无衬线", sample: "永和九年", exportName: "Noto Sans SC", preview: '"Noto Sans CJK SC", "Noto Sans SC", "PingFang SC", "Microsoft YaHei", sans-serif' },
  { id: "serif", label: "衬线", sample: "永和九年", exportName: "Noto Serif SC", preview: '"Noto Serif CJK SC", "Noto Serif SC", "Songti SC", "SimSun", serif' },
] as const;

export type StudioFontId = (typeof STUDIO_FONTS)[number]["id"];

/**
 * Single symbols present in the pinned Noto Sans SC and Noto Serif SC builds.
 * Full emoji outside those glyph ranges is intentionally absent.
 */
export const STUDIO_STICKERS = [
  { id: "star", glyph: "★", label: "星" },
  { id: "sun", glyph: "☀", label: "日" },
  { id: "cloud", glyph: "☁", label: "云" },
  { id: "heart", glyph: "♥", label: "心" },
  { id: "note", glyph: "♪", label: "音符" },
  { id: "check", glyph: "✓", label: "对勾" },
  { id: "alert", glyph: "⚠", label: "提示" },
  { id: "dot", glyph: "●", label: "圆点" },
  { id: "diamond", glyph: "◆", label: "菱形" },
  { id: "flower", glyph: "✿", label: "花" },
] as const;

export type StudioStickerId = (typeof STUDIO_STICKERS)[number]["id"];

const STICKER_SLOTS = [
  { x: 0.04, y: 0.04 },
  { x: 0.78, y: 0.04 },
  { x: 0.04, y: 0.78 },
  { x: 0.78, y: 0.78 },
  { x: 0.41, y: 0.04 },
  { x: 0.41, y: 0.78 },
  { x: 0.04, y: 0.41 },
  { x: 0.78, y: 0.41 },
] as const;

export function typefaceId(value?: string): StudioFontId | null {
  const name = (value ?? "").trim().toLowerCase();
  if (!name) return null;
  if (name.includes("serif") && !name.includes("sans")) return "serif";
  if (name.includes("sans")) return "sans-serif";
  return null;
}

export function stickerInk(background?: string): string {
  const hex = background && /^#[0-9a-fA-F]{6}$/.test(background) ? background : "#141414";
  const value = Number.parseInt(hex.slice(1), 16);
  const red = (value >> 16) & 255;
  const green = (value >> 8) & 255;
  const blue = value & 255;
  const luma = 0.2126 * red + 0.7152 * green + 0.0722 * blue;
  return luma > 160 ? "#1a1a1a" : "#f2f2f2";
}

export function applyTypeface(layout: PosterLayout, family: string): PosterLayout {
  if (family !== "sans-serif" && family !== "serif") return layout;
  let changed = false;
  const elements = layout.elements.map((element) => {
    if (element.type !== "text" || element.fontFamily === family) return element;
    changed = true;
    return { ...element, fontFamily: family };
  });
  return changed ? { ...layout, elements } : layout;
}

function stickerMetrics(layout: PosterLayout) {
  const limit = Math.min(layout.width, layout.height);
  let fontSize = Math.max(28, Math.min(160, Math.round(limit * 0.08)));
  let box = Math.round(fontSize * 1.8);
  if (box > limit) {
    box = limit;
    fontSize = Math.max(1, Math.min(1024, Math.floor(box / 1.8)));
  }
  return { fontSize, box };
}

function slotOrigin(layout: PosterLayout, slot: { x: number; y: number }, box: number) {
  return {
    x: Math.round(slot.x * Math.max(0, layout.width - box)),
    y: Math.round(slot.y * Math.max(0, layout.height - box)),
  };
}

function intersects(element: PosterElement, x: number, y: number, box: number) {
  return x < element.x + element.width && x + box > element.x && y < element.y + element.height && y + box > element.y;
}

export function addSticker(layout: PosterLayout, stickerId: string, id: string): PosterLayout {
  const sticker = STUDIO_STICKERS.find((item) => item.id === stickerId);
  if (!sticker || !id.trim()) return layout;
  if (!Number.isFinite(layout.width) || !Number.isFinite(layout.height) || layout.width < 1 || layout.height < 1) return layout;
  const metrics = stickerMetrics(layout);
  const spots = STICKER_SLOTS.map((slot) => slotOrigin(layout, slot, metrics.box));
  const free = spots.find((spot) => !layout.elements.some((element) => !element.hidden && intersects(element, spot.x, spot.y, metrics.box)));
  const spot = free ?? spots[0];
  const element: PosterElement = {
    id,
    type: "text",
    x: spot.x,
    y: spot.y,
    width: metrics.box,
    height: metrics.box,
    opacity: 1,
    rotation: 0,
    text: sticker.glyph,
    fontSize: metrics.fontSize,
    fontFamily: "sans-serif",
    color: stickerInk(layout.background),
    textAlign: "center",
    lineHeight: 1,
  };
  return { ...layout, elements: [...layout.elements, element] };
}

import type { PosterElement, PosterLayout } from "../studio";

export const POSTER_COUNTS = [1, 4, 6, 9] as const;

export const POSTER_RATIOS = ["16:9", "9:16", "1:1", "3:4", "4:5", "4:3", "2.35:1"] as const;

export type PosterRatio = (typeof POSTER_RATIOS)[number];

export const POSTER_RATIO_ERROR = "请选择 16:9、9:16、1:1、3:4、4:5、4:3 或 2.35:1";

export const POSTER_BOARDS: Record<PosterRatio, { width: number; height: number }> = {
  "16:9": { width: 1920, height: 1080 },
  "9:16": { width: 1080, height: 1920 },
  "1:1": { width: 1080, height: 1080 },
  "3:4": { width: 1080, height: 1440 },
  "4:5": { width: 1080, height: 1350 },
  "4:3": { width: 1440, height: 1080 },
  "2.35:1": { width: 1920, height: 817 },
};

export type PosterLayoutMap = Partial<Record<PosterRatio, PosterLayout>>;

export type PosterSizes = {
  ratio: PosterRatio | null;
  layout: PosterLayout;
  layouts: PosterLayoutMap;
};

export type PosterCount = (typeof POSTER_COUNTS)[number];

export type PosterPage = {
  role: "cover" | "page";
  title: string;
  prompt: string;
  caption: string;
};

export type PosterPlan = {
  title: string;
  points: string[];
  pages: PosterPage[];
};

export const POSTER_PLAN_REJECT = "方案没有读出来，可以再试一次";

const TITLE_MAX = 60;
const PROMPT_MAX = 1500;
const CAPTION_MAX = 200;
const POINT_MAX = 80;
const POINTS_MAX = 8;

function reject(): never {
  throw new Error(POSTER_PLAN_REJECT);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

function unwrap(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed.startsWith("```")) return trimmed;
  const fenced = trimmed.match(/^```(?:json)?[ \t]*\r?\n?([\s\S]*)\r?\n?```$/i);
  if (!fenced) reject();
  return fenced[1].trim();
}

function readString(value: unknown, max: number, required: boolean): string {
  if (value === undefined) {
    if (required) reject();
    return "";
  }
  if (typeof value !== "string") reject();
  const text = value.trim();
  if (text.length > max || (required && text.length === 0)) reject();
  return text;
}

function readPoints(value: unknown, count: PosterCount): string[] {
  if (value === undefined) {
    if (count !== 1) reject();
    return [];
  }
  if (!Array.isArray(value) || value.length > POINTS_MAX) reject();
  const points = value.map((item) => readString(item, POINT_MAX, false));
  if (count !== 1 && points.every((point) => point.length === 0)) reject();
  return points;
}

function readPages(value: unknown, count: PosterCount): PosterPage[] {
  if (!Array.isArray(value) || value.length !== count) reject();
  return value.map((item, index) => {
    if (!isRecord(item)) reject();
    const role = index === 0 ? "cover" : "page";
    if (item.role !== role) reject();
    return {
      role,
      title: readString(item.title, TITLE_MAX, false),
      prompt: readString(item.prompt, PROMPT_MAX, true),
      caption: readString(item.caption, CAPTION_MAX, false),
    };
  });
}

export function parsePosterPlan(raw: string, count: PosterCount): PosterPlan {
  let data: unknown;
  try {
    data = JSON.parse(unwrap(raw));
  } catch (error) {
    if (error instanceof Error && error.message === POSTER_PLAN_REJECT) throw error;
    reject();
  }
  if (!isRecord(data)) reject();
  return {
    title: readString(data.title, TITLE_MAX, count !== 1),
    points: readPoints(data.points, count),
    pages: readPages(data.pages, count),
  };
}

export type PosterTextKind = "title" | "body" | "caption";

export type TextLayerChange = {
  text?: string;
  fontSize?: number;
  fontFamily?: string;
  color?: string;
  textAlign?: string;
};

export type PosterTextChange = {
  id: string;
  before: string;
  after: string;
};

const TEXT_PRESETS: Record<PosterTextKind, { text: string; fontSize: number; textAlign: "left" | "center" | "right"; y: number; height: number }> = {
  title: { text: "标题", fontSize: 72, textAlign: "center", y: 0.08, height: 0.14 },
  body: { text: "正文", fontSize: 36, textAlign: "left", y: 0.36, height: 0.28 },
  caption: { text: "标签", fontSize: 24, textAlign: "center", y: 0.82, height: 0.1 },
};

const TEXT_ALIGNS = new Set(["left", "center", "right"]);
const HEX_COLOR = /^#[0-9a-fA-F]{6}$/;

function frame(layout: PosterLayout, yRatio: number, heightRatio: number) {
  return {
    x: layout.width * 0.08,
    y: layout.height * yRatio,
    width: layout.width * 0.84,
    height: layout.height * heightRatio,
  };
}

function validFontSize(value: unknown): value is number {
  return typeof value === "number" && Number.isFinite(value) && value >= 1 && value <= 30000;
}

function validColor(value: unknown): value is string {
  return typeof value === "string" && HEX_COLOR.test(value);
}

export function addTextLayer(layout: PosterLayout, kind: PosterTextKind, id: string, fontFamily?: string): PosterLayout {
  const preset = TEXT_PRESETS[kind];
  if (!preset || !id) return layout;
  const element: PosterElement = {
    id,
    type: "text",
    ...frame(layout, preset.y, preset.height),
    opacity: 1,
    rotation: 0,
    text: preset.text,
    fontSize: preset.fontSize,
    fontFamily: fontFamily === "serif" ? "serif" : "sans-serif",
    color: "#f5f5f5",
    textAlign: preset.textAlign,
  };
  return { ...layout, elements: [...layout.elements, element] };
}

export function updateTextLayer(layout: PosterLayout, id: string, change: TextLayerChange): PosterLayout {
  const index = layout.elements.findIndex((element) => element.id === id && element.type === "text");
  if (index < 0) return layout;
  const element = layout.elements[index];
  const next: PosterElement = { ...element };
  let changed = false;
  if (typeof change.text === "string" && change.text !== element.text) {
    next.text = change.text;
    changed = true;
  }
  if (validFontSize(change.fontSize) && change.fontSize !== element.fontSize) {
    next.fontSize = change.fontSize;
    changed = true;
  }
  if ((change.fontFamily === "sans-serif" || change.fontFamily === "serif") && change.fontFamily !== element.fontFamily) {
    next.fontFamily = change.fontFamily;
    changed = true;
  }
  if (validColor(change.color) && change.color !== element.color) {
    next.color = change.color;
    changed = true;
  }
  if (typeof change.textAlign === "string" && TEXT_ALIGNS.has(change.textAlign) && change.textAlign !== element.textAlign) {
    next.textAlign = change.textAlign as PosterElement["textAlign"];
    changed = true;
  }
  if (!changed) return layout;
  const elements = layout.elements.slice();
  elements[index] = next;
  return { ...layout, elements };
}

export function addBlock(layout: PosterLayout, id: string): PosterLayout {
  if (!id) return layout;
  const element: PosterElement = {
    id,
    type: "rect",
    x: layout.width * 0.08,
    y: layout.height * 0.72,
    width: layout.width * 0.28,
    height: layout.height * 0.08,
    opacity: 1,
    rotation: 0,
    color: "#3a3a3a",
  };
  return { ...layout, elements: [...layout.elements, element] };
}

function isPosterRatio(ratio: string): ratio is PosterRatio {
  return (POSTER_RATIOS as readonly string[]).includes(ratio);
}

export function posterRatio(layout: PosterLayout): PosterRatio | null {
  return POSTER_RATIOS.find((ratio) => POSTER_BOARDS[ratio].width === layout.width && POSTER_BOARDS[ratio].height === layout.height) ?? null;
}

function safeRect(width: number, height: number) {
  const margin = Math.min(width, height) * 0.08;
  return { x: margin, y: margin, width: Math.max(0, width - margin * 2), height: Math.max(0, height - margin * 2) };
}

function fitInSafeArea(element: PosterElement, source: PosterLayout, destWidth: number, destHeight: number): PosterElement {
  const src = safeRect(source.width, source.height);
  const dst = safeRect(destWidth, destHeight);
  const relX = src.width > 0 ? (element.x - src.x) / src.width : 0;
  const relY = src.height > 0 ? (element.y - src.y) / src.height : 0;
  let width = src.width > 0 ? (element.width / src.width) * dst.width : dst.width;
  let height = src.height > 0 ? (element.height / src.height) * dst.height : dst.height;
  if (width > dst.width) width = dst.width;
  if (height > dst.height) height = dst.height;
  if (width < 0.001) width = Math.min(0.001, dst.width);
  if (height < 0.001) height = Math.min(0.001, dst.height);
  let x = dst.x + relX * dst.width;
  let y = dst.y + relY * dst.height;
  if (x < dst.x) x = dst.x;
  if (y < dst.y) y = dst.y;
  if (x + width > dst.x + dst.width) x = dst.x + dst.width - width;
  if (y + height > dst.y + dst.height) y = dst.y + dst.height - height;
  return { ...element, x, y, width, height };
}

export function adaptLayout(layout: PosterLayout, ratio: string): PosterLayout {
  if (!isPosterRatio(ratio)) throw new Error(POSTER_RATIO_ERROR);
  const board = POSTER_BOARDS[ratio];
  return {
    width: board.width,
    height: board.height,
    background: typeof layout.background === "string" ? layout.background : "#141414",
    elements: layout.elements.map((element) => {
      if (element.type === "image") return { ...element, x: 0, y: 0, width: board.width, height: board.height };
      if (element.type === "text" || element.type === "rect") return fitInSafeArea(element, layout, board.width, board.height);
      const scaleX = layout.width > 0 ? board.width / layout.width : 1;
      const scaleY = layout.height > 0 ? board.height / layout.height : 1;
      return { ...element, x: element.x * scaleX, y: element.y * scaleY, width: element.width * scaleX, height: element.height * scaleY };
    }),
  };
}

export function selectPosterRatio(sizes: PosterSizes, ratio: string): PosterSizes {
  if (!isPosterRatio(ratio)) throw new Error(POSTER_RATIO_ERROR);
  if (ratio === sizes.ratio) return sizes;
  const layouts: PosterLayoutMap = { ...sizes.layouts };
  if (sizes.ratio) layouts[sizes.ratio] = sizes.layout;
  const layout = layouts[ratio] ?? adaptLayout(sizes.layout, ratio);
  delete layouts[ratio];
  return { ratio, layout, layouts };
}

export function editPosterText(sizes: PosterSizes, id: string, text: string): PosterSizes {
  return { ...sizes, layout: updateTextLayer(sizes.layout, id, { text }) };
}

export function posterTextChanges(saved: PosterLayout, draft: PosterLayout): PosterTextChange[] {
  return saved.elements.flatMap((element) => {
    if (element.type !== "text") return [];
    const next = draft.elements.find((item) => item.id === element.id && item.type === "text");
    if (!next || (next.text ?? "") === (element.text ?? "")) return [];
    return [{ id: element.id, before: element.text ?? "", after: next.text ?? "" }];
  });
}

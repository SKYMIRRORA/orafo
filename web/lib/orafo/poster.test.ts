import { describe, expect, it } from "vitest";
import type { PosterElement, PosterLayout } from "../studio";
import { adaptLayout, addBlock, addTextLayer, editPosterText, POSTER_COUNTS, POSTER_PLAN_REJECT, parsePosterPlan, posterTextChanges, selectPosterRatio, updateTextLayer, type PosterCount, type PosterPlan } from "./poster";

function plan(count: PosterCount, patch: Record<string, unknown> = {}): PosterPlan {
  return {
    title: "总标题",
    points: ["要点一"],
    pages: Array.from({ length: count }, (_, index) => ({
      role: index === 0 ? "cover" : "page",
      title: "页标题",
      prompt: `画面${index + 1}`,
      caption: "配文",
    })),
    ...patch,
  } as PosterPlan;
}

function text(count: PosterCount, patch: Record<string, unknown> = {}) {
  return JSON.stringify(plan(count, patch));
}

function rejection(raw: string, count: PosterCount) {
  try {
    parsePosterPlan(raw, count);
  } catch (error) {
    expect(error).toBeInstanceOf(Error);
    expect((error as Error).message).toBe(POSTER_PLAN_REJECT);
    return error as Error;
  }
  throw new Error("expected parsePosterPlan to throw");
}

describe("parsePosterPlan", () => {
  it("exports the four poster counts and the fixed rejection message", () => {
    expect(POSTER_COUNTS).toEqual([1, 4, 6, 9]);
    expect(POSTER_PLAN_REJECT).toBe("方案没有读出来，可以再试一次");
  });

  it("reads a JSON object and drops extra fields", () => {
    const raw = JSON.stringify({
      title: " 总标题 ",
      points: [" 要点一 ", "要点二"],
      mood: "忽略",
      pages: [
        { role: "cover", title: " 页标题 ", prompt: " 画面1 ", caption: " 配文 ", seed: 1 },
        { role: "page", title: "页标题", prompt: "画面2", caption: "配文", note: true },
        { role: "page", title: "页标题", prompt: "画面3", caption: "配文" },
        { role: "page", title: "页标题", prompt: "画面4", caption: "配文" },
      ],
    });
    const parsed = parsePosterPlan(raw, 4);
    expect(parsed).toEqual({
      ...plan(4),
      points: ["要点一", "要点二"],
    });
    expect(parsed).not.toHaveProperty("mood");
    expect(parsed.pages[0]).not.toHaveProperty("seed");
  });

  it("strips one optional json fence", () => {
    const body = text(4);
    for (const raw of [`\`\`\`json\n${body}\n\`\`\``, `\`\`\`JSON\r\n${body}\r\n\`\`\``, `\`\`\`\n${body}\n\`\`\``]) {
      expect(parsePosterPlan(`\n${raw}\n`, 4)).toEqual(plan(4));
    }
  });

  it("allows an empty title, points, and caption when count is 1", () => {
    expect(parsePosterPlan(JSON.stringify({ pages: [{ role: "cover", prompt: "  海边黄昏  " }] }), 1)).toEqual({
      title: "",
      points: [],
      pages: [{ role: "cover", title: "", prompt: "海边黄昏", caption: "" }],
    });
    expect(parsePosterPlan(text(1, { title: "", points: [], pages: [{ role: "cover", title: "", prompt: "海边", caption: "" }] }), 1)).toEqual({
      title: "",
      points: [],
      pages: [{ role: "cover", title: "", prompt: "海边", caption: "" }],
    });
  });

  it.each([4, 6, 9] as const)("requires %i pages, a cover, a title, and a point", (count) => {
    const parsed = parsePosterPlan(text(count), count);
    expect(parsed.pages).toHaveLength(count);
    expect(parsed.pages.map((page) => page.role)).toEqual(["cover", ...Array(count - 1).fill("page")]);
    expect(parsed.title).not.toBe("");
    expect(parsed.points.some((point) => point !== "")).toBe(true);
    expect(parsed.pages.every((page) => page.prompt !== "")).toBe(true);
  });

  it("rejects the wrong page count, missing pages, prose, and an empty string", () => {
    rejection(text(4, { pages: plan(4).pages.slice(0, 3) }), 4);
    rejection(text(6, { pages: plan(9).pages }), 6);
    rejection(JSON.stringify({ title: "总标题", points: ["要点一"] }), 4);
    rejection("这是一段散文，不是方案。", 1);
    rejection("", 1);
    rejection("   \n", 9);
  });

  it("rejects a fence whose contents are not an object", () => {
    for (const body of ["[]", '"hello"', "null", "12", "true"]) {
      rejection(`\`\`\`json\n${body}\n\`\`\``, 1);
    }
  });

  it("rejects unusable plans without echoing the model text", () => {
    const leak = "模型原文-余额不足-TOKEN-9f3a";
    const error = rejection(`供应商报错 ${leak}`, 4);
    expect(error.message).not.toContain(leak);
    expect(error.message).not.toContain("供应商");
    expect(String(error)).toBe(`Error: ${POSTER_PLAN_REJECT}`);
  });

  it("rejects a single blank prompt, a blank multi-page title, and points with no text", () => {
    rejection(text(1, { pages: [{ role: "cover", title: "", prompt: "  \t", caption: "" }] }), 1);
    rejection(text(4, { title: "  " }), 4);
    rejection(text(4, { points: [] }), 4);
    rejection(text(4, { points: ["  ", ""] }), 4);
    const pages = plan(9).pages.map((page, index) => (index === 5 ? { ...page, prompt: "" } : page));
    rejection(text(9, { pages }), 9);
  });

  it("rejects the wrong page role", () => {
    rejection(text(1, { pages: [{ role: "page", title: "", prompt: "海边", caption: "" }] }), 1);
    const swapped = plan(4).pages.map((page, index) => ({ ...page, role: index === 0 ? "page" : "cover" }));
    rejection(text(4, { pages: swapped }), 4);
  });

  it("keeps strings at the limit and rejects one character over it", () => {
    const title = "标".repeat(60);
    const prompt = "画".repeat(1500);
    const caption = "字".repeat(200);
    const point = "点".repeat(80);
    const pages = plan(4).pages.map((page, index) =>
      index === 1 ? { ...page, title, prompt, caption } : page,
    );
    expect(parsePosterPlan(text(4, { title, points: Array(8).fill(point), pages }), 4)).toMatchObject({
      title,
      points: Array(8).fill(point),
    });

    rejection(text(4, { title: `${title}多` }), 4);
    rejection(text(1, { pages: [{ role: "cover", prompt: `${prompt}多` }] }), 1);
    rejection(text(1, { pages: [{ role: "cover", prompt: "海边", caption: `${caption}多` }] }), 1);
    rejection(text(4, { points: [`${point}多`] }), 4);
    rejection(text(4, { points: Array(9).fill("要点") }), 4);
    const longPageTitle = plan(4).pages.map((page, index) => (index === 2 ? { ...page, title: `${title}多` } : page));
    rejection(text(4, { pages: longPageTitle }), 4);
  });
});

function board(): PosterLayout {
  return { width: 1000, height: 500, background: "#141414", elements: [] };
}

describe("poster layers", () => {
  it("adds 标题, 正文, and 标签 as text layers and leaves the picture out", () => {
    const layout = addTextLayer(addTextLayer(addTextLayer(board(), "title", "title-1"), "body", "body-1"), "caption", "caption-1");
    expect(layout.elements).toEqual([
      { id: "title-1", type: "text", x: 80, y: 40, width: 840, height: 70, opacity: 1, rotation: 0, text: "标题", fontSize: 72, fontFamily: "sans-serif", color: "#f5f5f5", textAlign: "center" },
      { id: "body-1", type: "text", x: 80, y: 180, width: 840, height: 140, opacity: 1, rotation: 0, text: "正文", fontSize: 36, fontFamily: "sans-serif", color: "#f5f5f5", textAlign: "left" },
      { id: "caption-1", type: "text", x: 80, y: 410, width: 840, height: 50, opacity: 1, rotation: 0, text: "标签", fontSize: 24, fontFamily: "sans-serif", color: "#f5f5f5", textAlign: "center" },
    ]);
    expect(layout.elements.some((element) => element.type === "image" || element.url || element.assetId || element.brandRef)).toBe(false);
  });

  it("updates text, size, color, and alignment without touching other layers", () => {
    const image: PosterElement = { id: "img", type: "image", x: 0, y: 0, width: 10, height: 10, assetId: "asset", url: "/api/v1/assets/asset/file" };
    const layout = { ...addTextLayer(board(), "title", "title-1"), elements: [...addTextLayer(board(), "title", "title-1").elements, image] };
    const next = updateTextLayer(layout, "title-1", { text: "新标题", fontSize: 80, color: "#ffffff", textAlign: "right" });
    expect(layout.elements[0].text).toBe("标题");
    expect(next.elements[0]).toMatchObject({ text: "新标题", fontSize: 80, color: "#ffffff", textAlign: "right" });
    expect(next.elements[0]).not.toHaveProperty("url");
    expect(next.elements[0]).not.toHaveProperty("assetId");
    expect(next.elements[0]).not.toHaveProperty("brandRef");
    expect(next.elements[1]).toEqual(image);
  });

  it("omits an invalid alignment, size, or color instead of defaulting them", () => {
    const layout = updateTextLayer(addTextLayer(board(), "body", "body-1"), "body-1", { textAlign: "center" });
    const next = updateTextLayer(layout, "body-1", { text: "改过", textAlign: "justify", fontSize: 0, color: "red" });
    expect(next.elements[0].text).toBe("改过");
    expect(next.elements[0].textAlign).toBe("center");
    expect(next.elements[0].fontSize).toBe(36);
    expect(next.elements[0].color).toBe("#f5f5f5");
    expect(updateTextLayer(addTextLayer(board(), "caption", "caption-1"), "missing", { textAlign: "left" }).elements[0].textAlign).toBe("center");
  });

  it("keeps new text on the two exportable typefaces", () => {
    expect(addTextLayer(board(), "title", "title-1", "serif").elements[0].fontFamily).toBe("serif");
    expect(addTextLayer(board(), "title", "title-2", "monospace").elements[0].fontFamily).toBe("sans-serif");
    const serif = updateTextLayer(addTextLayer(board(), "body", "body-1"), "body-1", { fontFamily: "serif" });
    expect(serif.elements[0].fontFamily).toBe("serif");
    const kept = updateTextLayer(serif, "body-1", { text: "改过", fontFamily: "monospace" });
    expect(kept.elements[0]).toMatchObject({ text: "改过", fontFamily: "serif" });
  });

  it("adds a color block as a rect with no picture fields or alignment", () => {
    const layout = addBlock(addTextLayer(board(), "title", "title-1"), "block-1");
    expect(layout.elements[1]).toEqual({ id: "block-1", type: "rect", x: 80, y: 360, width: 280, height: 40, opacity: 1, rotation: 0, color: "#3a3a3a" });
    expect(layout.elements[1]).not.toHaveProperty("url");
    expect(layout.elements[1]).not.toHaveProperty("assetId");
    expect(layout.elements[1]).not.toHaveProperty("brandRef");
    expect(layout.elements[1]).not.toHaveProperty("textAlign");
    expect(layout.elements[0].text).toBe("标题");
  });

  it("shows before and after only for text that was already on the card", () => {
    const saved = addTextLayer(addTextLayer(board(), "title", "title-1"), "body", "body-1");
    const typed = updateTextLayer(saved, "title-1", { text: "新标题", fontSize: 90, textAlign: "right" });
    expect(posterTextChanges(saved, typed)).toEqual([{ id: "title-1", before: "标题", after: "新标题" }]);
    const added = addTextLayer(typed, "caption", "caption-1");
    expect(posterTextChanges(saved, added)).toEqual([{ id: "title-1", before: "标题", after: "新标题" }]);
    expect(posterTextChanges(saved, updateTextLayer(saved, "body-1", { color: "#000000" }))).toEqual([]);
  });
});

const BOARDS: Record<string, [number, number]> = {
  "16:9": [1920, 1080],
  "9:16": [1080, 1920],
  "1:1": [1080, 1080],
  "3:4": [1080, 1440],
  "4:5": [1080, 1350],
  "4:3": [1440, 1080],
  "2.35:1": [1920, 817],
};

function squareBoard(): PosterLayout {
  return {
    width: 1080,
    height: 1080,
    background: "#141414",
    elements: [
      { id: "title", type: "text", x: 86.4, y: 86.4, width: 907.2, height: 151.2, text: "标题", fontSize: 72, color: "#f5f5f5", textAlign: "center" },
      { id: "caption", type: "text", x: 86.4, y: 885.6, width: 907.2, height: 108, text: "标签", fontSize: 24, color: "#dddddd", textAlign: "left" },
      { id: "block", type: "rect", x: 0, y: 0, width: 1080, height: 200, color: "#3a3a3a" },
      { id: "picture", type: "image", x: 0, y: 0, width: 1080, height: 1080, assetId: "77777777-7777-4777-8777-777777777776", url: "/api/v1/assets/77777777-7777-4777-8777-777777777776/file" },
    ],
  };
}

function insideSafeArea(element: PosterElement, width: number, height: number) {
  const margin = Math.min(width, height) * 0.08;
  expect(element.x).toBeGreaterThanOrEqual(margin - 0.01);
  expect(element.y).toBeGreaterThanOrEqual(margin - 0.01);
  expect(element.x + element.width).toBeLessThanOrEqual(width - margin + 0.01);
  expect(element.y + element.height).toBeLessThanOrEqual(height - margin + 0.01);
}

describe("poster sizes", () => {
  it("keeps text and rects inside the 9:16 safe area when a 1:1 board is copied", () => {
    const source = squareBoard();
    const before = structuredClone(source);
    const next = adaptLayout(source, "9:16");
    expect(source).toEqual(before);
    expect(next).not.toBe(source);
    expect(next.width).toBe(1080);
    expect(next.height).toBe(1920);
    expect(next.background).toBe("#141414");
    const title = next.elements.find((element) => element.id === "title")!;
    const caption = next.elements.find((element) => element.id === "caption")!;
    const block = next.elements.find((element) => element.id === "block")!;
    const picture = next.elements.find((element) => element.id === "picture")!;
    for (const element of [title, caption, block]) insideSafeArea(element, 1080, 1920);
    expect(title.y).toBeLessThan(caption.y);
    expect(title).toMatchObject({ text: "标题", fontSize: 72, color: "#f5f5f5", textAlign: "center" });
    expect(caption).toMatchObject({ text: "标签", fontSize: 24, color: "#dddddd", textAlign: "left" });
    expect(block.color).toBe("#3a3a3a");
    expect(title).not.toHaveProperty("url");
    expect(block).not.toHaveProperty("url");
    expect(picture).toMatchObject({ type: "image", x: 0, y: 0, width: 1080, height: 1920, assetId: source.elements[3].assetId, url: source.elements[3].url });
    expect(next.elements.filter((element) => element.type === "image")).toHaveLength(1);
    expect(adaptLayout({ width: 1080, height: 1080, elements: [] }, "4:5")).toMatchObject({ width: 1080, height: 1350, background: "#141414", elements: [] });
    expect(adaptLayout({ width: 1080, height: 1080, background: "#010203", elements: [] }, "4:3").background).toBe("#010203");
    for (const [ratio, [width, height]] of Object.entries(BOARDS)) {
      expect(adaptLayout(source, ratio)).toMatchObject({ width, height });
    }
  });

  it("leaves the other stored ratio unchanged when one ratio's text is edited", () => {
    const source = squareBoard();
    let sizes = selectPosterRatio({ ratio: "1:1", layout: source, layouts: {} }, "9:16");
    expect(sizes.layout.height).toBe(1920);
    expect(sizes.layouts["1:1"]?.elements.find((element) => element.id === "title")?.text).toBe("标题");
    sizes = editPosterText(sizes, "title", "竖版");
    expect(sizes.layout.elements.find((element) => element.id === "title")?.text).toBe("竖版");
    expect(sizes.layouts["1:1"]?.elements.find((element) => element.id === "title")?.text).toBe("标题");
    sizes = selectPosterRatio(sizes, "1:1");
    sizes = editPosterText(sizes, "title", "方版");
    expect(sizes.layout.elements.find((element) => element.id === "title")?.text).toBe("方版");
    expect(sizes.layouts["9:16"]?.elements.find((element) => element.id === "title")?.text).toBe("竖版");
    expect(selectPosterRatio(sizes, "9:16").layout.elements.find((element) => element.id === "title")?.text).toBe("竖版");
    expect(source.elements[0].text).toBe("标题");
  });

  it("rejects an unknown ratio with the fixed message", () => {
    expect(() => adaptLayout(squareBoard(), "21:9")).toThrow(new Error("请选择 16:9、9:16、1:1、3:4、4:5、4:3 或 2.35:1"));
  });
});

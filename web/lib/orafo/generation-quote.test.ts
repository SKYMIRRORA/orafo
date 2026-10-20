import { describe, expect, it } from "vitest";
import { filmQuoteItems, generationQuoteDetail, imageQuoteItems, sameGenerationQuote } from "./generation-quote";
import type { Project } from "@/lib/studio";
import { filmImageChannel } from "./film-image-capability";
import type { Capability } from "./runtime";

const project = { id: "p", title: "雨夜", kind: "agent", style: "电影写实", ratio: "16:9", prompt: "", cover: "", updatedAt: 1, favorite: false, script: { id: "script", title: "剧本", prompt: "", image: "" }, characters: [{ id: "girl", title: "女孩", prompt: "", image: "" }], scenes: [], shots: [{ id: "s1", title: "一", prompt: "门口", duration: 6, movement: "固定镜头", image: "", notes: "灯还没亮" }, { id: "s2", title: "二", prompt: "按键", duration: 4, movement: "固定镜头", image: "", notes: "" }] } as Project;

describe("generation quote requests", () => {
  it("quotes explicit Seedream reference pictures with zero inputs by the selected raw model and actual image sizes", () => {
    const capabilities: Capability[] = [{ id: "image.generate", available: true, model: "image-01" }, { id: "image.multireference", available: true, model: "doubao-seedream-5-0-pro-260628" }];
    const imageChannel = filmImageChannel(capabilities, "image.multireference", [0, 0]);
    const target = { ...project, scenes: [{ id: "office", title: "办公室", prompt: "", image: "" }] };
    const items = ["girl", "office"].map(id => ({ id, title: id, kind: "reference" as const, candidates: [], references: [], missingReferences: [] }));
    const pending = { kind: "reference" as const, ids: ["girl", "office"], imageChannel };
    const displayed = filmQuoteItems(target, pending, items, capabilities);
    expect(displayed).toEqual([{ modality: "image", calls: 1, model: "doubao-seedream-5-0-pro-260628", size: "864x1152" }, { modality: "image", calls: 1, model: "doubao-seedream-5-0-pro-260628", size: "1536x864" }]);
    expect(displayed.every(item => !item.model?.includes("（") && item.referenceImages === undefined)).toBe(true);
    expect(filmQuoteItems(target, pending, items, capabilities)).toEqual(displayed); // Confirmation refresh uses the identical frozen selection.
    expect(() => filmQuoteItems(target, pending, items, capabilities.map(cap => cap.id === "image.multireference" ? { ...cap, model: "changed-model" } : cap))).toThrow("模型已变化");
  });
  it("quotes a selected Seedream keyframe with its actual adopted references and keeps the legacy unselected default", () => {
    const capabilities: Capability[] = [{ id: "image.generate", available: true, model: "image-01" }, { id: "image.multireference", available: true, model: "doubao-seedream-5-0-pro-260628" }];
    const items = [{ id: "s1", title: "一", kind: "keyframe" as const, candidates: [], references: [{ entityId: "girl", assetId: "asset-girl", title: "女孩" }, { entityId: "actor2", assetId: "asset-actor2", title: "第二人物" }, { entityId: "office", assetId: "asset-office", title: "办公室" }], missingReferences: [] }];
    const imageChannel = filmImageChannel(capabilities, "image.multireference", [3]);
    expect(filmQuoteItems(project, { kind: "keyframe", ids: ["s1"], imageChannel }, items, capabilities)).toEqual([{ modality: "image", calls: 1, model: "doubao-seedream-5-0-pro-260628", size: "1536x864", referenceImages: 3 }]);
    expect(filmQuoteItems(project, { kind: "reference", ids: ["girl"] }, [], capabilities)).toEqual([{ modality: "image", calls: 1 }]);
    expect(filmQuoteItems(project, { kind: "keyframe", ids: ["s1"] }, items, capabilities)).toEqual([{ modality: "image", calls: 1, size: "1536x864", referenceImages: 3 }]);
  });
  it("prices each selected picture by its size and shared references", () => {
    expect(imageQuoteItems({ ratio: "16:9", count: 2, referenceImages: 0, cards: [{ kind: "shot" }, { kind: "script" }] })).toEqual([{ modality: "image", calls: 2 }]);
    expect(imageQuoteItems({ ratio: "9:16", count: 1, referenceImages: 2, cards: [{ kind: "character" }] })).toEqual([{ modality: "image", calls: 1, size: "864x1152", referenceImages: 2 }]);
  });

  it("prices a film batch from the shot that will actually be sent", () => {
    const items = [{ id: "s1", title: "一", kind: "video" as const, candidates: [], references: [], missingReferences: [] }, { id: "s2", title: "二", kind: "speech" as const, candidates: [], references: [], missingReferences: [] }];
    expect(filmQuoteItems(project, { kind: "video", ids: ["s1"] }, items, [{ id: "video.generate", available: true, model: "MiniMax-H3" }])).toEqual([{ modality: "video", calls: 1, durationSeconds: 6, resolution: "768P", firstFrame: true, model: "MiniMax-H3" }]);
    expect(() => filmQuoteItems(project, { kind: "speech", ids: ["s2"] }, items, [])).toThrow("先写台词");
    expect(filmQuoteItems(project, { kind: "speech", ids: ["s1"] }, items, [])).toEqual([{ modality: "speech", calls: 1, characters: 4 }]);
  });

  it("keeps the shown price and the fresh price comparable", () => {
    const quote = { version: "api-cost-2026-10-19", credits: 50, estimate: false, lines: [{ sku: "image.01", model: "image-01", calls: 2, perCall: 25, credits: 50 }] };
    expect(sameGenerationQuote(quote, { ...quote })).toBe(true);
    expect(sameGenerationQuote(quote, { ...quote, credits: 75 })).toBe(false);
    expect(generationQuoteDetail(quote)).toContain("api-cost-2026-10-19");
    expect(generationQuoteDetail({ ...quote, estimate: true, credits: 3 })).toContain("预估");
  });
});

import type { NodeKind, Project } from "@/lib/studio";
import type { FilmProductionItem } from "./film-production";
import { api, OrafoApiError } from "./http";
import { imageSize, videoControls, type Capability } from "./runtime";
import { filmImageChannel, type FilmImageChannel } from "./film-image-capability";

export type GenerationQuoteItem = {
  modality: "image" | "video" | "speech";
  calls: number;
  size?: string;
  referenceImages?: number;
  edit?: boolean;
  durationSeconds?: number;
  resolution?: string;
  characters?: number;
  firstFrame?: boolean;
  model?: string;
};

export type GenerationQuoteLine = { sku: string; model: string; calls: number; perCall: number; credits: number };
export type GenerationQuote = { version: string; credits: number; estimate: boolean; lines: GenerationQuoteLine[] };

export function sameGenerationQuote(left: GenerationQuote, right: GenerationQuote) {
  return left.version === right.version && left.credits === right.credits && left.estimate === right.estimate;
}

export function generationQuoteLabel(quote: GenerationQuote) {
  return `${quote.estimate ? "约 " : ""}${quote.credits} 积分`;
}

export function generationQuoteDetail(quote: GenerationQuote) {
  const hold = quote.estimate ? `按字符预估冻结 ${quote.credits} 积分，实扣以供应商计费字符为准` : `本次冻结 ${quote.credits} 积分`;
  return `${hold}。价目 ${quote.version}。确认失败退回这项冻结的积分。`;
}

export function imageQuoteItems(input: { ratio: string; count: number; referenceImages: number; cards: { kind: NodeKind }[]; model?: string }): GenerationQuoteItem[] {
  if (!Number.isSafeInteger(input.count) || input.count < 1 || input.count > 4) throw new Error("出图张数还不能报价");
  if (!Number.isSafeInteger(input.referenceImages) || input.referenceImages < 0 || input.referenceImages > 3) throw new Error("参考图最多 3 张");
  return input.cards.filter(card => card.kind !== "script").map(card => ({
    modality: "image" as const,
    calls: input.count,
    ...(input.model ? { model: input.model, size: imageSize(input.ratio, card.kind) } : {}),
    ...(input.referenceImages > 0 ? { size: imageSize(input.ratio, card.kind), referenceImages: input.referenceImages } : {}),
  }));
}

export function filmQuoteItems(project: Project, pending: { kind: FilmProductionItem["kind"]; ids: string[]; imageChannel?: FilmImageChannel }, items: FilmProductionItem[], capabilities: Capability[], videoModel?: string): GenerationQuoteItem[] {
  const model = videoModel || capabilities.find(item => item.id === "video.generate" && item.available)?.model;
  const referencesFor = (id: string) => items.find(item => item.id === id && item.kind === pending.kind)?.references.length ?? 0;
  const channel = pending.imageChannel && (pending.kind === "reference" || pending.kind === "keyframe") ? filmImageChannel(capabilities, pending.imageChannel.id, pending.ids.map(referencesFor)) : undefined;
  if (channel && channel.model !== pending.imageChannel!.model) throw new Error("本批图片模型已变化，请重新核对制作与报价");
  return pending.ids.map(id => {
    const shot = project.shots.find(item => item.id === id && item.kind !== "poster");
    if (pending.kind === "video") {
      const video = videoControls(project.ratio, shot?.duration ?? 5, model);
      return { modality: "video" as const, calls: 1, durationSeconds: video.durationSeconds, resolution: video.resolution, firstFrame: true, ...(model ? { model } : {}) };
    }
    if (pending.kind === "speech") {
      const characters = Array.from((shot?.notes ?? "").trim()).length;
      if (characters < 1) throw new Error("先写台词，这次还不能报价");
      return { modality: "speech" as const, calls: 1, characters };
    }
    const card = [...project.characters, ...project.scenes, ...project.shots].find(item => item.id === id);
    const kind: NodeKind = project.characters.some(item => item.id === id) ? "character" : project.scenes.some(item => item.id === id) ? "scene" : "shot";
    const references = referencesFor(id);
    const imageModel = channel ? capabilities.find(item => item.id === (channel.id ?? (references > 0 ? "image.multireference" : "image.generate")) && item.available)?.model : undefined;
    if (!card) throw new Error("要报价的画面已经不在项目里");
    return { modality: "image" as const, calls: 1, ...(imageModel ? { model: imageModel, size: imageSize(project.ratio, kind) } : {}), ...(references > 0 ? { size: imageSize(project.ratio, kind), referenceImages: references } : {}) };
  });
}

export async function quoteGeneration(items: GenerationQuoteItem[]): Promise<GenerationQuote> {
  if (!items.length) throw new Error("这次还没有可报价的生成");
  const quote = await api.request<GenerationQuote>("POST", "/billing/quote", { items });
  if (!quote || quote.version !== "api-cost-2026-10-19" || !Number.isSafeInteger(quote.credits) || quote.credits < 1 || !Array.isArray(quote.lines) || !quote.lines.length) {
    throw new Error("报价没有读全，请再试一次");
  }
  return quote;
}

export function quoteError(error: unknown) {
  if (error instanceof OrafoApiError && error.message.trim()) return error.message;
  if (error instanceof Error && error.message.trim() && !error.message.includes("fetch")) return error.message;
  return "这次还不能报价，请再试一次";
}

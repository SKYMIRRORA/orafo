import { z } from "zod";
import type { CreativeToolReceipt } from "./creative-tools";
import { CreativeToolNotSubmittedError } from "./creative-tools";
import { quoteGeneration, type GenerationQuote, type GenerationQuoteItem } from "./generation-quote";
import { OrafoApiError } from "./http";
import { createImageRun, getCapabilities, getRun, imageSize, type Capability, type ImageCapabilityId, type RunRow } from "./runtime";

export type CreativeToolImageQuote = {
  operationId: string;
  profile: "chibi-maker" | "image-to-anime";
  projectId: string;
  branchId: string;
  targetObjectId: string;
  goal: string;
  size: string;
  referenceAssetIds: string[];
  imageCapabilityId: ImageCapabilityId;
  model: string;
  quote: GenerationQuote;
};
export type CreativeToolImagePending = CreativeToolImageQuote & { runId: string };
export type CreativeToolImageConfirmation = { state: "submitted"; run: RunRow } | { state: "quote_changed"; quote: CreativeToolImageQuote };
type Deps = { quote: typeof quoteGeneration; capabilities: typeof getCapabilities; create: typeof createImageRun; read: typeof getRun };
const defaults: Deps = { quote: quoteGeneration, capabilities: getCapabilities, create: createImageRun, read: getRun };

const uuid = z.string().uuid();
const quoteSchema = z.object({ version: z.literal("api-cost-2026-10-19"), credits: z.number().int().positive(), estimate: z.literal(false), lines: z.array(z.object({ sku: z.string().min(1), model: z.string().min(1), calls: z.literal(1), perCall: z.number().int().positive(), credits: z.number().int().positive() })).length(1) });
const pendingSchema = z.object({
  operationId: uuid, profile: z.enum(["chibi-maker", "image-to-anime"]), projectId: uuid, branchId: uuid, targetObjectId: uuid,
  goal: z.string().min(1).max(24000), size: z.enum(["1536x864", "864x1536", "1024x1024", "1152x864", "864x1152"]),
  referenceAssetIds: z.array(uuid).max(1), imageCapabilityId: z.enum(["image.generate", "image.multireference"]), model: z.string().min(1).max(120), quote: quoteSchema, runId: uuid,
}).strict().superRefine((value, ctx) => {
  const reference = value.profile === "image-to-anime";
  const line = value.quote.lines[0];
  if (value.referenceAssetIds.length !== (reference ? 1 : 0) || value.imageCapabilityId !== (reference ? "image.multireference" : "image.generate") || line.model !== value.model || line.credits !== value.quote.credits || line.perCall !== line.credits) ctx.addIssue({ code: z.ZodIssueCode.custom, message: "原图片请求与已审阅报价不一致" });
});

export class CreativeToolImageUnknownError extends Error {
  readonly runId: string;
  constructor(runId: string) {
    super("原图片任务结果待核对，请读取原任务；不会再次生成或自动采用。");
    this.name = "CreativeToolImageUnknownError";
    this.runId = runId;
  }
}

function capabilityModel(capabilities: readonly Capability[], id: ImageCapabilityId) {
  const model = capabilities.find(capability => capability.id === id && capability.available)?.model?.trim();
  if (!model) throw new Error("对应图片模型尚未配置，当前没有提交制作。");
  return model;
}

function quoteItem(input: Pick<CreativeToolImageQuote, "size" | "model" | "referenceAssetIds">): GenerationQuoteItem {
  return { modality: "image", calls: 1, size: input.size, model: input.model, ...(input.referenceAssetIds.length ? { referenceImages: input.referenceAssetIds.length } : {}) };
}

function checkedQuote(quote: GenerationQuote, model: string) {
  const parsed = quoteSchema.safeParse(quote);
  const line = parsed.success ? parsed.data.lines[0] : undefined;
  if (!parsed.success || !line || line.model !== model || line.credits !== parsed.data.credits || line.perCall !== line.credits) throw new Error("图片报价的模型、数量或积分无法核对，没有提交制作。");
  return parsed.data;
}

/** Follows the ordinary image quote protocol. It neither creates a Run nor adopts a result. */
export async function quoteCreativeToolImage(receipt: CreativeToolReceipt, capabilities: readonly Capability[], deps: Pick<Deps, "quote"> = defaults): Promise<CreativeToolImageQuote> {
  if (receipt.state !== "prepared" || receipt.profile !== "chibi-maker" && receipt.profile !== "image-to-anime" || !receipt.generationPrompt.trim()) throw new Error("先完成 Q 版人物或图片动漫化的工程准备，再读取图片报价。");
  [receipt.operationId, receipt.projectId, receipt.branchId, receipt.targetEntityId].forEach(value => uuid.parse(value));
  const reference = receipt.profile === "image-to-anime";
  if (reference && !receipt.referenceAssetId) throw new Error("原参考图片身份缺失，没有提交制作。");
  const imageCapabilityId: ImageCapabilityId = reference ? "image.multireference" : "image.generate";
  const model = capabilityModel(capabilities, imageCapabilityId);
  const ratio = receipt.request.ratio;
  if (typeof ratio !== "string" || !["16:9", "9:16", "1:1", "4:3", "3:4"].includes(ratio)) throw new Error("原工程画幅无法核对，请重新读取原准备回执。");
  const binding = { operationId: receipt.operationId, profile: receipt.profile, projectId: receipt.projectId, branchId: receipt.branchId, targetObjectId: receipt.targetEntityId, goal: receipt.generationPrompt, size: imageSize(ratio, "shot"), referenceAssetIds: reference ? [uuid.parse(receipt.referenceAssetId)] : [], imageCapabilityId, model };
  return { ...binding, quote: checkedQuote(await deps.quote([quoteItem(binding)]), model) };
}

/** Save this original identity durably before showing the explicit confirmation action. */
export function createCreativeToolImagePending(quoted: CreativeToolImageQuote, runId: string): CreativeToolImagePending {
  return pendingSchema.parse({ ...quoted, runId });
}

export function parseCreativeToolImagePending(value: unknown): CreativeToolImagePending {
  return pendingSchema.parse(value);
}

function sameQuote(left: GenerationQuote, right: GenerationQuote) {
  return left.version === right.version && left.credits === right.credits && left.estimate === right.estimate && left.lines.length === right.lines.length && left.lines.every((line, index) => {
    const next = right.lines[index];
    return line.sku === next.sku && line.model === next.model && line.calls === next.calls && line.perCall === next.perCall && line.credits === next.credits;
  });
}

function matchRun(run: RunRow, pending: CreativeToolImagePending): RunRow {
  if (run.id !== pending.runId || run.modality !== "image" || run.scope.projectId !== pending.projectId || run.scope.branchId !== pending.branchId || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== pending.targetObjectId || run.goal !== pending.goal || run.size !== pending.size || run.imageCapabilityId !== pending.imageCapabilityId || JSON.stringify(run.referenceAssetIds ?? []) !== JSON.stringify(pending.referenceAssetIds)) throw new CreativeToolImageUnknownError(pending.runId);
  return run;
}

export async function readCreativeToolImage(pending: CreativeToolImagePending, deps: Pick<Deps, "read"> = defaults): Promise<RunRow> {
  const validated = parseCreativeToolImagePending(pending);
  return matchRun(await deps.read(validated.runId), validated);
}

/** Call only for a newly confirmed original pending request. Recovery calls readCreativeToolImage. */
export async function confirmCreativeToolImage(pending: CreativeToolImagePending, deps: Deps = defaults): Promise<CreativeToolImageConfirmation> {
  const original = parseCreativeToolImagePending(pending);
  let model: string;
  let fresh: GenerationQuote;
  try {
    model = capabilityModel(await deps.capabilities(), original.imageCapabilityId);
    fresh = checkedQuote(await deps.quote([quoteItem({ ...original, model })]), model);
  } catch (error) {
    throw new CreativeToolNotSubmittedError(original.runId, "image-preflight", error);
  }
  const changed = { ...original, model };
  if (model !== original.model || !sameQuote(original.quote, fresh)) {
    const { runId: _runId, ...quoted } = changed;
    return { state: "quote_changed", quote: { ...quoted, quote: fresh } };
  }
  try {
    const run = await deps.create({ id: original.runId, projectId: original.projectId, branchId: original.branchId, targetObjectId: original.targetObjectId, goal: original.goal, size: original.size, referenceAssetIds: [...original.referenceAssetIds], imageCapabilityId: original.imageCapabilityId });
    return { state: "submitted", run: matchRun(run, original) };
  } catch (error) {
    try { return { state: "submitted", run: await readCreativeToolImage(original, deps) }; }
    catch (readError) {
      if (error instanceof OrafoApiError && error.status >= 400 && error.status < 500 && ![408, 429].includes(error.status) && readError instanceof OrafoApiError && readError.status === 404) throw new CreativeToolNotSubmittedError(original.runId, "image-admission", error);
      throw new CreativeToolImageUnknownError(original.runId);
    }
  }
}

import { z } from "zod";
import type { Capability } from "./runtime";
import { api, OrafoApiError, type Http } from "./http";

export const CREATIVE_TOOL_IDS = ["ai-animation", "script-to-animation", "image-to-anime", "chibi-maker", "ugc-video", "ai-ads", "ai-film-maker", "ai-influencer", "video-smoothing", "video-upscaler"] as const;
export type CreativeToolId = typeof CREATIVE_TOOL_IDS[number];
export type ProjectCreativeToolId = Exclude<CreativeToolId, "video-smoothing" | "video-upscaler">;
export type CreativeToolGroup = "animation" | "marketing" | "video";
export type CreativeToolInputField = "prompt" | "script" | "subject" | "product" | "audience" | "sellingPoints" | "callToAction" | "referenceAssetId";
export type CreativeToolField = { key: CreativeToolInputField; label: string; placeholder: string; required?: boolean; maxLength?: number; kind?: "asset" | "script" };
export type CreativeToolDefinition = {
  id: CreativeToolId;
  name: string;
  englishName: string;
  group: CreativeToolGroup;
  summary: string;
  result: string;
  defaultStyle: string;
  defaultRatio: string;
  defaultDuration: 30 | 60 | 90;
  fields: readonly CreativeToolField[];
  requiredCapabilities: readonly string[];
  steps: readonly string[];
  boundaries: readonly string[];
};

const concept: CreativeToolField = { key: "prompt", label: "创作要求", placeholder: "描述主角、发生的事、想让观众感受到什么。", required: true, maxLength: 2000 };
const subject: CreativeToolField = { key: "subject", label: "人物设定", placeholder: "外观、服装、性格，以及必须保留的识别点。", required: true, maxLength: 1000 };
const product: CreativeToolField = { key: "product", label: "产品或服务", placeholder: "名称、实际用途，以及已确认的产品事实。", required: true, maxLength: 1200 };
const audience: CreativeToolField = { key: "audience", label: "给谁看", placeholder: "目标观众、使用场景和发布平台。", maxLength: 400 };
const sellingPoints: CreativeToolField = { key: "sellingPoints", label: "核心卖点", placeholder: "只写有依据的卖点；没有依据的数据不要填写。", required: true, maxLength: 1200 };
const callToAction: CreativeToolField = { key: "callToAction", label: "结尾引导", placeholder: "例如了解详情、参与活动，或只留下品牌印象。", maxLength: 300 };
const optionalConcept: CreativeToolField = { ...concept, required: false };
const storySteps = ["保存创作要求", "审阅剧本与分镜", "逐项制作并核对画面", "制作视频与声音", "时间线与成片检查"];
const imageSteps = ["保存人物与画面要求", "确认模型和报价", "生成未采用候选", "人工核对与采用"];
const manualBoundaries = ["准备工程不调用模型；开始制作时仍需确认原报价。", "生成结果先成为候选，采用、首帧和成片检查分别完成。"];

export const CREATIVE_TOOLS: readonly CreativeToolDefinition[] = [
  { id: "ai-animation", name: "AI 动画", englishName: "AI Animation", group: "animation", summary: "从故事想法开始，组织角色、场景和动画分镜。", result: "可继续制作的动画工程", defaultStyle: "手绘动画", defaultRatio: "16:9", defaultDuration: 30, fields: [concept], requiredCapabilities: ["text.generate", "image.generate", "video.generate"], steps: storySteps, boundaries: manualBoundaries },
  { id: "script-to-animation", name: "剧本转动画", englishName: "Script to Animation", group: "animation", summary: "保留原剧本，再按动画制作拆解画面与声音。", result: "带原剧本的动画工程", defaultStyle: "手绘动画", defaultRatio: "16:9", defaultDuration: 30, fields: [{ key: "script", label: "原剧本", placeholder: "粘贴已有剧本；人物、对白和结局按原文保留。", required: true, maxLength: 20000, kind: "script" }, optionalConcept], requiredCapabilities: ["text.generate", "image.generate", "video.generate"], steps: storySteps, boundaries: ["原剧本与制作要求分别保存，不把制作提示词写进权威正文。", ...manualBoundaries] },
  { id: "image-to-anime", name: "图片动漫化", englishName: "Image to Anime", group: "animation", summary: "把已上传图片作为真实参考，制作动漫风格的新候选。", result: "引用原图的动漫化图像工程", defaultStyle: "赛璐璐", defaultRatio: "1:1", defaultDuration: 30, fields: [{ key: "referenceAssetId", label: "参考原图", placeholder: "选择已上传的图片原件", required: true, kind: "asset" }, { ...optionalConcept, placeholder: "例如保留人物五官、服装和构图，转换为赛璐璐风格。" }], requiredCapabilities: ["image.multireference"], steps: ["选择已授权原图", "保存风格与保留项", "确认参考图模型和报价", "生成并审阅动漫化候选"], boundaries: ["原图保持原件身份，新画面不覆盖原图。", "参考生成不保证像素级保真，需核对人物与构图。", ...manualBoundaries] },
  { id: "chibi-maker", name: "Q 版人物", englishName: "Chibi Maker", group: "animation", summary: "明确头身比、轮廓和识别点，制作原创 Q 版角色。", result: "Q 版人物图像工程", defaultStyle: "3D 动画", defaultRatio: "1:1", defaultDuration: 30, fields: [subject, optionalConcept], requiredCapabilities: ["image.generate"], steps: imageSteps, boundaries: ["Q 版造型仍需逐图核对；不自动保证跨图一致性。", ...manualBoundaries] },
  { id: "ugc-video", name: "种草口播视频", englishName: "UGC Video", group: "marketing", summary: "围绕真实产品事实，组织口播、演示和结尾引导。", result: "带口播与产品要求的竖屏视频工程", defaultStyle: "电影写实", defaultRatio: "9:16", defaultDuration: 30, fields: [product, audience, optionalConcept, callToAction], requiredCapabilities: ["text.generate", "image.generate", "video.generate", "audio.tts"], steps: storySteps, boundaries: ["口播文案不冒充真实用户体验、评价或代言。", "声音与画面分别制作，不承诺已实现精确口型同步。", ...manualBoundaries] },
  { id: "ai-ads", name: "AI 广告", englishName: "AI Ads", group: "marketing", summary: "从产品事实、受众和卖点制作广告方案与镜头。", result: "广告视频制作工程", defaultStyle: "商业广告", defaultRatio: "9:16", defaultDuration: 30, fields: [product, sellingPoints, audience, callToAction, optionalConcept], requiredCapabilities: ["text.generate", "image.generate", "video.generate"], steps: storySteps, boundaries: ["产品外观、文案与卖点需人工核对，不能把生成图当产品实拍。", ...manualBoundaries] },
  { id: "ai-film-maker", name: "AI 电影短片", englishName: "AI Film Maker", group: "marketing", summary: "将故事、表演意图和镜头语言组织成电影短片工程。", result: "电影短片制作工程", defaultStyle: "电影写实", defaultRatio: "16:9", defaultDuration: 90, fields: [concept], requiredCapabilities: ["text.generate", "image.generate", "video.generate"], steps: storySteps, boundaries: ["本入口按短片工程制作；片长不代表长片制作或连续性质量已验收。", ...manualBoundaries] },
  { id: "ai-influencer", name: "虚拟网红", englishName: "AI Influencer", group: "marketing", summary: "建立原创虚拟人物、内容定位和首条内容的制作要求。", result: "带人物设定的内容制作工程", defaultStyle: "电影写实", defaultRatio: "9:16", defaultDuration: 30, fields: [subject, audience, concept], requiredCapabilities: ["text.generate", "image.generate", "video.generate"], steps: storySteps, boundaries: ["人物身份与造型需人工核对；不自动运营账号或对外发布。", "参考人物和声音的使用权由制作方确认。", ...manualBoundaries] },
  { id: "video-smoothing", name: "视频补帧", englishName: "AI Video Smoothing", group: "video", summary: "使用已配置的 AI 补帧引擎，提高真实视频的帧率。", result: "保留来源的新视频文件", defaultStyle: "电影写实", defaultRatio: "16:9", defaultDuration: 30, fields: [], requiredCapabilities: ["video.interpolate"], steps: ["选择视频原件", "核对帧率与引擎", "处理并回读原任务", "检查新文件"], boundaries: ["未配置 AI 引擎时保持不可用。", "不以复制帧或常规转码冒充 AI 补帧。"] },
  { id: "video-upscaler", name: "视频超分", englishName: "Video Upscaler", group: "video", summary: "使用已配置的 AI 超分引擎，放大并重建视频画面。", result: "保留来源的新视频文件", defaultStyle: "电影写实", defaultRatio: "16:9", defaultDuration: 30, fields: [], requiredCapabilities: ["video.upscale"], steps: ["选择视频原件", "核对倍率与引擎", "处理并回读原任务", "检查细节与新文件"], boundaries: ["未配置 AI 引擎时保持不可用。", "不以普通缩放冒充 AI 超分；重建细节需人工检查。"] },
];

export function getCreativeTool(id: string): CreativeToolDefinition | undefined {
  return CREATIVE_TOOLS.find(tool => tool.id === id);
}

export function isProjectCreativeTool(id: CreativeToolId): id is ProjectCreativeToolId {
  return id !== "video-smoothing" && id !== "video-upscaler";
}

export function creativeToolCapabilityGaps(tool: CreativeToolDefinition, capabilities?: readonly Capability[]): string[] {
  if (!capabilities) return [...tool.requiredCapabilities];
  return tool.requiredCapabilities.filter(id => !capabilities.some(capability => capability.id === id && capability.available));
}

const uuid = z.string().uuid("请选择有效的原件");
const text = (max: number) => z.string().max(max, `最多填写 ${max} 个字符`).optional();
const inputSchema = z.object({
  profile: z.enum(CREATIVE_TOOL_IDS),
  title: text(60),
  prompt: text(2000),
  script: text(20000),
  subject: text(1000),
  product: text(1200),
  audience: text(400),
  sellingPoints: text(1200),
  callToAction: text(300),
  referenceAssetId: uuid.optional(),
  sourceProjectId: uuid.optional(),
  sourceBranchId: uuid.optional(),
  sourceEntityId: uuid.optional(),
  ratio: z.enum(["16:9", "9:16", "1:1", "3:4", "4:3"]).optional(),
  style: z.enum(["电影写实", "手绘动画", "3D 动画", "超现实", "商业广告", "吉卜力", "水墨国风", "赛璐璐", "粘土定格", "像素游戏"]).optional(),
  durationSeconds: z.union([z.literal(30), z.literal(60), z.literal(90)]).optional(),
}).strict().superRefine((value, ctx) => {
  const tool = getCreativeTool(value.profile)!;
  for (const field of tool.fields) {
    if (field.required && !value[field.key]?.trim()) ctx.addIssue({ code: z.ZodIssueCode.custom, path: [field.key], message: `请填写${field.label}` });
  }
  if (value.profile === "image-to-anime") {
    for (const key of ["sourceProjectId", "sourceBranchId", "sourceEntityId"] as const) {
      if (!value[key]) ctx.addIssue({ code: z.ZodIssueCode.custom, path: [key], message: "请从原工程选择参考图片，保留原分支与节点身份" });
    }
  } else if (value.referenceAssetId || value.sourceProjectId || value.sourceBranchId || value.sourceEntityId) {
    ctx.addIssue({ code: z.ZodIssueCode.custom, message: "参考原图身份只用于图片动漫化，请在对应工具选择图片" });
  }
});

export type CreativeToolInput = z.input<typeof inputSchema>;
export type CreativeToolPlan = Omit<z.output<typeof inputSchema>, "profile" | "title" | "prompt" | "style" | "ratio" | "durationSeconds"> & {
  profile: ProjectCreativeToolId;
  title: string;
  prompt: string;
  style: NonNullable<z.output<typeof inputSchema>["style"]>;
  ratio: NonNullable<z.output<typeof inputSchema>["ratio"]>;
  durationSeconds?: 30 | 60 | 90;
};

/** Validate before an operation identity is allocated. No source text is truncated. */
export function buildCreativeToolPlan(input: CreativeToolInput): CreativeToolPlan {
  const value = inputSchema.parse(input);
  if (!isProjectCreativeTool(value.profile)) throw new Error("视频增强需要选择原视频并使用专用处理入口。");
  const tool = getCreativeTool(value.profile)!;
  return { ...value, profile: value.profile, title: value.title?.trim() || tool.name, prompt: value.prompt?.trim() ?? "", style: value.style ?? inputSchema.shape.style.parse(tool.defaultStyle)!, ratio: value.ratio ?? inputSchema.shape.ratio.parse(tool.defaultRatio)!, durationSeconds: value.profile === "chibi-maker" || value.profile === "image-to-anime" ? undefined : value.durationSeconds ?? tool.defaultDuration };
}

export function validateCreativeToolInput(input: unknown) {
  return inputSchema.safeParse(input);
}

export type CreativeToolPreparationRequest = CreativeToolPlan & { operationId: string };
export type CreativeToolStep = { id: string; label: string; action: string; entityId: string; status: "ready" | "blocked" | "pending"; reason?: string };
export type CreativeToolReceipt = {
  schemaVersion: 1;
  operationId: string;
  profile: ProjectCreativeToolId;
  projectId: string;
  branchId: string;
  targetEntityId: string;
  scriptDocumentId?: string;
  state: "prepared" | "requires_input";
  steps: CreativeToolStep[];
  generationPrompt: string;
  referenceAssetId?: string;
  request: Record<string, unknown>;
};
type Transport = Pick<Http, "request">;

export class CreativeToolOutcomeUnknownError extends Error {
  readonly operationId: string;
  constructor(operationId: string) {
    super("原操作结果尚未确认，请保留请求并读取原回执；不会重复创建或制作。");
    this.name = "CreativeToolOutcomeUnknownError";
    this.operationId = operationId;
  }
}

/** Positive evidence that no preparation or model admission was made for this ID. */
export class CreativeToolNotSubmittedError extends Error {
  readonly operationId: string;
  readonly stage: "prepare" | "image-preflight" | "image-admission";
  readonly notSubmitted = true;
  readonly cause: unknown;
  constructor(operationId: string, stage: CreativeToolNotSubmittedError["stage"], cause?: unknown) {
    super("这次请求没有提交执行，可以检查材料或报价后再试。");
    this.name = "CreativeToolNotSubmittedError";
    this.operationId = operationId;
    this.stage = stage;
    this.cause = cause;
  }
}

type CreativeToolJournalEnvironment = { storage?: Pick<Storage, "getItem" | "setItem" | "removeItem">; locks?: Pick<LockManager, "request"> };
function journalIdentity(value: unknown) {
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error("原操作记录无法核对，请保留记录。");
  const record = value as { operationId?: unknown; runId?: unknown };
  return uuid.parse(record.runId ?? record.operationId);
}

async function withCreativeToolJournalLock<T>(storageKey: string, environment: CreativeToolJournalEnvironment | undefined, action: (storage: NonNullable<CreativeToolJournalEnvironment["storage"]>) => T): Promise<T> {
  if (!storageKey.startsWith("orafo:creative-") || storageKey.length > 500) throw new Error("原操作存储位置无法核对。");
  const locks = environment?.locks ?? (typeof navigator !== "undefined" ? navigator.locks : undefined);
  if (!locks) throw new Error("此浏览器暂不能安全提交制作，请使用本机地址或支持安全连接的浏览器。");
  return locks.request(`orafo:creative-operation:${storageKey}`, { mode: "exclusive" }, () => {
    const storage = environment?.storage ?? (typeof localStorage !== "undefined" ? localStorage : undefined);
    if (!storage) throw new Error("无法保存原操作身份，尚未提交制作。");
    return action(storage);
  });
}

/** Atomic across tabs. Image journals use runId; all other journals use operationId. */
export async function claimCreativeToolOperation(storageKey: string, value: unknown, environment?: CreativeToolJournalEnvironment): Promise<string> {
  journalIdentity(value);
  const raw = JSON.stringify(value);
  return withCreativeToolJournalLock(storageKey, environment, storage => {
    if (storage.getItem(storageKey) !== null) throw new Error("另一窗口已保存原操作，请刷新读取后继续。");
    storage.setItem(storageKey, raw);
    if (storage.getItem(storageKey) !== raw) throw new Error("无法核对保存的原操作身份，尚未提交制作。");
    return raw;
  });
}

/** Call only after a completed operation or positive evidence that it was not submitted. */
export async function releaseCreativeToolOperation(storageKey: string, expectedId: string, environment?: CreativeToolJournalEnvironment): Promise<boolean> {
  uuid.parse(expectedId);
  return withCreativeToolJournalLock(storageKey, environment, storage => {
    const raw = storage.getItem(storageKey);
    if (raw === null) return false;
    if (journalIdentity(JSON.parse(raw)) !== expectedId) throw new Error("另一窗口已更新原操作，请刷新核对，原记录已保留。");
    storage.removeItem(storageKey);
    return true;
  });
}

/** The caller saves this exact request before submitting it, and keeps its ID on uncertainty. */
export function createCreativeToolRequest(input: CreativeToolInput, operationId: string): CreativeToolPreparationRequest {
  const plan = buildCreativeToolPlan(input);
  return { ...plan, operationId: uuid.parse(operationId) };
}

const receiptSchema = z.object({
  schemaVersion: z.literal(1), operationId: uuid, profile: z.enum(CREATIVE_TOOL_IDS), projectId: uuid, branchId: uuid,
  targetEntityId: uuid, scriptDocumentId: uuid.optional(), state: z.enum(["prepared", "requires_input"]),
  steps: z.array(z.object({ id: z.string(), label: z.string(), action: z.string(), entityId: z.string(), status: z.enum(["ready", "blocked", "pending"]), reason: z.string().optional() })),
  generationPrompt: z.string(), referenceAssetId: uuid.optional(), request: z.record(z.string(), z.unknown()),
});

export function matchCreativeToolReceipt(value: unknown, pending: CreativeToolPreparationRequest): CreativeToolReceipt {
  const parsed = receiptSchema.safeParse(value);
  if (!parsed.success) {
    // The original project may be durably created before its material command.
    // This Go response proves only the project, never the materials or targets.
    const partial = z.object({ schemaVersion: z.literal(1), operationId: uuid, projectId: uuid, branchId: uuid, state: z.literal("requires_input"), profile: z.string().optional(), targetEntityId: z.string().optional(), request: z.record(z.string(), z.unknown()).optional() }).safeParse(value);
    if (!partial.success || partial.data.operationId !== pending.operationId || partial.data.profile && partial.data.profile !== pending.profile || pending.profile === "image-to-anime" && (partial.data.projectId !== pending.sourceProjectId || partial.data.branchId !== pending.sourceBranchId)) throw new CreativeToolOutcomeUnknownError(pending.operationId);
    if (partial.data.request && (partial.data.request.operationId || partial.data.request.profile) && !Object.entries(pending).every(([key, field]) => field === undefined || field === "" && partial.data.request![key] === undefined || partial.data.request![key] === field)) throw new CreativeToolOutcomeUnknownError(pending.operationId);
    return { schemaVersion: 1, operationId: pending.operationId, profile: pending.profile, projectId: partial.data.projectId, branchId: partial.data.branchId, targetEntityId: "", state: "requires_input", steps: [], generationPrompt: "", request: { ...pending } };
  }
  const receipt = parsed.data;
  const matches = receipt.operationId === pending.operationId && receipt.profile === pending.profile &&
    Object.entries(pending).every(([key, field]) => field === undefined || field === "" && receipt.request[key] === undefined || receipt.request[key] === field) &&
    (pending.profile !== "image-to-anime" || receipt.projectId === pending.sourceProjectId && receipt.branchId === pending.sourceBranchId && receipt.referenceAssetId === pending.referenceAssetId);
  if (!matches || !isProjectCreativeTool(receipt.profile)) throw new CreativeToolOutcomeUnknownError(pending.operationId);
  return { ...receipt, profile: receipt.profile };
}

export async function readCreativeToolProject(pending: CreativeToolPreparationRequest, transport: Transport = api): Promise<CreativeToolReceipt> {
  return matchCreativeToolReceipt(await transport.request("GET", `/creative-tools/projects/${encodeURIComponent(pending.operationId)}`), pending);
}

/** One POST only. A missing response is recovered with the original ID through GET. */
export async function prepareCreativeToolProject(pending: CreativeToolPreparationRequest, transport: Transport = api): Promise<CreativeToolReceipt> {
  const { operationId, ...input } = pending;
  createCreativeToolRequest(input, operationId);
  try {
    return matchCreativeToolReceipt(await transport.request("POST", "/creative-tools/projects", pending), pending);
  } catch (error) {
    try { return await readCreativeToolProject(pending, transport); }
    catch (readError) {
      if (error instanceof OrafoApiError && error.status >= 400 && error.status < 500 && ![408, 429].includes(error.status) && readError instanceof OrafoApiError && readError.status === 404) throw new CreativeToolNotSubmittedError(operationId, "prepare", error);
      throw new CreativeToolOutcomeUnknownError(operationId);
    }
  }
}

export type CreativeVideoCapability = { id: "video-smoothing" | "video-upscaler"; available: boolean; reason: string; engine: string };
export type CreativeVideoCapabilities = { items: CreativeVideoCapability[]; limits: Record<string, unknown> };

export async function getCreativeVideoCapabilities(transport: Transport = api): Promise<CreativeVideoCapabilities> {
  return z.object({ items: z.array(z.object({ id: z.enum(["video-smoothing", "video-upscaler"]), available: z.boolean(), reason: z.string(), engine: z.string() })), limits: z.record(z.string(), z.unknown()) }).parse(await transport.request("GET", "/creative-video/capabilities"));
}

export type CreativeVideoPreparation = { projectId: string; branchId: string; operationId: string; sourceAssetId: string; kind: "video-smoothing" | "video-upscaler"; targetFps?: 30 | 60; scale?: 2 | 4 };
export type CreativeVideoFacts = { width: number; height: number; frames: number; fpsNumerator: number; fpsDenominator: number; durationMs: number; audioStreams: number };
export type CreativeVideoReceipt = {
  id: string; projectId: string; branchId: string; actorId: string; workspaceId: string;
  kind: "video-smoothing" | "video-upscaler";
  state: "prepared" | "running" | "succeeded" | "failed" | "cancelled" | "unknown";
  digest: string;
  source: { assetId: string; takeId: string; entityId: string; projectId: string; branchId: string; [key: string]: unknown };
  sourceFacts: CreativeVideoFacts;
  engine: string; profileDigest: string;
  targetFps?: number; scale?: number;
  output?: { assetId: string; takeId: string; sha256: string; size: number; facts: CreativeVideoFacts; url: string };
  error?: string; createdAt: string; updatedAt: string;
};

const videoPreparationSchema = z.object({ projectId: uuid, branchId: uuid, operationId: uuid, sourceAssetId: uuid, kind: z.enum(["video-smoothing", "video-upscaler"]), targetFps: z.union([z.literal(30), z.literal(60)]).optional(), scale: z.union([z.literal(2), z.literal(4)]).optional() }).strict().superRefine((value, ctx) => {
  if (value.kind === "video-smoothing" ? value.targetFps === undefined || value.scale !== undefined : value.scale === undefined || value.targetFps !== undefined) ctx.addIssue({ code: z.ZodIssueCode.custom, message: "补帧需指定目标帧率，超分需指定放大倍率，两个操作分别准备" });
});
const videoFactsSchema = z.object({ width: z.number().int().positive(), height: z.number().int().positive(), frames: z.number().int().nonnegative(), fpsNumerator: z.number().int().positive(), fpsDenominator: z.number().int().positive(), durationMs: z.number().positive(), audioStreams: z.number().int().nonnegative() });
const sha256 = z.string().regex(/^[a-f0-9]{64}$/);
const videoReceiptSchema = z.object({
  id: uuid, projectId: uuid, branchId: uuid, actorId: uuid, workspaceId: uuid,
  kind: z.enum(["video-smoothing", "video-upscaler"]), state: z.enum(["prepared", "running", "succeeded", "failed", "cancelled", "unknown"]), digest: sha256,
  source: z.object({ assetId: uuid, takeId: uuid, entityId: uuid, projectId: uuid, branchId: uuid }).passthrough(),
  sourceFacts: videoFactsSchema, engine: z.string(), profileDigest: sha256, targetFps: z.number().optional(), scale: z.number().optional(),
  output: z.object({ assetId: uuid, takeId: uuid, sha256, size: z.number().int().positive(), facts: videoFactsSchema, url: z.string().refine(value => value.startsWith("/api/v1/assets/"), "输出文件地址不是同源原件") }).optional(),
  error: z.string().optional(), createdAt: z.string(), updatedAt: z.string(),
});

export function validateCreativeVideoPreparation(value: unknown): CreativeVideoPreparation {
  return videoPreparationSchema.parse(value);
}

function creativeVideoPath(pending: CreativeVideoPreparation) {
  return `/projects/${encodeURIComponent(pending.projectId)}/video-enhancements/${encodeURIComponent(pending.operationId)}`;
}

export function matchCreativeVideoReceipt(value: unknown, pending: CreativeVideoPreparation, expectedDigest?: string): CreativeVideoReceipt {
  const parsed = videoReceiptSchema.safeParse(value);
  if (!parsed.success) throw new CreativeToolOutcomeUnknownError(pending.operationId);
  const receipt = parsed.data;
  if (receipt.id !== pending.operationId || receipt.projectId !== pending.projectId || receipt.branchId !== pending.branchId || receipt.kind !== pending.kind || receipt.source.assetId !== pending.sourceAssetId || receipt.source.projectId !== pending.projectId || receipt.source.branchId !== pending.branchId || (pending.targetFps !== undefined && receipt.targetFps !== pending.targetFps) || (pending.scale !== undefined && receipt.scale !== pending.scale) || (expectedDigest !== undefined && receipt.digest !== expectedDigest) || receipt.state === "succeeded" && !receipt.output) throw new CreativeToolOutcomeUnknownError(pending.operationId);
  return receipt;
}

export async function readCreativeVideo(pending: CreativeVideoPreparation, transport: Transport = api): Promise<CreativeVideoReceipt> {
  videoPreparationSchema.parse(pending);
  return matchCreativeVideoReceipt(await transport.request("GET", `${creativeVideoPath(pending)}?${new URLSearchParams({ branchId: pending.branchId })}`), pending);
}

export async function prepareCreativeVideo(pending: CreativeVideoPreparation, transport: Transport = api): Promise<CreativeVideoReceipt> {
  const { projectId, ...body } = videoPreparationSchema.parse(pending);
  try { return matchCreativeVideoReceipt(await transport.request("POST", `/projects/${encodeURIComponent(projectId)}/video-enhancements/prepare`, body), pending); }
  catch (error) {
    try { return await readCreativeVideo(pending, transport); }
    catch (readError) {
      if (error instanceof OrafoApiError && error.status >= 400 && error.status < 500 && ![408, 429].includes(error.status) && readError instanceof OrafoApiError && readError.status === 404) throw new CreativeToolNotSubmittedError(pending.operationId, "prepare", error);
      throw new CreativeToolOutcomeUnknownError(pending.operationId);
    }
  }
}

/** Execute only after the user confirms the persisted source and preparation digest. */
export async function executeCreativeVideo(pending: CreativeVideoPreparation, expectedDigest: string, transport: Transport = api): Promise<CreativeVideoReceipt> {
  videoPreparationSchema.parse(pending);
  sha256.parse(expectedDigest);
  try { return matchCreativeVideoReceipt(await transport.request("POST", `${creativeVideoPath(pending)}/execute`, { branchId: pending.branchId, expectedDigest }), pending, expectedDigest); }
  catch (error) {
    if (error instanceof OrafoApiError && error.status >= 400 && error.status < 500 && ![408, 429].includes(error.status)) throw error;
    try { return matchCreativeVideoReceipt(await readCreativeVideo(pending, transport), pending, expectedDigest); }
    catch { throw new CreativeToolOutcomeUnknownError(pending.operationId); }
  }
}

export async function cancelCreativeVideo(pending: CreativeVideoPreparation, transport: Transport = api): Promise<CreativeVideoReceipt> {
  videoPreparationSchema.parse(pending);
  return matchCreativeVideoReceipt(await transport.request("POST", `${creativeVideoPath(pending)}/cancel`, { branchId: pending.branchId }), pending);
}

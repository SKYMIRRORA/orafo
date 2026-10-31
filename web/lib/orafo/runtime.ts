import type { NodeKind, Project } from "@/lib/studio";
import { api, OrafoApiError } from "./http";
import { shownError } from "./shown-error";
import { readRequiredArrayField } from "./structural-response-contract";
import { paginationDirectionAvailable, runListDirectionContract } from "./pagination-direction-contract";
import { compileFilmImagePrompt, requireFilmCompiledPrompt } from "./film-prompt";
import { compileRecipeGoal } from "./node-look";
import type { ReferenceFence } from "./reference-fence";
import type { ExecutionSummary, TargetSnapshot } from "./generation-source";
import type { ScriptSetterRunBinding } from "./script-setter-v2";
import { capabilityConfigFillHint, CAPABILITY_CONFIG_FAMILY } from "@/lib/brand";

export type ImageEditRequest = { sourceAssetId: string; sourceTakeId: string; maskAssetId: string };
export type ImageCapabilityId = "image.generate" | "image.multireference";
export type RunRow = { id: string; state: string; step?: number; planRevision: number; modality: string; goal: string; size?: string; reason?: string; scope: { projectId: string; branchId?: string; objectIds?: string[] }; targetSnapshot?: TargetSnapshot; result?: { artifactRefs?: string[]; text?: string; execution?: ExecutionSummary; providerRequestId?: string } | null; referenceAssetIds?: string[]; referenceFence?: ReferenceFence; imageCapabilityId?: ImageCapabilityId; imageProvider?: ImageProviderId; imageEdit?: ImageEditRequest; scriptSetter?: ScriptSetterRunBinding; createdAt: string; updatedAt: string };
export type CapabilityParameter = { type?: string; default?: string | number; minimum?: number; maximum?: number; maxLength?: number; options?: string[] };
export type Capability = { id: string; modality?: string; model?: string; available: boolean; parameters?: Record<string, CapabilityParameter> };
export type UsageTotals = { images: number; videoSeconds: number; speechSeconds: number; textTokens: number };
export type UsageMeasurement = { unit: string; countingPolicy: string; certainty: string };
export type Usage = { caps: { images: number | null }; used: UsageTotals; project: UsageTotals | null; measurements?: Partial<Record<keyof UsageTotals, UsageMeasurement>>; projectMeasurements?: Partial<Record<keyof UsageTotals, UsageMeasurement>> | null };

export const TERMINAL_STATES = ["succeeded", "failed", "cancelled", "interrupted"];

export const IMAGE_PROVIDER_IDS = ["image-01-live", "qwen-image-3.0-pro", "qwen-image-3.0", "qwen-image-2.1"] as const;
export type ImageProviderId = (typeof IMAGE_PROVIDER_IDS)[number];
export type ImageGenerationBody = { id: string; projectId: string; branchId: string; targetObjectId: string; goal: string; modality: "image"; mode: "delegate"; size: string; budget: { maxSteps: 1; maxImages: 1 }; referenceAssetIds?: string[]; referenceFence?: ReferenceFence; imageCapabilityId?: ImageCapabilityId; imageProvider?: ImageProviderId };
// A shot target freezes its complete prop-binding set, including an empty set.
// Both explicit channels and these requests must recover only their original ID.
export function requiresImageRequestRecovery(input: { imageCapabilityId?: ImageCapabilityId; referenceFence?: ReferenceFence }): boolean {
  return !!(input.imageCapabilityId || input.referenceFence?.target);
}
export function buildImageGenerationRequest(input: { id: string; projectId: string; branchId: string; targetObjectId: string; goal: string; size: string; referenceAssetIds: string[]; referenceFence?: ReferenceFence; imageCapabilityId?: ImageCapabilityId; imageProvider?: ImageProviderId }): ImageGenerationBody {
  return { id: input.id, projectId: input.projectId, branchId: input.branchId, targetObjectId: input.targetObjectId, goal: input.goal, modality: "image", mode: "delegate", size: input.size, budget: { maxSteps: 1, maxImages: 1 }, ...(input.referenceAssetIds.length ? { referenceAssetIds: [...input.referenceAssetIds] } : {}), ...(input.referenceFence ? { referenceFence: structuredClone(input.referenceFence) } : {}), ...(input.imageCapabilityId ? { imageCapabilityId: input.imageCapabilityId } : {}), ...(input.imageProvider ? { imageProvider: input.imageProvider } : {}) };
}

export async function createImageRun(input: { id: string; projectId: string; branchId: string; targetObjectId: string; goal: string; size: string; referenceAssetIds: string[]; referenceFence?: ReferenceFence; imageCapabilityId?: ImageCapabilityId; imageProvider?: ImageProviderId; imageEdit?: ImageEditRequest }): Promise<RunRow> {
  const { id, projectId, branchId, targetObjectId, goal, size, referenceAssetIds, imageEdit, imageCapabilityId, imageProvider } = input;
  if (imageProvider && (imageCapabilityId || imageEdit || !IMAGE_PROVIDER_IDS.includes(imageProvider))) throw new Error("这个图像模型和当前通道不能一起用，没有提交请求。");
  if (imageCapabilityId !== undefined && (!["image.generate", "image.multireference"].includes(imageCapabilityId) || imageEdit || imageCapabilityId === "image.generate" && referenceAssetIds.length > 0 || referenceAssetIds.length > 3)) throw new Error("图片制作通道与实际参考不匹配，没有提交请求。");
  if (input.referenceFence?.target && (imageEdit || referenceAssetIds.length > 3)) throw new Error("镜头参考与当前制作通道不匹配，没有提交请求。");
  const recoverOriginal = requiresImageRequestRecovery(input);
  const edit = imageEdit ? { sourceAssetId: imageEdit.sourceAssetId, sourceTakeId: imageEdit.sourceTakeId, maskAssetId: imageEdit.maskAssetId } : undefined;
  const body = edit
    ? { admissionVersion: 1, id, sessionId: crypto.randomUUID().toLowerCase(), projectId, branchId, targetObjectId, goal, modality: "image", mode: "delegate", budget: { maxSteps: 1, maxImages: 1, maxAudio: 0, maxVideos: 0, maxOutputTokens: 500, maxDurationSeconds: 900 }, size, imageEdit: edit }
    : buildImageGenerationRequest(input);
  const matches = (original: RunRow) => original?.id === id && original.modality === "image" && original.scope?.projectId === projectId && original.scope.branchId === branchId && original.scope.objectIds?.length === 1 && original.scope.objectIds[0] === targetObjectId && original.goal === goal && original.size === size && original.imageCapabilityId === imageCapabilityId && original.imageProvider === imageProvider && JSON.stringify(original.referenceAssetIds ?? []) === JSON.stringify(referenceAssetIds) && JSON.stringify(original.referenceFence ?? null) === JSON.stringify(input.referenceFence ?? null);
  const read = async () => {
    const payload = await api.request<RunRow | { run?: RunRow }>("POST", "/runtime/runs", body);
    if (!edit) {
      if (recoverOriginal && !matches(payload as RunRow)) throw new OrafoApiError(0, { code: "PROVIDER_OUTCOME_UNKNOWN", message: "原图片接单回执无法核对，请只读取原任务。" });
      return payload as RunRow;
    }
    const accepted = payload && typeof payload === "object" && "run" in payload ? payload.run : undefined;
    if (!accepted) throw new Error("编辑运行没有被接受");
    return accepted;
  };
  try {
    return await read();
  } catch (error) {
    if (recoverOriginal) {
      if (error instanceof OrafoApiError && error.status !== 0 && error.status < 500) throw error;
      // An uncertain frozen write is never repeated, even with the same
      // id. The durable caller journal retains it if the original is not visible.
      try {
        const original = await getRun(id);
        if (matches(original)) return original;
      } catch { /* Preserve uncertainty; the caller may only read this id again. */ }
      throw error;
    }
    if (!(error instanceof OrafoApiError) || error.status !== 0) throw error;
    return read();
  }
}

export type TextGenerationControls = { thinking: "disabled" };
export async function createTextRun(input: { id: string; projectId: string; branchId: string; goal: string; maxOutputTokens?: number; text?: TextGenerationControls }): Promise<RunRow> {
  const { id, projectId, branchId, goal } = input;
  if (input.maxOutputTokens !== undefined && (!Number.isSafeInteger(input.maxOutputTokens) || input.maxOutputTokens < 1 || input.maxOutputTokens > 16384)) throw new Error("文字输出预算必须是1到16384的整数；没有提交请求。");
  if (input.text !== undefined && (input.text.thinking !== "disabled" || Object.keys(input.text).some(key => key !== "thinking"))) throw new Error("文字思考参数不受支持；没有提交请求。");
  return api.request<RunRow>("POST", "/runtime/runs", { id, projectId, branchId, goal, modality: "text", mode: "delegate", budget: { maxSteps: 1, ...(input.maxOutputTokens !== undefined ? { maxOutputTokens: input.maxOutputTokens } : {}) }, ...(input.text ? { text: input.text } : {}) });
}

export async function getRun(id: string): Promise<RunRow> {
  return api.request<RunRow>("GET", `/runtime/runs/${encodeURIComponent(id)}`);
}

export type RunListPage = { runs: RunRow[]; nextCursor?: string; hasNext: boolean };
export async function listRunsPage(projectId: string, branchId: string, options: { cursor?: string; limit?: number } = {}): Promise<RunListPage> {
  if (options.limit !== undefined && (!Number.isSafeInteger(options.limit) || options.limit < 1 || options.limit > 100) || options.cursor !== undefined && (typeof options.cursor !== "string" || options.cursor.length > 1024)) throw new Error("运行分页参数无效，没有发送请求。");
  const query = new URLSearchParams({ projectId, branchId });
  if (options.limit !== undefined) query.set("limit", String(options.limit));
  if (options.cursor) query.set("cursor", options.cursor);
  const body = await api.request<{ runs?: RunRow[]; nextCursor?: string }>("GET", `/runtime/runs?${query}`);
  const runsField = readRequiredArrayField<RunRow>(body, "runs");
  if (!runsField.ok || body.nextCursor !== undefined && (typeof body.nextCursor !== "string" || body.nextCursor.length > 1024)) throw new Error("原运行分页回执不完整，请刷新核对；没有重新生成。");
  const runs = runsField.items;
  if (runs.some(run => !run?.id || run.scope?.projectId !== projectId || run.scope?.branchId !== branchId)) throw new Error("原运行分页范围不匹配，没有采用或重派。");
  const direction = runListDirectionContract(body);
  return { runs, hasNext: direction.hasNext === true, ...(direction.nextCursor ? { nextCursor: direction.nextCursor } : {}) };
}

/** Reads all bounded pages. Network or cursor failures reject the whole view;
 * callers retain their previous state instead of mistaking a partial list for
 * completed Runs. No POST, cancellation or supplier retry occurs here. */
export async function listRuns(projectId: string, branchId: string): Promise<RunRow[]> {
  const runs: RunRow[] = [], ids = new Set<string>(), cursors = new Set<string>();
  let cursor: string | undefined;
  for (let page = 0; page < 100; page++) {
    const current = await listRunsPage(projectId, branchId, cursor ? { cursor } : {});
    for (const run of current.runs) {
      if (ids.has(run.id)) throw new Error("原运行分页出现重复身份，请刷新核对；没有重新生成。");
      ids.add(run.id); runs.push(run);
    }
    if (!paginationDirectionAvailable(runListDirectionContract(current), "next") || !current.nextCursor) return runs;
    if (cursors.has(current.nextCursor)) throw new Error("原运行分页没有推进，请刷新核对；没有重新生成。");
    cursors.add(current.nextCursor); cursor = current.nextCursor;
  }
  throw new Error("原运行记录超过单次读取上限，请按阶段核对；没有重新生成。");
}

export async function cancelRun(run: RunRow): Promise<void> {
  await api.request("POST", `/runtime/runs/${encodeURIComponent(run.id)}/inputs`, { messageId: crypto.randomUUID(), kind: "cancel", expectedPlanRevision: run.planRevision });
}

export async function resumeRun(run: RunRow): Promise<void> {
  await api.request("POST", `/runtime/runs/${encodeURIComponent(run.id)}/inputs`, { messageId: crypto.randomUUID(), kind: "resume", expectedPlanRevision: run.planRevision });
}

export async function getCapabilities(): Promise<Capability[]> {
  const body = await api.request<{ capabilities?: Capability[] }>("GET", "/runtime/capabilities");
  const field = readRequiredArrayField<Capability>(body, "capabilities");
  if (!field.ok) throw new Error("原能力列表回执不完整，请刷新核对；没有重新生成。");
  return field.items;
}

export function getUsage(projectId?: string): Promise<Usage> {
  return api.request<Usage>("GET", projectId ? `/runtime/usage?${new URLSearchParams({ projectId })}` : "/runtime/usage");
}

const SIZES = new Map([["16:9", "1536x864"], ["9:16", "864x1536"], ["1:1", "1024x1024"], ["4:3", "1152x864"], ["3:4", "864x1152"], ["4:5", "1024x1280"], ["2.35:1", "1536x656"]]);

export function imageSize(ratio: string, kind: NodeKind): string {
  return kind === "character" ? "864x1152" : SIZES.get(ratio) ?? "1536x864";
}

export function imagePrompt(project: Project, cardId: string): string {
  const compiled = compileFilmImagePrompt(project, cardId);
  if (compiled) return requireFilmCompiledPrompt(compiled);
  const prefix = project.characters.some((c) => c.id === cardId) ? "人物设定图，" : project.scenes.some((c) => c.id === cardId) ? "场景设定图，" : "";
  const card = [project.script, ...project.characters, ...project.scenes, ...project.shots].find((c) => c.id === cardId);
  const text = card?.prompt.trim() || card?.title.trim();
  if (!text) return "";
  const shot = project.shots.find((item) => item.id === cardId);
  const links = [
    ...(shot?.characters ?? []).flatMap((id) => { const name = project.characters.find((item) => item.id === id)?.title.trim(); return name ? [name] : []; }),
    ...(shot?.scenes ?? []).flatMap((id) => { const name = project.scenes.find((item) => item.id === id)?.title.trim(); return name ? [name] : []; }),
  ];
  // Cut by code points so an emoji at the limit is never split into half a character.
  return Array.from(compileRecipeGoal({ style: project.style, prompt: card?.prompt.trim() ? card.prompt : text, prefix, links })).slice(0, 1500).join("");
}

/** Read-side projection only. Strict generation still uses imagePrompt above. */
export function imagePromptReadiness(project: Project, cardId: string): { prompt: string; diagnostics: string[]; blocked: boolean } {
  try {
    const compiled = compileFilmImagePrompt(project, cardId);
    if (compiled) return { prompt: compiled.prompt, diagnostics: compiled.diagnostics, blocked: compiled.diagnostics.length > 0 };
    return { prompt: imagePrompt(project, cardId), diagnostics: [], blocked: false };
  } catch (error) {
    return { prompt: "", diagnostics: [`连续性依赖无法读取：${shownError(error, "请核对人物、场景与镜头设计")}`], blocked: true };
  }
}

export function imageCandidateReadiness(project: Project, cardId: string, sourcePrompt?: string): { old: boolean; generationDiagnostics?: string[] } {
  const result = imagePromptReadiness(project, cardId);
  return { old: result.blocked || !!sourcePrompt && sourcePrompt !== result.prompt, ...(result.blocked ? { generationDiagnostics: result.diagnostics } : {}) };
}

const FAILURES: [string[], string][] = [
  [["CHARACTER_IDENTITY_INVALID"], "此人物已固定基准版本，请到创作工具的长期人物中核对版本、原图和本次要求，再确认报价生成；原任务没有重新派发。"],
  [["PROVIDER_NOT_CONFIGURED"], "出图模型还没有配置。在 backend/.env.local 填好后重新运行 npm run dev。"],
  [["DEV_CAP_REACHED"], "已达到开发期图片上限，请核对已用额度与授权后再继续。"],
  [["CONTROL_UNSUPPORTED", "IMAGE_REFERENCE_SIZE_UNSUPPORTED", "IMAGE_REFERENCE_ORIENTATION_UNSUPPORTED"], "这个画幅暂不支持出图，换一个画幅再试。"],
  [["IMAGE_PROMPT_TOO_LONG", "IMAGE_REFERENCE_PROMPT_INVALID"], "画面描述太长或包含不支持的内容，改短一些再生成。"],
  [["IMAGE_REFERENCE_INPUT_INVALID", "IMAGE_REFERENCE_CONFIGURATION_INVALID", "IMAGE_REFERENCE_CONFIGURATION_CHANGED"], "参考图不可用，换一张或去掉参考图后再试。"],
  [["CAPABILITY_UNAVAILABLE"], "参考图出图还没有配置，去掉参考图即可直接出图。"],
  [["PROVIDER_OUTCOME_UNKNOWN", "PROVIDER_RECONCILE_REQUIRED"], "原请求结果待核对，可能已经计费。只读取原任务回执，不要重复提交或更换任务编号。"],
  [["PROVIDER_RESPONSE_INVALID", "PROVIDER_RESPONSE_INCOMPLETE"], "模型返回的结果不可用。请先查看原运行回执并处理原因，再明确创建新版本。"],
  [["REQUEST_INVALID"], "请求参数不正确。请先查看原运行回执并核对参数，再明确创建新版本。"],
  [["network"], "暂时连不上服务。请先核对原任务状态，不要重复提交。"],
];

// Render fixed copy only: the backend detail may carry private provider data.
// A moderation category is shown only for this explicit, known terminal detail.
export function describeFailure(reason?: string): string {
  const code = /^([A-Z][A-Z0-9_]{0,79}|network)(?::|$)/.exec(reason ?? "")?.[1];
  const next = "请先查看原运行回执并处理原因，再明确创建新版本。";
  if (!code) return `生成未完成。${next}`;
  if (code === "PROVIDER_VIDEO_FAILED") return /^PROVIDER_VIDEO_FAILED:\s*The provider confirmed that the video task did not succeed\.\s*Provider reason:\s*1026:\s*content blocked by moderation(?:[.\s]|$)/i.test(reason ?? "")
    ? `供应商审核拒绝了本次视频（1026）。${next}原任务不会重发。`
    : `供应商确认本次视频未成功。${next}原任务不会重发。`;
  if (code.startsWith("OUTPUT_")) return `模型返回的结果不可用。${next}`;
  return FAILURES.find(([codes]) => codes.includes(code))?.[1] ?? `生成未完成（${code}）。${next}`;
}

export const IMAGE_EDIT_HINT = capabilityConfigFillHint("image_edit");
export const SPEECH_HINT = capabilityConfigFillHint("tts");
export const IMAGE_GENERATE_BLOCKED = `出图模型还没有配置：在 backend/.env.local 填好${CAPABILITY_CONFIG_FAMILY.image}后重新运行 npm run dev`;

export function speechBlocked(capabilities: Capability[] | undefined): string | null {
  if (capabilities?.some((capability) => capability.id === "audio.tts" && capability.available)) return null;
  return SPEECH_HINT;
}

function speechVoice(capabilities: Capability[]): string | null {
  const voice = capabilities.find((capability) => capability.id === "audio.tts" && capability.available)?.parameters?.voice?.default;
  return typeof voice === "string" && voice.trim() ? voice : null;
}

function spokenLine(line: string, limit = 600): string | null {
  const text = line.trim();
  if (!text || Array.from(text).length > limit) return null;
  return text;
}

const VIDEO_RATIOS = ["21:9", "16:9", "4:3", "1:1", "3:4", "9:16"];

export function videoBlocked(capabilities: Capability[] | undefined): string | null {
  if (capabilities?.some((capability) => capability.id === "video.generate" && capability.available)) return null;
  return `视频模型还没有配置：在 backend/.env.local 填好${CAPABILITY_CONFIG_FAMILY.video}后重新运行 npm run dev`;
}

const VIDEO_MODEL_SPECS: Record<string, { min: number; max: number; resolution: string; durations?: number[]; ratio?: string }> = {
  "MiniMax-H3": { min: 4, max: 15, resolution: "768P" },
  "MiniMax-H3-Max": { min: 5, max: 15, resolution: "768P" },
  "MiniMax-Hailuo-2.3": { min: 6, max: 10, resolution: "768P", durations: [6, 10], ratio: "adaptive" },
  "MiniMax-Hailuo-02": { min: 6, max: 10, resolution: "768P", durations: [6, 10], ratio: "adaptive" },
  "MiniMax-Hailuo-2.3-Fast": { min: 6, max: 10, resolution: "768P", durations: [6, 10], ratio: "adaptive" },
  "wan3.0-video": { min: 2, max: 30, resolution: "720P" },
  "wan3.0-video-prime": { min: 2, max: 30, resolution: "720P" },
  "doubao-seedance-2-5-260628": { min: 4, max: 30, resolution: "720p" },
  "doubao-seedance-2-0-260128": { min: 4, max: 15, resolution: "720p" },
  "viduq4-preview": { min: 3, max: 16, resolution: "720p" },
};

export function videoControls(ratio: string, duration: number, model?: string) {
  const spec = VIDEO_MODEL_SPECS[model ?? ""] ?? VIDEO_MODEL_SPECS["MiniMax-H3"];
  const seconds = Math.round(duration);
  const durationSeconds = seconds >= spec.min && seconds <= spec.max && (!spec.durations || spec.durations.includes(seconds)) ? seconds : spec.min;
  const safeRatio = spec.ratio ?? (VIDEO_RATIOS.includes(ratio) ? ratio : "16:9");
  return { durationSeconds, resolution: spec.resolution, ratio: safeRatio, adjustedRatio: safeRatio !== ratio, adjustedDuration: durationSeconds !== seconds };
}

export async function createVideoRun(input: { id: string; projectId: string; branchId: string; targetObjectId: string; goal: string; ratio: string; durationSeconds: number; capabilities: Capability[]; model?: string }): Promise<RunRow | null> {
  if (videoBlocked(input.capabilities) || !input.goal.trim()) return null;
  const model = input.model || input.capabilities.find((capability) => capability.id === "video.generate" && capability.available)?.model;
  const video = videoControls(input.ratio, input.durationSeconds, model);
  return api.request<RunRow>("POST", "/runtime/runs", {
    id: input.id,
    projectId: input.projectId,
    branchId: input.branchId,
    targetObjectId: input.targetObjectId,
    goal: input.goal.trim(),
    modality: "video",
    mode: "delegate",
    budget: { maxSteps: 1, maxVideos: 1 },
    video: { durationSeconds: video.durationSeconds, resolution: video.resolution, ratio: video.ratio, ...(model ? { model } : {}) },
  });
}

export async function createSpeechRun(input: { id: string; projectId: string; branchId: string; shots: { id: string; line: string }[]; shotId: string; capabilities: Capability[]; language?: "Chinese" | "English"; model?: string; sampleRate?: number; format?: string }): Promise<RunRow | null> {
  const shot = input.shots.find((item) => item.id === input.shotId);
  const text = shot ? spokenLine(shot.line, input.model ? 2000 : 600) : null;
  const voice = speechVoice(input.capabilities) ?? "";
  if (!shot || !text || (!input.model && !voice)) return null;
  return api.request<RunRow>("POST", "/runtime/runs", {
    id: input.id,
    projectId: input.projectId,
    branchId: input.branchId,
    targetObjectId: shot.id,
    goal: text,
    modality: "speech",
    mode: "delegate",
    budget: { maxSteps: 1, maxAudio: 1 },
    speech: { text, voice, language: input.language === "English" ? "English" : "Chinese", ...(input.model ? { model: input.model } : {}), ...(input.sampleRate ? { sampleRate: input.sampleRate } : {}), ...(input.format ? { format: input.format } : {}) },
  });
}

export function imageEditBlocked(capabilities: Capability[] | undefined): string | null {
  if (capabilities?.some((capability) => capability.id === "image.edit" && capability.available)) return null;
  return IMAGE_EDIT_HINT;
}

export function generationBlocker(capabilities: Capability[] | undefined, input: { references: number }): string | null {
  if (!capabilities) return null;
  const available = (id: string) => capabilities.some((capability) => capability.id === id && capability.available);
  if (!available("image.generate")) return IMAGE_GENERATE_BLOCKED;
  if (input.references > 0 && !available("image.multireference")) return "参考图出图还没有配置；去掉参考图即可直接出图";
  return null;
}

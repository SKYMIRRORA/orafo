import { api } from "./http";
import type { Capability, RunRow } from "./runtime";
import type { Snapshot } from "./types";
import { submitAnchorCommand, UUID, type AnchorContext, type ReferenceBindingRow } from "./workspace-anchors";

export type FirstFrameVideoScope = { projectId: string; branchId: string; targetObjectId: string };
export type AdoptedFirstFrame = { entityId: string; entityRevision: number; takeId: string; takeRevision: number; assetId: string };
export type FirstFrameSourceMap = {
  bindingId: string; bindingRevision: number; role: string; versionPolicy: string;
  sourceEntityId: string; sourceEntityRevision: number; takeId: string; takeRevision: number;
  assetId: string; sha256: string; mimeType: string; size: number; width: number; height: number;
};
export type FirstFrameVideoReview = {
  scope: FirstFrameVideoScope; source: AdoptedFirstFrame;
  sourceSelection: "adopted_image" | "confirmed_fixed_binding";
  selection: { bindingId: string; expectedRevision: number }; sourceMap: FirstFrameSourceMap;
  briefDigest: string; model: string; capability: Capability;
};
export type FirstFrameVideoReadiness =
  | { ready: true; review: FirstFrameVideoReview }
  | { ready: false; code: string; message: string; source?: AdoptedFirstFrame };
type ReferenceReviewResponse = {
  projectId: string; branchId: string; targetObjectId: string; briefDigest: string; ready: boolean;
  references: { selection: { bindingId: string; expectedRevision: number }; sourceMap: FirstFrameSourceMap }[];
  unsupported: unknown[]; capability: Capability;
};
export class FirstFrameVideoError extends Error {
  constructor(readonly code: string, message: string) { super(message); this.name = "FirstFrameVideoError"; }
}
const blocked = (code: string, message: string, source?: AdoptedFirstFrame | null): FirstFrameVideoReadiness => ({ ready: false, code, message, ...(source ? { source } : {}) });
const positive = (value: number) => Number.isSafeInteger(value) && value > 0;
const scopeKey = (scope: FirstFrameVideoScope) => `${scope.projectId}:${scope.branchId}:${scope.targetObjectId}`;
function validateScope(scope: FirstFrameVideoScope) {
  if (![scope.projectId, scope.branchId, scope.targetObjectId].every(id => UUID.test(id))) throw new FirstFrameVideoError("SCOPE_INVALID", "请选择当前方案的真实镜头。");
}
async function sourceSnapshot(scope: FirstFrameVideoScope): Promise<Snapshot> {
  validateScope(scope);
  const snapshot = await api.request<Snapshot>("GET", `/projects/${scope.projectId}?${new URLSearchParams({ branchId: scope.branchId })}`);
  if (snapshot.project.id !== scope.projectId || snapshot.project.branchId !== scope.branchId) throw new FirstFrameVideoError("SCOPE_CHANGED", "项目或方案已变化，请重新选择镜头。");
  if (!snapshot.entities.some(row => row.id === scope.targetObjectId && row.type === "shot" && positive(row.revision))) throw new FirstFrameVideoError("TARGET_UNAVAILABLE", "当前方案中没有这个可制作的镜头。");
  return snapshot;
}
function adoptedSource(snapshot: Snapshot, scope: FirstFrameVideoScope): AdoptedFirstFrame | null {
  const entity = snapshot.entities.find(row => row.id === scope.targetObjectId && row.type === "shot");
  const selected = snapshot.takes.filter(take => take.entityId === scope.targetObjectId && take.selected && take.status !== "rejected");
  if (!entity || !positive(entity.revision) || selected.length !== 1) return null;
  const take = selected[0];
  const asset = snapshot.assets.find(row => row.id === take.assetId);
  if (!asset || !["image/png", "image/jpeg"].includes(asset.mimeType ?? "") || !positive(take.revision)) return null;
  return { entityId: entity.id, entityRevision: entity.revision, takeId: take.id, takeRevision: take.revision, assetId: asset.id };
}
function sameSource(a: AdoptedFirstFrame, b: AdoptedFirstFrame) {
  return a.entityId === b.entityId && a.entityRevision === b.entityRevision && a.takeId === b.takeId && a.takeRevision === b.takeRevision && a.assetId === b.assetId;
}
function matchesSource(map: FirstFrameSourceMap, source: AdoptedFirstFrame) {
  return map.role === "firstFrame" && map.versionPolicy === "fixed" && map.sourceEntityId === source.entityId && map.takeId === source.takeId && map.takeRevision === source.takeRevision && map.assetId === source.assetId;
}

/** Read-only. A ready result is the exact server review, never a constructed binding/digest. */
export async function readFirstFrameVideoReadiness(scope: FirstFrameVideoScope): Promise<FirstFrameVideoReadiness> {
  const snapshot = await sourceSnapshot(scope);
  let source = adoptedSource(snapshot, scope);
  const response = await api.request<ReferenceReviewResponse>("GET", `/runtime/reference-inputs?${new URLSearchParams({ ...scope, modality: "video" })}`);
  if (response.projectId !== scope.projectId || response.branchId !== scope.branchId || response.targetObjectId !== scope.targetObjectId) return blocked("SCOPE_CHANGED", "首帧预检范围已变化，请重新核对。", source);
  const capability = response.capability;
  if (!capability?.available || capability.id !== "video.first_frame" || !capability.model) return blocked("FIRST_FRAME_UNAVAILABLE", "当前渠道没有可用的首帧视频能力。", source);
  const references = Array.isArray(response.references) ? response.references : [];
  const matching = references.filter(ref => {
    const map = ref.sourceMap;
    if (!map || map.role !== "firstFrame" || map.versionPolicy !== "fixed" || map.sourceEntityId !== scope.targetObjectId) return false;
    if (source) return matchesSource(map, source);
    // A confirmed fixed binding remains the explicit image choice after video
    // adoption clears the single default Take slot. Never guess another image.
    return snapshot.takes.some(take => take.id === map.takeId && take.entityId === scope.targetObjectId && take.assetId === map.assetId && take.status !== "rejected") && snapshot.assets.some(asset => asset.id === map.assetId && ["image/png", "image/jpeg"].includes(asset.mimeType ?? ""));
  });
  if (!matching.length) return source ? blocked("FIRST_FRAME_BINDING_REQUIRED", "需要把当前已采用关键帧固定为本镜首帧输入。", source) : blocked("FIRST_FRAME_NOT_ADOPTED", "请先采用本镜关键帧，或明确核对已经固定的首帧输入。");
  const sourceSelection = source ? "adopted_image" : "confirmed_fixed_binding";
  if (!source && matching.length === 1) {
    const map = matching[0].sourceMap;
    const entity = snapshot.entities.find(row => row.id === scope.targetObjectId)!;
    source = { entityId: entity.id, entityRevision: entity.revision, takeId: map.takeId, takeRevision: map.takeRevision, assetId: map.assetId };
  }
  if (!response.ready || references.length !== 1 || matching.length !== 1 || !Array.isArray(response.unsupported) || response.unsupported.length) return blocked("FIRST_FRAME_REVIEW_REQUIRED", "首帧或其它需求引用仍有待核对项，本次没有派发。", source);
  const ref = matching[0];
  const map = ref.sourceMap;
  if (!UUID.test(ref.selection.bindingId) || !positive(ref.selection.expectedRevision) || map.bindingId !== ref.selection.bindingId || map.bindingRevision !== ref.selection.expectedRevision || !positive(map.takeRevision) || !/^[a-f0-9]{64}$/.test(response.briefDigest) || !/^[a-f0-9]{64}$/.test(map.sha256) || !["image/png", "image/jpeg"].includes(map.mimeType) || !positive(map.size) || !positive(map.width) || !positive(map.height)) return blocked("FIRST_FRAME_REVIEW_INVALID", "首帧核对信息不完整，请重新读取原输入。", source);
  return { ready: true, review: { scope: { ...scope }, source: source!, sourceSelection, selection: { ...ref.selection }, sourceMap: { ...map }, briefDigest: response.briefDigest, model: capability.model, capability } };
}

/** Called only for an explicit first-frame action. Creates no media and never adopts a candidate. */
export async function ensureFirstFrameVideoBinding(ctx: AnchorContext, targetObjectId: string): Promise<FirstFrameVideoReadiness> {
  await ctx.onBeforeMutation?.();
  const scope = { projectId: ctx.projectId, branchId: ctx.branchId, targetObjectId };
  const source = adoptedSource(await sourceSnapshot(scope), scope);
  if (!source) return readFirstFrameVideoReadiness(scope);
  const context = await api.request<{ input: { branchId: string }; bindings: ReferenceBindingRow[] }>("GET", `/projects/${ctx.projectId}/brief-context?${new URLSearchParams({ branchId: ctx.branchId })}`);
  if (context.input?.branchId !== ctx.branchId || !Array.isArray(context.bindings)) throw new FirstFrameVideoError("SCOPE_CHANGED", "引用范围已变化，请重新核对。");
  const bindings = context.bindings.filter(binding => binding.spec?.targetEntityId === targetObjectId && binding.spec.sourceEntityId === targetObjectId && binding.spec.role === "firstFrame" && binding.spec.status !== "removed");
  if (bindings.length > 1) return blocked("FIRST_FRAME_BINDING_AMBIGUOUS", "这个镜头有多条首帧引用，请先明确保留哪一条。", source);
  const prior = bindings[0];
  const current = prior?.spec;
  if (!current || current.status !== "confirmed" || current.versionPolicy !== "fixed" || current.takeId !== source.takeId || current.polarity !== "include" || current.range.kind !== "whole") {
    await submitAnchorCommand(ctx, {
      type: prior ? "reference.update" : "reference.bind", targetId: targetObjectId, entityIds: [targetObjectId],
      expected: { [targetObjectId]: source.entityRevision, ...(prior ? { [prior.id]: prior.revision } : {}) },
      payload: { id: prior?.id ?? crypto.randomUUID(), spec: { sourceEntityId: targetObjectId, targetEntityId: targetObjectId, name: "本镜已采用关键帧", role: "firstFrame", versionPolicy: "fixed", takeId: source.takeId, sourceRevision: source.entityRevision, polarity: "include", origin: "manual", status: "confirmed", explanation: "明确使用本镜已采用图片制作首帧视频；结果仍为待审候选。", priority: 50, range: { kind: "whole" } } },
    });
  }
  return readFirstFrameVideoReadiness(scope);
}

export type FirstFrameVideoControls = { durationSeconds: number; resolution: string; ratio: "adaptive" };
/** Duration is never rounded. An omitted resolution uses the channel's declared default. */
export function firstFrameVideoControls(review: FirstFrameVideoReview, durationSeconds: number, resolution?: string): FirstFrameVideoControls {
  const parameters = review.capability.parameters;
  const chosen = resolution || String(parameters?.resolution?.default ?? parameters?.resolution?.options?.[0] ?? "");
  resolution = chosen;
  const duration = parameters?.durationSeconds;
  if (!Number.isSafeInteger(durationSeconds) || !duration || typeof duration.minimum !== "number" || typeof duration.maximum !== "number" || durationSeconds < duration.minimum || durationSeconds > duration.maximum || duration.options?.length && !duration.options.includes(String(durationSeconds))) throw new FirstFrameVideoError("DURATION_UNSUPPORTED", "请求时长不在当前渠道核对范围内，请先确认实际生成秒数。");
  if (!parameters?.resolution?.options?.includes(resolution) || !parameters?.ratio?.options?.includes("adaptive")) throw new FirstFrameVideoError("CONTROL_UNSUPPORTED", "当前首帧渠道不支持所选分辨率或画幅。");
  return { durationSeconds, resolution, ratio: "adaptive" };
}
const activeStarts = new Map<string, { fingerprint: string; promise: Promise<RunRow> }>();
/** A network/unknown response is propagated with the original id; this function never retries a POST. */
export function startFirstFrameVideoRun(input: { id: string; review: FirstFrameVideoReview; goal: string; durationSeconds: number; resolution?: string; model?: string }): Promise<RunRow> {
  if (!UUID.test(input.id)) return Promise.reject(new FirstFrameVideoError("RUN_ID_INVALID", "请保留本次制作的原运行身份。"));
  const key = `${scopeKey(input.review.scope)}:${input.id}`;
  const fingerprint = JSON.stringify(input);
  const active = activeStarts.get(key);
  if (active) return active.fingerprint === fingerprint ? active.promise : Promise.reject(new FirstFrameVideoError("RUN_REQUEST_CHANGED", "同一运行身份已有不同的制作请求，请先核对原操作。"));
  const pending = startReviewed(input).finally(() => activeStarts.delete(key));
  activeStarts.set(key, { fingerprint, promise: pending });
  return pending;
}
async function startReviewed(input: { id: string; review: FirstFrameVideoReview; goal: string; durationSeconds: number; resolution?: string; model?: string }): Promise<RunRow> {
  const previous = input.review;
  const goal = input.goal.trim();
  const maxPrompt = previous.capability.parameters?.prompt?.maxLength;
  if (!goal || !positive(maxPrompt ?? 0) || Array.from(goal).length > maxPrompt!) throw new FirstFrameVideoError("PROMPT_INVALID", "请填写当前渠道支持长度以内的动作描述。");
  const video = firstFrameVideoControls(previous, input.durationSeconds, input.resolution);
  const current = await readFirstFrameVideoReadiness(previous.scope);
  if (!current.ready) throw new FirstFrameVideoError(current.code, current.message);
  const reviewed = current.review;
  if (!sameSource(previous.source, reviewed.source) || previous.model !== reviewed.model || previous.briefDigest !== reviewed.briefDigest || previous.selection.bindingId !== reviewed.selection.bindingId || previous.selection.expectedRevision !== reviewed.selection.expectedRevision || previous.sourceMap.sha256 !== reviewed.sourceMap.sha256) throw new FirstFrameVideoError("FIRST_FRAME_REVIEW_CHANGED", "关键帧、需求或模型已变化，请重新核对后再开始。");
  firstFrameVideoControls(reviewed, video.durationSeconds, video.resolution);
  const run = await api.request<RunRow>("POST", "/runtime/runs", {
    id: input.id, projectId: previous.scope.projectId, branchId: previous.scope.branchId, targetObjectId: previous.scope.targetObjectId,
    goal, modality: "video", mode: "delegate", budget: { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 1, maxOutputTokens: 500, maxDurationSeconds: 900 },
    video: input.model ? { ...video, model: input.model } : video, referenceInputs: [reviewed.selection], expectedReferenceModel: reviewed.model, expectedBriefDigest: reviewed.briefDigest,
  });
  if (run.id !== input.id || run.modality !== "video" || run.scope.projectId !== previous.scope.projectId || run.scope.branchId !== previous.scope.branchId || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== previous.scope.targetObjectId) throw new FirstFrameVideoError("RUN_RECEIPT_INVALID", "制作回执范围不完整，请保留原运行身份核对，不要重新生成。");
  return run;
}

import { api, OrafoApiError } from "./http";
import { AnchorError, listAnchorOperations, prepareAnchorOperation, readAnchorSnapshot, requireAnchor, safeAnchorError, settleAnchorOperation, submitAnchorCommand, type AnchorContext, type AnchorOperation } from "./workspace-anchors";

export type VoiceVersion = { id: string; roleId: string; version: number; name: string; provider: string; model: string; voice: string; language: string };
export type VoiceSegment = { id: string; text: string; contentRevision: number; voiceVersionId: string; pauseAfterMs: number; locked: boolean; selectedTakeId?: string; selectionNeedsReview?: boolean; readingNeedsConfirmation?: boolean };
export type VoiceDocument = { id: string; entityId: string; revision: number; document: { schemaVersion: number; voices: VoiceVersion[]; segments: VoiceSegment[] } };
export type VoiceCandidate = { id: string; revision: number; assetId: string; mimeType: string; durationMs: number; url: string; provenance?: Record<string, unknown> };
export type VoiceState = { speechDocument: VoiceDocument | null; catalog: { available: boolean; provider: string; model: string; voices: string[]; defaultVoice?: string; parameters?: { language?: { options?: string[] } } }; candidates: VoiceCandidate[]; runs?: { id: string; state: string }[]; segmentStates?: { id: string; digest: string; current: boolean }[] };
export async function readVoiceProfile(ctx: AnchorContext, entityId: string): Promise<VoiceState> {
  const anchor = requireAnchor(await readAnchorSnapshot(ctx), entityId);
  if (anchor.kind !== "voice") throw new AnchorError("请选择声线参考对象。");
  const result = await api.request<VoiceState>("GET", `/runtime/speech-documents?${new URLSearchParams({ projectId: ctx.projectId, branchId: ctx.branchId, entityId })}`);
  if (result.speechDocument && result.speechDocument.entityId !== entityId || !result.catalog || !Array.isArray(result.catalog.voices) || !Array.isArray(result.candidates)) throw new AnchorError("声线资料暂时无法核对，请刷新后再试。");
  return result;
}
export async function initializeVoiceProfile(ctx: AnchorContext, entityId: string) {
  const anchor = requireAnchor(await readAnchorSnapshot(ctx, true), entityId);
  if (anchor.kind !== "voice") throw new AnchorError("逐句文档需要声线参考对象。");
  const current = await readVoiceProfile(ctx, entityId);
  if (current.speechDocument) return current.speechDocument.id;
  const id = crypto.randomUUID();
  await submitAnchorCommand(ctx, { type: "speech.initialize", targetId: entityId, entityIds: [entityId], expected: { [entityId]: anchor.revision }, payload: { id, entityId } });
  return id;
}
function requireDocument(state: VoiceState, revision?: number): VoiceDocument {
  const doc = state.speechDocument;
  if (!doc || revision !== undefined && revision !== doc.revision) throw new AnchorError("声线文档已更新或尚未建立，请刷新后核对。");
  return doc;
}
export async function createVoiceVersion(ctx: AnchorContext, entityId: string, input: { revision: number; name: string; voice: string; language: string; roleId?: string }) {
  await readAnchorSnapshot(ctx, true);
  const state = await readVoiceProfile(ctx, entityId);
  const doc = requireDocument(state, input.revision);
  if (!state.catalog.available || state.catalog.provider !== "dashscope" || !state.catalog.voices.includes(input.voice)) throw new AnchorError("当前系统声线尚未配置或不支持所选声线，不能替换供应商或创建克隆音色。");
  if (!input.name.trim() || input.name.length > 100 || !["Auto", "Chinese", "English", "German", "Italian", "Portuguese", "Spanish", "Japanese", "Korean", "French", "Russian"].includes(input.language)) throw new AnchorError("请填写1至100字的配置名，并选择支持的语言。");
  const prior = input.roleId ? doc.document.voices.find(voice => voice.roleId === input.roleId) : undefined;
  if (input.roleId && !prior) throw new AnchorError("这个声音角色不属于当前文档。");
  const voice: VoiceVersion = { id: crypto.randomUUID(), roleId: prior?.roleId ?? crypto.randomUUID(), version: 1, name: input.name.trim(), provider: "dashscope", model: state.catalog.model, voice: input.voice, language: input.language };
  await submitAnchorCommand(ctx, { type: "speech.voice.create", targetId: entityId, entityIds: [entityId], expected: { [doc.id]: doc.revision }, payload: { id: doc.id, voice } });
  return voice.id;
}
export async function saveVoiceSample(ctx: AnchorContext, entityId: string, input: { revision: number; segmentId?: string; voiceVersionId: string; text: string }) {
  if (!input.text.trim() || Array.from(input.text).length > 600) throw new AnchorError("试听文字需为1至600字，不会自动截断。");
  await readAnchorSnapshot(ctx, true);
  const doc = requireDocument(await readVoiceProfile(ctx, entityId), input.revision);
  if (!doc.document.voices.some(voice => voice.id === input.voiceVersionId)) throw new AnchorError("请先选择已保存的声线版本。");
  const prior = input.segmentId ? doc.document.segments.find(segment => segment.id === input.segmentId) : undefined;
  if (input.segmentId && (!prior || prior.locked)) throw new AnchorError("原试听句段已变化或已锁定，未覆盖原文。");
  const id = prior?.id ?? crypto.randomUUID();
  const segments = doc.document.segments.map(segment => ({ id: segment.id, text: segment.text, voiceVersionId: segment.voiceVersionId, pauseAfterMs: segment.pauseAfterMs }));
  const sample = { id, text: input.text, voiceVersionId: input.voiceVersionId, pauseAfterMs: prior?.pauseAfterMs ?? 0 };
  const index = segments.findIndex(segment => segment.id === id);
  if (index < 0) segments.push(sample); else segments[index] = sample;
  await submitAnchorCommand(ctx, { type: "speech.save", targetId: entityId, entityIds: [entityId], expected: { [doc.id]: doc.revision }, payload: { id: doc.id, segments } });
  return id;
}
export async function startVoiceAudition(ctx: AnchorContext, entityId: string, segmentId: string, expectedRevision: number) {
  if (listAnchorOperations(ctx).some(operation => operation.kind === "voice-run" && operation.targetId === entityId && ["submitting", "unknown", "running"].includes(operation.state))) throw new AnchorError("这个声音对象已有试听任务，请先查询原任务或取消。");
  await readAnchorSnapshot(ctx, true);
  const state = await readVoiceProfile(ctx, entityId);
  const doc = requireDocument(state, expectedRevision);
  const segment = doc.document.segments.find(segment => segment.id === segmentId);
  const voice = segment && doc.document.voices.find(voice => voice.id === segment.voiceVersionId);
  if (!state.catalog.available || !segment || segment.locked || segment.readingNeedsConfirmation || !segment.text.trim() || Array.from(segment.text).length > 600 || !voice || voice.provider !== state.catalog.provider || voice.model !== state.catalog.model || !state.catalog.voices.includes(voice.voice)) throw new AnchorError("请先保存可用声线和试听文字，核对送读要求并解除句段锁定。");
  const id = crypto.randomUUID();
  const request = { id, projectId: ctx.projectId, branchId: ctx.branchId, targetObjectId: entityId, goal: segment.text, modality: "speech", mode: "delegate", speechSegment: { documentId: doc.id, segmentId: segment.id, expectedContentRevision: segment.contentRevision, voiceVersionId: segment.voiceVersionId }, budget: { maxSteps: 1, maxAudio: 1, maxImages: 0, maxVideos: 0 } };
  const operation = prepareAnchorOperation(ctx, { id, targetId: entityId, type: "voice.audition", kind: "voice-run", request });
  try {
    const run = await api.request<{ id: string; modality: string; scope: { projectId: string; branchId?: string; objectIds?: string[] } }>("POST", "/runtime/runs", request);
    if (run.id !== id || run.modality !== "speech" || run.scope.projectId !== ctx.projectId || run.scope.branchId !== ctx.branchId || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== entityId) throw new AnchorError("试听提交结果待核对，请查询原操作，不要重复提交。");
    settleAnchorOperation(ctx, operation, "running");
    return id;
  } catch (error) {
    const rejected = error instanceof OrafoApiError && [400, 401, 403, 404, 409, 422].includes(error.status);
    settleAnchorOperation(ctx, operation, rejected ? "rejected" : "unknown");
    throw rejected ? safeAnchorError(error) : new AnchorError("试听提交结果待核对，请查询原操作，不要重复提交。");
  }
}
export async function cancelVoiceAudition(ctx: AnchorContext, operation: AnchorOperation) {
  if (operation.kind !== "voice-run" || operation.projectId !== ctx.projectId || operation.branchId !== ctx.branchId) throw new AnchorError("请选择当前方案中的试听记录。");
  const run = await api.request<{ id: string; modality: string; state: string; planRevision: number; scope: { projectId: string; branchId?: string; objectIds?: string[] } }>("GET", `/runtime/runs/${operation.id}`);
  if (run.id !== operation.id || run.modality !== "speech" || run.scope.projectId !== ctx.projectId || run.scope.branchId !== ctx.branchId || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== operation.targetId) throw new AnchorError("试听记录的来源无法核对，没有取消其他对象的任务。");
  if (["succeeded", "failed", "cancelled", "interrupted"].includes(run.state)) return;
  await api.request("POST", `/runtime/runs/${run.id}/inputs`, { messageId: crypto.randomUUID(), kind: "cancel", expectedPlanRevision: run.planRevision });
}
export async function adoptVoiceSample(ctx: AnchorContext, entityId: string, segmentId: string, takeId: string, revision: number) {
  await readAnchorSnapshot(ctx, true);
  const state = await readVoiceProfile(ctx, entityId);
  const doc = requireDocument(state, revision);
  const segment = doc.document.segments.find(segment => segment.id === segmentId);
  const candidate = state.candidates.find(candidate => candidate.id === takeId);
  const current = state.segmentStates?.find(item => item.id === segmentId);
  if (!segment || segment.locked || segment.readingNeedsConfirmation || !candidate?.mimeType.startsWith("audio/") || !current?.digest || candidate.provenance?.kind !== "speech_segment" || candidate.provenance?.speechDocumentId !== doc.id || candidate.provenance?.speechSegmentId !== segmentId || candidate.provenance?.speechDigest !== current.digest) throw new AnchorError("候选与当前句文或声线版本不一致，原音频保留，仅供试听。");
  await submitAnchorCommand(ctx, { type: "speech.adopt", targetId: entityId, entityIds: [entityId], expected: { [doc.id]: doc.revision, [takeId]: candidate.revision }, payload: { id: doc.id, segmentId, takeId } });
}

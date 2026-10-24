import { api, OrafoApiError } from "./http";
import { getSnapshot } from "./projects";
import type { AssetRow, CommandResult, EntityRow, Session, Snapshot, TakeRow } from "./types";

export const ANCHOR_TAG = "orafo:anchor";
export const ANCHOR_TAGS = { prop: "orafo:anchor:prop", pose: "orafo:anchor:pose", voice: "orafo:anchor:voice" } as const;
export type AnchorKind = keyof typeof ANCHOR_TAGS;
export type AnchorContext = { session: Session; projectId: string; branchId: string; onBeforeMutation?: () => Promise<unknown>; onRefresh?: () => Promise<void> };
export type AnchorAsset = AssetRow & { sha256?: string; size?: number; createdAt?: string };
export type AnchorSnapshot = Snapshot & { assets: AnchorAsset[]; referenceBindings?: ReferenceBindingRow[] };
export type ReferenceSpec = { sourceEntityId: string; targetEntityId?: string; name: string; role: string; versionPolicy: "fixed" | "current"; takeId?: string; sourceRevision: number; polarity: "include" | "exclude"; origin: "manual" | "suggestion"; status: "proposed" | "confirmed" | "rejected" | "removed"; explanation: string; priority: number; range: { kind: "whole" } };
export type ReferenceBindingRow = { id: string; revision: number; sourceEntityId?: string; targetEntityId?: string; spec: ReferenceSpec; sourceSnapshot?: unknown };
export type WorkspaceAnchor = { id: string; kind: AnchorKind; title: string; content: string; revision: number; entity: EntityRow; position?: { x: number; y: number }; boardItemId?: string; boardItemRevision?: number; takes: (TakeRow & { asset: AnchorAsset; url: string })[] };
export type AnchorOperation = { id: string; projectId: string; branchId: string; targetId: string; type: string; nativeTargetType?: "prop"; kind: "command" | "upload" | "voice-run" | "media-run"; state: "submitting" | "accepted" | "unknown" | "rejected" | "running" | "confirmed"; createdAt: number; request: Record<string, unknown>; message?: string; retrieval?: { messageId: string; expectedPlanRevision: number; state: "submitting" | "accepted" | "unknown" | "applied" | "rejected" } };
export class AnchorError extends Error { constructor(message: string) { super(message); this.name = "AnchorError"; } }
export const UUID = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
const definiteRejection = (error: unknown) => error instanceof OrafoApiError && [400, 401, 403, 404, 409, 422].includes(error.status);
const unknownMessage = "提交结果待核对，已保留操作身份。请查询原操作，不要重复提交。";
const key = (ctx: AnchorContext) => `orafo:anchor-operations:v1:${ctx.session.workspace.id}:${ctx.session.user.id}:${ctx.projectId}:${ctx.branchId}`;
const knownStates = new Set(["submitting", "accepted", "unknown", "rejected", "running", "confirmed"]);
const pendingStates = new Set(["submitting", "unknown", "running"]);
const isPending = (entry: AnchorOperation) => pendingStates.has(entry.state) || entry.kind === "media-run" && entry.state === "accepted";
const runModalities = new Set(["image", "video", "speech"]);
function operationModality(operation: AnchorOperation): string | null {
  const modality = operation.request.modality ?? (operation.kind === "voice-run" ? "speech" : undefined);
  return typeof modality === "string" && runModalities.has(modality) && (operation.kind !== "voice-run" || modality === "speech") ? modality : null;
}
const retrievalLocks = new Set<string>();

export function listAnchorOperations(ctx: AnchorContext): AnchorOperation[] {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(key(ctx)) ?? "[]");
    if (!Array.isArray(value)) return [];
    return value.filter((entry): entry is AnchorOperation => !!entry && typeof entry === "object" && UUID.test(entry.id) && UUID.test(entry.targetId) && entry.projectId === ctx.projectId && entry.branchId === ctx.branchId && typeof entry.type === "string" && knownStates.has(entry.state) && ["command", "upload", "voice-run", "media-run"].includes(entry.kind) && Number.isFinite(entry.createdAt) && !!entry.request && typeof entry.request === "object" && !Array.isArray(entry.request));
  } catch { return []; }
}

function saveOperation(ctx: AnchorContext, operation: AnchorOperation, required = false) {
  const all = [...listAnchorOperations(ctx).filter(entry => entry.id !== operation.id), operation];
  const pending = all.filter(isPending);
  if (required && pending.length > 60) throw new AnchorError("待核对操作较多，请先查询已有操作；本次没有提交。");
  const recentLimit = Math.max(0, 60 - pending.length);
  const recent = recentLimit ? all.filter(entry => !isPending(entry)).slice(-recentLimit) : [];
  const next = [...pending, ...recent].sort((a, b) => a.createdAt - b.createdAt);
  try { localStorage.setItem(key(ctx), JSON.stringify(next)); }
  catch { if (required) throw new AnchorError("本机无法保存操作身份，本次没有提交。请检查浏览器存储后再试。"); }
}
export function prepareAnchorOperation(ctx: AnchorContext, operation: Omit<AnchorOperation, "projectId" | "branchId" | "createdAt" | "state">): AnchorOperation {
  const value: AnchorOperation = { ...operation, projectId: ctx.projectId, branchId: ctx.branchId, createdAt: Date.now(), state: "submitting" };
  if (!UUID.test(value.id) || !UUID.test(value.targetId)) throw new AnchorError("请先选择已保存的对象。");
  if (value.kind === "media-run" && (!operationModality(value) || value.request.id !== value.id || value.request.projectId !== ctx.projectId || value.request.branchId !== ctx.branchId || value.request.targetObjectId !== value.targetId)) throw new AnchorError("媒体操作的类型或原运行范围不完整，本次没有提交。");
  if (listAnchorOperations(ctx).some(entry => entry.targetId === value.targetId && ["submitting", "unknown"].includes(entry.state))) throw new AnchorError("这个对象还有结果待核对的操作，请先查询原操作。");
  if (value.kind === "media-run" && listAnchorOperations(ctx).some(entry => entry.kind === "media-run" && entry.targetId === value.targetId && ["accepted", "running"].includes(entry.state) && operationModality(entry) === operationModality(value))) throw new AnchorError("这个媒体对象的原运行尚未核对完成，请先查询原操作。");
  const payload = value.request.payload as Record<string, unknown> | undefined;
  if (value.type === "entity.create" && payload && listAnchorOperations(ctx).some(entry => entry.type === "entity.create" && ["submitting", "unknown"].includes(entry.state) && (entry.request.payload as Record<string, unknown> | undefined)?.title === payload.title && (entry.request.payload as Record<string, unknown>)?.type === payload.type)) throw new AnchorError("同名参考的创建结果仍待核对，请先查询原操作，不要再次建立。");
  saveOperation(ctx, value, true);
  const stored = listAnchorOperations(ctx).find(operation => operation.id === value.id);
  if (!stored || JSON.stringify(canonical(stored)) !== JSON.stringify(canonical(value))) throw new AnchorError("本机操作身份未完整保存，本次没有提交。请检查浏览器存储后再试。");
  return value;
}
export function settleAnchorOperation(ctx: AnchorContext, operation: AnchorOperation, state: AnchorOperation["state"], message?: string) {
  const latest = listAnchorOperations(ctx).find(entry => entry.id === operation.id);
  saveOperation(ctx, { ...operation, state, ...(latest?.retrieval ? { retrieval: latest.retrieval } : {}), ...(message ? { message } : {}) });
}
export function safeAnchorError(error: unknown): AnchorError {
  if (error instanceof AnchorError) return error;
  if (error instanceof OrafoApiError && error.status === 401) return new AnchorError("登录已过期，请重新登录后继续。");
  if (error instanceof OrafoApiError && (error.status === 409 || /revision|source_changed|conflict/i.test(error.code))) return new AnchorError("资料或来源已变化，已保留当前草稿。请刷新并核对新版本。");
  return new AnchorError("这次操作没有完成，请核对资料和当前权限后再试。");
}

export async function readAnchorSnapshot(ctx: AnchorContext, mutation = false): Promise<AnchorSnapshot> {
  if (mutation) await ctx.onBeforeMutation?.();
  const snapshot = await getSnapshot(ctx.projectId) as AnchorSnapshot;
  if (snapshot.project.id !== ctx.projectId || snapshot.project.branchId !== ctx.branchId) throw new AnchorError("当前项目或方案已变化，请重新打开创作参考。");
  return snapshot;
}
export function collectWorkspaceAnchors(snapshot: AnchorSnapshot): WorkspaceAnchor[] {
  return snapshot.entities.flatMap(entity => {
    const tags = Array.isArray(entity.properties?.tags) ? entity.properties.tags : [];
    if (entity.type !== "prop" && !tags.includes(ANCHOR_TAG)) return [];
    const kind: AnchorKind | null = entity.type === "prop" ? "prop" : entity.type === "reference" && tags.includes(ANCHOR_TAGS.pose) ? "pose" : entity.type === "audio" && tags.includes(ANCHOR_TAGS.voice) ? "voice" : null;
    if (!kind) return [];
    const takes = snapshot.takes.filter(take => take.entityId === entity.id && take.status !== "rejected").flatMap(take => {
      const asset = snapshot.assets.find(asset => asset.id === take.assetId);
      return asset && anchorAcceptsAsset(kind, asset) ? [{ ...take, asset, url: `/api/v1/assets/${asset.id}/file` }] : [];
    }).sort((a, b) => b.createdAt.localeCompare(a.createdAt));
    const item = snapshot.boardItems.find(item => item.entityId === entity.id);
    return [{ id: entity.id, kind, title: entity.title, content: typeof entity.content === "string" ? entity.content : "", revision: entity.revision, entity, ...(item ? { position: { x: item.x, y: item.y }, boardItemId: item.id, boardItemRevision: item.revision } : {}), takes }];
  });
}
export function anchorAcceptsAsset(kind: AnchorKind, asset: Pick<AnchorAsset, "mimeType">): boolean {
  return kind === "voice" ? !!asset.mimeType?.startsWith("audio/") : asset.mimeType === "image/png" || asset.mimeType === "image/jpeg";
}
export function anchorReferenceScopeAllowed(projectId: string, sourceProjectId: unknown, targetType: string | undefined, role: string, policy: string): boolean {
  return typeof sourceProjectId !== "string" || sourceProjectId === projectId || targetType === "shot" && role === "object" && policy === "fixed";
}
export function requireAnchor(snapshot: AnchorSnapshot, id: string): WorkspaceAnchor {
  const anchor = collectWorkspaceAnchors(snapshot).find(anchor => anchor.id === id);
  if (!anchor) throw new AnchorError("这个创作参考已移除或不在当前方案。");
  return anchor;
}
/** A disappeared selection never borrows another object's editor or draft. */
export function resolveWorkspaceAnchorSelection(anchors: WorkspaceAnchor[], chosenId: string, previous: WorkspaceAnchor | null) {
  const current = anchors.find(anchor => anchor.id === chosenId);
  return { anchor: current ?? (previous?.id === chosenId ? previous : null), missing: !!chosenId && !current };
}
function textInput(title: string, content: string) {
  if (!title.trim() || Array.from(title.trim()).length > 80 || content.length > 24_000) throw new AnchorError("名称需为1至80字，说明最多24,000字。");
}
function canonical(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(canonical);
  if (value && typeof value === "object") return Object.fromEntries(Object.entries(value).sort(([a], [b]) => a.localeCompare(b)).map(([name, child]) => [name, canonical(child)]));
  return value;
}

export async function submitAnchorCommand(ctx: AnchorContext, input: { type: string; payload: Record<string, unknown>; targetId: string; nativeTargetType?: "prop"; entityIds: string[]; expected: Record<string, number> }): Promise<CommandResult> {
  const id = crypto.randomUUID();
  const request = { schemaVersion: 1, commandId: id, correlationId: id, type: input.type, workspaceId: ctx.session.workspace.id, projectId: ctx.projectId, branchId: ctx.branchId, actor: { kind: "user", id: ctx.session.user.id }, scope: { entityIds: [...new Set(input.entityIds)] }, expectedRevisions: input.expected, payload: input.payload };
  const operation = prepareAnchorOperation(ctx, { id, targetId: input.targetId, ...(input.nativeTargetType ? { nativeTargetType: input.nativeTargetType } : {}), kind: "command", type: input.type, request });
  try {
    const result = await api.request<CommandResult>("POST", `/projects/${ctx.projectId}/commands`, request, {}, { keepalive: true });
    if (result.commandId !== id) throw new AnchorError(unknownMessage);
    settleAnchorOperation(ctx, operation, "accepted");
    try { await ctx.onRefresh?.(); } catch { /* The accepted write is not an unknown result merely because refresh failed. */ }
    return result;
  } catch (error) {
    const rejected = definiteRejection(error);
    settleAnchorOperation(ctx, operation, rejected ? "rejected" : "unknown");
    throw rejected ? safeAnchorError(error) : new AnchorError(unknownMessage);
  }
}
export async function createWorkspaceAnchor(ctx: AnchorContext, input: { kind: AnchorKind; title: string; content: string; id?: string; properties?: Record<string, unknown>; expected?: Record<string, number> }): Promise<string> {
  textInput(input.title, input.content);
  if (!Object.hasOwn(ANCHOR_TAGS, input.kind)) throw new AnchorError("请选择道具、站位图或声线参考。");
  const nativeType = { prop: "prop", pose: "reference", voice: "audio" }[input.kind];
  if (listAnchorOperations(ctx).some(operation => operation.type === "entity.create" && ["submitting", "unknown"].includes(operation.state) && (operation.request.payload as Record<string, unknown> | undefined)?.title === input.title.trim() && (operation.request.payload as Record<string, unknown>).type === nativeType)) throw new AnchorError("同名参考的创建结果仍待核对，请先查询原操作，不要再次建立。");
  const snapshot = await readAnchorSnapshot(ctx, true);
  const id = input.id ?? crypto.randomUUID();
  if (!UUID.test(id) || snapshot.entities.some(entity => entity.id === id)) throw new AnchorError("参考对象身份已存在或无法核对，请重新读取原对象。");
  const ownIds = new Set(collectWorkspaceAnchors(snapshot).map(anchor => anchor.id));
  // Legacy uploads use far-off board rows. They do not determine the visible
  // reference area, and no existing object is moved to make room for a new one.
  const placed = snapshot.boardItems.filter(item => Number.isFinite(item.x) && Number.isFinite(item.y) && Math.abs(item.x) < 50000 && Math.abs(item.y) < 50000);
  const main = placed.filter(item => !ownIds.has(item.entityId));
  const baseX = Math.max(680, ...main.map(item => item.x + (item.width ?? 240))) + 100;
  const baseY = Math.max(40, Math.min(80, ...main.map(item => item.y)));
  let position: { x: number; y: number } | undefined;
  for (let slot = 0; slot < 2000; slot++) {
    const candidate = { x: baseX + slot % 3 * 300, y: baseY + Math.floor(slot / 3) * 300 };
    if (!placed.some(item => candidate.x < item.x + (item.width ?? 240) + 25 && candidate.x + 265 > item.x && candidate.y < item.y + (item.height ?? 240) + 25 && candidate.y + 265 > item.y)) { position = candidate; break; }
  }
  if (!position) throw new AnchorError("暂时没有找到空的参考区域，请整理画布位置后再建立对象。");
  await submitAnchorCommand(ctx, { type: "entity.create", targetId: id, ...(input.kind === "prop" ? { nativeTargetType: "prop" } : {}), entityIds: [id, ...Object.keys(input.expected ?? {})], expected: input.expected ?? {}, payload: { id, type: nativeType, title: input.title.trim(), content: input.content, properties: { ...input.properties, tags: [ANCHOR_TAG, ANCHOR_TAGS[input.kind]] }, ...position } });
  return id;
}
export async function updateWorkspaceAnchor(ctx: AnchorContext, id: string, input: { title: string; content: string; revision: number }) {
  textInput(input.title, input.content);
  const anchor = requireAnchor(await readAnchorSnapshot(ctx, true), id);
  if (anchor.revision !== input.revision) throw new AnchorError("资料已更新，已保留你的草稿。请先核对当前版本。");
  await submitAnchorCommand(ctx, { type: "entity.update", targetId: id, ...(anchor.kind === "prop" ? { nativeTargetType: "prop" } : {}), entityIds: [id], expected: { [id]: anchor.revision }, payload: { id, title: input.title.trim(), content: input.content } });
}
export async function uploadWorkspaceAnchor(ctx: AnchorContext, id: string, file: Blob, name: string) {
  const anchor = requireAnchor(await readAnchorSnapshot(ctx, true), id);
  if (!anchorAcceptsAsset(anchor.kind, { mimeType: file.type }) || file.size < 1 || file.size > 100_000_000) throw new AnchorError(anchor.kind === "voice" ? "请选择100MB以内的音频文件。" : "请选择100MB以内的PNG或JPEG图片。");
  const operation = prepareAnchorOperation(ctx, { id: crypto.randomUUID(), targetId: id, type: "asset.upload", kind: "upload", request: { entityId: id, name: name.slice(0, 300), mimeType: file.type } });
  const form = new FormData(); form.append("file", file, name); form.append("branchId", ctx.branchId); form.append("entityId", id);
  try {
    const result = await api.request<{ asset: AnchorAsset; take: TakeRow | null; entityId: string }>("POST", `/projects/${ctx.projectId}/assets`, form, { "Idempotency-Key": operation.id });
    if (!result.take || result.entityId !== id || result.take.entityId !== id || result.take.assetId !== result.asset.id || !anchorAcceptsAsset(anchor.kind, result.asset)) throw new AnchorError(unknownMessage);
    settleAnchorOperation(ctx, operation, "accepted");
    try { await ctx.onRefresh?.(); } catch { /* The upload receipt remains authoritative. */ }
    return result.take.id;
  } catch (error) { const rejected = definiteRejection(error); settleAnchorOperation(ctx, operation, rejected ? "rejected" : "unknown"); throw rejected ? safeAnchorError(error) : new AnchorError(unknownMessage); }
}
export async function reuseWorkspaceAnchorMedia(ctx: AnchorContext, id: string, sourceTakeId: string) {
  const snapshot = await readAnchorSnapshot(ctx, true);
  const anchor = requireAnchor(snapshot, id);
  const take = snapshot.takes.find(take => take.id === sourceTakeId && take.status !== "rejected");
  const source = take && snapshot.entities.find(entity => entity.id === take.entityId);
  const asset = take && snapshot.assets.find(asset => asset.id === take.assetId);
  if (anchor.kind !== "prop" || !take || !source || !asset || !anchorAcceptsAsset("prop", asset) || !/^[a-f0-9]{64}$/i.test(asset.sha256 ?? "")) throw new AnchorError("请选择当前项目中有原候选与原件校验值的PNG或JPEG图片；同源复用仅用于道具。");
  const takeId = crypto.randomUUID();
  await submitAnchorCommand(ctx, { type: "take.reuse", targetId: id, entityIds: [source.id, id], expected: { [source.id]: source.revision, [take.id]: take.revision, [id]: anchor.revision }, payload: { id: takeId, entityId: id, sourceEntityId: source.id, sourceTakeId: take.id, assetId: asset.id, sha256: asset.sha256, label: (asset.name || anchor.title).slice(0, 300) } });
  return takeId;
}
export async function adoptWorkspaceAnchorTake(ctx: AnchorContext, id: string, takeId: string) {
  const anchor = requireAnchor(await readAnchorSnapshot(ctx, true), id);
  const take = anchor.takes.find(take => take.id === takeId);
  if (!take) throw new AnchorError("只能采用属于当前参考对象且类型匹配的候选。");
  if (take.selected) return;
  await submitAnchorCommand(ctx, { type: "take.select", targetId: id, entityIds: [id], expected: { [id]: anchor.revision, [take.id]: take.revision }, payload: { id: take.id } });
}

type RetrievalInput = { messageId: string; runId: string; kind: string; expectedPlanRevision: number; receipt: string };
type RetrievalRun = { id: string; modality: string; state: string; step: number; planRevision: number; reason?: string; scope?: { projectId: string; branchId?: string; objectIds?: string[] } };
type RetrievalAttempt = { operationId: string; runId: string; step: number; status: string; request: { operationId: string; modality: string; runId?: string }; result?: { providerJob?: { id: string; kind: string } }; error?: { code: string; certainty: string } };

/** Explicitly retrieve one accepted receipt. This never creates a Run or adopts a Take. */
export async function continueAnchorMediaRetrieval(ctx: AnchorContext, operation: AnchorOperation): Promise<string> {
  return continueOriginalMediaInput(ctx, operation, "receipt");
}

/** An explicit repair action for a known local compilation failure, with no attempt at all. */
export async function continueUnsentMediaRun(ctx: AnchorContext, operation: AnchorOperation): Promise<string> {
  return continueOriginalMediaInput(ctx, operation, "unsent");
}

async function continueOriginalMediaInput(ctx: AnchorContext, operation: AnchorOperation, purpose: "receipt" | "unsent"): Promise<string> {
  const lock = `${key(ctx)}:${operation.id}`;
  if (retrievalLocks.has(lock)) throw new AnchorError("原结果正在核对，请稍候。");
  retrievalLocks.add(lock);
  try {
    const current = listAnchorOperations(ctx).find(item => item.id === operation.id) ?? operation;
    const modality = operationModality(current);
    if (!["media-run", "voice-run"].includes(current.kind) || !modality || !UUID.test(current.id) || !UUID.test(current.targetId) || current.projectId !== ctx.projectId || current.branchId !== ctx.branchId || ["id", "projectId", "branchId", "targetObjectId"].some(field => current.request[field] !== undefined && current.request[field] !== ({ id: current.id, projectId: ctx.projectId, branchId: ctx.branchId, targetObjectId: current.targetId } as Record<string, string>)[field])) throw new AnchorError("原运行的类型或范围无法核对，没有继续取回。");
    const prior = current.retrieval;
    if (prior && !["applied", "rejected"].includes(prior.state)) {
      if (!UUID.test(prior.messageId) || !Number.isSafeInteger(prior.expectedPlanRevision) || prior.expectedPlanRevision < 1) throw new AnchorError("原取回请求身份损坏，没有重新提交。");
      const result = await api.request<{ inputs: RetrievalInput[] }>("GET", `/runtime/runs/${current.id}/inputs`);
      const receipt = result.inputs?.find(input => input.messageId === prior.messageId);
      if (!receipt) return "原取回请求仍待核对；保留原输入身份，没有重新提交。";
      if (receipt.runId !== current.id || receipt.kind !== "resume" || receipt.expectedPlanRevision !== prior.expectedPlanRevision || !["received", "applied", "rejected", "superseded"].includes(receipt.receipt)) throw new AnchorError("原取回请求回执无法核对，没有重新提交。");
      saveOperation(ctx, { ...current, retrieval: { ...prior, state: receipt.receipt === "received" ? "accepted" : receipt.receipt === "applied" ? "applied" : "rejected" } }, true);
      return receipt.receipt === "received" ? "原取回请求已登记，等待原运行处理；没有重新生成。" : receipt.receipt === "applied" ? "原取回请求已执行，请刷新原运行检查结果；没有重新生成。" : "原取回请求未被应用，请核对当前方案和权限。";
    }
    const run = await api.request<RetrievalRun>("GET", `/runtime/runs/${current.id}`);
    if (run.id !== current.id || run.modality !== modality || run.scope?.projectId !== ctx.projectId || run.scope.branchId !== ctx.branchId || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== current.targetId) throw new AnchorError("原运行记录的来源无法核对，没有继续取回。");
    if (run.state === "succeeded") { settleAnchorOperation(ctx, current, "confirmed"); return "原运行已完成，请检查候选后明确采用；没有重新生成。"; }
    const reason = purpose === "receipt" ? "PROVIDER_RETRIEVAL_PENDING:" : "CONTROL_UNSUPPORTED:";
    if (!["video", "speech"].includes(modality) || run.state !== "waiting_input" || !run.reason?.startsWith(reason) || !Number.isSafeInteger(run.step) || run.step < 0 || !Number.isSafeInteger(run.planRevision) || run.planRevision < 1) throw new AnchorError(purpose === "receipt" ? "仅有已保存供应商票据的待取回运行可以继续；其他待核对状态不会重试。" : "仅能明确继续尚未发送且输入控制已修复的原任务；其他状态不会重试。");
    const result = await api.request<{ attempts: RetrievalAttempt[] }>("GET", `/runtime/runs/${current.id}/attempts`);
    const attempts = result.attempts;
    if (!Array.isArray(attempts)) throw new AnchorError("原请求记录不完整，没有继续原任务。");
    if (purpose === "unsent") {
      if (attempts.length !== 0) throw new AnchorError("原任务存在发送记录，不能按未发送任务继续；请核对原票据。");
    } else {
      if (!attempts.length || attempts.some(attempt => attempt.runId !== current.id || !Number.isSafeInteger(attempt.step))) throw new AnchorError("原票据记录不完整，没有继续取回。");
      const latestStep = Math.max(...attempts.map(attempt => attempt.step));
      const latest = attempts.filter(attempt => attempt.step === latestStep);
      const attempt = latest[0];
      const expectedKind = modality === "video" ? "minimax-video-v2" : "dashscope-tts";
      if (latest.length !== 1 || attempt.step !== run.step || attempt.status !== "accepted_pending" || attempt.error?.code !== "PROVIDER_RETRIEVAL_PENDING" || attempt.error.certainty !== "accepted_pending" || !attempt.result?.providerJob?.id?.trim() || attempt.result.providerJob.id.length > 200 || attempt.result.providerJob.kind !== expectedKind || attempt.operationId !== `${run.id}-step-${String(attempt.step).padStart(4, "0")}` || attempt.request?.operationId !== attempt.operationId || attempt.request.modality !== modality || attempt.request.runId && attempt.request.runId !== run.id) throw new AnchorError("原票据与当前等待步骤不匹配，没有继续取回。");
    }
    const retrieval: NonNullable<AnchorOperation["retrieval"]> = { messageId: crypto.randomUUID(), expectedPlanRevision: run.planRevision, state: "submitting" };
    const prepared = { ...current, retrieval };
    saveOperation(ctx, prepared, true); // A lost response must retain this exact input identity.
    try {
      const receipt = await api.request<RetrievalInput>("POST", `/runtime/runs/${run.id}/inputs`, { messageId: retrieval.messageId, kind: "resume", expectedPlanRevision: run.planRevision });
      if (receipt.messageId !== retrieval.messageId || receipt.runId !== run.id || receipt.kind !== "resume" || receipt.expectedPlanRevision !== run.planRevision || !["received", "applied"].includes(receipt.receipt)) throw new AnchorError("原取回请求回执不完整，请查询原输入，不要重新提交。");
      saveOperation(ctx, { ...prepared, retrieval: { ...retrieval, state: receipt.receipt === "applied" ? "applied" : "accepted" } }, true);
      return purpose === "receipt" ? "已请求继续取回原票据结果；没有新建生成运行，也没有采用候选。" : "已请求在输入修复后继续原任务；没有新建生成运行，也没有采用候选。";
    } catch (error) {
      saveOperation(ctx, { ...prepared, retrieval: { ...retrieval, state: definiteRejection(error) ? "rejected" : "unknown" } }, true);
      throw definiteRejection(error) ? safeAnchorError(error) : new AnchorError("取回请求结果待核对，已保留原输入身份；下次仅查询原回执，不会重新提交。");
    }
  } finally { retrievalLocks.delete(lock); }
}

export async function inspectAnchorOperation(ctx: AnchorContext, operation: AnchorOperation): Promise<string> {
  if (!UUID.test(operation.id) || !UUID.test(operation.targetId) || operation.projectId !== ctx.projectId || operation.branchId !== ctx.branchId) throw new AnchorError("这条操作不属于当前项目方案。");
  try {
    if (operation.kind === "voice-run" || operation.kind === "media-run") {
      const modality = operationModality(operation);
      if (!modality || ["id", "projectId", "branchId", "targetObjectId"].some(field => operation.request[field] !== undefined && operation.request[field] !== ({ id: operation.id, projectId: ctx.projectId, branchId: ctx.branchId, targetObjectId: operation.targetId } as Record<string, string>)[field])) throw new AnchorError("原运行记录的类型或范围无法核对，没有重新提交。");
      const run = await api.request<{ id: string; modality: string; state: string; scope?: { projectId: string; branchId?: string; objectIds?: string[] } }>("GET", `/runtime/runs/${operation.id}`);
      if (!run || run.id !== operation.id || run.modality !== modality || run.scope?.projectId !== ctx.projectId || run.scope?.branchId !== ctx.branchId || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== operation.targetId) throw new AnchorError("原运行记录的来源无法核对，未采用任何结果。");
      const failed = ["failed", "cancelled", "interrupted"].includes(run.state);
      const known = ["queued", "running", "pausing", "cancel_requested", "waiting_input", "waiting_approval", "paused"].includes(run.state);
      settleAnchorOperation(ctx, operation, run.state === "succeeded" ? "confirmed" : failed ? "rejected" : known ? "running" : "unknown");
      if (operation.kind === "voice-run") return run.state === "succeeded" ? "试听已完成，可在声线配置中核对候选后采用。" : failed ? "这次试听没有完成，原句和已采用音频未改动。" : "原试听仍在处理中或待核对，未重新调用模型。";
      return run.state === "succeeded" ? "原制作运行已完成，请检查真实候选后明确采用；没有重新生成。" : failed ? "原制作运行已结束，已有候选与采用保留；没有重新生成。" : "原制作运行仍在处理或等待核对，已保留原身份；没有重新生成。";
    }
    if (operation.type.startsWith("speech.")) {
      const result = await api.request<CommandResult>("GET", `/runtime/speech-documents/commands/${operation.id}?${new URLSearchParams({ projectId: ctx.projectId, branchId: ctx.branchId })}`);
      if (result.commandId === operation.id) { settleAnchorOperation(ctx, operation, "confirmed"); return "已查到原命令回执。"; }
    }
    const originalPayload = operation.request.payload as Record<string, unknown> | undefined;
    const propSourceCommand = ["entity.create", "entity.update"].includes(operation.type) && (operation.nativeTargetType === "prop" || originalPayload?.type === "prop" || !!originalPayload?.properties && Object.hasOwn(originalPayload.properties as object, "novelCanonSources"));
    if (["reference.bind", "reference.update", "reference.delete", "board.item.delete", "take.select", "take.reuse", "novel.episode.link", "novel.episode.prop.reuse"].includes(operation.type) || propSourceCommand) {
      const original = operation.request;
      const actor = original.actor as { kind?: unknown; id?: unknown } | undefined;
      const scope = original.scope as { entityIds?: unknown } | undefined;
      if (operation.kind !== "command" || original.type !== operation.type || original.commandId !== operation.id || original.projectId !== ctx.projectId || original.branchId !== ctx.branchId || original.workspaceId !== ctx.session.workspace.id || actor?.kind !== "user" || actor.id !== ctx.session.user.id || !Array.isArray(scope?.entityIds) || !scope.entityIds.includes(operation.targetId)) throw new AnchorError("原命令记录的身份或范围无法核对，没有重新提交。");
      const receipt = await api.request<{ kind?: string; schemaVersion?: number; state?: string; identity?: { workspaceId?: string; projectId?: string; branchId?: string; commandId?: string }; request?: Record<string, unknown>; result?: { commandId?: string; branchId?: string }; code?: string }>("GET", `/projects/${ctx.projectId}/commands/${operation.id}/receipt?branchId=${ctx.branchId}`);
      const identity = receipt.identity;
      const same = receipt.kind === "command-receipt" && receipt.schemaVersion === 1 && identity?.workspaceId === ctx.session.workspace.id && identity.projectId === ctx.projectId && identity.branchId === ctx.branchId && identity.commandId === operation.id && !!receipt.request && JSON.stringify(canonical(receipt.request)) === JSON.stringify(canonical(original));
      if (same && receipt.state === "accepted" && receipt.result?.commandId === operation.id && receipt.result.branchId === ctx.branchId) {
        settleAnchorOperation(ctx, operation, "confirmed");
        return "已查到原命令的完整提交回执；后来的修改保留，没有重新提交。";
      }
      if (same && receipt.state === "rejected" && !receipt.result && typeof receipt.code === "string" && !!receipt.code) {
        settleAnchorOperation(ctx, operation, "rejected");
        return "原命令已明确拒绝，没有重新提交；请刷新后核对当前资料。";
      }
      return "原完整回执暂不能核对。已保留原身份，没有重新提交。";
    }
    const snapshot = await readAnchorSnapshot(ctx);
    const payload = operation.request.payload as Record<string, unknown> | undefined;
    let matches = false;
    if (operation.kind === "upload") matches = snapshot.takes.some(take => take.entityId === operation.targetId && take.provenance?.operationId === operation.id);
    else if (payload && ["entity.create", "entity.update"].includes(operation.type)) {
      const entity = snapshot.entities.find(entity => entity.id === operation.targetId);
      const expected = operation.request.expectedRevisions as Record<string, number>;
      matches = !!entity && entity.title === payload.title && entity.content === payload.content && (operation.type === "entity.create" ? entity.revision === 1 && entity.type === payload.type && JSON.stringify(canonical(entity.properties)) === JSON.stringify(canonical(payload.properties)) : entity.revision === expected[operation.targetId] + 1);
    }
    if (matches) { settleAnchorOperation(ctx, operation, "confirmed"); return "已核对当前保存结果；没有重新提交。"; }
  } catch (error) { if (error instanceof AnchorError) throw error; }
  return "还不能确认原操作结果。已保留记录，请稍后继续查询，不会重新提交。";
}

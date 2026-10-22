import { z } from "zod";
import { currentSession } from "./auth";
import { api, OrafoApiError } from "./http";
import { readScriptContent } from "./script-content";
import type { EntityRow, Session, Snapshot } from "./types";

export const EMOTION_DESIGN_FORMAT = "orafo:emotion-design:v1";
const uuid = z.string().uuid();
const revision = z.number().int().positive().max(Number.MAX_SAFE_INTEGER);
const sha = z.string().regex(/^[a-f0-9]{64}$/);
const limited = (max: number) => z.string().refine(value => Array.from(value).length <= max && !value.includes("\u0000") && !/[\uD800-\uDFFF]/u.test(value));
const feeling = limited(500).refine(value => value.trim().length > 0);
const feelings = (max: number) => z.array(feeling).max(max).refine(value => new Set(value).size === value.length);
const sourceSchema = z.object({ kind: z.enum(["entity", "script"]), id: uuid, revision, sha256: sha }).strict();
const anchorSchema = z.object({
  sourceKind: z.enum(["entity", "script"]), sourceId: uuid, sourceRevision: revision,
  blockId: uuid.optional(), blockRevision: revision.optional(), blockSHA256: sha.optional(),
  start: z.number().int().nonnegative().max(10000000), end: z.number().int().positive().max(10000000),
  quote: limited(4000).refine(value => value.length > 0), sha256: sha,
}).strict().refine(value => value.end > value.start && value.end - value.start === Array.from(value.quote).length && (value.sourceKind === "script"
  ? !!value.blockId && value.blockRevision !== undefined && !!value.blockSHA256
  : value.blockId === undefined && value.blockRevision === undefined && value.blockSHA256 === undefined));
const intentSchema = z.object({
  audience: limited(1000), context: limited(1000), medium: z.enum(["text", "image", "image_sequence", "audio", "video", "mixed"]),
  primary: feelings(2), secondary: feelings(3), aftertaste: limited(500), constraints: feelings(20),
}).strict();
const references = z.array(uuid).max(16).refine(value => new Set(value).size === value.length);
const beatSchema = z.object({ id: uuid, title: limited(120).refine(value => value.trim().length > 0), anchor: anchorSchema, event: limited(1000), choice: limited(500), cost: limited(500), feeling: limited(200) }).strict();
const revealSchema = z.object({ id: uuid, fact: limited(1000).refine(value => value.trim().length > 0), setupBeatIds: references, revealBeatId: uuid, payoffBeatIds: references, audienceBefore: limited(1000), audienceAfter: limited(1000) }).strict();
const findingSchema = z.object({ id: uuid, beatId: uuid.optional(), revealId: uuid.optional(), code: limited(100).refine(value => value.length > 0), message: limited(1000).refine(value => value.trim().length > 0), severity: z.enum(["warning", "suggestion"]), status: z.literal("open"), anchor: anchorSchema.optional() }).strict();
const reviewSchema = z.object({ method: z.literal("deterministic"), noteRevision: revision, source: sourceSchema, designDigest: sha, beatIds: z.array(uuid).min(1).max(64), findings: z.array(findingSchema).max(512) }).strict();
const designSchema = z.object({
  format: z.literal(EMOTION_DESIGN_FORMAT), schemaVersion: z.literal(1), ownerProjectId: uuid, ownerBranchId: uuid, ownerEntityId: uuid,
  source: sourceSchema.nullable(), intent: intentSchema, beats: z.array(beatSchema).max(64), reveals: z.array(revealSchema).max(32), review: reviewSchema.optional(),
}).strict();

export type EmotionSource = z.infer<typeof sourceSchema>;
export type EmotionAnchor = z.infer<typeof anchorSchema>;
export type EmotionIntent = z.infer<typeof intentSchema>;
export type EmotionBeat = z.infer<typeof beatSchema>;
export type EmotionReveal = z.infer<typeof revealSchema>;
export type EmotionReview = z.infer<typeof reviewSchema>;
export type EmotionDesign = z.infer<typeof designSchema>;
export type EmotionScope = { projectId: string; branchId: string; entityId: string };
export type EmotionRecord = { id: string; revision: number; design: EmotionDesign; foreignOwner: boolean };
export type EmotionTextBlock = { id?: string; revision?: number; text: string; sha256: string };
export type EmotionContext = { scope: EmotionScope; targetRevision: number; source: EmotionSource; text: string; blocks: EmotionTextBlock[]; record: EmotionRecord | null };
export type EmotionDraft = Pick<EmotionDesign, "source" | "intent" | "beats" | "reveals">;

export class EmotionDesignError extends Error {
  constructor(message: string, public readonly code = "emotion_design_invalid") { super(message); this.name = "EmotionDesignError"; }
}
const fail = (message: string, code?: string): never => { throw new EmotionDesignError(message, code); };
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);
export async function emotionHash(value: string): Promise<string> {
  return [...new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(value)))].map(value => value.toString(16).padStart(2, "0")).join("");
}
export function sameEmotionSource(left: EmotionSource | null, right: EmotionSource | null): boolean { return left === null || right === null ? left === right : left.kind === right.kind && left.id === right.id && left.revision === right.revision && left.sha256 === right.sha256; }
export function emotionSourceNeedsRefresh(context: Pick<EmotionContext, "text" | "source">, source: EmotionSource | null): boolean { return source ? !sameEmotionSource(context.source, source) : context.text.length > 0; }
export function emotionDraft(design: EmotionDesign): EmotionDraft { return structuredClone({ source: design.source, intent: design.intent, beats: design.beats, reveals: design.reveals }); }
export function emptyEmotionDraft(context: EmotionContext, medium: EmotionIntent["medium"] = "text"): EmotionDraft {
  return { source: context.text.length ? { ...context.source } : null, intent: { audience: "", context: "", medium, primary: [], secondary: [], aftertaste: "", constraints: [] }, beats: [], reveals: [] };
}
function ordered(value: unknown): unknown { return Array.isArray(value) ? value.map(ordered) : object(value) ? Object.fromEntries(Object.keys(value).sort().map(key => [key, ordered(value[key])])) : value; }
export function emotionDraftKey(draft: EmotionDraft): string { return JSON.stringify(ordered(draft)); }
export function decodeEmotionDesign(value: unknown): EmotionDesign {
  const parsed = designSchema.safeParse(value);
  if (!parsed.success) return fail("创作意图记录的格式无法核对，请保留原记录重新读取。", "emotion_record_invalid");
  const design = parsed.data;
  const beatIds = new Set(design.beats.map(beat => beat.id));
  const revealIds = new Set(design.reveals.map(reveal => reveal.id));
  if (beatIds.size !== design.beats.length || revealIds.size !== design.reveals.length || design.reveals.some(reveal => beatIds.has(reveal.id))
    || (!design.source && (design.beats.length || design.reveals.length))
    || design.reveals.some(reveal => [...reveal.setupBeatIds, reveal.revealBeatId, ...reveal.payoffBeatIds].some(id => !beatIds.has(id)))
    || design.review && (new Set(design.review.beatIds).size !== design.review.beatIds.length || design.review.beatIds.some(id => !beatIds.has(id)) || new Set(design.review.findings.map(finding => finding.id)).size !== design.review.findings.length || design.review.findings.some(finding => finding.beatId && !beatIds.has(finding.beatId) || finding.revealId && !revealIds.has(finding.revealId)))) return fail("创作意图记录的引用无法核对，请保留原记录重新读取。", "emotion_record_invalid");
  return design;
}
function assertScope(scope: EmotionScope) {
  if (![scope.projectId, scope.branchId, scope.entityId].every(value => uuid.safeParse(value).success)) fail("请先保存当前作品，再打开创作意图。", "scope_mismatch");
}
function isRecord(entity: EntityRow) { return entity.type === "note" && Array.isArray(entity.properties?.tags) && entity.properties.tags.includes(EMOTION_DESIGN_FORMAT); }
function noteDesign(entity: EntityRow): EmotionDesign {
  if (typeof entity.content !== "string" || new TextEncoder().encode(entity.content).length > 256 * 1024) return fail("创作意图记录无法读取，请保留原记录。", "emotion_record_invalid");
  try { return decodeEmotionDesign(JSON.parse(entity.content)); } catch (error) { if (error instanceof EmotionDesignError) throw error; return fail("创作意图记录无法读取，请保留原记录。", "emotion_record_invalid"); }
}
export async function emotionContextFromSnapshot(scope: EmotionScope, snap: Snapshot): Promise<EmotionContext> {
  assertScope(scope);
  if (snap.project.id !== scope.projectId || snap.project.branchId !== scope.branchId) return fail("当前作品或分支已变化，请重新打开创作意图。", "scope_mismatch");
  const entity = snap.entities.find(entity => entity.id === scope.entityId);
  if (!entity || !Number.isSafeInteger(entity.revision) || entity.revision < 1 || entity.type === "note") return fail("当前作品对象已变化，请重新打开。", "scope_mismatch");
  const canonical = (snap.scripts as unknown[] | undefined)?.filter(row => object(row) && row.entityId === entity.id) ?? [];
  if (canonical.length > 1) return fail("原文存在多个活跃版本，请先核对权威文稿。", "emotion_source_changed");
  let blocks: EmotionTextBlock[];
  let kind: EmotionSource["kind"] = "entity", sourceId = entity.id, sourceRevision = entity.revision;
  if (canonical.length) {
    const row = canonical[0];
    if (!object(row) || !uuid.safeParse(row.id).success || !revision.safeParse(row.revision).success || !object(row.document) || row.document.schemaVersion !== 1 || !Array.isArray(row.document.blocks)) return fail("结构化原稿暂时无法核对，没有改用旧正文。", "emotion_source_changed");
    kind = "script"; sourceId = row.id as string; sourceRevision = row.revision as number;
    const seen = new Set<string>();
    blocks = await Promise.all(row.document.blocks.map(async block => {
      if (!object(block) || !uuid.safeParse(block.id).success || !revision.safeParse(block.contentRevision).success || typeof block.text !== "string" || seen.has(block.id as string)) return fail("结构化原稿的正文块无法核对。", "emotion_source_changed");
      seen.add(block.id as string);
      return { id: block.id as string, revision: block.contentRevision as number, text: block.text, sha256: await emotionHash(block.text) };
    }));
  } else {
    const text = ["script", "text"].includes(entity.type) ? readScriptContent(entity.content).text : typeof entity.content === "string" ? entity.content : "";
    blocks = [{ text, sha256: await emotionHash(text) }];
  }
  const text = blocks.map(block => block.text).join("\n\n");
  const source: EmotionSource = { kind, id: sourceId, revision: sourceRevision, sha256: await emotionHash(text) };
  const attached = new Set(snap.relations.filter(relation => relation.targetId === scope.entityId && relation.type === "annotation" && (relation as typeof relation & { role?: string }).role === "emotion-design").map(relation => relation.sourceId));
  const matches = snap.entities.filter(isRecord).flatMap(note => {
    const design = noteDesign(note);
    return attached.has(note.id) || design.ownerEntityId === scope.entityId ? [{ note, design }] : [];
  });
  if (matches.length > 1) return fail("这个对象有多份创作意图记录，请保留现场核对。", "emotion_record_conflict");
  const match = matches[0];
  const record = match ? { id: match.note.id, revision: match.note.revision, design: match.design, foreignOwner: match.design.ownerProjectId !== scope.projectId || match.design.ownerBranchId !== scope.branchId || match.design.ownerEntityId !== scope.entityId } : null;
  return { scope: { ...scope }, targetRevision: entity.revision, source, text, blocks, record };
}
export async function loadEmotionDesign(scope: EmotionScope): Promise<EmotionContext> {
  assertScope(scope);
  return emotionContextFromSnapshot(scope, await api.request<Snapshot>("GET", `/projects/${encodeURIComponent(scope.projectId)}?branchId=${encodeURIComponent(scope.branchId)}`));
}
export function utf16ToScalar(text: string, offset: number): number { return Array.from(text.slice(0, Math.max(0, offset))).length; }
function domBoundaries(text: string) {
  const points = Array.from(text), boundaries: (number | undefined)[] = [0]; let value = "", dom = 0;
  for (let i = 0; i < points.length; i++) {
    let character = points[i];
    if (character === "\r") { if (points[i + 1] === "\n") i++; character = "\n"; }
    value += character;
    if (character.length === 2) boundaries[++dom] = undefined;
    boundaries[++dom] = i + 1;
  }
  return { value, boundaries };
}
export function domEmotionSelection(text: string, domValue: string, start: number, end: number): { start: number; end: number } {
  const mapped = domBoundaries(text);
  if (domValue !== mapped.value || !Number.isSafeInteger(start) || !Number.isSafeInteger(end) || start < 0 || end < start || end >= mapped.boundaries.length || mapped.boundaries[start] === undefined || mapped.boundaries[end] === undefined) return fail("原文选区无法精确核对，请重新选择完整文字。", "emotion_anchor_invalid");
  return { start: mapped.boundaries[start]!, end: mapped.boundaries[end]! };
}
export function scalarEmotionSelection(text: string, start: number, end: number): { start: number; end: number } {
  const { boundaries } = domBoundaries(text), from = boundaries.indexOf(start), to = boundaries.indexOf(end);
  if (from < 0 || to < from) return fail("原选段处于换行内部，无法精确定位，请重新标记。", "emotion_anchor_invalid");
  return { start: from, end: to };
}
export async function anchorEmotionSelection(context: EmotionContext, block: EmotionTextBlock, start: number, end: number): Promise<EmotionAnchor> {
  if (!context.blocks.includes(block) || !Number.isSafeInteger(start) || !Number.isSafeInteger(end) || start < 0 || end <= start || end > Array.from(block.text).length) return fail("请在一段实际原文中选择需要标记的文字。", "emotion_anchor_invalid");
  const quote = Array.from(block.text).slice(start, end).join("");
  const result = { sourceKind: context.source.kind, sourceId: context.source.id, sourceRevision: context.source.revision, ...(block.id ? { blockId: block.id, blockRevision: block.revision, blockSHA256: block.sha256 } : {}), start, end, quote, sha256: await emotionHash(quote) };
  if (!anchorSchema.safeParse(result).success) return fail("选段过长或定位不完整，请缩小到4,000字以内。", "emotion_anchor_invalid");
  return result;
}
export async function assertEmotionAnchors(context: EmotionContext, draft: EmotionDraft, preserveStored = false): Promise<void> {
  if (draft.source === null) { if (draft.beats.length || draft.reveals.length) fail("没有原稿来源时不能保存节拍或揭示。", "emotion_anchor_invalid"); return; }
  if (!sameEmotionSource(draft.source, context.source)) fail("原稿已更新，请先重新核对节拍和揭示，没有覆盖旧记录。", "emotion_source_changed");
  for (const beat of draft.beats) {
    const stored = context.record?.design.beats.find(item => item.id === beat.id);
    if (preserveStored && stored && JSON.stringify(ordered(stored.anchor)) === JSON.stringify(ordered(beat.anchor))) continue;
    const block = context.source.kind === "script" ? context.blocks.find(block => block.id === beat.anchor.blockId) : context.blocks[0];
    if (!block || beat.anchor.sourceKind !== context.source.kind || beat.anchor.sourceId !== context.source.id || beat.anchor.sourceRevision !== context.source.revision || (block.id && (beat.anchor.blockRevision !== block.revision || beat.anchor.blockSHA256 !== block.sha256)) || Array.from(block.text).slice(beat.anchor.start, beat.anchor.end).join("") !== beat.anchor.quote || await emotionHash(beat.anchor.quote) !== beat.anchor.sha256) fail("节拍引用的原文已变化，请重新选择对应原文。", "emotion_anchor_invalid");
  }
}
export async function rebindEmotionDraft(context: EmotionContext, draft: EmotionDraft): Promise<EmotionDraft> {
  const rebound = structuredClone(draft);
  rebound.source = context.text.length ? { ...context.source } : null;
  for (const beat of rebound.beats) {
    const block = context.source.kind === "script" ? context.blocks.find(block => block.id === beat.anchor.blockId) : context.blocks[0];
    if (!block || Array.from(block.text).slice(beat.anchor.start, beat.anchor.end).join("") !== beat.anchor.quote) return fail("部分选段已经移动或改变，请逐项重新选择原文后再绑定。", "emotion_anchor_invalid");
    beat.anchor = await anchorEmotionSelection(context, block, beat.anchor.start, beat.anchor.end);
  }
  await assertEmotionAnchors(context, rebound);
  return rebound;
}
function commandExpected(context: EmotionContext): Record<string, number> {
  return { [context.scope.entityId]: context.targetRevision, ...(context.source.kind === "script" ? { [context.source.id]: context.source.revision } : {}), ...(context.record ? { [context.record.id]: context.record.revision } : {}) };
}
async function account(): Promise<Session> { const session = await currentSession(); if (!session) return fail("登录已过期，请重新登录后保存。", "unauthenticated"); return session; }
function checkedRecord(context: EmotionContext, recordId: string, expectedRevision: number | null, rebind: boolean) {
  if (context.record ? context.record.id !== recordId || context.record.revision !== expectedRevision : expectedRevision !== null) fail("创作意图已由其他操作更新，请重新读取后核对。", "emotion_record_conflict");
  if (context.record?.foreignOwner && !rebind) fail("这是复制来源的创作意图，请先核对当前原稿并重新绑定。", "emotion_rebind_required");
}
function continueOperation(isCurrent?: () => boolean) { if (isCurrent && !isCurrent()) fail("已离开原作品，没有继续提交。", "emotion_scope_changed"); }
async function writeEmotionCommand(context: EmotionContext, recordId: string, type: string, payload: unknown, isCurrent?: () => boolean, owner?: { userId: string; workspaceId: string }): Promise<void> {
  const session = await account(), commandId = crypto.randomUUID();
  continueOperation(isCurrent);
  if (owner && (session.user.id !== owner.userId || session.workspace.id !== owner.workspaceId)) fail("登录身份已变化，请重新打开创作意图，没有继续提交。", "emotion_scope_changed");
  const body = { schemaVersion: 1, commandId, correlationId: commandId, type, workspaceId: session.workspace.id, projectId: context.scope.projectId, branchId: context.scope.branchId, actor: { kind: "user", id: session.user.id }, scope: { entityIds: [context.scope.entityId, recordId] }, expectedRevisions: commandExpected(context), payload };
  if (new TextEncoder().encode(JSON.stringify(body)).length > 512 * 1024) fail("这份创作意图过大，请减少节拍或缩短选段。", "emotion_design_invalid");
  try { await api.request("POST", `/projects/${context.scope.projectId}/commands`, body); }
  catch (error) { if (error instanceof OrafoApiError && (error.status === 0 || error.status >= 500)) fail("保存回执尚未确认，请重新读取原记录；没有自动重发。", "emotion_save_unknown"); throw error; }
}
export async function saveEmotionDesign(input: { scope: EmotionScope; recordId: string; expectedRevision: number | null; draft: EmotionDraft; rebind?: boolean; isCurrent?: () => boolean; owner?: { userId: string; workspaceId: string } }): Promise<EmotionContext> {
  if (!uuid.safeParse(input.recordId).success) fail("创作意图身份不完整，请重新打开。", "emotion_record_conflict");
  const context = await loadEmotionDesign(input.scope), rebind = input.rebind === true;
  continueOperation(input.isCurrent);
  checkedRecord(context, input.recordId, input.expectedRevision, rebind);
  const data = decodeEmotionDesign({ format: EMOTION_DESIGN_FORMAT, schemaVersion: 1, ownerProjectId: input.scope.projectId, ownerBranchId: input.scope.branchId, ownerEntityId: input.scope.entityId, ...input.draft });
  await assertEmotionAnchors(context, data, !rebind);
  const unchanged = context.record && !context.record.design.review && emotionDraftKey(emotionDraft(context.record.design)) === emotionDraftKey(input.draft);
  try { await writeEmotionCommand(context, input.recordId, "emotion.design.save", { entityId: input.scope.entityId, recordId: input.recordId, ...emotionDraft(data), rebind }, input.isCurrent, input.owner); }
  catch (error) { if (!(unchanged && error instanceof OrafoApiError && error.code === "no_change")) throw error; }
  const saved = await loadEmotionDesign(input.scope);
  if (!saved.record || saved.record.id !== input.recordId || (saved.record.revision !== (input.expectedRevision ?? 0) + 1 && !(unchanged && saved.record.revision === input.expectedRevision)) || emotionDraftKey(emotionDraft(saved.record.design)) !== emotionDraftKey(input.draft) || saved.record.design.review) fail("保存后的记录尚未核对一致，请重新读取，没有自动重发。", "emotion_save_unconfirmed");
  return saved;
}
export async function reviewEmotionDesign(input: { scope: EmotionScope; recordId: string; expectedRevision: number; source: EmotionSource; beatIds: string[]; isCurrent?: () => boolean; owner?: { userId: string; workspaceId: string } }): Promise<EmotionContext> {
  const context = await loadEmotionDesign(input.scope);
  continueOperation(input.isCurrent);
  checkedRecord(context, input.recordId, input.expectedRevision, false);
  if (!context.record || !sameEmotionSource(input.source, context.source) || !sameEmotionSource(context.record.design.source, input.source) || !input.beatIds.length || new Set(input.beatIds).size !== input.beatIds.length || input.beatIds.some(id => !context.record!.design.beats.some(beat => beat.id === id))) fail("请先保存当前节拍，并按当前原稿选择需要审校的部分。", "emotion_review_invalid");
  await writeEmotionCommand(context, input.recordId, "emotion.design.review", { entityId: input.scope.entityId, recordId: input.recordId, source: input.source, beatIds: input.beatIds }, input.isCurrent, input.owner);
  const saved = await loadEmotionDesign(input.scope), review = saved.record?.design.review;
  if (!saved.record || saved.record.id !== input.recordId || saved.record.revision !== input.expectedRevision + 1 || !review || review.noteRevision !== saved.record.revision || !sameEmotionSource(review.source, input.source) || JSON.stringify(review.beatIds) !== JSON.stringify(input.beatIds)) fail("审校结果尚未确认，请重新读取原记录。", "emotion_save_unconfirmed");
  return saved;
}
export function emotionErrorMessage(error: unknown): string {
  if (error instanceof EmotionDesignError) return error.message;
  const code = error instanceof OrafoApiError ? error.code : "";
  if (["revision_conflict", "emotion_record_conflict"].includes(code)) return "创作意图已由其他操作更新，请重新读取后核对。";
  if (["emotion_source_changed", "emotion_anchor_invalid"].includes(code)) return "原稿已更新或选段失效，请重新读取并核对节拍。";
  if (["forbidden", "unauthorized", "unauthenticated"].includes(code)) return "当前没有修改权限，请检查登录和工作室身份。";
  if (code === "emotion_rebind_required") return "复制来源的创作意图需要按当前原稿重新绑定。";
  return "这一步没有确认完成，当前填写已保留；请重新读取原记录核对。";
}

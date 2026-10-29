import { z } from 'zod';
import type { PlannedCommand } from './diff';
import { api, type Http } from './http';
import type { Snapshot } from './types';

const uuid = z.string().uuid(), positive = z.number().int().positive(), object = z.record(z.string(), z.unknown());
export const deliveryKinds = ['video', 'audio', 'cover', 'subtitles', 'source-project', 'notes'] as const;
export type DeliveryKind = typeof deliveryKinds[number];
export const deliveryRequirementSchema = z.object({
  id: uuid, title: z.string().min(1).max(500), format: z.string().min(1), role: z.string().optional(),
  required: z.boolean(), quantity: positive.max(10000), quality: z.string().max(10000), approverId: z.string().optional(),
  width: z.number().int().nonnegative().optional(), height: z.number().int().nonnegative().optional(),
  aspectRatio: z.string().optional(), durationSeconds: z.number().int().nonnegative().optional(),
  assetIds: z.array(uuid).nullable().transform(value => value ?? []), audioTargets: object.optional(),
}).passthrough();
export type DeliveryRequirement = z.infer<typeof deliveryRequirementSchema>;
export const deliveryBindingSchema = z.object({ requirementId: uuid, kind: z.enum(deliveryKinds), language: z.string().max(80), renderId: z.string().optional(), audioRenderId: z.string().optional(), assetId: z.string().optional(), text: z.string().optional() }).strict();
export type DeliveryBinding = z.infer<typeof deliveryBindingSchema>;
export const deliveryUseContextSchema = z.object({ purpose: z.enum(['unspecified', 'internal_review', 'client_delivery', 'public_distribution']), commercial: z.enum(['unspecified', 'yes', 'no']) }).strict();
const useCheckSchema = z.object({ ready: z.boolean(), checkDigest: z.string().optional(), findings: z.array(z.object({ code: z.string(), status: z.string(), message: z.string() }).passthrough()).optional(), coverage: z.object({ complete: z.boolean() }).passthrough().optional() }).passthrough();
export const deliveryFileSchema = z.object({ requirementId: uuid, title: z.string(), kind: z.string(), path: z.string(), assetId: z.string(), sha256: z.string(), size: z.number().nonnegative(), mimeType: z.string(), language: z.string(), approverId: z.string(), quality: z.string(), renderId: z.string().optional(), audioRenderId: z.string().optional() }).passthrough();
const briefSchema = z.object({ id: uuid, revision: positive }).passthrough();
const documentSchema = z.object({ schemaVersion: z.literal(1), deliverables: z.array(deliveryRequirementSchema).max(100) }).passthrough();
const draftSchema = z.object({ id: uuid, revision: positive, briefId: uuid, briefRevision: positive, bindings: z.array(deliveryBindingSchema), useContext: deliveryUseContextSchema.optional() }).passthrough();
const renderSchema = z.object({ id: uuid, state: z.literal('succeeded'), options: object }).passthrough();
const revisionSchema = z.object({ id: uuid, revision: positive, ordinal: positive, roundId: uuid, reviewStatus: z.string(), roundRevision: positive, package: z.object({ id: uuid }).passthrough().nullable() }).passthrough();
export const deliveryContextSchema = z.object({
  projectRevision: positive, brief: briefSchema, document: documentSchema, draft: draftSchema.nullable(),
  preflight: z.object({ ready: z.boolean(), technicalReady: z.boolean(), bound: z.number().int().nonnegative(), required: z.number().int().nonnegative(), files: z.array(deliveryFileSchema), diagnostics: z.array(z.object({ requirementId: z.string().optional(), code: z.string(), message: z.string(), action: z.string() })), useCheck: useCheckSchema.optional() }).passthrough(),
  revisions: z.array(revisionSchema), renders: z.array(renderSchema), audioRenders: z.array(renderSchema),
  members: z.array(z.object({ id: uuid, name: z.string(), role: z.string() })),
}).passthrough();
export type DeliveryContext = z.infer<typeof deliveryContextSchema>;
export const fixedDeliverySchema = z.object({
  delivery: z.object({ id: uuid, revision: positive, roundId: uuid, ordinal: positive, files: z.array(deliveryFileSchema), createdBy: uuid }).passthrough(),
  round: z.object({ id: uuid, revision: positive, purpose: z.literal('project'), status: z.string(), snapshot: object }).passthrough(),
  decisions: z.array(z.object({ reviewer_id: uuid, decision: z.enum(['approved', 'changes_requested']) }).passthrough()),
  reviewers: z.array(z.object({ reviewer_id: uuid, name: z.string(), active: z.boolean(), required: z.boolean() }).passthrough()),
  package: z.object({ id: uuid }).passthrough().nullable(), currentUseCheck: useCheckSchema,
}).passthrough();
export type FixedDelivery = z.infer<typeof fixedDeliverySchema>;
export type DeliveryScope = { namespace: string; workspaceId: string; actorId: string; projectId: string; branchId: string };
export const deliveryFormSchema = z.object({
  schemaVersion: z.literal(1), briefId: uuid, baseBriefRevision: positive, draftId: uuid, baseDraftRevision: z.number().int().nonnegative(),
  requirements: z.array(deliveryRequirementSchema.extend({ title: z.string().max(500) })).max(100), bindings: z.array(deliveryBindingSchema).max(100), useContext: deliveryUseContextSchema,
}).strict();
export type DeliveryForm = z.infer<typeof deliveryFormSchema>;
export function parseDeliveryForm(value: unknown): DeliveryForm | null { const result = deliveryFormSchema.safeParse(value); return result.success ? result.data : null; }
export function initialDeliveryForm(context: DeliveryContext, id: string = crypto.randomUUID()): DeliveryForm {
  return { schemaVersion: 1, briefId: context.brief.id, baseBriefRevision: context.brief.revision, draftId: context.draft?.id ?? id, baseDraftRevision: context.draft?.revision ?? 0, requirements: structuredClone(context.document.deliverables), bindings: structuredClone(context.draft?.bindings ?? []), useContext: context.draft?.useContext ?? { purpose: 'unspecified', commercial: 'unspecified' } };
}
export function deliveryExpectedKind(requirement: DeliveryRequirement): DeliveryKind | null {
  const role = requirement.role || ({ mp4: 'video', png: 'cover', jpg: 'cover', srt: 'subtitles' } as Record<string, string>)[requirement.format];
  const formats: Record<DeliveryKind, string[]> = { video: ['mp4'], audio: ['wav'], cover: ['png', 'jpg'], subtitles: ['srt'], 'source-project': ['zip'], notes: ['txt', 'md'] };
  return role && deliveryKinds.includes(role as DeliveryKind) && formats[role as DeliveryKind].includes(requirement.format) ? role as DeliveryKind : null;
}
export const sameDeliveryValue = (a: unknown, b: unknown): boolean => JSON.stringify(canonicalDeliveryValue(a)) === JSON.stringify(canonicalDeliveryValue(b));
export function canonicalDeliveryValue(value: unknown): unknown { return Array.isArray(value) ? value.map(canonicalDeliveryValue) : value && typeof value === 'object' ? Object.fromEntries(Object.entries(value).sort(([a], [b]) => a.localeCompare(b)).map(([key, entry]) => [key, canonicalDeliveryValue(entry)])) : value; }
export function deliveryFormStale(form: DeliveryForm, context: DeliveryContext): boolean { return form.briefId !== context.brief.id || form.baseBriefRevision !== context.brief.revision || form.draftId !== (context.draft?.id ?? form.draftId) || form.baseDraftRevision !== (context.draft?.revision ?? 0); }
export function successfulDeliveryRenders(context: DeliveryContext, audio = false) { return (audio ? context.audioRenders : context.renders).filter(render => render.options.mode === 'final' && (audio ? render.options.kind === 'audio-render' : render.options.kind !== 'audio-render')); }
export function completeDeliveryBindings(form: DeliveryForm): DeliveryBinding[] {
  const seen = new Set<string>();
  return form.bindings.flatMap(binding => {
    const requirement = form.requirements.find(value => value.id === binding.requirementId), kind = requirement && deliveryExpectedKind(requirement);
    if (!requirement || !kind) return [];
    if (seen.has(binding.requirementId) || binding.kind !== kind) throw Error('同一交付项只能有一份与原要求相符的绑定。'); seen.add(binding.requirementId);
    if (kind === 'notes' && !binding.text?.trim() || kind === 'video' && !binding.renderId || kind === 'audio' && !binding.audioRenderId || kind === 'cover' && !binding.assetId || ['subtitles', 'source-project'].includes(kind) && !binding.renderId && !binding.audioRenderId) return [];
    if (!binding.language.trim()) throw Error(`请为“${requirement.title}”明确填写语言；无语言内容可填“不适用”。`);
    const hasVideo = !!binding.renderId, hasAudio = !!binding.audioRenderId;
    if ((hasVideo && !uuid.safeParse(binding.renderId).success) || (hasAudio && !uuid.safeParse(binding.audioRenderId).success) || (binding.assetId && !uuid.safeParse(binding.assetId).success) || kind === 'video' && (hasAudio || !!binding.assetId || !!binding.text) || kind === 'audio' && (hasVideo || !!binding.assetId || !!binding.text) || ['subtitles', 'source-project'].includes(kind) && (hasVideo === hasAudio || !!binding.assetId || !!binding.text) || kind === 'cover' && (hasAudio || !!binding.text) || kind === 'notes' && (hasVideo || hasAudio || !!binding.assetId)) throw Error(`“${requirement.title}”必须绑定这一角色的精确原输出，不能混用视频、音频或素材身份。`);
    if (new TextEncoder().encode(binding.text ?? '').length > 100000) throw Error('说明正文超过100000 UTF-8字节，本机内容仍保留。');
    return [deliveryBindingSchema.parse(binding)];
  });
}
function command(type: string, payload: Record<string, unknown>, expected: Record<string, number>): PlannedCommand { return { type, payload, expected, entityIds: [], refetchAfter: true }; }
export function deliveryBriefCommand(context: DeliveryContext, form: DeliveryForm): PlannedCommand {
  if (deliveryFormStale(form, context)) throw Error('简报或服务器清单已换版，请先明确核对两边内容。');
  form.requirements.forEach(requirement => deliveryRequirementSchema.parse(requirement));
  form.requirements.forEach(requirement => { if (!uuid.safeParse(requirement.approverId).success || !context.members.some(member => member.id === requirement.approverId)) throw Error(`请为“${requirement.title}”指定当前有效审核人。`); });
  return command('brief.updateDocument', { id: context.brief.id, document: { ...context.document, deliverables: form.requirements }, source: '普通交付工作台明确修订交付要求与指定审核人' }, { [context.brief.id]: form.baseBriefRevision });
}
export function deliverySaveCommand(context: DeliveryContext, form: DeliveryForm, rebase: boolean): PlannedCommand {
  if (deliveryFormStale(form, context)) throw Error('简报或服务器清单已换版，请先明确核对两边内容。');
  if (!sameDeliveryValue(form.requirements, context.document.deliverables)) throw Error('请先保存已核对的简报要求，再保存原清单绑定。');
  if (context.draft && context.draft.briefRevision !== context.brief.revision && !rebase) throw Error('服务器清单仍基于旧简报，请明确按新版重新核对绑定。');
  return command('delivery.saveDraft', { id: form.draftId, briefId: context.brief.id, bindings: completeDeliveryBindings(form), useContext: form.useContext, rebase }, { [form.draftId]: form.baseDraftRevision, [context.brief.id]: form.baseBriefRevision });
}
export function deliveryFreezeCommand(scope: DeliveryScope, context: DeliveryContext, form: DeliveryForm, confirmed: boolean, id: string = crypto.randomUUID()): PlannedCommand {
  if (!confirmed || !context.draft || !context.preflight.ready || !context.preflight.technicalReady || !context.preflight.files.length || deliveryFormStale(form, context) || !sameDeliveryValue(form.requirements, context.document.deliverables) || !sameDeliveryValue(completeDeliveryBindings(form), context.draft.bindings) || !sameDeliveryValue(form.useContext, context.draft.useContext ?? { purpose: 'unspecified', commercial: 'unspecified' })) throw Error('请保存当前清单并核对真实文件、用途与指定审核人，预检通过后再固定送审。');
  const digest = context.preflight.useCheck?.checkDigest;
  if (context.preflight.useCheck && (!context.preflight.useCheck.ready || !digest || !/^[a-f0-9]{64}$/.test(digest))) throw Error('当前用途核查尚未通过或摘要缺失，请重新读取；不会自动批准例外。');
  return command('delivery.freeze', { id, draftId: context.draft.id, ...(digest ? { useCheckDigest: digest } : {}) }, { [scope.projectId]: context.projectRevision, [context.draft.id]: context.draft.revision, [context.brief.id]: context.brief.revision });
}
export function deliveryReviewCommand(scope: DeliveryScope, fixed: FixedDelivery, decision: 'approved' | 'changes_requested', note: string, confirmed: boolean): PlannedCommand {
  const target = fixed.round.snapshot.deliveryTarget as { id?: unknown } | undefined;
  if (!confirmed || fixed.round.id !== fixed.delivery.roundId || target?.id !== fixed.delivery.id || !fixed.reviewers.some(reviewer => reviewer.reviewer_id === scope.actorId && reviewer.active) || fixed.decisions.some(value => value.reviewer_id === scope.actorId) || fixed.round.status === 'approved') throw Error('只有本轮尚未作决定的指定审核人，核对全部固定文件后才能提交原正式审核。');
  if (note.length > 500) throw Error('审核说明最多500字。');
  return command('review.decide', { roundId: fixed.round.id, decision, note }, { [fixed.round.id]: fixed.round.revision });
}
export function deliverySealCommand(fixed: FixedDelivery, confirmed: boolean, id: string = crypto.randomUUID()): PlannedCommand {
  const target = fixed.round.snapshot.deliveryTarget as { id?: unknown } | undefined;
  if (!confirmed || fixed.package || fixed.round.status !== 'approved' || !fixed.currentUseCheck.ready || target?.id !== fixed.delivery.id || !fixed.reviewers.some(reviewer => reviewer.required) || fixed.reviewers.some(reviewer => reviewer.required && (!reviewer.active || !fixed.decisions.some(decision => decision.reviewer_id === reviewer.reviewer_id && decision.decision === 'approved')))) throw Error('指定审核与当前用途核查均通过后，才可明确形成原固定包。');
  return command('delivery.seal', { id, deliveryRevisionId: fixed.delivery.id }, { [fixed.delivery.id]: fixed.delivery.revision, [fixed.round.id]: fixed.round.revision });
}
export function deliveryDownloadURL(scope: DeliveryScope, fixed: FixedDelivery): string | null {
  return fixed.package && fixed.currentUseCheck.ready ? `/api/v1/projects/${scope.projectId}/delivery/${fixed.delivery.id}/download?branchId=${encodeURIComponent(scope.branchId)}` : null;
}
export async function readDeliveryContext(scope: DeliveryScope, http: Pick<Http, 'request'> = api): Promise<DeliveryContext> { return deliveryContextSchema.parse(await http.request('GET', `/projects/${scope.projectId}/delivery?branchId=${scope.branchId}`)); }
export async function readFixedDelivery(scope: DeliveryScope, id: string, http: Pick<Http, 'request'> = api): Promise<FixedDelivery> { const fixed = fixedDeliverySchema.parse(await http.request('GET', `/projects/${scope.projectId}/delivery/${uuid.parse(id)}?branchId=${scope.branchId}`)); if (fixed.delivery.id !== id) throw Error('固定交付回执不属于所选原版本。'); return fixed; }
export async function readDeliveryAssets(scope: DeliveryScope, http: Pick<Http, 'request'> = api): Promise<Snapshot['assets']> { const snapshot = await http.request<Snapshot>('GET', `/projects/${scope.projectId}?branchId=${scope.branchId}`); if (snapshot.project.id !== scope.projectId || snapshot.project.branchId !== scope.branchId) throw Error('封面素材不属于当前工程分支。'); return snapshot.assets.filter(asset => ['image/png', 'image/jpeg'].includes(asset.mimeType ?? '')); }
export async function readDeliveryProject(scope: DeliveryScope, http: Pick<Http, 'request'> = api): Promise<{ status: string; assets: Snapshot['assets'] }> { const snapshot = await http.request<Snapshot>('GET', `/projects/${scope.projectId}?branchId=${scope.branchId}`); if (snapshot.project.id !== scope.projectId || snapshot.project.branchId !== scope.branchId) throw Error('交付来源不属于当前工程分支。'); return { status: snapshot.project.status, assets: snapshot.assets.filter(asset => ['image/png', 'image/jpeg'].includes(asset.mimeType ?? '')) }; }

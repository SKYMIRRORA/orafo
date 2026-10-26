import { z } from "zod";
import { api } from "./http";
import { loadNovelRecords, saveNovelRecord, type NovelScope } from "./novel-store";
import { readNovelEpisodeDocument } from "./novel-episode-document";
import { AnchorError, anchorAcceptsAsset, collectWorkspaceAnchors, inspectAnchorOperation, listAnchorOperations, readAnchorSnapshot, submitAnchorCommand, type AnchorContext } from "./workspace-anchors";
import type { NovelEpisode } from "./novel-adaptation";

const uuid = z.string().uuid();
const revision = z.number().int().positive();
const hash = z.string().regex(/^[a-f0-9]{64}$/i);
const linkSchema = z.object({
  id: uuid, revision, active: z.boolean(), parentProjectId: uuid, parentBranchId: uuid, parentScriptId: uuid,
  projectId: uuid, branchId: uuid, childScriptId: uuid, handoffNoteId: uuid, handoffNoteRevision: revision,
  episodeNumber: z.number().int().positive(), sourceHash: hash, outlineHash: hash, bodyHash: hash,
  creationCommandId: uuid, initializeCommandId: uuid, commandId: uuid,
}).passthrough();
const entitySchema = z.object({ id: uuid, type: z.literal("prop"), title: z.string(), content: z.unknown().optional(), properties: z.record(z.string(), z.unknown()).nullable().optional(), revision }).passthrough();
const takeSchema = z.object({ id: uuid, entityId: uuid, assetId: uuid, selected: z.boolean(), revision, status: z.string().optional(), label: z.string().optional(), provenance: z.record(z.string(), z.unknown()).nullable().optional(), createdAt: z.string() }).passthrough();
const assetSchema = z.object({ id: uuid, mimeType: z.string().optional(), name: z.string().optional(), sha256: hash.optional(), width: z.number().optional(), height: z.number().optional() }).passthrough();
const propSchema = z.object({ linkId: uuid, linkRevision: revision, entity: entitySchema, takes: z.array(takeSchema), assets: z.array(assetSchema), fresh: z.boolean(), reason: z.string().optional(), childEntityIds: z.array(uuid) }).passthrough();
const responseSchema = z.object({ links: z.array(linkSchema), props: z.array(propSchema) });
export type NovelEpisodeLink = z.infer<typeof linkSchema>;
export type NovelEpisodeProp = z.infer<typeof propSchema>;
export type NovelEpisodeProps = z.infer<typeof responseSchema>;

/** Only this server projection establishes cross-project origin. It never augments a child Snapshot. */
export async function readNovelEpisodeProps(ctx: AnchorContext): Promise<NovelEpisodeProps> {
  const parsed = responseSchema.safeParse(await api.request<unknown>("GET", `/projects/${ctx.projectId}/novel-episode-props?branchId=${ctx.branchId}`));
  if (!parsed.success) throw new AnchorError("原著道具来源回执不完整，请保留原操作并重新核对。");
  const value = parsed.data;
  if (new Set(value.links.map(link => link.id)).size !== value.links.length || value.links.some(link => link.projectId !== ctx.projectId || link.branchId !== ctx.branchId) || value.props.some(prop => !value.links.some(link => link.id === prop.linkId && link.revision === prop.linkRevision) || prop.takes.some(take => take.entityId !== prop.entity.id || !prop.assets.some(asset => asset.id === take.assetId))) || new Set(value.props.map(prop => `${prop.linkId}:${prop.entity.id}`)).size !== value.props.length) throw new AnchorError("原著道具来源不属于当前制作项目或方案，没有使用这些资料。");
  return value;
}

const unresolved = (ctx: AnchorContext, type: string, matches: (payload: Record<string, unknown>) => boolean) => listAnchorOperations(ctx).find(operation => { const payload = operation.request.payload; return operation.type === type && ["submitting", "unknown"].includes(operation.state) && !!payload && typeof payload === "object" && !Array.isArray(payload) && matches(payload as Record<string, unknown>); });

export async function linkNovelEpisodeProps(ctx: AnchorContext, input: { parentProjectId: string; parentBranchId: string; parentScriptId: string; handoffNoteId: string; handoffNoteRevision: number; childScriptId: string }): Promise<string> {
  z.object({ parentProjectId: uuid, parentBranchId: uuid, parentScriptId: uuid, handoffNoteId: uuid, handoffNoteRevision: revision, childScriptId: uuid }).parse(input);
  await ctx.onBeforeMutation?.();
  const prior = unresolved(ctx, "novel.episode.link", payload => payload.handoffNoteId === input.handoffNoteId);
  if (prior) {
    await inspectAnchorOperation(ctx, prior);
    if (listAnchorOperations(ctx).find(operation => operation.id === prior.id)?.state !== "confirmed") throw new AnchorError("原来源关联仍待核对，请在本集创作参考中查询原操作；不会再次交接或提交。");
    if ((prior.request.expectedRevisions as Record<string, number>)?.[input.handoffNoteId] !== input.handoffNoteRevision) throw new AnchorError("原关联回执已确认，但交接来源随后有更新。请重新核对，再明确关联当前版本；这次仅查询原操作。");
    return (prior.request.payload as { id: string }).id;
  }
  const current = await readNovelEpisodeProps(ctx);
  const existing = current.links.find(link => link.handoffNoteId === input.handoffNoteId && link.parentProjectId === input.parentProjectId && link.parentBranchId === input.parentBranchId && link.parentScriptId === input.parentScriptId && link.childScriptId === input.childScriptId);
  if (existing?.active && existing.handoffNoteRevision === input.handoffNoteRevision) return existing.id;
  const id = existing?.id ?? crypto.randomUUID();
  await submitAnchorCommand(ctx, { type: "novel.episode.link", targetId: input.childScriptId, entityIds: [input.handoffNoteId, input.childScriptId], expected: { [input.handoffNoteId]: input.handoffNoteRevision, [id]: existing?.revision ?? 0 }, payload: { id, parentProjectId: input.parentProjectId, parentBranchId: input.parentBranchId, parentScriptId: input.parentScriptId, handoffNoteId: input.handoffNoteId } });
  return id;
}

/** Explicit parent action, using the saved complete handoff instead of names or descriptions. */
export async function linkNovelEpisodeFromHandoff(parent: AnchorContext, scope: NovelScope, episode: Pick<NovelEpisode, "number" | "sourceHash" | "outlineHash">) {
  if (parent.projectId !== scope.projectId || parent.branchId !== scope.branchId) throw new AnchorError("原著工作区身份已变化，没有关联来源。");
  await parent.onBeforeMutation?.();
  const key = `source-${episode.sourceHash}:outline-${episode.outlineHash}:episode-${episode.number}`;
  const record = (await loadNovelRecords(scope)).find(record => record.kind === "handoff" && record.key === key);
  const parsed = z.object({ version: z.literal(1), phase: z.literal("complete"), number: z.literal(episode.number), sourceHash: z.literal(episode.sourceHash), outlineHash: z.literal(episode.outlineHash), projectId: uuid, branchId: uuid, scriptId: uuid, documentId: uuid, bodyHash: hash }).passthrough().safeParse(record?.value);
  if (!record || !uuid.safeParse(record.id).success || !revision.safeParse(record.revision).success || !parsed.success) throw new AnchorError("这集的原交接尚未完整确认，请先核对原制作项目；没有另建来源。");
  const child = parsed.data;
  const childCtx: AnchorContext = { session: parent.session, projectId: child.projectId, branchId: child.branchId };
  const linkId = await linkNovelEpisodeProps(childCtx, { parentProjectId: scope.projectId, parentBranchId: scope.branchId, parentScriptId: scope.scriptId, handoffNoteId: record.id, handoffNoteRevision: record.revision, childScriptId: child.scriptId });
  // Only the server-verified link permits recovery across the completed-handoff /
  // parent-metadata window. A child's legitimate later edits are not compared to
  // the original raw body, and this operation never saves the child document.
  const records = await loadNovelRecords(scope);
  const metadata = records.find(record => record.kind === "episode" && record.key === `${episode.outlineHash}:${episode.number}`);
  const stored = metadata?.value as Record<string, unknown> | undefined;
  if (!metadata || !stored || stored.number !== episode.number || stored.sourceHash !== episode.sourceHash || stored.outlineHash !== episode.outlineHash || stored.projectId && stored.projectId !== child.projectId || stored.scriptId && stored.scriptId !== child.scriptId) throw new AnchorError("父端分集记录已变化，原来源关联保留；没有覆盖本集稿件或另建工程。");
  const current = await readNovelEpisodeDocument({ projectId: child.projectId, branchId: child.branchId, scriptId: child.scriptId, documentId: child.documentId, contentRevision: 1, bodyHash: child.bodyHash }, true);
  const original = stored.documentRef as Record<string, unknown> | undefined;
  if (!original || original.projectId !== scope.projectId && original.projectId !== child.projectId || original.projectId === child.projectId && (original.branchId !== child.branchId || original.scriptId !== child.scriptId || original.documentId !== child.documentId)) throw new AnchorError("父端原制作稿身份不一致，保留现有正文，请核对原交接。");
  if (stored.projectId !== child.projectId || stored.scriptId !== child.scriptId || !original || Object.entries(current.ref).some(([key, value]) => original[key] !== value)) {
    const { body: _body, documentStatus: _status, ...saved } = stored;
    await saveNovelRecord(scope, "episode", metadata.key, { ...saved, projectId: child.projectId, scriptId: child.scriptId, documentRef: current.ref }, metadata.revision);
  }
  return { projectId: child.projectId, branchId: child.branchId, scriptId: child.scriptId, linkId };
}

export async function handoffNovelEpisodeWithProps(parent: AnchorContext, scope: NovelScope, episode: Pick<NovelEpisode, "number" | "sourceHash" | "outlineHash">) {
  await parent.onBeforeMutation?.();
  const key = `source-${episode.sourceHash}:outline-${episode.outlineHash}:episode-${episode.number}`;
  const complete = (await loadNovelRecords(scope)).some(record => record.kind === "handoff" && record.key === key && (record.value as { phase?: unknown } | null)?.phase === "complete");
  if (!complete) {
    const { handoffNovelEpisode } = await import("./novel-workflow");
    await handoffNovelEpisode(scope, episode.number);
  }
  return linkNovelEpisodeFromHandoff({ ...parent, onBeforeMutation: undefined }, scope, episode);
}

export type ReuseNovelEpisodePropInput = { linkId: string; linkRevision: number; sourceEntityId: string; sourceRevision: number; sourceTakeId: string; sourceTakeRevision: number; assetId: string; sha256: string; targetEntityId?: string; targetRevision?: number };
export async function reuseNovelEpisodeProp(ctx: AnchorContext, input: ReuseNovelEpisodePropInput): Promise<string> {
  if (unresolved(ctx, "novel.episode.prop.reuse", payload => payload.linkId === input.linkId && payload.sourceEntityId === input.sourceEntityId)) throw new AnchorError("本道具的原关联结果仍待核对，请查询原操作，不会建立第二份候选。");
  await ctx.onBeforeMutation?.();
  const current = await readNovelEpisodeProps(ctx);
  const link = current.links.find(link => link.id === input.linkId && link.active && link.revision === input.linkRevision);
  const prop = current.props.find(prop => prop.linkId === input.linkId && prop.entity.id === input.sourceEntityId);
  const take = prop?.takes.find(take => take.id === input.sourceTakeId && take.status !== "rejected" && take.revision === input.sourceTakeRevision);
  const asset = prop?.assets.find(asset => asset.id === input.assetId && asset.sha256 === input.sha256);
  if (!link || !prop?.fresh || prop.entity.revision !== input.sourceRevision || prop.linkRevision !== input.linkRevision || !take || take.assetId !== input.assetId || !asset || !anchorAcceptsAsset("prop", asset) || !hash.safeParse(input.sha256).success) throw new AnchorError("原著道具、原件或核对版本已变化，请刷新并明确选择当前来源；没有自动换图。");
  const snapshot = await readAnchorSnapshot(ctx);
  const target = input.targetEntityId ? collectWorkspaceAnchors(snapshot).find(anchor => anchor.id === input.targetEntityId && anchor.kind === "prop") : null;
  if (input.targetEntityId && (!target || target.revision !== input.targetRevision)) throw new AnchorError("本集道具已变化或移除，保留当前说明与采用，请重新核对。");
  const id = target?.id ?? crypto.randomUUID();
  const takeId = crypto.randomUUID();
  const x = Math.max(680, ...snapshot.boardItems.filter(item => Number.isFinite(item.x) && Math.abs(item.x) < 50000).map(item => item.x + (item.width ?? 240))) + 100;
  await submitAnchorCommand(ctx, { type: "novel.episode.prop.reuse", targetId: id, entityIds: [prop.entity.id, id], expected: { [link.id]: link.revision, [prop.entity.id]: prop.entity.revision, [take.id]: take.revision, [id]: target?.revision ?? 0 }, payload: { id: takeId, entityId: id, linkId: link.id, sourceEntityId: prop.entity.id, sourceTakeId: take.id, assetId: asset.id, sha256: input.sha256, label: (asset.name || prop.entity.title).slice(0, 300), ...(target ? {} : { x, y: 80 }) } });
  return id;
}

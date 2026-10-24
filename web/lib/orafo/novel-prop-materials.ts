import { novelRecordId, novelStoreHash, type NovelScope } from "./novel-store";
import { loadNovelWorkspace, type NovelWorkspaceState } from "./novel-workflow";
import { AnchorError, collectWorkspaceAnchors, createWorkspaceAnchor, listAnchorOperations, readAnchorSnapshot, submitAnchorCommand, UUID, type AnchorContext, type AnchorSnapshot, type WorkspaceAnchor } from "./workspace-anchors";
import type { NovelEntity } from "./novel-adaptation";

export const NOVEL_PROP_SOURCES = "novelCanonSources";
export type NovelPropSource = { scope: NovelScope; sourceHash: string; chapterRevision: number; canonHash: string; canonEntityId: string; evidence: NovelEntity["evidence"]; basisRevisions?: Record<string, number> };
export type NovelPropMaterial = { entity: NovelEntity; anchor: WorkspaceAnchor | null; source: NovelPropSource | null; status: "unlinked" | "current" | "stale" | "ambiguous" };
const sameScope = (a: NovelScope, b: NovelScope) => a.projectId === b.projectId && a.branchId === b.branchId && a.scriptId === b.scriptId;
const validBasis = (basis: Record<string, number> | undefined) => !!basis && Object.entries(basis).length === 3 && Object.entries(basis).every(([id, revision]) => UUID.test(id) && Number.isSafeInteger(revision) && revision > 0);
const sameBasis = (saved: Record<string, number> | undefined, current: Record<string, number> | undefined) => validBasis(saved) && validBasis(current) && Object.entries(current!).every(([id, revision]) => saved![id] === revision);
const sameEvidence = (saved: NovelEntity["evidence"], current: NovelEntity["evidence"]) => saved.length === current.length && saved.every((item, index) => item?.start === current[index]?.start && item?.end === current[index]?.end && item?.quote === current[index]?.quote);
function sources(anchor: WorkspaceAnchor): NovelPropSource[] {
  const values = anchor.entity.properties?.[NOVEL_PROP_SOURCES];
  return Array.isArray(values) ? values.filter((value): value is NovelPropSource => !!value && typeof value === "object" && !!value.scope && typeof value.canonEntityId === "string" && typeof value.sourceHash === "string" && typeof value.canonHash === "string" && Number.isInteger(value.chapterRevision) && Array.isArray(value.evidence)) : [];
}
export function collectNovelPropMaterials(scope: NovelScope, state: NovelWorkspaceState, snapshot: AnchorSnapshot): NovelPropMaterial[] {
  const anchors = collectWorkspaceAnchors(snapshot).filter(anchor => anchor.kind === "prop");
  return (state.canon?.entities ?? []).filter(entity => entity.kind === "prop").map(entity => {
    const matches = anchors.flatMap(anchor => { const source = sources(anchor).filter(source => sameScope(source.scope, scope)).at(-1); return source && source.canonEntityId === entity.id && source.sourceHash === state.source?.normalizedHash ? [{ anchor, source }] : []; });
    const match = matches[0];
    return { entity, anchor: match?.anchor ?? null, source: match?.source ?? null, status: matches.length > 1 ? "ambiguous" : !match ? "unlinked" : sameBasis(match.source.basisRevisions, state.canonBasisRevisions) && match.source.canonHash === state.canon?.basisHash && match.source.chapterRevision === state.source?.chapterRevision && sameEvidence(match.source.evidence, entity.evidence) ? "current" : "stale" };
  });
}
function checkContext(ctx: AnchorContext, scope: NovelScope) {
  if (ctx.projectId !== scope.projectId || ctx.branchId !== scope.branchId) throw new AnchorError("道具只能建立或关联到当前原著工程与方案，不能跨工程复用素材。");
}
export async function readNovelPropMaterials(ctx: AnchorContext, scope: NovelScope, state: NovelWorkspaceState) {
  checkContext(ctx, scope);
  const snapshot = await readAnchorSnapshot(ctx);
  return { materials: collectNovelPropMaterials(scope, state, snapshot), anchors: collectWorkspaceAnchors(snapshot).filter(anchor => anchor.kind === "prop") };
}

/** Explicit source association only. Existing descriptions, Takes and selections are preserved. */
export async function establishNovelPropMaterial(ctx: AnchorContext, scope: NovelScope, input: { canonEntityId: string; canonHash: string; targetEntityId?: string }): Promise<string> {
  checkContext(ctx, scope);
  await ctx.onBeforeMutation?.();
  const state = await loadNovelWorkspace(scope);
  if (!state.source || !state.canon || !state.canonReviewed || state.canon.questions.length || state.canon.basisHash !== input.canonHash || !validBasis(state.canonBasisRevisions)) throw new AnchorError("请先保存并核对当前全书资料；来源或资料已变化，没有建立或改写道具。");
  const snapshot = await readAnchorSnapshot(ctx);
  const row = collectNovelPropMaterials(scope, state, snapshot).find(row => row.entity.id === input.canonEntityId);
  if (!row || row.status === "ambiguous") throw new AnchorError("正史道具身份无法唯一核对，请先检查原资料和关联对象。");
  if (row.anchor && listAnchorOperations(ctx).some(operation => operation.targetId === row.anchor!.id && ["submitting", "unknown"].includes(operation.state))) throw new AnchorError("原道具操作结果仍待核对，请打开道具参考查询原操作，不会再次提交。");
  if (row.anchor && input.targetEntityId && row.anchor.id !== input.targetEntityId) throw new AnchorError("此正史道具已经关联原对象，请使用原对象，不按名称另建或替换。");
  if (row.status === "current") return row.anchor!.id;
  const source: NovelPropSource = { scope: { ...scope }, sourceHash: state.source.normalizedHash, chapterRevision: state.source.chapterRevision, canonHash: state.canon.basisHash!, canonEntityId: row.entity.id, evidence: structuredClone(row.entity.evidence), basisRevisions: { ...state.canonBasisRevisions } };
  const target = row.anchor ?? (input.targetEntityId ? collectWorkspaceAnchors(snapshot).find(anchor => anchor.id === input.targetEntityId && anchor.kind === "prop") : null);
  if (input.targetEntityId && !target) throw new AnchorError("关联对象已移除或不是当前工程的道具，请重新读取。");
  const expected = state.canonBasisRevisions!;
  if (target) {
    const stored = target.entity.properties?.[NOVEL_PROP_SOURCES];
    if (stored !== undefined && (!Array.isArray(stored) || sources(target).length !== stored.length)) throw new AnchorError("原道具的来源记录无法完整核对，保留原资料，没有改写关联。");
    const prior = sources(target);
    await submitAnchorCommand(ctx, { type: "entity.update", nativeTargetType: "prop", targetId: target.id, entityIds: [target.id, ...Object.keys(expected)], expected: { ...expected, [target.id]: target.revision }, payload: { id: target.id, properties: { ...target.entity.properties, [NOVEL_PROP_SOURCES]: [...prior, source] } } });
    return target.id;
  }
  const id = await novelRecordId(scope, "canon-prop", await novelStoreHash(JSON.stringify([source.sourceHash, source.canonEntityId])));
  if (snapshot.entities.some(entity => entity.id === id)) throw new AnchorError("原道具身份已存在但来源无法核对，请读取原操作回执，不会重复建立。");
  return createWorkspaceAnchor({ ...ctx, onBeforeMutation: undefined }, { id, kind: "prop", title: row.entity.name, content: row.entity.description, properties: { [NOVEL_PROP_SOURCES]: [source] }, expected });
}

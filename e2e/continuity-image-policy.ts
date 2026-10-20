import type { Snapshot } from "../web/lib/orafo/types";

export type ImageReviewDecision = { entityId: string; takeId: string; assetId: string; sha256: string; sourceDigest: string; decision: "approved" | "rejected"; issues: string[]; reviewedAt: string };
export type ImageReviewDocument = { schemaVersion: 1; projectId: string; branchId: string; reviewedAt?: string; decisions: ImageReviewDecision[] };
export type ReferenceRepairItem = { originalRunId: string; takeId: string; assetId: string; sha256: string; sourceDigest: string; originalProjectionVersion: 1; newGoalSHA256: string; newRunId?: string };
export type ReferenceChannelRepairItem = { originalRunId: string; takeId: string; assetId: string; sha256: string; sourceDigest: string; originalProjectionVersion: 2; imageCapabilityId: "image.multireference"; newGoalSHA256: string; issues: string[]; newRunId?: string };
export type ReferenceControlRepairItem = ReferenceChannelRepairItem & { newSceneSourceSHA256: string };
export type ReferenceStagingRepairItem = ReferenceControlRepairItem & { shotId: string; newShotGoalSHA256: string; newShotSourceSHA256: string };
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
const digest = /^[a-f0-9]{64}$/;
const row = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);
const fail = (): never => { throw new Error("Image review identity, scope or exact source does not match; no paid repair is permitted."); };

/** This file is written by the task owner after viewing actual image bytes.
 * The runner has no inference or default branch that manufactures approval. */
export function parseImageReviewDocument(value: unknown, projectId: string, branchId: string): ImageReviewDocument {
  if (!row(value) || Object.keys(value).some(key => !["schemaVersion", "projectId", "branchId", "reviewedAt", "decisions"].includes(key)) || value.schemaVersion !== 1 || value.projectId !== projectId || value.branchId !== branchId || !uuid.test(projectId) || !uuid.test(branchId) || !Array.isArray(value.decisions) || value.decisions.length > 32 || value.reviewedAt !== undefined && (typeof value.reviewedAt !== "string" || !Number.isFinite(Date.parse(value.reviewedAt)))) return fail();
  const keys = new Set<string>();
  const decisions = value.decisions.map(candidate => {
    if (!row(candidate) || Object.keys(candidate).some(key => !["entityId", "takeId", "assetId", "sha256", "sourceDigest", "decision", "issues", "reviewedAt"].includes(key)) || ![candidate.entityId, candidate.takeId, candidate.assetId].every(id => typeof id === "string" && uuid.test(id)) || typeof candidate.sha256 !== "string" || !digest.test(candidate.sha256) || typeof candidate.sourceDigest !== "string" || !digest.test(candidate.sourceDigest) || !["approved", "rejected"].includes(String(candidate.decision)) || !Array.isArray(candidate.issues) || candidate.issues.length > 8 || candidate.issues.some(issue => typeof issue !== "string" || !issue.trim() || issue.length > 300) || candidate.decision === "rejected" && !candidate.issues.length || typeof candidate.reviewedAt !== "string" || !Number.isFinite(Date.parse(candidate.reviewedAt))) return fail();
    const key = `${candidate.takeId}:${candidate.sourceDigest}`;
    if (keys.has(key)) return fail(); keys.add(key);
    return candidate as ImageReviewDecision;
  });
  return { schemaVersion: 1, projectId, branchId, decisions };
}

export function decisionForImage(document: ImageReviewDocument, snapshot: Snapshot, take: Snapshot["takes"][number]): ImageReviewDecision | undefined {
  if (document.projectId !== snapshot.project.id || document.branchId !== snapshot.project.branchId) return fail();
  const retained = snapshot.takes.find(candidate => candidate.id === take.id), asset = snapshot.assets.find(asset => asset.id === retained?.assetId) as Snapshot["assets"][number] & { sha256?: string } | undefined;
  const decision = document.decisions.find(decision => decision.takeId === take.id);
  if (!decision) return undefined;
  if (!retained || retained.entityId !== decision.entityId || retained.assetId !== decision.assetId || !asset?.mimeType?.startsWith("image/") || asset.sha256 !== decision.sha256 || retained.provenance?.sha256 !== decision.sha256 || retained.provenance?.filmStageSourceDigest !== decision.sourceDigest || decision.decision === "approved" && retained.provenance?.filmProjectionVersion !== 2) return fail();
  return decision;
}

export function storedImageDecision(snapshot: Snapshot, take: Snapshot["takes"][number]): { decision: string; issues: string[] } | undefined {
  const reviews = snapshot.entities.find(entity => entity.id === take.entityId)?.properties?.filmImageReviews;
  if (!Array.isArray(reviews)) return undefined;
  const record = reviews.filter(value => row(value) && value.schemaVersion === 1 && value.takeId === take.id && value.assetId === take.assetId && value.sha256 === take.provenance?.sha256 && value.sourceDigest === take.provenance?.filmStageSourceDigest).at(-1);
  return row(record) && ["approved", "rejected"].includes(String(record.decision)) && Array.isArray(record.issues) ? { decision: String(record.decision), issues: record.issues as string[] } : undefined;
}

export function admitsReferenceRepair(item: ReferenceRepairItem | undefined, targetId: string, goalSHA256: string, prior: { id: string; phase: string; modality: string; state: string; targetId?: string; projectId: string; branchId?: string }[], snapshot: Snapshot): boolean {
  if (!item || item.newRunId || item.originalProjectionVersion !== 1 || item.newGoalSHA256 !== goalSHA256 || !digest.test(goalSHA256) || !digest.test(item.sha256) || !digest.test(item.sourceDigest)) return false;
  const original = prior.filter(run => run.phase === "reference" && run.targetId === targetId);
  const take = snapshot.takes.find(take => take.id === item.takeId), asset = snapshot.assets.find(asset => asset.id === item.assetId) as Snapshot["assets"][number] & { sha256?: string } | undefined;
  return original.length === 1 && original[0].id === item.originalRunId && original[0].modality === "image" && original[0].state === "succeeded" && original[0].projectId === snapshot.project.id && original[0].branchId === snapshot.project.branchId && snapshot.entities.some(entity => entity.id === targetId && ["character", "location"].includes(entity.type)) && !!take && take.entityId === targetId && !take.selected && take.assetId === item.assetId && asset?.sha256 === item.sha256 && take.provenance?.sha256 === item.sha256 && take.provenance.filmStageSourceDigest === item.sourceDigest && (take.provenance.filmProjectionVersion ?? 1) === 1 && take.provenance.runId === item.originalRunId && storedImageDecision(snapshot, take)?.decision === "rejected" && !!storedImageDecision(snapshot, take)?.issues.length;
}

/** One explicit new Seedream candidate after two retained, completed reference
 * requests. A visual refusal is evidence for this bounded new request, never
 * permission to silently switch an accepted/unknown original request. */
export function admitsReferenceChannelRepair(item: ReferenceChannelRepairItem | undefined, targetId: string, goalSHA256: string, imageCapabilityId: unknown, prior: { id: string; phase: string; modality: string; state: string; targetId?: string; projectId: string; branchId?: string }[], snapshot: Snapshot): boolean {
  return admitsChannelRepair(item, targetId, goalSHA256, imageCapabilityId, prior, snapshot, 2);
}

function admitsChannelRepair(item: ReferenceChannelRepairItem | undefined, targetId: string, goalSHA256: string, imageCapabilityId: unknown, prior: { id: string; phase: string; modality: string; state: string; targetId?: string; projectId: string; branchId?: string }[], snapshot: Snapshot, expectedPrior: number): boolean {
  if (!item || item.newRunId || item.originalProjectionVersion !== 2 || item.imageCapabilityId !== "image.multireference" || imageCapabilityId !== item.imageCapabilityId || item.newGoalSHA256 !== goalSHA256 || !digest.test(goalSHA256) || !digest.test(item.sha256) || !digest.test(item.sourceDigest) || !item.issues.length) return false;
  const originals = prior.filter(run => run.phase === "reference" && run.targetId === targetId);
  const take = snapshot.takes.find(take => take.id === item.takeId), asset = snapshot.assets.find(asset => asset.id === item.assetId) as Snapshot["assets"][number] & { sha256?: string } | undefined;
  const record = take && storedImageDecision(snapshot, take);
  return originals.length === expectedPrior && originals.every(run => run.modality === "image" && run.state === "succeeded" && run.projectId === snapshot.project.id && run.branchId === snapshot.project.branchId) && originals.at(-1)?.id === item.originalRunId && snapshot.entities.some(entity => entity.id === targetId && ["character", "location"].includes(entity.type)) && !!take && take.entityId === targetId && !take.selected && take.assetId === item.assetId && asset?.sha256 === item.sha256 && take.provenance?.sha256 === item.sha256 && take.provenance.filmStageSourceDigest === item.sourceDigest && take.provenance.filmProjectionVersion === 2 && take.provenance.runId === item.originalRunId && record?.decision === "rejected" && JSON.stringify(record.issues) === JSON.stringify(item.issues);
}

export function admitsReferenceControlRepair(item: ReferenceControlRepairItem | undefined, targetId: string, goalSHA256: string, sourceSHA256: string, imageCapabilityId: unknown, prior: Parameters<typeof admitsReferenceChannelRepair>[4], snapshot: Snapshot): boolean {
  return admitsSceneRepair(item, targetId, goalSHA256, sourceSHA256, imageCapabilityId, prior, snapshot, 3);
}

function admitsSceneRepair(item: ReferenceControlRepairItem | undefined, targetId: string, goalSHA256: string, sourceSHA256: string, imageCapabilityId: unknown, prior: Parameters<typeof admitsReferenceChannelRepair>[4], snapshot: Snapshot, expectedPrior: number): boolean {
  const entity = snapshot.entities.find(entity => entity.id === targetId), design = entity?.properties?.filmContinuity as { kind?: string; fixtures?: { id?: string; controlsFixtureId?: string }[] } | undefined;
  const take = snapshot.takes.find(take => take.id === item?.takeId);
  return !!item && digest.test(sourceSHA256) && item.newSceneSourceSHA256 === sourceSHA256 && entity?.type === "location" && design?.kind === "scene" && !!design.fixtures?.some(fixture => fixture.controlsFixtureId && fixture.controlsFixtureId !== fixture.id && design.fixtures?.some(target => target.id === fixture.controlsFixtureId)) && take?.provenance?.imageCapabilityId === "image.multireference" && admitsChannelRepair(item, targetId, goalSHA256, imageCapabilityId, prior, snapshot, expectedPrior);
}

export function admitsReferenceStagingRepair(item: ReferenceStagingRepairItem | undefined, targetId: string, goalSHA256: string, sourceSHA256: string, shot: { id: string; goalSHA256: string; sourceSHA256: string }, imageCapabilityId: unknown, prior: Parameters<typeof admitsReferenceChannelRepair>[4], snapshot: Snapshot): boolean {
  const entity = snapshot.entities.find(entity => entity.id === shot.id), design = entity?.properties?.filmContinuity as { kind?: string; sceneId?: string } | undefined;
  return !!item && uuid.test(item.shotId) && shot.id === item.shotId && digest.test(shot.goalSHA256) && digest.test(shot.sourceSHA256) && item.newShotGoalSHA256 === shot.goalSHA256 && item.newShotSourceSHA256 === shot.sourceSHA256 && entity?.type === "shot" && design?.kind === "shot" && design.sceneId === targetId && snapshot.boardItems.some(row => row.entityId === shot.id) && admitsSceneRepair(item, targetId, goalSHA256, sourceSHA256, imageCapabilityId, prior, snapshot, 4);
}

import { expect, test, type Locator, type Page, type Route } from "@playwright/test";
import { closeSync, existsSync, fsyncSync, mkdirSync, openSync, readFileSync, renameSync, writeFileSync } from "node:fs";
import { readFile } from "node:fs/promises";
import { createHash, randomBytes } from "node:crypto";
import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import { parseFilmPlan, filmPlanRequirements, filmPlanDiagnostics } from "../web/lib/orafo/film";
import { readFilmDialogueRepairContext, resolveFilmPlanText } from "../web/lib/orafo/film-dialogue";
import type { Snapshot } from "../web/lib/orafo/types";
import { snapshotToProject } from "../web/lib/orafo/mapping";
import { compileFilmImagePrompt, compileFilmProjectShot, requireFilmCompiledPrompt } from "../web/lib/orafo/film-prompt";
import { filmImageSourceFresh, filmProductionItems } from "../web/lib/orafo/film-production";
import { filmImageCurrentSource, filmImageSemanticSource } from "../web/lib/orafo/film-image-source";
import { filmImageReviewFor } from "../web/lib/orafo/film-image-review";
import { admitsReferenceStagingRepair, admitsReferenceControlRepair, admitsReferenceChannelRepair, admitsReferenceRepair, decisionForImage, parseImageReviewDocument, storedImageDecision, type ImageReviewDocument, type ReferenceChannelRepairItem, type ReferenceControlRepairItem, type ReferenceStagingRepairItem, type ReferenceRepairItem } from "./continuity-image-policy";
import { admitsUntouchedKeyframe, untouchedKeyframeContextMatches, type ContinuationContext, type UntouchedKeyframeContinuation, type UntouchedKeyframeSource } from "./continuity-keyframe-continuation";
import { admitsRejectedKeyframeRepair, rejectedKeyframeContextMatches, type RejectedKeyframeContext, type RejectedKeyframeEvidence, type RejectedKeyframeRepair } from "./continuity-rejected-keyframe";
import { admitsReadyS6Video, createReadyS6VideoDispatchGate, freezeReadyS6Video, readyS6Frame, readyS6OriginalGetPath, readyS6Source, readyS6VideoContextMatches, type ReadyS6VideoManifest, type ReadyVideoContext, type ReadyVideoFrame } from "./continuity-ready-video";
import type { ReferenceBindingRow } from "../web/lib/orafo/workspace-anchors";

// No mock-test imports. Generation happens only after both this switch and the
// product's visible quantity confirmation; retries remain zero in the config.
const enabled = process.env.ORAFO_CONTINUITY_LIVE === "1";
test.skip(!enabled, "Set ORAFO_CONTINUITY_LIVE=1 only after the task owner authorizes this actual paid acceptance.");
const stopAfter = process.env.ORAFO_CONTINUITY_LIVE_STOP_AFTER;
const allowInvalidPlanRepair = process.env.ORAFO_CONTINUITY_LIVE_REPAIR_INVALID === "1";
const allowPreDispatchRebuild = process.env.ORAFO_CONTINUITY_LIVE_REBUILD_PREFLIGHT === "1";
const allowConfirmedPlanReplacement = process.env.ORAFO_CONTINUITY_LIVE_RETRY_CONFIRMED_FAILED === "1";
const allowReferenceRepair = process.env.ORAFO_CONTINUITY_LIVE_REPAIR_REFERENCES === "1";
const allowSeedreamReferenceRepair = process.env.ORAFO_CONTINUITY_LIVE_REPAIR_SEEDREAM === "1";
const allowControlSceneRepair = process.env.ORAFO_CONTINUITY_LIVE_REPAIR_CONTROL_SCENE === "1";
const allowSceneStagingRepair = process.env.ORAFO_CONTINUITY_LIVE_REPAIR_SCENE_STAGING === "1";
const allowUntouchedKeyframes = process.env.ORAFO_CONTINUITY_LIVE_CONTINUE_UNTOUCHED_KEYFRAMES === "1";
const allowRejectedKeyframeRepair = process.env.ORAFO_CONTINUITY_LIVE_REPAIR_REJECTED_KEYFRAME === "1";
const allowReadyShotVideo = process.env.ORAFO_CONTINUITY_LIVE_CONTINUE_READY_SHOT_VIDEO === "1";
if ([allowUntouchedKeyframes, allowRejectedKeyframeRepair, allowReadyShotVideo].filter(Boolean).length > 1) throw new Error("Choose one explicit partial mode; keyframe continuation, rejected-image repair and ready-shot video cannot be combined.");
if (stopAfter && !["plan", "reference", "keyframe", "video"].includes(stopAfter)) throw new Error("ORAFO_CONTINUITY_LIVE_STOP_AFTER must be plan, reference, keyframe or video.");
const privateDir = resolve(".local/continuity-chain-20261018/live");
const directory = resolve("evidence/continuity-chain-20261018/live");
const checkpointFile = resolve(privateDir, "acceptance-checkpoint.json");
const storageFile = resolve(privateDir, "browser-state.json");
const identityFile = process.env.ORAFO_CONTINUITY_LIVE_IDENTITY_FILE || resolve(privateDir, "ui-identity.json");
const idea = "做一部30秒、6镜各5秒的二维手绘漫剧，16:9，只设送货机器人与迷路女孩两个人物、停电老街与家门廊两个场景，讲暴雨中机器人送女孩回家、女孩给它点灯的故事，无旁白与音乐，仅三句对白。";
type Phase = "plan" | "reference" | "keyframe" | "video" | "speech" | "redo";
type Run = { id: string; state: string; modality: string; goal: string; size?: string; referenceAssetIds?: string[]; reason?: string; step: number; planRevision: number; scope: { projectId: string; branchId?: string; objectIds?: string[] }; imageCapabilityId?: string; imageCapabilityModel?: string; imageCapabilityConfigurationId?: string; imageReferencePlan?: Record<string, unknown>; referenceInputs?: { bindingId: string; takeId: string; assetId: string; sha256: string }[]; result?: { artifactRefs?: string[]; text?: string; outcome?: string; finishReason?: string; providerRequestId?: string; inputTokens?: number; outputTokens?: number } | null };
type PlanReplacement = { failedRunId: string; providerRequestId: string; checkedAt: string; code: "OUTPUT_INCOMPLETE"; certainty: "confirmed_failed"; newRunId?: string; intentAt?: string };
type Retrieval = { intentAt: string; messageId?: string; expectedPlanRevision?: number; receipt?: string; httpStatus?: number };
type Entry = { id: string; phase: Phase; modality: string; targetId?: string; projectId: string; branchId?: string; body: Record<string, unknown>; bodyHash: string; forwardedAt: string; httpStatus?: number; postSettledAt?: string; state: string; reason?: string; artifactRefs?: string[]; frozenInputs?: Run["referenceInputs"]; retrieval?: Retrieval };
type ExportRecord = { id: string; body: Record<string, unknown>; status: string; requestAt: string; postSettledAt?: string; postHttpStatus?: number; postOutcome?: "accepted" | "unknown"; acceptanceReceipt?: { id?: unknown; branchId?: unknown; planDigest?: unknown; status?: unknown }; receipt?: Record<string, unknown>; preparedPlan?: string; mp4?: string; srt?: string };
type Dialogue = { shotId: string; text: string; speakerId: string; speaker: string };
type SourceProbe = { assetId: string; takeId: string; shotId: string; sha256: string; hasAudio: boolean; durationSeconds: number; streams: { codec_type?: string; codec_name?: string; channels?: number }[] };
type PlanRepair = { originalRunId:string; resultSHA256:string; checkedAt:string; intentAt?:string; newRunId?:string };
type PreDispatchRebuild = { originalRunId:string; goalSHA256:string; checkedAt:string; intentAt?:string; newRunId?:string };
type ReadyVideoPreparation = { schemaVersion: 1; completed: false; projectId: string; branchId: string; intentAt: string; frame: ReadyVideoFrame; originalImageRuns: ReadyS6VideoManifest["originalImageRuns"]; unresolved: ReadyS6VideoManifest["unresolved"]; s5RepairRunId: string };
type Checkpoint = { version: 1; createdAt: string; projectId?: string; branchId?: string; creationAttempt?: { at: string; body: unknown }; currentPhase: Phase; runs: Record<string, Entry>; phases: Partial<Record<Phase, boolean>>; selected: Record<string, string>; exports: Record<string, ExportRecord>; untouchedKeyframes?: UntouchedKeyframeContinuation; rejectedKeyframeRepair?: RejectedKeyframeRepair; readyVideoPreparation?: ReadyVideoPreparation; readyShotVideo?: ReadyS6VideoManifest; referenceStagingRepair?: { schemaVersion: 1; intentAt: string; retainedApproved: { entityId: string; takeId: string; assetId: string; sha256: string; sourceDigest: string }[]; items: Record<string, ReferenceStagingRepairItem> }; referenceControlRepair?: { schemaVersion: 1; intentAt: string; retainedApproved: { entityId: string; takeId: string; assetId: string; sha256: string; sourceDigest: string }[]; items: Record<string, ReferenceControlRepairItem> }; referenceChannelRepair?: { schemaVersion: 1; intentAt: string; retainedApproved: { entityId: string; takeId: string; sha256: string }; items: Record<string, ReferenceChannelRepairItem> }; referenceRepair?: { schemaVersion: 1; intentAt: string; items: Record<string, ReferenceRepairItem> }; preDispatchRebuild?: PreDispatchRebuild; planRepair?: PlanRepair; priorPlanRepairs?: PlanRepair[]; planReplacement?: PlanReplacement; preparedPlans?: Record<string, string>; currentExport?: string; firstSnapshot?: Snapshot; firstClipId?: string; thirdId?: string; thirdOriginalPrompt?: string; thirdOriginalMovement?: string; dialogue?: Dialogue[]; sourceProbes?: Record<string, SourceProbe>; pictureAudioMuted?: boolean; archive?: { path: string; sha256: string; size: number; inventory: string; verified: boolean }; redoPromptSaved?: boolean; thirdReplaced?: boolean; completed?: boolean; lastError?: string };
const limits: Record<string, number> = { image: allowRejectedKeyframeRepair || allowReadyShotVideo ? 20 : 19, video: 7, speech: 3, text: 5 };
const hash = (value: string | Buffer) => createHash("sha256").update(value).digest("hex");
function currentImageSourceSHA256(value: Snapshot, entityId: string) {
  const source = filmImageSemanticSource(filmImageCurrentSource(value, entityId));
  if (!source) throw new Error("The saved image source cannot be frozen; no new request may be created.");
  return hash(source);
}
function currentShotSourceAndGoal(value: Snapshot, id: string) {
  const compiled = compileFilmProjectShot(snapshotToProject(value).project, id, "video");
  return { id, goalSHA256: hash(requireFilmCompiledPrompt(compiled)), sourceSHA256: hash(compiled.sourceDigest) };
}
function retainedApprovedImagesMatch(value: Snapshot, records: { entityId: string; takeId: string; assetId: string; sha256: string; sourceDigest: string }[]) {
  return records.length === 3 && new Set(records.map(record => record.entityId)).size === 3 && records.every(record => {
    const take = value.takes.find(take => take.id === record.takeId && take.entityId === record.entityId && take.assetId === record.assetId && take.selected);
    return !!take && take.provenance?.sha256 === record.sha256 && take.provenance.filmStageSourceDigest === record.sourceDigest && filmImageReviewFor(value, take, filmImageSourceFresh(value, take)).imageReview === "approved";
  });
}
function atomicJSON(filename: string, value: unknown) {
  mkdirSync(resolve(filename, ".."), { recursive: true });
  const temporary = `${filename}.${process.pid}.tmp`, fd = openSync(temporary, "w", 0o600);
  try { writeFileSync(fd, JSON.stringify(value, null, 2)); fsyncSync(fd); } finally { closeSync(fd); }
  renameSync(temporary, filename);
}
function checkpoint(): Checkpoint {
  if (!existsSync(checkpointFile)) return { version: 1, createdAt: new Date().toISOString(), currentPhase: "plan", runs: {}, phases: {}, selected: {}, exports: {} };
  const value = JSON.parse(readFileSync(checkpointFile, "utf8")) as Checkpoint;
  if (value.version !== 1 || !value.runs || !value.phases || !value.exports) throw new Error("Live checkpoint is incompatible. Preserve it; do not reset identities or rerun paid work.");
  return value;
}
const save = (state: Checkpoint) => atomicJSON(checkpointFile, state);
const report = (name: string, value: unknown) => atomicJSON(resolve(directory, name), value);
async function responseObject(response: { json: () => Promise<unknown> }): Promise<Record<string, unknown> | null> {
  const value = await response.json().catch(() => null);
  return value && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null;
}
const shots = (snapshot: Snapshot) => snapshot.entities.filter(e => e.type === "shot" && snapshot.boardItems.some(item => item.entityId === e.id)).sort((a, b) => Number(a.properties?.shotNumber) - Number(b.properties?.shotNumber));
async function json<T>(page: Page, path: string): Promise<T> {
  const response = await page.request.get(`/api/v1${path}`, { maxRetries: 0 });
  if (!response.ok()) throw new Error(`Read-only ${path.split("?")[0]} HTTP ${response.status()}; no generation was retried.`);
  return response.json();
}
async function snapshot(page: Page, state: Checkpoint) {
  if (!state.projectId) throw new Error("Original project identity is missing; refusing a replacement project.");
  const value = await json<Snapshot>(page, `/projects/${state.projectId}${state.branchId ? `?branchId=${state.branchId}` : ""}`);
  if (value.project.id !== state.projectId || state.branchId && value.project.branchId !== state.branchId) throw new Error("Original project/branch no longer matches.");
  state.branchId = value.project.branchId; save(state); return value;
}
const checkedContinuationUnknowns = new Set<string>();
function continuationSources(value: Snapshot, ids?: string[]): UntouchedKeyframeSource[] {
  const ordered = shots(value), project = snapshotToProject(value).project;
  if (ordered.length !== 6 || ordered.some((shot, index) => Number(shot.properties?.shotNumber) !== index + 1)) throw new Error("Untouched continuation requires the original six ordered shots.");
  const items = filmProductionItems(project, value, []);
  return (ids ? ordered.filter(shot => ids.includes(shot.id)) : ordered.slice(4)).map(shot => {
    const item = items.find(item => item.kind === "keyframe" && item.id === shot.id);
    if (!item || item.generationBlocked || item.missingReferences.length || item.unapprovedReferences?.length || !item.references.length || item.references.length > 3) throw new Error("Untouched keyframe sources are incomplete or not visually approved.");
    const references = item.references.map(ref => {
      const take = value.takes.find(take => take.id === ref.takeId && take.entityId === ref.entityId && take.assetId === ref.assetId && take.selected);
      if (!take || !ref.sha256 || take.provenance?.sha256 !== ref.sha256 || typeof take.provenance.filmStageSourceDigest !== "string" || filmImageReviewFor(value, take, filmImageSourceFresh(value, take)).imageReview !== "approved") throw new Error("An adopted reference changed before the untouched request.");
      return { entityId: ref.entityId, takeId: ref.takeId, assetId: ref.assetId, sha256: ref.sha256, sourceDigest: take.provenance.filmStageSourceDigest };
    });
    const compiled = compileFilmImagePrompt(project, shot.id, item.references);
    if (!compiled) throw new Error("The untouched shot lacks its typed image projection.");
    return { targetId: shot.id, goalSHA256: hash(requireFilmCompiledPrompt(compiled)), sourceSHA256: currentImageSourceSHA256(value, shot.id), referencesSHA256: hash(JSON.stringify(references)), referenceAssetIds: references.map(ref => ref.assetId) };
  });
}
async function listOriginalRuns(page: Page, state: Checkpoint): Promise<Run[]> {
  const rows: Run[] = [], ids = new Set<string>(), cursors = new Set<string>(); let cursor = "";
  for (let index = 0; index < 100; index++) {
    const query = new URLSearchParams({ projectId: state.projectId!, branchId: state.branchId!, limit: "100", ...(cursor ? { cursor } : {}) });
    const result = await json<{ runs: Run[]; nextCursor?: string }>(page, `/runtime/runs?${query}`);
    if (!Array.isArray(result.runs) || result.nextCursor !== undefined && (typeof result.nextCursor !== "string" || result.nextCursor.length > 1024)) throw new Error("Original Run history is incomplete; no untouched request is permitted.");
    for (const row of result.runs) {
      if (ids.has(row.id) || row.scope?.projectId !== state.projectId || row.scope.branchId !== state.branchId) throw new Error("Original Run history duplicates an identity or changes scope.");
      ids.add(row.id); rows.push(row);
    }
    if (!result.nextCursor) return rows;
    if (cursors.has(result.nextCursor)) throw new Error("Original Run history cursor did not advance.");
    cursors.add(result.nextCursor); cursor = result.nextCursor;
  }
  throw new Error("Original Run history exceeds the bounded complete-history check.");
}
function sameOriginalImage(entry: Entry, original: Run): boolean {
  return entry.bodyHash === hash(JSON.stringify(entry.body)) && original.id === entry.id && original.modality === "image" && original.goal === entry.body.goal && original.size === entry.body.size && original.imageCapabilityId === entry.body.imageCapabilityId && JSON.stringify(original.referenceAssetIds ?? []) === JSON.stringify(entry.body.referenceAssetIds ?? []) && original.scope?.projectId === entry.projectId && original.scope.branchId === entry.branchId && original.scope.objectIds?.length === 1 && original.scope.objectIds[0] === entry.targetId;
}
async function continuationContext(page: Page, state: Checkpoint, value?: Snapshot): Promise<Omit<ContinuationContext, "runs"> & { runs: Entry[] }> {
  const saved = value ?? await snapshot(page, state), server = await listOriginalRuns(page, state);
  const submitted = [...state.untouchedKeyframes?.items ?? [], ...state.rejectedKeyframeRepair ? [state.rejectedKeyframeRepair.item] : []];
  for (const item of submitted) if (item.newRunId && (!item.requestBody || item.requestBodySHA256 !== hash(JSON.stringify(item.requestBody)) || item.requestBodySHA256 !== state.runs[item.newRunId]?.bodyHash || JSON.stringify(item.requestBody) !== JSON.stringify(state.runs[item.newRunId]?.body))) throw new Error("The retained partial request body is not the original submitted body.");
  if (server.length !== Object.keys(state.runs).length || server.some(run => !state.runs[run.id])) throw new Error("Unjournalled original Run exists; no new untouched request is permitted.");
  const runs = server.map(original => {
    const entry = state.runs[original.id];
    if (entry.bodyHash !== hash(JSON.stringify(entry.body)) || original.modality !== entry.modality || original.goal !== entry.body.goal || original.scope.objectIds?.length && original.scope.objectIds[0] !== entry.targetId || original.modality === "image" && !sameOriginalImage(entry, original)) throw new Error("Original body, scope or reference order drifted.");
    return { ...entry, state: original.state, reason: original.reason, artifactRefs: original.result?.artifactRefs };
  });
  return { projectId: state.projectId!, branchId: state.branchId!, orderedShotIds: shots(saved).map(shot => shot.id), runs, sources: continuationSources(saved), imageCandidateTargetIds: saved.takes.filter(take => saved.assets.some(asset => asset.id === take.assetId && asset.mimeType?.startsWith("image/"))).map(take => take.entityId) };
}
function partialUnknowns(state: Checkpoint) { return allowReadyShotVideo ? state.readyShotVideo?.unresolved ?? state.readyVideoPreparation?.unresolved : allowRejectedKeyframeRepair ? state.rejectedKeyframeRepair?.unresolved : allowUntouchedKeyframes ? state.untouchedKeyframes?.unresolved : undefined; }
const readyVideoDispatchGate = createReadyS6VideoDispatchGate();
async function readyVideoContext(page: Page, state: Checkpoint): Promise<ReadyVideoContext> {
  const value = await snapshot(page, state), context = await continuationContext(page, state, value), targetId = context.orderedShotIds[5];
  const review = await json<{ projectId: string; branchId: string; targetObjectId: string; briefDigest: string; ready: boolean; unsupported: unknown[]; references: { selection: { bindingId: string; expectedRevision: number }; sourceMap: { bindingId: string; bindingRevision: number; role: string; versionPolicy: string; sourceEntityId: string; takeId: string; assetId: string; sha256: string } }[]; capability: { id: string; available: boolean; model: string } }>(page, `/runtime/reference-inputs?${new URLSearchParams({ projectId: state.projectId!, branchId: state.branchId!, targetObjectId: targetId, modality: "video" })}`);
  if (review.projectId !== state.projectId || review.branchId !== state.branchId || review.targetObjectId !== targetId || !review.ready || !Array.isArray(review.references) || review.references.length !== 1 || !Array.isArray(review.unsupported) || review.unsupported.length || review.capability?.id !== "video.first_frame" || !review.capability.available || review.capability.model !== "MiniMax-H3") throw new Error("S6 requires the actual server-ready H3 first-frame review; no binding or digest is invented.");
  const brief = await json<{ input: { branchId: string }; bindings: ReferenceBindingRow[] }>(page, `/projects/${state.projectId}/brief-context?${new URLSearchParams({ branchId: state.branchId! })}`), ref = review.references[0];
  const binding = brief.bindings?.find(binding => binding.id === ref.selection.bindingId && binding.revision === ref.selection.expectedRevision);
  if (brief.input?.branchId !== state.branchId || !binding) throw new Error("The original fixed S6 binding is missing or changed.");
  const source = readyS6Source(value, binding, review.capability.model, review.briefDigest), map = ref.sourceMap;
  if (map.bindingId !== source.bindingId || map.bindingRevision !== source.bindingRevision || map.role !== "firstFrame" || map.versionPolicy !== "fixed" || map.sourceEntityId !== source.targetId || map.takeId !== source.takeId || map.assetId !== source.assetId || map.sha256 !== source.sha256) throw new Error("The real S6 review does not match the frozen adopted frame bytes.");
  return { projectId: state.projectId!, branchId: state.branchId!, orderedShotIds: context.orderedShotIds, runs: context.runs, source, s5RepairRunId: state.rejectedKeyframeRepair?.item.newRunId };
}
async function rejectedKeyframeContext(page: Page, state: Checkpoint, value?: Snapshot): Promise<RejectedKeyframeContext> {
  const saved = value ?? await snapshot(page, state), current = await continuationContext(page, state, saved), targetId = current.orderedShotIds[4];
  const source = state.untouchedKeyframes?.items.find(item => item.targetId === targetId), entry = source?.newRunId ? state.runs[source.newRunId] : undefined;
  const take = saved.takes.find(take => take.entityId === targetId && take.provenance?.runId === entry?.id), asset = saved.assets.find(asset => asset.id === take?.assetId) as Snapshot["assets"][number] & { sha256?: string } | undefined;
  const review = take && storedImageDecision(saved, take);
  if (!source || !entry || !take || !asset?.sha256 || take.provenance?.sha256 !== asset.sha256 || typeof take.provenance.filmStageSourceDigest !== "string" || take.provenance.filmProjectionVersion !== 2 || take.provenance.imageCapabilityId !== "image.multireference" || !entry.artifactRefs?.includes(`take:${take.id}`) || entry.state !== "succeeded" || entry.bodyHash !== source.requestBodySHA256 || hash(String(entry.body.goal)) !== source.goalSHA256 || review?.decision !== "rejected" || !review.issues.length || take.selected) throw new Error("The exact completed original fifth keyframe must first be rejected and cleared through the product review UI.");
  const rejected: RejectedKeyframeEvidence = { runId: entry.id, targetId, takeId: take.id, assetId: take.assetId, sha256: asset.sha256, sourceDigest: take.provenance.filmStageSourceDigest, goalSHA256: source.goalSHA256, sourceSHA256: source.sourceSHA256, referencesSHA256: source.referencesSHA256, referenceAssetIds: source.referenceAssetIds, selected: take.selected, decision: review.decision, issues: review.issues };
  const subjects = [...saved.entities.filter(entity => ["character", "location"].includes(entity.type)), ...shots(saved)].filter(entity => entity.id !== targetId).sort((a, b) => a.id.localeCompare(b.id));
  return { ...current, rejected, retainedSourceSHA256: subjects.map(entity => ({ entityId: entity.id, sha256: currentImageSourceSHA256(saved, entity.id) })) };
}
async function saveBrowser(page: Page) { await page.context().storageState({ path: storageFile }); }
const receiptFingerprints = new Map<string, string>();
async function persistRuntimeReceipts(page: Page, entry: Entry, original: Run) {
  if (!["image", "video", "speech"].includes(entry.modality)) return;
  // Preserve accepted_pending before the existing ticket is retrieved; a later
  // successful settlement updates the same attempt's result. These are reads
  // of the original identity, never a new generation or resume operation.
  const [attempts, inputs] = await Promise.all([
    json<unknown>(page, `/runtime/runs/${entry.id}/attempts`),
    json<unknown>(page, `/runtime/runs/${entry.id}/inputs`),
  ]);
  const receipt = { runId: entry.id, phase: entry.phase, targetId: entry.targetId, run: original, attempts, inputs };
  const digest = hash(JSON.stringify(receipt));
  if (receiptFingerprints.get(entry.id) === digest) return;
  report(`runtime-receipts/${entry.id}-${original.state}-${digest.slice(0, 12)}.json`, {
    capturedAt: new Date().toISOString(), source: "authenticated original Run/attempt/inputs GET only", ...receipt,
  });
  receiptFingerprints.set(entry.id, digest);
}

async function installPaidGuard(page: Page, state: Checkpoint) {
  const observed: Record<string, unknown>[] = [];
  const observe = (event: Record<string, unknown>) => { observed.push({ at: new Date().toISOString(), ...event }); report("domain-network-observations.json", observed.slice(-200)); };
  page.on("requestfailed", request => {
    const url = new URL(request.url());
    if (url.pathname.startsWith("/api/v1/")) observe({ event: "requestfailed", origin: url.origin, path: url.pathname, method: request.method(), failure: request.failure()?.errorText });
  });
  page.on("response", async response => {
    const request = response.request(), url = new URL(request.url());
    if (!["GET", "POST"].includes(request.method()) || !/\/(commands(?:\/lease-requirements)?|edit-leases\/[^/]+\/[^/]+)$/.test(url.pathname)) return;
    const body = request.method() === "POST" ? request.postDataJSON() as { id?: string; type?: string; payload?: { operation?: string; id?: string; usageId?: string; volume?: number } } : undefined;
    const receipt = await responseObject(response);
    const error = receipt?.error as { code?: string } | undefined;
    observe({ event: "domain-response", origin: url.origin, path: url.pathname, status: response.status(), commandId: body?.id, type: body?.type,
      operation: body?.payload?.operation, usageId: body?.payload?.usageId ?? body?.payload?.id, volume: body?.payload?.volume,
      code: receipt?.code ?? error?.code, eventId: receipt?.eventId, revisions: receipt?.revisions,
      leaseStatus: receipt?.status, clientId: receipt?.clientId, generation: receipt?.generation, expiresAt: receipt?.expiresAt });
  });
  await page.route("**/api/v1/**", async route => {
    const request = route.request(), url = new URL(request.url());
    if (url.origin !== "http://localhost:5191") return route.abort("blockedbyclient");
    const path = url.pathname;
    if (request.method() === "GET" && /^\/api\/v1\/projects\/[^/]+\/render-plan(?:\/v\d+)?$/.test(path)) {
      if (!state.projectId || !path.startsWith(`/api/v1/projects/${state.projectId}/`)) return route.abort("blockedbyclient");
      return forward(route, async response => {
        const value = await responseObject(response), plan = value?.plan as { planDigest?: string } | undefined;
        if (!response.ok() || !/^[a-f0-9]{64}$/.test(plan?.planDigest ?? "")) return;
        const file = resolve(directory, `render-plan-${plan!.planDigest}.json`); atomicJSON(file, value);
        state.preparedPlans ??= {}; state.preparedPlans[plan!.planDigest!] = file; save(state);
      });
    }
    if (request.method() !== "POST") return route.continue();
    if ((allowUntouchedKeyframes || allowRejectedKeyframeRepair) && (/\/runtime\/runs\/[^/]+\/inputs$/.test(path) || /\/render$/.test(path) || path === "/api/v1/projects")) return route.abort("blockedbyclient");
    const input = /^\/api\/v1\/runtime\/runs\/([^/]+)\/inputs$/.exec(path);
    if (input) {
      const entry = state.runs[input[1]], body = request.postDataJSON() as { messageId?: string; kind?: string; expectedPlanRevision?: number };
      if (allowReadyShotVideo && input[1] !== state.readyShotVideo?.intent?.runId) return route.abort("blockedbyclient");
      if (!entry?.retrieval || entry.retrieval.messageId || entry.state !== "waiting_input" || !entry.reason?.startsWith("PROVIDER_RETRIEVAL_PENDING:") || !["video", "speech"].includes(entry.modality) || body.kind !== "resume" || !/^[a-f0-9-]{36}$/.test(body.messageId ?? "") || !Number.isSafeInteger(body.expectedPlanRevision) || Number(body.expectedPlanRevision) < 1) return route.abort("blockedbyclient");
      entry.retrieval = { ...entry.retrieval, messageId: body.messageId, expectedPlanRevision: body.expectedPlanRevision, receipt: "unknown" }; save(state); await saveBrowser(page);
      return forward(route, async response => {
        const received = await responseObject(response);
        entry.retrieval!.httpStatus = response.status();
        entry.retrieval!.receipt = response.ok() && received?.runId === entry.id && received.messageId === body.messageId && received.kind === "resume" && received.expectedPlanRevision === body.expectedPlanRevision ? String(received.receipt) : "unknown"; save(state);
      });
    }
    if (path === "/api/v1/projects") {
      if (state.projectId || state.creationAttempt) return route.abort("blockedbyclient");
      state.creationAttempt = { at: new Date().toISOString(), body: request.postDataJSON() }; save(state);
      return forward(route, async response => { const body = await responseObject(response); if (response.ok() && typeof body?.id === "string") { state.projectId = body.id; state.branchId = typeof body.branchId === "string" ? body.branchId : undefined; save(state); } });
    }
    if (path === "/api/v1/runtime/runs") {
      const body = request.postDataJSON() as Record<string, unknown>, id = String(body.id ?? ""), modality = String(body.modality ?? ""), projectId = String(body.projectId ?? "");
      const budget = body.budget as Record<string, number> | undefined;
      const prior = state.runs[id];
      const total = Object.values(state.runs).filter(entry => entry.modality === modality).length;
      const phaseModality: Record<Phase, string> = { plan: "text", reference: "image", keyframe: "image", video: "video", speech: "speech", redo: "video" };
      const explicitReplacement = modality === "text" && total === 1 && allowConfirmedPlanReplacement && !!state.planReplacement?.intentAt && !state.planReplacement.newRunId && state.runs[state.planReplacement.failedRunId]?.state === "failed";
      const explicitRepair = modality === "text" && total >= 1 && total < 5 && allowInvalidPlanRepair && !!state.planRepair?.intentAt && !state.planRepair.newRunId && state.runs[state.planRepair.originalRunId]?.state === "succeeded";
      const explicitRebuild = modality === "text" && total === 3 && allowPreDispatchRebuild && !!state.preDispatchRebuild?.intentAt && !state.preDispatchRebuild.newRunId && state.runs[state.preDispatchRebuild.originalRunId]?.state === "failed";
      const repairItem = modality === "image" && state.currentPhase === "reference" ? state.referenceRepair?.items[String(body.targetObjectId ?? "")] : undefined;
      let explicitImageRepair = false;
      if (repairItem && allowReferenceRepair) {
        const saved = await snapshot(page, state), target = String(body.targetObjectId ?? "");
        const current = compileFilmImagePrompt(snapshotToProject(saved).project, target);
        explicitImageRepair = !!current && !current.diagnostics.length && current.prompt === body.goal && admitsReferenceRepair(repairItem, target, hash(String(body.goal ?? "")), Object.values(state.runs), saved);
      }
      const channelRepairItem = modality === "image" && state.currentPhase === "reference" ? state.referenceChannelRepair?.items[String(body.targetObjectId ?? "")] : undefined;
      let explicitChannelRepair = false;
      if (channelRepairItem && allowSeedreamReferenceRepair) {
        const saved = await snapshot(page, state), target = String(body.targetObjectId ?? "");
        const current = compileFilmImagePrompt(snapshotToProject(saved).project, target);
        const retained = state.referenceChannelRepair!.retainedApproved;
        const take = saved.takes.find(take => take.id === retained.takeId && take.entityId === retained.entityId && take.selected);
        explicitChannelRepair = !!take && take.provenance?.sha256 === retained.sha256 && filmImageReviewFor(saved, take, filmImageSourceFresh(saved, take)).imageReview === "approved" && !!current && !current.diagnostics.length && current.prompt === body.goal && (!Array.isArray(body.referenceAssetIds) || !body.referenceAssetIds.length) && admitsReferenceChannelRepair(channelRepairItem, target, hash(String(body.goal ?? "")), body.imageCapabilityId, Object.values(state.runs), saved);
      }
      const controlRepairItem = modality === "image" && state.currentPhase === "reference" ? state.referenceControlRepair?.items[String(body.targetObjectId ?? "")] : undefined;
      let explicitControlRepair = false;
      if (controlRepairItem && allowControlSceneRepair) {
        const saved = await snapshot(page, state), target = String(body.targetObjectId ?? ""), current = compileFilmImagePrompt(snapshotToProject(saved).project, target);
        explicitControlRepair = retainedApprovedImagesMatch(saved, state.referenceControlRepair!.retainedApproved) && !!current && !current.diagnostics.length && current.prompt === body.goal && (!Array.isArray(body.referenceAssetIds) || !body.referenceAssetIds.length) && admitsReferenceControlRepair(controlRepairItem, target, hash(String(body.goal ?? "")), currentImageSourceSHA256(saved, target), body.imageCapabilityId, Object.values(state.runs), saved);
      }
      const stagingRepairItem = modality === "image" && state.currentPhase === "reference" ? state.referenceStagingRepair?.items[String(body.targetObjectId ?? "")] : undefined;
      let explicitStagingRepair = false;
      if (stagingRepairItem && allowSceneStagingRepair) {
        const saved = await snapshot(page, state), target = String(body.targetObjectId ?? ""), current = compileFilmImagePrompt(snapshotToProject(saved).project, target);
        explicitStagingRepair = retainedApprovedImagesMatch(saved, state.referenceStagingRepair!.retainedApproved) && !!current && !current.diagnostics.length && current.prompt === body.goal && (!Array.isArray(body.referenceAssetIds) || !body.referenceAssetIds.length) && admitsReferenceStagingRepair(stagingRepairItem, target, hash(String(body.goal ?? "")), currentImageSourceSHA256(saved, target), currentShotSourceAndGoal(saved, stagingRepairItem.shotId), body.imageCapabilityId, Object.values(state.runs), saved);
      }
      let explicitUntouched = false;
      if (allowUntouchedKeyframes && modality === "image" && state.currentPhase === "keyframe") {
        const context = await continuationContext(page, state), targetId = String(body.targetObjectId ?? ""), source = context.sources.find(source => source.targetId === targetId);
        explicitUntouched = !!source && admitsUntouchedKeyframe(state.untouchedKeyframes, context, { id, targetId, goalSHA256: hash(String(body.goal ?? "")), sourceSHA256: source.sourceSHA256, referencesSHA256: source.referencesSHA256, referenceAssetIds: Array.isArray(body.referenceAssetIds) ? body.referenceAssetIds as string[] : [], imageCapabilityId: body.imageCapabilityId }, true);
      }
      let explicitRejectedKeyframe = false;
      if (allowRejectedKeyframeRepair && modality === "image" && state.currentPhase === "keyframe") {
        const context = await rejectedKeyframeContext(page, state), targetId = String(body.targetObjectId ?? ""), source = context.sources.find(source => source.targetId === targetId);
        explicitRejectedKeyframe = !!source && admitsRejectedKeyframeRepair(state.rejectedKeyframeRepair, context, { id, targetId, goalSHA256: hash(String(body.goal ?? "")), sourceSHA256: source.sourceSHA256, referencesSHA256: source.referencesSHA256, referenceAssetIds: Array.isArray(body.referenceAssetIds) ? body.referenceAssetIds as string[] : [], imageCapabilityId: body.imageCapabilityId }, true);
      }
      let explicitReadyVideo = false, readyContext: ReadyVideoContext | undefined;
      if (allowReadyShotVideo && modality === "video" && state.currentPhase === "video" && state.readyVideoPreparation) {
        readyContext = await readyVideoContext(page, state);
        const frozen = freezeReadyS6Video(readyContext, state.readyVideoPreparation.intentAt), preparation = state.readyVideoPreparation;
        const { bindingId: _bindingId, bindingRevision: _bindingRevision, model: _model, briefDigest: _briefDigest, referencesSHA256: _referencesSHA256, ...frame } = readyContext.source;
        const sorted = (rows: ReadyS6VideoManifest["originalImageRuns"]) => [...rows].sort((a, b) => a.runId.localeCompare(b.runId));
        if (JSON.stringify(frame) !== JSON.stringify(preparation.frame) || JSON.stringify(sorted(frozen.originalImageRuns)) !== JSON.stringify(sorted(preparation.originalImageRuns)) || JSON.stringify(frozen.unresolved) !== JSON.stringify(preparation.unresolved) || frozen.s5RepairRunId !== preparation.s5RepairRunId) throw new Error("S6 frame, source, original images or unknowns changed after visible preflight; zero provider POST.");
        state.readyShotVideo ??= frozen; save(state);
        explicitReadyVideo = admitsReadyS6Video(state.readyShotVideo, readyContext, body, true);
      }
      if (explicitRebuild && (Object.values(state.runs).filter(entry => entry.modality === "text").at(-1)?.id !== state.preDispatchRebuild!.originalRunId || hash(String(body.goal)) !== state.preDispatchRebuild!.goalSHA256)) return route.abort("blockedbyclient");
      if (explicitRepair) {
        const context = readFilmDialogueRepairContext(String(body.goal ?? ""));
        const originalText = context?.originalText ?? /<original-plan>\n([\s\S]*)\n<\/original-plan>/.exec(String(body.goal ?? ""))?.[1];
        const latestText = Object.values(state.runs).filter(entry => entry.modality === "text").at(-1);
        if ((!context && !String(body.goal).includes("[[film-plan-repair:v1]]")) || latestText?.id !== state.planRepair!.originalRunId || !originalText || hash(originalText) !== state.planRepair!.resultSHA256 || context && (context.originalRunId !== state.planRepair!.originalRunId || context.originalResultSHA256 !== state.planRepair!.resultSHA256 || context.count !== 6 || context.seconds !== 5 || JSON.stringify(context.requirements) !== JSON.stringify(filmPlanRequirements(idea)))) return route.abort("blockedbyclient");
      }
      const invalid = !/^[a-f0-9-]{36}$/.test(id) || !limits[modality] || total >= limits[modality] || !!prior || !state.projectId || projectId !== state.projectId || state.branchId && body.branchId !== state.branchId || !budget || budget.maxSteps !== 1 || allowUntouchedKeyframes && !explicitUntouched || allowRejectedKeyframeRepair && !explicitRejectedKeyframe || allowReadyShotVideo && !explicitReadyVideo || Object.values(state.runs).some(entry => entry.state === "unknown") && !explicitUntouched && !explicitRejectedKeyframe && !explicitReadyVideo || phaseModality[state.currentPhase] !== modality || state.currentPhase === "redo" && body.targetObjectId !== state.thirdId || !explicitReplacement && !explicitRepair && !explicitRebuild && !explicitImageRepair && !explicitChannelRepair && !explicitControlRepair && !explicitStagingRepair && !explicitRejectedKeyframe && Object.values(state.runs).some(entry => entry.phase === state.currentPhase && entry.targetId === body.targetObjectId);
      if (invalid) { state.lastError = `Blocked runtime POST: original identity, scope or ${modality} quantity guard.`; save(state); return route.abort("blockedbyclient"); }
      if (modality === "image" && budget!.maxImages !== 1 || modality === "video" && (budget!.maxVideos !== 1 || (body.video as Record<string, unknown>)?.durationSeconds !== 5 || (body.video as Record<string, unknown>)?.ratio !== "adaptive" || !Array.isArray(body.referenceInputs) || body.referenceInputs.length !== 1) || modality === "speech" && budget!.maxAudio !== 1) return route.abort("blockedbyclient");
      if (modality === "text" && total > 0 && (!(explicitReplacement || explicitRepair || explicitRebuild) || budget!.maxOutputTokens !== 16384 || (body.text as { thinking?: string })?.thinking !== "disabled")) return route.abort("blockedbyclient");
      if (modality === "image" && state.currentPhase === "keyframe") {
        if (body.imageCapabilityId !== "image.multireference") return route.abort("blockedbyclient");
        // Use the actual M3 cast/scene links. A one-character shot must not gain
        // a second person merely to force three references into every request.
        const value = await snapshot(page, state), target = String(body.targetObjectId ?? "");
        const linked = [...new Set(value.relations.filter(ref => ref.targetId === target && ["character_in_shot", "location_in_shot"].includes(ref.type)).map(ref => ref.sourceId))];
        const expected = linked.map(id => value.takes.find(take => take.entityId === id && take.selected && value.assets.some(asset => asset.id === take.assetId && asset.mimeType?.startsWith("image/")))?.assetId);
        const actual = Array.isArray(body.referenceAssetIds) ? body.referenceAssetIds as string[] : [];
        if (!expected.length || expected.length > 3 || expected.some(id => !id) || actual.length !== expected.length || new Set(actual).size !== actual.length || actual.some(id => !expected.includes(id))) return route.abort("blockedbyclient");
        if (linked.some(entityId => { const take = value.takes.find(take => take.entityId === entityId && take.selected && expected.includes(take.assetId)); return !take || filmImageReviewFor(value, take, filmImageSourceFresh(value, take)).imageReview !== "approved"; })) return route.abort("blockedbyclient");
      }
      if (modality === "video") {
        const value = await snapshot(page, state), item = filmProductionItems(snapshotToProject(value).project, value, []).find(item => item.kind === "video" && item.id === body.targetObjectId);
        if (!item || item.generationBlocked || item.firstFrameImageReview !== "approved") return route.abort("blockedbyclient");
      }
      if (modality === "speech") {
        const line = state.dialogue?.find(item => item.shotId === body.targetObjectId), speech = body.speech as { text?: string; voice?: string } | undefined;
        if (!line || body.goal !== line.text || speech?.text !== line.text || !speech.voice) return route.abort("blockedbyclient");
      }
      state.runs[id] = { id, phase: state.currentPhase, modality, targetId: typeof body.targetObjectId === "string" ? body.targetObjectId : undefined, projectId, branchId: String(body.branchId ?? ""), body, bodyHash: hash(JSON.stringify(body)), forwardedAt: new Date().toISOString(), state: "unknown" };
      if (explicitReplacement) state.planReplacement!.newRunId = id;
      if (explicitRepair) state.planRepair!.newRunId = id;
      if (explicitRebuild) state.preDispatchRebuild!.newRunId = id;
      if (explicitImageRepair) repairItem!.newRunId = id;
      if (explicitChannelRepair) channelRepairItem!.newRunId = id;
      if (explicitControlRepair) controlRepairItem!.newRunId = id;
      if (explicitStagingRepair) stagingRepairItem!.newRunId = id;
      if (explicitUntouched) {
        const item = state.untouchedKeyframes!.items.find(item => item.targetId === body.targetObjectId)!;
        item.newRunId = id; item.requestBody = structuredClone(body); item.requestBodySHA256 = state.runs[id].bodyHash;
      }
      if (explicitRejectedKeyframe) {
        const item = state.rejectedKeyframeRepair!.item; item.newRunId = id; item.requestBody = structuredClone(body); item.requestBodySHA256 = state.runs[id].bodyHash;
      }
      const preparedVideo = explicitReadyVideo ? readyVideoDispatchGate.prepare(state.readyShotVideo!, readyContext!, body, new Date().toISOString(), true) : undefined;
      if (preparedVideo) { state.readyShotVideo = preparedVideo; state.runs[id].state = "submitting"; }
      save(state); await saveBrowser(page);
      if (preparedVideo) {
        const durable = checkpoint(), entry = durable.runs[id];
        const permit = readyVideoDispatchGate.claim(preparedVideo, durable.readyShotVideo!, entry, { ...readyContext!, runs: [...readyContext!.runs, entry] });
        state.readyShotVideo = permit.manifest; state.runs[id].state = "unknown"; save(state);
      }
      await forward(route, async response => {
        const received = await responseObject(response), row = state.runs[id]; row.httpStatus = response.status();
        row.state = response.ok() && received?.id === id ? String(received.state ?? "accepted") : response.status() < 500 ? "rejected" : "unknown";
        if (explicitReadyVideo) state.readyShotVideo!.intent!.phase = response.ok() && received?.id === id ? "accepted" : "unknown";
        save(state);
      });
      if (explicitReadyVideo && state.readyShotVideo!.intent!.phase === "dispatch-authorized") state.readyShotVideo!.intent!.phase = "unknown";
      state.runs[id].postSettledAt = new Date().toISOString(); save(state); return;
    }
    const render = /^\/api\/v1\/projects\/([^/]+)\/render$/.exec(path);
    if (render) {
      const body = request.postDataJSON() as Record<string, unknown>, version = state.currentExport;
      const preparedPlan = state.preparedPlans?.[String(body.expectedPlanDigest)];
      if (!version || render[1] !== state.projectId || state.exports[version] || !preparedPlan || !existsSync(preparedPlan)) return route.abort("blockedbyclient");
      state.exports[version] = { id: String(body.id), body, status: "unknown", requestAt: new Date().toISOString(), preparedPlan }; save(state); await saveBrowser(page);
      await forward(route, async response => {
        const receipt = await responseObject(response), entry = state.exports[version];
        entry.postHttpStatus = response.status(); entry.postSettledAt = new Date().toISOString();
        entry.acceptanceReceipt = { id: receipt?.id, branchId: receipt?.branchId, planDigest: receipt?.planDigest, status: receipt?.status };
        entry.postOutcome = response.ok() && receipt?.id === entry.id && receipt.branchId === state.branchId && receipt.planDigest === body.expectedPlanDigest ? "accepted" : "unknown";
        entry.status = entry.postOutcome; save(state);
      });
      const entry = state.exports[version];
      if (!entry.postSettledAt) { entry.postSettledAt = new Date().toISOString(); entry.postOutcome = "unknown"; save(state); }
      return;
    }
    // This acceptance has no other model entry point. Commands/bindings/caption
    // writes are domain changes; reject newly introduced paid methods by default.
    if (path.startsWith("/api/v1/runtime/") && !/\/runs\/[^/]+\/inputs$/.test(path)) return route.abort("blockedbyclient");
    return route.continue();
  });
  async function forward(route: Route, received: (response: Awaited<ReturnType<Route["fetch"]>>) => Promise<void>) {
    try { const response = await route.fetch({ timeout: 60_000, maxRetries: 0, maxRedirects: 0 }); await received(response); await route.fulfill({ response }); }
    catch { save(state); await route.abort("failed").catch(() => undefined); }
  }
}

async function signIn(page: Page) {
  await page.goto("/"); await expect(page.locator(".auth-card, .dashboard, article.free-node").first()).toBeVisible();
  if (await page.locator(".auth-card").count()) {
    let identity: { name: string; password: string };
    if (existsSync(identityFile)) identity = JSON.parse(readFileSync(identityFile, "utf8"));
    else {
      if (!await page.getByLabel("再输一次密码").count()) throw new Error("Live account already exists. Point ORAFO_CONTINUITY_LIVE_IDENTITY_FILE to its private fixture identity; do not print credentials.");
      identity = { name: "连续性复验工作室", password: `creation-live-${randomBytes(24).toString("base64url")}` }; atomicJSON(identityFile, identity);
    }
    await page.getByLabel("名称", { exact: true }).fill(identity.name); await page.getByLabel("密码", { exact: true }).fill(identity.password);
    if (await page.getByLabel("再输一次密码").count()) { await page.getByLabel("再输一次密码").fill(identity.password); await page.getByRole("button", { name: "创建并进入", exact: true }).click(); }
    else await page.getByRole("button", { name: "登录", exact: true }).click();
  }
  await expect(page.getByLabel("你的创作想法")).toBeVisible(); await saveBrowser(page);
}
async function explicitlyRebuildPreDispatchPlan(page:Page,state:Checkpoint){
  if(!allowPreDispatchRebuild||state.preDispatchRebuild?.newRunId)return;
  if(state.preDispatchRebuild?.intentAt)throw new Error("Pre-dispatch rebuild intent has no observed identity; preserve its journal and do not repeat POST.");
  const entries=Object.values(state.runs).filter(run=>run.modality === "text");
  if(entries.length!==3)throw new Error("This recorded pre-dispatch correction requires the three retained original identities.");
  const entry=entries.at(-1)!,run=await json<Run & {revision:number}>(page,`/runtime/runs/${entry.id}`);
  const attempts=await json<{attempts:unknown[]}>(page,`/runtime/runs/${entry.id}/attempts`);
  const again=await json<Run & {revision:number}>(page,`/runtime/runs/${entry.id}`);
  if(run.id!==entry.id||run.state!=="failed"||run.step!==0||run.modality!=="text"||run.goal!==entry.body.goal||run.scope.projectId!==state.projectId||run.scope.branchId!==state.branchId||!run.reason?.startsWith("MEMORY_NEW_RUN_REQUIRED:")||!run.reason.includes("MEMORY_INPUT_INVALID:")||run.result?.providerRequestId||run.result?.text||run.result?.artifactRefs?.length||run.result?.inputTokens||run.result?.outputTokens||!Array.isArray(attempts.attempts)||attempts.attempts.length||again.revision!==run.revision||again.state!==run.state||again.goal!==run.goal||again.reason!==run.reason||again.step!==0)throw new Error("Original terminal pre-dispatch proof is incomplete; no replacement may be sent.");
  entry.state=run.state;entry.reason=run.reason;
  state.preDispatchRebuild={originalRunId:run.id,goalSHA256:hash(run.goal),checkedAt:new Date().toISOString()};save(state);
  report("verified-pre-dispatch-rebuild.json",{...state.preDispatchRebuild,run,attempts,again,originalGoalPreserved:true,additionalTextCandidate:1,providerCallsBefore:2,mediaCalls:0});
  const dialog=await openProduction(page);const button=dialog.getByRole("button",{name:"核对未派发的文字方案",exact:true});await expect(button).toBeVisible();await button.click();
  const confirm=dialog.getByRole("region",{name:"确认重建未派发方案"});await expect(confirm).toContainText("调用模型之前失败");
  state.preDispatchRebuild.intentAt=new Date().toISOString();save(state);await saveBrowser(page);
  await confirm.getByRole("button",{name:"确认重建1份文字方案",exact:true}).click();
  await expect.poll(()=>state.preDispatchRebuild?.newRunId,{timeout:120000}).toBeTruthy();await saveBrowser(page);
}
async function explicitlyRepairInvalidPlan(page: Page,state:Checkpoint){
  if(!allowInvalidPlanRepair)return;
  if(state.planRepair?.intentAt && !state.planRepair.newRunId)throw new Error("Repair intent exists without observed Run identity; inspect original journal before any further request.");
  const entries=Object.values(state.runs).filter(run=>run.modality === "text");
  if(!entries.length || entries.length>5)throw new Error("Repair requires a bounded retained sequence of text outputs.");
  const entry=entries.at(-1)!,run=await json<Run>(page,`/runtime/runs/${entry.id}`);
  if(run.state!=="succeeded"||run.id!==entry.id||run.goal!==entry.body.goal||run.scope.projectId!==state.projectId||run.scope.branchId!==state.branchId||typeof run.result?.text!=="string"||!run.result.text.trim()||run.result.artifactRefs?.length)throw new Error("Original text output is not a scope-verified completed result without media.");
  entry.state=run.state;entry.reason=run.reason;save(state);
  let invalid=false;try{const p=parseFilmPlan(run.result.text,{count:6,seconds:5},undefined,filmPlanRequirements(idea));invalid=p.schemaVersion!==2;}catch{invalid=true;}
  if(!invalid)return;
  if(entries.length>=5)throw new Error("Five text identities exhausted; retain every invalid output and inspect validation feedback before any new budget.");
  if(state.planRepair?.newRunId){state.priorPlanRepairs??=[];state.priorPlanRepairs.push({...state.planRepair});}
  state.planRepair={originalRunId:run.id,resultSHA256:hash(run.result.text),checkedAt:new Date().toISOString()};save(state);
  report(`invalid-original-plan-review-${run.id}.json`,{...state.planRepair,original:run,diagnostics:filmPlanDiagnostics(run.result.text,{count:6,seconds:5},filmPlanRequirements(idea)),automaticMediaCalls:0});
  const dialog=await openProduction(page);await expect(dialog.getByRole("button",{name:"生成缺少的人物与场景",exact:true})).toBeDisabled();const repair=dialog.getByRole("button",{name:"核对并修复文字方案",exact:true});await expect(repair).toBeVisible();await repair.click();
  const confirm=dialog.getByRole("region",{name:"确认修复文字方案"});await expect(confirm).toContainText("1份修复候选");
  state.planRepair.intentAt=new Date().toISOString();save(state);await saveBrowser(page);
  await confirm.getByRole("button",{name:"确认生成1份修复方案",exact:true}).click();
  await expect.poll(()=>state.planRepair?.newRunId,{timeout:120000}).toBeTruthy();await saveBrowser(page);
}
async function explicitlyReplaceConfirmedPlan(page: Page, state: Checkpoint) {
  if (state.planReplacement?.newRunId) return; // Recovery always reads that ID.
  if (state.planReplacement?.intentAt) throw new Error("Original new-plan confirmation was interrupted before its Run ID was observed; inspect the stored journal, do not repeat the action.");
  if (!allowConfirmedPlanReplacement) return;
  const rows = Object.values(state.runs).filter(run => run.modality === "text");
  if (rows.length !== 1) throw new Error("Explicit new plan requires exactly the one retained failed original text Run.");
  const entry = rows[0], original = await json<Run>(page, `/runtime/runs/${entry.id}`), result = original.result;
  if (original.id !== entry.id || original.goal !== entry.body.goal || original.modality !== "text" || original.scope.projectId !== state.projectId || original.scope.branchId !== state.branchId || original.state !== "failed" || !original.reason?.startsWith("OUTPUT_INCOMPLETE:") || result?.outcome !== "confirmed_incomplete" || result.finishReason !== "length" || !result.providerRequestId || result.text?.trim() || result.artifactRefs?.length) throw new Error("The old plan is not a verified incomplete failure; no new plan was sent.");
  const attempts = await json<{ attempts: { runId: string; operationId: string; step: number; status: string; error?: { code?: string; certainty?: string }; result?: { providerRequestId?: string; outcome?: string; finishReason?: string } }[] }>(page, `/runtime/runs/${entry.id}/attempts`);
  const latest = attempts.attempts?.filter(attempt => attempt.step === original.step);
  if (latest?.length !== 1 || latest[0].runId !== entry.id || latest[0].operationId !== `${entry.id}-step-${String(original.step).padStart(4, "0")}` || latest[0].status !== "failed" || latest[0].error?.code !== "OUTPUT_INCOMPLETE" || latest[0].error.certainty !== "confirmed_failed" || latest[0].result?.providerRequestId !== result.providerRequestId || latest[0].result.outcome !== "confirmed_incomplete" || latest[0].result.finishReason !== "length") throw new Error("The original attempt certainty/receipt does not authorize a new plan.");
  entry.state = original.state; entry.reason = original.reason;
  state.planReplacement = { failedRunId: entry.id, providerRequestId: result.providerRequestId, checkedAt: new Date().toISOString(), code: "OUTPUT_INCOMPLETE", certainty: "confirmed_failed" }; state.currentPhase = "plan"; save(state);
  report("confirmed-failed-original-plan.json", { runId: entry.id, providerRequestId: result.providerRequestId, state: original.state, outcome: result.outcome, finishReason: result.finishReason, inputTokens: result.inputTokens, outputTokens: result.outputTokens, certainty: "confirmed_failed", explicitNewCandidateBudget: { maxSteps: 1, maxOutputTokens: 16384, text: { thinking: "disabled" } } });
  const dialog = await openProduction(page), recover = dialog.getByRole("button", { name: "核对原文字方案", exact: true }); await expect(recover).toBeVisible(); await recover.click();
  const propose = dialog.getByRole("button", { name: "重新生成截断的文字方案", exact: true }); await expect(propose).toBeVisible(); await expect(propose).toBeEnabled(); await propose.click();
  const confirmation = dialog.getByRole("region", { name: "确认重新生成文字方案", exact: true }); await expect(confirmation).toContainText("1份"); await expect(confirmation).toContainText("16384");
  state.planReplacement.intentAt = new Date().toISOString(); save(state); await saveBrowser(page);
  await confirmation.getByRole("button", { name: "确认生成1份新文字方案", exact: true }).click();
  await expect.poll(() => !!state.planReplacement?.newRunId, { timeout: 120_000 }).toBe(true);
}
async function reconcile(page: Page, state: Checkpoint) {
  const deadline = Date.now() + 1_800_000;
  for (;;) {
    let pending = false;
    const retrievals: Entry[] = [];
    for (const entry of Object.values(state.runs)) {
      if (partialUnknowns(state)?.some(original => original.runId === entry.id) && checkedContinuationUnknowns.has(entry.id)) continue;
      if (entry.state === "rejected") throw new Error(`Original Run ${entry.id} was rejected. Inspect it; no replacement generation is automatic.`);
      let observed: Run | undefined;
      await expect.poll(async () => {
        const response = await page.request.get(`/api/v1/runtime/runs/${entry.id}`, { maxRetries: 0 });
        if (response.status() === 404 && entry.httpStatus === 202 && ["queued", "accepted", "running", "unknown"].includes(entry.state)) return false;
        if (!response.ok()) throw new Error(`Original Run ${entry.id} read HTTP ${response.status()}; no generation was retried.`);
        observed = await response.json(); return true;
      }, { timeout: 60_000, intervals: [250, 500, 1000] }).toBe(true);
      const original = observed!;
      if (original.id !== entry.id || original.modality !== entry.modality || original.goal !== entry.body.goal || original.scope.projectId !== entry.projectId || original.scope.branchId !== entry.branchId || entry.targetId && !original.scope.objectIds?.includes(entry.targetId)) throw new Error(`Original Run scope/input mismatch ${entry.id}.`);
      entry.state = original.state; entry.reason = original.reason; entry.artifactRefs = original.result?.artifactRefs; entry.frozenInputs = original.referenceInputs; save(state);
      await persistRuntimeReceipts(page, entry, original);
      if (entry.id === state.planReplacement?.failedRunId && state.planReplacement.newRunId && state.runs[state.planReplacement.newRunId] && original.state === "failed" && original.result?.providerRequestId === state.planReplacement.providerRequestId && original.result.outcome === "confirmed_incomplete" && original.result.finishReason === "length") continue;
      if (entry.id === state.preDispatchRebuild?.originalRunId && state.preDispatchRebuild.newRunId && state.runs[state.preDispatchRebuild.newRunId] && original.state === "failed" && original.step === 0 && original.reason?.startsWith("MEMORY_NEW_RUN_REQUIRED:") && original.reason.includes("MEMORY_INPUT_INVALID:") && hash(original.goal) === state.preDispatchRebuild.goalSHA256) continue;
      if (allowReadyShotVideo && entry.id === state.readyVideoPreparation?.s5RepairRunId && ["failed", "cancelled", "rejected"].includes(original.state)) continue;
      if (["failed", "cancelled", "interrupted"].includes(original.state)) throw new Error(`Original Run ${entry.id} ended ${original.state}; preserve successful materials and inspect before authorizing any new candidate.`);
      if (original.state === "waiting_external") throw new Error(`UNKNOWN original Run ${entry.id}; only GET reconciliation was performed. No replacement was sent.`);
      if (["waiting_approval", "paused"].includes(original.state)) throw new Error(`Original Run ${entry.id} needs explicit attention (${original.state}); no generation was repeated.`);
      if (original.state === "waiting_input") {
        if (!original.reason?.startsWith("PROVIDER_RETRIEVAL_PENDING:") || !["video", "speech"].includes(entry.modality)) throw new Error(`Original Run ${entry.id} needs input outside accepted-ticket retrieval; no automatic action.`);
        if (!entry.retrieval) retrievals.push(entry);
        else {
          if (!entry.retrieval.messageId) throw new Error(`Original retrieval intent ${entry.id} was interrupted before its input identity was observed. Inspect it; do not resend.`);
          const originalInputs = await json<{ inputs: { messageId: string; runId: string; kind: string; expectedPlanRevision: number; receipt: string }[] }>(page, `/runtime/runs/${entry.id}/inputs`);
          const receipt = originalInputs.inputs?.find(input => input.messageId === entry.retrieval!.messageId);
          if (!receipt) throw new Error(`UNKNOWN original retrieval input for ${entry.id}; only the original input list was read. No repeat resume was posted.`);
          if (receipt.runId !== entry.id || receipt.kind !== "resume" || receipt.expectedPlanRevision !== entry.retrieval.expectedPlanRevision) throw new Error(`Original retrieval input scope mismatch ${entry.id}.`);
          entry.retrieval.receipt = receipt.receipt; save(state);
          if (receipt.receipt !== "received") throw new Error(`Original retrieval input ${entry.retrieval.messageId} is ${receipt.receipt}, but Run still needs input. Inspect its retained ticket before another explicit retrieval action.`);
        }
      }
      if (original.state !== "succeeded") pending = true;
    }
    // This is the product's explicit retrieve-original-result action. Its helper
    // checks attempts/provider job/step, persists one resume input ID, and never
    // POSTs a replacement Run. Each Run receives at most one such action here.
    for (const modality of ["video", "speech"]) {
      const group = retrievals.filter(entry => entry.modality === modality); if (!group.length) continue;
      const timeline = page.getByRole("region", { name: "时间线", exact: true });
      if (await timeline.count()) await timeline.getByRole("button", { name: "关闭", exact: true }).click();
      const dialog = await openProduction(page); await stage(dialog, modality === "video" ? "视频片段" : "逐句配音");
      for (const entry of group) await expect(dialog.locator(`[data-film-item="${entry.targetId}"]`).getByText("结果待核对", { exact: true })).toBeVisible();
      for (const entry of group) entry.retrieval = { intentAt: new Date().toISOString() }; save(state); await saveBrowser(page);
      const button = dialog.getByRole("button", { name: "继续取回原结果", exact: true }); await expect(button).toBeVisible(); await expect(button).toBeEnabled(); await button.click();
      await expect.poll(() => group.every(entry => !!entry.retrieval?.messageId), { timeout: 60_000 }).toBe(true);
      await saveBrowser(page);
    }
    if (!pending) return;
    if (Date.now() > deadline) throw new Error("Original Runs remain active; checkpoint retained. Rerun reads the same IDs only.");
    await page.waitForTimeout(5000);
  }
}
async function openProduction(page: Page) {
  const open = page.getByRole("dialog", { name: "短剧制作", exact: true });
  if (!await open.count()) await page.getByRole("button", { name: "制作短剧", exact: true }).click();
  await expect(open).toBeVisible(); return open;
}
async function stage(dialog: Locator, name: string) { await dialog.getByRole("button", { name: new RegExp(`^${name} `) }).click(); }
function candidateFor(value: Snapshot, id: string, mime: string) {
  return value.takes.filter(take => take.entityId === id && take.status !== "rejected" && value.assets.some(asset => asset.id === take.assetId && asset.mimeType?.startsWith(mime))).sort((a, b) => b.createdAt.localeCompare(a.createdAt));
}
function isAdopted(value: Snapshot, id: string, phase: Phase) {
  const takes = candidateFor(value, id, phase === "video" ? "video/" : phase === "speech" ? "audio/" : "image/");
  if (phase === "reference" || phase === "keyframe") {
    const item = filmProductionItems(snapshotToProject(value).project, value, []).find(item => item.kind === phase && item.id === id);
    return !!item?.adoptedTakeId && item.imageReview === "approved" && !item.generationBlocked;
  }
  if (phase !== "speech") return takes.some(take => take.selected);
  const audio = new Set(value.tracks?.filter(track => track.kind === "audio").map(track => track.id));
  return value.clips?.some(clip => clip.entityId === id && audio.has(clip.trackId ?? "") && takes.some(take => take.id === clip.takeId)) ?? false;
}
function imageDecisions(state: Checkpoint, phase: "reference" | "keyframe"): ImageReviewDocument {
  const file = phase === "reference" ? process.env.ORAFO_CONTINUITY_REFERENCE_REVIEW_FILE : process.env.ORAFO_CONTINUITY_KEYFRAME_REVIEW_FILE;
  const filename = file ? resolve(file) : resolve(directory, `${phase}-image-decisions.json`);
  return parseImageReviewDocument(existsSync(filename) ? JSON.parse(readFileSync(filename, "utf8")) : { schemaVersion: 1, projectId: state.projectId, branchId: state.branchId, decisions: [] }, state.projectId!, state.branchId!);
}
async function applyImageDecisions(page: Page, state: Checkpoint, phase: "reference" | "keyframe", dialog: Locator, onlyIds?: string[]) {
  const document = imageDecisions(state, phase);
  for (const declared of document.decisions) {
    if (onlyIds && !onlyIds.includes(declared.entityId)) continue;
    const value = await snapshot(page, state), take = value.takes.find(take => take.id === declared.takeId);
    if (!take) throw new Error("Reviewed image no longer belongs to the retained project; no replacement is inferred.");
    const decision = decisionForImage(document, value, take)!;
    if (decision.decision === "approved" && !filmImageSourceFresh(value, take)) throw new Error("The visually approved file has stale canonical inputs; review cannot authorize its use.");
    const stored = storedImageDecision(value, take);
    if (stored?.decision === decision.decision && stored.issues.join("\n") === decision.issues.join("\n") && !(decision.decision === "rejected" && take.selected)) continue;
    const candidate = dialog.locator(`[data-film-take="${take.id}"]`); await expect(candidate).toBeVisible();
    await candidate.getByRole("button", { name: decision.decision === "approved" ? "通过画面审阅" : "退回修复", exact: true }).click();
    const confirm = page.getByRole("region", { name: "确认画面审阅", exact: true }); await expect(confirm).toBeVisible();
    if (decision.decision === "approved") {
      for (const label of ["外观与已保存设计一致", "构图、方位和物件状态正确", "没有多余角色、文字或提前完成的动作"]) await confirm.getByRole("checkbox", { name: label, exact: true }).check();
    } else await confirm.getByRole("textbox", { name: "画面问题", exact: true }).fill(decision.issues.join("\n"));
    await confirm.getByRole("button", { name: decision.decision === "approved" ? "确认通过画面审阅" : "确认退回修复", exact: true }).click();
    await expect.poll(async () => {
      const saved = await snapshot(page, state), actual = saved.takes.find(take => take.id === decision.takeId);
      const review = actual && storedImageDecision(saved, actual);
      return review?.decision === decision.decision && review.issues.join("\n") === decision.issues.join("\n") && (decision.decision !== "rejected" || actual?.selected === false);
    }, { timeout: 30_000, intervals: [500, 1000] }).toBe(true);
    await expect(confirm).not.toBeVisible(); await saveBrowser(page);
  }
}
async function preserveImageReviewRequest(page: Page, state: Checkpoint, phase: "reference" | "keyframe", ids: string[], partial = false, prefixOverride?: string) {
  const value = await snapshot(page, state), files = [];
  const mediaDir = resolve(directory, `${phase}-review-media`); mkdirSync(mediaDir, { recursive: true });
  for (const id of ids) {
    const take = candidateFor(value, id, "image/")[0], asset = value.assets.find(asset => asset.id === take?.assetId) as Snapshot["assets"][number] & { sha256?: string; size?: number } | undefined;
    if (!take || !asset) throw new Error("An original image result has no readable candidate; no regeneration is inferred.");
    const suffix = asset.mimeType === "image/png" ? "png" : asset.mimeType === "image/jpeg" ? "jpg" : "webp", filename = resolve(mediaDir, `${asset.id}.${suffix}`);
    if (!existsSync(filename)) {
      const response = await page.request.get(`/api/v1/assets/${asset.id}/file`, { maxRetries: 0, maxRedirects: 0, timeout: 180_000 });
      if (!response.ok() || !response.headers()["content-type"]?.startsWith(asset.mimeType ?? "image/")) throw new Error("Original candidate bytes cannot be read; retain its Run identity.");
      const bytes = await response.body(), fd = openSync(filename, "w", 0o600); try { writeFileSync(fd, bytes); fsyncSync(fd); } finally { closeSync(fd); }
    }
    const bytes = await readFile(filename);
    if (!asset.sha256 || hash(bytes) !== asset.sha256 || asset.size && bytes.length !== asset.size) throw new Error("Candidate image checksum/size differs from the server receipt.");
    files.push({ entityId: id, title: value.entities.find(entity => entity.id === id)?.title, takeId: take.id, assetId: asset.id, sha256: asset.sha256, sourceDigest: take.provenance?.filmStageSourceDigest, projectionVersion: take.provenance?.filmProjectionVersion ?? 1, selected: take.selected, review: storedImageDecision(value, take), file: filename, size: bytes.length });
  }
  const prefix = prefixOverride ?? (partial ? "untouched-keyframe" : phase);
  const request = { schemaVersion: 1, status: "awaiting-task-owner-image-review", projectId: state.projectId, branchId: state.branchId, phase, completed: false, partial, ...(partial ? { retainedUnresolved: partialUnknowns(state) } : {}), candidates: files, counts: Object.fromEntries(Object.keys(limits).map(modality => [modality, Object.values(state.runs).filter(run => run.modality === modality).length])), decisionFile: `${phase}-image-decisions.json`, note: "No candidate is automatically visually approved. Task owner must view these exact bytes, write bound decisions, and rerun the same project. Original model Runs and failed images remain retained." };
  report(`${prefix}-image-review-request-${hash(JSON.stringify(files)).slice(0, 12)}.json`, request); report(`${prefix}-image-review-request.json`, request);
  report(`snapshot-${prefix}-image-review-${hash(JSON.stringify(files)).slice(0, 12)}.json`, value); await saveBrowser(page);
}
async function prepareReferenceRepair(page: Page, state: Checkpoint, ids: string[]) {
  if (!allowReferenceRepair) return;
  const value = await snapshot(page, state), project = snapshotToProject(value).project;
  if (ids.length !== 4) throw new Error("This authorized repair batch is exactly the original four reference objects.");
  if (state.referenceRepair) return;
  const items: Record<string, ReferenceRepairItem> = {};
  for (const id of ids) {
    const take = candidateFor(value, id, "image/")[0];
    const original = Object.values(state.runs).filter(run => run.phase === "reference" && run.targetId === id);
    if (!take || original.length !== 1 || original[0].state !== "succeeded" || take.provenance?.runId !== original[0].id || (take.provenance.filmProjectionVersion ?? 1) !== 1 || storedImageDecision(value, take)?.decision !== "rejected" || take.selected) throw new Error("Reference repair requires each original successful v1 candidate to be explicitly rejected and cleared through the real UI.");
    const asset = value.assets.find(asset => asset.id === take.assetId) as Snapshot["assets"][number] & { sha256?: string };
    const current = compileFilmImagePrompt(project, id), goal = current && requireFilmCompiledPrompt(current);
    if (!goal || !asset.sha256 || take.provenance.sha256 !== asset.sha256 || typeof take.provenance.filmStageSourceDigest !== "string" || goal === take.provenance.requestGoal || goal === original[0].body.goal) throw new Error("A repair must freeze the current v2 canonical source rather than resend the old image Goal.");
    items[id] = { originalRunId: original[0].id, takeId: take.id, assetId: take.assetId, sha256: asset.sha256, sourceDigest: take.provenance.filmStageSourceDigest, originalProjectionVersion: 1, newGoalSHA256: hash(goal) };
  }
  state.referenceRepair = { schemaVersion: 1, intentAt: new Date().toISOString(), items }; state.phases.reference = false; save(state); await saveBrowser(page);
  report("reference-repair-intent.json", { ...state.referenceRepair, imageLimit: limits.image, maximumNewReferenceCandidates: 4, mode: "one explicitly authorized new v2 generation for each rejected v1 reference; not a masked edit or an unbounded retry" });
}
async function prepareReferenceChannelRepair(page: Page, state: Checkpoint, ids: string[]) {
  if (!allowSeedreamReferenceRepair || state.referenceChannelRepair) return;
  const value = await snapshot(page, state), project = snapshotToProject(value).project;
  if (ids.length !== 4 || Object.values(state.runs).filter(run => run.modality === "image").length !== 8) throw new Error("The Seedream repair authorization covers exactly three rejected v2 references after eight retained image requests.");
  const approved = ids.map(id => value.takes.find(take => take.entityId === id && take.selected)).filter((take): take is Snapshot["takes"][number] => !!take && filmImageReviewFor(value, take, filmImageSourceFresh(value, take)).imageReview === "approved");
  if (approved.length !== 1 || typeof approved[0].provenance?.sha256 !== "string") throw new Error("The already approved reference must remain adopted and fresh; no replacement is authorized for it.");
  const items: Record<string, ReferenceChannelRepairItem> = {};
  for (const id of ids.filter(id => id !== approved[0].entityId)) {
    const take = candidateFor(value, id, "image/")[0], record = take && storedImageDecision(value, take);
    const original = Object.values(state.runs).filter(run => run.phase === "reference" && run.targetId === id);
    const asset = take && value.assets.find(asset => asset.id === take.assetId) as Snapshot["assets"][number] & { sha256?: string } | undefined;
    const current = compileFilmImagePrompt(project, id), goal = current && requireFilmCompiledPrompt(current);
    if (!take || take.selected || take.provenance?.filmProjectionVersion !== 2 || record?.decision !== "rejected" || !record.issues.length || original.length !== 2 || !goal || !asset?.sha256 || typeof take.provenance.filmStageSourceDigest !== "string") throw new Error("Each new Seedream request requires the exact v2 image to be explicitly rejected and cleared through the real UI.");
    const item: ReferenceChannelRepairItem = { originalRunId: original.at(-1)!.id, takeId: take.id, assetId: take.assetId, sha256: asset.sha256, sourceDigest: take.provenance.filmStageSourceDigest, originalProjectionVersion: 2, imageCapabilityId: "image.multireference", newGoalSHA256: hash(goal), issues: [...record.issues] };
    if (!admitsReferenceChannelRepair(item, id, item.newGoalSHA256, "image.multireference", Object.values(state.runs), value)) throw new Error("Reference channel repair identity or certainty failed admission; no new request may be sent.");
    items[id] = item;
  }
  if (Object.keys(items).length !== 3) throw new Error("Only three rejected references may receive a new model candidate.");
  state.referenceChannelRepair = { schemaVersion: 1, intentAt: new Date().toISOString(), retainedApproved: { entityId: approved[0].entityId, takeId: approved[0].id, sha256: approved[0].provenance!.sha256 as string }, items };
  state.phases.reference = false; save(state); await saveBrowser(page);
  report("reference-seedream-repair-intent.json", { ...state.referenceChannelRepair, imageLimit: limits.image, maximumNewReferenceCandidates: 3, mode: "explicit new Seedream text-to-image candidates; rejected originals retained, approved reference reused; no automatic fallback or masked editing" });
}
async function prepareReferenceControlRepair(page: Page, state: Checkpoint, ids: string[]) {
  if (!allowControlSceneRepair || state.referenceControlRepair) return;
  const value = await snapshot(page, state), project = snapshotToProject(value).project;
  if (ids.length !== 4 || Object.values(state.runs).filter(run => run.modality === "image").length !== 11) throw new Error("The control-topology repair covers exactly one scene after eleven retained image requests.");
  const approved = ids.map(id => value.takes.find(take => take.entityId === id && take.selected)).filter((take): take is Snapshot["takes"][number] => !!take && filmImageReviewFor(value, take, filmImageSourceFresh(value, take)).imageReview === "approved");
  const retainedApproved = approved.map(take => ({ entityId: take.entityId, takeId: take.id, assetId: take.assetId, sha256: String(take.provenance?.sha256 ?? ""), sourceDigest: String(take.provenance?.filmStageSourceDigest ?? "") }));
  if (!retainedApprovedImagesMatch(value, retainedApproved)) throw new Error("The other three approved image references must remain adopted and fresh before the one-scene repair.");
  const rejected = ids.filter(id => !approved.some(take => take.entityId === id));
  if (rejected.length !== 1 || value.entities.find(entity => entity.id === rejected[0])?.type !== "location") throw new Error("Only one rejected scene reference may be repaired for the new control relation.");
  const id = rejected[0], take = candidateFor(value, id, "image/")[0], record = take && storedImageDecision(value, take), current = compileFilmImagePrompt(project, id), goal = current && requireFilmCompiledPrompt(current);
  const original = Object.values(state.runs).filter(run => run.phase === "reference" && run.targetId === id);
  const previousSource = filmImageSemanticSource(take?.provenance?.filmStageSource), newSceneSourceSHA256 = currentImageSourceSHA256(value, id);
  const asset = take && value.assets.find(asset => asset.id === take.assetId) as Snapshot["assets"][number] & { sha256?: string } | undefined;
  if (!take || !record || record.decision !== "rejected" || !record.issues.length || take.selected || !goal || !previousSource || hash(previousSource) === newSceneSourceSHA256 || goal === take.provenance?.requestGoal || !asset?.sha256 || typeof take.provenance?.filmStageSourceDigest !== "string") throw new Error("A new scene request requires a real rejected prior image and a changed, explicit saved control topology, not a blind resampling.");
  const item: ReferenceControlRepairItem = { originalRunId: original.at(-1)?.id ?? "", takeId: take.id, assetId: take.assetId, sha256: asset.sha256, sourceDigest: take.provenance.filmStageSourceDigest, originalProjectionVersion: 2, imageCapabilityId: "image.multireference", newGoalSHA256: hash(goal), newSceneSourceSHA256, issues: [...record.issues] };
  if (!admitsReferenceControlRepair(item, id, item.newGoalSHA256, newSceneSourceSHA256, "image.multireference", Object.values(state.runs), value)) throw new Error("The one-scene control repair does not meet its original identity and source constraints.");
  state.referenceControlRepair = { schemaVersion: 1, intentAt: new Date().toISOString(), retainedApproved, items: { [id]: item } }; state.phases.reference = false; save(state); await saveBrowser(page);
  report("reference-control-repair-intent.json", { ...state.referenceControlRepair, maximumNewReferenceCandidates: 1, imageLimit: limits.image, mode: "one explicit new scene image after saved controller topology and actual visual refusal; other three references retained" });
}
async function prepareReferenceStagingRepair(page: Page, state: Checkpoint, ids: string[]) {
  if (!allowSceneStagingRepair || state.referenceStagingRepair) return;
  const value = await snapshot(page, state), project = snapshotToProject(value).project;
  if (ids.length !== 4 || Object.values(state.runs).filter(run => run.modality === "image").length !== 12) throw new Error("The explicit scene-staging revision covers one scene after twelve retained image requests.");
  const approved = ids.map(id => value.takes.find(take => take.entityId === id && take.selected)).filter((take): take is Snapshot["takes"][number] => !!take && filmImageReviewFor(value, take, filmImageSourceFresh(value, take)).imageReview === "approved");
  const retainedApproved = approved.map(take => ({ entityId: take.entityId, takeId: take.id, assetId: take.assetId, sha256: String(take.provenance?.sha256 ?? ""), sourceDigest: String(take.provenance?.filmStageSourceDigest ?? "") }));
  if (!retainedApprovedImagesMatch(value, retainedApproved)) throw new Error("The other three approved references must remain adopted and fresh before the staging revision.");
  const rejected = ids.filter(id => !approved.some(take => take.entityId === id));
  if (rejected.length !== 1 || value.entities.find(entity => entity.id === rejected[0])?.type !== "location") throw new Error("Only one formally rejected scene may receive the explicit staging candidate.");
  const id = rejected[0], take = candidateFor(value, id, "image/")[0], record = take && storedImageDecision(value, take), compiled = compileFilmImagePrompt(project, id), goal = compiled && requireFilmCompiledPrompt(compiled);
  const original = Object.values(state.runs).filter(run => run.phase === "reference" && run.targetId === id);
  const previousSource = filmImageSemanticSource(take?.provenance?.filmStageSource), newSceneSourceSHA256 = currentImageSourceSHA256(value, id);
  const asset = take && value.assets.find(asset => asset.id === take.assetId) as Snapshot["assets"][number] & { sha256?: string } | undefined;
  const lastShot = shots(value).at(-1), shot = lastShot && currentShotSourceAndGoal(value, lastShot.id);
  if (!take || !record || record.decision !== "rejected" || !record.issues.length || take.selected || !goal || !previousSource || hash(previousSource) === newSceneSourceSHA256 || goal === take.provenance?.requestGoal || !asset?.sha256 || typeof take.provenance?.filmStageSourceDigest !== "string" || !shot) throw new Error("The prior inside-scene must remain rejected; the new saved scene and final-shot staging must be frozen before another candidate.");
  const item: ReferenceStagingRepairItem = { originalRunId: original.at(-1)?.id ?? "", takeId: take.id, assetId: take.assetId, sha256: asset.sha256, sourceDigest: take.provenance.filmStageSourceDigest, originalProjectionVersion: 2, imageCapabilityId: "image.multireference", newGoalSHA256: hash(goal), newSceneSourceSHA256, shotId: shot.id, newShotGoalSHA256: shot.goalSHA256, newShotSourceSHA256: shot.sourceSHA256, issues: [...record.issues] };
  if (!admitsReferenceStagingRepair(item, id, item.newGoalSHA256, newSceneSourceSHA256, shot, "image.multireference", Object.values(state.runs), value)) throw new Error("The explicit scene-staging revision failed original identity, saved source or final-shot admission.");
  state.referenceStagingRepair = { schemaVersion: 1, intentAt: new Date().toISOString(), retainedApproved, items: { [id]: item } }; state.phases.reference = false; save(state); await saveBrowser(page);
  report("reference-staging-repair-intent.json", { ...state.referenceStagingRepair, maximumNewReferenceCandidates: 1, imageLimit: limits.image, mode: "one explicit new scene after saved preproduction staging and final-shot camera/actor changes; prior inside scene remains rejected; three other references retained" });
}
async function adoptApprovedImages(page: Page, state: Checkpoint, phase: "reference" | "keyframe", dialog: Locator, ids: string[]) {
  const value = await snapshot(page, state), approved: { entityId: string; takeId: string }[] = [];
  for (const id of ids) {
    if (isAdopted(value, id, phase)) continue;
    const candidate = candidateFor(value, id, "image/")[0];
    if (!candidate || filmImageReviewFor(value, candidate, filmImageSourceFresh(value, candidate)).imageReview !== "approved") continue;
    await dialog.locator(`[data-film-item="${id}"]`).getByRole("radio", { name: new RegExp(`${candidate.id}$`) }).check();
    approved.push({ entityId: id, takeId: candidate.id }); state.selected[`${phase}:${id}`] = candidate.id;
  }
  if (approved.length) {
    save(state); await dialog.getByRole("button", { name: "采用所选候选", exact: true }).click();
    await expect.poll(async () => { const saved = await snapshot(page, state); return approved.every(({ entityId, takeId }) => saved.takes.some(take => take.id === takeId && take.selected) && isAdopted(saved, entityId, phase)); }, { timeout: 30_000, intervals: [500, 1000] }).toBe(true);
  }
}
async function continueReadyShotVideo(page: Page, state: Checkpoint) {
  if (!allowReadyShotVideo || !state.projectId || !state.branchId || state.completed || stopAfter && stopAfter !== "video") throw new Error("Ready-shot continuation requires the explicit original-project video-only mode.");
  const initial = await snapshot(page, state), frame = readyS6Frame(initial), context = await continuationContext(page, state, initial), repairId = state.rejectedKeyframeRepair?.item.newRunId;
  const originalImages = context.runs.filter(run => run.modality === "image"), repair = context.runs.find(run => run.id === repairId), unknown = context.runs.filter(run => run.state === "waiting_external" || run.state === "unknown");
  if (originalImages.length !== 20 || !repairId || !repair || repair.targetId !== context.orderedShotIds[4] || !["succeeded", "failed", "cancelled", "rejected"].includes(repair.state) || unknown.filter(run => run.modality === "image").length !== 3 || context.runs.some(run => !["succeeded", "failed", "cancelled", "rejected"].includes(run.state) && !state.untouchedKeyframes?.unresolved.some(original => original.runId === run.id) && run.id !== state.readyShotVideo?.intent?.runId)) throw new Error("S6 requires the exact twenty original images, three unresolved slots and a terminal original S5 repair.");
  const originalFrameRunId = state.untouchedKeyframes?.items.find(item => item.targetId === frame.targetId)?.newRunId;
  if (!originalFrameRunId || !context.runs.find(run => run.id === originalFrameRunId && run.state === "succeeded")?.artifactRefs?.includes(`take:${frame.takeId}`)) throw new Error("S6 must use its original visually approved first frame, not another image.");
  const preparation: ReadyVideoPreparation = { schemaVersion: 1, completed: false, projectId: state.projectId, branchId: state.branchId, intentAt: state.readyVideoPreparation?.intentAt ?? new Date().toISOString(), frame, originalImageRuns: originalImages.map(run => ({ runId: run.id, bodySHA256: run.bodyHash, state: run.state })).sort((a, b) => a.runId.localeCompare(b.runId)), unresolved: structuredClone(state.untouchedKeyframes!.unresolved), s5RepairRunId: repairId };
  if (state.readyVideoPreparation && JSON.stringify(preparation) !== JSON.stringify(state.readyVideoPreparation)) throw new Error("The frozen S6 preparation changed; retain the original video identity without regeneration.");
  state.readyVideoPreparation ??= preparation; state.currentPhase = "video"; state.phases.video = false; state.completed = false; save(state); report("partial-s6-video-preparation.json", preparation);
  for (const original of preparation.unresolved) {
    const entry = state.runs[original.runId], received = await json<Run>(page, `/runtime/runs/${original.runId}`);
    if (!sameOriginalImage(entry, received) || received.state !== original.state || received.reason !== original.reason || received.result?.artifactRefs?.length) throw new Error("An original unresolved image changed; stop this S6 exception without replacement.");
    report(`partial-s6-video-originals/${original.runId}.json`, { checkedAt: new Date().toISOString(), requestBodySHA256: original.bodySHA256, run: received, disposition: "original unknown retained and occupying its slot" });
    checkedContinuationUnknowns.add(original.runId); entry.state = received.state; entry.reason = received.reason;
  }
  save(state); await reconcile(page, state);
  const dialog = await openProduction(page); await stage(dialog, "视频片段"); await expect(dialog.locator("[data-film-item]")).toHaveCount(6);
  await dialog.getByRole("button", { name: "刷新原运行", exact: true }).click();
  if (!state.readyShotVideo?.intent) {
    if (context.runs.some(run => run.modality === "video")) throw new Error("An original video already exists; no new video identity may be created.");
    for (const checkbox of await dialog.locator('[data-film-item] input[type="checkbox"]:checked').all()) await checkbox.uncheck();
    await dialog.locator(`[data-film-item="${frame.targetId}"]`).getByRole("checkbox").check();
    await dialog.getByRole("button", { name: "只重做所选1项", exact: true }).click();
    const confirm = dialog.getByRole("region", { name: "确认制作数量" }); await expect(confirm).toContainText("本批制作1段视频"); await expect(confirm.locator(`img[src$="/${frame.assetId}/file"]`)).toHaveCount(1);
    // The real product creates/validates the fixed binding inside this action.
    // Its subsequent model POST is intercepted: GET the actual server review,
    // freeze it, fsync full body, read it back, consume one local permit, forward.
    await confirm.getByRole("button", { name: "确认本批制作", exact: true }).click();
    await expect.poll(() => state.readyShotVideo?.intent?.runId, { timeout: 120_000 }).toBeTruthy();
    await expect.poll(() => state.runs[state.readyShotVideo!.intent!.runId]?.postSettledAt, { timeout: 70_000 }).toBeTruthy();
  } else readyS6OriginalGetPath(state.readyShotVideo, state.readyShotVideo.intent.runId);
  await reconcile(page, state); await dialog.getByRole("button", { name: "刷新原运行", exact: true }).click();
  const manifest = state.readyShotVideo!, runId = manifest.intent!.runId, entry = state.runs[runId], value = await snapshot(page, state);
  const fresh = await readyVideoContext(page, state);
  if (!readyS6VideoContextMatches(manifest, fresh) || entry.state !== "succeeded" || fresh.runs.filter(run => run.modality === "video").length !== 1) throw new Error("Only the original S6 video may be reconciled; full video phase remains incomplete.");
  const expectedFrame = [{ bindingId: manifest.source.bindingId, takeId: manifest.source.takeId, assetId: manifest.source.assetId, sha256: manifest.source.sha256 }];
  if (JSON.stringify(entry.frozenInputs?.map(({ bindingId, takeId, assetId, sha256 }) => ({ bindingId, takeId, assetId, sha256 }))) !== JSON.stringify(expectedFrame)) throw new Error("The original S6 video did not freeze the exact approved first-frame bytes.");
  const takeId = entry.artifactRefs?.filter(ref => ref.startsWith("take:")).map(ref => ref.slice(5));
  if (takeId?.length !== 1) throw new Error("The original S6 video lacks one attached candidate.");
  const take = value.takes.find(take => take.id === takeId[0] && take.entityId === frame.targetId), asset = value.assets.find(asset => asset.id === take?.assetId) as Snapshot["assets"][number] & { sha256?: string; size?: number } | undefined;
  if (!take || take.selected || take.provenance?.runId !== runId || !asset?.sha256 || asset.mimeType !== "video/mp4") throw new Error("The S6 video must remain an original unadopted MP4 candidate before motion review.");
  const media = resolve(directory, "partial-s6-video-media"); mkdirSync(media, { recursive: true }); const filename = resolve(media, `${asset.id}.mp4`);
  if (!existsSync(filename)) { const response = await page.request.get(`/api/v1/assets/${asset.id}/file`, { maxRetries: 0, maxRedirects: 0, timeout: 180_000 }); if (!response.ok() || !response.headers()["content-type"]?.startsWith("video/mp4")) throw new Error("Original S6 source cannot be read; no new generation."); const bytes = await response.body(), fd = openSync(filename, "w", 0o600); try { writeFileSync(fd, bytes); fsyncSync(fd); } finally { closeSync(fd); } }
  const bytes = await readFile(filename); if (hash(bytes) !== asset.sha256 || asset.size && bytes.length !== asset.size) throw new Error("Original S6 MP4 differs from its asset receipt.");
  report("partial-s6-video-snapshot.json", value); report("partial-s6-video-manifest.json", manifest);
  report("partial-s6-video-review.json", { schemaVersion: 1, phase: "video", partial: true, completed: false, fullPhasePassed: false, observedAt: new Date().toISOString(), projectId: state.projectId, branchId: state.branchId, candidates: [{ shotId: frame.targetId, takeId: take.id, assetId: asset.id, file: filename, sha256: asset.sha256, size: bytes.length, runId }], frozenInputs: entry.frozenInputs, goalSHA256: manifest.source.goalSHA256, sourceSHA256: manifest.source.sourceSHA256, retainedUnresolved: manifest.unresolved, imageCalls: 20, videoCalls: 1, videoLimit: 7, review: "Task owner must view contact → light-on → hand-release in this exact original source. No automatic motion approval or adoption; five initial videos and three unknown keyframes remain unresolved/unsubmitted." });
  state.phases.video = false; state.completed = false; save(state); await saveBrowser(page);
}
async function repairRejectedKeyframe(page: Page, state: Checkpoint) {
  if (!allowRejectedKeyframeRepair || !state.projectId || !state.branchId || state.completed || stopAfter && stopAfter !== "keyframe") throw new Error("Rejected-keyframe repair requires the explicit original-project keyframe-only mode.");
  let context = await rejectedKeyframeContext(page, state);
  if (!state.rejectedKeyframeRepair) {
    if (context.runs.filter(run => run.modality === "image").length !== 19 || !state.untouchedKeyframes || !state.untouchedKeyframes.items.every(item => item.newRunId && context.runs.find(run => run.id === item.newRunId)?.state === "succeeded")) throw new Error("The retained nineteen-image cohort must finish its original untouched requests before a new rejected candidate.");
    const item = context.sources.find(source => source.targetId === context.orderedShotIds[4])!;
    const manifest: RejectedKeyframeRepair = { schemaVersion: 1, projectId: state.projectId, branchId: state.branchId, intentAt: new Date().toISOString(), completed: false, originalImageRuns: context.runs.filter(run => run.modality === "image").map(run => ({ runId: run.id, bodySHA256: run.bodyHash, state: run.state })).sort((a, b) => a.runId.localeCompare(b.runId)), unresolved: structuredClone(state.untouchedKeyframes.unresolved), original: structuredClone(context.rejected), item: structuredClone(item), retainedSourceSHA256: context.retainedSourceSHA256 };
    if (!rejectedKeyframeContextMatches(manifest, context)) throw new Error("Single-keyframe repair requires exact prior refusal, changed source AND Goal, the same two reviewed references and three unchanged unknowns; zero POST.");
    state.rejectedKeyframeRepair = manifest; save(state); report("rejected-keyframe-repair-intent.json", manifest);
  }
  const manifest = state.rejectedKeyframeRepair;
  if (!rejectedKeyframeContextMatches(manifest, context)) throw new Error("The single-keyframe repair manifest no longer matches; no new identity.");
  for (const original of manifest.unresolved) {
    const entry = state.runs[original.runId], received = await json<Run>(page, `/runtime/runs/${original.runId}`);
    if (!sameOriginalImage(entry, received) || received.state !== original.state || received.reason !== original.reason || received.result?.artifactRefs?.length) throw new Error("An original unknown changed; stop and reconcile without replacement.");
    report(`rejected-keyframe-repair-originals/${original.runId}.json`, { checkedAt: new Date().toISOString(), requestBodySHA256: original.bodySHA256, run: received, disposition: "original unknown retained unchanged" });
    checkedContinuationUnknowns.add(original.runId); entry.state = received.state; entry.reason = received.reason;
  }
  state.currentPhase = "keyframe"; state.phases.keyframe = false; state.completed = false; save(state);
  await reconcile(page, state);
  const dialog = await openProduction(page); await stage(dialog, "逐镜首帧"); await expect(dialog.locator("[data-film-item]")).toHaveCount(6);
  await dialog.getByRole("button", { name: "刷新原运行", exact: true }).click();
  if (!manifest.item.newRunId) {
    context = await rejectedKeyframeContext(page, state);
    if (!rejectedKeyframeContextMatches(manifest, context)) throw new Error("The current refused candidate/source changed before confirmation; no POST.");
    await dialog.getByLabel("图片模型", { exact: true }).selectOption("image.multireference");
    for (const checkbox of await dialog.locator('[data-film-item] input[type="checkbox"]:checked').all()) await checkbox.uncheck();
    await dialog.locator(`[data-film-item="${manifest.item.targetId}"]`).getByRole("checkbox").check();
    await dialog.getByRole("button", { name: "只重做所选1项", exact: true }).click();
    const confirm = dialog.getByRole("region", { name: "确认制作数量" }); await expect(confirm).toContainText("本批制作1"); await expect(confirm).toContainText(/Seedream 5\.0 Pro/);
    const before = Object.keys(state.runs).length; await confirm.getByRole("button", { name: "确认本批制作", exact: true }).click();
    await expect.poll(() => Object.keys(state.runs).length, { timeout: 120_000 }).toBe(before + 1);
    if (!manifest.item.newRunId || !manifest.item.requestBody || !manifest.item.requestBodySHA256) throw new Error("New repair intent has no observed original identity; never resend.");
    await expect.poll(() => state.runs[manifest.item.newRunId!]?.postSettledAt, { timeout: 70_000 }).toBeTruthy();
  }
  await reconcile(page, state); await dialog.getByRole("button", { name: "刷新原运行", exact: true }).click();
  context = await rejectedKeyframeContext(page, state);
  if (!rejectedKeyframeContextMatches(manifest, context) || !manifest.item.newRunId || context.runs.find(run => run.id === manifest.item.newRunId)?.state !== "succeeded") throw new Error("The one original repair has not confirmed success; preserve it without a new request.");
  const saved = await snapshot(page, state), take = saved.takes.find(take => take.entityId === manifest.item.targetId && take.provenance?.runId === manifest.item.newRunId);
  if (!take || take.selected || storedImageDecision(saved, take) || !filmImageSourceFresh(saved, take)) throw new Error("The new repair must remain a fresh, unapproved, unadopted candidate for visual review.");
  await preserveImageReviewRequest(page, state, "keyframe", [manifest.item.targetId], true, "rejected-keyframe-repair");
  report("rejected-keyframe-repair-partial.json", { ...manifest, observedAt: new Date().toISOString(), completed: false, fullPhasePassed: false, imageLimit: 20, retainedUnresolvedSlots: 3, originalRun: state.runs[manifest.original.runId], newRun: state.runs[manifest.item.newRunId], reason: "one explicitly rejected spatial-placement candidate, with saved source clarification; original19 identities and other sources retained" });
  save(state); await saveBrowser(page);
}
async function continueUntouchedKeyframes(page: Page, state: Checkpoint) {
  if (!allowUntouchedKeyframes || !state.projectId || !state.branchId || state.completed || stopAfter && stopAfter !== "keyframe") throw new Error("Untouched continuation requires an explicit original-project keyframe-only run.");
  const initial = await snapshot(page, state), ordered = shots(initial);
  let context = await continuationContext(page, state, initial);
  if (!state.untouchedKeyframes) {
    if (context.runs.filter(run => run.modality === "image").length !== 17 || context.runs.filter(run => run.phase === "keyframe").length !== 4) throw new Error("Untouched continuation requires exactly four original keyframe requests, not a retry cohort.");
    const unresolved = ordered.slice(1, 4).map(shot => {
      const rows = context.runs.filter(run => run.modality === "image" && run.targetId === shot.id);
      if (rows.length !== 1 || rows[0].state !== "waiting_external" || !rows[0].reason?.startsWith("PROVIDER_OUTCOME_UNKNOWN:") || rows[0].artifactRefs?.length) throw new Error("The three original unresolved identities must remain exact and unresolved.");
      return { runId: rows[0].id, targetId: shot.id, bodySHA256: rows[0].bodyHash, state: "waiting_external" as const, reason: rows[0].reason };
    });
    const manifest: UntouchedKeyframeContinuation = { schemaVersion: 1, projectId: state.projectId, branchId: state.branchId, intentAt: new Date().toISOString(), originalImageRunIds: context.runs.filter(run => run.modality === "image").map(run => run.id).sort(), unresolved, items: context.sources.map(source => ({ ...source })), completed: false };
    if (!untouchedKeyframeContextMatches(manifest, context)) throw new Error("Untouched target, original identity, active-slot or source preflight failed; zero new requests.");
    state.untouchedKeyframes = manifest; save(state); report("untouched-keyframe-intent.json", manifest);
  }
  if (!untouchedKeyframeContextMatches(state.untouchedKeyframes, context)) throw new Error("The retained continuation manifest no longer matches current sources or original unknowns.");
  // Exactly one original-Run GET per unresolved identity in this runner. These
  // receipts are retained, not reclassified as failures or resumed/replaced.
  for (const original of state.untouchedKeyframes.unresolved) {
    const entry = state.runs[original.runId], received = await json<Run>(page, `/runtime/runs/${original.runId}`);
    if (!sameOriginalImage(entry, received) || received.state !== original.state || received.reason !== original.reason || received.result?.artifactRefs?.length) throw new Error("An original unknown changed; stop this exception and reconcile it explicitly.");
    report(`untouched-keyframe-originals/${original.runId}.json`, { checkedAt: new Date().toISOString(), requestBodySHA256: original.bodySHA256, run: received, disposition: "unchanged original unknown; no resume, cancellation or new request" });
    checkedContinuationUnknowns.add(original.runId); entry.state = received.state; entry.reason = received.reason;
  }
  state.currentPhase = "keyframe"; state.phases.keyframe = false; state.completed = false; save(state);
  await reconcile(page, state);
  const dialog = await openProduction(page); await stage(dialog, "逐镜首帧");
  await expect(dialog.locator("[data-film-item]")).toHaveCount(6);
  await dialog.getByRole("button", { name: "刷新原运行", exact: true }).click();
  await applyImageDecisions(page, state, "keyframe", dialog, [ordered[0].id]);
  await adoptApprovedImages(page, state, "keyframe", dialog, [ordered[0].id]);
  if (!isAdopted(await snapshot(page, state), ordered[0].id, "keyframe")) throw new Error("The first original keyframe must be visually approved before its explicit adoption; no other keyframe is adopted here.");
  for (const item of state.untouchedKeyframes.items) {
    context = await continuationContext(page, state);
    if (!untouchedKeyframeContextMatches(state.untouchedKeyframes, context)) throw new Error("Current sources, unknown count or original image identities drifted; no further request.");
    if (item.newRunId) {
      if (context.runs.find(run => run.id === item.newRunId)?.state !== "succeeded") throw new Error("The original untouched candidate is not complete; only its original identity may be inspected.");
      continue;
    }
    const before = Object.keys(state.runs).length;
    await dialog.getByLabel("图片模型", { exact: true }).selectOption("image.multireference");
    const checked = dialog.locator('[data-film-item] input[type="checkbox"]:checked');
    for (const checkbox of await checked.all()) await checkbox.uncheck();
    await dialog.locator(`[data-film-item="${item.targetId}"]`).getByRole("checkbox").check();
    await dialog.getByRole("button", { name: "只重做所选1项", exact: true }).click();
    const confirm = dialog.getByRole("region", { name: "确认制作数量" }); await expect(confirm).toContainText("本批制作1"); await expect(confirm).toContainText(/Seedream 5\.0 Pro/);
    await confirm.getByRole("button", { name: "确认本批制作", exact: true }).click();
    await expect.poll(() => Object.keys(state.runs).length, { timeout: 120_000 }).toBe(before + 1);
    if (!item.newRunId || !item.requestBody || !item.requestBodySHA256) throw new Error("The single new identity/body was not durably observed; never repeat its POST.");
    // The durable intent precedes HTTP forwarding. Wait for the original POST
    // to settle before treating a GET as an acceptance/readback oracle.
    await expect.poll(() => state.runs[item.newRunId!]?.postSettledAt, { timeout: 70_000 }).toBeTruthy();
    await reconcile(page, state); await dialog.getByRole("button", { name: "刷新原运行", exact: true }).click();
    const saved = await snapshot(page, state), entry = state.runs[item.newRunId];
    if (entry.state !== "succeeded" || !candidateFor(saved, item.targetId, "image/").some(take => take.provenance?.runId === item.newRunId)) throw new Error("The original untouched request lacks its attached candidate; no replacement is permitted.");
    if (saved.takes.some(take => take.entityId === item.targetId && take.selected)) throw new Error("A newly generated untouched image was unexpectedly adopted before visual review.");
    // Save partial progress before the next single request. Three unknowns keep
    // occupying their slots even after this image succeeds.
    report("untouched-keyframe-partial.json", { ...state.untouchedKeyframes, observedAt: new Date().toISOString(), completed: false, fullPhasePassed: false, maximumInFlight: 4, retainedUnresolvedSlots: 3, imageLimit: limits.image, runs: state.untouchedKeyframes.items.map(target => ({ targetId: target.targetId, runId: target.newRunId, state: target.newRunId ? state.runs[target.newRunId]?.state : "never-submitted" })) });
    await preserveImageReviewRequest(page, state, "keyframe", [ordered[0].id, ...state.untouchedKeyframes.items.filter(target => target.newRunId && state.runs[target.newRunId]?.state === "succeeded").map(target => target.targetId)], true);
  }
  await preserveImageReviewRequest(page, state, "keyframe", [ordered[0].id, ...state.untouchedKeyframes.items.map(item => item.targetId)], true);
  save(state); await saveBrowser(page);
}
async function productionImageStage(page: Page, state: Checkpoint, phase: "reference" | "keyframe", name: string, ids: string[]): Promise<boolean> {
  state.currentPhase = phase; save(state); await reconcile(page, state);
  const dialog = await openProduction(page); await stage(dialog, name); await expect(dialog.locator("[data-film-item]")).toHaveCount(ids.length);
  await dialog.getByRole("button", { name: "刷新原运行", exact: true }).click(); await applyImageDecisions(page, state, phase, dialog);
  await adoptApprovedImages(page, state, phase, dialog, ids);
  let value = await snapshot(page, state);
  if (ids.every(id => isAdopted(value, id, phase))) { state.phases[phase] = true; save(state); return false; }
  state.phases[phase] = false; save(state);
  if (phase === "reference" && ids.every(id => candidateFor(value, id, "image/").length)) {
    const needsReplacement = ids.some(id => { const take = candidateFor(value, id, "image/")[0]; return storedImageDecision(value, take)?.decision === "rejected"; });
    if (needsReplacement) await prepareReferenceRepair(page, state, ids);
    if (needsReplacement) await prepareReferenceChannelRepair(page, state, ids);
    if (needsReplacement) await prepareReferenceControlRepair(page, state, ids);
    if (needsReplacement) await prepareReferenceStagingRepair(page, state, ids);
  }
  const missing = () => ids.filter(id => {
    const candidate = candidateFor(value, id, "image/")[0];
    if (!candidate) {
      if (Object.values(state.runs).some(run => run.targetId === id && run.phase === phase)) throw new Error("Original image Run has no attachable candidate; do not create another identity.");
      return true;
    }
    const item = phase === "reference" ? state.referenceRepair?.items[id] : undefined;
    const channelItem = phase === "reference" ? state.referenceChannelRepair?.items[id] : undefined;
    const controlItem = phase === "reference" ? state.referenceControlRepair?.items[id] : undefined;
    const stagingItem = phase === "reference" ? state.referenceStagingRepair?.items[id] : undefined;
    if (stagingItem) return !stagingItem.newRunId && admitsReferenceStagingRepair(stagingItem, id, stagingItem.newGoalSHA256, currentImageSourceSHA256(value, id), currentShotSourceAndGoal(value, stagingItem.shotId), "image.multireference", Object.values(state.runs), value);
    if (controlItem) return !controlItem.newRunId && admitsReferenceControlRepair(controlItem, id, controlItem.newGoalSHA256, currentImageSourceSHA256(value, id), "image.multireference", Object.values(state.runs), value);
    if (channelItem) return !channelItem.newRunId && admitsReferenceChannelRepair(channelItem, id, channelItem.newGoalSHA256, "image.multireference", Object.values(state.runs), value);
    return !!item && !item.newRunId && admitsReferenceRepair(item, id, item.newGoalSHA256, Object.values(state.runs), value);
  });
  let pending = missing();
  while (pending.length) {
    const batch = pending.slice(0, 4);
    if (phase === "keyframe" || state.referenceChannelRepair || state.referenceControlRepair || state.referenceStagingRepair) {
      await dialog.getByLabel("图片模型", { exact: true }).selectOption("image.multireference");
      await expect(dialog.getByLabel("图片模型", { exact: true })).toHaveValue("image.multireference");
    }
    for (const id of batch) await dialog.locator(`[data-film-item="${id}"]`).getByRole("checkbox").check();
    await dialog.getByRole("button", { name: `只重做所选${batch.length}项`, exact: true }).click();
    const confirm = dialog.getByRole("region", { name: "确认制作数量" }); await expect(confirm).toContainText(`本批制作${batch.length}`);
    if (phase === "keyframe" || state.referenceChannelRepair || state.referenceControlRepair || state.referenceStagingRepair) await expect(confirm).toContainText(/Seedream 5\.0 Pro/);
    const previous = Object.keys(state.runs).length; await confirm.getByRole("button", { name: "确认本批制作", exact: true }).click();
    await expect.poll(() => Object.keys(state.runs).length, { timeout: 120_000 }).toBe(previous + batch.length);
    await reconcile(page, state); await dialog.getByRole("button", { name: "刷新原运行", exact: true }).click();
    if (state.referenceChannelRepair) {
      const routeProof = await Promise.all(Object.entries(state.referenceChannelRepair.items).filter(([, item]) => item.newRunId).map(async ([entityId, item]) => {
        const original = await json<Run>(page, `/runtime/runs/${item.newRunId}`);
        if (original.id !== item.newRunId || original.imageCapabilityId !== "image.multireference" || original.scope.projectId !== state.projectId || original.scope.branchId !== state.branchId || original.scope.objectIds?.length !== 1 || original.scope.objectIds[0] !== entityId || original.imageCapabilityModel !== "doubao-seedream-5-0-pro-260628" || original.imageReferencePlan?.model !== original.imageCapabilityModel || original.imageReferencePlan?.maxReferences !== 3 || original.imageReferencePlan?.outputs !== 1) throw new Error("The original new image Run does not confirm the explicitly selected route and frozen model plan.");
        return { entityId, originalRunId: item.originalRunId, newRunId: item.newRunId, imageCapabilityId: original.imageCapabilityId, state: original.state, goalSHA256: hash(original.goal), imageCapabilityModel: original.imageCapabilityModel, imageCapabilityConfigurationId: original.imageCapabilityConfigurationId, imageReferencePlan: original.imageReferencePlan && { schemaVersion: original.imageReferencePlan.schemaVersion, adapter: original.imageReferencePlan.adapter, model: original.imageReferencePlan.model, configurationDigest: original.imageReferencePlan.configurationDigest, maxReferences: original.imageReferencePlan.maxReferences, outputs: original.imageReferencePlan.outputs }, reason: item.issues };
      }));
      report("reference-seedream-route-proof.json", { observedAt: new Date().toISOString(), projectId: state.projectId, branchId: state.branchId, retainedApproved: state.referenceChannelRepair.retainedApproved, originalRunGET: routeProof });
    }
    if (state.referenceControlRepair) {
      const [entityId, item] = Object.entries(state.referenceControlRepair.items)[0];
      if (!item?.newRunId) throw new Error("The one-scene original identity was not retained.");
      const original = await json<Run>(page, `/runtime/runs/${item.newRunId}`);
      if (original.id !== item.newRunId || original.scope.objectIds?.[0] !== entityId || original.scope.projectId !== state.projectId || original.scope.branchId !== state.branchId || original.imageCapabilityId !== "image.multireference" || original.imageCapabilityModel !== "doubao-seedream-5-0-pro-260628" || original.imageReferencePlan?.model !== original.imageCapabilityModel || hash(original.goal) !== item.newGoalSHA256) throw new Error("The repaired scene did not retain its frozen selected route and goal.");
      report("reference-control-route-proof.json", { observedAt: new Date().toISOString(), projectId: state.projectId, branchId: state.branchId, retainedApproved: state.referenceControlRepair.retainedApproved, entityId, originalRunId: item.originalRunId, newRunId: original.id, goalSHA256: hash(original.goal), newSceneSourceSHA256: item.newSceneSourceSHA256, imageCapabilityId: original.imageCapabilityId, model: original.imageCapabilityModel, configurationId: original.imageCapabilityConfigurationId, state: original.state, reason: item.issues });
    }
    if (state.referenceStagingRepair) {
      const [entityId, item] = Object.entries(state.referenceStagingRepair.items)[0];
      if (!item?.newRunId) throw new Error("The original scene-staging request identity was not retained.");
      const original = await json<Run>(page, `/runtime/runs/${item.newRunId}`);
      if (original.id !== item.newRunId || original.scope.objectIds?.length !== 1 || original.scope.objectIds[0] !== entityId || original.scope.projectId !== state.projectId || original.scope.branchId !== state.branchId || original.imageCapabilityId !== "image.multireference" || original.imageCapabilityModel !== "doubao-seedream-5-0-pro-260628" || original.imageReferencePlan?.model !== original.imageCapabilityModel || hash(original.goal) !== item.newGoalSHA256) throw new Error("The scene-staging candidate did not retain its frozen route and goal.");
      report("reference-staging-route-proof.json", { observedAt: new Date().toISOString(), projectId: state.projectId, branchId: state.branchId, retainedApproved: state.referenceStagingRepair.retainedApproved, entityId, originalRunId: item.originalRunId, newRunId: original.id, goalSHA256: hash(original.goal), newSceneSourceSHA256: item.newSceneSourceSHA256, shotId: item.shotId, newShotGoalSHA256: item.newShotGoalSHA256, newShotSourceSHA256: item.newShotSourceSHA256, imageCapabilityId: original.imageCapabilityId, model: original.imageCapabilityModel, configurationId: original.imageCapabilityConfigurationId, state: original.state, reason: item.issues });
    }
    value = await snapshot(page, state); pending = missing();
  }
  await applyImageDecisions(page, state, phase, dialog);
  await adoptApprovedImages(page, state, phase, dialog, ids);
  value = await snapshot(page, state);
  if (!ids.every(id => isAdopted(value, id, phase))) { await preserveImageReviewRequest(page, state, phase, ids); return true; }
  state.phases[phase] = true; save(state); await saveBrowser(page); await page.screenshot({ path: resolve(directory, `stage-${phase}.png`), fullPage: true }); return false;
}
async function productionStage(page: Page, state: Checkpoint, phase: "reference" | "keyframe" | "video" | "speech", name: string, ids: string[]) {
  if (phase === "reference" || phase === "keyframe") return productionImageStage(page, state, phase, name, ids);
  if (state.phases[phase]) return;
  state.currentPhase = phase; save(state); await reconcile(page, state);
  let dialog = await openProduction(page); await stage(dialog, name);
  await expect(dialog.locator("[data-film-item]")).toHaveCount(ids.length);
  async function adoptExisting() {
    const value = await snapshot(page, state); let selected = 0; const previousAdopted = ids.filter(id => isAdopted(value,id,phase)).length;
    for (const id of ids) {
      if (isAdopted(value, id, phase)) continue;
      const candidate = candidateFor(value, id, phase === "video" ? "video/" : phase === "speech" ? "audio/" : "image/")[0];
      if (!candidate) continue;
      state.selected[`${phase}:${id}`] = candidate.id; save(state);
      await expect(dialog.locator(`[data-film-item="${id}"]`).getByRole("radio", { name: new RegExp(`${candidate.id}$`) })).toBeVisible();
      await dialog.locator(`[data-film-item="${id}"]`).getByRole("radio", { name: new RegExp(`${candidate.id}$`) }).check(); selected++;
    }
    if (selected) {
      await dialog.getByRole("button", { name: "采用所选候选", exact: true }).click();
      await expect(dialog.getByRole("status").filter({ hasText: `已明确采用${selected}项` })).toBeVisible();
      await expect.poll(async () => { const persisted = await snapshot(page, state); return ids.filter(id => isAdopted(persisted, id, phase)).length; }, { timeout: 30_000, intervals: [500, 1000] }).toBe(previousAdopted + selected);
      await expect(dialog.getByRole("button", { name: new RegExp(`^${name} `) })).toContainText(`${previousAdopted + selected}/${ids.length}`);
      await saveBrowser(page);
    }
  }
  await dialog.getByRole("button", { name: "刷新原运行", exact: true }).click(); await adoptExisting();
  let value = await snapshot(page, state);
  let missing = ids.filter(id => !isAdopted(value, id, phase));
  while (missing.length) {
    const batch = missing.slice(0,4);
    if (batch.some(id => Object.values(state.runs).some(run => run.targetId === id && run.phase === phase))) throw new Error(`${phase}: an original Run has no attachable candidate; no regeneration is allowed.`);
    for (const id of batch) await dialog.locator(`[data-film-item="${id}"]`).getByRole("checkbox").check();
    await dialog.getByRole("button", { name: `只重做所选${batch.length}项`, exact: true }).click();
    const confirm = dialog.getByRole("region", { name: "确认制作数量" }); await expect(confirm).toContainText(`本批制作${batch.length}`);
    const previous = Object.keys(state.runs).length;
    await confirm.getByRole("button", { name: "确认本批制作", exact: true }).click();
    await expect.poll(() => Object.keys(state.runs).length, { timeout: 120_000 }).toBe(previous + batch.length);
    await reconcile(page, state);
    await dialog.getByRole("button", { name: "刷新原运行", exact: true }).click(); await adoptExisting();
    value = await snapshot(page,state); missing = ids.filter(id => !isAdopted(value,id,phase));
  }
  await expect.poll(async () => { const persisted = await snapshot(page, state); return ids.every(id => isAdopted(persisted, id, phase)); }, { timeout: 30_000, intervals: [500, 1000] }).toBe(true);
  value = await snapshot(page, state); expect(ids.every(id => isAdopted(value, id, phase))).toBe(true);
  state.phases[phase] = true; save(state); await saveBrowser(page);
  await page.screenshot({ path: resolve(directory, `stage-${phase}.png`), fullPage: true });
}
async function openTimeline(page: Page) {
  const timeline = page.getByRole("region", { name: "时间线", exact: true });
  if (!await timeline.count()) { const dialog = await openProduction(page); await dialog.getByRole("button", { name: "进入时间线与导出", exact: true }).click(); }
  await expect(timeline).toBeVisible(); return timeline;
}
function pictureClips(value: Snapshot) {
  const tracks = new Set(value.tracks?.filter(track => track.kind === "video").map(track => track.id));
  return (value.clips ?? []).filter(clip => tracks.has(clip.trackId ?? "")).sort((a, b) => Number(a.startTick) - Number(b.startTick));
}
function soundClips(value: Snapshot) {
  const tracks = new Set(value.tracks?.filter(track => track.kind === "audio").map(track => track.id));
  return (value.clips ?? []).filter(clip => tracks.has(clip.trackId ?? "")).sort((a, b) => a.id.localeCompare(b.id));
}
async function creativeReviewGate(page: Page, state: Checkpoint, phase: "reference" | "keyframe" | "video") {
  if (stopAfter !== phase) return false;
  const value = await snapshot(page, state), mime = phase === "video" ? "video/" : "image/";
  const adopted = (phase === "reference" ? value.entities.filter(entity => ["character", "location"].includes(entity.type)) : shots(value)).map(shot => {
    const take = value.takes.find(take => take.entityId === shot.id && take.selected && value.assets.some(asset => asset.id === take.assetId && asset.mimeType?.startsWith(mime)));
    if (!take) throw new Error(`Creative review gate lacks adopted ${phase} for ${shot.id}; no later phase was dispatched.`);
    return { shotId: shot.id, title: shot.title, takeId: take.id, assetId: take.assetId, url: `/api/v1/assets/${take.assetId}/file`, file: "", sha256: "", size: 0 };
  });
  const references = phase === "keyframe" ? value.entities.filter(entity => ["character", "location"].includes(entity.type)).map(entity => {
    const take = value.takes.find(take => take.entityId === entity.id && take.selected && value.assets.some(asset => asset.id === take.assetId && asset.mimeType?.startsWith("image/")));
    if (!take) throw new Error(`Creative review gate lacks adopted reference ${entity.id}.`);
    return { entityId: entity.id, title: entity.title, takeId: take.id, assetId: take.assetId, url: `/api/v1/assets/${take.assetId}/file`, file: "", sha256: "", size: 0 };
  }) : [];
  const mediaDir = resolve(directory, `${phase}-review-media`); mkdirSync(mediaDir, { recursive: true });
  for (const item of [...references, ...adopted]) {
    const asset = value.assets.find(asset => asset.id === item.assetId) as Snapshot["assets"][number] & { sha256?: string; size?: number };
    const suffix = asset.mimeType === "image/png" ? "png" : asset.mimeType === "image/jpeg" ? "jpg" : asset.mimeType === "image/webp" ? "webp" : "mp4";
    const file = resolve(mediaDir, `${item.assetId}.${suffix}`);
    if (!existsSync(file)) {
      const response = await page.request.get(item.url, { maxRetries: 0, maxRedirects: 0, timeout: 180_000 });
      if (!response.ok() || !response.headers()["content-type"]?.startsWith(asset.mimeType ?? mime)) throw new Error(`Original adopted review asset ${item.assetId} could not be read; no generation was repeated.`);
      const bytes = await response.body(), fd = openSync(file, "w", 0o600);
      try { writeFileSync(fd, bytes); fsyncSync(fd); } finally { closeSync(fd); }
    }
    const bytes = await readFile(file); item.file = file; item.sha256 = hash(bytes); item.size = bytes.length;
    if (asset.sha256 && asset.sha256 !== item.sha256 || asset.size && asset.size !== item.size) throw new Error(`Original adopted review asset ${item.assetId} checksum/size mismatch.`);
  }
  delete state.lastError;
  save(state); report(`phase-${phase}-review.json`, { status: "awaiting-human-creative-review", projectId: state.projectId, branchId: state.branchId, phase, completed: false, counts: Object.fromEntries(Object.keys(limits).map(modality => [modality, Object.values(state.runs).filter(run => run.modality === modality).length])), references, adopted, resume: "Unset ORAFO_CONTINUITY_LIVE_STOP_AFTER or advance it to video after reviewing actual outputs; rerun retains original project/Run identities and completed materials." });
  report(`snapshot-${phase}.json`, value); await saveBrowser(page); return true;
}
async function probePictureSources(page: Page, state: Checkpoint, value: Snapshot) {
  state.sourceProbes ??= {};
  const sourceDir = resolve(privateDir, "source-probes"); mkdirSync(sourceDir, { recursive: true });
  for (const clip of pictureClips(value)) {
    const take = value.takes.find(take => take.id === clip.takeId), asset = value.assets.find(asset => asset.id === take?.assetId);
    if (!take || !asset?.mimeType?.startsWith("video/") || !clip.entityId) throw new Error(`Picture usage ${clip.id} is not an attached real video.`);
    if (state.sourceProbes[asset.id]) continue;
    const file = resolve(sourceDir, `${asset.id}.mp4`);
    if (!existsSync(file)) {
      // Read the owned asset through authenticated local API; never provider URLs.
      const response = await page.request.get(`/api/v1/assets/${asset.id}/file`, { maxRetries: 0, maxRedirects: 0 });
      if (!response.ok() || !response.headers()["content-type"]?.startsWith("video/")) throw new Error(`Cannot inspect original source ${asset.id}; no new generation was sent.`);
      const bytes = await response.body(), fd = openSync(file, "w", 0o600);
      try { writeFileSync(fd, bytes); fsyncSync(fd); } finally { closeSync(fd); }
    }
    const probe = JSON.parse(execFileSync("ffprobe", ["-v", "error", "-show_streams", "-show_format", "-of", "json", file], { windowsHide: true, encoding: "utf8", timeout: 30_000 }));
    const streams = (probe.streams as SourceProbe["streams"]).map(({ codec_type, codec_name, channels }) => ({ codec_type, codec_name, channels }));
    const durationSeconds = Number(probe.format?.duration);
    if (!streams.some(stream => stream.codec_type === "video") || !Number.isFinite(durationSeconds) || durationSeconds < 4.99) throw new Error(`Original source ${asset.id} cannot cover its five-second usage.`);
    state.sourceProbes[asset.id] = { assetId: asset.id, takeId: take.id, shotId: clip.entityId, sha256: hash(await readFile(file)), hasAudio: streams.some(stream => stream.codec_type === "audio"), durationSeconds, streams }; save(state);
  }
  report("source-audio.json", { nativeAudioOffParameterSent: false, sourceProbes: state.sourceProbes, pictureAudioMuted: state.pictureAudioMuted ?? false });
}
function checkDialogueUsage(state: Checkpoint, value: Snapshot) {
  expect(state.dialogue).toHaveLength(3); expect(soundClips(value)).toHaveLength(3); expect(value.captions).toHaveLength(3);
  expect(value.captions!.map(caption => caption.text).sort()).toEqual(state.dialogue!.map(line => line.text).sort());
  for (const line of state.dialogue!) {
    const row = value.entities.find(entity => entity.id === line.shotId);
    expect(row?.properties?.notes).toBe(line.text); expect(row?.properties?.dialogueSpeakerId).toBe(line.speakerId);
    const source = Object.values(state.runs).find(run => run.modality === "speech" && run.targetId === line.shotId);
    expect(source?.body.goal).toBe(line.text); expect((source?.body.speech as { text?: string })?.text).toBe(line.text);
    const used = soundClips(value).filter(clip => clip.entityId === line.shotId); expect(used).toHaveLength(1);
    expect(source?.artifactRefs).toContain(`take:${used[0].takeId}`);
  }
}
async function preparePictureSound(page: Page, state: Checkpoint) {
  // The visible timeline opens before the domain assembly has finished saving.
  // Reconcile that original domain action; opening it is not a save receipt.
  await expect.poll(async () => {
    const value = await snapshot(page, state), pictures = pictureClips(value), sounds = soundClips(value);
    return { pictures: pictures.length, sounds: sounds.length, captions: value.captions?.length ?? 0,
      ready: [...pictures, ...sounds].every(clip => clip.kind === "media" && !!clip.takeId) };
  }, { timeout: 90_000, intervals: [500, 1000] }).toEqual({ pictures: 6, sounds: 3, captions: 3, ready: true });
  const before = await snapshot(page, state); expect(pictureClips(before)).toHaveLength(6); checkDialogueUsage(state, before);
  report("assembled-before-audio-policy.json", before);
  await probePictureSources(page, state, before);
  // H3 can return native audio. Prompting "no music" is not an audio control.
  // Suppress it on actual film usages through the real inspector, retaining TTS.
  // The brief allows only the three explicit dialogue usages. Set the initial
  // six picture volumes to zero even if a source happens to contain no audio,
  // so a later shot replacement preserves that same film-level intent.
  if (!state.pictureAudioMuted || pictureClips(before).some(clip => clip.volume !== 0)) {
    const timeline = await openTimeline(page);
    for (const clip of pictureClips(before)) {
      if ((await snapshot(page, state)).clips?.find(row => row.id === clip.id)?.volume === 0) continue;
      const usage = timeline.locator(`[data-timeline-usage="${clip.id}"]`); await usage.click(); await expect(usage).toHaveAttribute("aria-pressed", "true");
      const volume = timeline.getByRole("slider", { name: "音量", exact: true }); await expect(volume).toBeEnabled(); await expect(volume).toHaveValue(String(clip.volume));
      // Use the actual range's pointer commit after its selected usage is
      // visible. The earlier keyboard attempt changed the DOM without a save
      // in the full flow, although an isolated Home invocation did persist.
      const bounds = await volume.boundingBox(); if (!bounds) throw new Error(`Original picture volume control ${clip.id} is not visible.`);
      await volume.click({ position: { x: 1, y: bounds.height / 2 } }); await expect(volume).toHaveValue("0");
      await expect.poll(async () => (await snapshot(page, state)).clips?.find(row => row.id === clip.id)?.volume).toBe(0);
    }
    state.pictureAudioMuted = true; save(state);
    const after = await snapshot(page, state); expect(pictureClips(after).every(clip => clip.volume === 0)).toBe(true);
    expect(soundClips(after)).toEqual(soundClips(before)); expect(after.captions).toEqual(before.captions); checkDialogueUsage(state, after);
  }
  report("source-audio.json", { nativeAudioOffParameterSent: false, sourceProbes: state.sourceProbes, pictureAudioMuted: state.pictureAudioMuted ?? false, independentDialogueCount: state.dialogue!.length });
}
async function exportVersion(page: Page, state: Checkpoint, version: "1" | "2") {
  if (state.exports[version]?.mp4 && state.exports[version]?.srt && existsSync(state.exports[version].mp4!) && existsSync(state.exports[version].srt!)) return;
  const timeline = await openTimeline(page); await timeline.getByRole("button", { name: "校验", exact: true }).click(); await timeline.getByRole("button", { name: "导出", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "成片导出", exact: true }); await expect(dialog).toBeVisible(); state.currentExport = version; save(state);
  if (!state.exports[version]) {
    const start = version === "1" ? "开始导出MP4" : "导出当前剪辑的新版本";
    await dialog.getByRole("button", { name: start, exact: true }).click();
    await expect.poll(() => !!state.exports[version]).toBe(true);
    await expect.poll(() => !!state.exports[version].postSettledAt, { timeout: 120_000 }).toBe(true);
  } else if (await dialog.getByRole("button", { name: "核对原导出", exact: true }).count()) await dialog.getByRole("button", { name: "核对原导出", exact: true }).click();
  const original = state.exports[version];
  await expect.poll(async () => {
    // The POST receipt and registration may become visible on different reads.
    // A 404 keeps the original identity pending; it never creates another job.
    const response = await page.request.get(`/api/v1/projects/${state.projectId}/render/${original.id}`, { maxRetries: 0 });
    if (response.status() === 404) return "original-not-visible-yet";
    if (!response.ok()) throw new Error(`Original export ${original.id} GET HTTP ${response.status()}; no replacement export was sent.`);
    const receipt = await response.json() as Record<string, unknown>;
    if (receipt.id !== original.id) throw new Error("Original export receipt mismatch.");
    original.status = String(receipt.status); original.receipt = receipt; save(state);
    if (["failed", "cancelled"].includes(original.status)) throw new Error(`Original export ${original.id} ${original.status}; no new export was sent.`);
    return original.status;
  }, { timeout: 1_800_000, intervals: [3000, 5000, 10000] }).toBe("succeeded");
  await expect(dialog.getByRole("status")).toHaveText("成片已完成，文件已核验", { timeout: 120_000 });
  const event = page.waitForEvent("download"); await dialog.getByRole("button", { name: "下载MP4", exact: true }).click();
  const filename = resolve(directory, `point-light-v${version}.mp4`); await (await event).saveAs(filename);
  const probe = JSON.parse(execFileSync("ffprobe", ["-v", "error", "-show_streams", "-show_format", "-of", "json", filename], { windowsHide: true, encoding: "utf8" }));
  expect(Number(probe.format.duration)).toBeGreaterThanOrEqual(29.95); expect(Number(probe.format.duration)).toBeLessThanOrEqual(30.05);
  expect(probe.streams.find((s: { codec_type: string }) => s.codec_type === "video")).toMatchObject({ codec_name: "h264", width: 1920, height: 1080 }); expect(probe.streams.find((s: { codec_type: string }) => s.codec_type === "audio")).toMatchObject({ codec_name: "aac" });
  original.mp4 = filename; save(state); report(`export-v${version}.json`, { actualSuppliers: true, originalExportId: original.id, sha256: hash(await readFile(filename)), probe, preparedPlan: original.preparedPlan }); report(`render-receipt-v${version}.json`, original.receipt);
  const subtitle = page.waitForEvent("download"); await dialog.getByRole("button", { name: "下载本版字幕SRT", exact: true }).click();
  const srtFile = resolve(directory, `point-light-v${version}.srt`); await (await subtitle).saveAs(srtFile);
  const srt = await readFile(srtFile, "utf8"); expect(srt.match(/\d{2}:\d{2}:\d{2},\d{3} --> /g)).toHaveLength(3);
  for (const line of state.dialogue ?? []) expect(srt).toContain(line.text);
  const sourceDialogue = state.dialogue!.map(line => line.text).join("\n");
  expect(srt.replace(/\r/g, "").split(/\n\n+/).filter(cue => cue.trim()).map(cue => cue.split("\n").slice(2).join("\n")).join("\n").trim()).toBe(sourceDialogue);
  original.srt = srtFile; save(state); await saveBrowser(page);
  const player = dialog.getByLabel("播放导出成片", { exact: true }); await expect(player).toBeVisible();
  await expect.poll(() => player.evaluate((element: HTMLVideoElement) => element.readyState), { timeout: 60_000 }).toBeGreaterThanOrEqual(2);
  await player.click();
  await player.evaluate(async (element: HTMLVideoElement) => { element.pause(); element.currentTime = 6.5; await element.play(); });
  await expect.poll(() => player.evaluate((element: HTMLVideoElement) => ({ advancing: element.currentTime > 6.8, paused: element.paused, error: element.error?.code ?? null })), { timeout: 15_000 }).toEqual({ advancing: true, paused: false, error: null });
  const playback = await player.evaluate((element: HTMLVideoElement) => ({ currentTime: element.currentTime, duration: element.duration, readyState: element.readyState, paused: element.paused, error: element.error?.code ?? null }));
  report(`browser-playback-v${version}.json`, { originalExportId: original.id, actualMediaPlayback: true, ...playback });
  await player.evaluate((element: HTMLVideoElement) => { element.pause(); element.currentTime = 6.5; });
  await expect.poll(() => player.evaluate((element: HTMLVideoElement) => !element.seeking && Math.abs(element.currentTime - 6.5) < 0.1)).toBe(true);
  await page.screenshot({ path: resolve(directory, `export-v${version}.png`), fullPage: true }); await page.keyboard.press("Escape");
}
async function archiveFinalProject(page: Page, state: Checkpoint) {
  const final = await snapshot(page, state), filename = resolve(directory, "project-final.zip");
  if (!state.archive?.verified || !existsSync(filename)) {
    const response = await page.request.get(`/api/v1/projects/${state.projectId}/export?format=zip&branchId=${state.branchId}`, { maxRetries: 0, maxRedirects: 0, timeout: 180_000 });
    if (!response.ok() || !response.headers()["content-type"]?.startsWith("application/zip")) throw new Error(`Editable project archive HTTP ${response.status()}; preserve original project and completed exports.`);
    const bytes = await response.body(), fd = openSync(filename, "w", 0o600);
    try { writeFileSync(fd, bytes); fsyncSync(fd); } finally { closeSync(fd); }
  }
  // Inspect without extracting. Reading each entry checks ZIP CRC; the embedded
  // manifest is checked against actual bytes, not merely trusted as a listing.
  const inspect = String.raw`import hashlib,json,sys,zipfile
from pathlib import PurePosixPath
with zipfile.ZipFile(sys.argv[1]) as archive:
    names=archive.namelist()
    assert len(names)==len(set(names)), 'duplicate ZIP entry'
    inventory=[]; by_path={}; docs={}
    forbidden=[]
    blocked={'apikey','api_key','authorization','password','passwordhash','csrfToken'.lower(),'accesstoken','refreshtoken','sessiontoken'}
    def scan(value,path):
        if isinstance(value,dict):
            for key,item in value.items():
                if key.lower() in blocked: forbidden.append(path+'/'+key)
                scan(item,path+'/'+key)
        elif isinstance(value,list):
            for index,item in enumerate(value): scan(item,path+'/'+str(index))
    for info in archive.infolist():
        assert not PurePosixPath(info.filename).is_absolute() and '..' not in PurePosixPath(info.filename).parts and '\\' not in info.filename, 'unsafe ZIP entry'
        digest=hashlib.sha256(); size=0
        with archive.open(info) as entry:
            while True:
                chunk=entry.read(1048576)
                if not chunk: break
                digest.update(chunk); size+=len(chunk)
        assert size==info.file_size, 'ZIP size mismatch'
        item={'path':info.filename,'size':size,'sha256':digest.hexdigest(),'crc32':format(info.CRC,'08x')}
        inventory.append(item); by_path[info.filename]=item
        if info.filename in ('project.orafo.json','manifest.json','audit.json'):
            assert info.file_size<=33554432, 'archive JSON too large'
            docs[info.filename]=json.loads(archive.read(info.filename)); scan(docs[info.filename],info.filename)
    project=docs['project.orafo.json']; manifest=docs['manifest.json']
    assert manifest['schemaVersion']==1 and manifest['product']=='ORAFO', 'unknown project manifest'
    for asset in manifest['assets']:
        actual=by_path[asset['path']]
        assert actual['size']==asset['size'] and actual['sha256']==asset['sha256'], 'original asset checksum mismatch'
    assert {asset['id'] for asset in manifest['assets']}=={asset['id'] for asset in project['assets']}, 'manifest project assets mismatch'
    assert {take['assetId'] for take in project['takes']} <= {asset['id'] for asset in manifest['assets']}, 'take original asset missing'
    print(json.dumps({'manifest':manifest,'snapshot':project,'inventory':inventory,'forbiddenCredentialPaths':forbidden}))
`;
  const inspected = JSON.parse(execFileSync("python", ["-c", inspect, filename], { windowsHide: true, encoding: "utf8", timeout: 180_000, maxBuffer: 40 * 1024 * 1024 })) as { manifest: { projectId: string; branchId: string; revision: number; assets: unknown[] }; snapshot: Snapshot & { referenceBindings?: unknown[] }; inventory: { path: string; size: number; sha256: string }[]; forbiddenCredentialPaths: string[] };
  expect(inspected.forbiddenCredentialPaths).toEqual([]); expect(inspected.manifest.projectId).toBe(state.projectId); expect(inspected.manifest.branchId).toBe(state.branchId); expect(inspected.snapshot.project.id).toBe(state.projectId); expect(inspected.snapshot.project.branchId).toBe(state.branchId);
  const ordered = (rows: unknown) => Array.isArray(rows) ? [...rows].sort((a, b) => String((a as { id?: string }).id).localeCompare(String((b as { id?: string }).id))) : rows;
  for (const field of ["entities", "takes", "relations", "clips", "captions", "tracks", "referenceBindings"] as const) expect(ordered((inspected.snapshot as unknown as Record<string, unknown>)[field])).toEqual(ordered((final as unknown as Record<string, unknown>)[field]));
  const inventory = resolve(directory, "project-final.inventory.json"), bytes = await readFile(filename);
  state.archive = { path: filename, sha256: hash(bytes), size: bytes.length, inventory, verified: true }; save(state);
  atomicJSON(inventory, { ...state.archive, projectId: state.projectId, branchId: state.branchId, manifest: inspected.manifest, entries: inspected.inventory, credentialFieldScan: "passed", originalAssetBytes: "hash-and-size-verified", graph: "final entities/takes/relations/bindings/tracks/clips/captions verified", restoreJobHistory: false, note: "Editable project and original media archive; original media_exports jobs/fixed plans/reports are not restored by ZIP import. The two render receipts, prepared plans, MP4s and SRTs are delivered beside this archive; clean-database import was not executed by this runner." });
}

test("live 一句话30秒漫剧、真实文件、仅第三镜重做；原身份可恢复", async ({ page }) => {
  mkdirSync(directory, { recursive: true }); mkdirSync(privateDir, { recursive: true }); const state = checkpoint(); save(state);
  await installPaidGuard(page, state);
  try {
    await signIn(page);
    if (!state.projectId) {
      if (state.creationAttempt) throw new Error("Creation receipt is unknown. Recover the original project; this runner will not create another one.");
      state.currentPhase = "plan"; save(state); await page.getByLabel("你的创作想法").fill(idea);
      await expect(page.getByText("将开始30 秒短剧")).toBeVisible(); await page.getByRole("button", { name: "开始创作", exact: true }).click();
      await expect.poll(() => state.projectId).toBeTruthy();
    } else await page.goto(`/#editor/${state.projectId}`);
    if (allowReadyShotVideo) { await continueReadyShotVideo(page, state); return; }
    if (allowRejectedKeyframeRepair) { await repairRejectedKeyframe(page, state); return; }
    if (allowUntouchedKeyframes) { await continueUntouchedKeyframes(page, state); return; }
    // Project creation is acknowledged before commitNew starts its async text
    // request. Do not let an empty ledger look like a completed original plan.
    await expect.poll(() => Object.values(state.runs).filter(run => run.modality === "text").length, { timeout: 120_000 }).toBeGreaterThanOrEqual(1);
    await explicitlyReplaceConfirmedPlan(page, state);
    await explicitlyRebuildPreDispatchPlan(page,state);
    await explicitlyRepairInvalidPlan(page,state);
    await reconcile(page, state);
    const latestTextEntry = Object.values(state.runs).filter(run=>run.modality === "text").at(-1)!;
    const latestTextRun = await json<Run>(page,`/runtime/runs/${latestTextEntry.id}`);
    try {
      const resolved = await resolveFilmPlanText(latestTextRun.result?.text ?? "",latestTextRun.goal,{count:6,seconds:5},undefined,filmPlanRequirements(idea));
      report("validated-model-plan.json",{runId:latestTextRun.id,rawProviderText:latestTextRun.result?.text,...resolved});
    } catch(error) {
      report("rejected-model-plan.json",{runId:latestTextRun.id,error:String(error),rawProviderText:latestTextRun.result?.text,mediaCalls:0});throw error;
    }
    // The explicit new-plan action runs inside the production modal. Leave it
    // open and use that real UI instead of clicking a covered workspace tab.
    if (!await page.getByRole("dialog", { name: "短剧制作", exact: true }).count()) await page.getByRole("tab", { name: "工作流", exact: true }).click();
    // A completed original text Run may outlive the first browser's 60s wait.
    // Recover through the product's GET-only journal entry, never another plan.
    const filled = async () => shots(await snapshot(page, state)).filter(shot => !!String(shot.content ?? "").trim()).length;
    if (await filled() !== 6) {
      await expect.poll(filled, { timeout: 5000 }).toBe(6).catch(async () => {
        const original = await openProduction(page);
        const recover = original.getByRole("button", { name: "核对原文字方案", exact: true });
        // The product discovers saved owner-scoped jobs during async reload.
        await expect(recover).toBeVisible({ timeout: 60_000 }); await expect(recover).toBeEnabled();
        await recover.click();
      });
    }
    await expect.poll(async () => shots(await snapshot(page, state)).filter(shot => !!String(shot.content ?? "").trim()).length, { timeout: 180_000 }).toBe(6);
    const planned = await snapshot(page, state), planShots = shots(planned); expect(planShots).toHaveLength(6);
    for (const entity of [...planShots,...planned.entities.filter(entity=>entity.type === "character" || entity.type === "location")]) expect(entity.properties?.filmContinuity).toMatchObject({schemaVersion:1});
    const characters = planned.entities.filter(e => e.type === "character"), scenes = planned.entities.filter(e => e.type === "location");
    expect(characters).toHaveLength(2); expect(scenes).toHaveLength(2);
    const description = (entity: Snapshot["entities"][number]) => `${entity.title} ${String(entity.content ?? "")}`;
    expect(characters.some(entity => /机器人/.test(description(entity)))).toBe(true); expect(characters.some(entity => /女孩|少女/.test(description(entity)))).toBe(true);
    expect(scenes.some(entity => /街/.test(description(entity)))).toBe(true); expect(scenes.some(entity => /门|廊/.test(description(entity)))).toBe(true);
    expect(planShots.map(shot => Number(shot.properties?.durationSeconds))).toEqual([5, 5, 5, 5, 5, 5]);
    for (const shot of planShots) {
      const refs = planned.relations.filter(ref => ref.targetId === shot.id && ["character_in_shot", "location_in_shot"].includes(ref.type));
      if (!refs.some(ref => ref.type === "location_in_shot") || new Set(refs.map(ref => ref.sourceId)).size > 3) throw new Error(`Original plan shot ${shot.id} lacks a scene or exceeds the real three-reference model limit; inspect its plan before spending image budget.`);
    }
    const dialogue = planShots.filter(shot => typeof shot.properties?.notes === "string" && shot.properties.notes.trim()).map(shot => {
      const speaker = characters.find(character => character.id === shot.properties?.dialogueSpeakerId);
      if (!speaker || !planned.relations.some(ref => ref.type === "character_in_shot" && ref.targetId === shot.id && ref.sourceId === speaker.id)) throw new Error(`Original plan dialogue ${shot.id} lacks a real in-shot speaker.`);
      return { shotId: shot.id, text: String(shot.properties!.notes), speakerId: speaker.id, speaker: speaker.title };
    });
    expect(dialogue).toHaveLength(3);
    if (state.dialogue) expect(dialogue).toEqual(state.dialogue); else state.dialogue = dialogue;
    state.thirdId ??= planShots[2].id; if (!state.phases.video && !state.firstSnapshot) { state.thirdOriginalPrompt = String(planShots[2].content); state.thirdOriginalMovement = String((planShots[2].properties?.filmContinuity as {camera?:{movement?:string}})?.camera?.movement ?? ""); } state.phases.plan = true; save(state); report("planned.json", planned);
    if(stopAfter === "plan"){await saveBrowser(page);report("phase-plan-review.json",{status:"awaiting-plan-review",projectId:state.projectId,branchId:state.branchId,brief:idea,modelRunIds:Object.values(state.runs).map(run=>run.id),mediaCalls:0});return;}
    if (await productionStage(page, state, "reference", "人物与场景", [...characters, ...scenes].map(e => e.id))) return;
    if (await creativeReviewGate(page,state,"reference")) return;
    if (await productionStage(page, state, "keyframe", "逐镜首帧", planShots.map(e => e.id))) return;
    if (await creativeReviewGate(page, state, "keyframe")) return;
    await productionStage(page, state, "video", "视频片段", planShots.map(e => e.id));
    if (await creativeReviewGate(page, state, "video")) return;
    await productionStage(page, state, "speech", "逐句配音", planShots.filter(e => !!e.properties?.notes).map(e => e.id));
    await openTimeline(page); await preparePictureSound(page, state); await exportVersion(page, state, "1");
    state.firstSnapshot ??= await snapshot(page, state); save(state);
    if (!state.thirdReplaced) {
      const first = state.firstSnapshot, thirdId = state.thirdId!;
      await (await openTimeline(page)).getByRole("button", { name: "关闭", exact: true }).click();
      let dialog = await openProduction(page); await stage(dialog, "视频片段");
      if (!state.redoPromptSaved) {
        await dialog.locator(`[data-film-item="${thirdId}"]`).getByRole("button", { name: "定位节点", exact: true }).click();
        await expect(dialog).toHaveCount(0);
        const selected = page.locator(`article.free-node[data-node="${thirdId}"]`), field = page.getByRole("textbox", { name: "当前节点描述", exact: true });
        await expect(selected).toHaveClass(/free-node-selected/); await expect(page.locator("article.free-node.free-node-selected")).toHaveCount(1);
        await expect(page.locator(".node-prompt header > strong")).toHaveText(planShots[2].title); await expect(field).toHaveValue(state.thirdOriginalMovement!);
        report("third-focus.json", { nodeId: await selected.getAttribute("data-node"), title: await page.locator(".node-prompt header > strong").textContent(), value: await field.inputValue() });
        const before = (await snapshot(page, state)).entities.find(entity => entity.id === thirdId)!;
        const movement = page.getByRole("button", { name: "镜头运动", exact: true }); await expect(movement).toHaveText(state.thirdOriginalMovement!);
        await field.fill("缓慢同侧横移，保持原首帧、人物动作、行进方向与五秒时长。"); await page.keyboard.press("Control+s");
        await expect.poll(async () => String(((await snapshot(page, state)).entities.find(e => e.id === thirdId)?.properties?.filmContinuity as {camera?:{movement?:string}})?.camera?.movement ?? "")).toContain("缓慢同侧横移");
        expect(String((await snapshot(page, state)).entities.find(e => e.id === thirdId)?.content ?? "")).toBe(state.thirdOriginalPrompt); state.redoPromptSaved = true; save(state);
      }
      state.currentPhase = "redo"; save(state); dialog = await openProduction(page); await stage(dialog, "视频片段"); await reconcile(page, state);
      if (!Object.values(state.runs).some(run => run.phase === "redo")) {
        const row = dialog.locator(`[data-film-item="${thirdId}"]`); await row.getByRole("checkbox").check(); await dialog.getByRole("button", { name: "只重做所选1项", exact: true }).click(); await dialog.getByRole("region", { name: "确认制作数量" }).getByRole("button", { name: "确认本批制作", exact: true }).click();
        await expect.poll(() => Object.values(state.runs).filter(run => run.phase === "redo").length).toBe(1);
      }
      await reconcile(page, state); await dialog.getByRole("button", { name: "刷新原运行", exact: true }).click();
      const redoRun = Object.values(state.runs).find(run => run.phase === "redo")!; expect(redoRun.targetId).toBe(thirdId);
      const originalVideo = Object.values(state.runs).find(run => run.phase === "video" && run.targetId === thirdId)!;
      expect(originalVideo.frozenInputs).toHaveLength(1); expect(redoRun.frozenInputs).toHaveLength(1); expect(originalVideo.frozenInputs![0].sha256).toMatch(/^[a-f0-9]{64}$/);
      expect(redoRun.frozenInputs?.map(ref => ({ bindingId: ref.bindingId, takeId: ref.takeId, assetId: ref.assetId, sha256: ref.sha256 }))).toEqual(originalVideo.frozenInputs?.map(ref => ({ bindingId: ref.bindingId, takeId: ref.takeId, assetId: ref.assetId, sha256: ref.sha256 })));
      const takeId = redoRun.artifactRefs?.find(ref => ref.startsWith("take:"))?.slice(5); if (!takeId) throw new Error(`Original redo Run ${redoRun.id} has no attached Take; never regenerate it.`);
      if (!(await snapshot(page, state)).takes.find(take => take.id === takeId)?.selected) {
        await dialog.locator(`[data-film-item="${thirdId}"]`).getByRole("radio", { name: new RegExp(`${takeId}$`) }).check(); await dialog.getByRole("button", { name: "采用所选候选", exact: true }).click(); await expect(dialog.getByRole("status").filter({ hasText: "已明确采用1项" })).toBeVisible();
      }
      await expect.poll(async () => (await snapshot(page, state)).takes.find(take => take.id === takeId)?.selected, { timeout: 30_000, intervals: [500, 1000] }).toBe(true);
      await expect(dialog.getByRole("button", { name: /^视频片段 / })).toContainText("6/6");
      await dialog.getByRole("button", { name: "进入时间线与导出", exact: true }).click(); const timeline = await openTimeline(page);
      const originalClip = first.clips!.find(clip => clip.entityId === thirdId && first.tracks!.some(track => track.id === clip.trackId && track.kind === "video"))!; if (!originalClip) throw new Error("Original third usage is missing."); state.firstClipId = originalClip.id; save(state);
      const beforeReplace = await snapshot(page, state);
      if (beforeReplace.clips!.find(clip => clip.id === originalClip.id)?.takeId !== takeId) {
        const usage = timeline.locator(`[data-timeline-usage="${originalClip.id}"]`); await usage.click(); await expect(usage).toHaveAttribute("aria-pressed", "true");
        const replacement = timeline.locator(`[data-replacement-take="${takeId}"]`); await expect(replacement).toHaveCount(1); await replacement.getByRole("button", { name: "换成这条候选", exact: true }).click();
      }
      await expect.poll(async () => (await snapshot(page, state)).clips?.find(clip => clip.id === originalClip.id)?.takeId, { timeout: 30_000, intervals: [500, 1000] }).toBe(takeId);
      const replaced = await snapshot(page, state); expect(replaced.clips!.find(clip => clip.id === originalClip.id)?.takeId).toBe(takeId);
      const nextClip = replaced.clips!.find(clip => clip.id === originalClip.id)!;
      const preserved = (clip: typeof originalClip) => { const { revision: _revision, takeId: _takeId, ...rest } = clip; return rest; };
      expect(preserved(nextClip)).toEqual(preserved(originalClip));
      const others = (s: Snapshot) => s.clips!.filter(clip => clip.id !== originalClip.id).sort((a, b) => a.id.localeCompare(b.id)); expect(others(replaced)).toEqual(others(first)); expect(replaced.captions).toEqual(first.captions);
      expect(pictureClips(replaced).filter(clip => clip.id !== originalClip.id)).toHaveLength(5); expect(soundClips(replaced)).toHaveLength(3); expect(replaced.captions).toHaveLength(3);
      const originalAssets = new Set(first.assets.map(asset => asset.id)), sortRows = <T extends { id: string }>(rows: T[]) => [...rows].sort((a, b) => a.id.localeCompare(b.id));
      const originalTakes = new Set(first.takes.map(take => take.id)), originalEntities = new Set(first.entities.map(entity => entity.id));
      expect(sortRows(replaced.takes.filter(take => originalTakes.has(take.id) && take.entityId !== thirdId))).toEqual(sortRows(first.takes.filter(take => take.entityId !== thirdId)));
      expect(sortRows(replaced.assets.filter(asset => originalAssets.has(asset.id)))).toEqual(sortRows(first.assets));
      expect(sortRows(replaced.entities.filter(entity => originalEntities.has(entity.id) && entity.id !== thirdId))).toEqual(sortRows(first.entities.filter(entity => entity.id !== thirdId)));
      // Checkpoint v1 was captured before its first export on this acceptance.
      // Permit only that already-verified export's exact registered artifact;
      // all original rows remain byte-equal and unrelated additions fail.
      const firstExport = state.exports["1"], exportedAssetId = String(firstExport.receipt?.assetId ?? "");
      const exportReport = firstExport.receipt?.report as { output?: { sha256?: string; size?: number } } | undefined;
      const newOtherTakes = replaced.takes.filter(take => !originalTakes.has(take.id) && take.entityId !== thirdId);
      const exportAlreadyInBaseline = originalAssets.has(exportedAssetId);
      expect(newOtherTakes).toHaveLength(exportAlreadyInBaseline ? 0 : 1);
      const registeredExportTake = newOtherTakes[0];
      if (registeredExportTake) {
        expect(registeredExportTake.assetId).toBe(exportedAssetId); expect(registeredExportTake.selected).toBe(false);
        expect(registeredExportTake.provenance).toMatchObject({ operationId: `media-export:${firstExport.id}`, sha256: exportReport?.output?.sha256 });
        const exportEntity = replaced.entities.find(entity => entity.id === registeredExportTake.entityId)!;
        expect(exportEntity.type).toBe("video"); expect(exportEntity.title).toBe(registeredExportTake.label);
        expect(replaced.entities.filter(entity => !originalEntities.has(entity.id) && entity.id !== thirdId).map(entity => entity.id)).toEqual([registeredExportTake.entityId]);
        const exportAsset = replaced.assets.find(asset => asset.id === exportedAssetId)! as Snapshot["assets"][number] & { sha256?: string; size?: number };
        expect(exportAsset.sha256).toBe(exportReport?.output?.sha256); expect(exportAsset.size).toBe(exportReport?.output?.size);
      } else expect(replaced.entities.filter(entity => !originalEntities.has(entity.id) && entity.id !== thirdId)).toHaveLength(0);
      expect(replaced.takes.filter(take => !originalTakes.has(take.id) && take.entityId === thirdId).map(take => take.id)).toEqual([takeId]);
      const redoAssetId = replaced.takes.find(take => take.id === takeId)!.assetId;
      expect(replaced.assets.filter(asset => !originalAssets.has(asset.id)).map(asset => asset.id).sort()).toEqual([...new Set([redoAssetId, ...(exportAlreadyInBaseline ? [] : [exportedAssetId])])].sort());
      expect(sortRows(replaced.relations)).toEqual(sortRows(first.relations)); expect(sortRows(replaced.tracks ?? [])).toEqual(sortRows(first.tracks ?? []));
      report("only-third-diff.json", { evidence: "actual persisted authenticated snapshots after takeId poll", thirdId, clipId: originalClip.id, originalClip, replacedClip: nextClip, unchangedPictures: pictureClips(replaced).filter(clip => clip.id !== originalClip.id), unchangedAudio: soundClips(replaced), unchangedCaptions: replaced.captions, unchangedOriginalAssetIds: [...originalAssets], allowedExistingV1ExportArtifact: registeredExportTake ? { exportId: firstExport.id, entityId: registeredExportTake.entityId, takeId: registeredExportTake.id, assetId: exportedAssetId } : null });
      await probePictureSources(page, state, replaced); checkDialogueUsage(state, replaced);
      // The new source may contain native audio; only its take changes. The
      // already-muted usage keeps the same zero volume through replacement.
      expect(state.pictureAudioMuted).toBe(true); expect(nextClip.volume).toBe(0);
      state.thirdReplaced = true; state.phases.redo = true; save(state); report("replaced.json", replaced);
    }
    const repairedReferenceCount = Object.values(state.referenceRepair?.items ?? {}).filter(item => item.newRunId).length;
    if (state.referenceRepair) expect(repairedReferenceCount).toBe(4);
    const channelReferenceCount = Object.values(state.referenceChannelRepair?.items ?? {}).filter(item => item.newRunId).length;
    if (state.referenceChannelRepair) expect(channelReferenceCount).toBe(3);
    const controlReferenceCount = Object.values(state.referenceControlRepair?.items ?? {}).filter(item => item.newRunId).length;
    if (state.referenceControlRepair) expect(controlReferenceCount).toBe(1);
    const stagingReferenceCount = Object.values(state.referenceStagingRepair?.items ?? {}).filter(item => item.newRunId).length;
    if (state.referenceStagingRepair) expect(stagingReferenceCount).toBe(1);
    const expectedImages = 10 + repairedReferenceCount + channelReferenceCount + controlReferenceCount + stagingReferenceCount;
    await exportVersion(page, state, "2"); expect(Object.values(state.runs).filter(run => run.modality === "image")).toHaveLength(expectedImages); expect(Object.values(state.runs).filter(run => run.modality === "video")).toHaveLength(7); expect(Object.values(state.runs).filter(run => run.modality === "speech")).toHaveLength(3);
    await archiveFinalProject(page, state); state.completed = true; delete state.lastError; save(state);
    report("report.json", { status: "technical-and-domain-checks-passed", actualSuppliers: true, brief: idea, projectId: state.projectId, thirdId: state.thirdId, counts: { images: expectedImages, videos: 7, speech: 3 }, rejectedOriginalReferencesRetained: repairedReferenceCount, dialogue: state.dialogue, nativeSourceAudio: state.sourceProbes, pictureAudioMuted: state.pictureAudioMuted ?? false, usage: await json(page, `/runtime/usage?projectId=${state.projectId}`), files: state.exports, editableProjectArchive: state.archive, qualityReview: "Image candidates require the task owner's exact-file decisions and real product review before adoption. Original model plans, dialogue patch and later explicit typed-node preproduction edits are retained separately. Motion, pronunciation and continuity still require actual viewing; file/identity assertions alone do not prove creative quality." });
  } catch (error) { state.lastError = error instanceof Error ? error.message : "Live acceptance stopped"; save(state); throw error; }
  finally { await saveBrowser(page).catch(() => undefined); report("run-journal.json", { projectId: state.projectId, branchId: state.branchId, phases: state.phases, runs: Object.values(state.runs).map(({ body: _body, ...entry }) => entry), exports: state.exports, completed: state.completed ?? false, lastError: state.lastError }); }
});

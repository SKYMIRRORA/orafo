/** Acceptance-only S6 exception. Pure decisions/intent values: no IO or POST.
 * The caller must durably save the returned complete manifest AND Run Entry
 * before dispatch. Reloaded prepared/unknown intents only reconcile originalID. */
import { createHash } from "node:crypto";
import type { Snapshot } from "../web/lib/orafo/types";
import type { ReferenceBindingRow } from "../web/lib/orafo/workspace-anchors";
import { snapshotToProject } from "../web/lib/orafo/mapping";
import { compileFilmProjectShot, requireFilmCompiledPrompt } from "../web/lib/orafo/film-prompt";
import { filmImageSourceFresh } from "../web/lib/orafo/film-production";
import { filmImageReviewFor } from "../web/lib/orafo/film-image-review";

export type ReadyVideoRun = { id: string; projectId: string; branchId?: string; modality: string; phase: string; targetId?: string; state: string; reason?: string; body: Record<string, unknown>; bodyHash: string; artifactRefs?: string[] };
export type ReadyVideoFrame = { targetId: string; takeId: string; assetId: string; sha256: string; sourceDigest: string; goal: string; goalSHA256: string; sourceSHA256: string };
export type ReadyVideoSource = ReadyVideoFrame & { bindingId: string; bindingRevision: number; model: "MiniMax-H3"; briefDigest: string; referencesSHA256: string };
export type ReadyVideoUnknown = { runId: string; targetId: string; bodySHA256: string; state: "waiting_external"; reason: string };
export type ReadyVideoContext = { projectId: string; branchId: string; orderedShotIds: string[]; runs: ReadyVideoRun[]; source: ReadyVideoSource; s5RepairRunId?: string };
export type ReadyS6VideoManifest = { schemaVersion: 1; completed: false; projectId: string; branchId: string; intentAt: string; originalImageRuns: { runId: string; bodySHA256: string; state: string }[]; unresolved: ReadyVideoUnknown[]; source: ReadyVideoSource; s5RepairRunId?: string; intent?: { runId: string; body: Record<string, unknown>; bodySHA256: string; phase: "prepared" | "dispatch-authorized" | "unknown" | "accepted"; at: string } };
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i, digest = /^[a-f0-9]{64}$/;
const terminal = new Set(["succeeded", "failed", "cancelled", "rejected"]);
const hash = (value: string) => createHash("sha256").update(value).digest("hex");
const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
const row = (value: unknown): Record<string, unknown> => value && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : {};
const fail = (reason: string): never => { throw new Error("S6_READY_VIDEO_DENIED: " + reason); };

/** Also usable offline on the actual formal-adoption snapshot, before a real
 * binding exists. This precheck does not itself authorize a provider request. */
export function readyS6Frame(snapshot: Snapshot): ReadyVideoFrame {
  const ordered = snapshot.entities.filter(e => e.type === "shot" && snapshot.boardItems.some(item => item.entityId === e.id)).sort((a, b) => Number(a.properties?.shotNumber) - Number(b.properties?.shotNumber));
  if (ordered.length !== 6 || ordered.some((s, i) => Number(s.properties?.shotNumber) !== i + 1)) return fail("six numbered original shots required");
  const target = ordered[5], selected = snapshot.takes.filter(t => t.entityId === target.id && t.selected && snapshot.assets.some(a => a.id === t.assetId && ["image/png", "image/jpeg"].includes(a.mimeType ?? "")));
  if (selected.length !== 1) return fail("one selected original S6 image required");
  const take = selected[0], asset = snapshot.assets.find(a => a.id === take.assetId) as Snapshot["assets"][number] & { sha256?: string };
  if (!asset?.sha256 || !digest.test(asset.sha256) || take.provenance?.sha256 !== asset.sha256 || !digest.test(String(take.provenance.filmStageSourceDigest)) || take.provenance.filmStagePolicy !== "image.start" || filmImageReviewFor(snapshot, take, filmImageSourceFresh(snapshot, take)).imageReview !== "approved") return fail("selected S6 first frame must be approved and canonically fresh");
  const compiled = compileFilmProjectShot(snapshotToProject(snapshot).project, target.id, "video"), goal = requireFilmCompiledPrompt(compiled);
  return { targetId: target.id, takeId: take.id, assetId: asset.id, sha256: asset.sha256, sourceDigest: String(take.provenance.filmStageSourceDigest), goal, goalSHA256: hash(goal), sourceSHA256: hash(compiled.sourceDigest) };
}

export function readyS6Source(snapshot: Snapshot, binding: ReferenceBindingRow, model: string, briefDigest: string): ReadyVideoSource {
  const frame = readyS6Frame(snapshot), spec = binding.spec;
  if (model !== "MiniMax-H3" || !digest.test(briefDigest) || !uuid.test(binding.id) || binding.revision < 1 || !Number.isSafeInteger(binding.revision) || spec.sourceEntityId !== frame.targetId || spec.targetEntityId !== frame.targetId || spec.takeId !== frame.takeId || spec.role !== "firstFrame" || spec.versionPolicy !== "fixed" || spec.status !== "confirmed" || spec.polarity !== "include" || spec.range.kind !== "whole") return fail("exact H3 fixed confirmed first-frame binding required");
  const refs = { bindingId: binding.id, bindingRevision: binding.revision, takeId: frame.takeId, assetId: frame.assetId, sha256: frame.sha256 };
  return { ...frame, bindingId: binding.id, bindingRevision: binding.revision, model, briefDigest, referencesSHA256: hash(JSON.stringify(refs)) };
}

function validSource(source: ReadyVideoSource): boolean {
  const refs = { bindingId: source.bindingId, bindingRevision: source.bindingRevision, takeId: source.takeId, assetId: source.assetId, sha256: source.sha256 };
  return [source.targetId, source.takeId, source.assetId, source.bindingId].every(v => uuid.test(v)) && [source.sha256, source.sourceDigest, source.goalSHA256, source.sourceSHA256, source.referencesSHA256, source.briefDigest].every(v => digest.test(v)) && source.model === "MiniMax-H3" && Number.isSafeInteger(source.bindingRevision) && source.bindingRevision > 0 && !!source.goal && hash(source.goal) === source.goalSHA256 && hash(JSON.stringify(refs)) === source.referencesSHA256;
}

export function readyS6VideoContextMatches(manifest: ReadyS6VideoManifest, current: ReadyVideoContext): boolean {
  if (manifest.schemaVersion !== 1 || manifest.completed !== false || manifest.projectId !== current.projectId || manifest.branchId !== current.branchId || !uuid.test(current.projectId) || !uuid.test(current.branchId) || !Number.isFinite(Date.parse(manifest.intentAt)) || current.orderedShotIds.length !== 6 || new Set(current.orderedShotIds).size !== 6 || !current.orderedShotIds.every(id => uuid.test(id)) || current.source.targetId !== current.orderedShotIds[5] || !validSource(current.source) || !same(manifest.source, current.source)) return false;
  if (![19, 20].includes(manifest.originalImageRuns.length) || new Set(manifest.originalImageRuns.map(r => r.runId)).size !== manifest.originalImageRuns.length || manifest.unresolved.length !== 3 || new Set(manifest.unresolved.map(r => r.runId)).size !== 3 || !same(manifest.unresolved.map(r => r.targetId), current.orderedShotIds.slice(1, 4))) return false;
  if (current.runs.some(r => r.projectId !== current.projectId || r.branchId !== current.branchId || !uuid.test(r.id)) || new Set(current.runs.map(r => r.id)).size !== current.runs.length) return false;
  const images = current.runs.filter(r => r.modality === "image"), expected = manifest.originalImageRuns.map(r => r.runId).sort();
  if (!same(images.map(r => r.id).sort(), expected)) return false;
  for (const frozen of manifest.originalImageRuns) {
    const actual = images.find(r => r.id === frozen.runId);
    if (!actual || !digest.test(frozen.bodySHA256) || actual.bodyHash !== frozen.bodySHA256 || hash(JSON.stringify(actual.body)) !== actual.bodyHash || actual.body.id !== actual.id || actual.body.projectId !== current.projectId || actual.body.branchId !== current.branchId || actual.body.modality !== "image" || actual.body.targetObjectId !== actual.targetId || actual.state !== frozen.state) return false;
  }
  const unknown = current.runs.filter(r => r.state === "waiting_external" || r.state === "unknown");
  for (const frozen of manifest.unresolved) {
    const actual = unknown.find(r => r.id === frozen.runId);
    if (!actual || frozen.state !== "waiting_external" || actual.state !== frozen.state || actual.targetId !== frozen.targetId || actual.modality !== "image" || actual.phase !== "keyframe" || actual.bodyHash !== frozen.bodySHA256 || actual.reason !== frozen.reason || !actual.reason?.startsWith("PROVIDER_OUTCOME_UNKNOWN:") || actual.artifactRefs?.length || !expected.includes(frozen.runId)) return false;
  }
  const ownId = manifest.intent?.runId;
  if (unknown.some(r => !manifest.unresolved.some(old => old.runId === r.id) && r.id !== ownId)) return false;
  if (manifest.s5RepairRunId !== current.s5RepairRunId || (images.length === 20) !== !!current.s5RepairRunId) return false;
  if (current.s5RepairRunId) { const repair = images.find(r => r.id === current.s5RepairRunId); if (!repair || repair.targetId !== current.orderedShotIds[4] || repair.phase !== "keyframe" || !terminal.has(repair.state)) return false; }
  const videos = current.runs.filter(r => r.modality === "video");
  if (videos.length !== (ownId && videos.some(r => r.id === ownId) ? 1 : 0) || videos.some(r => r.id !== ownId)) return false;
  if (ownId && (!uuid.test(ownId) || expected.includes(ownId) || !manifest.intent?.body || hash(JSON.stringify(manifest.intent.body)) !== manifest.intent.bodySHA256)) return false;
  return current.runs.filter(r => !terminal.has(r.state)).every(r => manifest.unresolved.some(old => old.runId === r.id) || r.id === ownId) && current.runs.filter(r => !terminal.has(r.state)).length <= 4;
}

export function freezeReadyS6Video(current: ReadyVideoContext, intentAt: string): ReadyS6VideoManifest {
  const manifest: ReadyS6VideoManifest = { schemaVersion: 1, completed: false, projectId: current.projectId, branchId: current.branchId, intentAt, originalImageRuns: current.runs.filter(r => r.modality === "image").map(r => ({ runId: r.id, bodySHA256: r.bodyHash, state: r.state })), unresolved: current.orderedShotIds.slice(1, 4).map(targetId => { const r = current.runs.find(r => r.targetId === targetId && r.state === "waiting_external"); if (!r?.reason) return fail("three exact unresolved keyframes required"); return { runId: r.id, targetId, bodySHA256: r.bodyHash, state: "waiting_external", reason: r.reason }; }), source: structuredClone(current.source), ...(current.s5RepairRunId ? { s5RepairRunId: current.s5RepairRunId } : {}) };
  if (!readyS6VideoContextMatches(manifest, current) || current.runs.some(r => r.modality === "video")) return fail("original images/unknown slots/readiness differ");
  return manifest;
}

function exactRequest(body: Record<string, unknown>, current: ReadyVideoContext): boolean {
  const source = current.source, video = row(body.video), budget = row(body.budget), refs = body.referenceInputs;
  return Object.keys(body).every(k => ["id", "sessionId", "projectId", "branchId", "targetObjectId", "goal", "modality", "mode", "budget", "video", "referenceInputs", "expectedReferenceModel", "expectedBriefDigest"].includes(k)) && uuid.test(String(body.id)) && (body.sessionId === undefined || uuid.test(String(body.sessionId))) && body.projectId === current.projectId && body.branchId === current.branchId && body.targetObjectId === source.targetId && body.modality === "video" && body.mode === "delegate" && body.goal === source.goal && body.expectedReferenceModel === source.model && body.expectedBriefDigest === source.briefDigest && same(refs, [{ bindingId: source.bindingId, expectedRevision: source.bindingRevision }]) && video.durationSeconds === 5 && video.resolution === "768P" && video.ratio === "adaptive" && Object.keys(video).every(k => ["durationSeconds", "resolution", "ratio"].includes(k)) && budget.maxSteps === 1 && budget.maxVideos === 1 && budget.maxImages === 0 && budget.maxAudio === 0 && budget.maxOutputTokens === 500 && budget.maxDurationSeconds === 900 && Object.keys(budget).every(k => ["maxSteps", "maxVideos", "maxImages", "maxAudio", "maxOutputTokens", "maxDurationSeconds"].includes(k));
}

export function admitsReadyS6Video(manifest: ReadyS6VideoManifest | undefined, current: ReadyVideoContext, body: Record<string, unknown>, explicitlyEnabled: boolean): boolean {
  return explicitlyEnabled && !!manifest && !manifest.intent && readyS6VideoContextMatches(manifest, current) && exactRequest(body, current) && !current.runs.some(r => r.id === body.id || r.modality === "video") && current.runs.filter(r => !terminal.has(r.state)).length === 3;
}

export function recordReadyS6VideoIntent(manifest: ReadyS6VideoManifest, current: ReadyVideoContext, body: Record<string, unknown>, at: string): ReadyS6VideoManifest {
  if (!Number.isFinite(Date.parse(at)) || !admitsReadyS6Video(manifest, current, body, true)) return fail("new dispatch is not authorized");
  return { ...structuredClone(manifest), intent: { runId: String(body.id), body: structuredClone(body), bodySHA256: hash(JSON.stringify(body)), phase: "prepared", at } };
}

/** After writing prepared, consume once in the same live process. Persist the
 * returned dispatch-authorized manifest before the one POST. Never call this on
 * a reloaded prepared intent; its absent receipt may mean another tab sent it. */
export function authorizeReadyS6VideoDispatch(manifest: ReadyS6VideoManifest, current: ReadyVideoContext, newlyPreparedInThisProcess: boolean): ReadyS6VideoManifest {
  const intent = manifest.intent;
  if (!newlyPreparedInThisProcess || !intent || intent.phase !== "prepared" || !readyS6VideoContextMatches(manifest, current) || !exactRequest(intent.body, current) || current.runs.some(r => r.modality === "video")) return fail("reload/duplicate/source drift requires original-ID GET");
  return { ...structuredClone(manifest), intent: { ...structuredClone(intent), phase: "dispatch-authorized" } };
}

/** Reconciliation never consults edited current canon to authorize a second
 * generation. A typed accepted-ticket inputs journal stays owned by the caller;
 * this helper only returns the original GET path, never an inputs POST. */
export function readyS6OriginalGetPath(manifest: ReadyS6VideoManifest, runId: string): string {
  const intent = manifest.intent;
  if (!intent || runId !== intent.runId || !uuid.test(runId) || hash(JSON.stringify(intent.body)) !== intent.bodySHA256 || intent.body.projectId !== manifest.projectId || intent.body.branchId !== manifest.branchId) return fail("only the original frozen Run can be reconciled");
  return `/runtime/runs/${runId}`;
}

/** Small process-local bridge for the runner's existing fsync journal. It has
 * no disk/network implementation. A refreshed process has no live permit and
 * therefore cannot turn a retained intent into a second generation. */
export function createReadyS6VideoDispatchGate() {
  const issued = new WeakSet<ReadyS6VideoManifest>(), allocated = new Set<string>();
  return {
    prepare(manifest: ReadyS6VideoManifest, current: ReadyVideoContext, body: Record<string, unknown>, at: string, enabled: boolean) {
      const scope = `${current.projectId}:${current.branchId}:${current.source.targetId}`;
      if (!enabled || allocated.has(scope)) return fail("one explicit original S6 intent per gate");
      const prepared = recordReadyS6VideoIntent(manifest, current, body, at);
      allocated.add(scope); issued.add(prepared); return prepared;
    },
    claim(prepared: ReadyS6VideoManifest, persistedManifest: ReadyS6VideoManifest, persistedRun: ReadyVideoRun, current: ReadyVideoContext) {
      if (!issued.has(prepared)) return fail("no live permit; read original Run instead");
      issued.delete(prepared); // Even a failed check cannot be used to resend.
      const intent = prepared.intent;
      if (!intent || !same(prepared, persistedManifest) || persistedRun.id !== intent.runId || persistedRun.phase !== "video" || persistedRun.modality !== "video" || persistedRun.state !== "submitting" || persistedRun.projectId !== current.projectId || persistedRun.branchId !== current.branchId || persistedRun.targetId !== current.source.targetId || persistedRun.bodyHash !== intent.bodySHA256 || !same(persistedRun.body, intent.body) || persistedRun.artifactRefs?.length || !current.runs.some(r => same(r, persistedRun))) return fail("complete durable intent and original Run Entry must be read back before POST");
      const withoutUnsentOwnEntry = { ...current, runs: current.runs.filter(r => r.id !== intent.runId) };
      const authorized = authorizeReadyS6VideoDispatch(prepared, withoutUnsentOwnEntry, true);
      return { manifest: authorized, body: structuredClone(intent.body) };
    },
  };
}

import type { ContinuationContext, UntouchedKeyframeItem, UntouchedKeyframeSource } from "./continuity-keyframe-continuation";

export type RejectedKeyframeEvidence = { runId: string; targetId: string; takeId: string; assetId: string; sha256: string; sourceDigest: string; goalSHA256: string; sourceSHA256: string; referencesSHA256: string; referenceAssetIds: string[]; selected: boolean; decision: string; issues: string[] };
export type RejectedKeyframeRepair = {
  schemaVersion: 1; projectId: string; branchId: string; intentAt: string; completed: false;
  originalImageRuns: { runId: string; bodySHA256: string; state: string }[];
  unresolved: { runId: string; targetId: string; bodySHA256: string; state: "waiting_external"; reason: string }[];
  original: RejectedKeyframeEvidence; item: UntouchedKeyframeItem;
  retainedSourceSHA256: { entityId: string; sha256: string }[];
};
export type RejectedKeyframeContext = ContinuationContext & { rejected: RejectedKeyframeEvidence; retainedSourceSHA256: { entityId: string; sha256: string }[] };
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i, digest = /^[a-f0-9]{64}$/;
const terminal = new Set(["succeeded", "failed", "cancelled", "interrupted", "rejected"]);
const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

export function rejectedKeyframeContextMatches(manifest: RejectedKeyframeRepair, current: RejectedKeyframeContext): boolean {
  if (manifest.schemaVersion !== 1 || manifest.completed !== false || manifest.projectId !== current.projectId || manifest.branchId !== current.branchId || !uuid.test(current.projectId) || !uuid.test(current.branchId) || !Number.isFinite(Date.parse(manifest.intentAt)) || current.orderedShotIds.length !== 6 || new Set(current.orderedShotIds).size !== 6 || !current.orderedShotIds.every(id => uuid.test(id)) || manifest.item.targetId !== current.orderedShotIds[4] || manifest.original.targetId !== manifest.item.targetId) return false;
  if (manifest.originalImageRuns.length !== 19 || new Set(manifest.originalImageRuns.map(run => run.runId)).size !== 19 || manifest.unresolved.length !== 3 || new Set(manifest.unresolved.map(run => run.runId)).size !== 3 || !same(manifest.unresolved.map(run => run.targetId), current.orderedShotIds.slice(1, 4))) return false;
  const unknown = current.runs.filter(run => run.state === "waiting_external" || run.state === "unknown");
  if (unknown.length !== 3 || unknown.some(run => !manifest.unresolved.some(original => original.runId === run.id))) return false;
  for (const original of manifest.unresolved) {
    const actual = current.runs.find(run => run.id === original.runId);
    if (!actual || actual.modality !== "image" || actual.phase !== "keyframe" || actual.targetId !== original.targetId || actual.state !== "waiting_external" || original.state !== actual.state || actual.reason !== original.reason || !actual.reason?.startsWith("PROVIDER_OUTCOME_UNKNOWN:") || actual.bodyHash !== original.bodySHA256 || actual.artifactRefs?.length) return false;
  }
  const imageRuns = current.runs.filter(run => run.modality === "image"), expectedIds = manifest.originalImageRuns.map(run => run.runId);
  if (manifest.item.newRunId) expectedIds.push(manifest.item.newRunId);
  if (imageRuns.length > 20 || !same(imageRuns.map(run => run.id).sort(), expectedIds.sort()) || current.runs.some(run => run.projectId !== current.projectId || run.branchId !== current.branchId)) return false;
  for (const original of manifest.originalImageRuns) {
    const run = imageRuns.find(run => run.id === original.runId);
    if (!uuid.test(original.runId) || !digest.test(original.bodySHA256) || !run || run.bodyHash !== original.bodySHA256 || run.state !== original.state || !["succeeded", "waiting_external"].includes(run.state)) return false;
  }
  const refused = current.rejected;
  if (!same(refused, manifest.original) || refused.selected || refused.decision !== "rejected" || !refused.issues.length || refused.issues.some(issue => !issue.trim()) || ![refused.runId, refused.takeId, refused.assetId].every(value => uuid.test(value)) || ![refused.sha256, refused.sourceDigest, refused.goalSHA256, refused.sourceSHA256, refused.referencesSHA256].every(value => digest.test(value))) return false;
  const source = current.sources.find(source => source.targetId === manifest.item.targetId), item = manifest.item;
  if (!source || !same(source, { targetId: item.targetId, goalSHA256: item.goalSHA256, sourceSHA256: item.sourceSHA256, referencesSHA256: item.referencesSHA256, referenceAssetIds: item.referenceAssetIds }) || ![item.goalSHA256, item.sourceSHA256, item.referencesSHA256].every(value => digest.test(value)) || item.goalSHA256 === refused.goalSHA256 || item.sourceSHA256 === refused.sourceSHA256 || item.referencesSHA256 !== refused.referencesSHA256 || !same(item.referenceAssetIds, refused.referenceAssetIds) || item.referenceAssetIds.length !== 2 || new Set(item.referenceAssetIds).size !== 2 || !item.referenceAssetIds.every(value => uuid.test(value))) return false;
  if (manifest.retainedSourceSHA256.length !== 9 || new Set(manifest.retainedSourceSHA256.map(source => source.entityId)).size !== 9 || manifest.retainedSourceSHA256.some(source => source.entityId === item.targetId || !uuid.test(source.entityId) || !digest.test(source.sha256)) || !same(manifest.retainedSourceSHA256, current.retainedSourceSHA256)) return false;
  const targetRuns = imageRuns.filter(run => run.targetId === item.targetId);
  const originalRun = targetRuns.find(run => run.id === refused.runId);
  if (!originalRun || originalRun.state !== "succeeded" || originalRun.phase !== "keyframe" || !originalRun.artifactRefs?.includes(`take:${refused.takeId}`) || targetRuns.length !== (item.newRunId ? 2 : 1)) return false;
  if (item.newRunId) {
    const request = targetRuns.find(run => run.id === item.newRunId);
    if (!uuid.test(item.newRunId) || manifest.originalImageRuns.some(run => run.runId === item.newRunId) || !request || request.phase !== "keyframe" || !item.requestBody || !digest.test(item.requestBodySHA256 ?? "") || request.bodyHash !== item.requestBodySHA256) return false;
  }
  const active = current.runs.filter(run => !terminal.has(run.state));
  return active.length <= 4 && active.every(run => manifest.unresolved.some(original => original.runId === run.id) || run.id === item.newRunId);
}

export function admitsRejectedKeyframeRepair(manifest: RejectedKeyframeRepair | undefined, current: RejectedKeyframeContext, request: UntouchedKeyframeSource & { id: string; imageCapabilityId: unknown }, explicitlyEnabled: boolean): boolean {
  return !!explicitlyEnabled && !!manifest && !manifest.item.newRunId && rejectedKeyframeContextMatches(manifest, current) && uuid.test(request.id) && !current.runs.some(run => run.id === request.id) && request.imageCapabilityId === "image.multireference" && same({ targetId: request.targetId, goalSHA256: request.goalSHA256, sourceSHA256: request.sourceSHA256, referencesSHA256: request.referencesSHA256, referenceAssetIds: request.referenceAssetIds }, { targetId: manifest.item.targetId, goalSHA256: manifest.item.goalSHA256, sourceSHA256: manifest.item.sourceSHA256, referencesSHA256: manifest.item.referencesSHA256, referenceAssetIds: manifest.item.referenceAssetIds }) && current.runs.filter(run => !terminal.has(run.state)).length === 3;
}

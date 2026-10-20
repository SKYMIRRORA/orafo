/** A bounded acceptance-only exception, not a retry policy. The three retained
 * synchronous requests remain unresolved and consume three of four slots. */
export type ContinuationRun = { id: string; modality: string; phase: string; targetId?: string; projectId: string; branchId?: string; state: string; reason?: string; bodyHash: string; artifactRefs?: string[] };
export type UntouchedKeyframeSource = { targetId: string; goalSHA256: string; sourceSHA256: string; referencesSHA256: string; referenceAssetIds: string[] };
export type UntouchedKeyframeItem = UntouchedKeyframeSource & { newRunId?: string; requestBody?: Record<string, unknown>; requestBodySHA256?: string };
export type UntouchedKeyframeContinuation = {
  schemaVersion: 1; projectId: string; branchId: string; intentAt: string;
  originalImageRunIds: string[];
  unresolved: { runId: string; targetId: string; bodySHA256: string; state: "waiting_external"; reason: string }[];
  items: UntouchedKeyframeItem[];
  completed: false;
};
export type ContinuationContext = { projectId: string; branchId: string; orderedShotIds: string[]; runs: ContinuationRun[]; sources: UntouchedKeyframeSource[]; imageCandidateTargetIds: string[] };
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
const digest = /^[a-f0-9]{64}$/;
const terminal = new Set(["succeeded", "failed", "cancelled", "interrupted", "rejected"]);
const uncertain = (run: ContinuationRun) => run.state === "unknown" || run.state === "waiting_external";
const equal = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

export function untouchedKeyframeContextMatches(manifest: UntouchedKeyframeContinuation, current: ContinuationContext): boolean {
  if (manifest.schemaVersion !== 1 || manifest.completed !== false || manifest.projectId !== current.projectId || manifest.branchId !== current.branchId || !uuid.test(current.projectId) || !uuid.test(current.branchId) || !Number.isFinite(Date.parse(manifest.intentAt)) || current.orderedShotIds.length !== 6 || new Set(current.orderedShotIds).size !== 6 || !current.orderedShotIds.every(id => uuid.test(id))) return false;
  if (manifest.items.length !== 2 || !equal(manifest.items.map(item => item.targetId), current.orderedShotIds.slice(4)) || current.sources.length !== 2 || !equal(current.sources.map(source => source.targetId), current.orderedShotIds.slice(4))) return false;
  if (manifest.originalImageRunIds.length !== 17 || new Set(manifest.originalImageRunIds).size !== 17 || !manifest.originalImageRunIds.every(id => uuid.test(id)) || manifest.unresolved.length !== 3 || new Set(manifest.unresolved.map(run => run.runId)).size !== 3 || !equal(manifest.unresolved.map(run => run.targetId), current.orderedShotIds.slice(1, 4))) return false;
  const actualUnknown = current.runs.filter(uncertain);
  if (actualUnknown.length !== 3 || actualUnknown.some(run => !manifest.unresolved.some(original => original.runId === run.id))) return false;
  for (const original of manifest.unresolved) {
    const run = current.runs.find(run => run.id === original.runId);
    if (!run || run.projectId !== current.projectId || run.branchId !== current.branchId || run.phase !== "keyframe" || run.modality !== "image" || run.targetId !== original.targetId || run.state !== "waiting_external" || original.state !== run.state || original.reason !== run.reason || !run.reason.startsWith("PROVIDER_OUTCOME_UNKNOWN:") || !digest.test(original.bodySHA256) || run.bodyHash !== original.bodySHA256 || run.artifactRefs?.length || !manifest.originalImageRunIds.includes(run.id)) return false;
  }
  const newIds = manifest.items.flatMap(item => item.newRunId ? [item.newRunId] : []);
  if (new Set(newIds).size !== newIds.length || newIds.some(id => !uuid.test(id) || manifest.originalImageRunIds.includes(id))) return false;
  const imageRuns = current.runs.filter(run => run.modality === "image");
  const expectedIds = [...manifest.originalImageRunIds, ...newIds].sort();
  if (!equal(imageRuns.map(run => run.id).sort(), expectedIds) || imageRuns.length > 19 || current.runs.some(run => run.projectId !== current.projectId || run.branchId !== current.branchId)) return false;
  for (const [index, item] of manifest.items.entries()) {
    const source = current.sources[index];
    if (![item.goalSHA256, item.sourceSHA256, item.referencesSHA256].every(value => digest.test(value)) || !equal({ targetId: item.targetId, goalSHA256: item.goalSHA256, sourceSHA256: item.sourceSHA256, referencesSHA256: item.referencesSHA256, referenceAssetIds: item.referenceAssetIds }, source) || item.referenceAssetIds.length < 1 || item.referenceAssetIds.length > 3 || new Set(item.referenceAssetIds).size !== item.referenceAssetIds.length || !item.referenceAssetIds.every(id => uuid.test(id))) return false;
    const existing = current.runs.filter(run => run.modality === "image" && run.targetId === item.targetId);
    if (!item.newRunId && (existing.length || current.imageCandidateTargetIds.includes(item.targetId))) return false;
    if (item.newRunId && (existing.length !== 1 || existing[0].id !== item.newRunId || existing[0].phase !== "keyframe" || !item.requestBody || !digest.test(item.requestBodySHA256 ?? "") || existing[0].bodyHash !== item.requestBodySHA256)) return false;
  }
  // No other work may run alongside this exception. Original unknowns retain
  // three slots; a maximum of one new request may hold the fourth.
  const active = current.runs.filter(run => !terminal.has(run.state));
  return active.length <= 4 && active.every(run => manifest.unresolved.some(original => original.runId === run.id) || newIds.includes(run.id));
}

export function admitsUntouchedKeyframe(manifest: UntouchedKeyframeContinuation | undefined, current: ContinuationContext, request: { id: string; targetId: string; goalSHA256: string; sourceSHA256: string; referencesSHA256: string; referenceAssetIds: string[]; imageCapabilityId: unknown }, explicitlyEnabled: boolean): boolean {
  if (!explicitlyEnabled || !manifest || !untouchedKeyframeContextMatches(manifest, current) || !uuid.test(request.id) || current.runs.some(run => run.id === request.id) || request.imageCapabilityId !== "image.multireference") return false;
  const index = manifest.items.findIndex(item => item.targetId === request.targetId), item = manifest.items[index];
  if (!item || item.newRunId || request.goalSHA256 !== item.goalSHA256 || request.sourceSHA256 !== item.sourceSHA256 || request.referencesSHA256 !== item.referencesSHA256 || !equal(request.referenceAssetIds, item.referenceAssetIds)) return false;
  if (current.runs.filter(run => !terminal.has(run.state)).length !== 3) return false;
  // The second untouched shot cannot start until the first original new ID has
  // succeeded. A new unknown never becomes another free slot or a retry.
  return index === 0 || !!manifest.items[0].newRunId && current.runs.find(run => run.id === manifest.items[0].newRunId)?.state === "succeeded";
}

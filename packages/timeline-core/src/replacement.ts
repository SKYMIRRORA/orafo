import type { Clip, Rational, Timeline } from '../../editor-core/src/domain.ts';
import { integer, mulDiv, rational } from './time.ts';
import { validateClip } from './edit.ts';

export interface TimeMapSegment { oldStartTick: number; oldEndTick: number; newStartTick: number; newEndTick: number }
export interface SourceTimeMap { oldTimebase: number; newTimebase: number; segments: TimeMapSegment[]; evidence: string }
export interface ReplacementIssue { usageId: string; code: 'missing-map' | 'invalid-map' | 'map-gap' | 'speed-change' | 'short-source' | 'old-source-range' | 'missing-usage' | 'wrong-take' | 'placeholder' | 'precision' | 'rate-limit'; message: string }
export interface ClipReplacementEntry { usageId: string; before: Clip; after: Clip; preserved: readonly string[] }
export interface ClipReplacementPlan {
  id: string; timelineId: string; baseTimelineRevision: number; oldTakeId: string; newTakeId: string;
  targetUsageIds: string[]; mapping: SourceTimeMap | null; entries: ClipReplacementEntry[]; issues: ReplacementIssue[];
  status: 'ready' | 'needs-alignment';
}
function validateMap(map: SourceTimeMap): void {
  integer(map.oldTimebase); integer(map.newTimebase);
  if (map.oldTimebase <= 0 || map.newTimebase <= 0 || !map.evidence.trim() || !map.segments.length) throw new Error('Mapping needs timebases, segments and evidence');
  let previous: TimeMapSegment | undefined;
  for (const segment of map.segments) {
    for (const tick of Object.values(segment)) integer(tick);
    if (segment.oldStartTick < 0 || segment.newStartTick < 0 || segment.oldEndTick <= segment.oldStartTick || segment.newEndTick <= segment.newStartTick) throw new Error('Source mapping is non-monotonic');
    if (previous && (segment.oldStartTick < previous.oldEndTick || segment.newStartTick < previous.newEndTick)) throw new Error('Source mapping is non-monotonic');
    previous = segment;
  }
}
export function mapSourceTick(map: SourceTimeMap, tick: number): number | null {
  const segment = map.segments.find(item => tick >= item.oldStartTick && tick <= item.oldEndTick);
  return segment ? exactMappedTick(segment, tick) : null;
}
function exactMappedTick(segment: TimeMapSegment, tick: number): number | null {
  const denominator = BigInt(segment.oldEndTick - segment.oldStartTick);
  const numerator = BigInt(segment.newStartTick) * denominator + BigInt(tick - segment.oldStartTick) * BigInt(segment.newEndTick - segment.newStartTick);
  if (numerator % denominator !== 0n) return null;
  const result = Number(numerator / denominator);
  return Number.isSafeInteger(result) ? result : null;
}
/** Integer mapping boundaries must cover the exact source endpoint, including a fractional final tick. */
function sourceEndCeil(clip: Clip): number {
  const denominator = BigInt(clip.timebase) * BigInt(clip.playbackRate.denominator);
  const numerator = BigInt(clip.sourceInTick) * denominator + BigInt(clip.durationTick) * BigInt(clip.sourceTimebase) * BigInt(clip.playbackRate.numerator);
  return integer(Number((numerator + denominator - 1n) / denominator));
}
function scaledRate(rate: Rational, scale: Rational, oldTimebase: number, newTimebase: number): Rational | null {
  let numerator = BigInt(rate.numerator) * BigInt(scale.numerator) * BigInt(oldTimebase);
  let denominator = BigInt(rate.denominator) * BigInt(scale.denominator) * BigInt(newTimebase);
  let a = numerator, b = denominator;
  while (b) { const next = a % b; a = b; b = next; }
  numerator /= a; denominator /= a;
  if (numerator > 1_000_000n || denominator > 1_000_000n) return null;
  return { numerator: Number(numerator), denominator: Number(denominator) };
}
function mapInterval(map: SourceTimeMap, start: number, end: number): { start: number; end: number; scale: Rational } | 'gap' | 'speed' | 'precision' {
  const segments = map.segments.filter(item => item.oldEndTick > start && item.oldStartTick < end);
  if (!segments.length || segments[0]!.oldStartTick > start || segments.at(-1)!.oldEndTick < end) return 'gap';
  let prior: TimeMapSegment | undefined; let scale: Rational | undefined;
  for (const segment of segments) {
    if (prior && (prior.oldEndTick !== segment.oldStartTick || prior.newEndTick !== segment.newStartTick)) return 'gap';
    const next = rational(segment.newEndTick - segment.newStartTick, segment.oldEndTick - segment.oldStartTick);
    if (scale && (scale.numerator !== next.numerator || scale.denominator !== next.denominator)) return 'speed';
    scale = next; prior = segment;
  }
  const first = segments[0]!; const last = segments.at(-1)!;
  const mappedStart = exactMappedTick(first, start);
  if (mappedStart === null) return 'precision';
  return {
    start: mappedStart,
    end: last.newStartTick + mulDiv(end - last.oldStartTick, last.newEndTick - last.newStartTick, last.oldEndTick - last.oldStartTick),
    scale: scale!,
  };
}
/** Selecting a candidate and replacing edited uses are separate decisions. Missing alignment blocks automatic replacement. */
export function createClipReplacementPlan(input: {
  timeline: Timeline; clips: readonly Clip[]; usageIds: readonly string[]; oldTakeId: string; newTakeId: string;
  newDurationTick: number; oldDurationTick?: number; mapping?: SourceTimeMap; transitionHandlesTick?: Readonly<Record<string, number>>; id?: string;
}): ClipReplacementPlan {
  const plan: ClipReplacementPlan = { id: input.id ?? crypto.randomUUID(), timelineId: input.timeline.id, baseTimelineRevision: input.timeline.revision,
    oldTakeId: input.oldTakeId, newTakeId: input.newTakeId, targetUsageIds: [...new Set(input.usageIds)], mapping: structuredClone(input.mapping ?? null), entries: [], issues: [], status: 'needs-alignment' };
  integer(input.newDurationTick); if (input.newDurationTick <= 0) throw new Error('New asset duration must be positive');
  if (input.oldDurationTick !== undefined && integer(input.oldDurationTick) <= 0) throw new Error('Old asset duration must be positive');
  let mapError: string | undefined;
  if (input.mapping) { try { validateMap(input.mapping); } catch (error) { mapError = String(error); } }
  for (const id of plan.targetUsageIds) {
    const fail = (code: ReplacementIssue['code'], message: string) => plan.issues.push({ usageId: id, code, message });
    const clip = input.clips.find(item => item.id === id);
    if (!clip || clip.timelineId !== input.timeline.id) { fail('missing-usage', 'The selected timeline use no longer exists.'); continue; }
    validateClip(clip);
    if (clip.kind === 'placeholder') { fail('placeholder', 'A placeholder needs an explicit materialization plan.'); continue; }
    if (clip.takeId !== input.oldTakeId || input.newTakeId === input.oldTakeId) { fail('wrong-take', 'This use has a different Take or the replacement is identical.'); continue; }
    if (!input.mapping) { fail('missing-map', 'Align old and new source content before replacing edited media.'); continue; }
    if (mapError || clip.sourceTimebase !== input.mapping.oldTimebase) { fail('invalid-map', mapError ?? 'Mapping timebase does not match source.'); continue; }
    if (input.oldDurationTick !== undefined && input.mapping.segments.some(segment => segment.oldEndTick > input.oldDurationTick!)) { fail('old-source-range', 'The complete mapping exceeds the old asset duration.'); continue; }
    if (input.mapping.segments.some(segment => segment.newEndTick > input.newDurationTick)) { fail('short-source', 'The complete mapping exceeds the new asset duration.'); continue; }
    const sourceEnd = sourceEndCeil(clip);
    const mapped = mapInterval(input.mapping, clip.sourceInTick, sourceEnd);
    if (mapped === 'gap') { fail('map-gap', 'A used source interval has no continuous correspondence.'); continue; }
    if (mapped === 'speed') { fail('speed-change', 'The mapping needs variable speed; inspect the alignment before applying.'); continue; }
    if (mapped === 'precision') { fail('precision', 'The mapped source in-point is not an exact integer tick.'); continue; }
    const handle = input.transitionHandlesTick?.[id] ?? 0; integer(handle);
    const withHandles = handle > 0 ? mapInterval(input.mapping, clip.sourceInTick - handle, sourceEnd + handle) : mapped;
    if (typeof withHandles === 'string' || withHandles.start < 0 || withHandles.end > input.newDurationTick || mapped.end > input.newDurationTick) { fail('short-source', 'The new source does not contain the clip and transition handles.'); continue; }
    let missingKey = false;
    const keys = clip.keyframes?.map(key => {
      if (key.anchor !== 'source') return { ...key };
      const tick = mapSourceTick(input.mapping!, key.tick); if (tick === null) missingKey = true;
      return { ...key, tick: tick ?? key.tick };
    });
    if (missingKey) { fail('precision', 'A source-anchored keyframe has no exact correspondence.'); continue; }
    const playbackRate = scaledRate(clip.playbackRate, mapped.scale, input.mapping.oldTimebase, input.mapping.newTimebase);
    if (!playbackRate) { fail('rate-limit', 'The reduced playback ratio exceeds the supported limit.'); continue; }
    const after: Clip = { ...structuredClone(clip), takeId: input.newTakeId, sourceInTick: mapped.start, sourceTimebase: input.mapping.newTimebase, playbackRate, ...(keys ? { keyframes: keys } : {}) };
    plan.entries.push({ usageId: id, before: structuredClone(clip), after, preserved: ['usage identity', 'timeline interval', 'track', 'clip-anchored keyframes', 'timeline-anchored keyframes', 'volume'] });
  }
  plan.status = plan.issues.length || !plan.entries.length ? 'needs-alignment' : 'ready'; return plan;
}
/** Atomic client preview. The server must repeat these checks in its command transaction. */
export function applyClipReplacementPlan(plan: ClipReplacementPlan, timeline: Timeline, current: readonly Clip[]): Clip[] {
  if (plan.status !== 'ready' || plan.issues.length) throw new Error('Replacement still needs alignment');
  if (timeline.id !== plan.timelineId) throw new Error('Wrong timeline');
  for (const entry of plan.entries) {
    const clip = current.find(item => item.id === entry.usageId);
    if (!clip || JSON.stringify(clip) !== JSON.stringify(entry.before)) throw new Error(`Conflict on usage ${entry.usageId}`);
  }
  const replacements = new Map(plan.entries.map(entry => [entry.usageId, entry.after]));
  return current.map(clip => replacements.has(clip.id) ? structuredClone(replacements.get(clip.id)!) : clip);
}

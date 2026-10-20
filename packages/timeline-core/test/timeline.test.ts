import { test } from 'node:test';
import assert from 'node:assert/strict';
import { rational, frameToTick, tickToFrame, splitClip, trimClip, slipClip, timelineEditContext, snapTimelineTick, snapTimelineMove, timelineToSource, rippleDelete, insertClip, overwriteClip, createClipReplacementPlan, applyClipReplacementPlan, compileRenderPlan, activeClipsAt, captionsToSrt } from '../src/index.ts';
import type { Clip, Timeline, Track } from '../src/index.ts';
const timeline: Timeline = { id: 'tl', revision: 4, timebase: 1000, frameRate: { numerator: 25, denominator: 1 } };
const clip = (id = 'clip1'): Clip => ({ id, timelineId: 'tl', entityId: 'shot', takeId: 'take-old', kind: 'media', trackId: 'v', startTick: 10000, sourceInTick: 5000, durationTick: 3000, sourceTimebase: 1000, timebase: 1000, playbackRate: rational(1, 1), volume: 1, revision: 2 });
const tracks: Track[] = [{ id: 'v', timelineId: 'tl', name: 'Picture', kind: 'video', order: 0, revision: 1 }, { id: 'm', timelineId: 'tl', name: 'Music', kind: 'music', order: 1, locked: true, revision: 1 }];

test('Long NTSC timeline converts frames exactly without accumulated floating seconds', () => {
  const fps = rational(30000, 1001); const tick = frameToTick(108000, fps, 90000);
  assert.equal(tick, 324324000); assert.equal(tickToFrame(tick, fps, 90000), 108000);
});
test('Atomic edits freeze downstream usage revisions and affected tracks only', () => {
  const first = { ...clip(), startTick: 0 }; const second = { ...clip('second'), startTick: 6000 }; const music = { ...clip('music'), trackId: 'm' };
  const context = timelineEditContext([first, second, music], tracks, { operation: 'insert', clip: { ...clip('incoming'), startTick: 1000 } });
  assert.deepEqual(context.expectedRevisions, { clip1: 2, second: 2, v: 1 });
  assert.deepEqual(context.scope.usageIds, ['clip1', 'second']);
  assert.equal(context.preview.clips.find(c => c.id === 'music'), music);
  assert.throws(() => timelineEditContext([first, music], tracks, { operation: 'rippleDelete', startTick: 1000, endTick: 2000, trackIds: ['m'] }), /locked/);
});
test('Rational trim/split reject lossy boundaries, source extension and slip preserve media correspondence', () => {
  const third = { ...clip(), playbackRate: rational(1, 3) };
  assert.throws(() => splitClip(third, 11000, 'right'), /boundary/);
  assert.equal(splitClip(third, 11002, 'right')[1].sourceInTick, 5334);
  const extended = trimClip(clip(), 9000, 14000); assert.equal(extended.sourceInTick, 4000); assert.equal(extended.durationTick, 5000);
  assert.throws(() => trimClip({ ...clip(), sourceInTick: 0 }, 9000, 13000), /before/);
  const slipped = slipClip(clip(), 2000); assert.equal(slipped.startTick, 10000); assert.equal(slipped.durationTick, 3000);
});
test('Drag snapping prefers nearby usage/playhead boundaries and otherwise quantizes frames', () => {
  assert.equal(snapTimelineTick(997, [1000, 5000], 80), 1000);
  assert.equal(snapTimelineTick(2103, [1000], 80), 2120);
  assert.equal(snapTimelineTick(-50, [], 80), 0);
  assert.equal(snapTimelineMove(2968.75, 3000, [0, 6000], 125), 3000, 'Neighbor edge wins over closer frame rounding');
});
test('Splitting a speed-adjusted clip preserves source correspondence and usage identity', () => {
  const original = { ...clip(), playbackRate: rational(2, 1) }; const [left, right] = splitClip(original, 11500, 'clip2');
  assert.equal(left.id, 'clip1'); assert.equal(right.sourceInTick, 8000); assert.equal(left.durationTick + right.durationTick, original.durationTick);
  assert.equal(timelineToSource(right, 13000), timelineToSource(original, 13000));
});
test('CV09/V01: old source 5–8s maps to new source 0–3s; only selected repeated usage changes', () => {
  const first = clip(); const second = { ...clip('clip2'), startTick: 30000 };
  const plan = createClipReplacementPlan({ timeline, clips: [first, second], usageIds: ['clip2'], oldTakeId: 'take-old', newTakeId: 'take-new', newDurationTick: 3000, mapping: { oldTimebase: 1000, newTimebase: 1000, evidence: 'User-confirmed edit source correspondence', segments: [{ oldStartTick: 5000, oldEndTick: 8000, newStartTick: 0, newEndTick: 3000 }] } });
  assert.equal(plan.status, 'ready'); const updated = applyClipReplacementPlan(plan, { ...timeline, revision: 6 }, [first, second]);
  assert.equal(updated[0], first); assert.equal(updated[1]!.takeId, 'take-new'); assert.equal(updated[1]!.sourceInTick, 0); assert.equal(updated[1]!.startTick, 30000);
});
test('Replacement blocks missing/non-monotonic mapping and transition handle shortage', () => {
  const input = { timeline, clips: [clip()], usageIds: ['clip1'], oldTakeId: 'take-old', newTakeId: 'take-new', newDurationTick: 3000 };
  assert.equal(createClipReplacementPlan(input).issues[0]!.code, 'missing-map');
  const mapping = { oldTimebase: 1000, newTimebase: 1000, evidence: 'alignment', segments: [{ oldStartTick: 5000, oldEndTick: 8000, newStartTick: 0, newEndTick: 3000 }] };
  assert.equal(createClipReplacementPlan({ ...input, mapping, transitionHandlesTick: { clip1: 200 } }).issues[0]!.code, 'short-source');
  assert.equal(createClipReplacementPlan({ ...input, mapping: { ...mapping, segments: [{ ...mapping.segments[0]!, newEndTick: -1 }] } }).issues[0]!.code, 'invalid-map');
});
test('AI15: concurrent edit to target blocks apply; unrelated music edits survive', () => {
  const target = clip(); const music = { ...clip('music'), trackId: 'm' }; const mapping = { oldTimebase: 1000, newTimebase: 1000, evidence: 'alignment', segments: [{ oldStartTick: 5000, oldEndTick: 8000, newStartTick: 0, newEndTick: 3000 }] };
  const plan = createClipReplacementPlan({ timeline, clips: [target], usageIds: ['clip1'], oldTakeId: 'take-old', newTakeId: 'new', newDurationTick: 3000, mapping });
  assert.throws(() => applyClipReplacementPlan(plan, timeline, [{ ...target, durationTick: 2500 }]));
  assert.equal(applyClipReplacementPlan(plan, timeline, [target, music])[1], music);
});
test('Source keyframes map, clip-local and timeline keyframes keep their anchors', () => {
  const target = { ...clip(), keyframes: [{ id: 'a', property: 'volume' as const, anchor: 'source' as const, tick: 6000, value: 1 }, { id: 'b', property: 'opacity' as const, anchor: 'clip' as const, tick: 1000, value: 1 }] };
  const plan = createClipReplacementPlan({ timeline, clips: [target], usageIds: ['clip1'], oldTakeId: 'take-old', newTakeId: 'new', newDurationTick: 3000, mapping: { oldTimebase: 1000, newTimebase: 1000, evidence: 'alignment', segments: [{ oldStartTick: 5000, oldEndTick: 8000, newStartTick: 0, newEndTick: 3000 }] } });
  assert.equal(plan.entries[0]!.after.keyframes![0]!.tick, 1000); assert.equal(plan.entries[0]!.after.keyframes![1]!.tick, 1000);
});
test('Explicit ripple delete preserves locked music and trims crossing picture', () => {
  const picture = { ...clip(), startTick: 0, sourceInTick: 0, durationTick: 10000 }; const music = { ...picture, id: 'music', trackId: 'm' };
  const result = rippleDelete([picture, music], 2000, 4000, ['v', 'm'], tracks, () => 'split');
  assert.equal(result.clips.find(item => item.id === 'music'), music);
  assert.equal(result.clips.find(item => item.id === 'split')!.startTick, 2000); assert.equal(result.clips.find(item => item.id === 'split')!.sourceInTick, 4000);
});
test('Insert and overwrite produce different explicit edit previews', () => {
  const old = { ...clip(), startTick: 0, sourceInTick: 0, durationTick: 10000 }; const incoming = { ...old, id: 'insert', startTick: 3000, durationTick: 2000 };
  const inserted = insertClip([old], incoming, tracks, () => 'split'); const overwritten = overwriteClip([old], incoming, tracks, () => 'split');
  assert.equal(Math.max(...inserted.clips.map(item => item.startTick + item.durationTick)), 12000);
  assert.equal(Math.max(...overwritten.clips.map(item => item.startTick + item.durationTick)), 10000);
});
test('RenderPlan allows labelled animatic placeholders but blocks final delivery', () => {
  const placeholder: Clip = { ...clip(), takeId: undefined, kind: 'placeholder', startTick: 0 };
  const base = { timeline, tracks, clips: [placeholder], takes: [], assets: [], width: 1920, height: 1080 };
  assert.equal(compileRenderPlan(base).issues[0]!.severity, 'error');
  const preview = compileRenderPlan({ ...base, stage: 'animatic' }); assert.equal(preview.issues[0]!.severity, 'warning'); assert.equal(preview.frameCount, 75);
  assert.equal(activeClipsAt(preview, 2999).length, 1); assert.equal(activeClipsAt(preview, 3000).length, 0);
  const muted = { ...preview, tracks: preview.tracks.map(track => ({ ...track, muted: true })) };
  assert.equal(activeClipsAt(muted, 1000).length, 1, 'Muting a picture track removes sound, not its image');
});
test('Caption export converts rational timeline ticks to SRT milliseconds', () => {
  assert.equal(captionsToSrt([{ id: 'c', startTick: 90090, endTick: 180180, timebase: 90000, text: '原始对白', revision: 1 }]), '1\n00:00:01,001 --> 00:00:02,002\n原始对白\n');
});
test('Mapping a clip starting after an inserted source gap chooses the correct segment side', () => {
  const target = { ...clip(), sourceInTick: 5000, durationTick: 2000 };
  const plan = createClipReplacementPlan({ timeline, clips: [target], usageIds: ['clip1'], oldTakeId: 'take-old', newTakeId: 'new', newDurationTick: 10000, mapping: { oldTimebase: 1000, newTimebase: 1000, evidence: 'known insertion', segments: [{ oldStartTick: 0, oldEndTick: 5000, newStartTick: 0, newEndTick: 5000 }, { oldStartTick: 5000, oldEndTick: 7000, newStartTick: 8000, newEndTick: 10000 }] } });
  assert.equal(plan.status, 'ready'); assert.equal(plan.entries[0]!.after.sourceInTick, 8000);
});

test('Replacement rejects fractional mapped in-points instead of advertising a rounded server-rejected edit', () => {
  const target = { ...clip(), sourceInTick: 1000, durationTick: 1000 };
  const plan = createClipReplacementPlan({ timeline, clips: [target], usageIds: [target.id], oldTakeId: target.takeId!, newTakeId: 'new', oldDurationTick: 3000, newDurationTick: 2000,
    mapping: { oldTimebase: 1000, newTimebase: 1000, evidence: 'precise correspondence', segments: [{ oldStartTick: 0, oldEndTick: 3000, newStartTick: 0, newEndTick: 2000 }] } });
  assert.equal(plan.status, 'needs-alignment'); assert.equal(plan.issues[0]!.code, 'precision'); assert.equal(plan.entries.length, 0);
});

test('Full old and new correspondence ranges must fit their registered assets, even when the used interval fits', () => {
  const target = { ...clip(), sourceInTick: 1000, durationTick: 1000 };
  const input = { timeline, clips: [target], usageIds: [target.id], oldTakeId: target.takeId!, newTakeId: 'new', oldDurationTick: 3000, newDurationTick: 3000,
    mapping: { oldTimebase: 1000, newTimebase: 1000, evidence: 'full bounds', segments: [{ oldStartTick: 0, oldEndTick: 4000, newStartTick: 0, newEndTick: 4000 }] } };
  assert.equal(createClipReplacementPlan(input).issues[0]!.code, 'old-source-range');
  assert.equal(createClipReplacementPlan({ ...input, oldDurationTick: 4000 }).issues[0]!.code, 'short-source');
});

test('A fractional final source tick must be covered, and reduced rate must fit the server limit', () => {
  const target = { ...clip(), sourceInTick: 0, durationTick: 1000, playbackRate: rational(1, 3) };
  const input = { timeline, clips: [target], usageIds: [target.id], oldTakeId: target.takeId!, newTakeId: 'new', newDurationTick: 4000 };
  const mapping = (end: number) => ({ oldTimebase: 1000, newTimebase: 1000, evidence: 'exact range', segments: [{ oldStartTick: 0, oldEndTick: end, newStartTick: 0, newEndTick: end }] });
  assert.equal(createClipReplacementPlan({ ...input, mapping: mapping(333) }).issues[0]!.code, 'map-gap');
  assert.equal(createClipReplacementPlan({ ...input, mapping: mapping(334) }).status, 'ready');
  const fast = { ...target, durationTick: 1, playbackRate: rational(1, 1) };
  const limited = createClipReplacementPlan({ ...input, clips: [fast], newDurationTick: 1_000_001, mapping: { ...mapping(1), segments: [{ oldStartTick: 0, oldEndTick: 1, newStartTick: 0, newEndTick: 1_000_001 }] } });
  assert.equal(limited.issues[0]!.code, 'rate-limit');
});

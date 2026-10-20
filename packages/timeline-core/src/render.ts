import type { Asset, Caption, Clip, Take, Timeline, Track } from '../../editor-core/src/domain.ts';
import { convertTicks, frameToTick, integer, tickToFrame } from './time.ts';
import { timelineToSource, validateClip } from './edit.ts';
export interface RenderIssue { code: string; usageId?: string; message: string; severity: 'error' | 'warning' }
export interface RenderPlan {
  schemaVersion: 1; timelineId: string; timelineRevision: number; timebase: number; frameRate: Timeline['frameRate'];
  width: number; height: number; durationTick: number; frameCount: number; stage: 'animatic' | 'final';
  tracks: Track[]; clips: Clip[]; captions: Caption[];
  assets: { usageId: string; takeId: string; assetId: string; sha256: string; url: string; mimeType: string }[];
  gaps: { trackId: string; startTick: number; endTick: number; fill: 'black' | 'silence' }[];
  issues: RenderIssue[];
}
export function compileRenderPlan(input: {
  timeline: Timeline; tracks: readonly Track[]; clips: readonly Clip[]; captions?: readonly Caption[];
  takes: readonly Take[]; assets: readonly Asset[]; width: number; height: number; stage?: 'animatic' | 'final';
}): RenderPlan {
  integer(input.width); integer(input.height); if (input.width <= 0 || input.height <= 0) throw new Error('Invalid output size');
  const plan: RenderPlan = { schemaVersion: 1, timelineId: input.timeline.id, timelineRevision: input.timeline.revision, timebase: input.timeline.timebase,
    frameRate: { ...input.timeline.frameRate }, width: input.width, height: input.height, durationTick: 0, frameCount: 0,
    stage: input.stage ?? 'final', tracks: structuredClone([...input.tracks].sort((a, b) => a.order - b.order)), clips: [], captions: structuredClone([...(input.captions ?? [])]), assets: [], gaps: [], issues: [] };
  const takes = new Map(input.takes.map(take => [take.id, take])); const assets = new Map(input.assets.map(asset => [asset.id, asset]));
  for (const clip of input.clips) {
    const error = (code: string, message: string) => plan.issues.push({ code, usageId: clip.id, message, severity: 'error' });
    try { validateClip(clip); } catch (problem) { error('invalid-clip', String(problem)); continue; }
    if (clip.timelineId !== plan.timelineId || clip.timebase !== plan.timebase) { error('wrong-timeline', 'Clip timeline or timebase differs from render revision.'); continue; }
    if (!plan.tracks.some(track => track.id === clip.trackId)) { error('missing-track', 'Clip references a missing track.'); continue; }
    plan.durationTick = Math.max(plan.durationTick, clip.startTick + clip.durationTick); plan.clips.push(structuredClone(clip));
    if (clip.kind === 'placeholder') { plan.issues.push({ code: 'placeholder', usageId: clip.id, message: 'This segment has not been produced.', severity: plan.stage === 'final' ? 'error' : 'warning' }); continue; }
    const take = takes.get(clip.takeId!); const asset = take ? assets.get(take.assetId) : undefined;
    if (!take || !asset) { error('missing-media', 'A pinned Take or original asset is missing.'); continue; }
    if (take.entityId !== clip.entityId) { error('wrong-entity', 'Take belongs to a different creative object.'); continue; }
    if (!asset.sha256 || !asset.url) { error('unmanaged-media', 'Asset has not been finalized with a checksum and media location.'); continue; }
    if (!asset.mimeType.startsWith('image/') && asset.durationMs > 0 && timelineToSource(clip, clip.startTick + clip.durationTick) > convertTicks(asset.durationMs, 1000, clip.sourceTimebase)) error('source-too-short', 'Source interval exceeds actual probed media duration.');
    plan.assets.push({ usageId: clip.id, takeId: take.id, assetId: asset.id, sha256: asset.sha256, url: asset.url, mimeType: asset.mimeType });
  }
  for (const caption of plan.captions) {
    if (caption.startTick < 0 || caption.endTick <= caption.startTick || !Number.isSafeInteger(caption.startTick) || !Number.isSafeInteger(caption.endTick) || !Number.isSafeInteger(caption.timebase) || caption.timebase <= 0) { plan.issues.push({ code: 'invalid-caption', message: `Caption ${caption.id} has invalid timing.`, severity: 'error' }); continue; }
    if (convertTicks(caption.endTick, caption.timebase, plan.timebase) > plan.durationTick) plan.issues.push({ code: 'caption-past-end', message: `Caption ${caption.id} runs past the picture.`, severity: 'warning' });
  }
  for (const track of plan.tracks) {
    let cursor = 0; const clips = plan.clips.filter(clip => clip.trackId === track.id).sort((a, b) => a.startTick - b.startTick);
    for (const clip of clips) {
      if (clip.startTick > cursor) plan.gaps.push({ trackId: track.id, startTick: cursor, endTick: clip.startTick, fill: ['video', 'image'].includes(track.kind) ? 'black' : 'silence' });
      cursor = Math.max(cursor, clip.startTick + clip.durationTick);
    }
    if (cursor < plan.durationTick) plan.gaps.push({ trackId: track.id, startTick: cursor, endTick: plan.durationTick, fill: ['video', 'image'].includes(track.kind) ? 'black' : 'silence' });
  }
  plan.clips.sort((a, b) => a.startTick - b.startTick || a.id.localeCompare(b.id));
  plan.frameCount = tickToFrame(plan.durationTick, plan.frameRate, plan.timebase, 'ceil'); return plan;
}
export function activeClipsAt(plan: RenderPlan, tick: number): Clip[] {
  integer(tick); const order = new Map(plan.tracks.map(track => [track.id, track.order]));
  return plan.clips.filter(clip => {
    const track = plan.tracks.find(track => track.id === clip.trackId);
    return tick >= clip.startTick && tick < clip.startTick + clip.durationTick && (!track?.muted || ['video', 'image'].includes(track.kind));
  }).sort((a, b) => (order.get(a.trackId) ?? 0) - (order.get(b.trackId) ?? 0));
}
export function sampleFrameTick(plan: RenderPlan, frame: number): number { return frameToTick(frame, plan.frameRate, plan.timebase); }
function captionTimestamp(tick: number, timebase: number, separator: string): string {
  const ms = convertTicks(tick, timebase, 1000); const seconds = Math.floor(ms / 1000);
  return `${[Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60].map(value => String(value).padStart(2, '0')).join(':')}${separator}${String(ms % 1000).padStart(3, '0')}`;
}
export function captionsToSrt(captions: readonly Caption[]): string { return [...captions].sort((a, b) => a.startTick / a.timebase - b.startTick / b.timebase).map((cue, index) => `${index + 1}\n${captionTimestamp(cue.startTick, cue.timebase, ',')} --> ${captionTimestamp(cue.endTick, cue.timebase, ',')}\n${cue.text.replace(/\r/g, '')}\n`).join('\n'); }
export function captionsToVtt(captions: readonly Caption[]): string { return `WEBVTT\n\n${[...captions].sort((a, b) => a.startTick / a.timebase - b.startTick / b.timebase).map(cue => `${cue.id}\n${captionTimestamp(cue.startTick, cue.timebase, '.')} --> ${captionTimestamp(cue.endTick, cue.timebase, '.')}\n${cue.text.replace(/\r/g, '')}\n`).join('\n')}`; }

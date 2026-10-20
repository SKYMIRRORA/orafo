import type { Clip, Track, TimelineEdit } from '../../editor-core/src/domain.ts';
import { integer, mulDiv } from './time.ts';
import { validateClipAudioFades, cropClipAudioFades } from './audioFades.ts';
export function validateClip(clip: Clip): void {
  for (const field of ['startTick', 'sourceInTick', 'durationTick', 'timebase', 'sourceTimebase'] as const) integer(clip[field], field);
  if (clip.startTick < 0 || clip.sourceInTick < 0 || clip.durationTick <= 0 || clip.timebase <= 0 || clip.sourceTimebase <= 0) throw new Error(`Invalid clip range ${clip.id}`);
  if (clip.playbackRate.numerator <= 0 || clip.playbackRate.denominator <= 0) throw new Error('Playback rate must be positive');
  integer(clip.playbackRate.numerator); integer(clip.playbackRate.denominator);
  if (!Number.isFinite(clip.volume) || clip.volume < 0 || clip.volume > 4) throw new Error('Clip volume must be between 0 and 4');
  if (clip.kind === 'media' && !clip.takeId) throw new Error('Media clip must reference a Take');
  if (clip.kind === 'placeholder' && clip.takeId) throw new Error('Placeholder cannot reference a fabricated Take');
  validateClipAudioFades(clip);
}
/** Source ticks at a timeline position, accounting for timebases and speed. */
export function timelineToSource(clip: Clip, timelineTick: number): number {
  validateClip(clip); return clip.sourceInTick + mulDiv(timelineTick - clip.startTick,
    integer(clip.sourceTimebase * clip.playbackRate.numerator), integer(clip.timebase * clip.playbackRate.denominator));
}
export function sourceToTimeline(clip: Clip, sourceTick: number): number {
  validateClip(clip); return clip.startTick + mulDiv(sourceTick - clip.sourceInTick,
    integer(clip.timebase * clip.playbackRate.denominator), integer(clip.sourceTimebase * clip.playbackRate.numerator));
}
function assertUnlocked(clip: Clip, tracks: readonly Track[]): void { const track=tracks.find(track => track.id === clip.trackId); if(track?.locked) throw new Error('Track is locked'); if(clip.audioFades!=null&&track&&track.kind!=='audio')throw new Error('声音淡入淡出仅支持独立音频轨。'); }
/** Editing cannot silently round a source boundary at fractional playback rates. */
function exactSourceBoundary(clip: Clip, tick: number): number {
  const numerator = BigInt(integer(tick - clip.startTick)) * BigInt(clip.sourceTimebase) * BigInt(clip.playbackRate.numerator);
  const denominator = BigInt(clip.timebase) * BigInt(clip.playbackRate.denominator);
  if (numerator % denominator !== 0n) throw new Error('Source boundary needs a different tick or playback rate');
  const value = integer(clip.sourceInTick + Number(numerator / denominator));
  if (value < 0) throw new Error('Source boundary is before the original media');
  return value;
}
export function splitClip(clip: Clip, atTick: number, rightId: string, tracks: readonly Track[] = []): [Clip, Clip] {
  validateClip(clip); assertUnlocked(clip, tracks); integer(atTick);
  if (!rightId || rightId === clip.id || atTick <= clip.startTick || atTick >= clip.startTick + clip.durationTick) throw new Error('Split must be inside clip with a new usage ID');
  const local = atTick - clip.startTick;
  const left = { ...structuredClone(clip), durationTick: local, fadeOutTick: 0 };
  const right = { ...structuredClone(clip), id: rightId, startTick: atTick, sourceInTick: exactSourceBoundary(clip, atTick), durationTick: clip.durationTick - local, revision: 0, fadeInTick: 0 };
  if(clip.audioFades!=null){left.audioFades=cropClipAudioFades(clip,0,local);right.audioFades=cropClipAudioFades(clip,local,clip.durationTick-local);}
  if (clip.keyframes) {
    left.keyframes = clip.keyframes.filter(key => key.anchor !== 'clip' || key.tick <= local);
    right.keyframes = clip.keyframes.filter(key => key.anchor !== 'clip' || key.tick >= local).map(key => key.anchor === 'clip' ? { ...key, id: `${rightId}:${key.id}`, tick: key.tick - local } : { ...key, id: `${rightId}:${key.id}` });
  }
  return [left, right];
}
export function trimClip(clip: Clip, startTick: number, endTick: number, tracks: readonly Track[] = []): Clip {
  validateClip(clip); assertUnlocked(clip, tracks); integer(startTick); integer(endTick);
  if (startTick < 0 || endTick <= startTick) throw new Error('Trim requires a nonempty timeline range');
  const shift = startTick - clip.startTick;
  return { ...structuredClone(clip), startTick, durationTick: endTick - startTick, sourceInTick: exactSourceBoundary(clip, startTick),
    ...(clip.audioFades!=null?{audioFades:cropClipAudioFades(clip,shift,endTick-startTick)}:{}),
    keyframes: clip.keyframes?.filter(key => key.anchor !== 'clip' || (key.tick >= shift && key.tick <= endTick - clip.startTick)).map(key => key.anchor === 'clip' ? { ...key, tick: key.tick - shift } : key) };
}
export function slipClip(clip: Clip, sourceInTick: number, tracks: readonly Track[] = []): Clip {
  validateClip(clip); assertUnlocked(clip, tracks); integer(sourceInTick); if (sourceInTick < 0) throw new Error('Source cannot start before original media');
  return { ...structuredClone(clip), sourceInTick };
}
export function moveClip(clip: Clip, startTick: number, trackId: string = clip.trackId, tracks: readonly Track[] = []): Clip {
  validateClip(clip); assertUnlocked(clip, tracks); assertUnlocked({ ...clip, trackId }, tracks); integer(startTick); if (startTick < 0) throw new Error('Cannot move before timeline start');
  return { ...structuredClone(clip), startTick, trackId };
}
export interface EditPreview { clips: Clip[]; changedUsageIds: string[]; removedUsageIds: string[]; gaps: { trackId: string; startTick: number; endTick: number }[] }
/** Ripple is explicit per track. Crossing clips are trimmed/split; locked tracks remain unchanged. */
export function rippleDelete(clips: readonly Clip[], startTick: number, endTick: number, trackIds: readonly string[], tracks: readonly Track[] = [], newId: () => string = () => crypto.randomUUID()): EditPreview {
  integer(startTick); integer(endTick); if (startTick < 0 || endTick <= startTick) throw new Error('Invalid deletion range');
  const length = endTick - startTick; const removedUsageIds: string[] = []; const changedUsageIds: string[] = []; const output: Clip[] = [];
  for (const clip of clips) {
    validateClip(clip);
    if (!trackIds.includes(clip.trackId) || tracks.find(track => track.id === clip.trackId)?.locked) { output.push(clip); continue; }
    const end = clip.startTick + clip.durationTick;
    if (end <= startTick) { output.push(clip); continue; }
    changedUsageIds.push(clip.id);
    if (clip.startTick >= endTick) output.push(moveClip(clip, clip.startTick - length));
    else if (clip.startTick >= startTick && end <= endTick) removedUsageIds.push(clip.id);
    else if (clip.startTick < startTick && end > endTick) {
      output.push(trimClip(clip, clip.startTick, startTick));
      const right = trimClip(clip, endTick, end); output.push({ ...right, id: newId(), startTick, revision: 0 });
    } else if (clip.startTick < startTick) output.push(trimClip(clip, clip.startTick, startTick));
    else output.push({ ...trimClip(clip, endTick, end), startTick });
  }
  return { clips: output, changedUsageIds, removedUsageIds, gaps: [] };
}
export function insertClip(clips: readonly Clip[], incoming: Clip, tracks: readonly Track[] = [], newId: () => string = () => crypto.randomUUID()): EditPreview {
  validateClip(incoming); assertUnlocked(incoming, tracks);
  if (clips.some(clip => clip.id === incoming.id)) throw new Error('Usage ID already exists');
  const output: Clip[] = []; const changedUsageIds: string[] = [];
  for (const clip of clips) {
    if (clip.trackId !== incoming.trackId || clip.startTick + clip.durationTick <= incoming.startTick) { output.push(clip); continue; }
    if (clip.timebase !== incoming.timebase) throw new Error('Timeline clip timebases must agree');
    changedUsageIds.push(clip.id);
    if (clip.startTick < incoming.startTick) { const [left, right] = splitClip(clip, incoming.startTick, newId()); output.push(left, moveClip(right, right.startTick + incoming.durationTick)); }
    else output.push(moveClip(clip, clip.startTick + incoming.durationTick));
  }
  output.push(incoming); return { clips: output, changedUsageIds: [...changedUsageIds, incoming.id], removedUsageIds: [], gaps: [] };
}
export function overwriteClip(clips: readonly Clip[], incoming: Clip, tracks: readonly Track[] = [], newId: () => string = () => crypto.randomUUID()): EditPreview {
  validateClip(incoming); assertUnlocked(incoming, tracks); if (clips.some(clip => clip.id === incoming.id)) throw new Error('Usage ID already exists');
  const output: Clip[] = []; const changedUsageIds: string[] = []; const removedUsageIds: string[] = [];
  const start = incoming.startTick; const end = start + incoming.durationTick;
  for (const clip of clips) {
    const clipEnd = clip.startTick + clip.durationTick;
    if (clip.trackId !== incoming.trackId || clipEnd <= start || clip.startTick >= end) { output.push(clip); continue; }
    changedUsageIds.push(clip.id);
    if (clip.startTick < start) output.push(trimClip(clip, clip.startTick, start));
    if (clipEnd > end) { const right = trimClip(clip, end, clipEnd); output.push({ ...right, id: clip.startTick < start ? newId() : clip.id }); }
    if (clip.startTick >= start && clipEnd <= end) removedUsageIds.push(clip.id);
  }
  return { clips: [...output, incoming], changedUsageIds: [...changedUsageIds, incoming.id], removedUsageIds, gaps: [] };
}
export function planTimelineEdit(clips: readonly Clip[], tracks: readonly Track[], edit: TimelineEdit, newId: () => string = () => crypto.randomUUID()): EditPreview {
  if (edit.operation === 'insert') return insertClip(clips, { ...edit.clip, revision: 0 }, tracks, newId);
  if (edit.operation === 'overwrite') return overwriteClip(clips, { ...edit.clip, revision: 0 }, tracks, newId);
  if (edit.operation === 'rippleDelete') {
    if (tracks.some(track => edit.trackIds.includes(track.id) && track.locked)) throw new Error('Track is locked');
    return rippleDelete(clips, edit.startTick, edit.endTick, edit.trackIds, tracks, newId);
  }
  if (!('usageId' in edit)) throw new Error('Usage ID required');
  const target = clips.find(clip => clip.id === edit.usageId); if (!target) throw new Error('Usage not found'); assertUnlocked(target, tracks);
  let output: Clip[] = [];
  if (edit.operation === 'split') output = splitClip(target, edit.atTick, newId(), tracks);
  if (edit.operation === 'trim') output = [trimClip(target, edit.startTick, edit.endTick, tracks)];
  if (edit.operation === 'slip') output = [slipClip(target, edit.sourceInTick, tracks)];
  if (edit.operation === 'move') output = [moveClip(target, edit.startTick, edit.trackId, tracks)];
  return { clips: [...clips.filter(clip => clip.id !== target.id), ...output], changedUsageIds: [target.id, ...output.filter(clip => clip.id !== target.id).map(clip => clip.id)], removedUsageIds: edit.operation === 'delete' ? [target.id] : [], gaps: [] };
}
export function snapTimelineTick(tick: number, targets: readonly number[], tolerance: number, frameTick = 40): number {
  let best = Math.max(0, Math.round(tick / frameTick) * frameTick); let distance = tolerance;
  for (const candidate of targets) { const delta = Math.abs(candidate - tick); if (candidate >= 0 && delta <= distance) { best = candidate; distance = delta; } }
  return Math.round(best);
}
/** Semantic edges win over frame rounding; either end of a moved usage may snap. */
export function snapTimelineMove(startTick: number, durationTick: number, targets: readonly number[], tolerance: number, frameTick = 40): number {
  let best: number | undefined; let distance = tolerance;
  for (const target of targets) for (const candidate of [target, target - durationTick]) {
    const delta = Math.abs(candidate - startTick);
    if (candidate >= 0 && delta <= distance) { best = candidate; distance = delta; }
  }
  return best === undefined ? Math.max(0, Math.round(startTick / frameTick) * frameTick) : Math.round(best);
}
/** Freeze only affected usages and both source/destination tracks before sending an atomic command. */
export function timelineEditContext(clips: readonly Clip[], tracks: readonly Track[], edit: TimelineEdit) {
  const preview = planTimelineEdit(clips, tracks, edit);
  const affected = clips.filter(clip => preview.changedUsageIds.includes(clip.id) || preview.removedUsageIds.includes(clip.id));
  const trackIds = new Set(affected.map(clip => clip.trackId));
  if (edit.operation === 'move' && edit.trackId) trackIds.add(edit.trackId);
  if (edit.operation === 'rippleDelete') edit.trackIds.forEach(id => trackIds.add(id));
  if ('clip' in edit) trackIds.add(edit.clip.trackId);
  const expectedRevisions: Record<string, number> = Object.fromEntries(affected.map(clip => [clip.id, clip.revision]));
  for (const id of trackIds) { const track = tracks.find(item => item.id === id); if (!track) throw new Error('Track not found'); expectedRevisions[id] = track.revision; }
  const entityIds = [...new Set([...affected.map(clip => clip.entityId), ...('clip' in edit ? [edit.clip.entityId] : [])])];
  return { preview, expectedRevisions, scope: { entityIds, usageIds: affected.map(clip => clip.id) } };
}

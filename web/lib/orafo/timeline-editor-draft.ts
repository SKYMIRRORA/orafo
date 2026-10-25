import { draftObject, draftString } from './editor-draft';
import type { FilmTimelineView, TimelineCaption, TimelineClip, TimelineTrack } from './timeline';

export type TimelineSelection = { kind: 'picture' | 'narration' | 'caption'; id: string };
export type TimelineFormBaseline = { clip: TimelineClip | null; caption: TimelineCaption | null; track: TimelineTrack | null };
export type TimelineFormDraft = {
  selected: TimelineSelection | null; baseline: TimelineFormBaseline | null;
  tick: number; showPicture: boolean; startSeconds: number; endSeconds: number;
  volume: number; fadeIn: number; fadeOut: number; captionText: string;
};
export type TimelineToolsDraft = {
  selectedTake: string; trackId: string; sourceIn: number; sourceOut: number; start: number;
  clipId: string; moveTo: number; slipTo: number; basis: string; materialOpen: boolean;
};
const finite = (value: unknown): value is number => typeof value === 'number' && Number.isFinite(value);
const id = (value: unknown): value is string => draftString(value, 1000);
function clipValue(value: unknown): TimelineClip | null {
  if (!draftObject(value) || !id(value.id) || !id(value.entityId) || !id(value.trackId) || !['media', 'placeholder'].includes(value.kind as string)) return null;
  if (!['startTick', 'durationTick', 'sourceInTick', 'volume'].every(key => finite(value[key]))) return null;
  if (['revision', 'trackRevision', 'timebase', 'sourceTimebase'].some(key => value[key] !== undefined && !finite(value[key]))) return null;
  if (value.takeId !== undefined && !id(value.takeId)) return null;
  if (value.playbackRate !== undefined && (!draftObject(value.playbackRate) || !finite(value.playbackRate.numerator) || !finite(value.playbackRate.denominator))) return null;
  if (value.audioFades !== undefined && (!draftObject(value.audioFades) || !finite(value.audioFades.fadeInTick) || !finite(value.audioFades.fadeOutTick))) return null;
  return {
    id: value.id, entityId: value.entityId, trackId: value.trackId, kind: value.kind as TimelineClip['kind'],
    startTick: value.startTick as number, durationTick: value.durationTick as number, sourceInTick: value.sourceInTick as number, volume: value.volume as number,
    ...Object.fromEntries(['takeId', 'revision', 'trackRevision', 'timebase', 'sourceTimebase'].filter(key => value[key] !== undefined).map(key => [key, value[key]])),
    ...(value.playbackRate ? { playbackRate: { numerator: (value.playbackRate as Record<string, number>).numerator, denominator: (value.playbackRate as Record<string, number>).denominator } } : {}),
    ...(value.audioFades ? { audioFades: { fadeInTick: (value.audioFades as Record<string, number>).fadeInTick, fadeOutTick: (value.audioFades as Record<string, number>).fadeOutTick } } : {}),
  };
}
function captionValue(value: unknown): TimelineCaption | null {
  if (!draftObject(value) || !id(value.id) || !draftString(value.text, 500_000) || !['startTick', 'endTick', 'revision'].every(key => finite(value[key]))) return null;
  return { id: value.id, text: value.text, startTick: value.startTick as number, endTick: value.endTick as number, revision: value.revision as number };
}
function trackValue(value: unknown): TimelineTrack | null {
  if (!draftObject(value) || !id(value.id) || ['kind', 'name'].some(key => value[key] !== undefined && !id(value[key])) || ['order', 'revision'].some(key => value[key] !== undefined && !finite(value[key])) || ['locked', 'muted'].some(key => value[key] !== undefined && typeof value[key] !== 'boolean')) return null;
  return { id: value.id, ...Object.fromEntries(['kind', 'name', 'order', 'revision', 'locked', 'muted'].filter(key => value[key] !== undefined).map(key => [key, value[key]])) };
}
function baselineValue(value: unknown): TimelineFormBaseline | null {
  if (!draftObject(value)) return null;
  const clip = value.clip === null ? null : clipValue(value.clip), caption = value.caption === null ? null : captionValue(value.caption), track = value.track === null ? null : trackValue(value.track);
  if (value.clip !== null && !clip || value.caption !== null && !caption || value.track !== null && !track || !!clip === !!caption) return null;
  if (clip && track && track.id !== clip.trackId) return null;
  return { clip, caption, track };
}
export function emptyTimelineForm(): TimelineFormDraft {
  return { selected: null, baseline: null, tick: 0, showPicture: true, startSeconds: 0, endSeconds: 0, volume: 1, fadeIn: 0, fadeOut: 0, captionText: '' };
}
/** Whitelist fields only: local input never includes commands, previews or approval. */
export function parseTimelineFormDraft(value: unknown): TimelineFormDraft | null {
  if (!draftObject(value) || !['tick', 'startSeconds', 'endSeconds', 'volume', 'fadeIn', 'fadeOut'].every(key => finite(value[key])) || typeof value.showPicture !== 'boolean' || !draftString(value.captionText, 500_000)) return null;
  let selected: TimelineSelection | null = null;
  if (value.selected !== null) {
    if (!draftObject(value.selected) || !id(value.selected.id) || !['picture', 'narration', 'caption'].includes(value.selected.kind as string)) return null;
    selected = { id: value.selected.id, kind: value.selected.kind as TimelineSelection['kind'] };
  }
  const baseline = value.baseline === null ? null : baselineValue(value.baseline);
  if (value.baseline !== null && !baseline) return null;
  if (selected ? !baseline || (selected.kind === 'caption' ? baseline.caption?.id : baseline.clip?.id) !== selected.id : baseline !== null) return null;
  return { selected, baseline, tick: value.tick as number, showPicture: value.showPicture, startSeconds: value.startSeconds as number, endSeconds: value.endSeconds as number, volume: value.volume as number, fadeIn: value.fadeIn as number, fadeOut: value.fadeOut as number, captionText: value.captionText };
}
export function timelineSelectionBaseline(view: FilmTimelineView, selected: TimelineSelection | null): TimelineFormBaseline | null {
  if (!selected) return null;
  if (selected.kind === 'caption') {
    const caption = view.captions.find(item => item.id === selected.id);
    return caption ? { clip: null, caption: captionValue(caption), track: null } : null;
  }
  const clip = (selected.kind === 'picture' ? view.picture : view.narration).find(item => item.id === selected.id);
  if (!clip) return null;
  return { clip: clipValue(clip), caption: null, track: view.tracks?.find(track => track.id === clip.trackId) ? trackValue(view.tracks.find(track => track.id === clip.trackId)) : null };
}
export function timelineFieldsFor(baseline: TimelineFormBaseline) {
  const item = baseline.clip ?? baseline.caption!;
  return { startSeconds: item.startTick / 1000, endSeconds: ('durationTick' in item ? item.startTick + item.durationTick : item.endTick) / 1000, volume: baseline.clip?.volume ?? 1, fadeIn: (baseline.clip?.audioFades?.fadeInTick ?? 0) / 1000, fadeOut: (baseline.clip?.audioFades?.fadeOutTick ?? 0) / 1000, captionText: baseline.caption?.text ?? '' };
}
export function timelineFieldsMatch(draft: TimelineFormDraft, baseline: TimelineFormBaseline | null) {
  if (!baseline) return !draft.selected;
  const fields = timelineFieldsFor(baseline);
  return (Object.keys(fields) as (keyof typeof fields)[]).every(key => draft[key] === fields[key]);
}
export function timelineFormConflict(draft: TimelineFormDraft, view: FilmTimelineView) {
  return !!draft.selected && JSON.stringify(draft.baseline) !== JSON.stringify(timelineSelectionBaseline(view, draft.selected));
}
export function parseTimelineToolsDraft(value: unknown): TimelineToolsDraft | null {
  if (!draftObject(value) || !['selectedTake', 'trackId', 'clipId'].every(key => id(value[key])) || !draftString(value.basis, 1_000_000) || !['sourceIn', 'sourceOut', 'start', 'moveTo', 'slipTo'].every(key => finite(value[key])) || typeof value.materialOpen !== 'boolean') return null;
  return { selectedTake: value.selectedTake as string, trackId: value.trackId as string, clipId: value.clipId as string, sourceIn: value.sourceIn as number, sourceOut: value.sourceOut as number, start: value.start as number, moveTo: value.moveTo as number, slipTo: value.slipTo as number, basis: value.basis, materialOpen: value.materialOpen };
}

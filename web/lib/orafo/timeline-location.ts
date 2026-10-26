import type { FilmTimelineView } from './timeline';

export type TimelineUsageLocation = { usageId: string; takeId: string; revision: number };
export type TimelineLocationRequest = TimelineUsageLocation & { requestId: string };

/** A source link addresses one persisted usage, never the first matching Take. */
export function resolveTimelineUsageLocation(view: FilmTimelineView, location: TimelineUsageLocation) {
  if (!location.usageId || !location.takeId || !Number.isSafeInteger(location.revision) || location.revision < 1) return null;
  const all = [...view.picture.map(clip => ({ kind: 'picture' as const, clip })), ...view.narration.map(clip => ({ kind: 'narration' as const, clip }))];
  const matches = all.filter(row => row.clip.id === location.usageId);
  if (matches.length !== 1) return null;
  const { kind, clip } = matches[0];
  if (clip.kind !== 'media' || clip.takeId !== location.takeId || clip.revision !== location.revision || !Number.isSafeInteger(clip.startTick) || clip.startTick < 0 || !Number.isSafeInteger(clip.durationTick) || clip.durationTick < 1 || !Number.isSafeInteger(clip.startTick + clip.durationTick) || clip.timebase !== 1000) return null;
  return { kind, id: clip.id, startTick: clip.startTick };
}

import { namedId } from "./caption";
import type { PlannedCommand } from "./diff";
import { assertFilm600Assembly, type Film600Coverage } from "./film-600-coverage";

const NARRATION_NAME = "orafo/film-narration/v1";

export type TimelineShot = { id: string; duration: number; kind?: string; title?: string; notes?: string };
export type TimelineTrack = { id: string; kind?: string; name?: string; order?: number; revision?: number; locked?: boolean; muted?: boolean };
export type TimelineCaption = { id: string; startTick: number; endTick: number; text: string; revision: number };
export type TimelineSpeech = { shotId: string; takeId: string; durationMs: number };
export type TimelineMedia = { shotId: string; takeId: string; mimeType: string; durationMs?: number };
export type TimelineMaterial = { takeId: string; entityId: string; mimeType: string; durationMs?: number; title?: string; assetId?: string; selected?: boolean; sourceRunId?: string };
export type TimelineSource = { url: string; mimeType: string; durationMs?: number };

export type TimelineClip = {
  id: string;
  entityId: string;
  kind: "media" | "placeholder";
  trackId: string;
  startTick: number;
  durationTick: number;
  sourceInTick: number;
  volume: number;
  takeId?: string;
  revision?: number;
  trackRevision?: number;
  timebase?: number;
  sourceTimebase?: number;
  playbackRate?: { numerator: number; denominator: number };
  audioFades?: { fadeInTick: number; fadeOutTick: number };
};

export type FilmTimelineInput = {
  coverage?: Film600Coverage;
  shots: TimelineShot[];
  tracks: TimelineTrack[];
  clips?: TimelineClip[];
  captions?: TimelineCaption[];
  speech?: TimelineSpeech[];
  media?: TimelineMedia[];
  sources?: Record<string, TimelineSource>;
  materials?: TimelineMaterial[];
};

export type FilmAssembly = {
  picture: TimelineClip[];
  narration: TimelineClip[];
  captions: TimelineCaption[];
};

export type FilmTimelineView = FilmAssembly & {
  durationTick: number;
  titles: Record<string, string>;
  shots: TimelineShot[];
  media: TimelineMedia[];
  sources?: Record<string, TimelineSource>;
  tracks?: TimelineTrack[];
  materials?: TimelineMaterial[];
};

function filmShots(shots: TimelineShot[]) {
  return shots.filter((shot) => shot.kind !== "poster" && shot.id);
}

function ticksOf(seconds: number) {
  if (!Number.isFinite(seconds) || seconds <= 0) return null;
  const tick = Math.round(seconds * 1000);
  if (!Number.isSafeInteger(tick) || tick < 1 || tick > 3_600_000) return null;
  return tick;
}

function pickTrack(tracks: TimelineTrack[], kind: string, name: string) {
  const matches = tracks.filter((track) => track.kind === kind && track.id);
  return matches.find((track) => track.name === name) ?? matches.slice().sort((left, right) => (left.order ?? 0) - (right.order ?? 0) || left.id.localeCompare(right.id))[0] ?? null;
}

function pictureOf(clips: TimelineClip[], shotId: string, trackId: string) {
  const found = clips.filter((clip) => clip.trackId === trackId && clip.entityId === shotId);
  return found.find((clip) => clip.id === shotId) ?? found.slice().sort((left, right) => left.startTick - right.startTick || left.id.localeCompare(right.id))[0] ?? null;
}

function narrationOf(clips: TimelineClip[], shotId: string, trackId: string, narrationId: string | null) {
  const found = clips.filter((clip) => clip.trackId === trackId && clip.entityId === shotId);
  return (narrationId ? found.find((clip) => clip.id === narrationId) : undefined) ?? found.slice().sort((left, right) => left.startTick - right.startTick || left.id.localeCompare(right.id))[0] ?? null;
}

function speechFor(shotId: string, speech: TimelineSpeech[] | undefined) {
  return speech?.find((item) => item.shotId === shotId && item.takeId && Number.isSafeInteger(item.durationMs) && item.durationMs > 0) ?? null;
}

function mediaFor(shotId: string, media: TimelineMedia[] | undefined) {
  const item = media?.find((entry) => entry.shotId === shotId && entry.takeId);
  if (!item) return null;
  if (item.mimeType.startsWith("image/")) return { takeId: item.takeId, durationTick: null as number | null };
  if (item.mimeType.startsWith("video/") && Number.isSafeInteger(item.durationMs) && (item.durationMs ?? 0) > 0) return { takeId: item.takeId, durationTick: item.durationMs ?? 0 };
  return null;
}

function placePicture(shot: TimelineShot, startTick: number, durationTick: number, trackId: string, media: TimelineMedia[] | undefined, occupied: Set<string>): TimelineClip | null {
  if (occupied.has(shot.id)) return null;
  const adopted = mediaFor(shot.id, media);
  if (!adopted) {
    return { id: shot.id, entityId: shot.id, kind: "placeholder", trackId, startTick, durationTick, sourceInTick: 0, volume: 1 };
  }
  const fitted = adopted.durationTick == null ? durationTick : Math.min(durationTick, adopted.durationTick);
  if (!Number.isSafeInteger(fitted) || fitted < 1) return null;
  return { id: shot.id, entityId: shot.id, kind: "media", trackId, takeId: adopted.takeId, startTick, durationTick: fitted, sourceInTick: 0, volume: 1 };
}

// Existing clips keep their start and duration. A later assembly does not pack them again.
export function assembleFilmTimeline(input: FilmTimelineInput): FilmAssembly | null {
  const video = pickTrack(input.tracks, "video", "画面");
  if (!video) return null;
  const audio = pickTrack(input.tracks, "audio", "声音");
  const clips = input.clips ?? [];
  const occupied = new Set(clips.map((clip) => clip.id));
  const shots = filmShots(input.shots);
  const picture: TimelineClip[] = [];
  let cursor = 0;
  for (const shot of shots) {
    const durationTick = ticksOf(shot.duration);
    if (durationTick == null) return null;
    const next = cursor + durationTick;
    if (!Number.isSafeInteger(next)) return null;
    const existing = pictureOf(clips, shot.id, video.id);
    if (existing) {
      const adopted = mediaFor(shot.id, input.media);
      if (existing.kind === "placeholder" && adopted) {
        if (adopted.durationTick != null && existing.sourceInTick + existing.durationTick > adopted.durationTick) return null;
        picture.push({ ...existing, kind: "media", takeId: adopted.takeId });
      } else picture.push(existing);
    }
    else {
      const created = placePicture(shot, cursor, durationTick, video.id, input.media, occupied);
      if (created) {
        picture.push(created);
        occupied.add(created.id);
      }
    }
    cursor = next;
  }
  const narration: TimelineClip[] = [];
  if (audio) {
    for (const shot of shots) {
      const narrationId = namedId(shot.id, NARRATION_NAME);
      const existing = narrationOf(clips, shot.id, audio.id, narrationId);
      if (existing) {
        narration.push(existing);
        continue;
      }
      const spoken = speechFor(shot.id, input.speech);
      const pictureClip = picture.find((clip) => clip.entityId === shot.id);
      if (!spoken || !narrationId || !pictureClip || occupied.has(narrationId)) continue;
      narration.push({
        id: narrationId,
        entityId: shot.id,
        kind: "media",
        trackId: audio.id,
        takeId: spoken.takeId,
        startTick: pictureClip.startTick,
        durationTick: spoken.durationMs,
        sourceInTick: 0,
        volume: 1,
      });
      occupied.add(narrationId);
    }
  }
  return { picture, narration, captions: input.captions ?? [] };
}

function upsertCommand(clip: TimelineClip): PlannedCommand {
  const payload: Record<string, unknown> = {
    id: clip.id,
    entityId: clip.entityId,
    kind: clip.kind,
    trackId: clip.trackId,
    startTick: clip.startTick,
    sourceInTick: clip.sourceInTick,
    durationTick: clip.durationTick,
    sourceTimebase: 1000,
    timebase: 1000,
    playbackRate: clip.playbackRate ?? { numerator: 1, denominator: 1 },
    volume: clip.volume,
  };
  if (clip.kind === "media" && clip.takeId) payload.takeId = clip.takeId;
  return { type: "clip.upsert", payload, entityIds: [clip.entityId], expected: {}, refetchAfter: true };
}

export function filmAssemblyCommands(input: FilmTimelineInput): PlannedCommand[] | null {
  assertFilm600Assembly(input.coverage, input);
  const assembled = assembleFilmTimeline(input);
  if (!assembled) return null;
  const clips = input.clips ?? [];
  const known = new Set(clips.map((clip) => clip.id));
  const shotIds = new Set(filmShots(input.shots).map((shot) => shot.id));
  const deletes = clips
    .filter((clip) => clip.kind === "placeholder" && clip.entityId && !shotIds.has(clip.entityId) && clip.revision != null)
    .slice()
    .sort((left, right) => left.id.localeCompare(right.id))
    .flatMap((clip) => {
      const command = deleteClipCommand(clip);
      return command ? [command] : [];
    });
  const creates = [...assembled.picture, ...assembled.narration].filter((clip) => !known.has(clip.id)).map((clip) => upsertCommand(clip));
  const promotions = assembled.picture.flatMap(clip => {
    const previous = clips.find(existing => existing.id === clip.id);
    if (!previous || previous.kind !== "placeholder" || clip.kind !== "media" || previous.revision == null) return [];
    return [{ ...upsertCommand(clip), usageIds: [clip.id], expected: { [clip.id]: previous.revision } }];
  });
  return [...deletes, ...creates, ...promotions];
}

export function presentFilmTimeline(input: FilmTimelineInput): FilmTimelineView | null {
  const video = pickTrack(input.tracks, "video", "画面");
  if (!video) return null;
  const clips = input.clips ?? [];
  const byTime = (left: TimelineClip, right: TimelineClip) => left.startTick - right.startTick || left.id.localeCompare(right.id);
  const pictureTracks = new Set(input.tracks.filter(track => track.kind === "video" || track.kind === "image").map(track => track.id));
  const soundTracks = new Set(input.tracks.filter(track => track.kind === "audio").map(track => track.id));
  // Viewing a saved sequence never assembles, promotes placeholders, or restores deleted usages.
  const picture = clips.filter(clip => pictureTracks.has(clip.trackId)).sort(byTime);
  const narration = clips.filter(clip => soundTracks.has(clip.trackId)).sort(byTime);
  const captions = input.captions ?? [];
  const ends = [...picture, ...narration].map((clip) => clip.startTick + clip.durationTick);
  for (const caption of captions) ends.push(caption.endTick);
  const titles: Record<string, string> = {};
  for (const shot of filmShots(input.shots)) if (shot.title) titles[shot.id] = shot.title;
  for (const material of input.materials ?? []) if (material.title && !titles[material.entityId]) titles[material.entityId] = material.title;
  return { picture, narration, captions, durationTick: Math.max(1000, ...ends, 0), titles, shots: input.shots, tracks: input.tracks, materials: input.materials ?? [], media: input.media ?? [], ...(input.sources ? { sources: input.sources } : {}) };
}

export function shotAtPlayhead(clips: { entityId: string; startTick: number; durationTick: number }[], playheadTick: number) {
  if (!Number.isFinite(playheadTick)) return null;
  let found: { entityId: string; startTick: number } | null = null;
  for (const clip of clips) {
    if (playheadTick < clip.startTick || playheadTick >= clip.startTick + clip.durationTick) continue;
    if (!found || clip.startTick < found.startTick) found = clip;
  }
  return found?.entityId ?? null;
}

export function trimFilmClip(clips: TimelineClip[], usageId: string, startTick: number, endTick: number) {
  if (!Number.isSafeInteger(startTick) || !Number.isSafeInteger(endTick) || startTick < 0 || endTick <= startTick) return null;
  const index = clips.findIndex((clip) => clip.id === usageId);
  if (index < 0) return null;
  const next = clips.slice();
  next[index] = { ...clips[index], startTick, durationTick: endTick - startTick };
  return next;
}

function whole(value: number | undefined): value is number {
  return Number.isSafeInteger(value);
}

function editExpected(clip: TimelineClip, destination?: { id: string; revision?: number }): Record<string, number> | null {
  if (!whole(clip.revision) || !whole(clip.trackRevision)) return null;
  const expected: Record<string, number> = { [clip.id]: clip.revision, [clip.trackId]: clip.trackRevision };
  if (destination && destination.id !== clip.trackId) {
    if (!whole(destination.revision)) return null;
    expected[destination.id] = destination.revision;
  }
  return expected;
}

function usageEdit(clip: TimelineClip, payload: Record<string, unknown>): PlannedCommand | null {
  const expected = editExpected(clip);
  if (!expected) return null;
  return {
    type: "timeline.edit",
    payload,
    entityIds: [clip.entityId],
    usageIds: [clip.id],
    expected,
    refetchAfter: true,
  };
}

export function trimCommand(clip: TimelineClip, startTick: number, endTick: number) {
  if (!Number.isSafeInteger(startTick) || !Number.isSafeInteger(endTick) || startTick < 0 || endTick <= startTick) return null;
  return usageEdit(clip, { operation: "trim", usageId: clip.id, startTick, endTick });
}

export function splitCommand(clip: TimelineClip, atTick: number) {
  if (!Number.isSafeInteger(atTick) || atTick <= clip.startTick || atTick >= clip.startTick + clip.durationTick) return null;
  return usageEdit(clip, { operation: "split", usageId: clip.id, atTick });
}

export function deleteClipCommand(clip: TimelineClip) {
  return usageEdit(clip, { operation: "delete", usageId: clip.id });
}

export function volumeCommand(clip: TimelineClip, volume: number): PlannedCommand | null {
  if (clip.revision == null || !Number.isFinite(volume) || volume < 0 || volume > 4) return null;
  if (clip.kind === "media" && !clip.takeId) return null;
  if ((clip.timebase ?? 1000) !== 1000 || (clip.sourceTimebase ?? 1000) !== 1000) return null;
  const rate = clip.playbackRate ?? { numerator: 1, denominator: 1 };
  if (!Number.isSafeInteger(rate.numerator) || !Number.isSafeInteger(rate.denominator) || rate.numerator <= 0 || rate.denominator <= 0) return null;
  const payload: Record<string, unknown> = {
    id: clip.id,
    entityId: clip.entityId,
    kind: clip.kind,
    trackId: clip.trackId,
    startTick: clip.startTick,
    sourceInTick: clip.sourceInTick,
    durationTick: clip.durationTick,
    sourceTimebase: 1000,
    timebase: 1000,
    playbackRate: rate,
    volume,
  };
  if (clip.kind === "media" && clip.takeId) payload.takeId = clip.takeId;
  return { type: "clip.upsert", payload, entityIds: [clip.entityId], expected: { [clip.id]: clip.revision }, refetchAfter: true };
}

export function fadeCommand(clip: TimelineClip, trackKind: string, fadeInTick: number, fadeOutTick: number): PlannedCommand | null {
  if (trackKind !== "audio" || clip.kind !== "media" || !clip.takeId || clip.revision == null) return null;
  if (!Number.isSafeInteger(fadeInTick) || !Number.isSafeInteger(fadeOutTick) || fadeInTick < 0 || fadeOutTick < 0) return null;
  if (fadeInTick + fadeOutTick > clip.durationTick) return null;
  const expected = editExpected(clip);
  if (!expected) return null;
  return {
    type: "clip.audio.fades.set",
    payload: { usageId: clip.id, audioFades: { fadeInTick, fadeOutTick } },
    entityIds: [clip.entityId],
    usageIds: [clip.id],
    expected,
    refetchAfter: true,
  };
}

export function reorderFilmClips(clips: TimelineClip[], usageId: string, direction: -1 | 1) {
  const ordered = clips.slice().sort((left, right) => left.startTick - right.startTick || left.id.localeCompare(right.id));
  const index = ordered.findIndex((clip) => clip.id === usageId);
  const target = index + direction;
  if (index < 0 || target < 0 || target >= ordered.length) return null;
  const next = ordered.slice();
  const [item] = next.splice(index, 1);
  next.splice(target, 0, item);
  let cursor = 0;
  return next.map((clip) => {
    const startTick = cursor;
    cursor += clip.durationTick;
    return startTick === clip.startTick ? clip : { ...clip, startTick };
  });
}

export function moveCommand(clip: TimelineClip, startTick: number, destination?: { id: string; revision?: number }): PlannedCommand | null {
  if (!Number.isSafeInteger(startTick) || startTick < 0 || !Number.isSafeInteger(startTick + clip.durationTick)) return null;
  const trackId = destination?.id || clip.trackId;
  const expected = editExpected(clip, destination && destination.id !== clip.trackId ? destination : undefined);
  if (!expected) return null;
  return {
    type: "timeline.edit",
    payload: { operation: "move", usageId: clip.id, startTick, trackId },
    entityIds: [clip.entityId],
    usageIds: [clip.id],
    expected,
    refetchAfter: true,
  };
}

export function reorderCommands(clips: TimelineClip[], usageId: string, direction: -1 | 1) {
  const next = reorderFilmClips(clips, usageId, direction);
  if (!next) return null;
  const finals = new Map(next.map((clip) => [clip.id, clip.startTick]));
  const movers = clips.filter((clip) => finals.get(clip.id) !== clip.startTick);
  if (movers.some((clip) => !whole(clip.revision) || !whole(clip.trackRevision))) return null;
  if (!movers.length) return [];
  let park = clips.reduce((end, clip) => Math.max(end, clip.startTick + clip.durationTick), 0);
  const commands: PlannedCommand[] = [];
  for (const clip of movers) {
    const command = moveCommand(clip, park);
    if (!command) return null;
    commands.push(command);
    park += clip.durationTick;
  }
  for (const clip of movers.slice().sort((left, right) => (finals.get(left.id) ?? 0) - (finals.get(right.id) ?? 0))) {
    const command = moveCommand(clip, finals.get(clip.id) ?? clip.startTick);
    if (!command) return null;
    commands.push(command);
  }
  return commands;
}

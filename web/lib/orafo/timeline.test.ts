import { describe, expect, it } from "vitest";
import { speechCaptionId } from "./caption";
import {
  assembleFilmTimeline,
  deleteClipCommand,
  fadeCommand,
  filmAssemblyCommands,
  moveCommand,
  presentFilmTimeline,
  reorderCommands,
  reorderFilmClips,
  shotAtPlayhead,
  splitCommand,
  trimCommand,
  trimFilmClip,
  volumeCommand,
  type TimelineClip,
} from "./timeline";

const poster = "dddddddd-dddd-4ddd-8ddd-dddddddddddd";
const shotA = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const shotB = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb";
const shotC = "cccccccc-cccc-4ccc-8ccc-cccccccccccc";
const video = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee";
const audio = "ffffffff-ffff-4fff-8fff-ffffffffffff";
const captionTrack = "99999999-9999-4999-8999-999999999999";
const orphanClip = "13131313-1313-4131-8131-131313131313";
const orphanEntity = "12121212-1212-4121-8121-121212121212";
const speechTake = "14141414-1414-4141-8141-141414141414";
const splitPiece = "15151515-1515-4151-8151-151515151515";

const shots = [
  { id: poster, duration: 9, kind: "poster" as const, title: "主图" },
  { id: shotA, duration: 4, title: "开场" },
  { id: shotB, duration: 4, title: "经过" },
  { id: shotC, duration: 5, title: "收束" },
];

const tracks = [
  { id: video, kind: "video", name: "画面", order: 0 },
  { id: audio, kind: "audio", name: "声音", order: 1 },
  { id: captionTrack, kind: "caption", name: "字幕", order: 2 },
];

function input(clips: TimelineClip[] = [], captions = [] as { id: string; startTick: number; endTick: number; text: string; revision: number }[]) {
  return { shots, tracks, clips, captions };
}

describe("film timeline assembly", () => {
  it("promotes only a ready placeholder with CAS and preserves its usage timing", () => {
    const base = assembleFilmTimeline(input())!.picture.map(clip => ({ ...clip, revision: 3 }));
    base[1] = { ...base[1], startTick: 4500, durationTick: 2500, sourceInTick: 100, volume: .6 };
    const commands = filmAssemblyCommands({ ...input(base), media: [{ shotId: shotB, takeId: speechTake, mimeType: "video/mp4", durationMs: 5000 }] });
    expect(commands).toHaveLength(1);
    expect(commands![0]).toMatchObject({ type: "clip.upsert", entityIds: [shotB], usageIds: [shotB], expected: { [shotB]: 3 }, payload: { id: shotB, kind: "media", takeId: speechTake, startTick: 4500, durationTick: 2500, sourceInTick: 100, volume: .6 } });
  });

  it("refuses promotion when the real source cannot cover the existing usage", () => {
    const base = assembleFilmTimeline(input())!.picture.map(clip => ({ ...clip, revision: 3 }));
    expect(filmAssemblyCommands({ ...input(base), media: [{ shotId: shotC, takeId: speechTake, mimeType: "video/mp4", durationMs: 4600 }] })).toBeNull();
  });

  it("assembles three picture clips with the shot ids, trims only one, and keeps that trim", () => {
    const first = assembleFilmTimeline(input());
    expect(first?.picture.map((clip) => clip.id)).toEqual([shotA, shotB, shotC]);
    expect(first?.picture.map((clip) => clip.entityId)).toEqual([shotA, shotB, shotC]);
    expect(first?.picture.map((clip) => clip.startTick)).toEqual([0, 4000, 8000]);
    expect(first?.picture.map((clip) => clip.durationTick)).toEqual([4000, 4000, 5000]);
    expect(first?.picture.every((clip) => clip.trackId === video && clip.kind === "placeholder")).toBe(true);
    expect(first?.picture.some((clip) => clip.entityId === poster || clip.id === poster)).toBe(false);

    const trimmed = trimFilmClip(first!.picture, shotB, 4500, 7000);
    expect(trimmed?.[0]).toBe(first?.picture[0]);
    expect(trimmed?.[2]).toBe(first?.picture[2]);
    expect(trimmed?.[1]).toMatchObject({ id: shotB, entityId: shotB, startTick: 4500, durationTick: 2500 });
    expect(trimmed?.[1]).not.toBe(first?.picture[1]);

    const second = assembleFilmTimeline(input(trimmed!));
    expect(second?.picture[1]).toMatchObject({ id: shotB, startTick: 4500, durationTick: 2500 });
    expect(second?.picture[0]).toMatchObject({ id: shotA, startTick: 0, durationTick: 4000 });
    expect(second?.picture[2]).toMatchObject({ id: shotC, startTick: 8000, durationTick: 5000 });

    const commands = filmAssemblyCommands(input(trimmed!));
    expect(commands?.some((command) => command.type === "clip.upsert" && command.payload.id === shotB)).toBe(false);
    expect(commands?.some((command) => command.type === "clip.upsert" && (command.payload.id === shotA || command.payload.id === shotC))).toBe(false);
    expect(commands?.some((command) => command.type === "entity.delete" || command.type === "clip.replaceTake")).toBe(false);
  });

  it("creates missing picture clips with the shot id and deletes only foreign placeholders", () => {
    const kept: TimelineClip = {
      id: shotA,
      entityId: shotA,
      kind: "placeholder",
      trackId: video,
      startTick: 0,
      durationTick: 4000,
      sourceInTick: 0,
      volume: 1,
      revision: 2,
    };
    const orphan: TimelineClip = {
      id: orphanClip,
      entityId: orphanEntity,
      kind: "placeholder",
      trackId: video,
      startTick: 0,
      durationTick: 4000,
      sourceInTick: 0,
      volume: 1,
      revision: 4,
      trackRevision: 8,
    };
    const commands = filmAssemblyCommands(input([kept, orphan]));
    expect(commands?.map((command) => command.type)).toEqual(["timeline.edit", "clip.upsert", "clip.upsert"]);
    expect(commands?.[0]).toEqual({
      type: "timeline.edit",
      payload: { operation: "delete", usageId: orphanClip },
      entityIds: [orphanEntity],
      usageIds: [orphanClip],
      expected: { [orphanClip]: 4, [video]: 8 },
      refetchAfter: true,
    });
    expect(commands?.slice(1).map((command) => command.payload.id)).toEqual([shotB, shotC]);
    for (const command of commands?.slice(1) ?? []) {
      expect(command.payload.id).toBe(command.payload.entityId);
      expect(command.expected).toEqual({});
      expect(command.payload).not.toHaveProperty("audioFades");
      expect(command.payload).not.toHaveProperty("pictureMotion");
      expect(command.payload).not.toHaveProperty("visual");
      expect(command.payload).not.toHaveProperty("takeId");
    }
    expect(JSON.stringify(commands)).not.toMatch(/音乐|music|track\.create|entity\.delete|clip\.replaceTake/);
  });

  it("keeps a caption that was moved and does not turn it into a clip", () => {
    const captionId = speechCaptionId(shotA);
    expect(captionId).toBeTruthy();
    const moved = { id: captionId ?? "", startTick: 1500, endTick: 4200, text: "你好", revision: 3 };
    const first = assembleFilmTimeline(input());
    const second = assembleFilmTimeline({ ...input(first?.picture), captions: [moved] });
    expect(second?.captions).toEqual([moved]);
    const commands = filmAssemblyCommands({ ...input(first?.picture), captions: [moved] });
    expect(commands?.some((command) => command.type === "caption.upsert" || command.type === "clip.upsert")).toBe(false);
    expect(commands?.some((command) => command.payload.kind === "caption")).toBe(false);
  });

  it("places narration on the audio track and keeps a hand edit", () => {
    const created = assembleFilmTimeline({ ...input(), speech: [{ shotId: shotA, takeId: speechTake, durationMs: 2500 }] });
    expect(created?.narration).toHaveLength(1);
    expect(created?.narration[0]).toMatchObject({
      entityId: shotA,
      trackId: audio,
      kind: "media",
      takeId: speechTake,
      startTick: 0,
      durationTick: 2500,
    });
    expect(created?.narration[0].id).not.toBe(shotA);
    expect(assembleFilmTimeline({ ...input(), speech: [{ shotId: shotA, takeId: speechTake, durationMs: 2500 }] })?.narration[0].id).toBe(created?.narration[0].id);

    const edited: TimelineClip = { ...created!.narration[0], startTick: 300, durationTick: 1800, revision: 6 };
    const again = assembleFilmTimeline({ ...input([...(created?.picture ?? []), edited]), speech: [{ shotId: shotA, takeId: speechTake, durationMs: 2500 }] });
    expect(again?.narration[0]).toMatchObject({ id: edited.id, startTick: 300, durationTick: 1800 });
    const commands = filmAssemblyCommands({ ...input([...(created?.picture ?? []), edited]), speech: [{ shotId: shotA, takeId: speechTake, durationMs: 2500 }] });
    expect(commands?.some((command) => command.payload.id === edited.id || command.payload.usageId === edited.id)).toBe(false);
  });

  it("shows a split piece without giving the shot a second picture id", () => {
    const first = assembleFilmTimeline(input());
    const trimmed = trimFilmClip(first!.picture, shotA, 0, 2000)!;
    const piece: TimelineClip = { ...trimmed[0], id: splitPiece, startTick: 2000, durationTick: 2000, revision: 2 };
    const view = presentFilmTimeline(input([...trimmed, piece]));
    expect(view?.picture.map((clip) => clip.id)).toEqual([shotA, splitPiece, shotB, shotC]);
    expect(view?.picture.filter((clip) => clip.entityId === shotA).map((clip) => clip.id)).toEqual([shotA, splitPiece]);
    expect(shotAtPlayhead(view!.picture, 500)).toBe(shotA);
    expect(shotAtPlayhead(view!.picture, 2500)).toBe(shotA);
    expect(shotAtPlayhead(view!.picture, 4000)).toBe(shotB);
    expect(shotAtPlayhead(view!.picture, 9000)).toBe(shotC);
    expect(shotAtPlayhead(view!.picture, 20000)).toBeNull();
    expect(view?.picture.some((clip) => clip.entityId === poster)).toBe(false);
  });

  it("edits with the existing trim, split, delete, volume, and fade payloads", () => {
    const clip: TimelineClip = {
      id: shotB,
      entityId: shotB,
      kind: "placeholder",
      trackId: video,
      startTick: 4000,
      durationTick: 4000,
      sourceInTick: 0,
      volume: 1,
      revision: 3,
      trackRevision: 8,
    };
    expect(trimCommand(clip, 4500, 7000)).toEqual({
      type: "timeline.edit",
      payload: { operation: "trim", usageId: shotB, startTick: 4500, endTick: 7000 },
      entityIds: [shotB],
      usageIds: [shotB],
      expected: { [shotB]: 3, [video]: 8 },
      refetchAfter: true,
    });
    expect(splitCommand(clip, 5000)?.payload).toEqual({ operation: "split", usageId: shotB, atTick: 5000 });
    expect(splitCommand(clip, 4000)).toBeNull();
    expect(splitCommand(clip, 8000)).toBeNull();
    expect(deleteClipCommand(clip)?.payload).toEqual({ operation: "delete", usageId: shotB });
    expect(Object.keys(deleteClipCommand(clip)!.payload).sort()).toEqual(["operation", "usageId"]);

    const volume = volumeCommand(clip, 0.5);
    expect(volume?.type).toBe("clip.upsert");
    expect(volume?.payload).toMatchObject({ id: shotB, entityId: shotB, startTick: 4000, durationTick: 4000, volume: 0.5 });
    expect(volume?.payload).not.toHaveProperty("audioFades");
    expect(volume?.payload).not.toHaveProperty("operation");
    expect(volume?.expected).toEqual({ [shotB]: 3 });

    const narration: TimelineClip = {
      id: "16161616-1616-4161-8161-161616161616",
      entityId: shotA,
      kind: "media",
      trackId: audio,
      takeId: speechTake,
      startTick: 0,
      durationTick: 2500,
      sourceInTick: 0,
      volume: 1,
      revision: 2,
      trackRevision: 5,
    };
    const fade = fadeCommand(narration, "audio", 200, 300);
    expect(fade).toEqual({
      type: "clip.audio.fades.set",
      payload: { usageId: narration.id, audioFades: { fadeInTick: 200, fadeOutTick: 300 } },
      entityIds: [shotA],
      usageIds: [narration.id],
      expected: { [narration.id]: 2, [audio]: 5 },
      refetchAfter: true,
    });
    expect(Object.keys((fade?.payload.audioFades ?? {}) as object).sort()).toEqual(["fadeInTick", "fadeOutTick"]);
    expect(fadeCommand(clip, "video", 200, 300)).toBeNull();
    expect(fadeCommand(narration, "audio", 2000, 2000)).toBeNull();
  });

  it("includes the clip revision and the track revision on trim and fade", () => {
    const clip = {
      id: shotB,
      entityId: shotB,
      kind: "placeholder" as const,
      trackId: video,
      startTick: 4000,
      durationTick: 4000,
      sourceInTick: 0,
      volume: 1,
      revision: 3,
      trackRevision: 8,
    };
    expect(trimCommand(clip, 4500, 7000)?.expected).toEqual({ [shotB]: 3, [video]: 8 });
    expect(trimCommand({ ...clip, trackRevision: undefined }, 4500, 7000)).toBeNull();

    const narration = {
      id: "16161616-1616-4161-8161-161616161616",
      entityId: shotA,
      kind: "media" as const,
      trackId: audio,
      takeId: speechTake,
      startTick: 0,
      durationTick: 2500,
      sourceInTick: 0,
      volume: 1,
      revision: 2,
      trackRevision: 5,
    };
    expect(fadeCommand(narration, "audio", 200, 300)?.expected).toEqual({ [narration.id]: 2, [audio]: 5 });
    expect(fadeCommand({ ...narration, trackRevision: undefined }, "audio", 200, 300)).toBeNull();
    expect(moveCommand(clip, 9000, { id: audio, revision: 5 })?.expected).toEqual({ [shotB]: 3, [video]: 8, [audio]: 5 });
    expect(moveCommand(clip, 9000, { id: audio })).toBeNull();
  });

  it("reorders picture clips with move and leaves durations alone", () => {
    const first = assembleFilmTimeline(input());
    const revised = first!.picture.map((clip, index) => ({ ...clip, revision: index + 1, trackRevision: 8 }));
    const moved = reorderFilmClips(revised, shotB, -1);
    expect(moved?.map((clip) => clip.id)).toEqual([shotB, shotA, shotC]);
    expect(moved?.map((clip) => clip.durationTick)).toEqual([4000, 4000, 5000]);
    expect(moved?.map((clip) => clip.startTick)).toEqual([0, 4000, 8000]);
    const commands = reorderCommands(revised, shotB, -1);
    expect(commands?.length).toBeGreaterThan(0);
    for (const command of commands ?? []) {
      expect(command.type).toBe("timeline.edit");
      expect(command.payload.operation).toBe("move");
      expect(Object.keys(command.payload).sort()).toEqual(["operation", "startTick", "trackId", "usageId"]);
      expect(command.payload.trackId).toBe(video);
      expect(command.expected[video]).toBe(8);
      expect(command.expected[String(command.payload.usageId)]).toEqual(expect.any(Number));
    }
    expect(commands?.some((command) => command.type === "clip.replaceTake" || command.payload.audioFades)).toBe(false);
  });
});

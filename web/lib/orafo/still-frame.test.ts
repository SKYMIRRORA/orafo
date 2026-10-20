import { describe, expect, it } from "vitest";
import { stillFrameCommands } from "./projects";

const shotId = "44444444-4444-4444-8444-444444444444";
const takeId = "55555555-5555-4555-8555-555555555555";
const clipId = "66666666-6666-4666-8666-666666666666";
const trackId = "77777777-7777-4777-8777-777777777777";
const newClipId = "88888888-8888-4888-8888-888888888888";

const pictureClip = {
  poster: false,
  capabilities: [] as { id: string; available: boolean }[],
  shotId,
  takeId,
  durationSeconds: 4,
  mimeType: "image/png",
  tracks: [{ id: trackId, kind: "video", order: 0 }],
  clips: [{ id: clipId, entityId: shotId, kind: "media" as const, trackId, takeId, startTick: 0, durationTick: 4000, revision: 2, timebase: 1000, playbackRate: { numerator: 1, denominator: 1 } }],
  newClipId,
};

describe("stillFrameCommands", () => {
  it("pushes toward the viewer from the center on the existing picture clip", () => {
    const commands = stillFrameCommands(pictureClip);
    expect(commands).toHaveLength(1);
    expect(commands?.[0]?.type).toBe("clip.picture-motion.set");
    const payload = commands?.[0]?.payload as {
      usageId: string;
      visual: { position: { xBP: number; yBP: number }; scaleBP: number };
      pictureMotion: { end: { position: { xBP: number; yBP: number }; scaleBP: number } };
    };
    expect(payload.usageId).toBe(clipId);
    expect(payload.visual.position).toEqual({ xBP: 0, yBP: 0 });
    expect(payload.visual.scaleBP).toBe(10000);
    expect(payload.pictureMotion.end.position).toEqual({ xBP: 0, yBP: 0 });
    expect(payload.pictureMotion.end.scaleBP).toBe(12500);
    expect(payload.pictureMotion.end.scaleBP).toBeGreaterThan(payload.visual.scaleBP);
    expect(commands?.[0]).toMatchObject({ entityIds: [shotId], usageIds: [clipId], expected: { [clipId]: 2 } });
    expect(JSON.stringify(commands)).not.toMatch(/label|name|title|静帧/);
  });

  it("repeats the same payload for the same inputs", () => {
    expect(stillFrameCommands(pictureClip)).toEqual(stillFrameCommands(pictureClip));
  });

  it("does not produce a command when video.generate is available", () => {
    expect(stillFrameCommands({ ...pictureClip, capabilities: [{ id: "video.generate", available: true }] })).toBeNull();
  });

  it("still produces the command when video.generate is listed but unavailable", () => {
    const commands = stillFrameCommands({ ...pictureClip, capabilities: [{ id: "video.generate", available: false }] });
    expect(commands?.[0]?.type).toBe("clip.picture-motion.set");
    expect((commands?.[0]?.payload.pictureMotion as { end: { scaleBP: number } }).end.scaleBP).toBe(12500);
  });

  it("does not send without an adopted first frame or for a poster", () => {
    expect(stillFrameCommands({ ...pictureClip, takeId: "" })).toBeNull();
    expect(stillFrameCommands({ ...pictureClip, poster: true })).toBeNull();
    expect(stillFrameCommands({ ...pictureClip, mimeType: "video/mp4" })).toBeNull();
  });

  it("places the adopted still with clip.upsert when the shot has no clip, then sets the same push", () => {
    const commands = stillFrameCommands({ ...pictureClip, clips: [] });
    expect(commands?.map((command) => command.type)).toEqual(["clip.upsert", "clip.picture-motion.set"]);
    expect(commands?.[0]?.payload).toMatchObject({
      id: newClipId,
      entityId: shotId,
      takeId,
      kind: "media",
      trackId,
      startTick: 0,
      sourceInTick: 0,
      durationTick: 4000,
      sourceTimebase: 1000,
      timebase: 1000,
      playbackRate: { numerator: 1, denominator: 1 },
    });
    expect(commands?.[0]?.payload).not.toHaveProperty("pictureMotion");
    expect(commands?.[0]?.payload).not.toHaveProperty("visual");
    const motion = commands?.[1]?.payload as { usageId: string; visual: { position: { xBP: number; yBP: number } }; pictureMotion: { end: { position: { xBP: number; yBP: number }; scaleBP: number } } };
    expect(motion.usageId).toBe(newClipId);
    expect(motion.visual.position).toEqual({ xBP: 0, yBP: 0 });
    expect(motion.pictureMotion.end).toEqual({ position: { xBP: 0, yBP: 0 }, scaleBP: 12500 });
  });
});

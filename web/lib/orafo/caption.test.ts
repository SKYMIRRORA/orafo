import { describe, expect, it } from "vitest";
import { captionEditCommand, speechCaptionCommand, speechCaptionId, speechWriteCommands } from "./caption";

const shotId = "44444444-4444-4444-8444-444444444444";
const earlierId = "33333333-3333-4333-8333-333333333333";
const posterId = "22222222-2222-4222-8222-222222222222";
const clipId = "66666666-6666-4666-8666-666666666666";
const trackId = "77777777-7777-4777-8777-777777777777";
const pictureTakeId = "88888888-8888-4888-8888-888888888888";
const speechTakeId = "99999999-9999-4999-8999-999999999999";
const captionId = speechCaptionId(shotId);

const fiveSeconds = {
  shotId,
  notes: "你好",
  durationMs: 5000,
  shots: [{ id: shotId, duration: 5 }],
  tracks: [] as { id: string; kind?: string }[],
  clips: [] as { id: string; entityId?: string | null; trackId?: string; startTick?: number }[],
  captionId: captionId ?? "",
  existing: null,
};

describe("speech captions", () => {
  it("gives a 5 second caption to a 5 second speech", () => {
    expect(captionId).toBeTruthy();
    expect(captionId).not.toBe(shotId);
    expect(speechCaptionId(shotId)).toBe(captionId);
    const command = speechCaptionCommand(fiveSeconds);
    expect(command).toEqual({
      type: "caption.upsert",
      payload: { id: captionId, startTick: 0, endTick: 5000, timebase: 1000, text: "你好" },
      entityIds: [],
      expected: {},
      refetchAfter: true,
    });
    const payload = command?.payload as { startTick: number; endTick: number };
    expect((payload.endTick - payload.startTick) / 1000).toBe(5);
    expect(command?.payload).not.toHaveProperty("style");
    expect(command?.payload).not.toHaveProperty("entityId");
    expect(command?.payload).not.toHaveProperty("sourceAnchor");
    expect(command?.payload).not.toHaveProperty("shotId");
    expect(command).not.toHaveProperty("video");
    expect(command).not.toHaveProperty("speech");
  });

  it("starts at the picture clip and otherwise sums earlier shots", () => {
    const onClip = speechCaptionCommand({
      ...fiveSeconds,
      shots: [{ id: posterId, duration: 9, kind: "poster" }, { id: earlierId, duration: 4 }, { id: shotId, duration: 5 }],
      tracks: [{ id: trackId, kind: "video" }],
      clips: [{ id: clipId, entityId: shotId, trackId, startTick: 2500 }],
    });
    expect(onClip?.payload).toMatchObject({ startTick: 2500, endTick: 7500, text: "你好" });
    expect(((onClip?.payload.endTick as number) - (onClip?.payload.startTick as number)) / 1000).toBe(5);

    const summed = speechCaptionCommand({
      ...fiveSeconds,
      shots: [{ id: posterId, duration: 9, kind: "poster" }, { id: earlierId, duration: 4 }, { id: shotId, duration: 5 }],
    });
    expect(summed?.payload).toMatchObject({ startTick: 4000, endTick: 9000 });
  });

  it("reuses the stored caption id when the same shot is written again", () => {
    const command = speechCaptionCommand({
      ...fiveSeconds,
      notes: "你好呀",
      existing: { id: captionId ?? "", revision: 4, startTick: 0, endTick: 1000, text: "你好" },
    });
    expect(command?.type).toBe("caption.upsert");
    expect(command?.payload).toMatchObject({ id: captionId, text: "你好呀", startTick: 0, endTick: 5000 });
    expect(command?.expected).toEqual({ [captionId ?? ""]: 4 });
    expect(JSON.stringify(command)).not.toMatch(/speech|video|modality/);
  });

  it("does not invent a caption when the speech duration is missing or not positive", () => {
    expect(speechCaptionCommand({ ...fiveSeconds, durationMs: undefined })).toBeNull();
    expect(speechCaptionCommand({ ...fiveSeconds, durationMs: null })).toBeNull();
    expect(speechCaptionCommand({ ...fiveSeconds, durationMs: 0 })).toBeNull();
    expect(speechCaptionCommand({ ...fiveSeconds, durationMs: -5000 })).toBeNull();
  });

  it("updates the same caption when one character of the text changes, and does not send speech", () => {
    const command = captionEditCommand({
      caption: { id: captionId ?? "", revision: 3, startTick: 0, endTick: 5000, text: "你好" },
      text: "你呀",
      startTick: 0,
      endTick: 5000,
    });
    expect(command).toEqual({
      type: "caption.upsert",
      payload: { id: captionId, startTick: 0, endTick: 5000, timebase: 1000, text: "你呀" },
      entityIds: [],
      expected: { [captionId ?? ""]: 3 },
      refetchAfter: true,
    });
    expect(JSON.stringify(command)).not.toMatch(/speech|video|modality/);
    expect(command).not.toHaveProperty("video");
    expect(command?.payload).not.toHaveProperty("video");
    expect(command?.payload).not.toHaveProperty("speech");

    const moved = captionEditCommand({
      caption: { id: captionId ?? "", revision: 3, startTick: 0, endTick: 5000, text: "你好" },
      text: "你好",
      startTick: 1000,
      endTick: 6000,
    });
    expect(moved?.type).toBe("caption.upsert");
    expect(moved?.payload).toMatchObject({ startTick: 1000, endTick: 6000, text: "你好" });
    expect(JSON.stringify(moved)).not.toMatch(/speech|video|modality/);
  });

  it("writes a caption and does not select speech when a picture take on the same shot is already selected", () => {
    const caption = speechCaptionCommand(fiveSeconds);
    const commands = speechWriteCommands({
      shotId,
      entityRevision: 2,
      speech: { id: speechTakeId, selected: false, revision: 1 },
      takes: [
        { id: pictureTakeId, entityId: shotId, selected: true },
        { id: speechTakeId, entityId: shotId, selected: false },
      ],
      caption,
    });
    expect(commands.some((command) => command.type === "caption.upsert")).toBe(true);
    expect(commands.some((command) => command.type === "take.select")).toBe(false);
    expect(commands.find((command) => command.type === "caption.upsert")).toEqual(caption);
  });

  it("selects the speech take and then writes the caption when the shot has no other selected take", () => {
    const caption = speechCaptionCommand(fiveSeconds);
    const commands = speechWriteCommands({
      shotId,
      entityRevision: 2,
      speech: { id: speechTakeId, selected: false, revision: 1 },
      takes: [{ id: speechTakeId, entityId: shotId, selected: false }],
      caption,
    });
    expect(commands.map((command) => command.type)).toEqual(["take.select", "caption.upsert"]);
    expect(commands[1]).toEqual(caption);
  });
});

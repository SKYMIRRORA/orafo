import { describe, expect, it } from "vitest";
import { replaceTakeCommand } from "./replace-take";

const shotId = "11111111-1111-4111-8111-111111111111";
const clipA = "22222222-2222-4222-8222-222222222222";
const clipB = "33333333-3333-4333-8333-333333333333";
const takeA = "44444444-4444-4444-8444-444444444444";
const takeB = "55555555-5555-4555-8555-555555555555";
const takeNew = "66666666-6666-4666-8666-666666666666";
const videoTake = "77777777-7777-4777-8777-777777777777";
const trackId = "88888888-8888-4888-8888-888888888888";

const clips = [
  {
    id: clipA,
    entityId: shotId,
    kind: "media" as const,
    takeId: takeA,
    revision: 4,
    trackId,
    trackRevision: 11,
    startTick: 12000,
    sourceInTick: 1000,
    durationTick: 3000,
    playbackRate: { numerator: 1, denominator: 1 },
    visual: { crop: { leftBP: 1111, topBP: 20, rightBP: 30, bottomBP: 40 } },
  },
  {
    id: clipB,
    entityId: shotId,
    kind: "media" as const,
    takeId: takeB,
    revision: 7,
    trackId,
    trackRevision: 11,
    startTick: 9000,
    sourceInTick: 2500,
    durationTick: 1500,
    playbackRate: { numerator: 1, denominator: 1 },
    visual: { crop: { leftBP: 4400, topBP: 2100, rightBP: 800, bottomBP: 900 } },
  },
];

describe("replaceTakeCommand", () => {
  it("replaces only the first clip when two crops share one shot", () => {
    const command = replaceTakeCommand({ clips, usageId: clipA, newTakeId: takeNew, confirm: true });
    expect(command).toEqual({
      type: "clip.replaceTake",
      payload: {
        usageId: clipA,
        oldTakeId: takeA,
        newTakeId: takeNew,
        sourceMap: {
          oldStartTick: 0,
          oldEndTick: 4000,
          newStartTick: 0,
          newEndTick: 4000,
          evidence: "只替换这一处，按当前入点和时长对应",
        },
      },
      entityIds: [shotId],
      expected: { [clipA]: 4 },
      refetchAfter: true,
    });
    expect(command?.expected).not.toHaveProperty(trackId);
    const payload = JSON.stringify(command?.payload);
    for (const token of [clipB, takeB, "2500", "1500", "4400", "2100", "800", "900", "9000", "12000", "1111"]) {
      expect(payload).not.toContain(token);
    }
    expect(payload).not.toMatch(/visual|crop|durationTick|startTick/);
    expect(JSON.stringify(command)).not.toContain(clipB);
    expect(JSON.stringify(command)).not.toContain(takeB);
    expect(command?.type).not.toBe("take.select");
  });

  it("writes no clip until the new video is confirmed for the first clip only", () => {
    const pending = replaceTakeCommand({ clips, usageId: clipA, newTakeId: videoTake, confirm: false });
    expect(pending).toBeNull();
    expect(JSON.stringify(pending)).not.toContain(clipA);
    expect(JSON.stringify(pending)).not.toContain(clipB);
    const command = replaceTakeCommand({ clips, usageId: clipA, newTakeId: videoTake, confirm: true });
    expect(command?.type).toBe("clip.replaceTake");
    expect(command?.payload).toMatchObject({ usageId: clipA, oldTakeId: takeA, newTakeId: videoTake });
    expect(JSON.stringify(command)).not.toContain(clipB);
    expect(JSON.stringify(command)).not.toContain(takeB);
    expect(Array.isArray(command)).toBe(false);
  });

  it("returns null for a placeholder, the same take, a missing revision, a non-unit rate, or an unsafe range", () => {
    expect(replaceTakeCommand({ clips: [{ ...clips[0], kind: "placeholder", takeId: undefined }], usageId: clipA, newTakeId: takeNew, confirm: true })).toBeNull();
    expect(replaceTakeCommand({ clips, usageId: clipA, newTakeId: takeA, confirm: true })).toBeNull();
    expect(replaceTakeCommand({ clips: [{ ...clips[0], revision: undefined }], usageId: clipA, newTakeId: takeNew, confirm: true })).toBeNull();
    expect(replaceTakeCommand({ clips: [{ ...clips[0], playbackRate: { numerator: 2, denominator: 1 } }], usageId: clipA, newTakeId: takeNew, confirm: true })).toBeNull();
    expect(replaceTakeCommand({ clips: [{ ...clips[0], sourceInTick: Number.MAX_SAFE_INTEGER, durationTick: 1 }], usageId: clipA, newTakeId: takeNew, confirm: true })).toBeNull();
  });
});

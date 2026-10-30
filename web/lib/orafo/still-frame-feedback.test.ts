import { describe, expect, it } from "vitest";
import { stillFrameBlockedReason, stillFramePlacedNotice } from "./still-frame-feedback";

describe("still-frame honest feedback", () => {
  it("allows picture still-frame when video generate is unavailable", () => {
    expect(stillFrameBlockedReason({
      poster: false,
      takeId: "take-1",
      capabilities: [{ id: "video.generate", available: false }],
      mimeType: "image/png",
      hasHandler: true,
    })).toBeNull();
  });

  it("names each blocker without posing as video", () => {
    expect(stillFrameBlockedReason({ poster: true, takeId: "t", hasHandler: true })).toMatch(/海报/);
    expect(stillFrameBlockedReason({ poster: false, takeId: "", hasHandler: true })).toMatch(/采用画面/);
    expect(stillFrameBlockedReason({
      poster: false,
      takeId: "t",
      capabilities: [{ id: "video.generate", available: true }],
      hasHandler: true,
    })).toMatch(/不代替真视频/);
    expect(stillFrameBlockedReason({
      poster: false,
      takeId: "t",
      mimeType: "video/mp4",
      hasHandler: true,
    })).toMatch(/不能用于视频/);
    expect(stillFrameBlockedReason({ poster: false, takeId: "t", hasHandler: false })).toMatch(/尚未接线/);
  });

  it("labels a successful place as still-frame, not video", () => {
    expect(stillFramePlacedNotice()).toMatch(/静帧推拉/);
    expect(stillFramePlacedNotice()).toMatch(/不代替真视频/);
  });
});

import { describe, expect, it } from "vitest";
import {
  creativeAssetPreviewUrl,
  formatCreativeAssetDuration,
  formatCreativeAssetFactStrip,
  formatCreativeAssetOptionLabel,
  formatCreativeAudioFactsStrip,
  formatCreativeVideoFactsStrip,
} from "./creative-source-ui";

const id = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee";

describe("creative source contrast helpers", () => {
  it("formats duration and option labels with short id", () => {
    expect(formatCreativeAssetDuration(undefined)).toBeNull();
    expect(formatCreativeAssetDuration(2500)).toBe("2.50 秒");
    expect(formatCreativeAssetOptionLabel({ id, name: "口播样片", durationMs: 3200, width: 1280, height: 720 })).toBe(
      "口播样片 · 1280 × 720 · 3.20 秒 · aaaaaaaa",
    );
    expect(formatCreativeAssetOptionLabel({ id, mimeType: "video/mp4" })).toBe("aaaaaaaa");
  });

  it("builds a fact strip and same-origin preview URL", () => {
    expect(formatCreativeAssetFactStrip(undefined)).toBeNull();
    expect(formatCreativeAssetFactStrip({ id, mimeType: "video/mp4", durationMs: 1500, width: 640, height: 360 })).toMatch(
      /video\/mp4 · 640 × 360 · 1\.50 秒 · 原件 aaaaaaaa/,
    );
    expect(creativeAssetPreviewUrl(id)).toBe(`/api/v1/assets/${id}/file`);
    expect(creativeAssetPreviewUrl(id)).not.toMatch(/http|musetalk|gpu/i);
  });

  it("formats compare-pane video and audio facts", () => {
    expect(formatCreativeVideoFactsStrip(undefined)).toBeNull();
    expect(
      formatCreativeVideoFactsStrip(
        { width: 1280, height: 720, durationMs: 2400, fpsNumerator: 24, fpsDenominator: 1, audioStreams: 1 },
        "原片",
      ),
    ).toBe("原片 · 1280 × 720 · 2.40 秒 · 24.0 fps · 音轨 1");
    expect(formatCreativeVideoFactsStrip({ width: 640, height: 360, durationMs: 1000, audioStreams: 0 }, "候选")).toBe(
      "候选 · 640 × 360 · 1.00 秒 · 无音轨",
    );
    expect(formatCreativeAudioFactsStrip({ durationMs: 2400, sampleRate: 44100 })).toBe("原声 · 2.40 秒 · 44100 Hz");
  });
});

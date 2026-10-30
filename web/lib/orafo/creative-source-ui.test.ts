import { describe, expect, it } from "vitest";
import {
  creativeAssetPreviewUrl,
  formatCreativeAssetDuration,
  formatCreativeAssetFactStrip,
  formatCreativeAssetOptionLabel,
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
});

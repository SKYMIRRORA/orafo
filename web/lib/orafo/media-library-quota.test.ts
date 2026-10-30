import { describe, expect, it } from "vitest";
import { formatLibraryBytes, formatLibraryUploadQuota } from "./media-library";

describe("library upload quota copy", () => {
  it("formats the listing quota the API already returns", () => {
    expect(formatLibraryBytes(512)).toBe("512 B");
    expect(formatLibraryBytes(2048)).toBe("2.0 KB");
    expect(formatLibraryUploadQuota(null)).toBeNull();
    expect(formatLibraryUploadQuota({
      limits: { image: 20 * 1024 * 1024, audio: 50 * 1024 * 1024, video: 500 * 1024 * 1024, text: 2 * 1024 * 1024 },
      usedBytes: 1024 * 1024,
      reservedBytes: 0,
      limitBytes: 10 * 1024 * 1024 * 1024,
    })).toBe("单文件上限：图片 20.0 MB / 音频 50.0 MB / 视频 500.0 MB / 文字 2.0 MB。已用 1.0 MB，空间上限 10.0 GB。");
  });
});

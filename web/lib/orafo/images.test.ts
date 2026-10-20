import { describe, expect, it } from "vitest";
import {
  prepareImageUpload,
  prepareReferenceImage,
  referenceAttempts,
  referenceTargetSize,
  REFERENCE_MAX_BYTES,
  REFERENCE_REJECT_MESSAGE,
  type ReferenceDeps,
  type ReferenceType,
} from "./images";

const MB = 1024 * 1024;
const file = (type: string, size = 8) => new File([new Uint8Array(size)], "画面", { type });

describe("prepareImageUpload", () => {
  it("passes PNG, JPEG and GIF through untouched", async () => {
    for (const type of ["image/png", "image/jpeg", "image/gif"]) {
      const original = file(type);
      await expect(prepareImageUpload(original)).resolves.toBe(original);
    }
  });

  it("refuses other file types", async () => {
    for (const type of ["image/svg+xml", "image/bmp", "application/pdf", ""]) {
      await expect(prepareImageUpload(file(type))).rejects.toThrow("请选择 JPG、PNG、GIF、WebP 或 AVIF 图片");
    }
  });

  it("refuses images over 20 MB", async () => {
    await expect(prepareImageUpload(file("image/png", 20 * MB + 1))).rejects.toThrow("图片不能超过 20 MB");
    await expect(prepareImageUpload(file("image/webp", 20 * MB + 1))).rejects.toThrow("图片不能超过 20 MB");
    const largest = file("image/jpeg", 20 * MB);
    await expect(prepareImageUpload(largest)).resolves.toBe(largest);
  });
});

describe("referenceTargetSize", () => {
  it("keeps small images and caps the long edge at 2048", () => {
    expect(referenceTargetSize(800, 600)).toEqual({ width: 800, height: 600 });
    expect(referenceTargetSize(4096, 2048)).toEqual({ width: 2048, height: 1024 });
    expect(referenceTargetSize(3000, 6000)).toEqual({ width: 1024, height: 2048 });
  });

  it("rejects sides of 14 px or less and invalid sizes", () => {
    expect(referenceTargetSize(14, 400)).toBeNull();
    expect(referenceTargetSize(400, 14)).toBeNull();
    expect(referenceTargetSize(15, 15)).toEqual({ width: 15, height: 15 });
    expect(referenceTargetSize(0, 100)).toBeNull();
    expect(referenceTargetSize(Number.NaN, 100)).toBeNull();
    // extreme aspect ratio: the short side falls to 14 after the cap
    expect(referenceTargetSize(50000, 300)).toBeNull();
  });
});

describe("referenceAttempts", () => {
  it("never plans GIF and starts from the source family", () => {
    expect(referenceAttempts("image/jpeg")[0]).toEqual({ type: "image/jpeg", quality: 0.92, scale: 1 });
    for (const type of ["image/gif", "image/webp", "image/avif", "image/png"]) {
      expect(referenceAttempts(type)[0]).toEqual({ type: "image/png", scale: 1 });
    }
    for (const type of ["image/gif", "image/webp", "image/png", "image/jpeg"]) {
      expect(referenceAttempts(type).every((a) => a.type === "image/png" || a.type === "image/jpeg")).toBe(true);
    }
  });
});

describe("prepareReferenceImage", () => {
  const blobOf = (type: string, size = 100) => new Blob([new Uint8Array(size)], { type });
  const fakeDeps = (width: number, height: number, sizes: Partial<Record<ReferenceType, number>> = {}) => {
    const calls: { width: number; height: number; type: ReferenceType }[] = [];
    let closed = 0;
    const deps: ReferenceDeps = {
      decode: async () => ({ width, height, close: () => void closed++ }),
      encode: async (_bitmap, w, h, type) => {
        calls.push({ width: w, height: h, type });
        return blobOf(type, sizes[type] ?? 100);
      },
    };
    return { deps, calls, closed: () => closed };
  };

  it("downscales a large phone JPEG and returns a JPEG", async () => {
    const { deps, calls, closed } = fakeDeps(4032, 3024);
    const out = await prepareReferenceImage(file("image/jpeg"), deps);
    expect(out.type).toBe("image/jpeg");
    expect(out.name.endsWith(".jpg")).toBe(true);
    expect(calls[0]).toEqual({ width: 2048, height: 1536, type: "image/jpeg" });
    expect(closed()).toBe(1);
  });

  it("turns GIF, WebP and AVIF into PNG", async () => {
    for (const type of ["image/gif", "image/webp", "image/avif"]) {
      const { deps } = fakeDeps(640, 480);
      const out = await prepareReferenceImage(file(type), deps);
      expect(out.type).toBe("image/png");
      expect(out.name).toBe("画面.png");
    }
  });

  it("falls back to JPEG, then smaller scales, when the PNG is over 10 MB", async () => {
    const { deps, calls } = fakeDeps(2000, 1000, { "image/png": REFERENCE_MAX_BYTES + 1 });
    const out = await prepareReferenceImage(file("image/png"), deps);
    expect(out.type).toBe("image/jpeg");
    expect(calls.map((c) => c.type)).toEqual(["image/png", "image/jpeg"]);
  });

  it("accepts a PNG of 10000000 bytes and continues to JPEG at 10000001", async () => {
    const exact = fakeDeps(800, 600, { "image/png": 10000000 });
    const png = await prepareReferenceImage(file("image/png"), exact.deps);
    expect(png.type).toBe("image/png");
    expect(png.size).toBe(10000000);

    const over = fakeDeps(800, 600, { "image/png": 10000001, "image/jpeg": 64 });
    const jpeg = await prepareReferenceImage(file("image/png"), over.deps);
    expect(jpeg.type).toBe("image/jpeg");
    expect(jpeg.size).toBe(64);
    expect(jpeg.size).not.toBe(10000001);
  });

  it("rejects with the fixed sentence and never leaks the decoder message", async () => {
    const secret = "decoder blew up at /tmp/secret";
    const bad = { decode: async () => { throw new Error(secret); }, encode: async () => null } satisfies ReferenceDeps;
    await expect(prepareReferenceImage(file("image/png"), bad)).rejects.toThrow(REFERENCE_REJECT_MESSAGE);
    await expect(prepareReferenceImage(file("image/svg+xml"), fakeDeps(100, 100).deps)).rejects.toThrow(REFERENCE_REJECT_MESSAGE);
    await expect(prepareReferenceImage(file("image/png", 20 * MB + 1), fakeDeps(100, 100).deps)).rejects.toThrow(REFERENCE_REJECT_MESSAGE);
    await expect(prepareReferenceImage(file("image/png"), fakeDeps(10, 400).deps)).rejects.toThrow(REFERENCE_REJECT_MESSAGE);
    const oversized = fakeDeps(1000, 1000, { "image/png": REFERENCE_MAX_BYTES + 1, "image/jpeg": REFERENCE_MAX_BYTES + 1 });
    await expect(prepareReferenceImage(file("image/png"), oversized.deps)).rejects.toThrow(REFERENCE_REJECT_MESSAGE);
    expect(oversized.closed()).toBe(1);
  });

  it("rejects when the browser silently encodes a different type", async () => {
    const deps: ReferenceDeps = { decode: async () => ({ width: 100, height: 100, close() {} }), encode: async () => blobOf("image/png") };
    await expect(prepareReferenceImage(file("image/jpeg"), deps)).rejects.toThrow(REFERENCE_REJECT_MESSAGE);
  });
});
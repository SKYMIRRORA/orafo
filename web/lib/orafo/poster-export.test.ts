import { describe, expect, it } from "vitest";
import {
  assertPosterExportBlob,
  posterExportErrorMessage,
  posterExportFile,
  posterPageOrder,
  POSTER_EXPORT_UNCONFIGURED,
} from "./poster-export";

describe("posterExportFile", () => {
  it("returns one png for a single page and a zip of 01.png onward for two or more", () => {
    expect(posterExportFile(1)).toEqual({ kind: "png", filename: "01.png" });
    const zip = posterExportFile(2);
    expect(zip).toEqual({ kind: "zip", filename: "图文.zip", entries: ["01.png", "02.png"] });
    expect(posterExportFile(9)).toMatchObject({
      kind: "zip",
      entries: ["01.png", "02.png", "03.png", "04.png", "05.png", "06.png", "07.png", "08.png", "09.png"],
    });
    expect(() => posterExportFile(0)).toThrow("没有可导出的页面");
  });

  it("returns jpg filename for a single page when format is jpg", () => {
    expect(posterExportFile(1, "jpg")).toEqual({ kind: "jpg", filename: "01.jpg" });
    expect(posterExportFile(2, "jpg")).toEqual({
      kind: "zip",
      filename: "图文.zip",
      entries: ["01.jpg", "02.jpg"],
    });
  });

  it("orders pages by board position, then title", () => {
    const pages = [
      { id: "right", title: "b", position: { x: 10, y: 0 } },
      { id: "left", title: "a", position: { x: 0, y: 0 } },
      { id: "lower", title: "a", position: { x: 0, y: 20 } },
      { id: "tie", title: "c", position: { x: 0, y: 0 } },
    ];
    expect(posterPageOrder(pages).map((page) => page.id)).toEqual(["left", "tie", "right", "lower"]);
  });
});

describe("assertPosterExportBlob", () => {
  it("rejects JSON content types and JSON payloads pretending to be images", async () => {
    await expect(assertPosterExportBlob(new Blob(['{"a":1}'], { type: "application/json" }))).rejects.toThrow(
      POSTER_EXPORT_UNCONFIGURED,
    );
    await expect(
      assertPosterExportBlob(new Blob(['{"code":"export_failed"}'], { type: "application/octet-stream" })),
    ).rejects.toThrow(POSTER_EXPORT_UNCONFIGURED);
  });

  it("accepts PNG magic bytes", async () => {
    const png = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0, 1, 2, 3]);
    await expect(assertPosterExportBlob(new Blob([png], { type: "image/png" }))).resolves.toBeUndefined();
  });
});

describe("posterExportErrorMessage", () => {
  it("maps export_failed and missing-profile errors to the unconfigured copy", () => {
    expect(posterExportErrorMessage({ code: "export_failed", message: "导出没有完成，可以再试一次" })).toBe(POSTER_EXPORT_UNCONFIGURED);
    expect(posterExportErrorMessage(new Error("画板导出未配置：缺少 renderer-profile.json，无法导出成品图"))).toBe(
      POSTER_EXPORT_UNCONFIGURED,
    );
  });
});

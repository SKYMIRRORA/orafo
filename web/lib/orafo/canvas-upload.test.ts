import { describe, expect, it } from "vitest";
import { CANVAS_MEDIA_UPLOAD_BYTES, CANVAS_TEXT_NODE_LIMIT, canvasUploadPlan, canvasUploadText } from "./canvas-upload";

const file = (name: string, type: string, size = 12) => ({ name, type, size });

describe("canvasUploadPlan", () => {
  it("maps a file to the canvas node of the same kind", () => {
    expect(canvasUploadPlan(file("look.png", "image/png"))).toEqual({ kind: "image" });
    expect(canvasUploadPlan(file("clip.mp4", "video/mp4"))).toEqual({ kind: "video" });
    expect(canvasUploadPlan(file("voice.wav", ""))).toEqual({ kind: "audio" });
    expect(canvasUploadPlan(file("notes.md", ""))).toEqual({ kind: "text" });
    expect(canvasUploadPlan(file("still.webp", ""))).toEqual({ kind: "image" });
    expect(canvasUploadPlan(file("still.avif", "image/avif"))).toEqual({ kind: "image" });
  });

  it("does not create a node for an empty, oversized, or unknown file", () => {
    expect(canvasUploadPlan(file("empty.png", "image/png", 0))).toEqual({ error: "文件是空的" });
    expect(canvasUploadPlan(file("mark.svg", "image/svg+xml"))).toEqual({ error: "请选择图片、视频、音频或纯文字" });
    expect(canvasUploadPlan(file("bundle.zip", "application/zip"))).toEqual({ error: "请选择图片、视频、音频或纯文字" });
    expect(canvasUploadPlan(file("long.mp4", "video/mp4", CANVAS_MEDIA_UPLOAD_BYTES + 1))).toEqual({ error: "音视频不能超过 100 MB" });
    expect(canvasUploadPlan(file("long.mp3", "audio/mpeg", CANVAS_MEDIA_UPLOAD_BYTES + 1))).toEqual({ error: "音视频不能超过 100 MB" });
    expect(canvasUploadPlan(file("fit.mp4", "video/mp4", CANVAS_MEDIA_UPLOAD_BYTES))).toEqual({ kind: "video" });
    expect(canvasUploadPlan(file("big.png", "image/png", 21 * 1024 * 1024))).toEqual({ kind: "image" });
  });
});

describe("canvasUploadText", () => {
  it("drops a byte-order mark and keeps text within the node limit", () => {
    expect(canvasUploadText("\uFEFF雨夜")).toEqual({ text: "雨夜", truncated: false });
    expect(canvasUploadText("")).toBeNull();
    const long = "字".repeat(CANVAS_TEXT_NODE_LIMIT + 3);
    const written = canvasUploadText(long);
    expect(written?.truncated).toBe(true);
    expect(Array.from(written?.text ?? "").length).toBe(CANVAS_TEXT_NODE_LIMIT);
  });
});

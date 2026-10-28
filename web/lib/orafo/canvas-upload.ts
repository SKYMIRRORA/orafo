import { uploadMediaType } from "./media-library";

export type CanvasUploadKind = "image" | "video" | "audio" | "text";

/** Card upload accepts the same 100 MiB ceiling as the asset service. */
export const CANVAS_MEDIA_UPLOAD_BYTES = 100 * 1024 * 1024;
export const CANVAS_TEXT_NODE_LIMIT = 8000;

export function canvasUploadPlan(file: Pick<File, "name" | "type" | "size">): { kind: CanvasUploadKind } | { error: string } {
  if (!Number.isFinite(file.size) || file.size <= 0) return { error: "文件是空的" };
  const media = uploadMediaType(file);
  const extension = file.name.split(".").at(-1)?.toLowerCase();
  const kind = media?.kind ?? (extension === "webp" || extension === "avif" ? "image" : null);
  if (!kind) return { error: "请选择图片、视频、音频或纯文字" };
  if ((kind === "video" || kind === "audio") && file.size > CANVAS_MEDIA_UPLOAD_BYTES) return { error: "音视频不能超过 100 MB" };
  return { kind };
}

/** Keeps the first 8000 Unicode characters. A leading BOM is not part of the text. */
export function canvasUploadText(raw: string, limit = CANVAS_TEXT_NODE_LIMIT) {
  const chars = Array.from(raw.replace(/^\uFEFF/, ""));
  if (!chars.length) return null;
  return { text: chars.slice(0, limit).join(""), truncated: chars.length > limit };
}

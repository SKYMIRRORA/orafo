import type { PosterLayout } from "@/lib/studio";
import { api } from "./http";

export const POSTER_EXPORT_UNCONFIGURED = "画板导出未配置，无法导出成品图（不会下载 JSON）";
export const POSTER_EXPORT_FAILED = "导出没有完成，可以再试一次";

export type PosterExportFormat = "png" | "jpg";

export type PosterExportFile =
  | { kind: "png"; filename: "01.png" }
  | { kind: "jpg"; filename: "01.jpg" }
  | { kind: "zip"; filename: "图文.zip"; entries: string[] };

export type PosterExportPage = { layout: PosterLayout; assetId?: string };

const ASSET_FILE = /\/assets\/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\/file(?:\?|$)/i;
const PNG_MAGIC = [0x89, 0x50, 0x4e, 0x47];
const JPEG_MAGIC = [0xff, 0xd8, 0xff];
const ZIP_MAGIC = [0x50, 0x4b];

export function posterExportFile(count: number, format: PosterExportFormat = "png"): PosterExportFile {
  if (!Number.isInteger(count) || count < 1) throw new Error("没有可导出的页面");
  const ext = format === "jpg" ? "jpg" : "png";
  const entries = Array.from({ length: count }, (_, index) => `${String(index + 1).padStart(2, "0")}.${ext}`);
  if (count === 1) {
    return format === "jpg" ? { kind: "jpg", filename: "01.jpg" } : { kind: "png", filename: "01.png" };
  }
  return { kind: "zip", filename: "图文.zip", entries };
}

export function posterPageOrder<T extends { title: string; position?: { x?: number; y?: number } }>(pages: readonly T[]): T[] {
  return pages.slice().sort((a, b) => (a.position?.y ?? 0) - (b.position?.y ?? 0) || (a.position?.x ?? 0) - (b.position?.x ?? 0) || a.title.localeCompare(b.title, "zh"));
}

export function assetIdFromImage(image: string): string | undefined {
  return ASSET_FILE.exec(image)?.[1];
}

export function posterExportPages(
  shots: readonly { id: string; kind?: string; title: string; image: string; position?: { x?: number; y?: number }; layout?: PosterLayout }[],
  openId: string,
  draft: PosterLayout,
): PosterExportPage[] {
  return posterPageOrder(shots.filter((shot) => shot.kind === "poster")).map((card) => {
    const assetId = assetIdFromImage(card.image);
    const layout = card.id === openId ? draft : card.layout ?? { width: 1080, height: 1080, background: "#141414", elements: [] };
    return assetId ? { layout, assetId } : { layout };
  });
}

export function requestPosterExport(projectId: string, pages: PosterExportPage[]): Promise<Blob> {
  return api.requestBlob("POST", `/projects/${encodeURIComponent(projectId)}/poster-export`, { pages });
}

function startsWith(bytes: Uint8Array, magic: number[]): boolean {
  return magic.length <= bytes.length && magic.every((value, index) => bytes[index] === value);
}

export async function assertPosterExportBlob(blob: Blob): Promise<void> {
  if (!blob || blob.size < 4) throw new Error(POSTER_EXPORT_UNCONFIGURED);
  const type = (blob.type || "").toLowerCase();
  if (type.includes("json") || type.includes("text") || type.includes("html")) {
    throw new Error(POSTER_EXPORT_UNCONFIGURED);
  }
  const head = new Uint8Array(await blob.slice(0, 8).arrayBuffer());
  if (head[0] === 0x7b || head[0] === 0x5b) throw new Error(POSTER_EXPORT_UNCONFIGURED);
  if (startsWith(head, PNG_MAGIC) || startsWith(head, JPEG_MAGIC) || startsWith(head, ZIP_MAGIC)) return;
  if (!type || type === "application/octet-stream") throw new Error(POSTER_EXPORT_UNCONFIGURED);
  if (type.includes("png") || type.includes("jpeg") || type.includes("jpg") || type.includes("zip")) return;
  throw new Error(POSTER_EXPORT_UNCONFIGURED);
}

export function posterExportErrorMessage(error: unknown): string {
  const code = error && typeof error === "object" && "code" in error ? String((error as { code?: unknown }).code ?? "") : "";
  const message = error instanceof Error ? error.message : typeof error === "object" && error && "message" in error ? String((error as { message?: unknown }).message ?? "") : "";
  const blob = `${code} ${message}`;
  if (
    message === POSTER_EXPORT_UNCONFIGURED ||
    blob.includes("画板导出未配置") ||
    blob.includes("renderer-profile") ||
    code === "artboard_runtime_unavailable" ||
    code === "export_failed" ||
    (code === "invalid_argument" && message.includes("未配置"))
  ) {
    return POSTER_EXPORT_UNCONFIGURED;
  }
  if (message && /[\u4e00-\u9fff]/.test(message) && !message.includes("JSON")) return message;
  return POSTER_EXPORT_FAILED;
}

export async function pngBlobToJpeg(blob: Blob, quality = 0.92): Promise<Blob> {
  const type = (blob.type || "").toLowerCase();
  if (type.includes("jpeg") || type.includes("jpg")) return blob;
  const bitmap = await createImageBitmap(blob);
  try {
    const canvas = document.createElement("canvas");
    canvas.width = bitmap.width;
    canvas.height = bitmap.height;
    const context = canvas.getContext("2d");
    if (!context) throw new Error(POSTER_EXPORT_FAILED);
    context.drawImage(bitmap, 0, 0);
    const jpeg = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, "image/jpeg", quality));
    if (!jpeg) throw new Error(POSTER_EXPORT_FAILED);
    return jpeg;
  } finally {
    bitmap.close();
  }
}

function triggerDownload(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

/** Multi-page zip stays PNG entries from the server; single-page jpg is converted client-side. */
export async function downloadPosterExport(
  projectId: string,
  pages: PosterExportPage[],
  format: PosterExportFormat = "png",
): Promise<{ filename: string }> {
  const file = posterExportFile(pages.length, format);
  const blob = await requestPosterExport(projectId, pages);
  await assertPosterExportBlob(blob);
  let out = blob;
  if (file.kind === "jpg") out = await pngBlobToJpeg(blob);
  triggerDownload(out, file.filename);
  return { filename: file.filename };
}

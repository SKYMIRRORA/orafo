import type { PosterLayout } from "@/lib/studio";
import { api } from "./http";

export type PosterExportFile =
  | { kind: "png"; filename: "01.png" }
  | { kind: "zip"; filename: "图文.zip"; entries: string[] };

export type PosterExportPage = { layout: PosterLayout; assetId?: string };

const ASSET_FILE = /\/assets\/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})\/file(?:\?|$)/i;

export function posterExportFile(count: number): PosterExportFile {
  if (!Number.isInteger(count) || count < 1) throw new Error("没有可导出的页面");
  const entries = Array.from({ length: count }, (_, index) => `${String(index + 1).padStart(2, "0")}.png`);
  if (count === 1) return { kind: "png", filename: "01.png" };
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

/** Shared contrast helpers for creative source pickers and media compare panes. */

export type CreativeAssetLike = {
  id: string;
  name?: string | null;
  mimeType?: string | null;
  durationMs?: number | null;
  width?: number | null;
  height?: number | null;
  size?: number | null;
};

export function formatCreativeAssetDuration(durationMs?: number | null): string | null {
  if (typeof durationMs !== "number" || !Number.isFinite(durationMs) || durationMs <= 0) return null;
  const seconds = durationMs / 1000;
  return `${seconds >= 10 ? seconds.toFixed(1) : seconds.toFixed(2)} 秒`;
}

export function formatCreativeAssetOptionLabel(asset: CreativeAssetLike): string {
  const title = asset.name?.trim() || asset.id.slice(0, 8);
  const parts = [title];
  if (typeof asset.width === "number" && typeof asset.height === "number" && asset.width > 0 && asset.height > 0) {
    parts.push(`${asset.width} × ${asset.height}`);
  }
  const duration = formatCreativeAssetDuration(asset.durationMs);
  if (duration) parts.push(duration);
  if (asset.name?.trim()) parts.push(asset.id.slice(0, 8));
  return parts.join(" · ");
}

export function formatCreativeAssetFactStrip(asset: CreativeAssetLike | null | undefined): string | null {
  if (!asset) return null;
  const parts: string[] = [];
  if (asset.mimeType) parts.push(asset.mimeType);
  if (typeof asset.width === "number" && typeof asset.height === "number" && asset.width > 0 && asset.height > 0) {
    parts.push(`${asset.width} × ${asset.height}`);
  }
  const duration = formatCreativeAssetDuration(asset.durationMs);
  if (duration) parts.push(duration);
  if (typeof asset.size === "number" && Number.isFinite(asset.size) && asset.size > 0) {
    parts.push(asset.size >= 1_000_000 ? `${(asset.size / 1_000_000).toFixed(1)} MB` : `${Math.max(1, Math.round(asset.size / 1024))} KB`);
  }
  parts.push(`原件 ${asset.id.slice(0, 8)}`);
  return parts.join(" · ");
}

/** Same-origin file URL for snapshot assets (never remote CDN). */
export function creativeAssetPreviewUrl(assetId: string): string {
  return `/api/v1/assets/${assetId}/file`;
}

export type CreativeVideoFactsLike = {
  width?: number | null;
  height?: number | null;
  durationMs?: number | null;
  fpsNumerator?: number | null;
  fpsDenominator?: number | null;
  audioStreams?: number | null;
  frames?: number | null;
};

/** Compact facts under a compare pane (source or output). */
export function formatCreativeVideoFactsStrip(facts: CreativeVideoFactsLike | null | undefined, label = "原片"): string | null {
  if (!facts) return null;
  const parts: string[] = [label];
  if (typeof facts.width === "number" && typeof facts.height === "number" && facts.width > 0 && facts.height > 0) {
    parts.push(`${facts.width} × ${facts.height}`);
  }
  const duration = formatCreativeAssetDuration(facts.durationMs);
  if (duration) parts.push(duration);
  if (typeof facts.fpsNumerator === "number" && typeof facts.fpsDenominator === "number" && facts.fpsDenominator > 0 && facts.fpsNumerator > 0) {
    const fps = facts.fpsNumerator / facts.fpsDenominator;
    parts.push(`${fps >= 10 ? fps.toFixed(1) : fps.toFixed(2)} fps`);
  }
  if (typeof facts.audioStreams === "number" && Number.isFinite(facts.audioStreams)) {
    parts.push(facts.audioStreams > 0 ? `音轨 ${facts.audioStreams}` : "无音轨");
  }
  return parts.join(" · ");
}

export type CreativeAudioFactsLike = { durationMs?: number | null; sampleRate?: number | null };

export function formatCreativeAudioFactsStrip(facts: CreativeAudioFactsLike | null | undefined, label = "原声"): string | null {
  if (!facts) return null;
  const parts: string[] = [label];
  const duration = formatCreativeAssetDuration(facts.durationMs);
  if (duration) parts.push(duration);
  if (typeof facts.sampleRate === "number" && facts.sampleRate > 0) parts.push(`${facts.sampleRate} Hz`);
  return parts.join(" · ");
}

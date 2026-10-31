/** Track A honesty A21-N03: this-browser download artifact inventory.

有字节才摘要 — only claim handoffs with safe-integer size > 0.
handed_to_browser ≠ disk saved — persistence label never claims 已保存/落盘.
empty ≠ inventing ghost files from size-less or zero-byte journal rows.
*/
import type { DownloadHandoff } from "./transfers";

export type DownloadHandoffWithBytes = DownloadHandoff & { size: number };

export type BrowserDownloadArtifactInventory = {
  items: DownloadHandoffWithBytes[];
  totalBytes: number;
  empty: boolean;
};

/** True only when size is a safe integer strictly greater than zero. */
export function downloadHandoffHasActualBytes(
  item: Pick<DownloadHandoff, "size">,
): item is DownloadHandoffWithBytes {
  return Number.isSafeInteger(item.size) && (item.size as number) > 0;
}

/**
 * Inventory of this-browser download artifacts that may be summarized/listed.
 * Drops size-less and zero-byte rows; never upgrades state to disk-saved.
 */
export function inventoryBrowserDownloadArtifacts(
  handoffs: readonly DownloadHandoff[],
): BrowserDownloadArtifactInventory {
  const items = handoffs.filter(downloadHandoffHasActualBytes);
  let totalBytes = 0;
  for (const item of items) totalBytes += item.size;
  return { items, totalBytes, empty: items.length === 0 };
}

/** Persistence is always browser handoff — disk save is unobservable. */
export function downloadHandoffPersistenceLabel(
  item: Pick<DownloadHandoff, "state">,
): "handed_to_browser" {
  void item.state;
  return "handed_to_browser";
}

export function downloadHandoffClaimsDiskSaved(
  item: Pick<DownloadHandoff, "state">,
): boolean {
  void item.state;
  return false;
}

/** Short UI note: handoff ≠ confirmed disk write. */
export function downloadHandoffPersistenceNote(): string {
  return "已交给浏览器；本页不确认落盘";
}

/**
 * Summary line only when inventory has actual bytes; otherwise null (honest empty).
 * Callers must not invent a summary from zero-byte / size-less rows.
 */
export function summarizeBrowserDownloadArtifactInventory(
  inventory: BrowserDownloadArtifactInventory,
): { count: number; totalBytes: number; persistence: "handed_to_browser" } | null {
  if (inventory.empty || inventory.items.length === 0 || inventory.totalBytes <= 0) return null;
  return {
    count: inventory.items.length,
    totalBytes: inventory.totalBytes,
    persistence: "handed_to_browser",
  };
}

import { describe, expect, it } from "vitest";
import {
  downloadHandoffClaimsDiskSaved,
  downloadHandoffHasActualBytes,
  downloadHandoffPersistenceLabel,
  downloadHandoffPersistenceNote,
  inventoryBrowserDownloadArtifacts,
  summarizeBrowserDownloadArtifactInventory,
} from "./browser-download-artifact-inventory";
import type { DownloadHandoff } from "./transfers";

const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;

function handoff(partial: Partial<DownloadHandoff> & Pick<DownloadHandoff, "name">): DownloadHandoff {
  return {
    id: partial.id ?? id(1000),
    projectId: partial.projectId ?? id(10),
    name: partial.name,
    size: partial.size,
    at: partial.at ?? "2026-10-31T01:00:00.000Z",
    source: partial.source ?? "film",
    state: "handed_to_browser",
  };
}

describe("downloadHandoffHasActualBytes", () => {
  it("accepts only safe-integer size strictly greater than zero", () => {
    expect(downloadHandoffHasActualBytes({ size: 1 })).toBe(true);
    expect(downloadHandoffHasActualBytes({ size: 1024 })).toBe(true);
    expect(downloadHandoffHasActualBytes({ size: 0 })).toBe(false);
    expect(downloadHandoffHasActualBytes({ size: -1 })).toBe(false);
    expect(downloadHandoffHasActualBytes({ size: 1.5 })).toBe(false);
    expect(downloadHandoffHasActualBytes({ size: Number.NaN })).toBe(false);
    expect(downloadHandoffHasActualBytes({ size: Number.POSITIVE_INFINITY })).toBe(false);
    expect(downloadHandoffHasActualBytes({})).toBe(false);
    expect(downloadHandoffHasActualBytes({ size: undefined })).toBe(false);
  });
});

describe("inventoryBrowserDownloadArtifacts", () => {
  it("lists and totals only byte-backed handoffs; empty when none qualify", () => {
    const inventory = inventoryBrowserDownloadArtifacts([
      handoff({ name: "有字节.mp4", size: 100 }),
      handoff({ name: "零字节.bin", size: 0 }),
      handoff({ name: "无大小.jpg" }),
      handoff({ name: "字幕.srt", size: 50, source: "subtitle" }),
    ]);
    expect(inventory.empty).toBe(false);
    expect(inventory.items.map((item) => item.name)).toEqual(["有字节.mp4", "字幕.srt"]);
    expect(inventory.totalBytes).toBe(150);
    expect(inventory.items.every((item) => item.size > 0)).toBe(true);
  });

  it("returns honest empty for empty journal or only size-less/zero rows", () => {
    expect(inventoryBrowserDownloadArtifacts([])).toEqual({ items: [], totalBytes: 0, empty: true });
    expect(inventoryBrowserDownloadArtifacts([handoff({ name: "ghost", size: 0 }), handoff({ name: "no-size" })])).toEqual({
      items: [],
      totalBytes: 0,
      empty: true,
    });
  });
});

describe("persistence: handed_to_browser ≠ disk saved", () => {
  it("never claims disk save regardless of journaled state field", () => {
    const item = handoff({ name: "成片.mp4", size: 10 });
    expect(downloadHandoffPersistenceLabel(item)).toBe("handed_to_browser");
    expect(downloadHandoffClaimsDiskSaved(item)).toBe(false);
    expect(downloadHandoffClaimsDiskSaved({ state: "handed_to_browser" })).toBe(false);
    expect(downloadHandoffPersistenceNote()).toBe("已交给浏览器；本页不确认落盘");
    expect(downloadHandoffPersistenceNote()).not.toContain("已落盘");
    expect(downloadHandoffPersistenceNote()).not.toContain("下载完成");
  });
});

describe("summarizeBrowserDownloadArtifactInventory", () => {
  it("summarizes only when inventory has actual bytes; otherwise null", () => {
    expect(summarizeBrowserDownloadArtifactInventory({ items: [], totalBytes: 0, empty: true })).toBeNull();
    const withBytes = inventoryBrowserDownloadArtifacts([handoff({ name: "a.mp4", size: 20 }), handoff({ name: "b.srt", size: 5 })]);
    expect(summarizeBrowserDownloadArtifactInventory(withBytes)).toEqual({
      count: 2,
      totalBytes: 25,
      persistence: "handed_to_browser",
    });
  });
});

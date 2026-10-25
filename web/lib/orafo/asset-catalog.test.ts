import { describe, expect, it } from "vitest";
import { loadAssetCatalog, selectCatalogEntries, type CatalogEntry } from "./asset-catalog";
import type { LibrarySnapshot } from "./media-library";
import type { ProjectRow } from "./types";
import { OrafoApiError } from "./http";

function row(id: string): ProjectRow {
  return { id, branchId: `branch-${id}`, boardId: `board-${id}`, timelineId: `timeline-${id}`, name: `工程${id}`, kind: "blank", description: "仅是创作要求", status: "active", tags: [], revision: 1, createdAt: "2026-10-21T00:00:00Z", updatedAt: "2026-10-21T00:00:00Z" };
}
function snapshot(id: string): LibrarySnapshot {
  return { project: row(id), brief: { id: `brief-${id}`, revision: 1, goal: "仅是创作要求" }, entities: [], boardItems: [], relations: [], takes: [], assets: [] };
}
function entry(id: string, fields: Partial<CatalogEntry> = {}): CatalogEntry {
  return { id, key: `project:${id}`, projectId: "project", projectName: "雨夜来信", branchId: "branch", cardId: `card-${id}`, title: id, kind: "reference", media: "image", url: `/api/v1/assets/${id}/file`, adopted: false, ...fields };
}

describe("authorized asset catalog", () => {
  it('retains old-service browsing with an explicit unknown recycle classification',async()=>{
    const source=snapshot('project');source.assets.push({id:'original',name:'原件.png',mimeType:'image/png'});
    const result=await loadAssetCatalog({list:async()=>[source.project],read:async()=>source,trashed:async()=>{throw new OrafoApiError(404,{code:'not_found',message:'unsupported'})}});
    expect(result.recycleUnavailable).toBe(true);expect(result.items.some(item=>item.assetId==='original')).toBe(true);
  });
  it("hides recycled originals while retaining saved script text and refuses an unreadable recycle scope", async () => {
    const source = snapshot('project');
    source.assets.push({id:'recycled',name:'回收.png',mimeType:'image/png'});
    source.entities.push({id:'script',type:'script',title:'正文',content:'真实正文',revision:1});
    const transport={list:async()=>[source.project],read:async()=>source,trashed:async()=>new Set(['recycled'])};
    const result=await loadAssetCatalog(transport);
    expect(result.items.some(item=>item.assetId==='recycled')).toBe(false);
    await expect(loadAssetCatalog({...transport,trashed:async()=>{throw new Error('回收站未完整读取')}})).rejects.toThrow('回收站未完整读取');
  });
  it("bounds concurrent project reads and distinguishes failures from empty projects", async () => {
    const rows = Array.from({ length: 9 }, (_, i) => row(String(i)));
    let active = 0, peak = 0;
    const result = await loadAssetCatalog({ list: async () => rows, read: async (id) => {
      active++;
      peak = Math.max(peak, active);
      await new Promise((resolve) => setTimeout(resolve, Number(id) % 2));
      active--;
      if (id === "2") throw new Error("permission changed");
      return snapshot(id);
    } });
    expect(peak).toBe(4);
    expect(active).toBe(0);
    expect(result.projects.map((project) => project.id)).toEqual(["0", "1", "3", "4", "5", "6", "7", "8"]);
    expect(result.projects.every((project) => project.count === 0)).toBe(true);
    expect(result.failures).toEqual([{ id: "2", name: "工程2" }]);
    expect(result.items).toEqual([]);
  });

  it("rejects a failed project listing instead of presenting an empty studio", async () => {
    let reads = 0;
    await expect(loadAssetCatalog({ list: async () => { throw new Error("offline"); }, read: async (id) => { reads++; return snapshot(id); } })).rejects.toThrow("offline");
    expect(reads).toBe(0);
  });

  it("keeps saved script text and shared-file project locations, excluding virtual briefs and masks", async () => {
    const sources = [snapshot("first"), snapshot("second")];
    sources[0].entities.push({ id: "script", type: "script", title: "第一场", content: "雨停之后，她打开信。", revision: 1 });
    sources[0].boardItems.push({ id: "script-board", entityId: "script", x: 0, y: 0, revision: 1 });
    for (const source of sources) {
      source.assets.push({ id: "same-file", mimeType: "image/png", name: "原件.png" }, { id: "mask", mimeType: "image/png", metadata: { purpose: "mask" } });
      source.entities.push({ id: "hero", type: "character", title: "信使", revision: 1 });
      source.boardItems.push({ id: "hero-board", entityId: "hero", x: 100, y: 0, revision: 1 });
      source.takes.push({ id: "same-take", entityId: "hero", assetId: "same-file", selected: source.project.id === "first", revision: 1, createdAt: "2026-10-21T00:00:00Z" });
    }
    const result = await loadAssetCatalog({ list: async () => sources.map((source) => source.project), read: async (id) => sources.find((source) => source.project.id === id)! });
    expect(result.items.filter((asset) => asset.media === "text")).toEqual([expect.objectContaining({ projectId: "first", kind: "script", cardId: "script", prompt: "雨停之后，她打开信。" })]);
    const shared = result.items.filter((asset) => asset.assetId === "same-file");
    expect(shared).toHaveLength(2);
    expect(new Set(shared.map((asset) => asset.key)).size).toBe(2);
    expect(shared.map((asset) => asset.adopted)).toEqual([true, false]);
    expect(result.items.some((asset) => asset.assetId === "mask")).toBe(false);
    expect(result.projects.map((project) => project.count)).toEqual([2, 1]);
  });

  it("does not expose a snapshot returned for a different project", async () => {
    const result = await loadAssetCatalog({ list: async () => [row("requested")], read: async () => snapshot("different") });
    expect(result.items).toEqual([]);
    expect(result.projects).toEqual([]);
    expect(result.failures).toEqual([{ id: "requested", name: "工程requested" }]);
  });
});

describe("asset browsing", () => {
  it("combines project, medium, purpose and adoption filters without mutating the source", () => {
    const input = [
      entry("hero", { kind: "character", adopted: true, tags: ["主角"], fileName: "Hero.PNG" }),
      entry("draft", { kind: "character" }),
      entry("other-project", { kind: "character", adopted: true, projectId: "other" }),
      entry("speech", { kind: "voice", media: "audio", adopted: true }),
    ];
    const before = JSON.stringify(input);
    expect(selectCatalogEntries(input, { projectId: "project", media: "image", kind: "character", adoption: "adopted", query: " hero.png " }).map((asset) => asset.id)).toEqual(["hero"]);
    expect(selectCatalogEntries(input, { query: "雨夜来信", media: "audio" }).map((asset) => asset.id)).toEqual(["speech"]);
    expect(selectCatalogEntries(input, { query: "主角" }).map((asset) => asset.id)).toEqual(["hero"]);
    expect(JSON.stringify(input)).toBe(before);
  });

  it("keeps missing or invalid timestamps last in both time orders, with stable ties", () => {
    const input = [entry("missing"), entry("new", { createdAt: 20 }), entry("invalid", { createdAt: NaN }), entry("old", { createdAt: 10 }), entry("tied", { createdAt: 20 })];
    expect(selectCatalogEntries(input).map((asset) => asset.id)).toEqual(["new", "tied", "old", "missing", "invalid"]);
    expect(selectCatalogEntries(input, { order: "oldest" }).map((asset) => asset.id)).toEqual(["old", "new", "tied", "missing", "invalid"]);
    expect(input.map((asset) => asset.id)).toEqual(["missing", "new", "invalid", "old", "tied"]);
    expect(selectCatalogEntries([entry("b"), entry("a"), entry("a-second", { title: "a" })], { order: "name" }).map((asset) => asset.id)).toEqual(["a", "a-second", "b"]);
  });
});

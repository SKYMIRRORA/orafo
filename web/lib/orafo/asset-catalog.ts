import { snapshotCandidates, snapshotToProject } from "./mapping";
import type { LibrarySnapshot } from "./media-library";
import { getSnapshot, listProjectRows } from "./projects";
import { api, OrafoApiError } from "./http";
import type { ProjectRow } from "./types";
import { filterWorkspaceAssets, snapshotWorkspaceMedia, type WorkspaceAsset } from "./workspace-assets";

export type CatalogEntry = WorkspaceAsset & { key: string; projectId: string; projectName: string; branchId: string };
export type CatalogProject = { id: string; name: string; branchId: string; count: number };
export type CatalogResult = { items: CatalogEntry[]; projects: CatalogProject[]; failures: { id: string; name: string }[]; recycleUnavailable?: boolean };
export type CatalogTransport = { list: () => Promise<ProjectRow[]>; read: (id: string) => Promise<LibrarySnapshot>; trashed?: () => Promise<ReadonlySet<string>> };
async function readTrashedAssetIds(): Promise<ReadonlySet<string>> {
  const ids = new Set<string>(); let cursor = ''; let pages = 0;
  do {
    let page: {items:{assetId:string}[];nextCursor?:string};
    page = await api.request('GET', `/assets/trash?limit=50&cursor=${encodeURIComponent(cursor)}`);
    if (!Array.isArray(page.items)) throw new Error('回收站范围无法核对');
    page.items.forEach(item => ids.add(item.assetId)); cursor = page.nextCursor || '';
    if (++pages > 200) throw new Error('回收站未完整读取，资产列表暂未更新');
  } while (cursor);
  return ids;
}
export type CatalogFilter = {
  query?: string;
  projectId?: string;
  media?: "all" | WorkspaceAsset["media"];
  kind?: "all" | WorkspaceAsset["kind"];
  adoption?: "all" | "adopted" | "unadopted";
  order?: "newest" | "oldest" | "name";
};

/** Read the existing, authorized project records without creating another asset store. */
export async function loadAssetCatalog(transport: CatalogTransport = {
  list: () => listProjectRows("active"),
  read: getSnapshot,
  trashed: readTrashedAssetIds,
}): Promise<CatalogResult> {
  let recycleUnavailable=false;
  const [rows, trashed] = await Promise.all([transport.list(), (transport.trashed?.() ?? Promise.resolve(new Set<string>())).catch(reason=>{
    if(reason instanceof OrafoApiError&&reason.status===404){recycleUnavailable=true;return new Set<string>()}throw reason;
  })]);
  const results: ({ project: CatalogProject; items: CatalogEntry[] } | null)[] = rows.map(() => null);
  let next = 0;
  await Promise.all(Array.from({ length: Math.min(4, rows.length) }, async () => {
    while (next < rows.length) {
      const position = next++;
      const row = rows[position];
      try {
        const snapshot = await transport.read(row.id);
        if (snapshot.project.id !== row.id) throw new Error("资产所属工程无法核对");
        const { project, index } = snapshotToProject(snapshot);
        const items = snapshotWorkspaceMedia(project, snapshotCandidates(snapshot), snapshot)
          // A virtual story card contains the creation brief, not a saved script.
          .filter((asset) => !(asset.kind === "script" && asset.media === "text" && asset.cardId === index.virtual.script))
          .filter((asset) => !asset.assetId || !trashed.has(asset.assetId))
          .map((asset): CatalogEntry => ({
            ...asset,
            key: `${row.id}:${asset.id}`,
            projectId: row.id,
            projectName: snapshot.project.name,
            branchId: snapshot.project.branchId,
          }));
        results[position] = { project: { id: row.id, name: snapshot.project.name, branchId: snapshot.project.branchId, count: items.length }, items };
      } catch {
        // Keep a failed project distinguishable from an empty project.
      }
    }
  }));
  return {
    items: results.flatMap((result) => result?.items ?? []),
    projects: results.flatMap((result) => result ? [result.project] : []),
    failures: rows.flatMap((row, position) => results[position] ? [] : [{ id: row.id, name: row.name }]),
    ...(recycleUnavailable?{recycleUnavailable:true}:{}),
  };
}

export function selectCatalogEntries(items: CatalogEntry[], filter: CatalogFilter = {}): CatalogEntry[] {
  const query = filter.query?.trim().toLocaleLowerCase() ?? "";
  const filtered = filterWorkspaceAssets(items, { media: filter.media, kind: filter.kind, adoption: filter.adoption }) as CatalogEntry[];
  const selected = filtered.filter((asset) =>
    (!filter.projectId || filter.projectId === "all" || asset.projectId === filter.projectId)
    && (!query || `${asset.title}\n${asset.projectName}\n${asset.prompt ?? ""}\n${asset.fileName ?? ""}\n${asset.purpose ?? ""}\n${(asset.tags ?? []).join(" ")}`.toLocaleLowerCase().includes(query)),
  );
  return selected.sort((a, b) => {
    if (filter.order === "name") return a.title.localeCompare(b.title, "zh-CN");
    const at = typeof a.createdAt === "number" && Number.isFinite(a.createdAt) ? a.createdAt : null;
    const bt = typeof b.createdAt === "number" && Number.isFinite(b.createdAt) ? b.createdAt : null;
    if (at === null || bt === null) return at === bt ? 0 : at === null ? 1 : -1;
    return filter.order === "oldest" ? at - bt : bt - at;
  });
}

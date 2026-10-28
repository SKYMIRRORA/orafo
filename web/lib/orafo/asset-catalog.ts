import { snapshotCandidates, snapshotToProject } from "./mapping";
import type { LibrarySnapshot } from "./media-library";
import { getSnapshot, listProjectRows } from "./projects";
import { api, OrafoApiError } from "./http";
import type { ProjectRow } from "./types";
import { filterWorkspaceAssets, snapshotWorkspaceMedia, type WorkspaceAsset } from "./workspace-assets";

export type CatalogEntry = WorkspaceAsset & { key: string; projectId: string; projectName: string; branchId: string };
export type CatalogProject = { id: string; name: string; branchId: string; count: number; status?: string };
export type CatalogResult = { items: CatalogEntry[]; projects: CatalogProject[]; failures: { id: string; name: string }[]; recycleUnavailable?: boolean };
export type CatalogTransport = { list: () => Promise<ProjectRow[]>; read: (id: string) => Promise<LibrarySnapshot>; trashed?: (assetIds:readonly string[]) => Promise<ReadonlySet<string>> };
export async function readTrashedAssetIds(assetIds:readonly string[]):Promise<ReadonlySet<string>>{
 const requested=[...new Set(assetIds)],trashed=new Set<string>();let next=0;
 await Promise.all(Array.from({length:Math.min(4,Math.ceil(requested.length/100))},async()=>{while(next<requested.length){const batch=requested.slice(next,next+=100);let states:{assetId:string;trashed:boolean}[];
  try{const result=await api.request<{workspaceId:string;states:{assetId:string;trashed:boolean}[]}>('GET','/assets/trash/status?'+new URLSearchParams({ids:batch.join(',')}));states=result.states}catch(error){if(!(error instanceof OrafoApiError)||error.status!==404)throw error;states=[];for(const id of batch)states.push(await api.request('GET',`/assets/${encodeURIComponent(id)}/trash`))}
  if(!Array.isArray(states)||states.length!==batch.length||new Set(states.map(item=>item.assetId)).size!==batch.length||states.some(item=>!batch.includes(item.assetId)||typeof item.trashed!=='boolean'))throw new Error('回收站原件范围无法核对');for(const item of states)if(item.trashed)trashed.add(item.assetId);
 }}));return trashed;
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
  list: () => scope === "all" ? Promise.all([listProjectRows("active"),listProjectRows("archived")]).then(groups=>groups.flat()) : listProjectRows(scope),
  read: getSnapshot,
  trashed: readTrashedAssetIds,
}, scope: "active" | "archived" | "all" = "active"): Promise<CatalogResult> {
  let recycleUnavailable=false;
  const rows=await transport.list();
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
          .map((asset): CatalogEntry => ({
            ...asset,
            key: `${row.id}:${asset.id}`,
            projectId: row.id,
            projectName: snapshot.project.name,
            branchId: snapshot.project.branchId,
          }));
        results[position] = { project: { id: row.id, name: snapshot.project.name, branchId: snapshot.project.branchId, count: items.length, status: row.status }, items };
      } catch {
        // Keep a failed project distinguishable from an empty project.
      }
    }
  }));
  const assetIds=results.flatMap(result=>result?.items.flatMap(item=>item.assetId?[item.assetId]:[])??[]);
  const trashed=await (transport.trashed?.(assetIds)??Promise.resolve(new Set<string>())).catch(reason=>{if(reason instanceof OrafoApiError&&reason.status===404){recycleUnavailable=true;return new Set<string>()}throw reason});
  for(const result of results)if(result){result.items=result.items.filter(item=>!item.assetId||!trashed.has(item.assetId));result.project.count=result.items.length}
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

import {api} from './http';
import { getSnapshot, listProjectRows } from './projects';
import { listLibraryUploads, type LibraryUpload, type LibraryUploadListing } from './media-library';
import type { ProjectRow } from './types';

export type TransferScope = { workspaceId: string; userId: string };
export type DownloadHandoff = { id: string; projectId: string; name: string; size?: number; at: string; source: 'asset' | 'film' | 'subtitle'; assetId?:string; state: 'handed_to_browser' };
export type TransferUpload = LibraryUpload & { projectName: string };
export type TransferUploads = { items: TransferUpload[]; projects: Pick<ProjectRow, 'id' | 'name' | 'branchId'>[]; failures: { id: string; name: string }[]; possiblyTruncated: boolean;nextCursor?:string };
export const TRANSFERS_CHANGED = 'orafo:download-handoffs-changed';
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const STATES = new Set(['uploading', 'checking', 'completed', 'failed', 'cancelled', 'expired']);
const SOURCES = new Set(['asset', 'film', 'subtitle']);
const key = (scope: TransferScope) => `orafo:download-handoffs:v1:${scope.workspaceId}:${scope.userId}`;
function browserStorage(): Pick<Storage, 'getItem' | 'setItem'> | undefined { try { return typeof window === 'undefined' ? undefined : window.localStorage; } catch { return undefined; } }

/** Only the existing server-authorized upload lists; no resume/complete writes. */
export async function loadTransferUploads(transport: { projects: () => Promise<ProjectRow[]>; uploads: (projectId: string, branchId: string) => Promise<LibraryUploadListing> } = { projects: () => listProjectRows('active'), uploads: listLibraryUploads }): Promise<TransferUploads> {
  const projects = await transport.projects();
  const rows: TransferUpload[][] = projects.map(() => []);
  const failures: { id: string; name: string }[] = [];
  let next = 0;
  let possiblyTruncated = projects.length >= 2000;
  await Promise.all(Array.from({ length: Math.min(4, projects.length) }, async () => {
    while (next < projects.length) {
      const index = next++;
      const project = projects[index];
      try {
        const result = await transport.uploads(project.id, project.branchId);
        if (!Array.isArray(result.items) || result.items.some(item => item.projectId !== project.id || item.branchId !== project.branchId || !UUID.test(item.id) || !STATES.has(item.state) || !Number.isFinite(item.size) || item.size <= 0 || !Number.isFinite(item.receivedBytes) || item.receivedBytes < 0)) throw new Error('upload scope mismatch');
        if (result.items.length >= 200) possiblyTruncated = true;
        rows[index] = result.items.map(item => ({ ...item, projectName: project.name }));
      } catch { failures.push({ id: project.id, name: project.name }); }
    }
  }));
  return { items: rows.flat(), projects: projects.map(({ id, name, branchId }) => ({ id, name, branchId })), failures, possiblyTruncated };
}

export function readDownloadHandoffs(scope: TransferScope, storage = browserStorage()): DownloadHandoff[] {
  if (!UUID.test(scope.workspaceId) || !UUID.test(scope.userId) || !storage) return [];
  try {
    const values: unknown = JSON.parse(storage.getItem(key(scope)) || '[]');
    if (!Array.isArray(values)) return [];
    return values.filter((value): value is DownloadHandoff => !!value && typeof value === 'object' && UUID.test(value.id) && UUID.test(value.projectId) && typeof value.name === 'string' && value.name.length > 0 && value.name.length <= 300 && Number.isFinite(Date.parse(value.at)) && SOURCES.has(value.source) && (value.assetId===undefined||UUID.test(value.assetId)) && value.state === 'handed_to_browser' && (value.size === undefined || (Number.isSafeInteger(value.size) && value.size > 0))).slice(0, 200);
  } catch { return []; }
}

/** A browser handoff is observable; saving to disk is not. Never store URLs. Size stored only when > 0 (A21-N03). */
export function recordDownloadHandoff(scope: TransferScope, value: Pick<DownloadHandoff, 'projectId' | 'name' | 'size' | 'source' | 'assetId'>, storage = browserStorage()): boolean {
  if (!storage || !UUID.test(scope.workspaceId) || !UUID.test(scope.userId) || !UUID.test(value.projectId) || !SOURCES.has(value.source) || !value.name.trim()) return false;
  try {
    const entry: DownloadHandoff = { id: crypto.randomUUID(), projectId: value.projectId, name: value.name.trim().slice(0, 300), ...(Number.isSafeInteger(value.size) && value.size! > 0 ? { size: value.size } : {}), source: value.source,...(value.assetId&&UUID.test(value.assetId)?{assetId:value.assetId}:{}), state: 'handed_to_browser', at: new Date().toISOString() };
    storage.setItem(key(scope), JSON.stringify([entry, ...readDownloadHandoffs(scope, storage)].slice(0, 200)));
    if (typeof window !== 'undefined') window.dispatchEvent(new Event(TRANSFERS_CHANGED));
    return true;
  } catch { return false; }
}

export function transferBytes(value: number) {
  if (value < 1024) return `${value} B`;
  if (value < 1024 ** 2) return `${(value / 1024).toFixed(1)} KB`;
  if (value < 1024 ** 3) return `${(value / 1024 ** 2).toFixed(1)} MB`;
  return `${(value / 1024 ** 3).toFixed(1)} GB`;
}

export function uploadTransferLabel(item: Pick<LibraryUpload, 'state'>): string {
  return ({ uploading: '等待继续上传', checking: '等待完成校验', completed: '已登记原件', failed: '校验失败', cancelled: '已取消', expired: '已过期' })[item.state];
}

export async function checkTransferProject(item: Pick<TransferUpload, 'projectId' | 'branchId'>, read: (id: string) => Promise<{ project: { id: string; branchId: string } }> = getSnapshot): Promise<void> {
  const snapshot = await read(item.projectId);
  if (snapshot.project.id !== item.projectId || snapshot.project.branchId !== item.branchId) throw new Error('当前方案已变化。请在原项目核对原方案，本页没有继续或重建上传。');
}

// R-1029-02 W07：刷新记录时保留仍有效的项目筛选；目标项目不再出现在
// 新列表（或切换账号）时才回退到「全部」。
export function retainTransferProjectFilter(projectId: string, projects: readonly { id: string }[]): string {
  if (projectId === 'all') return 'all';
  return projects.some(project => project.id === projectId) ? projectId : 'all';
}
export async function loadTransferHistory(options:{before?:string;projectId?:string;scope?:string;q?:string}={}){const params=new URLSearchParams();for(const[key,value]of Object.entries(options))if(value&&value!=='all')params.set(key,value);const result=await api.request<{items:TransferUpload[];nextCursor:string}>('GET','/uploads/history'+(params.size?'?'+params.toString():''));if(!Array.isArray(result.items)||result.items.length>50||typeof result.nextCursor!=='string'||result.nextCursor!==''&&!UUID.test(result.nextCursor)||result.items.some(item=>!UUID.test(item.id)||!UUID.test(item.projectId)||!UUID.test(item.branchId)||!STATES.has(item.state)||typeof item.projectName!=='string'||!Number.isSafeInteger(item.size)||item.size<=0||!Number.isSafeInteger(item.receivedBytes)||item.receivedBytes<0||item.receivedBytes>item.size))throw Error('传输历史范围无法核对');return {items:result.items,projects:Array.from(new Map(result.items.map(item=>[item.projectId,{id:item.projectId,name:item.projectName,branchId:item.branchId}])).values()),failures:[],possiblyTruncated:!!result.nextCursor,nextCursor:result.nextCursor} satisfies TransferUploads}

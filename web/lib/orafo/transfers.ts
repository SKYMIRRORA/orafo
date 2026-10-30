import { getSnapshot, listProjectRows } from './projects';
import { listLibraryUploads, type LibraryUpload, type LibraryUploadListing } from './media-library';
import type { ProjectRow } from './types';

export type TransferScope = { workspaceId: string; userId: string };
export type DownloadHandoff = { id: string; projectId: string; name: string; size?: number; at: string; source: 'asset' | 'film' | 'subtitle'; state: 'handed_to_browser' };
export type TransferUpload = LibraryUpload & { projectName: string };
export type TransferUploads = { items: TransferUpload[]; projects: Pick<ProjectRow, 'id' | 'name' | 'branchId'>[]; failures: { id: string; name: string }[]; possiblyTruncated: boolean };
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
    return values.filter((value): value is DownloadHandoff => !!value && typeof value === 'object' && UUID.test(value.id) && UUID.test(value.projectId) && typeof value.name === 'string' && value.name.length > 0 && value.name.length <= 300 && Number.isFinite(Date.parse(value.at)) && SOURCES.has(value.source) && value.state === 'handed_to_browser' && (value.size === undefined || (Number.isSafeInteger(value.size) && value.size >= 0))).slice(0, 200);
  } catch { return []; }
}

/** A browser handoff is observable; saving to disk is not. Never store URLs. */
export function recordDownloadHandoff(scope: TransferScope, value: Pick<DownloadHandoff, 'projectId' | 'name' | 'size' | 'source'>, storage = browserStorage()): boolean {
  if (!storage || !UUID.test(scope.workspaceId) || !UUID.test(scope.userId) || !UUID.test(value.projectId) || !SOURCES.has(value.source) || !value.name.trim()) return false;
  try {
    const entry: DownloadHandoff = { id: crypto.randomUUID(), projectId: value.projectId, name: value.name.trim().slice(0, 300), ...(Number.isSafeInteger(value.size) && value.size! >= 0 ? { size: value.size } : {}), source: value.source, state: 'handed_to_browser', at: new Date().toISOString() };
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

/** Honest empty copy for transfer list: distinguish filter miss vs true empty, and keep W08 scope visible. */
export function transferListEmptyCopy(input: {
  pane: 'uploads' | 'downloads';
  query: string;
  projectId: string;
  state: string;
}): { title: string; description: string; filtered: boolean } {
  const filtered = Boolean(input.query.trim() || input.projectId !== 'all' || input.state !== 'all');
  if (filtered) {
    return {
      title: '没有匹配的记录',
      description: '当前筛选没有结果。可清除筛选后再看；上传仍只覆盖未归档项目当前方案（每项目最近最多 200 项），下载仅本浏览器已接入交付。',
      filtered: true,
    };
  }
  if (input.pane === 'uploads') {
    return {
      title: '还没有读到上传记录',
      description: '从资产库上传原件后，可在这里核对上传状态。只展示未归档项目当前方案；每项目最近最多 200 项，更早、其他方案或归档项目请回原项目核对。',
      filtered: false,
    };
  }
  return {
    title: '这里还没有下载交付记录',
    description: '从已接入的下载入口交给浏览器后，记录会出现在这里。本页不确认浏览器是否已保存到磁盘，也不提供自动重下链接。',
    filtered: false,
  };
}

/** W09: download pane project filter must include handoff projectIds, not only upload project list. */
export function transferDownloadProjectOptions(
  uploadProjects: readonly { id: string; name: string }[],
  downloads: readonly { projectId: string }[],
): { id: string; name: string }[] {
  const names = new Map(uploadProjects.map(project => [project.id, project.name] as const));
  const ids: string[] = [];
  const seen = new Set<string>();
  for (const item of downloads) {
    if (!item.projectId || seen.has(item.projectId)) continue;
    seen.add(item.projectId);
    ids.push(item.projectId);
  }
  return ids
    .map(id => ({ id, name: names.get(id) ?? "原项目（名称暂未读到）" }))
    .sort((a, b) => a.name.localeCompare(b.name, "zh-CN"));
}


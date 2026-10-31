import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { DownloadTransferRow, UploadTransferRow } from '../../components/transfer-center';
import { checkTransferProject, loadTransferUploads, readDownloadHandoffs, recordDownloadHandoff, retainTransferProjectFilter, type TransferUpload } from './transfers';
import type { ProjectRow } from './types';
import type { LibraryUploadListing } from './media-library';

const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const scope = { workspaceId: id(1), userId: id(2) };
const project = (n: number): ProjectRow => ({ id: id(n), branchId: id(n + 100), boardId: id(n + 200), timelineId: id(n + 300), name: `工程${n}`, kind: 'agent', description: '', status: 'active', tags: [], revision: 1, createdAt: '', updatedAt: '' });
const upload = (n: number, state: TransferUpload['state'] = 'uploading'): TransferUpload => ({ id: id(n + 1000), projectId: id(n), branchId: id(n + 100), projectName: `工程${n}`, name: '原件.mp4', kind: 'video', mimeType: 'video/mp4', size: 1000, sha256: 'a'.repeat(64), chunkSize: 500, state, receivedBytes: 500, parts: [] });
const listing = (items: TransferUpload[]): LibraryUploadListing => ({ items, quota: { limits: {}, usedBytes: 0, reservedBytes: 0, limitBytes: 10000 } });
function memory() { const values = new Map<string, string>(); return { values, getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); } }; }

describe('transfer upload reading', () => {
  it('uses the existing project and current-branch lists without writes and keeps failures distinct from empty projects', async () => {
    const projects = vi.fn(async () => [project(10), project(11), project(12)]);
    const uploads = vi.fn(async (projectId: string, branchId: string) => {
      expect(branchId).toBe(id(Number(projectId.slice(-12)) + 100));
      if (projectId === id(11)) throw new Error('unavailable');
      return listing(projectId === id(10) ? [upload(10)] : []);
    });
    const result = await loadTransferUploads({ projects, uploads });
    expect(result.items.map(item => item.projectId)).toEqual([id(10)]);
    expect(result.failures).toEqual([{ id: id(11), name: '工程11' }]);
    expect(result.projects).toHaveLength(3);
    expect(result.possiblyTruncated).toBe(false);
    expect(projects).toHaveBeenCalledTimes(1);
    expect(uploads).toHaveBeenCalledTimes(3);
  });

  it('rejects a response from another project or branch instead of presenting it under the requested project', async () => {
    const wrongProject = upload(11);
    const result = await loadTransferUploads({ projects: async () => [project(10)], uploads: async () => listing([wrongProject]) });
    expect(result.items).toEqual([]);
    expect(result.failures).toEqual([{ id: id(10), name: '工程10' }]);
    const wrongBranch = { ...upload(10), branchId: id(999) };
    const branchResult = await loadTransferUploads({ projects: async () => [project(10)], uploads: async () => listing([wrongBranch]) });
    expect(branchResult.items).toEqual([]);
    expect(branchResult.failures).toHaveLength(1);
  });

  it('makes the server 200-record limit observable', async () => {
    const result = await loadTransferUploads({ projects: async () => [project(10)], uploads: async () => listing(Array.from({ length: 200 }, (_, n) => ({ ...upload(10), id: id(n + 1000) }))) });
    expect(result.items).toHaveLength(200);
    expect(result.possiblyTruncated).toBe(true);
  });

  it('bounds simultaneous project reads to four', async () => {
    let active = 0; let peak = 0;
    await loadTransferUploads({ projects: async () => Array.from({ length: 13 }, (_, n) => project(n + 10)), uploads: async () => { active++; peak = Math.max(peak, active); await Promise.resolve(); active--; return listing([]); } });
    expect(peak).toBe(4);
    expect(active).toBe(0);
  });

  it('checks the original branch before navigating and refuses a changed current branch', async () => {
    const read = vi.fn(async (projectId: string) => ({ project: { id: projectId, branchId: id(110) } }));
    await expect(checkTransferProject(upload(10), read)).resolves.toBeUndefined();
    await expect(checkTransferProject(upload(10), async () => ({ project: { id: id(10), branchId: id(999) } }))).rejects.toThrow('当前方案已变化');
    expect(read).toHaveBeenCalledWith(id(10));
  });

  it('keeps a still-visible project filter across refreshes and falls back when it leaves the list', () => {
    const projects = [{ id: id(10) }, { id: id(11) }];
    expect(retainTransferProjectFilter(id(10), projects)).toBe(id(10));
    expect(retainTransferProjectFilter(id(12), projects)).toBe('all');
    expect(retainTransferProjectFilter('all', projects)).toBe('all');
    expect(retainTransferProjectFilter(id(10), [])).toBe('all');
  });
});

describe('local download handoff journal', () => {
  it('isolates both account and workspace and stores handoff facts without URLs or a saved-to-disk claim', () => {
    const storage = memory();
    expect(recordDownloadHandoff(scope, { projectId: id(10), name: '原件.jpg', size: 200, source: 'asset', url: 'blob:private' } as Parameters<typeof recordDownloadHandoff>[1], storage)).toBe(true);
    const [entry] = readDownloadHandoffs(scope, storage);
    expect(entry).toMatchObject({ projectId: id(10), name: '原件.jpg', source: 'asset', state: 'handed_to_browser', size: 200 });
    expect(Number.isFinite(Date.parse(entry.at))).toBe(true);
    expect(readDownloadHandoffs({ ...scope, userId: id(3) }, storage)).toEqual([]);
    expect(readDownloadHandoffs({ ...scope, workspaceId: id(4) }, storage)).toEqual([]);
    expect([...storage.values.values()][0]).not.toContain('blob:');
    expect([...storage.values.values()][0]).not.toContain('completed');
  });

  it('keeps the latest 200 handoffs and does not throw when browser storage is disabled', () => {
    const storage = memory();
    for (let n = 0; n < 202; n++) recordDownloadHandoff(scope, { projectId: id(10), name: `文件${n}`, size: 10 + n, source: 'film' }, storage);
    const values = readDownloadHandoffs(scope, storage);
    expect(values).toHaveLength(200);
    expect(values[0].name).toBe('文件201');
    expect(values[199].name).toBe('文件2');
    expect(recordDownloadHandoff(scope, { projectId: id(10), name: '文件', source: 'subtitle' }, { getItem: () => null, setItem: () => { throw new Error('denied'); } })).toBe(false);
  });

  it('ignores corrupted or invented local states instead of displaying a fake download completion', () => {
    const storage = memory();
    recordDownloadHandoff(scope, { projectId: id(10), name: '文件', source: 'film' }, storage);
    const [key, raw] = [...storage.values.entries()][0];
    const rows = JSON.parse(raw); rows[0].state = 'saved'; storage.setItem(key, JSON.stringify(rows));
    expect(readDownloadHandoffs(scope, storage)).toEqual([]);
    storage.setItem(key, 'not JSON');
    expect(readDownloadHandoffs(scope, storage)).toEqual([]);
  });

  it('never breaks an existing download when local journal identity generation is unavailable', () => {
    vi.stubGlobal('crypto', { randomUUID: () => { throw new Error('unavailable'); } });
    try { expect(recordDownloadHandoff(scope, { projectId: id(10), name: '文件', source: 'film' }, memory())).toBe(false); }
    finally { vi.unstubAllGlobals(); }
  });

  it('A21-N03: does not journal size 0 as a byte claim; omits invalid size on record', () => {
    const storage = memory();
    expect(recordDownloadHandoff(scope, { projectId: id(10), name: '空文件.bin', size: 0, source: 'film' }, storage)).toBe(true);
    const [entry] = readDownloadHandoffs(scope, storage);
    expect(entry.name).toBe('空文件.bin');
    expect(entry.size).toBeUndefined();
  });

  it('A21-N03: drops journaled size 0 on read instead of summarizing zero bytes', () => {
    const storage = memory();
    recordDownloadHandoff(scope, { projectId: id(10), name: 'ok.mp4', size: 50, source: 'film' }, storage);
    const [key, raw] = [...storage.values.entries()][0];
    const rows = JSON.parse(raw);
    rows.unshift({ id: id(2000), projectId: id(10), name: 'zero.bin', size: 0, source: 'film', state: 'handed_to_browser', at: new Date().toISOString() });
    storage.setItem(key, JSON.stringify(rows));
    const values = readDownloadHandoffs(scope, storage);
    expect(values.map(item => item.name)).toEqual(['ok.mp4']);
    expect(values.every(item => item.size === undefined || item.size > 0)).toBe(true);
  });
});

describe('transfer display', () => {
  it('distinguishes confirmed upload bytes from completed registration and gives no direct upload mutation action', () => {
    const pending = renderToStaticMarkup(createElement(UploadTransferRow, { item: upload(10), onOpenProject: vi.fn() }));
    expect(pending).toContain('50% 已确认');
    expect(pending).toContain('等待继续上传');
    expect(pending).toContain('回原项目继续');
    expect(pending).not.toContain('已登记原件');
    expect(pending).not.toContain('取消上传');
    const completed = renderToStaticMarkup(createElement(UploadTransferRow, { item: upload(10, 'completed'), onOpenProject: vi.fn() }));
    expect(completed).toContain('已登记原件');
    expect(completed).not.toContain('<progress');
  });

  it('describes downloads as browser handoffs with no automatic repeat-download link', () => {
    const html = renderToStaticMarkup(createElement(DownloadTransferRow, { item: { id: id(1000), projectId: id(10), name: '成片.mp4', size: 100, source: 'film', state: 'handed_to_browser', at: '2026-10-21T01:00:00Z' }, onOpenProject: vi.fn() }));
    expect(html).toContain('已交给浏览器');
    expect(html).toContain('成片.mp4');
    expect(html).toContain('100 B');
    expect(html).toContain('本页不确认落盘');
    expect(html).not.toContain('下载完成');
    expect(html).not.toContain('已落盘');
    expect(html).not.toContain('href=');
    expect(html).toContain('打开原项目');
  });

  it('A21-N03: does not render a byte summary for size-less or zero-size handoff rows', () => {
    const missing = renderToStaticMarkup(createElement(DownloadTransferRow, { item: { id: id(1001), projectId: id(10), name: '无大小.jpg', source: 'asset', state: 'handed_to_browser', at: '2026-10-21T01:00:00Z' }, onOpenProject: vi.fn() }));
    expect(missing).toContain('无大小.jpg');
    expect(missing).not.toMatch(/\d+(\.\d+)?\s*(B|KB|MB|GB)/);
    const zero = renderToStaticMarkup(createElement(DownloadTransferRow, { item: { id: id(1002), projectId: id(10), name: '零字节.bin', size: 0, source: 'film', state: 'handed_to_browser', at: '2026-10-21T01:00:00Z' }, onOpenProject: vi.fn() }));
    expect(zero).not.toContain('0 B');
  });
});

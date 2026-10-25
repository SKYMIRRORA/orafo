import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { ProjectArchiveImport, ProjectArchiveImportContent } from '@/components/project-archive-import';
import type { ArchiveImportEntryState } from './project-archive-import-entry';

const empty: ArchiveImportEntryState = { ready: true, pending: null, receipt: null, cleanupWarning: false };
const props = () => ({ state: empty, file: null, name: '', busy: '', error: '', onFile: vi.fn(), onName: vi.fn(), onSubmit: vi.fn(), onRead: vi.fn(), onOpen: vi.fn(), onClose: vi.fn() });
describe('complete archive dialog content', () => {
  it('shows a ZIP-only explicit confirmation and does not submit or open during rendering', () => {
    const input = props(), html = renderToStaticMarkup(createElement(ProjectArchiveImportContent, input));
    for (const text of ['.zip', '1 GB', '只读分享包', 'JSON 项目', '确认导入', '不自动生成']) expect(html).toContain(text);
    expect(input.onSubmit).not.toHaveBeenCalled(); expect(input.onOpen).not.toHaveBeenCalled();
    expect(renderToStaticMarkup(createElement(ProjectArchiveImport, { open: false, onOpenChange: vi.fn(), scopeKey: 'user:workspace', onImported: input.onOpen }))).toBe('');
  });
  it('locks the original name and only offers rechecking an unknown import', () => {
    const input = props();
    const html = renderToStaticMarkup(createElement(ProjectArchiveImportContent, { ...input, name: '新名称', state: { ...empty, pending: { operationId: 'original', fileName: '原工程.zip', fileSize: 2000, name: '原名称' } } }));
    for (const text of ['核对原导入', '原名称', '原工程.zip', 'readOnly']) expect(html).toContain(text);
    for (const text of ['确认导入', '新名称', '放弃原导入', '重新创建']) expect(html).not.toContain(text);
    expect(input.onSubmit).not.toHaveBeenCalled();
  });
  it('offers a read-only original-operation query without selecting bytes and reports the hold', () => {
    const input = props(), onInspect = vi.fn();
    const html = renderToStaticMarkup(createElement(ProjectArchiveImportContent, { ...input, onInspect, state: { ...empty, pending: { operationId: 'original-op', fileName: '原工程.zip', fileSize: 2000, name: '原名称' }, operation: { operationId: 'original-op', name: '原名称', state: 'awaiting_reconciliation', reservedBytes: 2000, projectId: null, branchId: null } } }));
    for (const text of ['查询原操作', 'original-op', '素材预留', '不会自动删除原件']) expect(html).toContain(text);
    expect(html).toMatch(/type="button"[^>]*>查询原操作<\/button>/); expect(onInspect).not.toHaveBeenCalled(); expect(input.onSubmit).not.toHaveBeenCalled();
  });
  it('shows only opening actions after success, including when pending cleanup or opening failed', () => {
    const input = props(), html = renderToStaticMarkup(createElement(ProjectArchiveImportContent, { ...input, error: '暂时无法打开', state: { ...empty, cleanupWarning: true, receipt: { projectId: 'created', branchId: 'branch', replayed: false } } }));
    for (const text of ['工程已导入', '打开工程', '完成', '暂时无法打开', '核对记录暂未清理']) expect(html).toContain(text);
    for (const text of ['type="file"', 'type="submit"', '确认导入']) expect(html).not.toContain(text);
    expect(html).not.toMatch(/>核对原导入<\/button>/);
    expect(input.onSubmit).not.toHaveBeenCalled(); expect(input.onOpen).not.toHaveBeenCalled();
  });
  it('disables selection, confirmation and closing while the real handler is busy', () => {
    const html = renderToStaticMarkup(createElement(ProjectArchiveImportContent, { ...props(), name: '第一版', file: { name: '完整工程.zip', size: 3000 }, busy: 'import' }));
    expect(html).toContain('<fieldset disabled=""'); expect(html).toContain('正在导入');
    expect(html).toMatch(/type="button" disabled=""[^>]*>关闭/); expect(html).toMatch(/type="submit"[^>]*disabled=""/);
  });
});

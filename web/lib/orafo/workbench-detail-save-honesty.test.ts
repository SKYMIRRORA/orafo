import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import {
  WORKBENCH_DETAIL_SAVE_SUCCESS_LABEL,
  WORKBENCH_DETAIL_SAVE_UNREADY_LABEL,
  detailSaveFailureToastLabel,
  workbenchDetailSaveFailureMustBeVisible,
  workbenchDetailSaveMayFakeSuccess,
  workbenchDetailSaveOutcomeKind,
  workbenchDetailSavePermissionViaStoreCatchAll,
  workbenchDetailSoftPreviewKeepPartial,
} from './workbench-detail-save-honesty';

describe('workbench detail-save honesty (Track3 Batch46)', () => {
  it('hard save: fail visible, never fake success; soft preview KEEP PARTIAL; permission not via store catch-all', () => {
    expect(workbenchDetailSaveFailureMustBeVisible()).toBe(true);
    expect(workbenchDetailSaveMayFakeSuccess()).toBe(false);
    expect(workbenchDetailSoftPreviewKeepPartial()).toBe(true);
    expect(workbenchDetailSavePermissionViaStoreCatchAll()).toBe(false);
  });

  it('classifies unready / success / emptyUnsaved / busy / failure / noPermission distinctly', () => {
    expect(workbenchDetailSaveOutcomeKind({ succeeded: true })).toBe('success');
    expect(workbenchDetailSaveOutcomeKind({ unready: true })).toBe('unready');
    expect(workbenchDetailSaveOutcomeKind({ busy: true })).toBe('busy');
    expect(workbenchDetailSaveOutcomeKind({ emptyUnsaved: true })).toBe('emptyUnsaved');
    expect(workbenchDetailSaveOutcomeKind({ httpStatus: 401 })).toBe('noPermission');
    expect(workbenchDetailSaveOutcomeKind({ httpStatus: 403 })).toBe('noPermission');
    expect(workbenchDetailSaveOutcomeKind({ code: 'auth_scope_changed' })).toBe('noPermission');
    expect(workbenchDetailSaveOutcomeKind({ detail: '请重新核对当前账号和工程。' })).toBe('noPermission');
    expect(workbenchDetailSaveOutcomeKind({ detail: '保存失败：工程尚未完成服务端保存与回读，请再试一次' })).toBe('failure');
    expect(workbenchDetailSaveOutcomeKind({})).toBe('failure');
  });

  it('failure toast label avoids double 保存失败： prefix; never claims 已保存', () => {
    const prefixed = detailSaveFailureToastLabel(new Error('保存失败：工程尚未完成服务端保存与回读，请再试一次'));
    expect(prefixed).toBe('保存失败：工程尚未完成服务端保存与回读，请再试一次');
    expect(prefixed.startsWith('保存失败：保存失败：')).toBe(false);

    const bare = detailSaveFailureToastLabel(new Error('请核对本机恢复稿，并明确选择保存恢复稿。'));
    expect(bare).toBe('保存失败：请核对本机恢复稿，并明确选择保存恢复稿。');

    const unready = detailSaveFailureToastLabel(new Error(WORKBENCH_DETAIL_SAVE_UNREADY_LABEL));
    expect(unready).toBe(WORKBENCH_DETAIL_SAVE_UNREADY_LABEL);

    expect(detailSaveFailureToastLabel(new TypeError('Failed to fetch'), '请再试一次')).toBe('保存失败：请再试一次');
    expect(WORKBENCH_DETAIL_SAVE_SUCCESS_LABEL).toBe('已保存');
    expect(detailSaveFailureToastLabel(new Error('网络抖动'))).not.toContain(WORKBENCH_DETAIL_SAVE_SUCCESS_LABEL);
  });
});

const here = dirname(fileURLToPath(import.meta.url));
const webRoot = join(here, '../..');
const read = (rel: string) => readFileSync(join(webRoot, rel), 'utf8');

describe('workbench detail-save honesty source locks (Track3 Batch46)', () => {
  it('Ctrl+S project.save: success only on resolve; catch uses detailSaveFailureToastLabel; unready distinct', () => {
    const wb = read('components/workbench.tsx');
    expect(wb).toContain("from '@/lib/orafo/workbench-detail-save-honesty'");
    expect(wb).toContain('detailSaveFailureToastLabel');
    expect(wb).toContain(WORKBENCH_DETAIL_SAVE_UNREADY_LABEL);
    expect(wb).toContain(`toast.success('${WORKBENCH_DETAIL_SAVE_SUCCESS_LABEL}')`);

    const keyIdx = wb.indexOf("event.key.toLowerCase() === 's'");
    expect(keyIdx).toBeGreaterThan(0);
    const block = wb.slice(keyIdx, keyIdx + 1100);
    expect(block).toContain('toast.success');
    expect(block).toContain('detailSaveFailureToastLabel');
    expect(block).toContain('toast.error');
    expect(block).toContain('toast.info');
    expect(block).toMatch(/\.then\(\(\) =>/);
    expect(block).toMatch(/\.catch\(error =>/);
    // success toast must sit in then-path, not catch
    const thenIdx = block.indexOf('.then(');
    const catchIdx = block.indexOf('.catch(');
    const successIdx = block.indexOf('toast.success');
    expect(thenIdx).toBeGreaterThan(0);
    expect(catchIdx).toBeGreaterThan(thenIdx);
    expect(successIdx).toBeGreaterThan(thenIdx);
    expect(successIdx).toBeLessThan(catchIdx);
    expect(block.slice(catchIdx)).not.toContain('toast.success');
    expect(block.slice(catchIdx)).toContain('detailSaveFailureToastLabel');
  });

  it('store.save catch-all keeps generic Chinese; soft preview surfaces stay un-knifed (KEEP PARTIAL)', () => {
    const store = read('lib/orafo/store.ts');
    expect(store).toContain('保存失败：工程尚未完成服务端保存与回读，请再试一次');
    expect(store).not.toContain('detailSaveFailureToastLabel');

    const activity = read('components/canvas/workspace-activity.tsx');
    expect(activity).not.toContain('detailSaveFailureToastLabel');
    const film = read('components/canvas/film-continuity-editor.tsx');
    expect(film).not.toContain('detailSaveFailureToastLabel');
    const director = read('components/canvas/director-settings.tsx');
    expect(director).not.toContain('detailSaveFailureToastLabel');
  });
});

import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { workbenchDetailSoftPreviewKeepPartial } from './workbench-detail-save-honesty';
import {
  SOFT_PREVIEW_SAVE_COPY,
  softPreviewDetailSaveResidualSealed,
  softPreviewLabelClaimsHardPersist,
  softPreviewSaveLabel,
  softPreviewSaveMayClaimHardPersist,
  softPreviewSaveOutcomeKind,
  type SoftPreviewSaveKind,
  type SoftPreviewSurface,
} from './soft-preview-save-honesty';

const surfaces: SoftPreviewSurface[] = ['share', 'film', 'director', 'scriptSetter'];
const kinds: SoftPreviewSaveKind[] = ['success', 'failure', 'notReady', 'empty'];

describe('soft preview save honesty (Track3 Batch47)', () => {
  it('classifies empty and not-ready ahead of success, and never treats a blank attempt as success', () => {
    expect(softPreviewSaveOutcomeKind({ succeeded: true })).toBe('success');
    expect(softPreviewSaveOutcomeKind({ failed: true })).toBe('failure');
    expect(softPreviewSaveOutcomeKind({ notReady: true })).toBe('notReady');
    expect(softPreviewSaveOutcomeKind({ empty: true })).toBe('empty');
    expect(softPreviewSaveOutcomeKind({ succeeded: true, empty: true })).toBe('empty');
    expect(softPreviewSaveOutcomeKind({ succeeded: true, notReady: true })).toBe('notReady');
    expect(softPreviewSaveOutcomeKind({ succeeded: true, failed: true })).toBe('failure');
    expect(softPreviewSaveOutcomeKind({})).toBe('notReady');
  });

  it('keeps four distinct labels per surface and never claims hard persist', () => {
    expect(softPreviewSaveMayClaimHardPersist()).toBe(false);
    for (const surface of surfaces) {
      const labels = kinds.map(kind => softPreviewSaveLabel(surface, kind));
      expect(new Set(labels).size).toBe(4);
      for (const label of labels) {
        expect(label.length).toBeGreaterThan(0);
        expect(softPreviewLabelClaimsHardPersist(label)).toBe(false);
        expect(label).toBe(SOFT_PREVIEW_SAVE_COPY[surface][kinds[labels.indexOf(label)]!]);
      }
    }
    expect(softPreviewLabelClaimsHardPersist('已保存')).toBe(true);
    expect(softPreviewLabelClaimsHardPersist('只读分享链接已发布')).toBe(true);
    expect(softPreviewLabelClaimsHardPersist('约束已写入工程')).toBe(true);
    expect(softPreviewLabelClaimsHardPersist('已写入分镜')).toBe(true);
  });

  it('keeps the Batch46 soft-preview KEEP PARTIAL residual sealed', () => {
    expect(softPreviewDetailSaveResidualSealed()).toBe(true);
    expect(workbenchDetailSoftPreviewKeepPartial()).toBe(true);
  });
});

const here = dirname(fileURLToPath(import.meta.url));
const webRoot = join(here, '../..');
const read = (rel: string) => readFileSync(join(webRoot, rel), 'utf8');

describe('soft preview save honesty source locks (Track3 Batch47)', () => {
  it('share prepare distinguishes preview success from publish, and stays off the hard-save toast', () => {
    const activity = read('components/canvas/workspace-activity.tsx');
    expect(activity).toContain("from '@/lib/orafo/soft-preview-save-honesty'");
    expect(activity).toContain("softPreviewSaveLabel('share', 'success')");
    expect(activity).toContain("softPreviewSaveLabel('share', 'failure')");
    expect(activity).toContain("softPreviewSaveLabel('share', 'notReady')");
    expect(activity).toContain("softPreviewSaveLabel('share', 'empty')");
    expect(activity).not.toContain('detailSaveFailureToastLabel');
    expect(activity).toContain('只读分享链接已发布，可在下方撤回。');
    expect(activity).toContain('setNotice(`已保存「${version.name}」。`)');
  });

  it('film local patch says the page write is not a project save', () => {
    const film = read('components/canvas/film-continuity-editor.tsx');
    expect(film).toContain("softPreviewSaveLabel(\"film\", \"success\")");
    expect(film).toContain("softPreviewSaveLabel(\"film\", \"failure\")");
    expect(film).toContain("softPreviewSaveLabel(\"film\", \"notReady\")");
    expect(film).toContain("softPreviewSaveLabel(\"film\", \"empty\")");
    expect(film).toContain('写入本页约束');
    expect(film).not.toContain('约束无法保存');
    expect(film).not.toContain('已保存约束');
    expect(film).not.toContain('detailSaveFailureToastLabel');
    expect(film).toContain('onSave(checked');
  });

  it('director localStorage success is browser-local and does not claim a project write', () => {
    const director = read('components/canvas/director-settings.tsx');
    expect(director).toContain("softPreviewSaveLabel('director', wrote ? 'success' : 'failure')");
    expect(director).toContain("softPreviewSaveLabel('director', 'notReady')");
    expect(director).toContain("softPreviewSaveLabel('director', 'empty')");
    expect(director).not.toContain('detailSaveFailureToastLabel');
    expect(director).toContain('saveDirectorSettings');
  });

  it('script-setter preview success is not a shot write; server draft status stays sealed', () => {
    const setter = read('components/canvas/script-setter-workspace.tsx');
    expect(setter).toContain("softPreviewSaveLabel('scriptSetter', 'success')");
    expect(setter).toContain("softPreviewSaveLabel('scriptSetter', 'failure')");
    expect(setter).toContain("softPreviewSaveLabel('scriptSetter', 'notReady')");
    expect(setter).toContain("softPreviewSaveLabel('scriptSetter', 'empty')");
    expect(setter).not.toContain('本次写一场分镜 · 已核对设定');
    expect(setter).not.toContain('detailSaveFailureToastLabel');
    expect(setter).toContain("saved: '设定草稿已保存到服务器'");
  });
});

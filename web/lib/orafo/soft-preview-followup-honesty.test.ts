import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { softPreviewLabelClaimsHardPersist, softPreviewSaveLabel } from './soft-preview-save-honesty';
import {
  filmContinuityPageKey,
  filmDraftIsDirty,
  filmSoftNoteAfterCancel,
  filmSoftNoteAfterPageChange,
  filmSoftNoteAfterRejectedWrite,
  scriptSetterConfirmFollowup,
  scriptSetterPreviewFollowup,
  shareNoticeAfterSoftRetire,
  sharePrepareNotReadyVisible,
  shareSoftSuccessVisible,
  shareVersionListPhase,
  softPreviewFollowupLabel,
  type SoftPreviewFollowupSurface,
  type SoftPreviewFollowupView,
} from './soft-preview-followup-honesty';

const surfaces: SoftPreviewFollowupSurface[] = ['share', 'film', 'scriptSetter'];
const views: SoftPreviewFollowupView[] = ['loading', 'loadError', 'stale', 'cancel', 'cancelKept', 'error', 'errorKept'];

describe('soft preview follow-up honesty', () => {
  it('keeps load, failure, stale, cancel, and error copy off the hard persist claim', () => {
    for (const surface of surfaces) {
      const labels = views.map(view => softPreviewFollowupLabel(surface, view));
      expect(new Set(labels).size).toBe(labels.length);
      for (const label of labels) {
        expect(label.length).toBeGreaterThan(0);
        expect(softPreviewLabelClaimsHardPersist(label)).toBe(false);
        expect(label).not.toBe(softPreviewSaveLabel(surface, 'success'));
      }
    }
  });

  it('does not call a version list empty while it is loading or the read failed', () => {
    expect(shareVersionListPhase({ versionsLoaded: false, versionsFailed: false, versionCount: 0 })).toBe('loading');
    expect(shareVersionListPhase({ versionsLoaded: false, versionsFailed: true, versionCount: 0 })).toBe('loadError');
    expect(shareVersionListPhase({ versionsLoaded: true, versionsFailed: true, versionCount: 0 })).toBe('loadError');
    expect(shareVersionListPhase({ versionsLoaded: true, versionsFailed: false, versionCount: 0 })).toBe('empty');
    expect(shareVersionListPhase({ versionsLoaded: true, versionsFailed: true, versionCount: 2 })).toBe('ready');
    expect(shareVersionListPhase({ versionsLoaded: true, versionsFailed: false, versionCount: 1 })).toBe('ready');
  });

  it('shows share not-ready only when a loaded list has no selection', () => {
    expect(sharePrepareNotReadyVisible({ phase: 'loading', shareVersion: '', detailLoading: false, detailPresent: false })).toBe(false);
    expect(sharePrepareNotReadyVisible({ phase: 'loadError', shareVersion: '', detailLoading: false, detailPresent: false })).toBe(false);
    expect(sharePrepareNotReadyVisible({ phase: 'empty', shareVersion: '', detailLoading: false, detailPresent: false })).toBe(false);
    expect(sharePrepareNotReadyVisible({ phase: 'ready', shareVersion: '', detailLoading: false, detailPresent: false })).toBe(true);
    expect(sharePrepareNotReadyVisible({ phase: 'ready', shareVersion: 'v1', detailLoading: false, detailPresent: false })).toBe(false);
    expect(sharePrepareNotReadyVisible({ phase: 'ready', shareVersion: '', detailLoading: true, detailPresent: false })).toBe(false);
    expect(sharePrepareNotReadyVisible({ phase: 'ready', shareVersion: 'v1', detailLoading: false, detailPresent: true })).toBe(false);
  });

  it('keeps share success only for the unpublished preview that is still listed', () => {
    expect(shareSoftSuccessVisible({ preparedState: 'prepared', versionListed: true, versionsFailed: false })).toBe(true);
    expect(shareSoftSuccessVisible({ preparedState: 'prepared', versionListed: true, versionsFailed: true })).toBe(false);
    expect(shareSoftSuccessVisible({ preparedState: 'prepared', versionListed: false, versionsFailed: false })).toBe(false);
    expect(shareSoftSuccessVisible({ preparedState: 'published', versionListed: true, versionsFailed: false })).toBe(false);
    expect(shareSoftSuccessVisible({ preparedState: null, versionListed: false, versionsFailed: false })).toBe(false);
  });

  it('retires a soft success notice and leaves a publish notice in place', () => {
    const success = softPreviewSaveLabel('share', 'success');
    const published = '只读分享链接已发布，可在下方撤回。';
    expect(shareNoticeAfterSoftRetire(success, 'stale')).toBe(softPreviewFollowupLabel('share', 'stale'));
    expect(shareNoticeAfterSoftRetire(success, 'cancel')).toBe(softPreviewFollowupLabel('share', 'cancel'));
    expect(shareNoticeAfterSoftRetire(success, 'clearSuccess')).toBe('');
    expect(shareNoticeAfterSoftRetire('', 'stale')).toBe(softPreviewFollowupLabel('share', 'stale'));
    expect(shareNoticeAfterSoftRetire(softPreviewFollowupLabel('share', 'stale'), 'cancel')).toBe(softPreviewFollowupLabel('share', 'cancel'));
    expect(shareNoticeAfterSoftRetire(published, 'stale')).toBe(published);
    expect(shareNoticeAfterSoftRetire(published, 'clearSuccess')).toBe(published);
    expect(shareNoticeAfterSoftRetire('已保存「第一版」。', 'cancel')).toBe('已保存「第一版」。');
  });

  it('treats a film cancel as discard, kept page write, or stale page', () => {
    const page = filmContinuityPageKey({ continuity: { kind: 'scene' }, title: '雨', prompt: '' });
    const draft = filmContinuityPageKey({ continuity: { kind: 'scene', visualStyle: '湿' }, title: '雨', prompt: '' });
    expect(filmDraftIsDirty({ draftKey: draft, pageKey: page })).toBe(true);
    expect(filmDraftIsDirty({ draftKey: page, pageKey: page })).toBe(false);
    expect(filmSoftNoteAfterCancel({ draftDirty: false, writtenKey: page, pageKey: page })).toBe('unchanged');
    expect(filmSoftNoteAfterCancel({ draftDirty: true, writtenKey: null, pageKey: page })).toBe('cancel');
    expect(filmSoftNoteAfterCancel({ draftDirty: true, writtenKey: page, pageKey: page })).toBe('cancelKept');
    expect(filmSoftNoteAfterCancel({ draftDirty: true, writtenKey: 'other', pageKey: page })).toBe('stale');
    expect(softPreviewLabelClaimsHardPersist(softPreviewFollowupLabel('film', 'cancelKept'))).toBe(false);
  });

  it('keeps a film success note through parent apply and drops it when the page moves', () => {
    const before = filmContinuityPageKey({ continuity: { n: 1 }, title: '旧', prompt: '' });
    const saved = filmContinuityPageKey({ continuity: { n: 2 }, title: '新', prompt: '' });
    const other = filmContinuityPageKey({ continuity: { n: 3 }, title: '另', prompt: '' });
    expect(filmSoftNoteAfterPageChange({ writtenKey: saved, pageKey: before, baselineKey: before })).toBe('keep');
    expect(filmSoftNoteAfterPageChange({ writtenKey: saved, pageKey: saved, baselineKey: before })).toBe('keep');
    expect(filmSoftNoteAfterPageChange({ writtenKey: saved, pageKey: other, baselineKey: before })).toBe('stale');
    expect(filmSoftNoteAfterPageChange({ writtenKey: null, pageKey: other, baselineKey: null })).toBe('keep');
    expect(filmSoftNoteAfterRejectedWrite({ writtenKey: saved, pageKey: saved })).toBe('errorKept');
    expect(filmSoftNoteAfterRejectedWrite({ writtenKey: null, pageKey: saved })).toBe('clear');
    expect(filmSoftNoteAfterRejectedWrite({ writtenKey: saved, pageKey: other })).toBe('clear');
  });

  it('retires script-setter success while a new parse runs, the form changes, or the parse fails closed', () => {
    expect(scriptSetterPreviewFollowup({ previewBusy: true, hasPreview: true, previewReady: true, constraintCount: 2 })).toBe('loading');
    expect(scriptSetterPreviewFollowup({ previewBusy: false, hasPreview: true, previewReady: true, constraintCount: 0 })).toBe('empty');
    expect(scriptSetterPreviewFollowup({ previewBusy: false, hasPreview: true, previewReady: true, constraintCount: 2 })).toBe('success');
    expect(scriptSetterPreviewFollowup({ previewBusy: false, hasPreview: true, previewReady: false, constraintCount: 2 })).toBe('stale');
    expect(scriptSetterPreviewFollowup({ previewBusy: false, hasPreview: false, previewReady: false, constraintCount: 0 })).toBe('none');
    expect(scriptSetterConfirmFollowup({ previewBusy: true, hasPreview: true, previewReady: true })).toBe('loading');
    expect(scriptSetterConfirmFollowup({ previewBusy: false, hasPreview: true, previewReady: false })).toBe('stale');
    expect(scriptSetterConfirmFollowup({ previewBusy: false, hasPreview: false, previewReady: false })).toBe('needParse');
    expect(scriptSetterConfirmFollowup({ previewBusy: false, hasPreview: true, previewReady: true })).toBe(null);
  });
});

const here = dirname(fileURLToPath(import.meta.url));
const webRoot = join(here, '../..');
const read = (rel: string) => readFileSync(join(webRoot, rel), 'utf8');

describe('soft preview follow-up source locks', () => {
  it('share prepare retires success on invalidate, version change, cancel, and a failed or empty list', () => {
    const activity = read('components/canvas/workspace-activity.tsx');
    expect(activity).toContain("from '@/lib/orafo/soft-preview-followup-honesty'");
    expect(activity).toContain('shareVersionListPhase(');
    expect(activity).toContain('sharePrepareNotReadyVisible(');
    expect(activity).toContain('shareSoftSuccessVisible(');
    expect(activity).toContain("shareNoticeAfterSoftRetire(note, 'stale')");
    expect(activity).toContain("shareNoticeAfterSoftRetire(note, 'cancel')");
    expect(activity).toContain("shareNoticeAfterSoftRetire(note, 'clearSuccess')");
    expect(activity).toContain('取消这次预览');
    expect(activity).toContain("softPreviewFollowupLabel('share', 'loading')");
    expect(activity).toContain("softPreviewFollowupLabel('share', 'loadError')");
    expect(activity).toContain("softPreviewSaveLabel('share', 'empty')");
    expect(activity).toContain("softPreviewSaveLabel('share', 'success')");
    expect(activity).toContain('只读分享链接已发布，可在下方撤回。');
    expect(activity).not.toContain('detailSaveFailureToastLabel');
  });

  it('film cancel and a moved page retire the page-write note without a project-save claim', () => {
    const film = read('components/canvas/film-continuity-editor.tsx');
    expect(film).toContain("from \"@/lib/orafo/soft-preview-followup-honesty\"");
    expect(film).toContain('filmSoftNoteAfterCancel(');
    expect(film).toContain('filmSoftNoteAfterPageChange(');
    expect(film).toContain('filmSoftNoteAfterRejectedWrite(');
    expect(film).toContain('softPreviewFollowupLabel("film", kind)');
    expect(film).toContain('decision === "cancelKept"');
    expect(film).toContain('decision === "cancel"');
    expect(film).toContain("softPreviewFollowupLabel(\"film\", \"stale\")");
    expect(film).toContain('applyFilmFollowup("errorKept")');
    expect(film).toContain("softPreviewSaveLabel(\"film\", \"success\")");
    expect(film).toContain('onSave(checked');
    expect(film).toContain('写入本页约束');
    expect(film).not.toContain('detailSaveFailureToastLabel');
    expect(film).not.toContain('已保存约束');
  });

  it('script-setter display follows loading, empty, success, and stale, and a failed reparse drops the old success', () => {
    const setter = read('components/canvas/script-setter-workspace.tsx');
    expect(setter).toContain("from '@/lib/orafo/soft-preview-followup-honesty'");
    expect(setter).toContain('scriptSetterPreviewFollowup(');
    expect(setter).toContain('scriptSetterConfirmFollowup(');
    expect(setter).toContain("softPreviewFollowupLabel('scriptSetter', 'loading')");
    expect(setter).toContain("softPreviewFollowupLabel('scriptSetter', 'stale')");
    expect(setter).toContain("softPreviewSaveLabel('scriptSetter', 'success')");
    expect(setter).toContain("softPreviewSaveLabel('scriptSetter', 'empty')");
    expect(setter).toContain("softPreviewSaveLabel('scriptSetter', 'failure')");
    expect(setter).toContain('setPreview(null); props.onClose()');
    const catchAt = setter.indexOf('} catch (cause) {');
    expect(catchAt).toBeGreaterThan(0);
    expect(setter.slice(catchAt, catchAt + 420)).toContain('setPreview(null)');
    expect(setter).not.toContain('设定已修改，请重新解析这一版。尚未写入分镜。');
    expect(setter).not.toContain('detailSaveFailureToastLabel');
    expect(setter).toContain("saved: '设定草稿已保存到服务器'");
  });

  it('leaves director notification prefs on the Batch47 save labels', () => {
    const director = read('components/canvas/director-settings.tsx');
    expect(director).not.toContain('soft-preview-followup-honesty');
    expect(director).toContain("softPreviewSaveLabel('director', wrote ? 'success' : 'failure')");
    expect(director).not.toContain('detailSaveFailureToastLabel');
  });
});

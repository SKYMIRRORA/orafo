/** Track3 soft-preview follow-up honesty, after Batch47 save labels.
 * Batch47 tells success, failure, not-ready, and empty apart at the save attempt.
 * This layer is what the page may still claim afterwards: load, display, cancel,
 * stale, empty, and error. A later phase retires a success claim that no longer
 * matches the preview on screen. Director notification prefs stay on the Batch47
 * save labels; this slice does not enter that settings surface.
 * Batch46 KEEP PARTIAL stays sealed. None of these sentences claim a hard project persist.
 */
import {
  softPreviewSaveLabel,
  type SoftPreviewSurface,
} from './soft-preview-save-honesty';

export type SoftPreviewFollowupSurface = Exclude<SoftPreviewSurface, 'director'>;

export type SoftPreviewFollowupView =
  | 'loading'
  | 'loadError'
  | 'stale'
  | 'cancel'
  | 'cancelKept'
  | 'error'
  | 'errorKept';

export type ShareVersionListPhase = 'loading' | 'loadError' | 'empty' | 'ready';

const COPY: Record<SoftPreviewFollowupSurface, Record<SoftPreviewFollowupView, string>> = {
  share: {
    loading: '正在读取保存版本。读完之前，不能把列表当成空的，也不能确认公开预览。',
    loadError: '保存版本没有读全。这不是空列表。页上的公开预览先不要当成已核对，链接尚未发布。',
    stale: '公开内容预览已作废，请按当前选择重新生成。链接尚未发布。',
    cancel: '这次公开内容预览已取消，链接没有发布。',
    cancelKept: '这次公开内容预览已取消，已记下的分享记录仍在下方。链接没有因此发布。',
    error: '公开内容预览没有维持住。请核对原预览；没有发布链接。',
    errorKept: '这次没有生成新的公开预览。页上若还有上一份，请重新核对；链接尚未发布。',
  },
  film: {
    loading: '正在核对页上的约束。核对完之前，不能当成刚刚写入本页。',
    loadError: '页上的约束没有读全。这不是空约束，也不能当成刚刚写入。工程尚未保存。',
    stale: '页上的约束已经换过，上次写入本页的提示不再对应当前内容。工程尚未因此保存。',
    cancel: '这次修改已取消，没有写入本页。',
    cancelKept: '这次修改已取消，页上仍是上次写入的约束。工程尚未保存。',
    error: '这次没有写入本页。工程没有变化。',
    errorKept: '这次没有写入本页，页上仍是上次写入的约束。工程尚未保存。',
  },
  scriptSetter: {
    loading: '正在解析这一版设定。完成之前，不能把上一次预览当成已核对。分镜尚未写入。',
    loadError: '设定没有读全。这不是空预览，分镜尚未写入。',
    stale: '设定已修改，上一次解析预览不再对应当前设定。请重新解析。分镜尚未写入。',
    cancel: '解析预览已收起，没有写入分镜。',
    cancelKept: '解析预览已收起。上一次预览不再显示，分镜尚未写入。',
    error: '这一次解析没有维持住。分镜尚未写入。',
    errorKept: '这一次解析没有维持住。上一次预览已撤下，分镜尚未写入。',
  },
};

export function softPreviewFollowupLabel(surface: SoftPreviewFollowupSurface, view: SoftPreviewFollowupView): string {
  return COPY[surface][view];
}

/** A completed read with zero rows may use the Batch47 empty label. Loading and load errors may not. */
export function shareVersionListPhase(input: {
  versionsLoaded: boolean;
  versionsFailed: boolean;
  versionCount: number;
}): ShareVersionListPhase {
  if (!input.versionsLoaded && !input.versionsFailed) return 'loading';
  if (input.versionsFailed && input.versionCount === 0) return 'loadError';
  if (input.versionCount === 0) return 'empty';
  return 'ready';
}

/** Not-ready means the reader has a version list and has not chosen one. A failed detail read is not that. */
export function sharePrepareNotReadyVisible(input: {
  phase: ShareVersionListPhase;
  shareVersion: string;
  detailLoading: boolean;
  detailPresent: boolean;
}): boolean {
  return input.phase === 'ready' && !input.shareVersion && !input.detailLoading && !input.detailPresent;
}

/** Success stays visible only while the unpublished preview is still the listed version and the list read did not fail. */
export function shareSoftSuccessVisible(input: {
  preparedState: string | null;
  versionListed: boolean;
  versionsFailed: boolean;
}): boolean {
  return input.preparedState === 'prepared' && input.versionListed && !input.versionsFailed;
}

const shareFollowupNotices = (): Set<string> => new Set([
  softPreviewFollowupLabel('share', 'loading'),
  softPreviewFollowupLabel('share', 'loadError'),
  softPreviewFollowupLabel('share', 'stale'),
  softPreviewFollowupLabel('share', 'cancel'),
  softPreviewFollowupLabel('share', 'cancelKept'),
  softPreviewFollowupLabel('share', 'error'),
  softPreviewFollowupLabel('share', 'errorKept'),
  softPreviewSaveLabel('share', 'empty'),
  softPreviewSaveLabel('share', 'success'),
]);

/** Replace a soft-preview success (or an older follow-up line). Leave publish, version-save, and other notices alone. */
export function shareNoticeAfterSoftRetire(
  current: string,
  action: 'stale' | 'cancel' | 'loadError' | 'clearSuccess',
): string {
  const success = softPreviewSaveLabel('share', 'success');
  if (action === 'clearSuccess') return current === success ? '' : current;
  const next = softPreviewFollowupLabel('share', action);
  if (current === success || current === '' || shareFollowupNotices().has(current)) return next;
  return current;
}

export function filmContinuityPageKey(parts: { continuity: unknown; title: string; prompt: string }): string {
  return JSON.stringify([parts.continuity, parts.title, parts.prompt]);
}

export function filmDraftIsDirty(input: { draftKey: string; pageKey: string }): boolean {
  return input.draftKey !== input.pageKey;
}

export function filmSoftNoteAfterCancel(input: {
  draftDirty: boolean;
  writtenKey: string | null;
  pageKey: string;
}): 'unchanged' | 'cancelKept' | 'cancel' | 'stale' {
  if (!input.draftDirty) return 'unchanged';
  if (input.writtenKey && input.writtenKey === input.pageKey) return 'cancelKept';
  if (input.writtenKey && input.writtenKey !== input.pageKey) return 'stale';
  return 'cancel';
}

/** Parent apply is still the baseline key. Anything else means the page moved on. */
export function filmSoftNoteAfterPageChange(input: {
  writtenKey: string | null;
  pageKey: string;
  baselineKey: string | null;
}): 'keep' | 'stale' {
  if (!input.writtenKey) return 'keep';
  if (input.pageKey === input.writtenKey) return 'keep';
  if (input.baselineKey && input.pageKey === input.baselineKey) return 'keep';
  return 'stale';
}

export function filmSoftNoteAfterRejectedWrite(input: {
  writtenKey: string | null;
  pageKey: string;
}): 'errorKept' | 'clear' {
  if (input.writtenKey && input.writtenKey === input.pageKey) return 'errorKept';
  return 'clear';
}

export type ScriptSetterPreviewFollowup = 'loading' | 'empty' | 'success' | 'stale' | 'none';

/** Loading wins, then a current empty parse, then current success. An older preview is stale, never still successful. */
export function scriptSetterPreviewFollowup(input: {
  previewBusy: boolean;
  hasPreview: boolean;
  previewReady: boolean;
  constraintCount: number;
}): ScriptSetterPreviewFollowup {
  if (input.previewBusy) return 'loading';
  if (input.previewReady && input.hasPreview && input.constraintCount === 0) return 'empty';
  if (input.previewReady && input.hasPreview) return 'success';
  if (input.hasPreview) return 'stale';
  return 'none';
}

export type ScriptSetterConfirmFollowup = 'loading' | 'stale' | 'needParse' | null;

/** A parse still running, or a preview that no longer matches the form, cannot be confirmed as the current check. */
export function scriptSetterConfirmFollowup(input: {
  previewBusy: boolean;
  hasPreview: boolean;
  previewReady: boolean;
}): ScriptSetterConfirmFollowup {
  if (input.previewBusy) return 'loading';
  if (input.hasPreview && !input.previewReady) return 'stale';
  if (!input.previewReady) return 'needParse';
  return null;
}

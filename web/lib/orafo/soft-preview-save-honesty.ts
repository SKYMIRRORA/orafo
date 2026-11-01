/** Track3 Batch47: share / film / director / script-setter soft-preview save honesty.
 * Success, failure, not-ready, and empty stay distinct. A soft preview must never
 * claim hard project persist (已保存 / a published link / 已写入工程 / 已写入分镜).
 * Batch46 KEEP PARTIAL residuals stay sealed: these surfaces do not go through
 * detailSaveFailureToastLabel or the workbench hard-save toast. Home temp preview,
 * creation-version hard save, share publish, and the script-setter server draft
 * status stay on their existing channels.
 */
import { workbenchDetailSoftPreviewKeepPartial } from './workbench-detail-save-honesty';

export type SoftPreviewSurface = 'share' | 'film' | 'director' | 'scriptSetter';
export type SoftPreviewSaveKind = 'success' | 'failure' | 'notReady' | 'empty';

/** Empty and not-ready win over a success flag so a blank or unready preview cannot look saved. */
export function softPreviewSaveOutcomeKind(input: {
  succeeded?: boolean;
  failed?: boolean;
  notReady?: boolean;
  empty?: boolean;
}): SoftPreviewSaveKind {
  if (input.empty) return 'empty';
  if (input.notReady) return 'notReady';
  if (input.failed) return 'failure';
  if (input.succeeded) return 'success';
  return 'notReady';
}

export const SOFT_PREVIEW_SAVE_COPY: Record<SoftPreviewSurface, Record<SoftPreviewSaveKind, string>> = {
  share: {
    success: '公开内容预览已生成，链接尚未发布。',
    failure: '预览准备尚未确认，可以核对原预览；没有发布链接。',
    notReady: '先选择一个保存版本，再生成公开内容预览。链接尚未发布。',
    empty: '还没有可预览的保存版本。请先到「保存版本」留下一个版本。',
  },
  film: {
    success: '约束已写入本页，工程尚未保存。',
    failure: '本页约束没有写入，工程没有变化。',
    notReady: '场景与镜头关联尚未就绪，约束留在本页。',
    empty: '节点名称不能为空，尚未写入本页。',
  },
  director: {
    success: '通知偏好已记在此浏览器，没有写入工程。',
    failure: '设置仅在当前页面生效，浏览器未能保存',
    notReady: '通知偏好还没接上，没有写入工程。',
    empty: '没有可记的通知偏好，没有写入工程。',
  },
  scriptSetter: {
    success: '解析预览已核对，尚未写入分镜。',
    failure: '解析预览没有完成，分镜尚未写入。',
    notReady: '先完成可解析的设定，再解析预览。分镜尚未写入。',
    empty: '这次预览没有约束，尚未写入分镜。',
  },
};

export function softPreviewSaveLabel(surface: SoftPreviewSurface, kind: SoftPreviewSaveKind): string {
  return SOFT_PREVIEW_SAVE_COPY[surface][kind];
}

const HARD_PERSIST = /已保存|工程已保存|已写入工程|已写入分镜/;

/** True when copy claims a hard project, share-link, or script persist. 「尚未发布」 is not a publish claim. */
export function softPreviewLabelClaimsHardPersist(label: string): boolean {
  if (HARD_PERSIST.test(label)) return true;
  if (label.includes('已发布') && !label.includes('尚未发布') && !label.includes('没有发布')) return true;
  return false;
}

export function softPreviewSaveMayClaimHardPersist(): boolean {
  return false;
}

/** Batch46 soft-preview KEEP PARTIAL stays sealed. This layer only labels the soft outcome. */
export function softPreviewDetailSaveResidualSealed(): boolean {
  return workbenchDetailSoftPreviewKeepPartial();
}

/** Honest zh-Hans feedback for timeline preview / export / lock / noop save. */

export function timelinePicturePreviewNotice(input: {
  showPicture: boolean;
  hasActivePicture: boolean;
  hasPictureSource: boolean;
}): string | null {
  if (!input.showPicture) return null;
  if (input.hasActivePicture && input.hasPictureSource) return null;
  if (!input.hasActivePicture) return "当前位置没有已采用的画面可预览。把播放头移到有画面片段的位置，或先组接采用素材。";
  return "当前位置的画面片段没有可读取的采用素材源。请核对片段 Take 与工程素材后再预览。";
}

export function filmExportOpenBlockedReason(input: { branchId?: string | null; hasSave?: boolean }): string | null {
  if (!input.branchId) return "当前没有可用分支，无法打开成片导出弹窗。";
  if (!input.hasSave) return "当前没有保存入口，无法打开成片导出弹窗。";
  return null;
}

export function timelineNoopSaveNotice(): string {
  return "没有改动，无需保存。";
}

export function trackLockExplanation(): string {
  return "锁定后该轨不能裁剪、移动或删除片段；静音只影响预览与成片听感，不改素材。";
}

export function subtitlesDownloadBlockedReason(input: { hasHandler?: boolean; captionCount: number; branchId?: string | null }): string | null {
  if (!input.hasHandler) return "字幕下载入口尚未接线。";
  if (!input.branchId) return "当前没有可用分支，无法下载字幕。";
  if (!Number.isSafeInteger(input.captionCount) || input.captionCount < 0) return "字幕句数无效，未开始下载。";
  return null;
}

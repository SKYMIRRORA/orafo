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

export function timelineEditBoundaryNote(): string {
  return "当前精剪支持毫秒原速与本轨波纹。帧准确/重采样、跨轨字幕随动、J/L 切与剪辑重做尚未开放。";
}

export function timelineRedoUnavailableNotice(): string {
  return "剪辑撤销后不能重做。若要回到撤销前，请重新编辑该处。";
}

export function timelineJlCutUnavailableNotice(): string {
  return "J/L 切尚未开放。画面与声音切点目前一起移动，不能单独错开。";
}

/** M-时间线 residual：帧准/重采样尚未开放（毫秒原速 ≠ 帧准）。 */
export function timelineFrameAccurateUnavailableNotice(): string {
  return "帧准确裁剪与重采样尚未开放。当前精剪按毫秒原速移动切点，不会按素材帧率对齐或重采样。";
}

/** M-时间线 residual：跨轨字幕随动尚未开放。 */
export function timelineCrossTrackSubtitlesUnavailableNotice(): string {
  return "跨轨字幕随动尚未开放。本轨波纹、插入或覆盖不会自动带动字幕或其他轨道。";
}

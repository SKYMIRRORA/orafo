/** Honest zh-Hans feedback for still-frame push when it cannot or must not pose as video. */

export function stillFrameBlockedReason(input: {
  poster: boolean;
  takeId?: string | null;
  capabilities?: { id: string; available: boolean }[];
  mimeType?: string;
  hasHandler?: boolean;
}): string | null {
  if (input.hasHandler === false) return "静帧入口尚未接线。";
  if (input.poster) return "海报节点不能做静帧推拉。";
  if (!String(input.takeId ?? "").trim()) return "需要先采用画面，才能做静帧推拉。";
  if (input.capabilities?.some((item) => item.id === "video.generate" && item.available)) {
    return "当前已有视频生成能力。静帧推拉不代替真视频，因此不提供此入口。";
  }
  if (input.mimeType && input.mimeType !== "image/png" && input.mimeType !== "image/jpeg") {
    return "静帧推拉只用于已采用的图片画面，不能用于视频素材。";
  }
  return null;
}

export function stillFramePlacedNotice(): string {
  return "已放上静帧推拉（不代替真视频）。";
}

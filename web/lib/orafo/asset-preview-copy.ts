/** Large-preview failure copy. Audio keeps the player; image and video replace the broken frame. */
export function largePreviewFailure(media: string): { message: string; action: "重新读取"; keepPlayer: boolean } {
  if (media === "audio") return { message: "原件暂时无法播放，请检查文件或稍后重试。", action: "重新读取", keepPlayer: true };
  return { message: "原件暂时无法预览", action: "重新读取", keepPlayer: false };
}

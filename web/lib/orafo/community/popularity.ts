export type PopularityDetail = {
  likes: number;
  reads: number;
  starts: number;
  likeWeight: number;
  readWeight: number;
  startWeight: number;
};

export function popularityNote(detail: PopularityDetail) {
  return `他人点赞 ${detail.likes} 人，每项 ${detail.likeWeight}。有效阅读 ${detail.reads} 人，每项 ${detail.readWeight}。写成自己的内容 ${detail.starts} 人，每项 ${detail.startWeight}。收藏、评论、未登录浏览和作者自己的操作不计入。没有这些记录时人气是 0。`;
}

// Mirrors the qualified-read gate in CommunityEvents. The server still decides.
export function readQualifies(input: {
  format: 'text' | 'image' | 'video';
  visibleMillis: number;
  foreground: boolean;
  reachedMiddle: boolean;
  playedMillis: number;
  durationMillis: number;
}) {
  if (!input.foreground || input.visibleMillis < 1000) return false;
  if (input.format === 'image') return input.visibleMillis >= 8000;
  if (input.format === 'text') return input.visibleMillis >= 10000 && input.reachedMiddle;
  const half = Math.floor(input.durationMillis / 2);
  const threshold = half > 15000 ? 15000 : half;
  return input.durationMillis > 0 && input.playedMillis >= threshold;
}

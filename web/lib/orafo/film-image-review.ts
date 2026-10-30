import type { Snapshot } from "./types";
import type { FilmImageReview } from "@/lib/studio";
import { FILM_IMAGE_PROJECTION_VERSION } from "./film-prompt";
import { parseFilmImageReviews } from "./film-image-review-schema";

export type FilmImageReviewState = "pending" | "approved" | "rejected" | "stale";
export type FilmImageReviewStatus = { imageReview: FilmImageReviewState; imageReviewReason: string };
const digest = (value: unknown): value is string => typeof value === "string" && /^[a-f0-9]{64}$/.test(value);

export function filmImageSourceIdentityVerified(snapshot: Snapshot, take: Snapshot["takes"][number]): boolean {
  const retained = snapshot.takes.find(candidate => candidate.id === take.id);
  if (!retained) return false;
  take = retained;
  const asset = snapshot.assets.find(asset => asset.id === take.assetId) as Snapshot["assets"][number] & { sha256?: string } | undefined;
  return snapshot.entities.some(entity => entity.id === take.entityId) && !!asset?.mimeType && ["image/png", "image/jpeg"].includes(asset.mimeType) && take.provenance?.filmProjectionVersion === FILM_IMAGE_PROJECTION_VERSION && digest(take.provenance.filmStageSourceDigest) && digest(asset.sha256) && take.provenance.sha256 === asset.sha256;
}

/** Only server-returned Snapshot facts participate. A client-computed stage
 * digest or project.preview metadata cannot approve an image. The backend
 * independently rechecks the current canonical source at paid admission. */
export function filmImageReviewFor(snapshot: Snapshot, take: Snapshot["takes"][number], currentSourceFresh: boolean): FilmImageReviewStatus {
  const retained = snapshot.takes.find(candidate => candidate.id === take.id);
  if (!retained) return { imageReview: "stale", imageReviewReason: "图片候选不在当前工程快照内" };
  take = retained;
  const asset = snapshot.assets.find(asset => asset.id === take.assetId) as Snapshot["assets"][number] & { sha256?: string } | undefined;
  const entity = snapshot.entities.find(entity => entity.id === take.entityId), provenance = take.provenance;
  if (!entity || !asset || !asset.mimeType?.startsWith("image/") || !currentSourceFresh) return { imageReview: "stale", imageReviewReason: "图片或当前设计、实际参考已变化，需要重新制作并审图" };
  if (!filmImageSourceIdentityVerified(snapshot, take)) return { imageReview: "stale", imageReviewReason: "缺少当前图片投影版本、服务端来源摘要或实际素材指纹，不能用客户端摘要替代" };
  if (entity.properties?.filmImageReviews === undefined) return { imageReview: "pending", imageReviewReason: "这张图片尚未经过视觉审阅" };
  let reviews: FilmImageReview[];
  try { reviews = parseFilmImageReviews(entity.properties.filmImageReviews); } catch { return { imageReview: "stale", imageReviewReason: "图片审阅记录不完整，不能作为生成许可" }; }
  const matching = reviews.filter(review => review.takeId === take.id).at(-1);
  if (!matching) return { imageReview: "pending", imageReviewReason: "这张候选尚未经过视觉审阅" };
  if (matching.assetId !== take.assetId || matching.sha256 !== asset.sha256 || matching.sourceDigest !== provenance?.filmStageSourceDigest) return { imageReview: "stale", imageReviewReason: "审阅绑定的图片或来源指纹已变化，需要重新审阅" };
  return matching.decision === "approved" ? { imageReview: "approved", imageReviewReason: "当前图片与来源已明确审阅通过" } : { imageReview: "rejected", imageReviewReason: `视觉审阅未通过${matching.issues.length ? `：${matching.issues.join("；")}` : ""}` };
}

/** Why「通过画面审阅」is disabled (honest zh-Hans; null when the button may be used). */
export function filmImageApproveBlockedReason(input: {
  busy?: boolean;
  imageSourceFresh: boolean;
  imageReview?: FilmImageReviewState | string;
}): string | null {
  if (input.busy) return "正在处理其他操作，请稍候。";
  if (input.imageReview === "approved") return "当前图片已通过画面审阅，无需再次通过。";
  if (!input.imageSourceFresh) return "图片或当前设计、实际参考已变化，需要重新制作后再审阅。";
  return null;
}

/** Why the approve dialog submit is disabled (null when ready to save). */
export function filmImageApproveSubmitBlockedReason(input: {
  busy?: boolean;
  imageSourceFresh: boolean;
  checksComplete: boolean;
}): string | null {
  if (input.busy) return "正在保存审阅，请稍候。";
  if (!input.imageSourceFresh) return "图片或当前设计、实际参考已变化，不能确认通过；请关闭后重新制作。";
  if (!input.checksComplete) return "请先勾选全部核对项，再确认通过画面审阅。";
  return null;
}

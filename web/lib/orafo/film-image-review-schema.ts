import type { FilmImageReview } from "../studio";
const id = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const hash = /^[a-f0-9]{64}$/;
export function parseFilmImageReviews(value: unknown): FilmImageReview[] {
  const fail = (): never => { throw new Error("图片审阅记录的范围、指纹、问题说明或版本无效"); };
  if (!Array.isArray(value) || value.length > 32) fail();
  const seen = new Set<string>();
  return (value as unknown[]).map(raw => {
    if (!raw || typeof raw !== "object" || Array.isArray(raw)) return fail();
    const row = raw as Record<string, unknown>, keys = ["schemaVersion", "takeId", "assetId", "sha256", "sourceDigest", "decision", "issues", "reviewedAt"];
    if (Object.keys(row).length !== keys.length || Object.keys(row).some(key => !keys.includes(key)) || row.schemaVersion !== 1 || !id.test(String(row.takeId)) || !id.test(String(row.assetId)) || !hash.test(String(row.sha256)) || !hash.test(String(row.sourceDigest)) || row.decision !== "approved" && row.decision !== "rejected" || !Array.isArray(row.issues) || row.issues.length > 12 || row.issues.some(issue => typeof issue !== "string" || !issue.trim() || issue.trim() !== issue || issue.length > 500) || row.decision === "rejected" && row.issues.length === 0 || typeof row.reviewedAt !== "string" || !/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)$/.test(row.reviewedAt) || !Number.isFinite(Date.parse(row.reviewedAt))) return fail();
    const review = row as FilmImageReview, key = `${review.takeId}:${review.sourceDigest}`;
    if (seen.has(key) || new Set(review.issues).size !== review.issues.length) return fail();
    seen.add(key); return { ...review, issues: [...review.issues] };
  });
}

/** Track A honesty: refresh-fail must not mint a new success notice.
 *
 * When any part of a (multi-part) refresh explicitly fails, do not report a new
 * success toast/notice. Keep prior honest state or surface the error — never
 * claim "已读取…" after a failed refresh.
 */

export type RefreshPartOutcome = { ok: boolean };

export type RefreshOutcomeKind = "success" | "partial-fail" | "fail" | "empty";

/** Classify a multi-part refresh for callers that need a label. */
export function classifyRefreshOutcome(
  parts: ReadonlyArray<RefreshPartOutcome>,
): RefreshOutcomeKind {
  if (parts.length === 0) return "empty";
  const okCount = parts.filter((part) => part.ok).length;
  if (okCount === parts.length) return "success";
  if (okCount === 0) return "fail";
  return "partial-fail";
}

/** True only when every part succeeded. Empty parts → false (no unearned success). */
export function refreshAllowsSuccessNotice(
  parts: ReadonlyArray<RefreshPartOutcome>,
): boolean {
  return classifyRefreshOutcome(parts) === "success";
}

/** Returns the success copy only when refreshAllowsSuccessNotice; else undefined. */
export function refreshSuccessNotice(
  parts: ReadonlyArray<RefreshPartOutcome>,
  success: string,
): string | undefined {
  return refreshAllowsSuccessNotice(parts) ? success : undefined;
}

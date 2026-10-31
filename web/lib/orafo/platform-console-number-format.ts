/**
 * A23-N02 — number format fidelity for one existing non-aggregate console value.
 * Locked field: queueWaitMillis (original unit ms) shown via queueObservationText.
 * Established rule (locked by console-observations.test): display as seconds with
 * one decimal via (ms / 1000).toFixed(1), e.g. 1250 → "1.3 秒".
 * Does not invent precision policy; only refuses a false exact-zero reading when
 * that rounding would print "0.0" while the receipt is a positive millisecond count.
 * Falls back to the original integer millisecond unit in that case only.
 */
export function formatQueueWaitMillisDisplay(ms: number): string {
  // Caller must already gate with Number.isSafeInteger(ms) && ms >= 0.
  const seconds = (ms / 1000).toFixed(1);
  if (seconds === "0.0" && ms > 0) return `${ms} 毫秒`;
  return `${seconds} 秒`;
}
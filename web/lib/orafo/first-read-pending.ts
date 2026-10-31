/** Track A honesty: first-read pending ≠ fake empty success ≠ error.
 *
 * Show true-empty copy only after the first read has settled with zero items and
 * no error. While the first read is still pending (not yet attempted, or still in
 * flight via loading), do not claim an empty success. Load failures keep the
 * alert as the sole truth — never also claim "还没有…".
 *
 * Distinct from runsShowTrueEmpty, which only sees a boolean loading flag and
 * cannot tell "never started" from "settled empty" when callers init loading=false.
 */
export type FirstReadKind = "pending" | "empty" | "error" | "ready";

export function classifyFirstRead(input: {
  /** True once the first read attempt has finished (success or fail). */
  settled: boolean;
  count: number;
  error: string;
  /** In-flight re-read; pending even if a prior settle exists. */
  loading?: boolean;
}): FirstReadKind {
  if (input.loading || !input.settled) return "pending";
  if (input.error) return "error";
  if (input.count === 0) return "empty";
  return "ready";
}

/** True-empty UI only after settled success with zero rows. */
export function firstReadShowTrueEmpty(input: {
  settled: boolean;
  count: number;
  error: string;
  loading?: boolean;
}): boolean {
  return classifyFirstRead(input) === "empty";
}

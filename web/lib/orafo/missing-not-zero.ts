/** Track A honesty: legitimate missing/absent ≠ fake zero (0 / 0% / empty-as-zero).
 *
 * An absent number must stay absent in presentation. Only an explicit finite
 * numeric value may render as 0 / 0%. Coalesce (`?? 0`, `Number(x)||0`) that
 * invents zero for null / undefined / NaN is dishonest.
 */

export type PresentNumberKind = "present" | "absent";

/** True only for a finite number (including explicit 0). */
export function isPresentNumber(value: unknown): value is number {
  return typeof value === "number" && Number.isFinite(value);
}

/** True only for a safe integer (including explicit 0). */
export function isPresentSafeInteger(value: unknown): value is number {
  return typeof value === "number" && Number.isSafeInteger(value);
}

export function classifyPresentNumber(value: unknown): PresentNumberKind {
  return isPresentNumber(value) ? "present" : "absent";
}

/** Present finite number, or null when absent — never coerce to 0. */
export function presentNumber(value: unknown): number | null {
  return isPresentNumber(value) ? value : null;
}

/** Present safe integer, or null when absent — never coerce to 0. */
export function presentSafeInteger(value: unknown): number | null {
  return isPresentSafeInteger(value) ? value : null;
}

/**
 * Meter / progress bar width percent.
 * Present values clamp to [0, 100]. Absent returns null (do not invent 0%).
 */
export function presentMeterWidthPercent(value: unknown): number | null {
  const n = presentNumber(value);
  if (n === null) return null;
  if (n <= 0) return 0;
  if (n >= 100) return 100;
  return n;
}

/**
 * CSS width style for a meter bar. Absent → undefined (no fake 0% claim).
 * Present → `{ width: "N%" }` including explicit 0%.
 */
export function presentMeterWidthStyle(
  value: unknown,
): { width: string } | undefined {
  const percent = presentMeterWidthPercent(value);
  return percent === null ? undefined : { width: `${percent}%` };
}

/**
 * Format a count for display. Present 0 stays "0" (+ optional unit).
 * Absent uses absentLabel (default em dash) — never invents "0".
 */
export function formatPresentCount(
  value: unknown,
  options?: { unit?: string; absentLabel?: string; safeInteger?: boolean },
): string {
  const absent = options?.absentLabel ?? "—";
  const resolved = options?.safeInteger === false
    ? presentNumber(value)
    : presentSafeInteger(value);
  if (resolved === null) return absent;
  const unit = options?.unit ?? "";
  return unit ? `${resolved}${unit}` : String(resolved);
}
/** Track A honesty: structural contract break ≠ legal empty collection.
 *
 * OpenAPI list envelopes (e.g. RuntimeRunList.runs, capabilities.capabilities)
 * require a top-level array. A missing / null / non-array field on an otherwise
 * 200 body is a contract violation — not a successful empty list. Legal empty
 * arrays stay empty. Callers throw / surface error; UI true-empty gates must
 * not claim "nothing here" for an unreadable shape.
 */
export type RequiredArrayBreakReason = "missing_field" | "null_field" | "not_array";

export type RequiredArrayRead<T> =
  | { ok: true; items: T[] }
  | { ok: false; reason: RequiredArrayBreakReason };

function isRecord(value: unknown): value is Record<string, unknown> {
  return !!value && typeof value === "object" && !Array.isArray(value);
}

/** Read a required top-level array field. Empty array is ok; missing/null/non-array is not. */
export function readRequiredArrayField<T = unknown>(
  body: unknown,
  field: string,
): RequiredArrayRead<T> {
  if (!isRecord(body) || !Object.prototype.hasOwnProperty.call(body, field)) {
    return { ok: false, reason: "missing_field" };
  }
  const value = body[field];
  if (value === null) return { ok: false, reason: "null_field" };
  if (!Array.isArray(value)) return { ok: false, reason: "not_array" };
  return { ok: true, items: value as T[] };
}

/** True only when the required field is present as an array (incl. length 0). */
export function isContractArrayOk(body: unknown, field: string): boolean {
  return readRequiredArrayField(body, field).ok;
}

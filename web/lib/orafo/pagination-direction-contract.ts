/** Track A honesty: pagination direction must follow an explicit contract.
 *
 * next / prev / before / after availability comes only from named direction
 * flags or the matching opaque cursor token. Never invent or invert direction
 * from page index, item count, empty page, or totals. OpenAPI RuntimeRunList
 * only contracts forward nextCursor (may accompany an empty filtered page).
 */

export type PaginationNavDirection = "next" | "prev" | "before" | "after";

export type PaginationDirectionContract = {
  hasNext?: boolean;
  hasPrev?: boolean;
  hasBefore?: boolean;
  hasAfter?: boolean;
  nextCursor?: string | null;
  prevCursor?: string | null;
  beforeCursor?: string | null;
  afterCursor?: string | null;
};

function cursorPresent(value: string | null | undefined): boolean {
  return typeof value === "string" && value.length > 0;
}

function directionAvailable(
  flag: boolean | undefined,
  cursor: string | null | undefined,
): boolean {
  if (flag === false) return false;
  if (flag === true) return true;
  return cursorPresent(cursor);
}

/** True only when the named direction is explicitly allowed by the contract. */
export function paginationDirectionAvailable(
  contract: PaginationDirectionContract | null | undefined,
  direction: PaginationNavDirection,
): boolean {
  if (!contract) return false;
  switch (direction) {
    case "next":
      return directionAvailable(contract.hasNext, contract.nextCursor);
    case "prev":
      return directionAvailable(contract.hasPrev, contract.prevCursor);
    case "before":
      return directionAvailable(contract.hasBefore, contract.beforeCursor);
    case "after":
      return directionAvailable(contract.hasAfter, contract.afterCursor);
    default:
      return false;
  }
}

/** Runtime RunListPage → forward-only direction contract (no reverse invent). */
export function runListDirectionContract(
  page: { nextCursor?: string | null } | null | undefined,
): PaginationDirectionContract {
  const next = cursorPresent(page?.nextCursor) ? page!.nextCursor! : undefined;
  return {
    hasNext: Boolean(next),
    ...(next ? { nextCursor: next } : {}),
  };
}

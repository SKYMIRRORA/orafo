/** Shared list-load honesty: empty ≠ 401/unauthorized ≠ 403/forbidden ≠ retryable load-error.
 * Prefer mapping HTTP status / OrafoApiError → discriminated fail kind for project list + AssetLibrary catalog.
 */
import { OrafoApiError } from './http';

export type ListLoadFailKind = 'unauthorized' | 'forbidden' | 'load-error';

export type ListLoadFailPhase = 'unauthorized' | 'forbidden' | 'error';

/** Map HTTP status or thrown error → unauthorized | forbidden | load-error. Never returns empty. */
export function classifyListLoadFail(input: {
  httpStatus?: number | null;
  error?: unknown;
}): ListLoadFailKind {
  const status =
    typeof input.httpStatus === 'number'
      ? input.httpStatus
      : input.error instanceof OrafoApiError
        ? input.error.status
        : undefined;
  if (status === 401) return 'unauthorized';
  if (status === 403) return 'forbidden';
  return 'load-error';
}

export function listLoadFailPhase(kind: ListLoadFailKind): ListLoadFailPhase {
  if (kind === 'unauthorized') return 'unauthorized';
  if (kind === 'forbidden') return 'forbidden';
  return 'error';
}

export function listLoadFailFromError(error: unknown): ListLoadFailPhase {
  return listLoadFailPhase(classifyListLoadFail({ error }));
}

export function isListLoadAuthFail(kind: ListLoadFailKind | ListLoadFailPhase | string): boolean {
  return kind === 'unauthorized' || kind === 'forbidden';
}

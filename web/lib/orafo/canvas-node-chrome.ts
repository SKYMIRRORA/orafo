/** Candidate strip + media chrome helpers for canvas cards (D2-07 / D2-08). */

export const NODE_CANDIDATE_PREVIEW_LIMIT = 6;

export function nodeCandidateSlice<T>(candidates: readonly T[], expanded: boolean): readonly T[] {
  if (expanded || candidates.length <= NODE_CANDIDATE_PREVIEW_LIMIT) return candidates;
  return candidates.slice(0, NODE_CANDIDATE_PREVIEW_LIMIT);
}

export function nodeCandidateMoreCount(total: number, expanded: boolean): number {
  if (expanded || total <= NODE_CANDIDATE_PREVIEW_LIMIT) return 0;
  return total - NODE_CANDIDATE_PREVIEW_LIMIT;
}

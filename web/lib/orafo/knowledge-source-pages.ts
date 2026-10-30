/** Merge knowledge source pages for honest continue-read (D5-05). */
export type KnowledgeSourcePageSlice<T> = {
  sources: T[];
  truncated: boolean;
  hasMore: boolean;
  nextCursor?: string;
};

export function mergeKnowledgeSourcePages<T extends { reference: { knowledgeId: string } }>(
  current: KnowledgeSourcePageSlice<T> | null,
  next: KnowledgeSourcePageSlice<T>,
): KnowledgeSourcePageSlice<T> {
  if (!current) {
    return {
      sources: [...next.sources],
      truncated: next.truncated,
      hasMore: next.hasMore,
      nextCursor: next.nextCursor,
    };
  }
  const seen = new Set(current.sources.map((s) => s.reference.knowledgeId));
  const appended = next.sources.filter((s) => !seen.has(s.reference.knowledgeId));
  return {
    sources: [...current.sources, ...appended],
    truncated: next.truncated,
    hasMore: next.hasMore,
    nextCursor: next.nextCursor,
  };
}

export function knowledgeSourcesContinueAvailable(page: KnowledgeSourcePageSlice<unknown> | null | undefined): boolean {
  return Boolean(page?.hasMore && page.nextCursor);
}

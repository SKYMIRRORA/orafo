/** Discovery metadata only; tags never grant access or start work. */
export type ResourceTagOption = { tag: string; count: number };

function searchable(value: string): string {
  return value.normalize('NFKC').toLowerCase().replace(/[\p{P}\p{S}\s]+/gu, ' ').trim();
}

export function resourceMatches(values: readonly string[], query: string): boolean {
  const normalized = searchable(query);
  if (!normalized) return true;
  const content = searchable(values.join(' '));
  return normalized.split(' ').every(term => content.includes(term));
}

export function resourceTagOptions(items: readonly { tags: readonly string[] }[]): ResourceTagOption[] {
  const counts = new Map<string, number>();
  for (const item of items) {
    for (const tag of new Set(item.tags.map(tag => tag.trim()).filter(Boolean))) {
      counts.set(tag, (counts.get(tag) ?? 0) + 1);
    }
  }
  return [...counts].map(([tag, count]) => ({ tag, count })).sort((a, b) => b.count - a.count || a.tag.localeCompare(b.tag, 'zh-CN'));
}

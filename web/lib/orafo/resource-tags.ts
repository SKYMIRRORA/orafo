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

/** True when a discovery tag/query (or extra category) filter is active. */
export function resourceDiscoveryFiltered(input: {
  tag?: string;
  query?: string;
  extraFiltered?: boolean;
}): boolean {
  return Boolean(input.tag?.trim() || input.query?.trim() || input.extraFiltered);
}

/**
 * Honest empty copy for tag/query discovery lists: filter miss vs true empty.
 * Noun is the list item word (工具 / 连接 / 岗位 / 配方 / 成员).
 */
export function resourceDiscoveryEmptyCopy(input: {
  tag?: string;
  query?: string;
  extraFiltered?: boolean;
  noun: string;
}): { title: string; description: string; filtered: boolean } {
  const filtered = resourceDiscoveryFiltered(input);
  if (filtered) {
    const tag = input.tag?.trim();
    return {
      title: tag ? `「${tag}」下没有匹配的${input.noun}` : `没有匹配的${input.noun}`,
      description: '当前筛选没有结果。可清除用途标签或其他条件后再看。',
      filtered: true,
    };
  }
  return {
    title: `暂无${input.noun}`,
    description: `还没有可显示的${input.noun}。本页不使用占位条目。`,
    filtered: false,
  };
}
/** Which clear actions to show when the skill library filter combination is empty. */

export type SkillEmptyActionKind = 'clear-tag' | 'clear-query' | 'clear-filter' | 'clear-all';

export function skillEmptyActions(input: {
  filter: string;
  query: string;
  tag: string;
}): SkillEmptyActionKind[] {
  const filterActive = Boolean(input.filter && input.filter !== 'all');
  const queryActive = Boolean(input.query.trim());
  const tagActive = Boolean(input.tag.trim());
  const actions: SkillEmptyActionKind[] = [];
  if (tagActive) actions.push('clear-tag');
  if (queryActive) actions.push('clear-query');
  if (filterActive) actions.push('clear-filter');
  const activeCount = [tagActive, queryActive, filterActive].filter(Boolean).length;
  if (activeCount >= 2) actions.push('clear-all');
  else if (activeCount === 1 && filterActive && input.filter === 'starred') actions.push('clear-all');
  return actions;
}

export function skillEmptyActionLabel(kind: SkillEmptyActionKind): string {
  switch (kind) {
    case 'clear-tag':
      return '清除标签筛选';
    case 'clear-query':
      return '清除搜索';
    case 'clear-filter':
      return '清除分类筛选';
    case 'clear-all':
      return '清除全部条件';
  }
}

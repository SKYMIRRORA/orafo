import { describe, expect, it } from 'vitest';
import { skillEmptyActionLabel, skillEmptyActions } from './skill-empty-actions';

describe('skill-empty-actions', () => {
  it('offers clear-all when multiple conditions stack', () => {
    expect(skillEmptyActions({ filter: 'image', query: 'fog', tag: 'story' })).toEqual([
      'clear-tag',
      'clear-query',
      'clear-filter',
      'clear-all',
    ]);
  });

  it('offers clear-all for empty starred view', () => {
    expect(skillEmptyActions({ filter: 'starred', query: '', tag: '' })).toEqual([
      'clear-filter',
      'clear-all',
    ]);
  });

  it('labels actions', () => {
    expect(skillEmptyActionLabel('clear-all')).toBe('清除全部条件');
    expect(skillEmptyActionLabel('clear-filter')).toBe('清除分类筛选');
  });
});

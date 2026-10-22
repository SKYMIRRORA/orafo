import { describe, expect, it } from 'vitest';
import { helpArticles, helpCategories, searchHelp } from './support-content';

describe('help discovery', () => {
  it('finds a useful article for every suggested search', () => {
    for (const query of ['生成等待', '积分', '参考素材']) expect(searchHelp(query).length).toBeGreaterThan(0);
    expect(searchHelp('生成等待')[0]?.id).toBe('task-recovery');
    expect(searchHelp('unknown')[0]?.id).toBe('task-recovery');
  });
  it('combines categories and terms and preserves empty-result state', () => {
    expect(searchHelp('积分', 'account').every(article => article.category === 'account')).toBe(true);
    expect(searchHelp(' 任务 编号 ').some(article => article.id === 'task-recovery')).toBe(true);
    expect(searchHelp('无此问题9a871')).toEqual([]);
    expect(searchHelp('  ')).toEqual(helpArticles);
  });
  it('keeps categories and deep links unique and valid', () => {
    expect(new Set(helpArticles.map(article => article.id)).size).toBe(helpArticles.length);
    for (const article of helpArticles) {
      expect(helpCategories.some(category => category.id === article.category)).toBe(true);
      expect(article.sections.length).toBeGreaterThan(0);
      if (article.action) expect(['#home', '#projects', '#skills', '#messages']).toContain(article.action.href);
    }
  });
});

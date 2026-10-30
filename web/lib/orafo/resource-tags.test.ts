import { describe, expect, it } from 'vitest';
import { resourceDiscoveryEmptyCopy, resourceDiscoveryFiltered, resourceMatches, resourceTagOptions } from './resource-tags';

describe('resource discovery tags', () => {
  it('matches all words across fields with full-width and punctuation normalization', () => {
    expect(resourceMatches(['AI 动画', '人物', '图像创作'], 'ＡＩ，人物')).toBe(true);
    expect(resourceMatches(['AI 动画', '人物'], '人物 配音')).toBe(false);
    expect(resourceMatches(['剧本'], '，？！')).toBe(true);
  });
  it('counts each resource once per tag and skips empty labels', () => {
    expect(resourceTagOptions([{ tags: ['人物', ' 人物 ', ''] }, { tags: ['人物', '分镜'] }])).toEqual([
      { tag: '人物', count: 2 }, { tag: '分镜', count: 1 },
    ]);
  });
});

describe('resourceDiscoveryEmptyCopy', () => {
  it('distinguishes filter miss from true empty', () => {
    const miss = resourceDiscoveryEmptyCopy({ tag: '分镜', noun: '工具' });
    expect(miss.filtered).toBe(true);
    expect(miss.title).toContain('分镜');
    expect(miss.title).toContain('工具');
    expect(miss.description).toContain('清除');

    const queryMiss = resourceDiscoveryEmptyCopy({ query: '配音', noun: '连接' });
    expect(queryMiss.filtered).toBe(true);
    expect(queryMiss.title).toBe('没有匹配的连接');

    const empty = resourceDiscoveryEmptyCopy({ noun: '岗位' });
    expect(empty.filtered).toBe(false);
    expect(empty.title).toBe('暂无岗位');
    expect(empty.description).toContain('占位');
  });

  it('treats extra category filters as filtered', () => {
    expect(resourceDiscoveryFiltered({ extraFiltered: true })).toBe(true);
    expect(resourceDiscoveryEmptyCopy({ extraFiltered: true, noun: '成员' }).filtered).toBe(true);
    expect(resourceDiscoveryFiltered({ tag: '  ', query: '' })).toBe(false);
  });
});
import { describe, expect, it } from 'vitest';
import { resourceMatches, resourceTagOptions } from './resource-tags';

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

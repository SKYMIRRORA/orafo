import { describe, expect, it } from 'vitest';
import { shouldAttemptThumb, thumbBrokenLabel } from './thumb-fallback';

describe('thumb-fallback', () => {
  it('labels broken thumbs by surface', () => {
    expect(thumbBrokenLabel('cover')).toBe('封面暂不可读');
    expect(thumbBrokenLabel('skill')).toBe('技能图暂不可读');
    expect(thumbBrokenLabel('idea')).toBe('灵感图暂不可读');
    expect(thumbBrokenLabel('reference')).toBe('参考图暂不可读');
    expect(thumbBrokenLabel()).toBe('图片暂不可读');
  });

  it('skips empty sources', () => {
    expect(shouldAttemptThumb(undefined)).toBe(false);
    expect(shouldAttemptThumb(null)).toBe(false);
    expect(shouldAttemptThumb('')).toBe(false);
    expect(shouldAttemptThumb('   ')).toBe(false);
    expect(shouldAttemptThumb('/images/x.webp')).toBe(true);
  });
});

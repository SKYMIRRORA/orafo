import { describe, expect, it } from 'vitest';
import { popularityNote, readQualifies } from './popularity';

describe('community popularity', () => {
  it('explains the public weights without calling bookmarks heat', () => {
    const note = popularityNote({ likes: 2, reads: 3, starts: 1, likeWeight: 3, readWeight: 1, startWeight: 8 });
    expect(note).toContain('他人点赞 2 人，每项 3');
    expect(note).toContain('有效阅读 3 人，每项 1');
    expect(note).toContain('写成自己的内容 1 人，每项 8');
    expect(note).toContain('收藏、评论、未登录浏览和作者自己的操作不计入');
  });

  it('uses the same qualified-read thresholds the server accepts', () => {
    expect(readQualifies({ format: 'image', visibleMillis: 7999, foreground: true, reachedMiddle: true, playedMillis: 0, durationMillis: 0 })).toBe(false);
    expect(readQualifies({ format: 'image', visibleMillis: 8000, foreground: true, reachedMiddle: false, playedMillis: 0, durationMillis: 0 })).toBe(true);
    expect(readQualifies({ format: 'image', visibleMillis: 8000, foreground: false, reachedMiddle: true, playedMillis: 0, durationMillis: 0 })).toBe(false);
    expect(readQualifies({ format: 'text', visibleMillis: 10000, foreground: true, reachedMiddle: false, playedMillis: 0, durationMillis: 0 })).toBe(false);
    expect(readQualifies({ format: 'text', visibleMillis: 10000, foreground: true, reachedMiddle: true, playedMillis: 0, durationMillis: 0 })).toBe(true);
    expect(readQualifies({ format: 'video', visibleMillis: 8000, foreground: true, reachedMiddle: true, playedMillis: 4999, durationMillis: 10000 })).toBe(false);
    expect(readQualifies({ format: 'video', visibleMillis: 8000, foreground: true, reachedMiddle: true, playedMillis: 5000, durationMillis: 10000 })).toBe(true);
    expect(readQualifies({ format: 'video', visibleMillis: 8000, foreground: true, reachedMiddle: true, playedMillis: 14999, durationMillis: 40000 })).toBe(false);
    expect(readQualifies({ format: 'video', visibleMillis: 8000, foreground: true, reachedMiddle: true, playedMillis: 15000, durationMillis: 40000 })).toBe(true);
  });
});

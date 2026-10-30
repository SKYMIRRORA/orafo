import { describe, expect, it } from 'vitest';
import { scriptFindAnchorLine, scriptFindClamp, scriptFindMatches, scriptFindStep } from './script-editor-find';

describe('script-editor document find', () => {
  it('keeps original UTF-16 offsets when a preceding Unicode letter changes length when lowercased', () => {
    const document = 'İAB\r\nab A.B A$B';
    const matches = scriptFindMatches(document, 'ab');
    expect(matches).toEqual([
      { start: 1, end: 3, line: 0 },
      { start: 5, end: 7, line: 1 },
    ]);
    expect(matches.map(match => document.slice(match.start, match.end))).toEqual(['AB', 'ab']);
  });

  it('treats regular-expression punctuation as literal text', () => {
    expect(scriptFindMatches('A.B A$B A+B', 'a.b')).toEqual([{ start: 0, end: 3, line: 0 }]);
    expect(scriptFindMatches('A.B A$B A+B', 'a$b')).toEqual([{ start: 4, end: 7, line: 0 }]);
    expect(scriptFindMatches('A.B A$B A+B', 'a+b')).toEqual([{ start: 8, end: 11, line: 0 }]);
  });

  it('finds literal, case-insensitive hits with raw offsets and raw line numbers', () => {
    const document = '故事大纲\n第一幕：主角登场\n主角叫阿岚。\n阿岚与阿岚告别。';
    const matches = scriptFindMatches(document, '阿岚');
    expect(matches).toEqual([
      { start: 17, end: 19, line: 2 },
      { start: 21, end: 23, line: 3 },
      { start: 24, end: 26, line: 3 },
    ]);
    for (const match of matches) expect(document.slice(match.start, match.end)).toBe('阿岚');
  });

  it('keeps offsets valid for the raw textarea value when CRLF is present', () => {
    const document = '大纲\r\n第一场 阿岚\r\n第二场 阿岚';
    const matches = scriptFindMatches(document, '阿岚');
    expect(matches).toHaveLength(2);
    expect(matches[0].line).toBe(1);
    expect(matches[1].line).toBe(2);
    for (const match of matches) expect(document.slice(match.start, match.end)).toBe('阿岚');
  });

  it('returns nothing for an empty or absent query', () => {
    expect(scriptFindMatches('任何正文', '')).toEqual([]);
    expect(scriptFindMatches('任何正文', '不存在')).toEqual([]);
  });

  it('caps the number of matches and skips overlapping hits', () => {
    const document = 'aaaaaa';
    expect(scriptFindMatches(document, 'aa', 2)).toEqual([
      { start: 0, end: 2, line: 0 },
      { start: 2, end: 4, line: 0 },
    ]);
  });

  it('cycles next and previous hits including wrap-around', () => {
    expect(scriptFindStep(0, 0, 1)).toBe(-1);
    expect(scriptFindStep(3, 0, 1)).toBe(1);
    expect(scriptFindStep(3, 2, 1)).toBe(0);
    expect(scriptFindStep(3, 0, -1)).toBe(2);
    expect(scriptFindStep(3, 1, 1, 2)).toBe(0);
  });

  it('clamps a stale index after the document changed', () => {
    expect(scriptFindClamp({ open: true, query: 'a', index: 4 }, 3)).toBe(0);
    expect(scriptFindClamp({ open: true, query: 'a', index: 2 }, 3)).toBe(2);
    expect(scriptFindClamp({ open: true, query: 'a', index: 1 }, 0)).toBe(0);
  });

  it('picks the block anchor at or before the hit line (D4-02)', () => {
    const anchors = [0, 3, 7, 12];
    expect(scriptFindAnchorLine(anchors, 0)).toBe(0);
    expect(scriptFindAnchorLine(anchors, 5)).toBe(3);
    expect(scriptFindAnchorLine(anchors, 7)).toBe(7);
    expect(scriptFindAnchorLine(anchors, 11)).toBe(7);
    expect(scriptFindAnchorLine(anchors, -2)).toBe(0);
    expect(scriptFindAnchorLine([], 4)).toBeUndefined();
  });
});

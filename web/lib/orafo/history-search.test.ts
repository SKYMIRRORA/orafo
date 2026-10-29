import { describe, expect, it } from 'vitest';
import { normalizeHistorySearch, historySearchURL, verifyHistorySearchEcho } from './history-search';
describe('history search query identity', () => {
  it('trims Unicode whitespace, preserves literal punctuation and counts Unicode code points', () => {
    expect(normalizeHistorySearch('\u0085 海风 100%_\u3000')).toBe('海风 100%_');
    expect(normalizeHistorySearch('🌊'.repeat(200))).toBe('🌊'.repeat(200));
    expect(historySearchURL('/history?limit=1', '100%_')).toBe('/history?limit=1&q=100%25_');
  });
  it.each(['字'.repeat(201), '\0', '\uD800', '\uDC00'])('rejects invalid text without truncation: %j', query => { expect(() => normalizeHistorySearch(query)).toThrow(); });
  it('accepts missing q only for old unfiltered responses and binds filtered results exactly', () => {
    expect(() => verifyHistorySearchEcho({}, '')).not.toThrow();
    expect(() => verifyHistorySearchEcho({}, 'word')).toThrow();
    expect(() => verifyHistorySearchEcho({ q: 'other' }, 'word')).toThrow();
    expect(() => verifyHistorySearchEcho({ q: 'word' }, 'word')).not.toThrow();
  });
});

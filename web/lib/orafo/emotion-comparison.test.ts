import { describe, expect, it } from 'vitest';
import { compareEmotionText, protectionChanged, parseEmotionComparisonDraft, assertComparisonCurrent } from './emotion-comparison';
import { LocalEditorDraftStore } from './editor-draft';
import * as comparison from './emotion-comparison';

describe('typed exact protected sentence', () => {
  it('maps the unique visible emoji/line-ending phrase back to exact raw scalars', () => {
    const raw = '邮票🎬\r\n留给你。\r尾声。';
    expect(comparison.findEmotionProtection(raw, '🎬\n留给你。')).toEqual({ start: 2, end: 9, quote: '🎬\r\n留给你。' });
    expect(comparison.findEmotionProtection(raw, '留给你。\n尾声。')).toEqual({ start: 5, end: 13, quote: '留给你。\r尾声。' });
  });
  it('does not trim, case-fold or guess a missing sentence', () => {
    expect(() => comparison.findEmotionProtection('  Keep A  ', 'keep A')).toThrow(/完全匹配/);
    expect(comparison.findEmotionProtection('  Keep A  ', ' Keep A ')).toEqual({ start: 1, end: 9, quote: ' Keep A ' });
    expect(() => comparison.findEmotionProtection('甲乙', '甲 乙')).toThrow(/完全匹配/);
  });
  it('rejects overlapping duplicates and display-equivalent different raw newlines', () => {
    expect(() => comparison.findEmotionProtection('哈哈哈🎬', '哈哈')).toThrow(/多处/);
    expect(() => comparison.findEmotionProtection('甲\r\n乙\n甲\n乙', '甲\n乙')).toThrow(/多处/);
    expect(comparison.findEmotionProtection('哈哈哈🎬', '哈哈哈🎬')).toEqual({ start: 0, end: 4, quote: '哈哈哈🎬' });
  });
  it('refuses empty, invalid and oversized protection input without modifying either string', () => {
    for (const value of ['', '  ', '\0', '\ud800', '甲'.repeat(4001)]) expect(() => comparison.findEmotionProtection('甲🎬', value)).toThrow(/原句|字符|Unicode/);
  });
});

describe('manual emotion text comparison', () => {
  it('preserves Unicode scalars, CRLF and both exact strings', () => {
    const before = '邮票🎬\r\n留给你\r尾声', after = '邮票🎬\r\n只留给你\r尾声';
    const diff = compareEmotionText(before, after);
    expect(diff.filter(x => x.kind !== 'add').map(x => x.text).join('')).toBe(before);
    expect(diff.filter(x => x.kind !== 'remove').map(x => x.text).join('')).toBe(after);
    expect(diff.filter(x => x.kind === 'add').map(x => x.text).join('')).toBe('只');
    expect(diff.some(x => /[\uD800-\uDFFF]/u.test(x.text))).toBe(false);
  });
  it('shows separated changes without falsely changing an intervening protected range', () => {
    const diff = compareEmotionText('甲保护这句乙', 'A保护这句B');
    expect(protectionChanged(diff, { start: 1, end: 5 })).toBe(false);
    expect(protectionChanged(diff, { start: 0, end: 1 })).toBe(true);
  });
  it('treats an insertion inside a protected range as changed, not one at its boundary', () => {
    expect(protectionChanged(compareEmotionText('甲乙', '甲新乙'), { start: 0, end: 2 })).toBe(true);
    expect(protectionChanged(compareEmotionText('甲乙', '新甲乙'), { start: 0, end: 2 })).toBe(false);
  });
  it('compares CRLF without silently normalizing it', () => {
    const diff = compareEmotionText('甲\r\n乙', '甲\n乙');
    expect(diff.some(x => x.kind === 'remove' && x.text === '\r\n')).toBe(true);
    expect(protectionChanged(diff, { start: 1, end: 3 })).toBe(true);
  });
  it('supports empty replacement and rejects unsafe or unbounded work', () => {
    expect(compareEmotionText('🎬', '')).toEqual([{ kind: 'remove', text: '🎬', start: 0, end: 1 }]);
    for (const value of ['\0', '\ud800', '甲'.repeat(4001)]) expect(() => compareEmotionText('甲', value)).toThrow();
    expect(() => compareEmotionText('甲'.repeat(1100), '乙'.repeat(1100))).toThrow(/范围/);
    expect(compareEmotionText('甲'.repeat(3999) + '乙', '甲'.repeat(3999) + '丙').length).toBe(3);
  });
  it('round-trips exact before and after through repeated ambiguous characters', () => {
    for (const a of ['', 'ababa', '🎬a\r\nb', '甲乙甲', '甲\r乙']) for (const b of ['', 'babab', '🎬b\r\na', '乙甲乙', '甲\n乙']) {
      const diff = compareEmotionText(a, b);
      expect(diff.filter(x => x.kind !== 'add').map(x => x.text).join('')).toBe(a);
      expect(diff.filter(x => x.kind !== 'remove').map(x => x.text).join('')).toBe(b);
    }
  });
  const source = { kind: 'entity' as const, id: '11111111-1111-4111-8111-111111111111', revision: 2, sha256: 'a'.repeat(64) };
  const anchor = { sourceKind: 'entity' as const, sourceId: source.id, sourceRevision: 2, start: 0, end: 1, quote: '甲', sha256: 'b'.repeat(64) };
  const base = { source, anchor, beatId: source.id, recordId: source.id, recordRevision: 3 };
  it('keeps oversize user input in a draft, never calls it a valid comparison', () => {
    const draft = { base, candidate: '乙'.repeat(4001), protected: [] };
    expect(parseEmotionComparisonDraft(draft)?.candidate).toBe(draft.candidate);
    expect(() => compareEmotionText('甲', draft.candidate)).toThrow();
    expect(parseEmotionComparisonDraft({ ...draft, approved: true })).toBeNull();
  });
  it('retains typed protection input without requiring it to match and accepts old draft shapes', () => {
    const draft = { base, candidate: '乙', protected: [], protectionText: '尚未匹配的原句🎬\n下一行' };
    expect(parseEmotionComparisonDraft(draft)).toEqual(draft);
    const old = { base, candidate: '乙', protected: [] };
    expect(parseEmotionComparisonDraft(old)).toEqual(old);
  });
  it('requires exact source and original note revision before exposing a fresh result', () => {
    const context = { source, record: { id: source.id, revision: 3, foreignOwner: false, design: { source, beats: [{ id: source.id, anchor }] } }, blocks: [{ text: '甲', sha256: 'a'.repeat(64) }] };
    expect(() => assertComparisonCurrent(base, context as never)).not.toThrow();
    for (const changed of [{ ...context, source: { ...source, revision: 4 } }, { ...context, record: { ...context.record, revision: 4 } }, { ...context, record: { ...context.record, foreignOwner: true } }]) expect(() => assertComparisonCurrent(base, changed as never)).toThrow();
  });
  it('preserves two windows and separates verified realms and access epochs', () => {
    const rows = new Map<string,string>(), storage = { getItem: (k:string) => rows.get(k) ?? null, setItem: (k:string,v:string) => { rows.set(k,v); }, key: (i:number) => [...rows.keys()][i] ?? null, get length() { return rows.size; } };
    const scope = ['authority-a', 'data-1', 'access-1', 'actor-a', 'workspace', 'project', 'branch', 'target', 'emotion-comparison'];
    const a = new LocalEditorDraftStore(scope, parseEmotionComparisonDraft, storage, 'window-a');
    const b = new LocalEditorDraftStore(scope, parseEmotionComparisonDraft, storage, 'window-b');
    a.setValue({ base, candidate: '窗口A', protected: [] }); b.setValue({ base, candidate: '窗口B', protected: [] });
    a.refresh(); expect(a.getSnapshot().value?.candidate).toBe('窗口A'); expect(a.getSnapshot().alternatives.map(x => x.value.candidate)).toContain('窗口B');
    for (const index of [0,1,2,3,4,5,6,7]) { const changed = [...scope]; changed[index] += '-other'; expect(new LocalEditorDraftStore(changed, parseEmotionComparisonDraft, storage, 'next').getSnapshot().value).toBeNull(); }
  });
});

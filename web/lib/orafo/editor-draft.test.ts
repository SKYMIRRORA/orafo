import { LocalEditorDraftStore, draftObject, editorDraftHasBody } from './editor-draft';
import { describe, expect, it } from 'vitest';
type Value = { text: string; selected: string };
const parse = (value: unknown): Value | null => draftObject(value) && typeof value.text === 'string' && typeof value.selected === 'string' ? { text: value.text, selected: value.selected } : null;
const scope = ['workspace', 'user', 'project', 'branch', 'editor'];
const writers = ['11111111-1111-4111-8111-111111111111', '22222222-2222-4222-8222-222222222222', '33333333-3333-4333-8333-333333333333', '44444444-4444-4444-8444-444444444444'] as const;
class MemoryStorage {
  rows = new Map<string, string>();
  fail = false;
  ignoreWrites = false;
  get length() { return this.rows.size; }
  key(index: number) { return [...this.rows.keys()][index] ?? null; }
  getItem(key: string) { return this.rows.get(key) ?? null; }
  setItem(key: string, value: string) { if (this.fail) throw new Error('QuotaExceededError'); if (!this.ignoreWrites) this.rows.set(key, value); }
}
const draft = (storage: MemoryStorage, writer: string = writers[0], now = 1, inScope: string[] = scope) => new LocalEditorDraftStore(inScope, parse, storage, writer, () => now);

describe('device editor drafts', () => {
  it('restores exact Unicode, whitespace and editor choice after a new document is constructed', () => {
    const storage = new MemoryStorage(), text = '  未发稿🙂\n第二行\n'; draft(storage).setValue({ text, selected: 'chapter-2' });
    expect(draft(storage, writers[1]).getSnapshot()).toMatchObject({ value: { text, selected: 'chapter-2' }, saved: true, recovered: true });
  });
  it.each(scope.map((_, index) => index))('isolates identity segment %i without migrating an old owner', index => {
    const storage = new MemoryStorage(); draft(storage).setValue({ text: '原身份私有稿', selected: '' });
    expect(draft(storage, writers[1], 1, scope.map((part, i) => i === index ? 'different' : part)).getSnapshot().value).toBeNull();
  });
  it('retains simultaneous windows and exposes alternatives without replacing active typing', () => {
    const storage = new MemoryStorage(), left = draft(storage), right = draft(storage, writers[1]);
    left.setValue({ text: '窗口A', selected: 'a' }); right.setValue({ text: '窗口B', selected: 'b' }); left.refresh();
    expect(left.getSnapshot().value?.text).toBe('窗口A'); expect(left.getSnapshot().alternatives.map(item => item.value.text)).toEqual(['窗口B']);
    expect(new Set([...storage.rows.values()].map(raw => JSON.parse(raw).value.text))).toEqual(new Set(['窗口A', '窗口B']));
  });
  it('backs up the current writer before restoring another alternative', () => {
    const storage = new MemoryStorage(), left = draft(storage), right = draft(storage, writers[1], 2);
    left.setValue({ text: '当前窗口后写稿', selected: 'a' }); right.setValue({ text: '另一个窗口稿', selected: 'b' }); left.refresh();
    left.restore(left.getSnapshot().alternatives[0].id);
    expect(left.getSnapshot().value?.text).toBe('另一个窗口稿');
    expect(left.getSnapshot().alternatives.some(item => item.value.text === '当前窗口后写稿')).toBe(true);
  });
  it('refuses to replace the current value if backing it up fails', () => {
    const storage = new MemoryStorage(), left = draft(storage), right = draft(storage, writers[1], 2);
    left.setValue({ text: '必须保留', selected: 'a' }); right.setValue({ text: '待恢复', selected: 'b' }); left.refresh(); storage.fail = true;
    left.restore(left.getSnapshot().alternatives[0].id);
    expect(left.getSnapshot().value?.text).toBe('必须保留'); expect(left.getSnapshot().saved).toBe(false);
  });
  it('keeps quota-failed latest text in RAM and flushes it when storage becomes writable', () => {
    const storage = new MemoryStorage(), current = draft(storage); current.setValue({ text: '磁盘旧稿', selected: 'a' }); storage.fail = true;
    current.setValue({ text: 'RAM最新稿', selected: 'b' }); expect(current.getSnapshot()).toMatchObject({ saved: false, value: { text: 'RAM最新稿' } });
    expect(draft(storage, writers[1]).getSnapshot().value?.text).toBe('磁盘旧稿');
    storage.fail = false; current.flush(); expect(draft(storage, writers[2]).getSnapshot().value?.text).toBe('RAM最新稿');
  });
  it('keeps oversized input in RAM without overwriting the previous durable record', () => {
    const storage = new MemoryStorage(), current = draft(storage); current.setValue({ text: '旧稿', selected: '' });
    current.setValue({ text: '字'.repeat(1_500_001), selected: '' });
    expect(current.getSnapshot().saved).toBe(false); expect(draft(storage, writers[1]).getSnapshot().value?.text).toBe('旧稿');
  });
  it('explicitly clearing one adopted draft preserves an independent window alternative', () => {
    const storage = new MemoryStorage(), first = draft(storage), second = draft(storage, writers[1]); first.setValue({ text: '窗口A', selected: 'a' }); second.setValue({ text: '窗口B', selected: 'b' });
    const reopened = draft(storage, writers[2], 3); reopened.setValue(null);
    expect(reopened.getSnapshot().value).toBeNull(); expect(reopened.getSnapshot().alternatives.length).toBe(1);
  });
  it('retains damaged records and reports that recovery could not be verified', () => {
    const storage = new MemoryStorage(); draft(storage).setValue({ text: '原稿', selected: '' }); const key = [...storage.rows.keys()][0]; storage.rows.set(key, '{damaged-original');
    const reopened = draft(storage, writers[1]);
    expect(storage.rows.get(key)).toBe('{damaged-original'); expect(reopened.getSnapshot().value).toBeNull();
    expect(reopened.getSnapshot().saved).toBe(false); expect(reopened.getSnapshot().error).not.toBeNull();
  });
  it('never claims a silent failed write was saved', () => {
    const storage = new MemoryStorage(); storage.ignoreWrites = true; const current = draft(storage); current.setValue({ text: '写入未回读', selected: '' });
    expect(current.getSnapshot().saved).toBe(false); expect(current.getSnapshot().value?.text).toBe('写入未回读');
  });
  it('does not let a mismatched writer slot hide a valid original revision', () => {
    const storage = new MemoryStorage(), first = draft(storage); first.setValue({ text: '真实原稿', selected: '' });
    const [key, raw] = [...storage.rows.entries()][0], source = JSON.parse(raw);
    storage.rows.set(key + '-damaged-copy', JSON.stringify({ ...source, writer: writers[3], revision: 'new', updatedAt: 9, value: null, supersedes: [`${source.writer}:${source.revision}`] }));
    const reopened = draft(storage, writers[1]); expect(reopened.getSnapshot().value?.text).toBe('真实原稿');
    expect(storage.rows.has(key + '-damaged-copy')).toBe(true);
  });
  it('keeps invalid editor input readable without throwing or overwriting a confirmed draft during flush', () => {
    const storage = new MemoryStorage();
    const bounded = (value: unknown) => { const row = parse(value); return row && row.text.length <= 10 ? row : null; };
    const current = new LocalEditorDraftStore(scope, bounded, storage, writers[0]);
    current.setValue({ text: '已存旧稿', selected: '' });
    expect(() => current.setValue({ text: '长'.repeat(11), selected: '' })).not.toThrow();
    current.flush();
    expect(current.getSnapshot()).toMatchObject({ value: { text: '长'.repeat(11) }, saved: false });
    expect(new LocalEditorDraftStore(scope, bounded, storage, writers[1]).getSnapshot().value?.text).toBe('已存旧稿');
    current.setValue({ text: '已修正', selected: '' });
    expect(new LocalEditorDraftStore(scope, bounded, storage, writers[2]).getSnapshot().value?.text).toBe('已修正');
  });
  it('requires copying or correcting invalid RAM input before switching to another window draft', () => {
    const storage = new MemoryStorage();
    const bounded = (value: unknown) => { const row = parse(value); return row && row.text.length <= 10 ? row : null; };
    const current = new LocalEditorDraftStore(scope, bounded, storage, writers[0]), other = new LocalEditorDraftStore(scope, bounded, storage, writers[1]);
    current.setValue({ text: '当前', selected: '' }); other.setValue({ text: '其他窗口', selected: '' }); current.refresh();
    const choice = current.getSnapshot().alternatives[0]; expect(choice).toBeDefined();
    current.setValue({ text: '长'.repeat(11), selected: '' }); current.restore(choice.id);
    expect(current.getSnapshot()).toMatchObject({ value: { text: '长'.repeat(11) }, saved: false });
  });
  it('keeps the original editing frame as an explicit alternative before another frame reuses its live slot', () => {
    const storage = new MemoryStorage(), current = draft(storage);
    current.setValue({ text: '来源页面原稿', selected: 'origin' }); expect(current.checkpoint()).toBe(true);
    current.setValue({ text: '帮助打开的页面另稿', selected: 'target' });
    const reopened = draft(storage, writers[1], 10);
    expect(reopened.getSnapshot().value?.text).toBe('帮助打开的页面另稿');
    expect(reopened.getSnapshot().alternatives.some(choice => choice.value.text === '来源页面原稿')).toBe(true);
  });
  it('orders sequential same-millisecond writes from already-open windows without replacing their RAM', () => {
    const storage = new MemoryStorage(), left = draft(storage), right = draft(storage, writers[1]);
    left.setValue({ text: '先写窗口A', selected: 'a' }); right.setValue({ text: '最后写窗口B', selected: 'b' });
    expect(draft(storage, writers[2]).getSnapshot().value?.text).toBe('最后写窗口B');
    expect(left.getSnapshot().value?.text).toBe('先写窗口A');
    const rows = [...storage.rows.values()].map(raw => JSON.parse(raw));
    expect(rows.find(row => row.writer === writers[1]).updatedAt).toBeGreaterThan(rows.find(row => row.writer === writers[0]).updatedAt);
  });
  it('advances beyond another window timestamp already observed after checkpoints', () => {
    const storage = new MemoryStorage(), left = draft(storage), right = draft(storage, writers[1]);
    left.setValue({ text: 'A来源', selected: 'origin' }); left.checkpoint(); left.setValue({ text: 'A检查点后稿', selected: 'target' });
    right.refresh(); expect(right.getSnapshot().alternatives.some(choice => choice.value.text === 'A检查点后稿' && choice.updatedAt === 3)).toBe(true);
    right.setValue({ text: 'B观察后最后输入', selected: 'latest' });
    expect(draft(storage, writers[2]).getSnapshot().value?.text).toBe('B观察后最后输入');
    expect(JSON.parse(storage.rows.get([...storage.rows.keys()].find(key => key.endsWith(writers[1]))!)!).updatedAt).toBe(4);
  });
  it('keeps timestamps increasing through clock rollback, invalid readings and clock exceptions', () => {
    const storage = new MemoryStorage(); let now = 100, throws = false;
    const current = new LocalEditorDraftStore(scope, parse, storage, writers[0], () => { if (throws) throw new Error('clock'); return now; });
    current.setValue({ text: '100', selected: '' }); now = 1; current.setValue({ text: '101', selected: '' });
    now = Number.NaN; current.setValue({ text: '102', selected: '' }); throws = true;
    expect(() => current.setValue({ text: '103', selected: '' })).not.toThrow();
    expect(JSON.parse([...storage.rows.values()][0]).updatedAt).toBe(103);
    expect(draft(storage, writers[1]).getSnapshot().value?.text).toBe('103');
  });
  it.each([-1, 1.5, Number.MAX_SAFE_INTEGER, Number.POSITIVE_INFINITY])('ignores damaged timestamp %s without applying its supersedes or erasing valid bytes', invalidTime => {
    const storage = new MemoryStorage(); draft(storage).setValue({ text: '完整合法原稿', selected: '' });
    const [key, raw] = [...storage.rows.entries()][0], original = JSON.parse(raw), badKey = key.slice(0, -writers[0].length) + writers[3];
    const damaged = JSON.stringify({ ...original, writer: writers[3], revision: 'invalid-time', updatedAt: invalidTime, value: { text: '坏时间戳副本', selected: '' }, supersedes: [`${original.writer}:${original.revision}`] });
    storage.rows.set(badKey, damaged);
    const reopened = draft(storage, writers[1]); expect(reopened.getSnapshot()).toMatchObject({ value: { text: '完整合法原稿' }, saved: false });
    expect(storage.rows.get(key)).toBe(raw); expect(storage.rows.get(badKey)).toBe(damaged);
    reopened.setValue({ text: '后来合法编辑', selected: '' });
    expect(draft(storage, writers[2]).getSnapshot().value?.text).toBe('后来合法编辑');
  });
  it('keeps RAM and durable bytes when a stored timestamp cannot advance safely', () => {
    const storage = new MemoryStorage(); draft(storage).setValue({ text: '旧耐久副本', selected: '' });
    const [key, raw] = [...storage.rows.entries()][0]; storage.rows.set(key, JSON.stringify({ ...JSON.parse(raw), updatedAt: Number.MAX_SAFE_INTEGER - 1 }));
    const original = storage.rows.get(key), current = draft(storage, writers[1]);
    expect(() => current.setValue({ text: '仍保留在RAM的新输入', selected: '' })).not.toThrow(); current.flush();
    expect(current.getSnapshot()).toMatchObject({ value: { text: '仍保留在RAM的新输入' }, saved: false });
    expect(storage.rows.get(key)).toBe(original); expect(storage.rows.size).toBe(1);
  });
});

describe('editorDraftHasBody', () => {
  it('stays quiet for empty instruction or goal drafts, and reports contentful bodies', () => {
    expect(editorDraftHasBody(null)).toBe(false);
    expect(editorDraftHasBody('')).toBe(false);
    expect(editorDraftHasBody('  ')).toBe(false);
    expect(editorDraftHasBody('还没发送')).toBe(true);
    expect(editorDraftHasBody({ taskType: 'episode.revise', instruction: '' })).toBe(false);
    expect(editorDraftHasBody({ taskType: 'episode.revise', instruction: '  ' })).toBe(false);
    expect(editorDraftHasBody({ taskType: 'episode.revise', instruction: '修订开头' })).toBe(true);
    expect(editorDraftHasBody({ version: 1, goal: '', steps: [{ localId: 'step-1', goal: '' }] })).toBe(false);
    expect(editorDraftHasBody({ version: 1, goal: '整体目标', steps: [] })).toBe(true);
    expect(editorDraftHasBody({ version: 1, goal: '', steps: [{ localId: 'step-1', goal: '单步要求' }] })).toBe(true);
    expect(editorDraftHasBody({ title: '未命名', prompt: '' })).toBe(false);
    expect(editorDraftHasBody({ title: '未命名', prompt: '雨夜' })).toBe(true);
  });
});


import { describe, expect, it } from 'vitest';
import { editorDraftScopeKey } from './editor-draft';
import { LargeEditorDraftStore, type LargeDraftBackend, type LargeDraftRecord } from './large-editor-draft';
import { parseNovelPageDraft, type NovelPageDraft } from './novel-page-draft';
import { DEFAULT_NOVEL_SETTINGS } from './novel-adaptation';

const scope = ['workspace', 'user', 'project', 'branch', 'script', 'novel'];
const parse = (value: unknown): { text: string } | null => value && typeof value === 'object' && typeof (value as { text?: unknown }).text === 'string' ? { text: (value as { text: string }).text } : null;
function deferred<T>() { let resolve!: (value: T) => void, reject!: (reason?: unknown) => void; const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no; }); return { promise, resolve, reject }; }
class MemoryBackend implements LargeDraftBackend {
  readonly rows = new Map<string, LargeDraftRecord>(); writes = 0; fail = false;
  read = async (key: string) => structuredClone([...this.rows.values()].filter(row => row.scope === key));
  put = async (row: LargeDraftRecord) => { this.writes++; if (this.fail) throw new DOMException('quota', 'QuotaExceededError'); this.rows.set(row.key, structuredClone(row)); };
}
const store = (backend: LargeDraftBackend, writer: string, parts = scope) => new LargeEditorDraftStore(parts, parse, backend, null, writer);
async function tick() { await Promise.resolve(); await Promise.resolve(); await Promise.resolve(); }
function novel(): NovelPageDraft { return { stage: 'source', inputTitle: '合法的大原著', inputText: '😀'.repeat(800000), showPaste: true, preview: null, chapterIndex: 0, chapterTitle: '', splitPosition: '', settings: { ...DEFAULT_NOVEL_SETTINGS }, baselineSettings: { ...DEFAULT_NOVEL_SETTINGS }, editBaseline: { sourceRevision: null, settingsRevision: null }, canonDraft: null, canonDirty: false, questionNotes: {}, episodeNumber: 1, episodeBody: '', episodeDirty: false, baselineEpisode: null }; }

describe('large editor drafts wait for confirmed storage without losing concurrent text', () => {
  it('round-trips a legitimate novel payload larger than the small-store limit across new instances', async () => {
    const backend = new MemoryBackend(), value = novel(); expect(JSON.stringify(value).length).toBeGreaterThan(1500000);
    const first = new LargeEditorDraftStore(scope, parseNovelPageDraft, backend, null, 'first'); await first.hydrated;
    first.setValue(value); expect(first.getSnapshot().saved).toBe(false); await first.flush(); expect(first.getSnapshot().saved).toBe(true);
    const reopened = new LargeEditorDraftStore(scope, parseNovelPageDraft, backend, null, 'reopened'); await reopened.hydrated;
    expect(reopened.getSnapshot()).toMatchObject({ saved: true, recovered: true, hydrated: true }); expect(reopened.getSnapshot().value?.inputText).toBe(value.inputText);
    expect(backend.writes).toBe(1);
  });
  it('does not let late hydration overwrite a newer local edit', async () => {
    const backend = new MemoryBackend(), read = deferred<LargeDraftRecord[]>();
    const old = store(backend, 'old'); await old.hydrated; old.setValue({ text: 'older' }); await old.flush();
    const rows = await backend.read(editorDraftScopeKey(scope));
    const delayed = { read: () => read.promise, put: backend.put }, current = store(delayed, 'current');
    current.setValue({ text: 'typed before read returned' }); expect(current.getSnapshot().saved).toBe(false);
    read.resolve(rows); await current.hydrated; await current.flush();
    expect(current.getSnapshot()).toMatchObject({ value: { text: 'typed before read returned' }, saved: true, recovered: false });
    expect(backend.rows.size).toBe(2);
  });
  it('does not mark newer text saved when only an older transaction has committed', async () => {
    const backend = new MemoryBackend(), firstAck = deferred<void>(), secondAck = deferred<void>(), started = deferred<void>();
    let count = 0;
    const delayed: LargeDraftBackend = { read: backend.read, put: async row => { const index = ++count; if (index === 1) started.resolve(); await (index === 1 ? firstAck.promise : secondAck.promise); await backend.put(row); } };
    const current = store(delayed, 'writer'); await current.hydrated; current.setValue({ text: 'first' }); await started.promise;
    current.setValue({ text: 'newer' }); firstAck.resolve(); await tick();
    expect(current.getSnapshot()).toMatchObject({ value: { text: 'newer' }, saved: false, saving: true });
    secondAck.resolve(); await current.flush(); expect(current.getSnapshot()).toMatchObject({ value: { text: 'newer' }, saved: true, saving: false });
  });
  it('keeps invalid or oversized UI input in the component without throwing or accepting an older ACK', async () => {
    const backend = new MemoryBackend(), ack = deferred<void>(), started = deferred<void>();
    const delayed = { read: backend.read, put: async (row: LargeDraftRecord) => { started.resolve(); await ack.promise; await backend.put(row); } };
    const bounded = (value: unknown) => { const parsed = parse(value); return parsed && parsed.text.length < 100 ? parsed : null; };
    const current = new LargeEditorDraftStore(scope, bounded, delayed, null, 'writer'); await current.hydrated;
    current.setValue({ text: 'last valid input' }); await started.promise;
    expect(() => current.setValue({ text: 'x'.repeat(101) })).not.toThrow();
    ack.resolve(); await current.flush();
    expect(current.getSnapshot().saved).toBe(false); expect(current.getSnapshot().error).toMatch(/当前内容仍在页面/);
    expect([...backend.rows.values()].map(row => row.value)).toEqual([{ text: 'last valid input' }]);
  });
  it('refuses to replace an invalid RAM-only edit with an alternative it cannot safely back up', async () => {
    const backend = new MemoryBackend(), bounded = (value: unknown) => { const parsed = parse(value); return parsed && parsed.text.length < 100 ? parsed : null; };
    const a = new LargeEditorDraftStore(scope, bounded, backend, null, 'a'), b = store(backend, 'b'); await Promise.all([a.hydrated, b.hydrated]);
    a.setValue({ text: 'A' }); b.setValue({ text: 'B' }); await Promise.all([a.flush(), b.flush()]); await a.refresh();
    const alternative = a.getSnapshot().alternatives.find(choice => choice.value.text === 'B')!;
    a.setValue({ text: 'x'.repeat(101) });
    expect(await a.restore(alternative.id)).toBe(false); expect(a.getSnapshot().saved).toBe(false); expect(a.getSnapshot().error).toMatch(/暂不替换/);
    expect(backend.rows.size).toBe(2);
  });
  it('keeps the last confirmed copy and current RAM text after quota failure', async () => {
    const backend = new MemoryBackend(), current = store(backend, 'writer'); await current.hydrated;
    current.setValue({ text: 'confirmed' }); await current.flush(); backend.fail = true;
    current.setValue({ text: 'unsaved newer' }); await current.flush();
    expect(current.getSnapshot()).toMatchObject({ value: { text: 'unsaved newer' }, saved: false, saving: false }); expect(current.getSnapshot().error).toMatch(/尚未保存/);
    backend.fail = false; const reopened = store(backend, 'new page'); await reopened.hydrated;
    expect(reopened.getSnapshot().value?.text).toBe('confirmed'); expect(backend.rows.size).toBe(1);
    await current.flush(); expect(current.getSnapshot().saved).toBe(true);
  });
  it('preserves simultaneous windows as alternatives and never automatically replaces the active one', async () => {
    const backend = new MemoryBackend(), a = store(backend, 'a'), b = store(backend, 'b'); await Promise.all([a.hydrated, b.hydrated]);
    a.setValue({ text: 'window A' }); b.setValue({ text: 'window B' }); await Promise.all([a.flush(), b.flush()]); await a.refresh();
    expect(a.getSnapshot().value?.text).toBe('window A'); expect(a.getSnapshot().alternatives.map(row => row.value.text)).toContain('window B');
    backend.fail = true; expect(await a.restore(a.getSnapshot().alternatives[0].id)).toBe(false); expect(a.getSnapshot().value?.text).toBe('window A');
    backend.fail = false; expect(await a.restore(a.getSnapshot().alternatives[0].id)).toBe(true); await a.flush();
    expect(a.getSnapshot().value?.text).toBe('window B'); expect(a.getSnapshot().alternatives.map(row => row.value.text)).toContain('window A');
  });
  it('cancels a pending alternative restore when a user types during its read', async () => {
    const backend = new MemoryBackend(), a = store(backend, 'a'), b = store(backend, 'b'); await Promise.all([a.hydrated, b.hydrated]);
    a.setValue({ text: 'A' }); b.setValue({ text: 'B' }); await Promise.all([a.flush(), b.flush()]); await a.refresh();
    const originalRead = backend.read, gate = deferred<LargeDraftRecord[]>(); backend.read = () => gate.promise;
    const restoring = a.restore(a.getSnapshot().alternatives[0].id); await tick(); a.setValue({ text: 'typed during restore' });
    gate.resolve(await originalRead(editorDraftScopeKey(scope))); expect(await restoring).toBe(false); await a.flush();
    expect(a.getSnapshot().value?.text).toBe('typed during restore');
  });
  it('isolates all actual identity parts and keeps tombstones without deleting other writer slots', async () => {
    const backend = new MemoryBackend(), a = store(backend, 'a'), b = store(backend, 'b'); await Promise.all([a.hydrated, b.hydrated]);
    a.setValue({ text: 'A' }); b.setValue({ text: 'B' }); await Promise.all([a.flush(), b.flush()]);
    for (let index = 0; index < scope.length; index++) { const next = [...scope]; next[index] += '-other'; const other = store(backend, 'other', next); await other.hydrated; expect(other.getSnapshot().value).toBeNull(); }
    a.setValue(null); await a.flush(); expect(backend.rows.size).toBe(2); expect([...backend.rows.values()].some(row => (row.value as { text?: string } | null)?.text === 'B')).toBe(true);
  });
  it('copies compatible localStorage records only after transaction acknowledgement and leaves originals intact', async () => {
    const key = editorDraftScopeKey(scope), legacyKey = 'orafo:editor-draft:v1:' + encodeURIComponent(key) + ':old';
    const raw = JSON.stringify({ version: 1, scope: key, writer: 'old', revision: 'one', updatedAt: 1, value: { text: 'legacy input' }, supersedes: [] });
    const storage = { length: 1, key: () => legacyKey, getItem: () => raw }, backend = new MemoryBackend(), ack = deferred<void>(), started = deferred<void>();
    const delayed = { read: backend.read, put: async (row: LargeDraftRecord) => { started.resolve(); await ack.promise; await backend.put(row); } };
    const current = new LargeEditorDraftStore(scope, parse, delayed, storage, 'new'); await started.promise;
    expect(current.getSnapshot()).toMatchObject({ hydrated: false, saved: false }); ack.resolve(); await current.hydrated;
    expect(current.getSnapshot()).toMatchObject({ value: { text: 'legacy input' }, recovered: true, saved: true }); expect(storage.getItem()).toBe(raw); expect(backend.rows.size).toBe(1);
  });
  it('keeps a readable compatibility copy visible if IndexedDB migration fails', async () => {
    const key = editorDraftScopeKey(scope), legacyKey = 'orafo:editor-draft:v1:' + encodeURIComponent(key) + ':old';
    const raw = JSON.stringify({ version: 1, scope: key, writer: 'old', revision: 'one', updatedAt: 1, value: { text: 'legacy input' }, supersedes: [] });
    const backend = new MemoryBackend(); backend.fail = true;
    const current = new LargeEditorDraftStore(scope, parse, backend, { length: 1, key: () => legacyKey, getItem: () => raw }, 'new'); await current.hydrated;
    expect(current.getSnapshot()).toMatchObject({ value: { text: 'legacy input' }, recovered: true, saved: false }); expect(current.getSnapshot().error).toBeTruthy(); expect(backend.rows.size).toBe(0);
  });
  it('reopens the explicitly selected draft after a same-millisecond backup and a backwards clock', async () => {
    const backend = new MemoryBackend(); let now = 100;
    const make = (writer: string) => new LargeEditorDraftStore(scope, parse, backend, null, writer, () => now);
    const a = make('a'), b = make('b'); await Promise.all([a.hydrated, b.hydrated]);
    a.setValue({ text: 'A backed up' }); await a.flush(); b.setValue({ text: 'B selected' }); await b.flush(); await a.refresh(); now = 1;
    expect(await a.restore(a.getSnapshot().alternatives.find(choice => choice.value.text === 'B selected')!.id)).toBe(true); await a.flush();
    const savedRows = [...backend.rows.values()], selected = savedRows.find(row => row.writer === 'a')!, backup = savedRows.find(row => (row.value as { text: string }).text === 'A backed up')!;
    expect(selected.updatedAt).toBeGreaterThan(backup.updatedAt);
    const reopened = make('reopened'); await reopened.hydrated; expect(reopened.getSnapshot().value?.text).toBe('B selected');
  });
  it('timestamps new input after every valid row observed from another window', async () => {
    const backend = new MemoryBackend(), make = (writer: string) => new LargeEditorDraftStore(scope, parse, backend, null, writer, () => 1);
    const a = make('a'), b = make('b'); await Promise.all([a.hydrated, b.hydrated]);
    for (const text of ['A1', 'A2', 'A3']) { a.setValue({ text }); await a.flush(); }
    const observed = [...backend.rows.values()].find(row => row.writer === 'a')!.updatedAt;
    await b.refresh(); b.setValue({ text: 'B latest after observing A3' }); await b.flush();
    expect([...backend.rows.values()].find(row => row.writer === 'b')!.updatedAt).toBeGreaterThan(observed);
    const reopened = make('reopened'); await reopened.hydrated; expect(reopened.getSnapshot().value?.text).toBe('B latest after observing A3');
  });
  it('orders pre-hydration typing after a confirmed record even when the wall clock moved back', async () => {
    const backend = new MemoryBackend(), old = new LargeEditorDraftStore(scope, parse, backend, null, 'old', () => 1000); await old.hydrated; old.setValue({ text: 'old confirmed' }); await old.flush();
    const gate = deferred<LargeDraftRecord[]>(), current = new LargeEditorDraftStore(scope, parse, { read: () => gate.promise, put: backend.put }, null, 'current', () => 1);
    current.setValue({ text: 'typed while loading' }); gate.resolve(await backend.read(editorDraftScopeKey(scope))); await current.hydrated; await current.flush();
    const reopened = store(backend, 'reopened'); await reopened.hydrated; expect(reopened.getSnapshot().value?.text).toBe('typed while loading');
  });
  it('keeps confirmed bytes and reports unsaved input when the clock is invalid or exhausted', async () => {
    const backend = new MemoryBackend(); let now = 100;
    const current = new LargeEditorDraftStore(scope, parse, backend, null, 'writer', () => now); await current.hydrated; current.setValue({ text: 'confirmed' }); await current.flush();
    const confirmed = structuredClone([...backend.rows.values()]);
    for (const invalid of [NaN, Infinity, Number.MAX_SAFE_INTEGER, -1, 1.5]) {
      now = invalid; expect(() => current.setValue({ text: 'RAM only' })).not.toThrow(); await current.flush();
      expect(current.getSnapshot().saved).toBe(false); expect([...backend.rows.values()]).toEqual(confirmed);
    }
    now = 1; current.setValue({ text: 'valid after clock recovers' }); await current.flush();
    const reopened = store(backend, 'reopened'); await reopened.hydrated; expect(reopened.getSnapshot().value?.text).toBe('valid after clock recovers');
  });
});

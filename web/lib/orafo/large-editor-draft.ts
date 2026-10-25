/** Large device-local editor data. IndexedDB commits never authorize a command. */
import { editorDraftScopeKey, type EditorDraftScope, type EditorDraftSnapshot } from './editor-draft';

export type LargeDraftRecord = { key: string; version: 1; scope: string; writer: string; revision: string; updatedAt: number; value: unknown; supersedes: string[] };
export type LargeDraftBackend = { read(scope: string): Promise<LargeDraftRecord[]>; put(row: LargeDraftRecord): Promise<void> };
export type LargeEditorDraftSnapshot<T> = EditorDraftSnapshot<T> & { hydrated: boolean; saving: boolean };
type RecordValue<T> = Omit<LargeDraftRecord, 'value'> & { value: T | null };
type LegacyStorage = Pick<Storage, 'length' | 'key' | 'getItem'>;
const LEGACY = 'orafo:editor-draft:v1:';
const identity = (row: Pick<LargeDraftRecord, 'writer' | 'revision'>) => `${row.writer}:${row.revision}`;
const recordKey = (scope: string, writer: string) => `${scope}\0${writer}`;
const unavailable = '本机大草稿尚未保存，请保留页面或复制内容。';
const saving = '正在保存本机草稿，请稍候再关闭页面。';
function legacyStorage(): LegacyStorage | null { try { return typeof localStorage === 'undefined' ? null : localStorage; } catch { return null; } }

/** Requests are only acknowledged after the enclosing IndexedDB transaction commits. */
export class IndexedDbEditorDraftBackend implements LargeDraftBackend {
  private connection: Promise<IDBDatabase> | null = null;
  constructor(private readonly factory: IDBFactory | null = typeof indexedDB === 'undefined' ? null : indexedDB, private readonly name = 'orafo-large-editor-drafts-v1') {}
  private open() {
    if (!this.connection) this.connection = new Promise<IDBDatabase>((resolve, reject) => {
      if (!this.factory) { reject(new Error('IndexedDB unavailable')); return; }
      const request = this.factory.open(this.name, 1); let settled = false;
      request.onupgradeneeded = () => { const db = request.result; const store = db.createObjectStore('drafts', { keyPath: 'key' }); store.createIndex('scope', 'scope', { unique: false }); };
      request.onerror = () => { settled = true; reject(request.error ?? new Error('IndexedDB open failed')); };
      request.onblocked = () => { settled = true; reject(new Error('IndexedDB upgrade blocked')); };
      request.onsuccess = () => { const db = request.result; if (settled) { db.close(); return; } db.onversionchange = () => { db.close(); this.connection = null; }; resolve(db); };
    }).catch(error => { this.connection = null; throw error; });
    return this.connection;
  }
  async read(scope: string): Promise<LargeDraftRecord[]> {
    const db = await this.open();
    return new Promise((resolve, reject) => {
      const transaction = db.transaction('drafts', 'readonly'), request = transaction.objectStore('drafts').index('scope').getAll(scope);
      let rows: LargeDraftRecord[] = [];
      request.onsuccess = () => { rows = request.result; };
      transaction.oncomplete = () => resolve(rows);
      transaction.onabort = () => reject(transaction.error ?? new Error('IndexedDB read aborted'));
      transaction.onerror = () => { /* The transaction abort is the final failure receipt. */ };
    });
  }
  async put(row: LargeDraftRecord): Promise<void> {
    const db = await this.open();
    return new Promise((resolve, reject) => {
      const transaction = db.transaction('drafts', 'readwrite');
      transaction.objectStore('drafts').put(row);
      transaction.oncomplete = () => resolve();
      transaction.onabort = () => reject(transaction.error ?? new Error('IndexedDB write aborted'));
      transaction.onerror = () => { /* Request success alone is never a save acknowledgement. */ };
    });
  }
}

/** One mutable slot per writer; other windows and migrated legacy slots remain intact. */
export class LargeEditorDraftStore<T> {
  readonly scopeKey: string;
  readonly hydrated: Promise<void>;
  private listeners = new Set<() => void>();
  private commits = new Set<() => void>();
  private rows: RecordValue<T>[] = [];
  private supersedes = new Set<string>();
  private adopted: RecordValue<T> | null = null;
  private own: RecordValue<T> | null = null;
  private pending: RecordValue<T> | null = null;
  private pumpPromise: Promise<void> | null = null;
  private changed = 0;
  private invalidInput = false;
  private readFailed = false;
  private lastUpdatedAt = 0;
  private snapshot: LargeEditorDraftSnapshot<T> = { value: null, saved: false, error: null, recovered: false, alternatives: [], hydrated: false, saving: false };
  constructor(scope: EditorDraftScope, private readonly parse: (value: unknown) => T | null, private readonly backend: LargeDraftBackend = new IndexedDbEditorDraftBackend(), private readonly legacy: LegacyStorage | null = legacyStorage(), private readonly writer: string = crypto.randomUUID(), private readonly now = Date.now) {
    this.scopeKey = editorDraftScopeKey(scope); this.hydrated = this.hydrate();
  }
  getSnapshot = () => this.snapshot;
  subscribe = (fn: () => void) => { this.listeners.add(fn); return () => { this.listeners.delete(fn); }; };
  subscribeCommits = (fn: () => void) => { this.commits.add(fn); return () => { this.commits.delete(fn); }; };
  private publish(patch: Partial<LargeEditorDraftSnapshot<T>>) { this.snapshot = { ...this.snapshot, ...patch }; this.listeners.forEach(fn => fn()); }
  private timestamp() {
    const wall = this.now();
    if (!Number.isSafeInteger(wall) || wall < 0 || wall >= Number.MAX_SAFE_INTEGER) throw new Error('Invalid draft timestamp');
    const next = Math.max(wall, this.lastUpdatedAt + 1);
    if (!Number.isSafeInteger(next) || next >= Number.MAX_SAFE_INTEGER) throw new Error('Draft timestamp exhausted');
    this.lastUpdatedAt = next; return next;
  }
  private parseRow(value: LargeDraftRecord): RecordValue<T> | null {
    if (!value || value.version !== 1 || value.scope !== this.scopeKey || typeof value.writer !== 'string' || value.key !== recordKey(this.scopeKey, value.writer) || typeof value.revision !== 'string' || !Number.isSafeInteger(value.updatedAt) || value.updatedAt < 0 || value.updatedAt >= Number.MAX_SAFE_INTEGER || !Array.isArray(value.supersedes) || !value.supersedes.every(id => typeof id === 'string')) return null;
    const parsed = value.value === null ? null : this.parse(value.value);
    if (value.value !== null && parsed === null) return null;
    this.lastUpdatedAt = Math.max(this.lastUpdatedAt, value.updatedAt);
    return { ...value, value: parsed };
  }
  private legacyRows(): RecordValue<T>[] {
    const result: RecordValue<T>[] = [], prefix = LEGACY + encodeURIComponent(this.scopeKey) + ':';
    try {
      if (!this.legacy) return result;
      for (let index = 0; index < this.legacy.length; index++) {
        const key = this.legacy.key(index); if (!key?.startsWith(prefix)) continue;
        try {
          const row = JSON.parse(this.legacy.getItem(key) ?? 'null');
          if (!row || row.scope !== this.scopeKey || key !== prefix + row.writer || !Array.isArray(row.supersedes)) { this.readFailed = true; continue; }
          const parsed = this.parseRow({ ...row, writer: `legacy:${row.writer}`, key: recordKey(this.scopeKey, `legacy:${row.writer}`), supersedes: row.supersedes.map((id: unknown) => typeof id === 'string' ? `legacy:${id}` : null) });
          if (parsed) result.push(parsed); else this.readFailed = true;
        } catch { this.readFailed = true; }
      }
    } catch { this.readFailed = true; }
    return result;
  }
  private async readRows() {
    const values = await this.backend.read(this.scopeKey), rows: RecordValue<T>[] = [];
    for (const row of values) { const parsed = this.parseRow(row); if (parsed) rows.push(parsed); else this.readFailed = true; }
    for (const row of this.legacyRows()) {
      const previous = rows.find(item => item.writer === row.writer);
      if (!previous || row.updatedAt > previous.updatedAt) {
        // A confirmed IndexedDB copy is made without deleting or modifying localStorage.
        try { await this.backend.put(row); } catch { this.readFailed = true; }
        const index = rows.findIndex(item => item.writer === row.writer); if (index < 0) rows.push(row); else rows[index] = row;
      }
    }
    return rows;
  }
  private available(rows = this.rows) {
    const superseded = new Set([...this.supersedes, ...rows.flatMap(row => row.supersedes)]);
    return rows.filter(row => !superseded.has(identity(row))).sort((a, b) => b.updatedAt - a.updatedAt || b.revision.localeCompare(a.revision));
  }
  private alternatives() {
    const seen = new Set([JSON.stringify(this.snapshot.value)]);
    return this.available().filter(row => row.value !== null && !seen.has(JSON.stringify(row.value)) && !!seen.add(JSON.stringify(row.value))).map(row => ({ id: identity(row), value: row.value!, updatedAt: row.updatedAt }));
  }
  private async hydrate() {
    const epoch = this.changed;
    try {
      this.rows = await this.readRows();
      this.rows.forEach(row => row.supersedes.forEach(id => this.supersedes.add(id)));
      if (epoch === this.changed && !this.own) {
        this.adopted = this.available()[0] ?? null;
        this.publish({ value: this.adopted?.value ?? null, saved: !this.readFailed, error: this.readFailed ? '部分本机草稿无法核对，原副本仍保留。' : null, recovered: this.adopted?.value != null });
      }
    } catch {
      // Preserve a readable legacy copy if IndexedDB is blocked or unavailable.
      const legacy = this.legacyRows(); this.rows = legacy;
      if (epoch === this.changed && !this.own) { this.adopted = this.available()[0] ?? null; this.publish({ value: this.adopted?.value ?? null, saved: false, error: '本机大草稿暂时无法读取或迁存，原兼容副本仍保留，请保留页面。', recovered: this.adopted?.value != null }); }
    } finally { this.publish({ hydrated: true, alternatives: this.alternatives() }); }
  }
  refresh = async () => {
    await this.hydrated;
    try { this.rows = await this.readRows(); this.publish({ alternatives: this.alternatives() }); }
    catch { this.publish({ error: this.snapshot.saved ? '其他窗口草稿暂时无法读取，当前已保存内容仍保留。' : unavailable }); }
  };
  setValue = (value: T | null) => {
    this.changed++;
    const parsed = value === null ? null : this.parse(value);
    if (value !== null && parsed === null) {
      // An oversized or incomplete UI value remains owned by the component.
      // An older in-flight transaction cannot acknowledge this newer input.
      this.invalidInput = true; this.own = null; this.pending = null;
      this.publish({ saved: false, saving: false, error: '这份输入暂未保存到本机，当前内容仍在页面，请保留页面或复制内容。' });
      return;
    }
    this.invalidInput = false;
    if (this.adopted && this.adopted.writer !== this.writer) this.supersedes.add(identity(this.adopted));
    let updatedAt: number;
    try { updatedAt = this.timestamp(); } catch { this.invalidInput = true; this.own = null; this.pending = null; this.publish({ saved: false, saving: false, error: unavailable }); return; }
    const row: RecordValue<T> = { key: recordKey(this.scopeKey, this.writer), version: 1, scope: this.scopeKey, writer: this.writer, revision: crypto.randomUUID(), updatedAt, value: structuredClone(parsed), supersedes: [...this.supersedes] };
    this.own = row; this.adopted = row; this.pending = row;
    this.publish({ value: row.value, saved: false, error: saving, saving: true, recovered: false });
    this.pump();
  };
  private pump() {
    if (this.pumpPromise) return;
    this.pumpPromise = (async () => {
      await this.hydrated;
      while (this.pending) {
        const row = this.pending; this.pending = null;
        try {
          // Hydration may reveal a newer timestamp after this input was queued.
          row.updatedAt = this.timestamp();
          await this.backend.put(row);
          this.rows = [...this.rows.filter(item => item.writer !== row.writer), row];
          if (this.own?.revision === row.revision) this.publish({ saved: true, error: null, saving: false });
          this.commits.forEach(fn => fn());
        } catch {
          if (this.own?.revision === row.revision) this.publish({ saved: false, error: unavailable, saving: false });
        }
        this.publish({ alternatives: this.alternatives() });
      }
    })().finally(() => { this.pumpPromise = null; });
  }
  flush = async () => {
    await this.hydrated;
    if (!this.snapshot.saved && this.own && !this.pending && !this.pumpPromise) { this.pending = this.own; this.publish({ saving: true, error: saving }); this.pump(); }
    if (this.pumpPromise) await this.pumpPromise;
  };
  restore = async (id: string): Promise<boolean> => {
    if (this.invalidInput) { this.publish({ saved: false, error: '当前输入尚未保存，暂不替换窗口草稿。请先复制内容、修正输入或明确放弃。' }); return false; }
    const epoch = this.changed; await this.hydrated;
    let rows: RecordValue<T>[];
    try { rows = await this.readRows(); } catch { this.publish({ error: '窗口草稿暂时无法读取，当前输入已保留。' }); return false; }
    if (epoch !== this.changed) return false;
    const selected = this.available(rows).find(row => identity(row) === id && row.value !== null); if (!selected) { this.rows = rows; this.publish({ alternatives: this.alternatives() }); return false; }
    if (this.snapshot.value !== null && JSON.stringify(this.snapshot.value) !== JSON.stringify(selected.value)) {
      try { const writer = crypto.randomUUID(), backup: RecordValue<T> = { key: recordKey(this.scopeKey, writer), version: 1, scope: this.scopeKey, writer, revision: crypto.randomUUID(), updatedAt: this.timestamp(), value: structuredClone(this.snapshot.value), supersedes: [] }; await this.backend.put(backup); rows.push(backup); }
      catch { this.publish({ saved: false, error: '当前草稿未能另存，已保留当前输入。' }); return false; }
      if (epoch !== this.changed) return false;
    }
    this.rows = rows; this.adopted = selected; this.setValue(selected.value); return true;
  };
  isStorageEvent = (key: string | null) => key === null || key.startsWith(LEGACY + encodeURIComponent(this.scopeKey) + ':');
}

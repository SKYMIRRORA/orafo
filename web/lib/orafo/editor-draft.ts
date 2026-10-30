/** Device-local, unsaved editor data. These records never authorize a command. */
export type EditorDraftScope = readonly string[];
export type EditorDraftChoice<T> = { id: string; value: T; updatedAt: number };
export type EditorDraftSnapshot<T> = { value: T | null; saved: boolean; error: string | null; recovered: boolean; alternatives: EditorDraftChoice<T>[] };
type DraftStorage = Pick<Storage, 'getItem' | 'setItem' | 'key' | 'length'>;
type RecordValue<T> = { version: 1; scope: string; writer: string; revision: string; updatedAt: number; value: T | null; supersedes: string[] };
const ROOT = 'orafo:editor-draft:v1:';
const LIMIT = 1_500_000;
const validTimestamp = (value: unknown): value is number => typeof value === 'number' && Number.isSafeInteger(value) && value >= 0 && value < Number.MAX_SAFE_INTEGER;
const identity = (row: { writer: string; revision: string }) => `${row.writer}:${row.revision}`;
function browserStorage(): DraftStorage | null { try { return typeof localStorage === 'undefined' ? null : localStorage; } catch { return null; } }
export function editorDraftScopeKey(scope: EditorDraftScope) {
  if (!scope.length || scope.some(part => typeof part !== 'string' || !part)) throw new Error('Draft scope requires verified identities');
  return JSON.stringify(scope);
}

/** Separate writer slots keep simultaneous windows' edits intact. No automatic eviction. */
export class LocalEditorDraftStore<T> {
  private readonly scopeKey: string;
  private readonly prefix: string;
  private readonly key: string;
  private listeners = new Set<() => void>();
  private supersedes = new Set<string>();
  private adopted: RecordValue<T> | null = null;
  private own: RecordValue<T> | null = null;
  private snapshot: EditorDraftSnapshot<T>;
  private readFailed = false;
  private invalidInput = false;
  private lastUpdatedAt = 0;
  constructor(scope: EditorDraftScope, private readonly parse: (value: unknown) => T | null, private readonly storage: DraftStorage | null = browserStorage(), private readonly writer: string = crypto.randomUUID(), private readonly now = Date.now) {
    this.scopeKey = editorDraftScopeKey(scope); this.prefix = ROOT + encodeURIComponent(this.scopeKey) + ':'; this.key = this.prefix + writer;
    const rows = this.records();
    this.lastUpdatedAt = rows.reduce((latest, row) => Math.max(latest, row.updatedAt), 0);
    const available = rows.filter(row => !this.supersedes.has(identity(row))).sort((a, b) => b.updatedAt - a.updatedAt || b.revision.localeCompare(a.revision));
    this.adopted = available[0] ?? null;
    this.snapshot = { value: this.adopted?.value ?? null, saved: !!storage && !this.readFailed, error: storage && !this.readFailed ? null : '本机草稿暂时无法读取，请保留当前页面。', recovered: this.adopted?.value != null, alternatives: [] };
    this.snapshot.alternatives = this.choices(rows);
  }
  getSnapshot = () => this.snapshot;
  private timestamp() {
    // Observe existing windows again before a sequential same-millisecond write.
    this.records();
    let clock = 0;
    try { const value = this.now(); if (validTimestamp(value)) clock = value; } catch { /* A failed wall clock must not discard the current RAM draft. */ }
    const next = Math.max(clock, this.lastUpdatedAt + 1);
    if (!validTimestamp(next)) throw new Error('Draft timestamp cannot advance safely');
    this.lastUpdatedAt = next;
    return next;
  }
  subscribe = (fn: () => void) => { this.listeners.add(fn); return () => { this.listeners.delete(fn); }; };
  private publish(patch: Partial<EditorDraftSnapshot<T>>) { this.snapshot = { ...this.snapshot, ...patch }; this.listeners.forEach(fn => fn()); }
  private records(): RecordValue<T>[] {
    const rows: RecordValue<T>[] = [];
    try {
      if (!this.storage) return rows;
      for (let index = 0; index < this.storage.length; index++) {
        const key = this.storage.key(index); if (!key?.startsWith(this.prefix)) continue;
        const raw = this.storage.getItem(key); if (!raw || raw.length > LIMIT) { this.readFailed = true; continue; }
        try {
          const row = JSON.parse(raw);
          if (row?.version !== 1 || row.scope !== this.scopeKey || typeof row.writer !== 'string' || key !== this.prefix + row.writer || typeof row.revision !== 'string' || !validTimestamp(row.updatedAt) || !Array.isArray(row.supersedes) || !row.supersedes.every((id: unknown) => typeof id === 'string')) { this.readFailed = true; continue; }
          const value = row.value === null ? null : this.parse(row.value); if (row.value !== null && value === null) { this.readFailed = true; continue; }
          rows.push({ ...row, value }); this.lastUpdatedAt = Math.max(this.lastUpdatedAt, row.updatedAt); row.supersedes.forEach((id: string) => this.supersedes.add(id));
        } catch { this.readFailed = true; /* Preserve damaged/unknown records; never reset another draft. */ }
      }
    } catch { this.readFailed = true; }
    return rows;
  }
  private choices(rows: RecordValue<T>[]) {
    const seen = new Set([JSON.stringify(this.snapshot?.value ?? this.adopted?.value ?? null)]);
    return rows.filter(row => row.value !== null && !this.supersedes.has(identity(row)) && !seen.has(JSON.stringify(row.value)) && !!seen.add(JSON.stringify(row.value))).map(row => ({ id: identity(row), value: row.value!, updatedAt: row.updatedAt }));
  }
  refresh = () => { const rows = this.records(); this.publish({ alternatives: this.choices(rows) }); };
  /** Preserve a separate editing frame before its live slot is reused. */
  checkpoint = () => {
    if (this.snapshot.value === null) return true;
    if (this.invalidInput) return false;
    const writer = crypto.randomUUID(), row: RecordValue<T> = { version: 1, scope: this.scopeKey, writer, revision: crypto.randomUUID(), updatedAt: this.lastUpdatedAt, value: structuredClone(this.snapshot.value), supersedes: [] };
    try { row.updatedAt = this.timestamp(); const raw = JSON.stringify(row), key = this.prefix + writer; if (!this.storage || raw.length > LIMIT) throw new Error('unavailable'); this.storage.setItem(key, raw); if (this.storage.getItem(key) !== raw) throw new Error('unconfirmed'); this.refresh(); return true; }
    catch { this.publish({ saved: false, error: '当前草稿未能另存，原页面内容仍保留，请先复制当前输入。' }); return false; }
  };
  setValue = (value: T | null) => {
    let parsed: T | null = null;
    try { parsed = value === null ? null : this.parse(value); } catch { /* Invalid input stays readable in the current editor. */ }
    if (value !== null && parsed === null) { this.invalidInput = true; this.publish({ value: structuredClone(value), saved: false, error: '草稿内容暂时无法保存，原副本仍保留；请保留页面或复制当前内容。', recovered: false }); return; }
    this.invalidInput = false;
    if (this.adopted && this.adopted.writer !== this.writer) this.supersedes.add(identity(this.adopted));
    const row: RecordValue<T> = { version: 1, scope: this.scopeKey, writer: this.writer, revision: crypto.randomUUID(), updatedAt: this.lastUpdatedAt, value: structuredClone(parsed), supersedes: [...this.supersedes] };
    this.own = row; this.adopted = row;
    try {
      row.updatedAt = this.timestamp(); const raw = JSON.stringify(row); if (!this.storage || raw.length > LIMIT) throw new Error('unavailable');
      this.storage.setItem(this.key, raw);
      if (this.storage.getItem(this.key) !== raw) throw new Error('unconfirmed');
      this.publish({ value: row.value, saved: true, error: null, recovered: false });
    } catch { this.publish({ value: row.value, saved: false, error: '本机草稿尚未保存，请保留页面或复制内容。', recovered: false }); }
    this.refresh();
  };
  restore = (id: string) => {
    if (this.invalidInput) { this.publish({ saved: false, error: '请先复制或修正当前未保存内容，再恢复其他窗口草稿。' }); return; }
    const row = this.records().find(row => identity(row) === id && !this.supersedes.has(id)); if (!row) { this.refresh(); return; }
    if (this.own?.value !== null && this.own && JSON.stringify(this.own.value) !== JSON.stringify(row.value)) {
      const backup = { ...this.own, writer: crypto.randomUUID(), revision: crypto.randomUUID(), updatedAt: this.lastUpdatedAt, supersedes: [] };
      try { backup.updatedAt = this.timestamp(); if (!this.storage) throw new Error('unavailable'); const key = this.prefix + backup.writer, raw = JSON.stringify(backup); this.storage.setItem(key, raw); if (this.storage.getItem(key) !== raw) throw new Error('unconfirmed'); }
      catch { this.publish({ saved: false, error: '当前草稿未能另存，已保留当前输入。' }); return; }
    }
    this.adopted = row; this.setValue(row.value);
  };
  flush = () => { if (!this.invalidInput && !this.snapshot.saved && this.own) this.setValue(this.own.value); };
  isStorageEvent = (key: string | null) => key === null || key.startsWith(this.prefix);
}


/** True when a saved draft carries user-authored body text callers can resume. Empty placeholders stay quiet. */
export function editorDraftHasBody(value: unknown): boolean {
  if (value == null) return false;
  if (typeof value === 'string') return value.trim().length > 0;
  if (typeof value !== 'object' || Array.isArray(value)) return true;
  const row = value as Record<string, unknown>;
  for (const key of ['instruction', 'text', 'body', 'document', 'prompt', 'content'] as const) {
    if (!(key in row)) continue;
    const field = row[key];
    if (typeof field === 'string') return field.trim().length > 0;
    if (field == null) return false;
  }
  if ('goal' in row && typeof row.goal === 'string') {
    if (row.goal.trim()) return true;
    const steps = row.steps;
    if (!Array.isArray(steps)) return false;
    return steps.some(step => !!step && typeof step === 'object' && typeof (step as { goal?: unknown }).goal === 'string' && !!(step as { goal: string }).goal.trim());
  }
  return true;
}

export function draftObject(value: unknown): value is Record<string, unknown> { return !!value && typeof value === 'object' && !Array.isArray(value); }
export function draftString(value: unknown, max = 200_000): value is string { return typeof value === 'string' && value.length <= max; }
export function draftFingerprint(text: string) { let hash = 2166136261; for (let i = 0; i < text.length; i++) hash = Math.imul(hash ^ text.charCodeAt(i), 16777619); return `${text.length}:${hash >>> 0}`; }

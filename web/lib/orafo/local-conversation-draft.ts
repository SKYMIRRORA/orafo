/** Unsent text is a device-local draft, never a server message or an execution receipt. */
import { TEXT_ONLY_DRAFT, type ConversationDraftManifest } from './conversation-draft-source';
export type ConversationDraftScope = { namespace: string; projectId?: string; branchId?: string; targetId?: string; threadId: string; surface: 'personal' | 'canvas' | 'script' | 'poster' };
export type LocalDraftChoice = { id: string; text: string; updatedAt: number };
export type LocalDraftSnapshot = { text: string; saved: boolean; error: string | null; alternatives: LocalDraftChoice[]; sourceChanged?: boolean; textOnly?: boolean };
type DraftStorage = Pick<Storage, 'getItem' | 'setItem' | 'key' | 'length'>;
export type LocalDraftSubmission = { readonly scope: ConversationDraftScope; readonly writerId: string; readonly revision: string; readonly text: string; readonly manifest: ConversationDraftManifest };
type DraftSource = { scope: ConversationDraftScope; recordId: string; copyRevision: string };
type DraftRecord = { version: 1; scope: string; deviceId: string; writerId: string; revision: string; text: string; updatedAt: number; consumed: string[]; source?: DraftSource; submission?: boolean; manifest?: ConversationDraftManifest };
const ROOT = 'orafo:conversation-draft:v1:';
const token = () => crypto.randomUUID();
let documentWriter: string | undefined;
function browserStorage(): DraftStorage | null { try { return typeof localStorage === 'undefined' ? null : localStorage; } catch { return null; } }
function device(storage: DraftStorage | null) { try { const key = `${ROOT}device`; const old = storage?.getItem(key); if (old) return old; const next = token(); storage?.setItem(key, next); return next; } catch { return 'unavailable-device'; } }
export function conversationDraftScopeKey(scope: ConversationDraftScope) { return JSON.stringify([scope.namespace, scope.projectId ?? '', scope.branchId ?? '', scope.targetId ?? '', scope.threadId, scope.surface]); }
const identity = (row: DraftRecord) => `${row.writerId}:${row.revision}`;

/** Each page writes its own slot, so concurrent windows cannot overwrite one another's unsent text. */
export class LocalConversationDraftStore {
  private snapshot: LocalDraftSnapshot = { text: '', saved: true, error: null, alternatives: [] };
  private listeners = new Set<() => void>();
  private consumed = new Set<string>();
  private adopted: DraftRecord | null = null;
  private lastRecord: DraftRecord | null = null;
  private readFailed = false;
  private writePending = false;
  private source: DraftSource | undefined;
  private recordManifest: ConversationDraftManifest | undefined;
  private readonly scopeKey: string;
  private readonly prefix: string;
  private readonly key: string;
  private readonly deviceId: string;
  constructor(readonly scope: ConversationDraftScope, private readonly storage: DraftStorage | null = browserStorage(), private readonly writerId = documentWriter ??= token(), private readonly now = Date.now, private readonly currentManifest: ConversationDraftManifest = TEXT_ONLY_DRAFT) {
    this.scopeKey = conversationDraftScopeKey(scope); this.deviceId = device(storage);
    this.prefix = `${ROOT}${encodeURIComponent(this.scopeKey)}:${this.deviceId}:`; this.key = this.prefix + writerId;
    const rows = this.records();
    rows.forEach(row => row.consumed.forEach(ref => this.consumed.add(ref)));
    const available = rows.filter(row => row.text && !this.consumed.has(identity(row))).sort((a, b) => Number(!!a.submission) - Number(!!b.submission) || b.updatedAt - a.updatedAt || a.writerId.localeCompare(b.writerId));
    const own = available.find(row => row.writerId === writerId), selected = own ?? available[0];
    this.lastRecord = rows.find(row => row.writerId === writerId) ?? null;
    this.adopted = selected ?? null;
    this.source = selected?.source;
    this.recordManifest = selected ? selected.manifest : structuredClone(currentManifest);
    this.snapshot = { text: selected?.text ?? '', saved: !!storage && !this.readFailed, error: storage && !this.readFailed ? null : '草稿目前只在页面内，本机保存尚未核实。', alternatives: this.choices(available, selected?.text ?? ''), ...this.sourceState(selected?.text ?? '') };
  }
  getSnapshot = () => this.snapshot;
  getManifest = (): ConversationDraftManifest | undefined => this.recordManifest ? structuredClone(this.recordManifest) : undefined;
  /** A server copy has no local attachment authority until its sources are checked. */
  importRemote = (text: string, manifest?: ConversationDraftManifest): boolean => {
    if (this.snapshot.text && this.snapshot.text !== text) {
      const backup: DraftRecord = { version: 1, scope: this.scopeKey, deviceId: this.deviceId, writerId: token(), revision: token(), text: this.snapshot.text, updatedAt: this.now(), consumed: [], ...(this.recordManifest ? { manifest: structuredClone(this.recordManifest) } : {}) };
      try { if (!this.storage) throw new Error('unavailable'); const key = this.prefix + backup.writerId, value = JSON.stringify(backup); this.storage.setItem(key, value); if(this.storage.getItem(key)!==value)throw new Error('readback'); }
      catch { this.publish({saved:false,error:'当前草稿未能另存，暂不替换服务器草稿。'}); return false; }
    }
    const consumed = new Set(this.consumed);
    if (this.adopted && this.adopted.writerId !== this.writerId) consumed.add(identity(this.adopted));
    const row: DraftRecord = { version: 1, scope: this.scopeKey, deviceId: this.deviceId, writerId: this.writerId, revision: token(), text, updatedAt: this.now(), consumed: [...consumed], ...(manifest ? {manifest:structuredClone(manifest)} : {}) };
    try { if (!this.storage) throw new Error('unavailable'); const value=JSON.stringify(row); this.storage.setItem(this.key,value); if(this.storage.getItem(this.key)!==value)throw new Error('readback'); }
    catch { this.publish({saved:false,error:'服务器草稿未能保存到本机，当前输入仍保留。'}); return false; }
    this.consumed=consumed; this.lastRecord=row; this.adopted=row; this.source=undefined; this.recordManifest=manifest?structuredClone(manifest):undefined; this.writePending=false;
    this.publish({text,saved:true,error:null,...this.sourceState(text)}); this.refreshAlternatives(); return true;
  };
  subscribe = (fn: () => void) => { this.listeners.add(fn); return () => this.listeners.delete(fn); };
  private publish(patch: Partial<LocalDraftSnapshot>) { this.snapshot = { ...this.snapshot, ...patch }; this.listeners.forEach(fn => fn()); }
  private sourceState(text: string) { return { sourceChanged: !!text && JSON.stringify(this.recordManifest) !== JSON.stringify(this.currentManifest), textOnly: this.currentManifest.kind === 'text-only' }; }
  private records(): DraftRecord[] {
    const result: DraftRecord[] = [];
    try {
      if (!this.storage) return result;
      for (let i = 0; i < this.storage.length; i++) {
        const key = this.storage.key(i); if (!key?.startsWith(this.prefix)) continue;
        let raw: string | null; try { raw = this.storage.getItem(key); } catch { this.readFailed = true; continue; }
        try { const row = JSON.parse(raw ?? 'null') as DraftRecord; if (row?.version === 1 && row.scope === this.scopeKey && row.deviceId === this.deviceId && typeof row.writerId === 'string' && typeof row.revision === 'string' && typeof row.text === 'string' && typeof row.updatedAt === 'number' && Array.isArray(row.consumed) && row.consumed.every(x => typeof x === 'string')) result.push(row); } catch { /* A damaged record does not replace another valid draft. */ }
      }
    } catch { this.readFailed = true; }
    return result;
  }
  private choices(rows: DraftRecord[], text: string) {
    const seen = new Set([text]); return rows.filter(row => row.text && !this.consumed.has(identity(row)) && !seen.has(row.text) && !!seen.add(row.text)).map(row => ({ id: identity(row), text: row.text, updatedAt: row.updatedAt }));
  }
  refreshAlternatives = () => { const rows = this.records(); rows.forEach(row => row.consumed.forEach(ref => this.consumed.add(ref))); this.publish({ alternatives: this.choices(rows, this.snapshot.text) }); };
  setText = (text: string) => {
    this.writePending = true;
    if (this.adopted && this.adopted.writerId !== this.writerId) this.consumed.add(identity(this.adopted));
    const revision = token();
    if (this.source && !this.source.copyRevision) this.source = { ...this.source, copyRevision: revision };
    const row: DraftRecord = { version: 1, scope: this.scopeKey, deviceId: this.deviceId, writerId: this.writerId, revision, text, updatedAt: this.now(), consumed: [...this.consumed], ...(this.source ? { source: this.source } : {}), ...(this.recordManifest ? { manifest: structuredClone(this.recordManifest) } : {}) };
    this.lastRecord = row; this.adopted = row;
    try { if (!this.storage) throw new Error('unavailable'); this.storage.setItem(this.key, JSON.stringify(row)); this.writePending = false; this.publish({ text, saved: true, error: null, ...this.sourceState(text) }); }
    catch { this.publish({ text, saved: false, error: '草稿尚未保存到本机，请保留当前页面或复制输入。' }); }
    this.refreshAlternatives();
  };
  restore = (id: string) => {
    const rows = this.records(), selected = rows.find(row => identity(row) === id && !this.consumed.has(id));
    if (!selected) { this.refreshAlternatives(); return; }
    // Switching between conflicting drafts preserves the current one as a distinct slot.
    if (this.lastRecord?.text && this.lastRecord.text !== selected.text) {
      const backup = { ...this.lastRecord, writerId: token(), revision: token(), consumed: [] };
      try { if (!this.storage) throw new Error('unavailable'); this.storage.setItem(this.prefix + backup.writerId, JSON.stringify(backup)); }
      catch { this.publish({ saved: false, error: '当前草稿未能另存，暂不替换输入。' }); return; }
    }
    this.adopted = selected; this.source = selected.source; this.recordManifest = selected.manifest; this.setText(selected.text);
  };
  confirmSources = () => { this.recordManifest = structuredClone(this.currentManifest); this.setText(this.snapshot.text); };
  flush = () => { if (this.writePending) this.setText(this.snapshot.text); };
  /** Capture the submitted revision before any await, preserving it separately
   * while the user continues editing the ordinary draft slot. */
  captureSubmission = (submittedText: string): LocalDraftSubmission => {
    this.flush();
    if (!this.snapshot.saved) throw new Error('发送前的本机草稿尚未保存，请保留当前输入后再试。');
    if (this.snapshot.sourceChanged) throw new Error('草稿的原引用已变化或缺失，请先核对当前来源再明确发送。');
    const current = this.adopted && this.snapshot.text.trim() === submittedText.trim() ? this.adopted : null;
    const writerId = token(), revision = token();
    const receipt = Object.freeze({ scope: Object.freeze({ ...this.scope }), writerId: current?.writerId ?? writerId, revision: current?.revision ?? revision, text: current?.text ?? submittedText, manifest: structuredClone(this.recordManifest ?? this.currentManifest) });
    const row: DraftRecord = { version: 1, scope: this.scopeKey, deviceId: this.deviceId, writerId, revision, text: receipt.text, updatedAt: this.now(), consumed: [], submission: true, manifest: structuredClone(this.recordManifest ?? this.currentManifest),
      ...(current ? { source: { scope: { ...this.scope }, recordId: identity(current), copyRevision: revision } } : {}) };
    try { if (!this.storage) throw new Error('unavailable'); this.storage.setItem(this.prefix + writerId, JSON.stringify(row)); }
    catch { this.writePending = true; this.publish({ saved: false, error: '发送前的草稿副本尚未保存，原输入已保留。' }); throw new Error('发送前的草稿副本尚未保存。'); }
    this.refreshAlternatives(); return receipt;
  };
  assertSubmissionSources = (receipt: LocalDraftSubmission) => {
    const sameTarget = this.scope.namespace === receipt.scope.namespace && this.scope.projectId === receipt.scope.projectId && this.scope.branchId === receipt.scope.branchId && this.scope.targetId === receipt.scope.targetId && this.scope.surface === receipt.scope.surface;
    if (!sameTarget || JSON.stringify(receipt.manifest) !== JSON.stringify(this.currentManifest)) throw new Error('准备期间草稿引用已变化，请核对当前来源后重新发送。');
  };
  /** Called synchronously before a new thread pointer becomes visible or durable. */
  copyToThread = (threadId: string) => {
    if (threadId === this.scope.threadId) return;
    this.flush();
    if (!this.snapshot.saved) throw new Error('首条请求的本机草稿尚未保存，请保留当前输入后再试。');
    if (this.snapshot.sourceChanged) throw new Error('草稿来源已变化，请先核对当前素材。');
    const rows = this.records(); const consumed = new Set(rows.flatMap(row => row.consumed));
    const submissions = rows.filter(row => row.submission && row.text && !consumed.has(identity(row)));
    if (!this.snapshot.text && !submissions.length) return;
    const destination = new LocalConversationDraftStore({ ...this.scope, threadId }, this.storage, this.writerId, this.now, this.currentManifest);
    if (destination.getSnapshot().text && destination.getSnapshot().text !== this.snapshot.text) throw new Error('新话题已有另一份草稿，请先核对原输入。');
    if (this.snapshot.text && this.adopted) {
      destination.source = { scope: { ...this.scope }, recordId: identity(this.adopted), copyRevision: '' };
      destination.recordManifest = this.recordManifest;
      destination.setText(this.snapshot.text);
      if (!destination.getSnapshot().saved) throw new Error('首条请求未能在新话题保存本机副本，原输入已保留。');
    }
    for (const submitted of submissions) {
      const writerId = token(), revision = token();
      const row: DraftRecord = { ...submitted, scope: destination.scopeKey, writerId, revision, consumed: [], source: { scope: submitted.source?.scope ?? { ...this.scope }, recordId: submitted.source?.recordId ?? identity(submitted), copyRevision: revision } };
      try { if (!this.storage) throw new Error('unavailable'); this.storage.setItem(destination.prefix + writerId, JSON.stringify(row)); }
      catch { throw new Error('首条请求未能在新话题保存本机副本，原输入已保留。'); }
    }
  };
  private consume(scopeKey: string, references: string[]) {
    if (!this.storage) throw new Error('unavailable');
    const consumed = new Set(references), prefix = `${ROOT}${encodeURIComponent(scopeKey)}:${this.deviceId}:`;
    for (let i = 0; i < this.storage.length; i++) {
      const key = this.storage.key(i); if (!key?.startsWith(prefix)) continue;
      const raw = this.storage.getItem(key); let row: DraftRecord | null; try { row = JSON.parse(raw ?? 'null') as DraftRecord; } catch { continue; }
      if (row?.source && row.scope === scopeKey && conversationDraftScopeKey(row.source.scope) === scopeKey && consumed.has(row.source.recordId) && row.revision === row.source.copyRevision) consumed.add(identity(row));
    }
    const writerId = token(), row: DraftRecord = { version: 1, scope: scopeKey, deviceId: this.deviceId, writerId, revision: token(), text: '', updatedAt: this.now(), consumed: [...consumed] };
    this.storage.setItem(`${ROOT}${encodeURIComponent(scopeKey)}:${this.deviceId}:${writerId}`, JSON.stringify(row));
  }
  /** ACKs consume exact revisions, including unchanged first-thread copies. */
  clearAccepted = (receipt: LocalDraftSubmission) => {
    const scopeKey = conversationDraftScopeKey(receipt.scope), ref = `${receipt.writerId}:${receipt.revision}`;
    const matches = this.records().filter(row => this.scopeKey === scopeKey && identity(row) === ref || row.source && conversationDraftScopeKey(row.source.scope) === scopeKey && row.source.recordId === ref && row.revision === row.source.copyRevision);
    if (!matches.length) return;
    const references = matches.map(identity);
    try {
      for (const row of matches) if (row.source) this.consume(conversationDraftScopeKey(row.source.scope), [row.source.recordId]);
      this.consume(this.scopeKey, references);
    } catch { this.publish({ saved: false, error: '请求已接收，旧草稿副本尚未清理，本机内容仍保留。' }); return; }
    references.forEach(value => this.consumed.add(value));
    if (this.adopted && references.includes(identity(this.adopted))) { this.adopted = null; this.lastRecord = null; this.source = undefined; this.recordManifest = structuredClone(this.currentManifest); this.publish({ text: '', saved: true, error: null, ...this.sourceState('') }); }
    this.refreshAlternatives();
  };
  isStorageEvent = (key: string | null) => key === null || key.startsWith(this.prefix);
}

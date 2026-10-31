import { api, OrafoApiError, type Http } from '../http';
import { browserProtectedStorage, readProtected, writeProtected, ProtectedStorageError, type ProtectedStorage } from './protected-storage';
import { cacheScopeKey, compareCacheRevision, requireCacheId, requireCacheRevision, type CacheScope } from './scope';
import { getSessionScope, onSessionScope } from '../session-scope';
import { shownError } from '../shown-error';

export type InputDraftTarget = { kind: 'personal' | 'node'; projectId?: string; branchId?: string; targetObjectId?: string; threadId?: string };
export type DraftSourceRef = { kind: string; id: string; revision?: string };
export type DraftProvenance = { classification: InputDraft['classification']; sourceRefs: DraftSourceRef[] };
export type InputDraft = { id: string; authorityId: string; dataEpoch: string; workspaceId: string; actorId: string; revision: string; scope: InputDraftTarget; text: string; classification: 'user_input' | 'mixed' | 'unknown'; sourceRefs: DraftSourceRef[]; deviceId: string; updatedAt: string };
export type InputDraftStatus = 'loading' | 'local' | 'syncing' | 'saved' | 'conflict' | 'uncertain' | 'error' | 'restricted' | 'disabled';
export type InputDraftSnapshot = { text: string; revision: string; status: InputDraftStatus; error: string | null; conflict: InputDraft | null; draft: InputDraft | null; dirty: boolean; storageReady: boolean; canSubmit: boolean };
type WriteBody = { authorityId: string; dataEpoch: string; requestId: string; expectedRevision: string; deviceId: string; scope: InputDraftTarget; text: string; classification: InputDraft['classification']; sourceRefs: DraftSourceRef[] };
type PendingSave = { body: WriteBody; editSeq: number };
type LocalDraft = { schemaVersion: 1; scopeKey: string; targetKey: string; text: string; revision: string; baseText: string; classification: InputDraft['classification']; sourceRefs: DraftSourceRef[]; dirty: boolean; editSeq: number; pending: PendingSave | null };
type Options = { http?: Pick<Http, 'request'>; storage?: ProtectedStorage | null; deviceId?: string; debounceMs?: number; pollMs?: number; uuid?: () => string };
const ROOT = '/cache/drafts';
const EMPTY: InputDraftSnapshot = { text: '', revision: '0', status: 'disabled', error: null, conflict: null, draft: null, dirty: false, storageReady: false, canSubmit: false };
export const disabledInputDraftSnapshot = EMPTY;

export function normalizeInputDraftTarget(target: InputDraftTarget): InputDraftTarget {
  if (target.kind !== 'personal' && target.kind !== 'node') throw new Error('草稿入口无法核对。');
  const value: InputDraftTarget = { kind: target.kind };
  for (const key of ['projectId', 'branchId', 'targetObjectId', 'threadId'] as const) if (target[key]) value[key] = requireCacheId(target[key]);
  if (!!value.projectId !== !!value.branchId || value.targetObjectId && !value.projectId || target.kind === 'node' && (!value.projectId || !value.branchId || !value.targetObjectId)) throw new Error('草稿的工程、方案或节点不完整。');
  return value;
}
export function inputDraftTargetKey(target: InputDraftTarget): string { return JSON.stringify(normalizeInputDraftTarget(target)); }
export function inputDraftStatusLabel(status: InputDraftStatus): string {
  return { loading: '正在读取草稿', local: '本机已保存', syncing: '正在保存草稿', saved: '草稿已保存到服务器', conflict: '草稿在别处更新，请核对两份内容', uncertain: '草稿保存结果待核对', error: '草稿暂未保存', restricted: '当前草稿读取受限', disabled: '' }[status];
}
function isDenied(error: unknown) { return error instanceof OrafoApiError && (error.status === 401 || error.status === 403 || error.code === 'cache_authority_changed'); }
function provenanceKey(value: DraftProvenance) { return JSON.stringify([value.classification, value.sourceRefs.map(ref => [ref.kind, ref.id, ref.revision ?? ''])]); }
function parseDraft(value: unknown, scope: CacheScope, target: InputDraftTarget): InputDraft {
  if (!value || typeof value !== 'object') throw new Error('草稿回执无法识别，已保留原保存身份。');
  const row = value as InputDraft;
  if (row.authorityId !== scope.authorityId || row.dataEpoch !== scope.dataEpoch || row.workspaceId !== scope.workspaceId || row.actorId !== scope.actorId || inputDraftTargetKey(row.scope) !== inputDraftTargetKey(target) || typeof row.text !== 'string' || !['user_input', 'mixed', 'unknown'].includes(row.classification) || !Array.isArray(row.sourceRefs) || typeof row.updatedAt !== 'string' || !Number.isFinite(Date.parse(row.updatedAt))) throw new Error('返回的草稿不属于当前来源或账号。');
  requireCacheId(row.id); requireCacheId(row.deviceId); requireCacheRevision(row.revision);
  if (row.revision === '0') throw new Error('草稿回执缺少已保存修订。');
  return row;
}

/** Only drafts are written here. No Run, proposal, approval or document API is called. */
export class InputDraftClient {
  private snapshot: InputDraftSnapshot = { ...EMPTY, status: 'loading' };
  private readonly listeners = new Set<() => void>();
  private readonly http: Pick<Http, 'request'>; private readonly storage: ProtectedStorage | null;
  private readonly key: string; private readonly target: InputDraftTarget;
  private local: LocalDraft; private corrupt = false; private disposed = false; private epoch = 0; private read = 0;
  private initialized = false; private saving = false; private pollReads = 0;
  private readonly sessionGeneration: number;
  private stopSession: (() => void) | null = null;
  private timer: ReturnType<typeof setTimeout> | null = null;
  private readonly debounceMs: number; private readonly pollMs: number; private readonly uuid: () => string;
  constructor(readonly scope: CacheScope, target: InputDraftTarget, private readonly options: Options = {}) {
    this.target = normalizeInputDraftTarget(target); this.http = options.http ?? api;
    this.sessionGeneration = getSessionScope().generation;
    this.storage = options.storage === undefined ? browserProtectedStorage() : options.storage;
    this.debounceMs = options.debounceMs ?? 500; this.pollMs = options.pollMs ?? 1800; this.uuid = options.uuid ?? (() => crypto.randomUUID());
    const scopeKey = cacheScopeKey(scope), targetKey = inputDraftTargetKey(this.target);
    this.key = `orafo:input-draft:v1:${scopeKey}:${targetKey}`;
    this.local = { schemaVersion: 1, scopeKey, targetKey, text: '', revision: '0', baseText: '', classification: 'user_input', sourceRefs: [], dirty: false, editSeq: 0, pending: null };
    try {
      const raw = readProtected(this.storage, this.key);
      if (raw !== null) {
        const row = JSON.parse(raw) as LocalDraft;
        if (row.schemaVersion !== 1 || row.scopeKey !== scopeKey || row.targetKey !== targetKey || typeof row.text !== 'string' || typeof row.baseText !== 'string' || !['user_input', 'mixed', 'unknown'].includes(row.classification) || !Array.isArray(row.sourceRefs) || typeof row.dirty !== 'boolean' || !Number.isSafeInteger(row.editSeq) || row.editSeq < 0 || row.pending !== null && (!row.pending || typeof row.pending !== 'object')) throw new Error('corrupt protected draft');
        requireCacheRevision(row.revision);
        if (row.pending) {
          const body = row.pending.body; requireCacheId(body.requestId); requireCacheId(body.deviceId); requireCacheRevision(body.expectedRevision);
          if (body.authorityId !== scope.authorityId || body.dataEpoch !== scope.dataEpoch || inputDraftTargetKey(body.scope) !== targetKey || typeof body.text !== 'string' || !Number.isSafeInteger(row.pending.editSeq)) throw new Error('corrupt protected draft request');
        }
        this.local = row;
      }
      this.snapshot.storageReady = true;
    } catch (error) {
      this.corrupt = !(error instanceof ProtectedStorageError);
      this.snapshot = { ...this.snapshot, storageReady: false, error: this.corrupt ? '本机草稿或原保存身份损坏，已保留原数据。请先核对，不要重新提交。' : shownError(error, '本机草稿存储暂时无法使用，已保留原数据。') };
    }
  }
  getSnapshot = () => this.snapshot;
  /** A lifecycle replacement may inspect the same original draft identity, but
   * must not start automatic saves while deciding whether an ACK still matches. */
  readCompanion = () => new InputDraftClient(this.scope, this.target, { ...this.options, debounceMs: -1, pollMs: -1 });
  hasExactInput = (text: string, provenance: DraftProvenance) => this.local.text === text && provenanceKey(this.local) === provenanceKey(provenance);
  subscribe = (listener: () => void) => { this.listeners.add(listener); return () => this.listeners.delete(listener); };
  activate = () => {
    this.disposed = false;
    if (!this.stopSession) this.stopSession = onSessionScope(() => {
      this.epoch++; this.read++; this.initialized = false; this.cancelTimer();
      this.publish({ text: '', status: 'restricted', conflict: null, draft: null, error: '登录状态已变化，请重新核对当前草稿。' });
    });
  };
  dispose = () => { this.disposed = true; this.epoch++; this.read++; this.cancelTimer(); this.stopSession?.(); this.stopSession = null; };
  private scopeAvailable() {
    const session = getSessionScope();
    return session.generation === this.sessionGeneration && (session.phase === 'unknown' || session.phase === 'active' && session.identity === `${this.scope.workspaceId}:${this.scope.actorId}`);
  }
  private current(epoch: number) { return !this.disposed && epoch === this.epoch && this.scopeAvailable(); }
  private publish(patch: Partial<InputDraftSnapshot>) {
    if (this.disposed) return;
    const next = { ...this.snapshot, ...patch };
    next.canSubmit = this.scopeAvailable() && this.initialized && next.storageReady && !['loading', 'conflict', 'uncertain', 'restricted', 'disabled'].includes(next.status) && !this.corrupt;
    this.snapshot = next; this.listeners.forEach(listener => listener());
  }
  private cancelTimer() { if (this.timer) clearTimeout(this.timer); this.timer = null; }
  private persist(): boolean {
    try { writeProtected(this.storage, this.key, JSON.stringify(this.local)); this.publish({ storageReady: true }); return true; }
    catch (error) { this.publish({ storageReady: false, status: 'error', error: shownError(error, '本机草稿暂时无法保存，请先核对浏览器存储。') }); return false; }
  }
  private query() {
    const query = new URLSearchParams({ authorityId: this.scope.authorityId, dataEpoch: this.scope.dataEpoch, ...this.target });
    return `${ROOT}?${query}`;
  }
  private async readLatest(): Promise<InputDraft | null> {
    const result = await this.http.request<{ draft: unknown }>('GET', this.query());
    return result.draft === null ? null : parseDraft(result.draft, this.scope, this.target);
  }
  private conflict(remote: InputDraft) { this.publish({ text: this.local.text, revision: this.local.revision, status: 'conflict', conflict: remote, draft: remote, dirty: true, error: null }); }
  private adopt(remote: InputDraft | null) {
    this.local = { ...this.local, text: remote?.text ?? '', revision: remote?.revision ?? '0', baseText: remote?.text ?? '', classification: remote?.classification ?? 'user_input', sourceRefs: remote?.sourceRefs ?? [], dirty: false, pending: null };
    this.publish({ text: this.local.text, revision: this.local.revision, dirty: false, conflict: null, draft: remote, status: 'saved', error: null }); this.persist();
  }
  initialize = async () => {
    const epoch = this.epoch, read = ++this.read, revisionAtRead = this.local.revision;
    if (!this.scopeAvailable()) { this.publish({ text: '', status: 'restricted', conflict: null, draft: null }); return; }
    if (this.corrupt) { this.publish({ status: 'error' }); return; }
    this.publish({ text: this.initialized ? this.local.text : '', revision: this.local.revision, dirty: this.local.dirty, status: 'loading', conflict: null });
    try {
      const remote = await this.readLatest();
      if (!this.current(epoch) || read !== this.read) return;
      this.initialized = true;
      if (this.local.pending) { this.publish({ text: this.local.text, dirty: true, status: 'uncertain' }); await this.reconcilePending(remote); return; }
      if (compareCacheRevision(remote?.revision ?? '0', this.local.revision) < 0) {
        // A GET begun before a successful PUT may finish afterwards. It cannot
        // replace the acknowledged input or roll its CAS baseline backwards.
        if (this.local.revision !== revisionAtRead) return;
        this.initialized = false;
        this.publish({ text: this.local.text, revision: this.local.revision, dirty: this.local.dirty, status: 'error', error: '服务器草稿修订落后于已确认的保存，已保留本机内容，请重新核对数据服务。' });
        return;
      }
      if (!this.local.dirty || remote?.text === this.local.text) { this.adopt(remote); return; }
      this.publish({ text: this.local.text, revision: this.local.revision, dirty: true });
      if (remote && remote.revision !== this.local.revision && remote.text !== this.local.baseText) { this.conflict(remote); return; }
      this.local.revision = remote?.revision ?? '0'; this.local.baseText = remote?.text ?? '';
      this.publish({ revision: this.local.revision, status: 'local', error: null }); this.persist(); this.scheduleSave();
    } catch (error) { if (this.current(epoch) && read === this.read) this.handleReadError(error); }
  };
  private handleReadError(error: unknown) {
    if (isDenied(error)) { this.epoch++; this.cancelTimer(); this.publish({ text: '', status: 'restricted', conflict: null, draft: null, error: '当前草稿或数据服务的权限已变化，请重新核对。' }); }
    else this.publish({ status: this.local.pending ? 'uncertain' : 'error', error: shownError(error, '草稿暂时无法读取，已保留本机内容。') });
  }
  setText = (text: string, provenance?: DraftProvenance) => {
    if (this.disposed || !this.scopeAvailable() || this.corrupt || this.snapshot.status === 'restricted' || !this.initialized) return;
    const characters = Array.from(text);
    if (characters.some(character => { const point = character.codePointAt(0)!; return point >= 0xd800 && point <= 0xdfff; })) { this.publish({ error: '输入含无法原样保存的字符，原内容已保留。' }); return; }
    if (characters.length > 32000) { this.publish({ error: '草稿不能超过32000字，原内容已保留。' }); return; }
    if (provenance) {
      if (!['user_input', 'mixed', 'unknown'].includes(provenance.classification) || !Array.isArray(provenance.sourceRefs) || provenance.sourceRefs.length > 20 || provenance.classification === 'user_input' && provenance.sourceRefs.length > 0 || provenance.sourceRefs.some(ref => !ref || typeof ref.kind !== 'string' || !ref.kind || ref.kind.length > 60 || typeof ref.id !== 'string' || !ref.id || ref.id.length > 200 || ref.revision !== undefined && (typeof ref.revision !== 'string' || ref.revision.length > 120) || /[\u0000\r\n]/.test(ref.kind + ref.id + (ref.revision ?? '')))) { this.publish({ error: '草稿来源无法核对，原内容和来源已保留。' }); return; }
      if (this.local.text === text && this.snapshot.storageReady && provenanceKey(this.local) === provenanceKey(provenance)) return;
      this.local.classification = provenance.classification; this.local.sourceRefs = structuredClone(provenance.sourceRefs);
    }
    if (this.local.text === text && this.local.dirty && !provenance) return;
    this.local.text = text; this.local.editSeq++; this.local.dirty = true;
    this.publish({ text, dirty: true, status: this.local.pending ? 'uncertain' : this.snapshot.conflict ? 'conflict' : 'local', error: null });
    if (this.persist() && !this.local.pending && !this.snapshot.conflict) this.scheduleSave();
  };
  private scheduleSave() { this.cancelTimer(); if (!this.disposed && this.debounceMs >= 0) this.timer = setTimeout(() => { this.timer = null; void this.flush(); }, this.debounceMs); }
  private deviceId() {
    if (this.options.deviceId) return requireCacheId(this.options.deviceId);
    const key = 'orafo:cache-device:v1'; const existing = readProtected(this.storage, key);
    if (existing) return requireCacheId(existing);
    const id = requireCacheId(this.uuid()); writeProtected(this.storage, key, id); return id;
  }
  flush = async (): Promise<boolean> => {
    this.cancelTimer();
    if (this.disposed || !this.scopeAvailable() || !this.initialized || this.corrupt || this.saving || this.local.pending || this.snapshot.conflict || this.snapshot.status === 'restricted') return false;
    if (!this.local.dirty) return true;
    const epoch = this.epoch, editSeq = this.local.editSeq;
    let body: WriteBody;
    try { body = { authorityId: this.scope.authorityId, dataEpoch: this.scope.dataEpoch, requestId: requireCacheId(this.uuid()), expectedRevision: this.local.revision, deviceId: this.deviceId(), scope: this.target, text: this.local.text, classification: this.local.classification, sourceRefs: this.local.sourceRefs }; }
    catch (error) { this.publish({ storageReady: false, status: 'error', error: shownError(error, '草稿保存身份暂时无法准备，请先核对后再试。') }); return false; }
    this.local.pending = { body, editSeq };
    if (!this.persist()) { this.local.pending = null; return false; }
    this.saving = true; this.publish({ status: 'syncing', error: null });
    try {
      const response = await this.http.request<{ draft: unknown }>('PUT', ROOT, body);
      if (!this.current(epoch)) return false;
      const saved = parseDraft(response.draft, this.scope, this.target);
      if (saved.text !== body.text || saved.deviceId !== body.deviceId || provenanceKey(saved) !== provenanceKey(body) || compareCacheRevision(saved.revision, body.expectedRevision) <= 0) throw new Error('原草稿保存回执无法核对，已保留原身份。');
      this.acceptSaved(saved, editSeq); return true;
    } catch (error) {
      if (!this.current(epoch)) return false;
      if (isDenied(error)) { this.handleReadError(error); return false; }
      if (error instanceof OrafoApiError && error.status === 409 && ['draft_conflict', 'draft_revision_conflict', 'cache_draft_conflict'].includes(error.code)) {
        this.local.pending = null; this.persist();
        try { const latest = await this.readLatest(); if (!this.current(epoch)) return false; if (latest) this.conflict(latest); else this.publish({ status: 'error', error: '草稿基线已变化，请重新读取后核对。' }); }
        catch (readError) { if (this.current(epoch)) this.handleReadError(readError); }
      } else if (error instanceof OrafoApiError && [400, 422].includes(error.status)) {
        this.local.pending = null; this.persist(); this.publish({ status: 'error', error: '服务器拒绝了这份草稿，原输入已保留，请检查后再保存。' });
      } else { this.publish({ status: 'uncertain', error: '草稿保存结果待核对，已保留原保存身份。' }); this.scheduleReconcile(); }
      return false;
    } finally { this.saving = false; }
  };
  private acceptSaved(saved: InputDraft, sentEditSeq: number) {
    if (compareCacheRevision(saved.revision, this.local.revision) < 0) return;
    const unchanged = this.local.editSeq === sentEditSeq && this.local.text === saved.text;
    this.local.pending = null; this.local.revision = saved.revision; this.local.baseText = saved.text; this.local.dirty = !unchanged;
    this.publish({ text: this.local.text, revision: saved.revision, status: unchanged ? 'saved' : 'local', dirty: !unchanged, conflict: null, draft: saved, error: null });
    if (this.persist() && !unchanged) this.scheduleSave();
  }
  private scheduleReconcile() {
    this.cancelTimer();
    if (!this.disposed && this.local.pending && this.pollMs >= 0 && this.pollReads < 20) this.timer = setTimeout(() => { this.timer = null; void this.reconcilePending(); }, this.pollMs);
  }
  private async reconcilePending(knownLatest?: InputDraft | null): Promise<void> {
    const pending = this.local.pending, epoch = this.epoch;
    if (!pending || this.disposed || !this.scopeAvailable()) return;
    this.pollReads++;
    try {
      const query = new URLSearchParams({ authorityId: this.scope.authorityId, dataEpoch: this.scope.dataEpoch });
      const response = await this.http.request<{ draft: unknown }>('GET', `${ROOT}/requests/${pending.body.requestId}?${query}`);
      if (!this.current(epoch) || this.local.pending?.body.requestId !== pending.body.requestId) return;
      const receipt = parseDraft(response.draft, this.scope, this.target);
      if (receipt.text !== pending.body.text || receipt.deviceId !== pending.body.deviceId || provenanceKey(receipt) !== provenanceKey(pending.body) || compareCacheRevision(receipt.revision, pending.body.expectedRevision) <= 0) throw new Error('原保存回执与原输入或来源不一致。');
      const latest = knownLatest === undefined ? await this.readLatest() : knownLatest;
      if (!this.current(epoch) || this.local.pending?.body.requestId !== pending.body.requestId) return;
      const newEdits = this.local.editSeq !== pending.editSeq || this.local.text !== pending.body.text;
      this.acceptSaved(receipt, pending.editSeq);
      if (latest && compareCacheRevision(latest.revision, receipt.revision) > 0) {
        this.cancelTimer(); if (newEdits) this.conflict(latest); else this.adopt(latest);
      }
    } catch (error) {
      if (!this.current(epoch)) return;
      if (this.local.pending?.body.requestId !== pending.body.requestId) return;
      if (isDenied(error)) this.handleReadError(error);
      else { this.publish({ status: 'uncertain', error: '原草稿保存仍待核对，已保留原身份和输入。' }); this.scheduleReconcile(); }
    }
  }
  refresh = async () => { this.pollReads = 0; if (this.local.pending) await this.reconcilePending(); else await this.initialize(); };
  chooseLocal = () => {
    const remote = this.snapshot.conflict; if (!remote || this.disposed || !this.scopeAvailable() || this.local.pending) return;
    this.local.revision = remote.revision; this.local.baseText = remote.text; this.local.dirty = true;
    this.publish({ revision: remote.revision, conflict: null, status: 'local', dirty: true, error: null }); if (this.persist()) void this.flush();
  };
  chooseRemote = () => { if (!this.disposed && this.scopeAvailable() && !this.local.pending && this.snapshot.conflict) this.adopt(this.snapshot.conflict); };
  clearAfterAccepted = (sentText: string) => { if (!this.disposed && this.snapshot.text === sentText) this.setText(''); };
}

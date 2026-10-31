import { LocalEditorDraftStore, draftObject } from './editor-draft';
import { api, OrafoApiError, type Http } from './http';
import { shownError } from './shown-error';
import type { CacheScope } from './cache/scope';
import { getSessionScope, onSessionScope } from './session-scope';
import { emptyScriptSetterSelection, parseScriptSetterSelection, type ScriptSetterSelectionV2 } from './script-setter-v2';

export type ScriptSetterDraftContext = { cacheScope: CacheScope; projectId: string; branchId: string; nodeId: string };
export type ScriptSetterDraftReceipt = {
  id: string; commandId: string; projectId: string; branchId: string; scriptEntityId: string;
  actorId: string; authorityId: string; dataEpoch: string; revision: number;
  selection: ScriptSetterSelectionV2; updatedAt: string;
};
type WriteBody = { commandId: string; projectId: string; branchId: string; scriptEntityId: string; authorityId: string; dataEpoch: string; expectedRevision: number; selection: ScriptSetterSelectionV2 };
type Pending = { body: WriteBody; sequence: number };
export type SetterDraftRecord = { version: 2; selection: ScriptSetterSelectionV2; revision: number; baseline: ScriptSetterSelectionV2 | null; dirty: boolean; sequence: number; pending: Pending | null };
export type ScriptSetterDraftStatus = 'loading' | 'ready' | 'local' | 'saving' | 'saved' | 'conflict' | 'uncertain' | 'error' | 'restricted';
export type ScriptSetterDraftSnapshot = {
  selection: ScriptSetterSelectionV2; status: ScriptSetterDraftStatus; revision: number; localSaved: boolean;
  error: string | null; conflict: ScriptSetterDraftReceipt | null;
  alternatives: { id: string; value: SetterDraftRecord; updatedAt: number }[];
};
type Storage = ConstructorParameters<typeof LocalEditorDraftStore<SetterDraftRecord>>[2];
type Options = { http?: Pick<Http, 'request'>; storage?: Storage; writerId?: string; uuid?: () => string; debounceMs?: number; now?: () => number };
const ROOT = '/runtime/script-setter/v2';
const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const revision = (value: unknown): value is number => Number.isSafeInteger(value) && Number(value) >= 0 && Number(value) < Number.MAX_SAFE_INTEGER;

/** Object key order is not a change to a user's choices; array order remains meaningful. */
export function scriptSetterDraftKey(value: unknown): string {
  if (Array.isArray(value)) return `[${value.map(scriptSetterDraftKey).join(',')}]`;
  if (draftObject(value)) return `{${Object.keys(value).filter(key => value[key] !== undefined).sort().map(key => `${JSON.stringify(key)}:${scriptSetterDraftKey(value[key])}`).join(',')}}`;
  return JSON.stringify(value) ?? 'null';
}
export function scriptSetterDraftScope(context: ScriptSetterDraftContext): string[] {
  const { cacheScope: scope, projectId, branchId, nodeId } = context;
  if (![scope.authorityId, scope.workspaceId, scope.actorId, projectId, branchId, nodeId].every(value => uuidPattern.test(value)) || !/^[1-9][0-9]*$/.test(scope.dataEpoch)) throw new Error('设定器的账号、工程或数据来源尚未核对。');
  return ['script-setter-v2', scope.authorityId, scope.dataEpoch, scope.workspaceId, scope.actorId, projectId, branchId, nodeId];
}
export function parseSetterDraftRecord(value: unknown): SetterDraftRecord | null {
  if (!draftObject(value) || value.version !== 2 || !revision(value.revision) || !revision(value.sequence) || typeof value.dirty !== 'boolean') return null;
  const selection = parseScriptSetterSelection(value.selection), baseline = value.baseline === null ? null : parseScriptSetterSelection(value.baseline);
  if (!selection || value.baseline !== null && !baseline) return null;
  let pending: Pending | null = null;
  if (value.pending !== null) {
    if (!draftObject(value.pending) || !revision(value.pending.sequence) || !draftObject(value.pending.body)) return null;
    const body = value.pending.body, sent = parseScriptSetterSelection(body.selection);
    if (![body.commandId, body.projectId, body.branchId, body.scriptEntityId, body.authorityId].every(id => typeof id === 'string' && uuidPattern.test(id)) || typeof body.dataEpoch !== 'string' || !/^[1-9][0-9]*$/.test(body.dataEpoch) || !revision(body.expectedRevision) || !sent) return null;
    pending = { sequence: value.pending.sequence, body: { commandId: body.commandId as string, projectId: body.projectId as string, branchId: body.branchId as string, scriptEntityId: body.scriptEntityId as string, authorityId: body.authorityId as string, dataEpoch: body.dataEpoch, expectedRevision: body.expectedRevision, selection: sent } };
  }
  return { version: 2, selection, revision: value.revision, baseline, dirty: value.dirty, sequence: value.sequence, pending };
}

/** A private draft synchronizer. It never prepares a Run, grants approval or writes screenplay text. */
export class ScriptSetterDraftClient {
  readonly local: LocalEditorDraftStore<SetterDraftRecord>;
  private readonly http: Pick<Http, 'request'>;
  private readonly uuid: () => string;
  private readonly listeners = new Set<() => void>();
  private readonly generation = getSessionScope().generation;
  private record: SetterDraftRecord;
  private snapshot: ScriptSetterDraftSnapshot;
  private initialized = false;
  private alive = true;
  private lifecycle = 0;
  private saving = false;
  private readSequence = 0;
  private timer: ReturnType<typeof setTimeout> | null = null;
  private stopSession: (() => void) | null = null;
  constructor(readonly context: ScriptSetterDraftContext, private readonly options: Options = {}) {
    this.http = options.http ?? api; this.uuid = options.uuid ?? (() => crypto.randomUUID());
    this.local = new LocalEditorDraftStore(scriptSetterDraftScope(context), parseSetterDraftRecord, options.storage, options.writerId, options.now);
    const stored = this.local.getSnapshot();
    this.record = stored.value ?? { version: 2, selection: emptyScriptSetterSelection(), revision: 0, baseline: null, dirty: false, sequence: 0, pending: null };
    if (this.record.pending && !this.belongs(this.record.pending.body)) {
      this.snapshot = { selection: this.record.selection, status: 'error', revision: this.record.revision, localSaved: false, error: '原草稿保存身份与当前入口不一致，已保留原记录。', conflict: null, alternatives: stored.alternatives }; return;
    }
    this.snapshot = { selection: this.record.selection, status: stored.error ? 'error' : this.record.pending ? 'uncertain' : 'loading', revision: this.record.revision, localSaved: stored.saved, error: stored.error, conflict: null, alternatives: stored.alternatives };
  }
  getSnapshot = () => this.snapshot;
  subscribe = (fn: () => void) => { this.listeners.add(fn); return () => { this.listeners.delete(fn); }; };
  private publish(patch: Partial<ScriptSetterDraftSnapshot>) { this.snapshot = { ...this.snapshot, ...patch }; this.listeners.forEach(fn => fn()); }
  private current() {
    const scope = getSessionScope();
    return this.alive && scope.generation === this.generation && (scope.phase === 'unknown' || scope.phase === 'active' && scope.identity === `${this.context.cacheScope.workspaceId}:${this.context.cacheScope.actorId}`);
  }
  private belongs(body: WriteBody) {
    return body.projectId === this.context.projectId && body.branchId === this.context.branchId && body.scriptEntityId === this.context.nodeId && body.authorityId === this.context.cacheScope.authorityId && body.dataEpoch === this.context.cacheScope.dataEpoch;
  }
  private query(kind?: 'draft') {
    const { projectId, branchId, nodeId, cacheScope } = this.context;
    return new URLSearchParams({ projectId, branchId, scriptEntityId: nodeId, authorityId: cacheScope.authorityId, dataEpoch: cacheScope.dataEpoch, ...(kind ? { kind } : {}) });
  }
  private receipt(value: unknown): ScriptSetterDraftReceipt {
    if (!draftObject(value)) throw new Error('服务器草稿回执无法识别，原输入仍保留。');
    const row = value as unknown as ScriptSetterDraftReceipt, selection = parseScriptSetterSelection(row.selection);
    if (!selection || !uuidPattern.test(row.id) || !uuidPattern.test(row.commandId) || !revision(row.revision) || row.revision < 1 || !this.belongs({ ...row, expectedRevision: 0 }) || row.actorId !== this.context.cacheScope.actorId || typeof row.updatedAt !== 'string' || !Number.isFinite(Date.parse(row.updatedAt))) throw new Error('服务器草稿回执与当前账号、入口或版本不一致。');
    return { ...row, selection };
  }
  private persist() {
    this.local.setValue(this.record);
    const local = this.local.getSnapshot();
    this.publish({ selection: this.record.selection, revision: this.record.revision, localSaved: local.saved, alternatives: local.alternatives, ...(local.error ? { error: local.error } : {}) });
    return local.saved;
  }
  private cancelTimer() { if (this.timer !== null) { clearTimeout(this.timer); this.timer = null; } }
  private schedule() {
    this.cancelTimer();
    if ((this.options.debounceMs ?? 450) >= 0 && this.current()) this.timer = setTimeout(() => { this.timer = null; void this.flush(); }, this.options.debounceMs ?? 450);
  }
  private denied(error: unknown) { return error instanceof OrafoApiError && [401, 403].includes(error.status); }
  private failure(error: unknown, fallback: string) {
    if (this.denied(error)) { this.cancelTimer(); this.publish({ status: 'restricted', error: '设定器草稿的权限已变化，请在原账号核对。', conflict: null }); }
    else this.publish({ status: this.record.pending ? 'uncertain' : 'error', error: shownError(error, fallback) });
  }
  start = async () => {
    this.alive = true;
    if (!this.stopSession) this.stopSession = onSessionScope(() => { if (!this.current()) { this.cancelTimer(); this.publish({ status: 'restricted', error: '账号或工作室已变化，原草稿保留在原账号。', conflict: null, selection: emptyScriptSetterSelection() }); } });
    await this.refresh();
  };
  private async latest(): Promise<ScriptSetterDraftReceipt | null> {
    const response = await this.http.request<{ draft: unknown }>('GET', `${ROOT}/draft?${this.query()}`);
    return response.draft === null ? null : this.receipt(response.draft);
  }
  private adopt(remote: ScriptSetterDraftReceipt | null) {
    this.record = { ...this.record, selection: remote?.selection ?? this.record.selection, revision: remote?.revision ?? 0, baseline: remote?.selection ?? null, dirty: false, pending: null };
    if (!remote) { this.publish({ selection: this.record.selection, revision: 0, status: 'ready', error: null, conflict: null }); return; }
    this.persist(); this.publish({ status: 'saved', error: null, conflict: null });
  }
  refresh = async () => {
    if (!this.current() || this.saving || this.local.getSnapshot().error) return;
    if (this.record.pending) { await this.reconcile(); return; }
    const read = ++this.readSequence, previousRevision = this.record.revision;
    try {
      const remote = await this.latest();
      if (!this.current() || read !== this.readSequence || this.record.pending) return;
      this.initialized = true;
      if ((remote?.revision ?? 0) < this.record.revision) {
        if (previousRevision !== this.record.revision) return;
        throw new Error('服务器草稿版本落后于已确认版本，已保留本机内容。');
      }
      if (!this.record.dirty || remote && scriptSetterDraftKey(remote.selection) === scriptSetterDraftKey(this.record.selection)) { this.adopt(remote); return; }
      if ((remote?.revision ?? 0) !== this.record.revision && scriptSetterDraftKey(remote?.selection ?? null) !== scriptSetterDraftKey(this.record.baseline)) {
        this.publish({ status: 'conflict', conflict: remote, error: '这份设定已在别处更新，两份内容均已保留，请选择要继续的版本。' }); return;
      }
      this.record.revision = remote?.revision ?? 0; this.record.baseline = remote?.selection ?? null;
      this.persist(); this.publish({ status: 'local', error: null }); this.schedule();
    } catch (error) { if (this.current() && read === this.readSequence) this.failure(error, '服务器草稿暂不可读，本机输入已保留。'); }
  };
  setSelection = (selection: ScriptSetterSelectionV2) => {
    if (!this.current() || this.snapshot.status === 'restricted') return;
    // Invalid partial inputs remain visible in RAM; the previous durable record is retained.
    this.record = { ...this.record, selection: structuredClone(selection), dirty: true, sequence: this.record.sequence + 1 };
    const saved = this.persist();
    this.publish({ status: this.record.pending ? 'uncertain' : this.snapshot.conflict ? 'conflict' : 'local', ...(saved ? { error: null } : {}) });
    if (saved && this.initialized && !this.record.pending && !this.snapshot.conflict) this.schedule();
  };
  flush = async (): Promise<boolean> => {
    this.cancelTimer();
    if (!this.current() || !this.initialized || this.saving || this.record.pending || this.snapshot.conflict || this.snapshot.status === 'restricted' || !this.record.dirty) return !this.record.dirty;
    const lifecycle = this.lifecycle;
    if (!this.persist()) return false;
    const { projectId, branchId, nodeId, cacheScope } = this.context;
    const body: WriteBody = { commandId: this.uuid(), projectId, branchId, scriptEntityId: nodeId, authorityId: cacheScope.authorityId, dataEpoch: cacheScope.dataEpoch, expectedRevision: this.record.revision, selection: structuredClone(this.record.selection) };
    if (!uuidPattern.test(body.commandId) || new TextEncoder().encode(JSON.stringify(body)).length > 60_000) { this.publish({ status: 'error', error: '设定器草稿超过安全保存大小，已保留本机内容，请缩短补充说明。' }); return false; }
    const pending = { body, sequence: this.record.sequence };
    this.record.pending = pending;
    if (!this.persist()) { this.record.pending = null; return false; }
    this.saving = true; this.publish({ status: 'saving', error: null });
    const assertCurrent = () => {
      if (!this.current() || this.lifecycle !== lifecycle || !this.belongs(body) || this.record.pending?.body.commandId !== body.commandId) throw new OrafoApiError(401, { code: 'auth_scope_changed', message: '账号、工程或节点已变化，原草稿保存编号仍保留，没有再次发送。' });
    };
    try {
      const result = await this.http.request<{ draft: unknown }>('PUT', `${ROOT}/draft`, body, undefined, { keepalive: true, assertCurrent });
      if (!this.current()) return false;
      this.accept(this.receipt(result.draft), pending); return true;
    } catch (error) {
      if (!this.current()) return false;
      if (error instanceof OrafoApiError && error.code === 'SCRIPT_SETTER_REVISION_CONFLICT') {
        this.record.pending = null; this.persist();
        try { const remote = await this.latest(); if (this.current()) this.publish({ status: 'conflict', conflict: remote, error: '这份设定已在别处更新，两份内容均已保留。' }); }
        catch (readError) { if (this.current()) this.failure(readError, '请重新读取服务器草稿。'); }
      } else if (error instanceof OrafoApiError && [400, 422].includes(error.status)) {
        this.record.pending = null; this.persist(); this.publish({ status: 'error', error: (() => { const detail = shownError(error, ''); return error.code.startsWith('SCRIPT_SETTER_') && detail ? `${detail}。本机输入已保留，请修改后再保存。` : '服务器未接受这份草稿，本机输入已保留，请检查说明后再保存。'; })() });
      } else this.failure(error, '原草稿保存结果待核对，已保留原保存身份。');
      return false;
    } finally { this.saving = false; }
  };
  private accept(remote: ScriptSetterDraftReceipt, pending: Pending) {
    if (remote.commandId !== pending.body.commandId || remote.revision !== pending.body.expectedRevision + 1 || scriptSetterDraftKey(remote.selection) !== scriptSetterDraftKey(pending.body.selection)) throw new Error('原草稿回执与提交内容不一致，已保留原保存身份。');
    if (this.record.pending?.body.commandId !== pending.body.commandId) return;
    const unchanged = this.record.sequence === pending.sequence && scriptSetterDraftKey(this.record.selection) === scriptSetterDraftKey(pending.body.selection);
    this.record = { ...this.record, revision: remote.revision, baseline: remote.selection, dirty: !unchanged, pending: null };
    this.initialized = true; this.persist(); this.publish({ status: unchanged ? 'saved' : 'local', error: null, conflict: null });
    if (!unchanged) this.schedule();
  }
  private async reconcile() {
    const pending = this.record.pending;
    if (!pending || !this.current()) return;
    try {
      const response = await this.http.request<{ draft: unknown }>('GET', `${ROOT}/operations/${encodeURIComponent(pending.body.commandId)}?${this.query('draft')}`);
      if (!this.current() || this.record.pending?.body.commandId !== pending.body.commandId) return;
      this.accept(this.receipt(response.draft), pending);
      await this.refresh();
    } catch (error) { if (this.current()) this.failure(error, '原保存仍待核对，没有创建新保存请求。'); }
  }
  chooseRemote = () => {
    const remote = this.snapshot.conflict;
    if (!remote || !this.current() || this.record.pending) return;
    if (!this.local.checkpoint()) { const local = this.local.getSnapshot(); this.publish({ localSaved: false, error: local.error }); return; }
    this.adopt(remote);
  };
  chooseLocal = () => {
    const remote = this.snapshot.conflict;
    if (!remote || !this.current() || this.record.pending) return;
    if (!this.local.checkpoint()) { const local = this.local.getSnapshot(); this.publish({ localSaved: false, error: local.error }); return; }
    const original = structuredClone(this.record);
    this.local.setValue({ ...original, selection: remote.selection, revision: remote.revision, baseline: remote.selection, dirty: false });
    if (!this.local.checkpoint()) {
      this.local.setValue(original); const local = this.local.getSnapshot();
      this.publish({ localSaved: local.saved, error: local.error ?? '另一份草稿尚未成功另存，原两份仍保留，请保留页面后重试。', alternatives: local.alternatives }); return;
    }
    this.record = { ...original, revision: remote.revision, baseline: remote.selection, dirty: true };
    this.persist(); this.publish({ status: 'local', error: null, conflict: null }); this.schedule();
  };
  refreshLocal = () => { this.local.refresh(); this.publish({ alternatives: this.local.getSnapshot().alternatives }); };
  restore = (id: string) => {
    if (!this.current() || this.record.pending || this.saving) return;
    this.local.restore(id); const next = this.local.getSnapshot();
    if (!next.saved || !next.value) { this.publish({ localSaved: next.saved, error: next.error, alternatives: next.alternatives }); return; }
    const oldRevision = this.record.revision, oldBaseline = this.record.baseline;
    this.record = { ...next.value, revision: oldRevision, baseline: oldBaseline, dirty: true, sequence: this.record.sequence + 1 };
    this.persist(); void this.refresh();
  };
  dispose = () => { this.cancelTimer(); this.readSequence++; this.lifecycle++; this.alive = false; this.stopSession?.(); this.stopSession = null; };
}

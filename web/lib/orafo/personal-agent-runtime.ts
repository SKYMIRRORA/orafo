import { api, OrafoApiError, type Http } from './http';
import type { GenerationQuote } from './generation-quote';

export type PersonalConversation = { id: string; title: string; revision: number; createdAt: string; updatedAt: string };
export type PersonalRun = {
  id: string; state: string; planRevision: number; revision?: number; step?: number; control?: string;
  scope: { projectId?: string; branchId?: string; objectIds?: string[] }; reason?: string;
  personalAgent?: { projectId?: string; branchId?: string; targetObjectId?: string; useMemories: boolean; profileRevision: number; memoryRevisions: Record<string, number> };
  result?: { text?: string; artifactRefs?: string[] } | null; createdAt: string; updatedAt: string;
};
export type PersonalImageProposal = {
  id: string; revision: number; runId: string; kind: 'image'; projectId: string; branchId: string;
  targetObjectId: string; targetRevision: number; targetTitle?: string; prompt: string; size: string;
  model?: string; count?: number; quote?: GenerationQuote; quoteToken?: string;
  state: 'pending' | 'confirmed' | 'rejected'; childRunId: string; childRun?: PersonalRun;
  deliveryState: 'waiting_approval' | 'producing' | 'candidate_ready' | 'failed' | 'unknown' | 'cancelled' | 'rejected';
  artifactRefs: string[]; createdAt: string;
};
export type PersonalTurn = { id: string; text: string; run: PersonalRun; createdAt: string; proposals: PersonalImageProposal[] };
export type PersonalConversationDetail = { conversation: PersonalConversation; turns: PersonalTurn[] };
export type PersonalRuntimeScope = { projectId: string; branchId?: string; targetObjectId?: string };
export type PersonalAgentScope = PersonalRuntimeScope;
export type PersonalRuntimeMessage = { text: string; scope?: PersonalRuntimeScope; useMemories?: boolean };
export type PersonalRunEvent = { eventId: string; eventType: string; runId: string; seq: number; occurredAt: string; payload?: unknown };
export type PersonalPendingSubmission = { kind: 'conversation' | 'message' | 'proposal'; conversationId: string; turnId?: string; runId?: string; proposalId?: string; messageId?: string; decision?: 'confirm' | 'reject' };
type PersonalControlKind = 'pause' | 'resume' | 'cancel';
type PendingControl = { conversationId: string; runId: string; messageId: string; kind: PersonalControlKind; baselineRevision?: number; reads: number };
export type PersonalRuntimeSnapshot = {
  conversations: PersonalConversation[]; currentConversationId: string | null; detail: PersonalConversationDetail | null;
  loading: boolean; working: boolean; refreshing: boolean; error: string | null;
  unknownSubmission: PersonalPendingSubmission | null; events: Record<string, PersonalRunEvent[]>;
  unresolvedSubmissions: PersonalPendingSubmission[];
  pendingRunIds: string[];
};
type MemoryStorage = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;
type RuntimeOptions = {
  storage?: MemoryStorage | null; id?: () => string; pollMs?: number;
  schedule?: (callback: () => void, delay: number) => ReturnType<typeof setTimeout>;
  unschedule?: (timer: ReturnType<typeof setTimeout>) => void;
};
const ROOT = '/runtime/personal/conversations';
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const ACTIVE = new Set(['queued', 'running', 'pausing', 'cancel_requested']);
const ATTENTION = new Set(['waiting_external', 'interrupted']);
const unknownMessage = '这次请求是否已接收还需核对。已保留原编号，请查询原请求。';
const changedAccount = '账户已切换，请在当前账户重新操作。';
const staleProjection = '暂时连不上服务，当前显示上次读取的进度。恢复连接后会继续核对原运行。';
const unknownControl = '原操作回执还需核对。原编号已保留，可重新读取；没有自动重试。';
const orphanControl = '原操作不在当前历史范围内，编号已保留。请核对原任务记录；没有重新派发。';

export function personalRunActive(run: PersonalRun) { return ACTIVE.has(run.state) || run.control === 'cancel' && !['succeeded', 'failed', 'cancelled', 'interrupted'].includes(run.state); }
export function personalTurnActive(turn: PersonalTurn) {
  return personalRunActive(turn.run) || turn.proposals.some(proposal => proposal.deliveryState === 'producing' || !!proposal.childRun && personalRunActive(proposal.childRun));
}
export function personalImageQuote(proposal: PersonalImageProposal): GenerationQuote | null {
  const quote = proposal.quote;
  if (proposal.count !== 1 || typeof proposal.model !== 'string' || !proposal.model.trim() || typeof proposal.quoteToken !== 'string' || !/^[a-f0-9]{64}$/i.test(proposal.quoteToken) || !quote || typeof quote.version !== 'string' || !quote.version.trim() || quote.estimate !== false || !Number.isSafeInteger(quote.credits) || quote.credits < 1 || !Array.isArray(quote.lines) || quote.lines.length !== 1) return null;
  const line = quote.lines[0];
  if (!line || typeof line.sku !== 'string' || !line.sku.trim() || line.model !== proposal.model || line.calls !== 1 || line.perCall !== quote.credits || line.credits !== quote.credits) return null;
  return quote;
}
export const personalRunLabels: Record<string, string> = {
  queued: '排队中', running: '正在处理', waiting_input: '等待补充', waiting_approval: '等待审阅',
  waiting_external: '结果正在核对', pausing: '正在暂停', paused: '已暂停', cancel_requested: '正在停止',
  cancelled: '已停止', succeeded: '本轮处理完成', failed: '本轮未完成', interrupted: '处理已中断',
};

export class PersonalRuntimeError extends Error {
  constructor(message: string) { super(message); this.name = 'PersonalRuntimeError'; }
}
function object(value: unknown): Record<string, unknown> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new PersonalRuntimeError('服务返回的对话暂时无法识别，请重新读取。');
  return value as Record<string, unknown>;
}
function id(value: unknown): string {
  if (typeof value !== 'string' || !UUID.test(value)) throw new PersonalRuntimeError('记录编号无法核对，请重新读取。');
  return value;
}
function conversation(value: unknown): PersonalConversation {
  const row = object(value);
  if (typeof row.title !== 'string' || !Number.isSafeInteger(row.revision) || typeof row.createdAt !== 'string' || typeof row.updatedAt !== 'string') throw new PersonalRuntimeError('对话记录暂时无法识别，请重新读取。');
  return { id: id(row.id), title: row.title, revision: row.revision as number, createdAt: row.createdAt, updatedAt: row.updatedAt };
}
function run(value: unknown): PersonalRun {
  const row = object(value); id(row.id);
  if (typeof row.state !== 'string' || !Number.isSafeInteger(row.planRevision)) throw new PersonalRuntimeError('原运行暂时无法识别，请重新读取。');
  object(row.scope);
  return row as PersonalRun;
}
function turn(value: unknown): PersonalTurn {
  const row = object(value); id(row.id);
  if (typeof row.text !== 'string' || typeof row.createdAt !== 'string' || !Array.isArray(row.proposals)) throw new PersonalRuntimeError('请求记录暂时无法识别，请重新读取。');
  run(row.run);
  for (const proposal of row.proposals) {
    const item = object(proposal); id(item.id);
    if (item.kind !== 'image' || !Number.isSafeInteger(item.revision) || !Array.isArray(item.artifactRefs) || !['pending', 'confirmed', 'rejected'].includes(String(item.state))) throw new PersonalRuntimeError('候选提案暂时无法识别，请重新读取。');
    if (item.childRun) run(item.childRun);
  }
  return row as PersonalTurn;
}
function detail(value: unknown, expectedId: string): PersonalConversationDetail {
  const row = object(value), head = conversation(row.conversation);
  if (head.id !== expectedId || !Array.isArray(row.turns)) throw new PersonalRuntimeError('返回的对话范围不一致，请重新读取。');
  return { conversation: head, turns: row.turns.map(turn) };
}
function ambiguous(error: unknown): boolean {
  return !(error instanceof OrafoApiError) || error.status === 0 || error.status >= 500;
}
function errorText(error: unknown, fallback: string): string {
  if (error instanceof PersonalRuntimeError) return error.message;
  if (error instanceof OrafoApiError) {
    if (error.status === 401) return '登录已过期，请恢复登录后重新读取。';
    if (error.code === 'PERSONAL_CONVERSATION_BUSY') return '这个对话还有一轮正在处理。可先查看进度，或新建对话。';
    if (error.code === 'PERSONAL_QUOTE_CONFLICT') return '原图片报价未核实或已失效。请保留原内容，重新准备提案并审阅模型与积分。';
    if (error.status === 409) return '内容或审批已经改变，请重新读取后审阅。';
    if (error.status === 403) return '当前账户没有执行这项操作的权限。';
  }
  return fallback;
}

/** The browser stores pointers only. Runs, approvals, outcomes and history belong to the server. */
export class PersonalAgentRuntimeClient {
  private snapshot: PersonalRuntimeSnapshot = { conversations: [], currentConversationId: null, detail: null, loading: true, working: false, refreshing: false, error: null, unknownSubmission: null, unresolvedSubmissions: [], pendingRunIds: [], events: {} };
  private readonly listeners = new Set<() => void>();
  private readonly key: string;
  private readonly storage: MemoryStorage | null;
  private epoch = 0;
  private view = 0;
  private readVersion = 0;
  private disposed = false;
  private mutation = false;
  private timer: ReturnType<typeof setTimeout> | null = null;
  private polling = false;
  private pollEnabled = true;
  private readonly pendingSubmissions = new Map<string, PersonalPendingSubmission>();
  private readonly pendingControls = new Map<string, PendingControl>();

  constructor(namespace: string, private readonly http: Pick<Http, 'request'> = api, private readonly options: RuntimeOptions = {}) {
    this.key = `orafo:personal-runtime:v1:${namespace}`;
    this.storage = options.storage === undefined ? (() => { try { return typeof localStorage === 'undefined' ? null : localStorage; } catch { return null; } })() : options.storage;
    try {
      const saved = JSON.parse(this.storage?.getItem(this.key) || 'null');
      const currentId = saved?.conversationId && UUID.test(saved.conversationId) ? saved.conversationId : null;
      const pendingRows = Array.isArray(saved?.pendingSubmissions) ? saved.pendingSubmissions : saved?.pending ? [saved.pending] : [];
      for (const pending of pendingRows) {
        if (pending && ['message', 'conversation', 'proposal'].includes(pending.kind) && UUID.test(pending.conversationId) && (pending.kind === 'conversation' || UUID.test(pending.turnId) && UUID.test(pending.runId)) && (pending.kind !== 'proposal' || UUID.test(pending.proposalId) && UUID.test(pending.messageId) && ['confirm', 'reject'].includes(pending.decision))) this.pendingSubmissions.set(pending.conversationId, pending);
      }
      for (const value of Array.isArray(saved?.pendingControls) ? saved.pendingControls.slice(0, 100) : []) {
        if (UUID.test(value?.conversationId) && UUID.test(value?.runId) && UUID.test(value?.messageId) && ['pause', 'resume', 'cancel'].includes(value?.kind)) this.pendingControls.set(value.messageId, { conversationId: value.conversationId, runId: value.runId, messageId: value.messageId, kind: value.kind, ...(Number.isSafeInteger(value.baselineRevision) ? { baselineRevision: value.baselineRevision } : {}), reads: 0 });
      }
      this.snapshot = { ...this.snapshot, currentConversationId: currentId, unknownSubmission: currentId ? this.pendingSubmissions.get(currentId) ?? null : null, unresolvedSubmissions: [...this.pendingSubmissions.values()], pendingRunIds: this.controlRunIds(currentId) };
    } catch { /* Optional pointer storage must not prevent server access. */ }
  }
  getSnapshot = () => this.snapshot;
  subscribe = (listener: () => void) => { this.listeners.add(listener); return () => { this.listeners.delete(listener); }; };
  private publish(patch: Partial<PersonalRuntimeSnapshot>) {
    if (this.disposed) return;
    this.snapshot = { ...this.snapshot, ...patch };
    this.listeners.forEach(listener => listener());
  }
  private savePointer() {
    try { this.storage?.setItem(this.key, JSON.stringify({ conversationId: this.snapshot.currentConversationId, pendingSubmissions: [...this.pendingSubmissions.values()], pendingControls: [...this.pendingControls.values()].map(({ reads: _reads, ...pointer }) => pointer) })); } catch { /* No chat or result is cached. */ }
  }
  private current(epoch: number) { if (this.disposed || epoch !== this.epoch) throw new PersonalRuntimeError(changedAccount); }
  private nextId() { return this.options.id?.() ?? crypto.randomUUID(); }
  activate = () => { this.disposed = false; };
  dispose = () => { this.disposed = true; this.epoch++; this.view++; this.stopTimer(); this.listeners.clear(); };
  setPolling = (enabled: boolean) => { this.pollEnabled = enabled; if (!enabled) this.stopTimer(); else this.schedule(); };
  private stopTimer() { if (this.timer !== null) { (this.options.unschedule ?? clearTimeout)(this.timer); this.timer = null; } }
  private schedule() {
    this.stopTimer();
    const watchingControl = [...this.pendingControls.values()].some(row => row.conversationId === this.snapshot.currentConversationId && row.reads < 20);
    if (this.disposed || !this.pollEnabled || this.polling || !this.snapshot.detail?.turns.some(personalTurnActive) && !watchingControl) return;
    this.timer = (this.options.schedule ?? setTimeout)(() => { this.timer = null; void this.poll(); }, this.options.pollMs ?? 1800);
  }
  private async poll() {
    if (this.disposed || !this.pollEnabled || this.polling) return;
    const epoch = this.epoch;
    this.polling = true;
    try { await this.readCurrent(false); }
    catch { if (!this.disposed && epoch === this.epoch && !this.snapshot.error) this.publish({ error: staleProjection }); }
    finally { this.polling = false; this.schedule(); }
  }
  private acceptDetail(next: PersonalConversationDetail) {
    const pending = this.pendingSubmissions.get(next.conversation.id);
    const resolved = pending?.conversationId === next.conversation.id && (pending.kind === 'conversation' || pending.kind === 'message' && next.turns.some(row => row.id === pending.turnId && row.run.id === pending.runId) || pending.kind === 'proposal' && next.turns.some(row => row.id === pending.turnId && row.proposals.some(proposal => proposal.id === pending.proposalId && proposal.childRunId === pending.runId && proposal.state !== 'pending')));
    if (resolved) this.pendingSubmissions.delete(next.conversation.id);
    const pendingRunIds = this.controlRunIds(next.conversation.id);
    const controlResolved = !pendingRunIds.length && [unknownControl, orphanControl].includes(this.snapshot.error ?? '');
    this.publish({ detail: next, conversations: this.mergeHead(next.conversation), unknownSubmission: this.pendingSubmissions.get(next.conversation.id) ?? null, unresolvedSubmissions: [...this.pendingSubmissions.values()], pendingRunIds, ...(resolved || controlResolved || this.snapshot.error === staleProjection ? { error: null } : {}) });
    this.savePointer();
  }
  private mergeHead(head: PersonalConversation) {
    return [head, ...this.snapshot.conversations.filter(row => row.id !== head.id)].sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
  }
  initialize = async () => {
    const epoch = this.epoch;
    this.publish({ loading: true, error: null });
    try {
      const body = object(await this.http.request('GET', ROOT)); this.current(epoch);
      if (!Array.isArray(body.conversations)) throw new PersonalRuntimeError('对话列表暂时无法识别，请重新读取。');
      const heads = body.conversations.map(conversation);
      this.publish({ conversations: heads });
      const saved = this.snapshot.currentConversationId;
      const selected = saved && (heads.some(row => row.id === saved) || this.pendingSubmissions.has(saved)) ? saved : heads[0]?.id ?? this.pendingSubmissions.keys().next().value ?? null;
      if (selected) await this.openConversation(selected);
      else this.publish({ currentConversationId: null, detail: null });
      this.current(epoch);
    } catch (error) { if (!this.disposed && epoch === this.epoch) this.publish({ error: errorText(error, '对话暂时没有读出来，请重新读取。') }); }
    finally { if (!this.disposed && epoch === this.epoch) this.publish({ loading: false }); }
  };
  openConversation = async (conversationId: string) => {
    id(conversationId);
    const epoch = this.epoch, view = ++this.view, readVersion = ++this.readVersion;
    this.stopTimer();
    this.publish({ currentConversationId: conversationId, detail: null, loading: true, error: null, events: {}, pendingRunIds: this.controlRunIds(conversationId), unknownSubmission: this.pendingSubmissions.get(conversationId) ?? null }); this.savePointer();
    try {
      this.countControlRead(conversationId);
      const next = detail(await this.http.request('GET', `${ROOT}/${conversationId}`), conversationId);
      this.current(epoch); if (view !== this.view || readVersion !== this.readVersion) return;
      await this.readControlReceipts(next, epoch, view, readVersion, true);
      this.current(epoch); if (view !== this.view || readVersion !== this.readVersion) return;
      this.acceptDetail(next);
    } catch (error) {
      if (!this.disposed && epoch === this.epoch && view === this.view) this.publish({ error: errorText(error, '这段对话暂时没有读出来，请重新读取。') });
    } finally { if (!this.disposed && epoch === this.epoch && view === this.view) { this.publish({ loading: false }); this.schedule(); } }
  };
  private async readCurrent(showError: boolean) {
    const conversationId = this.snapshot.currentConversationId;
    if (!conversationId) return;
    const epoch = this.epoch, view = this.view, readVersion = ++this.readVersion;
    try {
      this.countControlRead(conversationId);
      const next = detail(await this.http.request('GET', `${ROOT}/${conversationId}`), conversationId);
      this.current(epoch); if (view !== this.view || readVersion !== this.readVersion) return;
      await this.readControlReceipts(next, epoch, view, readVersion, false);
      this.current(epoch); if (view !== this.view || readVersion !== this.readVersion) return;
      this.acceptDetail(next);
    } catch (error) {
      if (showError && !this.disposed && epoch === this.epoch && view === this.view) this.publish({ error: errorText(error, '暂时连不上服务，已保留上次读取的状态。') });
      throw error;
    }
  }
  private countControlRead(conversationId: string) {
    for (const pending of this.pendingControls.values()) {
      if (pending.conversationId !== conversationId) continue;
      pending.reads++;
      if (pending.reads >= 20) this.publish({ error: unknownControl });
    }
  }
  private controlRunIds(conversationId: string | null) { return [...new Set([...this.pendingControls.values()].filter(row => row.conversationId === conversationId).map(row => row.runId))]; }
  private async readControlReceipts(next: PersonalConversationDetail, epoch: number, view: number, readVersion: number, discover: boolean) {
    const runs = next.turns.flatMap(turn => [turn.run, ...turn.proposals.flatMap(proposal => proposal.childRun ? [proposal.childRun] : [])]);
    // History is bounded. A retained pointer outside that window must not keep
    // an idle conversation polling forever, and another run cannot resolve it.
    for (const pending of this.pendingControls.values()) {
      if (pending.conversationId !== next.conversation.id) continue;
      if (pending.reads >= 20 && !runs.some(run => run.id === pending.runId)) this.publish({ error: orphanControl });
    }
    for (const original of runs) {
      const known = [...this.pendingControls.values()].filter(row => row.conversationId === next.conversation.id && row.runId === original.id);
      if (!known.length && !(discover && ['paused', 'pausing', 'cancel_requested'].includes(original.state))) continue;
      const body = object(await this.http.request('GET', `/runtime/runs/${original.id}/inputs`));
      this.current(epoch); if (view !== this.view || readVersion !== this.readVersion) return;
      if (!Array.isArray(body.inputs)) throw new PersonalRuntimeError('原操作回执暂时无法核对，请重新读取。');
      const inputs = body.inputs.map(object).filter(input => input.runId === original.id && typeof input.messageId === 'string' && UUID.test(input.messageId) && ['pause', 'resume', 'cancel'].includes(String(input.kind)));
      if (discover) {
        const latest = inputs.at(-1);
        if (latest && (latest.receipt === 'received' || latest.kind === 'resume' && latest.receipt === 'applied' && original.state === 'paused') && !this.pendingControls.has(latest.messageId as string)) this.pendingControls.set(latest.messageId as string, { conversationId: next.conversation.id, runId: original.id, messageId: latest.messageId as string, kind: latest.kind as PersonalControlKind, baselineRevision: original.revision, reads: 0 });
      }
      for (const pending of [...this.pendingControls.values()].filter(row => row.conversationId === next.conversation.id && row.runId === original.id)) {
        if (!known.includes(pending)) pending.reads++;
        const receipt = inputs.find(input => input.messageId === pending.messageId && input.kind === pending.kind);
        const resumeOutstanding = pending.kind === 'resume' && original.state === 'interrupted' && !['applied', 'rejected', 'superseded'].includes(String(receipt?.receipt ?? ''));
        const terminal = ['succeeded', 'failed', 'cancelled', 'interrupted'].includes(original.state) && !resumeOutstanding;
        const advanced = typeof original.revision === 'number' && typeof pending.baselineRevision === 'number' && original.revision > pending.baselineRevision;
        const target = pending.kind === 'resume' ? !['paused', 'pausing'].includes(original.state) || advanced : pending.kind === 'pause' ? original.state === 'paused' : ['cancel_requested', 'cancelled'].includes(original.state);
        if (terminal || receipt?.receipt === 'rejected' || receipt?.receipt === 'superseded' || receipt?.receipt === 'applied' && (target || /^(MAX_STEPS_REACHED|BUDGET_BLOCKED)/.test(original.reason ?? ''))) {
          this.pendingControls.delete(pending.messageId);
          if (receipt?.receipt === 'rejected' || receipt?.receipt === 'superseded') this.publish({ error: '原操作没有生效，请核对当前运行和执行经过。' });
        } else if (pending.reads >= 20) this.publish({ error: unknownControl });
      }
    }
    this.savePointer();
  }
  refresh = async () => {
    if (this.snapshot.refreshing) return;
    const epoch = this.epoch;
    this.publish({ refreshing: true, error: null });
    try { await this.readCurrent(true); }
    catch { /* Error is reflected without replaying an effect. */ }
    finally { if (!this.disposed && epoch === this.epoch) { this.publish({ refreshing: false }); this.schedule(); } }
  };
  private beginMutation() {
    if (this.disposed) throw new PersonalRuntimeError(changedAccount);
    if (this.snapshot.loading) throw new PersonalRuntimeError('对话正在读取，请稍候。');
    if (this.mutation) throw new PersonalRuntimeError('上一项操作还在核对，请稍候。');
    this.mutation = true; this.publish({ working: true, error: null }); return this.epoch;
  }
  private endMutation(epoch: number) { this.mutation = false; if (!this.disposed && epoch === this.epoch) { this.publish({ working: false }); this.schedule(); } }
  private setPending(pending: PersonalPendingSubmission | null) {
    if (pending) this.pendingSubmissions.set(pending.conversationId, pending);
    else if (this.snapshot.currentConversationId) this.pendingSubmissions.delete(this.snapshot.currentConversationId);
    this.publish({ unknownSubmission: this.snapshot.currentConversationId ? this.pendingSubmissions.get(this.snapshot.currentConversationId) ?? null : null, unresolvedSubmissions: [...this.pendingSubmissions.values()] }); this.savePointer();
  }
  private async createConversation(epoch: number): Promise<string> {
    const conversationId = this.nextId();
    this.publish({ currentConversationId: conversationId, detail: null, events: {}, pendingRunIds: [], unknownSubmission: null }); this.view++; this.readVersion++;
    this.setPending({ kind: 'conversation', conversationId });
    try {
      const body = object(await this.http.request('POST', ROOT, { id: conversationId })); this.current(epoch);
      const head = conversation(body.conversation);
      if (head.id !== conversationId) throw new PersonalRuntimeError('新对话编号无法核对，请查询原对话。');
      this.acceptDetail({ conversation: head, turns: [] }); this.setPending(null);
      return conversationId;
    } catch (error) {
      this.current(epoch);
      if (!ambiguous(error)) this.setPending(null);
      else { await this.readCurrent(false).catch(() => undefined); this.current(epoch); if (this.snapshot.detail?.conversation.id === conversationId) return conversationId; }
      throw new PersonalRuntimeError(ambiguous(error) ? unknownMessage : errorText(error, '新对话没有建立，请稍后再试。'));
    }
  }
  newConversation = async () => {
    const epoch = this.beginMutation();
    try { await this.createConversation(epoch); }
    catch (error) { if (!this.disposed && epoch === this.epoch) this.publish({ error: errorText(error, '新对话没有建立，请重新读取。') }); throw error; }
    finally { this.endMutation(epoch); }
  };
  send = async (message: PersonalRuntimeMessage) => {
    const text = message.text.trim();
    if (!text || Array.from(text).length > 4000) throw new PersonalRuntimeError('请填写不超过 4000 字的请求。');
    if (message.scope) { id(message.scope.projectId); if (message.scope.branchId) id(message.scope.branchId); if (message.scope.targetObjectId) id(message.scope.targetObjectId); }
    if (this.snapshot.unknownSubmission?.conversationId === this.snapshot.currentConversationId) throw new PersonalRuntimeError(unknownMessage);
    if (this.snapshot.detail?.turns.some(personalTurnActive)) throw new PersonalRuntimeError('当前对话还在处理，请先查看进度或新建对话。');
    const epoch = this.beginMutation();
    try {
      const conversationId = this.snapshot.currentConversationId ?? await this.createConversation(epoch);
      this.current(epoch);
      const turnId = this.nextId(), runId = this.nextId();
      this.setPending({ kind: 'message', conversationId, turnId, runId });
      try {
        const body = object(await this.http.request('POST', `${ROOT}/${conversationId}/messages`, { id: turnId, runId, text, ...(message.scope ?? {}), useMemories: message.useMemories !== false }));
        this.current(epoch); const accepted = turn(body.turn);
        if (accepted.id !== turnId || accepted.run.id !== runId) throw new PersonalRuntimeError('原请求编号无法核对，请查询原对话。');
        this.readVersion++; this.setPending(null);
        if (this.snapshot.currentConversationId === conversationId && this.snapshot.detail) this.acceptDetail({ ...this.snapshot.detail, turns: [...this.snapshot.detail.turns.filter(row => row.id !== accepted.id), accepted] });
      } catch (error) {
        this.current(epoch);
        if (!ambiguous(error)) this.setPending(null);
        else { await this.readCurrent(false).catch(() => undefined); this.current(epoch); if (!this.snapshot.unknownSubmission) return; }
        throw new PersonalRuntimeError(ambiguous(error) ? unknownMessage : errorText(error, '请求没有被接收，请检查范围后再试。'));
      }
    } catch (error) { if (!this.disposed && epoch === this.epoch) this.publish({ error: errorText(error, '请求没有完成，请核对原记录。') }); throw error; }
    finally { this.endMutation(epoch); }
  };
  controlRun = async (turnId: string, kind: 'pause' | 'resume' | 'cancel', childRunId?: string) => {
    const selected = this.snapshot.detail?.turns.find(row => row.id === turnId);
    const original = childRunId ? selected?.proposals.find(row => row.childRun?.id === childRunId)?.childRun : selected?.run;
    if (!original) throw new PersonalRuntimeError('原运行不在当前对话中，请重新读取。');
    if (kind === 'resume' && original.state === 'waiting_external') throw new PersonalRuntimeError('原执行需要先核对，不能直接重新派发。');
    if ([...this.pendingControls.values()].some(row => row.runId === original.id && row.kind === kind)) throw new PersonalRuntimeError('原操作还在核对，请先重新读取回执。');
    const messageId = this.nextId(), conversationId = this.snapshot.currentConversationId!, intentEpoch = this.epoch;
    await this.command(async () => {
      this.pendingControls.set(messageId, { conversationId, runId: original.id, messageId, kind, baselineRevision: original.revision, reads: 0 });
      this.publish({ pendingRunIds: this.controlRunIds(conversationId) }); this.savePointer();
      try { return await this.http.request('POST', `/runtime/runs/${original.id}/inputs`, { messageId, kind, expectedPlanRevision: original.planRevision }); }
      catch (error) { if (!this.disposed && intentEpoch === this.epoch && !ambiguous(error)) { this.pendingControls.delete(messageId); this.publish({ pendingRunIds: this.controlRunIds(conversationId) }); this.savePointer(); } throw error; }
    });
  };
  reviewProposal = async (turnId: string, proposalId: string, decision: 'confirm' | 'reject') => {
    const proposal = this.snapshot.detail?.turns.find(row => row.id === turnId)?.proposals.find(row => row.id === proposalId);
    const conversationId = this.snapshot.currentConversationId;
    if (!proposal || !conversationId || proposal.state !== 'pending') throw new PersonalRuntimeError('这份提案已改变，请重新读取后审阅。');
    if (this.snapshot.unknownSubmission?.conversationId === conversationId) throw new PersonalRuntimeError(unknownMessage);
    if (decision === 'confirm' && !personalImageQuote(proposal)) throw new PersonalRuntimeError('原提案缺少完整费用报价，请重新提出图片请求。这次不会开始制作。');
    const messageId = this.nextId(), intentEpoch = this.epoch;
    await this.command(async () => {
      this.setPending({ kind: 'proposal', conversationId, turnId, runId: proposal.childRunId, proposalId, messageId, decision });
      try { return await this.http.request('POST', `${ROOT}/${conversationId}/proposals/${proposalId}/${decision}`, { messageId, expectedRevision: proposal.revision, ...(decision === 'confirm' ? { quoteToken: proposal.quoteToken } : {}) }); }
      catch (error) { if (!this.disposed && intentEpoch === this.epoch && !ambiguous(error)) this.setPending(null); throw error; }
    });
  };
  private async command(write: () => Promise<unknown>) {
    const epoch = this.beginMutation();
    try { await write(); this.current(epoch); await this.readCurrent(true); }
    catch (error) { if (!this.disposed && epoch === this.epoch) { this.publish({ error: errorText(error, '操作回执尚未核实，请重新读取原任务。没有自动重试。') }); await this.readCurrent(false).catch(() => undefined); } throw error; }
    finally { this.endMutation(epoch); }
  }
  loadEvents = async (runId: string) => {
    const valid = this.snapshot.detail?.turns.some(row => row.run.id === runId || row.proposals.some(proposal => proposal.childRun?.id === runId));
    if (!valid) throw new PersonalRuntimeError('原运行不在当前对话中。');
    const epoch = this.epoch, view = this.view;
    const previous = this.snapshot.events[runId] ?? [], after = previous.at(-1)?.seq ?? 0;
    try {
      const body = object(await this.http.request('GET', `/runtime/runs/${runId}/events?after=${after}`)); this.current(epoch);
      if (view !== this.view || !Array.isArray(body.events)) return;
      const bySequence = new Map(previous.map(event => [event.seq, event]));
      for (const value of body.events) { const event = object(value); if (event.runId === runId && Number.isSafeInteger(event.seq) && typeof event.eventType === 'string') bySequence.set(event.seq as number, event as PersonalRunEvent); }
      this.publish({ events: { ...this.snapshot.events, [runId]: [...bySequence.values()].sort((a, b) => a.seq - b.seq) } });
    } catch (error) { if (!this.disposed && epoch === this.epoch && view === this.view) this.publish({ error: errorText(error, '执行经过暂时没有读出来，请稍后再查。') }); }
  };
}

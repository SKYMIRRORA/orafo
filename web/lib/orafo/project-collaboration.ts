import { api, OrafoApiError, type Http } from './http';
import { cacheScopeKey, cacheScopeNamespace, type CacheScope } from './cache/scope';
import { getSessionScope } from './session-scope';
import { BrowserSlotLockUnavailable, requireBrowserSlotLock } from './browser-slot-lock';
import { browserOperationSlots, BrowserOperationSlotUnavailable, type BrowserOperationSlots } from './browser-operation-slots';
import type { Snapshot } from './types';

export type TeamRef = { kind: 'entity' | 'scriptDocument' | 'take' | 'asset' | 'clip'; id: string; revision: number; sha256?: string };
export type TeamExecutionRef = { planId: string; taskId: string; generation: number };
export type TeamExecutionSummary = TeamExecutionRef & { actorId: string; profile: string; role: string; name: string; state: string; runId?: string; available: boolean };
export type TeamExecutionPlan = { planId: string; actorId: string; profile: string; state: string; tasks: { taskId: string; role: string; name: string; generation: number; runId: string; state: string }[] };
export type TeamMember = { id: string; name: string; role: string };
export type TeamSubmission = { id: string; submittedBy: string; refs: TeamRef[]; note: string; roundId: string; reviewStatus: string; decisions: { reviewerId: string; decision: string }[]; current: boolean; used: boolean; usageIds: string[] };
export type TeamItem = { id: string; revision: number; cycle: number; title: string; goal: string; createdBy: string; assigneeId: string; reviewerIds: string[]; targets: TeamRef[]; protected: TeamRef[]; dependsOn: string[]; dueDate: string; completion: 'reviewed' | 'used'; acceptance: string; state: string; blockedReason?: string; cancelled: boolean; submission?: TeamSubmission; executions: TeamExecutionSummary[] };
export type TeamCoverage = { limit: number; returned: number; truncated: boolean };
export type TeamSnapshot = { projectId: string; branchId: string; items: TeamItem[]; members: TeamMember[]; coverage: TeamCoverage; sharingBoundary: string };
export type TeamAction = 'create' | 'accept' | 'decline' | 'reassign' | 'submit' | 'decide' | 'cancel' | 'bindExecution';
export type TeamCommand = { commandId: string; branchId: string; action: TeamAction; itemId?: string; expectedRevision: number; title?: string; goal?: string; assigneeId?: string; reviewerIds?: string[]; targets?: TeamRef[]; protected?: TeamRef[]; dueDate?: string; dependsOn?: string[]; completion?: 'reviewed' | 'used'; submission?: { refs: TeamRef[]; note?: string }; decision?: 'approved' | 'changes_requested'; note?: string; execution?: TeamExecutionRef };
export type TeamReceipt = { commandId: string; workspaceId: string; projectId: string; branchId: string; action: TeamAction; actorId: string; requestHash: string; expectedRevision: number; item: TeamItem; eventId: number; replayed: boolean };
export type TeamScope = { projectId: string; branchId: string };
export type TeamPending = { version: 1; namespace: string; cacheKey: string; workspaceId: string; actorId: string; projectId: string; branchId: string; commandId: string; action: TeamAction; itemId?: string; expectedRevision: number; requestHash: string };
export type TeamReferenceOption = { key: string; label: string; ref: TeamRef };

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const HASH = /^[0-9a-f]{64}$/;
const ACTIONS = new Set<TeamAction>(['create', 'accept', 'decline', 'reassign', 'submit', 'decide', 'cancel', 'bindExecution']);
const KINDS = new Set(['entity', 'scriptDocument', 'take', 'asset', 'clip']);
const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v);
const positive = (v: unknown): v is number => Number.isSafeInteger(v) && Number(v) > 0;
const invalid = () => new Error('事项回执的身份或版本无法核对，请保留原操作编号。');
const changed = () => new Error('账号、工作室或项目已变化，请回原范围读取原操作。');
const persisted = () => new Error('原操作编号没有可靠保存在本机，没有发送；请保留当前输入。');
export const TEAM_STATE: Record<string, string> = { pending: '待接收', accepted: '进行中', declined: '已退回', review: '待审核', changes_requested: '需修改', awaiting_use: '待使用', completed: '已完成', blocked: '受阻', cancelled: '已取消' };
export const teamRefKey = (ref: TeamRef) => `${ref.kind}:${ref.id}:${ref.revision}:${ref.sha256 || ''}`;
export function validTeamRef(value: unknown): value is TeamRef { return object(value) && KINDS.has(String(value.kind)) && typeof value.id === 'string' && UUID.test(value.id) && positive(value.revision) && (value.sha256 === undefined || typeof value.sha256 === 'string' && HASH.test(value.sha256)); }
function refs(value: unknown): value is TeamRef[] { return Array.isArray(value) && value.length <= 30 && value.every(validTeamRef); }
function validTeamItem(value: unknown): value is TeamItem {
  if (!object(value) || typeof value.id !== 'string' || !UUID.test(value.id) || !positive(value.revision) || typeof value.title !== 'string' || typeof value.goal !== 'string' || typeof value.assigneeId !== 'string' || !Array.isArray(value.reviewerIds) || !Array.isArray(value.dependsOn) || !Array.isArray(value.executions) || !refs(value.targets) || !refs(value.protected) || typeof value.state !== 'string') return false;
  return !value.submission || object(value.submission) && refs(value.submission.refs) && Array.isArray(value.submission.decisions) && Array.isArray(value.submission.usageIds);
}
function checkScope(scope: TeamScope) { if (!UUID.test(scope.projectId) || !UUID.test(scope.branchId)) throw changed(); }
export function parseTeamSnapshot(value: unknown, scope: TeamScope): TeamSnapshot {
  if (!object(value) || value.projectId !== scope.projectId || value.branchId !== scope.branchId || !Array.isArray(value.items) || !value.items.every(validTeamItem) || !Array.isArray(value.members) || value.members.some(v => !object(v) || typeof v.id !== 'string' || !UUID.test(v.id) || typeof v.name !== 'string' || typeof v.role !== 'string') || !object(value.coverage) || typeof value.coverage.truncated !== 'boolean') throw invalid();
  return value as TeamSnapshot;
}
export async function readProjectTeam(scope: TeamScope, http: Pick<Http, 'request'> = api) {
  checkScope(scope); return parseTeamSnapshot(await http.request('GET', `/projects/${scope.projectId}/team?${new URLSearchParams({ branchId: scope.branchId })}`), scope);
}
export async function readProjectTeamExecutions(scope: TeamScope, http: Pick<Http, 'request'> = api) {
  checkScope(scope); const value = await http.request<unknown>('GET', `/projects/${scope.projectId}/team/executions?${new URLSearchParams({ branchId: scope.branchId })}`);
  if (!object(value) || !Array.isArray(value.plans) || value.plans.some(row => !object(row) || typeof row.planId !== 'string' || typeof row.actorId !== 'string' || typeof row.state !== 'string' || !Array.isArray(row.tasks) || row.tasks.some(task => !object(task) || typeof task.taskId !== 'string' || !positive(task.generation) || typeof task.state !== 'string')) || !object(value.coverage)) throw invalid();
  return value as { plans: TeamExecutionPlan[]; coverage: TeamCoverage };
}

/** Only saved project objects appear; private Run payloads are never submission options. */
export function teamReferenceOptions(snapshot: Snapshot): TeamReferenceOption[] {
  const options: TeamReferenceOption[] = [], add = (ref: TeamRef, label: string) => { if (validTeamRef(ref) && !options.some(row => row.key === teamRefKey(ref))) options.push({ key: teamRefKey(ref), label, ref }); };
  for (const entity of snapshot.entities) add({ kind: 'entity', id: entity.id, revision: entity.revision }, entity.title || '未命名内容');
  for (const script of snapshot.scripts ?? []) { const revision = (script as { revision?: number }).revision; if (revision) add({ kind: 'scriptDocument', id: script.id, revision }, '正式剧本文档'); }
  for (const take of snapshot.takes) add({ kind: 'take', id: take.id, revision: take.revision }, `${snapshot.entities.find(row => row.id === take.entityId)?.title || '内容'}的素材候选${take.selected ? '（已选）' : ''}`);
  for (const asset of snapshot.assets) if (asset.sha256 && HASH.test(asset.sha256)) add({ kind: 'asset', id: asset.id, revision: 1, sha256: asset.sha256 }, asset.name || '正式素材');
  for (const clip of snapshot.clips ?? []) add({ kind: 'clip', id: clip.id, revision: clip.revision }, `${snapshot.entities.find(row => row.id === clip.entityId)?.title || '时间线'}片段`);
  return options;
}
export function teamNeedsMe(item: TeamItem, userId: string) {
  return !item.cancelled && item.state !== 'completed' && (item.assigneeId === userId || item.createdBy === userId || item.reviewerIds.includes(userId) && item.state === 'review');
}
export function teamSelectionStale(item: TeamItem, revision: number, roundId: string) { return item.revision !== revision || (item.submission?.roundId || '') !== roundId; }

/** Match the typed Go JSON field order and omitempty behavior before hashing. */
export function typedTeamCommand(value: TeamCommand): TeamCommand {
  if (!UUID.test(value.commandId) || !UUID.test(value.branchId) || !ACTIONS.has(value.action) || !Number.isSafeInteger(value.expectedRevision) || value.expectedRevision < 0 || value.action !== 'create' && (!value.itemId || !UUID.test(value.itemId) || value.expectedRevision < 1)) throw new Error('事项操作身份或版本无效，没有发送。');
  const ref = (r: TeamRef): TeamRef => { if (!validTeamRef(r)) throw new Error('请重新读取并选择当前正式成果。'); return { kind: r.kind, id: r.id, revision: r.revision, ...(r.sha256 ? { sha256: r.sha256 } : {}) }; };
  return { commandId: value.commandId, branchId: value.branchId, action: value.action,
    ...(value.itemId ? { itemId: value.itemId } : {}), expectedRevision: value.expectedRevision,
    ...(value.title ? { title: value.title } : {}), ...(value.goal ? { goal: value.goal } : {}), ...(value.assigneeId ? { assigneeId: value.assigneeId } : {}),
    ...(value.reviewerIds?.length ? { reviewerIds: [...value.reviewerIds] } : {}), ...(value.targets?.length ? { targets: value.targets.map(ref) } : {}), ...(value.protected?.length ? { protected: value.protected.map(ref) } : {}),
    ...(value.dueDate ? { dueDate: value.dueDate } : {}), ...(value.dependsOn?.length ? { dependsOn: [...value.dependsOn] } : {}), ...(value.completion ? { completion: value.completion } : {}),
    ...(value.submission ? { submission: { refs: value.submission.refs.map(ref), ...(value.submission.note ? { note: value.submission.note } : {}) } } : {}), ...(value.decision ? { decision: value.decision } : {}), ...(value.note ? { note: value.note } : {}),
    ...(value.execution ? { execution: { planId: value.execution.planId, taskId: value.execution.taskId, generation: value.execution.generation } } : {}) };
}
export async function teamCommandHash(command: TeamCommand) {
  if (!globalThis.crypto?.subtle) throw new Error('当前浏览器无法核对原操作摘要，没有发送；请在安全连接中继续。');
  const typed = typedTeamCommand(command), json = JSON.stringify(typed).replace(/[<>&\u2028\u2029]/gu, value => `\\u${value.charCodeAt(0).toString(16).padStart(4, '0')}`);
  const hash = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(json));
  return { command: typed, requestHash: Array.from(new Uint8Array(hash), n => n.toString(16).padStart(2, '0')).join('') };
}
export const teamJournalKey = (scope: CacheScope, project: TeamScope) => `orafo:project-team-command:v1:${cacheScopeNamespace(scope)}:${project.projectId}:${project.branchId}`;
export const TEAM_COMMAND_NOTICE = 'orafo:project-team-command';

export class TeamCommandJournal {
  constructor(private readonly deps: { getScope: () => CacheScope | null; project: TeamScope; storage?: Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>; slots?: BrowserOperationSlots; http?: Pick<Http, 'request'>; notify?: () => void }) {}
  private bind() {
    checkScope(this.deps.project); const scope = this.deps.getScope(), current = getSessionScope();
    if (!scope || current.phase !== 'active' || current.identity !== `${scope.workspaceId}:${scope.actorId}`) throw changed();
    return { scope, key: teamJournalKey(scope, this.deps.project), cacheKey: cacheScopeKey(scope), generation: current.generation };
  }
  private current(binding: ReturnType<TeamCommandJournal['bind']>) { const now = this.bind(); if (now.key !== binding.key || now.cacheKey !== binding.cacheKey || now.generation !== binding.generation) throw changed(); }
  private storage() { return this.deps.storage ?? localStorage; }
  private slots() { return this.deps.slots ?? browserOperationSlots; }
  private notify() { this.deps.notify?.(); if (!this.deps.notify && typeof window !== 'undefined') window.dispatchEvent(new Event(TEAM_COMMAND_NOTICE)); }
  private legacy(b: ReturnType<TeamCommandJournal['bind']>) { try { return this.storage().getItem(b.key); } catch { throw persisted(); } }
  private parse(raw: string | null, b: ReturnType<TeamCommandJournal['bind']>): TeamPending | null {
    if (raw === null) return null;
    let v: unknown; try { v = JSON.parse(raw); } catch { throw invalid(); }
    // A membership revision cannot grant replay rights. It may, however, read
    // metadata under today's server authorization to settle its original ID.
    if (!object(v) || v.version !== 1 || v.namespace !== cacheScopeNamespace(b.scope) || typeof v.cacheKey !== 'string' || v.projectId !== this.deps.project.projectId || v.branchId !== this.deps.project.branchId || v.workspaceId !== b.scope.workspaceId || v.actorId !== b.scope.actorId || typeof v.commandId !== 'string' || !UUID.test(v.commandId) || !ACTIONS.has(v.action as TeamAction) || typeof v.requestHash !== 'string' || !HASH.test(v.requestHash) || !Number.isSafeInteger(v.expectedRevision)) throw invalid();
    return v as TeamPending;
  }
  private project(b: ReturnType<TeamCommandJournal['bind']>, raw: string | null) {
    // The committed IDB slot owns the pointer. Preserve an old unknown verbatim;
    // this optional projection only supports GET recovery if IDB later fails.
    try { this.storage().setItem(b.key + ':idb-projection:v1', JSON.stringify({ version: 1, raw })); } catch { /* optional projection */ }
    this.notify();
  }
  private fallback(b: ReturnType<TeamCommandJournal['bind']>) {
    let projection: string | null;
    try { projection = this.storage().getItem(b.key + ':idb-projection:v1'); } catch { throw persisted(); }
    if (projection !== null) {
      let value: unknown; try { value = JSON.parse(projection); } catch { throw invalid(); }
      if (!object(value) || value.version !== 1 || Object.keys(value).length !== 2 || value.raw !== null && typeof value.raw !== 'string') throw invalid();
      const legacy = this.legacy(b);
      if (legacy !== null && legacy !== value.raw) throw new Error('旧协作操作与当前本机投影不一致，两个原编号均保留待核对；没有发送或清除。');
      if (value.raw === null) throw new BrowserOperationSlotUnavailable();
      return this.parse(value.raw, b);
    }
    const entry = this.parse(this.legacy(b), b); if (!entry) throw new BrowserOperationSlotUnavailable(); return entry;
  }
  async read(): Promise<TeamPending | null> {
    const b = this.bind();
    try {
      const snapshot = await this.slots().read(b.key, () => this.current(b)); this.current(b);
      return this.parse(snapshot.initialized ? snapshot.raw : this.legacy(b), b);
    } catch (cause) { this.current(b); if (cause instanceof BrowserOperationSlotUnavailable) return this.fallback(b); throw cause; }
  }
  private locked<T>(b: ReturnType<TeamCommandJournal['bind']>, action: () => Promise<T> | T) {
    let entered = false;
    return requireBrowserSlotLock().request(b.key, { mode: 'exclusive' }, lock => { entered = true; if (!lock || lock.name !== b.key || lock.mode !== 'exclusive') throw new BrowserSlotLockUnavailable(); this.current(b); return action(); }).catch(cause => { if (!entered) throw new BrowserSlotLockUnavailable(); throw cause; });
  }
  private async clear(entry: TeamPending, b: ReturnType<TeamCommandJournal['bind']>) {
    return this.locked(b, async () => {
      const raw = JSON.stringify(entry), current = () => this.current(b), snapshot = await this.slots().read(b.key, current);
      if (snapshot.initialized ? snapshot.raw !== raw : this.legacy(b) !== raw) throw invalid();
      if (!await this.slots().compareAndSet(b.key, snapshot, null, current)) throw invalid();
      this.project(b, null);
    });
  }
  private verify(value: unknown, entry: TeamPending): TeamReceipt {
    if (!object(value) || value.commandId !== entry.commandId || value.projectId !== entry.projectId || value.branchId !== entry.branchId || value.workspaceId !== entry.workspaceId || value.actorId !== entry.actorId || value.action !== entry.action || value.requestHash !== entry.requestHash || value.expectedRevision !== entry.expectedRevision || !validTeamItem(value.item) || entry.itemId && value.item.id !== entry.itemId) throw invalid();
    return value as TeamReceipt;
  }
  private async prepare(command: TeamCommand) {
    requireBrowserSlotLock();
    const b = this.bind(), typed = await teamCommandHash(command); this.current(b);
    if (typed.command.branchId !== this.deps.project.branchId) throw changed();
    return this.locked(b, async () => {
      const current = () => this.current(b), snapshot = await this.slots().read(b.key, current), legacy = snapshot.initialized ? null : this.legacy(b);
      if (this.parse(snapshot.initialized ? snapshot.raw : legacy, b)) {
        if (!snapshot.initialized) { if (!await this.slots().compareAndSet(b.key, snapshot, legacy, current)) throw invalid(); this.project(b, legacy); }
        throw new Error('请先读取上一次操作的原回执，原输入已保留。');
      }
      const entry: TeamPending = { version: 1, namespace: cacheScopeNamespace(b.scope), cacheKey: b.cacheKey, workspaceId: b.scope.workspaceId, actorId: b.scope.actorId, ...this.deps.project, commandId: command.commandId, action: command.action, ...(command.itemId ? { itemId: command.itemId } : {}), expectedRevision: command.expectedRevision, requestHash: typed.requestHash };
      if (!await this.slots().compareAndSet(b.key, snapshot, JSON.stringify(entry), current)) throw invalid();
      this.project(b, JSON.stringify(entry)); this.current(b); return { b, typed, entry };
    });
  }
  async execute(command: TeamCommand): Promise<TeamReceipt> {
    const { b, typed, entry } = await this.prepare(command);
    try { this.current(b); const receipt = this.verify(await (this.deps.http ?? api).request('POST', `/projects/${entry.projectId}/team/commands`, typed.command, undefined, { keepalive: true }), entry); this.current(b); await this.clear(entry, b); return receipt; }
    catch (error) { this.current(b); if (error instanceof OrafoApiError && [400, 403, 409].includes(error.status) && error.code !== 'auth_scope_changed') await this.clear(entry, b); throw error; }
  }
  async recover(): Promise<TeamReceipt & { localPendingRetained: boolean }> {
    const b = this.bind(), entry = await this.read(); this.current(b); if (!entry) throw new Error('没有待核的原操作。');
    const receipt = this.verify(await (this.deps.http ?? api).request('GET', `/projects/${entry.projectId}/team/commands/${entry.commandId}?${new URLSearchParams({ branchId: entry.branchId })}`), entry); this.current(b);
    let localPendingRetained = false;
    try { await this.clear(entry, b); } catch (cause) { this.current(b); if (cause instanceof BrowserSlotLockUnavailable || cause instanceof BrowserOperationSlotUnavailable) localPendingRetained = true; else throw cause; }
    this.current(b); return { ...receipt, localPendingRetained };
  }
}

export type TeamFormDraft = { title: string; goal: string; assigneeId: string; reviewerIds: string[]; targetKeys: string[]; protectedKeys: string[]; dueDate: string; dependsOn: string[]; completion: 'reviewed' | 'used'; note: string; submissionKeys: string[]; reassignId: string; reassignFor: string; reassignTargetKeys: string[]; reassignProtectedKeys: string[]; reassignReviewerIds: string[]; selectedId: string; selectedRevision: number; selectedRoundId: string; creating: boolean };
export const emptyTeamFormDraft = (): TeamFormDraft => ({ title: '', goal: '', assigneeId: '', reviewerIds: [], targetKeys: [], protectedKeys: [], dueDate: '', dependsOn: [], completion: 'reviewed', note: '', submissionKeys: [], reassignId: '', reassignFor: '', reassignTargetKeys: [], reassignProtectedKeys: [], reassignReviewerIds: [], selectedId: '', selectedRevision: 0, selectedRoundId: '', creating: false });
export function parseTeamFormDraft(v: unknown): TeamFormDraft | null {
  if (!object(v) || ['title','goal','assigneeId','dueDate','note','reassignId','selectedId'].some(key => typeof v[key] !== 'string' || String(v[key]).length > 10000) || ['reviewerIds','targetKeys','protectedKeys','dependsOn','submissionKeys'].some(key => !Array.isArray(v[key]) || (v[key] as unknown[]).length > 30 || (v[key] as unknown[]).some(row => typeof row !== 'string')) || !['reviewed','used'].includes(String(v.completion)) || typeof v.creating !== 'boolean') return null;
  if (v.reassignFor !== undefined && typeof v.reassignFor !== 'string' || ['reassignTargetKeys','reassignProtectedKeys','reassignReviewerIds'].some(key => v[key] !== undefined && (!Array.isArray(v[key]) || (v[key] as unknown[]).length > 30 || (v[key] as unknown[]).some(row => typeof row !== 'string')))) return null;
  if (v.selectedRevision !== undefined && (!Number.isSafeInteger(v.selectedRevision) || Number(v.selectedRevision) < 0) || v.selectedRoundId !== undefined && typeof v.selectedRoundId !== 'string') return null;
  return { ...emptyTeamFormDraft(), ...v } as TeamFormDraft;
}

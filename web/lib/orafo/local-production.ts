import { createHttp, OrafoApiError, type Http, type Method } from '@/lib/orafo/http';
import { shownError } from '@/lib/orafo/shown-error';
import { cacheScopeKey, cacheScopeNamespace, type CacheScope } from '@/lib/orafo/cache/scope';
import { getSessionScope, suspendSessionScope } from '@/lib/orafo/session-scope';
import { requireBrowserSlotLock, BrowserSlotLockUnavailable } from '@/lib/orafo/browser-slot-lock';
import { browserOperationSlots, BrowserOperationSlotUnavailable, type BrowserOperationSlots } from '@/lib/orafo/browser-operation-slots';
import { isTextNode } from '@/lib/orafo/node-studio';
import { snapshotToProject } from '@/lib/orafo/mapping';
import { assessLocalProductionAcceptance } from '@/lib/orafo/artifact-objective-check-honesty';
import {
  gateAcceptanceWithEvidenceConsistency,
  productionReceiptFromLocalArtifact,
  type P1FReviewEvidenceSource,
} from '@/lib/orafo/production-receipt-evidence-source-honesty';
import type { Snapshot } from '@/lib/orafo/types';

export type LocalProject = { projectId: string; branchId: string };
export type LocalTaskPin = { planId: string; taskId: string; generation: number; runId: string };
export type LocalSources = { noteId: string; noteRevision: number; takeId: string; takeRevision: number; assetId: string; assetSHA256: string; imageTargetId: string; imageTargetRevision: number };
type Budget = { maxSteps: number; maxImages: number; maxAudio: number; maxVideos: number; maxOutputTokens: number; maxDurationSeconds: number };
type LocalSpec = { localId: string; roleId: string; roleRevision: number; recipe: 'text.prepare' | 'asset.inspect'; targetObjectId: string; sourceAssetId?: string; goal: string; dependsOn: string[]; requiresReview: boolean; budget: Budget };
export type LocalTask = { id: string; planId: string; revision: number; generation: number; runId: string; state: string; reason?: string; spec: LocalSpec; frozen: { objectId: string; objectRevision: number; title: string; content: string; asset?: Record<string, unknown> } };
export type LocalArtifact = { id: string; taskId: string; generation: number; runId: string; refs: string[]; report: Record<string, unknown>; checks: string[]; contractPassed: boolean; disposition: string };
export type LocalPlan = { id: string; runId: string; revision: number; state: string; reason?: string; scope: { workspaceId: string; actorId: string; projectId: string; branchId: string; objectIds?: string[] }; tasks: LocalTask[]; artifacts: LocalArtifact[]; inputs: unknown[]; spec: { goal: string; maxConcurrent: number; budget: Budget; tasks: LocalSpec[] } };
type CreateBody = LocalProject & { requestId: string; objectIds: string[]; spec: LocalPlan['spec'] };
type AcceptBody = { messageId: string; kind: 'accept'; taskIds: string[]; expectedPlanRevision: number; expectedTaskRevisions: Record<string, number>; text: string; changes?: Record<string, unknown> | null; returns?: Record<string, unknown> | null };
export type LocalPending = { version: 1; namespace: string; cacheKey: string; workspaceId: string; actorId: string; projectId: string; branchId: string; kind: 'create' | 'accept'; id: string; planId: string; request: CreateBody | AcceptBody; sources?: LocalSources; task?: LocalTaskPin; artifactIds?: string[] };
export type LocalTaskView = { task: LocalTask; artifact?: LocalArtifact; text?: string; image?: Blob; error?: string };
export type LocalInspection = { plan: LocalPlan; tasks: LocalTaskView[] };
export type LocalOperationResult = { plan: LocalPlan; status: 'created' | 'received' | 'applied' | 'rejected'; sourceChanged?: boolean; pendingRetained: boolean; reason?: string };

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i, HASH = /^[0-9a-f]{64}$/;
const obj = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value);
const id = (value: unknown): value is string => typeof value === 'string' && UUID.test(value);
const positive = (value: unknown): value is number => Number.isSafeInteger(value) && Number(value) > 0;
const ordered = (value: unknown): unknown => Array.isArray(value) ? value.map(ordered) : obj(value) ? Object.fromEntries(Object.keys(value).sort().map(key => [key, ordered(value[key])])) : value;
const equal = (a: unknown, b: unknown) => JSON.stringify(ordered(a)) === JSON.stringify(ordered(b));
const onlyKeys = (value: Record<string, unknown>, keys: string[]) => Object.keys(value).every(key => keys.includes(key));
const controlMap = (value: unknown): Record<string, unknown> => { if (value == null) return {}; if (!obj(value)) throw mismatch(); return value; };
const mismatch = () => new Error('原任务、账号或固定版本无法核对。原编号保留，没有重新提交。');
const changed = () => new Error('账号、工作室或工程已变化，请回原范围核对原任务。');
const pendingError = () => new Error('请先读取上一次本地工具操作的原回执，没有再次提交。');
const budget = (steps: number): Budget => ({ maxSteps: steps, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens: 256 * steps, maxDurationSeconds: 1800 });
export const LOCAL_PRODUCTION_NOTICE = 'orafo:local-production-operation';
export const localProductionKey = (scope: CacheScope, project: LocalProject) => `orafo:local-production:v1:${cacheScopeNamespace(scope)}:${project.projectId}:${project.branchId}`;
function validSources(value: unknown): value is LocalSources { return obj(value) && ['noteId', 'takeId', 'assetId', 'imageTargetId'].every(key => id(value[key])) && ['noteRevision', 'takeRevision', 'imageTargetRevision'].every(key => positive(value[key])) && typeof value.assetSHA256 === 'string' && HASH.test(value.assetSHA256); }

/** Generic local tools read creative_entities.content, never a second copy of a canonical document. */
function plainLocalContent(content: unknown): content is string {
  if (typeof content !== 'string' || !content.trim()) return false;
  try { const value: unknown = JSON.parse(content); if (obj(value) && value.format === 'orafo-script-v1') return false; } catch { /* Ordinary prose is not a JSON document. */ }
  return true;
}
export const localTextSources = (snapshot: Snapshot) => {
  const { project } = snapshotToProject(snapshot), visible = new Set([project.script, ...project.characters, ...project.scenes, ...project.shots].map(card => card.id));
  return snapshot.entities.filter(row => visible.has(row.id) && (['note', 'text', 'script'].includes(row.type) || isTextNode({ title: row.title, poster: row.type === 'design' })) && plainLocalContent(row.content) && !(snapshot.scripts ?? []).some(document => document.entityId === row.id));
};
export function localSources(snapshot: Snapshot, noteId: string, takeId: string): LocalSources {
  const note = localTextSources(snapshot).find(row => row.id === noteId);
  const take = snapshot.takes.find(row => row.id === takeId), asset = snapshot.assets.find(row => row.id === take?.assetId);
  const imageTarget = snapshot.entities.find(row => row.id === take?.entityId);
  if (!note || !take || !asset || asset.mimeType !== 'image/png' || !asset.sha256 || !HASH.test(asset.sha256) || !imageTarget || !positive(note.revision) || !positive(take.revision) || !positive(imageTarget.revision)) throw new Error('请选择已经保存的非空纯文本内容和本方案真实关联的 PNG 图片候选。结构化正文与会话信封不在此处整理。');
  if ([note.id, take.id, asset.id, imageTarget.id].some(value => !id(value))) throw mismatch();
  return { noteId, noteRevision: note.revision, takeId, takeRevision: take.revision, assetId: asset.id, assetSHA256: asset.sha256, imageTargetId: imageTarget.id, imageTargetRevision: imageTarget.revision };
}

function createBody(project: LocalProject, sources: LocalSources, requestId: string): CreateBody {
  const task = (localId: string, roleId: string, recipe: LocalSpec['recipe'], targetObjectId: string, goal: string): LocalSpec => ({ localId, roleId, roleRevision: 1, recipe, targetObjectId, goal, dependsOn: [], requiresReview: true, budget: budget(1) });
  return { requestId, ...project, objectIds: [...new Set([sources.noteId, sources.imageTargetId])], spec: { goal: '整理已保存文稿并检查所选 PNG 素材；结果待本人签收，不采用正文或素材。', maxConcurrent: 2, budget: budget(2), tasks: [task('prepare-text', 'script_editor', 'text.prepare', sources.noteId, '原样打包已保存的完整文稿，不改写正文。'), { ...task('inspect-asset', 'technical_reviewer', 'asset.inspect', sources.imageTargetId, '核对所选图片的实际字节、校验值和登记信息，不作审美判断。'), sourceAssetId: sources.assetId }] } };
}
function parsePlan(raw: unknown, scope: CacheScope, project: LocalProject, planId: string): LocalPlan {
  if (!obj(raw) || raw.id !== planId || !id(raw.runId) || !positive(raw.revision) || raw.domainProfile != null || !obj(raw.scope) || raw.scope.workspaceId !== scope.workspaceId || raw.scope.actorId !== scope.actorId || raw.scope.projectId !== project.projectId || raw.scope.branchId !== project.branchId || !obj(raw.spec) || raw.spec.domainProfile != null || !Array.isArray(raw.tasks) || raw.tasks.length < 1 || raw.tasks.length > 16 || !Array.isArray(raw.artifacts) || raw.artifacts.length > 128 || !Array.isArray(raw.inputs)) throw mismatch();
  const seen = new Set<string>();
  for (const task of raw.tasks) {
    if (!obj(task) || !id(task.id) || seen.has(task.id) || task.planId !== planId || !positive(task.revision) || !positive(task.generation) || !id(task.runId) || typeof task.state !== 'string' || !obj(task.spec) || task.spec.requiresReview !== true || task.spec.roleRevision !== 1 || !(task.spec.recipe === 'text.prepare' && task.spec.roleId === 'script_editor' || task.spec.recipe === 'asset.inspect' && task.spec.roleId === 'technical_reviewer') || !id(task.spec.targetObjectId) || !obj(task.frozen) || task.frozen.objectId !== task.spec.targetObjectId || !positive(task.frozen.objectRevision) || typeof task.frozen.content !== 'string' || typeof task.frozen.title !== 'string') throw mismatch();
    if (task.spec.recipe === 'asset.inspect' && (!id(task.spec.sourceAssetId) || !obj(task.frozen.asset) || task.frozen.asset.id !== task.spec.sourceAssetId || !HASH.test(String(task.frozen.asset.sha256)))) throw mismatch();
    seen.add(task.id);
  }
  for (const artifact of raw.artifacts) if (!obj(artifact) || !id(artifact.id) || !id(artifact.taskId) || !positive(artifact.generation) || !id(artifact.runId) || !Array.isArray(artifact.refs) || artifact.refs.some(value => typeof value !== 'string') || !obj(artifact.report) || !Array.isArray(artifact.checks) || artifact.checks.some(value => typeof value !== 'string') || typeof artifact.contractPassed !== 'boolean') throw mismatch();
  return raw as unknown as LocalPlan;
}
function taskArtifacts(plan: LocalPlan, task: LocalTask) { return plan.artifacts.filter(row => row.taskId === task.id && row.generation === task.generation && row.runId === task.runId); }
function acceptedTask(plan: LocalPlan, pin: LocalTaskPin) {
  const task = plan.tasks.find(row => row.id === pin.taskId);
  if (!task || pin.planId !== plan.id) throw mismatch();
  if (task.generation !== pin.generation || task.runId !== pin.runId) throw new Error('原任务已返工或换代，请沿原计划核对；没有把新代次当作所选原结果，也没有签收。');
  return task;
}
function createReceipt(plan: LocalPlan, entry: LocalPending) {
  const request = entry.request as CreateBody;
  if (!equal(plan.spec, request.spec) || !Array.isArray(plan.scope.objectIds) || !equal([...plan.scope.objectIds].sort(), [...request.objectIds].sort()) || plan.tasks.length !== 2 || request.spec.tasks.some(spec => !plan.tasks.some(task => equal(task.spec, spec)))) throw mismatch();
  const source = entry.sources!;
  return plan.tasks.some(task => task.frozen.objectRevision !== (task.spec.recipe === 'text.prepare' ? source.noteRevision : source.imageTargetRevision) || task.spec.recipe === 'asset.inspect' && task.frozen.asset?.sha256 !== source.assetSHA256);
}
function acceptReceipt(plan: LocalPlan, entry: LocalPending): { status: 'received' | 'applied' | 'rejected'; reason?: string } {
  const request = entry.request as AcceptBody, matches = plan.inputs.filter(value => obj(value) && value.messageId === entry.id);
  if (matches.length !== 1 || !obj(matches[0])) throw new Error('原签收回执尚未读到，请继续读取同一原编号；没有重发。');
  const input = matches[0];
  if (input.planId !== entry.planId || input.actorId !== entry.actorId || input.kind !== 'accept' || !equal(input.taskIds, request.taskIds) || input.expectedPlanRevision !== request.expectedPlanRevision || !equal(input.expectedTaskRevisions, request.expectedTaskRevisions) || input.text !== request.text || !equal(controlMap(input.changes), controlMap(request.changes)) || !equal(controlMap(input.returns), controlMap(request.returns)) || !['received', 'applied', 'rejected'].includes(String(input.receipt))) throw mismatch();
  if (input.receipt === 'received') return { status: 'received' };
  if (typeof input.appliedAt !== 'string' || !Number.isFinite(Date.parse(input.appliedAt)) || !obj(input.result) || input.result.effectiveBoundary !== 'safe_boundary' || !positive(input.result.planRevision) || !Array.isArray(input.result.taskResults)) throw mismatch();
  if (input.receipt === 'rejected') {
    if (typeof input.result.reason !== 'string' || !input.result.reason.trim() || input.result.taskResults.some(value => !obj(value) || !request.taskIds.includes(String(value.taskId)) || !positive(value.generation) || !id(value.runId) || !positive(value.revision) || typeof value.state !== 'string') || new Set(input.result.taskResults.map(value => (value as Record<string, unknown>).taskId)).size !== input.result.taskResults.length) throw mismatch();
    // This is proof of refusal of the exact original input. Its taskResults may
    // describe a later generation; none of them is used as proof of acceptance.
    return { status: 'rejected', reason: input.result.reason };
  }
  const result = input.result.taskResults.find(value => obj(value) && value.taskId === entry.task?.taskId);
  if (!obj(result) || result.generation !== entry.task?.generation || result.runId !== entry.task?.runId || result.state !== 'accepted') throw mismatch();
  return { status: 'applied' };
}

/** One committed project slot covers both explicit starts and explicit signatures. Recovery only reads. */
export class LocalProductionClient {
  constructor(private readonly deps: { getScope: () => CacheScope | null; project: LocalProject; csrfToken?: string; slots?: BrowserOperationSlots; storage?: Pick<Storage, 'getItem' | 'setItem'>; http?: Pick<Http, 'request' | 'requestBlob'>; notify?: () => void }) {}
  private bind() {
    const scope = this.deps.getScope(), session = getSessionScope();
    if (!scope || !id(this.deps.project.projectId) || !id(this.deps.project.branchId) || session.phase !== 'active' || session.identity !== `${scope.workspaceId}:${scope.actorId}`) throw changed();
    return { scope, key: localProductionKey(scope, this.deps.project), cacheKey: cacheScopeKey(scope), generation: session.generation };
  }
  private current(binding: ReturnType<LocalProductionClient['bind']>) { const next = this.bind(); if (next.key !== binding.key || next.cacheKey !== binding.cacheKey || next.generation !== binding.generation) throw changed(); }
  private headers(binding: ReturnType<LocalProductionClient['bind']>) { return { 'X-ORAFO-Workspace-ID': binding.scope.workspaceId, 'X-ORAFO-Actor-ID': binding.scope.actorId }; }
  private transport(binding: ReturnType<LocalProductionClient['bind']>): Pick<Http, 'request' | 'requestBlob'> {
    if (this.deps.http) return this.deps.http;
    if (!this.deps.csrfToken) throw changed();
    const transport = createHttp({ guardSessionScope: true, onUnauthorized: () => { this.current(binding); suspendSessionScope(); }, fetchImpl: (url, init) => { this.current(binding); const headers = new Headers(init?.headers); for (const [key, value] of Object.entries(this.headers(binding))) headers.set(key, value); return fetch(url, { ...init, headers }); } });
    transport.setCsrf(this.deps.csrfToken); return transport;
  }
  private request<T>(binding: ReturnType<LocalProductionClient['bind']>, method: Method, path: string, body?: unknown, options?: { keepalive?: boolean }): Promise<T> { this.current(binding); return this.transport(binding).request<T>(method, path, body, this.headers(binding), options); }
  private slots() { return this.deps.slots ?? browserOperationSlots; }
  private storage() { return this.deps.storage ?? localStorage; }
  private project(binding: ReturnType<LocalProductionClient['bind']>, raw: string | null) { try { this.storage().setItem(binding.key + ':projection', JSON.stringify({ version: 1, raw })); } catch { /* IDB is authoritative; projection is only an optional read-only fallback. */ } this.deps.notify?.(); if (!this.deps.notify && typeof window !== 'undefined') window.dispatchEvent(new Event(LOCAL_PRODUCTION_NOTICE)); }
  private parse(raw: string | null, binding: ReturnType<LocalProductionClient['bind']>): LocalPending | null {
    if (raw === null) return null;
    let value: unknown; try { value = JSON.parse(raw); } catch { throw mismatch(); }
    if (!obj(value) || value.version !== 1 || value.namespace !== cacheScopeNamespace(binding.scope) || typeof value.cacheKey !== 'string' || value.workspaceId !== binding.scope.workspaceId || value.actorId !== binding.scope.actorId || value.projectId !== this.deps.project.projectId || value.branchId !== this.deps.project.branchId || !id(value.id) || !id(value.planId) || !obj(value.request) || !onlyKeys(value, ['version', 'namespace', 'cacheKey', 'workspaceId', 'actorId', 'projectId', 'branchId', 'kind', 'id', 'planId', 'request', 'sources', 'task', 'artifactIds'])) throw mismatch();
    if (value.kind === 'create') {
      if (value.task !== undefined || value.artifactIds !== undefined || !validSources(value.sources) || !equal(value.request, createBody(this.deps.project, value.sources, value.id)) || value.planId !== value.id) throw mismatch();
    } else if (value.kind === 'accept') {
      if (value.sources !== undefined || !obj(value.task) || !onlyKeys(value.task, ['planId', 'taskId', 'generation', 'runId']) || value.task.planId !== value.planId || !id(value.task.taskId) || !id(value.task.runId) || !positive(value.task.generation) || !onlyKeys(value.request, ['messageId', 'kind', 'taskIds', 'expectedPlanRevision', 'expectedTaskRevisions', 'text', 'changes', 'returns']) || value.request.messageId !== value.id || value.request.kind !== 'accept' || !equal(value.request.taskIds, [value.task.taskId]) || !positive(value.request.expectedPlanRevision) || !obj(value.request.expectedTaskRevisions) || !onlyKeys(value.request.expectedTaskRevisions, [value.task.taskId]) || !positive(value.request.expectedTaskRevisions[value.task.taskId]) || typeof value.request.text !== 'string' || Object.keys(controlMap(value.request.changes)).length !== 0 || Object.keys(controlMap(value.request.returns)).length !== 0 || !Array.isArray(value.artifactIds) || !value.artifactIds.length || value.artifactIds.some(v => !id(v))) throw mismatch();
    } else throw mismatch();
    return value as unknown as LocalPending;
  }
  async pending(): Promise<LocalPending | null> {
    const binding = this.bind();
    try { const slot = await this.slots().read(binding.key, () => this.current(binding)); this.current(binding); return this.parse(slot.raw, binding); }
    catch (cause) {
      this.current(binding); if (!(cause instanceof BrowserOperationSlotUnavailable)) throw cause;
      let value: unknown; try { value = JSON.parse(this.storage().getItem(binding.key + ':projection') ?? 'null'); } catch { throw mismatch(); }
      if (!obj(value) || value.version !== 1 || typeof value.raw !== 'string') throw cause;
      return this.parse(value.raw, binding);
    }
  }
  private locked<T>(binding: ReturnType<LocalProductionClient['bind']>, action: () => Promise<T>) {
    let entered = false;
    return requireBrowserSlotLock().request(binding.key, { mode: 'exclusive' }, lock => { entered = true; if (!lock || lock.name !== binding.key || lock.mode !== 'exclusive') throw new BrowserSlotLockUnavailable(); this.current(binding); return action(); }).catch(cause => { if (!entered) throw new BrowserSlotLockUnavailable(); throw cause; });
  }
  private async commit(binding: ReturnType<LocalProductionClient['bind']>, fields: Pick<LocalPending, 'kind' | 'id' | 'planId' | 'request' | 'sources' | 'task' | 'artifactIds'>) {
    return this.locked(binding, async () => {
      const assertCurrent = () => this.current(binding), slot = await this.slots().read(binding.key, assertCurrent);
      if (this.parse(slot.raw, binding)) throw pendingError();
      const entry: LocalPending = { version: 1, namespace: cacheScopeNamespace(binding.scope), cacheKey: binding.cacheKey, workspaceId: binding.scope.workspaceId, actorId: binding.scope.actorId, ...this.deps.project, ...fields };
      const raw = JSON.stringify(entry); if (new TextEncoder().encode(raw).byteLength > 60_000) throw mismatch();
      if (!await this.slots().compareAndSet(binding.key, slot, raw, assertCurrent)) throw mismatch();
      this.project(binding, raw); this.current(binding); return entry;
    });
  }
  private async clear(binding: ReturnType<LocalProductionClient['bind']>, entry: LocalPending) {
    try { await this.locked(binding, async () => { const assertCurrent = () => this.current(binding), slot = await this.slots().read(binding.key, assertCurrent); if (slot.initialized && slot.raw === null) return; if (slot.raw !== JSON.stringify(entry) || !await this.slots().compareAndSet(binding.key, slot, null, assertCurrent)) throw mismatch(); this.project(binding, null); }); return false; }
    catch (cause) { this.current(binding); if (cause instanceof BrowserOperationSlotUnavailable || cause instanceof BrowserSlotLockUnavailable) return true; throw cause; }
  }
  private async get(binding: ReturnType<LocalProductionClient['bind']>, planId: string) {
    if (!id(planId)) throw mismatch(); this.current(binding);
    const plan = parsePlan(await this.request(binding, 'GET', `/runtime/plans/${planId}`), binding.scope, this.deps.project, planId); this.current(binding); return plan;
  }
  async start(sources: LocalSources): Promise<LocalOperationResult> {
    requireBrowserSlotLock(); const binding = this.bind(); if (!validSources(sources)) throw mismatch(); if (await this.pending()) throw pendingError();
    const snapshot = await this.request<Snapshot>(binding, 'GET', `/projects/${this.deps.project.projectId}?${new URLSearchParams({ branchId: this.deps.project.branchId })}`); this.current(binding);
    if (snapshot.project.id !== this.deps.project.projectId || snapshot.project.branchId !== this.deps.project.branchId || !equal(localSources(snapshot, sources.noteId, sources.takeId), sources)) throw new Error('所选文稿或图片版本已变化，请重新读取并核对；没有启动新任务。');
    const requestId = crypto.randomUUID(), request = createBody(this.deps.project, sources, requestId), entry = await this.commit(binding, { kind: 'create', id: requestId, planId: requestId, request, sources });
    return this.send(binding, entry, '/runtime/plans');
  }
  private async send(binding: ReturnType<LocalProductionClient['bind']>, entry: LocalPending, path: string): Promise<LocalOperationResult> {
    try {
      this.current(binding); const raw = await this.request(binding, 'POST', path, JSON.parse(JSON.stringify(entry.request)), { keepalive: true }); this.current(binding);
      return this.settle(binding, entry, parsePlan(raw, binding.scope, this.deps.project, entry.planId));
    } catch (cause) {
      this.current(binding);
      if (cause instanceof OrafoApiError && [400, 403, 409, 422].includes(cause.status) && cause.code !== 'auth_scope_changed') await this.clear(binding, entry);
      throw cause;
    }
  }
  private async settle(binding: ReturnType<LocalProductionClient['bind']>, entry: LocalPending, plan: LocalPlan): Promise<LocalOperationResult> {
    if (entry.kind === 'create') { const sourceChanged = createReceipt(plan, entry), pendingRetained = await this.clear(binding, entry); return { plan, status: 'created', sourceChanged, pendingRetained }; }
    const receipt = acceptReceipt(plan, entry);
    return { plan, ...receipt, pendingRetained: receipt.status === 'received' || await this.clear(binding, entry) };
  }
  async recover(): Promise<LocalOperationResult> {
    const binding = this.bind(), entry = await this.pending(); this.current(binding); if (!entry) throw new Error('没有待核对的原本地工具操作。');
    return this.settle(binding, entry, await this.get(binding, entry.planId));
  }
  async inspect(planId: string, pin?: LocalTaskPin): Promise<LocalInspection> {
    const binding = this.bind(), plan = await this.get(binding, planId); if (pin) acceptedTask(plan, pin);
    const snapshot = await this.request<Snapshot>(binding, 'GET', `/projects/${this.deps.project.projectId}?${new URLSearchParams({ branchId: this.deps.project.branchId })}`); this.current(binding);
    if (snapshot.project.id !== this.deps.project.projectId || snapshot.project.branchId !== this.deps.project.branchId) throw mismatch();
    const tasks: LocalTaskView[] = [];
    for (const task of plan.tasks) {
      const artifacts = taskArtifacts(plan, task), view: LocalTaskView = { task };
      if (artifacts.length > 1) throw mismatch();
      view.artifact = artifacts[0];
      if (task.spec.recipe === 'text.prepare' && !plainLocalContent(task.frozen.content)) { view.error = '原任务固定源是空内容、结构化正文或会话信封，不能在这里当作纯文本结果签收。'; tasks.push(view); continue; }
      if (view.artifact?.contractPassed) {
        try {
          const artifact = view.artifact; if (artifact.refs.length !== 1) throw mismatch();
          let assetId = task.spec.sourceAssetId;
          if (task.spec.recipe === 'text.prepare') { const ref = artifact.refs[0]; if (!ref.startsWith('take:') || !id(ref.slice(5))) throw mismatch(); const take = snapshot.takes.find(row => row.id === ref.slice(5) && row.entityId === task.spec.targetObjectId); if (!take) throw mismatch(); assetId = take.assetId; }
          else if (artifact.refs[0] !== `asset:${assetId}` || artifact.report.sha256 !== task.frozen.asset?.sha256 || !positive(artifact.report.sizeBytes) || artifact.report.detectedMIME !== 'image/png' || artifact.report.registeredMIME !== 'image/png') throw mismatch();
          const asset = snapshot.assets.find(row => row.id === assetId); if (!asset?.sha256 || !HASH.test(asset.sha256) || (asset.projectId && asset.projectId !== this.deps.project.projectId) || (asset.workspaceId && asset.workspaceId !== binding.scope.workspaceId)) throw mismatch();
          if (task.spec.recipe === 'text.prepare' ? !asset.mimeType?.startsWith('text/') : asset.mimeType !== 'image/png') throw mismatch();
          const blob = await this.transport(binding).requestBlob('GET', `/assets/${asset.id}/file`); this.current(binding);
          if (blob.size > (task.spec.recipe === 'text.prepare' ? 1_000_000 : 16_000_000)) throw new Error('原文件超过本页预览上限，未把不完整预览记为已核对。');
          const bytes = await blob.arrayBuffer(), digest = await crypto.subtle.digest('SHA-256', bytes); this.current(binding);
          if (Array.from(new Uint8Array(digest), n => n.toString(16).padStart(2, '0')).join('') !== asset.sha256) throw new Error('原文件与登记校验值不一致，暂不能签收。');
          if (task.spec.recipe === 'text.prepare') view.text = new TextDecoder('utf-8', { fatal: true }).decode(bytes); else view.image = blob;
        } catch (cause) { this.current(binding); view.error = shownError(cause, '原结果暂时无法完整读取，请保留原任务后重读。'); }
      }
      tasks.push(view);
    }
    this.current(binding); return { plan, tasks };
  }
  async accept(view: LocalInspection, taskId: string, evidenceSource?: P1FReviewEvidenceSource | null): Promise<LocalOperationResult> {
    requireBrowserSlotLock(); const binding = this.bind(); if (await this.pending()) throw pendingError();
    const reviewed = view.tasks.find(row => row.task.id === taskId), plan = parsePlan(view.plan, binding.scope, this.deps.project, view.plan.id);
    const payloadPresent = reviewed?.task.spec.recipe === 'text.prepare'
      ? !!(reviewed.text && plainLocalContent(reviewed.task.frozen.content))
      : !!reviewed?.image;
    const objective = assessLocalProductionAcceptance({
      recipe: reviewed?.task.spec.recipe ?? '',
      contractPassed: reviewed?.artifact?.contractPassed,
      checks: reviewed?.artifact?.checks,
      refs: reviewed?.artifact?.refs,
      payloadPresent,
    });
    // A21-N05: when P1-F evidence is supplied, receipt↔evidence must be consistent; omit both → objective-only.
    const receipt = evidenceSource
      ? productionReceiptFromLocalArtifact({
          runId: reviewed?.task.runId ?? '',
          taskId: reviewed?.task.id,
          planId: reviewed?.task.planId,
          artifactId: reviewed?.artifact?.id,
          refs: reviewed?.artifact?.refs,
        })
      : undefined;
    const gated = gateAcceptanceWithEvidenceConsistency({
      objectiveAllowAcceptance: objective.allowAcceptance,
      receipt,
      evidence: evidenceSource,
    });
    if (!reviewed || reviewed.error || reviewed.task.state !== 'delivered' || !gated.allowAcceptance) throw new Error((gated.consistency.applicable && gated.consistency.message) || objective.message || '请先完整读取当前候选，再明确签收这一项。');
    const pin: LocalTaskPin = { planId: plan.id, taskId, generation: reviewed.task.generation, runId: reviewed.task.runId }, fresh = await this.get(binding, plan.id), task = acceptedTask(fresh, pin);
    if (fresh.revision !== plan.revision || task.revision !== reviewed.task.revision || task.state !== 'delivered' || !equal(taskArtifacts(fresh, task), taskArtifacts(plan, reviewed.task))) throw new Error('原计划、代次或产物已变化，请重新读取并核对；没有提交签收。');
    const messageId = crypto.randomUUID(), request: AcceptBody = { messageId, kind: 'accept', taskIds: [taskId], expectedPlanRevision: fresh.revision, expectedTaskRevisions: { [taskId]: task.revision }, text: '已查看这项固定结果；仅签收候选，不写入正式文稿或采用素材。' };
    const entry = await this.commit(binding, { kind: 'accept', id: messageId, planId: plan.id, request, task: pin, artifactIds: taskArtifacts(fresh, task).map(row => row.id) });
    return this.send(binding, entry, `/runtime/plans/${plan.id}/inputs`);
  }
}

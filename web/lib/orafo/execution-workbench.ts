import { api, OrafoApiError, type Http } from './http';
import { shownError } from './shown-error';
import { pythonSHA256, readPythonPNGDimensions, withPythonRequestLock, type PythonOutput } from './python-execution';
import type { InspectionScope } from './sandbox-inspection';
import { listRuns } from './runtime';

export type ExecutionWorkspace = { id: string; name: string; revision: number; leaseEpoch: number; leaseOwner?: string; leaseExpiresAt?: string; activeCheckpointId?: string; profileDigest: string; expiresAt: string; scope: InspectionScope };
export type Checkpoint = { id: string; workspaceId: string; sourceRunId: string; sourceOperationId: string; codeSHA256: string; sha256: string; profileDigest: string; sources: { assetId: string; sha256: string }[]; files: { slot: string; mediaType: string; size: number; sha256: string }[]; createdAt: string; expiresAt: string };
export type WebRun = { id: string; state: string; reason?: string; planRevision: number; createdAt: string; scope: InspectionScope; webRead: { operationId: string; urls: string[]; profileDigest: string } };
export type WebResource = { slot: string; mediaType: string; size: number; sha256: string; url: string };
export type WebDetail = { runId: string; operationId: string; state: string; errorCode?: string; terminationProven: boolean; dispatchCount: number; trust: string; urls: string[]; pages: { url: string; title: string; text: string }[]; resources: WebResource[] };
export type CollaborationLimits = { maxConcurrent: number; maxModelCalls: number; maxTotalTokens: number; maxOutputTokensPerCall: number; maxStepsPerRole: number; maxContextBytes: number; maxToolCallsPerRole: number; maxDurationSeconds: number };
export const COLLABORATION_LIMITS: CollaborationLimits = { maxConcurrent: 2, maxModelCalls: 12, maxTotalTokens: 2097152, maxOutputTokensPerCall: 2048, maxStepsPerRole: 4, maxContextBytes: 65536, maxToolCallsPerRole: 6, maxDurationSeconds: 900 };
export type CollaborationRequest = InspectionScope & { commandId: string; targetObjectId: string; expectedObjectRevision: number; goal: string; urls: string[]; python: { assetIds: string[]; code: string; outputs: PythonOutput[] }; workspaceId?: string; checkpointId?: string; limits: CollaborationLimits };
export type PreparedCollaboration = { commandId: string; inputDigest: string; configurationId: string; model: string; request: CollaborationRequest; scope: InspectionScope; codeSHA256: string; quote: { model: string; version: string; digest: string; maxCredits: number; creditsPerCall: number; inputTokensPerCall: number; outputTokensPerCall: number }; roles: { id: string; name: string; responsibility: string }[] };
export type CollaborationTask = { id: string; runId: string; revision: number; generation: number; state: string; reason?: string; spec: { localId: string; roleId: string; dependsOn: string[] }; };
export type CollaborationPlan = { id: string; runId: string; state: string; reason?: string; revision: number; scope: InspectionScope; control?: string; tasks: CollaborationTask[]; artifacts: { id: string; taskId: string; generation: number; runId: string; disposition: string; report: Record<string, unknown> }[] };
export type CollaborationDetail = { plan: CollaborationPlan; prepared: PreparedCollaboration; contexts: { runId: string; generation: number; roleId: string; inputDigest: string; dependencies: { runId: string; sha256: string }[] }[]; toolReceipts: { runId: string; step: number; callId: string; name: string; childRunId?: string; state: string; sha256: string; result?: unknown }[]; budget: { usedCalls: number; reservedTokens: number; reservedCredits: number; maxModelCalls: number; maxTotalTokens: number; maxCredits: number } };
export type CollaborationRoleRun = { taskId: string; runId: string; state?: string; reason?: string; error?: string };
export type ExecutionCommand = { id: string; kind: string; path: string; body: unknown; recoveryPath: string; createdAt: string; continuation?: unknown; rejectionCode?: string };
type StorageLike = Pick<Storage, 'getItem' | 'setItem'>;
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
// These exact admission failures occur before the command transaction commits.
// Network/5xx/404, identity conflicts and malformed successful replies remain unknown.
const DEFINITE_REJECTIONS = new Set(['WEB_READ_INPUT_INVALID', 'WEB_READ_UNAVAILABLE', 'SANDBOX_PYTHON_INPUT_INVALID', 'SANDBOX_PYTHON_UNAVAILABLE', 'WORKSPACE_INPUT_INVALID', 'WORKSPACE_LEASE_BUSY', 'WORKSPACE_LEASE_STALE', 'WORKSPACE_REVISION_CONFLICT', 'WORKSPACE_PROFILE_MISMATCH', 'WORKSPACE_EXPIRED', 'WORKSPACE_LIMIT_REACHED', 'WORKSPACE_RUN_NOT_COMPLETE', 'COLLABORATION_INPUT_INVALID', 'COLLABORATION_LIMIT_INVALID', 'COLLABORATION_CONFIGURATION_UNAVAILABLE', 'COLLABORATION_TOOL_UNAVAILABLE', 'COLLABORATION_CHECKPOINT_REQUIRED', 'COLLABORATION_CHECKPOINT_INVALID', 'COLLABORATION_CHECKPOINT_UNAVAILABLE', 'COLLABORATION_SOURCE_CONFLICT', 'COLLABORATION_APPROVAL_REQUIRED', 'COLLABORATION_TASK_REQUIRED', 'PLAN_REVISION_CONFLICT', 'TASK_REVISION_CONFLICT', 'COLLABORATION_ACTIVE_RUN_CONFLICT', 'COLLABORATION_REVIEW_REQUIRED', 'COLLABORATION_OUTCOME_UNRESOLVED', 'PLAN_CLOSED']);
export const validExecutionID = (id: unknown): id is string => typeof id === 'string' && UUID.test(id);
export const sameExecutionScope = (a: InspectionScope, b: InspectionScope) => a.projectId === b.projectId && a.branchId === b.branchId;
export function approvedWebURLs(text: string): string[] {
  const lines = text.split(/\r?\n/).map(s => s.trim()).filter(Boolean);
  if (!lines.length || lines.length > 4 || new Set(lines).size !== lines.length) throw new Error('请逐行填写 1–4 个不重复的公开 HTTPS 地址。');
  return lines.map(line => {
    let u: URL; try { u = new URL(line); } catch { throw new Error('网页地址格式无效。'); }
    if (u.protocol !== 'https:' || u.username || u.password || u.search || u.hash || u.port && u.port !== '443' || u.hostname.endsWith('.') || !u.hostname.includes('.') || /^[\d.[\]:]+$/.test(u.hostname)) throw new Error('只接受公开 HTTPS 域名，不接受凭据、查询参数、片段或自定义端口。');
    const canonical = u.href;
    if (canonical !== line) throw new Error(`请使用完整规范地址：${canonical}`);
    return canonical;
  });
}

/** One durable command at a time. An unknown POST is never automatically sent again. */
export function executionJournal(namespace: string, scope: InspectionScope, storage?: StorageLike) {
  const target = storage ?? localStorage, key = `orafo:execution-workbench:v1:${namespace}:${scope.projectId}:${scope.branchId}`;
  const read = (): { pending?: ExecutionCommand; history: ExecutionCommand[] } => {
    const raw = target.getItem(key); if (!raw) return { history: [] };
    const v = JSON.parse(raw) as { pending?: ExecutionCommand; history: ExecutionCommand[] };
    const valid = (c: ExecutionCommand) => validExecutionID(c.id) && c.path.startsWith('/runtime/') && c.recoveryPath.startsWith('/runtime/') && typeof c.createdAt === 'string' && c.body !== undefined;
    if (!Array.isArray(v.history) || v.history.length > 100 || v.history.some(c => !valid(c)) || v.pending && (!valid(v.pending) || !v.history.some(c => c.id === v.pending?.id && JSON.stringify(c) === JSON.stringify(v.pending)))) throw new Error('原操作记录无法核对，请保留浏览器数据。');
    return v;
  };
  const write = (v: ReturnType<typeof read>) => { target.setItem(key, JSON.stringify(v)); if (target.getItem(key) !== JSON.stringify(v)) throw new Error('无法保存原操作身份，未提交。'); };
  return {
    key,
    read,
    async submit<T>(command: ExecutionCommand, transport: Pick<Http, 'request'> = api, validate?: (result: T, command: ExecutionCommand) => void | Promise<void>) {
      return withPythonRequestLock(key, async () => {
      const v = read(); if (v.pending) throw new Error('请先读取上一次操作的原回执。');
      if (v.history.some(row => row.id === command.id)) throw new Error('原操作已登记，请只读取原回执。');
      write({ pending: command, history: [...v.history.slice(-99), command] });
      try {
        const result = await transport.request<T>('POST', command.path, command.body);
        await validate?.(result, command);
        write({ history: read().history }); return result;
      } catch (cause) {
        if (cause instanceof OrafoApiError && [400, 409, 410, 503].includes(cause.status) && DEFINITE_REJECTIONS.has(cause.code)) {
          const current = read(); if (current.pending?.id === command.id) write({ history: current.history.map(row => row.id === command.id ? { ...row, rejectionCode: cause.code } : row) });
        }
        throw cause;
      }
      });
    },
    async recover<T>(transport: Pick<Http, 'request'> = api, validate?: (result: T, command: ExecutionCommand) => void | Promise<void>) {
      return withPythonRequestLock(key, async () => {
      const v = read(); if (!v.pending) return undefined;
      const result = await transport.request<T>('GET', v.pending.recoveryPath);
      await validate?.(result, v.pending);
      write({ history: read().history }); return { command: v.pending, result };
      });
    },
    async readRecorded<T>(command: ExecutionCommand, transport: Pick<Http, 'request'> = api, validate?: (result: T, command: ExecutionCommand) => void | Promise<void>) {
      return withPythonRequestLock(key, async () => {
        const original = read().history.find(row => row.id === command.id);
        if (!original || original.rejectionCode || JSON.stringify(original) !== JSON.stringify(command)) throw new Error('原操作记录已变化，请重新读取列表。');
        const result = await transport.request<T>('GET', original.recoveryPath);
        await validate?.(result, original);
        return result;
      });
    },
  };
}
export function executionCommand(kind: string, id: string, path: string, body: unknown, recoveryPath: string): ExecutionCommand {
  if (!validExecutionID(id)) throw new Error('操作身份无效。');
  return { kind, id, path: `/runtime${path}`, body, recoveryPath: `/runtime${recoveryPath}`, createdAt: new Date().toISOString() };
}
export async function listExecutionWorkspaces(scope: InspectionScope) {
  const v = await api.request<{ workspaces: ExecutionWorkspace[] }>('GET', `/runtime/sandbox/workspaces?${new URLSearchParams(scope)}`);
  if (!Array.isArray(v.workspaces) || v.workspaces.some(w => !validExecutionID(w.id) || !sameExecutionScope(w.scope, scope))) throw new Error('工作区身份范围无法核对。');
  return v.workspaces;
}
export async function listExecutionCheckpoints(id: string) {
  const v = await api.request<{ checkpoints: Checkpoint[] }>('GET', `/runtime/sandbox/workspaces/${id}/checkpoints`);
  if (!Array.isArray(v.checkpoints) || v.checkpoints.some(c => c.workspaceId !== id)) throw new Error('检查点不属于当前工作区。');
  return v.checkpoints;
}
export async function listWebRuns(scope: InspectionScope) {
  const runs = await listRuns(scope.projectId, scope.branchId);
  const rows = runs.filter(r => (r as unknown as WebRun).webRead) as unknown as WebRun[];
  if (rows.some(r => !sameExecutionScope(r.scope, scope))) throw new Error('网页任务范围不一致。');
  return rows;
}

/** Browser-local originals only; an already recorded admission is recovered separately. */
export function recordedCollaborations(history: ExecutionCommand[], pending?: ExecutionCommand) {
  const admissions = new Set(history.filter(row => row.kind === 'collaboration-admit').map(row => (row.body as { prepareCommandId?: string })?.prepareCommandId));
  return history.filter(row => row.kind === 'collaboration-prepare' && !row.rejectionCode && row.id !== pending?.id && !admissions.has(row.id)).reverse();
}
export async function readWebDetail(run: WebRun) {
  const { webRead } = await api.request<{ webRead: WebDetail }>('GET', `/runtime/runs/${run.id}/web-read`);
  if (webRead.runId !== run.id || webRead.operationId !== run.webRead.operationId || JSON.stringify(webRead.urls) !== JSON.stringify(run.webRead.urls)) throw new Error('原网页任务与地址不一致。');
  return webRead;
}
export async function readWebResource(run: WebRun, resource: WebResource, transport: Pick<Http, 'requestBlob'> = api) {
  const expected = `/api/v1/runtime/runs/${run.id}/web-read/resources/${resource.slot}`;
  if (resource.url !== expected || !/^(report|page-[0-3]-(?:html|dom|text|png))$/.test(resource.slot) || !/^[0-9a-f]{64}$/.test(resource.sha256) || resource.size < 1 || resource.size > 2 * 1024 * 1024) throw new Error('网页资源地址或大小无效。');
  const blob = await transport.requestBlob('GET', expected.slice('/api/v1'.length));
  if (blob.size !== resource.size || blob.type.split(';')[0] !== resource.mediaType.split(';')[0]) throw new Error('实际网页文件与回执类型或大小不一致。');
  const bytes = new Uint8Array(await blob.arrayBuffer());
  if (await pythonSHA256(bytes) !== resource.sha256) throw new Error('网页文件摘要不一致。');
  if (resource.mediaType === 'image/png') readPythonPNGDimensions(bytes);
  return blob;
}

export function affectedCollaborationTasks(tasks: CollaborationTask[], selected: string[]) {
  if (tasks.some(task => !task.spec || !Array.isArray(task.spec.dependsOn))) throw new Error('原岗位依赖无法核对，请读取原计划。');
  const affected = new Set(selected);
  let changed = true;
  while (changed) { changed = false; for (const task of tasks) if (!affected.has(task.id) && task.spec.dependsOn.some(local => tasks.some(parent => affected.has(parent.id) && parent.spec.localId === local))) { affected.add(task.id); changed = true; } }
  return tasks.filter(t => affected.has(t.id));
}

/** Observations of the original Runs do not rewrite canonical plan/task state. */
export async function readCollaborationRoleRuns(plan: CollaborationPlan, scope: InspectionScope, transport: Pick<Http, 'request'> = api): Promise<CollaborationRoleRun[]> {
  if (!sameExecutionScope(plan.scope, scope) || !Array.isArray(plan.tasks) || plan.tasks.length > 3) throw new Error('原岗位列表或项目范围无法核对。');
  return Promise.all(plan.tasks.map(async task => {
    const identity = { taskId: task.id, runId: task.runId };
    try {
      if (!validExecutionID(task.id) || !validExecutionID(task.runId)) throw new Error('原岗位编号无效。');
      const run = await transport.request<{ id: string; scope: InspectionScope; state: string; reason?: string }>('GET', `/runtime/runs/${task.runId}`), expected = plan.scope as InspectionScope & { workspaceId?: string; actorId?: string }, actual = run.scope as typeof expected;
      if (run.id !== task.runId || !actual || !sameExecutionScope(actual, scope) || ['workspaceId', 'actorId'].some(key => expected[key as keyof typeof expected] !== undefined && expected[key as keyof typeof expected] !== actual[key as keyof typeof expected]) || typeof run.state !== 'string' || !run.state || run.reason !== undefined && typeof run.reason !== 'string') throw new Error('原岗位身份、作者或项目范围不一致。');
      return { ...identity, state: run.state, ...(run.reason ? { reason: run.reason } : {}) };
    } catch (cause) {
      return { ...identity, error: `原岗位状态读取失败：${shownError(cause, '尚无法核对原 Run。')}` };
    }
  }));
}

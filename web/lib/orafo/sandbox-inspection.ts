import { api, OrafoApiError, type Http } from './http';
import { listRuns, type RunRow } from './runtime';
import type { AssetRow, Snapshot } from './types';

export type InspectionScope = { projectId: string; branchId: string };
export type InspectionSource = { assetId: string; name: string; mediaType: string; sha256: string; size: number; generation: number; useRevision: number };
export type InspectionBinding = { schemaVersion: 1; purpose: 'technical-inspect'; assetIds: string[]; operationId: string; sources: InspectionSource[] };
export type InspectionRun = RunRow & { sandboxInspection: InspectionBinding; control?: string };
export type InspectionResource = { slot: 'contact-sheet' | 'report'; mediaType: string; size: number; sha256: string; url: string };
export type InspectionDetail = { inspection: { runId: string; operationId: string; state: string; purpose: 'technical-inspect'; sources: InspectionSource[]; errorCode?: string; resources: InspectionResource[] }; resources: InspectionResource[] };
export type InspectionReport = { schemaVersion: 1; profile: 'media-inspect-v1'; files: { assetId: string; sha256: string; mediaType: string; bytes: number; durationMs: number; width: number; height: number; videoStreams: number; audioStreams: number }[]; contactSheet: { width: number; height: number; columns: number; rows: number; frames: number } };
export type InspectionIntent = InspectionScope & { id: string; sessionId: string; assetIds: string[]; purpose: 'technical-inspect' };
export type InspectionControl = InspectionScope & { runId: string; messageId: string; kind: 'cancel' | 'resume' };
export type InspectionJournal = { submission?: InspectionIntent; controls: InspectionControl[] };
type Transport = Pick<Http, 'request'>;
type StorageLike = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const terminal = new Set(['succeeded', 'failed', 'cancelled']);
const MEDIA_TYPES = new Set(['video/mp4', 'video/webm', 'audio/wav', 'audio/x-wav', 'audio/mpeg', 'audio/flac', 'audio/ogg', 'image/png', 'image/jpeg']);

function validScope(scope: InspectionScope) { return UUID.test(scope.projectId) && UUID.test(scope.branchId); }
function record(value: unknown): value is Record<string, unknown> { return !!value && typeof value === 'object' && !Array.isArray(value); }
function validAssets(ids: unknown): ids is string[] { return Array.isArray(ids) && ids.length >= 1 && ids.length <= 16 && ids.every(value => typeof value === 'string' && UUID.test(value)) && new Set(ids).size === ids.length; }
function checkIntent(intent: InspectionIntent) {
  if (!validScope(intent) || !UUID.test(intent.id) || !UUID.test(intent.sessionId) || intent.purpose !== 'technical-inspect' || !validAssets(intent.assetIds)) throw new Error('检查范围或素材编号无效，没有提交请求。');
}
/** A tool receipt is not proof that the child inspection or report is ready. */
export function inspectionEventLabel(event: { eventType: string; payload?: unknown }): string | undefined {
  if (event.eventType !== 'attempt.succeeded' || !record(event.payload) || !record(event.payload.result)) return;
  const result = event.payload.result;
  const calls = result.toolCalls;
  if (!Array.isArray(calls)) return;
  const names = calls.map(call => record(call) && record(call.function) ? call.function.name : undefined);
  if (!names.some(name => name === 'sandbox_inspect' || name === 'sandbox_report_read')) return;
  if (names.every(name => name === 'sandbox_report_read')) {
    const ready = calls.every(call => {
      if (!record(call) || call.type !== 'function' || typeof call.id !== 'string' || !call.id || !Array.isArray(result.toolMessages)) return false;
      const messages = result.toolMessages.filter(message => record(message) && message.role === 'tool' && message.tool_call_id === call.id);
      if (messages.length !== 1 || !record(messages[0]) || typeof messages[0].content !== 'string' || messages[0].content.length > 24000) return false;
      try {
        const body: unknown = JSON.parse(messages[0].content);
        if (!record(body) || body.ready !== true || body.state !== 'succeeded' || body.inspectionState !== 'succeeded' || !UUID.test(String(body.runId)) || !UUID.test(String(body.operationId)) || !record(body.report) || body.report.schemaVersion !== 1 || body.report.profile !== 'media-inspect-v1' || !Array.isArray(body.report.files) || !validAssets(body.report.files.map(file => record(file) ? file.assetId : undefined)) || !record(body.report.contactSheet) || !record(body.resource)) return false;
        if (body.report.files.some(file => !record(file) || !/^[0-9a-f]{64}$/i.test(String(file.sha256)) || !MEDIA_TYPES.has(String(file.mediaType)) || ['bytes', 'durationMs', 'width', 'height', 'videoStreams', 'audioStreams'].some(key => !Number.isSafeInteger(file[key]) || Number(file[key]) < 0))) return false;
        const sheet = body.report.contactSheet;
        if (['width', 'height', 'columns', 'rows', 'frames'].some(key => !Number.isSafeInteger(sheet[key]) || Number(sheet[key]) < 0)) return false;
        return body.resource.slot === 'report' && body.resource.mediaType === 'application/json' && body.resource.url === `/api/v1/runtime/runs/${body.runId}/sandbox/resources/report` && /^[0-9a-f]{64}$/i.test(String(body.resource.sha256)) && Number.isSafeInteger(body.resource.size) && Number(body.resource.size) > 0;
      } catch { return false; }
    });
    return ready ? '原检查技术报告已读取' : '原检查报告回执待核对';
  }
  if (names.every(name => name === 'sandbox_inspect')) return '素材检查请求已返回回执';
  return '本步工具已返回回执';
}
export function inspectionActive(run: InspectionRun) { return !terminal.has(run.state); }
export function latchInspectionDetail(runId: string, detail: InspectionDetail, revokedRuns: Set<string>): InspectionDetail | undefined {
  const revoked = detail.inspection.errorCode === 'SANDBOX_SOURCE_REVOKED';
  if (revoked) revokedRuns.add(runId);
  return revokedRuns.has(runId) && !revoked ? undefined : detail;
}
export function mergeInspectionDetails(current: Record<string, InspectionDetail>, updates: Record<string, InspectionDetail>, revokedRuns: Set<string>): Record<string, InspectionDetail> {
  const next = { ...current };
  for (const [id, detail] of Object.entries(updates)) {
    const accepted = latchInspectionDetail(id, detail, revokedRuns);
    if (accepted) next[id] = accepted;
  }
  return next;
}
export function inspectionResultsReadable(detail?: InspectionDetail) {
  return !!detail && detail.inspection.errorCode !== 'SANDBOX_SOURCE_REVOKED' && detail.resources.length > 0;
}
export function inspectionResultAvailable(run: InspectionRun, detail?: InspectionDetail, revoked = false) {
  return !revoked && detail?.inspection.errorCode !== 'SANDBOX_SOURCE_REVOKED' && (run.state === 'succeeded' || run.state === 'cancelled' && detail?.inspection.state === 'succeeded');
}
const settledEnvironment = new Set(['cancelled', 'succeeded', 'failed', 'quarantined']);
export function inspectionNeedsEnvironmentCheck(run: InspectionRun, detail?: InspectionDetail) {
  const environment = detail?.inspection.state;
  if (run.state === 'cancelled') return !environment || !settledEnvironment.has(environment);
  if (run.state === 'interrupted') return !environment || !settledEnvironment.has(environment);
  return ['stopping', 'cancelling', 'unknown'].includes(environment ?? '');
}
export function inspectionStatus(run: InspectionRun, cancelling = false, detail?: InspectionDetail) {
  const environment = detail?.inspection.state;
  const revoked = detail?.inspection.errorCode === 'SANDBOX_SOURCE_REVOKED';
  if (run.state === 'cancelled' && environment === 'succeeded' && !revoked) return '检查结果已保存';
  if (run.state === 'cancelled' && environment === 'failed') return '检查未完成';
  if (run.state === 'cancelled' && environment === 'quarantined') return '检查输出没有通过核验';
  if (run.state === 'cancelled' && inspectionNeedsEnvironmentCheck(run, detail)) return '已停止新检查，正在核对执行环境';
  if (run.state === 'interrupted' && inspectionNeedsEnvironmentCheck(run, detail)) return '检查已中断，正在核对执行环境';
  if (cancelling && inspectionActive(run) || run.control === 'cancel' && inspectionActive(run)) return '正在停止检查';
  const labels: Record<string, string> = { queued: '等待检查', running: '正在检查素材', waiting_external: '正在核对检查结果', waiting_input: '等待继续处理', waiting_approval: '等待审阅', paused: '检查已暂停', pausing: '正在暂停检查', cancel_requested: '正在停止检查', succeeded: '检查结果已保存', cancelled: '检查已停止', interrupted: '检查已中断', failed: '检查未完成' };
  return labels[run.state] ?? '请核对原任务状态';
}
export function inspectionError(error: unknown) {
  if (error instanceof OrafoApiError) {
    if (error.status === 401) return '登录已过期，请恢复登录后读取原任务。';
    if (error.status === 403) return '当前账户无权检查这些素材，请重新核对项目范围。';
    if (/UNAVAILABLE|NOT_CONFIGURED|DISABLED/.test(error.code) || error.status === 503 || error.status === 404) return '素材检查暂时不可用。原素材已保留，可稍后重新读取。';
    if (error.status === 409) return '素材或任务状态已变化，请重新读取后核对。';
  }
  return '暂时无法核对进度。原任务编号已保留，请重新读取。';
}
export function inspectionFailure(reason?: string) {
  const code = /^([A-Z0-9_]+)(?::|$)/.exec(reason ?? '')?.[1] ?? '';
  if (/UNAVAILABLE|NOT_CONFIGURED|DISABLED/.test(code)) return '检查服务暂时不可用，原素材已保留。';
  if (/SOURCE|ASSET|REVOK|GENERATION/.test(code)) return '原素材的可用状态已变化，请重新核对素材。';
  if (/QUARANT|OUTPUT|RESOURCE/.test(code)) return '检查输出没有通过核验，暂时不能打开。';
  return code ? `这次检查未完成（${code}）。可查看原任务记录。` : '这次检查未完成，可重新读取原任务记录。';
}

export function readInspectionRun(value: unknown, scope: InspectionScope, expectedId?: string): InspectionRun {
  if (!record(value) || !UUID.test(String(value.id)) || expectedId && value.id !== expectedId || !record(value.scope) || value.scope.projectId !== scope.projectId || value.scope.branchId !== scope.branchId || typeof value.state !== 'string' || !Number.isSafeInteger(value.planRevision)) throw new Error('原检查任务的范围无法核对，请重新读取。');
  const binding = value.sandboxInspection;
  if (!record(binding) || binding.schemaVersion !== 1 || binding.purpose !== 'technical-inspect' || !validAssets(binding.assetIds) || !UUID.test(String(binding.operationId)) || !Array.isArray(binding.sources)) throw new Error('原检查任务的素材依据无法核对，请重新读取。');
  return value as InspectionRun;
}
export async function listInspections(scope: InspectionScope): Promise<InspectionRun[]> {
  const rows = await listRuns(scope.projectId, scope.branchId);
  return rows.filter(row => (row as Partial<InspectionRun>).sandboxInspection?.purpose === 'technical-inspect').map(row => readInspectionRun(row, scope)).sort((a, b) => b.createdAt.localeCompare(a.createdAt));
}
export async function getInspectionRun(id: string, scope: InspectionScope, transport: Transport = api) {
  if (!UUID.test(id) || !validScope(scope)) throw new Error('原检查任务编号无效。');
  return readInspectionRun(await transport.request('GET', `/runtime/runs/${id}`), scope, id);
}
/** A lost response is reconciled by GET of this exact id. Never replay the POST. */
export async function submitInspection(intent: InspectionIntent, transport: Transport = api) {
  checkIntent(intent);
  const body = await transport.request<{ run: unknown; inspection: unknown }>('POST', '/runtime/sandbox/inspections', intent, undefined, { keepalive: true });
  const run = readInspectionRun(body.run, intent, intent.id);
  if (run.sandboxInspection.assetIds.length !== intent.assetIds.length || run.sandboxInspection.assetIds.some((assetId, index) => assetId !== intent.assetIds[index])) throw new Error('检查任务的素材范围不一致，请核对原请求。');
  return run;
}
export async function getInspectionDetail(run: InspectionRun, transport: Transport = api): Promise<InspectionDetail> {
  const body = await transport.request<InspectionDetail>('GET', `/runtime/runs/${run.id}/sandbox`);
  if (!record(body?.inspection) || body.inspection.runId !== run.id || body.inspection.operationId !== run.sandboxInspection.operationId || body.inspection.purpose !== 'technical-inspect' || typeof body.inspection.state !== 'string' || !Array.isArray(body.inspection.sources) || !Array.isArray(body.resources)) throw new Error('检查结果与原任务不一致，请重新读取。');
  if (body.inspection.errorCode === 'SANDBOX_SOURCE_REVOKED') {
    if (body.inspection.sources.length !== 0 || body.resources.length !== 0 || !Array.isArray(body.inspection.resources) || body.inspection.resources.length !== 0) throw new Error('来源已撤销的检查只能返回原任务状态。');
    return body;
  }
  const sourceKeys: (keyof InspectionSource)[] = ['assetId', 'name', 'mediaType', 'sha256', 'size', 'generation', 'useRevision'];
  if (body.inspection.sources.length !== run.sandboxInspection.sources.length || body.inspection.sources.some((source, index) => !record(source) || sourceKeys.some(key => source[key] !== run.sandboxInspection.sources[index][key]))) throw new Error('检查结果与原素材依据不一致，请重新读取。');
  const slots = new Set<string>();
  const resources = body.resources.map(resource => {
    const expectedType = resource.slot === 'contact-sheet' ? 'image/png' : resource.slot === 'report' ? 'application/json' : '';
    const url = `/api/v1/runtime/runs/${run.id}/sandbox/resources/${resource.slot}`;
    if (!expectedType || resource.mediaType !== expectedType || resource.url !== url || !Number.isSafeInteger(resource.size) || resource.size < 1 || !/^[0-9a-f]{64}$/i.test(resource.sha256) || slots.has(resource.slot)) throw new Error('检查附件暂时无法核验，请重新读取。');
    slots.add(resource.slot);
    return { ...resource, url };
  });
  return { ...body, resources };
}
export async function observeInspectionDetails(runs: InspectionRun[], revokedRuns: Set<string>, onRevoked: (id: string, detail: InspectionDetail) => void, onError: (error: unknown) => void, transport: Transport = api): Promise<Record<string, InspectionDetail>> {
  const updates: Record<string, InspectionDetail> = {};
  for (const run of runs) {
    try {
      const observed = latchInspectionDetail(run.id, await getInspectionDetail(run, transport), revokedRuns);
      if (observed) {
        if (observed.inspection.errorCode === 'SANDBOX_SOURCE_REVOKED') onRevoked(run.id, observed);
        updates[run.id] = observed;
      }
    } catch (error) { onError(error); }
  }
  return updates;
}
export async function getInspectionReport(run: InspectionRun, transport: Transport = api): Promise<InspectionReport> {
  const report = await transport.request<InspectionReport>('GET', `/runtime/runs/${run.id}/sandbox/resources/report`);
  if (report?.schemaVersion !== 1 || report.profile !== 'media-inspect-v1' || !Array.isArray(report.files) || report.files.length !== run.sandboxInspection.sources.length || !record(report.contactSheet)) throw new Error('检查报告的格式暂时无法核对。');
  for (const [index, file] of report.files.entries()) {
    const source = run.sandboxInspection.sources[index];
    if (file.assetId !== source.assetId || file.sha256 !== source.sha256 || file.mediaType !== source.mediaType || file.bytes !== source.size || ['bytes', 'durationMs', 'width', 'height', 'videoStreams', 'audioStreams'].some(key => !Number.isSafeInteger(file[key as keyof typeof file]) || Number(file[key as keyof typeof file]) < 0)) throw new Error('检查报告与原素材不一致，请核对原任务。');
  }
  return report;
}
async function inspectionControl(run: InspectionRun, intent: InspectionControl, kind: InspectionControl['kind'], transport: Transport) {
  if (intent.runId !== run.id || intent.projectId !== run.scope.projectId || intent.branchId !== run.scope.branchId || intent.kind !== kind || !UUID.test(intent.messageId)) throw new Error('执行操作与原任务不一致，没有提交。');
  return transport.request('POST', `/runtime/runs/${run.id}/inputs`, { messageId: intent.messageId, kind, expectedPlanRevision: run.planRevision }, undefined, { keepalive: true });
}
export const cancelInspection = (run: InspectionRun, intent: InspectionControl, transport: Transport = api) => inspectionControl(run, intent, 'cancel', transport);
export const resumeInspection = (run: InspectionRun, intent: InspectionControl, transport: Transport = api) => inspectionControl(run, intent, 'resume', transport);
export async function readInspectionControl(control: InspectionControl, transport: Transport = api): Promise<'received' | 'applied' | 'rejected' | 'superseded' | 'unknown'> {
  const body = await transport.request<{ inputs?: { runId: string; messageId: string; kind: string; receipt: string }[] }>('GET', `/runtime/runs/${control.runId}/inputs`);
  if (!Array.isArray(body.inputs)) throw new Error('原停止操作的回执无法核对。');
  const row = body.inputs.find(input => input.runId === control.runId && input.messageId === control.messageId && input.kind === control.kind);
  return row && ['received', 'applied', 'rejected', 'superseded'].includes(row.receipt) ? row.receipt as 'received' | 'applied' | 'rejected' | 'superseded' : 'unknown';
}

export function inspectionAssets(snapshot: Snapshot, scope: InspectionScope): AssetRow[] {
  if (snapshot.project.id !== scope.projectId || snapshot.project.branchId !== scope.branchId) throw new Error('当前项目或方案已变化，请重新选择素材。');
  const ids = new Set<string>();
  return snapshot.assets.filter(asset => {
    if (!UUID.test(asset.id) || ids.has(asset.id) || !MEDIA_TYPES.has(asset.mimeType ?? '')) return false;
    ids.add(asset.id); return true;
  });
}
/** Local data contains request pointers only; the server owns state and results. */
export function inspectionJournal(namespace: string, scope: InspectionScope, storage?: StorageLike | null) {
  const target = storage === undefined ? (() => { try { return typeof localStorage === 'undefined' ? null : localStorage; } catch { return null; } })() : storage;
  const key = `orafo:sandbox-inspection:v1:${namespace}:${scope.projectId}:${scope.branchId}`;
  let memory: InspectionJournal = { controls: [] };
  const read = (): InspectionJournal => {
    try {
      const saved = JSON.parse(target?.getItem(key) ?? 'null');
      if (!saved) return memory;
      const controls = Array.isArray(saved.controls) ? saved.controls.filter((row: InspectionControl) => row && row.projectId === scope.projectId && row.branchId === scope.branchId && UUID.test(row.runId) && UUID.test(row.messageId) && ['cancel', 'resume'].includes(row.kind)).slice(0, 100) : [];
      let submission: InspectionIntent | undefined;
      try { checkIntent(saved.submission); if (saved.submission.projectId === scope.projectId && saved.submission.branchId === scope.branchId) submission = saved.submission; } catch { /* Ignore malformed local pointers. */ }
      return { ...(submission ? { submission } : {}), controls };
    } catch { return memory; }
  };
  const write = (next: InspectionJournal) => { memory = next; try { target?.setItem(key, JSON.stringify(next)); } catch { /* Server history still restores accepted runs. */ } };
  return { read, write };
}

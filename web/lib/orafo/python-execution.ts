import { api, OrafoApiError, type Http } from './http';
import { listRuns, type RunRow } from './runtime';
import type { InspectionScope, InspectionSource } from './sandbox-inspection';

export type PythonOutput = { slot: 'result-json' | 'result-text' | 'result-image'; mediaType: 'application/json' | 'text/plain' | 'image/png' };
export type PythonWorkspaceBinding = { id: string; checkpointId: string; expectedRevision: number; leaseEpoch: number; ownerId: string; checkpointSHA256?: string; profileDigest?: string };
export type PythonIntent = InspectionScope & { id: string; sessionId: string; assetIds: string[]; code: string; outputs: PythonOutput[]; workspace?: PythonWorkspaceBinding };
export type PythonBinding = { schemaVersion: 1; purpose: 'python-offline'; assetIds: string[]; operationId: string; sources: InspectionSource[]; python: { profile: 'python-offline-v1'; profileDigest: string; codeSHA256: string; outputs: PythonOutput[]; workspace?: PythonWorkspaceBinding } };
export type PythonRun = RunRow & { sandboxInspection: PythonBinding; control?: string };
export type PythonResource = { slot: PythonOutput['slot'] | 'report'; mediaType: string; size: number; sha256: string; url: string };
export type PythonDetail = { inspection: { runId: string; operationId: string; state: string; purpose: 'python-offline'; sources: InspectionSource[]; errorCode?: string; resources: PythonResource[] }; resources: PythonResource[] };
export type PythonReport = { schemaVersion: 1; profile: 'python-offline-v1'; codeSHA256: string; inputs: { assetId: string; sha256: string; mediaType: string; bytes: number }[]; contextInputs?: { slot: string; mediaType: string; bytes: number; sha256: string }[]; exitCode: number; stdout: string; stderr: string; stdoutDroppedBytes: number; stderrDroppedBytes: number; outputs: { slot: PythonOutput['slot']; mediaType: string; bytes: number; sha256: string }[] };
export type PythonControl = InspectionScope & { runId: string; messageId: string; kind: 'pause' | 'resume' | 'cancel'; expectedPlanRevision: number };
export type PythonJournalData = { pending?: PythonIntent; requests: PythonIntent[]; controls: PythonControl[] };
export type PythonResult = { report: PythonReport; resources: { resource: PythonResource; blob: Blob; text?: string; dimensions?: { width: number; height: number } }[] };
type StorageLike = Pick<Storage, 'getItem' | 'setItem'>;
type Transport = Pick<Http, 'request' | 'requestBlob'>;
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const digest = /^[0-9a-f]{64}$/;
const media = new Set(['video/mp4', 'video/webm', 'audio/wav', 'audio/x-wav', 'audio/mpeg', 'audio/flac', 'audio/ogg', 'image/png', 'image/jpeg']);
const environmentStates = new Set(['prepared', 'committed', 'running', 'stopping', 'unknown', 'succeeded', 'failed', 'cancelled', 'quarantined']);
const settled = new Set(['succeeded', 'failed', 'cancelled', 'quarantined']);
const queues = new Map<string, Promise<void>>();
export const PYTHON_OUTPUTS: readonly PythonOutput[] = [ { slot: 'result-json', mediaType: 'application/json' }, { slot: 'result-text', mediaType: 'text/plain' }, { slot: 'result-image', mediaType: 'image/png' } ];
export const PYTHON_SAMPLE = `import json\nfrom pathlib import Path\n\nmanifest = json.loads(Path('/input/manifest.json').read_text())\nsummary = [{'assetId': item['assetId'], 'bytes': item['bytes']}\n           for item in manifest['files']]\nPath('/output/result.json').write_text(\n    json.dumps(summary, ensure_ascii=False, indent=2), encoding='utf-8')\nprint('已读取', len(summary), '项输入的文件信息')\n`;
const record = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value);
const integer = (value: unknown, min = 0, max = Number.MAX_SAFE_INTEGER): value is number => Number.isSafeInteger(value) && Number(value) >= min && Number(value) <= max;
const validScope = (scope: InspectionScope) => typeof scope.projectId === 'string' && typeof scope.branchId === 'string' && uuid.test(scope.projectId) && uuid.test(scope.branchId);
const sameIds = (a: string[], b: string[]) => a.length === b.length && a.every((id, index) => id === b[index]);
const sameOutputs = (a: PythonOutput[], b: PythonOutput[]) => a.length === b.length && a.every((output, index) => output.slot === b[index].slot && output.mediaType === b[index].mediaType);
const sameWorkspace = (a?: PythonWorkspaceBinding, b?: PythonWorkspaceBinding) => !a && !b || !!a && !!b && ['id', 'checkpointId', 'expectedRevision', 'leaseEpoch', 'ownerId'].every(key => a[key as keyof PythonWorkspaceBinding] === b[key as keyof PythonWorkspaceBinding]);
const sameRequest = (a: PythonIntent, b: PythonIntent) => a.id === b.id && a.sessionId === b.sessionId && a.projectId === b.projectId && a.branchId === b.branchId && a.code === b.code && sameIds(a.assetIds, b.assetIds) && sameOutputs(a.outputs, b.outputs) && sameWorkspace(a.workspace,b.workspace);
const workspaceValid = (w: unknown, id: unknown) => w === undefined || record(w) && Object.keys(w).every(key => ['id','checkpointId','expectedRevision','leaseEpoch','ownerId','checkpointSHA256','profileDigest'].includes(key)) && uuid.test(String(w.id)) && (w.checkpointId === '' || uuid.test(String(w.checkpointId))) && integer(w.expectedRevision,1) && integer(w.leaseEpoch,1) && w.ownerId === id && (w.checkpointSHA256 === undefined || digest.test(String(w.checkpointSHA256))) && (w.profileDigest === undefined || digest.test(String(w.profileDigest)));
const sameResourceFields = (a: unknown[], b: unknown[]) => a.length === b.length && a.every((resource, index) => {
  const other = b[index];
  return record(resource) && record(other) && ['slot', 'mediaType', 'size', 'sha256', 'url'].every(key => resource[key] === other[key]);
});
const assetsValid = (value: unknown): value is string[] => Array.isArray(value) && value.length >= 1 && value.length <= 16 && value.every(id => typeof id === 'string' && uuid.test(id)) && new Set(value).size === value.length;
const outputsValid = (value: unknown): value is PythonOutput[] => Array.isArray(value) && value.length >= 1 && value.length <= 3 && new Set(value.map(row => record(row) ? row.slot : undefined)).size === value.length && value.every(row => record(row) && Object.keys(row).every(key => key === 'slot' || key === 'mediaType') && PYTHON_OUTPUTS.some(option => option.slot === row.slot && option.mediaType === row.mediaType));
export const pythonCodeBytes = (code: string) => new TextEncoder().encode(code).length;
export async function pythonSHA256(bytes: Uint8Array) {
  if (typeof crypto === 'undefined' || !crypto.subtle) throw new Error('当前浏览器无法核验字节摘要，请使用安全连接后再继续。');
  return [...new Uint8Array(await crypto.subtle.digest('SHA-256', new Uint8Array(bytes).buffer))].map(value => value.toString(16).padStart(2, '0')).join('');
}
export function validatePythonIntent(value: unknown): asserts value is PythonIntent {
  if (!record(value) || Object.keys(value).some(key => !['id', 'sessionId', 'projectId', 'branchId', 'assetIds', 'code', 'outputs', 'workspace'].includes(key)) || !validScope(value as PythonIntent) || !uuid.test(String(value.id)) || !uuid.test(String(value.sessionId)) || !assetsValid(value.assetIds) || typeof value.code !== 'string' || !value.code.trim() || value.code.includes('\0') || pythonCodeBytes(value.code) > 32768 || !outputsValid(value.outputs) || !workspaceValid(value.workspace,value.id)) throw new Error('请核对代码、项目素材、工作区和声明输出；代码上限为 32 KiB，没有提交请求。');
}
function sourceValid(source: unknown, id: string): source is InspectionSource {
  return record(source) && source.assetId === id && typeof source.name === 'string' && media.has(String(source.mediaType)) && digest.test(String(source.sha256)) && integer(source.size, 1, 64 * 1024 * 1024) && integer(source.generation, 1) && integer(source.useRevision, 1);
}
export function readPythonRun(value: unknown, scope: InspectionScope, id?: string): PythonRun {
  if (!record(value) || !uuid.test(String(value.id)) || id !== undefined && value.id !== id || !record(value.scope) || value.scope.projectId !== scope.projectId || value.scope.branchId !== scope.branchId || typeof value.state !== 'string' || !integer(value.planRevision) || typeof value.createdAt !== 'string') throw new Error('原脚本任务的身份或项目范围不一致。');
  const binding = value.sandboxInspection;
  if (!record(binding) || binding.schemaVersion !== 1 || binding.purpose !== 'python-offline' || !uuid.test(String(binding.operationId)) || !assetsValid(binding.assetIds) || !Array.isArray(binding.sources) || binding.sources.length !== binding.assetIds.length || binding.sources.some((source, index) => !sourceValid(source, (binding.assetIds as string[])[index])) || !record(binding.python) || binding.python.profile !== 'python-offline-v1' || !digest.test(String(binding.python.profileDigest)) || !digest.test(String(binding.python.codeSHA256)) || !outputsValid(binding.python.outputs)) throw new Error('原脚本任务的代码摘要或素材依据无法核对。');
  const workspace = binding.python.workspace;
  if (!workspaceValid(workspace,value.id) || workspace !== undefined && (!record(workspace) || workspace.profileDigest !== binding.python.profileDigest || workspace.checkpointId !== '' && !digest.test(String(workspace.checkpointSHA256)))) throw new Error('原脚本的工作区租约或检查点摘要无法核对。');
  return value as PythonRun;
}
export async function assertPythonRequest(run: PythonRun, intent: PythonIntent) {
  validatePythonIntent(intent);
  if (run.id !== intent.id || run.scope.projectId !== intent.projectId || run.scope.branchId !== intent.branchId || !sameIds(run.sandboxInspection.assetIds, intent.assetIds) || !sameOutputs(run.sandboxInspection.python.outputs, intent.outputs) || !sameWorkspace(run.sandboxInspection.python.workspace,intent.workspace) || run.sandboxInspection.python.codeSHA256 !== await pythonSHA256(new TextEncoder().encode(intent.code))) throw new Error('原脚本任务与已保存的代码、素材、工作区或声明输出不一致；没有重新执行。');
}
export async function listPythonRuns(scope: InspectionScope) {
  if (!validScope(scope)) throw new Error('请先选择项目。');
  return (await listRuns(scope.projectId, scope.branchId)).filter(row => (row as Partial<PythonRun>).sandboxInspection?.purpose === 'python-offline').map(row => readPythonRun(row, scope)).sort((a, b) => b.createdAt.localeCompare(a.createdAt));
}
export async function getPythonRun(id: string, scope: InspectionScope, transport: Transport = api) {
  if (!uuid.test(id) || !validScope(scope)) throw new Error('原脚本任务编号无效。');
  return readPythonRun(await transport.request('GET', `/runtime/runs/${id}`), scope, id);
}
export function pythonJournal(namespace: string, scope: InspectionScope, storage?: StorageLike | null) {
  if (!namespace || !validScope(scope)) throw new Error('脚本原请求的身份范围不完整。');
  const key = `orafo:sandbox-python:v1:${namespace}:${scope.projectId}:${scope.branchId}`;
  const target = storage === undefined ? (() => { try { return typeof localStorage === 'undefined' ? null : localStorage; } catch { return null; } })() : storage;
  const read = (): PythonJournalData => {
    const raw = target?.getItem(key); if (raw === undefined || raw === null) return { requests: [], controls: [] };
    const saved: unknown = JSON.parse(raw);
    if (!record(saved) || !Array.isArray(saved.requests) || saved.requests.length > 40 || !Array.isArray(saved.controls) || saved.controls.length > 100) throw new Error('脚本原请求记录无法核对，请保留现场；没有重新执行。');
    const requests = saved.requests as PythonIntent[];
    for (const intent of [...requests, ...(saved.pending ? [saved.pending] : [])]) { validatePythonIntent(intent); if (intent.projectId !== scope.projectId || intent.branchId !== scope.branchId) throw new Error('脚本原请求不属于当前项目。'); }
    if (new Set(requests.map(intent => intent.id)).size !== requests.length || saved.pending && !requests.some(intent => sameRequest(intent, saved.pending as PythonIntent))) throw new Error('脚本原请求身份无法核对。');
    const controls = saved.controls as PythonControl[];
    if (controls.some(control => !control || control.projectId !== scope.projectId || control.branchId !== scope.branchId || !uuid.test(control.runId) || !uuid.test(control.messageId) || !integer(control.expectedPlanRevision) || !['cancel', 'pause', 'resume'].includes(control.kind))) throw new Error('脚本原操作记录无法核对。');
    return { requests, controls, ...(saved.pending ? { pending: saved.pending as PythonIntent } : {}) };
  };
  const write = (next: PythonJournalData) => {
    if (!target) throw new Error('浏览器无法保存原请求，请允许本地存储后再提交。');
    const serialized = JSON.stringify(next); target.setItem(key, serialized);
    if (target.getItem(key) !== serialized) throw new Error('原请求未能持久保存，没有提交。');
  };
  return { key, scope: { ...scope }, read, write };
}
export type PythonJournal = ReturnType<typeof pythonJournal>;
export async function withPythonRequestLock<T>(key: string, task: () => Promise<T>): Promise<T> {
  const previous = queues.get(key) ?? Promise.resolve(); let release!: () => void;
  const pending = new Promise<void>(resolve => { release = resolve; }), tail = previous.catch(() => undefined).then(() => pending);
  queues.set(key, tail); await previous.catch(() => undefined);
  try { return typeof navigator !== 'undefined' && navigator.locks?.request ? await navigator.locks.request(key, task) : await task(); }
  finally { release(); if (queues.get(key) === tail) queues.delete(key); }
}
/** Persist the complete reviewed request before sending once. An uncertain write is never replayed. */
export async function submitPythonExecution(input: PythonIntent, journal: PythonJournal, transport: Transport = api) {
  validatePythonIntent(input);
  if (input.projectId !== journal.scope.projectId || input.branchId !== journal.scope.branchId) throw new Error('脚本请求不属于当前项目，没有提交。');
  const intent: PythonIntent = JSON.parse(JSON.stringify(input));
  return withPythonRequestLock(journal.key, async () => {
    const saved = journal.read();
    if (saved.pending || saved.requests.some(previous => previous.id === intent.id)) throw new Error('已有原脚本请求需要核对，请读取原任务；没有重复提交。');
    journal.write({ ...saved, pending: intent, requests: [intent, ...saved.requests].slice(0, 40) });
    try {
      const body = await transport.request<{ run: unknown }>('POST', '/runtime/sandbox/python-executions', intent, undefined, { keepalive: true });
      const run = readPythonRun(body.run, intent, intent.id); await assertPythonRequest(run, intent);
      const current = journal.read(); if (current.pending?.id === intent.id) { delete current.pending; journal.write(current); }
      return run;
    } catch (error) {
      // A post-commit detail read can itself be denied. Only explicit admission
      // refusals prove this request did not create a Run; generic 4xx do not.
      if (error instanceof OrafoApiError && (error.status === 401 || error.code === 'csrf_failed' || ['SANDBOX_PYTHON_INPUT_INVALID', 'SANDBOX_PYTHON_UNAVAILABLE'].includes(error.code))) { const current = journal.read(); if (current.pending?.id === intent.id) { delete current.pending; journal.write(current); } }
      throw error;
    }
  });
}
export async function recoverPythonRequest(journal: PythonJournal, scope: InspectionScope, transport: Transport = api) {
  if (scope.projectId !== journal.scope.projectId || scope.branchId !== journal.scope.branchId) throw new Error('原请求不属于当前项目，没有重新执行。');
  const pending = journal.read().pending; if (!pending) return;
  const run = await getPythonRun(pending.id, scope, transport); await assertPythonRequest(run, pending);
  const latest = journal.read(); if (latest.pending?.id === pending.id) { delete latest.pending; journal.write(latest); }
  return run;
}
export const pythonEnvironmentPending = (run: PythonRun, detail?: PythonDetail) => ['cancelled', 'interrupted'].includes(run.state) ? !settled.has(detail?.inspection.state ?? '') : ['unknown', 'stopping'].includes(detail?.inspection.state ?? '');
export const pythonRunActive = (run: PythonRun) => !['succeeded', 'failed', 'cancelled', 'interrupted'].includes(run.state);
export function pythonStatus(run: PythonRun, detail?: PythonDetail) {
  if (pythonEnvironmentPending(run, detail)) return '已停止后续执行，正在核对原环境';
  if (detail?.inspection.state === 'succeeded') return '脚本结果已保存';
  const labels: Record<string, string> = { queued: '等待执行脚本', running: '正在执行脚本', succeeded: '脚本结果已保存', failed: '脚本未完成', cancelled: '脚本环境已停止', interrupted: '脚本已中断', paused: '后续处理已暂停', pausing: '正在暂停后续处理', cancel_requested: '正在停止脚本', waiting_input: '等待核对原任务', waiting_external: '正在核对原结果' };
  return labels[run.state] ?? '请核对原脚本任务';
}
export async function getPythonDetail(run: PythonRun, transport: Transport = api): Promise<PythonDetail> {
  const body: unknown = await transport.request('GET', `/runtime/runs/${run.id}/sandbox`);
  return readPythonDetail(body, run);
}
export function readPythonDetail(body: unknown, run: PythonRun): PythonDetail {
  if (!record(body) || !record(body.inspection) || body.inspection.runId !== run.id || body.inspection.operationId !== run.sandboxInspection.operationId || body.inspection.purpose !== 'python-offline' || !environmentStates.has(String(body.inspection.state)) || !Array.isArray(body.inspection.sources) || !Array.isArray(body.resources) || !Array.isArray(body.inspection.resources)) throw new Error('脚本结果与原任务身份不一致。');
  if (body.inspection.errorCode === 'SANDBOX_SOURCE_REVOKED') {
    if (body.inspection.sources.length || body.resources.length || body.inspection.resources.length) throw new Error('来源撤回后只能返回原任务状态。');
    return body as PythonDetail;
  }
  const keys: (keyof InspectionSource)[] = ['assetId', 'name', 'mediaType', 'sha256', 'size', 'generation', 'useRevision'];
  if (body.inspection.sources.length !== run.sandboxInspection.sources.length || body.inspection.sources.some((source, index) => !record(source) || keys.some(key => source[key] !== run.sandboxInspection.sources[index][key]))) throw new Error('脚本结果的素材依据已变化。');
  const expected = [{ slot: 'report', mediaType: 'application/json' }, ...run.sandboxInspection.python.outputs], seen = new Set<string>();
  for (const item of body.resources) {
    if (!record(item) || !expected.some(output => output.slot === item.slot && output.mediaType === item.mediaType) || seen.has(String(item.slot)) || item.url !== `/api/v1/runtime/runs/${run.id}/sandbox/resources/${item.slot}` || !integer(item.size, 1, item.slot === 'report' ? 128 * 1024 : 1024 * 1024) || !digest.test(String(item.sha256))) throw new Error('脚本附件的槽位、地址或字节依据无效。');
    seen.add(String(item.slot));
  }
  if (!sameResourceFields(body.resources, body.inspection.resources) || body.resources.length && (body.inspection.state !== 'succeeded' || expected.some(output => !seen.has(output.slot)))) throw new Error('脚本附件还没有通过完整核验。');
  return body as PythonDetail;
}
export function latchPythonDetail(runId: string, detail: PythonDetail, revoked: Set<string>) {
  if (detail.inspection.errorCode === 'SANDBOX_SOURCE_REVOKED') revoked.add(runId);
  return revoked.has(runId) && detail.inspection.errorCode !== 'SANDBOX_SOURCE_REVOKED' ? undefined : detail;
}
export const pythonPayloadDenied = (error: unknown) => error instanceof OrafoApiError && [401, 403].includes(error.status);
export async function observePythonDetails(runs: PythonRun[], revoked: Set<string>, onRevoked: (id: string, detail: PythonDetail) => void, onError: (error: unknown, runId: string) => void, transport: Transport = api) {
  const updates: Record<string, PythonDetail> = {};
  for (const run of runs) {
    try {
      const detail = latchPythonDetail(run.id, await getPythonDetail(run, transport), revoked);
      if (!detail) continue;
      if (detail.inspection.errorCode === 'SANDBOX_SOURCE_REVOKED') onRevoked(run.id, detail);
      updates[run.id] = detail;
    } catch (cause) { if (pythonPayloadDenied(cause)) revoked.add(run.id); onError(cause, run.id); }
  }
  return updates;
}
export function pythonResultsReadable(detail?: PythonDetail) { return !!detail && detail.inspection.errorCode !== 'SANDBOX_SOURCE_REVOKED' && detail.inspection.state === 'succeeded' && detail.resources.length > 0; }
function readReport(value: unknown, run: PythonRun, detail: PythonDetail): PythonReport {
  if (!record(value) || value.schemaVersion !== 1 || value.profile !== 'python-offline-v1' || value.codeSHA256 !== run.sandboxInspection.python.codeSHA256 || value.exitCode !== 0 || typeof value.stdout !== 'string' || typeof value.stderr !== 'string' || value.stdout.length > 16384 || value.stderr.length > 16384 || pythonCodeBytes(value.stdout) > 3 * 16384 || pythonCodeBytes(value.stderr) > 3 * 16384 || !integer(value.stdoutDroppedBytes) || !integer(value.stderrDroppedBytes) || !Array.isArray(value.inputs) || value.inputs.length !== run.sandboxInspection.sources.length || !Array.isArray(value.outputs) || value.outputs.length !== run.sandboxInspection.python.outputs.length) throw new Error('脚本报告的结构或日志上限不匹配。');
  for (const [index, item] of value.inputs.entries()) { const source = run.sandboxInspection.sources[index]; if (!record(item) || item.assetId !== source.assetId || item.sha256 !== source.sha256 || item.mediaType !== source.mediaType || item.bytes !== source.size) throw new Error('脚本报告与原输入不一致。'); }
  const seen = new Set<string>();
  for (const [index, item] of value.outputs.entries()) {
    const declared = run.sandboxInspection.python.outputs[index];
    if (!record(item) || seen.has(String(item.slot)) || declared.slot !== item.slot || declared.mediaType !== item.mediaType || !detail.resources.some(resource => resource.slot === item.slot && resource.mediaType === item.mediaType && resource.size === item.bytes && resource.sha256 === item.sha256)) throw new Error('脚本报告与实际结果附件不一致。');
    seen.add(String(item.slot));
  }
  return value as PythonReport;
}
export function readPythonPNGDimensions(bytes: Uint8Array) {
  if (bytes.length < 33 || ![137, 80, 78, 71, 13, 10, 26, 10].every((value, index) => bytes[index] === value) || ![73, 72, 68, 82].every((value, index) => bytes[index + 12] === value)) throw new Error('图片结果不是可核对的 PNG。');
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength), width = view.getUint32(16), height = view.getUint32(20);
  if (!width || !height || width * height > 4 * 1024 * 1024) throw new Error('图片结果超过允许的像素范围。');
  return { width, height };
}
export async function readPythonResults(run: PythonRun, detail: PythonDetail, revoked: Set<string>, transport: Transport = api): Promise<PythonResult> {
  detail = readPythonDetail(detail, run);
  if (revoked.has(run.id) || !pythonResultsReadable(detail)) throw new Error('原脚本结果不可读取。');
  const resources: PythonResult['resources'] = [];
  for (const resource of detail.resources) {
    if (resource.url !== `/api/v1/runtime/runs/${run.id}/sandbox/resources/${resource.slot}`) throw new Error('拒绝不属于原任务的结果地址。');
    let blob: Blob;
    try { blob = await transport.requestBlob('GET', resource.url.slice('/api/v1'.length)); }
    catch (cause) { if (pythonPayloadDenied(cause)) revoked.add(run.id); throw cause; }
    if (revoked.has(run.id)) throw new Error('来源或读取权限已变化，旧结果已隐藏。');
    if (blob.size !== resource.size || blob.size > (resource.slot === 'report' ? 128 * 1024 : 1024 * 1024) || blob.type.split(';')[0] !== resource.mediaType) throw new Error('结果字节大小或类型与原回执不一致。');
    const bytes = new Uint8Array(await blob.arrayBuffer());
    if (await pythonSHA256(bytes) !== resource.sha256) throw new Error('结果字节摘要与原回执不一致。');
    if (revoked.has(run.id)) throw new Error('来源或读取权限已变化，旧结果已隐藏。');
    if (resource.mediaType === 'image/png') resources.push({ resource, blob, dimensions: readPythonPNGDimensions(bytes) });
    else {
      let text: string;
      try { text = new TextDecoder('utf-8', { fatal: true }).decode(bytes); } catch { throw new Error('文字结果不是有效的 UTF-8，暂时不能打开。'); }
      if (resource.mediaType === 'application/json') { try { JSON.parse(text); } catch { throw new Error('结果不是可读取的单一 JSON 文档。'); } }
      if (resource.mediaType === 'text/plain' && text.includes('\0')) throw new Error('文字结果含有不受支持的空字节。');
      resources.push({ resource, blob, text });
    }
  }
  const reportFile = resources.find(item => item.resource.slot === 'report');
  if (!reportFile?.text || revoked.has(run.id)) throw new Error('原脚本报告尚未通过核验。');
  const report = readReport(JSON.parse(reportFile.text), run, detail);
  const workspace = run.sandboxInspection.python.workspace;
  let contextFiles: { slot: string; mediaType: string; size: number; sha256: string }[] = [];
  if (workspace?.checkpointId) {
    try {
      const value = await transport.request<{ checkpoint: { id: string; workspaceId: string; sha256: string; profileDigest: string; files: typeof contextFiles } }>('GET', `/runtime/sandbox/workspaces/${workspace.id}/checkpoints/${workspace.checkpointId}`);
      const cp = value.checkpoint;
      if (cp.id !== workspace.checkpointId || cp.workspaceId !== workspace.id || cp.sha256 !== workspace.checkpointSHA256 || cp.profileDigest !== run.sandboxInspection.python.profileDigest || !Array.isArray(cp.files) || cp.files.length < 1 || cp.files.length > 3) throw new Error('原脚本的检查点清单无法核对。');
      contextFiles = cp.files;
    } catch (cause) { if (pythonPayloadDenied(cause)) revoked.add(run.id); throw cause; }
  }
  if (revoked.has(run.id) || !Array.isArray(report.contextInputs ?? []) || (report.contextInputs?.length ?? 0) !== contextFiles.length || contextFiles.some((file,index) => { const input = report.contextInputs?.[index]; return !input || file.slot !== input.slot || file.mediaType !== input.mediaType || file.size !== input.bytes || file.sha256 !== input.sha256; })) throw new Error('脚本报告与冻结工作区输入不一致。');
  return { report, resources };
}
export async function submitPythonControl(run: PythonRun, kind: PythonControl['kind'], journal: PythonJournal, transport: Transport = api) {
  if (run.scope.projectId !== journal.scope.projectId || run.scope.branchId !== journal.scope.branchId) throw new Error('执行操作不属于当前项目，没有提交。');
  return withPythonRequestLock(journal.key, async () => {
    const saved = journal.read(); if (saved.controls.some(control => control.runId === run.id)) throw new Error('原执行操作还需核对，没有重复发送。');
    const control: PythonControl = { projectId: run.scope.projectId, branchId: run.scope.branchId!, runId: run.id, messageId: crypto.randomUUID(), kind, expectedPlanRevision: run.planRevision };
    if (!validScope(control) || !uuid.test(control.runId) || !['pause', 'resume', 'cancel'].includes(kind)) throw new Error('原执行操作无效。');
    journal.write({ ...saved, controls: [...saved.controls, control] });
    try { return await transport.request('POST', `/runtime/runs/${run.id}/inputs`, { messageId: control.messageId, kind: control.kind, expectedPlanRevision: control.expectedPlanRevision }, undefined, { keepalive: true }); }
    catch (error) {
      if (error instanceof OrafoApiError && (error.status === 401 || error.code === 'csrf_failed')) { const current = journal.read(); journal.write({ ...current, controls: current.controls.filter(row => row.messageId !== control.messageId) }); }
      throw error;
    }
  });
}
export async function readPythonControl(control: PythonControl, transport: Transport = api) {
  const body = await transport.request<{ inputs?: { runId: string; messageId: string; kind: string; receipt: string }[] }>('GET', `/runtime/runs/${control.runId}/inputs`);
  if (!Array.isArray(body.inputs)) throw new Error('原执行操作的回执无法核对。');
  const found = body.inputs.find(input => input.runId === control.runId && input.messageId === control.messageId && input.kind === control.kind);
  return found && ['received', 'applied', 'rejected', 'superseded'].includes(found.receipt) ? found.receipt : 'unknown';
}

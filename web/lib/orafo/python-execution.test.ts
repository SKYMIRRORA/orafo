import { afterEach, describe, expect, it, vi } from 'vitest';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { PythonExecution, PythonExecutionResult } from '@/components/assistant/python-execution';
import { api, OrafoApiError, type Http } from './http';
import { assertPythonRequest, getPythonDetail, latchPythonDetail, listPythonRuns, observePythonDetails, PYTHON_OUTPUTS, pythonCodeBytes, pythonEnvironmentPending, pythonJournal, pythonResultsReadable, pythonSHA256, pythonStatus, readPythonControl, readPythonDetail, readPythonPNGDimensions, readPythonResults, readPythonRun, recoverPythonRequest, submitPythonControl, submitPythonExecution, validatePythonIntent, type PythonDetail, type PythonIntent, type PythonReport, type PythonResource, type PythonRun } from './python-execution';

const uuid = (value: number) => `b0000000-0000-4000-8000-${String(value).padStart(12, '0')}`;
const scope = { projectId: uuid(1), branchId: uuid(2) };
const intent = (): PythonIntent => ({ ...scope, id: uuid(3), sessionId: uuid(4), assetIds: [uuid(5)], code: "print('已审阅的原代码')\n", outputs: [{ ...PYTHON_OUTPUTS[0] }] });
const storage = () => { const values = new Map<string, string>(); return { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); } }; };
const transport = (request = vi.fn(), requestBlob = vi.fn()) => ({ request, requestBlob }) as Pick<Http, 'request' | 'requestBlob'>;
async function run(body = intent(), state = 'succeeded'): Promise<PythonRun> {
  return { id: body.id, state, planRevision: 1, modality: 'text', goal: '离线 Python', scope, createdAt: '2026-10-21T00:00:00Z', updatedAt: '2026-10-21T00:00:00Z', sandboxInspection: { schemaVersion: 1, purpose: 'python-offline', operationId: uuid(6), assetIds: [...body.assetIds], sources: body.assetIds.map(assetId => ({ assetId, name: '原素材.png', mediaType: 'image/png', sha256: 'a'.repeat(64), size: 12, generation: 1, useRevision: 1 })), python: { profile: 'python-offline-v1', profileDigest: 'd'.repeat(64), codeSHA256: await pythonSHA256(new TextEncoder().encode(body.code)), outputs: body.outputs.map(output => ({ ...output })) } } };
}
async function fixtures(body = intent()) {
  const original = await run(body), blobs = new Map<string, Blob>(), resources: PythonResource[] = [];
  const add = async (slot: PythonResource['slot'], mediaType: string, blob: Blob) => {
    const resource = { slot, mediaType, size: blob.size, sha256: await pythonSHA256(new Uint8Array(await blob.arrayBuffer())), url: `/api/v1/runtime/runs/${original.id}/sandbox/resources/${slot}` };
    resources.push(resource); blobs.set(resource.url.slice('/api/v1'.length), blob); return resource;
  };
  const png = Uint8Array.from(Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScLbtAAAAABJRU5ErkJggg==', 'base64'));
  for (const output of body.outputs) await add(output.slot, output.mediaType, new Blob([output.slot === 'result-image' ? png : output.slot === 'result-text' ? '<img src=x onerror=alert(1)>\n' : JSON.stringify({ result: '<script>alert(1)</script>', measured: 2 })], { type: output.mediaType }));
  const report: PythonReport = { schemaVersion: 1, profile: 'python-offline-v1', codeSHA256: original.sandboxInspection.python.codeSHA256, inputs: original.sandboxInspection.sources.map(source => ({ assetId: source.assetId, sha256: source.sha256, mediaType: source.mediaType, bytes: source.size })), exitCode: 0, stdout: '<script>window.BAD=true</script>\n', stderr: '', stdoutDroppedBytes: 12, stderrDroppedBytes: 0, outputs: resources.map(resource => ({ slot: resource.slot as PythonIntent['outputs'][number]['slot'], mediaType: resource.mediaType, bytes: resource.size, sha256: resource.sha256 })) };
  await add('report', 'application/json', new Blob([JSON.stringify(report)], { type: 'application/json' }));
  const detail: PythonDetail = { inspection: { runId: original.id, operationId: original.sandboxInspection.operationId, state: 'succeeded', purpose: 'python-offline', sources: original.sandboxInspection.sources, resources }, resources };
  return { original, detail, blobs, report, requestBlob: vi.fn(async (_method: string, path: string) => blobs.get(path)!) };
}
function redacted(detail: PythonDetail, state = 'stopping'): PythonDetail { return { inspection: { ...detail.inspection, state, errorCode: 'SANDBOX_SOURCE_REVOKED', sources: [], resources: [] }, resources: [] }; }

describe('Python checkpoint identity and actual context receipts', () => {
  const workspace = () => ({ id: uuid(30), checkpointId: uuid(31), ownerId: uuid(3), expectedRevision: 4, leaseEpoch: 2 });
  const withWorkspace = async () => { const body = { ...intent(), workspace: workspace() }; const original = await run(body); original.sandboxInspection.python.workspace = { ...body.workspace, profileDigest: 'd'.repeat(64), checkpointSHA256: 'e'.repeat(64) }; return { body, original }; };

  it('keeps optional legacy requests valid and freezes checkpoint/epoch independently of JSON object order', async () => {
    validatePythonIntent(intent()); const { body, original } = await withWorkspace();
    validatePythonIntent(body); readPythonRun(original, scope);
    const reversed = { ...body, workspace: Object.fromEntries(Object.entries(body.workspace).reverse()) } as PythonIntent;
    await expect(assertPythonRequest(original, reversed)).resolves.toBeUndefined();
    for (const patch of [{ checkpointId: uuid(99) }, { expectedRevision: 5 }, { leaseEpoch: 3 }, { ownerId: uuid(98) }]) await expect(assertPythonRequest(original, { ...body, workspace: { ...body.workspace, ...patch } })).rejects.toThrow();
  });
  it.each([{ ownerId: uuid(90) }, { leaseEpoch: 0 }, { expectedRevision: 0 }, { checkpointId: '../private' }, { id: '' }, { hostPath: '/host' }])('rejects invented or stale workspace fields before POST %#', async patch => {
    const journal = pythonJournal('checkpoint-owner', scope, storage()), request = vi.fn();
    await expect(submitPythonExecution({ ...intent(), workspace: { ...workspace(), ...patch } }, journal, transport(request))).rejects.toThrow();
    expect(request).not.toHaveBeenCalled();
  });
  it('reads the fixed manifest and verifies actual context hashes; withdrawal hides results', async () => {
    const f = await fixtures(), cpFiles = [{ slot: 'result-json', mediaType: 'application/json', size: 12, sha256: 'f'.repeat(64) }];
    f.original.sandboxInspection.python.workspace = { ...workspace(), profileDigest: 'd'.repeat(64), checkpointSHA256: 'e'.repeat(64) };
    f.report.contextInputs = cpFiles.map(file => ({ slot: file.slot, mediaType: file.mediaType, bytes: file.size, sha256: file.sha256 }));
    const resource = f.detail.resources.find(r => r.slot === 'report')!, blob = new Blob([JSON.stringify(f.report)], { type: 'application/json' });
    resource.size = blob.size; resource.sha256 = await pythonSHA256(new Uint8Array(await blob.arrayBuffer())); f.blobs.set(resource.url.slice('/api/v1'.length), blob);
    const request = vi.fn(async () => ({ checkpoint: { id: uuid(31), workspaceId: uuid(30), sha256: 'e'.repeat(64), profileDigest: 'd'.repeat(64), files: cpFiles } }));
    await expect(readPythonResults(f.original, f.detail, new Set(), transport(request,f.requestBlob))).resolves.toHaveProperty('report.contextInputs',f.report.contextInputs);
    expect(request).toHaveBeenCalledWith('GET',`/runtime/sandbox/workspaces/${uuid(30)}/checkpoints/${uuid(31)}`);
    cpFiles[0].sha256 = '0'.repeat(64);
    await expect(readPythonResults(f.original,f.detail,new Set(),transport(request,f.requestBlob))).rejects.toThrow('工作区输入不一致');
    const revoked = new Set<string>(); request.mockRejectedValueOnce(new OrafoApiError(403,{code:'SANDBOX_SOURCE_REVOKED',message:'revoked'}));
    await expect(readPythonResults(f.original,f.detail,revoked,transport(request,f.requestBlob))).rejects.toThrow(); expect(revoked.has(f.original.id)).toBe(true);
  });
});

describe('offline Python reviewed requests, original identities and safe results', () => {
  afterEach(() => vi.restoreAllMocks());

  it('shows the explicit code entry inside the existing scope and does not execute on render', () => {
    const request = vi.spyOn(api, 'request');
    const html = renderToStaticMarkup(createElement(PythonExecution, { namespace: 'workspace:user', scope, assets: [] }));
    expect(html).toContain('离线 Python'); expect(html).toContain('编写脚本'); expect(html).toContain('审阅自己的代码后执行');
    expect(html).toContain('已提交的脚本需在对应任务中单独停止'); expect(html).toContain('aria-expanded="false"'); expect(request).not.toHaveBeenCalled();
  });

  it.each([
    { code: '' }, { code: '\0' }, { code: '汉'.repeat(11000) }, { outputs: [] }, { outputs: [PYTHON_OUTPUTS[0], PYTHON_OUTPUTS[0]] },
    { outputs: [{ slot: 'result-text', mediaType: 'text/html' }] }, { outputs: [{ ...PYTHON_OUTPUTS[0], path: '/home/private' }] }, { assetIds: [] }, { assetIds: Array.from({ length: 17 }, (_, index) => uuid(index + 10)) }, { assetIds: [uuid(5), uuid(5)] },
    { command: 'sh -c bad' }, { network: true }, { profile: 'unrestricted' }, { branchId: '../other' },
  ])('rejects invalid or expanded execution input before dispatch %#', async patch => {
    const request = vi.fn(), journal = pythonJournal('workspace:user', scope, storage());
    await expect(submitPythonExecution({ ...intent(), ...patch } as PythonIntent, journal, transport(request))).rejects.toThrow();
    expect(request).not.toHaveBeenCalled(); expect(journal.read().pending).toBeUndefined();
  });

  it('counts UTF-8 bytes rather than characters and accepts the exact code boundary', () => {
    expect(pythonCodeBytes('汉')).toBe(3); expect(() => validatePythonIntent({ ...intent(), code: 'x'.repeat(32768) })).not.toThrow();
    expect(() => validatePythonIntent({ ...intent(), code: 'x'.repeat(32769) })).toThrow();
  });

  it('rejects request, recovery and controls from a different journal scope before network dispatch', async () => {
    const journal = pythonJournal('owner', scope, storage()), request = vi.fn(), foreign = { ...intent(), projectId: uuid(90) };
    await expect(submitPythonExecution(foreign, journal, transport(request))).rejects.toThrow('不属于当前项目');
    await expect(recoverPythonRequest(journal, { ...scope, branchId: uuid(90) }, transport(request))).rejects.toThrow('不属于当前项目');
    const original = await run(); await expect(submitPythonControl({ ...original, scope: { ...scope, branchId: uuid(90) } }, 'cancel', journal, transport(request))).rejects.toThrow('不属于当前项目');
    expect(request).not.toHaveBeenCalled(); expect(journal.read()).toEqual({ requests: [], controls: [] });
  });

  it('durably saves the same complete reviewed body before the only POST and preserves accepted code', async () => {
    const body = intent(), journal = pythonJournal('workspace:user', scope, storage()), original = await run(body);
    const request = vi.fn(async (method, path, sent) => { expect(journal.read().pending).toEqual(body); expect(sent).toEqual(body); expect(method).toBe('POST'); expect(path).toBe('/runtime/sandbox/python-executions'); return { run: original }; });
    expect(await submitPythonExecution(body, journal, transport(request))).toEqual(original);
    expect(request).toHaveBeenCalledTimes(1); expect(journal.read()).toEqual({ requests: [body], controls: [] });
    await expect(submitPythonExecution(body, journal, transport(request))).rejects.toThrow('没有重复提交'); expect(request).toHaveBeenCalledTimes(1);
  });

  it.each(['unavailable', 'throws', 'lost-write'])('refuses to dispatch without verified durable storage: %s', async mode => {
    const target = mode === 'unavailable' ? null : { getItem: () => null, setItem: () => { if (mode === 'throws') throw new Error('quota'); } };
    const request = vi.fn(); await expect(submitPythonExecution(intent(), pythonJournal('owner', scope, target), transport(request))).rejects.toThrow(); expect(request).not.toHaveBeenCalled();
  });

  it('serializes repeated local submissions and never sends the same identity twice', async () => {
    const body = intent(), journal = pythonJournal('owner', scope, storage()), original = await run(body), request = vi.fn().mockResolvedValue({ run: original });
    const results = await Promise.allSettled([submitPythonExecution(body, journal, transport(request)), submitPythonExecution(body, journal, transport(request))]);
    expect(results.map(result => result.status)).toEqual(['fulfilled', 'rejected']); expect(request).toHaveBeenCalledTimes(1);
  });

  it('keeps an uncertain submission across reload and reconciles only the original Run with GET', async () => {
    const target = storage(), first = pythonJournal('workspace:user', scope, target), body = intent(), original = await run(body);
    const request = vi.fn().mockRejectedValueOnce(new OrafoApiError(0, { code: 'network', message: 'lost' })).mockResolvedValueOnce(original);
    await expect(submitPythonExecution(body, first, transport(request))).rejects.toThrow();
    const reloaded = pythonJournal('workspace:user', scope, target); expect(reloaded.read().pending).toEqual(body);
    await expect(submitPythonExecution({ ...body, id: uuid(99) }, reloaded, transport(request))).rejects.toThrow();
    expect(await recoverPythonRequest(reloaded, scope, transport(request))).toEqual(original);
    expect(request.mock.calls.map(call => call.slice(0, 2))).toEqual([['POST', '/runtime/sandbox/python-executions'], ['GET', `/runtime/runs/${body.id}`]]);
    expect(reloaded.read().pending).toBeUndefined(); expect(reloaded.read().requests[0].code).toBe(body.code);
    expect(pythonJournal('different-user', scope, target).read().requests).toEqual([]);
    expect(pythonJournal('workspace:user', { ...scope, branchId: uuid(90) }, target).read().requests).toEqual([]);
  });

  it.each([
    { status: 403, code: 'permission_denied', pending: true },
    { status: 409, code: 'SANDBOX_REQUEST_CONFLICT', pending: true },
    { status: 404, code: 'not_found', pending: true },
    { status: 503, code: 'http_503', pending: true },
    { status: 503, code: 'SANDBOX_PYTHON_UNAVAILABLE', pending: false },
    { status: 400, code: 'SANDBOX_PYTHON_INPUT_INVALID', pending: false },
    { status: 401, code: 'unauthenticated', pending: false },
  ])('only clears a proven admission refusal and preserves generic post-commit failure $code', async ({ status, code, pending }) => {
    const body = intent(), journal = pythonJournal('owner', scope, storage()), request = vi.fn().mockRejectedValue(new OrafoApiError(status, { code, message: 'refused or uncertain' }));
    await expect(submitPythonExecution(body, journal, transport(request))).rejects.toThrow();
    expect(!!journal.read().pending).toBe(pending); expect(journal.read().requests).toEqual([body]); expect(request).toHaveBeenCalledTimes(1);
  });

  it('does not discard an unknown identity when GET is missing or a returned code/outputs/scope binding is different', async () => {
    const body = intent(), journal = pythonJournal('owner', scope, storage()), original = await run(body), request = vi.fn().mockRejectedValue(new Error('lost'));
    await expect(submitPythonExecution(body, journal, transport(request))).rejects.toThrow();
    for (const value of [null, { ...original, id: uuid(99) }, { ...original, scope: { ...scope, branchId: uuid(90) } }, { ...original, sandboxInspection: { ...original.sandboxInspection, python: { ...original.sandboxInspection.python, codeSHA256: 'e'.repeat(64) } } }, { ...original, sandboxInspection: { ...original.sandboxInspection, python: { ...original.sandboxInspection.python, outputs: [PYTHON_OUTPUTS[1]] } } }]) {
      const read = vi.fn().mockResolvedValue(value); await expect(recoverPythonRequest(journal, scope, transport(read))).rejects.toThrow(); expect(read).toHaveBeenCalledExactlyOnceWith('GET', `/runtime/runs/${body.id}`); expect(journal.read().pending).toEqual(body);
    }
  });

  it('separates Python from legacy technical inspection history and checks declared code independently', async () => {
    const body = intent(), original = await run(body);
    const legacy = { ...original, id: uuid(88), sandboxInspection: { ...original.sandboxInspection, purpose: 'technical-inspect' } };
    const request = vi.spyOn(api, 'request').mockResolvedValue({ runs: [original, legacy, { ...original, id: uuid(89), sandboxInspection: undefined }] });
    expect(await listPythonRuns(scope)).toEqual([original]); expect(request.mock.calls.every(call => call[0] === 'GET')).toBe(true);
    expect(() => readPythonRun(legacy, scope)).toThrow(); await expect(assertPythonRequest(original, { ...body, code: `${body.code}# changed` })).rejects.toThrow();
  });

  it('accepts database object key order for output fields while keeping declaration array order strict', async () => {
    const body = { ...intent(), outputs: PYTHON_OUTPUTS.map(output => ({ ...output })) }, original = await run(body);
    original.sandboxInspection.python.outputs = body.outputs.map(output => ({ mediaType: output.mediaType, slot: output.slot }));
    await expect(assertPythonRequest(original, body)).resolves.toBeUndefined();
    original.sandboxInspection.python.outputs.reverse();
    await expect(assertPythonRequest(original, body)).rejects.toThrow('不一致');
  });

  it('accepts resource object key order differences without accepting changed resource values or array order', async () => {
    const { original, detail } = await fixtures(), reordered = structuredClone(detail);
    reordered.inspection.resources = reordered.resources.map(resource => ({ url: resource.url, sha256: resource.sha256, size: resource.size, mediaType: resource.mediaType, slot: resource.slot }));
    expect(readPythonDetail(reordered, original)).toEqual(reordered);
    reordered.inspection.resources[0].sha256 = 'f'.repeat(64);
    expect(() => readPythonDetail(reordered, original)).toThrow('完整核验');
    const reversed = structuredClone(detail); reversed.inspection.resources = [...reversed.inspection.resources].reverse();
    expect(() => readPythonDetail(reversed, original)).toThrow('完整核验');
  });

  it('accepts saved complete request object key order differences during read-only identity recovery', async () => {
    const body = intent(), target = storage(), journal = pythonJournal('owner', scope, target);
    const pending = { outputs: body.outputs.map(output => ({ mediaType: output.mediaType, slot: output.slot })), code: body.code, assetIds: body.assetIds, branchId: body.branchId, projectId: body.projectId, sessionId: body.sessionId, id: body.id };
    target.setItem(journal.key, JSON.stringify({ requests: [body], controls: [], pending }));
    expect(journal.read().pending).toEqual(body);
    const original = await run(body); original.sandboxInspection.python.outputs = pending.outputs;
    const request = vi.fn().mockResolvedValue(original);
    expect(await recoverPythonRequest(journal, scope, transport(request))).toEqual(original);
    expect(request).toHaveBeenCalledExactlyOnceWith('GET', `/runtime/runs/${body.id}`);
  });

  it.each(['external', 'javascript', 'other-run', 'undeclared', 'html', 'duplicate', 'oversize', 'empty', 'wrong-operation', 'wrong-source', 'premature', 'different-nested'])('rejects unsafe or unbound result metadata: %s', async kind => {
    const { original, detail } = await fixtures(), invalid = structuredClone(detail);
    if (kind === 'external') invalid.resources[0].url = 'https://example.com/private';
    if (kind === 'javascript') invalid.resources[0].url = 'javascript:alert(1)';
    if (kind === 'other-run') invalid.resources[0].url = `/api/v1/runtime/runs/${uuid(99)}/sandbox/resources/result-json`;
    if (kind === 'undeclared') invalid.resources[0].slot = 'result-image';
    if (kind === 'html') invalid.resources[0].mediaType = 'text/html';
    if (kind === 'duplicate') invalid.resources.push(invalid.resources[0]);
    if (kind === 'oversize') invalid.resources[0].size = 1024 * 1024 + 1;
    if (kind === 'empty') invalid.resources[0].size = 0;
    if (kind === 'wrong-operation') invalid.inspection.operationId = uuid(99);
    if (kind === 'wrong-source') invalid.inspection.sources[0].sha256 = 'f'.repeat(64);
    if (kind === 'premature') invalid.inspection.state = 'running';
    if (kind === 'different-nested') invalid.inspection.resources = [];
    expect(() => readPythonDetail(invalid, original)).toThrow();
    const requestBlob = vi.fn(); await expect(readPythonResults(original, invalid, new Set(), transport(vi.fn(), requestBlob))).rejects.toThrow(); expect(requestBlob).not.toHaveBeenCalled();
  });

  it('accepts only a redacted same-identity state projection after source withdrawal and keeps it monotonic', async () => {
    const { original, detail } = await fixtures(), revoked = new Set<string>(), safe = redacted(detail);
    expect(await getPythonDetail(original, transport(vi.fn().mockResolvedValue(safe)))).toEqual(safe);
    expect(latchPythonDetail(original.id, safe, revoked)).toEqual(safe); expect(latchPythonDetail(original.id, detail, revoked)).toBeUndefined();
    expect(pythonResultsReadable(safe)).toBe(false); expect(latchPythonDetail(original.id, redacted(detail, 'cancelled'), revoked)?.inspection.state).toBe('cancelled');
    for (const invalid of [{ ...safe, resources: detail.resources }, { ...safe, inspection: { ...safe.inspection, sources: detail.inspection.sources } }, { ...safe, inspection: { ...safe.inspection, operationId: uuid(99) } }]) expect(() => readPythonDetail(invalid, original)).toThrow();
  });

  it.each([false, true])('commits withdrawal before another Run hangs, including stale ordinary refresh=%s', async stale => {
    const first = await fixtures(), second = await run({ ...intent(), id: uuid(99) }), revoked = new Set<string>();
    let release!: (value: PythonDetail) => void, started!: () => void, settled = false, visible = true, refreshVersion = 1, ordinaryCommitted = false;
    const version = refreshVersion;
    const waiting = new Promise<void>(resolve => { started = resolve; });
    const request = vi.fn().mockResolvedValueOnce(redacted(first.detail)).mockImplementationOnce(() => { started(); return new Promise<PythonDetail>(resolve => { release = resolve; }); });
    const onRevoked = vi.fn(() => { visible = false; }), onError = vi.fn();
    const batch = observePythonDetails([first.original, second], revoked, onRevoked, onError, transport(request)).then(() => { if (version === refreshVersion) ordinaryCommitted = true; settled = true; });
    if (stale) refreshVersion++;
    await waiting;
    try { expect(settled).toBe(false); expect(visible).toBe(false); expect(onRevoked).toHaveBeenCalledExactlyOnceWith(first.original.id, redacted(first.detail)); expect(revoked.has(first.original.id)).toBe(true); }
    finally { release({ ...redacted(first.detail), inspection: { ...redacted(first.detail).inspection, runId: second.id } }); await batch; }
    expect(onError).not.toHaveBeenCalled(); expect(ordinaryCommitted).toBe(!stale);
  });

  it('verifies actual report, JSON, text and PNG bytes before exposing results and renders program text without HTML execution', async () => {
    const body = { ...intent(), outputs: PYTHON_OUTPUTS.map(output => ({ ...output })) }, fixture = await fixtures(body);
    const result = await readPythonResults(fixture.original, fixture.detail, new Set(), transport(vi.fn(), fixture.requestBlob));
    expect(result.report).toEqual(fixture.report); expect(result.resources.find(item => item.resource.slot === 'result-image')?.dimensions).toEqual({ width: 1, height: 1 });
    expect(fixture.requestBlob.mock.calls.every(call => call[0] === 'GET' && call[1].startsWith(`/runtime/runs/${body.id}/sandbox/resources/`))).toBe(true);
    const html = renderToStaticMarkup(createElement(PythonExecutionResult, { result }));
    expect(html).toContain('&lt;script&gt;'); expect(html).toContain('&lt;img src=x onerror=alert(1)&gt;'); expect(html).not.toContain('<script>'); expect(html).not.toContain('<img src=x'); expect(html).toContain('日志已截断'); expect(html).toContain('未创建作品或自动采用');
  });

  it.each(['hash', 'mime', 'size', 'report-source', 'report-code', 'report-output', 'report-order', 'report-exit', 'report-log', 'bad-png'])('rejects altered result bytes or inconsistent report claims: %s', async kind => {
    const body = { ...intent(), outputs: PYTHON_OUTPUTS.map(output => ({ ...output })) }, fixture = await fixtures(body);
    let { detail, report } = fixture;
    if (kind.startsWith('report-')) {
      report = structuredClone(report);
      if (kind === 'report-source') report.inputs[0].sha256 = 'f'.repeat(64);
      if (kind === 'report-code') report.codeSHA256 = 'f'.repeat(64);
      if (kind === 'report-output') report.outputs[0].sha256 = 'f'.repeat(64);
      if (kind === 'report-order') report.outputs.reverse();
      if (kind === 'report-exit') report.exitCode = 2;
      if (kind === 'report-log') report.stdout = 'x'.repeat(16385);
      const blob = new Blob([JSON.stringify(report)], { type: 'application/json' }), item = detail.resources.find(resource => resource.slot === 'report')!;
      item.size = blob.size; item.sha256 = await pythonSHA256(new Uint8Array(await blob.arrayBuffer())); fixture.blobs.set(item.url.slice('/api/v1'.length), blob);
    }
    const requestBlob = vi.fn(async (_method: string, path: string) => {
      const blob = fixture.blobs.get(path)!;
      if (kind === 'hash') return new Blob(['x'.repeat(blob.size)], { type: blob.type });
      if (kind === 'mime') return new Blob([await blob.arrayBuffer()], { type: 'text/html' });
      if (kind === 'size') return new Blob(['x'], { type: blob.type });
      if (kind === 'bad-png' && path.endsWith('result-image')) {
        const invalid = new Blob(['<svg>unsafe</svg>'], { type: 'image/png' }), item = detail.resources.find(resource => resource.slot === 'result-image')!;
        item.size = invalid.size; item.sha256 = await pythonSHA256(new Uint8Array(await invalid.arrayBuffer())); return invalid;
      }
      return blob;
    });
    await expect(readPythonResults(fixture.original, detail, new Set(), transport(vi.fn(), requestBlob))).rejects.toThrow();
  });

  it('accepts raw-log UTF-8 replacement expansion while retaining the original 16 KiB character bound', async () => {
    const fixture = await fixtures(); fixture.report.stdout = '\ufffd'.repeat(16384);
    const blob = new Blob([JSON.stringify(fixture.report)], { type: 'application/json' }), resource = fixture.detail.resources.find(item => item.slot === 'report')!;
    resource.size = blob.size; resource.sha256 = await pythonSHA256(new Uint8Array(await blob.arrayBuffer())); fixture.blobs.set(resource.url.slice('/api/v1'.length), blob);
    expect((await readPythonResults(fixture.original, fixture.detail, new Set(), transport(vi.fn(), fixture.requestBlob))).report.stdout).toHaveLength(16384);
  });

  it('matches the exact 4 Mi-pixel header limit after the backend has decoded the PNG', () => {
    const header = Uint8Array.from(Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScLbtAAAAABJRU5ErkJggg==', 'base64'));
    const view = new DataView(header.buffer); view.setUint32(16, 2048); view.setUint32(20, 2048);
    expect(readPythonPNGDimensions(header)).toEqual({ width: 2048, height: 2048 });
    view.setUint32(16, 2049); expect(() => readPythonPNGDimensions(header)).toThrow('像素');
    view.setUint32(16, 0); expect(() => readPythonPNGDimensions(header)).toThrow('像素');
  });

  it.each(['nul', 'utf8'])('rejects unsupported text bytes before exposing a preview: %s', async kind => {
    const fixture = await fixtures({ ...intent(), outputs: [{ ...PYTHON_OUTPUTS[1] }] });
    const blob = new Blob([kind === 'nul' ? 'a\0b' : new Uint8Array([255, 254])], { type: 'text/plain' }), resource = fixture.detail.resources.find(item => item.slot === 'result-text')!;
    resource.size = blob.size; resource.sha256 = await pythonSHA256(new Uint8Array(await blob.arrayBuffer())); fixture.blobs.set(resource.url.slice('/api/v1'.length), blob);
    await expect(readPythonResults(fixture.original, fixture.detail, new Set(), transport(vi.fn(), fixture.requestBlob))).rejects.toThrow(kind === 'nul' ? '空字节' : 'UTF-8');
  });

  it('does not publish a late valid attachment response once a concurrent read has confirmed withdrawal', async () => {
    const fixture = await fixtures(), revoked = new Set<string>(); let release!: (blob: Blob) => void;
    const requestBlob = vi.fn().mockImplementationOnce(() => new Promise<Blob>(resolve => { release = resolve; }));
    const reading = readPythonResults(fixture.original, fixture.detail, revoked, transport(vi.fn(), requestBlob));
    latchPythonDetail(fixture.original.id, redacted(fixture.detail), revoked);
    release(fixture.blobs.get(fixture.detail.resources[0].url.slice('/api/v1'.length))!);
    await expect(reading).rejects.toThrow('来源或读取权限已变化'); expect(requestBlob).toHaveBeenCalledTimes(1);
  });

  it.each([401, 403])('masks cached payloads after a final authorization denial and ignores later ordinary details: %s', async status => {
    const fixture = await fixtures(), revoked = new Set<string>(), denied = new OrafoApiError(status, { code: 'permission_denied', message: 'denied' }), onError = vi.fn();
    const updates = await observePythonDetails([fixture.original], revoked, vi.fn(), onError, transport(vi.fn().mockRejectedValue(denied)));
    expect(updates).toEqual({}); expect(onError).toHaveBeenCalledExactlyOnceWith(denied, fixture.original.id); expect(revoked.has(fixture.original.id)).toBe(true);
    expect(latchPythonDetail(fixture.original.id, fixture.detail, revoked)).toBeUndefined();
    const another = new Set<string>(), requestBlob = vi.fn().mockRejectedValue(denied);
    await expect(readPythonResults(fixture.original, fixture.detail, another, transport(vi.fn(), requestBlob))).rejects.toBe(denied);
    expect(another.has(fixture.original.id)).toBe(true);
  });

  it.each(['pause', 'resume', 'cancel'] as const)('persists original %s input identity before POST and only reads an uncertain receipt', async kind => {
    const original = await run(intent(), kind === 'resume' ? 'interrupted' : 'running'), journal = pythonJournal('owner', scope, storage());
    const request = vi.fn(async (method, path, body) => {
      if (method === 'POST') { const control = journal.read().controls[0]; expect(body).toEqual({ messageId: control.messageId, kind, expectedPlanRevision: 1 }); expect(path).toBe(`/runtime/runs/${original.id}/inputs`); throw new OrafoApiError(0, { code: 'network', message: 'lost' }); }
      const control = journal.read().controls[0]; return { inputs: [{ runId: original.id, messageId: control.messageId, kind, receipt: 'applied' }] };
    });
    await expect(submitPythonControl(original, kind, journal, transport(request))).rejects.toThrow(); const control = journal.read().controls[0];
    await expect(submitPythonControl(original, kind, journal, transport(request))).rejects.toThrow('没有重复发送');
    expect(await readPythonControl(control, transport(request))).toBe('applied'); expect(request.mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
  });

  it('does not call an interrupted/cancelled Runtime a stopped environment until its separate projection settles', async () => {
    const fixture = await fixtures(), original = { ...fixture.original, state: 'cancelled' };
    for (const state of ['running', 'stopping', 'unknown']) { const detail = { ...fixture.detail, inspection: { ...fixture.detail.inspection, state } }; expect(pythonEnvironmentPending(original, detail)).toBe(true); expect(pythonStatus(original, detail)).toContain('正在核对原环境'); }
    expect(pythonEnvironmentPending(original, redacted(fixture.detail, 'cancelled'))).toBe(false);
    expect(pythonStatus(original, fixture.detail)).toBe('脚本结果已保存');
  });
});

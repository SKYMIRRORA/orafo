import { afterEach, describe, expect, it, vi } from 'vitest';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { SandboxInspection } from '@/components/assistant/sandbox-inspection';
import { api, OrafoApiError, type Http } from './http';
import { cancelInspection, getInspectionDetail, getInspectionReport, getInspectionRun, inspectionActive, inspectionAssets, inspectionEventLabel, inspectionJournal, inspectionNeedsEnvironmentCheck, inspectionResultAvailable, inspectionResultsReadable, inspectionStatus, latchInspectionDetail, listInspections, mergeInspectionDetails, observeInspectionDetails, readInspectionControl, readInspectionRun, resumeInspection, submitInspection, type InspectionDetail, type InspectionIntent, type InspectionRun } from './sandbox-inspection';
import type { Snapshot } from './types';

const uuid = (value: number) => `a0000000-0000-4000-8000-${String(value).padStart(12, '0')}`;
const scope = { projectId: uuid(1), branchId: uuid(2) };
const intent: InspectionIntent = { ...scope, id: uuid(3), sessionId: uuid(4), assetIds: [uuid(5)], purpose: 'technical-inspect' };
const run = (patch: Partial<InspectionRun> = {}): InspectionRun => ({ id: intent.id, state: 'running', planRevision: 1, modality: 'text', goal: '素材检查', scope, sandboxInspection: { schemaVersion: 1, purpose: 'technical-inspect', operationId: uuid(6), assetIds: [...intent.assetIds], sources: [{ assetId: uuid(5), name: '画面.png', mediaType: 'image/png', sha256: 'a'.repeat(64), size: 12, generation: 1, useRevision: 1 }] }, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z', ...patch });
const detail = (): InspectionDetail => ({ inspection: { runId: intent.id, operationId: uuid(6), state: 'succeeded', purpose: 'technical-inspect', sources: run().sandboxInspection.sources, resources: [] }, resources: [{ slot: 'report', mediaType: 'application/json', size: 12, sha256: 'b'.repeat(64), url: `/api/v1/runtime/runs/${intent.id}/sandbox/resources/report` }, { slot: 'contact-sheet', mediaType: 'image/png', size: 24, sha256: 'c'.repeat(64), url: `/api/v1/runtime/runs/${intent.id}/sandbox/resources/contact-sheet` }] });
const transport = (request: ReturnType<typeof vi.fn>) => ({ request }) as Pick<Http, 'request'>;
const storage = () => { const values = new Map<string, string>(); return { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); }, removeItem: (key: string) => { values.delete(key); } }; };

describe('sandbox inspection client and durable request pointers', () => {
  afterEach(() => vi.restoreAllMocks());

  it('offers a first GET for a restored successful Run before details are cached and never revives a withdrawn result', () => {
    expect(inspectionResultAvailable(run({ state: 'succeeded' }))).toBe(true);
    expect(inspectionResultAvailable(run({ state: 'running' }))).toBe(false);
    expect(inspectionResultAvailable(run({ state: 'succeeded' }), detail(), true)).toBe(false);
    expect(inspectionResultAvailable(run({ state: 'succeeded' }), { ...detail(), inspection: { ...detail().inspection, errorCode: 'SANDBOX_SOURCE_REVOKED', sources: [], resources: [] }, resources: [] })).toBe(false);
    expect(inspectionResultAvailable(run({ state: 'cancelled' }), detail())).toBe(true);
  });

  it('keeps independent inspection stop guidance visible with the asset picker closed without dispatching a request', () => {
    const request = vi.spyOn(api, 'request');
    const html = renderToStaticMarkup(createElement(SandboxInspection, { namespace: 'workspace:user', scope, open: false, onToggle: () => undefined }));
    expect(html).toContain('已提交的检查需在对应任务中单独停止。');
    expect(html).toContain('有限技术测量与视频首帧，不能代表全片理解');
    expect(html).toContain('离线 Python');
    expect(html).toContain('aria-expanded="false"');
    expect(request).not.toHaveBeenCalled();
  });

  it('does not let a delayed pre-revocation refresh restore details or attachments after a revoked read', async () => {
    const original = run(), revoked = detail(), revokedRuns = new Set<string>();
    revoked.inspection.errorCode = 'SANDBOX_SOURCE_REVOKED'; revoked.inspection.sources = []; revoked.inspection.resources = []; revoked.resources = [];
    let projected: Record<string, InspectionDetail> = {};
    const apply = (id: string, observed: InspectionDetail) => { projected = mergeInspectionDetails(projected, { [id]: observed }, revokedRuns); };
    let release!: (value: InspectionDetail) => void;
    const delayedTransport = vi.fn(() => new Promise<InspectionDetail>(resolve => { release = resolve; }));
    const delayedRefresh = getInspectionDetail(original, transport(delayedTransport)).then(observed => apply(original.id, observed));
    const queuedBeforeWithdrawal = latchInspectionDetail(original.id, detail(), revokedRuns)!;
    apply(original.id, await getInspectionDetail(original, transport(vi.fn().mockResolvedValue(revoked))));
    expect(revokedRuns.has(original.id)).toBe(true);
    expect(inspectionResultsReadable(projected[original.id])).toBe(false);
    apply(original.id, queuedBeforeWithdrawal);
    expect(projected[original.id]).toEqual(revoked);
    release(detail()); await delayedRefresh;
    expect(projected[original.id]).toEqual(revoked);
    expect(projected[original.id].resources).toEqual([]);
    expect(inspectionResultsReadable(projected[original.id])).toBe(false);
    const another = { ...detail(), inspection: { ...detail().inspection, runId: uuid(99) } };
    apply(uuid(99), another);
    expect(projected[uuid(99)]).toEqual(another);
    const stopped = { ...revoked, inspection: { ...revoked.inspection, state: 'cancelled' } };
    apply(original.id, stopped);
    expect(projected[original.id].inspection.state).toBe('cancelled');
  });

  it.each([false, true])('hides verified revocation before the next Run response, even with stale refresh=%s', async staleRefresh => {
    const first = run(), second = run({ id: uuid(99) }), revoked = detail(), revokedRuns = new Set<string>();
    revoked.inspection.errorCode = 'SANDBOX_SOURCE_REVOKED'; revoked.inspection.sources = []; revoked.inspection.resources = []; revoked.resources = [];
    const secondDetail = { ...detail(), inspection: { ...detail().inspection, runId: second.id }, resources: detail().resources.map(resource => ({ ...resource, url: `/api/v1/runtime/runs/${second.id}/sandbox/resources/${resource.slot}` })) };
    let projected: Record<string, InspectionDetail> = { [first.id]: detail() }, refreshVersion = 1, settled = false;
    const version = refreshVersion, cachedReports = new Set([first.id]);
    let releaseSecond!: (detail: InspectionDetail) => void, secondStarted!: () => void;
    const waitingForSecond = new Promise<void>(resolve => { secondStarted = resolve; });
    const request = vi.fn().mockResolvedValueOnce(revoked).mockImplementationOnce(() => { secondStarted(); return new Promise<InspectionDetail>(resolve => { releaseSecond = resolve; }); });
    const onError = vi.fn(), onRevoked = vi.fn((id: string, observed: InspectionDetail) => { projected = mergeInspectionDetails(projected, { [id]: observed }, revokedRuns); cachedReports.delete(id); });
    const batch = observeInspectionDetails([first, second], revokedRuns, onRevoked, onError, transport(request)).then(updates => {
      if (version === refreshVersion) {
        projected = mergeInspectionDetails(projected, updates, revokedRuns);
        for (const [id, observed] of Object.entries(updates)) if (!inspectionResultsReadable(observed)) cachedReports.delete(id);
      }
      settled = true;
    });
    if (staleRefresh) refreshVersion++;
    await waitingForSecond;
    try {
      expect(settled).toBe(false);
      expect(onRevoked).toHaveBeenCalledExactlyOnceWith(first.id, revoked);
      expect(projected[first.id]).toEqual(revoked);
      expect(inspectionResultsReadable(projected[first.id])).toBe(false);
      expect(cachedReports.has(first.id)).toBe(false);
    } finally { releaseSecond(secondDetail); await batch; }
    expect(onError).not.toHaveBeenCalled();
    expect(projected[second.id]).toEqual(staleRefresh ? undefined : secondDetail);
  });

  it('requires a matching ready structured report receipt before describing a report as read', () => {
    const receipt = (name: string, content: unknown) => ({ eventType: 'attempt.succeeded', payload: { result: { toolCalls: [{ id: 'original-call', type: 'function', function: { name, arguments: '{}' } }], toolMessages: [{ role: 'tool', tool_call_id: 'original-call', content: JSON.stringify(content) }] } } });
    expect(inspectionEventLabel(receipt('sandbox_inspect', { runId: intent.id, state: 'queued' }))).toBe('素材检查请求已返回回执');
    const report = { schemaVersion: 1, profile: 'media-inspect-v1', files: [{ assetId: uuid(5), sha256: 'a'.repeat(64), mediaType: 'image/png', bytes: 12, durationMs: 0, width: 320, height: 180, videoStreams: 1, audioStreams: 0 }], contactSheet: { width: 240, height: 136, columns: 1, rows: 1, frames: 1 } };
    const ready = { ready: true, runId: intent.id, operationId: uuid(6), state: 'succeeded', inspectionState: 'succeeded', report, resource: detail().resources[0] };
    expect(inspectionEventLabel(receipt('sandbox_report_read', ready))).toBe('原检查技术报告已读取');
    for (const result of [{ ready: false, state: 'running' }, { ...ready, report: {} }, { ...ready, resource: { ...ready.resource, sha256: '' } }, { ...ready, report: { ...report, files: [] } }, { outcome: 'denied', reason: 'SANDBOX_SOURCE_REVOKED' }, { outcome: 'denied', reason: 'SANDBOX_OUTPUT_INVALID' }]) {
      expect(inspectionEventLabel(receipt('sandbox_report_read', result))).toBe('原检查报告回执待核对');
    }
    const mismatched = receipt('sandbox_report_read', ready); mismatched.payload.result.toolMessages[0].tool_call_id = 'other-call';
    expect(inspectionEventLabel(mismatched)).toBe('原检查报告回执待核对');
  });
  it('keeps mixed tool receipts neutral and does not infer tools from model text or malformed events', () => {
    const tool = (name: string) => ({ id: name, type: 'function', function: { name, arguments: '{}' } });
    expect(inspectionEventLabel({ eventType: 'attempt.succeeded', payload: { result: { toolCalls: [tool('current_runs_read'), tool('sandbox_report_read')] } } })).toBe('本步工具已返回回执');
    for (const event of [{ eventType: 'attempt.failed', payload: { result: { toolCalls: [tool('sandbox_report_read')] } } }, { eventType: 'attempt.succeeded', payload: { result: { text: 'sandbox_report_read', toolCalls: [tool('image_propose')] } } }, { eventType: 'attempt.succeeded', payload: { result: { toolCalls: [null, {}] } } }, { eventType: 'attempt.succeeded', payload: null }]) expect(inspectionEventLabel(event)).toBeUndefined();
  });

  it('submits the frozen id once and uses keepalive without creating a Take', async () => {
    const request = vi.fn().mockResolvedValue({ run: run(), inspection: {} });
    await expect(submitInspection(intent, transport(request))).resolves.toEqual(run());
    expect(request.mock.calls).toEqual([['POST', '/runtime/sandbox/inspections', intent, undefined, { keepalive: true }]]);
  });
  it('never replays an ambiguous POST and reconciles only the original Run', async () => {
    const request = vi.fn().mockRejectedValueOnce(new OrafoApiError(0, { code: 'network', message: 'lost' })).mockResolvedValueOnce(run());
    await expect(submitInspection(intent, transport(request))).rejects.toMatchObject({ status: 0 });
    await expect(getInspectionRun(intent.id, scope, transport(request))).resolves.toMatchObject({ id: intent.id });
    expect(request.mock.calls.map(call => call.slice(0, 2))).toEqual([['POST', '/runtime/sandbox/inspections'], ['GET', `/runtime/runs/${intent.id}`]]);
  });
  it('rejects empty, duplicate, excessive and foreign requests before submitting', async () => {
    const request = vi.fn();
    for (const assetIds of [[], [uuid(5), uuid(5)], Array.from({ length: 17 }, (_, i) => uuid(50 + i))]) await expect(submitInspection({ ...intent, assetIds }, transport(request))).rejects.toThrow('没有提交');
    await expect(submitInspection({ ...intent, branchId: 'not-a-branch' }, transport(request))).rejects.toThrow('没有提交');
    expect(request).not.toHaveBeenCalled();
  });
  it('rejects a receipt attached to another scope, Run or selected asset', async () => {
    expect(() => readInspectionRun(run({ scope: { ...scope, branchId: uuid(99) } }), scope)).toThrow('范围');
    const request = vi.fn().mockResolvedValueOnce({ run: run({ id: uuid(99) }) }).mockResolvedValueOnce({ run: run({ sandboxInspection: { ...run().sandboxInspection, assetIds: [uuid(99)] } }) });
    await expect(submitInspection(intent, transport(request))).rejects.toThrow('范围');
    await expect(submitInspection(intent, transport(request))).rejects.toThrow('素材范围');
  });
  it('recovers sandbox history from the existing project Run list using GET only', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({ runs: [run({ state: 'succeeded' }), { ...run(), id: uuid(90), sandboxInspection: undefined }, { ...run(), id: uuid(91), sandboxInspection: { ...run().sandboxInspection, purpose: 'python-offline' } } ] });
    await expect(listInspections(scope)).resolves.toEqual([run({ state: 'succeeded' })]);
    expect(request).toHaveBeenCalledWith('GET', `/runtime/runs?projectId=${scope.projectId}&branchId=${scope.branchId}`);
  });
  it('accepts only original, authenticated PNG/JSON resource routes', async () => {
    const request = vi.fn().mockResolvedValue(detail());
    await expect(getInspectionDetail(run(), transport(request))).resolves.toEqual(detail());
    for (const url of ['https://example.com/private.png', 'javascript:alert(1)', `/api/v1/runtime/runs/${uuid(99)}/sandbox/resources/report`]) {
      const changed = detail(); changed.resources[0].url = url; request.mockResolvedValueOnce(changed);
      await expect(getInspectionDetail(run(), transport(request))).rejects.toThrow('附件');
    }
  });
  it('rejects swapped identities, HTML, duplicate slots and missing integrity metadata', async () => {
    const request = vi.fn();
    const changes = [detail(), detail(), detail(), detail()];
    changes[0].inspection.operationId = uuid(99);
    changes[1].resources[0].mediaType = 'text/html';
    changes[2].resources.push(changes[2].resources[0]);
    changes[3].resources[0].sha256 = '';
    for (const changed of changes) { request.mockResolvedValueOnce(changed); await expect(getInspectionDetail(run(), transport(request))).rejects.toThrow(); }
  });
  it('persists only original request and control pointers within account and project boundaries', () => {
    const disk = storage();
    const first = inspectionJournal('user-one:workspace', scope, disk);
    first.write({ submission: intent, controls: [{ ...scope, runId: intent.id, messageId: uuid(7), kind: 'cancel' }] });
    expect(inspectionJournal('user-one:workspace', scope, disk).read()).toEqual(first.read());
    expect(inspectionJournal('user-two:workspace', scope, disk).read()).toEqual({ controls: [] });
    expect(inspectionJournal('user-one:workspace', { ...scope, branchId: uuid(99) }, disk).read()).toEqual({ controls: [] });
    expect(JSON.stringify(first.read())).not.toMatch(/sha256|result|goal|name|url/);
  });
  it('reads technical observations only when the report still binds the original media bytes', async () => {
    const report = { schemaVersion: 1, profile: 'media-inspect-v1', files: [{ assetId: uuid(5), sha256: 'a'.repeat(64), mediaType: 'image/png', bytes: 12, durationMs: 0, width: 320, height: 180, videoStreams: 1, audioStreams: 0 }], contactSheet: { width: 240, height: 136, columns: 1, rows: 1, frames: 1 } };
    const request = vi.fn().mockResolvedValueOnce(report).mockResolvedValueOnce({ ...report, files: [{ ...report.files[0], assetId: uuid(99) }] }).mockResolvedValueOnce({ ...report, files: [{ ...report.files[0], sha256: 'b'.repeat(64) }] });
    await expect(getInspectionReport(run(), transport(request))).resolves.toEqual(report);
    await expect(getInspectionReport(run(), transport(request))).rejects.toThrow('原素材');
    await expect(getInspectionReport(run(), transport(request))).rejects.toThrow('原素材');
    expect(request.mock.calls.every(call => call[0] === 'GET' && call[1] === `/runtime/runs/${intent.id}/sandbox/resources/report`)).toBe(true);
  });
  it('keeps the original pointer in memory when optional browser storage is unavailable', () => {
    const journal = inspectionJournal('user', scope, { getItem: () => { throw new Error('disabled'); }, setItem: () => { throw new Error('disabled'); }, removeItem: () => undefined });
    journal.write({ submission: intent, controls: [] });
    expect(journal.read().submission?.id).toBe(intent.id);
  });
  it('sends cancel once with its preserved message id, then reads its exact receipt', async () => {
    const control = { ...scope, runId: intent.id, messageId: uuid(7), kind: 'cancel' as const };
    const request = vi.fn().mockRejectedValueOnce(new OrafoApiError(0, { code: 'network', message: 'lost' })).mockResolvedValueOnce({ inputs: [{ runId: intent.id, messageId: uuid(99), kind: 'cancel', receipt: 'applied' }, { ...control, receipt: 'received' }] });
    await expect(cancelInspection(run(), control, transport(request))).rejects.toThrow('lost');
    await expect(readInspectionControl(control, transport(request))).resolves.toBe('received');
    expect(request.mock.calls.map(call => call.slice(0, 2))).toEqual([['POST', `/runtime/runs/${intent.id}/inputs`], ['GET', `/runtime/runs/${intent.id}/inputs`]]);
    expect(request.mock.calls[0][2]).toEqual({ messageId: uuid(7), kind: 'cancel', expectedPlanRevision: 1 });
    expect(inspectionStatus(run(), true)).toBe('正在停止检查');
    expect(inspectionActive(run({ state: 'cancelled' }))).toBe(false);
  });
  it('offers only runner-supported media from the exact saved project branch', () => {
    const snapshot = { project: { id: scope.projectId, branchId: scope.branchId }, assets: [
      { id: uuid(10), mimeType: 'image/png' }, { id: uuid(11), mimeType: 'audio/wav' }, { id: uuid(12), mimeType: 'video/mp4' },
      { id: uuid(13), mimeType: 'image/svg+xml' }, { id: uuid(14), mimeType: 'image/gif' }, { id: uuid(15), mimeType: 'audio/mp4' }, { id: uuid(16), mimeType: 'text/plain' }, { id: uuid(10), mimeType: 'image/png' },
    ] } as Snapshot;
    expect(inspectionAssets(snapshot, scope).map(asset => asset.id)).toEqual([uuid(10), uuid(11), uuid(12)]);
    expect(() => inspectionAssets(snapshot, { ...scope, projectId: uuid(99) })).toThrow('项目或方案');
  });
  it('keeps reconciling a cancelled Runtime until the original environment proves termination', async () => {
    const original = run({ state: 'cancelled' });
    expect(inspectionActive(original)).toBe(false);
    expect(inspectionNeedsEnvironmentCheck(original)).toBe(true);
    expect(inspectionStatus(original)).toBe('已停止新检查，正在核对执行环境');
    const request = vi.fn();
    for (const state of ['running', 'cancelling', 'stopping', 'unknown']) {
      const observation = detail(); observation.inspection.state = state; observation.resources = [];
      request.mockResolvedValueOnce(observation);
      const result = await getInspectionDetail(original, transport(request));
      expect(inspectionNeedsEnvironmentCheck(original, result)).toBe(true);
      expect(inspectionStatus(original, false, result)).toBe('已停止新检查，正在核对执行环境');
    }
    const proof = detail(); proof.inspection.state = 'cancelled'; proof.resources = [];
    request.mockResolvedValueOnce(proof);
    const confirmed = await getInspectionDetail(original, transport(request));
    expect(inspectionNeedsEnvironmentCheck(original, confirmed)).toBe(false);
    expect(inspectionStatus(original, false, confirmed)).toBe('检查已停止');
    const published = detail();
    expect(inspectionNeedsEnvironmentCheck(original, published)).toBe(false);
    expect(inspectionStatus(original, false, published)).toBe('检查结果已保存');
    expect(inspectionResultsReadable(published)).toBe(true);
    for (const state of ['failed', 'quarantined'] as const) {
      const settled = detail(); settled.inspection.state = state; settled.resources = []; settled.inspection.resources = [];
      expect(inspectionNeedsEnvironmentCheck(original, settled)).toBe(false);
      expect(inspectionStatus(original, false, settled)).toBe(state === 'failed' ? '检查未完成' : '检查输出没有通过核验');
      expect(inspectionResultsReadable(settled)).toBe(false);
    }
    expect(request.mock.calls).toEqual(Array.from({ length: 5 }, () => ['GET', `/runtime/runs/${intent.id}/sandbox`]));
  });
  it('does not treat an interrupted Runtime as proof that its execution has stopped', () => {
    const interrupted = run({ state: 'interrupted' });
    const observation = detail(); observation.inspection.state = 'unknown';
    expect(inspectionNeedsEnvironmentCheck(interrupted, observation)).toBe(true);
    expect(inspectionStatus(interrupted, false, observation)).toBe('检查已中断，正在核对执行环境');
    observation.inspection.state = 'failed';
    expect(inspectionNeedsEnvironmentCheck(interrupted, observation)).toBe(false);
  });
  it('resumes the original Run with a durable message id and never recreates or replays a lost resume', async () => {
    const disk = storage(), journal = inspectionJournal('account', scope, disk);
    const control = { ...scope, runId: intent.id, messageId: uuid(8), kind: 'resume' as const };
    journal.write({ controls: [control] });
    const request = vi.fn().mockRejectedValueOnce(new OrafoApiError(0, { code: 'network', message: 'resume response lost' })).mockResolvedValueOnce({ inputs: [{ ...control, receipt: 'applied' }] }).mockResolvedValueOnce(run({ state: 'running' }));
    await expect(resumeInspection(run({ state: 'interrupted' }), control, transport(request))).rejects.toThrow('lost');
    const restored = inspectionJournal('account', scope, disk).read().controls[0];
    expect(restored).toEqual(control);
    await expect(readInspectionControl(restored, transport(request))).resolves.toBe('applied');
    await expect(getInspectionRun(intent.id, scope, transport(request))).resolves.toMatchObject({ id: intent.id, state: 'running' });
    expect(request.mock.calls).toEqual([
      ['POST', `/runtime/runs/${intent.id}/inputs`, { messageId: uuid(8), kind: 'resume', expectedPlanRevision: 1 }, undefined, { keepalive: true }],
      ['GET', `/runtime/runs/${intent.id}/inputs`], ['GET', `/runtime/runs/${intent.id}`],
    ]);
  });
  it('accepts only an explicitly source-revoked empty projection while retaining original stop identity', async () => {
    const original = run({ state: 'cancelled' }), request = vi.fn();
    for (const state of ['stopping', 'cancelled']) {
      const projection = detail(); projection.inspection.state = state; projection.inspection.errorCode = 'SANDBOX_SOURCE_REVOKED'; projection.inspection.sources = []; projection.inspection.resources = []; projection.resources = [];
      request.mockResolvedValueOnce(projection);
      const observed = await getInspectionDetail(original, transport(request));
      expect(inspectionResultsReadable(observed)).toBe(false);
      expect(inspectionNeedsEnvironmentCheck(original, observed)).toBe(state === 'stopping');
      expect(inspectionStatus(original, false, observed)).toBe(state === 'stopping' ? '已停止新检查，正在核对执行环境' : '检查已停止');
    }
    expect(request.mock.calls).toEqual(Array.from({ length: 2 }, () => ['GET', `/runtime/runs/${intent.id}/sandbox`]));
  });
  it('never uses source revocation to admit stale payload, another identity or a generic missing-source response', async () => {
    const redacted = detail(); redacted.inspection.errorCode = 'SANDBOX_SOURCE_REVOKED'; redacted.inspection.sources = []; redacted.inspection.resources = []; redacted.resources = [];
    const malformed = [
      { ...redacted, resources: detail().resources },
      { ...redacted, inspection: { ...redacted.inspection, resources: detail().resources } },
      { ...redacted, inspection: { ...redacted.inspection, sources: run().sandboxInspection.sources } },
      { ...redacted, inspection: { ...redacted.inspection, operationId: uuid(99) } },
      { ...redacted, inspection: { ...redacted.inspection, runId: uuid(99) } },
      { ...redacted, inspection: { ...redacted.inspection, errorCode: 'OTHER_ERROR' } },
    ];
    const request = vi.fn();
    for (const value of malformed) { request.mockResolvedValueOnce(value); await expect(getInspectionDetail(run(), transport(request))).rejects.toThrow(); }
    expect(inspectionResultsReadable(detail())).toBe(true);
    expect(inspectionResultsReadable(redacted)).toBe(false);
  });
});

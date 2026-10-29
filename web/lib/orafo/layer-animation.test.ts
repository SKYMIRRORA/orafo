import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api, OrafoApiError } from './http';
import { activateSessionScope, clearSessionScope } from './session-scope';
import { buildAnimationRequest, executeLayerAnimation, parseAnimationIntent, prepareLayerAnimation, readLayerAnimation, retainAnimationReceipt, sampleAnimationFrame, type AnimationDesign, type AnimationIntent, type LayerAnimationRun } from './layer-animation';

const project = '11111111-1111-4111-8111-111111111111', branch = '22222222-2222-4222-8222-222222222222', entity = '33333333-3333-4333-8333-333333333333';
const workspace = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', actor = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb', identity = `${workspace}:${actor}`;
const design: AnimationDesign = { entityId: entity, title: '原画板', revision: 3, digest: 'a'.repeat(64), available: true, reason: '', document: { width: 1080, height: 1080, background: '#000000', elements: [{ id: 'title', type: 'text', x: 0, y: 20, width: 100, height: 30, opacity: 1, rotation: 0, text: '标题' }, { id: 'brand', type: 'image', x: 0, y: 0, width: 50, height: 50, opacity: 1, rotation: 0, brandRef: {} }] } };
const tracks = [{ layerId: 'title', keyframes: [{ tick: 0, x: 0, y: 20, opacity: 1, rotation: 0 }, { tick: 1000, x: 100, y: 120, opacity: 0, rotation: 90 }] }];
const session = { csrfToken: 'fixture', role: 'owner', user: { id: actor, name: 'fixture', role: 'owner' }, workspace: { id: workspace, name: 'fixture', role: 'owner' } };
const original = (): AnimationIntent => ({ version: 1, identity, projectId: project, stage: 'preparing', request: buildAnimationRequest(design, branch, 1000, 12, tracks) });
const run = (intent: AnimationIntent, state = 'prepared'): LayerAnimationRun => ({ id: intent.request.operationId, projectId: project, branchId: branch, workspaceId: workspace, actorId: actor, digest: 'b'.repeat(64), state, spec: { request: intent.request, design: design.document! }, ...(state === 'succeeded' ? { output: { assetId: project, takeId: entity, sha256: 'c'.repeat(64), bytes: 2107, url: `/api/v1/assets/${project}/file`, width: 1080, height: 1080, frames: intent.request.durationTick * intent.request.fps / 1000, fps: intent.request.fps } } : {}) });
describe('local layer animation authoring and recovery', () => {
  beforeEach(() => { activateSessionScope(session); vi.stubGlobal('navigator', { locks: { request: async (_name: string, _options: unknown, action: (lock: unknown) => Promise<unknown>) => action({}) } }); });
  afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); clearSessionScope(); });
  it('uses exact integer-frame linear sampling, excludes duration endpoint and leaves brand/source unchanged', () => {
    const req = buildAnimationRequest(design, branch, 1000, 12, tracks);
    const frame = sampleAnimationFrame(design.document!, req, 6);
    expect(frame.elements[0]).toMatchObject({ x: 50, y: 70, opacity: 0.5, rotation: 45 });
    expect(frame.elements[1]).toEqual(design.document!.elements[1]); expect(design.document!.elements[0].x).toBe(0);
    expect(sampleAnimationFrame(design.document!, req, 11).elements[0].x).toBeCloseTo(91.6666666667);
    expect(() => sampleAnimationFrame(design.document!, req, 12)).toThrow('越界');
    expect(() => buildAnimationRequest(design, branch, 1001, 12, tracks)).toThrow();
    expect(() => buildAnimationRequest(design, branch, 1000, 12, [{ ...tracks[0], layerId: 'brand' }])).toThrow('品牌引用层');
  });
  it('requires the server source digest and validates complete persisted keyframes', () => {
    expect(() => buildAnimationRequest({ ...design, digest: undefined }, branch, 1000, 12, tracks)).toThrow();
    const intent = original(); expect(parseAnimationIntent(JSON.stringify(intent))).toEqual(intent);
    for (const bad of [{ ...intent, request: { ...intent.request, fps: 60 } }, { ...intent, request: { ...intent.request, tracks: [] } }, { ...intent, stage: 'executing' }]) expect(() => parseAnimationIntent(JSON.stringify(bad))).toThrow();
  });
  it('persists the original request before prepare, then explicitly freezes execute digest and sends once', async () => {
    const intent = original(); let raw: string | null = null;
    const journal = { read: () => raw, write: (value: string) => { raw = value; } };
    const request = vi.spyOn(api, 'request').mockImplementation(async (method, path) => {
      if (method === 'POST') expect(raw).not.toBeNull();
      return run(intent, path.endsWith('/execute') || method === 'GET' && parseAnimationIntent(raw!).stage === 'executing' ? 'succeeded' : 'prepared');
    });
    const prepared = await prepareLayerAnimation(intent, journal); expect(request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(1);
    const frozen = retainAnimationReceipt(intent, prepared, journal); expect(frozen.digest).toBe('b'.repeat(64));
    await executeLayerAnimation(frozen, journal); await executeLayerAnimation(frozen, journal);
    expect(request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(2);
    expect(request.mock.calls.find(([, path]) => path.endsWith('/execute'))?.[2]).toEqual({ branchId: branch, expectedDigest: frozen.digest });
  });
  it('a lost prepare reply is recovered only by GET after reload', async () => {
    const intent = original(); let raw: string | null = null;
    const journal = { read: () => raw, write: (value: string) => { raw = value; } };
    const request = vi.spyOn(api, 'request').mockRejectedValue(new OrafoApiError(0, { code: 'network', message: '连接中断' }));
    await expect(prepareLayerAnimation(intent, journal)).rejects.toThrow();
    await expect(prepareLayerAnimation(parseAnimationIntent(raw!), journal)).rejects.toThrow();
    expect(request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(1);
    expect(request.mock.calls.filter(([method]) => method === 'GET')).toHaveLength(2);
  });
  it('keeps an explicit preparation rejection distinct from an unknown connection outcome', async () => {
    const intent = original(); let raw: string | null = null;
    const journal = { read: () => raw, write: (value: string) => { raw = value; } };
    const request = vi.spyOn(api, 'request').mockRejectedValue(new OrafoApiError(409, { code: 'conflict', message: '原设计已换版，本次未准备动画。' }));
    await expect(prepareLayerAnimation(intent, journal)).rejects.toThrow('换版');
    expect(parseAnimationIntent(raw!).prepareRejected).toBe('conflict');
    expect(request.mock.calls).toHaveLength(1); expect(request.mock.calls[0][0]).toBe('POST');
  });
  it('preserves unknown execute without another execute and allows one explicit cancel on the original operation', async () => {
    const intent = original(), prepared = run(intent); let raw: string | null = JSON.stringify({ ...intent, stage: 'prepared', digest: prepared.digest });
    const journal = { read: () => raw, write: (value: string) => { raw = value; } };
    const frozen = parseAnimationIntent(raw!);
    const request = vi.spyOn(api, 'request').mockImplementation(async (method, path) => { if (method === 'POST' && path.endsWith('/execute')) throw new OrafoApiError(0, { code: 'network', message: '失响' }); return run(intent, path.endsWith('/cancel') ? 'cancelled' : 'unknown'); });
    await executeLayerAnimation(frozen, journal); await executeLayerAnimation(frozen, journal);
    await executeLayerAnimation(parseAnimationIntent(raw!), journal, true); await executeLayerAnimation(parseAnimationIntent(raw!), journal, true);
    expect(request.mock.calls.filter(([method, path]) => method === 'POST' && path.endsWith('/execute'))).toHaveLength(1);
    expect(request.mock.calls.filter(([method, path]) => method === 'POST' && path.endsWith('/cancel'))).toHaveLength(1);
  });
  it('blocks storage failure, mixed receipt and switched account before any replacement request', async () => {
    const intent = original(); const request = vi.spyOn(api, 'request').mockResolvedValue({ ...run(intent), branchId: project });
    await expect(prepareLayerAnimation(intent, { read: () => null, write: () => { throw new Error('quota'); } })).rejects.toThrow('没有发送');
    expect(request).not.toHaveBeenCalled();
    await expect(readLayerAnimation(intent)).rejects.toThrow('不一致');
    clearSessionScope(); await expect(readLayerAnimation(intent)).rejects.toThrow('账号或工作室');
    expect(request.mock.calls).toHaveLength(1);
  });
  it('does not inherit a new session after logout and same-account login while waiting for the native lock', async () => {
    const intent = original(); let raw: string | null = null; let release!: () => void;
    const gate = new Promise<void>(resolve => { release = resolve; });
    vi.stubGlobal('navigator', { locks: { request: async (_name: string, _options: unknown, action: (lock: unknown) => unknown) => { await gate; return action({}); } } });
    const request = vi.spyOn(api, 'request').mockResolvedValue(run(intent));
    const preparing = prepareLayerAnimation(intent, { read: () => raw, write: value => { raw = value; } });
    clearSessionScope(); activateSessionScope({ ...session, csrfToken: 'new-session' }); release();
    await expect(preparing).rejects.toThrow(/账号|会话/);
    expect(request).not.toHaveBeenCalled(); expect(raw).toBeNull();
  });
  it('allows one original cancellation while the execute response is still pending', async () => {
    const intent = original(); let raw: string | null = JSON.stringify({ ...intent, stage: 'prepared', digest: 'b'.repeat(64) });
    const journal = { read: () => raw, write: (value: string) => { raw = value; } };
    let held = false, release!: (value: LayerAnimationRun) => void;
    const executeResponse = new Promise<LayerAnimationRun>(resolve => { release = resolve; });
    vi.stubGlobal('navigator', { locks: { request: async (_name: string, _options: unknown, action: (lock: unknown) => Promise<unknown>) => { if (held) return action(null); held = true; try { return await action({}); } finally { held = false; } } } });
    const request = vi.spyOn(api, 'request').mockImplementation(async (method, path) => method === 'POST' && path.endsWith('/execute') ? executeResponse : run(intent, path.endsWith('/cancel') ? 'cancelled' : 'running'));
    const execution = executeLayerAnimation(parseAnimationIntent(raw!), journal);
    await vi.waitFor(() => expect(request.mock.calls.some(([, path]) => path.endsWith('/execute'))).toBe(true));
    try { await expect(executeLayerAnimation(parseAnimationIntent(raw!), journal, true)).resolves.toMatchObject({ state: 'cancelled' }); }
    finally { release(run(intent, 'cancelled')); await execution; }
    expect(request.mock.calls.filter(([method,path]) => method === 'POST' && path.endsWith('/cancel'))).toHaveLength(1);
  });
  it('rejects unknown states and external or incomplete candidate receipts before showing media', async () => {
    const intent = original(), good = run(intent, 'succeeded');
    const request = vi.spyOn(api, 'request');
    for (const invalid of [{ ...good, state: 'unrecognised' }, { ...good, output: undefined }, { ...good, output: { ...good.output!, url: 'https://external.invalid/private.mp4' } }, { ...good, output: { ...good.output!, frames: 13 } }]) {
      request.mockResolvedValueOnce(invalid); await expect(readLayerAnimation(intent)).rejects.toThrow(/无法核对|原件/);
    }
    expect(request.mock.calls.every(([method]) => method === 'GET')).toBe(true);
  });
  it('allows a new explicit confirmation only after a definite not-started engine-busy refusal', async () => {
    const intent = original(); let raw: string | null = JSON.stringify({ ...intent, stage: 'prepared', digest: 'b'.repeat(64) });
    const journal = { read: () => raw, write: (value: string) => { raw = value; } };
    const request = vi.spyOn(api, 'request').mockRejectedValueOnce(new OrafoApiError(409, { code: 'animation_busy', message: '另一条本地动画正在运行，本次尚未开始。' })).mockResolvedValue(run(intent, 'succeeded'));
    await expect(executeLayerAnimation(parseAnimationIntent(raw!), journal)).rejects.toThrow('本次尚未开始');
    expect(parseAnimationIntent(raw!).stage).toBe('prepared'); expect(request.mock.calls).toHaveLength(1);
    await executeLayerAnimation(parseAnimationIntent(raw!), journal);
    expect(request.mock.calls.filter(([method, path]) => method === 'POST' && path.endsWith('/execute'))).toHaveLength(2);
    expect(request.mock.calls[0][2]).toEqual(request.mock.calls[1][2]);
  });
  it('does not erase an original cancellation when a late execute engine-busy refusal arrives', async () => {
    const intent = original(); let raw: string | null = JSON.stringify({ ...intent, stage: 'prepared', digest: 'b'.repeat(64) });
    const journal = { read: () => raw, write: (value: string) => { raw = value; } };
    vi.spyOn(api, 'request').mockImplementation(async () => { raw = JSON.stringify({ ...parseAnimationIntent(raw!), stage: 'cancelling' }); throw new OrafoApiError(409, { code: 'animation_busy', message: '本次尚未开始。' }); });
    await expect(executeLayerAnimation(parseAnimationIntent(raw!), journal)).rejects.toThrow('本次尚未开始');
    expect(parseAnimationIntent(raw!).stage).toBe('cancelling');
  });
});

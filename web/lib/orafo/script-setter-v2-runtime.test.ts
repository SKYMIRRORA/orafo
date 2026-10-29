import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Project } from '@/lib/studio';
import { api, OrafoApiError } from './http';
import { parseScriptRunReply, requestScriptReply, type ScriptReplyInput } from './script-assistant';
import { emptyScriptSetterSelection, type ScriptSetterRunBinding } from './script-setter-v2';
import type { RunRow } from './runtime';

vi.mock('./http', async importOriginal => {
  const original = await importOriginal<typeof import('./http')>();
  return { ...original, api: { ...original.api, request: vi.fn() } };
});

const project: Project = {
  id: '11111111-1111-4111-8111-111111111111', title: '设定器隔离文字测试', kind: 'agent', style: '写实', ratio: '16:9', prompt: '', cover: '', updatedAt: 0, favorite: false,
  script: { id: '44444444-4444-4444-8444-444444444441', title: '原剧本', prompt: '', image: '', messages: [] },
  characters: [], scenes: [], shots: [],
};
const branchId = '22222222-2222-4222-8222-222222222222';
const briefRef = { id: 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee1', revision: 3, digest: 'a'.repeat(64) };
const expected = { schemaVersion: 2 as const, briefRef };
const answer = { reply: '已核对原设定，本次结果仍沿原文字任务读取。', document: null, issues: [] };
const request = vi.mocked(api.request);
let originalId = '', originalGoal = '';
const binding = (): ScriptSetterRunBinding => ({
  schemaVersion: 2, briefRef,
  brief: { ...briefRef, selection: emptyScriptSetterSelection(), compilerVersion: 'script-setter-compiler-v2.1', compiledText: '服务器已冻结的一场分镜要求', constraints: [], sourcePins: [], updatedAt: '2026-10-28T00:00:00Z' },
  sources: [{ kind: 'script', id: project.script.id, revision: 1, title: '原剧本', content: '', properties: {} }],
  requestGoal: originalGoal, requestDigest: 'b'.repeat(64), inputDigest: 'c'.repeat(64),
});
const row = (patch: Partial<RunRow> = {}): RunRow => ({
  id: originalId, state: 'succeeded', planRevision: 1, modality: 'text', goal: '服务器编译后用于供应商的实际输入，不是浏览器原goal',
  scope: { projectId: project.id, branchId, objectIds: [project.script.id] }, scriptSetter: binding(), result: { text: JSON.stringify(answer) },
  createdAt: '2026-10-28T00:00:00Z', updatedAt: '2026-10-28T00:00:00Z', ...patch,
});
const input = (patch: Partial<ScriptReplyInput> = {}): ScriptReplyInput => ({
  project, branchId, instruction: '按本次设定写一场分镜脚本。', mode: 'screenwriter', section: '全部',
  scriptSetter: expected, signal: new AbortController().signal, ...patch,
});
const posts = () => request.mock.calls.filter(([method, path]) => method === 'POST' && path === '/runtime/runs');

beforeEach(() => {
  originalId = ''; originalGoal = ''; request.mockReset();
  request.mockImplementation((async (method: string, path: string, body?: unknown) => {
    if (path === '/runtime/capabilities') return { capabilities: [{ id: 'text.generate', available: true }] };
    if (method === 'POST' && path === '/runtime/runs') { originalId = String((body as { id: string }).id); originalGoal = String((body as { goal: string }).goal); }
    return row();
  }) as typeof api.request);
});

describe('the ordinary script reply keeps the original v2 brief and Run binding', () => {
  it('also rejects ambiguous output when generic history recovers an actual v2 Run using only GET', async () => {
    originalId = 'ffffffff-ffff-4fff-8fff-fffffffffff1';
    const threadId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2';
    const raw = '{"reply":"候选","document":"正文","issues":["矛盾未解决"],"issues":[]}';
    const original = { ...row({ result: { text: raw } }), nodeConversation: { threadId, turnId: originalId, baseHead: '0', creativeMode: 'general', section: 'outline' } };
    request.mockResolvedValue(original);
    expect(() => parseScriptRunReply(original)).toThrow('助手返回的内容无法核对');
    await expect(requestScriptReply(input({ resumeId: originalId, scriptSetter: undefined, nodeConversation: { threadId, baseHead: '0' } }))).rejects.toThrow('助手返回的内容无法核对');
    expect(posts()).toHaveLength(0);
    expect(request.mock.calls.every(([method]) => method === 'GET')).toBe(true);
    expect(request.mock.calls.some(([method, path]) => method === 'GET' && path === `/runtime/runs/${originalId}`)).toBe(true);
  });

  it('returns an actual v2 scene from GET-only generic history without applying the old outline guard', async () => {
    originalId = 'ffffffff-ffff-4fff-8fff-fffffffffff1';
    const threadId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2';
    const previousScene = '# 第一场 药铺柜台\n\n## 镜头一\n药匣合上。阿宁递出旧药单。';
    const nextScene = '# 第二场 药铺门口\n\n## 镜头一\n阿宁发现药单背面的新印记。';
    const proposed = { reply: '原一场候选。', document: nextScene, issues: [] };
    request.mockResolvedValue({ ...row({ result: { text: JSON.stringify(proposed) } }), nodeConversation: { threadId, turnId: originalId, baseHead: '0', creativeMode: 'general', section: 'outline' } });
    const existing = { ...project, script: { ...project.script, prompt: previousScene } };
    await expect(requestScriptReply(input({ resumeId: originalId, scriptSetter: undefined, nodeConversation: { threadId, baseHead: '0' }, project: existing, mode: 'general', section: 'outline' }))).resolves.toEqual({ ...proposed, scriptSetterRef: briefRef });
    expect(posts()).toHaveLength(0);
    expect(existing.script.prompt).toBe(previousScene);
  });

  it('does not interpret an unknown setter version as an ordinary historical Run', async () => {
    originalId = 'ffffffff-ffff-4fff-8fff-fffffffffff1';
    request.mockResolvedValue(row({ scriptSetter: { ...binding(), schemaVersion: 999 } as unknown as ScriptSetterRunBinding }));
    await expect(requestScriptReply(input({ resumeId: originalId, scriptSetter: undefined }))).rejects.toBeDefined();
    expect(posts()).toHaveLength(0);
  });

  it.each([
    '{"reply":"候选","document":"正文","issues":["矛盾未解决"],"issues":[]}',
    '{"reply":"候选","document":"正文","issues":["矛盾未解决"],"iss\\u0075es":[]}',
    '{"reply":"初稿","reply":"候选","document":"正文","issues":[]}',
    '{"reply":"候选","document":"旧文","document":"正文","issues":[]}',
    '{"reply":"候选","document":"旧文","doc\\u0075ment":"正文","issues":[]}',
    '{"reply":"候选","document":"\\ud800","issues":[]}',
    '{"reply":"候选","document":"\\udc00","issues":[]}',
    '{"reply":"\\ud800","document":"正文","issues":[]}',
    '{"reply":"候选","document":null,"issues":["\\udc00"]}',
    `{"reply":"候选","document":"${String.fromCharCode(0xd800)}","issues":[]}`,
  ])('rejects ambiguous v2 model output before presenting a document: %s', async raw => {
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === '/runtime/capabilities') return { capabilities: [{ id: 'text.generate', available: true }] };
      if (method === 'POST' && path === '/runtime/runs') { originalId = String((body as { id: string }).id); originalGoal = String((body as { goal: string }).goal); }
      return row({ result: { text: raw } });
    }) as typeof api.request);
    await expect(requestScriptReply(input())).rejects.toThrow('助手返回的内容无法核对');
    expect(posts()).toHaveLength(1);
  });

  it.each([
    { reply: '候选', document: '🙂真实字符和字面\\ud800均保留。', issues: [] },
    { reply: '候选', document: '�是原有合法替代字符，保留。', issues: [] },
    { reply: '标点是正文。', document: '{"issues":["字面字段"]}、逗号, 引号"和反斜杠\\均为正文。', issues: [] },
    { reply: '有待作者选择。', document: null, issues: ['两处设定冲突'] },
  ])('keeps valid v2 Unicode and an explicit unresolved null document', async value => {
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === '/runtime/capabilities') return { capabilities: [{ id: 'text.generate', available: true }] };
      if (method === 'POST' && path === '/runtime/runs') { originalId = String((body as { id: string }).id); originalGoal = String((body as { goal: string }).goal); }
      return row({ result: { text: JSON.stringify(value) } });
    }) as typeof api.request);
    await expect(requestScriptReply(input())).resolves.toMatchObject({ ...value, scriptSetterRef: briefRef });
    expect(posts()).toHaveLength(1);
  });

  it('awaits a durable original-id marker before one text-only POST and acknowledges only its exact binding', async () => {
    let markerResolve!: () => void;
    const marker = new Promise<void>(resolve => { markerResolve = resolve; });
    const prepared = vi.fn((_id: string) => marker), started = vi.fn();
    const work = requestScriptReply(input({ onRunPrepared: prepared, onRunStarted: started }));
    await vi.waitFor(() => expect(prepared).toHaveBeenCalledOnce());
    expect(posts()).toHaveLength(0);
    markerResolve();
    await expect(work).resolves.toEqual({ ...answer, scriptSetterRef: briefRef });
    expect(posts()).toHaveLength(1);
    expect(posts()[0][2]).toMatchObject({ id: prepared.mock.calls[0][0], projectId: project.id, branchId, targetObjectId: project.script.id, modality: 'text', scriptSetter: expected, budget: { maxSteps: 1, maxImages: 0, maxVideos: 0, maxAudio: 0 } });
    expect(posts()[0][4]).toEqual({ keepalive: true, assertCurrent: expect.any(Function) });
    expect(started).toHaveBeenCalledExactlyOnceWith(originalId);
  });

  it('makes zero Runtime POSTs when the original-id marker cannot be persisted', async () => {
    const prepared = vi.fn(async () => { throw new Error('durable marker unavailable'); });
    const started = vi.fn();
    await expect(requestScriptReply(input({ onRunPrepared: prepared, onRunStarted: started }))).rejects.toBeDefined();
    expect(prepared).toHaveBeenCalledOnce(); expect(posts()).toHaveLength(0); expect(started).not.toHaveBeenCalled();
  });

  it('preserves a typed second-scene candidate when the existing card is a scene and the ordinary section remains outline', async () => {
    const previousScene = '# 第一场 药铺柜台\n\n## 镜头一\n药匣合上。阿宁隔着柜台递出旧药单。';
    const nextScene = '# 第二场 药铺门口\n\n## 镜头一\n雨水沿门檐滴落。阿宁打开药单，发现背面的新印记。';
    const existing = { ...project, script: { ...project.script, prompt: previousScene } };
    const proposed = { reply: '已按这份确认设定写出本次一场分镜。', document: nextScene, issues: [] };
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === '/runtime/capabilities') return { capabilities: [{ id: 'text.generate', available: true }] };
      if (method === 'POST') { originalId = String((body as { id: string }).id); originalGoal = String((body as { goal: string }).goal); }
      return row({ result: { text: JSON.stringify(proposed) } });
    }) as typeof api.request);
    await expect(requestScriptReply(input({ project: existing, mode: 'general', section: 'outline' }))).resolves.toEqual({ ...proposed, scriptSetterRef: briefRef });
    expect(posts()).toHaveLength(1);
    expect(posts()[0][2]).toMatchObject({ scriptSetter: expected, targetObjectId: project.script.id });
    expect(existing.script.prompt).toBe(previousScene);
  });

  it.each([
    (value: RunRow) => ({ ...value, id: 'cccccccc-cccc-4ccc-8ccc-ccccccccccc9' }),
    (value: RunRow) => ({ ...value, scriptSetter: undefined }),
    (value: RunRow) => ({ ...value, scriptSetter: { ...binding(), schemaVersion: 1 } }),
    (value: RunRow) => ({ ...value, scriptSetter: { ...binding(), briefRef: { ...briefRef, id: 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee2' } } }),
    (value: RunRow) => ({ ...value, scriptSetter: { ...binding(), briefRef: { ...briefRef, revision: 4 } } }),
    (value: RunRow) => ({ ...value, scriptSetter: { ...binding(), briefRef: { ...briefRef, digest: 'd'.repeat(64) } } }),
    (value: RunRow) => ({ ...value, scope: { ...value.scope, projectId: '11111111-1111-4111-8111-111111111119' } }),
    (value: RunRow) => ({ ...value, scope: { ...value.scope, branchId: '22222222-2222-4222-8222-222222222229' } }),
    (value: RunRow) => ({ ...value, scope: { ...value.scope, objectIds: ['44444444-4444-4444-8444-444444444449'] } }),
  ])('does not acknowledge a new response whose original Run, target or brief reference differs', async change => {
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === '/runtime/capabilities') return { capabilities: [{ id: 'text.generate', available: true }] };
      if (method === 'POST') { originalId = String((body as { id: string }).id); originalGoal = String((body as { goal: string }).goal); }
      return change(row());
    }) as typeof api.request);
    const started = vi.fn();
    await expect(requestScriptReply(input({ onRunStarted: started }))).rejects.toBeDefined();
    expect(posts()).toHaveLength(1); expect(started).not.toHaveBeenCalled();
  });

  it('holds a lost first response and later recovers the same original Run with GET only', async () => {
    const prepared = vi.fn((id: string) => { originalId = id; });
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === '/runtime/capabilities') return { capabilities: [{ id: 'text.generate', available: true }] };
      if (method === 'POST') { originalGoal = String((body as { goal: string }).goal); throw new OrafoApiError(503, { code: 'lost_response', message: '原Run受理回包丢失' }); }
      return row();
    }) as typeof api.request);
    await expect(requestScriptReply(input({ onRunPrepared: prepared }))).rejects.toBeDefined();
    expect(posts()).toHaveLength(1); expect(originalId).toMatch(/^[0-9a-f-]{36}$/);
    const afterLost = request.mock.calls.length, started = vi.fn();
    await expect(requestScriptReply(input({ resumeId: originalId, onRunPrepared: prepared, onRunStarted: started }))).resolves.toEqual({ ...answer, scriptSetterRef: briefRef });
    expect(posts()).toHaveLength(1); expect(prepared).toHaveBeenCalledOnce();
    expect(request.mock.calls.slice(afterLost).map(call => call.slice(0, 2))).toEqual([['GET', `/runtime/runs/${originalId}`]]);
    expect(started).toHaveBeenCalledExactlyOnceWith(originalId);
  });

  it('never retires a prepared Run after the local post-response auth_scope_changed 401 and resumes it only by GET', async () => {
    const rejected = vi.fn(), prepared = vi.fn((id: string) => { originalId = id; });
    request.mockImplementation((async (method: string, path: string, body?: unknown) => {
      if (path === '/runtime/capabilities') return { capabilities: [{ id: 'text.generate', available: true }] };
      if (method === 'POST') {
        originalGoal = String((body as { goal: string }).goal);
        throw new OrafoApiError(401, { code: 'auth_scope_changed', message: '原Run可能已受理，当前会话已切换' });
      }
      return row();
    }) as typeof api.request);
    await expect(requestScriptReply(input({ onRunPrepared: prepared, onRunRejected: rejected }))).rejects.toBeDefined();
    expect(rejected).not.toHaveBeenCalled(); expect(posts()).toHaveLength(1);
    const previousCalls = request.mock.calls.length;
    await expect(requestScriptReply(input({ resumeId: originalId, onRunRejected: rejected }))).resolves.toMatchObject({ ...answer, scriptSetterRef: briefRef });
    expect(request.mock.calls.slice(previousCalls).map(call => call.slice(0, 2))).toEqual([['GET', `/runtime/runs/${originalId}`]]);
    expect(posts()).toHaveLength(1); expect(prepared).toHaveBeenCalledOnce();
  });

  it('keeps a resumed wrong-brief Run unresolved and performs no capabilities read or replacement POST', async () => {
    originalId = 'cccccccc-cccc-4ccc-8ccc-ccccccccccc1';
    request.mockResolvedValue(row({ scriptSetter: { ...binding(), briefRef: { ...briefRef, revision: 2 } } }));
    await expect(requestScriptReply(input({ resumeId: originalId }))).rejects.toBeDefined();
    expect(request.mock.calls.map(call => call.slice(0, 2))).toEqual([['GET', `/runtime/runs/${originalId}`]]);
    expect(posts()).toHaveLength(0);
  });
});

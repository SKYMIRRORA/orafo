import { describe, expect, it, vi } from 'vitest';
import {
  getScriptSetterCatalog, previewScriptSetter, readScriptSetterBrief, readScriptSetterOperation,
  saveScriptSetterBrief, isScriptSetterDefiniteRejection, ScriptSetterProtocolError, type ScriptSetterSavedBrief,
} from './script-setter-client';
import { emptyScriptSetterSelection, type ScriptSetterPreview, type ScriptSetterScope } from './script-setter-v2';
import { createHttp, OrafoApiError, type Http } from './http';
import catalog from '../../../backend/internal/harness/script_setter_catalog.json';

const scope: ScriptSetterScope = {
  projectId: '11111111-1111-4111-8111-111111111111', branchId: '22222222-2222-4222-8222-222222222222', scriptEntityId: '44444444-4444-4444-8444-444444444441',
};
const actor = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1';
const briefId = 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee1';
const command = 'cccccccc-cccc-4ccc-8ccc-ccccccccccc1';
const selection = () => ({ ...emptyScriptSetterSelection(), creativeIdea: '本次只写药铺里的一场，现代背景不出镜。' });
const preview = (): ScriptSetterPreview => ({
  selection: selection(), digest: 'a'.repeat(64), compilerVersion: 'script-setter-compiler-v2.1', compiledText: '服务端编译正文，写一场。',
  constraints: [{ id: 'scope', scope: 'scene', rule: '只写一场', check: '输出范围', status: 'needs_review' }],
  sourcePins: [{ kind: 'script', id: scope.scriptEntityId, revision: 7, digest: 'b'.repeat(64) }],
});
const saved = (): ScriptSetterSavedBrief => ({ ...preview(), ...scope, id: briefId, revision: 1, commandId: command, actorId: actor, updatedAt: '2026-10-28T00:00:00Z' }) as ScriptSetterSavedBrief;
const input = () => ({ commandId: command, expectedRevision: 0, selection: selection(), previewDigest: 'a'.repeat(64), expectedId: briefId, actorId: actor });
const transport = (implementation: (method: string, path: string, body?: unknown) => unknown) => ({ request: vi.fn(async (method: string, path: string, body?: unknown) => implementation(method, path, body)) } as unknown as Pick<Http, 'request'>);

describe('script setter response identities and read-only recovery', () => {
  it('uses the real strict catalog and an exact preview body with a pinned original script', async () => {
    const http = transport((method, path) => path.endsWith('/catalog') ? catalog : preview());
    await expect(getScriptSetterCatalog(http)).resolves.toMatchObject({ version: catalog.version });
    await expect(previewScriptSetter(scope, selection(), http)).resolves.toMatchObject({ digest: 'a'.repeat(64) });
    expect(http.request).toHaveBeenLastCalledWith('POST', '/runtime/script-setter/v2/preview', { ...scope, selection: selection() });
  });

  it.each([
    (value: ScriptSetterPreview) => ({ ...value, sourcePins: [] }),
    (value: ScriptSetterPreview) => ({ ...value, sourcePins: [{ kind: 'script', id: '44444444-4444-4444-8444-444444444449', revision: 7, digest: 'b'.repeat(64) }] }),
    (value: ScriptSetterPreview) => ({ ...value, selection: { ...value.selection, plannedEpisodes: 20 } }),
    (value: ScriptSetterPreview) => ({ ...value, approved: true }),
  ])('rejects a preview with changed input, missing source or unknown authority fields', async change => {
    const http = transport(() => change(preview()));
    await expect(previewScriptSetter(scope, selection(), http)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    expect(http.request).toHaveBeenCalledOnce();
  });

  it('recovers a lost original save by GET while preserving the original command, revision and digest', async () => {
    const http = transport(method => {
      if (method === 'POST') throw new OrafoApiError(503, { code: 'lost_response', message: '原保存回执丢失' });
      return { brief: saved() };
    });
    await expect(saveScriptSetterBrief(scope, input(), http)).resolves.toMatchObject({ id: briefId, commandId: command });
    const calls = vi.mocked(http.request).mock.calls;
    expect(calls.map(call => call[0])).toEqual(['POST', 'GET']);
    expect(calls[0][2]).toEqual({ ...scope, commandId: command, expectedRevision: 0, selection: selection(), previewDigest: 'a'.repeat(64) });
    expect(calls[1][1]).toContain(`/operations/${command}?`);
    expect(calls[1][1]).toContain('kind=brief');
    expect(calls[0][4]).toEqual({ keepalive: true });
  });

  it('treats the local post-response auth_scope_changed 401 as uncertain and reads the original save receipt', async () => {
    const changed = new OrafoApiError(401, { code: 'auth_scope_changed', message: '账号在原写响应回来前改变，原写可能已经提交' });
    const http = transport(method => { if (method === 'POST') throw changed; return { brief: saved() }; });
    await expect(saveScriptSetterBrief(scope, input(), http)).resolves.toMatchObject({ commandId: command, id: briefId });
    expect(vi.mocked(http.request).mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
  });

  it.each([200, 202])('recovers an unreadable successful HTTP %i brief response using the original save command', async status => {
    const fetchImpl = vi.fn(async (_url: string | URL | Request, init?: RequestInit) => new Response(
      init?.method === 'POST' ? '{broken-json' : JSON.stringify({ brief: saved() }),
      { status: init?.method === 'POST' ? status : 200, headers: { 'Content-Type': 'application/json' } },
    ));
    const http = createHttp({ base: '/api/v1', fetchImpl });
    const request = vi.spyOn(http, 'request');
    await expect(saveScriptSetterBrief(scope, input(), http)).resolves.toMatchObject({ commandId: command, id: briefId });
    const responseFailure = await request.mock.results[0].value.catch((error: unknown) => error);
    expect(responseFailure).toMatchObject({ status, code: 'bad_response' });
    expect(isScriptSetterDefiniteRejection(responseFailure)).toBe(false);
    expect(fetchImpl.mock.calls.map(call => call[1]?.method)).toEqual(['POST', 'GET']);
    expect(String(fetchImpl.mock.calls[1][0])).toContain(`/operations/${command}?`);
    expect(String(fetchImpl.mock.calls[1][0])).toContain('kind=brief');
    expect(JSON.parse(String(fetchImpl.mock.calls[0][1]?.body))).toMatchObject({ commandId: command, expectedRevision: 0 });
  });

  it.each([
    (value: ScriptSetterSavedBrief) => ({ ...value, id: 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee2' }),
    (value: ScriptSetterSavedBrief) => ({ ...value, actorId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2' }),
    (value: ScriptSetterSavedBrief) => ({ ...value, scriptEntityId: '44444444-4444-4444-8444-444444444449' }),
    (value: ScriptSetterSavedBrief) => ({ ...value, commandId: 'cccccccc-cccc-4ccc-8ccc-ccccccccccc2' }),
    (value: ScriptSetterSavedBrief) => ({ ...value, revision: 2 }),
    (value: ScriptSetterSavedBrief) => ({ ...value, digest: 'c'.repeat(64) }),
    (value: ScriptSetterSavedBrief) => ({ ...value, selection: { ...value.selection, primaryDirection: 'ad' } }),
  ])('never treats a wrong save identity as success or repeats its POST', async change => {
    const http = transport(() => ({ brief: change(saved()) }));
    await expect(saveScriptSetterBrief(scope, input(), http)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    expect(vi.mocked(http.request).mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
    expect(vi.mocked(http.request).mock.calls[1][1]).toContain(`/operations/${command}?`);
  });

  it('holds an unknown save after a malformed ACK and an absent receipt without making a second POST', async () => {
    const http = transport(method => {
      if (method === 'POST') return { brief: { id: briefId } };
      throw new OrafoApiError(404, { code: 'not_found', message: '当前还未读到原回执' });
    });
    await expect(saveScriptSetterBrief(scope, input(), http)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    expect(vi.mocked(http.request).mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
  });

  it('keeps an explicit revision conflict as a conflict without trying to save or recover a different input', async () => {
    const conflict = new OrafoApiError(409, { code: 'SCRIPT_SETTER_REVISION_CONFLICT', message: '原版本已变更' });
    const http = transport(() => { throw conflict; });
    await expect(saveScriptSetterBrief(scope, input(), http)).rejects.toBe(conflict);
    expect(http.request).toHaveBeenCalledOnce();
  });

  it('distinguishes a missing brief from an unrecognizable read response', async () => {
    await expect(readScriptSetterBrief(scope, transport(() => ({ brief: null })))).resolves.toBeNull();
    await expect(readScriptSetterBrief(scope, transport(() => ({})))).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    await expect(readScriptSetterOperation(scope, command, 'brief', transport(() => ({ brief: { ...saved(), commandId: 'cccccccc-cccc-4ccc-8ccc-ccccccccccc2' } })))).rejects.toBeInstanceOf(ScriptSetterProtocolError);
  });

  it('stops before HTTP when the original target, command or preview digest is not verifiable', async () => {
    const http = transport(() => { throw new Error('network should not be used'); });
    await expect(previewScriptSetter({ ...scope, branchId: '' }, selection(), http)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    await expect(saveScriptSetterBrief(scope, { ...input(), commandId: 'not-the-original-id' }, http)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    await expect(saveScriptSetterBrief(scope, { ...input(), previewDigest: 'unknown' }, http)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    expect(http.request).not.toHaveBeenCalled();
  });
});

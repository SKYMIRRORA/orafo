import { describe, expect, it, vi } from 'vitest';
import {
  applyScriptSetterDocument, readScriptSetterApplication, ScriptSetterProtocolError,
  type ScriptSetterApplication, type ScriptSetterApplyInput,
} from './script-setter-client';
import { OrafoApiError, type Http } from './http';

const actor = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1';
const input: ScriptSetterApplyInput = {
  projectId: '11111111-1111-4111-8111-111111111111', branchId: '22222222-2222-4222-8222-222222222222', scriptEntityId: '44444444-4444-4444-8444-444444444441',
  commandId: 'cccccccc-cccc-4ccc-8ccc-ccccccccccc1', runId: 'ffffffff-ffff-4fff-8fff-fffffffffff1',
  briefRef: { id: 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee1', revision: 3, digest: 'a'.repeat(64) },
};
const application = (): ScriptSetterApplication => ({
  ...input, actorId: actor,
  result: { commandId: input.commandId, projectRevision: 8, revisions: { [input.scriptEntityId]: 9 }, changes: [], eventId: 18, branchId: input.branchId, branchHeadRevision: 8 },
});
const transport = (implementation: (method: string, path: string, body?: unknown) => unknown) => ({ request: vi.fn(async (method: string, path: string, body?: unknown) => implementation(method, path, body)) } as unknown as Pick<Http, 'request'>);

describe('atomic script setter result application uses only the original server result', () => {
  it('posts only scope, original command, original Run and frozen brief, then accepts the target revision', async () => {
    const http = transport(() => ({ application: application() }));
    await expect(applyScriptSetterDocument(input, actor, http)).resolves.toMatchObject({ runId: input.runId, result: { revisions: { [input.scriptEntityId]: 9 } } });
    expect(http.request).toHaveBeenCalledExactlyOnceWith('POST', '/runtime/script-setter/v2/apply', input, {}, { keepalive: true });
    expect(vi.mocked(http.request).mock.calls[0][2]).not.toHaveProperty('document');
  });

  it.each([
    (value: ScriptSetterApplication) => ({ ...value, projectId: '11111111-1111-4111-8111-111111111119' }),
    (value: ScriptSetterApplication) => ({ ...value, branchId: '22222222-2222-4222-8222-222222222229' }),
    (value: ScriptSetterApplication) => ({ ...value, scriptEntityId: '44444444-4444-4444-8444-444444444449' }),
    (value: ScriptSetterApplication) => ({ ...value, commandId: 'cccccccc-cccc-4ccc-8ccc-ccccccccccc2' }),
    (value: ScriptSetterApplication) => ({ ...value, result: { ...value.result, commandId: 'cccccccc-cccc-4ccc-8ccc-ccccccccccc2' } }),
    (value: ScriptSetterApplication) => ({ ...value, runId: 'ffffffff-ffff-4fff-8fff-fffffffffff2' }),
    (value: ScriptSetterApplication) => ({ ...value, actorId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa2' }),
    (value: ScriptSetterApplication) => ({ ...value, briefRef: { ...value.briefRef, id: 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeee2' } }),
    (value: ScriptSetterApplication) => ({ ...value, briefRef: { ...value.briefRef, revision: 4 } }),
    (value: ScriptSetterApplication) => ({ ...value, briefRef: { ...value.briefRef, digest: 'b'.repeat(64) } }),
    (value: ScriptSetterApplication) => ({ ...value, result: { ...value.result, revisions: {} } }),
    (value: ScriptSetterApplication) => ({ ...value, result: { ...value.result, revisions: { [input.scriptEntityId]: 0 } } }),
    (value: ScriptSetterApplication) => ({ ...value, result: { ...value.result, revisions: { [input.scriptEntityId]: 1.5 } } }),
    (value: ScriptSetterApplication) => ({ ...value, result: { ...value.result, branchId: '22222222-2222-4222-8222-222222222229' } }),
    (value: ScriptSetterApplication) => ({ ...value, adopted: true }),
    (value: ScriptSetterApplication) => ({ ...value, result: { ...value.result, arbitraryWrite: true } }),
  ])('refuses a mismatched original identity or malformed command ACK and reads only the same operation', async change => {
    const http = transport(() => ({ application: change(application()) }));
    await expect(applyScriptSetterDocument(input, actor, http)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    const calls = vi.mocked(http.request).mock.calls;
    expect(calls.map(call => call[0])).toEqual(['POST', 'GET']);
    expect(calls[1][1]).toContain(`/operations/${input.commandId}?`);
    expect(calls[1][1]).toContain('kind=apply');
  });

  it('recovers a committed application after a lost response with one original-operation GET', async () => {
    const http = transport(method => {
      if (method === 'POST') throw new OrafoApiError(503, { code: 'lost_ack', message: '原写回回执丢失' });
      return { application: application() };
    });
    await expect(applyScriptSetterDocument(input, actor, http)).resolves.toMatchObject({ commandId: input.commandId });
    expect(vi.mocked(http.request).mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
  });

  it('reconciles the local post-response auth_scope_changed 401 without interpreting it as a server refusal', async () => {
    const changed = new OrafoApiError(401, { code: 'auth_scope_changed', message: '原写可能已经提交，当前会话已切换' });
    const http = transport(method => { if (method === 'POST') throw changed; return { application: application() }; });
    await expect(applyScriptSetterDocument(input, actor, http)).resolves.toMatchObject({ commandId: input.commandId });
    expect(vi.mocked(http.request).mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
  });

  it('preserves uncertainty when an unreadable success ACK is followed by a missing original receipt', async () => {
    const http = transport(method => {
      if (method === 'POST') return { application: null };
      throw new OrafoApiError(404, { code: 'not_found', message: '尚未查到原写回操作' });
    });
    await expect(applyScriptSetterDocument(input, actor, http)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    expect(vi.mocked(http.request).mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
  });

  it('keeps an explicit source/CAS rejection without another write or a replacement command', async () => {
    const conflict = new OrafoApiError(409, { code: 'SCRIPT_SETTER_SOURCE_CONFLICT', message: '原稿在别处改变' });
    const http = transport(() => { throw conflict; });
    await expect(applyScriptSetterDocument(input, actor, http)).rejects.toBe(conflict);
    expect(http.request).toHaveBeenCalledOnce();
  });

  it('can read the original receipt separately and refuses invalid executable references before POST', async () => {
    const http = transport(() => ({ application: application() }));
    await expect(readScriptSetterApplication(input, actor, http)).resolves.toMatchObject({ runId: input.runId });
    expect(vi.mocked(http.request).mock.calls[0][0]).toBe('GET');
    vi.mocked(http.request).mockClear();
    await expect(applyScriptSetterDocument({ ...input, commandId: 'unknown' }, actor, http)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    await expect(applyScriptSetterDocument({ ...input, runId: 'unknown' }, actor, http)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    await expect(applyScriptSetterDocument({ ...input, briefRef: { ...input.briefRef, revision: 0 } }, actor, http)).rejects.toBeInstanceOf(ScriptSetterProtocolError);
    expect(http.request).not.toHaveBeenCalled();
  });
});

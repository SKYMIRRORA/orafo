import { beforeEach, describe, expect, it, vi } from 'vitest';
import { CreativeTeamClient, CREATIVE_TEAM_BASE, MEMBER_CONVERSATION_TOOLS, parseTeamDocument, parseTeamPreview, teamConversationPolicySchema, teamJSON, teamKnowledgePolicySchema, type TeamIdentity } from './creative-team-center';
import { OrafoApiError } from './http';

const identity: TeamIdentity = { userId: 'maintainer-A', workspaceId: 'studio-A' };
let current: TeamIdentity | null, memory: Map<string, string>;
const store = { getItem: (key: string) => memory.get(key) ?? null, setItem: (key: string, value: string) => { memory.set(key, value); }, removeItem: (key: string) => { memory.delete(key); } };
const deferred = <T>() => { let resolve!: (value: T) => void; const promise = new Promise<T>(done => { resolve = done; }); return { promise, resolve }; };
function receipt(request: Record<string, unknown>, patch: Record<string, unknown> = {}) { return { commandId: request.commandId, kind: 'definition', key: 'episode_writer', action: request.action ?? 'save', ref: { kind: 'definition', id: 'episode_writer', revision: request.revision ?? 1, digest: request.digest ?? 'a'.repeat(64) }, state: 'draft', headRevision: 1, activationRevision: 0, enabled: false, ...patch }; }
beforeEach(() => { current = { ...identity }; memory = new Map(); });
describe('member conversation tool configuration', () => {
  it('preserves an explicit empty tool list and bounded step limit', () => {
    expect(teamConversationPolicySchema.parse({ toolIds: [], maxSteps: 1 })).toEqual({ toolIds: [], maxSteps: 1 });
    const allowed = MEMBER_CONVERSATION_TOOLS.map(tool => tool.id);
    expect(teamConversationPolicySchema.parse({ toolIds: allowed, maxSteps: 6 }).toolIds).toEqual(allowed);
  });
  it('rejects arbitrary production operations, repeated tools and attempts to extend the execution limit', () => {
    for (const value of [
      { toolIds: ['drama.media.image.create'], maxSteps: 6 },
      { toolIds: ['current_object_read', 'current_object_read'], maxSteps: 6 },
      { toolIds: [], maxSteps: 0 }, { toolIds: [], maxSteps: 7 }, { toolIds: [], maxSteps: 2.5 },
      { toolIds: [], maxSteps: 6, allResources: true },
    ]) expect(teamConversationPolicySchema.safeParse(value).success).toBe(false);
  });
});

describe('workspace knowledge policy limits', () => {
  it('keeps legacy disabled and only accepts bounded explicit workspace references', () => {
    expect(teamKnowledgePolicySchema.parse({ mode: 'disabled' })).toEqual({ mode: 'disabled' });
    expect(teamKnowledgePolicySchema.parse({ mode: 'confirmed_workspace', maxEntries: 3, maxCharacters: 12000 }).mode).toBe('confirmed_workspace');
    for (const value of [{ mode: 'live' }, { mode: 'confirmed_workspace', maxEntries: 4 }, { mode: 'confirmed_workspace', maxCharacters: 12001 }, { mode: 'confirmed_workspace', entryIds: ['private'] }]) expect(teamKnowledgePolicySchema.safeParse(value).success).toBe(false);
  });
});
describe('creative team original maintenance identity', () => {
  it('persists the exact operation before the first POST and keeps it recoverable after response loss', async () => {
    const request = vi.fn(async (method: string, _path: string, body?: unknown): Promise<unknown> => {
      if (method === 'POST') { const original = client.operations()[0]; expect(original.request).toEqual(body); expect(original.state).toBe('pending'); throw new OrafoApiError(0, { code: 'network', message: 'lost' }); }
      return receipt(client.operations()[0].request);
    });
    const client = new CreativeTeamClient(identity, { current: () => current, storage: store, http: { request: request as never } });
    await expect(client.mutate('definition', 'episode_writer', '/documents', { kind: 'definition', key: 'episode_writer', expectedRevision: 0, document: { professionalPrompt: '原专业稿' } })).rejects.toThrow('lost');
    const original = client.operations()[0]; expect(original.state).toBe('unknown');
    await expect(client.mutate('definition', 'episode_writer', '/documents', {})).rejects.toThrow('原操作');
    await client.recover(original);
    expect(request.mock.calls.map(row => row[0])).toEqual(['POST', 'GET']);
    expect(request.mock.calls[1][1]).toBe(`${CREATIVE_TEAM_BASE}/commands/${original.commandId}`);
    expect(client.operations()[0].state).toBe('confirmed');
  });
  it.each(['throws', 'drops', 'alters'] as const)('refuses dispatch if journal storage %s the original identity', async fault => {
    const request = vi.fn();
    const bad = { ...store, setItem: (key: string, value: string) => { if (fault === 'throws') throw new Error('quota'); if (fault === 'alters') store.setItem(key, value.replace('episode_writer', 'other-writer')); } };
    const client = new CreativeTeamClient(identity, { current: () => current, storage: bad, http: { request } });
    await expect(client.mutate('definition', 'episode_writer', '/documents', { kind: 'definition', key: 'episode_writer' })).rejects.toThrow('没有发送');
    expect(request).not.toHaveBeenCalled();
  });
  it('preserves the original draft CAS and full prompt across identity switches, without another account seeing it', () => {
    const a = new CreativeTeamClient(identity, { current: () => current, storage: store });
    a.saveDraft('definition', 'episode_writer', 3, '长专业稿\n原工具与上下文\n最后一行');
    current = { userId: 'maintainer-B', workspaceId: identity.workspaceId };
    expect(() => a.draft('definition', 'episode_writer')).toThrow('身份');
    const b = new CreativeTeamClient(current, { current: () => current, storage: store }); expect(b.draft('definition', 'episode_writer')).toBeNull();
    current = { ...identity }; expect(a.draft('definition', 'episode_writer')).toMatchObject({ baseRevision: 3, text: '长专业稿\n原工具与上下文\n最后一行' });
  });
  it('clears only the exact acknowledged draft revision, preserving a later identical-text draft', () => {
    const client = new CreativeTeamClient(identity, { current: () => current, storage: store });
    const original = client.saveDraft('definition', 'episode_writer', 3, '同文草稿');
    const later = client.saveDraft('definition', 'episode_writer', 4, '同文草稿');
    expect(client.clearDraft(original)).toBe(false); expect(client.draft('definition', 'episode_writer')?.serial).toBe(later.serial);
    expect(client.clearDraft(later)).toBe(true); expect(client.draft('definition', 'episode_writer')).toBeNull();
  });
  it('does not project a late acknowledgement into a new identity, leaving the original command for GET recovery', async () => {
    const pending = deferred<unknown>(); let original: Record<string, unknown> = {};
    const request = vi.fn(async (method: string, _path: string, body?: unknown) => { if (method === 'POST') { original = body as Record<string, unknown>; return pending.promise; } return receipt(original); });
    const client = new CreativeTeamClient(identity, { current: () => current, storage: store, http: { request: request as never } });
    const work = client.mutate('definition', 'episode_writer', '/documents', { kind: 'definition', key: 'episode_writer' });
    current = { userId: 'next', workspaceId: 'studio-next' }; pending.resolve(receipt(original)); await expect(work).rejects.toThrow('身份');
    current = { ...identity }; expect(client.operations()[0].state).toBe('pending'); await client.recover(client.operations()[0]); expect(request).toHaveBeenCalledTimes(2);
  });
  it('keeps not-found recovery unknown and never sends a replacement operation', async () => {
    const request = vi.fn(async () => { throw new OrafoApiError(0, { code: 'network', message: 'lost' }); });
    const client = new CreativeTeamClient(identity, { current: () => current, storage: store, http: { request } });
    await expect(client.mutate('definition', 'episode_writer', '/documents', { kind: 'definition', key: 'episode_writer' })).rejects.toThrow();
    request.mockImplementation(async () => { throw new OrafoApiError(404, { code: 'not_found', message: 'not observed' }); });
    await expect(client.recover(client.operations()[0])).rejects.toThrow('not observed'); expect(client.operations()[0].state).toBe('unknown');
    expect(request.mock.calls).toHaveLength(2);
  });
  it('preserves a CAS-conflicting draft and requires a separate explicit future submission', async () => {
    const request = vi.fn(async () => { throw new OrafoApiError(409, { code: 'conflict', message: '新修订冲突' }); });
    const client = new CreativeTeamClient(identity, { current: () => current, storage: store, http: { request } });
    const draft = client.saveDraft('definition', 'episode_writer', 2, '仍可读的原稿');
    await expect(client.mutate('definition', 'episode_writer', '/documents', { kind: 'definition', key: 'episode_writer', expectedRevision: draft.baseRevision, document: {} })).rejects.toThrow('冲突');
    expect(client.draft('definition', 'episode_writer')).toEqual(draft); expect(client.operations()[0].state).toBe('rejected'); expect(request).toHaveBeenCalledOnce();
  });
  it('rejects a wrong action/ref receipt while retaining the exact original ID', async () => {
    const request = vi.fn(async (_m: string, _p: string, body?: unknown) => receipt(body as Record<string, unknown>, { action: 'activate' }));
    const client = new CreativeTeamClient(identity, { current: () => current, storage: store, http: { request: request as never } });
    await expect(client.mutate('definition', 'episode_writer', '/documents', { kind: 'definition', key: 'episode_writer' })).rejects.toThrow('回执');
    expect(client.operations()[0].state).toBe('unknown');
  });
  it('keeps a failed structural/stage check as its true original report, not executable success', async () => {
    const report = { valid: true, executable: false, issues: [{ code: 'adapter_missing', path: 'roleId', message: '尚未接入' }] };
    const request = vi.fn(async (_m: string, _p: string, body?: unknown) => receipt(body as Record<string, unknown>, { report }));
    const client = new CreativeTeamClient(identity, { current: () => current, storage: store, http: { request: request as never } });
    const result = await client.mutate<Record<string, unknown>>('definition', 'episode_writer', '/documents/definition/episode_writer/actions', { action: 'stage', revision: 1, digest: 'a'.repeat(64), expectedActivationRevision: 0 });
    expect(result.value.report).toEqual(report); expect(result.operation.state).toBe('confirmed'); expect(request).toHaveBeenCalledOnce();
  });
  it('treats preview as a zero-model read and refuses a reply claiming a model was called', () => {
    const preview = { kind: 'definition', key: 'episode_writer', digest: 'a'.repeat(64), report: { valid: true, executable: true, issues: [] }, publicPolicy: '固定政策', professionalPrompt: '专业段', taskTypes: ['episode.revise'], operationIds: [], modelCalled: false, evidence: '固定合成输入' };
    expect(parseTeamPreview(preview).modelCalled).toBe(false); expect(() => parseTeamPreview({ ...preview, modelCalled: true })).toThrow('回执');
  });
  it('rejects another workspace, kind or key document instead of displaying it under the chosen role', () => {
    const value = { kind: 'definition', key: 'episode_writer', workspaceId: identity.workspaceId, headRevision: 0, activationRevision: 0, activeRef: null, enabled: false, versions: [], coverage: 'all' };
    expect(parseTeamDocument(value, identity, 'definition', 'episode_writer').headRevision).toBe(0);
    for (const patch of [{ workspaceId: 'other' }, { key: 'script_reviewer' }, { kind: 'recipe' }]) expect(() => parseTeamDocument({ ...value, ...patch }, identity, 'definition', 'episode_writer')).toThrow('回执');
    expect(teamJSON({ b: 2, a: 1 })).toBe(teamJSON({ a: 1, b: 2 }));
  });
});

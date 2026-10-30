import { describe, expect, it, vi } from 'vitest';
import { OrafoApiError, type Http } from './http';
import { PersonalAgentRuntimeClient, type PersonalConversationDetail, type PersonalTurn } from './personal-agent-runtime';

const ROOT = '/runtime/personal/conversations';
const C = '11111111-1111-4111-8111-111111111111';
const T = '22222222-2222-4222-8222-222222222222';
const R = '33333333-3333-4333-8333-333333333333';
const NOW = '2026-10-28T00:00:00Z';
const head = (personaId = 'episode_writer') => ({ id: C, title: '这一集的创作讨论', revision: 1, createdAt: NOW, updatedAt: NOW, personaId });
function pointers() {
  const data = new Map<string, string>();
  return { data, getItem: (key: string) => data.get(key) ?? null, setItem: (key: string, value: string) => { data.set(key, value); }, removeItem: (key: string) => { data.delete(key); } };
}
function setup() {
  let saved: PersonalConversationDetail | null = null;
  let loseMessage = false;
  const request = vi.fn(async (method: string, path: string, raw?: unknown): Promise<unknown> => {
    const url = new URL(path, 'http://test.local'), body = raw as Record<string, unknown>;
    if (url.pathname === ROOT && method === 'GET') return { q: url.searchParams.get('q') ?? '', personaId: url.searchParams.get('personaId'), memberConversationsVersion: 1, conversations: saved ? [saved.conversation] : [] };
    if (path === ROOT && method === 'POST') {
      saved = { conversation: head(body.personaId as string), turns: [] };
      return { conversation: saved.conversation };
    }
    if (path === `${ROOT}/${C}` && method === 'GET') {
      if (!saved) throw new OrafoApiError(404, { code: 'not_found', message: '原对话未找到' });
      return structuredClone(saved);
    }
    if (path.split('?')[0] === `${ROOT}/${C}/read-state`) {
      return { readState: null, tip: null };
    }
    if (path === `${ROOT}/${C}/messages` && method === 'POST') {
      const turn: PersonalTurn = { id: body.id as string, historyOrder: String(saved!.turns.length + 1), text: body.text as string, run: { id: body.runId as string, state: 'succeeded', planRevision: 1, scope: {}, createdAt: NOW, updatedAt: NOW, result: { text: '已核对这一集的上下文。' }, personalAgent: { useMemories: false, profileRevision: 0, memoryRevisions: {}, memberPersonaId: saved!.conversation.personaId, memberDefinitionRef: { kind: 'definition', id: saved!.conversation.personaId!, revision: 1, digest: 'a'.repeat(64) }, memberPolicy: { toolIds: ['project_list'], maxSteps: 6 } } }, createdAt: NOW, proposals: [] };
      saved!.turns.push(turn);
      if (loseMessage) { loseMessage = false; throw new TypeError('response lost'); }
      return { turn };
    }
    if (path.endsWith('/inputs')) return { inputs: [] };
    throw new Error(`Unexpected request ${method} ${path}`);
  });
  return { request, http: { request } as Pick<Http, 'request'>, loseNextMessage: () => { loseMessage = true; }, setSaved: (value: PersonalConversationDetail) => { saved = value; } };
}
function member(backend: ReturnType<typeof setup>, storage = pointers(), personaId = 'episode_writer') {
  const ids = [C, T, R];
  const client = new PersonalAgentRuntimeClient('authority:epoch:workspace:actor', backend.http, { storage, personaId, id: () => ids.shift() ?? crypto.randomUUID() });
  return client;
}

describe('member-bound durable conversations', () => {
  it('refuses all member writes when an older server ignores the member filter and returns an empty list', async () => {
    const backend = setup();
    backend.request.mockResolvedValue({ conversations: [] });
    const client = member(backend);
    await client.initialize();
    expect(client.getSnapshot().error).toContain('尚未支持');
    await expect(client.newConversation()).rejects.toThrow('尚未支持');
    await expect(client.send({ text: '讨论下一步' })).rejects.toThrow('尚未支持');
    expect(backend.request.mock.calls.every(([method]) => method === 'GET')).toBe(true);
    client.dispose();
  });
  it('binds member discovery, creation and multi-turn history without personal memory', async () => {
    const backend = setup(), client = member(backend);
    await client.initialize();
    expect(backend.request.mock.calls[0][1]).toBe(`${ROOT}?personaId=episode_writer`);
    await client.send({ text: '先检查人物动机。', useMemories: true });
    expect(backend.request.mock.calls.find(([method, path]) => method === 'POST' && path === ROOT)?.[2]).toEqual({ id: C, personaId: 'episode_writer' });
    expect(backend.request.mock.calls.find(([method, path]) => method === 'POST' && path.endsWith('/messages'))?.[2]).toMatchObject({ id: T, runId: R, useMemories: false });
    await client.send({ text: '沿刚才的结论继续核对对白。' });
    await client.refresh();
    expect(client.getSnapshot().detail?.turns.map(turn => turn.text)).toEqual(['先检查人物动机。', '沿刚才的结论继续核对对白。']);
    await client.searchConversations('人物动机');
    const search = backend.request.mock.calls.at(-1)![1];
    expect(new URL(search, 'http://test').searchParams.get('personaId')).toBe('episode_writer');
    expect(new URL(search, 'http://test').searchParams.get('q')).toBe('人物动机');
    client.dispose();
  });

  it('rejects a list or detail returned for a different member before displaying its private turns', async () => {
    const backend = setup();
    backend.setSaved({ conversation: head('director'), turns: [] });
    const client = member(backend);
    await client.initialize();
    expect(client.getSnapshot()).toMatchObject({ conversations: [], detail: null });
    expect(client.getSnapshot().error).toContain('不属于当前成员');
    await client.openConversation(C);
    expect(client.getSnapshot().detail).toBeNull();
    await expect(client.send({ text: '续聊' })).rejects.toThrow('尚未核对');
    expect(backend.request.mock.calls.filter(([method]) => method === 'POST')).toHaveLength(0);
    client.dispose();
  });

  it('recovers the original accepted message after response loss using GET and never sends it twice', async () => {
    const backend = setup(), storage = pointers(), client = member(backend, storage);
    await client.initialize(); backend.loseNextMessage();
    await client.send({ text: '逐步核对当前这一集。' });
    expect(client.getSnapshot().detail?.turns[0]).toMatchObject({ id: T, run: { id: R }, text: '逐步核对当前这一集。' });
    expect(client.getSnapshot().unknownSubmission).toBeNull();
    expect(backend.request.mock.calls.filter(([method, path]) => method === 'POST' && path.endsWith('/messages'))).toHaveLength(1);
    expect([...storage.data.values()].join('')).not.toContain('逐步核对');
    client.dispose();
    const reopened = member(backend, storage);
    await reopened.initialize();
    expect(reopened.getSnapshot().detail?.turns[0].run.id).toBe(R);
    expect(backend.request.mock.calls.filter(([method, path]) => method === 'POST' && path.endsWith('/messages'))).toHaveLength(1);
    reopened.dispose();
  });

  it('rejects a member history turn with a substituted role definition or an unregistered tool', async () => {
    for (const tamper of ['role', 'tool'] as const) {
      const backend = setup(), client = member(backend);
      await client.initialize(); await client.send({ text: '核对角色配置' });
      const changed = structuredClone(client.getSnapshot().detail!);
      if (tamper === 'role') changed.turns[0].run.personalAgent!.memberDefinitionRef!.id = 'director';
      else changed.turns[0].run.personalAgent!.memberPolicy!.toolIds = ['arbitrary_shell'];
      backend.setSaved(changed); client.dispose();
      const reopened = member(backend);
      await reopened.initialize();
      expect(reopened.getSnapshot().detail).toBeNull();
      expect(reopened.getSnapshot().error).toContain('成员配置无法核对');
      reopened.dispose();
    }
  });

  it('keeps current conversation pointers separate for every member and the personal assistant', async () => {
    const backend = setup(), storage = pointers(), writer = member(backend, storage);
    await writer.initialize(); await writer.newConversation(); writer.dispose();
    expect([...storage.data.keys()]).toEqual(['orafo:personal-runtime:v1:authority:epoch:workspace:actor:member:episode_writer']);
    const director = member(backend, storage, 'director');
    expect(director.getSnapshot().currentConversationId).toBeNull();
    const personal = new PersonalAgentRuntimeClient('authority:epoch:workspace:actor', backend.http, { storage });
    expect(personal.getSnapshot().currentConversationId).toBeNull();
    director.dispose(); personal.dispose();
  });

  it('never issues personal-private delete, fork, or /personal-agent mutating HTTP', async () => {
    const backend = setup(), client = member(backend);
    await client.initialize();
    await client.send({ text: '只讨论成员范围。', useMemories: true });
    const writesBefore = backend.request.mock.calls.filter(([method]) => method !== 'GET').length;
    await expect(client.deleteConversation(C)).rejects.toThrow(/成员对话/);
    await expect(client.forkConversation(T)).rejects.toThrow(/成员对话/);
    const mutating = backend.request.mock.calls.filter(([method, path]) => {
      if (method === 'GET') return false;
      const p = String(path);
      return method === 'DELETE' || p.endsWith('/forks') || p.includes('/personal-agent/');
    });
    expect(mutating).toHaveLength(0);
    expect(backend.request.mock.calls.filter(([method]) => method !== 'GET').length).toBe(writesBefore);
    // Member send may POST conversation/messages, but never personal profile/memory CRUD.
    expect(backend.request.mock.calls.some(([, path]) => String(path).includes('/personal-agent/'))).toBe(false);
    client.dispose();
  });

});

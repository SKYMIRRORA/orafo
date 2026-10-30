import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AGENT_MEDIA_BASE, agentMediaScopeKey, DeveloperAgentMediaClient, type AgentMediaDraft, type AgentMediaOperation, type AgentMediaPolicy, type AgentMediaScope } from './developer-agent-media';
import { OrafoApiError } from './http';

const id = (n: number) => `00000000-0000-4000-8000-${n.toString().padStart(12, '0')}`;
const scope: AgentMediaScope = { userId: id(1), workspaceId: id(2), projectId: id(3), branchId: id(4), targetId: id(5), personaId: 'art' };
const ref = { kind: 'definition' as const, id: 'art', revision: 2, digest: 'a'.repeat(64) };
const policy = (): AgentMediaPolicy => ({ personaId: 'art', definitionRef: ref, enabled: true, limits: { maxImages: 1, maxSpeechCharacters: 0, maxVideoSeconds: 0, maxDurationSeconds: 600 }, capabilities: [{ modality: 'image', operationId: 'drama.media.image.create', configured: true, enabled: true, reason: '', model: 'qwen-image-3.0-pro', parameters: { size: { options: ['1024x1024'], default: '1024x1024' } } }] });
const input = { expectedRevision: 7, modality: 'image' as const, goal: '请生成角色图', size: '1024x1024' };
const prepared = (body: Record<string, unknown>) => ({ kind: 'agent_media/v1', commandId: body.commandId, runId: body.runId, inputDigest: 'b'.repeat(64), quoteDigest: 'c'.repeat(64), definitionRef: ref, model: 'qwen-image-3.0-pro', configurationId: 'fixed-original-route', quote: { version: 'actual-price-version', sku: 'image.qwen', model: 'qwen-image-3.0-pro', credits: 28 }, request: { id: body.runId, projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId, modality: 'image', goal: '实际冻结来源正文与专业规则', size: body.size, budget: { maxSteps: 1, maxImages: 1 } } });
const execution = (operation: AgentMediaOperation) => ({ run: { id: operation.runId, state: 'succeeded', planRevision: 1, modality: 'image' as const, scope: { projectId: scope.projectId, branchId: scope.branchId, objectIds: [scope.targetId] } }, files: [{ assetId: id(80), takeId: id(81), mimeType: 'image/png', sha256: 'd'.repeat(64), size: 100, width: 64, height: 64 }] });
let memory: Map<string, string>, current: AgentMediaScope | null;
const storage = { getItem: (key: string) => memory.get(key) ?? null, setItem: (key: string, value: string) => { memory.set(key, value); } };
beforeEach(() => { memory = new Map(); current = { ...scope }; });

describe('developer media original identities and exact fee confirmation', () => {
  it('journals only identity summaries before each single POST and returns original real-file metadata', async () => {
    const http = vi.fn(async (method: string, path: string, body?: unknown): Promise<unknown> => {
      if (method === 'GET') return policy();
      const operation = client.operations().at(-1)!; expect(['preparing', 'admitting']).toContain(operation.state);
      if (path.endsWith('/prepare')) { expect(operation.commandId).toBe((body as Record<string, unknown>).commandId); expect(body).toMatchObject({ schemaVersion: 1, kind: 'agent_media/v1' }); return prepared(body as Record<string, unknown>); }
      expect(path).toBe(`${AGENT_MEDIA_BASE}/admit?projectId=${scope.projectId}&branchId=${scope.branchId}`);
      expect(body).toEqual({ prepareCommandId: operation.commandId, inputDigest: 'b'.repeat(64), quoteDigest: 'c'.repeat(64) }); return { run: execution(operation).run };
    });
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage });
    const value = await client.prepare(input, policy()); expect(value.quote.credits).toBe(28);
    expect([...memory.values()].join('')).not.toContain('实际冻结来源正文'); expect([...memory.values()].join('')).not.toContain('请生成角色图');
    expect(client.operations()[0]).toMatchObject({ commandId: value.commandId, runId: value.runId, sourceRevision: 7, quote: value.quote, state: 'prepared' });
    await client.admit(value); expect(client.operations()[0].state).toBe('accepted');
    await expect(client.admit(value)).rejects.toThrow('原媒体'); expect(http.mock.calls.filter(row => row[0] === 'POST')).toHaveLength(2);
    http.mockImplementation(async () => execution(client.operations()[0]));
    expect((await client.readRun(client.operations()[0])).files[0].mimeType).toBe('image/png'); expect(http.mock.calls.at(-1)?.[0]).toBe('GET');
  });
  it.each(['prepare', 'admit'] as const)('recovers a lost %s response only through the original GET; no second POST', async phase => {
    const http = vi.fn(async (method: string, path: string, body?: unknown): Promise<unknown> => {
      if (path.includes('/policy?')) return policy();
      if (method === 'POST' && (phase === 'prepare' || path.includes('/admit?'))) throw new OrafoApiError(0, { code: 'network', message: 'response lost' });
      return prepared(body as Record<string, unknown>);
    });
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage });
    if (phase === 'prepare') await expect(client.prepare(input, policy())).rejects.toThrow('原媒体');
    else await expect(client.admit(await client.prepare(input, policy()))).rejects.toThrow('原媒体');
    const original = client.operations()[0], posts = http.mock.calls.filter(row => row[0] === 'POST').length;
    await expect(client.prepare(input, policy())).rejects.toThrow('原媒体');
    http.mockImplementation(async () => phase === 'prepare' ? prepared({ commandId: original.commandId, runId: original.runId, size: input.size }) : execution(original));
    const recovered = await client.recover(original); expect(recovered.prepared?.commandId ?? recovered.execution?.run.id).toBe(phase === 'prepare' ? original.commandId : original.runId);
    expect(http.mock.calls.at(-1)?.[0]).toBe('GET'); expect(http.mock.calls.filter(row => row[0] === 'POST')).toHaveLength(posts);
  });
  it('keeps not-found recovery unresolved and refuses a replacement identity', async () => {
    const http = vi.fn(async (method: string): Promise<unknown> => { if (method === 'GET') return policy(); throw new Error('lost'); });
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage });
    await expect(client.prepare(input, policy())).rejects.toThrow(); const original = client.operations()[0];
    http.mockImplementation(async () => { throw new OrafoApiError(404, { code: 'not_found', message: 'not yet visible' }); });
    await expect(client.recover(original)).rejects.toThrow('原媒体'); expect(client.operations()[0].state).toBe('prepare_unknown');
    await expect(client.prepare(input, policy())).rejects.toThrow('原媒体'); expect(http).toHaveBeenCalledTimes(3);
  });
  it.each(['throws', 'drops', 'alters'] as const)('does not send when the identity journal %s a write', async mode => {
    const http = vi.fn(async (_method: string) => policy());
    const broken = { ...storage, setItem: (key: string, value: string) => { if (mode === 'throws') throw Error('quota'); if (mode === 'alters') storage.setItem(key, value.replace('preparing', 'prepared')); } };
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage: broken });
    await expect(client.prepare(input, policy())).rejects.toThrow(); expect(http.mock.calls.every(row => row[0] === 'GET')).toBe(true);
  });
  it('rejects changed quote/model/source-scope receipts before any admit', async () => {
    const http = vi.fn(async (method: string, _path: string, body?: unknown) => method === 'GET' ? policy() : prepared(body as Record<string, unknown>));
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage });
    const value = await client.prepare(input, policy());
    for (const changed of [{ ...value, quoteDigest: 'e'.repeat(64) }, { ...value, quote: { ...value.quote, credits: 1 } }, { ...value, request: { ...value.request, targetObjectId: id(99) } }]) await expect(client.admit(changed)).rejects.toThrow('回执');
    expect(http.mock.calls.filter(row => row[0] === 'POST')).toHaveLength(1);
  });
  it('does not silently adopt a new active revision or provider route', async () => {
    for (const changed of [{ ...policy(), definitionRef: { ...ref, revision: 3 } }, { ...policy(), capabilities: [{ ...policy().capabilities[0], model: 'different-route' }] }]) {
      const http = vi.fn(async (_method: string) => changed);
      const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage });
      await expect(client.prepare(input, policy())).rejects.toThrow('已变化'); expect(http.mock.calls.every(row => row[0] === 'GET')).toBe(true);
    }
  });
  it('requires fresh developer authority and keeps separate local drafts on denial', async () => {
    const http = vi.fn();
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => false, http: { request: http as never }, storage });
    const draft: AgentMediaDraft = { goal: '未发送的要求', size: '', voice: '', language: 'Chinese', sampleRate: '', format: '', videoMode: 'text', durationSeconds: '', resolution: '', ratio: '', referenceAssetIds: [] };
    client.saveDraft('image', draft); await expect(client.prepare(input, policy())).rejects.toThrow('权限'); expect(client.draft('image')).toEqual(draft); expect(http).not.toHaveBeenCalled();
    current = { ...scope, userId: id(40) }; expect(() => client.draft('image')).toThrow('已变化');
  });
  it('does not apply a late prepared response to another account', async () => {
    let resolve!: (value: unknown) => void, body: Record<string, unknown> = {};
    const response = new Promise(done => { resolve = done; });
    const http = vi.fn(async (method: string, _path: string, request?: unknown) => { if (method === 'GET') return policy(); body = request as Record<string, unknown>; return response; });
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage });
    const work = client.prepare(input, policy()); await vi.waitFor(() => expect(http).toHaveBeenCalledTimes(2)); current = { ...scope, userId: id(41) }; resolve(prepared(body)); await expect(work).rejects.toThrow('已变化');
    current = { ...scope }; expect(client.operations()[0].state).toBe('preparing'); expect(http.mock.calls.filter(row => row[0] === 'POST')).toHaveLength(1);
  });
  it('rejects another target or media type in original files instead of displaying it', async () => {
    const http = vi.fn(async (method: string, _path: string, body?: unknown): Promise<unknown> => method === 'GET' ? policy() : prepared(body as Record<string, unknown>));
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage }); await client.prepare(input, policy()); const original = client.operations()[0];
    for (const file of [{ ...execution(original).files[0], entityId: id(99) }, { ...execution(original).files[0], mimeType: 'video/mp4' }]) { http.mockImplementation(async () => ({ ...execution(original), files: [file] })); await expect(client.readRun(original)).rejects.toThrow('回执'); }
  });
  it('retrieves only an existing provider ticket and recovers a lost control response through the original message ID', async () => {
    const http = vi.fn(async (method: string, path: string, body?: unknown): Promise<unknown> => path.includes('/policy?') ? policy() : method === 'POST' ? prepared(body as Record<string, unknown>) : null);
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage });
    await client.prepare(input, policy()); const original = client.operations()[0];
    const accepted = { ...execution(original), run: { ...execution(original).run, state: 'waiting_input', planRevision: 2 }, files: [], retrievalAvailable: true };
    let messageId = '';
    http.mockImplementation(async (method, path, body) => {
      if (method === 'POST') { const stored = client.operations()[0].retrieval!; expect(stored.state).toBe('submitting'); expect(body).toEqual({ messageId: stored.messageId, kind: 'resume', expectedPlanRevision: 2 }); expect(path).toBe(`/runtime/runs/${original.runId}/inputs`); messageId = stored.messageId; throw new OrafoApiError(0, { code: 'network', message: 'lost control response' }); }
      if (path.endsWith('/inputs')) return { inputs: [{ messageId, runId: original.runId, kind: 'resume', expectedPlanRevision: 2, receipt: 'applied' }] };
      return { ...execution(original), run: { ...execution(original).run, planRevision: 3 }, retrievalAvailable: false };
    });
    await expect(client.retrieve(original, accepted)).rejects.toThrow('原媒体'); expect(client.operations()[0].retrieval).toMatchObject({ messageId, state: 'unknown', expectedPlanRevision: 2 });
    const before = http.mock.calls.filter(row => row[0] === 'POST').length;
    expect((await client.retrieve(original, accepted)).files).toHaveLength(1); expect(client.operations()[0].retrieval?.state).toBe('applied');
    expect(http.mock.calls.filter(row => row[0] === 'POST')).toHaveLength(before);
  });
  it('never resumes a ticketless unknown run and never replaces an unresolved retrieval message', async () => {
    const http = vi.fn(async (method: string, path: string, body?: unknown): Promise<unknown> => path.includes('/policy?') ? policy() : prepared(body as Record<string, unknown>));
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage }); await client.prepare(input, policy()); const original = client.operations()[0];
    const accepted = { ...execution(original), retrievalAvailable: false };
    await expect(client.retrieve(original, accepted)).rejects.toThrow('没有可取回'); expect(http.mock.calls.filter(row => row[0] === 'POST')).toHaveLength(1);
    http.mockImplementation(async (method) => { if (method === 'POST') throw Error('lost'); return { inputs: null }; });
    await expect(client.retrieve(original, { ...accepted, retrievalAvailable: true })).rejects.toThrow('原媒体');
    const retrieval = client.operations()[0].retrieval!, count = http.mock.calls.filter(row => row[0] === 'POST').length;
    await expect(client.retrieve(original, { ...accepted, run: { ...accepted.run, planRevision: 5 }, retrievalAvailable: true })).rejects.toThrow('原媒体');
    expect(client.operations()[0].retrieval).toEqual(retrieval); expect(http.mock.calls.filter(row => row[0] === 'POST')).toHaveLength(count);
  });
  it('requires a newer original plan revision and another explicit action for a later ticket poll', async () => {
    const http = vi.fn(async (_method: string, path: string, body?: unknown): Promise<unknown> => path.includes('/policy?') ? policy() : prepared(body as Record<string, unknown>));
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage }); await client.prepare(input, policy()); const original = client.operations()[0];
    const first = { ...execution(original), run: { ...execution(original).run, state: 'waiting_input', planRevision: 2 }, files: [], retrievalAvailable: true };
    http.mockImplementation(async (method, path, body) => {
      const control = client.operations()[0].retrieval!;
      if (method === 'POST') return { ...(body as object), runId: original.runId, receipt: 'applied' };
      if (path.endsWith('/inputs')) return { inputs: [{ messageId: control.messageId, runId: original.runId, kind: 'resume', expectedPlanRevision: control.expectedPlanRevision, receipt: 'applied' }] };
      return { ...first, run: { ...first.run, planRevision: control.expectedPlanRevision + 1 } };
    });
    const newer = await client.retrieve(original, first), firstId = client.operations()[0].retrieval!.messageId;
    await client.retrieve(original, first); expect(client.operations()[0].retrieval!.messageId).toBe(firstId);
    await client.retrieve(original, newer); expect(client.operations()[0].retrieval!.messageId).not.toBe(firstId);
    expect(http.mock.calls.filter(row => row[0] === 'POST' && row[1].endsWith('/inputs'))).toHaveLength(2);
  });
  it('preserves the original operation and draft when a read is forbidden', async () => {
    const onDenied = vi.fn(), http = vi.fn(async (method: string, _path: string, body?: unknown): Promise<unknown> => method === 'GET' ? policy() : prepared(body as Record<string, unknown>));
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage, onDenied }); await client.prepare(input, policy());
    const original = client.operations()[0], before = [...memory.values()]; http.mockImplementation(async () => { throw new OrafoApiError(403, { code: 'forbidden', message: 'revoked' }); });
    await expect(client.recover(original)).rejects.toThrow('revoked'); expect(onDenied).toHaveBeenCalledOnce(); expect([...memory.values()]).toEqual(before); expect(client.operations()[0]).toEqual(original);
  });
  it('reconciles a received resume receipt during GET polling without dispatching another control', async () => {
    const http = vi.fn(async (method: string, path: string, body?: unknown): Promise<unknown> => path.includes('/policy?') ? policy() : prepared(body as Record<string, unknown>));
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage }); await client.prepare(input, policy()); const original = client.operations()[0];
    const waiting = { ...execution(original), run: { ...execution(original).run, state: 'waiting_input', planRevision: 2 }, files: [], retrievalAvailable: true }; let applied = false;
    http.mockImplementation(async (method, path, body) => {
      if (method === 'POST') return { ...(body as object), runId: original.runId, receipt: 'received' };
      if (path.endsWith('/inputs')) { const prior = client.operations()[0].retrieval!; return { inputs: [{ ...prior, runId: original.runId, kind: 'resume', receipt: applied ? 'applied' : 'received' }] }; }
      return applied ? execution(original) : waiting;
    });
    await client.retrieve(original, waiting); expect(client.operations()[0].retrieval?.state).toBe('accepted'); const posts = http.mock.calls.filter(row => row[0] === 'POST').length;
    applied = true; expect((await client.readRun(original)).files).toHaveLength(1); expect(client.operations()[0].retrieval?.state).toBe('applied'); expect(http.mock.calls.filter(row => row[0] === 'POST')).toHaveLength(posts);
  });
  it('retains ticketless unknown Run identities when old completed journal summaries are pruned', async () => {
    const key = agentMediaScopeKey(scope), unknown: AgentMediaOperation = { commandId: id(1000), runId: id(2000), modality: 'image', sourceRevision: 1, state: 'accepted', createdAt: '2026-10-25T00:00:00Z', runState: 'interrupted', fileProduced: false };
    const complete = Array.from({ length: 151 }, (_, index) => ({ ...unknown, commandId: id(1001 + index), runId: id(2001 + index), runState: 'succeeded', fileProduced: true }));
    memory.set(`orafo:developer-agent-media:v1:${key}`, JSON.stringify({ version: 1, scope: key, operations: [unknown, ...complete] }));
    const http = vi.fn(async (method: string, _path: string, body?: unknown): Promise<unknown> => method === 'GET' ? policy() : prepared(body as Record<string, unknown>));
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage });
    await client.prepare(input, policy()); expect(client.operations().some(row => row.runId === unknown.runId)).toBe(true); expect(client.operations().some(row => row.runId === complete[0].runId)).toBe(false); expect(client.operations()).toHaveLength(152);
    expect([...memory.values()].every(value => !value.includes('实际冻结来源正文'))).toBe(true);
  });
  it('sends pause/cancel inputs with the read plan revision and refuses finished runs (H-04)', async () => {
    const http = vi.fn(async (method: string, path: string, body?: unknown): Promise<unknown> => path.includes('/policy?') ? policy() : method === 'POST' && path.includes('/prepare') ? prepared(body as Record<string, unknown>) : null);
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage });
    await client.prepare(input, policy()); const original = client.operations()[0];
    const run = (state: string, planRevision?: number) => ({ id: original.runId, state, scope: { projectId: scope.projectId, branchId: scope.branchId }, ...(planRevision != null ? { planRevision } : {}) });
    http.mockImplementation(async (method, path, body) => {
      if (method === 'GET' && path === `/runtime/runs/${original.runId}`) return run('running', 3);
      if (method === 'POST' && path === `/runtime/runs/${original.runId}/inputs`) return { inputs: [body] };
      return {};
    });
    await expect(client.control(original, 'pause')).resolves.toBe(true);
    await expect(client.control(original, 'cancel')).resolves.toBe(true);
    const posts = http.mock.calls.filter(([method, path]) => method === 'POST' && String(path).endsWith('/inputs'));
    expect(posts).toHaveLength(2);
    expect(posts[0][2]).toMatchObject({ kind: 'pause', expectedPlanRevision: 3 });
    expect(posts[1][2]).toMatchObject({ kind: 'cancel', expectedPlanRevision: 3 });
    const beforeFinished = http.mock.calls.length;
    http.mockImplementation(async (method, path) => method === 'GET' && path === `/runtime/runs/${original.runId}` ? run('succeeded', 3) : {});
    await expect(client.control(original, 'cancel')).resolves.toBe(false);
    expect(http.mock.calls.slice(beforeFinished).every(row => row[0] === 'GET')).toBe(true);
  });
  it('refuses control when planRevision is missing (H-04)', async () => {
    const http = vi.fn(async (method: string, path: string, body?: unknown): Promise<unknown> => path.includes('/policy?') ? policy() : method === 'POST' ? prepared(body as Record<string, unknown>) : null);
    const client = new DeveloperAgentMediaClient(scope, { current: () => current, authorize: async () => true, http: { request: http as never }, storage });
    await client.prepare(input, policy()); const original = client.operations()[0];
    const beforeMissing = http.mock.calls.length;
    http.mockImplementation(async () => ({ id: original.runId, state: 'running', scope: { projectId: scope.projectId, branchId: scope.branchId } }));
    await expect(client.control(original, 'pause')).rejects.toThrow('回执');
    expect(http.mock.calls.slice(beforeMissing).every(row => row[0] === 'GET')).toBe(true);
    expect(http.mock.calls.slice(beforeMissing).some(row => row[0] === 'POST')).toBe(false);
  });

});

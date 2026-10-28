import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from './http';
import { activateSessionScope, clearSessionScope } from './session-scope';
import { DramaProjectMemoryClient, projectMemoryDigest } from './drama-project-memory';
import { DramaProjectKnowledgeClient, projectKnowledgeDigest } from './drama-project-knowledge';
import { DramaProductionClient, dramaLimits, type DramaScope } from './drama-production';
import { ids, snapshotFixture } from './fixtures';
import type { Session } from './types';

const uuid = (n: number) => `ab000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const sha = 'a'.repeat(64), actorA = uuid(1), actorB = uuid(2), workspace = uuid(3);
const scope: DramaScope = { workspaceId: workspace, userId: actorA, projectId: ids.project, branchId: ids.branch, targetId: ids.story };
const reference = { knowledgeId: uuid(8), revision: 1, documentDigest: sha, permissionRevision: 1, permissionDigest: sha };
const session = (actor: string, token = actor): Session => ({ role: 'owner', user: { id: actor, name: 'test author', role: 'owner' }, workspace: { id: workspace, name: 'test studio', role: 'owner' }, csrfToken: token });
function activate(actor = actorA, token = actor) { const value = session(actor, token); activateSessionScope(value); api.setCsrf(value.csrfToken); }
function storage() { const values = new Map<string, string>(); return { values, getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); } }; }
function deferred<T>() { let resolve!: (value: T) => void; const promise = new Promise<T>(yes => { resolve = yes; }); return { promise, resolve }; }
const json = (value: unknown, status = 200) => new Response(JSON.stringify(value), { status, headers: { 'Content-Type': 'application/json' } });
function pauseDigest() {
  const entered = deferred<void>(), released = deferred<void>(), original = crypto.subtle.digest.bind(crypto.subtle);
  vi.spyOn(crypto.subtle, 'digest').mockImplementationOnce(async (...args) => { entered.resolve(); await released.promise; return original(...args); });
  return { entered: entered.promise, release: () => released.resolve() };
}
type Kind = 'memory' | 'knowledge';
type PreviewRequest = { id: string; taskType: string; goal: string };
function contextClient(kind: Kind, local: ReturnType<typeof storage>) { return kind === 'memory' ? new DramaProjectMemoryClient(scope, { storage: local }) : new DramaProjectKnowledgeClient(scope, { storage: local }); }
function preview(client: ReturnType<typeof contextClient>, kind: Kind) { return kind === 'memory' ? (client as DramaProjectMemoryClient).preview('episode.draft', 'PRIVATE_ORIGINAL_GOAL') : (client as DramaProjectKnowledgeClient).preview('episode.draft', 'PRIVATE_ORIGINAL_GOAL', [reference]); }
async function previewResponse(kind: Kind, request: PreviewRequest) {
  if (kind === 'knowledge') return { projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId, taskType: request.taskType, queryDigest: await projectKnowledgeDigest(request.goal), usable: false, blockingCodes: ['SOURCE_REQUIRES_REVIEW'], selection: { schemaVersion: 1, pin: { id: request.id, digest: sha }, entries: [reference], inherited: false }, sources: [], caps: { maxEntries: 3, maxCharacters: 12000 }, createdAt: '2026-10-28T00:00:00Z' };
  const queryDigest = await projectMemoryDigest(request.goal);
  return { projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId, taskType: request.taskType, queryDigest, usable: true, blockingCodes: [], selection: { schemaVersion: 1, pin: { id: request.id, digest: sha }, scopeDigest: sha, entries: [], inherited: false }, retrieval: { id: request.id, schemaVersion: 1, kind: 'memory_retrieval', scope: { workspaceId: workspace, projectId: scope.projectId, branchId: scope.branchId, actorId: actorA, entityIds: [scope.targetId] }, request: { query: request.goal }, digest: sha, scopeDigest: sha, state: 'ready', selected: [], decisions: [], blockingCodes: [], filteredCounts: {}, payloadDeleted: false } };
}

afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); clearSessionScope(); api.setCsrf(null); });

describe('scoped clients preserve the original actor and original operation', () => {
  it.each<Kind>(['memory', 'knowledge'])('%s: a digest await cannot send A intent with B credentials', async kind => {
    activate(); const local = storage(), client = contextClient(kind, local), gate = pauseDigest();
    const fetcher = vi.fn(async () => json({ code: 'unexpected', message: 'must not send' }, 403)); vi.stubGlobal('fetch', fetcher);
    const outcome = preview(client, kind).catch(error => error);
    await gate.entered; activate(actorB); gate.release();
    expect(await outcome).toMatchObject({ code: 'auth_scope_changed' });
    expect(fetcher).not.toHaveBeenCalled(); expect(client.operations()).toEqual([]);
  });

  it.each<Kind>(['memory', 'knowledge'])('%s: late ACK stays pending, and returning A only GETs the same original ID', async kind => {
    activate(); const local = storage(), client = contextClient(kind, local), response = deferred<Response>(), received = deferred<void>();
    const calls: { method: string; path: string; actor: string | null }[] = []; let original!: PreviewRequest, saved: unknown, missing = false;
    const fetcher = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const method = init?.method ?? 'GET', path = String(input), actor = new Headers(init?.headers).get('X-ORAFO-Actor-ID'); calls.push({ method, path, actor });
      if (method === 'POST') { original = JSON.parse(String(init?.body)); saved = await previewResponse(kind, original); received.resolve(); return response.promise; }
      if (missing) return json({ code: 'not_found', message: 'original not yet found' }, 404);
      return json(saved);
    }); vi.stubGlobal('fetch', fetcher);
    const outcome = preview(client, kind).catch(error => error); await received.promise;
    expect(client.operations()[0]).toMatchObject({ id: original.id, state: 'pending' });
    activate(actorB); response.resolve(json(saved)); expect(await outcome).toMatchObject({ code: 'auth_scope_changed' });
    const operation = client.operations()[0]; expect(operation).toMatchObject({ id: original.id, state: 'pending' });
    expect([...local.values.values()].join('')).not.toContain('PRIVATE_ORIGINAL_GOAL');
    activate(actorA, 'A-return-1'); missing = true;
    await expect(client.recover(operation as never)).rejects.toMatchObject({ code: 'pending' });
    expect(client.operations()[0]).toMatchObject({ id: original.id, state: 'pending' }); missing = false;
    if (kind === 'memory') {
      // GET has succeeded, but its body is still undergoing asynchronous digest checks.
      const gate = pauseDigest(), recovering = client.recover(operation as never).catch(error => error);
      await gate.entered; activate(actorB, 'B-during-body-check'); gate.release();
      expect(await recovering).toMatchObject({ code: 'auth_scope_changed' });
      expect(client.operations()[0]).toMatchObject({ id: original.id, state: 'pending' });
      activate(actorA, 'A-return-2');
    }
    await client.recover(operation as never);
    expect(client.operations()[0]).toMatchObject({ id: original.id, state: 'accepted' });
    expect(calls.filter(call => call.method === 'POST')).toEqual([{ method: 'POST', path: `/api/v1/runtime/drama-agents/v1/${kind}-preview`, actor: actorA }]);
    expect(calls.slice(1).every(call => call.method === 'GET' && call.path.includes(`/memory-previews/${original.id}?`) || call.method === 'GET' && call.path.includes(`/knowledge-previews/${original.id}?`))).toBe(true);
    expect(calls.every(call => call.actor === actorA)).toBe(true);
  });

  it('Production: an accepted prepare with a late session error is recovered by its original GET after returning A', async () => {
    activate(); const local = storage(), client = new DramaProductionClient(scope, { storage: local }), response = deferred<Response>(), received = deferred<void>();
    const policy = { projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId, taskType: 'episode.draft', roleId: 'episode_writer', roleRevision: 1, available: true, policyDigest: sha, definitionSource: 'legacy_builtin', limits: { ...dramaLimits } };
    const calls: { method: string; path: string }[] = []; let request!: Record<string, unknown>, prepared: unknown;
    vi.stubGlobal('fetch', vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const method = init?.method ?? 'GET', path = String(input); calls.push({ method, path });
      if (path.includes('/prepare-policy?')) return json(policy);
      if (method === 'POST') { request = JSON.parse(String(init?.body)); prepared = { commandId: request.commandId, inputDigest: sha, configurationId: 'text-config', roleId: 'episode_writer', request: { ...request }, preparationPolicy: policy, resources: [], frozen: { objectId: scope.targetId, objectRevision: request.expectedObjectRevision }, inputVector: {}, approvalRequired: 'text' }; received.resolve(); return response.promise; }
      return json(prepared);
    }));
    const outcome = client.prepare({ taskType: 'episode.draft', goal: 'PRIVATE_PRODUCTION_GOAL', basis: snapshotFixture() }).catch(error => error);
    await received.promise; const original = client.operations()[0]; expect(original).toMatchObject({ id: request.commandId, state: 'pending' });
    activate(actorB); response.resolve(json(prepared)); expect(await outcome).toMatchObject({ code: 'pending' });
    expect(client.operations()[0]).toMatchObject({ id: original.id, state: 'pending' });
    activate(actorA, 'A-restored'); const recovered = await client.recover(original);
    expect(recovered.prepared?.commandId).toBe(original.id); expect(client.operations()[0].state).toBe('accepted');
    expect(calls.filter(call => call.method === 'POST')).toHaveLength(1);
    expect(calls.at(-1)).toMatchObject({ method: 'GET' }); expect(calls.at(-1)!.path).toContain(`/prepares/${original.id}?`);
    expect(new DramaProductionClient({ ...scope, userId: actorB }, { storage: local }).operations()).toEqual([]);
  });

  it.each(['memory', 'knowledge', 'production'] as const)('%s: an actual server refusal remains definitively rejected', async kind => {
    activate(); const local = storage(); let posts = 0;
    vi.stubGlobal('fetch', vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input).includes('/prepare-policy?')) return json({ projectId: scope.projectId, branchId: scope.branchId, targetObjectId: scope.targetId, taskType: 'episode.draft', roleId: 'episode_writer', roleRevision: 1, available: true, policyDigest: sha, definitionSource: 'legacy_builtin', limits: { ...dramaLimits } });
      if (init?.method === 'POST') posts++;
      return json({ code: 'permission_denied', message: 'explicit server refusal' }, 403);
    }));
    const client = kind === 'production' ? new DramaProductionClient(scope, { storage: local }) : contextClient(kind, local);
    if (kind === 'production') await expect((client as DramaProductionClient).prepare({ taskType: 'episode.draft', goal: 'original requirement', basis: snapshotFixture() })).rejects.toMatchObject({ code: 'rejected' });
    else await expect(preview(client as ReturnType<typeof contextClient>, kind)).rejects.toMatchObject({ code: 'permission_denied' });
    expect(posts).toBe(1); expect(client.operations()).toHaveLength(1); expect(client.operations()[0].state).toBe('rejected');
  });
});

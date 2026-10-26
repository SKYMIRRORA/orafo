import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { activateSessionScope, clearSessionScope } from './session-scope';
import { OrafoApiError } from './http';
import type { CacheScope } from './cache/scope';
import type { Session, Snapshot } from './types';
import { BrowserOperationSlotUnavailable } from './browser-operation-slots';
import { operationSlotFake } from './browser-operation-slots.test-support';
import { emptyTeamFormDraft, parseTeamFormDraft, parseTeamSnapshot, readProjectTeamExecutions, teamCommandHash, TeamCommandJournal, teamJournalKey, teamNeedsMe, teamReferenceOptions, teamRefKey, teamSelectionStale, typedTeamCommand, type TeamCommand, type TeamItem, type TeamReceipt } from './project-collaboration';

const actor = 'fa417fb5-0d37-482d-851f-991adbf98511', workspace = 'be5a394e-780c-4c2a-b8c1-c96ddf2b9459', project = 'b417fb5a-0d37-482d-851f-991adbf98511', branch = 'b417fb5a-0d37-482d-851f-991adbf98512', commandId = 'b417fb5a-0d37-482d-851f-991adbf98513', itemId = 'b417fb5a-0d37-482d-851f-991adbf98514', targetId = 'b417fb5a-0d37-482d-851f-991adbf98515';
const session: Session = { role: 'owner', user: { id: actor, name: 'A', role: 'owner' }, workspace: { id: workspace, name: '工作室', role: 'owner' }, csrfToken: 'original-a' };
const verified: CacheScope = { schemaVersion: 1, authorityId: 'df417fb5-0d37-482d-851f-991adbf98511', dataEpoch: '1', accessEpoch: '1', workspaceId: workspace, actorId: actor, serverTime: '2026-10-26T00:00:00Z' };
const scope = { projectId: project, branchId: branch };
const item = (): TeamItem => ({ id: itemId, revision: 1, cycle: 1, title: '第三镜递物', goal: '动作停顿', createdBy: actor, assigneeId: actor, reviewerIds: [actor], targets: [{ kind: 'entity', id: targetId, revision: 1 }], protected: [], dependsOn: [], dueDate: '', completion: 'reviewed', acceptance: 'pending', state: 'pending', cancelled: false, executions: [] });
const command = (): TeamCommand => ({ commandId, branchId: branch, action: 'create', expectedRevision: 0, title: '只在表单里的目标🎬', goal: '不能写进journal的原稿说明', assigneeId: actor, reviewerIds: [actor], targets: [{ kind: 'entity', id: targetId, revision: 1 }] });
function harness() {
  let current: CacheScope | null = verified;
  const fake = operationSlotFake(), { values, storage, slots } = fake;
  const request = vi.fn(async (..._args: unknown[]): Promise<unknown> => { throw new Error('lost ACK'); });
  const deps = { getScope: () => current, project: scope, storage, slots, http: { request: request as never }, notify: () => {} };
  const receipt = async (): Promise<TeamReceipt> => ({ commandId, workspaceId: workspace, projectId: project, branchId: branch, actorId: actor, action: 'create', requestHash: (await teamCommandHash(command())).requestHash, expectedRevision: 0, item: item(), eventId: 1, replayed: false });
  return { ...fake, request, deps, journal: new TeamCommandJournal(deps), receipt, setScope(value: CacheScope | null) { current = value; } };
}
beforeEach(() => {
  clearSessionScope(); activateSessionScope(session); vi.stubGlobal('isSecureContext', true);
  vi.stubGlobal('navigator', { locks: { request: async (name: string, options: LockOptions, action: (lock: Lock) => unknown) => action({ name, mode: options.mode ?? 'exclusive' } as Lock) } });
});
afterEach(() => vi.unstubAllGlobals());

it('persists immutable metadata before POST, and a remount recovers only by original GET', async () => {
  const h = harness(); h.request.mockImplementationOnce(async () => { expect((await h.journal.read())?.commandId).toBe(commandId); throw new Error('lost'); });
  await expect(h.journal.execute(command())).rejects.toThrow('lost');
  const raw = [...h.values.values()][0]; expect(raw).not.toContain('原稿'); expect(raw).not.toContain('goal'); expect(raw).not.toContain('body'); expect(raw).not.toContain('title');
  h.request.mockResolvedValueOnce(await h.receipt()); await new TeamCommandJournal(h.deps).recover();
  expect(h.request.mock.calls.map(call => call[0])).toEqual(['POST', 'GET']);
  expect(h.request.mock.calls[1][1]).toBe(`/projects/${project}/team/commands/${commandId}?branchId=${branch}`); expect(h.values.size).toBe(0);
});

for (const status of [403, 404, 409, 503]) it(`uncertain GET ${status} keeps the original identity and blocks a second POST`, async () => {
  const h = harness(); await expect(h.journal.execute(command())).rejects.toThrow(); const original = [...h.values.values()][0];
  h.request.mockRejectedValueOnce(new OrafoApiError(status, { code: 'not_found', message: 'unknown' })); await expect(h.journal.recover()).rejects.toThrow();
  expect([...h.values.values()][0]).toBe(original); await expect(h.journal.execute({ ...command(), commandId: crypto.randomUUID() })).rejects.toThrow('原回执'); expect(h.request).toHaveBeenCalledTimes(2);
});

for (const status of [400, 403, 409]) it(`definite original POST ${status} releases only that pending pointer`, async () => {
  const h = harness(); h.request.mockRejectedValueOnce(new OrafoApiError(status, { code: 'revision_conflict', message: 'refused' }));
  await expect(h.journal.execute(command())).rejects.toThrow('refused'); expect(h.values.size).toBe(0); expect(h.request).toHaveBeenCalledTimes(1);
});

it('wrong receipt hash or target leaves the command pending', async () => {
  const h = harness(), response = await h.receipt(); h.request.mockResolvedValueOnce({ ...response, requestHash: 'a'.repeat(64) });
  await expect(h.journal.execute(command())).rejects.toThrow('无法核对'); expect((await h.journal.read())?.commandId).toBe(commandId);
  h.request.mockResolvedValueOnce({ ...response, item: { ...item(), id: targetId }, action: 'submit' }); await expect(h.journal.recover()).rejects.toThrow('无法核对'); expect((await h.journal.read())?.commandId).toBe(commandId);
});

it('an account switch during POST cannot consume the old pending operation', async () => {
  const h = harness(), receipt = await h.receipt(); h.request.mockImplementationOnce(async () => { activateSessionScope({ ...session, user: { ...session.user, id: targetId }, csrfToken: 'new-b' }); return receipt; });
  await expect(h.journal.execute(command())).rejects.toThrow('账号'); expect(h.values.has(teamJournalKey(verified, scope))).toBe(true);
});

it('membership revision can only reauthorize GET of its original metadata, without replaying approval', async () => {
  const h = harness(); await expect(h.journal.execute(command())).rejects.toThrow(); const original = [...h.values.values()][0]; h.setScope({ ...verified, accessEpoch: '2' });
  expect((await h.journal.read())?.commandId).toBe(commandId); expect([...h.values.values()][0]).toBe(original);
  await expect(h.journal.execute({ ...command(), commandId: crypto.randomUUID() })).rejects.toThrow('原回执');
  h.request.mockResolvedValueOnce(await h.receipt()); await h.journal.recover(); expect(h.request.mock.calls.map(call => call[0])).toEqual(['POST','GET']); expect(h.values.size).toBe(0);
});

it('transaction commit refusal or unavailable native coordination sends nothing', async () => {
  const h = harness(); vi.mocked(h.slots.compareAndSet).mockRejectedValueOnce(new BrowserOperationSlotUnavailable()); await expect(h.journal.execute(command())).rejects.toThrow('没有发送'); expect(h.request).not.toHaveBeenCalled();
  const other = harness(); vi.stubGlobal('navigator', {}); await expect(other.journal.execute(command())).rejects.toThrow('没有发送'); expect(other.request).not.toHaveBeenCalled(); expect(other.values.size).toBe(0);
});

it('local auth_scope_changed remains uncertain even if the server reply status is 403', async () => {
  const h = harness(); h.request.mockRejectedValueOnce(new OrafoApiError(403, { code: 'auth_scope_changed', message: 'local guard' }));
  await expect(h.journal.execute(command())).rejects.toThrow('local guard'); expect((await h.journal.read())?.commandId).toBe(commandId);
});

it('a second renderer with stale empty storage observes the committed unknown and cannot POST', async () => {
  const h = harness(); await expect(h.journal.execute(command())).rejects.toThrow('lost ACK');
  const stale = operationSlotFake(), second = new TeamCommandJournal({ ...h.deps, storage: stale.storage });
  expect((await second.read())?.commandId).toBe(commandId);
  await expect(second.execute({ ...command(), commandId: crypto.randomUUID() })).rejects.toThrow('原回执');
  expect(h.request).toHaveBeenCalledTimes(1); expect(h.values.size).toBe(1); expect(stale.legacyValues.size).toBe(0);
});

it('imports a legacy unknown conservatively and never revives it after an initialized null', async () => {
  const h = harness(); await expect(h.journal.execute(command())).rejects.toThrow(); const key = teamJournalKey(verified, scope), raw = h.values.get(key)!;
  const migrated = harness(); migrated.legacyValues.set(key, raw);
  await expect(migrated.journal.execute({ ...command(), commandId: crypto.randomUUID() })).rejects.toThrow('原回执');
  expect(migrated.values.get(key)).toBe(raw); expect(migrated.legacyValues.get(key)).toBe(raw); expect(migrated.request).not.toHaveBeenCalled();
  migrated.request.mockResolvedValueOnce(await migrated.receipt()); await migrated.journal.recover();
  expect(migrated.initialized.has(key)).toBe(true); expect(migrated.values.has(key)).toBe(false); expect(migrated.legacyValues.get(key)).toBe(raw);
  expect(await new TeamCommandJournal(migrated.deps).read()).toBeNull();
});

it('waits for the durable slot commit before the first POST', async () => {
  const h = harness(), cas = h.slots.compareAndSet;
  let finish!: () => void; const committed = new Promise<void>(resolve => { finish = resolve; });
  vi.mocked(h.slots.compareAndSet).mockImplementationOnce(async (...args) => { await committed; return cas(...args); });
  const execution = h.journal.execute(command()); await vi.waitFor(() => expect(h.slots.compareAndSet).toHaveBeenCalled());
  expect(h.request).not.toHaveBeenCalled(); finish(); await expect(execution).rejects.toThrow('lost ACK'); expect(h.request).toHaveBeenCalledTimes(1);
});

it('a failed optional storage projection cannot erase the durable pending pointer', async () => {
  const h = harness(); h.storage.setItem = () => { throw new Error('quota'); };
  await expect(h.journal.execute(command())).rejects.toThrow('lost ACK'); expect((await h.journal.read())?.commandId).toBe(commandId);
  h.request.mockResolvedValueOnce(await h.receipt()); expect((await h.journal.recover()).localPendingRetained).toBe(false);
  expect(await h.journal.read()).toBeNull(); expect(h.request.mock.calls.map(call => call[0])).toEqual(['POST','GET']);
});

it('unavailable IDB permits only original GET, retains the pointer, and blocks a new POST', async () => {
  const h = harness(); await expect(h.journal.execute(command())).rejects.toThrow();
  vi.mocked(h.slots.read).mockRejectedValue(new BrowserOperationSlotUnavailable());
  expect((await h.journal.read())?.commandId).toBe(commandId);
  h.request.mockResolvedValueOnce(await h.receipt()); expect((await h.journal.recover()).localPendingRetained).toBe(true);
  await expect(h.journal.execute({ ...command(), commandId: crypto.randomUUID() })).rejects.toThrow('没有发送');
  expect(h.request.mock.calls.map(call => call[0])).toEqual(['POST','GET']); expect(h.values.size).toBe(1);
});

it('an unavailable IDB never resurrects a null projection or discards conflicting legacy identities', async () => {
  const h = harness(); await expect(h.journal.execute(command())).rejects.toThrow(); const key = teamJournalKey(verified, scope), raw = h.values.get(key)!;
  h.request.mockResolvedValueOnce(await h.receipt()); await h.journal.recover();
  vi.mocked(h.slots.read).mockRejectedValue(new BrowserOperationSlotUnavailable());
  await expect(h.journal.read()).rejects.toThrow('没有发送');
  h.legacyValues.set(key, raw); await expect(h.journal.read()).rejects.toThrow('两个原编号'); expect(h.legacyValues.get(key)).toBe(raw);
  expect(h.request.mock.calls.map(call => call[0])).toEqual(['POST','GET']);
});

it('a verified GET without native coordination keeps its local pointer for later clearing', async () => {
  const h = harness(); await expect(h.journal.execute(command())).rejects.toThrow(); vi.stubGlobal('navigator', {});
  h.request.mockResolvedValueOnce(await h.receipt()); expect((await h.journal.recover()).localPendingRetained).toBe(true);
  expect((await h.journal.read())?.commandId).toBe(commandId); expect(h.request.mock.calls.map(call => call[0])).toEqual(['POST','GET']);
});

it('typed hashing drops empty optional fields, keeps caller arrays immutable and matches Go HTML escaping', async () => {
  const original = { ...command(), protected: [], note: '', title: '<第三镜>&\u2028' }, typed = typedTeamCommand(original);
  expect(typed).not.toHaveProperty('protected'); expect(typed).not.toHaveProperty('note'); expect(typed.targets).not.toBe(original.targets);
  const canonical = JSON.stringify(typed).replace(/[<>&\u2028\u2029]/gu, value => `\\u${value.charCodeAt(0).toString(16).padStart(4, '0')}`), digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(canonical));
  expect((await teamCommandHash(original)).requestHash).toBe(Array.from(new Uint8Array(digest), n => n.toString(16).padStart(2, '0')).join(''));
  expect(canonical).toContain('\\u003c'); expect(original.protected).toEqual([]);
});

it('rejects foreign snapshots and lists only actual saved submission references', () => {
  const value = { ...scope, items: [item()], members: [{ id: actor, name: 'A', role: 'owner' }], coverage: { limit: 100, returned: 1, truncated: false }, sharingBoundary: 'workspace' };
  expect(parseTeamSnapshot(value, scope).items).toHaveLength(1); expect(() => parseTeamSnapshot({ ...value, branchId: targetId }, scope)).toThrow();
  const snapshot = { project: { id: project, branchId: branch }, entities: [{ id: targetId, title: '第三镜', revision: 2 }], scripts: [], takes: [], assets: [{ id: itemId, name: '缺hash不提交' }], clips: [] } as unknown as Snapshot;
  expect(teamReferenceOptions(snapshot)).toEqual([{ key: `entity:${targetId}:2:`, label: '第三镜', ref: { kind: 'entity', id: targetId, revision: 2 } }]);
});

it('reads the original plans/tasks summary without synthesizing tasks', async () => {
  const request = vi.fn().mockResolvedValue({ plans: [{ planId: project, actorId: actor, profile: 'drama-agents-v1', state: 'running', tasks: [{ taskId: targetId, role: 'episode_writer', name: '编剧', generation: 2, runId: itemId, state: 'delivered' }] }], coverage: { limit: 100, returned: 1, truncated: false } });
  const result = await readProjectTeamExecutions(scope, { request }); expect(result.plans[0].tasks[0].generation).toBe(2); expect(request.mock.calls[0][0]).toBe('GET');
});

it('draft parsing keeps notes separate from approval and ignores completed work in my queue', () => {
  const draft = { ...emptyTeamFormDraft(), note: '尚未提交的意见', selectedId: itemId };
  expect(parseTeamFormDraft(draft)).toMatchObject({ note: draft.note }); expect(parseTeamFormDraft({ ...draft, submissionKeys: [null] })).toBeNull();
  expect(teamNeedsMe(item(), actor)).toBe(true); expect(teamNeedsMe({ ...item(), state: 'completed' }, actor)).toBe(false); expect(teamNeedsMe({ ...item(), cancelled: true }, actor)).toBe(false);
});

it('fresh focus data cannot silently upgrade old assignment or review form baselines', () => {
  const opened = { ...emptyTeamFormDraft(), selectedId: itemId, selectedRevision: 2, selectedRoundId: branch, note: '旧审核意见' };
  const changedByColleague = { ...item(), revision: 3, submission: { id: targetId, roundId: targetId, refs: [], decisions: [], usageIds: [], submittedBy: actor, note: '', reviewStatus: 'open', current: true, used: false } };
  expect(teamSelectionStale(changedByColleague, opened.selectedRevision, opened.selectedRoundId)).toBe(true);
  expect(parseTeamFormDraft(opened)?.selectedRevision).toBe(2); expect(parseTeamFormDraft(opened)?.note).toBe('旧审核意见');
  expect(teamSelectionStale(changedByColleague, 3, targetId)).toBe(false);
});

it('reference selection pins its exact version and immutable hash instead of resolving the latest same ID', () => {
  const old = teamRefKey({ kind: 'entity', id: targetId, revision: 1 });
  const current = teamReferenceOptions({ entities: [{ id: targetId, revision: 2, title: '改稿' }], takes: [], assets: [] } as unknown as Snapshot);
  expect(current.find(option => option.key === old)).toBeUndefined();
  expect(teamRefKey({ kind: 'asset', id: targetId, revision: 1, sha256: 'a'.repeat(64) })).not.toBe(teamRefKey({ kind: 'asset', id: targetId, revision: 1, sha256: 'b'.repeat(64) }));
});

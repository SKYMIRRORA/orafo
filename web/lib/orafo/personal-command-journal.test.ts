import { beforeEach, expect, it, vi } from 'vitest';
import { PersonalCommandJournal, personalCommandDigest, personalCommandStorageKey, typedPersonalCommand, type PersonalCommand } from './personal-command-journal';
import { activateSessionScope, clearSessionScope } from './session-scope';
import { OrafoApiError } from './http';
import type { CacheScope } from './cache/scope';
import type { Session } from './types';

const session: Session = { role: 'owner', user: { id: 'fa417fb5-0d37-482d-851f-991adbf98511', name: 'A', role: 'owner' }, workspace: { id: 'be5a394e-780c-4c2a-b8c1-c96ddf2b9459', name: 'A', role: 'owner' }, csrfToken: 'a' };
const verified: CacheScope = { schemaVersion: 1, authorityId: 'df417fb5-0d37-482d-851f-991adbf98511', dataEpoch: '1', accessEpoch: '1', workspaceId: session.workspace.id, actorId: session.user.id, serverTime: '2026-10-25T00:00:00Z' };
const id = 'd7e98e16-c5db-49a9-8657-8c9d7cc3a536', messageId = 'aa4ecd40-d6fa-46a1-a848-7649eb730cb9';
const command = (): PersonalCommand => ({ method: 'POST', path: '/personal-agent/memories', body: { id, messageId, text: '只保存在私有资源的记忆原文🎬' } });
function harness() {
  let scope: CacheScope | null = verified;
  const values = new Map<string, string>();
  const storage = { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); }, removeItem: (key: string) => { values.delete(key); } } as Storage;
  const request = vi.fn(async () => { throw new Error('lost ACK'); });
  const deps = { getScope: () => scope, storage, http: { request: request as never }, notify: () => {} };
  const journal = new PersonalCommandJournal(deps);
  const receipt = () => ({ schemaVersion: 1, ...Object.fromEntries(Object.entries(JSON.parse(values.get(personalCommandStorageKey(scope!))!)).filter(([key]) => !['version','namespace','cacheKey'].includes(key))), appliedAt: '2026-10-25T00:00:00Z' });
  return { values, storage, request, deps, journal, receipt, setScope(next: CacheScope | null) { scope = next; } };
}
beforeEach(() => { clearSessionScope(); activateSessionScope(session); });

it('persists only immutable metadata before POST, then refresh recovers by GET original ID', async () => {
  const h = harness(); h.request.mockImplementationOnce(async () => { expect(h.journal.read()?.messageId).toBe(messageId); throw new Error('lost'); });
  await expect(h.journal.execute(command())).rejects.toThrow('lost');
  const raw = [...h.values.values()][0]; expect(raw).not.toContain('记忆原文'); expect(raw).not.toContain('text'); expect(raw).not.toContain('body');
  const reopened = new PersonalCommandJournal(h.deps); expect(reopened.read()?.messageId).toBe(messageId);
  const response = h.receipt(); h.request.mockResolvedValueOnce(response as never); await reopened.recover();
  expect(h.request.mock.calls.map(call => (call as unknown[])[0])).toEqual(['POST','GET']);
  expect((h.request.mock.calls[1] as unknown[])[1]).toBe(`/personal-agent/commands/${messageId}`); expect(h.values.size).toBe(0);
});

for (const status of [404, 503]) it(`GET ${status} preserves original ID and never resends`, async () => {
  const h = harness(); await expect(h.journal.execute(command())).rejects.toThrow(); const original = [...h.values.values()][0];
  h.request.mockRejectedValueOnce(new OrafoApiError(status,{ code:'unavailable', message:'not proof of absence' })); await expect(h.journal.recover()).rejects.toThrow();
  expect([...h.values.values()][0]).toBe(original); await expect(h.journal.execute({ ...command(), body: { ...command().body, text: 'changed' } })).rejects.toThrow('原个人资料操作'); expect(h.request).toHaveBeenCalledTimes(2);
});

for (const status of [400, 401, 404, 409]) it(`definite POST ${status} clears only that pending pointer`, async () => {
  const h = harness(); h.request.mockRejectedValueOnce(new OrafoApiError(status,{ code:'revision_conflict',message:'refused' })); await expect(h.journal.execute(command())).rejects.toThrow('refused'); expect(h.values.size).toBe(0);
});

it('local auth_scope_changed 401 is unknown rather than a server refusal, even before a published session change',async()=>{
  const h=harness(); h.request.mockRejectedValueOnce(new OrafoApiError(401,{code:'auth_scope_changed',message:'local guard'}));
  await expect(h.journal.execute(command())).rejects.toThrow('local guard'); expect(h.journal.read()?.messageId).toBe(messageId);
  const original=[...h.values.values()][0]; h.request.mockRejectedValueOnce(new OrafoApiError(401,{code:'auth_scope_changed',message:'local GET guard'}));
  await expect(h.journal.recover()).rejects.toThrow('local GET guard'); expect([...h.values.values()][0]).toBe(original);
});

for(const phase of ['POST','GET']) for(const change of ['new-CSRF','A-B-A']) it(`${phase} late ${change} cannot clear original unknown even when actor IDs return to A`,async()=>{
  const h=harness(); if(phase==='GET') await expect(h.journal.execute(command())).rejects.toThrow();
  let finish!:(value:unknown)=>void; h.request.mockImplementationOnce(()=>new Promise(resolve=>{finish=resolve;}) as never);
  const work=phase==='GET'?h.journal.recover():h.journal.execute(command()); await vi.waitFor(()=>expect(finish).toBeTypeOf('function'));
  const original=[...h.values.values()][0], receipt=h.receipt();
  if(change==='A-B-A') activateSessionScope({...session,csrfToken:'b',user:{...session.user,id}});
  activateSessionScope({...session,csrfToken:'renewed-A'}); finish(receipt);
  await expect(work).rejects.toThrow('尚未核对'); expect([...h.values.values()][0]).toBe(original); expect(h.request).toHaveBeenCalledTimes(phase==='GET'?2:1);
});

it('server500 remains unknown and forged digest/kind/target/actor receipts never clear it', async () => {
  const h = harness(); h.request.mockRejectedValueOnce(new OrafoApiError(500,{ code:'internal',message:'unknown commit' })); await expect(h.journal.execute(command())).rejects.toThrow();
  const original = h.receipt();
  for (const patch of [{ requestDigest: '0'.repeat(64) }, { kind:'memory.delete' }, { targetId: messageId }, { actorId: id }, { workspaceId: id }, { messageId: id }, { text:'forgotten secret' }]) {
    h.request.mockResolvedValueOnce({ ...original,...patch } as never); await expect(h.journal.recover()).rejects.toThrow(); expect(h.journal.read()?.messageId).toBe(messageId);
  }
});

it('quota and failed readback prevent POST before any authoring', async () => {
  for (const mode of ['quota','readback']) {
    const h = harness(); if (mode==='quota') h.storage.setItem = () => { throw new Error('quota'); }; else h.storage.setItem = () => {};
    await expect(h.journal.execute(command())).rejects.toThrow('没有发送'); expect(h.request).not.toHaveBeenCalled();
  }
});

it('unknown namespace cannot read old identifiers or POST, verified different realm is independent', async () => {
  const h = harness(); await expect(h.journal.execute(command())).rejects.toThrow(); const a = [...h.values.values()][0];
  h.setScope(null); expect(() => h.journal.read()).toThrow('尚未核对'); await expect(h.journal.execute(command())).rejects.toThrow(); expect(h.request).toHaveBeenCalledTimes(1);
  for (const patch of [{ authorityId:id },{ dataEpoch:'2' }]) {
    h.setScope({ ...verified,...patch }); expect(h.journal.read()).toBeNull(); await expect(h.journal.execute(command())).rejects.toThrow('lost');
  }
  expect(h.values.get(personalCommandStorageKey(verified))).toBe(a);
  h.setScope({ ...verified,accessEpoch:'2' }); expect(() => h.journal.read()).toThrow('权限代次'); await expect(h.journal.recover()).rejects.toThrow('权限代次');
});

it('late POST and GET after account or authority/access change preserve original record and never clear B', async () => {
  for (const phase of ['POST','GET']) for (const change of ['actor','authority','access']) {
    clearSessionScope(); activateSessionScope(session); const h=harness();
    if (phase==='GET') await expect(h.journal.execute(command())).rejects.toThrow();
    let finish!: (value: unknown) => void; h.request.mockImplementationOnce(() => new Promise(resolve => { finish=resolve; }) as never);
    const work = phase==='GET' ? h.journal.recover() : h.journal.execute(command());
    await vi.waitFor(() => expect(finish).toBeTypeOf('function'));
    const original = h.values.get(personalCommandStorageKey(verified)), receipt = h.receipt();
    if(change==='actor') { const b={...session,user:{...session.user,id}}; activateSessionScope(b); h.setScope({...verified,actorId:id}); }
    else h.setScope({ ...verified,...(change==='authority'?{authorityId:id}:{accessEpoch:'2'}) });
    const bkey = personalCommandStorageKey({ ...verified, actorId:id }); h.values.set(bkey,'B original pointer'); finish(receipt);
    await expect(work).rejects.toThrow('尚未核对'); expect(h.values.get(personalCommandStorageKey(verified))).toBe(original); expect(h.values.get(bkey)).toBe('B original pointer');
  }
});

it('a late original receipt cannot clear a newer pointer under the same namespace', async () => {
  const h=harness(); await expect(h.journal.execute(command())).rejects.toThrow(); const receipt=h.receipt();
  h.request.mockImplementationOnce(async () => { h.values.set(personalCommandStorageKey(verified),'newer pointer'); return receipt as never; });
  await expect(h.journal.recover()).rejects.toThrow('原个人资料操作'); expect([...h.values.values()][0]).toBe('newer pointer');
});

it('a successful status with an unbound resource remains pending until original metadata can be proved',async()=>{
  const h=harness(); h.request.mockResolvedValueOnce({id:messageId,revision:1,text:'different record',status:'active'} as never);
  await expect(h.journal.execute(command())).rejects.toThrow('未绑定原记录'); expect(h.journal.read()?.messageId).toBe(messageId);
  h.request.mockResolvedValueOnce(h.receipt() as never); await h.journal.recover(); expect(h.values.size).toBe(0);
});

for(const invalid of ['bad\0text','bad\ud800text']) it('invalid scalar input is rejected without journal or POST', async () => {
  const h=harness(); await expect(h.journal.execute({ ...command(),body:{...command().body,text:invalid} })).rejects.toThrow(); expect(h.values.size).toBe(0); expect(h.request).not.toHaveBeenCalled();
});

it('typed request canonicalization preserves Go HTML escaping, Unicode, omission and integer values', async () => {
  const c={ ...command(),body:{...command().body,text:'\u0085<>&\r\n🎬\u2028\u2029 x\u0085'} };
  const t=typedPersonalCommand(c); expect(t.canonical).toContain('\\u003c\\u003e\\u0026\\r\\n🎬\\u2028\\u2029 x'); expect(t.canonical).not.toContain('projectId');
  const p=await personalCommandDigest({method:'PATCH',path:`/personal-agent/memories/${id}`,body:{messageId,expectedRevision:9007199254740990,status:'inactive'}});
  expect(p.canonical).toContain('9007199254740990'); expect(p.canonical).not.toContain('text'); expect(p.requestDigest).toMatch(/^[0-9a-f]{64}$/);
});

// These hashes are independent actual Go json.Marshal(typed struct) results in
// TestPersonalAgentCommandTypedDigestGolden, not values derived from JS here.
for(const [c,expected] of [
  [{method:'PATCH',path:'/personal-agent/profile',body:{messageId,expectedRevision:9007199254740990,name:'小拍<>&',instructions:'CRLF\r\n🎬\u2028\u2029'}},'a0394d713d1d85300e89ce8646935ef38163e03445c6052adaf02459813800c6'],
  [{method:'POST',path:'/personal-agent/memories',body:{id,messageId,text:'<>&\r\n🎬\u2028\u2029 x'}},'babd7e35da742c2836f203cb84ba1da45d6dd6bdd31bdf2b9f393ba51925ce7a'],
  [{method:'PATCH',path:`/personal-agent/memories/${id}`,body:{messageId,expectedRevision:9007199254740990,status:'inactive'}},'0b32cf4aff856ee320720912b76b8f41ca65aff465668ef6b9a432a5ff6885f8'],
  [{method:'DELETE',path:`/personal-agent/memories/${id}`,body:{messageId,expectedRevision:9007199254740990}},'a583fdf806345b8d891ad1db1fe52e5cc3d60542ca09599b1d92088cb85830b7'],
] as const) it(`matches actual Go ${c.method} ${c.path} digest vector`,async()=>{ expect((await personalCommandDigest(c)).requestDigest).toBe(expected); });

it('namespace switching while digest computation waits prevents both journal and POST',async()=>{
  const h=harness(); const digest=crypto.subtle.digest.bind(crypto.subtle); let resume!:()=>void;
  const gate=new Promise<void>(resolve=>{resume=resolve;}); const spy=vi.spyOn(crypto.subtle,'digest').mockImplementation(async(...args)=>{await gate;return digest(...args);});
  try {const work=h.journal.execute(command()); h.setScope({...verified,dataEpoch:'2'}); resume(); await expect(work).rejects.toThrow('尚未核对'); expect(h.values.size).toBe(0); expect(h.request).not.toHaveBeenCalled();} finally {spy.mockRestore();}
});

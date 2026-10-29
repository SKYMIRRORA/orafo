import { operationSlotFake } from './browser-operation-slots.test-support';
import { BrowserOperationSlotUnavailable } from './browser-operation-slots';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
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
  const {values,legacyValues,storage,slots,initialized}=operationSlotFake();
  const request = vi.fn(async () => { throw new Error('lost ACK'); });
  const deps = { slots, getScope: () => scope, storage, http: { request: request as never }, notify: () => {} };
  const journal = new PersonalCommandJournal(deps);
  const receipt = () => ({ schemaVersion: 1, ...Object.fromEntries(Object.entries(JSON.parse(values.get(personalCommandStorageKey(scope!))!)).filter(([key]) => !['version','namespace','cacheKey'].includes(key))), appliedAt: '2026-10-25T00:00:00Z' });
  return { values, legacyValues, slots, initialized, storage, request, deps, journal, receipt, setScope(next: CacheScope | null) { scope = next; } };
}
// This immediate unit fake is only for deterministic scope/error cases. The
// actual cross-context exclusion proof is the two-page native browser test.
beforeEach(() => { clearSessionScope(); activateSessionScope(session); vi.stubGlobal('isSecureContext',true); vi.stubGlobal('navigator',{locks:{request:async(name:string,options:LockOptions,action:(lock:Lock)=>unknown)=>action({name,mode:options.mode??'exclusive'} as Lock)}}); });
afterEach(()=>vi.unstubAllGlobals());

it('persists only immutable metadata before POST, then refresh recovers by GET original ID', async () => {
  const h = harness(); h.request.mockImplementationOnce(async () => { expect((await h.journal.read())?.messageId).toBe(messageId); throw new Error('lost'); });
  await expect(h.journal.execute(command())).rejects.toThrow('lost');
  const raw = [...h.values.values()][0]; expect(raw).not.toContain('记忆原文'); expect(raw).not.toContain('text'); expect(raw).not.toContain('body');
  const reopened = new PersonalCommandJournal(h.deps); expect((await reopened.read())?.messageId).toBe(messageId);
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
  await expect(h.journal.execute(command())).rejects.toThrow('local guard'); expect((await h.journal.read())?.messageId).toBe(messageId);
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
    h.request.mockResolvedValueOnce({ ...original,...patch } as never); await expect(h.journal.recover()).rejects.toThrow(); expect((await h.journal.read())?.messageId).toBe(messageId);
  }
});

it('quota and failed readback prevent POST before any authoring', async () => {
  for (const mode of ['quota','readback']) {
    const h = harness(); h.slots.compareAndSet=async()=>{throw new BrowserOperationSlotUnavailable();};
    await expect(h.journal.execute(command())).rejects.toThrow('没有发送'); expect(h.request).not.toHaveBeenCalled();
  }
});

it('unknown namespace cannot read old identifiers or POST, verified different realm is independent', async () => {
  const h = harness(); await expect(h.journal.execute(command())).rejects.toThrow(); const a = [...h.values.values()][0];
  h.setScope(null); await expect(h.journal.read()).rejects.toThrow('尚未核对'); await expect(h.journal.execute(command())).rejects.toThrow(); expect(h.request).toHaveBeenCalledTimes(1);
  for (const patch of [{ authorityId:id },{ dataEpoch:'2' }]) {
    h.setScope({ ...verified,...patch }); expect(await h.journal.read()).toBeNull(); await expect(h.journal.execute(command())).rejects.toThrow('lost');
  }
  expect(h.values.get(personalCommandStorageKey(verified))).toBe(a);
  h.setScope({ ...verified,accessEpoch:'2' }); await expect(h.journal.read()).rejects.toThrow('权限代次'); await expect(h.journal.recover()).rejects.toThrow('权限代次');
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
  await expect(h.journal.execute(command())).rejects.toThrow('未绑定原记录'); expect((await h.journal.read())?.messageId).toBe(messageId);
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

for(const unsupported of ['missing','insecure','rejected','getter-throws']) it(`unsafe gate ${unsupported} prevents new POST and preserves a queried original pointer`,async()=>{
  const h=harness(); await expect(h.journal.execute(command())).rejects.toThrow('lost'); const receipt=h.receipt(),raw=[...h.values.values()][0];
  if(unsupported==='missing') vi.stubGlobal('navigator',{});
  if(unsupported==='insecure') vi.stubGlobal('isSecureContext',false);
  if(unsupported==='rejected') vi.stubGlobal('navigator',{locks:{request:()=>Promise.reject(new DOMException('canceled','AbortError'))}});
  if(unsupported==='getter-throws') vi.stubGlobal('navigator',Object.defineProperty({},'locks',{get(){throw new DOMException('blocked','SecurityError');}}));
  const fresh=harness(); await expect(fresh.journal.execute(command())).rejects.toThrow('没有发送请求'); expect(fresh.values.size).toBe(0);expect(fresh.request).not.toHaveBeenCalled();
  h.request.mockResolvedValueOnce(receipt as never); const out=await h.journal.recover();expect(out.localPendingRetained).toBe(true);expect([...h.values.values()][0]).toBe(raw);expect(h.request).toHaveBeenCalledTimes(2);
});
it('unsafe context explains no dispatch before touching potentially unavailable crypto.subtle',async()=>{
  const h=harness();vi.stubGlobal('isSecureContext',false);const digest=vi.spyOn(crypto.subtle,'digest').mockRejectedValue(new Error('unavailable crypto'));
  try{await expect(h.journal.execute(command())).rejects.toThrow('没有发送请求');expect(digest).not.toHaveBeenCalled();expect(h.request).not.toHaveBeenCalled();expect(h.values.size).toBe(0);}finally{digest.mockRestore();}
});

function waitForLock(){
  let grant!:()=>void;
  const request=vi.fn((name:string,options:LockOptions,action:(lock:Lock)=>unknown)=>new Promise((resolve,reject)=>{grant=()=>{try{resolve(action({name,mode:options.mode??'exclusive'} as Lock));}catch(cause){reject(cause);}};}));
  vi.stubGlobal('navigator',{locks:{request}});return{request,grant:()=>grant()};
}
for(const change of ['authority','data','access','closed','new-CSRF','A-B-A']) it(`prepare waiting for native lock rejects original binding after ${change}`,async()=>{
  const h=harness(),gate=waitForLock(),work=h.journal.execute(command()); await vi.waitFor(()=>expect(gate.request).toHaveBeenCalledTimes(1));
  if(change==='authority')h.setScope({...verified,authorityId:id});if(change==='data')h.setScope({...verified,dataEpoch:'2'});if(change==='access')h.setScope({...verified,accessEpoch:'2'});if(change==='closed')h.setScope(null);
  if(change==='A-B-A')activateSessionScope({...session,csrfToken:'b',user:{...session.user,id}});
  if(change==='new-CSRF'||change==='A-B-A')activateSessionScope({...session,csrfToken:'renewed'});
  gate.grant();await expect(work).rejects.toThrow('尚未核对');expect(h.request).not.toHaveBeenCalled();expect(h.values.size).toBe(0);
});
it('clear waiting for native lock cannot remove original pointer after session returns to A with new generation',async()=>{
  const h=harness();await expect(h.journal.execute(command())).rejects.toThrow();const raw=[...h.values.values()][0],receipt=h.receipt();
  h.request.mockResolvedValueOnce(receipt as never);const gate=waitForLock(),work=h.journal.recover();await vi.waitFor(()=>expect(gate.request).toHaveBeenCalledTimes(1));
  activateSessionScope({...session,csrfToken:'b',user:{...session.user,id}});activateSessionScope({...session,csrfToken:'new-A'});gate.grant();
  await expect(work).rejects.toThrow('尚未核对');expect([...h.values.values()][0]).toBe(raw);
});
it('clear performs its exact-pointer comparison only after acquiring the same namespace lock',async()=>{
  const h=harness();await expect(h.journal.execute(command())).rejects.toThrow();const receipt=h.receipt();h.request.mockResolvedValueOnce(receipt as never);
  const gate=waitForLock(),work=h.journal.recover();await vi.waitFor(()=>expect(gate.request).toHaveBeenCalledTimes(1));const slot=personalCommandStorageKey(verified),newRaw=JSON.stringify({...JSON.parse(h.values.get(slot)!),messageId:id});h.values.set(slot,newRaw);gate.grant();
  await expect(work).rejects.toThrow('原个人资料操作');expect(h.values.get(slot)).toBe(newRaw);expect(gate.request.mock.calls[0][0]).toBe(slot);
});
it('native lock is released before POST and GET; only prepare and pointer cleanup hold it',async()=>{
  let held=0;const names:string[]=[];
  vi.stubGlobal('navigator',{locks:{request:async(name:string,options:LockOptions,action:(lock:Lock)=>unknown)=>{held++;names.push(name);try{return await action({name,mode:options.mode??'exclusive'} as Lock);}finally{held--;}}}});
  const h=harness();h.request.mockImplementationOnce(async()=>{expect(held).toBe(0);expect((await h.journal.read())?.messageId).toBe(messageId);throw new Error('lost');});await expect(h.journal.execute(command())).rejects.toThrow('lost');
  const receipt=h.receipt();h.request.mockImplementationOnce(async()=>{expect(held).toBe(0);return receipt as never;});await h.journal.recover();expect(held).toBe(0);expect(names).toEqual([personalCommandStorageKey(verified),personalCommandStorageKey(verified)]);
});

it('imports only a verified legacy original, retains its LS bytes, and tombstone prevents stale resurrection',async()=>{
  const h=harness();await expect(h.journal.execute(command())).rejects.toThrow();const slot=personalCommandStorageKey(verified),raw=h.values.get(slot)!,receipt=h.receipt();
  h.values.clear();h.initialized?.clear();
  h.legacyValues.set(slot,raw);
  h.request.mockResolvedValueOnce(receipt as never);await h.journal.recover();
  expect(h.legacyValues.get(slot)).toBe(raw);expect(await h.journal.read()).toBeNull();
  await expect(h.journal.execute({...command(),body:{...command().body,messageId:id,id:messageId}})).rejects.toThrow('lost');
  expect(h.legacyValues.get(slot)).toBe(raw);expect((await h.journal.read())?.messageId).toBe(id);
});
it('IDB refusal before commit sends zero POST while optional projection quota does not erase committed authority',async()=>{
  const failed=harness();failed.slots.read=async()=>{throw new BrowserOperationSlotUnavailable();};await expect(failed.journal.execute(command())).rejects.toThrow('没有发送');expect(failed.request).not.toHaveBeenCalled();
  const h=harness();h.storage.setItem=()=>{throw new Error('projection quota');};await expect(h.journal.execute(command())).rejects.toThrow('lost');expect((await h.journal.read())?.messageId).toBe(messageId);
});
it('unavailable IDB permits only original metadata GET from projection and cannot clear or replace it',async()=>{
  const h=harness();await expect(h.journal.execute(command())).rejects.toThrow();const receipt=h.receipt(),raw=[...h.values.values()][0];
  h.slots.read=async()=>{throw new BrowserOperationSlotUnavailable();};h.request.mockResolvedValueOnce(receipt as never);
  expect((await h.journal.recover()).localPendingRetained).toBe(true);expect([...h.values.values()][0]).toBe(raw);
  await expect(h.journal.execute(command())).rejects.toThrow('没有发送');expect(h.request).toHaveBeenCalledTimes(2);
});
it('late IDB read cannot reveal old metadata or dispatch after full scope changes',async()=>{
  const h=harness(),read=h.slots.read;let release!:()=>void,started=false;const gate=new Promise<void>(resolve=>{release=resolve;});h.slots.read=async(...args)=>{started=true;await gate;return read(...args);};
  const work=h.journal.execute(command());await vi.waitFor(()=>expect(started).toBe(true));h.setScope({...verified,accessEpoch:'2'});release();await expect(work).rejects.toThrow('尚未核对');expect(h.values.size).toBe(0);expect(h.request).not.toHaveBeenCalled();
});
it('unavailable IDB never chooses between contradictory legacy and projection originals',async()=>{
  const h=harness();await expect(h.journal.execute(command())).rejects.toThrow();const slot=personalCommandStorageKey(verified),raw=h.values.get(slot)!,different=JSON.stringify({...JSON.parse(raw),messageId:id});h.legacyValues.set(slot,different);const before=[...h.legacyValues];
  h.slots.read=async()=>{throw new BrowserOperationSlotUnavailable();};await expect(h.journal.recover()).rejects.toThrow('不一致');await expect(h.journal.execute(command())).rejects.toThrow('没有发送');expect(h.request).toHaveBeenCalledTimes(1);expect([...h.legacyValues]).toEqual(before);
});

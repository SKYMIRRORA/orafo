import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import { NodeConversationArchiveJournal,nodeArchiveDigest,nodeArchiveStorageKey,type NodeArchiveRequest } from './node-conversation-archive-journal';
import { operationSlotFake } from './browser-operation-slots.test-support';
import { BrowserOperationSlotUnavailable } from './browser-operation-slots';
import { activateSessionScope,clearSessionScope } from './session-scope';
import { OrafoApiError } from './http';
import type { CacheScope } from './cache/scope';
import type { Session } from './types';
const id=(n:number)=>`10000000-0000-4000-8000-${String(n).padStart(12,'0')}`;
const session={role:'owner',csrfToken:'A',user:{id:id(1),name:'A',role:'owner'},workspace:{id:id(2),name:'W',role:'owner'}} as Session;
const verified:CacheScope={schemaVersion:1,authorityId:id(3),dataEpoch:'1',accessEpoch:'1',workspaceId:id(2),actorId:id(1),serverTime:'2026-10-25T00:00:00Z'};
const request=():NodeArchiveRequest=>({operationId:id(7),projectId:id(4),branchId:id(5),targetObjectId:id(6),expectedMetadataRevision:'1',archived:true});
function harness(){
 const fake=operationSlotFake();let scope:CacheScope|null=verified,alive=true;
 const http=vi.fn(async()=>{throw new Error('lost ACK');});
 const deps={projectId:id(4),branchId:id(5),getScope:()=>scope,isCurrent:()=>alive,storage:fake.storage,slots:fake.slots,http:{request:http as never},notify:()=>{}};
 const journal=new NodeConversationArchiveJournal(deps),key=nodeArchiveStorageKey(verified,id(4),id(5));
 const receipt=(state:'applied'|'conflict'='applied')=>{const entry=JSON.parse(fake.values.get(key)!);return{schemaVersion:1,workspaceId:id(2),actorId:id(1),threadId:entry.threadId,request:entry.request,requestDigest:entry.requestDigest,state,metadataRevision:String(BigInt(entry.request.expectedMetadataRevision)+BigInt(1)),archived:state==='applied'?entry.request.archived:false,recordedAt:'2026-10-25T00:00:00Z'};};
 return{...fake,http,deps,journal,key,receipt,setScope:(next:CacheScope|null)=>{scope=next;},close:()=>{alive=false;}};
}
beforeEach(()=>{clearSessionScope();activateSessionScope(session);vi.stubGlobal('isSecureContext',true);vi.stubGlobal('navigator',{locks:{request:async(name:string,options:LockOptions,action:(lock:Lock)=>unknown)=>action({name,mode:options.mode??'exclusive'} as Lock)}});});
afterEach(()=>vi.unstubAllGlobals());
it('commits metadata before POST and a reopened journal only GETs the original operation',async()=>{
 const h=harness();h.http.mockImplementationOnce(async()=>{expect(JSON.parse(h.values.get(h.key)!).request.operationId).toBe(id(7));throw new Error('lost ACK');});await expect(h.journal.execute(id(8),request())).rejects.toThrow('lost');
 const raw=h.values.get(h.key)!;expect(raw).not.toContain('instruction');expect(raw).not.toContain('title');expect(raw).not.toContain('draft');expect(raw).not.toContain('text');
 const reopened=new NodeConversationArchiveJournal(h.deps);h.http.mockResolvedValueOnce(h.receipt() as never);expect((await reopened.recover()).state).toBe('applied');expect(h.http.mock.calls.map(call=>(call as unknown[])[0])).toEqual(['POST','GET']);expect((h.http.mock.calls[1] as unknown[])[1]).toBe(`/runtime/node-conversations/${id(8)}/archive-operations/${id(7)}`);expect(await reopened.read()).toBeNull();
});
for(const status of [404,503])it(`original GET${status} keeps the exact ID and prevents another POST`,async()=>{
 const h=harness();await expect(h.journal.execute(id(8),request())).rejects.toThrow();const raw=h.values.get(h.key);h.http.mockRejectedValueOnce(new OrafoApiError(status,{code:'unavailable',message:'not proof of absence'}));await expect(h.journal.recover()).rejects.toThrow();expect(h.values.get(h.key)).toBe(raw);await expect(h.journal.execute(id(9),{...request(),operationId:id(10)})).rejects.toThrow('尚待核对');expect(h.http).toHaveBeenCalledTimes(2);
});
it('a known CAS refusal is proved by original GET and remains separate from the current state',async()=>{
 const h=harness();h.http.mockRejectedValueOnce(new OrafoApiError(409,{code:'NODE_CONVERSATION_METADATA_CONFLICT',message:'metadata changed'}));h.http.mockImplementationOnce(async()=>h.receipt('conflict') as never);const out=await h.journal.execute(id(8),request());expect(out.state).toBe('conflict');expect(out.archived).toBe(false);expect(await h.journal.read()).toBeNull();expect(h.http.mock.calls.map(call=>(call as unknown[])[0])).toEqual(['POST','GET']);
});
it('local auth_scope_changed is never a definite refusal and does not clear the pointer',async()=>{
 const h=harness();h.http.mockRejectedValueOnce(new OrafoApiError(401,{code:'auth_scope_changed',message:'local guard'}));await expect(h.journal.execute(id(8),request())).rejects.toThrow('local guard');expect((await h.journal.read())?.request.operationId).toBe(id(7));expect(h.http).toHaveBeenCalledTimes(1);
});
for(const patch of [{actorId:id(99)},{workspaceId:id(99)},{threadId:id(99)},{requestDigest:'0'.repeat(64)},{text:'must-not-be-returned'}])it(`forged metadata ${Object.keys(patch)[0]} cannot clear the operation`,async()=>{
 const h=harness();await expect(h.journal.execute(id(8),request())).rejects.toThrow();h.http.mockResolvedValueOnce({...h.receipt(),...patch} as never);await expect(h.journal.recover()).rejects.toThrow();expect(h.values.has(h.key)).toBe(true);
});
for(const invalid of [{targetObjectId:'00000000-0000-0000-0000-000000000000'},{branchId:id(99)},{expectedMetadataRevision:'9007199254740993.0'},{expectedMetadataRevision:'9223372036854775808'}])it(`invalid scope/revision is rejected before persistence ${JSON.stringify(invalid)}`,async()=>{
 const h=harness();await expect(h.journal.execute(id(8),{...request(),...invalid})).rejects.toThrow();expect(h.values.size).toBe(0);expect(h.http).not.toHaveBeenCalled();
});
it('a committed IDB pointer survives optional projection quota, while IDB failure sends zero requests',async()=>{
 const h=harness();h.storage.setItem=()=>{throw new Error('projection quota');};await expect(h.journal.execute(id(8),request())).rejects.toThrow('lost');expect((await h.journal.read())?.request.operationId).toBe(id(7));
 const failed=harness();failed.slots.compareAndSet=async()=>{throw new BrowserOperationSlotUnavailable();};await expect(failed.journal.execute(id(8),request())).rejects.toThrow('没有发送');expect(failed.http).not.toHaveBeenCalled();
});
for(const gate of ['missing','insecure'])it(`${gate} native gate sends no new operation but permits original GET while retaining its pointer`,async()=>{
 const h=harness();await expect(h.journal.execute(id(8),request())).rejects.toThrow();const raw=h.values.get(h.key),receipt=h.receipt();if(gate==='missing')vi.stubGlobal('navigator',{});else vi.stubGlobal('isSecureContext',false);
 const fresh=harness();await expect(fresh.journal.execute(id(8),request())).rejects.toThrow('没有发送');expect(fresh.http).not.toHaveBeenCalled();h.http.mockResolvedValueOnce(receipt as never);expect((await h.journal.recover()).localPendingRetained).toBe(true);expect(h.values.get(h.key)).toBe(raw);
});
it('IDB unavailable recovery reads only the existing projection, never clears or resends it',async()=>{
 const h=harness();await expect(h.journal.execute(id(8),request())).rejects.toThrow();const raw=h.values.get(h.key),receipt=h.receipt();h.slots.read=async()=>{throw new BrowserOperationSlotUnavailable();};h.http.mockResolvedValueOnce(receipt as never);expect((await h.journal.recover()).localPendingRetained).toBe(true);expect(h.values.get(h.key)).toBe(raw);await expect(h.journal.execute(id(8),request())).rejects.toThrow();expect(h.http).toHaveBeenCalledTimes(2);
});
it('projection quota followed by IDB loss may query the in-memory original ID but cannot clear it',async()=>{
 const h=harness();h.storage.setItem=()=>{throw new Error('projection quota');};await expect(h.journal.execute(id(8),request())).rejects.toThrow('lost');const receipt=h.receipt(),raw=h.values.get(h.key);h.slots.read=async()=>{throw new BrowserOperationSlotUnavailable();};h.http.mockResolvedValueOnce(receipt as never);expect((await h.journal.recover()).localPendingRetained).toBe(true);expect(h.values.get(h.key)).toBe(raw);expect(h.http).toHaveBeenCalledTimes(2);
});
for(const phase of['POST','GET'])it(`${phase} late A to B to A cannot clear the original across session generations`,async()=>{
 const h=harness();if(phase==='GET')await expect(h.journal.execute(id(8),request())).rejects.toThrow();let release!:(value:unknown)=>void;h.http.mockImplementationOnce(()=>new Promise(resolve=>{release=resolve;}) as never);const work=phase==='POST'?h.journal.execute(id(8),request()):h.journal.recover();await vi.waitFor(()=>expect(release).toBeTypeOf('function'));const raw=h.values.get(h.key),receipt=h.receipt();activateSessionScope({...session,user:{...session.user,id:id(99)}});activateSessionScope(session);release(receipt);await expect(work).rejects.toThrow('已变化');expect(h.values.get(h.key)).toBe(raw);
});
for(const phase of ['POST','GET'])for(const change of ['actor','authority','data','access','new-CSRF','closed'])it(`${phase} late ${change} cannot clear the original or write a new scope`,async()=>{
 const h=harness();if(phase==='GET')await expect(h.journal.execute(id(8),request())).rejects.toThrow();let finish!:(value:unknown)=>void;h.http.mockImplementationOnce(()=>new Promise(resolve=>{finish=resolve;}) as never);const work=phase==='POST'?h.journal.execute(id(8),request()):h.journal.recover();await vi.waitFor(()=>expect(finish).toBeTypeOf('function'));const raw=h.values.get(h.key),receipt=h.receipt();
 if(change==='actor'){activateSessionScope({...session,user:{...session.user,id:id(99)}});h.setScope({...verified,actorId:id(99)});}if(change==='authority')h.setScope({...verified,authorityId:id(99)});if(change==='data')h.setScope({...verified,dataEpoch:'2'});if(change==='access')h.setScope({...verified,accessEpoch:'2'});if(change==='new-CSRF')activateSessionScope({...session,csrfToken:'new'});if(change==='closed')h.close();finish(receipt);await expect(work).rejects.toThrow('已变化');expect(h.values.get(h.key)).toBe(raw);expect(h.values.size).toBe(1);
});
it('same-namespace changed access permits only an explicit, freshly authorized original GET',async()=>{
 const h=harness();await expect(h.journal.execute(id(8),request())).rejects.toThrow();const receipt=h.receipt();h.setScope({...verified,accessEpoch:'2'});await expect(h.journal.execute(id(8),request())).rejects.toThrow('尚待核对');h.http.mockResolvedValueOnce(receipt as never);expect((await h.journal.recover()).state).toBe('applied');expect(await h.journal.read()).toBeNull();expect(h.http).toHaveBeenCalledTimes(2);
});
it('revision digests preserve integer strings above JS safe range and differ by original metadata',async()=>{const a=await nodeArchiveDigest(id(8),{...request(),expectedMetadataRevision:'9007199254740993'}),b=await nodeArchiveDigest(id(8),{...request(),expectedMetadataRevision:'9007199254740992'});expect(a).not.toBe(b);});
it('matches the real typed Go golden vector without converting a large revision into a JS number',async()=>{expect(await nodeArchiveDigest(id(8),{...request(),expectedMetadataRevision:'9007199254740993'})).toBe('be798c35572b735936aaaeaa0ab2bcee9a9aa00a9a4616f963a2a04ce187f370');});
it('closing while native prepare is queued prevents both committed metadata and HTTP',async()=>{
 const h=harness();let grant!:()=>void,alive=true;const requested=vi.fn((name:string,options:LockOptions,action:(lock:Lock)=>unknown)=>new Promise((resolve,reject)=>{grant=()=>{try{resolve(action({name,mode:'exclusive'} as Lock));}catch(error){reject(error);}};}));vi.stubGlobal('navigator',{locks:{request:requested}});const work=h.journal.execute(id(8),request(),()=>alive);await vi.waitFor(()=>expect(requested).toHaveBeenCalledOnce());alive=false;grant();await expect(work).rejects.toThrow('已变化');expect(h.values.size).toBe(0);expect(h.http).not.toHaveBeenCalled();
});
it('a late original GET cannot clear a newer valid operation entry',async()=>{
 const h=harness();await expect(h.journal.execute(id(8),request())).rejects.toThrow();const receipt=h.receipt();h.http.mockImplementationOnce(async()=>{const next=JSON.parse(h.values.get(h.key)!);next.request.operationId=id(99);h.values.set(h.key,JSON.stringify(next));return receipt as never;});await expect(h.journal.recover()).rejects.toThrow('尚待核对');expect(JSON.parse(h.values.get(h.key)!).request.operationId).toBe(id(99));
});
it('closing while the original proved GET waits for its short clear lock retains the pointer',async()=>{
 const h=harness();await expect(h.journal.execute(id(8),request())).rejects.toThrow();const receipt=h.receipt(),raw=h.values.get(h.key);h.http.mockResolvedValueOnce(receipt as never);let release!:()=>void;const queued=vi.fn((name:string,_options:LockOptions,action:(lock:Lock)=>unknown)=>new Promise((resolve,reject)=>{release=()=>{try{resolve(action({name,mode:'exclusive'} as Lock));}catch(error){reject(error);}};}));vi.stubGlobal('navigator',{locks:{request:queued}});const work=h.journal.recover();await vi.waitFor(()=>expect(release).toBeTypeOf('function'));h.close();release();await expect(work).rejects.toThrow('已变化');expect(h.values.get(h.key)).toBe(raw);expect(h.http).toHaveBeenCalledTimes(2);
});

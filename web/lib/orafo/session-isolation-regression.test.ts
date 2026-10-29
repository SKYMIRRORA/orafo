import { afterEach, expect, it, vi } from 'vitest';
import { api, createHttp, OrafoApiError } from './http';
import { currentSession, login } from './auth';
import { createDevSessionAccess } from './dev-auth';
import { activateSessionScope, clearSessionScope, getSessionScope } from './session-scope';
import { KnowledgePermissionClient } from './knowledge';
import * as sessionState from './session-scope';
import { runSessionSignOut, type SessionSignOutFrame } from './session-operation';
const a='11111111-1111-4111-8111-111111111111',b='22222222-2222-4222-8222-222222222222',w='33333333-3333-4333-8333-333333333333',m='44444444-4444-4444-8444-444444444444';
const session=(id:string)=>({role:'owner',user:{id,name:id,role:'owner'},workspace:{id:w,name:'synthetic',role:'owner'},csrfToken:'synthetic-'+id});
function deferred<T>(){let resolve!:(v:T)=>void;const promise=new Promise<T>(yes=>{resolve=yes});return{promise,resolve};}
const json=(body:unknown,status=200)=>new Response(JSON.stringify(body),{status,headers:{'Content-Type':'application/json'}});
afterEach(()=>{vi.restoreAllMocks();vi.unstubAllGlobals();clearSessionScope();api.setCsrf(null);});

it('SAFE: old CSRF parsing must not invoke recovery after a replacement identity',async()=>{
 activateSessionScope(session(a));const body=deferred<unknown>(),response=json({},403),recover=vi.fn(async()=>false);
 vi.spyOn(response,'clone').mockReturnValue({json:()=>body.promise} as Response);
 const http=createHttp({guardSessionScope:true,fetchImpl:vi.fn(async()=>response),recoverUnauthorized:recover});
 const pending=http.request('POST','/private',{});const outcome=pending.catch(error=>error);
 await vi.waitFor(()=>expect(response.clone).toHaveBeenCalled());activateSessionScope(session(b));body.resolve({code:'csrf_failed'});await outcome;
 expect(recover).not.toHaveBeenCalled();
});
it('SAFE: false recovery on a Blob request must recheck before unauthorized side effects',async()=>{
 activateSessionScope(session(a));const recovery=deferred<boolean>(),recover=vi.fn(()=>recovery.promise),denied=vi.fn();
 const http=createHttp({guardSessionScope:true,fetchImpl:vi.fn(async()=>json({code:'unauthenticated',message:'old A'},401)),recoverUnauthorized:recover,onUnauthorized:denied});
 const outcome=http.requestBlob('GET','/private/file').catch(error=>error);await vi.waitFor(()=>expect(recover).toHaveBeenCalledTimes(1));activateSessionScope(session(b));recovery.resolve(false);await outcome;
 expect(denied).not.toHaveBeenCalled();
});
it('SAFE: actual currentSession late A 401 must keep B active',async()=>{
 activateSessionScope(session(a));const response=deferred<Response>();vi.stubGlobal('fetch',vi.fn(()=>response.promise));
 const outcome=currentSession(),rejected=expect(outcome).rejects.toMatchObject({code:'auth_scope_changed'});activateSessionScope(session(b));response.resolve(json({code:'unauthenticated',message:'old A'},401));await rejected;
 expect(getSessionScope()).toMatchObject({identity:`${w}:${b}`,phase:'active'});
});
it('SAFE: dev GET restoration must not publish A after B became current',async()=>{
 activateSessionScope(session(a));const response=deferred<Response>(),applied=vi.fn(),access=createDevSessionAccess({enabled:true,fetchImpl:vi.fn(()=>response.promise),onSession:applied});
 const restore=access.restore(true);await Promise.resolve();activateSessionScope(session(b));response.resolve(json(session(a)));await restore;expect(applied).not.toHaveBeenCalled();
});
it('an ordinary anonymous 401 still returns the login state without a dev POST',async()=>{
 clearSessionScope();const fetcher=vi.fn(async(_url:RequestInfo|URL,_init?:RequestInit)=>json({code:'unauthenticated',message:'login required'},401));vi.stubGlobal('fetch',fetcher);
 expect(await currentSession()).toBeNull();expect(fetcher).toHaveBeenCalledTimes(1);expect(fetcher.mock.calls[0][0]).toContain('/auth/session');
});
it('a queued real unauthorized rejection cannot become anonymous after B activates before catch',async()=>{
 activateSessionScope(session(a));let reject!:(error:unknown)=>void;const response=new Promise<never>((_resolve,no)=>{reject=no});vi.spyOn(api,'request').mockReturnValueOnce(response);
 const reading=currentSession(),rejected=expect(reading).rejects.toMatchObject({code:'auth_scope_changed'});reject(new OrafoApiError(401,{code:'unauthenticated',message:'old A'}));activateSessionScope(session(b));await rejected;
 expect(getSessionScope()).toMatchObject({identity:`${w}:${b}`,phase:'active'});
});
it('a current real 401 keeps the existing one-generation suspension and resolves null',async()=>{
 activateSessionScope(session(a));const generation=getSessionScope().generation;const fetcher=vi.fn(async()=>json({code:'unauthenticated',message:'A expired'},401));vi.stubGlobal('fetch',fetcher);
 expect(await currentSession()).toBeNull();expect(getSessionScope()).toMatchObject({identity:`${w}:${a}`,phase:'suspended',generation:generation+1});expect(fetcher).toHaveBeenCalledTimes(1);
});
it('a dev GET 401 cannot fall through to a new POST after B replaced the original frame',async()=>{
 activateSessionScope(session(a));const response=deferred<Response>(),applied=vi.fn(),fetcher=vi.fn(()=>response.promise);
 const restore=createDevSessionAccess({enabled:true,fetchImpl:fetcher,onSession:applied}).restore(true);await Promise.resolve();activateSessionScope(session(b));response.resolve(json({code:'unauthenticated',message:'old A'},401));
 expect(await restore).toBeNull();expect(fetcher).toHaveBeenCalledTimes(1);expect(applied).not.toHaveBeenCalled();
});
it('dev GET emits no cookie-change notice and a verified dev POST emits exactly one',async()=>{
 clearSessionScope();const notice=vi.spyOn(sessionState,'notifySessionChange');
 await createDevSessionAccess({enabled:true,fetchImpl:vi.fn(async()=>json(session(a)))}).restore(true);expect(notice).not.toHaveBeenCalled();
 await createDevSessionAccess({enabled:true,fetchImpl:vi.fn(async()=>json(session(a)))}).restore(false);expect(notice).toHaveBeenCalledTimes(1);
});
it('a sign-out callback captured by A cannot start logout after B is rendered',async()=>{
 const original:SessionSignOutFrame={epoch:1,identity:a,generation:1,anonymous:false},action=vi.fn(async()=>{}),apply=vi.fn();
 await runSessionSignOut(original,()=>({...original,epoch:2,identity:b,generation:2}),action,apply);expect(action).not.toHaveBeenCalled();expect(apply).not.toHaveBeenCalled();
});
it('a pending old sign-out cannot apply login over a newer rendered frame',async()=>{
 const original:SessionSignOutFrame={epoch:1,identity:a,generation:1,anonymous:false},pending=deferred<void>(),apply=vi.fn();let current=original;
 const exiting=runSessionSignOut(original,()=>current,()=>pending.promise,apply);current={epoch:2,identity:b,generation:2,anonymous:false};pending.resolve();await exiting;expect(apply).not.toHaveBeenCalled();
});
it('a same-actor replacement generation cannot use the old rendered sign-out action',async()=>{
 const original:SessionSignOutFrame={epoch:1,identity:a,generation:1,anonymous:false},action=vi.fn(async()=>{}),apply=vi.fn();
 await runSessionSignOut(original,()=>({...original,generation:3}),action,apply);expect(action).not.toHaveBeenCalled();expect(apply).not.toHaveBeenCalled();
});
it('the current rendered sign-out performs one action and applies its own anonymous result',async()=>{
 const original:SessionSignOutFrame={epoch:1,identity:a,generation:1,anonymous:false};let current=original;const apply=vi.fn(),action=vi.fn(async()=>{current={...original,generation:3,anonymous:true}});
 await runSessionSignOut(original,()=>current,action,apply);expect(action).toHaveBeenCalledTimes(1);expect(apply).toHaveBeenCalledTimes(1);
});
it('an actual late login 401 cannot expire a newer successful login',async()=>{
 clearSessionScope();const old=deferred<Response>();vi.stubGlobal('fetch',vi.fn((_url:string,init?:RequestInit)=>JSON.parse(String(init?.body)).name==='a'?old.promise:Promise.resolve(json(session(b)))));
 const older=login('a','synthetic'),rejected=expect(older).rejects.toMatchObject({code:'auth_scope_changed'});await login('b','synthetic');old.resolve(json({code:'unauthenticated',message:'old A'},401));await rejected;
 expect(getSessionScope()).toMatchObject({identity:`${w}:${b}`,phase:'active'});
});
it('an old dev POST cannot publish while a newer explicit login is still pending',async()=>{
 clearSessionScope();const dev=deferred<Response>(),next=deferred<Response>(),applied=vi.fn();
 const restore=createDevSessionAccess({enabled:true,fetchImpl:vi.fn(()=>dev.promise),onSession:applied}).restore();await Promise.resolve();vi.stubGlobal('fetch',vi.fn(()=>next.promise));
 const signingIn=login('b','synthetic');dev.resolve(json(session(a)));expect(await restore).toBeNull();expect(applied).not.toHaveBeenCalled();next.resolve(json(session(b)));await signingIn;
 expect(getSessionScope()).toMatchObject({identity:`${w}:${b}`,phase:'active'});
});
function permission(){const values=new Map<string,string>();const storage={getItem:(key:string)=>values.get(key)??null,setItem:(key:string,value:string)=>{values.set(key,value)}};return{client:new KnowledgePermissionClient(`${w}:${a}`,{storage,current:()=>`${w}:${a}`}),values};}
const receipt=(body:any)=>({commandId:body.commandId,knowledgeId:m,action:body.action,sourceRevision:body.expectedRevision+1,permissionRevision:body.expectedPermissionRevision+1,status:'revoked',sourceDigest:'a'.repeat(64),createdAt:'2026-10-28T00:00:00Z'});
it('SAFE: old knowledge permission intent must not POST under B after its digest await',async()=>{
 activateSessionScope(session(a));api.setCsrf(session(a).csrfToken);const {client}=permission();
 const fetcher=vi.fn(async(_url:string,init?:RequestInit)=>json(receipt(JSON.parse(String(init?.body)))));vi.stubGlobal('fetch',fetcher);
 const outcome=client.command({id:m,revision:3} as never,'withdraw').catch(error=>error);activateSessionScope(session(b));api.setCsrf(session(b).csrfToken);await outcome;
 expect(fetcher).not.toHaveBeenCalled();
});
it('SAFE: late accepted knowledge permission ACK retains pending original ID rather than rejected',async()=>{
 activateSessionScope(session(a));const {client}=permission(),response=deferred<Response>();let request:any;
 const fetcher=vi.fn((_url:string,init?:RequestInit)=>{request=JSON.parse(String(init?.body));return response.promise});vi.stubGlobal('fetch',fetcher);
 const outcome=client.command({id:m,revision:3} as never,'withdraw').catch(error=>error);await vi.waitFor(()=>expect(fetcher).toHaveBeenCalledTimes(1));activateSessionScope(session(b));response.resolve(json(receipt(request)));await outcome;
 expect(client.operations()).toHaveLength(1);expect(client.operations()[0].state).toBe('pending');
 const original=client.operations()[0];await expect(client.recover(original)).rejects.toMatchObject({code:'auth_scope_changed'});expect(fetcher).toHaveBeenCalledTimes(1);
 activateSessionScope({...session(a),csrfToken:'same-actor-restored'});fetcher.mockImplementation(async(_url:string,init?:RequestInit)=>{expect(init?.method).toBe('GET');expect(_url).toContain(original.commandId);return json(receipt(request));});
 await client.recover(original);expect(fetcher).toHaveBeenCalledTimes(2);expect(client.operations()[0].commandId).toBe(original.commandId);expect(client.operations()[0].state).toBe('accepted');
});

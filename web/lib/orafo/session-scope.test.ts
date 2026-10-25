import { afterEach, describe, expect, it, vi } from 'vitest';
import { activateSessionScope, clearSessionScope, getSessionScope, onExternalSessionChange, receiveSessionNotice, suspendSessionScope } from './session-scope';
import { createHttp } from './http';
import { ProjectSync } from './sync';
import { snapshotToProject } from './mapping';
import { snapshotFixture } from './fixtures';
import { PersonalAgentRuntimeClient } from './personal-agent-runtime';
import { NodeConversationHistoryClient } from './node-conversation-history';
import type { Session } from './types';

const session = (user='A',token='a'): Session => ({role:'owner',user:{id:user,name:user,role:'owner'},workspace:{id:'workspace',name:'工作室',role:'owner'},csrfToken:token});
function deferred<T>() { let resolve!: (value:T)=>void; const promise=new Promise<T>(r=>{resolve=r;});return{promise,resolve}; }
function storage(){const rows=new Map<string,string>();return{getItem:(key:string)=>rows.get(key)??null,setItem:(key:string,value:string)=>{rows.set(key,value);},removeItem:(key:string)=>{rows.delete(key);}};}
afterEach(()=>{clearSessionScope();vi.useRealTimers();});

describe('session generation boundaries',()=>{
  it('binds JSON and blob requests to the originally captured principal and omits identity on authentication reads',async()=>{
    activateSessionScope(session());const fetchImpl=vi.fn(async(_input:RequestInfo|URL,_init?:RequestInit)=>new Response('{"ok":true}',{headers:{'Content-Type':'application/json'}}));
    const http=createHttp({fetchImpl,guardSessionScope:true});await http.request('GET','/private');await http.requestBlob('GET','/private/file');await http.request('GET','/auth/session');
    for(const call of fetchImpl.mock.calls.slice(0,2)){const headers=new Headers((call[1] as RequestInit).headers);expect(headers.get('X-ORAFO-Workspace-ID')).toBe('workspace');expect(headers.get('X-ORAFO-Actor-ID')).toBe('A');}
    expect(new Headers((fetchImpl.mock.calls[2][1] as RequestInit).headers).get('X-ORAFO-Actor-ID')).toBeNull();
  });
  it('suspends old projections immediately after a cross-tab notice and processes each notice once',()=>{
    activateSessionScope(session());const changed=vi.fn(),stop=onExternalSessionChange(changed);const notice={version:1,source:'another-tab',nonce:'one-account-change'};
    receiveSessionNotice(notice);expect(getSessionScope().phase).toBe('suspended');expect(changed).toHaveBeenCalledOnce();receiveSessionNotice(notice);expect(changed).toHaveBeenCalledOnce();
    const firstGeneration=getSessionScope().generation;receiveSessionNotice({...notice,nonce:'second-account-change'});expect(getSessionScope().generation).toBe(firstGeneration+1);expect(changed).toHaveBeenCalledTimes(2);stop();
  });
  it.each(['other-account','same-account'] as const)('rejects a late successful response after %s login',async change=>{
    activateSessionScope(session());const pending=deferred<Response>();const fetchImpl=vi.fn(()=>pending.promise);
    const http=createHttp({fetchImpl,guardSessionScope:true});const request=http.request('GET','/private');
    const rejected=expect(request).rejects.toMatchObject({code:'auth_scope_changed'});
    activateSessionScope(session(change==='other-account'?'B':'A','renewed'));
    pending.resolve(new Response('{"private":"A"}',{headers:{'Content-Type':'application/json'}}));await rejected;
    expect(fetchImpl).toHaveBeenCalledTimes(1);
  });
  it('never resends an original POST with credentials from a renewed session',async()=>{
    activateSessionScope(session());let http:ReturnType<typeof createHttp>;
    const fetchImpl=vi.fn(async()=>new Response('{"code":"unauthenticated","message":"expired"}',{status:401,headers:{'Content-Type':'application/json'}}));
    http=createHttp({fetchImpl,guardSessionScope:true,recoverUnauthorized:async()=>{activateSessionScope(session('B','new'));http.setCsrf('new');return true;}});http.setCsrf('old');
    await expect(http.request('POST','/runtime/runs',{id:'original'})).rejects.toMatchObject({code:'auth_scope_changed'});
    expect(fetchImpl).toHaveBeenCalledTimes(1);
  });
  it('pauses pending project edits and only reads on revalidation; explicit save writes afterward',async()=>{
    vi.useFakeTimers();const transport=vi.fn(async()=>({commandId:'ack',projectRevision:5,revisions:{}}));const fetchSnapshot=vi.fn(async()=>snapshotFixture());
    const sync=new ProjectSync({initial:snapshotToProject(snapshotFixture()),transport,fetchSnapshot,onRemote:vi.fn(),onError:vi.fn()});
    sync.update({...sync.project,title:'仍未保存的修改'});sync.suspend();await vi.advanceTimersByTimeAsync(2000);expect(transport).not.toHaveBeenCalled();
    await sync.revalidate();expect(fetchSnapshot).toHaveBeenCalledOnce();expect(sync.project.title).toBe('仍未保存的修改');expect(transport).not.toHaveBeenCalled();
    await sync.flush();expect(transport).toHaveBeenCalled();sync.dispose();
  });
  it('invalidates history clients synchronously before React unmounts them',()=>{
    activateSessionScope(session());const http={request:vi.fn(async()=>({}))} as never;
    const personal=new PersonalAgentRuntimeClient('authority:epoch:workspace:A',http,{storage:storage()});
    const node=new NodeConversationHistoryClient('project','branch','authority:epoch:workspace:A',http,storage());personal.activate();node.activate();
    const previous=getSessionScope().generation;suspendSessionScope();expect(getSessionScope().generation).toBeGreaterThan(previous);
    expect(personal.getSnapshot().accessRevoked).toBe(true);expect(personal.getSnapshot().detail).toBeNull();
    expect(node.getSnapshot().accessRevoked).toBe(true);expect(node.getSnapshot().detail).toBeNull();
    expect(()=>node.noteRun('11111111-1111-4111-8111-111111111111','22222222-2222-4222-8222-222222222222')).toThrow();personal.dispose();node.dispose();
  });
});

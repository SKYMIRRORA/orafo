import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from './http';
import { activateSessionScope, clearSessionScope } from './session-scope';
import { duplicateProjectRemote, prepareLeasedCommand, sendLeasedCommand, sendPreparedLeasedCommand, isPreparedCommandNotDispatched } from './projects';
import { snapshotToProject } from './mapping';
import { snapshotFixture } from './fixtures';
import type { Session } from './types';

const account=(id:string):Session=>({role:'owner',user:{id,name:id,role:'owner'},workspace:{id:'workspace',name:'工作室',role:'owner'},csrfToken:id});
function deferred<T>(){let resolve!:(v:T)=>void;const promise=new Promise<T>(r=>{resolve=r;});return{promise,resolve};}
afterEach(()=>{clearSessionScope();vi.restoreAllMocks();});
describe('multi-step project operations hold the original session',()=>{
  it('refuses a prepared command belonging to another authenticated account before any request',async()=>{
    activateSessionScope(account('B'));const request=vi.spyOn(api,'request');
    const body=prepareLeasedCommand({workspaceId:'workspace',actorId:'A'},snapshotToProject(snapshotFixture()).index,{type:'project.rename',payload:{name:'private change'},entityIds:[],expected:{},refetchAfter:false});
    const failure=await sendPreparedLeasedCommand(body).catch(error=>error);
    expect(isPreparedCommandNotDispatched(failure)).toBe(true);expect(request).not.toHaveBeenCalled();
  });
  it('keeps a posted command uncertain after account change rather than attesting it was not sent',async()=>{
    activateSessionScope(account('A'));const final=deferred<unknown>();let entered!:()=>void;const posted=new Promise<void>(resolve=>{entered=resolve;});
    const request=vi.spyOn(api,'request').mockImplementation((async(_method:string,path:string)=>{if(path.endsWith('/lease-requirements'))return{required:[]};entered();return final.promise;}) as never);
    const body=prepareLeasedCommand({workspaceId:'workspace',actorId:'A'},snapshotToProject(snapshotFixture()).index,{type:'project.rename',payload:{name:'private change'},entityIds:[],expected:{},refetchAfter:false});
    const work=sendPreparedLeasedCommand(body).catch(error=>error);await posted;activateSessionScope(account('B'));final.resolve({commandId:body.commandId,revisions:{}});
    const failure=await work;expect(failure).toMatchObject({code:'auth_scope_changed'});expect(isPreparedCommandNotDispatched(failure)).toBe(false);expect(request).toHaveBeenCalledTimes(2);
  });
  it('never imports an archive exported under another account when the blob response arrives late',async()=>{
    activateSessionScope(account('A'));const exported=deferred<Blob>();vi.spyOn(api,'requestBlob').mockReturnValueOnce(exported.promise);const request=vi.spyOn(api,'request');
    const copying=duplicateProjectRemote('original-project','copy'), rejected=expect(copying).rejects.toMatchObject({code:'auth_scope_changed'});
    activateSessionScope(account('B'));exported.resolve(new Blob(['private archive']));await rejected;expect(request).not.toHaveBeenCalled();
  });
  it.each(['requirements','presence','lease'] as const)('stops before the next write when %s outlives the original account',async phase=>{
    activateSessionScope(account('A'));const wait=deferred<unknown>();let started!:()=>void;const entered=new Promise<void>(r=>{started=r;});
    const calls:{method:string;path:string}[]=[];const request=vi.spyOn(api,'request').mockImplementation((async(method:string,path:string)=>{
      calls.push({method,path});
      const current=path.endsWith('/lease-requirements')?'requirements':path.includes('/presence/')?'presence':method==='GET'?'lease':'other';
      if(current===phase){started();return wait.promise;}
      if(current==='requirements')return{required:[{resourceKind:'timeline',resourceId:'timeline'}]};
      if(current==='presence')return{};
      return{generation:0};
    }) as never);
    const operation=sendLeasedCommand(account('A'),snapshotToProject(snapshotFixture()).index,{type:'project.rename',payload:{name:'private change'},entityIds:[],expected:{},refetchAfter:false}), rejected=expect(operation).rejects.toMatchObject({code:'auth_scope_changed'});
    await entered;const before=calls.length;activateSessionScope(account('B'));wait.resolve(phase==='requirements'?{required:[{resourceKind:'timeline',resourceId:'timeline'}]}:phase==='lease'?{generation:0}:{});await rejected;
    expect(request).toHaveBeenCalledTimes(before);expect(calls.some(call=>call.path.endsWith('/commands'))).toBe(false);
    expect(calls.some(call=>call.method==='POST'&&call.path.includes('/edit-leases/'))).toBe(false);
  });
});

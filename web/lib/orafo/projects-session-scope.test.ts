import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, createHttp } from './http';
import { activateSessionScope, clearSessionScope } from './session-scope';
import { duplicateProjectRemote, prepareLeasedCommand, sendCommand, sendLeasedCommand, sendPreparedLeasedCommand, isPreparedCommandNotDispatched, uploadAsset } from './projects';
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

describe('canvas upload fresh intent through real HTTP authentication recovery', () => {
  it.each(['asset', 'entity'] as const)('does not replay the original %s POST after its view retires during authentication recovery', async kind => {
    activateSessionScope(account('A'));
    const recovery = deferred<boolean>(); let entered!: () => void;
    const started = new Promise<void>(resolve => { entered = resolve; });
    const fetchImpl = vi.fn(async (_input: RequestInfo | URL, _init?: RequestInit) => new Response(JSON.stringify({ code: 'unauthorized' }), { status: 401, headers: { 'Content-Type': 'application/json' } }));
    const http = createHttp({ fetchImpl: fetchImpl as typeof fetch, guardSessionScope: true, recoverUnauthorized: () => { entered(); return recovery.promise; } });
    vi.spyOn(api, 'request').mockImplementation(http.request);
    let current = true;
    const assertCurrent = () => { if (!current) throw new Error('original upload view retired'); };
    const index = snapshotToProject(snapshotFixture()).index;
    const work = (kind === 'asset'
      ? uploadAsset(index.projectId, { branchId: index.branchId, entityId: 'target', file: new Blob(['synthetic video']), name: 'clip.mp4', assertCurrent })
      : sendCommand(account('A'), index, { type: 'entity.create', payload: { id: 'target', type: 'shot' }, entityIds: ['target'], expected: {}, refetchAfter: true }, assertCurrent));
    // HTTP deliberately wraps an unstructured local guard exception as an
    // uncertain transport error. Do not turn that into a definite rejection.
    const rejected = expect(work).rejects.toMatchObject({ status: 0 });
    await started; current = false; recovery.resolve(true); await rejected;
    expect(fetchImpl).toHaveBeenCalledTimes(1);
    expect(fetchImpl.mock.calls[0][1]).toMatchObject({ method: 'POST' });
  });
  it('keeps ordinary same-view upload authentication recovery and its original FormData/idempotency key', async () => {
    activateSessionScope(account('A'));
    const fetchImpl = vi.fn(async (_input: RequestInfo | URL, _init?: RequestInit) => fetchImpl.mock.calls.length === 1
      ? new Response('{}', { status: 401, headers: { 'Content-Type': 'application/json' } })
      : new Response(JSON.stringify({ asset: { id: 'asset' }, take: { id: 'candidate' }, entityId: 'target' }), { headers: { 'Content-Type': 'application/json' } }));
    const recover = vi.fn(async () => true);
    const http = createHttp({ fetchImpl: fetchImpl as typeof fetch, guardSessionScope: true, recoverUnauthorized: recover });
    vi.spyOn(api, 'request').mockImplementation(http.request);
    await expect(uploadAsset('project', { branchId: 'branch', entityId: 'target', file: new Blob(['original']), name: 'clip.mp4', assertCurrent: () => undefined })).resolves.toMatchObject({ take: { id: 'candidate' } });
    expect(recover).toHaveBeenCalledTimes(1); expect(fetchImpl).toHaveBeenCalledTimes(2);
    expect(fetchImpl.mock.calls[0]).toEqual(fetchImpl.mock.calls[1]);
  });
});

import {afterEach,beforeEach,expect,it,vi} from 'vitest';
import {NodeConversationHistoryClient,type NodeConversation} from './node-conversation-history';
import {browserOperationSlots,BrowserOperationSlotUnavailable} from './browser-operation-slots';
import {operationSlotFake} from './browser-operation-slots.test-support';
import {activateSessionScope,clearSessionScope} from './session-scope';
import {cacheScopeNamespace,type CacheScope} from './cache/scope';
import {nodeArchiveDigest,type NodeArchiveRequest} from './node-conversation-archive-journal';
import {OrafoApiError} from './http';
import type {Session} from './types';
const id=(n:number)=>`10000000-0000-4000-8000-${String(n).padStart(12,'0')}`;
const scope:CacheScope={schemaVersion:1,authorityId:id(3),dataEpoch:'1',accessEpoch:'1',workspaceId:id(2),actorId:id(1),serverTime:'2026-10-25T00:00:00Z'};
const session={role:'owner',csrfToken:'A',user:{id:id(1),name:'A',role:'owner'},workspace:{id:id(2),name:'W',role:'owner'}} as Session;
const clients:NodeConversationHistoryClient[]=[];
const pointers=(values:Map<string,string>)=>[...values].filter(([key])=>key.startsWith('orafo:node-conversations:v1:'));
const head=(n:number):NodeConversation=>({id:id(n),workspaceId:id(2),projectId:id(4),branchId:id(5),targetObjectId:id(6),targetTitle:'原节点',targetKind:'script',title:`话题${n}`,headOrder:'0',sourceAvailable:true,readOnly:false,coverage:'complete',archived:false,metadataRevision:'1',createdAt:scope.serverTime,updatedAt:scope.serverTime});
beforeEach(()=>{clearSessionScope();activateSessionScope(session);vi.stubGlobal('isSecureContext',true);vi.stubGlobal('navigator',{locks:{request:async(name:string,options:LockOptions,fn:(lock:Lock)=>unknown)=>fn({name,mode:options.mode} as Lock)}});});
afterEach(()=>{for(const c of clients.splice(0))c.dispose();vi.restoreAllMocks();vi.unstubAllGlobals();});
function fixture(){
 const fake=operationSlotFake();vi.spyOn(browserOperationSlots,'read').mockImplementation(fake.slots.read);vi.spyOn(browserOperationSlots,'compareAndSet').mockImplementation(fake.slots.compareAndSet);
 const rows=[head(8),head(9)];let failList=false;const operations=new Map<string,unknown>();
 const request=vi.fn(async(method:string,path:string,body?:unknown):Promise<unknown>=>{
  const url=new URL(path,'http://fixture');
  if(method==='GET'&&url.pathname==='/runtime/node-conversations'){
   if(failList)throw new OrafoApiError(503,{code:'RUNTIME_UNAVAILABLE',message:'列表暂不可读'});
   const archived=url.searchParams.get('archived')==='true';return{q:url.searchParams.get('q')??'',archived,conversations:rows.filter(row=>row.archived===archived).map(row=>({...row})),nextCursor:null};
  }
  if(method==='POST'){
   const input=body as NodeArchiveRequest,threadId=url.pathname.split('/')[3],row=rows.find(row=>row.id===threadId)!;
   row.archived=input.archived;row.readOnly=input.archived;row.metadataRevision=String(BigInt(row.metadataRevision!)+BigInt(1));
   const receipt={schemaVersion:1,workspaceId:scope.workspaceId,actorId:scope.actorId,threadId,request:input,requestDigest:await nodeArchiveDigest(threadId,input),state:'applied',metadataRevision:row.metadataRevision,archived:row.archived,recordedAt:scope.serverTime};operations.set(input.operationId,receipt);return receipt;
  }
  if(url.pathname.includes('/archive-operations/'))return operations.get(url.pathname.split('/').at(-1)!);
  const row=rows.find(row=>url.pathname.endsWith(row.id));if(row)return{conversation:{...row},turns:[],olderCursor:null};
  throw new Error(path);
 });
 const client=new NodeConversationHistoryClient(id(4),id(5),cacheScopeNamespace(scope),{request:request as never},fake.storage,100000,undefined,()=>scope);clients.push(client);client.activate();
 return{client,request,rows,fake,setFailList:(value:boolean)=>{failList=value;}};
}
it('active/archived filters preserve the selected topic and unsent draft pointer',async()=>{
 const h=fixture();await h.client.initialize(id(6));await h.client.open(id(9));const selected=h.client.getSnapshot().detail,original=pointers(h.fake.legacyValues);h.rows[0].archived=true;
 await h.client.setArchiveFilter(true);expect(h.client.getSnapshot().detail).toBe(selected);expect(h.client.getSnapshot().conversations.map(row=>row.id)).toEqual([id(8)]);expect(h.client.getSnapshot()).toMatchObject({archivedList:true,resultArchivedList:true});expect(pointers(h.fake.legacyValues)).toEqual(original);expect(h.request.mock.calls.every(call=>call[0]==='GET')).toBe(true);
});
it('a failed filter retains the last successful membership and labels its actual filter',async()=>{
 const h=fixture();await h.client.initialize(id(6));const before=h.client.getSnapshot().conversations;h.setFailList(true);await h.client.setArchiveFilter(true);expect(h.client.getSnapshot()).toMatchObject({archivedList:true,resultArchivedList:false,conversations:before,nextCursor:null});expect(h.client.getSnapshot().listError).toContain('保留已有内容');
});
it('a mismatched filter echo is never accepted as an empty archive',async()=>{
 const h=fixture();await h.client.initialize(id(6));const before=h.client.getSnapshot().conversations;h.request.mockResolvedValueOnce({q:'',archived:false,conversations:[]});await h.client.setArchiveFilter(true);expect(h.client.getSnapshot().conversations).toEqual(before);expect(h.client.getSnapshot().resultArchivedList).toBe(false);expect(h.client.getSnapshot().listError).toBeTruthy();
});
it('archiving a different topic refreshes membership without selecting it or rewriting current pointers',async()=>{
 const h=fixture();await h.client.initialize(id(6));await h.client.open(id(9));const selected=h.client.getSnapshot().detail,original=pointers(h.fake.legacyValues);await h.client.setThreadArchived(id(8),true);expect(h.client.getSnapshot().detail).toBe(selected);expect(h.client.getSnapshot().conversations.map(row=>row.id)).toEqual([id(9)]);expect(pointers(h.fake.legacyValues)).toEqual(original);expect(h.client.getSnapshot().archivePending).toBeNull();expect(h.request.mock.calls.filter(call=>call[0]==='POST')).toHaveLength(1);
});
it('current archive blocks fresh sends without changing headOrder and explicit restore reopens sending',async()=>{
 const h=fixture();await h.client.initialize(id(6));await h.client.open(id(8));await h.client.setThreadArchived(id(8),true);expect(h.client.getSnapshot().detail?.conversation).toMatchObject({id:id(8),archived:true,headOrder:'0',metadataRevision:'2'});await expect(h.client.prepare(id(6))).rejects.toThrow('归档');await h.client.setThreadArchived(id(8),false);expect((await h.client.prepare(id(6))).threadId).toBe(id(8));expect(h.client.getSnapshot().detail?.conversation.metadataRevision).toBe('3');
});
it('confirmed operation remains confirmed when current list refresh fails',async()=>{
 const h=fixture();await h.client.initialize(id(6));await h.client.open(id(8));h.setFailList(true);await h.client.setThreadArchived(id(8),true);expect(h.client.getSnapshot().archivePending).toBeNull();expect(h.client.getSnapshot().archiveNotice).toContain('无需重发');expect(h.client.getSnapshot().archiveNotice).toContain('已确认');expect(h.client.getSnapshot().detail?.conversation.archived).toBe(true);
});
it('a closed owner rejects before any original ID is persisted or POSTed',async()=>{
 const h=fixture();await h.client.initialize(id(6));await expect(h.client.setThreadArchived(id(8),true,()=>false)).rejects.toThrow('页面已变化');expect(h.fake.values.size).toBe(0);expect(h.request.mock.calls.filter(call=>call[0]==='POST')).toHaveLength(0);expect(h.client.getSnapshot().archiveBusy).toBe(false);
});
it('an authoritative empty read cannot erase a definite before-POST persistence failure',async()=>{
 const h=fixture();await h.client.initialize(id(6));vi.mocked(browserOperationSlots.compareAndSet).mockRejectedValueOnce(new BrowserOperationSlotUnavailable());await expect(h.client.setThreadArchived(id(8),true)).rejects.toThrow('没有发送');expect(h.client.getSnapshot().archiveError).toContain('没有发送');await h.client.refreshArchiveState();expect(h.client.getSnapshot().archiveError).toContain('没有发送');expect(h.request.mock.calls.filter(call=>call[0]==='POST')).toHaveLength(0);
});
it('recovering an old applied archive receipt reads current head after a later restore',async()=>{
 const h=fixture();await h.client.initialize(id(6));await h.client.open(id(8));const original=h.request.getMockImplementation()!;
 h.request.mockImplementationOnce(async(method,path,body)=>{await original(method,path,body);throw new Error('lost original ACK');});await expect(h.client.setThreadArchived(id(8),true)).rejects.toThrow('lost');expect(h.client.getSnapshot().archivePending).not.toBeNull();
 h.rows[0].archived=false;h.rows[0].readOnly=false;h.rows[0].metadataRevision='3';await h.client.recoverArchive();expect(h.client.getSnapshot().detail?.conversation).toMatchObject({id:id(8),archived:false,metadataRevision:'3'});expect(h.client.getSnapshot().archivePending).toBeNull();expect(h.request.mock.calls.filter(call=>call[0]==='POST')).toHaveLength(1);
});

import { afterEach,beforeEach,describe,expect,it } from 'vitest';
import { snapshotFixture } from '../fixtures';
import { snapshotToProject } from '../mapping';
import type { Http } from '../http';
import { conversationReferenceManifest,TEXT_ONLY_DRAFT,type ConversationDraftManifest } from '../conversation-draft-source';
import { LocalConversationDraftStore,type ConversationDraftScope } from '../local-conversation-draft';
import { activateSessionScope,clearSessionScope } from '../session-scope';
import { cacheScopeNamespace,type CacheScope } from './scope';
import { InputDraftClient,type InputDraft,type InputDraftTarget } from './input-draft';
import { ConversationDraftSyncBridge } from './conversation-draft-sync';
import { syncedDraftTarget } from './use-synced-conversation-draft';

const id=(n:number)=>`20000000-0000-4000-8000-${String(n).padStart(12,'0')}`;
const cache:CacheScope={schemaVersion:1,authorityId:id(1),dataEpoch:'1',workspaceId:id(2),actorId:id(3),accessEpoch:'1',serverTime:'2026-10-29T00:00:00Z'};
const localScope:ConversationDraftScope={namespace:cacheScopeNamespace(cache),projectId:id(4),branchId:id(5),targetId:id(6),threadId:'new',surface:'canvas'};
const unavailable:ConversationDraftManifest={kind:'node',targetId:localScope.targetId,targetAvailable:false,references:[],attachments:[]};
const cleanups:Array<()=>void>=[];
class MemoryStorage{
 rows=new Map<string,string>();get length(){return this.rows.size;}key(index:number){return [...this.rows.keys()][index]??null;}getItem(key:string){return this.rows.get(key)??null;}setItem(key:string,value:string){this.rows.set(key,value);}
}
beforeEach(()=>activateSessionScope({role:'owner',csrfToken:'virtual-draft-fixture',workspace:{id:cache.workspaceId,name:'测试工作室',role:'owner'},user:{id:cache.actorId,name:'测试作者',role:'owner'}}));
afterEach(()=>{cleanups.splice(0).forEach(cleanup=>cleanup());clearSessionScope();});

describe('unpersisted node input remains local',()=>{
 it('does not turn the real empty-project placeholder into a server draft target',()=>{
  const snapshot=snapshotFixture();snapshot.entities=snapshot.entities.filter(entity=>!['shot','design'].includes(entity.type));const kept=new Set(snapshot.entities.map(entity=>entity.id));snapshot.boardItems=snapshot.boardItems.filter(item=>kept.has(item.entityId));
  const mapped=snapshotToProject(snapshot),target=mapped.index.virtual.shot;
  expect(target).toBeTruthy();expect(snapshot.entities.some(entity=>entity.id===target)).toBe(false);
  const manifest=conversationReferenceManifest(snapshot,target!);
  expect(manifest.targetAvailable).toBe(false);
  expect(syncedDraftTarget({...localScope,projectId:snapshot.project.id,branchId:snapshot.project.branchId,targetId:target},manifest)).toBeNull();
  expect(syncedDraftTarget(localScope,{...unavailable,targetAvailable:true})).toEqual({kind:'node',projectId:id(4),branchId:id(5),targetObjectId:id(6)});
  expect(syncedDraftTarget(localScope,{...unavailable,targetAvailable:undefined})).toBeNull();
  expect(syncedDraftTarget(localScope,{...unavailable,targetAvailable:true,targetId:id(99)})).toBeNull();
  expect(syncedDraftTarget({...localScope,surface:'personal'},TEXT_ONLY_DRAFT)).toEqual({kind:'personal',projectId:id(4),branchId:id(5)});
 });
 it('keeps exact local text editable and reloadable without claiming server save or submission',()=>{
  const storage=new MemoryStorage(),local=new LocalConversationDraftStore(localScope,storage,'writer-one',Date.now,unavailable);
  local.setText('  尚未发送\n保留原字节 😀  ');
  const bridge=new ConversationDraftSyncBridge(local,null,true,true);bridge.activate();cleanups.push(bridge.dispose);
  expect(bridge.getState()).toMatchObject({snapshot:{text:'  尚未发送\n保留原字节 😀  ',saved:true},server:{status:'local',canEdit:true,canSubmit:false,draft:null}});
  bridge.setText('改后仍未发送\n\n第二行。');bridge.flush();expect(local.getSnapshot().text).toBe('改后仍未发送\n\n第二行。');
  expect(()=>bridge.captureSubmission(local.getSnapshot().text)).toThrow();bridge.dispose();
  const restored=new LocalConversationDraftStore(localScope,storage,'writer-two',Date.now,unavailable),next=new ConversationDraftSyncBridge(restored,null,true,true);next.activate();cleanups.push(next.dispose);
  expect(next.getState()).toMatchObject({snapshot:{text:'改后仍未发送\n\n第二行。',saved:true},server:{status:'local',canEdit:true,canSubmit:false,draft:null}});
  bridge.setText('旧页面不能覆盖');expect(restored.getSnapshot().text).toBe('改后仍未发送\n\n第二行。');
 });
 it('does not use local mode to bypass an unverified namespace',()=>{
  const local=new LocalConversationDraftStore(localScope,new MemoryStorage(),'writer-unverified',Date.now,unavailable);local.setText('原本机稿');
  const bridge=new ConversationDraftSyncBridge(local,null,false,true);bridge.activate();cleanups.push(bridge.dispose);
  expect(bridge.getState().server.canEdit).toBe(false);expect(bridge.getState().snapshot.text).toBe('');bridge.setText('不能写');expect(local.getSnapshot().text).toBe('原本机稿');
 });
 it('hides the old local input and refuses late edits as soon as the login generation changes',()=>{
  const storage=new MemoryStorage(),local=new LocalConversationDraftStore(localScope,storage,'writer-old-session',Date.now,unavailable);local.setText('原账号本机稿');
  const bridge=new ConversationDraftSyncBridge(local,null,true,true);bridge.activate();cleanups.push(bridge.dispose);
  const before=[...storage.rows];clearSessionScope();
  expect(bridge.getState().snapshot.text).toBe('');expect(bridge.getState().server.canEdit).toBe(false);
  bridge.setText('退出后的晚回调');bridge.flush();expect([...storage.rows]).toEqual(before);
  activateSessionScope({role:'owner',csrfToken:'other-session',workspace:{id:cache.workspaceId,name:'同工作室',role:'owner'},user:{id:id(99),name:'另一作者',role:'owner'}});
  expect(bridge.getSnapshot().text).toBe('');bridge.setText('不能写进原账号');expect([...storage.rows]).toEqual(before);
  // Even returning to the same identity requires a newly verified bridge.
  activateSessionScope({role:'owner',csrfToken:'new-session',workspace:{id:cache.workspaceId,name:'测试工作室',role:'owner'},user:{id:cache.actorId,name:'测试作者',role:'owner'}});
  expect(bridge.getState().server.canEdit).toBe(false);bridge.setText('旧代不能复活');expect([...storage.rows]).toEqual(before);
  const restored=new LocalConversationDraftStore(localScope,storage,'writer-new-session',Date.now,unavailable),next=new ConversationDraftSyncBridge(restored,null,true,true);next.activate();cleanups.push(next.dispose);
  expect(next.getState()).toMatchObject({snapshot:{text:'原账号本机稿'},server:{canEdit:true,canSubmit:false}});
 });
 it('retains the original local copy and remote CAS conflict when the same node really becomes available',async()=>{
  const storage=new MemoryStorage(),local=new LocalConversationDraftStore(localScope,storage,'writer-before',Date.now,unavailable);local.setText('本机占位节点的未发送稿');
  const first=new ConversationDraftSyncBridge(local,null,true,true);first.activate();first.dispose();
  const available={...unavailable,targetAvailable:true},target:InputDraftTarget={kind:'node',projectId:id(4),branchId:id(5),targetObjectId:id(6)};
  const remoteDraft:InputDraft={id:id(7),...cache,scope:target,text:'既有服务器稿不能被自动覆盖',revision:'2',classification:'user_input',sourceRefs:[],deviceId:id(8),updatedAt:cache.serverTime};
  const calls:string[]=[],remote=new InputDraftClient(cache,target,{http:{request:async(method:string)=>{calls.push(method);return{draft:remoteDraft};}} as unknown as Pick<Http,'request'>,storage:new MemoryStorage(),deviceId:id(8),debounceMs:-1,pollMs:-1});
  const restored=new LocalConversationDraftStore(localScope,storage,'writer-after',Date.now,available),bridge=new ConversationDraftSyncBridge(restored,remote,true);remote.activate();bridge.activate();cleanups.push(()=>{bridge.dispose();remote.dispose();});
  await remote.initialize();expect(bridge.getState()).toMatchObject({snapshot:{text:'本机占位节点的未发送稿',sourceChanged:true},server:{status:'conflict',canEdit:true,canSubmit:false}});expect(calls).toEqual(['GET']);
 });
});

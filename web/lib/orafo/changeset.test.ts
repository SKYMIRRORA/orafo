import { createHash } from 'node:crypto';
import { describe,expect,it,vi } from 'vitest';
import { changeSetCommand,previewChangeSet,validateChangeSet,type ChangeSetPlan,type ChangeSetRequest } from './changeset';
import { TimelineCommandJournal,type TimelineCommandOperation,type TimelineCommandScope } from './timeline-command-journal';
import type { Http } from './http';
import type { components } from './generated/api';

const id=(n:number)=>`00000000-0000-4000-8000-${String(n).padStart(12,'0')}`;
const scope:TimelineCommandScope={workspaceId:id(1),actorId:id(2),projectId:id(3),branchId:id(4)};
const request:ChangeSetRequest={schemaVersion:1,kind:'timeline_usage_take_replace',branchId:scope.branchId,usageId:id(5),newTakeId:id(6),evidence:'只替换当前使用，保留其他使用与字幕'};
function fixture():ChangeSetPlan{
 const refs=[{resourceType:'clip' as const,resourceId:id(5),revision:2,selector:'resource' as const,digest:'b'.repeat(64)},{resourceType:'take' as const,resourceId:id(6),revision:1,selector:'resource' as const,digest:'c'.repeat(64)}];
 return{schemaVersion:1,kind:'change-set-proposal',scope,request,timelineId:id(7),entityId:id(8),readSet:refs,writeSet:[{resourceType:'clip',resourceId:id(5),selector:'clip.take_and_source',before:{takeId:id(9),sourceInTick:1000,playbackRate:{numerator:1,denominator:1}},after:{takeId:id(6),sourceInTick:1000,playbackRate:{numerator:1,denominator:1}}}],protectSet:refs.map(ref=>({...ref,selector:ref.resourceType==='clip'?'clip.placement_and_audio':'resource'})),membership:['clip:'+id(5)],impacts:[{resourceType:'clip',resourceId:id(5),state:'must_review',reason:'原件画面与声音需实际复核',path:['usage:'+id(5),'clip:'+id(5)]}],oldMedia:{takeId:id(9),assetId:id(10),sha256:'d'.repeat(64),mimeType:'image/png'},newMedia:{takeId:id(6),assetId:id(11),sourceRunId:id(12),sha256:'e'.repeat(64),mimeType:'image/png'},sourceMap:{oldStartTick:0,oldEndTick:5000,newStartTick:0,newEndTick:5000,evidence:request.evidence},expectedRevisions:{[id(5)]:2,[id(6)]:1},digest:'a'.repeat(64)};
}
class MemoryStorage{rows=new Map<string,string>();get length(){return this.rows.size;}key(index:number){return [...this.rows.keys()][index]??null;}getItem(key:string){return this.rows.get(key)??null;}setItem(key:string,value:string){this.rows.set(key,value);}removeItem(key:string){this.rows.delete(key);}}
describe('typed original-command ChangeSet',()=>{
 it('previews with one known read-only POST and no command dispatch',async()=>{
  const calls:unknown[]=[];const http={request:async(method:string,path:string,body:unknown)=>{calls.push({method,path,body});return fixture();}} as unknown as Pick<Http,'request'>;
  expect(await previewChangeSet(scope,request,http)).toEqual(fixture());expect(calls).toEqual([{method:'POST',path:`/projects/${scope.projectId}/change-sets/preview`,body:request}]);
 });
 it('keeps explicit confirmation and the complete proof in the original replacement command',()=>{
  const plan=fixture();expect(()=>changeSetCommand(plan,scope,false)).toThrow('核对');const command=changeSetCommand(plan,scope,true);
  expect(command).toMatchObject({type:'clip.replaceTake',entityIds:[id(8)],usageIds:[id(5)],expected:plan.expectedRevisions,payload:{changeSet:plan,usageId:id(5),oldTakeId:id(9),newTakeId:id(6),sourceMap:plan.sourceMap}});
 });
 for(const[reason,mutate]of[
  ['foreign actor',(p:ChangeSetPlan)=>{p.scope={...scope,actorId:id(90)};}],
  ['wrong usage',(p:ChangeSetPlan)=>{p.writeSet[0].resourceId=id(91);}],
  ['removed protection',(p:ChangeSetPlan)=>{p.protectSet.pop();}],
  ['duplicate read',(p:ChangeSetPlan)=>{p.readSet.push(p.readSet[0]);}],
  ['missing baseline',(p:ChangeSetPlan)=>{delete p.expectedRevisions[id(6)];}],
  ['missing member',(p:ChangeSetPlan)=>{p.membership=[];}],
  ['unknown selector',(p:ChangeSetPlan)=>{(p.writeSet[0] as {selector:string}).selector='arbitrary.json.path';}],
 ] as const)it(`rejects ${reason} before exposing an apply command`,()=>{const p=structuredClone(fixture());mutate(p);expect(()=>validateChangeSet(p,scope,request)).toThrow();});
 it('recovers the original complete proposal from the existing timeline journal after a lost response, using GET only',async()=>{
  const storage=new MemoryStorage(),send=vi.fn(async()=>{throw Error('response lost');});let reply:unknown;
  const gets:unknown[]=[];const http={request:async(method:string,path:string)=>{gets.push({method,path});return reply;}} as unknown as Pick<Http,'request'>;
  const journal=new TimelineCommandJournal(scope,{storage,http,sendPrepared:send});await expect(journal.execute({projectId:scope.projectId,branchId:scope.branchId},changeSetCommand(fixture(),scope,true))).rejects.toThrow('原剪辑操作仍待核对');
  const operation=journal.entries()[0] as TimelineCommandOperation;expect(operation.request.payload.changeSet).toEqual(fixture());const canonicalRequest=JSON.stringify(operation.request);
  // The original wire Result includes branchId; the timeline journal requires
  // that exact branch in addition to the older generic CommandResult fields.
  const result:components['schemas']['CommandResult']&{branchId:string}={commandId:operation.id,branchId:scope.branchId,projectRevision:3,eventId:1,revisions:{[id(5)]:3},changes:[]};reply={schemaVersion:1,kind:'command-receipt',identity:{workspaceId:scope.workspaceId,projectId:scope.projectId,branchId:scope.branchId,commandId:operation.id},state:'accepted',request:operation.request,canonicalRequest,requestHash:createHash('sha256').update(canonicalRequest).digest('hex'),result};
  const restored=new TimelineCommandJournal(scope,{storage,http,sendPrepared:send});await restored.recoverPending();expect(restored.entries()[0]).toMatchObject({id:operation.id,state:'accepted',request:{payload:{changeSet:fixture()}}});expect(send).toHaveBeenCalledOnce();expect(gets).toEqual([{method:'GET',path:`/projects/${scope.projectId}/commands/${operation.id}/receipt?branchId=${scope.branchId}`}]);
 });
});

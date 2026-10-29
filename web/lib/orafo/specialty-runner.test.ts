import {describe,it,expect,vi} from 'vitest';
import {z} from 'zod';
import {SpecialtyRunnerClient,validateSpecialtySelection,type SpecialtyScope,type SpecialtySelection} from './specialty-runner';
import {operationSlotFake} from './browser-operation-slots.test-support';
import {snapshotFixture,ids} from './fixtures';
import type {Http} from './http';
const uid=(n:number)=>`aaaaaaaa-aaaa-4aaa-8aaa-${n.toString().padStart(12,'0')}`;
const scope:SpecialtyScope={namespace:'owned-authority:1:workspace:author',workspaceId:uid(1),userId:uid(2),projectId:ids.project,branchId:ids.branch,targetId:ids.story,personaId:'continuity'};
const profile={kind:'specialty_profile' as const,id:'continuity/canon_epistemic' as const,revision:1,digest:'a'.repeat(64)};
const selected:SpecialtySelection={profileRef:profile,canon:{storyPoint:{blockId:uid(3),order:0},factIds:[]}};
const hardLimits={inputTokenLimit:200000,outputTokenLimit:4000,maxModelSteps:3,maxToolCalls:8,maxContextBytes:1000000,maxContextItems:16,maxObservationFrames:0,maxAudioSeconds:0,deadlineMs:600000,maxSchemaRepairRounds:0,maxSemanticReworkRounds:1};
function fixture(){
 const slots=operationSlotFake();let next=10,posted:Record<string,unknown>|null=null,reply:Record<string,unknown>|null=null,fail=false,tamper=false,current=true,wrongPlan=false;
 const assert=()=>{if(!current)throw new Error('original actor generation retired');};
 const request=vi.fn(async(method:string,path:string,body?:unknown)=>{
  if(path.includes('/prepare-policy?'))return {projectId:scope.projectId,branchId:scope.branchId,targetObjectId:scope.targetId,taskType:'canon.knowledge.audit',roleId:'continuity',available:true,configurationId:'fixed-configuration',policyDigest:'b'.repeat(64),definitionSource:'creative_team',definitionRef:{kind:'definition',id:'continuity',revision:2,digest:'c'.repeat(64)},specialtyProfileRef:profile,limits:hardLimits};
  if(path.endsWith('/plans/prepare')&&method==='POST'){
   posted=z.record(z.string(),z.unknown()).parse(body);const {projectId:_,branchId:__,...original}=posted;
   reply={commandId:posted.commandId,request:tamper?{...original,specialtySelection:{...selected,canon:{...selected.canon,factIds:[uid(99)]}}}:original,roleId:'continuity',inputDigest:'d'.repeat(64),configurationId:'fixed-configuration',approvalRequired:'明确批准三个文字调用',frozen:{objectId:scope.targetId,objectRevision:2},preparationPolicy:{projectId:scope.projectId,branchId:scope.branchId,targetObjectId:scope.targetId,taskType:'canon.knowledge.audit',roleId:'continuity',available:true,configurationId:'fixed-configuration',policyDigest:'b'.repeat(64),definitionSource:'creative_team',definitionRef:{kind:'definition',id:'continuity',revision:2,digest:'c'.repeat(64)},specialtyProfileRef:profile,limits:hardLimits},resources:[{inputRefId:'specialty-source',data:{dataJson:'PRIVATE_ORIGINAL_PROSE'}}]};
   if(fail)throw new Error('original POST acknowledgement lost');return reply;
  }
  if(path.includes('/prepares/')&&method==='GET')return reply;
  if(path.endsWith('/plans')&&method==='POST'){
   const input=z.object({commandId:z.string(),expectedInputDigest:z.string()}).parse(body);return {commandId:input.commandId,planId:wrongPlan?uid(999):input.commandId,taskId:uid(31),generation:1,runId:uid(32),inputDigest:input.expectedInputDigest};
  }
  throw new Error(`unexpected route ${method} ${path}`);
 });
 const deps={http:{request:request as Http['request']},slots:slots.slots,bind:async()=>assert,id:()=>uid(next++)};
 return {slots,request,deps,client:new SpecialtyRunnerClient(scope,deps),fail:()=>{fail=true;},tamper:()=>{tamper=true;},wrongPlan:()=>{wrongPlan=true;},retire:()=>{current=false;},posted:()=>posted};
}
describe('specialty fixed sources and original operation recovery',()=>{
 it('requires an explicit story time, exact profile and unique real evidence',()=>{
  expect(validateSpecialtySelection('canon.knowledge.audit',selected).canon?.storyPoint.order).toBe(0);
  expect(()=>validateSpecialtySelection('canon.knowledge.audit',{...selected,canon:{storyPoint:{blockId:uid(3)},factIds:[]}})).toThrow();
  expect(()=>validateSpecialtySelection('canon.change_impact',selected)).toThrow('断言');
  expect(()=>validateSpecialtySelection('evaluation.version.compare',{profileRef:{...profile,id:'final_qc/capability_evaluation'},evaluation:{evaluationIds:[uid(4),uid(4)],deidentifiedConfirmed:true}})).toThrow('重复');
  expect(()=>validateSpecialtySelection('delivery.spec.compile',{profileRef:profile,delivery:{deliveryRevisionId:uid(5)}})).toThrow('不匹配');
 });
 it('journals only exact request and digest, never the frozen original prose',async()=>{
  const f=fixture(),p=await f.client.prepare('canon.knowledge.audit',selected,'核对角色在此故事点的知情',snapshotFixture());
  expect(p.inputDigest).toBe('d'.repeat(64));expect((await f.client.operations())[0]).toMatchObject({state:'accepted',inputDigest:p.inputDigest});
  expect([...f.slots.values.values()].join('')).not.toContain('PRIVATE_ORIGINAL_PROSE');
  expect(f.posted()?.specialtySelection).toEqual(selected);
 });
 it('lost prepare acknowledgement reloads by original GET and never a second POST',async()=>{
  const f=fixture();f.fail();await expect(f.client.prepare('canon.knowledge.audit',selected,'核对原稿',snapshotFixture())).rejects.toThrow('acknowledgement');
  const rows=await f.client.operations();expect(rows).toHaveLength(1);expect(rows[0].state).toBe('pending');
  const reloaded=new SpecialtyRunnerClient(scope,f.deps),value=await reloaded.recover(rows[0].id);expect(value.prepared?.commandId).toBe(rows[0].id);
  expect(f.request.mock.calls.filter(([method])=>method==='POST')).toHaveLength(1);
  expect(f.request.mock.calls.at(-1)?.[1]).toContain(`/prepares/${rows[0].id}?`);
 });
 it('refuses a second fresh intention while the first result is unknown',async()=>{
  const f=fixture();f.fail();await expect(f.client.prepare('canon.knowledge.audit',selected,'第一次',snapshotFixture())).rejects.toThrow();
  await expect(f.client.prepare('canon.knowledge.audit',selected,'更换目标不能重派',snapshotFixture())).rejects.toThrow('原操作结果待核对');
  expect(f.request.mock.calls.filter(([method])=>method==='POST')).toHaveLength(1);
 });
 it('retains the original ID when response silently changes selected fact IDs',async()=>{
  const f=fixture();f.tamper();await expect(f.client.prepare('canon.knowledge.audit',selected,'核对',snapshotFixture())).rejects.toThrow('完整请求');
  const rows=await f.client.operations();expect(rows[0].state).toBe('pending');await expect(f.client.recover(rows[0].id)).rejects.toThrow('完整请求');
  expect(f.request.mock.calls.filter(([method])=>method==='POST')).toHaveLength(1);
 });
 it('another tab winning the durable slot prevents any preparation POST',async()=>{
  const f=fixture();vi.spyOn(f.slots.slots,'compareAndSet').mockResolvedValue(false);
  await expect(f.client.prepare('canon.knowledge.audit',selected,'核对',snapshotFixture())).rejects.toThrow('原操作结果待核对');expect(f.request.mock.calls.some(([method])=>method==='POST')).toBe(false);
 });
 it('actor change after durable reservation prevents the outgoing POST and retains its ID',async()=>{
  const f=fixture(),cas=vi.mocked(f.slots.slots.compareAndSet).getMockImplementation()!;vi.spyOn(f.slots.slots,'compareAndSet').mockImplementation(async(...args)=>{const result=await cas(...args);f.retire();return result;});
  await expect(f.client.prepare('canon.knowledge.audit',selected,'核对',snapshotFixture())).rejects.toThrow('retired');expect(f.request.mock.calls.some(([method])=>method==='POST')).toBe(false);expect(f.slots.values.size).toBe(1);
 });
 it('requires original accepted prepare and exact new plan identity before accepting admission',async()=>{
  const f=fixture(),prepared=await f.client.prepare('canon.knowledge.audit',selected,'核对',snapshotFixture());f.wrongPlan();
  await expect(f.client.admit(prepared)).rejects.toThrow('身份或摘要');const rows=await f.client.operations();expect(rows.at(-1)?.state).toBe('pending');
  expect(f.request.mock.calls.filter(([method,path])=>method==='POST'&&path.endsWith('/plans'))).toHaveLength(1);
 });
 it('never grants another member a canon task by changing the task string',async()=>{
  const f=fixture(),client=new SpecialtyRunnerClient({...scope,personaId:'edit_delivery'},f.deps);
  await expect(client.prepare('canon.knowledge.audit',selected,'越岗',snapshotFixture())).rejects.toThrow('不属于');expect(f.request).not.toHaveBeenCalled();
 });
});

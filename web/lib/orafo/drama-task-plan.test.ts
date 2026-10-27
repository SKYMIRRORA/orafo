import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import {afterEach,beforeEach,describe,expect,it,vi} from 'vitest';
import {DramaTaskPlanPanel} from '@/components/canvas/drama-task-plan';
import {dramaBudget,dramaLimits,DramaProductionClient,type DramaPreparePolicy,type DramaPrepared,type DramaScope} from './drama-production';
import {parseDramaTaskPlanDraft,parseDramaTaskPlanProposal,parseDramaTaskPlanReport,selectDramaTaskPlanStep,validateDramaTaskPlan,type DramaTaskPlanProposal,type DramaTaskPlanReport} from './drama-task-plan';
import {ids,snapshotFixture} from './fixtures';
import {api,type Http} from './http';
import {activateSessionScope,clearSessionScope} from './session-scope';
import type {Session} from './types';

const id=(n:number)=>`f1026000-0000-4000-8000-${String(n).padStart(12,'0')}`;
const scope:DramaScope={workspaceId:id(1),userId:id(2),projectId:ids.project,branchId:ids.branch,targetId:ids.story};
const session={user:{id:scope.userId},workspace:{id:scope.workspaceId},csrfToken:'task-plan-test-only'} as Session;
const sha='a'.repeat(64);
function proposal():DramaTaskPlanProposal{return{schemaVersion:1,projectId:scope.projectId,branchId:scope.branchId,targetObjectId:scope.targetId,expectedObjectRevision:2,goal:'先修订原文，再独立审校',steps:[{localId:'write',taskType:'episode.revise',goal:'只修订开头，保持原结尾',dependsOn:[]},{localId:'audit',taskType:'script.audit',goal:'独立核对真实原候选',dependsOn:['write']}]};}
function policy(taskType='episode.revise'):DramaPreparePolicy{return{projectId:scope.projectId,branchId:scope.branchId,targetObjectId:scope.targetId,taskType:taskType as DramaPreparePolicy['taskType'],roleId:taskType.startsWith('script.')?'script_reviewer':'episode_writer',roleRevision:1,available:true,policyDigest:sha,definitionSource:'legacy_builtin',limits:{...dramaLimits},memoryPolicy:{mode:'disabled'},knowledgePolicy:{mode:'disabled'},model:'fixture-only',configurationId:'original-config'};}
function report(p=proposal()):DramaTaskPlanReport{return{schemaVersion:1,projectId:p.projectId,branchId:p.branchId,targetObjectId:p.targetObjectId,objectRevision:p.expectedObjectRevision,proposalDigest:sha,intentDigest:'b'.repeat(64),validationDigest:'c'.repeat(64),configurationId:'original-config',maxConcurrent:1,maxTasks:16,steps:p.steps.map((step,index)=>({localId:step.localId,taskType:step.taskType,dependsOn:[...step.dependsOn],status:index===0?'ready':'waiting_dependency',...(index===0?{policy:policy(step.taskType)}:{}),issues:index===0?[]:[{code:'upstream_missing',message:'尚无这一步依赖的真实产物'}]}))};}
beforeEach(()=>activateSessionScope(session));
afterEach(()=>{clearSessionScope();vi.restoreAllMocks();});

describe('bounded zero-model task plan',()=>{
 it('posts only the bounded validation document, retaining the original goal and dependency gap',async()=>{
  const p=proposal(),request=vi.fn().mockResolvedValue(report(p));
  const result=await validateDramaTaskPlan(p,scope,{request} as Pick<Http,'request'>);
  expect(request).toHaveBeenCalledExactlyOnceWith('POST','/runtime/drama-agents/v1/plan-proposals/validate',p);
  expect(result.steps[1]).toMatchObject({status:'waiting_dependency',issues:[{code:'upstream_missing'}]});
  expect(p.steps[1]).not.toHaveProperty('outputRef');expect(p).not.toHaveProperty('maxConcurrent');
  expect(()=>selectDramaTaskPlanStep(p,result,'audit')).toThrow('尚不能准备');
 });
 it.each(['too_many','duplicate','missing_dependency','self_dependency','cycle','unknown_task','future_output','concurrency'])( 'rejects %s locally before HTTP',async mode=>{
  const p=proposal() as unknown as Record<string,any>;
  if(mode==='too_many')p.steps=Array.from({length:17},(_,i)=>({...p.steps[0],localId:`step-${i}`}));
  if(mode==='duplicate')p.steps[1].localId='write';
  if(mode==='missing_dependency')p.steps[1].dependsOn=['unknown'];
  if(mode==='self_dependency')p.steps[0].dependsOn=['write'];
  if(mode==='cycle')p.steps[0].dependsOn=['audit'];
  if(mode==='unknown_task')p.steps[0].taskType='professional.producer';
  if(mode==='future_output')p.steps[0].outputRef={taskId:id(6),generation:1,artifactId:id(7)};
  if(mode==='concurrency')p.maxConcurrent=4;
  const request=vi.fn();await expect(validateDramaTaskPlan(p as DramaTaskPlanProposal,scope,{request} as Pick<Http,'request'>)).rejects.toThrow();expect(request).not.toHaveBeenCalled();
 });
 it('accepts sixteen bounded steps but never a foreign target or switched session',async()=>{
  const p=proposal();p.steps=Array.from({length:16},(_,i)=>({...p.steps[0],localId:`step-${i}`,dependsOn:[]}));expect(parseDramaTaskPlanProposal(p).steps).toHaveLength(16);
  const request=vi.fn().mockImplementation(async()=>{activateSessionScope({...session,user:{...session.user,id:id(90)}});return report();});
  await expect(validateDramaTaskPlan(proposal(),{...scope,targetId:id(80)},{request} as Pick<Http,'request'>)).rejects.toThrow();expect(request).not.toHaveBeenCalled();
  await expect(validateDramaTaskPlan(proposal(),scope,{request} as Pick<Http,'request'>)).rejects.toThrow();expect(request).toHaveBeenCalledTimes(1);
 });
 it('checks UTF-8 bytes before HTTP while preserving an overlong local draft for editing',async()=>{
  const p=proposal();p.goal='中'.repeat(2666);expect(parseDramaTaskPlanProposal(p).goal).toBe(p.goal);
  p.goal+='中';const request=vi.fn();await expect(validateDramaTaskPlan(p,scope,{request} as Pick<Http,'request'>)).rejects.toThrow('8000字节');expect(request).not.toHaveBeenCalled();
  expect(parseDramaTaskPlanDraft({version:1,goal:p.goal,steps:p.steps})?.goal).toBe(p.goal);
  expect(()=>parseDramaTaskPlanProposal({...proposal(),steps:[{...proposal().steps[0],localId:'UpperCase'}]})).toThrow();
  expect(()=>parseDramaTaskPlanProposal({...proposal(),steps:[{...proposal().steps[0],localId:'a'.repeat(33)}]})).toThrow();
  expect(()=>parseDramaTaskPlanProposal({...proposal(),expectedObjectRevision:Number.MAX_SAFE_INTEGER+1})).toThrow();
  const p2=proposal();p2.planId=id(20);p2.expectedPlanRevision=1;p2.steps[0].outputRef={taskId:id(21),artifactId:id(22),generation:2147483648};expect(()=>parseDramaTaskPlanProposal(p2)).toThrow();
 });
 it.each(['scope','revision','duplicate','omitted','task','dependencies','permission','policy_missing','ready_before_upstream','private_prompt'])( 'rejects a %s report without offering a selected step',mode=>{
  const p=proposal(),r=report(p) as unknown as Record<string,any>;
  if(mode==='scope')r.targetObjectId=id(80);
  if(mode==='revision')r.objectRevision++;
  if(mode==='duplicate')r.steps[1]={...r.steps[0]};
  if(mode==='omitted')r.steps.pop();
  if(mode==='task')r.steps[0].taskType='shot.plan';
  if(mode==='dependencies')r.steps[1].dependsOn=[];
  if(mode==='permission')r.steps[0].policy.roleId='director';
  if(mode==='policy_missing')delete r.steps[0].policy;
  if(mode==='ready_before_upstream'){r.steps[1].status='ready';r.steps[1].policy=policy('script.audit');}
  if(mode==='private_prompt')r.steps[0].policy.professionalPrompt='private definition must not be rendered';
  expect(()=>parseDramaTaskPlanReport(r,p)).toThrow();
 });
 it('keeps actual output IDs separate from intent and selects an audit only after a completed upstream report',()=>{
  const p=proposal();p.planId=id(30);p.expectedPlanRevision=3;p.steps[0].outputRef={taskId:id(31),generation:2,artifactId:id(32)};
  const r=report(p);r.steps[0].status='completed';r.steps[1]={...r.steps[1],status:'ready',candidateArtifactId:id(32),policy:policy('script.audit'),issues:[]};
  const choice=selectDramaTaskPlanStep(p,r,'audit');expect(choice.selection).toEqual({proposal:p,selectedLocalId:'audit',validationDigest:r.validationDigest});expect(choice.step.candidateArtifactId).toBe(id(32));expect(choice.goal).toBe(p.steps[1].goal);
  expect(choice.selection).not.toHaveProperty('approved');expect(choice.selection).not.toHaveProperty('runId');
 });
 it('persists the complete old proposal/report as history while refusing a persisted selection or approval',()=>{
  const draft={version:1 as const,goal:'未发送的原目标',steps:proposal().steps,lastValidated:{proposal:proposal(),report:report()}};
  expect(parseDramaTaskPlanDraft(draft)).toEqual(draft);
  expect(parseDramaTaskPlanDraft({...draft,selectedLocalId:'write'})).toBeNull();expect(parseDramaTaskPlanDraft({...draft,approved:true})).toBeNull();
 });
 it('renders a compact editor with no automatic validation, preparation or admission',()=>{
  const request=vi.spyOn(api,'request'),onValidate=vi.fn(),onSelection=vi.fn();
  const html=renderToStaticMarkup(createElement(DramaTaskPlanPanel,{scope,contextKey:'',basisKey:'current-source',initialGoal:'保留原要求<script>不可执行</script>',initialTaskType:'episode.revise',disabled:false,outputs:[],onValidate,onSelection}));
  for(const label of ['计划与缺项','最多16项','校验不调用模型','核对计划（不调用模型）','保留原要求&lt;script&gt;不可执行&lt;/script&gt;'])expect(html).toContain(label);
  expect(html).not.toContain('<script>');expect(request).not.toHaveBeenCalled();expect(onValidate).not.toHaveBeenCalled();expect(onSelection).not.toHaveBeenCalled();
 });
});

function productionHarness(dropSelection=false){
 const values=new Map<string,string>(),storage={getItem:(key:string)=>values.get(key)??null,setItem:(key:string,value:string)=>{values.set(key,value);}};
 const requests:{method:string;path:string;body?:Record<string,any>}[]=[];
 const request=vi.fn(async(method:string,path:string,body?:Record<string,any>)=>{
  requests.push({method,path,body});if(method==='GET'&&path.includes('/prepare-policy?'))return policy(String(body?.taskType??'episode.revise'));
  if(method==='POST'&&path.endsWith('/plans/prepare')){
   const original=structuredClone(body!);if(dropSelection)delete original.planSelection;
   else if(original.planSelection){const selection=original.planSelection;original.planSelection={validationDigest:selection.validationDigest,selectedLocalId:selection.selectedLocalId,proposal:selection.proposal};}
   return{commandId:body!.commandId,inputDigest:sha,configurationId:'original-config',roleId:'episode_writer',request:original,preparationPolicy:policy(),resources:[],frozen:{objectId:ids.story,objectRevision:2},inputVector:{},approvalRequired:'explicit'} as unknown as DramaPrepared;
  }
  throw new Error(`unexpected ${method} ${path}`);
 });
 const client=new DramaProductionClient(scope,{http:{request} as unknown as Pick<Http,'request'>,storage});
 return{client,values,requests,request};
}
describe('original prepare consumes one exact selection',()=>{
 it('persists one selection with its original command and rejects any response that removes it',async()=>{
  const p=proposal(),selection=selectDramaTaskPlanStep(p,report(p),'write').selection;
  const h=productionHarness(),prepared=await h.client.prepare({taskType:'episode.revise',goal:p.steps[0].goal,basis:snapshotFixture(),planSelection:selection});
  expect(prepared.request.planSelection).toEqual(selection);expect(h.requests.filter(row=>row.method==='POST')).toHaveLength(1);
  const operation=h.client.operations()[0];expect(operation.request.planSelection).toEqual(selection);expect(operation.state).toBe('accepted');
  const dropped=productionHarness(true);await expect(dropped.client.prepare({taskType:'episode.revise',goal:p.steps[0].goal,basis:snapshotFixture(),planSelection:selection})).rejects.toThrow();
  expect(dropped.client.operations()[0].state).toBe('pending');expect(dropped.requests.every(row=>!row.path.endsWith('/plans'))).toBe(true);
 });
 it.each(['goal','task','revision','plan'])( 'does not prepare a %s that differs from the explicitly selected step',async mode=>{
  const p=proposal(),selection=selectDramaTaskPlanStep(p,report(p),'write').selection,h=productionHarness();
  const input={taskType:'episode.revise' as const,goal:p.steps[0].goal,basis:snapshotFixture(),planSelection:selection};
  if(mode==='goal')input.goal='页面另一个目标';
  if(mode==='task')selection.proposal.steps[0].taskType='episode.draft';
  if(mode==='revision')selection.proposal.expectedObjectRevision++;
  if(mode==='plan'){selection.proposal.planId=id(66);selection.proposal.expectedPlanRevision=2;}
  await expect(h.client.prepare(input)).rejects.toThrow();expect(h.requests).toEqual([]);expect(h.values.size).toBe(0);
 });
});

import { z } from 'zod';
import { browserOperationSlots, type BrowserOperationSlots } from './browser-operation-slots';
import { requireBrowserSlotLock } from './browser-slot-lock';
import { cacheScopeKey, cacheScopeNamespace, type CacheScope } from './cache/scope';
import { getSessionScope } from './session-scope';
import { imageBatchRequestDigest, validateImageBatchRequest, type ImageBatchRequest } from './runtime-image-batch';

export const AUTOMATION_PLAN_NOTICE='orafo:bounded-image-automation-changed:v1';
export type AutomationPhase='review'|'submitted'|'paused'|'finished'|'rejected'|'not_sent';
export function boundedImageRunPhase(runs:readonly {state:string;reason?:string}[]):'paused'|'finished'|'submitted'{
 const terminal=['succeeded','failed','cancelled'];
 if(!runs.length||runs.some(run=>![...terminal,'queued','running'].includes(run.state)||/PROVIDER_OUTCOME_UNKNOWN|unknown_outcome|PROVIDER_RECONCILE_REQUIRED/i.test(run.reason??'')))return 'paused';
 return runs.every(run=>terminal.includes(run.state))?'finished':'submitted';
}
export type BoundedImagePlan={schemaVersion:1;id:string;title:string;createdAt:string;updatedAt:string;phase:AutomationPhase;request:ImageBatchRequest;requestDigest:string;runs:{id:string;state:string}[];message:string};
type State={schemaVersion:1;owner:string;active:BoundedImagePlan|null;history:BoundedImagePlan[]};
const terminal=new Set<AutomationPhase>(['review','finished','rejected','not_sent']);
const planSchema=z.object({schemaVersion:z.literal(1),id:z.string().uuid(),title:z.string().max(200),createdAt:z.string().datetime(),updatedAt:z.string().datetime(),phase:z.enum(['review','submitted','paused','finished','rejected','not_sent']),request:z.unknown(),requestDigest:z.string().regex(/^[a-f0-9]{64}$/),runs:z.array(z.object({id:z.string().uuid(),state:z.string().max(80)}).strict()).max(4),message:z.string().max(1000)}).strict();

/** This is a private UI journal. Admission and money remain in the original ImageBatch API. */
export class BoundedImageAutomationJournal {
 constructor(private readonly deps:{projectId:string;branchId:string;getScope:()=>CacheScope|null;isCurrent:()=>boolean;slots?:BrowserOperationSlots;lock?:<T>(key:string,action:()=>Promise<T>)=>Promise<T>}){}
 private binding(){
  const scope=this.deps.getScope(),session=getSessionScope();
  if(!scope||!this.deps.isCurrent()||session.phase!=='active'||session.identity!==`${scope.workspaceId}:${scope.actorId}`)throw new Error('当前账号、数据服务或页面尚未核对，未读取或执行自动计划。');
  const owner=cacheScopeKey(scope),key=`orafo:bounded-image-automation:v1:${cacheScopeNamespace(scope)}:${scope.accessEpoch}:${this.deps.projectId}:${this.deps.branchId}`,generation=session.generation;
  const current=()=>{const latest=this.deps.getScope();if(!latest||!this.deps.isCurrent()||cacheScopeKey(latest)!==owner||getSessionScope().generation!==generation||getSessionScope().phase!=='active')throw new Error('原自动计划的账号或来源范围已变化，没有继续执行。');};
  return{owner,key,current};
 }
 private slots(){return this.deps.slots??browserOperationSlots;}
 private async locked<T>(binding:ReturnType<BoundedImageAutomationJournal['binding']>,action:()=>Promise<T>){
  binding.current();
  if(this.deps.lock)return this.deps.lock(binding.key,async()=>{binding.current();return action();});
  return requireBrowserSlotLock().request(binding.key,{mode:'exclusive'},async lock=>{if(!lock||lock.name!==binding.key||lock.mode!=='exclusive')throw new Error('无法协调原自动计划，本次没有发送。');binding.current();return action();});
 }
 private async decode(raw:string|null,owner:string):Promise<State>{
  if(raw===null)return{schemaVersion:1,owner,active:null,history:[]};
  const parsed=z.object({schemaVersion:z.literal(1),owner:z.literal(owner),active:planSchema.nullable(),history:z.array(planSchema).max(50)}).strict().parse(JSON.parse(raw));
  for(const plan of [...parsed.history,...(parsed.active?[parsed.active]:[])]){
   const request=validateImageBatchRequest(plan.request);
   if(request.projectId!==this.deps.projectId||request.branchId!==this.deps.branchId||await imageBatchRequestDigest(request)!==plan.requestDigest||plan.runs.some(run=>!request.items.some(item=>item.id===run.id)))throw new Error('原自动计划、子任务或报价无法逐项核对，没有发送。');
  }
  return parsed as State;
 }
 async read(){const binding=this.binding(),slot=await this.slots().read(binding.key,binding.current);const state=await this.decode(slot.raw,binding.owner);binding.current();return state;}
 private async change<T>(action:(state:State)=>T|Promise<T>){
  const binding=this.binding();return this.locked(binding,async()=>{
   const slot=await this.slots().read(binding.key,binding.current),state=await this.decode(slot.raw,binding.owner);binding.current();const value=await action(state);binding.current();
   const raw=JSON.stringify(state);if(new TextEncoder().encode(raw).length>2*1024*1024)throw new Error('本机自动计划记录已满，原记录保留，没有发送。');
   if(!await this.slots().compareAndSet(binding.key,slot,raw,binding.current))throw new Error('另一窗口已更新原计划，请重新读取，没有重复发送。');
   binding.current();if(typeof window!=='undefined')window.dispatchEvent(new Event(AUTOMATION_PLAN_NOTICE));return value;
  });
 }
 async prepare(request:ImageBatchRequest,title:string){
  const fixed=structuredClone(validateImageBatchRequest(request)),digest=await imageBatchRequestDigest(fixed);
  return this.change(state=>{
   if(state.active&&!terminal.has(state.active.phase))throw new Error('原自动计划尚未核对完，只能读取原编号，不能另开或扩大范围。');
   if(state.history.length>=50)throw new Error('本浏览器已保存50份旧计划，请先保留原记录，本次未开始。');
   if(state.active)state.history.push(state.active);
   const at=new Date().toISOString();state.active={schemaVersion:1,id:crypto.randomUUID(),title:title.slice(0,200),createdAt:at,updatedAt:at,phase:'review',request:fixed,requestDigest:digest,runs:[],message:''};return state.active;
  });
 }
 async claim(id:string){return this.change(state=>{const plan=state.active;if(!plan||plan.id!==id||plan.phase!=='review')throw new Error('此计划已批准或已变化，只能核对原编号，没有再次发送。');plan.phase='submitted';plan.updatedAt=new Date().toISOString();plan.message='已批准原范围；本地派发标识已保存。刷新后只核对原批次。';return structuredClone(plan);});}
 async observe(id:string,phase:Exclude<AutomationPhase,'review'>,runs:{id:string;state:string}[],message:string){return this.change(state=>{
  const plan=state.active;if(!plan||plan.id!==id||plan.phase==='review')throw new Error('原计划已变化，没有更新另一份计划。');
  if(['finished','rejected','not_sent'].includes(plan.phase)&&plan.phase!==phase)throw new Error('原计划已有最终核对记录，没有用迟到响应覆盖。');
  if(runs.length>4||runs.some(run=>!plan.request.items.some(item=>item.id===run.id)))throw new Error('原子任务范围不匹配，未更新计划。');
  plan.phase=phase;plan.runs=runs.map(run=>({...run}));plan.message=message.slice(0,1000);plan.updatedAt=new Date().toISOString();return structuredClone(plan);
 });}
}

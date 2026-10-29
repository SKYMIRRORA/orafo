import { z } from 'zod';
import { api, OrafoApiError, type Http } from './http';
import { browserOperationSlots, type BrowserOperationSlots } from './browser-operation-slots';
import { captureSessionOperation } from './session-operation';
import { readCacheScope, cacheScopeNamespace } from './cache/scope';
import { professionalTextBudget, professionalTextLimits } from './developer-agent-runner';
import type { Snapshot } from './types';

const uuid=z.string().uuid(),hash=z.string().regex(/^[a-f0-9]{64}$/),positive=z.number().int().positive().safe();
export const specialtyTasks=[
 {taskType:'canon.knowledge.audit',personaId:'continuity',profileId:'continuity/canon_epistemic',label:'角色与观众知情核对',kind:'canon'},
 {taskType:'canon.change_impact',personaId:'continuity',profileId:'continuity/canon_epistemic',label:'正史变更影响建议',kind:'canon'},
 {taskType:'delivery.spec.compile',personaId:'edit_delivery',profileId:'edit_delivery/delivery_technical',label:'固定交付规格核对',kind:'delivery'},
 {taskType:'delivery.reopen.review',personaId:'edit_delivery',profileId:'edit_delivery/delivery_technical',label:'实际回开来源审阅',kind:'delivery'},
 {taskType:'evaluation.case.design',personaId:'final_qc',profileId:'final_qc/capability_evaluation',label:'原例评测设计',kind:'evaluation'},
 {taskType:'evaluation.version.compare',personaId:'final_qc',profileId:'final_qc/capability_evaluation',label:'固定版本成对比较',kind:'evaluation'},
] as const;
export type SpecialtyTask=typeof specialtyTasks[number]['taskType'];
const taskType=z.enum(specialtyTasks.map(x=>x.taskType) as [SpecialtyTask,...SpecialtyTask[]]);
const profileRef=z.object({kind:z.literal('specialty_profile'),id:z.enum(['continuity/canon_epistemic','edit_delivery/delivery_technical','final_qc/capability_evaluation']),revision:positive,digest:hash}).strict();
export const specialtySelectionSchema=z.object({
 profileRef,
 canon:z.object({storyPoint:z.object({blockId:uuid,order:z.number().int().min(0).max(1000000)}).strict(),factIds:z.array(uuid).max(200),proposedChange:z.string().trim().min(1).max(2000).optional()}).strict().optional(),
 delivery:z.object({deliveryRevisionId:uuid,reopenedProjectId:uuid.optional()}).strict().optional(),
 evaluation:z.object({evaluationIds:z.array(uuid).min(1).max(16),deidentifiedConfirmed:z.literal(true)}).strict().optional(),
}).strict();
export type SpecialtySelection=z.infer<typeof specialtySelectionSchema>;
export function validateSpecialtySelection(type:SpecialtyTask,value:unknown){
 const selected=specialtySelectionSchema.parse(value),task=specialtyTasks.find(row=>row.taskType===type)!;
 if(selected.profileRef.id!==task.profileId||Object.values({canon:selected.canon,delivery:selected.delivery,evaluation:selected.evaluation}).filter(Boolean).length!==1||!selected[task.kind])throw new Error('专项与实际来源不匹配。');
 if(type==='canon.change_impact'&&(!selected.canon?.factIds.length||!selected.canon.proposedChange))throw new Error('请选择实际断言并写明拟议变更。');
 if(type==='canon.knowledge.audit'&&selected.canon?.proposedChange)throw new Error('知情核对不夹带变更提案。');
 if(type==='delivery.reopen.review'&&!selected.delivery?.reopenedProjectId||type==='delivery.spec.compile'&&selected.delivery?.reopenedProjectId)throw new Error('请明确选择本专项对应的交付与回开来源。');
 if(type==='evaluation.version.compare'&&selected.evaluation?.evaluationIds.length!==2)throw new Error('版本比较须明确选择两份原评价。');
 for(const ids of [selected.canon?.factIds,selected.evaluation?.evaluationIds])if(ids&&new Set(ids).size!==ids.length)throw new Error('不能重复计算同一份证据。');
 return selected;
}
const definitionRef=z.object({kind:z.literal('definition'),id:z.string().min(1),revision:positive,digest:hash}).strict();
const sourcePage=z.object({projectId:uuid,branchId:uuid,targetObjectId:uuid,taskType,profileRef,sourceKind:z.string(),available:z.boolean(),blockingCodes:z.array(z.string()),coverage:z.object({complete:z.boolean(),limit:positive,returned:z.number().int().nonnegative()}),canon:z.object({blocks:z.array(z.object({blockId:uuid,label:z.string()})),facts:z.array(z.object({id:uuid,claim:z.string()}))}).optional(),delivery:z.object({revisions:z.array(z.object({id:uuid,ordinal:positive})),reopenedProjects:z.array(z.object({projectId:uuid,name:z.string(),importRecordId:uuid,sourceRevision:positive}))}).optional(),evaluation:z.object({items:z.array(z.object({evaluationId:uuid,taskId:uuid,generation:positive,runId:uuid,definitionRef,sourceDigest:hash,score:z.number(),verdict:z.string()}))}).optional()}).passthrough();
export type SpecialtySources=z.infer<typeof sourcePage>;
const limits=z.object({inputTokenLimit:positive,outputTokenLimit:positive,maxModelSteps:positive,maxToolCalls:positive,maxContextBytes:positive,maxContextItems:positive,maxObservationFrames:z.literal(0),maxAudioSeconds:z.literal(0),deadlineMs:positive,maxSchemaRepairRounds:z.literal(0),maxSemanticReworkRounds:z.number().int().nonnegative()}).strict();
const budget=z.object({maxSteps:positive,maxImages:z.literal(0),maxAudio:z.literal(0),maxVideos:z.literal(0),maxOutputTokens:positive,maxDurationSeconds:positive}).strict();
const policy=z.object({projectId:uuid,branchId:uuid,targetObjectId:uuid,taskType,roleId:z.string(),available:z.boolean(),availabilityReason:z.string().optional(),policyDigest:hash,definitionSource:z.literal('creative_team'),definitionRef,specialtyProfileRef:profileRef,limits,configurationId:z.string().min(1).optional()}).passthrough();
// Persist only fixed policy metadata. GET policy supplies configurationId;
// the native prepared DTO supplies it on the outer receipt, not always nested.
const policySnapshot=policy.omit({availabilityReason:true}).strip().extend({configurationId:z.string().min(1)});
const prepareRequest=z.object({commandId:uuid,projectId:uuid,branchId:uuid,targetObjectId:uuid,expectedObjectRevision:positive,taskType,goal:z.string().trim().min(1).max(8000),expectedPolicyDigest:hash,specialtySelection:specialtySelectionSchema,budget,limits}).strict();
const admitRequest=z.object({commandId:uuid,projectId:uuid,branchId:uuid,prepareCommandId:uuid,expectedInputDigest:hash,approveTextCalls:positive,approveOutputTokensPerCall:positive}).strict();
const admission=z.object({commandId:uuid,planId:uuid,taskId:uuid,generation:positive,runId:uuid,inputDigest:hash}).strict();
export type SpecialtyAdmission=z.infer<typeof admission>;
const prepared=z.object({commandId:uuid,request:prepareRequest.omit({projectId:true,branchId:true}).passthrough(),roleId:z.string(),inputDigest:hash,configurationId:z.string().min(1),approvalRequired:z.string(),frozen:z.object({objectId:uuid,objectRevision:positive}).passthrough(),preparationPolicy:policy}).passthrough();
export type SpecialtyPrepared=z.infer<typeof prepared>;
const operation=z.discriminatedUnion('kind',[
 z.object({kind:z.literal('prepare'),id:uuid,request:prepareRequest,state:z.enum(['pending','accepted','rejected']),createdAt:z.string(),expectedPolicySnapshot:policySnapshot.strict().optional(),inputDigest:hash.optional()}).strict(),
 z.object({kind:z.literal('admit'),id:uuid,request:admitRequest,state:z.enum(['pending','accepted','rejected']),createdAt:z.string(),receipt:admission.optional()}).strict(),
]);
export type SpecialtyOperation=z.infer<typeof operation>;
const journal=z.object({version:z.literal(1),scope:z.string(),operations:z.array(operation).max(100)}).strict();
export type SpecialtyScope={namespace:string;workspaceId:string;userId:string;projectId:string;branchId:string;targetId:string;personaId:string};
const stable=(v:unknown):unknown=>Array.isArray(v)?v.map(stable):v&&typeof v==='object'?Object.fromEntries(Object.entries(v).filter(([,x])=>x!==undefined).sort(([a],[b])=>a.localeCompare(b)).map(([k,x])=>[k,stable(x)])):v;
export const specialtyEqual=(a:unknown,b:unknown)=>JSON.stringify(stable(a))===JSON.stringify(stable(b));
const pending=()=>new Error('原操作结果待核对，请查询原编号；没有重发或另建任务。');

/** Only small explicit requests and identity receipts are journalled, never
 * frozen manuscripts, human comments, result bodies or provider responses. */
export class SpecialtyRunnerClient {
 private readonly session:()=>void;
 constructor(readonly scope:SpecialtyScope,private deps:{http?:Pick<Http,'request'>;slots?:BrowserOperationSlots;assertCurrent?:()=>void;bind?:()=>Promise<()=>void>;id?:()=>string}={}){this.session=deps.bind?()=>{}:captureSessionOperation(scope);}
 private http(){return this.deps.http??api;}private slots(){return this.deps.slots??browserOperationSlots;}
 private key(){return `orafo:specialty-operation:v1:${this.scope.namespace}:${this.scope.projectId}:${this.scope.branchId}:${this.scope.targetId}:${this.scope.personaId}`;}
 private query(){return new URLSearchParams({projectId:this.scope.projectId,branchId:this.scope.branchId});}
 private async bind(){
  if(this.deps.bind)return this.deps.bind();
  const session=this.session;session();this.deps.assertCurrent?.();
  const cache=await readCacheScope(this.scope,this.http());session();this.deps.assertCurrent?.();
  if(cacheScopeNamespace(cache)!==this.scope.namespace)throw new Error('数据服务或原代次已变化，原操作保持隔离。');
  return()=>{session();this.deps.assertCurrent?.();};
 }
 private async request(method:Parameters<Http['request']>[0],path:string,body:unknown,assert:()=>void){assert();const result=await this.http().request(method,path,body,{'X-ORAFO-Workspace-ID':this.scope.workspaceId,'X-ORAFO-Actor-ID':this.scope.userId},{assertCurrent:assert});assert();return result;}
 private checkType(type:SpecialtyTask){if(!specialtyTasks.some(x=>x.taskType===type&&x.personaId===this.scope.personaId))throw new Error('专项不属于当前成员。');}
 async sources(type:SpecialtyTask){this.checkType(type);const assert=await this.bind(),q=this.query();q.set('targetObjectId',this.scope.targetId);q.set('taskType',type);const out=sourcePage.parse(await this.request('GET',`/runtime/drama-agents/v1/specialty-sources?${q}`,undefined,assert));if(out.projectId!==this.scope.projectId||out.branchId!==this.scope.branchId||out.targetObjectId!==this.scope.targetId||out.taskType!==type||out.profileRef.id!==specialtyTasks.find(x=>x.taskType===type)!.profileId)throw new Error('专项来源范围不符。');return out;}
 private async state(assert:()=>void){
  const slot=await this.slots().read(this.key(),assert),value=slot.raw?journal.parse(JSON.parse(slot.raw)):{version:1 as const,scope:this.key(),operations:[] as SpecialtyOperation[]};
  if(value.scope!==this.key())throw new Error('原操作不属于当前范围。');
  const seen=new Set<string>();
  for(const row of value.operations){
   const r=row.request;if(seen.has(row.id)||row.id!==r.commandId||r.projectId!==this.scope.projectId||r.branchId!==this.scope.branchId)throw new Error('原操作请求与来源范围不符。');seen.add(row.id);
   if(row.kind==='prepare'){
    this.checkType(row.request.taskType);validateSpecialtySelection(row.request.taskType,row.request.specialtySelection);
    if(row.request.targetObjectId!==this.scope.targetId)throw new Error('原操作请求与来源范围不符。');
    const fixed=row.expectedPolicySnapshot;
    if(fixed&&(!fixed.available||fixed.projectId!==r.projectId||fixed.branchId!==r.branchId||fixed.targetObjectId!==this.scope.targetId||fixed.taskType!==row.request.taskType||fixed.roleId!==this.scope.personaId||fixed.policyDigest!==row.request.expectedPolicyDigest||!specialtyEqual(fixed.specialtyProfileRef,row.request.specialtySelection.profileRef)))throw new Error('固定策略与原请求不符，保留原编号。');
   }
  }
  return {slot,value};
 }
 async operations(){return (await this.state(await this.bind())).value.operations;}
 private async save(row:SpecialtyOperation,assert:()=>void){for(let n=0;n<5;n++){const {slot,value}=await this.state(assert),old=value.operations.find(x=>x.id===row.id);if(old){if(old.kind!==row.kind||!specialtyEqual(old.request,row.request))throw new Error('原编号请求已变化。');if(old.kind==='prepare'&&row.kind==='prepare'&&(!specialtyEqual(old.expectedPolicySnapshot,row.expectedPolicySnapshot)||old.inputDigest&&old.inputDigest!==row.inputDigest))throw new Error('原准备固定配置或输入摘要已变化。');if(old.kind==='admit'&&row.kind==='admit'&&old.receipt&&!specialtyEqual(old.receipt,row.receipt))throw new Error('原准入回执已变化。');if(old.state!=='pending'&&old.state!==row.state)throw new Error('原操作已确定，不能覆盖原回执。');}const operations=value.operations.filter(x=>x.id!==row.id);operations.push(row);if(operations.length>100)throw new Error('此范围历史已满，请保留原编号并核对历史。');if(await this.slots().compareAndSet(this.key(),slot,JSON.stringify({...value,operations}),assert))return;}throw new Error('另一标签页正在更新原操作，请重新读取。');}
 private async start(row:SpecialtyOperation,assert:()=>void){const {slot,value}=await this.state(assert);if(value.operations.some(x=>x.state==='pending'))throw pending();if(value.operations.length>=100)throw new Error('此范围历史已满。');if(!await this.slots().compareAndSet(this.key(),slot,JSON.stringify({...value,operations:[...value.operations,row]}),assert))throw pending();}
 private prepared(raw:unknown,op:Extract<SpecialtyOperation,{kind:'prepare'}>){const out=prepared.parse(raw),request=out.request;if(out.commandId!==op.id||out.frozen.objectId!==this.scope.targetId||out.frozen.objectRevision!==op.request.expectedObjectRevision||out.roleId!==this.scope.personaId||out.preparationPolicy.roleId!==this.scope.personaId||out.preparationPolicy.specialtyProfileRef.id!==op.request.specialtySelection.profileRef.id||!specialtyEqual(out.preparationPolicy.specialtyProfileRef,op.request.specialtySelection.profileRef))throw new Error('原准备回执身份不符。');for(const [key,value]of Object.entries(op.request)){if(['projectId','branchId'].includes(key))continue;if(!specialtyEqual(request[key],value))throw new Error('原准备的完整请求不符，记录仍保留。');}if(!op.expectedPolicySnapshot)throw new Error('原准备缺固定配置核对记录，保留原编号，不确认新运行。');if(out.preparationPolicy.configurationId!==undefined&&out.preparationPolicy.configurationId!==out.configurationId||!specialtyEqual(policySnapshot.parse({...out.preparationPolicy,configurationId:out.configurationId}),op.expectedPolicySnapshot))throw new Error('原准备策略、固定版本或配置与原来源不符。');if(op.inputDigest&&op.inputDigest!==out.inputDigest)throw new Error('原准备输入摘要已变化。');return out;}
 private admitted(raw:unknown,op:Extract<SpecialtyOperation,{kind:'admit'}>){const out=admission.parse(raw);if(out.commandId!==op.id||out.planId!==op.id||out.inputDigest!==op.request.expectedInputDigest||op.receipt&&!specialtyEqual(out,op.receipt))throw new Error('原准入回执身份或摘要不符。');return out;}
 async prepare(type:SpecialtyTask,selection:SpecialtySelection,goal:string,basis:Snapshot){
  this.checkType(type);selection=validateSpecialtySelection(type,selection);const assert=await this.bind(),entity=basis.entities.find(x=>x.id===this.scope.targetId);if(basis.project.id!==this.scope.projectId||basis.project.branchId!==this.scope.branchId||!entity)throw new Error('请重新读取本工程原对象。');
  const q=this.query();q.set('targetObjectId',this.scope.targetId);q.set('taskType',type);q.set('specialtySelection',JSON.stringify(selection));
  const p=policy.parse(await this.request('GET',`/runtime/drama-agents/v1/prepare-policy?${q}`,undefined,assert));
  if(!p.available||p.projectId!==this.scope.projectId||p.branchId!==this.scope.branchId||p.targetObjectId!==this.scope.targetId||p.taskType!==type||p.roleId!==this.scope.personaId||!specialtyEqual(p.specialtyProfileRef,selection.profileRef))throw new Error(p.availabilityReason||'当前专项配置或来源不可执行。');
  const cap=Object.fromEntries(Object.entries(professionalTextLimits).map(([k,v])=>[k,Math.min(v,p.limits[k as keyof typeof p.limits])])) as z.infer<typeof limits>;
  const b={...professionalTextBudget,maxSteps:cap.maxModelSteps,maxOutputTokens:cap.outputTokenLimit,maxDurationSeconds:Math.floor(cap.deadlineMs/1000)};cap.deadlineMs=b.maxDurationSeconds*1000;limits.parse(cap);budget.parse(b);
  const expectedPolicySnapshot=policySnapshot.parse(p);
  const request=prepareRequest.parse({commandId:(this.deps.id??crypto.randomUUID.bind(crypto))(),projectId:this.scope.projectId,branchId:this.scope.branchId,targetObjectId:this.scope.targetId,expectedObjectRevision:entity.revision,taskType:type,goal,expectedPolicyDigest:p.policyDigest,specialtySelection:selection,budget:b,limits:cap}),op:Extract<SpecialtyOperation,{kind:'prepare'}>={id:request.commandId,kind:'prepare',request,state:'pending',createdAt:new Date().toISOString(),expectedPolicySnapshot};
  await this.start(op,assert);
  try{const out=this.prepared(await this.request('POST','/runtime/drama-agents/v1/plans/prepare',request,assert),op);await this.save({...op,state:'accepted',inputDigest:out.inputDigest},assert);return out;}catch(error){await this.rejectOnlyDefinite(op,error,assert);throw error;}
 }
 private async rejectOnlyDefinite(op:SpecialtyOperation,error:unknown,assert:()=>void){
  // Only native validation/source/CAS refusals prove that this original request
  // was refused. Authentication, missing receipts and idempotency conflicts do
  // not prove non-execution and must keep the original ID pending.
  const definite=new Set(['DRAMA_POLICY_INVALID','DRAMA_POLICY_CHANGED','DRAMA_COMMAND_INVALID','DRAMA_SCOPE_INVALID','DRAMA_INPUT_INVALID','DRAMA_BUDGET_INVALID','DRAMA_LIMITS_INVALID','DRAMA_SOURCE_CONFLICT','DRAMA_SPECIALTY_INVALID','DRAMA_SPECIALTY_REQUIRED','DRAMA_SPECIALTY_SOURCE_REQUIRED','DRAMA_SPECIALTY_SOURCE_INVALID','DRAMA_SPECIALTY_SOURCE_TOO_LARGE','DRAMA_SPECIALTY_COMBINATION_UNSUPPORTED']);
  if(error instanceof OrafoApiError&&[400,409,413,422].includes(error.status)&&definite.has(error.code))await this.save({...op,state:'rejected'},assert);
 }
 async admit(value:SpecialtyPrepared){const assert=await this.bind(),ops=(await this.state(assert)).value.operations,original=ops.find(x=>x.kind==='prepare'&&x.id===value.commandId&&x.state==='accepted');if(!original||original.kind!=='prepare')throw new Error('须先核对原准备记录。');const fixed=this.prepared(value,original);if(ops.some(x=>x.kind==='admit'&&x.request.prepareCommandId===fixed.commandId&&x.state!=='rejected'))throw pending();const request=admitRequest.parse({commandId:(this.deps.id??crypto.randomUUID.bind(crypto))(),projectId:this.scope.projectId,branchId:this.scope.branchId,prepareCommandId:fixed.commandId,expectedInputDigest:fixed.inputDigest,approveTextCalls:fixed.request.budget.maxSteps,approveOutputTokensPerCall:fixed.request.budget.maxOutputTokens}),op:Extract<SpecialtyOperation,{kind:'admit'}>={id:request.commandId,kind:'admit',request,state:'pending',createdAt:new Date().toISOString()};await this.start(op,assert);try{const out=this.admitted(await this.request('POST','/runtime/drama-agents/v1/plans',request,assert),op);await this.save({...op,state:'accepted',receipt:out},assert);return out;}catch(error){await this.rejectOnlyDefinite(op,error,assert);throw error;}}
 async recover(id:string){uuid.parse(id);const assert=await this.bind(),op=(await this.state(assert)).value.operations.find(x=>x.id===id);if(!op||op.state==='rejected')throw new Error('此范围没有可恢复的原操作。');if(op.kind==='prepare'){const out=this.prepared(await this.request('GET',`/runtime/drama-agents/v1/prepares/${id}?${this.query()}`,undefined,assert),op);await this.save({...op,state:'accepted',inputDigest:out.inputDigest},assert);return {prepared:out};}const raw=z.object({method:z.literal('admit'),receipt:z.unknown()}).parse(await this.request('GET',`/runtime/drama-agents/v1/commands/${id}?${this.query()}`,undefined,assert)),out=this.admitted(raw.receipt,op);await this.save({...op,state:'accepted',receipt:out},assert);return {admission:out};}
 async plan(id:string){uuid.parse(id);const assert=await this.bind(),op=(await this.state(assert)).value.operations.find(row=>row.kind==='admit'&&row.state==='accepted'&&row.receipt?.planId===id);if(!op||op.kind!=='admit'||!op.receipt)throw new Error('没有此原计划的已核对准入。');const raw=await this.request('GET',`/runtime/drama-agents/v1/plans/${id}?${this.query()}`,undefined,assert),out=z.object({id:uuid,scope:z.object({workspaceId:uuid,projectId:uuid,branchId:uuid,actorId:uuid}).passthrough(),tasks:z.array(z.object({id:uuid,generation:positive,runId:uuid}).passthrough()).optional()}).passthrough().parse(raw);if(out.id!==id||out.scope.workspaceId!==this.scope.workspaceId||out.scope.projectId!==this.scope.projectId||out.scope.branchId!==this.scope.branchId||out.scope.actorId!==this.scope.userId||!out.tasks?.some(row=>row.id===op.receipt!.taskId&&row.generation===op.receipt!.generation&&row.runId===op.receipt!.runId))throw new Error('原计划、任务、代次和运行身份不符。');return out;}
}

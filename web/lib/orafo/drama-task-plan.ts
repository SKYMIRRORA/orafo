import {z} from 'zod';
import {api,type Http} from './http';
import {parseDramaPreparePolicy,type DramaPreparePolicy,type DramaScope,type DramaTaskType} from './drama-production';
import {getSessionScope} from './session-scope';

export const dramaPlanTaskTypes=['episode.revise','episode.draft','script.audit','script.recheck','shot.plan','shot.revise'] as const;
const uuid=z.string().uuid(),sha=z.string().regex(/^[a-f0-9]{64}$/);
const text=(max:number)=>z.string().max(max).refine(value=>!value.includes('\0'));
const localId=z.string().regex(/^[a-z][a-z0-9_-]{0,31}$/);
const outputRef=z.object({taskId:uuid,generation:z.number().int().positive().max(2147483647),artifactId:uuid}).strict();
const draftStep=z.object({localId,taskType:z.enum(dramaPlanTaskTypes),goal:text(8000),dependsOn:z.array(localId).max(16),outputRef:outputRef.optional()}).strict();
const goal=text(8000).refine(value=>!!value.trim()).refine(value=>new TextEncoder().encode(value).byteLength<=8000,'目标或单步要求超过8000字节，请缩短后再核对；原草稿保留。');
const proposalSchema=z.object({projectId:uuid,branchId:uuid,schemaVersion:z.literal(1),targetObjectId:uuid,expectedObjectRevision:z.number().int().positive().safe(),goal,planId:uuid.optional(),expectedPlanRevision:z.number().int().positive().safe().optional(),steps:z.array(draftStep.extend({goal})).min(1).max(16)}).strict();
export type DramaTaskPlanProposal=z.infer<typeof proposalSchema>;
export type DramaTaskPlanStep=DramaTaskPlanProposal['steps'][number];
export type DramaTaskPlanStatus='ready'|'waiting_dependency'|'needs_input'|'completed'|'unavailable';
const stepReportSchema=z.object({localId,taskType:z.enum(dramaPlanTaskTypes),dependsOn:z.array(localId).max(16),status:z.enum(['ready','waiting_dependency','needs_input','completed','unavailable']),candidateArtifactId:uuid.optional(),policy:z.unknown().optional(),issues:z.array(z.object({code:z.string().min(1).max(120),message:z.string().max(2000)}).strict()).max(64)}).strict();
const reportSchema=z.object({schemaVersion:z.literal(1),projectId:uuid,branchId:uuid,targetObjectId:uuid,objectRevision:z.number().int().positive().safe(),proposalDigest:sha,intentDigest:sha,validationDigest:sha,configurationId:z.string().max(500),maxConcurrent:z.literal(1),maxTasks:z.literal(16),steps:z.array(stepReportSchema).min(1).max(16)}).strict();
export type DramaTaskPlanStepReport=Omit<z.infer<typeof stepReportSchema>,'policy'> & {policy?:DramaPreparePolicy};
export type DramaTaskPlanReport=Omit<z.infer<typeof reportSchema>,'steps'> & {steps:DramaTaskPlanStepReport[]};
export type DramaPlanSelection={proposal:DramaTaskPlanProposal;selectedLocalId:string;validationDigest:string};
export type DramaTaskPlanChoice={selection:DramaPlanSelection;report:DramaTaskPlanReport;step:DramaTaskPlanStepReport;goal:string;taskType:DramaTaskType};
export type DramaTaskPlanDraft={version:1;goal:string;steps:DramaTaskPlanStep[];lastValidated?:{proposal:DramaTaskPlanProposal;report:DramaTaskPlanReport}};
const draftSchema=z.object({version:z.literal(1),goal:text(8000),steps:z.array(draftStep).min(1).max(16),lastValidated:z.object({proposal:proposalSchema,report:z.unknown()}).strict().optional()}).strict();
const invalid=()=>new Error('计划的范围、工序或校验回执无法核对；原要求草稿保留，没有准备任务。');

export function parseDramaTaskPlanProposal(value:unknown):DramaTaskPlanProposal{
 const parsed=proposalSchema.safeParse(value);if(!parsed.success){const length=parsed.error.issues.find(issue=>issue.message.includes('8000字节'));throw length?new Error(length.message):invalid();}
 const p=parsed.data;
 if(!!p.planId!==!!p.expectedPlanRevision)throw invalid();
 const ids=new Set(p.steps.map(step=>step.localId));
 const outputs=new Set<string>();
 if(ids.size!==p.steps.length)throw invalid();
 for(const step of p.steps){
  if(new Set(step.dependsOn).size!==step.dependsOn.length||step.dependsOn.some(id=>!ids.has(id)||id===step.localId)||step.outputRef&&!p.planId)throw invalid();
  if(step.outputRef){if(outputs.has(step.outputRef.taskId))throw invalid();outputs.add(step.outputRef.taskId);}
 }
 const visiting=new Set<string>(),done=new Set<string>();
 const visit=(id:string)=>{if(visiting.has(id))throw invalid();if(done.has(id))return;visiting.add(id);for(const dep of p.steps.find(step=>step.localId===id)!.dependsOn)visit(dep);visiting.delete(id);done.add(id);};
 p.steps.forEach(step=>visit(step.localId));return p;
}
export function parseDramaTaskPlanReport(value:unknown,proposal:DramaTaskPlanProposal):DramaTaskPlanReport{
 const parsed=reportSchema.safeParse(value);if(!parsed.success)throw invalid();
 const r=parsed.data;
 if(r.projectId!==proposal.projectId||r.branchId!==proposal.branchId||r.targetObjectId!==proposal.targetObjectId||r.objectRevision!==proposal.expectedObjectRevision||r.steps.length!==proposal.steps.length)throw invalid();
 const seen=new Set<string>();
 const steps=r.steps.map(step=>{
  const original=proposal.steps.find(row=>row.localId===step.localId);
  if(!original||seen.has(step.localId)||step.taskType!==original.taskType||JSON.stringify(step.dependsOn)!==JSON.stringify(original.dependsOn))throw invalid();
  seen.add(step.localId);
  const policy=step.policy===undefined?undefined:parseDramaPreparePolicy(step.policy);
  if(policy&&(policy.projectId!==r.projectId||policy.branchId!==r.branchId||policy.targetObjectId!==r.targetObjectId||policy.taskType!==step.taskType))throw invalid();
  const role=step.taskType.startsWith('shot.')?'director':step.taskType.startsWith('script.')?'script_reviewer':'episode_writer';
  if(policy&&(policy.roleId!==role||policy.configurationId&&policy.configurationId!==r.configurationId))throw invalid();
  if(step.status==='ready'&&(!policy?.available||!r.configurationId||step.dependsOn.some(id=>r.steps.find(row=>row.localId===id)?.status!=='completed')))throw invalid();
  if(step.candidateArtifactId&&step.taskType!=='script.audit'&&step.taskType!=='script.recheck')throw invalid();
  return {...step,...(policy?{policy}:{})} as DramaTaskPlanStepReport;
 });
 return {...r,steps};
}
export function parseDramaTaskPlanDraft(value:unknown):DramaTaskPlanDraft|null{
 const parsed=draftSchema.safeParse(value);if(!parsed.success)return null;
 try{
  const v=parsed.data;
  if(v.lastValidated){const proposal=parseDramaTaskPlanProposal(v.lastValidated.proposal);return {...v,lastValidated:{proposal,report:parseDramaTaskPlanReport(v.lastValidated.report,proposal)}};}
  return {...v,lastValidated:undefined};
 }catch{return null;}
}
export async function validateDramaTaskPlan(proposal:DramaTaskPlanProposal,scope:DramaScope,http:Pick<Http,'request'>=api):Promise<DramaTaskPlanReport>{
 const p=parseDramaTaskPlanProposal(proposal);
 if(p.projectId!==scope.projectId||p.branchId!==scope.branchId||p.targetObjectId!==scope.targetId)throw invalid();
 const before=getSessionScope();
 if(before.phase!=='unknown'&&(before.phase!=='active'||before.identity!==`${scope.workspaceId}:${scope.userId}`))throw invalid();
 // This endpoint only reads and validates. It has no command journal because
 // there is no Run, preparation, approval or side effect to recover.
 const result=await http.request('POST','/runtime/drama-agents/v1/plan-proposals/validate',p),after=getSessionScope();
 if(after.generation!==before.generation||after.phase!==before.phase||after.identity!==before.identity)throw invalid();
 return parseDramaTaskPlanReport(result,p);
}
export function selectDramaTaskPlanStep(proposal:DramaTaskPlanProposal,report:DramaTaskPlanReport,id:string):DramaTaskPlanChoice{
 const p=parseDramaTaskPlanProposal(proposal),r=parseDramaTaskPlanReport(report,p),step=r.steps.find(row=>row.localId===id),original=p.steps.find(row=>row.localId===id);
 if(!step||!original||step.status!=='ready')throw new Error('这一步尚不能准备，请先处理计划中列出的缺项。');
 return{selection:{proposal:p,selectedLocalId:id,validationDigest:r.validationDigest},report:r,step,goal:original.goal,taskType:original.taskType};
}

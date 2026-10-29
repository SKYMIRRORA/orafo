import { z } from 'zod';
import { api, type Http } from './http';
import type { PlannedCommand } from './diff';
import type { TimelineCommandScope } from './timeline-command-journal';

const id=z.string().uuid(),digest=z.string().regex(/^[a-f0-9]{64}$/),row=z.record(z.string(),z.unknown());
const resource=z.enum(['entity','take','asset','timeline','clip','track','caption']);
const request=z.object({schemaVersion:z.literal(1),kind:z.literal('timeline_usage_take_replace'),branchId:id,usageId:id,newTakeId:id,evidence:z.string().min(1).max(1000)}).strict();
const reference=z.object({resourceType:resource,resourceId:id,revision:z.number().int().nonnegative(),selector:z.enum(['resource','clip.placement_and_audio','caption.content_timing_and_source']),digest}).strict();
const media=z.object({takeId:id,assetId:id,sourceRunId:z.string().min(1).optional(),sha256:digest,mimeType:z.string().min(1)}).strict();
const mapping=z.object({oldStartTick:z.number().int().nonnegative(),oldEndTick:z.number().int().positive(),newStartTick:z.number().int().nonnegative(),newEndTick:z.number().int().positive(),evidence:z.string().min(1)}).strict();
export const changeSetPlanSchema=z.object({schemaVersion:z.literal(1),kind:z.literal('change-set-proposal'),scope:z.object({workspaceId:id,actorId:id,projectId:id,branchId:id}).strict(),request,timelineId:id,entityId:id,readSet:z.array(reference).min(1).max(256),writeSet:z.array(z.object({resourceType:z.literal('clip'),resourceId:id,selector:z.literal('clip.take_and_source'),before:row,after:row}).strict()).length(1),protectSet:z.array(reference).min(1).max(256),membership:z.array(z.string()).max(256),impacts:z.array(z.object({resourceType:resource,resourceId:id,state:z.enum(['must_review','reusable']),reason:z.string().min(1),path:z.array(z.string()).min(1)}).strict()).max(256),oldMedia:media,newMedia:media,sourceMap:mapping,expectedRevisions:z.record(z.string().uuid(),z.number().int().positive()),digest}).strict();
export type ChangeSetRequest=z.infer<typeof request>;
export type ChangeSetPlan=z.infer<typeof changeSetPlanSchema>;
function canonical(value:unknown):unknown{return Array.isArray(value)?value.map(canonical):value&&typeof value==='object'?Object.fromEntries(Object.entries(value).sort(([a],[b])=>a.localeCompare(b)).map(([key,item])=>[key,canonical(item)])):value;}
const same=(a:unknown,b:unknown)=>JSON.stringify(canonical(a))===JSON.stringify(canonical(b));
export function validateChangeSet(value:unknown,scope:TimelineCommandScope,input:ChangeSetRequest):ChangeSetPlan{
 const plan=changeSetPlanSchema.parse(value);
 if(!same(plan.scope,scope)||!same(plan.request,input)||plan.writeSet[0].resourceId!==input.usageId||plan.newMedia.takeId!==input.newTakeId||plan.oldMedia.takeId===plan.newMedia.takeId||plan.writeSet[0].before.takeId!==plan.oldMedia.takeId||plan.writeSet[0].after.takeId!==plan.newMedia.takeId)throw Error('局部变更回执与当前片段、作者或候选不符。');
 const keys=plan.readSet.map(ref=>`${ref.resourceType}:${ref.resourceId}`);
 if(new Set(keys).size!==keys.length||keys.some((key,index)=>index>0&&key<=keys[index-1])||plan.readSet.some(ref=>ref.selector!=='resource')||plan.protectSet.length!==keys.length||plan.protectSet.some((ref,index)=>`${ref.resourceType}:${ref.resourceId}`!==keys[index]||ref.selector==='clip.placement_and_audio'&&(ref.resourceType!=='clip'||ref.resourceId!==input.usageId)||ref.selector==='caption.content_timing_and_source'&&ref.resourceType!=='caption'))throw Error('读取或保护范围不完整，原稿尚未修改。');
 const expected=Object.fromEntries(plan.readSet.filter(ref=>ref.revision>0).map(ref=>[ref.resourceId,ref.revision]));
 const members=plan.readSet.filter(ref=>['clip','track','caption'].includes(ref.resourceType)).map(ref=>`${ref.resourceType}:${ref.resourceId}`).sort();
 if(!same(expected,plan.expectedRevisions)||!same(members,plan.membership)||plan.protectSet.some((ref,index)=>ref.revision!==plan.readSet[index].revision||ref.selector!==(ref.resourceType==='caption'?'caption.content_timing_and_source':ref.resourceType==='clip'&&ref.resourceId===input.usageId?'clip.placement_and_audio':'resource'))||plan.sourceMap.evidence!==input.evidence||plan.sourceMap.oldStartTick!==0||plan.sourceMap.newStartTick!==0||plan.sourceMap.oldEndTick!==plan.sourceMap.newEndTick)throw Error('版本、成员或字段保护与首批适配范围不符。');
 return plan;
}
export async function previewChangeSet(scope:TimelineCommandScope,input:ChangeSetRequest,http:Pick<Http,'request'>=api):Promise<ChangeSetPlan>{
 request.parse(input);const value=await http.request('POST',`/projects/${scope.projectId}/change-sets/preview`,input);return validateChangeSet(value,scope,input);
}
/** Submission still uses the existing durable timeline journal, lease protocol,
 * original clip.replaceTake receipt and explicit human confirmation. */
export function changeSetCommand(plan:ChangeSetPlan,scope:TimelineCommandScope,confirmed:boolean):PlannedCommand{
 if(!confirmed)throw Error('请先核对本次修改、保护范围和待复核项。');validateChangeSet(plan,scope,plan.request);
 return{type:'clip.replaceTake',payload:{usageId:plan.request.usageId,oldTakeId:plan.oldMedia.takeId,newTakeId:plan.newMedia.takeId,sourceMap:plan.sourceMap,changeSet:plan},entityIds:[plan.entityId],usageIds:[plan.request.usageId],expected:{...plan.expectedRevisions},refetchAfter:true};
}

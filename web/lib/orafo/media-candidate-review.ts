import {mediaCandidateRecheckSchema,mediaCandidateRecheckAssessmentSchema} from './media-candidate-recheck-model';
import {z} from 'zod';
import {api,OrafoApiError,type Http} from './http';
import {currentSession} from './auth';
import {getSessionScope,type SessionScope} from './session-scope';
import {browserOperationSlots,type BrowserOperationSlots} from './browser-operation-slots';
import type {Session} from './types';
import type {PlannedCommand} from './diff';

const uuid=z.string().uuid(),hash=z.string().regex(/^[a-f0-9]{64}$/),rev=z.number().int().positive().safe(),tick=z.number().int().nonnegative().safe();
export const mediaCandidateSourcePinSchema=z.object({projectId:uuid,branchId:uuid,entityId:uuid,entityRevision:rev,usageId:uuid,usageRevision:rev,timelineId:uuid,trackId:uuid,trackKind:z.enum(['video','audio']),oldTakeId:uuid,startTick:tick,sourceInTick:tick,durationTick:rev,playbackRate:z.object({numerator:rev.max(1000000),denominator:rev.max(1000000)}).strict(),takeId:uuid,takeRevision:rev,assetId:uuid,sha256:hash,size:rev.max(128*1024*1024),mimeType:z.string(),durationMs:tick,provenanceSha256:hash}).strict();
const coverage=z.object({startTick:tick,endTick:rev}).strict();
export const mediaObservationSchema=z.object({state:z.enum(['observed','inferred','uncertain','not_reviewed']),text:z.string().max(2000)}).strict();
export const mediaCandidateReviewSchema=z.object({schemaVersion:z.literal(1),source:mediaCandidateSourcePinSchema,window:z.object({kind:z.enum(['still','range']),startTick:tick,endTick:tick,timebase:z.literal(1000)}).strict(),playback:z.object({loaded:z.boolean(),ended:z.boolean(),coverage:z.array(coverage).max(64)}).strict(),picture:mediaObservationSchema,sound:mediaObservationSchema,decision:z.enum(['usable','needs_changes']),issues:z.array(z.string().min(1).max(500)).max(12),confirmed:z.boolean(),reason:z.string().max(1000),recheck:mediaCandidateRecheckSchema.optional()}).strict();
const viewSchema=z.object({id:uuid,reviewerId:uuid,revision:rev,digest:hash,document:mediaCandidateReviewSchema,current:z.boolean(),recheckAssessment:mediaCandidateRecheckAssessmentSchema.optional()}).strict();
const sourceSchema=z.object({pin:mediaCandidateSourcePinSchema,digest:hash,choices:z.array(z.object({takeId:uuid,label:z.string(),mimeType:z.string()}).strict()).max(64),moreChoices:z.boolean(),reviews:z.array(viewSchema).max(20)}).strict();
export type MediaReviewSource=z.infer<typeof sourceSchema>;
export type MediaReviewPin=z.infer<typeof mediaCandidateSourcePinSchema>;
export type MediaReview=z.infer<typeof mediaCandidateReviewSchema>;
export type MediaReviewView=z.infer<typeof viewSchema>;
export type MediaReviewScope={projectId:string;branchId:string};
export type MediaCoverage={startTick:number;endTick:number};
const goJSON=(v:unknown)=>JSON.stringify(v).replace(/[<>&\u2028\u2029]/gu,c=>`\\u${c.charCodeAt(0).toString(16).padStart(4,'0')}`);
export async function mediaReviewHash(v:unknown){return Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',new TextEncoder().encode(goJSON(v)))),n=>n.toString(16).padStart(2,'0')).join('');}

/** Playback-event receipt only. Seeking never fills a gap and ended alone
 * never proves the omitted middle was played, watched or heard. */
export class MediaPlaybackCoverage {
  loaded=false;ended=false;coverage:MediaCoverage[]=[];
  private last:{tick:number;wall:number}|null=null;
  constructor(readonly durationMs:number){}
  load(){this.loaded=true;}
  start(time:number,wall:number){this.last={tick:Math.max(0,Math.min(this.durationMs,Math.round(time*1000))),wall};}
  seek(){this.last=null;}
  sample(time:number,wall:number,playing:boolean,rate=1){
    const now=Math.max(0,Math.min(this.durationMs,Math.round(time*1000))),previous=this.last;
    if(playing&&previous&&now>previous.tick&&wall>=previous.wall&&now-previous.tick<=(wall-previous.wall)*rate+250&&rate>0&&rate<=4){
      const intervals=[...this.coverage,{startTick:previous.tick,endTick:now}].sort((a,b)=>a.startTick-b.startTick),merged:MediaCoverage[]=[];
      for(const item of intervals){const prior=merged.at(-1);if(prior&&item.startTick<=prior.endTick)prior.endTick=Math.max(prior.endTick,item.endTick);else merged.push({...item});}
      // Do not bridge small gaps to make a false full-range receipt. More than
      // 64 genuinely disjoint segments requires another explicit review.
      if(merged.length<=64)this.coverage=merged;
    }
    this.last=playing?{tick:now,wall}:null;
  }
  snapshot(){return{loaded:this.loaded,ended:this.ended,coverage:this.coverage.map(c=>({...c}))};}
}
export function mediaCoverageContains(v:MediaCoverage[],start:number,end:number){let cursor=start;if(end<=start)return false;for(const c of v){if(c.endTick<=cursor)continue;if(c.startTick>cursor)return false;cursor=c.endTick;if(cursor>=end)return true;}return false;}
export function mediaReviewUseCommand(review:MediaReviewView,newStartTick:number,newEndTick:number,evidence:string):PlannedCommand{
  const d=mediaCandidateReviewSchema.parse(review.document),p=d.source;
  if(!review.current||d.decision!=='usable'||p.takeId===p.oldTakeId)throw new Error('请先保存当前候选的可使用人审记录；同一Take无需替换。');
  if(d.recheck && (review.recheckAssessment?.status!=='independently_supported'||!review.recheckAssessment.independent||!review.recheckAssessment.originalCurrent||!review.recheckAssessment.candidateCurrent))throw new Error('原问题尚未完整独立复验；请核对两份原件和全部问题后再使用。');
  if(p.mimeType.startsWith('video/')&&(d.picture.state!=='observed'||d.sound.state!=='observed'))throw new Error('视频须在同一确认范围亲自核对画面和原声音，不能跳过听审。');
  if(!Number.isSafeInteger(newStartTick)||!Number.isSafeInteger(newEndTick)||newStartTick<0||newEndTick<=newStartTick||!evidence.trim())throw new Error('请明确实际新源范围与对应依据。');
  const oldDuration=p.durationTick*p.playbackRate.numerator/p.playbackRate.denominator,oldEnd=p.sourceInTick+oldDuration;
  if(!Number.isSafeInteger(oldEnd))throw new Error('原使用源范围不能精确表示，请先在原时间线处理速率。');
  if(!p.mimeType.startsWith('image/')&&(newStartTick<d.window.startTick||newEndTick>d.window.endTick))throw new Error('实际使用范围超过已确认的人审范围。');
  return{type:'clip.replaceTake',payload:{usageId:p.usageId,oldTakeId:p.oldTakeId,newTakeId:p.takeId,sourceMap:{oldStartTick:p.sourceInTick,oldEndTick:oldEnd,newStartTick,newEndTick,evidence:evidence.trim()},mediaReview:{id:review.id,revision:review.revision,digest:review.digest}},entityIds:[p.entityId],usageIds:[p.usageId],expected:{[p.usageId]:p.usageRevision,[review.id]:review.revision},refetchAfter:true};
}

const pendingSchema=z.object({version:z.literal(1),workspaceId:uuid,actorId:uuid,projectId:uuid,branchId:uuid,id:uuid,commandId:uuid,revision:tick,hash:hash,digest:hash}).strict();
type Pending=z.infer<typeof pendingSchema>;
const commandSchema=z.object({commandId:uuid,type:z.literal('media.candidate.review.save'),schemaVersion:z.literal(1),workspaceId:uuid,projectId:uuid,branchId:uuid,actor:z.object({kind:z.literal('user'),id:uuid}).strict(),scope:z.object({entityIds:z.array(uuid)}).strict(),expectedRevisions:z.record(z.string(),tick),payload:z.object({id:uuid,document:mediaCandidateReviewSchema}).strict(),correlationId:uuid}).strict();
const receiptSchema=z.object({schemaVersion:z.literal(1),requestHash:hash,request:commandSchema,result:z.object({commandId:uuid,revisions:z.record(z.string(),tick)}).passthrough()}).strict();
export class MediaCandidateReviewClient{
  constructor(readonly scope:MediaReviewScope,private readonly deps:{http?:Pick<Http,'request'>;slots?:BrowserOperationSlots;session?:()=>Promise<Session|null>;scope?:()=>SessionScope;id?:()=>string}={}){}
  private http(){return this.deps.http??api;}private slots(){return this.deps.slots??browserOperationSlots;}
  private async bind(){const get=this.deps.scope??getSessionScope,before=get(),session=await(this.deps.session??currentSession)(),active=get();if(!session||before.generation!==active.generation||active.phase!=='active'||active.identity!==`${session.workspace.id}:${session.user.id}`)throw new Error('登录范围已变化，原人审保持隔离。');const assert=()=>{const now=get();if(now.phase!=='active'||now.generation!==active.generation||now.identity!==active.identity)throw new Error('账号或工作室已变化，请在原账号核对原编号。');};return{session,assert,key:`media-candidate-review:${active.identity}:${this.scope.projectId}:${this.scope.branchId}`};}
  async source(usageId:string,takeId:string){uuid.parse(usageId);uuid.parse(takeId);const b=await this.bind(),out=sourceSchema.parse(await this.http().request('GET',`/projects/${this.scope.projectId}/media-candidate-reviews/source?branchId=${this.scope.branchId}&usageId=${usageId}&takeId=${takeId}`,undefined,undefined,{assertCurrent:b.assert}));b.assert();if(out.pin.projectId!==this.scope.projectId||out.pin.branchId!==this.scope.branchId||out.pin.usageId!==usageId||out.pin.takeId!==takeId||await mediaReviewHash(out.pin)!==out.digest)throw new Error('原媒体与使用位置DTO指纹不一致。');b.assert();return out;}
  private command(b:Awaited<ReturnType<MediaCandidateReviewClient['bind']>>,id:string,reviewId:string,revision:number,document:MediaReview){return commandSchema.parse({commandId:id,type:'media.candidate.review.save',schemaVersion:1,workspaceId:b.session.workspace.id,projectId:this.scope.projectId,branchId:this.scope.branchId,actor:{kind:'user',id:b.session.user.id},scope:{entityIds:[document.source.entityId]},expectedRevisions:{[reviewId]:revision},payload:{id:reviewId,document:mediaCandidateReviewSchema.parse(document)},correlationId:id});}
  private async receipt(p:Pending,b:Awaited<ReturnType<MediaCandidateReviewClient['bind']>>){b.assert();const v=receiptSchema.parse(await this.http().request('GET',`/projects/${this.scope.projectId}/media-candidate-reviews/commands/${p.commandId}?branchId=${this.scope.branchId}`,undefined,undefined,{assertCurrent:b.assert}));b.assert();const c=v.request;if(v.requestHash!==p.hash||await mediaReviewHash(c)!==p.hash||c.commandId!==p.commandId||c.workspaceId!==p.workspaceId||c.projectId!==p.projectId||c.branchId!==p.branchId||c.actor.id!==p.actorId||c.payload.id!==p.id||c.correlationId!==p.commandId||Object.keys(c.expectedRevisions).length!==1||c.expectedRevisions[p.id]!==p.revision||c.scope.entityIds.length!==1||c.scope.entityIds[0]!==c.payload.document.source.entityId||await mediaReviewHash(c.payload.document)!==p.digest||v.result.commandId!==p.commandId||v.result.revisions[p.id]!==p.revision+1)throw new Error('原人审保存请求或回执无法核对；原编号保持。');b.assert();return v;}
  async save(id:string,revision:number,document:MediaReview){uuid.parse(id);tick.parse(revision);const b=await this.bind(),slots=this.slots(),slot=await slots.read(b.key,b.assert);if(slot.raw)throw new Error('原保存尚未核对，请先查询原编号。');const commandId=(this.deps.id??(()=>crypto.randomUUID()))(),command=this.command(b,commandId,id,revision,document),p:Pending={version:1,workspaceId:b.session.workspace.id,actorId:b.session.user.id,projectId:this.scope.projectId,branchId:this.scope.branchId,id,commandId,revision,hash:await mediaReviewHash(command),digest:await mediaReviewHash(command.payload.document)},raw=JSON.stringify(p);if(!await slots.compareAndSet(b.key,slot,raw,b.assert))throw new Error('另一标签正在保存，请先核对原编号。');try{const out=await this.http().request<{commandId:string;revisions:Record<string,number>}>('POST',`/projects/${this.scope.projectId}/commands`,command,undefined,{assertCurrent:b.assert});b.assert();if(out.commandId!==commandId||out.revisions?.[id]!==revision+1)throw new Error('原人审保存接单回执不一致。');await this.receipt(p,b);if(!await slots.compareAndSet(b.key,{initialized:true,raw},null,b.assert))throw new Error('保存已记录，恢复标识尚未解除，请查询原编号。');return id;}catch(e){if(e instanceof OrafoApiError&&['revision_conflict','revision_required','media_review_invalid','media_review_source_changed','media_review_source_unavailable','media_review_source_too_large','forbidden','not_found','invalid_argument'].includes(e.code))await slots.compareAndSet(b.key,{initialized:true,raw},null,b.assert);throw e;}}
  async recover(){const b=await this.bind(),slots=this.slots(),slot=await slots.read(b.key,b.assert);if(!slot.raw)return null;const p=pendingSchema.parse(JSON.parse(slot.raw));if(p.workspaceId!==b.session.workspace.id||p.actorId!==b.session.user.id||p.projectId!==this.scope.projectId||p.branchId!==this.scope.branchId)throw new Error('原保存不属于当前范围。');await this.receipt(p,b);if(!await slots.compareAndSet(b.key,slot,null,b.assert))throw new Error('恢复标识已变化，请保留原编号。');return p.id;}
}

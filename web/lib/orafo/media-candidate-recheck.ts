import {z} from 'zod';
import {api,type Http} from './http';
import {currentSession} from './auth';
import {getSessionScope,type SessionScope} from './session-scope';
import type {Session} from './types';
import {mediaCandidateReviewSchema,mediaCoverageContains,mediaReviewHash,type MediaReview,type MediaReviewPin,type MediaReviewScope} from './media-candidate-review';
import {mediaCandidateRecheckAssessmentSchema,mediaCandidateRecheckSourceSchema,mediaRecheckRefSchema,type MediaRecheckRef,type MediaRecheckSource,type MediaRecheckObservation} from './media-candidate-recheck-model';

const viewSchema=z.object({id:z.string().uuid(),reviewerId:z.string().uuid(),revision:z.number().int().positive().safe(),digest:z.string().regex(/^[a-f0-9]{64}$/),document:mediaCandidateReviewSchema,current:z.boolean(),recheckAssessment:mediaCandidateRecheckAssessmentSchema.optional()}).strict();
export const mediaRecheckStatusLabel={needs_revision:'仍需修改',unverified:'复验尚未核实',source_changed:'原问题或媒体来源已变化',self_checked:'本人自检，未独立闭合',independently_supported:'独立人审声明支持本范围修复'};
export function mediaRecheckFullyObserved(pin:MediaReviewPin,window:MediaReview['window'],v:MediaRecheckObservation){
 if(!v.playback.loaded||!pin.mimeType.startsWith('image/')&&!mediaCoverageContains(v.playback.coverage,window.startTick,window.endTick))return false;
 return pin.mimeType.startsWith('image/')?v.picture.state==='observed'&&v.sound.state==='not_reviewed':pin.mimeType.startsWith('audio/')?v.sound.state==='observed'&&v.picture.state==='not_reviewed':pin.mimeType.startsWith('video/')&&v.picture.state==='observed'&&v.sound.state==='observed';
}
export function newMediaRecheckDocument(source:MediaRecheckSource):MediaReview{
 const s=mediaCandidateRecheckSourceSchema.parse(source),p=structuredClone(s.candidatePin),window={kind:p.mimeType.startsWith('image/')?'still' as const:'range' as const,startTick:0,endTick:p.mimeType.startsWith('image/')?0:p.durationMs,timebase:1000 as const};
 const blank=()=>({playback:{loaded:false,ended:false,coverage:[]},picture:{state:'not_reviewed' as const,text:''},sound:{state:'not_reviewed' as const,text:''}});
 return mediaCandidateReviewSchema.parse({schemaVersion:1,source:p,window,...blank(),decision:'needs_changes',issues:['复验尚未完成'],confirmed:false,reason:'',recheck:{originalReview:structuredClone(s.original),originalSnapshot:structuredClone(s.originalSnapshot),originalObservation:blank(),mapping:{originalWindow:structuredClone(s.originalSnapshot.window),candidateWindow:structuredClone(window),evidence:''},resolutions:s.originalSnapshot.issues.map(issue=>({issueId:issue.issueId,state:'unverified',evidence:''}))}});
}
export function validateMediaRecheckForSave(value:MediaReview){
 const d=mediaCandidateReviewSchema.parse(value),r=d.recheck;
 if(!r||!r.mapping.evidence.trim()||r.resolutions.length!==r.originalSnapshot.issues.length||JSON.stringify(r.mapping.originalWindow)!==JSON.stringify(r.originalSnapshot.window)||JSON.stringify(r.mapping.candidateWindow)!==JSON.stringify(d.window))throw new Error('请固定两份原件的完整核对范围，并填写对应依据。');
 for(const [i,item]of r.resolutions.entries()){
  if(item.issueId!==r.originalSnapshot.issues[i]?.issueId||!item.evidence.trim())throw new Error('请逐一保留全部原问题，明确本次判断与依据。');
  if(item.state==='supported'&&(!mediaRecheckFullyObserved(r.originalSnapshot.source,r.originalSnapshot.window,r.originalObservation)||!mediaRecheckFullyObserved(d.source,d.window,{playback:d.playback,picture:d.picture,sound:d.sound})))throw new Error('登记支持修复前，请本次亲自核对两份媒体对应范围；视频须核对画面和原声。');
 }
 return d;
}
export class MediaCandidateRecheckClient{
 constructor(readonly scope:MediaReviewScope,private readonly deps:{http?:Pick<Http,'request'>;session?:()=>Promise<Session|null>;scope?:()=>SessionScope}={}){}
 private async bind(){const get=this.deps.scope??getSessionScope,before=get(),session=await(this.deps.session??currentSession)(),now=get();if(!session||before.generation!==now.generation||now.phase!=='active'||now.identity!==`${session.workspace.id}:${session.user.id}`)throw new Error('登录范围已变化，原复验保持隔离。');return{actor:session.user.id,assert:()=>{const v=get();if(v.phase!=='active'||v.generation!==now.generation||v.identity!==now.identity)throw new Error('账号或工作室已变化，请在原账号核对原复验。');}};}
 async source(original:MediaRecheckRef,takeId:string){
  const fixed=mediaRecheckRefSchema.parse(original);z.string().uuid().parse(takeId);const b=await this.bind(),q=new URLSearchParams({branchId:this.scope.branchId,reviewId:fixed.id,reviewRevision:String(fixed.revision),reviewDigest:fixed.digest,takeId});
  const out=mediaCandidateRecheckSourceSchema.parse(await(this.deps.http??api).request('GET',`/projects/${this.scope.projectId}/media-candidate-reviews/recheck-source?${q}`,undefined,undefined,{assertCurrent:b.assert}));b.assert();
  if(JSON.stringify(out.original)!==JSON.stringify(fixed)||out.candidatePin.projectId!==this.scope.projectId||out.candidatePin.branchId!==this.scope.branchId||out.candidatePin.takeId!==takeId||out.originalSnapshot.source.projectId!==this.scope.projectId||out.originalSnapshot.source.branchId!==this.scope.branchId||out.originalSnapshot.source.usageId!==out.candidatePin.usageId||out.originalSnapshot.source.entityId!==out.candidatePin.entityId||out.independent!==(out.originalReviewerId!==b.actor)||await mediaReviewHash(out.candidatePin)!==out.candidateDigest)throw new Error('复验来源、原问题或候选指纹不匹配。');
  for(const [i,issue]of out.originalSnapshot.issues.entries())if(issue.index!==i||issue.issueId!==`mi-${await mediaReviewHash({review:fixed,index:i,text:issue.text})}`)throw new Error('原问题编号与固定人审文字不一致。');
  b.assert();return out;
 }
 async review(id:string){z.string().uuid().parse(id);const b=await this.bind(),out=viewSchema.parse(await(this.deps.http??api).request('GET',`/projects/${this.scope.projectId}/media-candidate-reviews/${id}?branchId=${this.scope.branchId}`,undefined,undefined,{assertCurrent:b.assert}));b.assert();if(out.id!==id||out.document.source.projectId!==this.scope.projectId||out.document.source.branchId!==this.scope.branchId||await mediaReviewHash(out.document)!==out.digest)throw new Error('原复验记录与当前工程指纹不一致。');b.assert();return out;}
}

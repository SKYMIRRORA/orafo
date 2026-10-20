import type { BriefDocument,DeliverableRequirement,AudioDeliveryTargets,AudioDeliveryTargetSource } from './brief';
import type { AssetUsePurpose } from './assetUse';
export interface DeliveryUseContext { purpose:'unspecified'|AssetUsePurpose; commercial:'unspecified'|'yes'|'no' }
export type DeliveryUseStatus = 'satisfied'|'conflict'|'not_yet_valid'|'expired'|'unknown'|'manual_review'|'context_incomplete'|'unavailable';
export type DeliveryUseAction = 'freeze'|'seal'|'download';
export interface DeliveryUseFinding { layer:'source'|'package_file'; key:string;dependencyKey:string;requirementId:string;assetId:string;recordId:string;recordRevision:number;valuesDigest:string;code:string;status:DeliveryUseStatus;field:string;message:string;decisionId?:string }
export interface DeliveryUseDecisionInput { id:string;kind:'manual_review'|'exception';checkDigest:string;findingKeys:string[];reason:string;basis?:string;expiresAt?:string;actions:DeliveryUseAction[] }
export interface DeliveryUseDecision extends DeliveryUseDecisionInput { deliveryRevisionId:string;actorId:string;actorMembershipRevision:number;createdAt:string;dependencyDigest:string;contextDigest:string;policyDigest:string;fileDependencyDigest?:string;filePolicyDigest?:string;coversPackageFiles:boolean;revoked:boolean;active:boolean }
export interface DeliveryUseCheck { algorithmVersion:string;checkedAt:string;nextChangeAt?:string;dependencyDigest:string;contextDigest:string;policyDigest:string;fileDependencyDigest:string;filePolicyDigest:string;fileDependencyCount:number;fileAssetCount:number;decisionDigest:string;checkDigest:string;context:DeliveryUseContext;coverage:{complete:boolean;dependencyCount:number;assetCount:number;limit:number;notes:{requirementId?:string;code:string;message:string;blocking:boolean}[]};findings:DeliveryUseFinding[];ready:boolean;decisions:DeliveryUseDecision[] }
export interface DeliveryBinding { requirementId:string;kind:'video'|'audio'|'cover'|'subtitles'|'source-project'|'notes';renderId?:string;audioRenderId?:string;assetId?:string;text?:string;language:string }
export interface DeliverySourceSummary {snapshotSha256:string;useRecordsDigest?:string;entityCount:number;usageCount:number;captionCount:number;excludedAuxiliaryCount:number;originalBytes?:number;assets:{id:string;name:string;mimeType:string;size:number;sha256:string;durationMs:number;usages:{id:string;sourceInTick:number;sourceOutTick:number;sourceTimebase:number;startTick:number;durationTick:number;timebase:number}[]}[]}
export interface DeliveryFile { requirementId:string;title:string;kind:DeliveryBinding['kind'];path:string;assetId:string;sha256:string;size:number;mimeType:string;width:number;height:number;durationMs:number;language:string;languageSource:'human';approverId:string;quality:string;renderId?:string;audioRenderId?:string;renderProjectRevision?:number;audio?:DeliveryAudioProof;captionMode?:string;captions?:{id:string;startTick:number;endTick:number;timebase:number;text:string}[];text?:string;source?:DeliverySourceSummary;prepared?:boolean }
export interface DeliveryPreflight {ready:boolean;technicalReady?:boolean;useCheck?:DeliveryUseCheck;bound:number;required:number;files:DeliveryFile[];diagnostics:{requirementId?:string;code:string;message:string;action:'brief'|'render'|'canvas'|'transcript'|'binding'}[]}
export interface DeliveryDraft {id:string;briefId:string;briefRevision:number;briefDocument:BriefDocument;bindings:DeliveryBinding[];useContext?:DeliveryUseContext;revision:number}
export interface DeliveryRevision {id:string;ordinal:number;briefId:string;briefRevision:number;briefDocument:BriefDocument;projectRevision:number;files:DeliveryFile[];useContext?:DeliveryUseContext;useCheck?:DeliveryUseCheck;roundId:string;revision:number;createdAt:string;reviewStatus:string;roundRevision:number;package?:unknown}
export interface DeliveryContext {projectRevision:number;brief:{id:string;revision:number};document:BriefDocument;draft:DeliveryDraft|null;preflight:DeliveryPreflight;revisions:DeliveryRevision[];renders:{id:string;assetId:string;createdAt:string;report:{snapshotRevision:number;durationSeconds:number;width:number;height:number}}[];audioRenders?:{id:string;assetId:string;createdAt:string;report:DeliveryAudioReport;options:{renderPlan:{scope:{projectRevision:number}}}}[];members:{id:string;name:string;role:string}[]}
export interface FixedDelivery {delivery:DeliveryRevision;round:{id:string;revision:number;status:'open'|'approved'|'changes_requested'};reviewers:{reviewer_id:string;name:string;active:boolean}[];decisions:{reviewer_id:string;reviewerName:string;decision:'approved'|'changes_requested';created_at:string}[];currentUseCheck?:DeliveryUseCheck;currentUseAction?:DeliveryUseAction;legacyUnchecked?:boolean;package:null|{id:string;manifestJson:string;manifestSha256:string;createdAt:string}}

export interface DeliveryAudioReport {kind:'audio-delivery-report';schemaVersion:1;sampleRate:number;channels:number;bitsPerSample:number;durationTick:number;decodedSamples:number;output:{sha256:string;size:number};loudness:{integratedLufs:number|null;truePeakDbtp:number|null;integratedStatus:string;peakStatus:string}}
export interface DeliveryAudioTargetResult {status:'not-configured'|'pending'|'indeterminate'|'pass'|'fail';measured:number|null;target:number|null;tolerance:number|null}
export interface DeliveryAudioProof {planDigest:string;snapshotDigest:string;profileDigest:string;reportDigest:string;report:DeliveryAudioReport;targetSource:AudioDeliveryTargetSource;targets:AudioDeliveryTargets;targetCheck:{overall:DeliveryAudioTargetResult['status'];integratedLufs:DeliveryAudioTargetResult;truePeakDbtp:DeliveryAudioTargetResult}}
export function deliveryRequirementKind(r:DeliverableRequirement):DeliveryBinding['kind']|null {
 const k=r.role||({mp4:'video',png:'cover',jpg:'cover',srt:'subtitles'} as const)[r.format as 'mp4'];
 if(k==='video'&&r.format==='mp4'||k==='audio'&&r.format==='wav'||k==='cover'&&['png','jpg'].includes(r.format)||k==='subtitles'&&r.format==='srt'||k==='source-project'&&r.format==='zip'||k==='notes'&&['txt','md'].includes(r.format))return k;
 return null;
}
export function deliveryBindingForSelection(req:DeliverableRequirement,value:string,language=''):DeliveryBinding|null {
 const kind=deliveryRequirementKind(req);if(!kind)return null;
 const base={requirementId:req.id,kind,language};
 if(kind==='cover')return {...base,assetId:value};
 if(kind==='notes')return {...base,text:value};
 if(kind==='audio')return {...base,audioRenderId:value.replace(/^audio:/,'')};
 if((kind==='subtitles'||kind==='source-project')&&value.startsWith('audio:'))return {...base,audioRenderId:value.slice(6)};
 return {...base,renderId:value.replace(/^video:/,'')};
}

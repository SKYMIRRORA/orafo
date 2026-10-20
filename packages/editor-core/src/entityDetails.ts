import type {Asset,CreativeEntity,Take,Scope} from './domain';
export type DetailKind='identity'|'costume'|'expression'|'pose'|'productVariant'|'environment';
export type DetailKnowledge='known'|'unknown'|'none';
export interface DetailValue{value:string;knowledge:DetailKnowledge}
export interface DetailBody{schemaVersion:1;name:string;fields:Record<string,DetailValue>;sourceNature:'recorded'|'creative'|'unspecified';sourceNote:string;sourceTakeId?:string}
export interface DetailDocument{id:string;entityId:string;kind:DetailKind;draftVersionId?:string;confirmedVersionId?:string;revision:number}
export interface DetailSource{takeId?:string;assetId?:string;sha256?:string;mimeType?:string;size?:number;width?:number;height?:number;name?:string;url?:string}
export interface DetailVersion{id:string;documentId:string;entityId:string;kind:DetailKind;versionNumber:number;body:DetailBody;sourceSnapshot:DetailSource;contentHash:string;sourceAudit:Record<string,unknown>;createdAt:string;revision:1}
export interface DetailDecision{id:string;documentId:string;versionId:string;action:'confirmed'|'withdrawn';reason:string;actorId:string;decisionNumber:number;createdAt:string}
export interface DetailPin{identityVersionId:string;stateVersionIds:string[];overrides?:Record<string,DetailValue>}
export interface DetailBinding{id:string;revision:number;sourceEntityId:string;targetEntityId?:string;spec:{sourceEntityId:string;targetEntityId?:string;name:string;role:string;status:string;versionPolicy:string;takeId?:string;detailPin?:DetailPin}}
export interface DetailConstraint{id:string;entityId:string;field:string;reason:string;enabled:boolean;revision:number}
export interface DetailContext{entity:CreativeEntity;definitions:Partial<Record<DetailKind,{label:string;fields:{key:string;label:string}[]}>>;documents:DetailDocument[];versions:DetailVersion[];decisions:DetailDecision[];constraints:DetailConstraint[];references:DetailBinding[];takes:(Take&{asset:Asset})[]}
export interface DetailBindingPreview{entityId:string;bindingIds:string[];expectedRevisions:Record<string,number>;scope:Scope;items:{bindingId:string;targetEntityId?:string;targetTitle?:string;before:unknown;after:unknown}[];resolved:{effective:Record<string,DetailValue>;text:string;digest:string};digest:string}
export interface DetailDraft{id:string;kind:DetailKind;baseRevision:number;body:DetailBody;baseBody:DetailBody|null;updatedAt:string}
export const detailLabels:Record<DetailKind,string>={identity:'身份基准',costume:'服装',expression:'表情',pose:'姿势',productVariant:'商品版本',environment:'环境状态'};
export function detailStatus(versionId:string,decisions:DetailDecision[]):'draft'|'confirmed'|'withdrawn'{return decisions.filter(d=>d.versionId===versionId).sort((a,b)=>b.decisionNumber-a.decisionNumber)[0]?.action||'draft'}
export function detailDraftDirty(d:DetailDraft):boolean{return !d.baseBody||JSON.stringify(d.body)!==JSON.stringify(d.baseBody)}
export function emptyDetailBody(fields:{key:string}[]):DetailBody{return{schemaVersion:1,name:'',fields:Object.fromEntries(fields.map(f=>[f.key,{value:'',knowledge:'unknown' as const}])),sourceNature:'unspecified',sourceNote:''}}
export function detailDraftKey(userId:string,workspaceId:string,projectId:string,branchId:string,entityId:string):string{return `orafo-entity-details:${userId}:${workspaceId}:${projectId}:${branchId}:${entityId}`}

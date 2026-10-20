export type ScriptBlockKind='scene'|'action'|'character'|'dialogue'|'parenthetical'|'transition'|'raw';
export interface ScriptBlock {id:string;kind:ScriptBlockKind;text:string;sceneId?:string;speakerEntityId?:string;cueBlockId?:string;contentRevision:number;lineage?:string[]}
export interface ScriptScene {id:string;headingBlockId:string;number:string;locationEntityId?:string}
export interface ScriptAnchor {sourceScriptId?:string;sourceBranchId?:string;blockSha256?:string;blockId:string;blockContentRevision:number;scriptRevision:number;start:number;end:number;offsetUnit:'unicode_scalar';quote:string;sha256:string}
export interface ScriptRequirement {id:string;revision:number;text:string;anchor:ScriptAnchor;disposition:'active'|'intentionally_omitted'|'retired';reason?:string}
export interface ScriptLink {id:string;revision:number;requirementId:string;targetEntityId:string;targetTitle:string;takeId?:string;deleted?:boolean}
export interface ScriptConfirmation {id:string;requirementId:string;requirementRevision:number;linkId:string;linkRevision:number;anchor:ScriptAnchor;takeId:string;assetId:string;sha256:string;adoptedTakeId:string;actorId:string;reason:string;needsReview?:boolean}
export interface ScriptProposal {id:string;requirementId:string;requirementRevision:number;anchor:ScriptAnchor;title:string;description:string;durationSeconds:number;state:'proposed'|'applied';targetEntityId:string;linkId:string;appliedCommandId?:string}
export interface ScriptDocument {schemaVersion:1;blocks:ScriptBlock[];scenes:ScriptScene[];requirements:ScriptRequirement[];links:ScriptLink[];confirmations:ScriptConfirmation[];proposals:ScriptProposal[];retiredBlockIds?:string[];subjectReferences?:{id:string;entityId:string;kind:'character'|'location'|'prop';requirementIds:string[]}[]}
export interface ScriptCoverageState {requirementId:string;planning:'unplanned'|'linked';material:'none'|'missing'|'available';review:'unconfirmed'|'confirmed'|'needs_review';sourceCurrent:boolean;brokenLinks:number}
export interface ScriptFileSource {assetId:string;name:string;size:number;sha256:string;encoding:string;bom:boolean;format:'txt'|'fountain'}
export interface StructuredScript {id:string;entityId:string;revision:number;document:ScriptDocument;originalDocument:{entityRevision:number;content:string;richText?:unknown;sha256:string;source?:ScriptFileSource};coverageStates:ScriptCoverageState[]}
export function rawScript(text:string):ScriptDocument{return {schemaVersion:1,blocks:text?[{id:crypto.randomUUID(),kind:'raw',text,contentRevision:1}]:[],scenes:[],requirements:[],links:[],confirmations:[],proposals:[]}}
export function scriptPlainText(d:ScriptDocument){return d.blocks.map(b=>b.text).join('\n\n')}
export function scalarSelection(text:string,start:number,end:number){return {start:Array.from(text.slice(0,start)).length,end:Array.from(text.slice(0,end)).length}}

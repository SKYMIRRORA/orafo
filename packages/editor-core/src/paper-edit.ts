import type {TranscriptSource,TranscriptDocument,CaptionMapping} from './transcript';
export interface PaperEditEntry {id:string;segmentId:string;sourceStartTick:number;sourceEndTick:number}
export interface PaperEditSpec {schemaVersion:1;name:string;startTick:number;entries:PaperEditEntry[]}
export interface PaperEditDiagnostic {id:string;code:string;message:string;entryId?:string;blocking:boolean}
export interface PaperEditClip {entryId:string;segmentId:string;sourceStartTick:number;sourceEndTick:number;startTick:number;endTick:number;text:string;speakerId:string;speakerLabel:string;contextBefore:string;contextAfter:string;caption:CaptionMapping}
export interface PaperEditPlan {schemaVersion:1;name:string;startTick:number;endTick:number;timebase:1000;trackKind:'audio'|'video';clips:PaperEditClip[];diagnostics:PaperEditDiagnostic[];ready:boolean}
export interface PaperEdit {id:string;transcriptId:string;transcriptRevision:number;source:TranscriptSource;transcriptDocument:TranscriptDocument;specification:PaperEditSpec;state:'draft'|'applied';appliedCommandId?:string;appliedPlan?:{plan:PaperEditPlan;trackId:string;usageIds:string[];captionIds:string[];confirmedBy:string};revision:number;createdAt:string}
export interface PaperEditPreview {plan:PaperEditPlan;expectedRevisions:Record<string,number>;digest:string;source:TranscriptSource;state:'draft'|'applied'}

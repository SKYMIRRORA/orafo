import type { StructuredScript, ScriptBlock, ScriptScene } from './script.ts';
/** Transport contracts shared by the studio and Go CommandService. No renderer state belongs here. */
import type { Transcript, TranscriptSpeaker } from './transcript.ts';
import type { ClipVisual } from './clipVisual.ts';
import type { PictureMotion } from './pictureMotion.ts';
export type { ClipVisual } from './clipVisual.ts';
export type JsonValue = string | number | boolean | null | JsonValue[] | { [key: string]: JsonValue };
export type JsonObject = { [key: string]: JsonValue };
export type EntityType = 'note' | 'text' | 'script' | 'character' | 'location' | 'shot' | 'design' | 'audio' | 'video' | 'image' | 'reference' | 'sequence' | 'panel' | 'product' | 'prop';
export interface Project {
  id: string; workspaceId: string; branchId: string; boardId: string; timelineId: string;
  branchHeadRevision?: number; defaultBranchId?: string;
  name: string; kind: string; description: string; status: string; revision: number;
  createdAt: string; updatedAt: string;
}
export interface CreativeEntity {
  id: string; workspaceId: string; projectId: string; branchId: string; type: EntityType;
  title: string; content: string; properties: JsonObject; revision: number;
  createdAt: string; updatedAt: string;
}
export interface BoardItem {
  id: string; boardId: string; entityId: string; x: number; y: number;
  width: number; height: number; zIndex: number; revision: number;
  positionLocked?: boolean; hidden?: boolean;
}
export interface Relation {
  id: string; projectId: string; sourceId: string; targetId: string; type: string;
  role?: string; order?: number; revision?: number;
}
export interface Asset {
  id: string; projectId: string; name: string; mimeType: string; size: number; sha256: string;
  width: number; height: number; durationMs: number; url: string; createdAt: string;
  metadata?: JsonObject;
}
export interface Take {
  id: string; entityId: string; assetId: string; label: string;
  status: string; selected: boolean; createdAt: string;
  revision?: number; sourceRevision?: number; generationJobId?: string;
}
export interface Rational { numerator: number; denominator: number }
/** Linear gain over an original local time span; trimmed usages retain an exact window. */
export interface AudioFades {
  schemaVersion: 1; curve: 'linear-amplitude';
  basisDurationTick: number; offsetTick: number;
  fadeInTick: number; fadeOutTick: number;
}
export interface AudioFadeSettings { fadeInTick: number; fadeOutTick: number }
export interface Timeline {
  id: string; revision: number; timebase: number; frameRate: Rational;
}
export interface Track {
  id: string; timelineId: string; name: string; kind: 'video' | 'image' | 'dialogue' | 'music' | 'audio' | 'sfx' | 'caption';
  order: number; revision: number; locked?: boolean; muted?: boolean;
}
export interface Clip {
  /** A stable usage identity; an entity may appear in several independent clips. */
  id: string; timelineId: string; entityId: string; takeId?: string;
  kind: 'media' | 'placeholder'; trackId: string;
  startTick: number; sourceInTick: number; durationTick: number;
  sourceTimebase: number; timebase: number; playbackRate: Rational;
  volume: number; revision: number; sequenceItemId?: string;
  keyframes?: Keyframe[]; fadeInTick?: number; fadeOutTick?: number;
  visual?: ClipVisual | null;
  pictureMotion?: PictureMotion | null;
  audioFades?: AudioFades | null;
}
export interface Keyframe {
  id: string; property: 'volume' | 'opacity' | 'x' | 'y' | 'scale';
  anchor: 'source' | 'clip' | 'timeline'; tick: number; value: number;
}
export interface Caption {
  style?: CaptionStyle | null;
  sourceAnchor?: { transcriptId?: string; transcriptRevision?: number; usageId?: string; usageRevision?: number; segmentId?: string; assetId?: string; takeId?: string; sourceStartTick?: number; sourceEndTick?: number; needsReview?: boolean };
  id: string; startTick: number; endTick: number; text: string; timebase: number; revision: number;
  usageId?: string;
}
export interface AssetMetadata { id:string; workspaceId:string; projectId:string; assetId:string; displayName:string; tags:string[]; purpose:string; revision:number; fieldWrites:Record<string,{revision:number;commandId:string}>; createdAt:string; updatedAt:string }
export interface CaptionStyle { version:1; fontId:string; fontSizeBP:number; fill:string; outline:string; outlineBP:number; anchor:number; xBP:number; yBP:number; safeLeftBP:number; safeRightBP:number; safeTopBP:number; safeBottomBP:number; enforceSafeArea:boolean }
export interface Brief { id?: string; projectId?: string; revision?: number; content?: string; [field: string]: JsonValue | undefined }
export interface ProjectSnapshot {
  assetMetadata?: AssetMetadata[];
  project: Project; brief: Brief | null; entities: CreativeEntity[]; boardItems: BoardItem[];
  relations: Relation[]; assets: Asset[]; takes: Take[]; clips: Clip[]; captions: Caption[];
  timeline?: Timeline; tracks?: Track[];
  comments?: JsonObject[]; checkpoints?: JsonObject[]; history?: JsonObject[];
  transcripts?: Transcript[];
  scripts?: StructuredScript[];
}
export interface Actor { kind: 'user' | 'agent' | 'workflow' | 'service'; id: string }
export interface Scope {
  assetIds?: readonly string[];
  entityIds: readonly string[]; usageIds?: readonly string[]; boardItemIds?: readonly string[];
  fields?: Readonly<Record<string, readonly string[]>>;
}
export interface CommandPayloads {
  'assetMetadata.organize': {assetIds:string[];digest:string;rules:{name:{mode:'keep'|'prefix'|'suffix'|'number';text:string;start:number;digits:number};tags:{mode:'keep'|'add'|'remove'|'replace';values:string[]};purpose:{mode:'keep'|'set'|'clear';value:string};collection:{mode:'keep'|'add'|'remove';id:string}}};
  'assetMetadata.undo': {batchCommandId:string;digest:string};
  'script.initialize': {id:string;entityId:string;blocks:ScriptBlock[];scenes:ScriptScene[]};
  'script.save': {id:string;blocks:ScriptBlock[];scenes:ScriptScene[]};
  'coverage.requirement.upsert': {id:string;requirementId:string;text:string;blockId:string;start:number;end:number;disposition?:string;reason?:string};
  'coverage.link.upsert': {id:string;linkId:string;requirementId?:string;targetEntityId?:string;takeId?:string;remove?:boolean};
  'coverage.confirm': {id:string;linkId:string;reason:string};
  'script.shots.propose': {id:string;proposalId:string;requirementId:string;title:string;description:string;durationSeconds:number};
  'script.shots.apply': {id:string;proposalId:string;confirmed:boolean};
  'entity.create': { id?: string; type: EntityType; title: string; content?: string; properties?: JsonObject; x?: number; y?: number };
  'entity.update': { id: string; title?: string; content?: string; properties?: JsonObject };
  'entity.delete': { id: string };
  'board.move': { items: { id: string; x: number; y: number; width?: number; height?: number }[] };
  'board.item.delete': { id: string };
  'take.select': { id: string };
  'clip.upsert': Omit<Clip, 'revision'>;
  'clip.visual.set': { usageId: string; visual: ClipVisual | null };
  'clip.picture-motion.set': { usageId: string; visual: ClipVisual | null; pictureMotion: PictureMotion | null };
  'clip.rate.set': { usageId: string; playbackRate: Rational };
  'clip.audio.fades.set': { usageId: string; audioFades: AudioFadeSettings | null };
  'clip.replaceTake': { usageId: string; oldTakeId: string; newTakeId: string; sourceMap: { oldStartTick: number; oldEndTick: number; newStartTick: number; newEndTick: number; evidence: string } };
  'timeline.edit': TimelineEdit;
  'track.update': { id: string; locked?: boolean; muted?: boolean };
  'caption.delete': { id: string };
  'caption.upsert': { id?: string; startTick: number; endTick: number; text: string; timebase: number; style?:CaptionStyle|null };
  'transcript.start': { entityId: string; takeId: string; startTick: number; endTick: number; language: string; granularity: 'sentence' | 'word' };
  'transcript.correct': { id: string; patches: { id: string; text?: string; speakerId?: string; startTick?: number; endTick?: number; confirmTiming?: boolean }[]; reason?: string };
  'transcript.speakers': { id: string; speakers: TranscriptSpeaker[]; reason: string };
  'transcript.applyCaptions': { id: string; usageId: string; segmentIds: string[]; replaceCaptionIds?: string[]; allowClipped?: boolean };
  'command.undo': { commandId: string };
}
export type TimelineClipInput = Pick<Clip, 'id' | 'timelineId' | 'entityId' | 'takeId' | 'kind' | 'trackId' | 'startTick' | 'sourceInTick' | 'durationTick' | 'sourceTimebase' | 'timebase' | 'playbackRate' | 'volume' | 'visual' | 'audioFades' | 'pictureMotion'>;
export type TimelineEdit =
  | { operation: 'split'; usageId: string; atTick: number }
  | { operation: 'trim'; usageId: string; startTick: number; endTick: number }
  | { operation: 'slip'; usageId: string; sourceInTick: number }
  | { operation: 'move'; usageId: string; startTick: number; trackId?: string }
  | { operation: 'delete'; usageId: string }
  | { operation: 'rippleDelete'; startTick: number; endTick: number; trackIds: string[] }
  | { operation: 'insert' | 'overwrite'; clip: TimelineClipInput };
export interface CommandEnvelope<T extends keyof CommandPayloads = keyof CommandPayloads> {
  commandId: string; type: T; schemaVersion: 1; workspaceId: string; projectId: string; branchId: string;
  actor: Actor; scope: Scope; expectedRevisions: Record<string, number>; payload: CommandPayloads[T];
  correlationId: string; causationId?: string;
}
export interface DomainEvent<T = JsonObject> {
  id: string; projectId: string; commandId: string; type: string; revision: number; payload: T;
}

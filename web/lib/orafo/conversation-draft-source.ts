import type { ProjectReference } from '@/lib/studio';
import { snapshotReferences } from './mapping';
import type { Snapshot } from './types';
import { shotPropReferences, shotPropReferenceFingerprint } from './shot-prop-references';

export type DraftMediaSource = Pick<ProjectReference, 'entityId' | 'takeId' | 'assetId' | 'sourceVersion'>;
export type ConversationDraftManifest = { kind: 'text-only' | 'node' | 'poster'; references: DraftMediaSource[]; attachments: DraftMediaSource[]; targetId?: string; targetAvailable?: boolean; localRevision?: string };
export const TEXT_ONLY_DRAFT: ConversationDraftManifest = { kind: 'text-only', references: [], attachments: [] };
export function conversationReferenceManifest(snapshot: Snapshot, targetId: string): ConversationDraftManifest {
 const linked = new Set(snapshot.relations.filter(row => row.targetId === targetId && ['character_in_shot', 'location_in_shot'].includes(row.type)).map(row => row.sourceId));
 const ids = [targetId, ...snapshot.entities.filter(row => linked.has(row.id)).map(row => row.id)];
 let props: ProjectReference[] = [];
 try { props = shotPropReferences(snapshot, targetId).references; } catch { /* Keep the draft readable; its changed basis still requires a new check. */ }
 const localRevision = shotPropReferenceFingerprint(snapshot, targetId);
 return { kind: 'node', targetId, targetAvailable: snapshot.entities.some(row => row.id === targetId),
  ...(localRevision ? { localRevision } : {}),
  references: snapshotReferences(snapshot).map(({ entityId, takeId, assetId, sourceVersion }) => ({ entityId, takeId, assetId, ...(sourceVersion ? { sourceVersion: structuredClone(sourceVersion) } : {}) })),
  attachments: [...ids.flatMap(entityId => {
   const entity = snapshot.entities.find(row => row.id === entityId);
   return snapshot.takes.filter(row => row.entityId === entityId && row.selected && row.status !== 'rejected').map(take => {
    const asset = snapshot.assets.find(row => row.id === take.assetId);
    return { entityId, takeId: take.id, assetId: take.assetId, ...(entity && asset?.sha256 ? { sourceVersion: { entityRevision: entity.revision, takeRevision: take.revision, sha256: asset.sha256.toLowerCase() } } : {}) };
   });
  }), ...props.map(({ entityId, takeId, assetId, sourceVersion }) => ({ entityId, takeId, assetId, sourceVersion }))] };
}

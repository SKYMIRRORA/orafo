/** User-supplied records. Neither an upload nor a saved record certifies a licence. */
export type AssetUsePurpose = 'internal_review' | 'client_delivery' | 'public_distribution';
export type AssetUsePermission = 'unspecified' | 'allowed' | 'forbidden';
export interface AssetUseProof { id:string; title:string; text:string; url:string }
export interface AssetUseValues {
 schemaVersion:1;
 sourceName:string; sourceUrl:string; creator:string; sourceNotes:string;
 proofs:AssetUseProof[];
 purposes:{mode:'unspecified'|'unrestricted'|'only';values:AssetUsePurpose[]};
 commercialUse:AssetUsePermission;
 originalDistribution:AssetUsePermission;
 validFrom:string;
 expiry:{mode:'unspecified'|'none'|'at';at:string};
 timeZone:string;
 restrictionsText:string;
}
export interface AssetUseSourceAudit {
 sourceWorkspaceId:string; sourceProjectId:string; sourceAssetId:string; sourceRecordId:string;
 sourceRevision:number; sourceSha256:string; sourceSize:number; sourceValuesDigest:string;
 sourceRegisteredBy:string; sourceRegisteredAt:string;
 archiveSha256:string; importedBy:string; importedAt:string;
}
export interface AssetUseRecord {
 id:string; workspaceId:string; projectId:string; assetId:string; sha256:string; size:number;
 revision:number; values:AssetUseValues; valuesDigest:string;
 registeredBy:string; registeredAt:string; updatedAt:string;
 validFromUtc:string; expiresAtUtc:string;
 sourceAudit:AssetUseSourceAudit[]; importedPending:boolean;
}
export interface AssetUseRecordResponse { record:AssetUseRecord; limits:Record<string,number> }
export interface AssetUseHistoryItem { id:string; commandId:string; actorId:string; reason:string; createdAt:string; record:AssetUseRecord }
export interface AssetUseHistory { items:AssetUseHistoryItem[]; nextCursor:string }
export interface AssetUseScope { workspaceId:string; projectId:string; branchId:string; assetId:string; sha256:string; size:number }
export interface AssetUseSave { assetId:string; values:AssetUseValues; reason:string; confirmImported:boolean }

export function emptyAssetUseValues():AssetUseValues {
 return {schemaVersion:1,sourceName:'',sourceUrl:'',creator:'',sourceNotes:'',proofs:[],purposes:{mode:'unspecified',values:[]},commercialUse:'unspecified',originalDistribution:'unspecified',validFrom:'',expiry:{mode:'unspecified',at:''},timeZone:'',restrictionsText:''};
}

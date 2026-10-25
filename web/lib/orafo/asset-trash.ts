import { api, OrafoApiError, type Http } from './http';

export type AssetTrashState = { assetId: string; trashed: boolean; revision: number; updatedAt: string | null; requestId?: string };
export type AssetTrashItem = AssetTrashState & { name: string; mimeType: string; size: number; projectId: string; projectName: string; projectStatus: string };
export type AssetTrashPage = { items: AssetTrashItem[]; nextCursor: string; workspaceId: string; retainsOriginals: true; releasesQuota: false };
export type AssetTrashIdentity = { workspaceId: string; userId: string };
export type AssetTrashOperation = AssetTrashIdentity & { assetId: string; requestId: string; expectedRevision: number; action: 'trash' | 'restore' };
export type AssetTrashPendingStatus = { kind: 'none' } | { kind: 'pending'; operation: AssetTrashOperation } | { kind: 'blocked'; reason: string };
type Transport = Pick<Http, 'request'>;
const key = (identity: AssetTrashIdentity, id: string) => `orafo:asset-trash:${identity.workspaceId}:${identity.userId}:${id}`;
const announce = () => { try { window.dispatchEvent(new Event('orafo:asset-trash-updated')); } catch { /* A confirmed receipt remains confirmed even if local notification fails. */ } };
function state(value: AssetTrashState, id: string) {
 if (!value || value.assetId !== id || typeof value.trashed !== 'boolean' || !Number.isSafeInteger(value.revision) || value.revision < 0) throw new Error('原件回收站身份或版本无法核对');
 return value;
}
export const readAssetTrash = async (assetId: string, transport: Transport = api) => state(await transport.request<AssetTrashState>('GET', `/assets/${encodeURIComponent(assetId)}/trash`), assetId);
export async function listAssetTrash(identity: AssetTrashIdentity, cursor = '', transport: Transport = api) {
 const value = await transport.request<AssetTrashPage>('GET', `/assets/trash?limit=50&cursor=${encodeURIComponent(cursor)}`);
 if (value.workspaceId !== identity.workspaceId || !Array.isArray(value.items) || value.retainsOriginals !== true || value.releasesQuota !== false) throw new Error('回收站返回范围无法核对');
 return value;
}
function validOperation(value: unknown, identity: AssetTrashIdentity, assetId: string): value is AssetTrashOperation {
 if (!value || typeof value !== 'object') return false;
 const candidate=value as AssetTrashOperation;
 return candidate.assetId===assetId&&candidate.workspaceId===identity.workspaceId&&candidate.userId===identity.userId&&typeof candidate.requestId==='string'&&candidate.requestId.length>0&&Number.isSafeInteger(candidate.expectedRevision)&&candidate.expectedRevision>=0&&candidate.expectedRevision<Number.MAX_SAFE_INTEGER&&(candidate.action==='trash'||candidate.action==='restore');
}
export function assetTrashPendingStatus(identity: AssetTrashIdentity, assetId: string): AssetTrashPendingStatus {
 let raw: string|null;
 try { raw=sessionStorage.getItem(key(identity,assetId)); }
 catch { return {kind:'blocked',reason:'浏览器无法读取原请求恢复信息，尚未提交新操作。'}; }
 if(raw===null)return {kind:'none'};
 try { const value:unknown=JSON.parse(raw);if(validOperation(value,identity,assetId))return {kind:'pending',operation:value}; }
 catch { /* Keep damaged recovery information rather than replace an unknown request. */ }
 return {kind:'blocked',reason:'原请求恢复记录损坏或身份范围不符，已保留原记录，不能创建新操作。'};
}
export function pendingAssetTrash(identity: AssetTrashIdentity, assetId: string): AssetTrashOperation | null {
 const status=assetTrashPendingStatus(identity,assetId);return status.kind==='pending'?status.operation:null;
}
export function listPendingAssetTrash(identity: AssetTrashIdentity): AssetTrashOperation[] {
 const prefix=key(identity,'');const items:AssetTrashOperation[]=[];
 try{for(let i=0;i<sessionStorage.length;i++){const name=sessionStorage.key(i);if(name?.startsWith(prefix)){const status=assetTrashPendingStatus(identity,name.slice(prefix.length));if(status.kind==='pending')items.push(status.operation)}}}catch{/* The separate blocking status is shown by the panel; writes also fail closed. */}
 return items;
}
export function assetTrashRecoveryIssues(identity: AssetTrashIdentity): string[] {
 const prefix=key(identity,'');const issues:string[]=[];
 try{for(let i=0;i<sessionStorage.length;i++){const name=sessionStorage.key(i);if(name?.startsWith(prefix)){const status=assetTrashPendingStatus(identity,name.slice(prefix.length));if(status.kind==='blocked')issues.push(status.reason)}}}catch{issues.push('浏览器无法读取原请求恢复信息，不能创建新操作。')}
 return [...new Set(issues)];
}
function confirmed(value: AssetTrashState, operation: AssetTrashOperation) {
 state(value,operation.assetId);
 if (value.requestId!==operation.requestId||value.revision!==operation.expectedRevision+1||value.trashed!==(operation.action==='trash')) throw new Error('回收站原请求回执无法核对');
 return value;
}
function clearMatchingPending(operation:AssetTrashOperation) {
 const status=assetTrashPendingStatus(operation,operation.assetId);
 if(status.kind==='pending'&&status.operation.requestId===operation.requestId){try{sessionStorage.removeItem(key(operation,operation.assetId))}catch{/* Local failure keeps the original record. */}}
}
function clearConfirmed(operation:AssetTrashOperation) {
 clearMatchingPending(operation);
 announce();
}
export async function recoverAssetTrash(operation: AssetTrashOperation, transport: Transport = api) {
 const value=confirmed(await transport.request<AssetTrashState>('GET',`/assets/trash/requests/${encodeURIComponent(operation.requestId)}`),operation);
 clearConfirmed(operation);return value;
}
async function recoverForAction(operation:AssetTrashOperation,action:'trash'|'restore',transport:Transport) {
 const recovered=await recoverAssetTrash(operation,transport);
 if(recovered.trashed!==(action==='trash'))throw new Error('已找回上次操作的回执，请核对当前状态后再决定这次操作。');
 return recovered;
}
export async function changeAssetTrash(identity: AssetTrashIdentity, assetId: string, action: 'trash'|'restore', transport: Transport = api) {
 const status=assetTrashPendingStatus(identity,assetId);
 if(status.kind==='blocked')throw new Error(status.reason);
 // Refresh/reopen recovers only the original receipt; it never resubmits an
 // operation whose outcome has not been confirmed.
 if(status.kind==='pending')return recoverForAction(status.operation,action,transport);
 const current=await readAssetTrash(assetId,transport);
 // A parallel click may have persisted an original while this GET was pending.
 const latest=assetTrashPendingStatus(identity,assetId);
 if(latest.kind==='blocked')throw new Error(latest.reason);
 if(latest.kind==='pending')return recoverForAction(latest.operation,action,transport);
 const operation:AssetTrashOperation={...identity,assetId,action,expectedRevision:current.revision,requestId:crypto.randomUUID()};
 try{sessionStorage.setItem(key(identity,assetId),JSON.stringify(operation))}catch{throw new Error('浏览器无法保存原请求恢复信息，尚未提交新操作。')}
 return submitOriginal(operation,transport,true);
}
async function submitOriginal(operation:AssetTrashOperation,transport:Transport,fresh:boolean) {
 try {
  const value=confirmed(await transport.request<AssetTrashState>('POST',`/assets/${encodeURIComponent(operation.assetId)}/trash`,{requestId:operation.requestId,expectedRevision:operation.expectedRevision,action:operation.action}),operation);
  clearConfirmed(operation);return value;
 }catch(error){
  let recoveryError:unknown;
  try{return await recoverAssetTrash(operation,transport)}catch(reason){recoveryError=reason}
  // An older unknown operation stays pending even if a later authenticated
  // retry is rejected. Only a fresh UUID + definite rejection + original 404
  // can prove that this first submission did not create a committed receipt.
  if(fresh&&error instanceof OrafoApiError&&[400,401,403,404,409,422].includes(error.status)&&recoveryError instanceof OrafoApiError&&recoveryError.status===404)clearMatchingPending(operation);
  throw error;
 }
}
/** Explicit user retry only: same request identity, action and CAS. Never called
 * automatically on refresh or an unknown result. Historical by default. */
export async function retryAssetTrash(operation: AssetTrashOperation, transport: Transport = api) {
 if(!validOperation(operation,operation,operation.assetId))throw new Error('原请求恢复身份或版本无法核对');
 const status=assetTrashPendingStatus(operation,operation.assetId);
 if(status.kind==='blocked')throw new Error(status.reason);
 if(status.kind==='pending'&&(status.operation.requestId!==operation.requestId||status.operation.expectedRevision!==operation.expectedRevision||status.operation.action!==operation.action))throw new Error('这个原件已有另一份待确认原请求，未覆盖恢复记录。');
 if(status.kind==='none'){try{sessionStorage.setItem(key(operation,operation.assetId),JSON.stringify(operation))}catch{throw new Error('浏览器无法保存原请求恢复信息，尚未重试。')}}
 return submitOriginal(operation,transport,false);
}
export function assetTrashError(error: unknown) {
 if(error instanceof OrafoApiError&&error.status===404)return '当前服务或原回执暂不可读，原件状态没有确认更改。';
 if(error instanceof OrafoApiError)return error.message;
 return error instanceof Error?error.message:'操作结果暂未确认，请沿原请求查看回执。';
}

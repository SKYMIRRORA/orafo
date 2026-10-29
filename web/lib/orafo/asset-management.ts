import { api } from './http';
import type { Session } from './types';

export type OrganizationRules = { name: { mode: 'keep'|'prefix'|'suffix'|'number'; text: string; start: number; digits: number }; tags: { mode: 'keep'|'add'|'remove'|'replace'; values: string[] }; purpose: { mode: 'keep'|'set'|'clear'; value: string }; collection: { mode: 'keep'|'add'|'remove'; id: string } };
export type MetadataValues = { displayName: string; tags: string[]; purpose: string };
export type OrganizationPreview = { branchId: string; assetIds: string[]; rules: OrganizationRules; items: { assetId: string; originalName: string; before: MetadataValues; after: MetadataValues; changedFields: string[] }[]; digest: string; expectedRevisions: Record<string,number>; changedCount: number; noChange: boolean; warnings: string[] };
export type OrganizationReceipt = { commandId: string; type: string; actorId: string; branchId: string; result: { commandId: string; projectRevision: number } };
export type OrganizationBatch = {commandId:string;actorId:string;branchId:string;assetIds:string[];createdAt:string;undoneBy?:string|null};
export type OrganizationUndoPreview = {commandId:string;branchId:string;assetIds:string[];items:OrganizationPreview['items'];conflicts:{field:string;reason:string}[];canUndo:boolean;digest:string;expectedRevisions:Record<string,number>};
export type OrganizationRequest = { commandId: string; projectId: string; branchId: string; actorId: string; workspaceId: string; type: 'assetMetadata.organize'|'assetMetadata.undo'; assetIds: string[]; expectedRevisions: Record<string,number>; payload: Record<string,unknown> };
export const initialOrganizationRules: OrganizationRules = { name:{mode:'keep',text:'',start:1,digits:3},tags:{mode:'keep',values:[]},purpose:{mode:'keep',value:''},collection:{mode:'keep',id:''} };
export function parseOrganizationTags(value: string) {
 const tags=[...new Set(value.split(/[,，\n]/).map(tag=>tag.trim()).filter(Boolean))];
 if(tags.length>50 || tags.some(tag=>Array.from(tag).length>80 || /[\u0000-\u001f]/.test(tag))) throw new Error('最多50个标签，每个最多80字，不能含控制字符');
 return tags;
}
export function prepareOrganization(projectId:string,branchId:string,assetIds:string[],rules:OrganizationRules) {
 if(!assetIds.length || new Set(assetIds).size!==assetIds.length || assetIds.length>2000) throw new Error('请选择同一项目中1至2000份不同原件');
 return api.request<OrganizationPreview>('POST',`/projects/${encodeURIComponent(projectId)}/asset-organization/preview`,{branchId,assetIds,rules});
}
export function organizationRequest(session:Session,projectId:string,preview:OrganizationPreview):OrganizationRequest {
 return {commandId:crypto.randomUUID(),projectId,branchId:preview.branchId,actorId:session.user.id,workspaceId:session.workspace.id,type:'assetMetadata.organize',assetIds:[...preview.assetIds],expectedRevisions:{...preview.expectedRevisions},payload:{assetIds:[...preview.assetIds],rules:structuredClone(preview.rules),digest:preview.digest}};
}
export async function submitOrganization(request:OrganizationRequest) {
 const value=await api.request<{commandId:string;projectRevision:number}>('POST',`/projects/${encodeURIComponent(request.projectId)}/commands`,{schemaVersion:1,commandId:request.commandId,correlationId:request.commandId,type:request.type,workspaceId:request.workspaceId,projectId:request.projectId,branchId:request.branchId,actor:{kind:'user',id:request.actorId},scope:{entityIds:[],assetIds:request.assetIds},expectedRevisions:request.expectedRevisions,payload:request.payload});
 if(value.commandId!==request.commandId) throw new Error('返回的整理批次身份不符，请按原批次读取');
 return value;
}
export async function readOrganization(request:OrganizationRequest) {
 const value=await api.request<OrganizationReceipt>('GET',`/projects/${encodeURIComponent(request.projectId)}/asset-organization/commands/${encodeURIComponent(request.commandId)}`);
 if(value.commandId!==request.commandId || value.actorId!==request.actorId || value.branchId!==request.branchId || value.type!==request.type || value.result.commandId!==request.commandId) throw new Error('原整理批次回执身份无法核对');
 return value;
}
export function organizationPendingKey(session:Session){return `orafo:asset-organization:${session.workspace.id}:${session.user.id}`;}
export function storeOrganizationPending(session:Session,request:OrganizationRequest){sessionStorage.setItem(organizationPendingKey(session),JSON.stringify(request));}
export function loadOrganizationPending(session:Session):OrganizationRequest|null {
 let raw:string|null;try{raw=sessionStorage.getItem(organizationPendingKey(session))}catch{return null}if(!raw)return null;
 let value:OrganizationRequest;try{value=JSON.parse(raw) as OrganizationRequest}catch{throw new Error('原批次恢复记录损坏')}
 const id=/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
 if(!value||value.workspaceId!==session.workspace.id||value.actorId!==session.user.id||![value.commandId,value.projectId,value.branchId].every(part=>typeof part==='string'&&id.test(part))||!['assetMetadata.organize','assetMetadata.undo'].includes(value.type)||!Array.isArray(value.assetIds)||!value.assetIds.length||value.assetIds.length>2000||value.assetIds.some(part=>typeof part!=='string'||!id.test(part))||new Set(value.assetIds).size!==value.assetIds.length||!value.payload||typeof value.payload.digest!=='string'||!value.expectedRevisions||typeof value.expectedRevisions!=='object'||!Object.values(value.expectedRevisions).every(revision=>Number.isSafeInteger(revision)&&revision>=0))throw new Error('原批次恢复范围无法核对');
 return value;
}

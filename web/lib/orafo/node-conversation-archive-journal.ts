import { z } from 'zod';
import { api, OrafoApiError } from './http';
import { shownError } from './shown-error';
import { cacheScopeKey, cacheScopeNamespace, parseCacheScope, type CacheScope } from './cache/scope';
import { getSessionScope } from './session-scope';
import { requireBrowserSlotLock, BrowserSlotLockUnavailable } from './browser-slot-lock';
import { browserOperationSlots, BrowserOperationSlotUnavailable, type BrowserOperationSlots } from './browser-operation-slots';

const uuid=z.string().uuid().refine(value=>value===value.toLowerCase()&&value!=='00000000-0000-0000-0000-000000000000');
const revision=z.string().regex(/^[1-9][0-9]*$/).refine(value=>value.length<19||value.length===19&&value<='9223372036854775807');
export const nodeArchiveRequestSchema=z.object({operationId:uuid,projectId:uuid,branchId:uuid,targetObjectId:uuid,expectedMetadataRevision:revision,archived:z.boolean()}).strict();
export type NodeArchiveRequest=z.infer<typeof nodeArchiveRequestSchema>;
const digest=z.string().regex(/^[0-9a-f]{64}$/);
const entrySchema=z.object({version:z.literal(1),namespace:z.string(),cacheKey:z.string(),workspaceId:uuid,actorId:uuid,threadId:uuid,request:nodeArchiveRequestSchema,requestDigest:digest}).strict();
export type NodeArchiveEntry=z.infer<typeof entrySchema>;
export const nodeArchiveReceiptSchema=z.object({schemaVersion:z.literal(1),workspaceId:uuid,actorId:uuid,threadId:uuid,request:nodeArchiveRequestSchema,requestDigest:digest,state:z.enum(['applied','conflict']),metadataRevision:revision,archived:z.boolean(),recordedAt:z.string().refine(value=>Number.isFinite(Date.parse(value)))}).strict();
export type NodeArchiveReceipt=z.infer<typeof nodeArchiveReceiptSchema>;
export const NODE_ARCHIVE_NOTICE='orafo:node-archive-changed:v1';
export const nodeArchiveStorageKey=(scope:CacheScope,project:string,branch:string)=>`orafo:node-archive:v1:${cacheScopeNamespace(scope)}:${project}:${branch}`;
const pendingError=()=>new Error('原话题收纳操作尚待核对，请查询原编号；没有重新发送或更换编号。');
const scopeError=()=>new Error('当前账号、存档服务或页面已变化，原收纳编号保持隔离，没有继续发送或清除。');
export class NodeArchiveNotSentError extends Error {}
export async function nodeArchiveDigest(threadId:string,input:NodeArchiveRequest){
  const request=nodeArchiveRequestSchema.parse(input);uuid.parse(threadId);
  // Same typed field order as Go; every string is a canonical ID or decimal,
  // so no free-form Unicode, HTML escaping or numeric conversion is involved.
  const raw=JSON.stringify({threadId,request});const hash=await crypto.subtle.digest('SHA-256',new TextEncoder().encode(raw));
  return [...new Uint8Array(hash)].map(value=>value.toString(16).padStart(2,'0')).join('');
}
export class NodeConversationArchiveJournal {
  private known:NodeArchiveEntry|null=null;
  constructor(private readonly deps:{projectId:string;branchId:string;getScope:()=>CacheScope|null;isCurrent:()=>boolean;storage?:Pick<Storage,'getItem'|'setItem'>|null;slots?:BrowserOperationSlots;http?:Pick<typeof api,'request'>;notify?:()=>void}){}
  private slots(){return this.deps.slots??browserOperationSlots;}
  private storage(){return this.deps.storage===undefined?localStorage:this.deps.storage;}
  private binding(owner:()=>boolean=()=>true){
    const raw=this.deps.getScope(),session=getSessionScope();if(!raw||session.phase!=='active'||session.identity!==`${raw.workspaceId}:${raw.actorId}`||!this.deps.isCurrent()||!owner())throw scopeError();
    const scope=parseCacheScope(raw,{workspaceId:raw.workspaceId,userId:raw.actorId});return{scope,key:cacheScopeKey(scope),generation:session.generation,owner};
  }
  private current(binding:ReturnType<NodeConversationArchiveJournal['binding']>){const fresh=this.binding(binding.owner);if(fresh.key!==binding.key||fresh.generation!==binding.generation)throw scopeError();}
  private key(scope:CacheScope){return nodeArchiveStorageKey(scope,this.deps.projectId,this.deps.branchId);}
  private parse(raw:string|null,scope:CacheScope):NodeArchiveEntry|null{
    if(raw===null)return null;let entry:NodeArchiveEntry;try{entry=entrySchema.parse(JSON.parse(raw));}catch{throw pendingError();}
    if(entry.namespace!==cacheScopeNamespace(scope)||entry.workspaceId!==scope.workspaceId||entry.actorId!==scope.actorId||entry.request.projectId!==this.deps.projectId||entry.request.branchId!==this.deps.branchId)throw pendingError();
    let sealed:unknown;try{sealed=JSON.parse(entry.cacheKey);}catch{throw pendingError();}
    const current=JSON.parse(cacheScopeKey(scope)) as string[];
    if(!Array.isArray(sealed)||sealed.length!==5||sealed.slice(0,4).some((value,index)=>value!==current[index])||typeof sealed[4]!=='string'||!/^(0|[1-9][0-9]*)$/.test(sealed[4]))throw pendingError();
    // A changed access epoch never permits a new POST. Only an explicit GET
    // may prove the original metadata under current server permission.
    return entry;
  }
  private projected(scope:CacheScope):string|null{
    const raw=this.storage()?.getItem(this.key(scope)+':projection:v1')??null;
    if(raw===null)return null;try{return z.object({version:z.literal(1),raw:z.string().nullable()}).strict().parse(JSON.parse(raw)).raw;}catch{throw pendingError();}
  }
  private project(scope:CacheScope,raw:string|null){this.known=this.parse(raw,scope);try{this.storage()?.setItem(this.key(scope)+':projection:v1',JSON.stringify({version:1,raw}));}catch{/* optional projection; committed IDB owns this operation */}if(this.deps.notify)this.deps.notify();else if(typeof window!=='undefined')window.dispatchEvent(new Event(NODE_ARCHIVE_NOTICE));}
  private async found(binding:ReturnType<NodeConversationArchiveJournal['binding']>){const snapshot=await this.slots().read(this.key(binding.scope),()=>this.current(binding));this.current(binding);const raw=snapshot.initialized?snapshot.raw:this.projected(binding.scope),entry=this.parse(raw,binding.scope);this.known=entry;return{snapshot,raw,entry};}
  async read(){const binding=this.binding();try{return(await this.found(binding)).entry;}catch(cause){this.current(binding);if(!(cause instanceof BrowserOperationSlotUnavailable))throw cause;const projected=this.projected(binding.scope),known=this.known?.namespace===cacheScopeNamespace(binding.scope)?JSON.stringify(this.known):null;if(projected!==null&&known!==null&&projected!==known)throw pendingError();const entry=this.parse(projected??known,binding.scope);if(!entry)throw cause;return entry;}}
  private async locked<T>(binding:ReturnType<NodeConversationArchiveJournal['binding']>,action:()=>Promise<T>){
    const name=this.key(binding.scope),locks=requireBrowserSlotLock();let entered=false;
    try{return await locks.request(name,{mode:'exclusive'},async lock=>{entered=true;if(!lock||lock.name!==name||lock.mode!=='exclusive')throw new BrowserSlotLockUnavailable();this.current(binding);return action();});}
    catch(cause){if(!entered)throw new BrowserSlotLockUnavailable();throw cause;}
  }
  private async clear(entry:NodeArchiveEntry,binding:ReturnType<NodeConversationArchiveJournal['binding']>){
    await this.locked(binding,async()=>{const found=await this.found(binding);if(found.raw!==JSON.stringify(entry))throw pendingError();if(!await this.slots().compareAndSet(this.key(binding.scope),found.snapshot,null,()=>this.current(binding)))throw pendingError();this.project(binding.scope,null);});
  }
  private async settle(raw:unknown,entry:NodeArchiveEntry,binding:ReturnType<NodeConversationArchiveJournal['binding']>){
    this.current(binding);const receipt=nodeArchiveReceiptSchema.parse(raw);
    if(receipt.workspaceId!==entry.workspaceId||receipt.actorId!==entry.actorId||receipt.threadId!==entry.threadId||receipt.requestDigest!==entry.requestDigest||JSON.stringify(receipt.request)!==JSON.stringify(entry.request))throw new Error('原收纳回执不属于保存的请求，编号已保留。');
    if(receipt.state==='applied'&&receipt.archived!==entry.request.archived)throw pendingError();
    let localPendingRetained=false;try{await this.clear(entry,binding);}catch(cause){this.current(binding);if(cause instanceof BrowserOperationSlotUnavailable||cause instanceof BrowserSlotLockUnavailable)localPendingRetained=true;else throw cause;}
    this.current(binding);return{...receipt,localPendingRetained};
  }
  async execute(threadId:string,input:NodeArchiveRequest,owner:()=>boolean=()=>true){
    let prepared:{binding:ReturnType<NodeConversationArchiveJournal['binding']>;entry:NodeArchiveEntry};
    try{
      const binding=this.binding(owner);requireBrowserSlotLock();const request=nodeArchiveRequestSchema.parse(input),requestDigest=await nodeArchiveDigest(threadId,request);this.current(binding);
      const entry=entrySchema.parse({version:1,namespace:cacheScopeNamespace(binding.scope),cacheKey:binding.key,workspaceId:binding.scope.workspaceId,actorId:binding.scope.actorId,threadId,request,requestDigest});
      if(request.projectId!==this.deps.projectId||request.branchId!==this.deps.branchId)throw scopeError();
      await this.locked(binding,async()=>{const found=await this.found(binding);if(found.entry)throw pendingError();if(!await this.slots().compareAndSet(this.key(binding.scope),found.snapshot,JSON.stringify(entry),()=>this.current(binding)))throw pendingError();this.project(binding.scope,JSON.stringify(entry));});this.current(binding);prepared={binding,entry};
    }catch(cause){throw new NodeArchiveNotSentError(shownError(cause,'原操作无法持久保存，没有发送请求。'));}
    const{binding,entry}=prepared;this.current(binding);
    let response:unknown;try{response=await(this.deps.http??api).request('POST',`/runtime/node-conversations/${threadId}/archive-operations`,entry.request,undefined,{keepalive:true});}
    catch(cause){this.current(binding);if(cause instanceof OrafoApiError&&cause.status===409&&cause.code==='NODE_CONVERSATION_METADATA_CONFLICT'){response=await(this.deps.http??api).request('GET',`/runtime/node-conversations/${threadId}/archive-operations/${entry.request.operationId}`);}else throw cause;}
    return this.settle(response,entry,binding);
  }
  async recover(owner:()=>boolean=()=>true){
    const binding=this.binding(owner),entry=await this.read();this.current(binding);if(!entry)throw pendingError();
    const raw=await(this.deps.http??api).request('GET',`/runtime/node-conversations/${entry.threadId}/archive-operations/${entry.request.operationId}`);this.current(binding);return this.settle(raw,entry,binding);
  }
}

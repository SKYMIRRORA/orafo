import { z } from 'zod';
import { api, OrafoApiError, type Http } from './http';
import { currentSession } from './auth';
import { getSessionScope, type SessionScope } from './session-scope';
import { browserOperationSlots, type BrowserOperationSlots } from './browser-operation-slots';
import type { Session, Snapshot } from './types';

const uuid=z.string().uuid(), hash=z.string().regex(/^[a-f0-9]{64}$/), revision=z.number().int().positive().safe();
export const storyAnchorSchema=z.object({sourceScriptId:uuid,sourceBranchId:uuid,blockSha256:hash,blockId:uuid,blockContentRevision:revision,scriptRevision:revision,start:z.number().int().nonnegative(),end:z.number().int().positive(),offsetUnit:z.literal('unicode_scalar'),quote:z.string().min(1).max(8000),sha256:hash}).strict();
export const storyStateSchema=z.object({schemaVersion:z.literal(1),facts:z.array(z.object({id:uuid,claim:z.string().min(1).max(4000),evidence:z.array(storyAnchorSchema).min(1).max(30)}).strict()).max(200),knowledge:z.array(z.object({id:uuid,factId:uuid,subjectKind:z.enum(['character','audience']),subjectId:uuid.optional(),state:z.enum(['known','believed','suspected','unknown']),acquiredAt:storyAnchorSchema,uses:z.array(storyAnchorSchema).max(30),acquiredOrder:z.number().int().min(0).max(1000000).optional(),useOrders:z.array(z.number().int().min(0).max(1000000)).optional()}).strict()).max(400),obligations:z.array(z.object({id:uuid,promise:z.string().min(1).max(4000),setup:z.array(storyAnchorSchema).min(1).max(30),payoffPlan:z.string().max(4000),payoff:z.array(storyAnchorSchema).max(30),disposition:z.enum(['tracking','open','cancelled','completed']),reason:z.string().max(2000)}).strict()).max(200)}).strict();
const status=z.object({id:uuid,state:z.string()}).strict();
const contextSchema=z.object({projectId:uuid,branchId:uuid,scriptId:uuid,entityId:uuid,revision,document:z.object({schemaVersion:z.literal(1),blocks:z.array(z.object({id:uuid,text:z.string(),contentRevision:revision}).passthrough()),storyState:storyStateSchema.optional()}).passthrough(),projection:z.object({facts:z.array(status),knowledge:z.array(status),obligations:z.array(status),issues:z.array(z.object({code:z.string(),recordId:uuid,blockId:uuid.optional(),message:z.string()}).strict())}).strict(),characters:z.array(z.object({id:uuid,title:z.string()}).strict())}).strict();
export type StoryState=z.infer<typeof storyStateSchema>;
export type StoryAnchor=z.infer<typeof storyAnchorSchema>;
export type StoryStateContext=z.infer<typeof contextSchema>;
export type StoryStateScope={projectId:string;branchId:string;entityId:string};
const pendingSchema=z.object({version:z.literal(1),workspaceId:uuid,actorId:uuid,projectId:uuid,branchId:uuid,entityId:uuid,scriptId:uuid,commandId:uuid,expectedRevision:revision,stateDigest:hash}).strict();
type Pending=z.infer<typeof pendingSchema>;
const empty=():StoryState=>({schemaVersion:1,facts:[],knowledge:[],obligations:[]});
export const emptyStoryState=empty;
export function parseStoryStateContext(raw:unknown,scope:StoryStateScope):StoryStateContext {
  const v=contextSchema.parse(raw);
  if(v.projectId!==scope.projectId||v.branchId!==scope.branchId||v.entityId!==scope.entityId)throw new Error('故事状态来源与当前工程或剧本不一致。');
  return v;
}
export async function storyStateHash(value:unknown) {
  const sorted=(v:unknown):unknown=>Array.isArray(v)?v.map(sorted):v&&typeof v==='object'?Object.fromEntries(Object.keys(v).sort().map(k=>[k,sorted((v as Record<string,unknown>)[k])])):v;
  const bytes=await crypto.subtle.digest('SHA-256',new TextEncoder().encode(JSON.stringify(sorted(value))));
  return Array.from(new Uint8Array(bytes),n=>n.toString(16).padStart(2,'0')).join('');
}
export async function storyBlockAnchor(context:StoryStateContext,blockId:string):Promise<StoryAnchor> {
  const b=context.document.blocks.find(v=>v.id===blockId);
  if(!b||!b.text.trim()||Array.from(b.text).length>4000)throw new Error('请选择不超过4,000字的真实非空正文块。');
  const digest=async(text:string)=>Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',new TextEncoder().encode(text))),n=>n.toString(16).padStart(2,'0')).join('');
  const sha=await digest(b.text);
  return {sourceScriptId:context.scriptId,sourceBranchId:context.branchId,blockSha256:sha,blockId:b.id,blockContentRevision:b.contentRevision,scriptRevision:context.revision,start:0,end:Array.from(b.text).length,offsetUnit:'unicode_scalar',quote:b.text,sha256:sha};
}
export type StoryStateRebindResult = { state: StoryState; rebound: number; missingBlockIds: string[] };

/** Rebind every story-state anchor to the current script blocks via storyBlockAnchor.
 * Missing blocks stay as-is and are listed — never invent text or change revisions server. */
export async function rebindStoryStateAnchors(state: StoryState, context: StoryStateContext): Promise<StoryStateRebindResult> {
  const missing = new Set<string>();
  let rebound = 0;
  const rebindOne = async (anchor: StoryAnchor): Promise<StoryAnchor> => {
    const block = context.document.blocks.find(v => v.id === anchor.blockId);
    if (!block) { missing.add(anchor.blockId); return anchor; }
    try {
      const next = await storyBlockAnchor(context, anchor.blockId);
      if (next.blockSha256 !== anchor.blockSha256 || next.scriptRevision !== anchor.scriptRevision || next.quote !== anchor.quote || next.blockContentRevision !== anchor.blockContentRevision) rebound++;
      return next;
    } catch {
      missing.add(anchor.blockId);
      return anchor;
    }
  };
  const facts = [];
  for (const fact of state.facts) {
    const evidence = [];
    for (const a of fact.evidence) evidence.push(await rebindOne(a));
    facts.push({ ...fact, evidence });
  }
  const knowledge = [];
  for (const item of state.knowledge) {
    const acquiredAt = await rebindOne(item.acquiredAt);
    const uses = [];
    for (const a of item.uses) uses.push(await rebindOne(a));
    knowledge.push({ ...item, acquiredAt, uses });
  }
  const obligations = [];
  for (const item of state.obligations) {
    const setup = [];
    for (const a of item.setup) setup.push(await rebindOne(a));
    const payoff = [];
    for (const a of item.payoff) payoff.push(await rebindOne(a));
    obligations.push({ ...item, setup, payoff });
  }
  const next = storyStateSchema.parse({ ...state, facts, knowledge, obligations });
  return { state: next, rebound, missingBlockIds: [...missing] };
}

export function storyStateStaleConfirmNotice(result: Pick<StoryStateRebindResult, "rebound" | "missingBlockIds">): string {
  if (result.missingBlockIds.length) {
    return `已按当前稿重绑可找到的原文依据（${result.rebound} 处）；另有 ${result.missingBlockIds.length} 处原文块已不在当前稿，请逐项改选后再保存。`;
  }
  if (result.rebound) return `已按当前稿重绑原文依据（${result.rebound} 处），请核对后保存。`;
  return "当前稿原文依据已与草稿一致，请继续核对后保存。";
}

export class StoryStateClient {
  constructor(readonly scope:StoryStateScope,private readonly deps:{http?:Pick<Http,'request'>;slots?:BrowserOperationSlots;session?:()=>Promise<Session|null>;scope?:()=>SessionScope;id?:()=>string}={}){}
  private http(){return this.deps.http??api;}
  private slots(){return this.deps.slots??browserOperationSlots;}
  private async binding(){
    const before=(this.deps.scope??getSessionScope)();
    const session=await(this.deps.session??currentSession)();
    const active=(this.deps.scope??getSessionScope)();
    if(!session||active.phase!=='active'||active.identity!==`${session.workspace.id}:${session.user.id}`||before.generation!==active.generation)throw new Error('当前账号或工作室已变化，请重新打开故事状态。');
    const assert=()=>{const now=(this.deps.scope??getSessionScope)();if(now.generation!==active.generation||now.phase!=='active'||now.identity!==active.identity)throw new Error('登录范围已经变化，原操作保留待核对。');};
    return {session,assert,key:`orafo:story-state-command:v1:${session.workspace.id}:${session.user.id}:${this.scope.projectId}:${this.scope.branchId}:${this.scope.entityId}`};
  }
  async read(){
    const b=await this.binding();b.assert();
    const snapshot=await this.http().request<Snapshot>('GET',`/projects/${this.scope.projectId}?branchId=${this.scope.branchId}`,undefined,undefined,{assertCurrent:b.assert});
    if(snapshot.project.id!==this.scope.projectId||snapshot.project.branchId!==this.scope.branchId)throw new Error('工程分支已变化。');
    const script=snapshot.scripts?.find(s=>s.entityId===this.scope.entityId);
    if(!script)throw new Error('当前文稿还没有结构化正文。请先沿原结构化剧本入口保存，故事状态不会为普通文字虚构正文块。');
    const parsed=parseStoryStateContext(await this.http().request('GET',`/projects/${this.scope.projectId}/scripts/${script.id}/story-state?branchId=${this.scope.branchId}`,undefined,undefined,{assertCurrent:b.assert}),this.scope);
    if(parsed.scriptId!==script.id)throw new Error('故事状态回执不是所查询的原剧本文档。');
    return parsed;
  }
  async pending(){const b=await this.binding();const slot=await this.slots().read(b.key,b.assert);return slot.raw?pendingSchema.parse(JSON.parse(slot.raw)):null;}
  private async receipt(value:unknown,p:Pending){
    const v=value as {commandId?:string;revisions?:Record<string,number>;changes?:{resourceType?:string;resourceId?:string;after?:{id?:string;entity_id?:string;branch_id?:string;revision?:number;document?:{storyState?:unknown}}}[]};
    const change=v.changes?.find(c=>c.resourceType==='scriptDocument'&&c.resourceId===p.scriptId)?.after;
    if(v.commandId!==p.commandId||v.revisions?.[p.scriptId]!==p.expectedRevision+1||change?.id!==p.scriptId||change.entity_id!==p.entityId||change.branch_id!==p.branchId||change.revision!==p.expectedRevision+1||await storyStateHash(change.document?.storyState)!==p.stateDigest)throw new Error('原操作回执的身份、修订或故事状态无法核对，原编号继续保留。');
  }
  async save(context:StoryStateContext,state:StoryState){
    const b=await this.binding(),slots=this.slots();
    parseStoryStateContext(context,this.scope);storyStateSchema.parse(state);
    const previous=await slots.read(b.key,b.assert);
    if(previous.raw)throw new Error('原保存尚未核对，请先查询原操作。');
    const id=(this.deps.id??(()=>crypto.randomUUID()))();
    const p:Pending={version:1,workspaceId:b.session.workspace.id,actorId:b.session.user.id,projectId:this.scope.projectId,branchId:this.scope.branchId,entityId:this.scope.entityId,scriptId:context.scriptId,commandId:id,expectedRevision:context.revision,stateDigest:await storyStateHash(state)};
    const raw=JSON.stringify(p);
    if(!await slots.compareAndSet(b.key,previous,raw,b.assert))throw new Error('另一标签页正在保存，请查询原操作。');
    try {
      const result=await this.http().request('POST',`/projects/${this.scope.projectId}/commands`,{schemaVersion:1,commandId:id,correlationId:id,type:'script.story-state.save',workspaceId:b.session.workspace.id,projectId:this.scope.projectId,branchId:this.scope.branchId,actor:{kind:'user',id:b.session.user.id},scope:{entityIds:[this.scope.entityId]},expectedRevisions:{[context.scriptId]:context.revision},payload:{id:context.scriptId,state}},undefined,{assertCurrent:b.assert});
      await this.receipt(result,p);b.assert();
      if(!await slots.compareAndSet(b.key,{initialized:true,raw},null,b.assert))throw new Error('原保存已完成，恢复标识暂未解除；请查询原操作。');
    }catch(e){
      if(e instanceof OrafoApiError&&['revision_conflict','revision_required','story_state_invalid','story_anchor_stale','no_change','forbidden','invalid_argument','not_found','scope_mismatch'].includes(e.code))await slots.compareAndSet(b.key,{initialized:true,raw},null,b.assert);
      throw e;
    }
  }
  async recover(){
    const b=await this.binding(),slots=this.slots(),slot=await slots.read(b.key,b.assert);
    if(!slot.raw)return false;
    const p=pendingSchema.parse(JSON.parse(slot.raw));
    if(p.workspaceId!==b.session.workspace.id||p.actorId!==b.session.user.id||p.projectId!==this.scope.projectId||p.branchId!==this.scope.branchId||p.entityId!==this.scope.entityId)throw new Error('原操作属于另一范围，记录保持隔离。');
    const result=await this.http().request('GET',`/projects/${p.projectId}/scripts/commands/${p.commandId}?branchId=${p.branchId}`,undefined,undefined,{assertCurrent:b.assert});
    await this.receipt(result,p);b.assert();
    if(!await slots.compareAndSet(b.key,slot,null,b.assert))throw new Error('恢复标识已变化，原记录保留。');
    return true;
  }
}

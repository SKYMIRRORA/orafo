import { z } from 'zod';
import { composeSkillPrompt, type Project, type Skill } from '../studio';
import { api } from './http';
import { shownError } from './shown-error';
import { getSessionScope, sessionScopeMatches } from './session-scope';
import type { NewProjectInput } from './store';
import type { Session } from './types';
import { cacheScopeKey, cacheScopeNamespace, parseCacheScope, type CacheScope } from './cache/scope';
import { withBrowserSlotLock, BrowserSlotLockUnavailable } from './browser-slot-lock';
import { browserOperationSlots, BrowserOperationSlotUnavailable, type BrowserOperationSlots, type BrowserOperationSlotSnapshot } from './browser-operation-slots';

// Match the existing input-draft scalar check; JSON must not silently replace
// an isolated UTF-16 surrogate before the immutable request is established.
function validOriginalText(value: string): boolean {
  return typeof value === 'string' && !value.includes('\u0000') && !Array.from(value).some(character => { const point = character.codePointAt(0)!; return point >= 0xd800 && point <= 0xdfff; });
}
const originalText = z.string().refine(validOriginalText, '输入含无法原样保存的字符');
function validateOriginalInput(idea: string, input: Pick<NewProjectInput, 'title' | 'prompt'>) {
  if (![idea, input.title, input.prompt].every(validOriginalText)) throw new Error('输入含无法原样保存的字符，原输入已保留；没有创建工程。');
  if (Array.from(idea).length > 600) throw new Error('创作要求超过 600 字，原输入已保留；没有创建工程。');
}
const requestSchema = z.object({ name: z.string().min(1).refine(validOriginalText), kind: z.enum(['narrative', 'visual', 'audio']), description: z.string().max(4000).refine(validOriginalText) }).strict();
const preparationSchema = z.object({ style: z.string(), ratio: z.string(), remake: z.boolean() }).strict();
const journalSchema = z.object({ version: z.literal(2), namespace: z.string(), cacheKey: z.string(), operationId: z.string().uuid(), actorId: z.string(), workspaceId: z.string(), skillId: z.string(), idea: originalText.refine(value => Array.from(value).length <= 600), request: requestSchema, preparation: preparationSchema }).strict();
type Journal = z.infer<typeof journalSchema>;
const receiptSchema = z.object({ schemaVersion: z.literal(1), type: z.literal('project.create'), operationId: z.string(), actorId: z.string(), workspaceId: z.string(), projectId: z.string().uuid(), request: requestSchema, project: z.object({ id: z.string().uuid(), branchId: z.string().uuid() }).passthrough() }).passthrough();
const key = (namespace: string) => `orafo:skill-manual-project:v2:${namespace}`;
const legacyKey = (session: Session) => `orafo:skill-manual-project:v1:${session.workspace.id}:${session.user.id}`;
export const MANUAL_SKILL_NOTICE='orafo:manual-skill-changed:v1';
const pending = () => new Error('原创建尚未核对，请保留要求并再次查询原操作；不会重新创建或启动模型。');
const scopeError = () => new Error('当前存档服务尚未核对，原记录保持隔离；核对完成前不会恢复原文或发送创建。');
function namespace(session: Session, verified: CacheScope | null): { namespace: string; cacheKey: string } {
  if (!verified) throw scopeError();
  try { const checked = parseCacheScope(verified, { workspaceId: session.workspace.id, userId: session.user.id }); return { namespace: cacheScopeNamespace(checked), cacheKey: cacheScopeKey(checked) }; }
  catch { throw scopeError(); }
}

function legacy(session:Session,verified:CacheScope|null,storage:Storage) {
  const currentNamespace = namespace(session, verified);
  if (storage.getItem(legacyKey(session)) !== null) throw new Error('旧 Skill 创建缺少存档服务身份，原记录已保留待人工核对；不会恢复原文、迁移标识或发送新创建。');
  return storage.getItem(key(currentNamespace.namespace));
}
function parse(raw:string|null,session:Session,verified:CacheScope|null):Journal|null {
  const currentNamespace=namespace(session,verified);
  if (raw === null) return null;
  try {
    const value = journalSchema.parse(JSON.parse(raw));
    if (value.actorId !== session.user.id || value.workspaceId !== session.workspace.id) throw pending();
    if (value.namespace !== currentNamespace.namespace) throw new Error('原 Skill 创建属于另一存档服务，已隔离保留；请回原服务核对，不会重建。');
    if (value.cacheKey !== currentNamespace.cacheKey) throw new Error('原 Skill 创建的权限代次已变化，原文和标识已保留待人工核对；不会自动恢复或重新创建。');
    return value;
  } catch (error) { if (error instanceof Error && /另一存档服务|权限代次/.test(error.message)) throw error; throw new Error('原 Skill 创建记录无法核验，已保留，没有新建工程。'); }
}
function projectSlot(storage:Storage,slot:string,raw:string|null) { try{storage.setItem(slot+':idb-projection:v1',JSON.stringify({version:1,raw}));}catch{/* IDB is authoritative even when projection fails */}if(typeof window!=='undefined')window.dispatchEvent(new Event(MANUAL_SKILL_NOTICE)); }
async function read(session:Session,verified:CacheScope|null,storage:Storage,slots:BrowserOperationSlots,current:()=>void):Promise<{snapshot:BrowserOperationSlotSnapshot;raw:string|null;value:Journal|null}> {
  const checked=namespace(session,verified);current();
  // An observed unknown-realm v1 record always blocks, including after a newer
  // protocol has initialized this realm's own slot. Never silently migrate it.
  if(storage.getItem(legacyKey(session))!==null)legacy(session,verified,storage);
  const snapshot=await slots.read(key(checked.namespace),current);current();
  const raw=snapshot.initialized?snapshot.raw:legacy(session,verified,storage);
  return{snapshot,raw,value:parse(raw,session,verified)};
}
function fallback(session:Session,verified:CacheScope|null,storage:Storage) {
  const checked=namespace(session,verified);if(storage.getItem(legacyKey(session))!==null)legacy(session,verified,storage);
  const projection=storage.getItem(key(checked.namespace)+':idb-projection:v1'),old=legacy(session,verified,storage);
  const raw=projection===null?old:z.object({version:z.literal(1),raw:z.string().nullable()}).strict().parse(JSON.parse(projection)).raw;
  if(projection!==null&&old!==null&&old!==raw)throw new Error('旧 Skill 创建记录与当前本机投影不一致，两个原标识均已保留待核对；不会创建或清除。');
  const value=parse(raw,session,verified);if(!value)throw new BrowserOperationSlotUnavailable();return value;
}
export type ManualSkillCreationState = { state: 'ready' | 'pending' | 'blocked'; namespace?: string; cacheKey?: string; idea?: string; message?: string };
export async function manualSkillCreationState(session: Session, skillId: string, verified: CacheScope | null, providedStorage?:Storage,slots:BrowserOperationSlots=browserOperationSlots): Promise<ManualSkillCreationState> {
  try {
    const checked = namespace(session, verified),generation=getSessionScope().generation,storage=providedStorage??localStorage;
    const current=()=>{if(!sessionScopeMatches(session)||getSessionScope().generation!==generation)throw scopeError();};
    let value:Journal|null;
    try{value=(await read(session,verified,storage,slots,current)).value;}catch(cause){current();if(!(cause instanceof BrowserOperationSlotUnavailable))throw cause;value=fallback(session,verified,storage);}
    if (value && value.skillId !== skillId) return { state: 'blocked', ...checked, message: '另一项 Skill 的原创建仍待核对，记录已保留；请回原 Skill 查询，不会创建新工程。' };
    return { state: value ? 'pending' : 'ready', ...checked, ...(value ? { idea: value.idea } : {}) };
  } catch (error) { return { state: 'blocked', message: shownError(error, '原创建记录暂时无法读取，已保留，没有新建工程。') }; }
}
export async function pendingManualSkillIdea(session: Session, skillId: string, verified: CacheScope | null): Promise<string | undefined> {
  return (await manualSkillCreationState(session, skillId, verified)).idea;
}
export function manualSkillInput(skill: Skill, idea: string): NewProjectInput {
  const input = { title: Array.from(idea.trim() || skill.name).slice(0, 18).join(''), prompt: composeSkillPrompt(skill, idea), kind: skill.kind, style: skill.style, ratio: skill.ratio, remake: !!skill.remake };
  validateOriginalInput(idea, input);
  return input;
}

// A pending journal always queries its original operation. Neither a missing
// receipt nor a refresh authorizes another POST or a continuation of planning.
export async function createManualSkillProject(session: Session, skillId: string, idea: string, input: NewProjectInput, deps: {
  create: (operationId: string) => Promise<Project>;
  load: (projectId: string) => Promise<Project>;
  isCurrent: () => boolean;
  cacheScope: CacheScope | null;
  getCacheScope: () => CacheScope | null;
  storage?: Storage;
  slots?: BrowserOperationSlots;
  http?: Pick<typeof api, 'request'>;
  onRetained?: (message:string) => void;
}): Promise<Project> {
  validateOriginalInput(idea, input);
  const storage = deps.storage ?? localStorage, http = deps.http ?? api,slots=deps.slots??browserOperationSlots;
  const scope = getSessionScope();
  const originalNamespace = namespace(session, deps.cacheScope);
  const current = () => { if (!sessionScopeMatches(session) || getSessionScope().generation !== scope.generation || !deps.isCurrent()) throw new Error('账户或页面已变化，原创建记录已保留。'); if (namespace(session, deps.getCacheScope()).cacheKey !== originalNamespace.cacheKey) throw new Error('当前存档服务已变化，原创建记录保持隔离，没有继续读取、准备或清除。'); };
  current();
  const request: Journal['request'] = { name: input.title.trim(), kind: input.kind === 'image' ? 'visual' : input.kind === 'audio' ? 'audio' : 'narrative', description: input.prompt.trim() };
  requestSchema.parse(request);
  const preparation = { style: input.style, ratio: input.ratio, remake: !!input.remake };
  const originalKey=key(originalNamespace.namespace);
  const checkPrevious=(previous:Journal|null)=>{
    if(previous&&(previous.skillId!==skillId||previous.idea!==idea||JSON.stringify(previous.request)!==JSON.stringify(request)||JSON.stringify(previous.preparation)!==JSON.stringify(preparation)))throw new Error('原创建绑定另一份 Skill 或要求，请先核对原操作；未创建新工程。');
    return previous;
  };
  let prepared:{previous:Journal|null;journal:Journal};
  try{
    prepared=await withBrowserSlotLock(originalKey,current,async()=>{
      const found=await read(session,deps.cacheScope,storage,slots,current),previous=checkPrevious(found.value);
      const journal:Journal=previous??{version:2,...originalNamespace,operationId:crypto.randomUUID(),actorId:session.user.id,workspaceId:session.workspace.id,skillId,idea,request,preparation};
      if(!previous||!found.snapshot.initialized){const raw=previous?found.raw:JSON.stringify(journal);if(!await slots.compareAndSet(originalKey,found.snapshot,raw,current))throw pending();projectSlot(storage,originalKey,raw);}
      current();
      return{previous,journal};
    });
  }catch(cause){
    current();if(!(cause instanceof BrowserSlotLockUnavailable)&&!(cause instanceof BrowserOperationSlotUnavailable))throw cause;
    // No gate can authorize a new writer. A pre-existing exact request may
    // still be queried without changing its original local pointer.
    let prior:Journal|null;try{prior=(await read(session,deps.cacheScope,storage,slots,current)).value;}catch(error){current();if(!(error instanceof BrowserOperationSlotUnavailable))throw error;prior=fallback(session,deps.cacheScope,storage);}
    const previous=checkPrevious(prior);if(!previous)throw cause;prepared={previous,journal:previous};
  }
  const{previous,journal}=prepared;
  const original = async () => {
    current();
    const receipt = receiptSchema.parse(await http.request('GET', `/project-creation-requests/${journal.operationId}`));
    current();
    if (receipt.operationId !== journal.operationId || receipt.actorId !== session.user.id || receipt.workspaceId !== session.workspace.id || receipt.projectId !== receipt.project.id || JSON.stringify(receipt.request) !== JSON.stringify(request)) throw new Error('原创建回执与 Skill 或账户不符，记录已保留。');
    return receipt;
  };
  let project: Project;
  try {
    if (previous) {
      const receipt = await original();
      project = await deps.load(receipt.projectId);
      current();
      if (project.id !== receipt.projectId) throw pending();
    } else {
      current();
      project = await deps.create(journal.operationId);
      current();
      const receipt = await original();
      if (project.id !== receipt.projectId) throw pending();
    }
  } catch (error) { current(); if (error instanceof Error && /不符/.test(error.message)) throw error; throw pending(); }
  current();
  try{
    await withBrowserSlotLock(originalKey,current,async()=>{
      const found=await read(session,deps.cacheScope,storage,slots,current);
      if(found.raw!==JSON.stringify(journal))throw pending();
      if(!await slots.compareAndSet(originalKey,found.snapshot,null,current))throw pending();projectSlot(storage,originalKey,null);
    });
  }catch(cause){
    current();if(!(cause instanceof BrowserSlotLockUnavailable)&&!(cause instanceof BrowserOperationSlotUnavailable))throw cause;
    deps.onRetained?.('原工程已查询确认，本浏览器暂不能安全清除本机创建标识；原编号继续保留，没有重新创建。');
  }
  current();
  return project;
}

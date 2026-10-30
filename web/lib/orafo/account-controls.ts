import { api, OrafoApiError, type Http } from "./http";
import { cacheScopeKey, cacheScopeNamespace, type CacheScope } from "./cache/scope";
import { getSessionScope, onSessionScope } from "./session-scope";
import { browserOperationSlots, type BrowserOperationSlots } from "./browser-operation-slots";
import { requireBrowserSlotLock } from "./browser-slot-lock";

export type Appearance = "dark" | "light";
export type GenerationPermission = "manual" | "automatic";
export type AccountPanel = "order" | "redeem" | "watermark" | "plugin";
export type RedemptionNote = { code: string; savedAt: string };
export type ComposerModelPreferences = { image?: string; video?: string; audio?: string };
export type AccountControls = {
  composerModels?: ComposerModelPreferences;
  starredSkillIds: string[];
  appearance: Appearance;
  watermark: { show: boolean; text: string };
  pluginIds: string[];
  pluginsAllDisabled: boolean;
  budget: { enabled: boolean; threshold: number };
  generation: GenerationPermission;
  redemptionNotes: RedemptionNote[];
};

export const BUILTIN_PLUGINS = [
  { id: "service-text", name: "文字生成服务", note: "查看文字模型是否已由本机服务配置。" },
  { id: "service-image", name: "图像生成服务", note: "查看图像模型是否已由本机服务配置。" },
  { id: "service-video", name: "视频生成服务", note: "查看视频模型是否已由本机服务配置。" },
  { id: "service-audio", name: "语音生成服务", note: "查看语音模型是否已由本机服务配置。" },
  { id: "video-smoothing", name: "视频补帧引擎", note: "专用补帧引擎就绪后，才能在工具里处理原件。" },
  { id: "video-upscaler", name: "视频超分引擎", note: "专用超分引擎就绪后，才能在工具里处理原件。" },
] as const;

export const creditSpendOrder = [
  { id: "expiry", title: "最先到期", detail: "冻结时先用到期时间更早的积分，不按会员或充值分开排队。" },
  { id: "daily", title: "今日积分", detail: "到期时间相同时，先用今日额度。" },
  { id: "trial", title: "体验积分", detail: "然后用体验额度。" },
  { id: "subscription", title: "会员订阅积分", detail: "然后用当前会员周期里的订阅积分。" },
  { id: "topup", title: "充值积分", detail: "最后才用加油包或充值积分。" },
] as const;

export const LEGACY_ACCOUNT_CONTROLS_KEY = "orafo:account-controls:v1";
const PLUGIN_IDS = new Set<string>(BUILTIN_PLUGINS.map(item => item.id));
export const DEFAULT_ACCOUNT_CONTROLS: AccountControls = {
  starredSkillIds: [],
  appearance: "dark",
  watermark: { show: true, text: "AI生成" },
  pluginIds: [],
  pluginsAllDisabled: false,
  budget: { enabled: false, threshold: 1000 },
  generation: "manual",
  redemptionNotes: [],
};

function watermarkText(value: unknown) {
  if (typeof value !== "string") return "AI生成";
  const text = value.trim();
  if (!text || Array.from(text).length > 8 || /[\u0000-\u001f]/.test(text)) return "AI生成";
  return text;
}

function threshold(value: unknown) {
  return typeof value === "number" && Number.isInteger(value) && value >= 1 && value <= 10_000_000 ? value : 1000;
}

function pluginIds(value: unknown) {
  if (!Array.isArray(value)) return [];
  const ids: string[] = [];
  for (const item of value) if (typeof item === "string" && PLUGIN_IDS.has(item) && !ids.includes(item)) ids.push(item);
  return ids.sort();
}

function notes(value: unknown): RedemptionNote[] {
  if (!Array.isArray(value)) return [];
  const saved: RedemptionNote[] = [];
  for (const item of value) {
    if (!item || typeof item !== "object") continue;
    const code = (item as { code?: unknown }).code;
    const savedAt = (item as { savedAt?: unknown }).savedAt;
    if (typeof code === "string" && normalizeRedeemCode(code) === code && typeof savedAt === "string" && savedAt.length <= 40) saved.push({ code, savedAt });
    if (saved.length === 8) break;
  }
  return saved;
}

export function normalizeRedeemCode(value: string) {
  const code = value.trim().toUpperCase();
  return /^[A-Z0-9-]{4,32}$/.test(code) ? code : null;
}

export function normalizeComposerModelPreferences(value: unknown): ComposerModelPreferences | undefined {
 if (!value || typeof value !== 'object' || Array.isArray(value)) return undefined;
 const out:ComposerModelPreferences={};
 for (const kind of ['image','video','audio'] as const) { const id=(value as Record<string,unknown>)[kind]; if(typeof id==='string'&&id.length>0&&id.length<=80&&!/\s/.test(id))out[kind]=id; }
 return Object.keys(out).length ? out : undefined;
}

export function normalizeStarredSkillIds(value: unknown): string[] {
  if (!Array.isArray(value)) return [];
  const ids: string[] = [];
  for (const item of value) {
    if (typeof item !== "string") continue;
    if (!item || item.length > 80 || item.trim() !== item || /\s/.test(item) || ids.includes(item)) continue;
    ids.push(item);
    if (ids.length >= 64) break;
  }
  return ids;
}
function sanitized(value: unknown): AccountControls {
  if (!value || typeof value !== "object" || Array.isArray(value)) return DEFAULT_ACCOUNT_CONTROLS;
  const raw = value as Record<string, unknown>;
  const watermark = raw.watermark && typeof raw.watermark === "object" ? raw.watermark as Record<string, unknown> : {};
  const budget = raw.budget && typeof raw.budget === "object" ? raw.budget as Record<string, unknown> : {};
  return {
    ...(normalizeComposerModelPreferences(raw.composerModels) ? { composerModels:normalizeComposerModelPreferences(raw.composerModels) } : {}),
    starredSkillIds: normalizeStarredSkillIds(raw.starredSkillIds),
    appearance: raw.appearance === "light" ? "light" : "dark",
    watermark: { show: watermark.show !== false, text: watermarkText(watermark.text) },
    pluginIds: raw.pluginsAllDisabled === true ? [] : pluginIds(raw.pluginIds),
    pluginsAllDisabled: raw.pluginsAllDisabled === true,
    budget: { enabled: budget.enabled === true, threshold: threshold(budget.threshold) },
    generation: raw.generation === "automatic" ? "automatic" : "manual",
    redemptionNotes: notes(raw.redemptionNotes),
  };
}

export function parseAccountControls(raw: string | null): AccountControls {
  if (!raw || raw.length > 8192) return DEFAULT_ACCOUNT_CONTROLS;
  try {
    const value = JSON.parse(raw) as { version?: unknown };
    return value?.version === 1 ? sanitized(value) : DEFAULT_ACCOUNT_CONTROLS;
  } catch { return DEFAULT_ACCOUNT_CONTROLS; }
}

export function budgetNotice(spent: number | null, limit: number, enabled: boolean, project?: { title: string; spent: number | null }) {
  const projectNote = (() => {
    if (!project) return "";
    if (project.spent === null || !Number.isFinite(project.spent) || project.spent < 0) return " 本项目已结算还没读到。";
    return ` 本项目「${project.title}」能对上运行记录的已结算是 ${Math.floor(project.spent).toLocaleString("zh-CN")} 点。没有挂到运行记录上的结算仍只算在工作室。`;
  })();
  if (!enabled) return "生成已按价目冻结积分。可以打开本周期已结算积分提醒。";
  if (spent === null || !Number.isFinite(spent) || spent < 0) return `预算提醒已打开。正在读取本周期已结算积分。本次生成仍要单独确认报价。${projectNote}`;
  const amount = Math.floor(spent).toLocaleString("zh-CN");
  const thresholdText = limit.toLocaleString("zh-CN");
  if (spent >= limit) {
    const studioScope = project ? "" : "这是工作室账本，不是按项目另计。";
    return `本周期已结算 ${amount} 点，已经达到提醒阈值 ${thresholdText} 点。本次生成仍要单独确认报价。${studioScope}${projectNote}`;
  }
  return `本周期已结算 ${amount} 点，尚未达到提醒阈值 ${thresholdText} 点。本次生成仍要单独确认报价。${projectNote}`;
}

export type ServerPreferences = { composerModels?:ComposerModelPreferences; starredSkillIds?: string[]; appearance: Appearance; watermarkShow: boolean; watermarkText: string; pluginIds: string[]; pluginsAllDisabled: boolean; budgetEnabled: boolean; budgetThreshold: number; generation: GenerationPermission };
export type PreferencesReceipt = ServerPreferences & { revision: number };
export type PreferencePending = { version: 1; expectedRevision: number; preferences: ServerPreferences };
export type ControlsState = { value: AccountControls; revision: number | null; phase: 'unavailable' | 'loading' | 'ready' | 'draft' | 'saving' | 'unknown' | 'conflict' | 'error'; message: string; pending: PreferencePending | null; dirty: boolean; hasConflict:boolean };
export const EMPTY_CONTROLS_STATE: ControlsState = { value: DEFAULT_ACCOUNT_CONTROLS, revision: null, phase: 'unavailable', message: '正在核对当前账号和本机偏好范围。', pending: null, dirty: false,hasConflict:false };
const same = (a: unknown,b: unknown) => JSON.stringify(a) === JSON.stringify(b);
export function toServerPreferences(value: AccountControls): ServerPreferences {
 const next=sanitized(value); return { ...(next.composerModels ? {composerModels:next.composerModels}:{}), starredSkillIds: next.starredSkillIds, appearance:next.appearance,watermarkShow:next.watermark.show,watermarkText:next.watermark.text,pluginIds:next.pluginIds,pluginsAllDisabled:next.pluginsAllDisabled,budgetEnabled:next.budget.enabled,budgetThreshold:next.budget.threshold,generation:next.generation };
}
export function parsePreferencesReceipt(value: unknown): PreferencesReceipt {
 if(!value||typeof value!=='object'||Array.isArray(value))throw new Error('偏好回执无法核对。');
 const row=value as Record<string,unknown>;
 if(!Number.isSafeInteger(row.revision)||Number(row.revision)<0||!['dark','light'].includes(String(row.appearance))||typeof row.watermarkShow!=='boolean'||typeof row.watermarkText!=='string'||typeof row.pluginsAllDisabled!=='boolean'||!Array.isArray(row.pluginIds)||typeof row.budgetEnabled!=='boolean'||!Number.isSafeInteger(row.budgetThreshold)||Number(row.budgetThreshold)<1||Number(row.budgetThreshold)>10000000||!['manual','automatic'].includes(String(row.generation)))throw new Error('偏好回执缺少原版本或有效字段，请重新核对。');
 const normalized=toServerPreferences({ ...(row.composerModels ? {composerModels:normalizeComposerModelPreferences(row.composerModels)}:{}), starredSkillIds: normalizeStarredSkillIds(row.starredSkillIds), appearance:row.appearance as Appearance,watermark:{show:row.watermarkShow,text:row.watermarkText},pluginIds:row.pluginIds as string[],pluginsAllDisabled:row.pluginsAllDisabled,budget:{enabled:row.budgetEnabled,threshold:Number(row.budgetThreshold)},generation:row.generation as GenerationPermission,redemptionNotes:[] });
 if(normalized.watermarkText!==row.watermarkText||!same(normalized.pluginIds,row.pluginIds)||(row.composerModels!==undefined&&!same(normalized.composerModels,row.composerModels))||(row.starredSkillIds!==undefined&&!same(normalized.starredSkillIds,normalizeStarredSkillIds(row.starredSkillIds))))throw new Error('偏好回执内容无法核对。');
 return {...normalized,revision:Number(row.revision)};
}
function controlsFrom(value: ServerPreferences): AccountControls { return { ...(value.composerModels?{composerModels:value.composerModels}:{}), starredSkillIds: normalizeStarredSkillIds(value.starredSkillIds), appearance:value.appearance,watermark:{show:value.watermarkShow,text:value.watermarkText},pluginIds:value.pluginIds,pluginsAllDisabled:value.pluginsAllDisabled,budget:{enabled:value.budgetEnabled,threshold:value.budgetThreshold},generation:value.generation,redemptionNotes:[] }; }
function preferencesOf(value: PreferencesReceipt): ServerPreferences { const {revision:_revision,...preferences}=value;return preferences; }
export function accountControlsNamespace(scope: CacheScope) { return 'orafo:account-controls:v2:'+cacheScopeNamespace(scope); }
function pendingValue(raw:string|null):PreferencePending|null {
 if(raw===null)return null;const value=JSON.parse(raw) as PreferencePending;
 if(value?.version!==1||!Number.isSafeInteger(value.expectedRevision)||value.expectedRevision<0)throw new Error('原偏好保存记录无法核对，原件仍保留。');
 parsePreferencesReceipt({...value.preferences,revision:value.expectedRevision});return value;
}
type StorageLike=Pick<Storage,'getItem'|'setItem'|'length'|'key'>;
type ControlsDeps={http?:Http;slots?:BrowserOperationSlots;storage?:StorageLike;locks?:LockManager;isCurrent?:()=>boolean;clientId?:string};
export class AccountControlsClient {
 readonly namespace:string;readonly pendingKey:string;readonly draftKey:string;
 private state:ControlsState={...EMPTY_CONTROLS_STATE};private listeners=new Set<()=>void>();private editVersion=0;private baseRevision=0;private requestEpoch=0;private readTask:Promise<PreferencesReceipt>|null=null;private readTaskEpoch=0;private busy=false;private loaded=false;private diskOK=true;
 constructor(readonly scope:CacheScope,readonly generation:number,private deps:ControlsDeps={}) {
  this.namespace=accountControlsNamespace(scope);this.pendingKey=this.namespace+':pending';this.draftKey=this.namespace+':draft:'+(deps.clientId??crypto.randomUUID());
  try {const disk=this.storage();let latest:{updatedAt:number;value:AccountControls;baseRevision:number}|null=null;for(let i=0;i<disk.length;i++){const key=disk.key(i);if(!key?.startsWith(this.namespace+':draft:'))continue;const raw=disk.getItem(key);if(!raw)continue;const row=JSON.parse(raw);if(row.version!==2||row.namespace!==this.namespace||!Number.isSafeInteger(row.baseRevision)||row.baseRevision<0||typeof row.updatedAt!=='number'||!same(sanitized(row.value),row.value))throw new Error();if(!latest||row.updatedAt>latest.updatedAt)latest=row;}
   if(latest){this.baseRevision=latest.baseRevision;this.state={...this.state,value:latest.value,dirty:true,phase:'draft',message:'已保留当前账号和工作室的本机草稿；尚未向服务器确认保存。'};}
  }catch{this.diskOK=false;this.state={...this.state,phase:'error',message:'本机偏好草稿暂时无法核对，原件未改。没有发送保存。'};}
 }
 private storage(){return this.deps.storage??globalThis.localStorage;}
 private http(){return this.deps.http??api;}
 private slots(){return this.deps.slots??browserOperationSlots;}
 current=()=>{const session=getSessionScope();if(session.phase!=='active'||session.generation!==this.generation||session.identity!==`${this.scope.workspaceId}:${this.scope.actorId}`||this.deps.isCurrent?.()===false)throw new OrafoApiError(401,{code:'auth_scope_changed',message:'账号、工作室或会话已改变，原操作没有继续。'});};
 live=()=>{try{this.current();return true;}catch{return false;}};
 snapshot=()=>this.live()?this.state:EMPTY_CONTROLS_STATE;
 subscribe=(listener:()=>void)=>{this.listeners.add(listener);return()=>{this.listeners.delete(listener);};};
 private update(next:Partial<ControlsState>){this.current();this.state={...this.state,...next};if(activeClient===this)applyAppearance(this.state.value.appearance);for(const listener of this.listeners)listener();emit();}
 private persistDraft(){try{this.storage().setItem(this.draftKey,JSON.stringify({version:2,namespace:this.namespace,updatedAt:Date.now(),baseRevision:this.baseRevision,value:this.state.value}));this.diskOK=true;return true;}catch{this.diskOK=false;return false;}}
 stage(value:AccountControls){this.current();if(!this.state.dirty)this.baseRevision=this.state.revision??0;this.editVersion++;this.requestEpoch++;this.update({value:sanitized(value),dirty:true,phase:this.state.pending?'unknown':'draft',message:this.state.pending?'原保存尚未确认；本机新稿另行保留，不会替换原请求。':'偏好草稿仅在本浏览器、当前账号和工作室保留。'});if(!this.persistDraft())this.update({phase:'error',message:'本机草稿未能持久保存，本次没有提交；当前文字仍保留。'});return this.diskOK;}
 private async clear(pending:PreferencePending,current:()=>void=this.current){const slot=await this.slots().read(this.pendingKey,current);current();if(slot.raw===null)return;if(!same(pendingValue(slot.raw),pending))throw new Error('原偏好请求已由其他窗口改变，请重新核对。');if(!await this.slots().compareAndSet(this.pendingKey,slot,null,current))throw new Error('原偏好请求仍待核对。');current();}
 async load(viewCurrent:()=>void=()=>{}){this.current();viewCurrent();if(this.readTask&&this.readTaskEpoch===this.requestEpoch){const value=await this.readTask;this.current();viewCurrent();return value;}const task=this.read(viewCurrent);this.readTask=task;this.readTaskEpoch=this.requestEpoch;try{return await task;}finally{if(this.readTask===task)this.readTask=null;}}
 private async read(viewCurrent:()=>void){const current=()=>{this.current();viewCurrent();};const epoch=++this.requestEpoch,version=this.editVersion;this.update({phase:this.state.pending?'unknown':this.state.dirty?'draft':'loading'});
  try {const slot=await this.slots().read(this.pendingKey,current);current();const pending=pendingValue(slot.raw);if(epoch===this.requestEpoch)this.update({pending});
   const receipt=parsePreferencesReceipt(await this.http().request('GET','/account/preferences',undefined,undefined,{assertCurrent:current}));current();if(epoch!==this.requestEpoch)return receipt;
   const resolved=pending&&receipt.revision>=pending.expectedRevision&&same(preferencesOf(receipt),pending.preferences);
   if(resolved)await this.clear(pending,current);current();
   this.loaded=true;let value=this.state.value,dirty=this.state.dirty;
   if(!dirty&&version===this.editVersion){value=controlsFrom(receipt);this.baseRevision=receipt.revision;}
   if((resolved&&same(toServerPreferences(value),pending.preferences)||!pending&&same(toServerPreferences(value),preferencesOf(receipt)))&&version===this.editVersion){dirty=false;this.baseRevision=receipt.revision;}
   this.update({value,revision:receipt.revision,pending:resolved?null:pending,dirty,hasConflict:dirty&&this.baseRevision<receipt.revision,phase:pending&&!resolved?'unknown':dirty?'draft':'ready',message:pending&&!resolved?'偏好结果尚未确认；只读取了服务器，没有重新提交。':resolved?dirty?'当前服务器设置与待核对内容一致，本机新稿仍保留。':'当前服务器设置与原稿一致。':dirty?'服务器已读取，本机未保存的新稿仍保留。':''});
   if(resolved&&dirty===false)this.persistDraft();return receipt;
  }catch(error){try{current();this.update({phase:this.state.pending?'unknown':'error',message:'偏好暂时无法核对；本机草稿与原保存记录仍保留。'});}catch{/* Retired read. */}throw error;}
 }
 async useServerBaseline(viewCurrent:()=>void){this.current();viewCurrent();const version=this.editVersion,fingerprint=JSON.stringify(toServerPreferences(this.state.value));this.requestEpoch++;const read=this.load(viewCurrent),readEpoch=this.requestEpoch,receipt=await read;this.current();viewCurrent();if(version!==this.editVersion||readEpoch!==this.requestEpoch||fingerprint!==JSON.stringify(toServerPreferences(this.state.value))){this.update({message:'读取期间出现新稿或更新的读取，没有切换编辑起点。'});throw new Error('读取期间出现新稿，没有切换编辑起点。');}if(this.state.pending)throw new Error('请先核对原保存，不能丢弃未知记录。');const disk=this.storage(),original=disk.getItem(this.draftKey);if(original)disk.setItem(this.namespace+':draft:retained:'+crypto.randomUUID(),original);this.editVersion++;this.requestEpoch++;this.baseRevision=receipt.revision;this.update({value:controlsFrom(receipt),revision:receipt.revision,dirty:false,hasConflict:false,phase:'ready',message:'服务器偏好已作为新编辑起点，原本机草稿副本仍保留。'});this.persistDraft();}
 async save(value:AccountControls,viewCurrent:()=>void=()=>{}){this.current();viewCurrent();this.stage(value);if(!this.diskOK)return false;if(this.busy){this.update({message:'正在核对上一笔保存，新草稿已另行保留。'});return false;}if(!this.loaded||this.state.revision===null){this.update({phase:'error',message:'请先读取当前服务器版本；本机草稿没有提交。'});return false;}return this.write(false,viewCurrent);}
 async retry(viewCurrent:()=>void=()=>{}){return this.write(true,viewCurrent);}
 private async write(retry:boolean,viewCurrent:()=>void){this.current();viewCurrent();if(this.busy)return false;const prepared:PreferencePending={version:1,expectedRevision:this.baseRevision,preferences:toServerPreferences(this.state.value)};this.busy=true;this.update({phase:'saving',message:'正在核对原偏好保存，请稍候。'});const assertCurrent=()=>{this.current();viewCurrent();};const version=this.editVersion;
  try {const locks=this.deps.locks??requireBrowserSlotLock();return await locks.request(this.pendingKey,{mode:'exclusive'},async()=>{assertCurrent();const slot=await this.slots().read(this.pendingKey,assertCurrent);assertCurrent();let pending=pendingValue(slot.raw);
   if(retry&&!pending)throw new Error('没有待核对的原保存请求。');
   if(!retry&&pending){this.update({pending,phase:'unknown',message:'已有原保存记录，请查询原内容；没有创建第二次请求。'});return false;}
   if(!pending){pending=prepared;if(!await this.slots().compareAndSet(this.pendingKey,slot,JSON.stringify(pending),assertCurrent))throw new Error('另一个窗口已冻结原保存，请先查询。');}
   assertCurrent();this.update({pending,phase:'saving',message:'正在保存原偏好，请稍候。'});
   let receipt:PreferencesReceipt;
   try {receipt=parsePreferencesReceipt(await this.http().request('PUT','/account/preferences',{expectedRevision:pending.expectedRevision,preferences:pending.preferences},undefined,{assertCurrent}));assertCurrent();}
   catch(error){assertCurrent();if(!retry&&error instanceof OrafoApiError&&[400,401,403,409].includes(error.status)&&error.code!=='auth_scope_changed'){await this.clear(pending,assertCurrent);this.update({pending:null,hasConflict:error.status===409,phase:error.status===409?'conflict':'error',message:error.status===409?'服务器版本已被更正；本机原稿仍保留，没有覆盖最新版本。':'服务器没有接受这次保存，本机草稿仍保留。'});}else this.update({phase:'unknown',message:'原保存回执尚未确认；请查询原内容，不会自动重新提交。'});return false;}
   if(receipt.revision<pending.expectedRevision||!same(preferencesOf(receipt),pending.preferences))throw new Error('偏好回执不属于原内容。');
   await this.clear(pending,assertCurrent);assertCurrent();const unchanged=version===this.editVersion&&same(toServerPreferences(this.state.value),pending.preferences);
   if(unchanged)this.baseRevision=receipt.revision;
   this.update({revision:receipt.revision,pending:null,dirty:!unchanged,hasConflict:!unchanged&&this.baseRevision<receipt.revision,phase:unchanged?'ready':'draft',message:unchanged?'偏好已保存。':'服务器当前设置与提交内容一致；之后修改的新稿仍在本机。'});if(unchanged)this.persistDraft();return true;
  });}catch(error){try{assertCurrent();this.update({phase:this.state.pending?'unknown':'error',message:error instanceof Error&&!(error instanceof OrafoApiError)?error.message:'原保存暂时无法继续；草稿仍保留。'});}catch{/* Retired writer. */}return false;}finally{this.busy=false;if(this.live()&&this.state.pending&&this.state.phase==='saving'){try{viewCurrent();}catch{this.update({phase:'unknown',message:'原保存窗口已关闭，原内容保留待查询。'});}}}
 }
}
let activeClient:AccountControlsClient|null=null;const listeners=new Set<()=>void>();
function emit(){for(const listener of [...listeners])listener();}
export function applyAppearance(mode:Appearance){if(typeof document==='undefined')return;document.documentElement.dataset.appearance=mode;document.documentElement.style.colorScheme=mode;}
export function applyStoredAppearance(){applyAppearance('dark');}
onSessionScope(()=>{if(activeClient&&!activeClient.live()){activeClient=null;applyAppearance('dark');emit();}});
export function activateAccountControls(scope:CacheScope|null){const session=getSessionScope();if(!scope){if(activeClient){activeClient=null;applyAppearance('dark');emit();}return null;}if(session.phase!=='active'||session.identity!==`${scope.workspaceId}:${scope.actorId}`)return null;
 if(activeClient&&cacheScopeKey(activeClient.scope)===cacheScopeKey(scope)&&activeClient.generation===session.generation)return activeClient;
 let client:AccountControlsClient;client=new AccountControlsClient(scope,session.generation,{isCurrent:()=>activeClient===client});activeClient=client;applyAppearance(client.snapshot().value.appearance);emit();return client;}
export function readAccountControls(){return activeClient?.snapshot().value??DEFAULT_ACCOUNT_CONTROLS;}
export function readAccountControlsState(){return activeClient?.snapshot()??EMPTY_CONTROLS_STATE;}
export function subscribeAccountControls(listener:()=>void){listeners.add(listener);return()=>{listeners.delete(listener);};}
export function saveAccountControls(value:AccountControls){try{return activeClient?.stage(value)??false;}catch{return false;}}
export function pullAccountPreferences(){if(!activeClient)return Promise.reject(new Error('当前偏好范围尚未核对。'));return activeClient.load();}
export function persistAccountControls(value:AccountControls){return activeClient?.save(value)??Promise.resolve(false);}
export function pluginEnabled(value:AccountControls,id:string){return !value.pluginsAllDisabled&&(value.pluginIds.length===0||value.pluginIds.includes(id));}
/** Empty pluginIds still means every built-in connection is available. Only an explicit opt-out is labeled. */
export function builtinDirectoryLabel(value: AccountControls, id: string): "未启用" | null {
  if (!PLUGIN_IDS.has(id) || pluginEnabled(value, id)) return null;
  return "未启用";
}

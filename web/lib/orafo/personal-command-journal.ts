import { z } from 'zod';
import { api, OrafoApiError, type Method } from './http';
import { cacheScopeKey, cacheScopeNamespace, parseCacheScope, type CacheScope } from './cache/scope';
import { getSessionScope } from './session-scope';
import { requireBrowserSlotLock, withBrowserSlotLock, BrowserSlotLockUnavailable as PersonalCommandGateUnavailable } from './browser-slot-lock';
import { browserOperationSlots, BrowserOperationSlotUnavailable, type BrowserOperationSlots } from './browser-operation-slots';

export type PersonalCommand = { method: Method; path: string; body: Record<string, unknown> };
const uuid = z.string().uuid(), revision = z.number().int().min(0).max(9007199254740990);
const scalar = z.string().refine(value => !value.includes('\0') && !Array.from(value).some(c => { const p = c.codePointAt(0)!; return p >= 0xd800 && p <= 0xdfff; }), '输入含无法原样保存的字符');
const text = (max: number, required = false) => scalar.refine(value => Array.from(value).length <= max && (!required || value.length > 0), '个人资料正文或长度无效');
const createSchema = z.object({ id: uuid, messageId: uuid, text: text(500, true), projectId: uuid.optional(), supersedesId: uuid.optional(), supersedesRevision: revision.min(1).optional() }).strict();
const profileSchema = z.object({ messageId: uuid, expectedRevision: revision, name: text(40, true), instructions: text(2000) }).strict();
const patchSchema = z.object({ messageId: uuid, expectedRevision: revision.min(1), text: text(500, true).optional(), status: z.enum(['active', 'inactive']).optional() }).strict();
const deleteSchema = z.object({ messageId: uuid, expectedRevision: revision.min(1) }).strict();
const entrySchema = z.object({ version: z.literal(1), namespace: z.string(), cacheKey: z.string(), workspaceId: uuid, actorId: uuid, messageId: uuid, kind: z.enum(['profile', 'memory.create', 'memory.patch', 'memory.delete']), targetId: uuid.optional(), requestDigest: z.string().regex(/^[0-9a-f]{64}$/) }).strict();
export type PersonalCommandEntry = z.infer<typeof entrySchema>;
const receiptSchema = z.object({ schemaVersion: z.literal(1), workspaceId: uuid, actorId: uuid, messageId: uuid, kind: entrySchema.shape.kind, targetId: uuid.optional(), requestDigest: entrySchema.shape.requestDigest, appliedAt: z.string().refine(value => Number.isFinite(Date.parse(value))) }).strict();
const profileResult = z.object({revision:revision.min(1),name:text(40,true),instructions:text(2000)});
const memoryResult = z.object({id:uuid,revision:revision.min(1),text:text(500),status:z.enum(['active','inactive','deleted'])});
export const personalCommandStorageKey = (scope: CacheScope) => `orafo:personal-command:v1:${cacheScopeNamespace(scope)}`;
export const PERSONAL_COMMAND_NOTICE = 'orafo:personal-command-changed:v1';
export const PERSONAL_COMMAND_RETAINED_MESSAGE = '原操作已查询确认完成，但当前浏览器无法安全协调恢复标识，原编号继续保留；不会发送新操作。';
export class PersonalCommandNotSentError extends Error {}
const pendingError = () => new Error('原个人资料操作尚未核对，请查询原操作；不会重新发送或换编号。');
const scopeError = () => new Error('当前账号或存档服务尚未核对，原操作保持隔离，没有发送或清除。');
const persistenceError = () => new Error('无法持久保存原操作标识，没有发送请求；请保留当前输入。');
const trimGoSpace = (value: string) => value.replace(/^[\u0009-\u000d\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+|[\u0009-\u000d\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+$/gu, '');

// Match the existing Go typed structs, including field order, omitempty and
// strings.TrimSpace before personalMutation. No body is persisted in a journal.
export function typedPersonalCommand(command: PersonalCommand) {
  let body: Record<string, unknown>, kind: PersonalCommandEntry['kind'], targetId: string | undefined;
  const input = { ...command.body };
  for (const key of ['text', 'name', 'instructions']) if (typeof input[key] === 'string') input[key] = trimGoSpace(input[key] as string);
  if (command.method === 'PATCH' && command.path === '/personal-agent/profile') {
    const p = profileSchema.parse(input); kind = 'profile'; body = { messageId: p.messageId, expectedRevision: p.expectedRevision, name: p.name, instructions: p.instructions };
  } else if (command.method === 'POST' && command.path === '/personal-agent/memories') {
    const p = createSchema.parse(input); if (p.supersedesRevision !== undefined && !p.supersedesId || p.supersedesId === p.id) throw new Error('更正来源无法核对，没有发送请求。');
    kind = 'memory.create'; targetId = p.id; body = { id: p.id, messageId: p.messageId, text: p.text, ...(p.projectId ? { projectId: p.projectId } : {}), ...(p.supersedesId ? { supersedesId: p.supersedesId } : {}), ...(p.supersedesRevision !== undefined ? { supersedesRevision: p.supersedesRevision } : {}) };
  } else {
    targetId = uuid.parse(/^\/personal-agent\/memories\/([a-f0-9-]+)$/.exec(command.path)?.[1]);
    if (command.method === 'PATCH') { const p = patchSchema.parse(input); if (p.text === undefined && p.status === undefined) throw new Error('缺少记忆修改内容。'); kind = 'memory.patch'; body = { messageId: p.messageId, expectedRevision: p.expectedRevision, ...(p.text !== undefined ? { text: p.text } : {}), ...(p.status !== undefined ? { status: p.status } : {}) }; }
    else if (command.method === 'DELETE') { const p = deleteSchema.parse(input); kind = 'memory.delete'; body = { messageId: p.messageId, expectedRevision: p.expectedRevision }; }
    else throw new Error('无法核对个人资料操作。');
  }
  // encoding/json defaults to HTML escaping and always escapes these separators.
  const canonical = JSON.stringify(body).replace(/[<>&\u2028\u2029]/gu, value => `\\u${value.charCodeAt(0).toString(16).padStart(4, '0')}`);
  return { command: { ...command, body }, canonical, kind, targetId, messageId: body.messageId as string };
}
export async function personalCommandDigest(command: PersonalCommand) {
  const typed = typedPersonalCommand(command);
  const bytes = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(typed.canonical));
  return { ...typed, requestDigest: Array.from(new Uint8Array(bytes), value => value.toString(16).padStart(2, '0')).join('') };
}

export class PersonalCommandJournal {
  constructor(private readonly deps: { getScope: () => CacheScope | null; storage?: Storage; slots?: BrowserOperationSlots; http?: Pick<typeof api, 'request'>; notify?: () => void }) {}
  private storage() { return this.deps.storage ?? localStorage; }
  private slots() { return this.deps.slots ?? browserOperationSlots; }
  private scope() {
    const scope = this.deps.getScope(), session = getSessionScope();
    if (!scope || session.phase !== 'active' || session.identity !== `${scope.workspaceId}:${scope.actorId}`) throw scopeError();
    return parseCacheScope(scope, { workspaceId: scope.workspaceId, userId: scope.actorId });
  }
  private binding() { const scope = this.scope(); return { scope, key: cacheScopeKey(scope), generation: getSessionScope().generation }; }
  private current(binding: ReturnType<PersonalCommandJournal['binding']>) { if (cacheScopeKey(this.scope()) !== binding.key || getSessionScope().generation !== binding.generation) throw scopeError(); }
  private locked<T>(binding: ReturnType<PersonalCommandJournal['binding']>, action: () => T | Promise<T>): Promise<T> {
    return withBrowserSlotLock(personalCommandStorageKey(binding.scope),()=>this.current(binding),action);
  }
  private notify() { if (this.deps.notify) this.deps.notify(); else if (typeof window !== 'undefined') window.dispatchEvent(new Event(PERSONAL_COMMAND_NOTICE)); }
  private parse(raw: string | null, scope: CacheScope): PersonalCommandEntry | null {
    if (raw === null) return null;
    let entry: PersonalCommandEntry;
    try { entry = entrySchema.parse(JSON.parse(raw)); } catch { throw pendingError(); }
    if (entry.namespace !== cacheScopeNamespace(scope) || entry.workspaceId !== scope.workspaceId || entry.actorId !== scope.actorId) throw pendingError();
    if (entry.cacheKey !== cacheScopeKey(scope)) throw new Error('原个人资料操作的权限代次已变化，记录保留待人工核对；没有恢复正文或发送。');
    return entry;
  }
  private legacy(scope: CacheScope) { try { return this.storage().getItem(personalCommandStorageKey(scope)); } catch { throw persistenceError(); } }
  private project(scope: CacheScope, raw: string | null) {
    // Never overwrite/delete an observed legacy unknown. Projection is optional;
    // IDB commit already owns the pointer even when localStorage is unavailable.
    try { this.storage().setItem(personalCommandStorageKey(scope)+':idb-projection:v1', JSON.stringify({version:1,raw})); } catch { /* optional projection */ }
    this.notify();
  }
  private fallback(scope: CacheScope) {
    let projection: string | null;
    try { projection = this.storage().getItem(personalCommandStorageKey(scope)+':idb-projection:v1'); } catch { throw persistenceError(); }
    if (projection !== null) {
      let p: {version:1;raw:string|null};
      try { p=z.object({version:z.literal(1),raw:z.string().nullable()}).strict().parse(JSON.parse(projection)); } catch { throw pendingError(); }
      const legacy=this.legacy(scope);
      if(legacy!==null&&legacy!==p.raw)throw new Error('旧个人操作记录与当前本机投影不一致，两个原标识均已保留待核对；不会发送或清除。');
      if (p.raw === null) throw new BrowserOperationSlotUnavailable();
      return this.parse(p.raw,scope);
    }
    const entry=this.parse(this.legacy(scope),scope); if (!entry) throw new BrowserOperationSlotUnavailable(); return entry;
  }
  async read(): Promise<PersonalCommandEntry | null> {
    const binding=this.binding();
    try {
      const snapshot=await this.slots().read(personalCommandStorageKey(binding.scope),()=>this.current(binding));
      this.current(binding);
      return this.parse(snapshot.initialized?snapshot.raw:this.legacy(binding.scope),binding.scope);
    } catch(cause) { this.current(binding); if(cause instanceof BrowserOperationSlotUnavailable) return this.fallback(binding.scope); throw cause; }
  }
  private async clear(entry: PersonalCommandEntry, binding: ReturnType<PersonalCommandJournal['binding']>) {
    return this.locked(binding, async () => {
      const key=personalCommandStorageKey(binding.scope),raw=JSON.stringify(entry),current=()=>this.current(binding);
      const snapshot=await this.slots().read(key,current);
      if (snapshot.initialized ? snapshot.raw!==raw : this.legacy(binding.scope)!==raw) throw pendingError();
      if(!await this.slots().compareAndSet(key,snapshot,null,current))throw pendingError();
      this.project(binding.scope,null);
    });
  }
  private async prepare(command: PersonalCommand) {
    const binding = this.binding();
    requireBrowserSlotLock(); // In insecure contexts crypto.subtle may also be absent.
    const typed = await personalCommandDigest(command); this.current(binding);
    return this.locked(binding, async () => {
      const key=personalCommandStorageKey(binding.scope),current=()=>this.current(binding);
      const snapshot=await this.slots().read(key,current);
      const legacy=snapshot.initialized?null:this.legacy(binding.scope);
      if(this.parse(snapshot.initialized?snapshot.raw:legacy,binding.scope)) {
        if(!snapshot.initialized){if(!await this.slots().compareAndSet(key,snapshot,legacy,current))throw pendingError();this.project(binding.scope,legacy);}
        throw pendingError();
      }
      const entry: PersonalCommandEntry = { version: 1, namespace: cacheScopeNamespace(binding.scope), cacheKey: binding.key, workspaceId: binding.scope.workspaceId, actorId: binding.scope.actorId, messageId: typed.messageId, kind: typed.kind, ...(typed.targetId ? { targetId: typed.targetId } : {}), requestDigest: typed.requestDigest };
      const raw=JSON.stringify(entry);
      if(!await this.slots().compareAndSet(key,snapshot,raw,current))throw pendingError();
      this.project(binding.scope,raw); this.current(binding);
      return {binding,typed,entry};
    });
  }
  async execute<T>(command: PersonalCommand): Promise<T> {
    let prepared: Awaited<ReturnType<PersonalCommandJournal['prepare']>>;
    try { prepared = await this.prepare(command); }
    catch(cause) { throw new PersonalCommandNotSentError(cause instanceof z.ZodError ? '输入正文、字符或范围无法核对，没有发送请求；原输入已保留。' : cause instanceof Error ? cause.message : '原操作标识未能保存，没有发送请求。'); }
    const {binding,typed,entry}=prepared;
    this.notify();
    try {
      this.current(binding);
      const out = await (this.deps.http ?? api).request<T>(typed.command.method, typed.command.path, typed.command.body, undefined, { keepalive: true });
      this.current(binding);
      if (entry.kind === 'profile') profileResult.parse(out);
      else if (memoryResult.parse(out).id !== entry.targetId) throw new Error('个人记忆回执未绑定原记录，原操作编号已保留。');
      await this.clear(entry, binding); return out;
    } catch (cause) {
      this.current(binding);
      if (cause instanceof OrafoApiError && cause.status >= 400 && cause.status < 500 && cause.status !== 408 && cause.code !== 'auth_scope_changed') await this.clear(entry, binding);
      throw cause;
    }
  }
  async recover() {
    const binding = this.binding(), entry = await this.read(); this.current(binding); if (!entry) throw pendingError();
    const receipt = receiptSchema.parse(await (this.deps.http ?? api).request('GET', `/personal-agent/commands/${entry.messageId}`));
    this.current(binding);
    if (receipt.workspaceId !== entry.workspaceId || receipt.actorId !== entry.actorId || receipt.messageId !== entry.messageId || receipt.kind !== entry.kind || receipt.targetId !== entry.targetId || receipt.requestDigest !== entry.requestDigest) throw new Error('原操作回执与保存的请求摘要不符，原编号已保留。');
    let localPendingRetained = false;
    try { await this.clear(entry, binding); }
    catch(cause) { this.current(binding); if (cause instanceof PersonalCommandGateUnavailable || cause instanceof BrowserOperationSlotUnavailable) localPendingRetained = true; else throw cause; }
    this.current(binding); return {...receipt,localPendingRetained};
  }
}

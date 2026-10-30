import { api, OrafoApiError, type Http } from './http';
import { shownError } from './shown-error';
import { getSessionScope, onSessionScope } from './session-scope';
import { cacheScopeKey, cacheScopeNamespace, parseCacheScope, type CacheScope } from './cache/scope';
import { downloadNodeTranscript, readNodeTranscript, serializeNodeTranscript, type NodeTranscriptFormat } from './node-conversation-export';
import { writeProtected } from './cache/protected-storage';
import { normalizeHistorySearch, historySearchURL, verifyHistorySearchEcho } from './history-search';
import type { RunRow } from './runtime';
import type { CreativeMode, ScriptTask } from './script-assistant';
import type { ChatTurn } from '@/lib/studio';
import { NodeConversationArchiveJournal, NODE_ARCHIVE_NOTICE, type NodeArchiveEntry } from './node-conversation-archive-journal';

const ROOT = '/runtime/node-conversations';
const UUID = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
const ORDER = /^(0|[1-9][0-9]*)$/;
const COMPLETED = ['succeeded', 'failed', 'cancelled'];
export type NodeConversation = { id: string; workspaceId: string; projectId: string; branchId: string; targetObjectId: string; targetTitle: string; targetKind: string; title: string; headOrder: string; archived?: boolean; metadataRevision?: string; sourceAvailable: boolean; readOnly: boolean; coverage: 'complete' | 'legacy_partial'; createdAt: string; updatedAt: string };
export type NodeNotice = { kind: 'score' | 'general_prerequisite' | 'episode_prerequisite'; text: string; issues: string[] };
export type NodeConversationTurn = { id: string; conversationId: string; historyOrder: string; kind: 'run' | 'client_notice' | 'legacy'; instruction: string; instructionSource?: 'submitted' | 'run_prompt'; creativeMode?: CreativeMode; section?: string; task?: ScriptTask; createdAt: string; runId?: string; run?: RunRow; notice?: NodeNotice; legacy?: { messages: ChatTurn[]; author: 'unknown'; sourceEntityId: string; sourceRevision: number; legacyTopicId: string } };
export type NodeConversationMessage = ChatTurn & { id: string; source?: 'model' | 'client_notice' | 'legacy'; status?: string; runId?: string };
export type NodeConversationBinding = { threadId: string; baseHead: string };
export type NodeConversationDetail = { conversation: NodeConversation; turns: NodeConversationTurn[]; olderCursor?: string | null; snapshotExpiresAt?: string };
type Pending = { threadId: string; runId: string; reads: number };
type PendingNotice = { threadId: string; id: string; reads: number };
export type NodeConversationSnapshot = { archiveSupported:boolean; archivedList: boolean; resultArchivedList: boolean; archivePending: NodeArchiveEntry | null; archiveBusy: boolean; archiveError: string | null; archiveNotice: string | null; listOnlyRead: boolean; listQuery: string; resultQuery: string; conversations: NodeConversation[]; detail: NodeConversationDetail | null; targetObjectId: string; loading: boolean; loadingList: boolean; loadingMore: boolean; loadingOlder: boolean; working: boolean; error: string | null; listError: string | null; olderError: string | null; nextCursor: string | null; olderCursor: string | null; listExpired: boolean; olderExpired: boolean; accessRevoked: boolean; pending: { threadId: string; runId: string }[] };
type StorageLike = Pick<Storage, 'getItem' | 'setItem'>;
const obj = (v: unknown): Record<string, unknown> => { if (!v || typeof v !== 'object' || Array.isArray(v)) throw new Error('对话记录暂时无法核对。'); return v as Record<string, unknown>; };
const uid = (v: unknown): string => { if (typeof v !== 'string' || !UUID.test(v)) throw new Error('对话编号暂时无法核对。'); return v; };
const order = (v: unknown, positive = false): string => { if (typeof v !== 'string' || !ORDER.test(v) || positive && v === '0') throw new Error('对话顺序暂时无法核对。'); return v; };
const cursor = (v: unknown): string | null => { if (v == null) return null; if (typeof v !== 'string' || !v.length || v.length > 4096) throw new Error('历史分页位置暂时无法核对。'); return v; };
const compareOrder = (a: string, b: string) => a.length - b.length || (a < b ? -1 : a > b ? 1 : 0);
const denied = (e: unknown) => e instanceof OrafoApiError && (e.status === 401 || e.status === 403 || e.code === 'AUTH_REVOKED');
const expired = (e: unknown) => e instanceof OrafoApiError && /NODE_CONVERSATION_CURSOR_(INVALID|EXPIRED)$/.test(e.code);
function verifyArchiveList(body:Record<string,unknown>,expected:boolean){if(body.archived!==expected&&!(body.archived===undefined&&!expected))throw new Error('返回列表的归档筛选条件不一致，原列表与草稿已保留。');}
function message(e: unknown, fallback: string) { return e instanceof OrafoApiError ? e.code === 'HISTORY_SEARCH_UNAVAILABLE' ? '全文搜索暂不可用，请重试；已保留上次列表和当前对话。' : e.code === 'NODE_CONVERSATION_HEAD_CONFLICT' ? '这个对话已在别处更新，请重新读取后核对原输入，再明确发送。' : expired(e) ? '这次历史分页已失效，请重新读取。已保留当前内容。' : fallback : shownError(e, fallback); }
function parseHead(value: unknown, projectId: string, branchId: string): NodeConversation {
  const row = obj(value); uid(row.id); uid(row.targetObjectId);
  if (row.projectId !== projectId || row.branchId !== branchId || typeof row.title !== 'string' || typeof row.targetTitle !== 'string' || typeof row.targetKind !== 'string' || typeof row.sourceAvailable !== 'boolean' || typeof row.readOnly !== 'boolean' || !['complete', 'legacy_partial'].includes(String(row.coverage)) || typeof row.createdAt !== 'string' || typeof row.updatedAt !== 'string') throw new Error('返回的对话不属于当前工程和分支。');
  if(row.archived!==undefined||row.metadataRevision!==undefined){if(typeof row.archived!=='boolean')throw new Error('话题收纳状态无法核对。');const revision=order(row.metadataRevision,true);if(revision.length>19||revision.length===19&&revision>'9223372036854775807')throw new Error('话题收纳版本无法核对。');}
  order(row.headOrder); return row as NodeConversation;
}
function parseTurn(value: unknown, threadId: string): NodeConversationTurn {
  const row = obj(value); uid(row.id); order(row.historyOrder, true);
  if (row.conversationId !== threadId || !['run', 'client_notice', 'legacy'].includes(String(row.kind)) || typeof row.instruction !== 'string') throw new Error('返回的消息不属于原对话。');
  if (row.kind === 'run') { const run = obj(row.run); if (uid(row.runId) !== uid(run.id) || run.id !== row.id || typeof run.state !== 'string') throw new Error('原任务编号无法核对。'); }
  if (row.kind === 'client_notice') { const notice = obj(row.notice); if (!['score', 'general_prerequisite', 'episode_prerequisite'].includes(String(notice.kind)) || typeof notice.text !== 'string' || !Array.isArray(notice.issues) || !notice.issues.every(i => typeof i === 'string')) throw new Error('客户端提示暂时无法核对。'); }
  if (row.kind === 'legacy') { const legacy = obj(row.legacy); if (legacy.author !== 'unknown' || !Array.isArray(legacy.messages) || !legacy.messages.every(v => v && typeof v === 'object' && ['user', 'agent'].includes(String(v.role)) && typeof v.text === 'string')) throw new Error('旧版记录暂时无法核对。'); }
  return row as NodeConversationTurn;
}
function compareTime(a: string, b: string) {
  const parse = (s: string) => { const m = /^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2})(?:\.([0-9]{1,9}))?(Z|[+-]\d{2}:\d{2})$/.exec(s); return m ? { second: Date.parse(m[1] + m[3]), fraction: Number((m[2] ?? '').padEnd(9, '0')) } : null; };
  const x = parse(a), y = parse(b); return x && y && Number.isFinite(x.second) && Number.isFinite(y.second) ? x.second - y.second || x.fraction - y.fraction : a.localeCompare(b);
}
function checkRunScope(turn: NodeConversationTurn, head: NodeConversation) {
  if (!turn.run) return;
  const run = turn.run, binding = (run as RunRow & { nodeConversation?: { threadId: string; turnId: string } }).nodeConversation;
  if (run.modality !== 'text' || run.scope?.projectId !== head.projectId || run.scope.branchId !== head.branchId || run.scope.objectIds?.length !== 1 || run.scope.objectIds[0] !== head.targetObjectId || binding && (binding.threadId !== head.id || binding.turnId !== turn.id)) throw new Error('原任务的工程、分支或节点范围不一致。');
}
function storedReply(turn: NodeConversationTurn) { if (turn.run?.state !== 'succeeded') return ''; try { const raw = obj(JSON.parse(turn.run.result?.text ?? '')); return typeof raw.reply === 'string' ? raw.reply : ''; } catch { return ''; } }
/** Merge turn pages for reconnect/refresh: same id is idempotent; identity mismatch throws; preferIncoming decides equal-revision ties. */
export function mergeNodeConversationTurns(previous: NodeConversationTurn[], incoming: NodeConversationTurn[], preferIncoming = true) {
  const rows = new Map(previous.map(row => [row.id, row]));
  for (const row of incoming) {
    const old = rows.get(row.id);
    if (old && (old.historyOrder !== row.historyOrder || old.conversationId !== row.conversationId || old.runId !== row.runId || old.kind !== row.kind)) throw new Error('原消息身份或顺序不一致，请重新读取。');
    const oldRevision = (old?.run as RunRow & { revision?: number } | undefined)?.revision, revision = (row.run as RunRow & { revision?: number } | undefined)?.revision;
    const fresh = old?.run && row.run ? oldRevision !== undefined && revision !== undefined && revision !== oldRevision ? revision - oldRevision : compareTime(row.run.updatedAt, old.run.updatedAt) : 0;
    const stale = old && (fresh < 0 || fresh === 0 && !preferIncoming);
    rows.set(row.id, stale ? old! : row);
  }
  return [...rows.values()].sort((a, b) => compareOrder(a.historyOrder, b.historyOrder) || a.id.localeCompare(b.id));
}
export function nodeConversationMessages(detail: NodeConversationDetail | null): NodeConversationMessage[] {
  if (!detail) return [];
  return detail.turns.flatMap((turn): NodeConversationMessage[] => {
    if (turn.kind === 'legacy') return (turn.legacy?.messages ?? []).map((m, index) => ({ ...m, id: `${turn.id}:legacy:${index}`, source: 'legacy' }));
    const rows: NodeConversationMessage[] = turn.instruction ? [{ id: `${turn.id}:user`, role: 'user', text: turn.instruction, ...(turn.runId ? { runId: turn.runId } : {}) }] : [];
    if (turn.notice) rows.push({ id: `${turn.id}:notice`, role: 'agent', text: turn.notice.text, source: 'client_notice' });
    if (turn.run) {
      const reply = storedReply(turn);
      rows.push({ id: `${turn.id}:reply`, role: 'agent', text: reply || (turn.instructionSource === 'run_prompt' ? '原任务保留在这里，缺少独立的用户原话。' : ''), source: 'model', runId: turn.run.id, ...(reply ? {} : { status: turn.run.state }) });
    }
    return rows;
  });
}
export function nodeConversationContext(detail: NodeConversationDetail | null): ChatTurn[] {
  const messages = (detail?.turns ?? []).flatMap((turn): ChatTurn[] => {
    if (turn.kind === 'legacy') return turn.legacy?.messages ?? [];
    const rows: ChatTurn[] = turn.instruction ? [{ role: 'user', text: turn.instruction }] : [];
    const reply = turn.notice ? `[本地规则提示，非模型执行回执] ${turn.notice.text}` : storedReply(turn);
    if (reply.trim()) rows.push({ role: 'agent', text: reply }); return rows;
  });
  return messages.slice(-8).map(({ role, text }) => ({ role, text: Array.from(text).slice(0, 4000).join('') }));
}

/** Durable history lives on the server. Storage contains only scoped thread/Run pointers. */
export class NodeConversationHistoryClient {
  private snapshot: NodeConversationSnapshot = { archiveSupported:false, archivedList: false, resultArchivedList: false, archivePending: null, archiveBusy: false, archiveError: null, archiveNotice: null, listOnlyRead: false, listQuery: '', resultQuery: '', conversations: [], detail: null, targetObjectId: '', loading: false, loadingList: false, loadingMore: false, loadingOlder: false, working: false, error: null, listError: null, olderError: null, nextCursor: null, olderCursor: null, listExpired: false, olderExpired: false, accessRevoked: false, pending: [] };
  private listTarget = '';
  private listURL(query: string, cursor?: string) { const path = `${ROOT}?projectId=${this.projectId}&branchId=${this.branchId}${this.listTarget ? `&targetObjectId=${this.listTarget}` : ''}${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ''}`; return historySearchURL(path, query)+(this.snapshot.archivedList ? '&archived=true' : ''); }
  private epoch = 0; private view = 0; private read = 0; private list = 0; private older = 0; private disposed = false;
  private readonly listeners = new Set<() => void>(); private readonly pointers = new Map<string, string>(); private readonly pending = new Map<string, Pending>();
  private readonly pendingNotices = new Map<string, PendingNotice>();
  private readonly coverage = new Set<string>(); private readonly cursors = new Set<string>(); private readonly listCursors = new Set<string>();
  private readonly key: string; private timer: ReturnType<typeof setTimeout> | null = null;
  private stopSession: (() => void) | null = null;
  private exporting = false;
  private exportAbort: AbortController | null = null;
  private archiveJournal:NodeConversationArchiveJournal|null=null;
  private archiveReadEpoch=0;
  private archiveAction=0;
  private archiveChanged=()=>{void this.refreshArchiveState();};
  constructor(readonly projectId: string, readonly branchId: string, private readonly namespace: string, private readonly http: Pick<Http, 'request'> = api, private readonly storage: StorageLike | null = (() => { try { return typeof localStorage === 'undefined' ? null : localStorage; } catch { return null; } })(), private readonly pollMs = 1800, private readonly beforeCreate?: (threadId: string, targetObjectId: string) => void, private readonly getExportScope?: () => CacheScope | null) {
    this.key = `orafo:node-conversations:v1:${namespace}:${projectId}:${branchId}`;
    try { const raw = JSON.parse(storage?.getItem(this.key) || 'null'); for (const [target, thread] of Object.entries(raw?.selected ?? {})) if (UUID.test(target) && typeof thread === 'string' && UUID.test(thread)) this.pointers.set(target, thread); for (const row of Array.isArray(raw?.pending) ? raw.pending : []) if (UUID.test(row?.threadId) && UUID.test(row?.runId)) this.pending.set(row.runId, { threadId: row.threadId, runId: row.runId, reads: 0 }); } catch { /* Optional pointer storage. */ }
    try { const raw = JSON.parse(storage?.getItem(this.key) || 'null'); for (const row of Array.isArray(raw?.pendingNotices) ? raw.pendingNotices : []) if (UUID.test(row?.threadId) && UUID.test(row?.id)) this.pendingNotices.set(row.id, { threadId: row.threadId, id: row.id, reads: 0 }); } catch { /* Optional pointer storage. */ }
    this.snapshot.pending = [...this.pending.values()];
  }
  getSnapshot = () => this.snapshot;
  private journal(){return this.archiveJournal??=new NodeConversationArchiveJournal({projectId:this.projectId,branchId:this.branchId,getScope:()=>this.getExportScope?.()??null,isCurrent:()=>!this.disposed&&!this.snapshot.accessRevoked,storage:this.storage,http:this.http});}
  refreshArchiveState=async()=>{
    const epoch=this.epoch,read=++this.archiveReadEpoch;
    try{const entry=await this.journal().read();if(this.valid(epoch)&&read===this.archiveReadEpoch&&(entry!==null||this.snapshot.archivePending!==null))this.publish({archivePending:entry});}
    catch(cause){if(this.valid(epoch)&&read===this.archiveReadEpoch&&this.snapshot.archiveSupported)this.publish({archiveError:shownError(cause,'原收纳编号尚未核对，没有发送。')});}
  };
  setArchiveFilter=(archived:boolean)=>{if(this.disposed)return Promise.resolve();this.publish({archivedList:archived,listOnlyRead:true});return this.refreshList();};
  setThreadArchived=async(threadId:string,archived:boolean,owner:()=>boolean=()=>true)=>{
    if(this.snapshot.archiveBusy)throw new Error('原收纳操作正在核对。');
    const head=this.snapshot.detail?.conversation.id===threadId?this.snapshot.detail.conversation:this.snapshot.conversations.find(row=>row.id===threadId),scope=this.getExportScope?.();
    if(!head||typeof head.archived!=='boolean'||!head.metadataRevision||!scope||head.workspaceId!==scope.workspaceId)throw new Error('当前服务的话题收纳版本尚未核对，没有发送请求。');
    const epoch=this.epoch,view=this.view,action=++this.archiveAction,current=()=>this.valid(epoch,view)&&owner();
    this.publish({archiveBusy:true,archiveNotice:null,archiveError:null});
    try{const receipt=await this.journal().execute(threadId,{operationId:crypto.randomUUID(),projectId:this.projectId,branchId:this.branchId,targetObjectId:head.targetObjectId,expectedMetadataRevision:head.metadataRevision,archived},current);if(current())await this.archiveConfirmed(receipt,current);}
    catch(cause){if(current()&&!this.fail(cause))this.publish({archiveError:message(cause,'原收纳操作尚未确认，请查询原编号；当前话题与草稿保持。')});throw cause;}
    finally{if(this.valid(epoch)&&action===this.archiveAction){this.publish({archiveBusy:false});await this.refreshArchiveState();}}
  };
  recoverArchive=async(owner:()=>boolean=()=>true)=>{
    if(this.snapshot.archiveBusy)throw new Error('原收纳操作正在核对。');
    const epoch=this.epoch,view=this.view,action=++this.archiveAction,current=()=>this.valid(epoch,view)&&owner();this.publish({archiveBusy:true,archiveNotice:null});
    try{const receipt=await this.journal().recover(current);if(current())await this.archiveConfirmed(receipt,current);}
    catch(cause){if(current()&&!this.fail(cause))this.publish({archiveError:message(cause,'原收纳编号尚未确认，未重发请求。')});throw cause;}
    finally{if(this.valid(epoch)&&action===this.archiveAction){this.publish({archiveBusy:false});await this.refreshArchiveState();}}
  };
  private async archiveConfirmed(receipt:Awaited<ReturnType<NodeConversationArchiveJournal['recover']>>,current:()=>boolean){
    if(!current())return;
    const notice=receipt.state==='conflict'?'原收纳操作已核对：版本已变化，本次未改写状态。':receipt.archived?'原归档操作已确认，消息与原任务仍保留，运行中的任务继续。':'原恢复操作已确认，消息与原任务仍保留。';
    this.publish({archiveNotice:notice+(receipt.localPendingRetained?' 浏览器暂不能安全清除标识，原编号继续保留。':''),archiveError:null});
    await this.refreshList();if(!current())return;
    if(this.snapshot.detail?.conversation.id===receipt.threadId)await this.refresh().catch(()=>undefined);
    if(current()&&(this.snapshot.listError||this.snapshot.error))this.publish({archiveNotice:notice+' 当前列表或话题待读取，保留原输入；无需重发收纳操作。'});
  }
  exportTranscript = async (format: NodeTranscriptFormat, isCurrent: () => boolean = () => true, consume = downloadNodeTranscript, options: {signal?:AbortSignal;timeoutMs?:number} = {}): Promise<void> => {
    if (this.exporting) throw new Error('上一份导出仍在读取，请稍后再试。');
    if (this.disposed || this.snapshot.accessRevoked || this.snapshot.loading || !this.snapshot.detail) throw new Error('请先读取当前已保存的对话，再明确导出。');
    const session = getSessionScope(), raw = this.getExportScope?.();
    if (session.phase !== 'active' || !raw || session.identity !== `${raw.workspaceId}:${raw.actorId}`) throw new Error('当前账号与存档服务尚未核对，没有导出文件。');
    const scope = parseCacheScope(raw,{workspaceId:raw.workspaceId,userId:raw.actorId});
    if (cacheScopeNamespace(scope) !== this.namespace) throw new Error('原对话不属于当前存档服务，没有导出文件。');
    const key=cacheScopeKey(scope), epoch=this.epoch, view=this.view, head=this.snapshot.detail.conversation;
    const current = () => {
      const now=this.getExportScope?.(), active=getSessionScope();
      if (!isCurrent() || !this.valid(epoch,view) || this.snapshot.accessRevoked || this.snapshot.detail?.conversation.id !== head.id || !now || cacheScopeKey(now)!==key || active.phase!=='active' || active.identity!==session.identity || active.generation!==session.generation) throw new Error('账号、权限或当前对话已变化，没有生成导出文件。');
    };
    current(); this.exporting=true;
    const controller=new AbortController();this.exportAbort=controller;
    const cancel=()=>controller.abort(options.signal?.reason??new DOMException('原导出已关闭','AbortError'));
    if(options.signal?.aborted)cancel();else options.signal?.addEventListener('abort',cancel,{once:true});
    try {
      const result=await readNodeTranscript({scope,head,pendingRunIds:[...this.pending.values()].filter(p=>p.threadId===head.id).map(p=>p.runId),assertCurrent:current,signal:controller.signal,timeoutMs:options.timeoutMs,
        readPage:async (cursor,signal)=>this.parseDetail(await this.http.request('GET',`${ROOT}/${head.id}?limit=100${cursor?`&cursor=${encodeURIComponent(cursor)}`:''}`,undefined,undefined,{signal}),head.id),
        messagesOf:turn=>nodeConversationMessages({conversation:head,turns:[turn]}),
      });
      controller.signal.throwIfAborted();current(); const file=serializeNodeTranscript(result,format); controller.signal.throwIfAborted();current(); consume(file);
    } catch(error) { if(this.valid(epoch,view))this.fail(error,true); throw error; }
    finally { options.signal?.removeEventListener('abort',cancel);if(this.exportAbort===controller){this.exportAbort=null;this.exporting=false;} }
  };
  isActiveThread = (threadId: string, targetObjectId: string) => !this.disposed && !this.snapshot.accessRevoked && this.snapshot.detail?.conversation.id === threadId && this.snapshot.detail.conversation.targetObjectId === targetObjectId;
  subscribe = (listener: () => void) => { this.listeners.add(listener); return () => { this.listeners.delete(listener); }; };
  private publish(patch: Partial<NodeConversationSnapshot>) { if (this.disposed) return; this.snapshot = { ...this.snapshot, ...patch }; this.listeners.forEach(fn => fn()); }
  private save(required = false) { this.publish({ pending: [...this.pending.values()].map(({ threadId, runId }) => ({ threadId, runId })) }); try { writeProtected(this.storage, this.key, JSON.stringify({ selected: Object.fromEntries(this.pointers), pending: [...this.pending.values()].map(({ threadId, runId }) => ({ threadId, runId })), pendingNotices: [...this.pendingNotices.values()].map(({ threadId, id }) => ({ threadId, id })) })); } catch { if (required) { const error = '原请求编号尚未保存到本机，没有提交请求；请保留草稿并恢复浏览器存储。'; this.publish({ error }); throw new Error(error); } } }
  private valid(epoch: number, view?: number, read?: number) { return !this.disposed && epoch === this.epoch && (view === undefined || view === this.view) && (read === undefined || read === this.read); }
  private stop() { if (this.timer) clearTimeout(this.timer); this.timer = null; }
  private fail(error: unknown, threadUnavailable = false) { if (!denied(error) && !(threadUnavailable && error instanceof OrafoApiError && error.status === 404)) return false; this.epoch++; this.view++; this.read++; this.list++; this.older++; this.stop(); this.coverage.clear(); this.cursors.clear(); this.listCursors.clear(); this.publish({ archivePending:null, archiveBusy:false, conversations: [], detail: null, nextCursor: null, olderCursor: null, loading: false, loadingList: false, loadingMore: false, loadingOlder: false, working: false, accessRevoked: true, listError: null, olderError: null, error: '原对话不可访问，请恢复权限后重新读取。本机草稿和原任务编号已保留。' }); return true; }
  activate = () => { this.disposed = false;if(typeof window!=='undefined'){window.removeEventListener(NODE_ARCHIVE_NOTICE,this.archiveChanged);window.removeEventListener('storage',this.archiveChanged);window.addEventListener(NODE_ARCHIVE_NOTICE,this.archiveChanged);window.addEventListener('storage',this.archiveChanged);}void this.refreshArchiveState(); if (!this.stopSession) this.stopSession = onSessionScope(() => { this.epoch++;this.view++;this.read++;this.list++;this.older++;this.stop();this.exportAbort?.abort();this.publish({archivePending:null,archiveBusy:false,conversations:[],detail:null,accessRevoked:true,error:'登录已变化，请重新读取原对话。',working:false,loading:false,loadingList:false}); }); };
  dispose = () => { ++this.archiveReadEpoch;if(typeof window!=='undefined'){window.removeEventListener(NODE_ARCHIVE_NOTICE,this.archiveChanged);window.removeEventListener('storage',this.archiveChanged);}this.exportAbort?.abort(); this.disposed = true; this.epoch++; this.view++; this.read++; this.list++; this.older++; this.stop(); this.stopSession?.();this.stopSession=null;this.listeners.clear(); };
  private parseDetail(body: unknown, id: string) { const value = obj(body), conversation = parseHead(value.conversation, this.projectId, this.branchId); if (conversation.id !== id || !Array.isArray(value.turns)) throw new Error('返回的对话范围不一致。'); const turns = value.turns.map(v => parseTurn(v, id)); turns.forEach(v => checkRunScope(v, conversation)); return { conversation, turns, olderCursor: cursor(value.olderCursor), ...(typeof value.snapshotExpiresAt === 'string' ? { snapshotExpiresAt: value.snapshotExpiresAt } : {}) }; }
  private mergeHead(head: NodeConversation) { const found = this.snapshot.conversations.some(row => row.id === head.id); return found ? this.snapshot.conversations.map(row => row.id === head.id && compareOrder(head.headOrder, row.headOrder) >= 0 ? head : row) : this.snapshot.listQuery || this.snapshot.resultQuery || (head.archived??false)!==this.snapshot.resultArchivedList ? this.snapshot.conversations : [head, ...this.snapshot.conversations]; }
  private accept(next: NodeConversationDetail, mode: 'replace' | 'tail' | 'older', pageIds = next.turns.map(v => v.id), restart = false) {
    const previous = this.snapshot.detail?.conversation.id === next.conversation.id ? this.snapshot.detail : null;
    const reset = mode === 'replace' || restart || mode === 'tail' && !!this.coverage.size && !!pageIds.length && !pageIds.some(id => this.coverage.has(id));
    const turns = previous && mode !== 'replace' ? mergeNodeConversationTurns(previous.turns, next.turns, mode !== 'older') : next.turns;
    const conversation = previous && compareOrder(previous.conversation.headOrder, next.conversation.headOrder) > 0 ? previous.conversation : next.conversation;
    if (reset) { this.older++; this.cursors.clear(); } if (mode === 'replace') this.coverage.clear(); pageIds.forEach(id => this.coverage.add(id));
    this.pointers.set(conversation.targetObjectId, conversation.id);
    for (const row of next.turns) if (row.kind === 'client_notice') this.pendingNotices.delete(row.id);
    this.publish({ archiveSupported:this.snapshot.archiveSupported||(typeof conversation.archived==='boolean'&&!!conversation.metadataRevision), detail: { ...next, conversation, turns }, conversations: this.mergeHead(conversation), ...(reset || mode === 'older' ? { olderCursor: next.olderCursor ?? null } : {}), ...(reset ? { loadingOlder: false, olderError: null, olderExpired: false } : {}) }); this.save();
  }
  refreshList = async (rawQuery = this.snapshot.listQuery, target = this.listTarget) => {
    if (this.disposed) return;
    let query: string; try { query = normalizeHistorySearch(rawQuery); uid(this.projectId); uid(this.branchId); if (target) uid(target); } catch (e) { ++this.list; this.publish({ loadingList: false, loadingMore: false, nextCursor: null, listError: message(e, '搜索文字或工程范围尚未确认。') }); return; }
    const epoch = this.epoch, version = ++this.list; this.listTarget = target; this.listCursors.clear(); this.publish({ listQuery: query, nextCursor: null, loadingList: true, loadingMore: false, listError: null });
    try { const body = obj(await this.http.request('GET', this.listURL(query))); if (!this.valid(epoch) || version !== this.list) return; verifyHistorySearchEcho(body, query); verifyArchiveList(body,this.snapshot.archivedList); if (!Array.isArray(body.conversations)) throw new Error('对话列表无法核对。'); const heads = body.conversations.map(v => parseHead(v, this.projectId, this.branchId)); if (target && heads.some(head => head.targetObjectId !== target)) throw new Error('搜索返回了其他节点的对话。'); this.publish({ archiveSupported:typeof body.archived==='boolean', resultArchivedList:this.snapshot.archivedList, resultQuery: query, conversations: heads, nextCursor: cursor(body.nextCursor), listExpired: false, accessRevoked: false }); }
    catch (e) { if (this.valid(epoch) && version === this.list && !this.fail(e)) this.publish({ listError: message(e, '对话列表暂未读出，保留已有内容。') }); }
    finally { if (this.valid(epoch) && version === this.list) this.publish({ loadingList: false }); }
  };
  searchList = (query: string, target = this.listTarget) => { if (!this.disposed) this.publish({ listOnlyRead: true }); return this.refreshList(query, target); };
  loadMore = async () => {
    const next = this.snapshot.nextCursor; if (!next || this.snapshot.loadingMore || this.snapshot.listExpired || this.snapshot.archivedList!==this.snapshot.resultArchivedList || this.snapshot.accessRevoked || this.disposed) return;
    const epoch = this.epoch, version = this.list, query = this.snapshot.listQuery, target = this.listTarget; this.publish({ loadingMore: true, listError: null });
    try { const body = obj(await this.http.request('GET', this.listURL(query, next))); if (!this.valid(epoch) || version !== this.list) return; verifyHistorySearchEcho(body, query); verifyArchiveList(body,this.snapshot.archivedList); if (!Array.isArray(body.conversations)) throw new Error('对话列表无法核对。'); const heads = body.conversations.map(v => parseHead(v, this.projectId, this.branchId)), after = cursor(body.nextCursor); if (target && heads.some(head => head.targetObjectId !== target)) throw new Error('搜索返回了其他节点的对话。'); if (after && (after === next || this.listCursors.has(after))) throw new Error('历史分页没有前进，请重新读取列表。'); this.listCursors.add(next); const seen = new Set(this.snapshot.conversations.map(v => v.id)); this.publish({ conversations: [...this.snapshot.conversations, ...heads.filter(v => !seen.has(v.id) && !!seen.add(v.id))], nextCursor: after }); }
    catch (e) { if (this.valid(epoch) && version === this.list && !this.fail(e)) this.publish({ listError: message(e, '更早对话暂未读出，已保留列表。'), listExpired: expired(e) }); }
    finally { if (this.valid(epoch) && version === this.list) this.publish({ loadingMore: false }); }
  };
  initialize = async (targetObjectId: string) => { await this.refreshList(); if (!this.snapshot.accessRevoked && !this.disposed) await this.selectTarget(targetObjectId); };
  selectTarget = async (targetObjectId: string) => {
    uid(targetObjectId); if (this.snapshot.accessRevoked || this.disposed) return false;
    if (this.snapshot.targetObjectId === targetObjectId && this.snapshot.detail) return true;
    const thread = this.pointers.get(targetObjectId) ?? this.snapshot.conversations.find(v => v.targetObjectId === targetObjectId)?.id;
    if (thread) return this.open(thread, targetObjectId);
    this.view++; this.read++; this.older++; this.stop(); this.coverage.clear(); this.publish({ targetObjectId, detail: null, loading: false, olderCursor: null, olderError: null, error: null }); return true;
  };
  open = async (threadId: string, expectedTarget?: string) => {
    uid(threadId); if (this.snapshot.accessRevoked || this.disposed) return false;
    const epoch = this.epoch, view = ++this.view, read = ++this.read; this.older++; this.stop(); this.coverage.clear();
    this.publish({ loading: true, detail: null, olderCursor: null, loadingOlder: false, olderError: null, error: null });
    try { let next: NodeConversationDetail = this.parseDetail(await this.http.request('GET', `${ROOT}/${threadId}`), threadId); if (!this.valid(epoch, view, read)) return false; if (expectedTarget && next.conversation.targetObjectId !== expectedTarget) throw new Error('对话与当前节点不一致。'); const pageIds = next.turns.map(v => v.id); next = await this.readOriginals(next, epoch, view, read, true); if (!this.valid(epoch, view, read)) return false; this.publish({ targetObjectId: next.conversation.targetObjectId }); this.accept(next, 'replace', pageIds); return true; }
    catch (e) { if (this.valid(epoch, view, read) && !this.fail(e, true)) this.publish({ error: message(e, '对话暂未读出，原任务编号已保留。') }); return false; }
    finally { if (this.valid(epoch, view, read)) { this.publish({ loading: false }); this.schedule(); } }
  };
  /** Open an exact proved historical Run without creating a thread or replaying it. */
  openOriginalRun = async (target: { threadId: string; turnId: string; runId: string; targetObjectId: string }, owner: () => boolean = () => true, beforeCommit: () => void = () => undefined) => {
    Object.values(target).forEach(uid);
    if (this.snapshot.accessRevoked || this.disposed || !owner()) return false;
    const epoch = this.epoch, view = ++this.view, read = ++this.read; this.older++; this.stop();
    const current = () => this.valid(epoch, view, read) && owner();
    // Keep the existing view and its drafts until both private GETs are verified.
    this.publish({ loading: true, error: null });
    try {
      const next = this.parseDetail(await this.http.request('GET', `${ROOT}/${target.threadId}`), target.threadId);
      if (!current()) return false;
      if (next.conversation.targetObjectId !== target.targetObjectId || !next.conversation.sourceAvailable || next.conversation.archived) throw new Error('原会话来源已变化，未切换当前对话。');
      const body = obj(await this.http.request('GET', `${ROOT}/${target.threadId}/turns/by-run/${target.runId}`));
      if (!current()) return false;
      const original = parseTurn(body.turn, target.threadId); checkRunScope(original, next.conversation);
      const binding = (original.run as (RunRow & { nodeConversation?: { threadId: string; turnId: string } }) | undefined)?.nodeConversation;
      if (original.id !== target.turnId || original.kind !== 'run' || original.runId !== target.runId || original.run?.id !== target.runId || binding?.threadId !== target.threadId || binding.turnId !== target.turnId || compareOrder(original.historyOrder, next.conversation.headOrder) > 0) throw new Error('原轮次与任务无法核对，未切换当前对话。');
      beforeCommit();
      if (!current()) return false;
      this.publish({ targetObjectId: target.targetObjectId });
      this.accept({ ...next, turns: mergeNodeConversationTurns(next.turns, [original]) }, 'replace', next.turns.map(turn => turn.id));
      return true;
    } catch (error) {
      if (current() && !this.fail(error, true)) this.publish({ error: message(error, '原会话暂未核实，保留当前对话与草稿。') });
      return false;
    } finally { if (this.valid(epoch, view, read)) { this.publish({ loading: false }); this.schedule(); } }
  };
  private async readOriginals(next: NodeConversationDetail, epoch: number, view: number, read: number, explicit: boolean) {
    for (const pointer of this.pending.values()) {
      if (pointer.threadId !== next.conversation.id) continue;
      let turn = next.turns.find(row => row.runId === pointer.runId); pointer.reads++;
      if (!turn && (explicit || pointer.reads <= 20)) try { const raw = obj(await this.http.request('GET', `${ROOT}/${pointer.threadId}/turns/by-run/${pointer.runId}`)); if (!this.valid(epoch, view, read)) return next; turn = parseTurn(raw.turn, pointer.threadId); checkRunScope(turn, next.conversation); if (turn.runId !== pointer.runId) throw new Error('原任务与对话不一致。'); next = { ...next, turns: mergeNodeConversationTurns(next.turns, [turn]) }; } catch (e) { if (denied(e)) throw e; /* A missing receipt never means safe to resubmit. */ }
      if (turn?.run && COMPLETED.includes(turn.run.state)) this.pending.delete(pointer.runId);
    }
    for (const pointer of this.pendingNotices.values()) {
      if (pointer.threadId !== next.conversation.id) continue;
      if (next.turns.some(v => v.id === pointer.id && v.kind === 'client_notice')) { this.pendingNotices.delete(pointer.id); continue; }
      if (!explicit && ++pointer.reads > 20) continue;
      try { const body = obj(await this.http.request('GET', `${ROOT}/${pointer.threadId}/turns/${pointer.id}`)); if (!this.valid(epoch, view, read)) return next; const original = parseTurn(body.turn, pointer.threadId); if (original.id !== pointer.id || original.kind !== 'client_notice') throw new Error('原提示与对话不一致。'); next = { ...next, turns: mergeNodeConversationTurns(next.turns, [original]) }; this.pendingNotices.delete(pointer.id); } catch (e) { if (denied(e)) throw e; }
    }
    if (this.valid(epoch, view, read)) this.save(); return next;
  }
  refresh = async (explicit = true) => {
    const id = this.snapshot.detail?.conversation.id; if (!id || this.disposed || this.snapshot.accessRevoked) return;
    const epoch = this.epoch, view = this.view, read = ++this.read;
    try { let next: NodeConversationDetail = this.parseDetail(await this.http.request('GET', `${ROOT}/${id}`), id); if (!this.valid(epoch, view, read)) return; const pageIds = next.turns.map(v => v.id); next = await this.readOriginals(next, epoch, view, read, explicit); if (!this.valid(epoch, view, read)) return; this.accept(next, 'tail', pageIds, explicit && !!this.snapshot.olderError); this.publish({ error: null }); }
    catch (e) { if (this.valid(epoch, view, read) && !this.fail(e, true)) this.publish({ error: message(e, '暂时连不上服务，已保留当前记录与原任务编号。') }); throw e; }
    finally { if (this.valid(epoch, view, read)) this.schedule(); }
  };
  loadOlder = async () => {
    const id = this.snapshot.detail?.conversation.id, next = this.snapshot.olderCursor; if (!id || !next || this.snapshot.loadingOlder || this.snapshot.olderExpired || this.snapshot.accessRevoked || this.disposed) return;
    const epoch = this.epoch, view = this.view, version = ++this.older; this.publish({ loadingOlder: true, olderError: null });
    try { const page = this.parseDetail(await this.http.request('GET', `${ROOT}/${id}?cursor=${encodeURIComponent(next)}`), id); if (!this.valid(epoch, view) || version !== this.older) return; if (page.olderCursor && (page.olderCursor === next || this.cursors.has(page.olderCursor))) throw new Error('历史分页没有前进，请重新读取。'); this.accept(page, 'older'); this.cursors.add(next); }
    catch (e) { if (this.valid(epoch, view) && version === this.older && !this.fail(e, true)) this.publish({ olderError: message(e, '更早记录暂未读出，已保留当前对话。'), olderExpired: expired(e) }); }
    finally { if (this.valid(epoch, view) && version === this.older) this.publish({ loadingOlder: false }); }
  };
  private schedule() { this.stop(); const detail = this.snapshot.detail; if (!detail || this.snapshot.accessRevoked || this.disposed) return; const active = detail.turns.some(v => v.run && !COMPLETED.includes(v.run.state) && !['paused', 'waiting_input', 'waiting_approval', 'waiting_external', 'interrupted'].includes(v.run.state)); const watching = [...this.pending.values()].some(v => v.threadId === detail.conversation.id && v.reads < 20) || [...this.pendingNotices.values()].some(v => v.threadId === detail.conversation.id && v.reads < 20); if (active || watching) this.timer = setTimeout(() => { this.timer = null; void this.refresh(false).catch(() => undefined); }, this.pollMs); }
  private writable() { if (this.disposed || this.snapshot.accessRevoked) throw new Error('访问权限已失效，请重新读取。');if(this.snapshot.detail?.conversation.archived)throw new Error('话题已归档，只能读取原记录；明确恢复后再继续发送。'); if (this.snapshot.detail?.conversation.readOnly || this.snapshot.detail?.conversation.sourceAvailable === false) throw new Error('原节点已不可用，只能阅读原对话。'); }
  create = async (targetObjectId = this.snapshot.targetObjectId) => {
    this.writable(); uid(targetObjectId); if (this.snapshot.working) throw new Error('请等待当前操作完成。'); const epoch = this.epoch, view = ++this.view; this.publish({ working: true, error: null });
    const id = crypto.randomUUID();
    try { this.beforeCreate?.(id, targetObjectId); this.pointers.set(targetObjectId, id); this.save(true); const body = obj(await this.http.request('POST', ROOT, { id, projectId: this.projectId, branchId: this.branchId, targetObjectId }, {}, { keepalive: true })); if (!this.valid(epoch, view)) throw new Error('当前对话已切换。'); const conversation = parseHead(body.conversation, this.projectId, this.branchId); if (conversation.id !== id || conversation.targetObjectId !== targetObjectId) throw new Error('返回的对话与节点不一致。'); this.publish({ targetObjectId }); this.accept({ conversation, turns: [] }, 'replace'); return conversation; }
    catch (e) { if (this.valid(epoch, view) && !this.fail(e)) this.publish({ error: message(e, '新对话尚未核实，请重新读取列表。') }); throw e; }
    finally { if (this.valid(epoch, view)) this.publish({ working: false }); }
  };
  prepare = async (targetObjectId: string): Promise<NodeConversationBinding> => {
    this.writable(); if (this.snapshot.loading || this.snapshot.working) throw new Error('对话正在读取，请稍后发送。'); if (this.snapshot.targetObjectId !== targetObjectId) await this.selectTarget(targetObjectId);
    if (!this.snapshot.detail) { const saved = this.pointers.get(targetObjectId); if (saved) { if (!await this.open(saved, targetObjectId)) throw new Error('原对话编号尚待核实，未创建替代对话。'); } else await this.create(targetObjectId); } else await this.refresh(); this.writable();
    const head = this.snapshot.detail?.conversation; if (!head || head.targetObjectId !== targetObjectId || this.snapshot.loading) throw new Error('原对话尚未核实，请重新读取。');
    if ([...this.pending.values()].some(v => v.threadId === head.id) || [...this.pendingNotices.values()].some(v => v.threadId === head.id) || this.snapshot.detail!.turns.some(v => v.run && !COMPLETED.includes(v.run.state))) throw new Error('原任务或提示尚待核对，请先读取原记录。');
    return { threadId: head.id, baseHead: head.headOrder };
  };
  noteRun = (threadId: string, runId: string) => { if (this.disposed || this.snapshot.accessRevoked) throw new Error('对话访问已失效，没有提交请求。'); uid(threadId); uid(runId); this.pending.set(runId, { threadId, runId, reads: 0 }); this.save(true); this.schedule(); };
  rejectRun = (runId: string) => { if (this.disposed || this.snapshot.accessRevoked) return; this.pending.delete(runId); this.save(); };
  saveNotice = async (binding: NodeConversationBinding, input: { id: string; instruction: string; creativeMode: CreativeMode; section: string; task?: ScriptTask; notice: NodeNotice }) => {
    this.writable(); const epoch = this.epoch, view = this.view;
    this.pendingNotices.set(input.id, { threadId: binding.threadId, id: input.id, reads: 0 }); this.save(true);
    try { const body = obj(await this.http.request('POST', `${ROOT}/${binding.threadId}/notices`, { ...input, baseHead: binding.baseHead }, {}, { keepalive: true })); if (!this.valid(epoch, view)) return; const conversation = parseHead(body.conversation, this.projectId, this.branchId), turn = parseTurn(body.turn, binding.threadId); if (conversation.id !== binding.threadId || turn.id !== input.id) throw new Error('客户端提示的保存回执无法核对。'); await this.refresh(); }
    catch (e) { if (this.valid(epoch, view)) { if (e instanceof OrafoApiError && [400, 401, 403, 404, 409, 422].includes(e.status)) { this.pendingNotices.delete(input.id); this.save(); } if (!this.fail(e)) this.publish({ error: message(e, '客户端提示尚未确认保存，原输入已保留。') }); } throw e; }
  };
  importLegacy = async (targetObjectId: string, source: { sourceEntityId: string; expectedSourceRevision: number; legacyTopicId: string }) => {
    this.writable(); const epoch = this.epoch, view = ++this.view; this.publish({ working: true, error: null });
    try { const body = obj(await this.http.request('POST', `${ROOT}/import-legacy`, { projectId: this.projectId, branchId: this.branchId, targetObjectId, ...source })); if (!this.valid(epoch, view)) return false; const head = parseHead(body.conversation, this.projectId, this.branchId); if (head.targetObjectId !== targetObjectId) throw new Error('旧记录与节点不一致。'); return await this.open(head.id, targetObjectId); }
    catch (e) { if (this.valid(epoch) && !this.fail(e)) this.publish({ error: message(e, '旧版记录尚未确认保存，原内容仍保留。') }); throw e; }
    finally { if (this.valid(epoch)) this.publish({ working: false }); }
  };
}

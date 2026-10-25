import type { NodeConversation, NodeConversationDetail, NodeConversationMessage, NodeConversationTurn } from './node-conversation-history';
import type { CacheScope } from './cache/scope';

export type NodeTranscriptFormat = 'json' | 'markdown';
export type NodeTranscriptTurn = {
 id: string; historyOrder: string; kind: NodeConversationTurn['kind']; createdAt: string;
 instructionSource?: NodeConversationTurn['instructionSource'];
 run?: { id: string; state: string; observedUpdatedAt: string };
 legacy?: { author: 'unknown'; sourceEntityId: string; sourceRevision: number; legacyTopicId: string };
 messages: NodeConversationMessage[];
};
export type NodeTranscriptExport = {
 schemaVersion: 1; kind: 'orafo.node-conversation.messages';
 manifest: {
  readStartedAt: string; readFinishedAt: string; throughSeq: string; observedHeadOrder: string;
  scope: Pick<CacheScope, 'authorityId' | 'dataEpoch' | 'workspaceId' | 'actorId' | 'accessEpoch'> & { projectId: string; branchId: string; conversationId: string; targetObjectId: string };
  coverage: NodeConversation['coverage']; storedRangeComplete: true; turnCount: number; messageCount: number;
  pendingOriginalRunIds: string[]; observations: string; excluded: string[];
 };
 conversation: Pick<NodeConversation, 'id' | 'title' | 'targetObjectId' | 'targetTitle' | 'targetKind' | 'sourceAvailable' | 'readOnly'>;
 turns: NodeTranscriptTurn[];
};
const MAX_BYTES = 8 * 1024 * 1024, MAX_TURNS = 5000, MAX_PAGES = 200, MAX_MS = 30_000;
const decimal = /^(0|[1-9][0-9]*)$/;
const compare = (a: string, b: string) => a.length - b.length || (a < b ? -1 : a > b ? 1 : 0);
const fail = () => new Error('本次已保存消息范围未能完整核对，没有生成导出文件；当前对话和草稿仍保留。');
const bytes = (value: unknown) => new TextEncoder().encode(JSON.stringify(value)).byteLength;
const validTime = (value: unknown): value is string => typeof value === 'string' && Number.isFinite(Date.parse(value));
const text = (value: unknown): value is string => typeof value === 'string' && !value.includes('\0') && !Array.from(value).some(c => { const n = c.codePointAt(0)!; return n >= 0xd800 && n <= 0xdfff; });
const cancelled = () => new DOMException('原导出已关闭或取消，没有生成文件。', 'AbortError');
// Attach both handlers even when a transport ignores AbortSignal. A late reject
// is consumed, while the caller and its exporting lock settle at the deadline.
function awaitTranscriptPage<T>(load: () => Promise<T>, signal: AbortSignal): Promise<T> {
 return new Promise((resolve,reject)=>{
  if(signal.aborted){reject(signal.reason??cancelled());return;}
  const abort=()=>{signal.removeEventListener('abort',abort);reject(signal.reason??cancelled());};
  signal.addEventListener('abort',abort,{once:true});
  Promise.resolve().then(()=>{signal.throwIfAborted();return load();}).then(value=>{signal.removeEventListener('abort',abort);resolve(value);},error=>{signal.removeEventListener('abort',abort);reject(error);});
 });
}

/** Reads only the original cursor chain. No UI selection, draft or Run is changed. */
export async function readNodeTranscript(input: {
 scope: CacheScope; head: NodeConversation; pendingRunIds: string[];
 readPage: (cursor: string | null, signal: AbortSignal) => Promise<NodeConversationDetail>;
 messagesOf: (turn: NodeConversationTurn) => NodeConversationMessage[];
 assertCurrent: () => void; clock?: () => number; signal?: AbortSignal;
 /** Tests may shorten the production limit; callers can never increase it. */
 timeoutMs?: number;
}): Promise<NodeTranscriptExport> {
 const requested=input.timeoutMs??MAX_MS;
 if(!Number.isFinite(requested)||requested<=0)throw new Error('导出时限无效，没有生成文件。');
 const budget=Math.min(MAX_MS,requested),controller=new AbortController(),signal=controller.signal;
 const timeout=()=>new Error('导出读取超过本次时限，没有生成文件；可稍后明确重试。');
 const cancel=()=>controller.abort(input.signal?.reason??cancelled());
 if(input.signal?.aborted)cancel();else input.signal?.addEventListener('abort',cancel,{once:true});
 const timer=setTimeout(()=>controller.abort(timeout()),budget);
 try {
 const clock = input.clock ?? (() => performance.now()), started = clock(), readStartedAt = new Date().toISOString();
 const check = () => { signal.throwIfAborted(); input.assertCurrent(); if (clock() - started > budget) throw timeout(); };
 const seenCursors = new Set<string>(), seenIds = new Set<string>(), seenOrders = new Set<string>();
 let cursor: string | null = null, throughSeq = '0', previousMinimum: string | null = null, size = 0;
 let firstHead: NodeConversation | null = null;
 const turns: NodeTranscriptTurn[] = [];
 for (let pageIndex = 0; ; pageIndex++) {
  check(); if (pageIndex >= MAX_PAGES) throw new Error('已保存消息超过单次导出范围，没有生成不完整文件。');
  const page = await awaitTranscriptPage(()=>input.readPage(cursor,signal),signal); check(); const head = page.conversation;
  if (head.id !== input.head.id || head.workspaceId !== input.scope.workspaceId || head.projectId !== input.head.projectId || head.branchId !== input.head.branchId || head.targetObjectId !== input.head.targetObjectId || !decimal.test(head.headOrder) || !['complete','legacy_partial'].includes(head.coverage)) throw fail();
  if (firstHead && firstHead.coverage !== head.coverage) throw fail();
  firstHead ??= head;
  if (!Array.isArray(page.turns) || pageIndex > 0 && !page.turns.length || page.turns.length > 100) throw fail();
  let pageMinimum: string | null = null, pageMaximum: string | null = null;
  for (const turn of page.turns) {
   if (!decimal.test(turn.historyOrder) || turn.historyOrder === '0' || turn.conversationId !== head.id || seenIds.has(turn.id) || seenOrders.has(turn.historyOrder) || !validTime(turn.createdAt)) throw fail();
   if (pageMaximum !== null && compare(turn.historyOrder,pageMaximum) <= 0) throw fail();
   if (pageMaximum !== null && BigInt(turn.historyOrder)!==BigInt(pageMaximum)+BigInt(1)) throw fail();
   pageMinimum ??= turn.historyOrder; pageMaximum = turn.historyOrder;
  }
  // The server header is live metadata. Its head can advance after the cursor
  // snapshot was frozen; the last returned first-page turn is the export bound.
  if (pageIndex === 0) throughSeq = pageMaximum ?? '0';
  if(compare(throughSeq,String(MAX_TURNS))>0)throw new Error('已保存消息超过单次导出范围，没有生成不完整文件。');
  if (compare(head.headOrder,throughSeq) < 0 || pageMaximum !== null && (compare(pageMaximum,throughSeq) > 0 || previousMinimum !== null && compare(pageMaximum,previousMinimum) >= 0)) throw fail();
  if(previousMinimum!==null&&pageMaximum!==null&&BigInt(pageMaximum)+BigInt(1)!==BigInt(previousMinimum))throw fail();
  for (const turn of page.turns) {
   const messages = input.messagesOf(turn).map(message => {
    if (!text(message.text) || !['user','agent'].includes(message.role) || typeof message.id !== 'string') throw fail();
    return { id: message.id, role: message.role, text: message.text, ...(message.source ? { source: message.source } : {}), ...(message.status ? { status: message.status } : {}), ...(message.runId ? { runId: message.runId } : {}) };
   });
   const row: NodeTranscriptTurn = { id: turn.id, historyOrder: turn.historyOrder, kind: turn.kind, createdAt: turn.createdAt, ...(turn.instructionSource ? { instructionSource: turn.instructionSource } : {}), messages,
    ...(turn.run ? { run: { id: turn.run.id, state: turn.run.state, observedUpdatedAt: turn.run.updatedAt } } : {}),
    ...(turn.legacy ? { legacy: { author: 'unknown' as const, sourceEntityId: turn.legacy.sourceEntityId, sourceRevision: turn.legacy.sourceRevision, legacyTopicId: turn.legacy.legacyTopicId } } : {}),
   };
   size += bytes(row); if (size > MAX_BYTES || turns.length >= MAX_TURNS) throw new Error('已保存消息超过单次导出大小，没有生成不完整文件。');
   turns.push(row); seenIds.add(turn.id); seenOrders.add(turn.historyOrder);
  }
  previousMinimum = pageMinimum;
  const next = page.olderCursor ?? null;
  if (!next) { if(throughSeq!=='0'&&pageMinimum!=='1')throw fail(); break; }
  if (typeof next !== 'string' || next.length > 4096 || !page.turns.length || next === cursor || seenCursors.has(next)) throw fail();
  seenCursors.add(next); cursor = next;
 }
 check();
 const head = firstHead!; turns.sort((a,b) => compare(a.historyOrder,b.historyOrder));
 const runIds = new Set(turns.flatMap(turn => turn.run ? [turn.run.id] : []));
 const result: NodeTranscriptExport = {
  schemaVersion: 1, kind: 'orafo.node-conversation.messages',
  manifest: { readStartedAt, readFinishedAt: new Date().toISOString(), throughSeq, observedHeadOrder: head.headOrder,
   scope: { authorityId: input.scope.authorityId, dataEpoch: input.scope.dataEpoch, workspaceId: input.scope.workspaceId, actorId: input.scope.actorId, accessEpoch: input.scope.accessEpoch, projectId: head.projectId, branchId: head.branchId, conversationId: head.id, targetObjectId: head.targetObjectId },
   coverage: head.coverage, storedRangeComplete: true, turnCount: turns.length, messageCount: turns.reduce((n,turn) => n + turn.messages.length,0),
   pendingOriginalRunIds: [...new Set(input.pendingRunIds)].filter(id => !runIds.has(id)),
   observations: '固定本次已保存消息范围；任务状态与回复按各页读取时观测，不是同一事务的内容快照。旧版覆盖和待核原任务不因导出补齐。',
   excluded: ['未发送草稿','媒体与附件原件及其下载授权','系统提示词、供应商配置及隐藏工具正文','其他话题、个人智能体会话及未保存的本机旧记录'],
  },
  conversation: { id: head.id, title: head.title, targetObjectId: head.targetObjectId, targetTitle: head.targetTitle, targetKind: head.targetKind, sourceAvailable: head.sourceAvailable, readOnly: head.readOnly }, turns,
 };
 if (bytes(result) > MAX_BYTES) throw new Error('导出文件超过单次大小，没有生成不完整文件。');
 return result;
 } finally { clearTimeout(timer); input.signal?.removeEventListener('abort',cancel); }
}

export function serializeNodeTranscript(value: NodeTranscriptExport, format: NodeTranscriptFormat) {
 let content: string;
 if (format === 'json') content = JSON.stringify(value,null,2) + '\n';
 else if (format === 'markdown') {
  const literal = (source: string) => { let longest=2;for(const match of source.matchAll(/`+/g))longest=Math.max(longest,match[0].length);const fence='`'.repeat(longest+1); return `${fence}text\n${source}\n${fence}`; };
  content = '# 已保存对话消息\n\n' + literal(value.conversation.title || value.conversation.targetTitle) + '\n\n## 覆盖说明\n\n' + literal(JSON.stringify(value.manifest,null,2)) + '\n\n' + value.turns.map(turn => `## 顺序 ${turn.historyOrder}\n\n${literal(JSON.stringify({id:turn.id,...(turn.run?{run:turn.run}:{})}))}\n\n` + turn.messages.map(message=>`### ${message.role==='user'?'用户':'助手'}${message.source==='legacy'?' · 旧版作者未知':message.source==='client_notice'?' · 客户端提示':''}\n\n${message.status?literal(JSON.stringify({status:message.status}))+'\n\n':''}${literal(message.text)}`).join('\n\n')).join('\n\n') + '\n';
 } else throw new Error('请选择 JSON 或 Markdown 导出。');
 if (new TextEncoder().encode(content).byteLength > MAX_BYTES) throw new Error('导出文件超过单次大小，没有生成不完整文件。');
 return { filename: `conversation-${value.conversation.id}.${format === 'json' ? 'json':'md'}`, type: format === 'json'?'application/json;charset=utf-8':'text/markdown;charset=utf-8', content };
}

export function downloadNodeTranscript(file: ReturnType<typeof serializeNodeTranscript>) {
 const url = URL.createObjectURL(new Blob([file.content],{type:file.type})), link=document.createElement('a');
 try { link.href=url; link.download=file.filename; link.rel='noopener'; document.body.append(link); link.click(); }
 finally { link.remove(); setTimeout(()=>URL.revokeObjectURL(url),1000); }
}

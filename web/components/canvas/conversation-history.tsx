"use client";

import { useEffect, useRef, useState } from 'react';
import { Clock3, LoaderCircle, Search } from 'lucide-react';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import type { ChatTurn, ConversationEntry } from '@/lib/studio';
import { ConversationDraftStatus, type ConversationDraftStatusProps } from './conversation-draft-status';
import './conversation-history.css';

export type NodeConversationMessage = ChatTurn & { id?: string; source?: 'model' | 'client_notice' | 'legacy'; status?: string; runId?: string };
type HistoryCallback = () => void | Promise<void>;
export type NodeConversationHistoryControls = {
 draft?: ConversationDraftStatusProps;
 loading?: boolean; error?: string | null; loadingOlder?: boolean; olderError?: string | null; hasOlder?: boolean;
 onLoadOlder?: HistoryCallback; onRefresh?: HistoryCallback; legacyAvailable?: boolean; onImportLegacy?: HistoryCallback; importing?: boolean;
 coverage?: 'complete' | 'legacy_partial'; threadsLoading?: boolean; threadsError?: string | null; hasMoreThreads?: boolean;
 onMoreThreads?: HistoryCallback; onRefreshThreads?: HistoryCallback; readOnlyReason?: string | null;
};

export function ConversationRecordControls({ history, onLoadOlder }: { history?: NodeConversationHistoryControls; onLoadOlder?: HistoryCallback }) {
 if (!history) return null;
 const refresh = () => { void Promise.resolve(history.onRefresh?.()).catch(() => undefined); };
 return <div className="node-conversation-record-controls">
  {history.draft && <ConversationDraftStatus {...history.draft} />}
  {history.loading && <p role="status"><LoaderCircle size={13} className="animate-spin" />正在读取原对话…</p>}
  {history.coverage === 'legacy_partial' && <p className="node-conversation-coverage">旧版记录可能不完整，早期缺失内容无法还原。作者未知的记录已单独标明。</p>}
  {history.readOnlyReason && <p role="status">{history.readOnlyReason}</p>}
  {history.error && <p role="alert">{history.error}</p>}
  <div className="node-conversation-record-actions">
   {history.hasOlder && <button type="button" disabled={history.loading || history.loadingOlder} onClick={() => { void Promise.resolve((onLoadOlder ?? history.onLoadOlder)?.()).catch(() => undefined); }}>{history.loadingOlder ? '正在读取更早记录…' : '查看更早记录'}</button>}
   {history.onRefresh && <button type="button" disabled={history.loading || history.importing} onClick={refresh}>重新读取</button>}
   {history.legacyAvailable && history.onImportLegacy && <button type="button" disabled={history.importing || history.loading} onClick={() => { void Promise.resolve(history.onImportLegacy?.()).catch(() => undefined); }}>{history.importing ? '正在保存旧版记录…' : '保存并读取旧版记录'}</button>}
  </div>
  {history.olderError && <p role="alert">{history.olderError}</p>}
 </div>;
}

export function ConversationMessageOrigin({ message, onReadRun }: { message: NodeConversationMessage; onReadRun?: (runId: string) => void | Promise<void> }) {
 const states: Record<string, string> = { queued: '排队中', running: '正在处理', failed: '本轮未完成', cancelled: '已停止', interrupted: '处理已中断', waiting_external: '原结果待核对', paused: '已暂停', waiting_input: '等待补充', waiting_approval: '等待审阅' };
 const source = message.source === 'client_notice' ? '客户端提示' : message.source === 'legacy' ? '旧版记录 · 作者未知' : null;
 const status = message.status && message.status !== 'succeeded' ? states[message.status] ?? message.status : null;
 const readable = message.source === 'model' && message.role === 'agent' && message.runId && onReadRun;
 return source || status || readable ? <div className="node-conversation-message-meta">{source && <span>{source}</span>}{status && <span>{status}</span>}{readable && <button type="button" onClick={() => { void Promise.resolve().then(() => onReadRun?.(message.runId!)).catch(() => undefined); }}>查看原任务</button>}</div> : null;
}

/** A removed source has its own transcript; a canvas selection supplies no context or actions. */
export function ReadOnlyNodeConversation({ title, kind, messages, history, entries, activeId, scriptId, blockedCardIds, onSelect, onReadRun }: {
 title: string; kind: string; messages: NodeConversationMessage[]; history: NodeConversationHistoryControls;
 entries: ConversationEntry[]; activeId: string; scriptId: string; blockedCardIds: string[];
 onSelect: (id: string) => boolean | Promise<boolean>; onReadRun?: (runId: string) => void | Promise<void>;
}) {
 const labels: Record<string, string> = { script: '剧本', actor: '角色', character: '角色', scene: '场景', shot: '镜头', reference: '参考' };
 return <section className="node-conversation-readonly" aria-label="原节点只读对话">
  <header><div><small>{labels[kind] ?? '原节点'} · 历史记录</small><h2>{title || '原节点'}</h2></div><ConversationHistory entries={entries} activeId={activeId} scriptId={scriptId} blockedCardIds={blockedCardIds} onSelect={onSelect} history={history} /></header>
  <ConversationRecordControls history={history} />
  <div className="node-conversation-readonly-messages">{messages.map((message, index) => <article key={message.id ?? index} data-message-id={message.id}><small>{message.role === 'user' ? '你' : '助手'}</small><ConversationMessageOrigin message={message} onReadRun={onReadRun} /><p>{message.text}</p></article>)}</div>
  {history.draft?.snapshot.text && <details><summary>本话题未发送的本机草稿</summary><pre>{history.draft.snapshot.text}</pre></details>}
 </section>;
}

type Props = {
 entries: ConversationEntry[];
 activeId: string;
 scriptId: string;
 blockedCardIds: string[];
 onSelect: (id: string) => boolean | Promise<boolean>;
 history?: NodeConversationHistoryControls;
};

export function ConversationHistory({ entries, activeId, scriptId, blockedCardIds, onSelect, history }: Props) {
 const [open, setOpen] = useState(false);
 const [query, setQuery] = useState('');
 const [selecting, setSelecting] = useState<string | null>(null);
 const [selectionError, setSelectionError] = useState('');
 const selectionVersion = useRef(0);
 const searchInput = useRef<HTMLInputElement>(null);
 useEffect(() => {
  if (!open) return;
  const frame = requestAnimationFrame(() => searchInput.current?.focus());
  return () => cancelAnimationFrame(frame);
 }, [open]);
 const search = query.trim().toLocaleLowerCase();
 const matches = entries.filter(entry => !search || entry.title.toLocaleLowerCase().includes(search));
 async function select(entryId: string) {
  const version = ++selectionVersion.current;
  setSelecting(entryId); setSelectionError('');
  try { if (await onSelect(entryId) && version === selectionVersion.current) setOpen(false); }
  catch { if (version === selectionVersion.current) setSelectionError('这次对话未能读取，请重试。'); }
  finally { if (version === selectionVersion.current) setSelecting(null); }
 }
 return <Popover open={open} onOpenChange={value => { selectionVersion.current++; setSelecting(null); setSelectionError(''); setOpen(value); setQuery(''); }}>
  <PopoverTrigger asChild><button type="button" className="workspace-history-trigger" aria-label="历史对话" title="历史对话"><Clock3 size={16} /></button></PopoverTrigger>
  <PopoverContent className="canvas-surface workspace-history" align="end" sideOffset={10} collisionPadding={12} aria-label="历史对话" onOpenAutoFocus={event => { event.preventDefault(); searchInput.current?.focus(); }} onKeyDown={event => event.stopPropagation()}>
   <h2>历史对话</h2>
   <label className="workspace-history-search"><Search size={21} aria-hidden="true" /><input ref={searchInput} data-voice-ignore type="search" aria-label="搜索已载入的对话标题" placeholder="搜索已载入的对话标题" value={query} onChange={event => setQuery(event.target.value)} /></label>
   <p className="workspace-history-scope">仅筛选已载入的对话标题</p>
   {history?.threadsLoading && <p className="workspace-history-feedback" role="status">正在读取对话列表…</p>}
   {(selectionError || history?.threadsError) && <p className="workspace-history-feedback" role="alert">{selectionError || history?.threadsError}</p>}
   <div className="workspace-history-list" role="list" aria-label="对话列表">
    {matches.map(entry => <div role="listitem" key={entry.id}><button type="button" className="workspace-history-item" aria-current={entry.id === activeId ? 'true' : undefined} disabled={!!selecting || blockedCardIds.includes(entry.cardId)} title={blockedCardIds.includes(entry.cardId) ? '这个节点正在回复，完成后可切换对话' : entry.title} onClick={() => { void select(entry.id); }}>
     <span className="workspace-history-name"><span>{entry.title}</span>{entry.cardId === scriptId && <small>剧本</small>}</span>
     {entry.updatedAt && <time dateTime={new Date(entry.updatedAt).toISOString()} title={new Date(entry.updatedAt).toLocaleString('zh-CN')}>{new Date(entry.updatedAt).getMonth() + 1}/{new Date(entry.updatedAt).getDate()}</time>}
    </button></div>)}
    {matches.length === 0 && !history?.threadsLoading && !history?.threadsError && <p className="workspace-history-empty" role="status">{search ? '已载入的标题中没有找到相关对话' : '还没有历史对话，聊几句就会留在这里'}</p>}
   </div>
   {history && <div className="workspace-history-footer">{history.hasMoreThreads && <button type="button" disabled={history.threadsLoading || !!selecting} onClick={() => { void Promise.resolve(history.onMoreThreads?.()).catch(() => undefined); }}>{history.threadsLoading ? '正在读取…' : '加载更多对话'}</button>}{(history.onRefreshThreads || history.onRefresh) && <button type="button" disabled={history.threadsLoading || !!selecting} onClick={() => { void Promise.resolve((history.onRefreshThreads ?? history.onRefresh)?.()).catch(() => undefined); }}>重新读取列表</button>}</div>}
  </PopoverContent>
 </Popover>;
}

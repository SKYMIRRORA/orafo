"use client";

import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Clock3, LoaderCircle, Search } from 'lucide-react';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import type { ChatTurn, ConversationEntry } from '@/lib/studio';
import type { NodeConversationTurn } from '@/lib/orafo/node-conversation-history';
import { buildTrajectoryView, filterTrajectoryView, modalityLabel, runStateLabel, trajectoryFilterOptions, type TrajectoryEnrichment, type TrajectoryFilter,
  trajectoryFocusState} from '@/lib/orafo/node-conversation-views';
import { fetchRunAttempts, fetchRunEvents, mergeTrajectoryEvents, subscribeRunEvents } from '@/lib/orafo/node-trajectory-harness';
import { TERMINAL_STATES } from '@/lib/orafo/runtime';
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
 searchQuery?: string; resultQuery?: string; onSearchThreads?: (query: string) => void | Promise<void>;
 searchUnavailableReason?: string | null;
 exportKey?: string;
 exportActive?: boolean; exportHostKey?: string;
 onExport?: (format: 'json' | 'markdown', isCurrent: () => boolean, signal: AbortSignal) => Promise<void>;
 archiveSupported?:boolean; archivedList?:boolean; resultArchivedList?:boolean;
 onArchiveFilter?:(archived:boolean)=>void|Promise<void>;
 threadArchiveStates?:Record<string,{archived:boolean;canChange:boolean}>;
 archiveSelection?:{threadId:string;archived:boolean;canChange:boolean};
 archivePending?:{threadId:string;operationId:string;archived:boolean}|null;
 archiveBusy?:boolean;archiveError?:string|null;archiveNotice?:string|null;
 onSetThreadArchived?:(threadId:string,archived:boolean,isCurrent:()=>boolean)=>Promise<void>;
 onRecoverArchive?:(isCurrent:()=>boolean)=>Promise<void>;
};

function ArchiveThreadAction({history,threadId,archived,canChange,active=true,hostKey='current',compact=false}:{history:NodeConversationHistoryControls;threadId:string;archived:boolean;canChange:boolean;active?:boolean;hostKey?:string;compact?:boolean}){
 const root=useRef<HTMLButtonElement>(null),generation=useRef(0),binding=useRef({threadId,active,hostKey});
 if(binding.current.threadId!==threadId||binding.current.active!==active||binding.current.hostKey!==hostKey){binding.current={threadId,active,hostKey};generation.current++;}
 useEffect(()=>()=>{generation.current++;},[]);
 if(!history.onSetThreadArchived)return null;
 const run=async()=>{const epoch=generation.current,current=()=>generation.current===epoch&&binding.current.active&&binding.current.threadId===threadId&&root.current?.isConnected===true;try{await history.onSetThreadArchived!(threadId,!archived,current);}catch{/* current client owns the scoped error; draft and original ID remain */}};
 return <button ref={root} type="button" className={compact?'workspace-history-archive-action skill-try':undefined} aria-label={compact?`${archived?'恢复':'归档'}话题 ${threadId}`:undefined} disabled={!active||!canChange||history.archiveBusy||!!history.archivePending} onClick={()=>{void run();}}>{archived?compact?'恢复':'恢复话题':compact?'归档':'归档话题'}</button>;
}
function ArchiveOperationStatus({history,active=true,hostKey='current'}:{history:NodeConversationHistoryControls;active?:boolean;hostKey?:string}){
 const root=useRef<HTMLDivElement>(null),generation=useRef(0),binding=useRef({active,hostKey});
 if(binding.current.active!==active||binding.current.hostKey!==hostKey){binding.current={active,hostKey};generation.current++;}
 useEffect(()=>()=>{generation.current++;},[]);
 if(!history.archiveSupported&&!history.archivePending)return null;
 const recover=async()=>{const epoch=generation.current,current=()=>generation.current===epoch&&binding.current.active&&root.current?.isConnected===true;try{await history.onRecoverArchive?.(current);}catch{/* preserve pending; the client supplies a scope-bound explanation */}};
 return <div ref={root} className="node-conversation-archive-status">
  {history.archivePending&&<section aria-label="原话题收纳操作"><p>原{history.archivePending.archived?'归档':'恢复'}操作尚待核对，只查询原编号，不会重新发送。</p><p>原编号 {history.archivePending.operationId}</p><button type="button" disabled={!active||history.archiveBusy} onClick={()=>{void recover();}}>查询原收纳操作</button></section>}
  {history.archiveError&&<p role="alert">{history.archiveError}</p>}{history.archiveNotice&&<p role="status">{history.archiveNotice}</p>}
 </div>;
}

const quietDraftStatuses = new Set(['saved', 'local', 'syncing', 'loading', 'disabled']);
function draftIsQuiet(draft: ConversationDraftStatusProps | undefined) {
 if (!draft) return true;
 const { snapshot, server } = draft;
 if (snapshot.error || snapshot.alternatives.length || snapshot.sourceChanged) return false;
 if ((snapshot.text || server?.text || '').trim()) return false;
 if (server?.error || server?.conflict) return false;
 return !server || quietDraftStatuses.has(server.status);
}
export function ConversationRecordControls({ history, onLoadOlder }: { history?: NodeConversationHistoryControls; onLoadOlder?: HistoryCallback }) {
 const exportRoot=useRef<HTMLDivElement>(null),exportVersion=useRef(0),exportKey=useRef(history?.exportKey);
 const exportController=useRef<AbortController|null>(null);
 const active=history?.exportActive!==false,hostKey=history?.exportHostKey??'current-host';
 const owner=useRef({active,hostKey,epoch:0});
 if(owner.current.active!==active||owner.current.hostKey!==hostKey)owner.current={active,hostKey,epoch:owner.current.epoch+1};
 const [exporting,setExporting]=useState<'json'|'markdown'|null>(null),[exportError,setExportError]=useState(''),[exportNotice,setExportNotice]=useState('');
 exportKey.current=history?.exportKey;
 useLayoutEffect(()=>{exportVersion.current++;exportController.current?.abort();exportController.current=null;setExporting(null);setExportError('');setExportNotice('');},[history?.exportKey,active,hostKey]);
 useEffect(()=>()=>{exportVersion.current++;exportController.current?.abort();exportController.current=null;},[]);
 if (!history) return null;
 const quiet = draftIsQuiet(history.draft);
 const showRefresh = !!history.onRefresh && (!quiet || !!history.error || !!history.olderError || !!history.hasOlder || !!history.readOnlyReason || history.coverage === 'legacy_partial');
 const idle = quiet && !showRefresh && !history.loading && !history.loadingOlder && !history.error && !history.olderError && !history.hasOlder && !history.readOnlyReason && history.coverage !== 'legacy_partial' && !history.legacyAvailable && !history.onExport && !history.archiveSelection && !history.archivePending && !history.archiveError && !history.archiveNotice;
 if (idle) return null;
 const exportMessages=async(format:'json'|'markdown')=>{
  if(!history.onExport||!history.exportKey||exporting||!active)return;
  const version=++exportVersion.current,key=history.exportKey,epoch=owner.current.epoch,controller=new AbortController();exportController.current=controller;
  const current=()=>!controller.signal.aborted&&owner.current.active&&owner.current.epoch===epoch&&version===exportVersion.current&&key===exportKey.current&&exportRoot.current?.isConnected===true;
  setExporting(format);setExportError('');setExportNotice('');
  try{await history.onExport(format,current,controller.signal);if(current())setExportNotice('文件已准备，请查看浏览器下载；未发送草稿和媒体原件未包含。');}
  catch{if(current())setExportError('本次导出未完成，没有生成完整文件。当前对话和草稿保留，请重新核对后再试。');}
  finally{if(current())setExporting(null);if(exportController.current===controller)exportController.current=null;}
 };
 const refresh = () => { void Promise.resolve(history.onRefresh?.()).catch(() => undefined); };
 return <div ref={exportRoot} className="node-conversation-record-controls">
  {history.draft && !quiet && <ConversationDraftStatus {...history.draft} />}
  {history.loading && <p role="status"><LoaderCircle size={13} className="animate-spin" />正在读取原对话…</p>}
  {history.coverage === 'legacy_partial' && <p className="node-conversation-coverage">旧版记录可能不完整，早期缺失内容无法还原。作者未知的记录已单独标明。</p>}
  {history.readOnlyReason && <p role="status">{history.readOnlyReason}</p>}
  {history.error && <p role="alert">{history.error}</p>}
  <div className="node-conversation-record-actions">
   {history.hasOlder && <button type="button" disabled={history.loading || history.loadingOlder} onClick={() => { void Promise.resolve((onLoadOlder ?? history.onLoadOlder)?.()).catch(() => undefined); }}>{history.loadingOlder ? '正在读取更早记录…' : '查看更早记录'}</button>}
   {showRefresh && <button type="button" disabled={history.loading || history.importing} onClick={refresh}>重新读取</button>}
   {history.legacyAvailable && history.onImportLegacy && <button type="button" disabled={history.importing || history.loading} onClick={() => { void Promise.resolve(history.onImportLegacy?.()).catch(() => undefined); }}>{history.importing ? '正在保存旧版记录…' : '保存并读取旧版记录'}</button>}
   {history.onExport&&<><button type="button" disabled={!history.exportKey||history.loading||history.importing||!!exporting} onClick={()=>{void exportMessages('json');}}>{exporting==='json'?'正在核对导出…':'导出消息 JSON'}</button><button type="button" disabled={!history.exportKey||history.loading||history.importing||!!exporting} onClick={()=>{void exportMessages('markdown');}}>{exporting==='markdown'?'正在核对导出…':'导出消息 Markdown'}</button></>}
   {history.archiveSelection&&<ArchiveThreadAction history={history} {...history.archiveSelection} active={active} hostKey={hostKey}/>}
  </div>
  {history.archiveSelection&&<p className="node-conversation-export-scope">归档只收起活跃列表，消息与原任务继续保留；运行中的任务不会取消。打开归档只读取，恢复后才可继续发送。</p>}
  <ArchiveOperationStatus history={history} active={active} hostKey={hostKey}/>
  {history.onExport&&<p className="node-conversation-export-scope">仅当前话题已保存的消息，文件内含覆盖说明与原任务编号；不含未发草稿、媒体原件及隐藏工具正文。</p>}
  {exportError&&<p role="alert">{exportError}</p>}{exportNotice&&<p role="status">{exportNotice}</p>}
  {history.olderError && <p role="alert">{history.olderError}</p>}
 </div>;
}

export function ConversationMessageOrigin({ message, onReadRun, onShowNodeRecord }: { message: NodeConversationMessage; onReadRun?: (runId: string) => void | Promise<void>; onShowNodeRecord?: (runId: string) => void }) {
 const states: Record<string, string> = { queued: '排队中', running: '正在处理', failed: '本轮未完成', cancelled: '已停止', interrupted: '处理已中断', waiting_external: '原结果待核对', paused: '已暂停', waiting_input: '等待补充', waiting_approval: '等待审阅' };
 const source = message.source === 'client_notice' ? '客户端提示' : message.source === 'legacy' ? '旧版记录 · 作者未知' : null;
 const status = message.status && message.status !== 'succeeded' ? states[message.status] ?? message.status : null;
 const open = onShowNodeRecord ?? onReadRun;
 const readable = message.source === 'model' && message.role === 'agent' && message.runId && open;
 return source || status || readable ? <div className="node-conversation-message-meta">{source && <span>{source}</span>}{status && <span>{status}</span>}{readable && <button type="button" className="node-record-chip" onClick={() => { void Promise.resolve().then(() => open?.(message.runId!)).catch(() => undefined); }}>节点记录</button>}</div> : null;
}

export type NodeRecordView = 'chat' | 'nodes';

export function NodeConversationViewTabs({ value, onChange }: { value: NodeRecordView; onChange: (value: NodeRecordView) => void }) {
 return <div role="tablist" aria-label="对话记录与节点记录" className="node-record-tabs">
  <button type="button" role="tab" aria-selected={value === 'chat'} onClick={() => onChange('chat')}>对话记录</button>
  <button type="button" role="tab" aria-selected={value === 'nodes'} onClick={() => onChange('nodes')}>节点记录</button>
 </div>;
}

function formatTrajectoryTime(value: string) {
 const date = new Date(value);
 if (Number.isNaN(date.getTime())) return '';
 return `${date.getMonth() + 1}/${date.getDate()} ${String(date.getHours()).padStart(2, '0')}:${String(date.getMinutes()).padStart(2, '0')}`;
}

export function NodeTrajectoryList({ turns, focusRunId, onReadRun, onFocusRun, onShowChat }: {
 turns?: NodeConversationTurn[] | null;
 focusRunId?: string | null;
 onReadRun?: (runId: string) => void | Promise<void>;
 onFocusRun?: (runId: string | null) => void;
 onShowChat?: (runId: string) => void;
}) {
 const [enrichment, setEnrichment] = useState<TrajectoryEnrichment>({});
 const [enrichStatus, setEnrichStatus] = useState<Record<string, 'loading' | 'ready' | 'error'>>({});
 const [liveStatus, setLiveStatus] = useState<Record<string, 'connecting' | 'open' | 'reconnecting' | 'closed'>>({});
 const enrichmentRef = useRef(enrichment);
 enrichmentRef.current = enrichment;
 const rows = buildTrajectoryView(turns, enrichment);
 const options = trajectoryFilterOptions(rows);
 const [filter, setFilter] = useState<TrajectoryFilter>({});
 const [expanded, setExpanded] = useState<Record<string, boolean>>({});
 const filtered = filterTrajectoryView(rows, filter);
 const focusRef = useRef<HTMLElement | null>(null);
 useEffect(() => {
  if (!focusRunId || !focusRef.current) return;
  focusRef.current.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
 }, [focusRunId, filtered.length]);
 const rowKeys = rows.map(row => row.key).join('|');
 useEffect(() => {
  if (!focusRunId) return;
  const match = rows.find(row => row.runId === focusRunId);
  if (match) setExpanded(prev => (prev[match.key] ? prev : { ...prev, [match.key]: true }));
 }, [focusRunId, rowKeys]);

 const loadEnrichment = (runId: string, force = false) => {
  if (!runId || (!force && (enrichStatus[runId] === 'loading' || enrichStatus[runId] === 'ready'))) return;
  setEnrichStatus(prev => ({ ...prev, [runId]: 'loading' }));
  void Promise.allSettled([fetchRunAttempts(runId), fetchRunEvents(runId)]).then(([attemptsResult, eventsResult]) => {
   const attempts = attemptsResult.status === 'fulfilled' ? attemptsResult.value : [];
   const events = eventsResult.status === 'fulfilled' ? eventsResult.value : [];
   setEnrichment(prev => ({
    attemptsByRunId: { ...(prev.attemptsByRunId ?? {}), [runId]: attempts },
    eventsByRunId: {
     ...(prev.eventsByRunId ?? {}),
     [runId]: mergeTrajectoryEvents(prev.eventsByRunId?.[runId] ?? [], events),
    },
   }));
   setEnrichStatus(prev => ({
    ...prev,
    [runId]: attemptsResult.status === 'rejected' && eventsResult.status === 'rejected' ? 'error' : 'ready',
   }));
  });
 };

 const expandedOpen = Object.keys(expanded).filter(key => expanded[key]).join('|');
 useEffect(() => {
  for (const row of rows) {
   if (!row.runId || row.kind !== 'run') continue;
   if (!(expanded[row.key] || (focusRunId && row.runId === focusRunId))) continue;
   loadEnrichment(row.runId);
  }
  // eslint-disable-next-line react-hooks/exhaustive-deps -- intentional: open rows + focus only
 }, [rowKeys, expandedOpen, focusRunId]);

 const liveRunKey = rows
  .filter(row => {
   if (!row.runId || row.kind !== 'run') return false;
   const inFlight = !!row.status && !(TERMINAL_STATES as readonly string[]).includes(row.status);
   const open = !!expanded[row.key] || (!!focusRunId && row.runId === focusRunId);
   return inFlight || open;
  })
  .map(row => row.runId!)
  .sort()
  .join('|');

 useEffect(() => {
  if (!liveRunKey) return;
  const runIds = liveRunKey.split('|').filter(Boolean);
  const stops: Array<() => void> = [];
  for (const runId of runIds) {
   loadEnrichment(runId);
   const after = enrichmentRef.current.eventsByRunId?.[runId]?.at(-1)?.seq ?? 0;
   const stop = subscribeRunEvents(runId, {
    after,
    onStatus: status => setLiveStatus(prev => (prev[runId] === status ? prev : { ...prev, [runId]: status })),
    onEvents: batch => {
     setEnrichment(prev => ({
      ...prev,
      eventsByRunId: {
       ...(prev.eventsByRunId ?? {}),
       [runId]: mergeTrajectoryEvents(prev.eventsByRunId?.[runId] ?? [], batch),
      },
     }));
     setEnrichStatus(prev => (prev[runId] === 'ready' ? prev : { ...prev, [runId]: 'ready' }));
     if (batch.some(event => event.eventType.startsWith('attempt.') || event.eventType.startsWith('tool.') || event.eventType.startsWith('step.') || event.eventType.startsWith('run.'))) {
      void fetchRunAttempts(runId).then(attempts => {
       setEnrichment(prev => ({
        ...prev,
        attemptsByRunId: { ...(prev.attemptsByRunId ?? {}), [runId]: attempts },
       }));
      }).catch(() => undefined);
     }
    },
   });
   stops.push(stop);
  }
  return () => { for (const stop of stops) stop(); };
  // eslint-disable-next-line react-hooks/exhaustive-deps -- subscribe set membership only
 }, [liveRunKey]);

 const hasFilters = !!(filter.state || filter.modality || filter.kind || filter.query?.trim() || filter.nodeId || filter.threadId);
 const focusState = trajectoryFocusState(rows, filtered, focusRunId);
 useEffect(() => {
  if (focusState !== 'missing' || !focusRunId) return;
  onFocusRun?.(null);
 }, [focusState, focusRunId, onFocusRun]);
 const setPart = (part: Partial<TrajectoryFilter>) => setFilter(prev => ({ ...prev, ...part }));
 return <div className="node-trajectory-panel">
  {Object.values(liveStatus).some(status => status === 'connecting' || status === 'reconnecting') && <p className="node-trajectory-sse-banner" role="status">实时事件流连接中…若长时间停在 pending，请确认本机 SSE（.local\sse-bin）与 API 已启动，或稍后展开节点记录重试。</p>}
  {Object.values(liveStatus).some(status => status === 'closed') && Object.values(liveStatus).every(status => status === 'closed') && rows.some(row => row.runId && row.status && !['succeeded','failed','cancelled'].includes(row.status)) && <p className="node-trajectory-sse-banner" role="status">实时事件流已断开。任务状态可能滞后；可展开节点记录重新读取，或检查本机 API/SSE 进程。</p>}
  {rows.length > 0 && <div className="node-trajectory-filters" aria-label="节点记录筛选">
   <label className="node-trajectory-filter"><span>状态</span><select aria-label="按状态筛选" value={filter.state ?? ''} onChange={event => setPart({ state: event.target.value || undefined })}><option value="">全部状态</option>{options.states.map(state => <option key={state} value={state}>{runStateLabel(state) || state}</option>)}</select></label>
   <label className="node-trajectory-filter"><span>模态</span><select aria-label="按模态筛选" value={filter.modality ?? ''} onChange={event => setPart({ modality: event.target.value || undefined })}><option value="">全部模态</option>{options.modalities.map(modality => <option key={modality} value={modality}>{modalityLabel(modality) || modality}</option>)}</select></label>
   <label className="node-trajectory-filter"><span>类型</span><select aria-label="按类型筛选" value={filter.kind ?? ''} onChange={event => setPart({ kind: (event.target.value || undefined) as TrajectoryFilter['kind'] })}><option value="">全部类型</option>{options.kinds.map(kind => <option key={kind} value={kind}>{kind === 'run' ? '运行' : kind === 'notice' ? '提示' : '旧版'}</option>)}</select></label>
   {options.nodes.length > 1 && <label className="node-trajectory-filter"><span>节点</span><select aria-label="按节点筛选" value={filter.nodeId ?? ''} onChange={event => setPart({ nodeId: event.target.value || undefined })}><option value="">全部节点</option>{options.nodes.map(nodeId => <option key={nodeId} value={nodeId}>{nodeId.slice(0, 8)}</option>)}</select></label>}
   {options.threads.length > 1 && <label className="node-trajectory-filter"><span>话题</span><select aria-label="按话题筛选" value={filter.threadId ?? ''} onChange={event => setPart({ threadId: event.target.value || undefined })}><option value="">全部话题</option>{options.threads.map(threadId => <option key={threadId} value={threadId}>{threadId.slice(0, 8)}</option>)}</select></label>}
   <label className="node-trajectory-filter is-search"><span>搜索</span><input type="search" aria-label="搜索节点记录" placeholder="步骤、工具、输入输出、原因" value={filter.query ?? ''} onChange={event => setPart({ query: event.target.value })} /></label>
   {hasFilters && <button type="button" className="node-trajectory-filter-clear" onClick={() => setFilter({})}>清除筛选</button>}
  </div>}
  {focusState === 'filtered' && <p className="node-trajectory-focus-note" role="status">焦点运行被当前筛选隐藏。<button type="button" className="node-trajectory-filter-clear" onClick={() => setFilter({})}>清除筛选</button></p>}
  {focusState === 'missing' && <p className="node-trajectory-focus-note" role="status">焦点运行不在本话题轨迹中。</p>}
  {!rows.length ? <p className="node-trajectory-empty" role="status">本话题暂无节点运行记录。发送后，步骤会按轨迹列在这里。</p>
   : !filtered.length ? <p className="node-trajectory-empty" role="status">没有匹配当前筛选的节点记录。</p>
   : <div className="node-trajectory-list" role="list" aria-label="节点记录">
  {filtered.map(row => {
   const focused = !!(focusRunId && row.runId && row.runId === focusRunId);
   const open = !!expanded[row.key] || focused;
   const childCount = row.children.length;
   const status = row.runId ? enrichStatus[row.runId] : undefined;
   return <article key={row.key} role="listitem" className={`node-trajectory-row${focused ? ' is-focused' : ''}${open ? ' is-expanded' : ''}`} data-trajectory-key={row.key} ref={focused ? (node => { focusRef.current = node; }) : undefined}>
    <button type="button" className="node-trajectory-main" aria-pressed={focused} onClick={() => {
     if (row.runId) {
      onFocusRun?.(row.runId);
      loadEnrichment(row.runId);
     }
     setExpanded(prev => ({ ...prev, [row.key]: !open }));
    }}>
     <div className="node-trajectory-copy">
      <strong>{row.title}</strong>
      <small>{row.summary}</small>
      <div className="node-trajectory-meta">
       {row.statusLabel && <span data-status={row.status || row.kind}>{row.statusLabel}</span>}
       {row.modalityLabel && <span data-modality={row.modality}>{row.modalityLabel}</span>}
       {row.latencyLabel && <span data-latency="">{row.latencyLabel}</span>}
       {typeof row.step === 'number' && <span>步骤 {row.step}</span>}
       <time dateTime={row.createdAt}>{formatTrajectoryTime(row.createdAt)}</time>
       {childCount > 0 && <span className="node-trajectory-child-count">{open ? '收起' : '展开'} {childCount} 项</span>}
       {row.runId && liveStatus[row.runId] && <span data-live={liveStatus[row.runId]} className="node-trajectory-live" aria-label="实时事件流">{liveStatus[row.runId] === 'closed' ? 'offline' : `live ${liveStatus[row.runId]}`}</span>}
      </div>
     </div>
    </button>
    <div className="node-trajectory-actions">
     {row.runId && onShowChat && <button type="button" className="node-trajectory-chat" onClick={() => onShowChat(row.runId!)}>对话</button>}
     {row.runId && onReadRun && <button type="button" className="node-trajectory-proof" onClick={() => { void Promise.resolve(onReadRun(row.runId!)).catch(() => undefined); }}>查看证明</button>}
    </div>
    {open && (childCount > 0 || status === 'loading' || status === 'error') && <ul className="node-trajectory-children" aria-label="步骤与工具轨迹">
     {row.children.map(child => <li key={child.key} data-child-kind={child.kind}><strong>{child.title}</strong><span>{child.summary}</span>{child.statusLabel && <em>{child.statusLabel}</em>}{child.latencyLabel && <em data-latency="">{child.latencyLabel}</em>}{child.error && <em className="is-error">{child.error}</em>}</li>)}
     {status === 'loading' && <li data-child-kind="event"><strong>正在读取尝试与事件</strong><span>折叠原运行的 attempts / events</span></li>}
     {status === 'error' && childCount === 0 && <li data-child-kind="event"><strong>补充轨迹暂不可读</strong><span>已保留页面上的字段摘要；可稍后展开重试</span></li>}
     {row.runId && (liveStatus[row.runId] === 'connecting' || liveStatus[row.runId] === 'reconnecting') && <li data-child-kind="event" data-live={liveStatus[row.runId]}><strong>连接实时事件流</strong><span>GET /runtime/runs/.../events SSE</span></li>}
    </ul>}
   </article>;
  })}
 </div>}
 </div>;
}

export type NodeFocusRunRequest = { id: string; runId: string; view?: NodeRecordView };

export function useNodeRecordView(activeConversationId?: string, focusRequest?: NodeFocusRunRequest | null) {
 const [view, setView] = useState<NodeRecordView>('chat');
 const [focusRunId, setFocusRunId] = useState<string | null>(null);
 useEffect(() => { setView('chat'); setFocusRunId(null); }, [activeConversationId]);
 useEffect(() => {
  if (!focusRequest?.runId) return;
  setFocusRunId(focusRequest.runId);
  setView(focusRequest.view ?? 'nodes');
 }, [focusRequest?.id, focusRequest?.runId, focusRequest?.view]);
 const showNodeRecord = (runId: string) => { setFocusRunId(runId); setView('nodes'); };
 const showChatRecord = (runId: string) => { setFocusRunId(runId); setView('chat'); };
 const focusRun = (runId: string | null) => { setFocusRunId(runId); };
 return { view, setView, focusRunId, showNodeRecord, showChatRecord, focusRun };
}

const KIND_MARK: Record<string, string> = { script: '剧', actor: '角', character: '角', scene: '场', shot: '镜', reference: '参', legacy: '旧' };

function threadTags(entry: ConversationEntry, history?: NodeConversationHistoryControls) {
 const tags: string[] = [];
 if (entry.id.startsWith('legacy:')) tags.push('旧版');
 const archive = history?.threadArchiveStates?.[entry.id];
 if (archive?.archived || history?.resultArchivedList) tags.push('归档');
 else if (!entry.id.startsWith('legacy:')) tags.push('活跃');
 return tags;
}

function threadSummary(entry: ConversationEntry) {
 if (entry.updatedAt) {
  const date = new Date(entry.updatedAt);
  if (!Number.isNaN(date.getTime())) return date.toLocaleString('zh-CN', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' });
 }
 return entry.cardId ? '节点话题' : '话题';
}

/** A removed source has its own transcript; a canvas selection supplies no context or actions. */
export function ReadOnlyNodeConversation({ title, kind, messages, turns, history, entries, activeId, scriptId, blockedCardIds, onSelect, onReadRun, focusRunRequest }: {
 title: string; kind: string; messages: NodeConversationMessage[]; turns?: NodeConversationTurn[] | null; history: NodeConversationHistoryControls;
 entries: ConversationEntry[]; activeId: string; scriptId: string; blockedCardIds: string[];
 onSelect: (id: string) => boolean | Promise<boolean>; onReadRun?: (runId: string) => void | Promise<void>;
 focusRunRequest?: NodeFocusRunRequest | null;
}) {
 const labels: Record<string, string> = { script: '剧本', actor: '角色', character: '角色', scene: '场景', shot: '镜头', reference: '参考' };
 const { view, setView, focusRunId, showNodeRecord, showChatRecord, focusRun } = useNodeRecordView(activeId, focusRunRequest);
 return <section className="node-conversation-readonly" aria-label="原节点只读对话">
  <header><div><small>{labels[kind] ?? '原节点'} · 对话记录</small><h2>{title || '原节点'}</h2></div><ConversationHistory entries={entries} activeId={activeId} scriptId={scriptId} blockedCardIds={blockedCardIds} onSelect={onSelect} history={history} /></header>
  <ConversationRecordControls history={history} />
  <NodeConversationViewTabs value={view} onChange={setView} />
  {view === 'chat' ? <div className="node-conversation-readonly-messages" role="tabpanel" aria-label="对话记录">{messages.map((message, index) => <article key={message.id ?? index} data-message-id={message.id} className={focusRunId && message.runId === focusRunId ? 'is-focused' : undefined}><small>{message.role === 'user' ? '你' : '助手'}</small><ConversationMessageOrigin message={message} onReadRun={onReadRun} onShowNodeRecord={showNodeRecord} /><p>{message.text}</p></article>)}</div> : <div role="tabpanel" aria-label="节点记录"><NodeTrajectoryList turns={turns} focusRunId={focusRunId} onReadRun={onReadRun} onFocusRun={focusRun} onShowChat={showChatRecord} /></div>}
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
 const listOwner=useRef({open,epoch:0});if(listOwner.current.open!==open)listOwner.current={open,epoch:listOwner.current.epoch+1};
 useEffect(() => {
  if (!open) return;
  const frame = requestAnimationFrame(() => searchInput.current?.focus());
  return () => cancelAnimationFrame(frame);
 }, [open]);
 const search = query.trim().toLocaleLowerCase();
 const serverSearch = !!history?.onSearchThreads;
 const matches = (serverSearch ? entries.filter(entry => !history?.resultQuery || !entry.id.startsWith('legacy:')) : entries.filter(entry => !search || entry.title.toLocaleLowerCase().includes(search))).filter(entry=>!history?.resultArchivedList||!entry.id.startsWith('legacy:'));
 const submitSearch = (value: string) => { if (!history?.searchUnavailableReason) void Promise.resolve(history?.onSearchThreads?.(value)).catch(() => undefined); };
 async function select(entryId: string) {
  const version = ++selectionVersion.current;
  setSelecting(entryId); setSelectionError('');
  try { if (await onSelect(entryId) && version === selectionVersion.current) setOpen(false); }
  catch { if (version === selectionVersion.current) setSelectionError('这次对话未能读取，请重试。'); }
  finally { if (version === selectionVersion.current) setSelecting(null); }
 }
 return <Popover open={open} onOpenChange={value => { selectionVersion.current++; setSelecting(null); setSelectionError(''); setOpen(value); setQuery(serverSearch ? history?.searchQuery ?? '' : ''); if (value && serverSearch) submitSearch(history?.searchQuery ?? ''); }}>
  <PopoverTrigger asChild><button type="button" className="workspace-history-trigger" aria-label="对话记录" title="对话记录"><Clock3 size={16} /></button></PopoverTrigger>
  <PopoverContent className="canvas-surface workspace-history" align="end" sideOffset={10} collisionPadding={12} aria-label="对话记录" onOpenAutoFocus={event => { event.preventDefault(); searchInput.current?.focus(); }} onKeyDown={event => event.stopPropagation()}>
   <h2>对话记录</h2>
   {history?.onArchiveFilter&&<div role="tablist" aria-label="话题收纳筛选" className="workspace-history-archive-filters"><button type="button" role="tab" aria-selected={!history.archivedList} disabled={!history.archiveSupported} onClick={()=>{void Promise.resolve(history.onArchiveFilter?.(false)).catch(()=>undefined);}}>活跃话题</button><button type="button" role="tab" aria-selected={!!history.archivedList} disabled={!history.archiveSupported} onClick={()=>{void Promise.resolve(history.onArchiveFilter?.(true)).catch(()=>undefined);}}>已归档</button></div>}
   {history?.onArchiveFilter&&<p className="workspace-history-scope">{history.archivedList!==history.resultArchivedList?`本次筛选尚待读取，下方保留上次${history.resultArchivedList?'归档':'活跃'}列表。`:history.resultArchivedList?'归档列表 · 打开只读取原消息和任务。':'活跃列表 · 归档后可从“已归档”找回。'}</p>}
   <form className="workspace-history-search" onSubmit={event => { event.preventDefault(); event.stopPropagation(); if (serverSearch) submitSearch(query); }}><Search size={21} aria-hidden="true" /><input ref={searchInput} data-voice-ignore type="search" disabled={!!history?.searchUnavailableReason} aria-label={serverSearch ? '搜索对话全文' : '搜索已载入的对话标题'} placeholder={serverSearch ? '搜索原话与已保存回复' : '搜索已载入的对话标题'} value={query} onChange={event => setQuery(event.target.value)} />{serverSearch && <><button type="submit" disabled={!!selecting || !!history?.searchUnavailableReason}>搜索</button>{(query || history?.searchQuery) && <button type="button" disabled={!!selecting || !!history?.searchUnavailableReason} onClick={() => { setQuery(''); submitSearch(''); }}>清除</button>}</>}</form>
   <p className="workspace-history-scope">{serverSearch ? history?.searchQuery !== history?.resultQuery ? history?.threadsLoading ? '正在核对新的搜索条件，下方暂保留上次列表。' : '本次搜索未完成，下方保留上次列表。' : history?.resultQuery ? `当前全文搜索：${history.resultQuery} · 仅服务端本人可读历史` : '搜索服务端本人可读历史的原话和已保存回复，最多 200 字。' : '仅筛选已载入的对话标题'}</p>
   {serverSearch && entries.some(entry => entry.id.startsWith('legacy:')) && <p className="workspace-history-scope">未保存的本机旧记录不计入全文结果；清除关键词后可保存，再明确搜索。</p>}
   {history?.threadsLoading && <p className="workspace-history-feedback" role="status">正在读取对话列表…</p>}
   {(selectionError || history?.threadsError) && <p className="workspace-history-feedback" role="alert">{selectionError || history?.threadsError}</p>}
   {history?.searchUnavailableReason && <p className="workspace-history-feedback" role="alert">{history.searchUnavailableReason}</p>}
   <div className="workspace-history-list skill-capsules" role="list" aria-label="对话记录列表">
    {matches.map(entry => {
     const tags = threadTags(entry, history);
     const mark = KIND_MARK[entry.kind || (entry.id.startsWith('legacy:') ? 'legacy' : '')] || (entry.cardId === scriptId ? '剧' : '话');
     const blocked = blockedCardIds.includes(entry.cardId);
     return <div role="listitem" key={entry.id} className={`workspace-history-capsule skill-row${entry.id === activeId ? ' is-current' : ''}`}>
      <button type="button" className="skill-row-open workspace-history-item" aria-current={entry.id === activeId ? 'true' : undefined} disabled={!!selecting || blocked} title={blocked ? '这个节点正在回复，完成后可切换对话' : entry.title} onClick={() => { void select(entry.id); }}>
       <span className="skill-row-art" aria-hidden="true"><span>{mark}</span></span>
       <span className="skill-row-copy">
        <strong>{entry.title}</strong>
        <small>{threadSummary(entry)}</small>
        {!!tags.length && <span className="workspace-history-tags">{tags.map(tag => <span key={tag}>{tag}</span>)}{entry.cardId === scriptId && <span>剧本</span>}</span>}
       </span>
      </button>
      {history?.threadArchiveStates?.[entry.id] && <div className="skill-row-actions"><ArchiveThreadAction history={history} threadId={entry.id} {...history.threadArchiveStates[entry.id]} active={open&&history.archivedList===history.resultArchivedList} hostKey={String(listOwner.current.epoch)} compact/></div>}
     </div>;
    })}
    {matches.length === 0 && !history?.threadsLoading && !history?.threadsError && !history?.searchUnavailableReason && <p className="workspace-history-empty" role="status">{serverSearch ? history?.resultQuery ? '可读历史中没有找到匹配文字' : '还没有对话记录，聊几句就会留在这里' : search ? '已载入的标题中没有找到相关对话' : '还没有对话记录，聊几句就会留在这里'}</p>}
   </div>
   {history&&<ArchiveOperationStatus history={history} active={open} hostKey={String(listOwner.current.epoch)}/>}
   {history && <div className="workspace-history-footer">{history.hasMoreThreads && matches.length > 0 && <button type="button" disabled={history.threadsLoading || !!selecting} onClick={() => { void Promise.resolve(history.onMoreThreads?.()).catch(() => undefined); }}>{history.threadsLoading ? '正在读取…' : '加载更多对话'}</button>}{(history.onRefreshThreads || history.onRefresh) && <button type="button" disabled={history.threadsLoading || !!selecting} onClick={() => { void Promise.resolve((history.onRefreshThreads ?? history.onRefresh)?.()).catch(() => undefined); }}>{history.threadsError ? '重试读取列表' : '重新读取列表'}</button>}</div>}
  </PopoverContent>
 </Popover>;
}

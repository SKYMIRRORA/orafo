import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { ArrowDownToLine, ArrowUpFromLine, ArrowUpRight, Check, FileText, FolderOpen, RefreshCw, Search } from 'lucide-react';
import { useSession } from './auth-gate';
import { checkTransferProject, loadTransferHistory, readDownloadHandoffs, transferBytes, TRANSFERS_CHANGED, uploadTransferLabel, type DownloadHandoff, type TransferUpload, type TransferUploads } from '../lib/orafo/transfers';
import {libraryFileUrl} from '@/lib/orafo/media-library';
import { shownError } from '@/lib/orafo/shown-error';
import { downloadHandoffPersistenceNote, inventoryBrowserDownloadArtifacts } from '../lib/orafo/browser-download-artifact-inventory';
import type { ListLoadFailKind } from '../lib/orafo/list-load-honesty';
import { transferUploadRowHonesty, transferUploadsLoadHonesty, transferUploadsLoadHonestyFromKind } from '../lib/orafo/media-library-upload-honesty';
import './transfer-center.css';

export function UploadTransferRow({ item, onOpenProject }: { item: TransferUpload; onOpenProject: (id: string) => void }) {
  const [opening, setOpening] = useState(false);
  const [notice, setNotice] = useState('');
  const mounted = useRef(false);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  const openProject = async () => {
    if (opening) return;
    setOpening(true); setNotice('');
    try { await checkTransferProject(item); if (mounted.current) onOpenProject(item.projectId); }
    catch (cause) { if (mounted.current) setNotice(shownError(cause, '原项目暂时无法核对，请刷新记录后重试。')); }
    finally { if (mounted.current) setOpening(false); }
  };
  const percent = Math.min(100, Math.max(0, Math.floor(item.receivedBytes / item.size * 100)));
  const active = item.state === 'uploading' || item.state === 'checking';
  const honesty = transferUploadRowHonesty(item);
  return <li className="transfer-row"><span className={`transfer-file-icon${honesty.showCompleteChrome ? ' is-complete' : ''}`} aria-hidden="true">{honesty.showCompleteChrome ? <Check size={20} /> : <ArrowUpFromLine size={20} />}</span><div className="transfer-file-copy"><h3>{item.name}</h3><p><FolderOpen size={13} /><span>{item.projectName}</span><span>{transferBytes(item.size)}</span></p>{active && <div className="transfer-upload-progress"><progress aria-label={`${item.name} 已确认的分片`} value={Math.min(item.size, item.receivedBytes)} max={item.size} /><span>{percent}% 已确认</span></div>}{honesty.detail && !honesty.mayShowSuccess && <p className="transfer-error" role={honesty.role}>{honesty.detail}</p>}{notice && <p className="transfer-error" role="alert">{notice}</p>}</div><div className="transfer-row-state"><span data-state={item.state} data-honesty={honesty.kind}>{honesty.label}</span><button type="button" disabled={opening} onClick={() => { void openProject(); }}>{opening ? '正在核对' : active ? '回原项目继续' : '打开项目'}<ArrowUpRight size={14} /></button></div></li>;
}

export function DownloadTransferRow({ item, onOpenProject }: { item: DownloadHandoff; onOpenProject: (id: string) => void }) {
  // A21-N03: row intended for byte-backed inventory items; persistence !== disk saved.
  return <li className="transfer-row"><span className="transfer-file-icon" aria-hidden="true"><ArrowDownToLine size={20} /></span><div className="transfer-file-copy"><h3>{item.name}</h3><p><span>{({ asset: '资产原件', film: '已核对的成片', subtitle: '固定版本字幕' })[item.source]}</span>{typeof item.size === 'number' && item.size > 0 && <span>{transferBytes(item.size)}</span>}<time dateTime={item.at}>{new Date(item.at).toLocaleString('zh-CN', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' })}</time></p></div><div className="transfer-row-state"><span title={downloadHandoffPersistenceNote()}>已交给浏览器</span><span className="transfer-row-note" title="本页不提供自动重下或落盘确认">不提供重下</span>{item.source==='asset'&&item.assetId&&<a href={libraryFileUrl(item.assetId)} download={item.name}>重新下载同一原件</a>}<button type="button" onClick={() => onOpenProject(item.projectId)}>打开原项目<ArrowUpRight size={14} /></button></div></li>;
}
export default function TransferCenter({ onOpenProject, onOpenAssets, assistantTrigger }: { onOpenProject: (id: string) => void; onOpenAssets: () => void; assistantTrigger?: ReactNode }) {
  const { session } = useSession();
  const [scope,setScope]=useState('active'),[serverQuery,setServerQuery]=useState(''),[historyBusy,setHistoryBusy]=useState(false);
  const historyRead=useRef(0);
  const [pane, setPane] = useState<'uploads' | 'downloads'>('uploads');
  const identity = `${session.workspace.id}:${session.user.id}`;
  const [storedData, setStoredData] = useState<{ identity: string; value: TransferUploads } | null>(null);
  const data = storedData?.identity === identity ? storedData.value : null;
  const [loading, setLoading] = useState(true);
  const [failKind, setFailKind] = useState<ListLoadFailKind | null>(null);
  const [historyFailKind, setHistoryFailKind] = useState<ListLoadFailKind | null>(null);
  const [version, setVersion] = useState(0);
  const [storedDownloads, setStoredDownloads] = useState<{ identity: string; value: DownloadHandoff[] } | null>(null);
  const downloads = storedDownloads?.identity === identity ? storedDownloads.value : [];
  const [query, setQuery] = useState('');
  const [projectId, setProjectId] = useState('all');
  const [state, setState] = useState('all');
  // W07：刷新保留仍有效的项目筛选，仅在账号/工作室切换或目标项目离开
  // 新列表时回退到「全部」。
  const projectFilterIdentity = useRef(identity);
  useEffect(() => {
    let current = true;++historyRead.current;
    if(projectFilterIdentity.current!==identity){projectFilterIdentity.current=identity;setProjectId('all');}
    setLoading(true); setFailKind(null); setStoredData(null);
    setHistoryFailKind(null); setHistoryBusy(false);
    loadTransferHistory({scope,q:serverQuery,projectId:projectId==='all'?undefined:projectId}).then(value => { if (current) setStoredData({ identity, value }); }).catch(cause => { if (current) setFailKind(transferUploadsLoadHonesty(cause).kind); }).finally(() => { if (current) setLoading(false); });
    return () => { current = false;historyRead.current++; };
  }, [session.workspace.id, session.user.id, version,scope,serverQuery,projectId]);
  useEffect(() => {
    const read = () => setStoredDownloads({ identity, value: readDownloadHandoffs({ workspaceId: session.workspace.id, userId: session.user.id }) });
    read(); window.addEventListener(TRANSFERS_CHANGED, read); window.addEventListener('storage', read); window.addEventListener('focus', read);
    return () => { window.removeEventListener(TRANSFERS_CHANGED, read); window.removeEventListener('storage', read); window.removeEventListener('focus', read); };
  }, [session.workspace.id, session.user.id, version]);
  useEffect(()=>{setProjectId('all');setQuery('');setState('all')},[identity]);
  const projectOptions=Array.from(new Map([...(data?.projects||[]).map(project=>[project.id,project.name] as const),...downloads.filter(item=>!(data?.projects||[]).some(project=>project.id===item.projectId)).map(item=>[item.projectId,`原项目 ${item.projectId.slice(0,8)}`] as const)]));
  async function earlier() {
    if (!data?.nextCursor || historyBusy) return;
    const before = data.nextCursor, turn = historyRead.current;
    setHistoryBusy(true); setHistoryFailKind(null);
    try {
      const value = await loadTransferHistory({ scope, q: serverQuery, before, projectId: projectId === 'all' ? undefined : projectId });
      if (historyRead.current !== turn) return;
      setStoredData(old => old?.identity === identity && old.value.nextCursor === before ? {
        identity,
        value: { ...value, items: [...old.value.items, ...value.items.filter(item => !old.value.items.some(row => row.id === item.id))], projects: Array.from(new Map([...old.value.projects, ...value.projects].map(project => [project.id, project])).values()) },
      } : old);
    } catch (cause) {
      if (historyRead.current === turn) setHistoryFailKind(transferUploadsLoadHonesty(cause).kind);
    } finally {
      if (historyRead.current === turn) setHistoryBusy(false);
    }
  }
  const historyFailure = historyFailKind ? transferUploadsLoadHonestyFromKind(historyFailKind) : null;
  const needle = query.trim().toLocaleLowerCase();
  const uploads = useMemo(() => (data?.items || []).filter(item => (projectId === 'all' || item.projectId === projectId) && (!needle || `${item.name} ${item.projectName}`.toLocaleLowerCase().includes(needle)) && (state === 'all' || (state === 'pending' ? item.state === 'uploading' || item.state === 'checking' : item.state === state))), [data, projectId, needle, state]);
  const downloadInventory = useMemo(() => inventoryBrowserDownloadArtifacts(downloads), [downloads]);
  const shownDownloads = downloadInventory.items.filter(item => (projectId === 'all' || item.projectId === projectId) && (!needle || item.name.toLocaleLowerCase().includes(needle)));
  const count = pane === 'uploads' ? uploads.length : shownDownloads.length;
  return <section className="transfer-center">
    <header className="transfer-heading"><div><h1>传输台</h1><p>原件上传有据可查，下载交付保留在当前浏览器。作品浏览与选用请打开资产库；画布节点生成记录仍在工程对话里，不与这里的交接列表混用。</p></div><div className="transfer-heading-actions">{assistantTrigger && <div className="transfer-assistant xiaopai-inline-launcher">{assistantTrigger}</div>}<button type="button" className="transfer-refresh" disabled={loading} onClick={() => setVersion(value => value + 1)}><RefreshCw size={16} />{loading ? '正在读取' : '刷新记录'}</button></div></header>
    <div className="transfer-tabs" role="tablist" aria-label="传输记录" onKeyDown={event => { if (['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) { event.preventDefault(); const next = event.key === 'Home' ? 'uploads' : event.key === 'End' ? 'downloads' : pane === 'uploads' ? 'downloads' : 'uploads'; setPane(next); setState('all'); document.getElementById(`transfer-tab-${next}`)?.focus(); } }}><button id="transfer-tab-uploads" role="tab" tabIndex={pane === 'uploads' ? 0 : -1} type="button" aria-selected={pane === 'uploads'} aria-controls="transfer-panel" onClick={() => { setPane('uploads'); setState('all'); }}><ArrowUpFromLine size={16} />上传记录</button><button id="transfer-tab-downloads" role="tab" tabIndex={pane === 'downloads' ? 0 : -1} type="button" aria-selected={pane === 'downloads'} aria-controls="transfer-panel" onClick={() => { setPane('downloads'); setState('all'); }}><ArrowDownToLine size={16} />下载记录</button></div>
    <form onSubmit={event=>{event.preventDefault();setServerQuery(query.trim())}}><label>上传工程范围<select aria-label="上传工程范围" value={scope} onChange={event=>setScope(event.target.value)}><option value="active">活动工程全部方案</option><option value="archived">归档工程全部方案</option><option value="all">活动与归档全部方案</option></select></label><button type="submit">搜索上传历史</button></form><div className="transfer-tools"><div className="transfer-tool-selects"><label><span className="sr-only">按项目筛选传输记录</span><select value={projectId} onChange={event => setProjectId(event.target.value)}><option value="all">全部已读取项目</option>{projectOptions.map(([id,name]) => <option key={id} value={id}>{name}</option>)}</select></label>{pane === 'uploads' && <label><span className="sr-only">上传状态</span><select value={state} onChange={event => setState(event.target.value)}><option value="all">全部状态</option><option value="pending">待继续</option><option value="completed">已登记</option><option value="failed">校验失败</option><option value="cancelled">已取消</option><option value="expired">已过期</option></select></label>}</div><label className="transfer-search"><Search size={16} /><input type="search" aria-label="搜索传输文件" placeholder="搜索文件名" value={query} onChange={event => setQuery(event.target.value)} /></label></div>
    <div className="transfer-panel" id="transfer-panel" role="tabpanel" aria-labelledby={`transfer-tab-${pane}`}>
      <details className="transfer-scope"><summary>{pane === 'uploads' ? '当前账户、所选工程范围全部方案' : '当前浏览器的已接入下载记录'}</summary><p>{pane === 'uploads' ? '按当前账户读取所选范围的全部方案，每次50项。可继续读取更早记录；旧方案需回原项目核对，不会重建上传。' : '本版接入成片 MP4 和固定版本字幕，保留本浏览器已有的原件交付记录，合计最近 200 次。打开原件、当前字幕及其他入口和旧下载不补记；浏览器是否保存到磁盘无法确认。禁用本地存储时无法保留记录。'}</p></details>
      {pane === 'uploads' && data?.failures.length ? <p className="transfer-warning" role="status">{data.failures.length} 个项目的上传记录暂未读到，当前列表不完整。可刷新或回原项目核对。</p> : null}
      {pane === 'uploads' && data?.possiblyTruncated ? <p className="transfer-warning" role="status">还有更早的上传记录，可继续读取；原任务与原方案保持。</p> : null}
      <div className="transfer-list-heading"><span>{pane === 'uploads' ? '上传原件' : '下载交付'}</span><span>{loading && pane === 'uploads' ? '正在读取' : `${count} 条记录`}</span></div>
      {pane === 'uploads' && loading ? <p className="transfer-loading" role="status">正在读取当前账户的上传记录…</p> : pane === 'uploads' && failKind ? (() => { const honesty = transferUploadsLoadHonestyFromKind(failKind); return <div className="transfer-load-error" role={honesty.role}><h2>{honesty.title}</h2><p>{honesty.body}</p><button type="button" onClick={() => setVersion(value => value + 1)}>{honesty.action}</button></div>; })() : count ? <ul className="transfer-list">{pane === 'uploads' ? uploads.map(item => <UploadTransferRow key={item.id} item={item} onOpenProject={onOpenProject} />) : shownDownloads.map(item => <DownloadTransferRow key={item.id} item={item} onOpenProject={onOpenProject} />)}</ul> : <div className="transfer-empty" role="status"><FileText size={30} strokeWidth={1.2} /><h2>{query || projectId !== 'all' || state !== 'all' ? '没有匹配的记录' : pane === 'uploads' ? '还没有读到上传记录' : '这里还没有下载交付记录'}</h2><p>{pane === 'uploads' ? '从资产库上传原件后，可在这里核对上传状态。' : '从已接入的下载入口交给浏览器后，记录会出现在这里。'}</p><button type="button" onClick={onOpenAssets}>打开资产库<ArrowUpRight size={14} /></button></div>}
      {pane === 'uploads' && data && historyFailure && <div className="transfer-load-error" role={historyFailure.role}><h2>更早的上传记录未读到</h2><p>{historyFailure.title}。已读取的记录保留，当前列表不完整。</p><p>{historyFailure.body}</p></div>}
    </div>{pane==='uploads'&&data?.nextCursor&&<button type="button" className="transfer-refresh" disabled={historyBusy} onClick={()=>void earlier()}>{historyBusy?'正在读取…':'加载更早上传'}</button>}
  </section>;
}

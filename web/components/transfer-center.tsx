import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { ArrowDownToLine, ArrowUpFromLine, ArrowUpRight, Check, FileText, FolderOpen, RefreshCw, Search } from 'lucide-react';
import { useSession } from './auth-gate';
import { checkTransferProject, loadTransferUploads, readDownloadHandoffs, retainTransferProjectFilter, transferBytes, transferDownloadProjectOptions, transferListEmptyCopy, TRANSFERS_CHANGED, uploadTransferLabel, type DownloadHandoff, type TransferUpload, type TransferUploads } from '../lib/orafo/transfers';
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
    catch (cause) { if (mounted.current) setNotice(cause instanceof Error && cause.message.startsWith('当前方案已变化') ? cause.message : '原项目暂时无法核对，请刷新记录后重试。'); }
    finally { if (mounted.current) setOpening(false); }
  };
  const percent = Math.min(100, Math.max(0, Math.floor(item.receivedBytes / item.size * 100)));
  const active = item.state === 'uploading' || item.state === 'checking';
  return <li className="transfer-row"><span className={`transfer-file-icon${item.state === 'completed' ? ' is-complete' : ''}`} aria-hidden="true">{item.state === 'completed' ? <Check size={20} /> : <ArrowUpFromLine size={20} />}</span><div className="transfer-file-copy"><h3>{item.name}</h3><p><FolderOpen size={13} /><span>{item.projectName}</span><span>{transferBytes(item.size)}</span></p>{active && <div className="transfer-upload-progress"><progress aria-label={`${item.name} 已确认的分片`} value={Math.min(item.size, item.receivedBytes)} max={item.size} /><span>{percent}% 已确认</span></div>}{item.state === 'failed' && <p className="transfer-error">校验未通过，请在原项目核对原件。</p>}{notice && <p className="transfer-error" role="status">{notice}</p>}</div><div className="transfer-row-state"><span data-state={item.state}>{uploadTransferLabel(item)}</span><button type="button" disabled={opening} onClick={() => { void openProject(); }}>{opening ? '正在核对' : active ? '回原项目继续' : '打开项目'}<ArrowUpRight size={14} /></button></div></li>;
}

export function DownloadTransferRow({ item, onOpenProject }: { item: DownloadHandoff; onOpenProject: (id: string) => void }) {
  return <li className="transfer-row"><span className="transfer-file-icon" aria-hidden="true"><ArrowDownToLine size={20} /></span><div className="transfer-file-copy"><h3>{item.name}</h3><p><span>{({ asset: '资产原件', film: '已核对的成片', subtitle: '固定版本字幕' })[item.source]}</span>{item.size !== undefined && <span>{transferBytes(item.size)}</span>}<time dateTime={item.at}>{new Date(item.at).toLocaleString('zh-CN', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' })}</time></p></div><div className="transfer-row-state"><span>已交给浏览器</span><span className="transfer-row-note" title="本页不提供自动重下或落盘确认">不提供重下</span><button type="button" onClick={() => onOpenProject(item.projectId)}>打开原项目<ArrowUpRight size={14} /></button></div></li>;
}

export default function TransferCenter({ onOpenProject, onOpenAssets, assistantTrigger }: { onOpenProject: (id: string) => void; onOpenAssets: () => void; assistantTrigger?: ReactNode }) {
  const { session } = useSession();
  const [pane, setPane] = useState<'uploads' | 'downloads'>('uploads');
  const identity = `${session.workspace.id}:${session.user.id}`;
  const [storedData, setStoredData] = useState<{ identity: string; value: TransferUploads } | null>(null);
  const data = storedData?.identity === identity ? storedData.value : null;
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(false);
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
    let current = true;
    setLoading(true); setError(false); setStoredData(null);
    if (projectFilterIdentity.current !== identity) { projectFilterIdentity.current = identity; setProjectId('all'); }
    loadTransferUploads().then(value => { if (current) { setStoredData({ identity, value }); setProjectId(previous => retainTransferProjectFilter(previous, value.projects)); } }).catch(() => { if (current) setError(true); }).finally(() => { if (current) setLoading(false); });
    return () => { current = false; };
  }, [session.workspace.id, session.user.id, version]);
  useEffect(() => {
    const read = () => setStoredDownloads({ identity, value: readDownloadHandoffs({ workspaceId: session.workspace.id, userId: session.user.id }) });
    read(); window.addEventListener(TRANSFERS_CHANGED, read); window.addEventListener('storage', read); window.addEventListener('focus', read);
    return () => { window.removeEventListener(TRANSFERS_CHANGED, read); window.removeEventListener('storage', read); window.removeEventListener('focus', read); };
  }, [session.workspace.id, session.user.id, version]);
  const needle = query.trim().toLocaleLowerCase();
  const uploads = useMemo(() => (data?.items || []).filter(item => (projectId === 'all' || item.projectId === projectId) && (!needle || `${item.name} ${item.projectName}`.toLocaleLowerCase().includes(needle)) && (state === 'all' || (state === 'pending' ? item.state === 'uploading' || item.state === 'checking' : item.state === state))), [data, projectId, needle, state]);
  const shownDownloads = downloads.filter(item => (projectId === 'all' || item.projectId === projectId) && (!needle || item.name.toLocaleLowerCase().includes(needle)));
  const count = pane === 'uploads' ? uploads.length : shownDownloads.length;
  const projectOptions = pane === 'downloads'
    ? transferDownloadProjectOptions(data?.projects || [], downloads)
    : (data?.projects || []);
  const empty = transferListEmptyCopy({ pane, query, projectId, state });
  function clearFilters() { setQuery(''); setProjectId('all'); setState('all'); }
  return <section className="transfer-center">
    <header className="transfer-heading"><div><h1>传输台</h1><p>原件上传有据可查，下载交付保留在当前浏览器。作品浏览与选用请打开资产库；画布节点生成记录仍在工程对话里，不与这里的交接列表混用。</p></div><div className="transfer-heading-actions">{assistantTrigger && <div className="transfer-assistant xiaopai-inline-launcher">{assistantTrigger}</div>}<button type="button" className="transfer-refresh" disabled={loading} onClick={() => setVersion(value => value + 1)}><RefreshCw size={16} />{loading ? '正在读取' : '刷新记录'}</button></div></header>
    <div className="transfer-tabs" role="tablist" aria-label="传输记录" onKeyDown={event => { if (['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) { event.preventDefault(); const next = event.key === 'Home' ? 'uploads' : event.key === 'End' ? 'downloads' : pane === 'uploads' ? 'downloads' : 'uploads'; setPane(next); setState('all'); document.getElementById(`transfer-tab-${next}`)?.focus(); } }}><button id="transfer-tab-uploads" role="tab" tabIndex={pane === 'uploads' ? 0 : -1} type="button" aria-selected={pane === 'uploads'} aria-controls="transfer-panel" onClick={() => { setPane('uploads'); setState('all'); }}><ArrowUpFromLine size={16} />上传记录</button><button id="transfer-tab-downloads" role="tab" tabIndex={pane === 'downloads' ? 0 : -1} type="button" aria-selected={pane === 'downloads'} aria-controls="transfer-panel" onClick={() => { setPane('downloads'); setState('all'); }}><ArrowDownToLine size={16} />下载记录</button></div>
    <div className="transfer-tools"><div className="transfer-tool-selects"><label><span className="sr-only">按项目筛选传输记录</span><select value={projectId} onChange={event => setProjectId(event.target.value)}><option value="all">全部已读取项目</option>{projectOptions.map(project => <option key={project.id} value={project.id}>{project.name}</option>)}</select></label>{pane === 'uploads' && <label><span className="sr-only">上传状态</span><select value={state} onChange={event => setState(event.target.value)}><option value="all">全部状态</option><option value="pending">待继续</option><option value="completed">已登记</option><option value="failed">校验失败</option><option value="cancelled">已取消</option><option value="expired">已过期</option></select></label>}</div><label className="transfer-search"><Search size={16} /><input type="search" aria-label="搜索传输文件" placeholder="搜索文件名" value={query} onChange={event => setQuery(event.target.value)} /></label></div>
    <div className="transfer-panel" id="transfer-panel" role="tabpanel" aria-labelledby={`transfer-tab-${pane}`}>
      <details className="transfer-scope"><summary>{pane === 'uploads' ? '当前账户、未归档项目的当前方案' : '当前浏览器的已接入下载记录'}</summary><p>{pane === 'uploads' ? '只展示当前账户在已读取未归档项目、当前方案中的上传记录。每个项目最近最多 200 项；其他方案与归档项目不在这里。' : '本版接入成片 MP4 和固定版本字幕，保留本浏览器已有的原件交付记录，合计最近 200 次。打开原件、当前字幕及其他入口和旧下载不补记；浏览器是否保存到磁盘无法确认。禁用本地存储时无法保留记录。'}</p></details>
      {pane === 'uploads' && data?.failures.length ? <p className="transfer-warning" role="status">{data.failures.length} 个项目的上传记录暂未读到，当前列表不完整。可刷新或回原项目核对。</p> : null}
      {pane === 'uploads' && data?.possiblyTruncated ? <p className="transfer-warning" role="status">已达到部分列表的读取上限，较早记录请回原项目核对。</p> : null}
      <div className="transfer-list-heading"><span>{pane === 'uploads' ? '上传原件' : '下载交付'}</span><span>{loading && pane === 'uploads' ? '正在读取' : `${count} 条记录`}</span></div>
      {pane === 'uploads' && loading ? <p className="transfer-loading" role="status">正在读取当前账户的上传记录…</p> : pane === 'uploads' && error ? <div className="transfer-empty" role="status"><h2>上传记录暂时读不出来</h2><p>检查服务连接后刷新，原上传状态不会因此改变。</p><button type="button" onClick={() => setVersion(value => value + 1)}>重新读取</button></div> : count ? <ul className="transfer-list">{pane === 'uploads' ? uploads.map(item => <UploadTransferRow key={item.id} item={item} onOpenProject={onOpenProject} />) : shownDownloads.map(item => <DownloadTransferRow key={item.id} item={item} onOpenProject={onOpenProject} />)}</ul> : <div className="transfer-empty"><FileText size={30} strokeWidth={1.2} /><h2>{empty.title}</h2><p>{empty.description}</p>{empty.filtered && <button type="button" onClick={clearFilters}>清除筛选</button>}<button type="button" onClick={onOpenAssets}>打开资产库<ArrowUpRight size={14} /></button></div>}
    </div>
  </section>;
}

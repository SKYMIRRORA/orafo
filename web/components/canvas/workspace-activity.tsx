"use client";

import { useEffect, useRef, useState } from 'react';
import { FunctionHelp, useHelpPreservedOperation } from '@/components/function-help';
import { Check, ChevronDown, Copy, Download, ExternalLink, Focus, History, ImageIcon, Link2, LoaderCircle, RefreshCw, Save, ShieldCheck, Video, Music2 } from 'lucide-react';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { AiPreviewFrame } from '@/components/ai-preview-mark';
import { getSnapshot } from '@/lib/orafo/projects';
import { activityState } from '@/lib/orafo/workspace-activity';
import { shownError } from '@/lib/orafo/shown-error';
import { softPreviewSaveLabel } from '@/lib/orafo/soft-preview-save-honesty';
import { shareNoticeAfterSoftRetire, sharePrepareNotReadyVisible, shareSoftSuccessVisible, shareVersionListPhase, softPreviewFollowupLabel } from '@/lib/orafo/soft-preview-followup-honesty';
import { honestMediaKindLabel } from '@/lib/orafo/media-kind-honesty';
import { AssetUseEditor } from './asset-use-editor';
import { libraryAssetSourceProject } from '@/lib/orafo/media-library';
import { CreationVersionSaveEntry, type CreationVersionSaveOptions, type CreationVersionSaveState } from '@/lib/orafo/creation-version-save-entry';
import {
  appendCreationProcess, compareCreationVersions, creationShareUrl, downloadCreationSharePackage,
  getCreationProcess, getCreationVersion, listCreationShares, listCreationVersions, prepareCreationShare,
  publicCreationPreview, publishCreationShare, revokeCreationShare,
  downloadCreationVersionArchive, copyCreationVersion, isDefinitiveCreationRefusal,
  type CreationComparison, type CreationShare, type CreationShareMode, type CreationVersion,
  type CreationVersionDetail, type PrepareCreationShare, type ProcessPage, type ProcessStep,
} from '@/lib/orafo/creation-process';
import { attributionForHistoricalActivity, historicalActorLabel } from '@/lib/orafo/historical-actor-attribution';
import {
  EVENT_TIME_VS_READ_REFRESH_ATTR,
  formatEventOccurrenceTime,
  formatReadWatermarkTime,
  resolveEventDisplayTime,
} from '@/lib/orafo/event-time-vs-read-refresh-honesty';
import type { Snapshot } from '@/lib/orafo/types';
import './workspace-activity.css';

type Props = { projectId: string; branchId: string; onFocus: (id: string) => void; onSave?: (options?: CreationVersionSaveOptions) => Promise<Snapshot>; saveBlockedReason?: string; onOpenProject?: (id: string) => void; onOpenRun?: (runId: string) => void | Promise<void> };
type Media = { id: string; name: string; mimeType: string; projectId?: string };
const format = (value: string | number | null | undefined) => formatEventOccurrenceTime(value);
const states: Record<string, string> = { ...activityState, recorded: '已记录', pausing: '正在暂停', cancel_requested: '正在取消', prepared: '待发布', published: '已发布', revoked: '已撤回', expired: '已到期', completed: '已完成', started: '已开始', accepted: '已接收', dispatched: '已派发', unknown: '结果待核对' };
const size = (bytes: number) => bytes >= 1048576 ? `${(bytes / 1048576).toFixed(1)} MB` : `${Math.ceil(bytes / 1024)} KB`;
const mediaKind = honestMediaKindLabel;
const fileUrl = (id: string) => `/api/v1/assets/${encodeURIComponent(id)}/file`;
const downloadBlob = (blob: Blob, name: string) => {
  const url = URL.createObjectURL(blob), anchor = document.createElement('a');
  anchor.href = url; anchor.download = name.replace(/[<>:"/\\|?*]/g, '_'); document.body.append(anchor); anchor.click(); anchor.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
};

// Scope changes discard dialogs and every pending asynchronous continuation.
export function WorkspaceActivity(props: Props) { return <ActivityScope key={`${props.projectId}:${props.branchId}`} {...props} />; }

export function CreationProcessList({ items, objects = [], assets = [], onFocus, onPreview, onOpenRun, currentViewerId }: {
  items: ProcessStep[]; objects?: { id: string; title: string; located?: boolean }[]; assets?: Media[];
  onFocus?: (id: string) => void; onPreview?: (asset: Media) => void; onOpenRun?: (runId: string) => void | Promise<void>;
  /** A22-N04: session viewer — never used as historical actor fallback when actorId is missing. */
  currentViewerId?: string;
}) {
  const names = new Map(objects.map(object => [object.id, object])), media = new Map(assets.map(asset => [asset.id, asset]));
  return <div className="workspace-activity-list">{items.map(entry => <article className={`workspace-activity-item is-${entry.kind}`} key={entry.id}>
    <div className="workspace-activity-line-icon">{entry.kind === 'command' ? <Check size={13} /> : <History size={13} />}</div><details>
      <summary><span className="workspace-activity-title">{entry.title}</span><span className={`workspace-activity-state is-${entry.state}`}>{states[entry.state] || entry.state}</span><time {...{ [EVENT_TIME_VS_READ_REFRESH_ATTR]: resolveEventDisplayTime({ eventTime: entry.time, displayFieldName: 'time' }).dataState }}>{format(entry.time)}</time><ChevronDown size={13} /></summary>
      <div className="workspace-activity-content"><div className="workspace-activity-receipt"><span>{({ command: '项目修改', run: '创作任务', event: '执行步骤', attempt: '实际调用' })[entry.kind]}</span>{entry.operation && <span>工具 / 操作：{entry.operation}</span>}{entry.step !== undefined && <span>任务第 {entry.step} 步</span>}{entry.sequence !== undefined && <span>回执序号 {entry.sequence}</span>}</div>
        {entry.detail && <p className="workspace-activity-detail">{entry.detail}</p>}<div className="workspace-activity-targets">{entry.objectIds.map(id => { const object = names.get(id); return onFocus && object?.located ? <button key={id} type="button" onClick={() => onFocus(id)}><Focus size={12} />{object.title}</button> : <span key={id}>{object?.title || `原对象 ${id.slice(0, 8)}`}</span>; })}</div>
        <div className="workspace-activity-artifacts">{entry.artifactIds.map(id => { const asset = media.get(id); return asset && onPreview ? <button key={id} type="button" onClick={() => onPreview(asset)}>{asset.mimeType.startsWith('image/') ? <ImageIcon size={20} /> : asset.mimeType.startsWith('video/') ? <Video size={20} /> : <Music2 size={20} />}<span>{asset.name || '原结果素材'}</span></button> : <span key={id}>结果素材 {id.slice(0, 8)}</span>; })}</div>
        <p className="workspace-activity-actor" data-attribution-kind={attributionForHistoricalActivity(entry, currentViewerId).kind}>{historicalActorLabel(attributionForHistoricalActivity(entry, currentViewerId))}</p>
        <p className="workspace-activity-source">原回执 {entry.sourceId}{entry.runId ? ` · 原任务 ${entry.runId}` : ''}</p>
        {entry.runId && onOpenRun && <button type="button" data-trace-run={entry.runId} onClick={() => { void Promise.resolve(onOpenRun(entry.runId!)).catch(() => undefined); }}>查看原任务去向</button>}
      </div></details></article>)}</div>;
}

export function CreationSharePreview({ share }: { share: CreationShare }) {
  const preview = publicCreationPreview(share.manifest);
  return <div className="creation-share-preview"><div className="creation-share-preview-heading"><ShieldCheck size={19} /><div><h3>这次将公开的内容</h3><p>已冻结的只读版本，不跟随项目后续编辑变化。</p></div></div><h4>{preview.title}</h4><p>{preview.mode === 'process' ? `过程与结果 · ${preview.steps.length} 条公开步骤` : '仅结果 · 不公开创作步骤'} · {preview.media.length} 份所选素材</p>
    {!!preview.steps.length && <ol className="creation-share-public-steps">{preview.steps.map(step => <li key={step.id}><span>{step.title}</span><small>{states[step.state] || step.state} · {format(step.time)}</small>{step.operation && <small>操作：{step.operation}</small>}<small data-attribution-kind={attributionForHistoricalActivity(step).kind}>{historicalActorLabel(attributionForHistoricalActivity(step))}</small></li>)}</ol>}
    <ul className="creation-share-media-list">{preview.media.map(media => <li key={media.id}><span>{media.name || '未命名素材'}</span><small>{mediaKind(media.mimeType)} · {size(media.size)}</small></li>)}</ul>{!preview.media.length && <p className="workspace-activity-note">本次没有选择媒体文件。</p>}
    <p className="workspace-activity-note">提示词、模型内部思考、原始请求、私有会话正文与凭据不进入这份公开预览。</p>{preview.omissions.length > 0 && <div className="workspace-activity-omissions"><strong>此分享保留的边界</strong><ul>{preview.omissions.map((item, index) => <li key={index}>{item}</li>)}</ul></div>}
  </div>;
}

function ActivityScope({ projectId, branchId, onFocus, onSave, saveBlockedReason, onOpenProject, onOpenRun }: Props) {
  const [tab, setTab] = useState<'process' | 'versions' | 'shares'>('process');
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null), [page, setPage] = useState<ProcessPage | null>(null);
  const [versions, setVersions] = useState<CreationVersion[]>([]), [shares, setShares] = useState<CreationShare[]>([]);
  const [loading, setLoading] = useState(false), [moreBusy, setMoreBusy] = useState(false), [action, setAction] = useState('');
  const [error, setError] = useState(''), [notice, setNotice] = useState(''), [name, setName] = useState('');
  const saveEntry = useRef<CreationVersionSaveEntry | null>(null);
  if (!saveEntry.current) saveEntry.current = new CreationVersionSaveEntry(projectId, branchId);
  const [saveState, setSaveState] = useState<CreationVersionSaveState>(saveEntry.current.state);
  const { pendingSave, retryRefusedEdits } = saveState;
  const [selected, setSelected] = useState<string[]>([]), [comparison, setComparison] = useState<CreationComparison | null>(null);
  const [history, setHistory] = useState<CreationVersionDetail | null>(null), [historyPage, setHistoryPage] = useState<ProcessPage | null>(null), [preview, setPreview] = useState<Media | null>(null);
  const [shareVersion, setShareVersion] = useState(''), [shareDetail, setShareDetail] = useState<CreationVersionDetail | null>(null), [mode, setMode] = useState<CreationShareMode>('result');
  const [days, setDays] = useState(7), [assetIds, setAssetIds] = useState<string[]>([]), [prepared, setPrepared] = useState<CreationShare | null>(null), [ack, setAck] = useState(false);
  const [pendingPrepare, setPendingPrepare] = useState<PrepareCreationShare | null>(null), [revokeTarget, setRevokeTarget] = useState<CreationShare | null>(null);
  const [versionsLoaded, setVersionsLoaded] = useState(false), [versionsFailed, setVersionsFailed] = useState(false);
  const preparedRef = useRef<CreationShare | null>(null);
  preparedRef.current = prepared;
  const [copiedProject, setCopiedProject] = useState('');
  const [useAsset, setUseAsset] = useState<Media | null>(null);
  const alive = useRef(true), loadSeq = useRef(0), shareSeq = useRef(0), historySeq = useRef(0), currentPage = useRef<ProcessPage | null>(null), writes = useRef(new Map<string, string>());
  const actionOwner = useRef<symbol | null>(null), scopeEpoch = useRef(0);
  const op = (key: string) => { let id = writes.current.get(key); if (!id) { id = crypto.randomUUID(); writes.current.set(key, id); } return id; };
  const refresh = async () => {
    const seq = ++loadSeq.current; setLoading(true); setError('');
    const results = await Promise.allSettled([getCreationProcess(projectId, branchId), listCreationVersions(projectId, branchId), listCreationShares(projectId, branchId), getSnapshot(projectId)]);
    if (!alive.current || seq !== loadSeq.current) return;
    if (results[0].status === 'fulfilled') { currentPage.current = results[0].value; setPage(results[0].value); }
    if (results[1].status === 'fulfilled') {
      const nextVersions = results[1].value;
      setVersions(nextVersions); setVersionsLoaded(true); setVersionsFailed(false);
      const ids = new Set(nextVersions.map(row => row.id));
      const currentPrepared = preparedRef.current;
      if (currentPrepared?.state === 'prepared' && !ids.has(currentPrepared.versionId)) {
        setPrepared(row => row?.id === currentPrepared.id ? null : row); setAck(false); setPendingPrepare(null);
        setNotice(note => shareNoticeAfterSoftRetire(note, nextVersions.length === 0 ? 'clearSuccess' : 'stale'));
      }
    } else { setVersionsFailed(true); setNotice(note => shareNoticeAfterSoftRetire(note, 'clearSuccess')); }
    if (results[2].status === 'fulfilled') setShares(results[2].value);
    if (results[3].status === 'fulfilled' && results[3].value.project.branchId === branchId) setSnapshot(results[3].value);
    if (results.some(result => result.status === 'rejected')) setError('部分记录暂时无法读取，已有记录保留。请刷新核对后再保存或分享。'); setLoading(false);
  };
  useHelpPreservedOperation(() => { alive.current = false; scopeEpoch.current++; loadSeq.current++; shareSeq.current++; historySeq.current++; });
  useEffect(() => { alive.current = true; if (!currentPage.current) void refresh(); }, []);
  const runAction = async (key: string, job: () => Promise<void>, message: string) => { if (!alive.current || action || actionOwner.current) return; const owner = Symbol(key), epoch = scopeEpoch.current; actionOwner.current = owner; setAction(key); setError(''); setNotice(''); try { await job(); } catch (error) { if (alive.current && epoch === scopeEpoch.current) setError(shownError(error, message)); } finally { if (actionOwner.current === owner) { actionOwner.current = null; if (alive.current && epoch === scopeEpoch.current) setAction(''); } } };
  const more = async () => {
    const previous = currentPage.current; if (!previous?.nextCursor || moreBusy || loading) return; const seq = loadSeq.current; setMoreBusy(true);
    try { const next = await getCreationProcess(projectId, branchId, { cursor: previous.nextCursor }); if (!alive.current || seq !== loadSeq.current) return; const merged = appendCreationProcess(previous, next); currentPage.current = merged; setPage(merged); }
    catch { if (alive.current && seq === loadSeq.current) setError('更多步骤读取失败或原任务状态已变化，请刷新核对。已有记录保留，没有执行创作操作。'); } finally { if (alive.current) setMoreBusy(false); }
  };
  const save = () => runAction('save', async () => {
    if (!onSave || saveBlockedReason) return;
    const epoch = scopeEpoch.current;
    const version = await saveEntry.current!.save({ name, onSave, isCurrent: () => alive.current && epoch === scopeEpoch.current, onChange: setSaveState });
    if (!version) return;
    setVersions(rows => [version, ...rows.filter(row => row.id !== version.id)]); setName(''); setNotice(`已保存「${version.name}」。`);
  }, '版本保存尚未确认。可核对原保存或刷新版本列表；没有启动模型或采用素材。');
  const openHistory = (id: string) => runAction('history', async () => {
    const seq = ++historySeq.current; setHistory(null); setHistoryPage(null); setCopiedProject('');
    const [detail, process] = await Promise.all([getCreationVersion(projectId, id, branchId), getCreationProcess(projectId, branchId, { versionId: id })]);
    if (alive.current && seq === historySeq.current) { setHistory(detail); setHistoryPage(process); }
  }, '版本暂时无法读取，没有恢复或重放任何操作。');
  const moreHistory = () => runAction('history-more', async () => {
    if (!history || !historyPage?.nextCursor) return; const seq = historySeq.current;
    const next = await getCreationProcess(projectId, branchId, { versionId: history.version.id, cursor: historyPage.nextCursor });
    if (alive.current && seq === historySeq.current) setHistoryPage(appendCreationProcess(historyPage, next));
  }, '历史步骤读取失败，当前项目没有发生变化。');
  const compare = () => runAction('compare', async () => { if (selected.length !== 2) return; const value = await compareCreationVersions(projectId, selected[0], selected[1]); if (alive.current) setComparison(value); }, '版本比较暂时无法读取，没有修改项目。');
  const chooseShareVersion = async (id: string) => {
    const seq = ++shareSeq.current;
    if (preparedRef.current?.state === 'prepared') setNotice(note => shareNoticeAfterSoftRetire(note, 'stale'));
    setShareVersion(id); setShareDetail(null); setAssetIds([]); setPrepared(null); setAck(false); setPendingPrepare(null); if (!id) return;
    setAction('share-detail'); setError(''); try { const detail = await getCreationVersion(projectId, id, branchId); if (alive.current && seq === shareSeq.current) setShareDetail(detail); }
    catch { if (alive.current && seq === shareSeq.current) setError('所选版本暂时无法读取，请重新选择。'); } finally { if (alive.current && seq === shareSeq.current) setAction(''); }
  };
  const invalidate = () => {
    if (preparedRef.current?.state === 'prepared') setNotice(note => shareNoticeAfterSoftRetire(note, 'stale'));
    setPrepared(null); setAck(false); setPendingPrepare(null);
  };
  const cancelSoftPreview = () => {
    if (action || preparedRef.current?.state !== 'prepared') return;
    setPrepared(null); setAck(false); setPendingPrepare(null);
    setNotice(note => shareNoticeAfterSoftRetire(note, 'cancel'));
  };
  const prepare = () => runAction('prepare', async () => {
    if (!versions.length) { setError(softPreviewSaveLabel('share', 'empty')); if (preparedRef.current?.state === 'prepared') { setPrepared(null); setAck(false); } return; }
    if (!shareVersion || !shareDetail || shareDetail.version.id !== shareVersion) { setError(softPreviewSaveLabel('share', 'notReady')); return; }
    const request = pendingPrepare ?? { operationId: crypto.randomUUID(), versionId: shareVersion, mode, assetIds: [...assetIds], expiresAt: new Date(Date.now() + days * 86400000).toISOString() };
    setPendingPrepare(request); let share: CreationShare; try { share = await prepareCreationShare(projectId, request); } catch (error) { if (alive.current && isDefinitiveCreationRefusal(error)) setPendingPrepare(null); throw error; } if (!alive.current) return;
    setPrepared(share); setAck(false); setPendingPrepare(null); setShares(rows => [share, ...rows.filter(row => row.id !== share.id)]);
    setNotice(softPreviewSaveLabel('share', 'success'));
  }, softPreviewSaveLabel('share', 'failure'));
  const publish = () => runAction('publish', async () => {
    if (!prepared || !ack || prepared.state !== 'prepared') return; const share = await publishCreationShare(projectId, prepared.id, prepared.digest, op(`publish:${prepared.id}`)); if (!alive.current) return;
    setPrepared(share); setShares(rows => [share, ...rows.filter(row => row.id !== share.id)]); setNotice('只读分享链接已发布，可在下方撤回。');
  }, '发布结果尚未确认，请刷新分享列表或核对原发布，不会自动创建另一条分享。');
  const revoke = () => runAction('revoke', async () => {
    if (!revokeTarget) return; const share = await revokeCreationShare(projectId, revokeTarget.id, op(`revoke:${revokeTarget.id}`)); if (!alive.current) return;
    setShares(rows => rows.map(row => row.id === share.id ? share : row)); if (prepared?.id === share.id) setPrepared(share); setRevokeTarget(null); setNotice('分享链接已撤回。已经下载的文件仍由接收者保管。');
  }, '撤回结果尚未确认，请核对原分享。');
  const download = (share: CreationShare) => runAction('download', async () => { const blob = await downloadCreationSharePackage(projectId, share.id); if (alive.current) downloadBlob(blob, `${share.manifest.title}-只读分享.zip`); }, '分享包下载失败，请核对权限及分享状态。');
  const archive = () => runAction('archive', async () => { if (!history) return; const blob = await downloadCreationVersionArchive(projectId, history.version.id); if (alive.current) downloadBlob(blob, `${history.version.name}-完整工程.zip`); }, '工程包下载失败，没有修改原项目。');
  const copy = () => runAction('copy', async () => { if (!history) return; const value = await copyCreationVersion(projectId, history.version.id, `${history.version.name} · 新方案`, op(`copy:${history.version.id}`)); if (!alive.current) return; setCopiedProject(value.project.id); setNotice('已从这个保存版本另建工程，没有启动创作任务。'); }, '另开方案的结果尚未确认，可核对原操作，不会自动创建第二份工程。');
  const copyLink = async (share: CreationShare) => { const path = creationShareUrl(share.url); if (!path) return; try { await navigator.clipboard.writeText(new URL(path, window.location.origin).href); if (alive.current) setNotice('分享链接已复制。'); } catch { if (alive.current) setError('链接未能复制，可使用「打开只读页」查看地址。'); } };
  const objects = snapshot?.entities.map(entity => ({ id: entity.id, title: entity.title, located: snapshot.boardItems.some(item => item.entityId === entity.id) })) ?? [];
  const assets = snapshot?.assets.map(asset => ({ id: asset.id, name: asset.name || '项目素材', mimeType: asset.mimeType || '' })) ?? [];
  const versionName = (id: string) => versions.find(row => row.id === id)?.name || '保存版本';
  const coverage = page?.watermark;
  const shareListPhase = shareVersionListPhase({ versionsLoaded, versionsFailed, versionCount: versions.length });
  const shareSuccessOnScreen = shareSoftSuccessVisible({ preparedState: prepared?.state ?? null, versionListed: !!prepared && versions.some(row => row.id === prepared.versionId), versionsFailed });

  return <section className="workspace-activity" aria-label="创作记录">
    <header className="workspace-activity-heading"><div><span>当前项目</span><h1>创作记录</h1><p>沿真实步骤回看创作，保存一个版本，再选择分享过程或结果。</p></div><FunctionHelp topic="creation-records" compact /><button type="button" disabled={loading || !!action || moreBusy} onClick={() => void refresh()}><RefreshCw size={14} className={loading ? 'is-spinning' : ''} />刷新记录</button></header>
    <nav className="workspace-activity-filters" aria-label="创作记录视图">{([{ id: 'process', title: '创作过程' }, { id: 'versions', title: '保存版本' }, { id: 'shares', title: '分享' }] as const).map(item => <button type="button" key={item.id} aria-pressed={tab === item.id} onClick={() => { setTab(item.id); setNotice(''); }}>{item.title}{item.id === 'versions' && <span>{versions.length}</span>}</button>)}</nav>
    {error && <p className="workspace-activity-error" role="alert">{error}</p>}{notice && <p className="workspace-activity-notice" role="status">{notice}</p>}
    {tab === 'process' && <><p className="workspace-activity-coverage">当前作者可见的原始回执，按服务端顺序逐页读取。展开只用于回看，不执行工具。</p>
      {coverage && <div className="creation-process-coverage"><span>项目版本 {coverage.projectRevision}</span><span>{coverage.commandCount} 次修改</span><span>{coverage.runCount} 个任务</span><span>{coverage.eventCount} 条步骤</span><span>{coverage.attemptCount} 次调用</span><small data-read-watermark="asOf">{formatReadWatermarkTime(coverage.asOf)}</small></div>}
      {coverage && (!coverage.complete || coverage.omissions.length > 0) && <div className="workspace-activity-omissions"><strong>当前记录范围</strong><ul>{coverage.omissions.map((item, index) => <li key={index}>{item}</li>)}</ul>{!coverage.complete && <p>记录覆盖尚不完整，不能据此认定全部步骤均已记录。</p>}</div>}
      {page?.items.length ? <CreationProcessList items={page.items} objects={objects} assets={assets} onFocus={onFocus} onPreview={setPreview} onOpenRun={onOpenRun} /> : <Empty busy={loading} title="这里还没有创作步骤" body="保存编辑、上传素材或进行创作后，可在这里找到真实记录。" />}
      {page?.nextCursor && <button className="creation-process-more" type="button" disabled={moreBusy || loading} onClick={() => void more()}>{moreBusy && <LoaderCircle size={16} className="is-spinning" />}读取更多步骤</button>}{page && <p className="workspace-activity-note">已读取 {page.items.length} 条{page.nextCursor ? '，仍有更多记录' : '，已读到本次范围末尾'}。</p>}</>}
    {tab === 'versions' && <div className="creation-version-section"><div className="creation-version-save"><div><h2>留下一个创作版本</h2><p>先保存并核对当前项目，再冻结过程、对象和结果。不会触发生成。</p></div><label>版本名称<input value={name} maxLength={80} readOnly={!!pendingSave} onChange={event => setName(event.target.value)} placeholder="例如：第一版粗剪" /></label><button className="is-primary" type="button" disabled={!!action || !onSave || !!saveBlockedReason || !pendingSave && !name.trim()} onClick={() => void save()}>{action === 'save' ? <LoaderCircle size={16} className="is-spinning" /> : <Save size={16} />}{pendingSave ? '核对原保存' : retryRefusedEdits ? '重新保存当前版本' : '保存当前版本'}</button>{saveBlockedReason && <p className="workspace-activity-note">{saveBlockedReason}</p>}{pendingSave && <p className="workspace-activity-note">原保存结果待核对，继续使用同一次保存身份。</p>}{!pendingSave && retryRefusedEdits && <p className="workspace-activity-note">上次保存前检查未通过。修正后可重新保存，仍会核对权限与项目版本。</p>}</div>
      <div className="creation-version-list-heading"><h2>已保存版本</h2><button type="button" disabled={selected.length !== 2 || !!action} onClick={() => void compare()}>比较所选 {selected.length}/2</button></div>
      {versions.length ? <div className="creation-version-list">{versions.map(version => <article key={version.id}><label className="creation-version-choice"><input type="checkbox" checked={selected.includes(version.id)} disabled={!!action || !selected.includes(version.id) && selected.length >= 2} onChange={event => { setSelected(ids => event.target.checked ? [...ids, version.id] : ids.filter(id => id !== version.id)); setComparison(null); }} /><span><strong>{version.name}</strong><small>{format(version.createdAt)} · 项目版本 {version.projectRevision} · {version.entryCount} 条记录 · {version.assetCount} 份素材</small></span></label><div className="creation-version-actions"><button type="button" disabled={!!action} onClick={() => void openHistory(version.id)}>只读回看</button><button type="button" disabled={!!action} onClick={() => { setTab('shares'); void chooseShareVersion(version.id); }}>选择分享</button></div></article>)}</div> : <Empty title="还没有命名版本" body="先给当前进展取一个名字，之后可以回看和比较。" />}
      {comparison && <div className="creation-version-comparison"><h3>{versionName(comparison.leftId)} → {versionName(comparison.rightId)}</h3><p>新增 {comparison.added.length} 个对象，移除 {comparison.removed.length} 个，改变 {comparison.changed.length} 个；增加 {comparison.processAdded} 条过程记录。</p>{([['新增', comparison.added], ['移除', comparison.removed], ['改变', comparison.changed]] as const).map(([title, ids]) => ids.length > 0 && <div key={title}><strong>{title}</strong><ul>{ids.map(id => <li key={id}>{objects.find(object => object.id === id)?.title || `原对象 ${id.slice(0, 8)}`}</li>)}</ul></div>)}<p className="workspace-activity-note">比较两个保存版本，不会把历史内容写回当前项目。</p></div>}</div>}
    {tab === 'shares' && <div className="creation-share-section"><div className="creation-share-settings"><h2>准备只读分享</h2><p>选择一个保存版本，再逐项选择可以公开的媒体。先预览，确认后创建链接。</p><label>保存版本<select value={shareVersion} disabled={!!action || !!pendingPrepare} onChange={event => void chooseShareVersion(event.target.value)}><option value="">请选择版本</option>{versions.map(version => <option key={version.id} value={version.id}>{version.name}</option>)}</select></label>
      <fieldset disabled={!!action || !!pendingPrepare}><legend>分享内容</legend><label><input type="radio" name="creation-share-mode" checked={mode === 'result'} onChange={() => { setMode('result'); invalidate(); }} />仅结果</label><label><input type="radio" name="creation-share-mode" checked={mode === 'process'} onChange={() => { setMode('process'); invalidate(); }} />过程与结果</label></fieldset><label>链接有效期<select value={days} disabled={!!action || !!pendingPrepare} onChange={event => { setDays(Number(event.target.value)); invalidate(); }}><option value={1}>1 天</option><option value={7}>7 天</option><option value={30}>30 天</option></select></label>
      {shareDetail && <fieldset className="creation-share-assets" disabled={!!action || !!pendingPrepare}><legend>允许分享的媒体 · 默认均不公开</legend>{shareDetail.assets.length ? shareDetail.assets.map(asset => <div className="creation-share-asset-row" key={asset.id}><label><input type="checkbox" checked={assetIds.includes(asset.id)} onChange={event => { setAssetIds(ids => event.target.checked ? [...ids, asset.id] : ids.filter(id => id !== asset.id)); invalidate(); }} /><span>{asset.name || '未命名素材'}<small>{mediaKind(asset.mimeType)} · {size(asset.size)}</small></span></label><button type="button" onClick={() => setUseAsset(asset)}>使用条件</button></div>) : <p>这个版本没有可选媒体。</p>}</fieldset>}
      <button type="button" className="is-primary" disabled={!!action || !shareDetail} onClick={() => void prepare()}>{action === 'prepare' && <LoaderCircle size={16} className="is-spinning" />}{pendingPrepare ? '核对原预览' : '生成公开内容预览'}</button>{shareListPhase === 'loading' && <p className="workspace-activity-note" role="status">{softPreviewFollowupLabel('share', 'loading')}</p>}{shareListPhase === 'loadError' && <p className="workspace-activity-note" role="alert">{softPreviewFollowupLabel('share', 'loadError')}</p>}{shareListPhase === 'empty' && <p className="workspace-activity-note" role="status">{softPreviewSaveLabel('share', 'empty')}</p>}{sharePrepareNotReadyVisible({ phase: shareListPhase, shareVersion, detailLoading: action === 'share-detail', detailPresent: !!shareDetail }) && <p className="workspace-activity-note" role="status">{softPreviewSaveLabel('share', 'notReady')}</p>}{action === 'share-detail' && shareListPhase === 'ready' && <p className="workspace-activity-note" role="status">{softPreviewFollowupLabel('share', 'loading')}</p>}</div>
      {prepared?.state === 'prepared' && versionsFailed && shareListPhase !== 'loadError' && <p className="workspace-activity-note" role="status">{softPreviewFollowupLabel('share', 'loadError')}</p>}{shareSuccessOnScreen && notice !== softPreviewSaveLabel('share', 'success') && <p className="workspace-activity-note" role="status">{softPreviewSaveLabel('share', 'success')}</p>}
      {prepared && <><CreationSharePreview share={prepared} /><div className="creation-share-confirm"><p>有效期至 {format(prepared.expiresAt)} · {states[prepared.state]}</p><label><input type="checkbox" checked={ack} disabled={!['prepared', 'published'].includes(prepared.state)} onChange={event => setAck(event.target.checked)} />我已核对这些文字与媒体可以分享</label><div><button type="button" disabled={!!action || !ack || prepared.state !== 'prepared'} className="is-primary" onClick={() => void publish()}><Link2 size={16} />{writes.current.has(`publish:${prepared.id}`) && prepared.state === 'prepared' ? '核对原发布' : '创建只读分享链接'}</button><button type="button" disabled={!!action || !ack || !['prepared', 'published'].includes(prepared.state)} onClick={() => void download(prepared)}><Download size={16} />下载这份只读分享包</button>{prepared.state === 'prepared' && <button type="button" disabled={!!action} onClick={cancelSoftPreview}>取消这次预览</button>}</div></div></>}
      <h2 className="creation-share-list-title">分享记录</h2><p className="workspace-activity-note">链接到期或撤回后停止访问；已下载的分享包无法远程收回。</p><div className="creation-share-list">{shares.map(share => { const url = creationShareUrl(share.url); return <article key={share.id}><div><strong>{share.manifest.title}</strong><small>{share.mode === 'process' ? '过程与结果' : '仅结果'} · {states[share.state]} · 到期 {format(share.expiresAt)}</small></div><div className="creation-share-row-actions"><button type="button" disabled={!!action} onClick={() => { if (preparedRef.current?.state === 'prepared' && preparedRef.current.id !== share.id) setNotice(note => shareNoticeAfterSoftRetire(note, 'clearSuccess')); setPrepared(share); setAck(false); }}>查看公开内容</button>{share.state === 'published' && url && <><button type="button" onClick={() => void copyLink(share)}><Copy size={14} />复制链接</button><a href={url} target="_blank" rel="noopener noreferrer"><ExternalLink size={14} />打开只读页</a><button type="button" disabled={!!action} onClick={() => setRevokeTarget(share)}>撤回链接</button></>}</div></article>; })}</div>{!shares.length && <p className="workspace-activity-note">还没有分享记录。</p>}</div>}
    {useAsset && <AssetUseEditor projectId={projectId} branchId={branchId} asset={{ ...useAsset, projectId: libraryAssetSourceProject(snapshot, useAsset.id) ?? useAsset.projectId }} onClose={() => setUseAsset(null)} onSaved={() => { invalidate(); setNotice('使用条件已改变，请重新准备分享并核对公开内容。'); }} />}
    <Dialog open={!!history} onOpenChange={open => { if (!open) { historySeq.current++; setHistory(null); setHistoryPage(null); } }}>{history && <DialogContent className="creation-version-history canvas-surface"><DialogHeader><div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12, paddingRight: 32 }}><DialogTitle>{history.version.name}</DialogTitle><FunctionHelp topic="creation-records" compact /></div><DialogDescription>只读回看 · 保存于 {format(history.version.createdAt)}。不会执行工具、恢复采用或改变当前项目。</DialogDescription></DialogHeader><div className="creation-version-history-body"><div className="creation-history-actions"><button type="button" disabled={!!action} onClick={() => void archive()}><Download size={15} />下载完整工程</button><button type="button" disabled={!!action || !!copiedProject} onClick={() => void copy()}>从此版本另开方案</button>{copiedProject && onOpenProject && <button type="button" onClick={() => onOpenProject(copiedProject)}>打开新方案</button>}</div><p className="workspace-activity-note">完整工程包含原文稿与原媒体，请保存在自己的设备。另开方案只建新工程，不派创作任务。</p><h3>当时保存的对象</h3><ul className="creation-history-objects">{history.objects.map(object => <li key={object.id}><span>{object.title || object.kind}</span><small>{object.kind} · 版本 {object.revision}</small></li>)}</ul><h3>当时的结果素材</h3><div className="creation-history-assets">{history.assets.map(asset => <button type="button" key={asset.id} onClick={() => setPreview(asset)}>{asset.name || '原素材'}<small>{mediaKind(asset.mimeType)} · {size(asset.size)}</small></button>)}</div><h3>原始创作步骤</h3><CreationProcessList items={historyPage?.items ?? history.items} objects={history.objects} assets={history.assets} onPreview={setPreview} />{historyPage?.nextCursor && <button type="button" className="creation-process-more" disabled={!!action} onClick={() => void moreHistory()}>读取更多历史步骤</button>}</div></DialogContent>}</Dialog>
    <Dialog open={!!preview} onOpenChange={open => { if (!open) setPreview(null); }}>{preview && <DialogContent className="workspace-activity-preview canvas-surface"><DialogHeader><div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12, paddingRight: 32 }}><DialogTitle>{preview.name || '原结果素材'}</DialogTitle><FunctionHelp topic="creation-records" compact /></div><DialogDescription>读取原素材，不会重新生成或采用。</DialogDescription></DialogHeader>{preview.mimeType.startsWith('image/') ? <AiPreviewFrame media="image"><img src={fileUrl(preview.id)} alt={preview.name} /></AiPreviewFrame> : preview.mimeType.startsWith('audio/') ? <audio src={fileUrl(preview.id)} controls preload="metadata" /> : preview.mimeType.startsWith('video/') ? <AiPreviewFrame media="video"><video src={fileUrl(preview.id)} controls playsInline preload="metadata" /></AiPreviewFrame> : <p>这份文件保留在版本素材清单中。</p>}</DialogContent>}</Dialog>
    <Dialog open={!!revokeTarget} onOpenChange={open => { if (!open && action !== 'revoke') setRevokeTarget(null); }}>{revokeTarget && <DialogContent className="creation-share-revoke canvas-surface" onPointerDownOutside={event => event.preventDefault()}><DialogHeader><div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12, paddingRight: 32 }}><DialogTitle>撤回这条分享链接？</DialogTitle><FunctionHelp topic="creation-records" compact /></div><DialogDescription>接收者将不能继续打开「{revokeTarget.manifest.title}」。已经下载的文件仍由接收者保管。</DialogDescription></DialogHeader><div><button type="button" disabled={action === 'revoke'} onClick={() => setRevokeTarget(null)}>保留链接</button><button type="button" disabled={!!action} onClick={() => void revoke()}>确认撤回</button></div></DialogContent>}</Dialog>
  </section>;
}

function Empty({ busy = false, title, body }: { busy?: boolean; title: string; body: string }) { return <div className="workspace-activity-empty">{busy ? <LoaderCircle size={27} className="is-spinning" /> : <History size={27} />}<h2>{busy ? '正在读取记录' : title}</h2><p>{body}</p></div>; }

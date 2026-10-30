"use client";

import { useEffect, useRef, useState } from 'react';
import { Check, LoaderCircle, RefreshCw, Video } from 'lucide-react';
import { cancelCreativeVideo, claimCreativeToolOperation, releaseCreativeToolOperation, CreativeToolNotSubmittedError, executeCreativeVideo, prepareCreativeVideo, readCreativeVideo, validateCreativeVideoPreparation, type CreativeVideoCapabilities, type CreativeVideoPreparation, type CreativeVideoReceipt } from '@/lib/orafo/creative-tools';
import { shownError } from '@/lib/orafo/shown-error';
import { creativeAssetPreviewUrl, formatCreativeVideoFactsStrip } from '@/lib/orafo/creative-source-ui';
import type { Project } from '@/lib/studio';
import { CreativeSourcePicker } from './creative-tools';
import { AiPreviewFrame } from '@/components/ai-preview-mark';

const states = { prepared: '已检查原片，等待开始', running: '正在处理', succeeded: '新视频已保存为候选', failed: '处理失败', cancelled: '已停止', unknown: '处理结果待核对' };
export function CreativeVideoForm({ id, namespace, projects, writable, capabilities, capabilityError, onRefreshCapabilities, onOpenProject, onAssets }: { id: 'video-smoothing' | 'video-upscaler'; namespace: string; projects: Project[]; writable: boolean; capabilities?: CreativeVideoCapabilities; capabilityError: string; onRefreshCapabilities: () => void; onOpenProject: (id: string) => void; onAssets: () => void }) {
  const [source, setSource] = useState({ projectId: '', branchId: '', assetId: '' });
  const [parameter, setParameter] = useState(id === 'video-smoothing' ? 60 : 2);
  const [pending, setPending] = useState<CreativeVideoPreparation>();
  const [receipt, setReceipt] = useState<CreativeVideoReceipt>();
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [executing, setExecuting] = useState(false);
  const [attempted, setAttempted] = useState(false);
  const [blocked, setBlocked] = useState(false);
  const lock = useRef(false); const live = useRef(true);
  const executeLock = useRef(false);
  const storageKey = `orafo:creative-video:v1:${namespace}:${id}`;
  const engine = capabilities?.items.find(item => item.id === id);
  useEffect(() => {
    live.current = true;
    try {
      const raw = localStorage.getItem(storageKey);
      if (raw) {
        const original = validateCreativeVideoPreparation(JSON.parse(raw));
        if (original.kind !== id) throw new Error('原处理记录与当前工具不一致。');
        setPending(original); setSource({ projectId: original.projectId, branchId: original.branchId, assetId: original.sourceAssetId }); setParameter(original.targetFps ?? original.scale ?? 2);
        const execution = localStorage.getItem(`${storageKey}:execution:${original.operationId}`);
        if (execution) {
          const saved = JSON.parse(execution) as { operationId: string };
          if (saved.operationId !== original.operationId) throw new Error('原处理执行身份不一致，请保留原记录。');
          setAttempted(true);
        }
        setBusy(true); lock.current = true;
        void readCreativeVideo(original).then(value => { if (live.current) setReceipt(value); }).catch(cause => { if (live.current) setError(shownError(cause, '原处理结果尚未确认')); }).finally(() => { if (live.current) { setBusy(false); lock.current = false; } });
      }
    } catch (cause) { setBlocked(true); setError(shownError(cause, '无法读取原处理记录')); }
    return () => { live.current = false; };
  }, [storageKey, id]);
  async function recover() {
    if (!pending || lock.current) return;
    lock.current = true; setBusy(true); setError('');
    try { const value = await readCreativeVideo(pending); if (live.current) setReceipt(value); }
    catch (cause) { if (live.current) setError(shownError(cause, '原处理结果尚未确认，请保留原任务')); }
    finally { if (live.current) { lock.current = false; setBusy(false); } }
  }
  useEffect(() => {
    if (!pending || !(receipt?.state === 'running' || executing) || busy || error) return;
    const timer = window.setTimeout(() => { void recover(); }, 2500);
    return () => window.clearTimeout(timer);
  }, [pending, receipt, busy, error, executing]);
  async function prepare() {
    if (lock.current || pending || !engine?.available || !writable || blocked) return;
    lock.current = true; setBusy(true); setError('');
    try {
      const original = validateCreativeVideoPreparation({ operationId: crypto.randomUUID(), projectId: source.projectId, branchId: source.branchId, sourceAssetId: source.assetId, kind: id, ...(id === 'video-smoothing' ? { targetFps: parameter } : { scale: parameter }) });
      await claimCreativeToolOperation(storageKey, original);
      if (!live.current) { await releaseCreativeToolOperation(storageKey, original.operationId); return; }
      setPending(original);
      const value = await prepareCreativeVideo(original); if (live.current) setReceipt(value);
    } catch (cause) {
      if (cause instanceof CreativeToolNotSubmittedError && await releaseCreativeToolOperation(storageKey, cause.operationId)) setPending(undefined);
      if (live.current) setError(shownError(cause, '视频检查未完成，请读取原任务'));
    }
    finally { if (live.current) { lock.current = false; setBusy(false); } }
  }
  async function execute() {
    if (!pending || receipt?.state !== 'prepared' || lock.current || executeLock.current || attempted || !writable) return;
    executeLock.current = true; setExecuting(true); setError('');
    try {
      await claimCreativeToolOperation(`${storageKey}:execution:${pending.operationId}`, { operationId: pending.operationId, expectedDigest: receipt.digest });
      if (!live.current) { await releaseCreativeToolOperation(`${storageKey}:execution:${pending.operationId}`, pending.operationId); return; }
      setAttempted(true);
      const value = await executeCreativeVideo(pending, receipt.digest);
      if (live.current) setReceipt(value);
    }
    catch (cause) { if (live.current) setError(shownError(cause, '请核对原处理任务，不能重复开始')); }
    finally { if (live.current) { executeLock.current = false; setExecuting(false); } }
  }
  async function cancel() {
    if (!pending || lock.current || !writable) return;
    lock.current = true; setBusy(true); setError('');
    try { const value = await cancelCreativeVideo(pending); if (live.current) setReceipt(value); }
    catch (cause) { if (live.current) setError(shownError(cause, '停止结果待核对，请读取原任务')); }
    finally { if (live.current) { lock.current = false; setBusy(false); } }
  }
  async function newTask() {
    if (!pending || !receipt || !['succeeded', 'failed', 'cancelled'].includes(receipt.state) || busy || executing) return;
    try {
      await releaseCreativeToolOperation(`${storageKey}:execution:${pending.operationId}`, pending.operationId);
      if (!await releaseCreativeToolOperation(storageKey, pending.operationId)) throw new Error('另一窗口已更新原任务，请刷新核对。');
      setPending(undefined); setReceipt(undefined); setError(''); setAttempted(false);
    } catch (cause) { setError(shownError(cause, '原处理记录无法清理')); }
  }
  return <>
    <div className={`ct-engine${engine?.available ? ' is-ready' : ''}`}><Video size={18} /><div><strong>{engine?.available ? engine.engine : '本地 AI 引擎未就绪'}</strong><p>{engine?.available ? '在本机处理，新视频保留原片来源。' : engine?.reason || capabilityError || '正在检查处理服务…'}</p></div><button type="button" aria-label="重新检查视频引擎" onClick={onRefreshCapabilities}><RefreshCw size={15} /></button></div>
    {!pending && <form onSubmit={event => { event.preventDefault(); void prepare(); }}><fieldset disabled={busy || blocked || !writable} className="ct-inputs">
      <CreativeSourcePicker projects={projects} kind="video" projectId={source.projectId} assetId={source.assetId} onAssets={onAssets} onChange={value => setSource({ projectId: value.projectId, branchId: value.snapshot?.project.branchId ?? '', assetId: value.assetId })} />
      <label>{id === 'video-smoothing' ? '目标帧率' : '放大倍率'}<select value={parameter} onChange={event => setParameter(Number(event.target.value))}>{(id === 'video-smoothing' ? [30, 60] : [2, 4]).map(value => <option key={value} value={value}>{value}{id === 'video-smoothing' ? ' 帧/秒' : ' 倍'}</option>)}</select></label>
    </fieldset><p className="ct-note">先检查真实帧率、尺寸、音轨和处理上限，再开始处理。</p><button className="primary-button" type="submit" disabled={busy || blocked || !writable || !engine?.available || !source.assetId}>{busy && <LoaderCircle size={16} className="ct-spin" />}检查原片</button></form>}
    {receipt && <section className="ct-video-receipt" aria-live="polite"><h2>{receipt.state === 'succeeded' && <Check size={18} />}{states[receipt.state]}</h2><dl className="ct-facts"><div><dt>原片</dt><dd>{receipt.sourceFacts.width} × {receipt.sourceFacts.height}</dd></div><div><dt>帧率</dt><dd>{(receipt.sourceFacts.fpsNumerator / receipt.sourceFacts.fpsDenominator).toFixed(2)} 帧/秒</dd></div><div><dt>时长</dt><dd>{(receipt.sourceFacts.durationMs / 1000).toFixed(2)} 秒</dd></div><div><dt>处理目标</dt><dd>{receipt.targetFps ? `${receipt.targetFps} 帧/秒` : `${receipt.scale} 倍`}</dd></div></dl>
      {receipt.error && <p role="alert" className="ct-error">{receipt.error}</p>}
      {receipt.output && <><div className="ct-compare" aria-label="原片与处理后候选对照"><figure className="ct-compare-pane"><figcaption>原片</figcaption><video controls preload="metadata" src={creativeAssetPreviewUrl(receipt.source.assetId)} aria-label="原片" /><p className="ct-source-facts">{formatCreativeVideoFactsStrip(receipt.sourceFacts, "原片")}</p></figure><figure className="ct-compare-pane"><figcaption>处理后候选</figcaption><AiPreviewFrame media="video"><video controls preload="metadata" src={receipt.output.url} aria-label="处理后视频" /></AiPreviewFrame><p className="ct-source-facts">{formatCreativeVideoFactsStrip(receipt.output.facts, "候选")}</p></figure></div><p>新视频保留为未采用候选，请对照原片检查画面与声音；本页不自动采用。</p><div className="ct-actions"><a className="secondary-button" href={receipt.output.url} download>下载新视频</a><button type="button" className="primary-button" onClick={() => onOpenProject(receipt.projectId)}>回工程检查</button></div></>}
      {receipt.state === 'prepared' && !attempted && <button className="primary-button" type="button" disabled={busy || executing || !writable} onClick={() => { void execute(); }}>开始本地 AI 处理</button>}
      {executing && <p role="status">处理请求已发送，可读取进度或停止。</p>}
      {(receipt.state === 'running' || receipt.state === 'prepared') && <button type="button" className="ct-text-button" disabled={busy || !writable} onClick={() => { void cancel(); }}>停止处理</button>}
      {['succeeded', 'failed', 'cancelled'].includes(receipt.state) && <button type="button" className="ct-text-button" disabled={busy || executing} onClick={() => { void newTask(); }}>处理另一段视频</button>}
    </section>}
    {pending && <div className="ct-pending"><button type="button" className="secondary-button" disabled={busy} onClick={() => { void recover(); }}><RefreshCw size={15} />{busy ? '处理中…' : '读取原任务'}</button><small>本地处理 {pending.operationId}</small></div>}
    {!writable && <p className="ct-note">当前账户只有查看权限。</p>}{error && <p role="alert" className="ct-error">{error}</p>}
  </>;
}

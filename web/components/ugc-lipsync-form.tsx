"use client";

import { useEffect, useRef, useState } from 'react';
import { Check, LoaderCircle, RefreshCw, ScanFace } from 'lucide-react';
import { z } from 'zod';
import { claimCreativeToolOperation, CreativeToolNotSubmittedError, releaseCreativeToolOperation } from '@/lib/orafo/creative-tools';
import { cancelUgcLipsync, executeUgcLipsync, getUgcLipsync, matchUgcLipsyncReceipt, prepareUgcLipsync, validateUgcLipsyncPreparation, type UgcLipsyncCapabilities, type UgcLipsyncOperation } from '@/lib/orafo/ugc-lipsync';
import { shownError } from '@/lib/orafo/shown-error';
import { OrafoApiError } from '@/lib/orafo/http';
import type { Project } from '@/lib/studio';
import { CreativeMediaSourcePicker, type CreativeMediaSelection } from './creative-media-source';
import './ugc-lipsync-form.css';
import { externalCapabilityUnavailableNote } from "@/lib/orafo/external-capability-gates";
import { CreativeMediaPreview, CreativeVideoComparison } from './creative-media-review';
import { assetUrl } from '@/lib/orafo/mapping';

const uuid = z.string().uuid();
const journalSchema = z.object({ operationId: uuid, projectId: uuid, branchId: uuid, videoAssetId: uuid, audioAssetId: uuid }).strict();
type Journal = z.infer<typeof journalSchema>;
const fields = [
  { key: 'video', label: '人物视频原件', kind: 'video' as const, acceptedMimes: ['video/mp4', 'video/webm', 'video/quicktime'], uniqueTake: true },
  { key: 'audio', label: '口播音频原件', kind: 'audio' as const, acceptedMimes: ['audio/wav', 'audio/x-wav', 'audio/mpeg', 'audio/mp4', 'audio/aac', 'audio/ogg'], uniqueTake: true },
];
const states: Record<UgcLipsyncOperation['state'], string> = { prepared: '素材已检查，等待开始', running: '正在同步口型', unknown: '原处理结果待核对', succeeded: '口型视频已保存为候选', failed: '口型处理失败', cancelled: '口型处理已停止' };
const terminal = (state: string) => ['succeeded', 'failed', 'cancelled'].includes(state);
async function readOriginal(original: Journal) {
  return matchUgcLipsyncReceipt(await getUgcLipsync(original.projectId, original.branchId, original.operationId), original.projectId, original.branchId, original.operationId, original);
}

export type UgcLipsyncFormProps = { namespace: string; projects: Project[]; writable: boolean; capabilities?: UgcLipsyncCapabilities; capabilityError: string; onRefreshCapabilities: () => void; onOpenProject: (id: string) => void; onAssets: () => void; initialProjectId?: string };

export function UgcLipsyncForm({ namespace, projects, writable, capabilities, capabilityError, onRefreshCapabilities, onOpenProject, onAssets, initialProjectId }: UgcLipsyncFormProps) {
  const [source, setSource] = useState<CreativeMediaSelection>({ projectId: initialProjectId ?? '', branchId: '', sources: {} });
  const [pending, setPending] = useState<Journal>();
  const [receipt, setReceipt] = useState<UgcLipsyncOperation>();
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [executing, setExecuting] = useState(false);
  const [attempted, setAttempted] = useState(false);
  const [blocked, setBlocked] = useState(false);
  const storageKey = `orafo:creative-lipsync:v1:${namespace}`;
  const currentKey = useRef(storageKey); currentKey.current = storageKey;
  const live = useRef(true); const readLock = useRef(false); const executionLock = useRef(false);
  const active = (key: string) => live.current && currentKey.current === key;

  useEffect(() => {
    let mounted = true; live.current = true; readLock.current = false; executionLock.current = false;
    setPending(undefined); setReceipt(undefined); setError(''); setBlocked(false); setAttempted(false); setBusy(false); setExecuting(false);
    try {
      const raw = localStorage.getItem(storageKey);
      if (raw) {
        if (raw.length > 20_000) throw new Error('原处理记录无法核对，请保留记录。');
        const original = journalSchema.parse(JSON.parse(raw));
        const { projectId: _projectId, ...input } = original; validateUgcLipsyncPreparation(input);
        setPending(original);
        const savedExecution = localStorage.getItem(`${storageKey}:execution:${original.operationId}`);
        if (savedExecution) {
          const execution = z.object({ operationId: uuid, expectedDigest: z.string().min(1) }).strict().parse(JSON.parse(savedExecution));
          if (execution.operationId !== original.operationId) throw new Error('原处理执行身份不一致，请保留记录。');
          setAttempted(true);
        }
        readLock.current = true; setBusy(true);
        void readOriginal(original).then(value => { if (mounted) setReceipt(value); }).catch(cause => { if (mounted) setError(shownError(cause, '原口型处理尚未确认，请读取原任务。')); }).finally(() => { if (mounted) { readLock.current = false; setBusy(false); } });
      }
    } catch (cause) { setBlocked(true); setError(shownError(cause, '无法读取本浏览器的口型处理记录。')); }
    return () => { mounted = false; live.current = false; };
  }, [storageKey]);

  async function recover() {
    if (!pending || readLock.current) return;
    const key = storageKey; readLock.current = true; setBusy(true); setError('');
    try { const result = await readOriginal(pending); if (active(key)) setReceipt(result); }
    catch (cause) { if (active(key)) setError(shownError(cause, '原处理结果待核对，请保留原任务。')); }
    finally { if (active(key)) { readLock.current = false; setBusy(false); } }
  }
  useEffect(() => {
    if (!pending || !(receipt?.state === 'running' || executing) || busy || error) return;
    const timer = window.setTimeout(() => { void recover(); }, 2500);
    return () => window.clearTimeout(timer);
  }, [pending, receipt, executing, busy, error]);

  async function prepare() {
    if (pending || readLock.current || blocked || !writable || !capabilities?.available) return;
    const key = storageKey; readLock.current = true; setBusy(true); setError('');
    try {
      const original = journalSchema.parse({ operationId: crypto.randomUUID(), projectId: source.projectId, branchId: source.branchId, videoAssetId: source.sources.video?.assetId, audioAssetId: source.sources.audio?.assetId });
      const { projectId, ...input } = original; validateUgcLipsyncPreparation(input);
      await claimCreativeToolOperation(key, original);
      if (!active(key)) { await releaseCreativeToolOperation(key, original.operationId); return; }
      if (active(key)) setPending(original);
      const result = await prepareUgcLipsync(projectId, input);
      if (active(key)) setReceipt(matchUgcLipsyncReceipt(result, original.projectId, original.branchId, original.operationId, original));
    } catch (cause) {
      if (cause instanceof CreativeToolNotSubmittedError) {
        try { if (await releaseCreativeToolOperation(key, cause.operationId) && active(key)) setPending(undefined); }
        catch { /* Keep the original journal if another window changed it. */ }
      }
      if (active(key)) setError(shownError(cause, '素材检查未完成，请读取原任务。'));
    } finally { if (active(key)) { readLock.current = false; setBusy(false); } }
  }

  async function execute() {
    if (!pending || receipt?.state !== 'prepared' || attempted || executionLock.current || readLock.current || !writable) return;
    const key = storageKey; executionLock.current = true; setExecuting(true); setError('');
    try {
      await claimCreativeToolOperation(`${key}:execution:${pending.operationId}`, { operationId: pending.operationId, expectedDigest: receipt.digest });
      if (!active(key)) { await releaseCreativeToolOperation(`${key}:execution:${pending.operationId}`, pending.operationId); return; }
      if (active(key)) setAttempted(true);
      const result = await executeUgcLipsync(pending.projectId, pending.branchId, pending.operationId, receipt.digest);
      if (active(key)) setReceipt(matchUgcLipsyncReceipt(result, pending.projectId, pending.branchId, pending.operationId, pending, receipt.digest));
    } catch (cause) {
      if (cause instanceof OrafoApiError && cause.status >= 400 && cause.status < 500 && ![408, 429].includes(cause.status)) {
        try {
          const original = await readOriginal(pending);
          if (active(key)) setReceipt(original);
          if (original.state === 'prepared' && original.digest === receipt.digest && await releaseCreativeToolOperation(`${key}:execution:${pending.operationId}`, pending.operationId) && active(key)) setAttempted(false);
        } catch { /* An uncertain refusal keeps the original execution marker. */ }
      }
      if (active(key)) setError(shownError(cause, '口型处理结果待核对，请读取原任务，不要重复开始。'));
    }
    finally { if (active(key)) { executionLock.current = false; setExecuting(false); } }
  }
  async function cancel() {
    if (!pending || readLock.current || !writable) return;
    const key = storageKey; readLock.current = true; setBusy(true); setError('');
    try { const result = await cancelUgcLipsync(pending.projectId, pending.branchId, pending.operationId); if (active(key)) setReceipt(matchUgcLipsyncReceipt(result, pending.projectId, pending.branchId, pending.operationId, pending)); }
    catch (cause) { if (active(key)) setError(shownError(cause, '停止结果待核对，请读取原任务。')); }
    finally { if (active(key)) { readLock.current = false; setBusy(false); } }
  }
  async function reset() {
    if (!pending || !receipt || !terminal(receipt.state) || busy || executing) return;
    try {
      await releaseCreativeToolOperation(`${storageKey}:execution:${pending.operationId}`, pending.operationId);
      if (!await releaseCreativeToolOperation(storageKey, pending.operationId)) throw new Error('另一窗口已更新记录，请重新读取。');
      setPending(undefined); setReceipt(undefined); setAttempted(false); setError('');
    } catch (cause) { setError(shownError(cause, '原处理记录尚未清理，请保留原任务。')); }
  }

  return <div className="uls-form">
    <div className={`ct-engine${capabilities?.available ? ' is-ready' : ''}`}><ScanFace size={19} /><div><strong>{capabilities?.available ? capabilities.engine : '口型引擎未就绪'}</strong><p>{capabilities?.available ? '将原口播驱动到人物口部，输出单独的新视频候选。' : capabilities?.reason || capabilityError || '正在检查口型处理服务…'}</p></div><button type="button" aria-label="重新检查口型引擎" onClick={onRefreshCapabilities}><RefreshCw size={15} /></button></div>
    {capabilities && !capabilities.available ? <p className="ct-note" role="note">{externalCapabilityUnavailableNote("musetalk-gpu")}</p> : null}
    {!pending && <form onSubmit={event => { event.preventDefault(); void prepare(); }}>
      <CreativeMediaSourcePicker projects={projects} fields={fields} value={source} onChange={setSource} disabled={busy || blocked || !writable} onAssets={onAssets} />
      {source.branchId && source.sources.video?.assetId && <CreativeMediaPreview key={source.sources.video.assetId} asset={{ id: source.sources.video.assetId }} kind="video" label="选中人物视频预览" />}
      {source.branchId && source.sources.audio?.assetId && <CreativeMediaPreview key={source.sources.audio.assetId} asset={{ id: source.sources.audio.assetId }} kind="audio" label="选中原口播试听" />}
      <p className="ct-note">选择同一工程内的单人正面视频与口播音频，最长 {Math.min(capabilities?.limits.maxDurationMs ?? 10_000, 10_000) / 1000} 秒，画面不超过 720p 像素量、30 帧/秒，两段时长差不超过 0.1 秒。先核对素材，再明确开始。</p>
      <button className="primary-button" type="submit" disabled={!writable || blocked || busy || !capabilities?.available || !source.branchId || !source.sources.video?.assetId || !source.sources.audio?.assetId}>{busy && <LoaderCircle size={16} className="ct-spin" />}检查视频与口播</button>
    </form>}
    {receipt && <section className="uls-receipt" aria-live="polite"><h2>{receipt.state === 'succeeded' && <Check size={18} />}{states[receipt.state]}</h2>
      <dl className="ct-facts"><div><dt>原人物视频</dt><dd>{receipt.videoFacts.width} × {receipt.videoFacts.height} · {(receipt.videoFacts.durationMs / 1000).toFixed(2)} 秒</dd></div><div><dt>原口播音频</dt><dd>{(receipt.audioFacts.durationMs / 1000).toFixed(2)} 秒 · {receipt.audioFacts.sampleRate} Hz</dd></div><div><dt>处理引擎</dt><dd>{receipt.engine}</dd></div><div><dt>保存位置</dt><dd>原工程的新候选</dd></div></dl>
      {receipt.state === 'prepared' && <p className="ct-note">已固定这两份原件。开始后会修改人物口部，请在完成后实看嘴型、声音和面部稳定性。</p>}
      {receipt.error && <p className="ct-error" role="alert">{receipt.error}</p>}
      <CreativeMediaPreview asset={{ id: receipt.audio.assetId, durationMs: receipt.audioFacts.durationMs }} kind="audio" label="原口播音频试听" />
      {!receipt.output && <CreativeMediaPreview asset={{ id: receipt.video.assetId, width: receipt.videoFacts.width, height: receipt.videoFacts.height, durationMs: receipt.videoFacts.durationMs }} kind="video" label="已核对人物原视频" />}
      {receipt.output && <><CreativeVideoComparison originalUrl={assetUrl(receipt.video.assetId)} candidateUrl={receipt.output.url} originalId={receipt.video.assetId} candidateId={receipt.output.assetId} originalDurationMs={receipt.videoFacts.durationMs} candidateDurationMs={receipt.output.facts.durationMs} candidateLabel="口型同步候选视频" /><p className="ct-note">新视频尚未采用。请先检查嘴型、音画同步和原人物特征。</p><div className="ct-actions"><a href={receipt.output.url} download className="secondary-button">下载新视频</a><button type="button" className="primary-button" onClick={() => onOpenProject(receipt.projectId)}>回工程检查候选</button></div></>}
      <div className="ct-actions">
        {receipt.state === 'prepared' && !attempted && <button type="button" className="primary-button" disabled={busy || executing || !writable} onClick={() => { void execute(); }}>开始口型同步</button>}
        {!terminal(receipt.state) && <button type="button" className="secondary-button" disabled={busy || !writable} onClick={() => { void cancel(); }}>停止原处理</button>}
        {terminal(receipt.state) && <button type="button" className="ct-text-button" disabled={busy || executing} onClick={() => { void reset(); }}>处理另一段视频</button>}
      </div>
      {executing && <p className="ct-note" role="status">开始请求已发送，可以读取进度或停止原处理。</p>}
      {receipt.state === 'prepared' && attempted && !executing && <p className="ct-note">这项任务已发送过开始请求，请继续读取原处理结果。</p>}
    </section>}
    {pending && <div className="ct-pending"><button type="button" className="secondary-button" disabled={busy} onClick={() => { void recover(); }}><RefreshCw size={15} />{busy ? '正在读取…' : '读取原任务'}</button><small>原处理 {pending.operationId}</small></div>}
    {!writable && <p className="ct-note">当前账户只有查看权限。</p>}{error && <p className="ct-error" role="alert">{error}</p>}
  </div>;
}

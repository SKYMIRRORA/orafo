"use client";

import { useEffect, useRef, useState } from 'react';
import { ImagePlus, RefreshCw } from 'lucide-react';
import { confirmCreativeToolImage, createCreativeToolImagePending, parseCreativeToolImagePending, quoteCreativeToolImage, readCreativeToolImage, type CreativeToolImagePending, type CreativeToolImageQuote } from '@/lib/orafo/creative-tool-generation';
import { claimCreativeToolOperation, releaseCreativeToolOperation, CreativeToolNotSubmittedError, type CreativeToolReceipt } from '@/lib/orafo/creative-tools';
import type { Capability, RunRow } from '@/lib/orafo/runtime';
import { shownError } from '@/lib/orafo/shown-error';

export function CreativeToolImage({ receipt, namespace, capabilities, writable }: { receipt: CreativeToolReceipt; namespace: string; capabilities?: Capability[]; writable: boolean }) {
  const [quote, setQuote] = useState<CreativeToolImageQuote>();
  const [pending, setPending] = useState<CreativeToolImagePending>();
  const [run, setRun] = useState<RunRow>();
  const [busy, setBusy] = useState(false);
  const [blocked, setBlocked] = useState(false);
  const [error, setError] = useState('');
  const lock = useRef(false); const live = useRef(true);
  const key = `orafo:creative-image:v1:${namespace}:${receipt.operationId}`;
  useEffect(() => {
    live.current = true;
    try {
      const raw = localStorage.getItem(key);
      if (raw) {
        const original = parseCreativeToolImagePending(JSON.parse(raw));
        if (original.operationId !== receipt.operationId || original.projectId !== receipt.projectId || original.branchId !== receipt.branchId || original.targetObjectId !== receipt.targetEntityId) throw new Error('原图片请求与当前工程不一致，暂不能生成。');
        setPending(original); setQuote(original); setBusy(true); lock.current = true;
        void readCreativeToolImage(original).then(value => { if (live.current) setRun(value); }).catch(cause => { if (live.current) setError(shownError(cause, '请读取原图片任务确认结果')); }).finally(() => { if (live.current) { lock.current = false; setBusy(false); } });
      }
    } catch (cause) { setBlocked(true); setError(shownError(cause, '无法读取原图片任务记录')); }
    return () => { live.current = false; };
  }, [key, receipt]);
  async function getQuote() {
    if (lock.current || !writable || blocked || pending) return;
    lock.current = true; setBusy(true); setError('');
    try { const value = await quoteCreativeToolImage(receipt, capabilities ?? []); if (live.current) setQuote(value); }
    catch (cause) { if (live.current) setError(shownError(cause, '当前无法获取图片报价')); }
    finally { if (live.current) { lock.current = false; setBusy(false); } }
  }
  async function confirm() {
    if (lock.current || !quote || pending || !writable || blocked) return;
    lock.current = true; setBusy(true); setError('');
    try {
      const original = createCreativeToolImagePending(quote, crypto.randomUUID());
      await claimCreativeToolOperation(key, original);
      if (!live.current) { await releaseCreativeToolOperation(key, original.runId); return; }
      setPending(original);
      const value = await confirmCreativeToolImage(original);
      if (!live.current) return;
      if (value.state === 'quote_changed') {
        if (!await releaseCreativeToolOperation(key, original.runId)) throw new Error('另一窗口已更新原图片任务，请刷新核对。');
        setPending(undefined); setQuote(value.quote); setError('模型或报价已变化，请核对新报价，再确认生成。');
      } else setRun(value.run);
    } catch (cause) {
      if (cause instanceof CreativeToolNotSubmittedError && await releaseCreativeToolOperation(key, cause.operationId)) { setPending(undefined); setQuote(undefined); }
      if (live.current) setError(shownError(cause, '请保留原图片身份并读取任务'));
    }
    finally { if (live.current) { lock.current = false; setBusy(false); } }
  }
  async function recover() {
    if (lock.current || !pending) return;
    lock.current = true; setBusy(true); setError('');
    try { const value = await readCreativeToolImage(pending); if (live.current) setRun(value); }
    catch (cause) { if (live.current) setError(shownError(cause, '原图片结果仍待核对')); }
    finally { if (live.current) { lock.current = false; setBusy(false); } }
  }
  return <section className="ct-image-production"><h3>制作图片</h3>{!pending && !quote && <button type="button" className="secondary-button" onClick={() => { void getQuote(); }} disabled={busy || !writable || blocked}><ImagePlus size={15} />{busy ? '读取报价…' : '查看单张图片报价'}</button>}
    {quote && <div className="ct-quote"><p><strong>{quote.quote.credits} 积分</strong><span>1 张图片 · {quote.size}</span></p><small>{quote.model}</small>{!pending && <button type="button" className="primary-button" disabled={busy || !writable || blocked} onClick={() => { void confirm(); }}>确认生成 · {quote.quote.credits} 积分</button>}</div>}
    {run && <p role="status">{run.state === 'succeeded' ? '图片任务已完成，请在原工程检查候选。' : run.state === 'failed' ? '图片任务失败，请在原工程查看原回执。' : run.state === 'cancelled' ? '图片任务已停止。' : '已提交原图片任务，可读取最新状态。'}</p>}
    {pending && <div className="ct-pending"><button type="button" className="secondary-button" disabled={busy} onClick={() => { void recover(); }}><RefreshCw size={15} />{busy ? '读取中…' : '读取原图片任务'}</button><small>Run {pending.runId}</small></div>}
    {!writable && <p className="ct-note">当前账户只有查看权限，不能获取报价或确认生成。</p>}
    {blocked && !error && <p className="ct-note">原图片任务记录异常，暂不能继续；请保留原身份后刷新核对。</p>}
    {error && <p role="alert" className="ct-error">{error}</p>}
  </section>;
}

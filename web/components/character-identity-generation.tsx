"use client";

import { useEffect, useRef, useState } from 'react';
import { ImagePlus, RefreshCw } from 'lucide-react';
import { confirmCharacterIdentityImage, createCharacterIdentityImagePending, parseCharacterIdentityImagePending, quoteCharacterIdentityImage, readCharacterIdentityImage, type CharacterIdentityBinding, type CharacterIdentityImagePending, type CharacterIdentityImageQuote } from '@/lib/orafo/character-identity';
import { claimCreativeToolOperation, CreativeToolNotSubmittedError, releaseCreativeToolOperation } from '@/lib/orafo/creative-tools';
import { shownError } from '@/lib/orafo/shown-error';
import type { RunRow } from '@/lib/orafo/runtime';

const terminal = (run?: RunRow) => !!run && ['succeeded', 'failed', 'cancelled'].includes(run.state);

/** One original image request survives navigation independently of the selected identity. */
export function CharacterIdentityGeneration({ namespace, binding, writable, onOpenProject }: { namespace: string; binding?: CharacterIdentityBinding; writable: boolean; onOpenProject: (id: string) => void }) {
  const [scene, setScene] = useState('');
  const [ratio, setRatio] = useState('1:1');
  const [quote, setQuote] = useState<CharacterIdentityImageQuote>();
  const [pending, setPending] = useState<CharacterIdentityImagePending>();
  const [run, setRun] = useState<RunRow>();
  const [busy, setBusy] = useState(false);
  const [blocked, setBlocked] = useState(false);
  const [error, setError] = useState('');
  const key = `orafo:creative-character-image:v1:${namespace}`;
  const currentKey = useRef(key); currentKey.current = key;
  const mounted = useRef(true); const lock = useRef(false);
  const active = (originalKey: string) => mounted.current && currentKey.current === originalKey;

  useEffect(() => {
    let live = true; mounted.current = true; lock.current = false;
    setQuote(undefined); setPending(undefined); setRun(undefined); setBusy(false); setBlocked(false); setError(''); setScene(''); setRatio('1:1');
    try {
      const raw = localStorage.getItem(key);
      if (raw) {
        if (raw.length > 100_000) throw new Error('原人物图片记录过长，无法核对，请保留记录。');
        const original = parseCharacterIdentityImagePending(JSON.parse(raw));
        setPending(original); setQuote(original); setBusy(true); lock.current = true;
        void readCharacterIdentityImage(original).then(value => { if (live) setRun(value); }).catch(cause => { if (live) setError(shownError(cause, '原人物图片结果待核对，请读取原任务。')); }).finally(() => { if (live) { lock.current = false; setBusy(false); } });
      }
    } catch (cause) { setBlocked(true); setError(shownError(cause, '本浏览器的原人物图片记录无法核对。')); }
    return () => { live = false; mounted.current = false; };
  }, [key]);

  useEffect(() => { if (!pending) { setQuote(undefined); setError(''); } }, [binding?.id]);

  async function getQuote() {
    if (!binding || pending || blocked || lock.current || !writable) return;
    const originalKey = key; lock.current = true; setBusy(true); setQuote(undefined); setError('');
    try { const result = await quoteCharacterIdentityImage(binding, scene, undefined, ratio); if (active(originalKey)) setQuote(result); }
    catch (cause) { if (active(originalKey)) setError(shownError(cause, '当前无法读取人物图片报价。')); }
    finally { if (active(originalKey)) { lock.current = false; setBusy(false); } }
  }
  async function confirm() {
    if (!quote || pending || blocked || lock.current || !writable || binding?.id !== quote.binding.id) return;
    const originalKey = key; lock.current = true; setBusy(true); setError('');
    let original: CharacterIdentityImagePending | undefined;
    try {
      original = createCharacterIdentityImagePending(quote, crypto.randomUUID());
      await claimCreativeToolOperation(originalKey, original);
      if (!active(originalKey)) { await releaseCreativeToolOperation(originalKey, original.runId); return; }
      setPending(original);
      const result = await confirmCharacterIdentityImage(original);
      if (!active(originalKey)) return;
      if (result.state === 'quote_changed') {
        if (!await releaseCreativeToolOperation(originalKey, original.runId)) throw new Error('另一窗口已更新原图片任务，请读取原记录。');
        setPending(undefined); setQuote(result.quote); setError('模型或报价已变化，请核对新报价，再确认生成。');
      } else setRun(result.run);
    } catch (cause) {
      if (cause instanceof CreativeToolNotSubmittedError && original) {
        try { if (await releaseCreativeToolOperation(originalKey, original.runId) && active(originalKey)) { setPending(undefined); setQuote(undefined); } } catch { /* Preserve a journal owned by another window. */ }
      }
      if (active(originalKey)) setError(shownError(cause, '人物图片结果待核对，请保留原任务并读取。'));
    } finally { if (active(originalKey)) { lock.current = false; setBusy(false); } }
  }
  async function recover() {
    if (!pending || lock.current) return;
    const originalKey = key; lock.current = true; setBusy(true); setError('');
    try { const result = await readCharacterIdentityImage(pending); if (active(originalKey)) setRun(result); }
    catch (cause) { if (active(originalKey)) setError(shownError(cause, '原人物图片仍待核对，请保留原任务。')); }
    finally { if (active(originalKey)) { lock.current = false; setBusy(false); } }
  }
  async function finish() {
    if (!pending || !terminal(run) || lock.current) return;
    const originalKey = key; lock.current = true; setBusy(true); setError('');
    try {
      if (!await releaseCreativeToolOperation(originalKey, pending.runId)) throw new Error('原图片记录已变化，请重新读取。');
      if (active(originalKey)) { setPending(undefined); setQuote(undefined); setRun(undefined); setScene(''); }
    } catch (cause) { if (active(originalKey)) setError(shownError(cause, '原图片记录尚未核对完成。')); }
    finally { if (active(originalKey)) { lock.current = false; setBusy(false); } }
  }

  if (!binding && !pending && !blocked) return null;
  const fixed = pending?.binding ?? quote?.binding ?? binding;
  return <section className="cip-generation"><h2>用固定人物制作图片</h2>
    {fixed && <p className="ct-note">使用「{fixed.version.name}」第 {fixed.version.number} 版与这一版的基准原图。生成结果保存为未采用候选，核对后再决定是否使用。</p>}
    {!pending && binding && <form onSubmit={event => { event.preventDefault(); void getQuote(); }}><fieldset className="ct-inputs" disabled={busy || blocked || !writable}>
      <label>本张的场景与表演<textarea required rows={3} maxLength={12000} value={scene} placeholder="写服装、动作、表情和环境；长期人物特征会随固定版本一同传给图片模型。" onChange={event => { setScene(event.target.value); setQuote(undefined); }} /></label>
      <label>画面比例<select value={ratio} onChange={event => { setRatio(event.target.value); setQuote(undefined); }}>{['1:1', '16:9', '9:16', '4:3', '3:4'].map(value => <option value={value} key={value}>{value}</option>)}</select></label>
    </fieldset><button type="submit" className="secondary-button" disabled={busy || blocked || !writable || !scene.trim()}><ImagePlus size={16} />{busy ? '正在读取报价…' : '查看单张图片报价'}</button></form>}
    {quote && <div className="ct-quote"><p><strong>{quote.quote.credits} 积分</strong><span>1 张图片 · {quote.size}</span></p><small>{quote.model}</small>{!pending && <button type="button" className="primary-button" disabled={busy || blocked || !writable || binding?.id !== quote.binding.id} onClick={() => { void confirm(); }}>确认生成 · {quote.quote.credits} 积分</button>}</div>}
    {run && <p className="ct-note" role="status">{run.state === 'succeeded' ? '人物图片已完成。请在原工程逐张核对五官、发型、体型和识别点。' : run.state === 'failed' ? '原图片任务失败，可在原工程查看回执。' : run.state === 'cancelled' ? '原图片任务已停止。' : '原图片任务已提交，请读取最新状态。'}</p>}
    {pending && <div className="ct-pending"><button type="button" className="secondary-button" disabled={busy} onClick={() => { void recover(); }}><RefreshCw size={15} />{busy ? '正在读取…' : '读取原人物图片任务'}</button><small>Run {pending.runId}</small><div className="ct-actions"><button type="button" className="ct-text-button" onClick={() => onOpenProject(pending.projectId)}>回原工程检查候选</button>{terminal(run) && <button type="button" className="ct-text-button" disabled={busy} onClick={() => { void finish(); }}>已核对，制作另一张</button>}</div></div>}
    {error && <p className="ct-error" role="alert">{error}</p>}
  </section>;
}

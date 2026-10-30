"use client";

import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { useSession } from './auth-gate';
import { useEditorDraft } from '@/lib/orafo/use-editor-draft';
import { captureExampleFillPrior, type ExampleFillSnapshot } from '@/lib/orafo/example-fill-undo';
import { useDraftPosition } from '@/lib/orafo/use-draft-position';
import { draftObject, draftString } from '@/lib/orafo/editor-draft';
import { EditorDraftStatus } from './editor-draft-status';
import { Check, Copy, Download, LoaderCircle, Play, RotateCcw } from 'lucide-react';
import { FunctionHelp, useHelpPreservedOperation } from './function-help';
import QRCode from 'qrcode';
import type { LocalUtility } from '@/lib/orafo/local-utility-catalog';
import { runLocalUtility, type LocalUtilityResult } from '@/lib/orafo/local-utility-engine';
import './local-utility-workbench.css';

export function LocalUtilityWorkbench({ tool }: { tool: LocalUtility }) {
  const { session } = useSession();
  type UtilityDraft = { input: string; options: Record<string, string>; result?: LocalUtilityResult; qrPreview: string };
  const scope = [session.workspace.id, session.user.id, 'utility', tool.id];
  const persistent = useEditorDraft<UtilityDraft>(scope, value => {
    if (!draftObject(value) || !draftString(value.input) || !draftObject(value.options) || !draftString(value.qrPreview, 100_000) || value.qrPreview && !/^data:image\/png;base64,[a-z\d+/=]+$/i.test(value.qrPreview)) return null;
    const options: Record<string, string> = {};
    for (const field of tool.fields) { const option = value.options[field.name]; if (!draftString(option, 4000)) return null; options[field.name] = option; }
    const row = value.result;
    if (row !== undefined && (!draftObject(row) || !draftString(row.text, 2_000_000) || typeof row.mime !== 'string' || !['application/json;charset=utf-8', 'text/plain;charset=utf-8', 'image/svg+xml;charset=utf-8', 'image/png'].includes(row.mime) || !['json', 'txt', 'svg', 'png'].includes(String(row.extension)) || row.previewSvg !== undefined && !draftString(row.previewSvg, 2_000_000))) return null;
    return { input: value.input, options, result: row as LocalUtilityResult | undefined, qrPreview: value.qrPreview };
  });
  const initial = persistent.snapshot.value;
  const defaults = () => Object.fromEntries(tool.fields.map(field => [field.name, field.defaultValue]));
  const [input, setInput] = useState(initial?.input ?? '');
  const [options, setOptions] = useState<Record<string, string>>(() => initial?.options ?? defaults());
  const [result, setResult] = useState<LocalUtilityResult | undefined>(initial?.result);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState(false);
  const [notice, setNotice] = useState('');
  const [examplePrior, setExamplePrior] = useState<ExampleFillSnapshot | null>(null);
  useEffect(() => { setExamplePrior(null); }, [tool.id]);
  const [qrPreview, setQrPreview] = useState(initial?.qrPreview ?? '');
  const root = useRef<HTMLElement>(null);
  const positionError = useDraftPosition(scope, root);
  const firstSave = useRef(true);
  useLayoutEffect(() => { if (firstSave.current) { firstSave.current = false; return; } persistent.client.setValue({ input, options, result, qrPreview }); }, [input, options, result, qrPreview, persistent.client]);
  const restoreDraft = (id: string) => { persistent.client.restore(id); const value = persistent.client.getSnapshot().value; if (value) { invalidate(); setInput(value.input); setOptions(value.options); setResult(value.result); setQrPreview(value.qrPreview); } };
  const worker = useRef<Worker | null>(null);
  const generation = useRef(0);
  const alive = useRef(true);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => { alive.current = true; }, []);
  useHelpPreservedOperation(() => { alive.current = false; generation.current++; worker.current?.terminate(); if (timer.current) clearTimeout(timer.current); });
  function invalidate() { generation.current++; worker.current?.terminate(); worker.current = null; if (timer.current) clearTimeout(timer.current); setBusy(false); setResult(undefined); setQrPreview(''); setError(''); setCopied(false); setNotice(''); }
  async function execute() {
    if (busy || !input.trim()) return;
    const turn = ++generation.current; setBusy(true); setError(''); setResult(undefined); setQrPreview(''); setCopied(false); setNotice('');
    const current = () => alive.current && turn === generation.current;
    try {
      if (input.length > 200_000) throw new Error('输入不能超过 200,000 个字符。');
      if (tool.id === 'utility-qrcode') {
        if (new TextEncoder().encode(input).length > 1800) throw new Error('二维码内容不能超过 1,800 字节，请缩短后再试。');
        const level = options.level || 'M';
        if (!['L', 'M', 'Q', 'H'].includes(level)) throw new Error('请选择有效的容错级别。');
        const margin = Number(options.margin ?? '4');
        if (!Number.isInteger(margin) || margin < 4 || margin > 12) throw new Error('留白须为 4–12 个模块。');
        const png = await QRCode.toDataURL(input, { errorCorrectionLevel: level as 'L' | 'M' | 'Q' | 'H', margin, width: 512, color: { dark: '#101828ff', light: '#ffffffff' } });
        if (current()) { setQrPreview(png); setResult({ text: input, mime: 'image/png', extension: 'png' }); }
      } else if (tool.id === 'utility-regex-extract') {
        const computed = await new Promise<LocalUtilityResult>((resolve, reject) => {
          const handle = new Worker(new URL('../lib/orafo/local-utility.worker.ts', import.meta.url), { type: 'module' }); worker.current = handle;
          const finish = () => { if (timer.current) clearTimeout(timer.current); handle.terminate(); if (worker.current === handle) worker.current = null; };
          timer.current = setTimeout(() => { finish(); reject(new Error('匹配超过 1.5 秒，已停止。请缩短文本或简化表达式。')); }, 1500);
          handle.onerror = () => { finish(); reject(new Error('正则处理未能完成，请检查表达式后重试。')); };
          handle.onmessage = event => { finish(); const value = event.data; if (value?.ok) resolve(value.result); else reject(new Error(value?.error || '正则处理失败。')); };
          handle.postMessage({ id: tool.id, input, options });
        });
        if (current()) setResult(computed);
      } else {
        const computed = runLocalUtility(tool.id, input, options);
        if (current()) setResult(computed);
      }
    } catch (cause) { if (current()) setError(cause instanceof Error ? cause.message : '处理失败，请检查输入。'); }
    finally { if (current()) setBusy(false); }
  }
  async function copyResult() {
    if (!result) return;
    const turn = generation.current;
    try { await navigator.clipboard.writeText(result.text); if (alive.current && turn === generation.current) { setCopied(true); setNotice('结果已复制。'); } }
    catch { if (alive.current && turn === generation.current) setNotice('浏览器未允许复制，请在结果框中选择文字复制。'); }
  }
  function downloadResult() {
    if (!result) return;
    const link = document.createElement('a');
    const content = qrPreview ? Uint8Array.from(atob(qrPreview.slice(qrPreview.indexOf(',') + 1)), character => character.charCodeAt(0)) : result.text;
    const objectURL = URL.createObjectURL(new Blob([content], { type: result.mime }));
    link.href = objectURL; link.download = `${tool.id}.${result.extension}`; link.click();
    setTimeout(() => URL.revokeObjectURL(objectURL), 1000);
    setNotice('已准备下载文件。');
  }
  return <section ref={root} data-draft-scroll="utility-panel" className="lu-workbench" aria-label={`${tool.name}处理面板`}>
    <EditorDraftStatus snapshot={persistent.snapshot} onRestore={restoreDraft} />
    {positionError && <p role="alert">{positionError}</p>}
    <div className="lu-workspace">
      <form className="lu-input-panel" onSubmit={event => { event.preventDefault(); void execute(); }}>
        <div className="lu-panel-head"><h2>输入材料</h2><div><FunctionHelp topic="local-utility" compact /><button type="button" disabled={busy} onClick={() => { const example = { input: tool.exampleInput, options: { ...defaults(), ...tool.exampleOptions } }; setExamplePrior(captureExampleFillPrior({ input, options }, example)); invalidate(); setInput(example.input); setOptions(example.options); }}><RotateCcw size={13} />填入示例</button>{examplePrior && <button type="button" disabled={busy} onClick={() => { invalidate(); setInput(examplePrior.input); setOptions(examplePrior.options); setExamplePrior(null); }}>撤销示例</button>}</div></div>
        <label className="lu-input-label" htmlFor="utility-input">{tool.inputLabel}</label>
        <textarea id="utility-input" data-draft-field="utility-input" spellCheck={false} value={input} maxLength={200000} onChange={event => { invalidate(); setInput(event.target.value); }} placeholder={tool.exampleInput} rows={11} />
        {tool.fields.length > 0 && <div className="lu-options">{tool.fields.map(field => <label key={field.name}>{field.label}{field.type === 'select' ? <select data-draft-field={`option-${field.name}`} value={options[field.name] ?? ''} onChange={event => { invalidate(); setOptions(previous => ({ ...previous, [field.name]: event.target.value })); }}>{field.options?.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}</select> : <input data-draft-field={`option-${field.name}`} type={field.type === 'number' ? 'number' : 'text'} min={field.min} max={field.max} placeholder={field.placeholder} value={options[field.name] ?? ''} onChange={event => { invalidate(); setOptions(previous => ({ ...previous, [field.name]: event.target.value })); }} />}</label>)}</div>}
        <div className="lu-submit"><span>内容仅在本页处理</span><button type="submit" disabled={busy || !input.trim()}>{busy ? <LoaderCircle size={15} className="lu-spin" /> : <Play size={14} />}{busy ? '处理中' : '开始处理'}</button></div>
        {error && <p className="lu-error" role="alert">{error}</p>}
      </form>
      <section className="lu-output-panel" aria-label="处理结果">
        <div className="lu-panel-head"><h2>处理结果</h2><div><button type="button" disabled={!result} onClick={() => void copyResult()}>{copied ? <Check size={13} /> : <Copy size={13} />}复制{qrPreview ? '内容' : '结果'}</button><button type="button" disabled={!result} onClick={downloadResult}><Download size={13} />下载{qrPreview ? ' PNG' : result?.extension === 'svg' ? ' SVG' : ''}</button></div></div>
        {!result ? <div className="lu-empty"><Play size={22} strokeWidth={1.4} /><p>填入材料，查看处理结果</p><span>可先填入示例试用</span></div> : <>{(qrPreview || result.previewSvg) && <div className={`lu-preview${qrPreview ? ' is-qr' : ''}`}><img src={qrPreview || `data:image/svg+xml;charset=utf-8,${encodeURIComponent(result.previewSvg!)}`} alt={qrPreview ? '生成的二维码' : '生成的柱状图'} /></div>}<label className="lu-output-label" htmlFor="utility-output">{qrPreview ? '二维码内容' : result.previewSvg ? 'SVG 文件内容' : '结果文本'}</label><textarea data-draft-field="utility-output" id="utility-output" aria-label="结果文本" value={result.text} readOnly spellCheck={false} rows={result.previewSvg || qrPreview ? 5 : 15} /></>}
        <p className="lu-notice" role="status" aria-live="polite">{notice || (result ? '结果已生成，可复制或下载。' : '处理结果会显示在这里。')}</p>
      </section>
    </div>
    <section className="lu-instructions"><h2>使用说明</h2><ul>{tool.boundaries.map((boundary, index) => <li key={index}>{boundary}</li>)}</ul><p>输入、参数和已完成结果自动保存到本机；同一浏览器、同一站点重新打开可继续。若提示保存失败，请先复制或下载内容。</p></section>
  </section>;
}

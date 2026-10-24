"use client";

import { useEffect, useRef, useState } from 'react';
import { LoaderCircle, Plus, RefreshCw, Save, Trash2 } from 'lucide-react';
import { useSession } from '@/components/auth-gate';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { shownError } from '@/lib/orafo/shown-error';
import { isDefinitiveCreationRefusal } from '@/lib/orafo/creation-process';
import { assetUseCommand, assetUseInstant, assetUseIntentKey, assetUseScope, displayAssetUseInstant, readAssetUse, readAssetUseIntent, readAssetUseReceipt, saveAssetUse, type AssetUseIntent, type AssetUseRecord, type AssetUseScope, type AssetUseValues } from '@/lib/orafo/asset-use';
import './asset-use-editor.css';

type Props = { projectId: string; branchId: string; asset: { id: string; name: string; projectId?: string }; onClose: () => void; onSaved: () => void };
const choices = [{ value: 'unspecified', label: '尚未明确' }, { value: 'allowed', label: '明确允许' }, { value: 'forbidden', label: '明确禁止' }] as const;
const purposeChoices = [{ value: 'internal_review', label: '内部评审' }, { value: 'client_delivery', label: '客户交付' }, { value: 'public_distribution', label: '公开分发' }] as const;

export function AssetUseEditor(props: Props) {
  const { session } = useSession();
  if (props.asset.projectId && props.asset.projectId !== props.projectId) return <ForeignAssetUseNotice asset={props.asset} onClose={props.onClose} />;
  const scope = assetUseScope(session, props.projectId, props.branchId, props.asset.id);
  return <EditorScope key={assetUseIntentKey(scope)} {...props} scope={scope} />;
}

export function ForeignAssetUseNotice({ asset, onClose }: { asset: Props['asset']; onClose: () => void }) {
  return <Dialog open onOpenChange={open => { if (!open) onClose(); }}><DialogContent className="asset-use-editor canvas-surface"><DialogHeader><DialogTitle>原著原件的使用条件</DialogTitle><DialogDescription>{asset.name || '所选素材'} · 原件属于原著工程，本集只引用同一原件。</DialogDescription></DialogHeader><p>本集不能修改原著原件的许可。请打开原著项目，在原入口核对实际来源和使用条件；查看或导航不会授予许可。</p><p style={{ overflowWrap: 'anywhere' }}>原件所属工程 {asset.projectId}</p><a href={`#editor/${asset.projectId}`} onClick={onClose}>打开原著项目核对使用条件</a><button type="button" onClick={onClose}>关闭</button></DialogContent></Dialog>;
}

function EditorScope({ asset, onClose, onSaved, scope }: Props & { scope: AssetUseScope }) {
  const [record, setRecord] = useState<AssetUseRecord | null>(null), [values, setValues] = useState<AssetUseValues | null>(null);
  const [reason, setReason] = useState(''), [confirmImported, setConfirmImported] = useState(false);
  const [pending, setPending] = useState<AssetUseIntent | null>(null), [busy, setBusy] = useState('read'), [error, setError] = useState(''), [notice, setNotice] = useState('');
  const alive = useRef(true), seq = useRef(0), inFlight = useRef<symbol | null>(null);
  const key = assetUseIntentKey(scope);
  const replace = (next: AssetUseRecord) => { setRecord(next); setValues(structuredClone(next.values)); setReason(''); setConfirmImported(false); };
  const load = async () => {
    if (inFlight.current) return;
    const lock = Symbol('read'); inFlight.current = lock;
    const turn = ++seq.current; setBusy('read'); setError('');
    try { const next = await readAssetUse(scope); if (alive.current && turn === seq.current) replace(next); }
    catch (error) { if (alive.current && turn === seq.current) setError(shownError(error, '使用条件暂时无法读取，请刷新核对。')); }
    finally { if (inFlight.current === lock) { inFlight.current = null; if (alive.current && turn === seq.current) setBusy(''); } }
  };
  useEffect(() => {
    alive.current = true; inFlight.current = null;
    try { setPending(readAssetUseIntent(sessionStorage.getItem(key), scope)); } catch { /* No write is attempted until an intent can be persisted. */ }
    void load(); return () => { alive.current = false; seq.current++; };
  }, []);
  const patch = (next: Partial<AssetUseValues>) => setValues(value => value ? { ...value, ...next } : value);
  const finish = async () => {
    const next = await readAssetUse(scope); if (!alive.current) return;
    sessionStorage.removeItem(key); replace(next); setPending(null); setNotice('使用条件已保存。请重新准备分享，核对新的公开内容。'); onSaved();
  };
  const save = async () => {
    if (inFlight.current || busy || pending || !record || !values || !reason.trim()) return;
    const lock = Symbol('save'); inFlight.current = lock;
    setBusy('save'); setError(''); setNotice('');
    const intent = { ...scope, commandId: crypto.randomUUID() };
    try {
      const command = assetUseCommand(scope, record, values, reason, confirmImported, intent.commandId, crypto.randomUUID());
      // Persist only the original command identity and scope, never credentials or proof text.
      try { sessionStorage.setItem(key, JSON.stringify(intent)); } catch { throw new Error('无法在本机保存原请求身份，暂未提交。'); }
      if (!alive.current) return;
      setPending(intent);
      try { await saveAssetUse(scope, command); }
      catch (error) { if (isDefinitiveCreationRefusal(error)) { sessionStorage.removeItem(key); if (alive.current) setPending(null); } throw error; }
      await finish();
    } catch (error) { if (alive.current) setError(shownError(error, '保存结果待核对，请按原请求读取回执；不会再发一条保存命令。')); }
    finally { if (inFlight.current === lock) { inFlight.current = null; if (alive.current) setBusy(''); } }
  };
  const inspect = async () => {
    if (inFlight.current || busy || !pending) return;
    const lock = Symbol('inspect'); inFlight.current = lock; setBusy('inspect'); setError('');
    try { await readAssetUseReceipt(pending); await finish(); }
    catch (error) { if (alive.current) setError(shownError(error, '暂未核到原保存回执，这不能证明请求未执行。可以继续核对，不会另发保存命令。')); }
    finally { if (inFlight.current === lock) { inFlight.current = null; if (alive.current) setBusy(''); } }
  };
  const zone = values?.timeZone || Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  const changeTime = (value: string, expiry: boolean) => {
    if (!values) return;
    try { const instant = assetUseInstant(value, zone); patch(expiry ? { timeZone: zone, expiry: { mode: 'at', at: instant } } : { timeZone: zone, validFrom: instant }); setError(''); }
    catch (error) { setError(shownError(error, '日期时间无效，请重新选择。')); }
  };
  const timeValue = (value: string) => { try { return displayAssetUseInstant(value, zone); } catch { return ''; } };
  return <Dialog open onOpenChange={open => { if (!open && !busy) onClose(); }}><DialogContent className="asset-use-editor canvas-surface" onPointerDownOutside={event => event.preventDefault()}><DialogHeader><DialogTitle>素材使用条件</DialogTitle><DialogDescription>{asset.name || '所选素材'} · 逐项记录实际来源和许可，未明确的条件保持「尚未明确」。</DialogDescription></DialogHeader>
    {error && <p className="asset-use-error" role="alert">{error}</p>}{notice && <p className="asset-use-notice" role="status">{notice}</p>}
    {pending && <div className="asset-use-pending"><p>原保存结果待核对。原请求 {pending.commandId}，不会另发保存命令。</p><button type="button" disabled={!!busy} onClick={() => void inspect()}><RefreshCw size={15} />核对原保存回执</button></div>}
    {!values ? <div className="asset-use-loading">{busy && <LoaderCircle size={22} className="is-spinning" />}<p>{busy ? '正在读取原件使用记录' : '使用记录还没有载入'}</p><button type="button" disabled={!!busy} onClick={() => void load()}>重新读取</button></div> : <form onSubmit={event => { event.preventDefault(); void save(); }}><fieldset disabled={!!busy || !!pending} className="asset-use-fields"><legend className="sr-only">原件来源与使用条件</legend>
      <section><h3>来源</h3><div className="asset-use-grid"><label>来源名称<input value={values.sourceName} maxLength={300} onChange={event => patch({ sourceName: event.target.value })} /></label><label>创作者 / 权利人<input value={values.creator} maxLength={300} onChange={event => patch({ creator: event.target.value })} /></label><label className="asset-use-wide">来源链接<input type="url" value={values.sourceUrl} maxLength={2048} onChange={event => patch({ sourceUrl: event.target.value })} placeholder="可选，填写实际来源网页" /></label><label className="asset-use-wide">来源说明<textarea value={values.sourceNotes} maxLength={4000} onChange={event => patch({ sourceNotes: event.target.value })} rows={3} /></label></div></section>
      <section><div className="asset-use-section-title"><h3>许可证明</h3><button type="button" disabled={values.proofs.length >= 10} onClick={() => patch({ proofs: [...values.proofs, { id: crypto.randomUUID(), title: '', text: '', url: '' }] })}><Plus size={14} />添加证明</button></div><p className="asset-use-note">记录合同、作者说明或许可条款。链接会原样保存，不会自动访问或认定有效。</p>{values.proofs.map((proof, index) => <div className="asset-use-proof" key={proof.id}><label>证明名称<input value={proof.title} maxLength={200} required onChange={event => patch({ proofs: values.proofs.map((row, i) => i === index ? { ...row, title: event.target.value } : row) })} /></label><label>证明正文<textarea value={proof.text} maxLength={4000} rows={3} onChange={event => patch({ proofs: values.proofs.map((row, i) => i === index ? { ...row, text: event.target.value } : row) })} /></label><label>证明链接<input type="url" value={proof.url} maxLength={2048} onChange={event => patch({ proofs: values.proofs.map((row, i) => i === index ? { ...row, url: event.target.value } : row) })} /></label><button type="button" onClick={() => patch({ proofs: values.proofs.filter((_, i) => i !== index) })}><Trash2 size={14} />移除这份证明</button></div>)}</section>
      <section><h3>允许怎样使用</h3><label>许可用途<select value={values.purposes.mode} onChange={event => patch({ purposes: { mode: event.target.value as AssetUseValues['purposes']['mode'], values: [] } })}><option value="unspecified">尚未明确</option><option value="unrestricted">明确不限用途</option><option value="only">仅限下列用途</option></select></label>{values.purposes.mode === 'only' && <div className="asset-use-checks">{purposeChoices.map(item => <label key={item.value}><input type="checkbox" checked={values.purposes.values.includes(item.value)} onChange={event => patch({ purposes: { ...values.purposes, values: event.target.checked ? [...values.purposes.values, item.value] : values.purposes.values.filter(value => value !== item.value) } })} />{item.label}</label>)}</div>}<div className="asset-use-grid"><label>商业使用<select value={values.commercialUse} onChange={event => patch({ commercialUse: event.target.value as AssetUseValues['commercialUse'] })}>{choices.map(item => <option key={item.value} value={item.value}>{item.label}</option>)}</select></label><label>向他人分发原媒体文件<select value={values.originalDistribution} onChange={event => patch({ originalDistribution: event.target.value as AssetUseValues['originalDistribution'] })}>{choices.map(item => <option key={item.value} value={item.value}>{item.label}</option>)}</select></label></div><p className="asset-use-note">公开分享所选媒体会分发原文件，需要同时满足公开用途和原件分发条件。</p></section>
      <section><h3>有效期限</h3><p className="asset-use-note">日期按 {zone} 显示。留空的起始时间不补造。</p><div className="asset-use-grid"><label>开始有效（可选）<input type="datetime-local" value={timeValue(values.validFrom)} onChange={event => changeTime(event.target.value, false)} /></label><label>到期条件<select value={values.expiry.mode} onChange={event => patch({ expiry: { mode: event.target.value as AssetUseValues['expiry']['mode'], at: '' } })}><option value="unspecified">尚未明确</option><option value="none">明确无到期时间</option><option value="at">在指定时间到期</option></select></label>{values.expiry.mode === 'at' && <label>到期时间<input type="datetime-local" required value={timeValue(values.expiry.at)} onChange={event => changeTime(event.target.value, true)} /></label>}</div><label>其他限制<textarea value={values.restrictionsText} maxLength={4000} rows={3} onChange={event => patch({ restrictionsText: event.target.value })} /></label></section>
      {record?.importedPending && <section><h3>导入来源仍待核对</h3><p className="asset-use-note">这个原件来自其他工程。保存条件不会默认替你确认来源。</p><label className="asset-use-check-label"><input type="checkbox" checked={confirmImported} onChange={event => setConfirmImported(event.target.checked)} />我已在本工作室核对这些导入来源和条件</label></section>}
      <section><label>本次修改原因<textarea value={reason} maxLength={1000} required rows={2} onChange={event => setReason(event.target.value)} placeholder="说明本次登记或修订的依据" /></label><p className="asset-use-note">记录当前登记人和原件版本，不会改写媒体或调用模型。登记说明不等于平台签发许可。</p></section>
    </fieldset><footer><button type="button" disabled={!!busy || !!pending} onClick={() => void load()}>读取最新记录并重置编辑</button><button type="button" disabled={!!busy} onClick={onClose}>关闭</button><button type="submit" className="is-primary" disabled={!!busy || !!pending || !reason.trim()}>{busy === 'save' ? <LoaderCircle size={15} className="is-spinning" /> : <Save size={15} />}保存使用条件</button></footer></form>}
  </DialogContent></Dialog>;
}

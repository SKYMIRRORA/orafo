import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { useCacheScope } from '@/lib/orafo/cache/use-input-draft';
import { cacheScopeKey, readCacheScope, type CacheScope } from '@/lib/orafo/cache/scope';
import { getSessionScope } from '@/lib/orafo/session-scope';
import { LocalEditorDraftStore } from '@/lib/orafo/editor-draft';
import { EditorDraftStatus } from '@/components/editor-draft-status';
import { domEmotionSelection, loadEmotionDesign, type EmotionAnchor, type EmotionContext, type EmotionScope } from '@/lib/orafo/emotion-design';
import { assertComparisonCurrent, compareEmotionText, emotionComparisonBase, findEmotionProtection, parseEmotionComparisonDraft, protectionChanged, type EmotionComparisonDraft, type EmotionTextChange } from '@/lib/orafo/emotion-comparison';
import './emotion-comparison.css';

type Props = { scope: EmotionScope; isCurrent: () => boolean; onLocate: (anchor: EmotionAnchor, sourceHash: string) => void; onReturn: () => void };
// Reuse the same private editor client only when persistence failed. Closing a
// panel cannot discard its RAM input. A whole-page exit still warns that RAM is
// not durable; this does not introduce a manuscript or a command journal.
const failedDrafts = new Map<string,LocalEditorDraftStore<EmotionComparisonDraft>>();
function useComparisonDraft(scope: readonly string[]) {
  const key=JSON.stringify(scope),client=useMemo(()=>failedDrafts.get(key)??new LocalEditorDraftStore(scope,parseEmotionComparisonDraft),[key]);
  const snapshot=useSyncExternalStore(client.subscribe,client.getSnapshot,client.getSnapshot);
  useEffect(()=>{
    const changed=(event:StorageEvent)=>{if(client.isStorageEvent(event.key))client.refresh();},flush=()=>client.flush();
    const leaving=(event:BeforeUnloadEvent)=>{if(!client.getSnapshot().saved){event.preventDefault();event.returnValue='';}};
    window.addEventListener('storage',changed);window.addEventListener('pagehide',flush);window.addEventListener('beforeunload',leaving);
    return()=>{client.flush();if(!client.getSnapshot().saved && client.getSnapshot().value!==null)failedDrafts.set(key,client);else if(failedDrafts.get(key)===client)failedDrafts.delete(key);window.removeEventListener('storage',changed);window.removeEventListener('pagehide',flush);window.removeEventListener('beforeunload',leaving);};
  },[client,key]);
  return{client,snapshot};
}
export function EmotionComparison(props: Props) {
  const realm = useCacheScope();
  if (!realm) return <section aria-label="人工局部改稿比较" className="emotion-comparison"><h3>比较文字修改</h3><p role="status">当前数据服务尚未核对，没有读取本机候选。请重新登录或读取后再打开。</p></section>;
  return <ComparisonEditor key={JSON.stringify([cacheScopeKey(realm),getSessionScope().generation,props.scope])} {...props} realm={realm} />;
}
function ComparisonEditor({ scope, realm, isCurrent, onLocate, onReturn }: Props & { realm: CacheScope }) {
  const realmKey = cacheScopeKey(realm), generation = getSessionScope().generation;
  const local = useComparisonDraft(['emotion-comparison-v1',realmKey,scope.projectId,scope.branchId,scope.entityId]);
  const draft = local.snapshot.value;
  const [context,setContext] = useState<EmotionContext|null>(null), [error,setError] = useState(''), [notice,setNotice] = useState('');
  const [beatId,setBeatId] = useState(''), [findingId,setFindingId] = useState(''), [busy,setBusy] = useState(false);
  const [result,setResult] = useState<{ key: string; diff: EmotionTextChange[] }|null>(null), [selection,setSelection] = useState({ start:0,end:0 });
  const [copyFallback, setCopyFallback] = useState<{ key: string; version: number } | null>(null);
  const candidateBox = useRef<HTMLTextAreaElement>(null);
  const mounted = useRef(true), request = useRef(0), inputVersion = useRef(0), binding = useRef({ realmKey,generation }); binding.current = { realmKey,generation };
  const current = () => mounted.current && isCurrent() && binding.current.realmKey === realmKey && binding.current.generation === generation && getSessionScope().generation === generation && getSessionScope().phase === 'active';
  async function fresh() {
    const identity = { userId:realm.actorId,workspaceId:realm.workspaceId };
    if (!current()) throw new Error('登录或数据服务已变化，原候选仍保留。');
    const before = await readCacheScope(identity);
    if (!current() || cacheScopeKey(before) !== realmKey) throw new Error('数据服务或权限代次已变化，没有继续比较。');
    const value = await loadEmotionDesign(scope);
    if (!current()) throw new Error('已离开原比较，没有继续读取或复制。');
    const after = await readCacheScope(identity);
    if (!current() || cacheScopeKey(after) !== realmKey) throw new Error('数据服务或权限代次已变化，没有继续比较。');
    return value;
  }
  useEffect(() => {
    mounted.current = true; let alive = true;
    void fresh().then(value => { if (!alive || !current()) return; setContext(value); setBeatId(value.record?.design.beats[0]?.id ?? ''); }).catch(e => { if (alive && current()) setError(String(e.message ?? e)); });
    return () => { alive = false; mounted.current = false; request.current++; };
  }, []);
  function update(value: EmotionComparisonDraft) { inputVersion.current++; local.client.setValue(value); setResult(null); setCopyFallback(null); setNotice(''); }
  async function start() {
    if (busy || !beatId) return; const token = ++request.current, version = inputVersion.current, inputKey = JSON.stringify(local.client.getSnapshot().value); setBusy(true); setError('');
    const unchanged = () => current() && token === request.current && inputVersion.current === version && JSON.stringify(local.client.getSnapshot().value) === inputKey;
    try {
      const value = await fresh(); if (!unchanged()) return;
      const base = emotionComparisonBase(value,beatId,findingId || undefined);
      if (draft && !local.client.checkpoint()) throw new Error('当前候选尚未另存，请先复制或保留页面，再更换原文。');
      inputVersion.current++; local.client.setValue({ base,candidate:base.anchor.quote,protected:[] }); setContext(value); setResult(null); setSelection({start:0,end:0});
      setNotice('已读取原文。请手动修改候选；比较不会改写剧本。');
    } catch(e) { if (unchanged()) setError((e as Error).message); }
    finally { if (current() && token === request.current) setBusy(false); }
  }
  async function check(action: 'compare'|'copy'|'locate'|'select'|'download') {
    const captured = local.client.getSnapshot().value;
    if (!captured || busy) return;
    const key = JSON.stringify(captured), token = ++request.current, version = inputVersion.current; setBusy(true); setError(''); setNotice('');
    const unchanged = () => current() && token === request.current && inputVersion.current === version && JSON.stringify(local.client.getSnapshot().value) === key;
    try {
      const value = await fresh(); if (!unchanged()) return;
      assertComparisonCurrent(captured.base,value);
      const diff = compareEmotionText(captured.base.anchor.quote,captured.candidate);
      if (!unchanged()) return;
      setContext(value); setResult({key,diff});
      if (action === 'copy' || action === 'select' || action === 'download') {
        if (captured.protected.some(range => protectionChanged(diff,range))) {
          setError('候选修改了受保护的原文，换行差异也计入修改。请核对下方逐字差异，或明确移除相应保护后再复制；原稿没有改变。');
          return;
        }
        if (action === 'copy') {
          try {
            if (!navigator.clipboard?.writeText) throw new Error('clipboard unavailable');
            await navigator.clipboard.writeText(captured.candidate);
            if (unchanged()) { setCopyFallback(null); setNotice('候选已复制。请返回剧本手动定位并处理原选段；尚未保存或采用。'); }
          } catch {
            if (unchanged()) { setCopyFallback({ key, version }); setNotice('浏览器未允许复制。可以选择候选后手动复制，或下载保留实际换行的文本。'); }
          }
        } else if (action === 'select') {
          if (!unchanged()) return;
          candidateBox.current?.focus(); candidateBox.current?.select();
          setNotice('已选中候选，请按系统复制快捷键。选择复制可能统一换行；下载文本保留候选的实际换行。');
        } else {
          if (!unchanged()) return;
          const url = URL.createObjectURL(new Blob([captured.candidate], { type: 'text/plain;charset=utf-8' }));
          const link = document.createElement('a'); link.href = url; link.download = '待审文字候选.txt'; link.click();
          window.setTimeout(() => URL.revokeObjectURL(url), 1000);
          if (unchanged()) setNotice('已交给浏览器下载待审文本，候选的实际换行保留；尚未保存到剧本或采用。');
        }
      } else if (action === 'locate') onLocate(captured.base.anchor,captured.base.source.sha256);
      else setNotice('已按当前原文核对差异，尚未改写或采用。');
    } catch(e) { if (unchanged()) { setResult(null); setError((e as Error).message); } }
    finally { if (current() && token === request.current) setBusy(false); }
  }
  function protect() {
    if (!draft || selection.end <= selection.start || draft.protected.length >= 32) return;
    const range = {...selection,quote:Array.from(draft.base.anchor.quote).slice(selection.start,selection.end).join('')};
    if (!draft.protected.some(x => x.start === range.start && x.end === range.end)) update({...draft,protected:[...draft.protected,range]});
  }
  function protectSentence() {
    const value = local.client.getSnapshot().value;
    if (!value || !current()) return;
    setError(''); setNotice('');
    try {
      if (value.protected.length >= 32) throw new Error('最多保护32处原文，请先核对并移除不再需要的保护。');
      const range = findEmotionProtection(value.base.anchor.quote,value.protectionText ?? '');
      if (value.protected.some(item => item.start === range.start && item.end === range.end)) { setNotice('这句原文已有保护，没有重复添加。'); return; }
      update({ ...value, protected: [...value.protected,range] });
      setNotice('已保护这句原文。比较后可以核对是否被修改。');
    } catch (caught) { setError((caught as Error).message); }
  }
  const shown = result?.key === JSON.stringify(draft) ? result.diff : null;
  const stale = (() => { if (!context || !draft) return false; try { assertComparisonCurrent(draft.base,context); return false; } catch { return true; } })();
  const beats = context?.record?.design.beats ?? [], findings = context?.record?.design.review?.findings.filter(x => x.beatId === beatId) ?? [];
  return <section className="emotion-comparison" aria-label="人工局部改稿比较" aria-busy={busy}>
    <h3>比较文字修改</h3><p className="emotion-help">手动改稿，逐字核对差异。候选只存本浏览器，不会改写原文、生成内容或采用。</p>
    {error && <p role="alert" className="emotion-error">{error}</p>}{notice && <p role="status">{notice}</p>}
    {!context ? <><p>正在核对当前原稿和读取权限。无法读取时不会显示本机候选。</p>{error && <button type="button" disabled={busy} onClick={() => { if (busy) return; const token = ++request.current; setBusy(true); setError(''); void fresh().then(value => { if (current() && token === request.current) { setContext(value); setBeatId(value.record?.design.beats[0]?.id ?? ''); } }).catch(caught => { if (current() && token === request.current) setError((caught as Error).message); }).finally(() => { if (current() && token === request.current) setBusy(false); }); }}>重新核对原稿与权限</button>}</> : <>
      <div className="emotion-comparison-target"><label>比较的节拍<select aria-label="比较的节拍" value={beatId} onChange={e => {inputVersion.current++;setResult(null);setBeatId(e.target.value);setFindingId('');}}>{!beats.length && <option value="">请先保存原文节拍</option>}{beats.map(b => <option key={b.id} value={b.id}>{b.title}</option>)}</select></label>
        <label>关联的结构问题<select aria-label="关联的结构问题" value={findingId} onChange={e => {inputVersion.current++;setResult(null);setFindingId(e.target.value);}}><option value="">由作者自行修改</option>{findings.map(f => <option key={f.id} value={f.id}>{f.message}</option>)}</select></label>
        <button type="button" disabled={busy || !beatId} onClick={() => void start()}>{draft ? '保留候选并另开比较' : '读取比较原文'}</button></div>
      <EditorDraftStatus snapshot={local.snapshot} onRestore={id => { inputVersion.current++; local.client.restore(id); setResult(null); setSelection({start:0,end:0}); setNotice('已恢复本机候选，比较前仍会核对当前原文。'); }} />
      {draft && <>
        <p className="emotion-help">原设计版本 {draft.base.recordRevision}，{draft.base.anchor.blockId ? `原文块 ${draft.base.anchor.blockId}` : '普通文稿'}。{draft.base.source.kind === 'script' && context.blocks.length > 1 ? '多块文稿仅按此稳定块只读比较，请勿把片段粘贴成整篇。' : '复制后返回剧本，手动定位原选段并处理；不会自动回填或保存。'}</p>
        <p className="emotion-help">重新输入候选时，浏览器可能把原有 CR/LF 换行转为 LF，跨行保护也计入此差异。行末标记显示实际换行；复制粘贴后仍请核对，不能视为任意混合换行的无损编辑。</p>
        {stale && <p role="alert">原稿或设计已有新版。原候选与保护范围保留，不能沿旧引用确认比较或复制。</p>}
        <div className="emotion-comparison-columns"><label>引用的原文<textarea data-draft-field="comparison-original" aria-label="比较引用原文" readOnly value={draft.base.anchor.quote.replace(/\r\n?/g,'\n')} onSelect={e => { try { setSelection(domEmotionSelection(draft.base.anchor.quote,e.currentTarget.value,e.currentTarget.selectionStart,e.currentTarget.selectionEnd)); } catch { setSelection({start:0,end:0}); } }} /></label>
          <label>手输待审候选<textarea ref={candidateBox} data-draft-field="comparison-candidate" aria-label="手输待审候选" value={draft.candidate.replace(/\r\n?/g,'\n')} onChange={e => update({...draft,candidate:e.target.value})} spellCheck={false} /></label></div>
        <div className="emotion-actions"><button type="button" disabled={selection.end <= selection.start || draft.protected.length >= 32} onClick={protect}>保护当前原文选段</button><span>候选 {Array.from(draft.candidate).length} / 4,000 字</span></div>
        <div className="emotion-comparison-protect"><label>填写需要保护的原句<textarea data-draft-field="comparison-protection-text" aria-label="填写需要保护的原句" rows={2} value={draft.protectionText ?? ''} onChange={event => update({...draft,protectionText:event.target.value})} placeholder="按显示原文逐字填写，重复时请补充上下文。" spellCheck={false} /></label><button type="button" disabled={!draft.protectionText?.trim() || draft.protected.length >= 32} onClick={protectSentence}>保护填写的原句</button></div>
        {!!draft.protected.length && <ul className="emotion-comparison-protected" aria-label="受保护原文">{draft.protected.map((range,i) => <li key={`${range.start}:${range.end}`}><span>{range.quote}</span><span>{shown ? protectionChanged(shown,range) ? '保护段已改动' : '保护段未改动' : '待比较'}</span><button type="button" onClick={() => update({...draft,protected:draft.protected.filter((_,j) => j !== i)})}>移除保护 {i+1}</button></li>)}</ul>}
        <div className="emotion-actions"><button type="button" className="emotion-primary" disabled={busy} onClick={() => void check('compare')}>比较当前修改</button><button type="button" disabled={busy || !shown} onClick={() => void check('copy')}>复制待审候选</button><button type="button" disabled={busy} onClick={() => void check('locate')}>定位引用原文</button><button type="button" onClick={onReturn}>保留候选并返回剧本</button></div>
        {copyFallback?.key === JSON.stringify(draft) && copyFallback.version === inputVersion.current && shown && <div className="emotion-actions" aria-label="复制替代方式"><button type="button" disabled={busy} onClick={() => { void check('select'); }}>选择候选并手动复制</button><button type="button" disabled={busy} onClick={() => { void check('download'); }}>下载待审候选文本</button></div>}
        {shown && <div className="emotion-comparison-diff" role="region" aria-label="逐字修改差异"><p>逐字差异（空白与换行计入改动）</p>{shown.every(x => x.kind === 'equal') && <p>候选与引用原文逐字一致。</p>}<ol>{shown.map((part,i) => <li key={i} data-change={part.kind}><span>{part.kind === 'add' ? '新增' : part.kind === 'remove' ? '删除' : '保留'}</span><pre>{part.text.replace(/\r\n|\r|\n/g,x => x === '\r\n' ? '␍␊\n' : x === '\r' ? '␍\n' : '␊\n')}</pre></li>)}</ol></div>}
      </>}
    </>}
  </section>;
}

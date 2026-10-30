"use client";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useSession } from "@/components/auth-gate";
import { currentSession } from "@/lib/orafo/auth";
import type { Project } from "@/lib/studio";
import { FunctionHelp, useHelpPreservedOperation } from "@/components/function-help";
import { EditorDraftStatus } from "@/components/editor-draft-status";
import { useEditorDraft } from "@/lib/orafo/use-editor-draft";
import { useDraftPosition } from "@/lib/orafo/use-draft-position";
import { activateEmotionDraftOwner, emotionDurableDraft, emotionOwnerKey, emotionScopeKey, emotionViewSourceKey, forgetEmotionPageDraft, parseEmotionEditorView, parseEmotionPageDraft, protectEmotionPageUnload, readEmotionPageDraft, restoreEmotionPageDraft, stashEmotionPageDraft, type EmotionDraftOwner, type EmotionPageDraft } from "@/lib/orafo/emotion-draft-cache";
import { anchorEmotionSelection, domEmotionSelection, emotionDraft, emotionDraftKey, emotionErrorMessage, emotionSourceNeedsRefresh, emptyEmotionDraft, loadEmotionDesign, rebindEmotionDraft, reviewEmotionDesign, saveEmotionDesign, scalarEmotionSelection, EmotionDesignError, type EmotionContext, type EmotionDraft, type EmotionIntent } from "@/lib/orafo/emotion-design";
import "./emotion-workspace.css";
import { EmotionComparison } from './emotion-comparison';
import { emotionWalkableNotClosedLoopNotice, emotionWorkspaceSurface } from '@/lib/orafo/emotion-surface-state';
import { getSessionScope } from '@/lib/orafo/session-scope';

export type EmotionWorkspaceProps = { project: Project; branchId: string; onBeforeMutation: () => Promise<boolean>; onRefresh?: () => Promise<void> | void; onClose: () => void };
const FEELINGS = ["打脸反转", "温柔一刀", "治愈", "热血", "开心", "痛苦", "迷茫", "思考", "醒悟"];
const media = { text: "文字", image: "单图", image_sequence: "图组", audio: "声音", video: "视频", mixed: "组合作品" };
const scopeKey = (p: EmotionWorkspaceProps) => `${p.project.id}/${p.branchId}/${p.project.script.id}`;
function Field(p: { label: string; id?: string; value: string; max?: number; onChange: (s: string) => void }) { return <label>{p.label}<textarea data-draft-field={p.id ?? p.label} aria-label={p.label} maxLength={p.max ?? 1000} value={p.value} onChange={e => p.onChange(e.target.value)} /></label>; }

export function EmotionWorkspace(props: EmotionWorkspaceProps) {
  const { session } = useSession();
  const shellOwner = { userId: session.user.id, workspaceId: session.workspace.id }, ownerKey = emotionOwnerKey(shellOwner);
  const [context, setContext] = useState<EmotionContext | null>(null), [draft, setDraft] = useState<EmotionDraft | null>(null);
  const [loaded, setLoaded] = useState<{ owner: EmotionDraftOwner; scopeKey: string } | null>(null), [baselineKey, setBaselineKey] = useState("");
  const [recordId, setRecordId] = useState(""), [busy, setBusy] = useState("正在读取"), [error, setError] = useState(""), [notice, setNotice] = useState("");
  const [blockIndex, setBlockIndex] = useState(0), [selected, setSelected] = useState<string[]>([]), [selection, setSelection] = useState({ start: 0, end: 0 });
  const [rebind, setRebind] = useState(false), [custom, setCustom] = useState(""), [discard, setDiscard] = useState<"close" | "refresh" | null>(null);
  const [comparisonOpen,setComparisonOpen] = useState(false);
  const original = useRef<HTMLTextAreaElement>(null), live = useRef(props), mounted = useRef(true), lock = useRef(false);
  const liveOwner = useRef(ownerKey), editing = useRef<{ owner: EmotionDraftOwner; value: EmotionPageDraft; dirty: boolean } | null>(null);
  live.current = props;
  liveOwner.current = ownerKey;
  const key = scopeKey(props), scope = { projectId: props.project.id, branchId: props.branchId, entityId: props.project.script.id };
  const durableScope = [session.workspace.id, session.user.id, props.project.id, props.branchId || "local", props.project.script.id, "emotion"];
  const localDraft = useEditorDraft(durableScope, parseEmotionPageDraft), root = useRef<HTMLElement>(null);
  const localView = useEditorDraft([...durableScope, "view"], parseEmotionEditorView);
  const ready = !!loaded && emotionOwnerKey(loaded.owner) === ownerKey && loaded.scopeKey === key && !!context && emotionScopeKey(context.scope) === key;
  const dirty = ready && !!draft && (emotionDraftKey(draft) !== baselineKey || rebind || custom.length > 0);
  if (ready && context && draft) editing.current = { owner: loaded!.owner, value: { scope: context.scope, draft, recordId, baselineRecord: context.record, baselineKey, rebind, selected, custom, blockIndex }, dirty };
  const positionError = useDraftPosition(durableScope, root, ready && !busy);
  const stale = !!context && !!draft && emotionSourceNeedsRefresh(context, draft.source), foreign = !!context?.record?.foreignOwner && !rebind;
  const block = context?.blocks[blockIndex] ?? context?.blocks[0];
  const record = context?.record;
  const review = !dirty && !stale && !foreign && record && record.design.review?.noteRevision === record.revision ? record.design.review : undefined;
  function active(expected = key, expectedOwner = ownerKey) { return mounted.current && scopeKey(live.current) === expected && liveOwner.current === expectedOwner; }
  function stashCurrent() { const current = editing.current; if (!current) return; if (current.dirty) stashEmotionPageDraft(current.owner, current.value.scope, current.value); else forgetEmotionPageDraft(current.owner, current.value.scope); }
  useLayoutEffect(() => {
    if (!ready || !editing.current) return;
    const next = dirty ? emotionDurableDraft(editing.current.value) : null;
    if (JSON.stringify(localDraft.client.getSnapshot().value) !== JSON.stringify(next)) localDraft.client.setValue(next);
  }, [ready, dirty, draft, baselineKey, recordId, custom, blockIndex, localDraft.client]);
  useLayoutEffect(() => {
    if (!ready || !context) return;
    const next = { blockIndex, sourceKey: emotionViewSourceKey(context) };
    if (JSON.stringify(localView.client.getSnapshot().value) !== JSON.stringify(next)) localView.client.setValue(next);
  }, [ready, context, blockIndex, localView.client]);
  async function verifiedOwner(): Promise<EmotionDraftOwner> {
    const actual = await currentSession();
    if (!actual || actual.user.id !== shellOwner.userId || actual.workspace.id !== shellOwner.workspaceId) {
      stashCurrent(); if (active()) setLoaded(null);
      throw new EmotionDesignError("登录身份已变化，请重新登录并打开创作意图；没有继续提交。", "emotion_scope_changed");
    }
    return shellOwner;
  }
  function accept(value: EmotionContext, owner: EmotionDraftOwner) {
    editing.current = null;
    const next = value.record ? emotionDraft(value.record.design) : emptyEmotionDraft(value, props.project.kind === "image" ? "image" : props.project.kind === "audio" ? "audio" : props.project.kind === "video" ? "video" : "text");
    setContext(value); setDraft(next); setBaselineKey(emotionDraftKey(next)); setLoaded({ owner, scopeKey: emotionScopeKey(value.scope) });
    const view = localView.client.getSnapshot().value;
    setRecordId(value.record?.id ?? crypto.randomUUID()); setSelected(value.record?.design.beats.map(b => b.id) ?? []); setRebind(false); setCustom(""); setBlockIndex(view?.sourceKey === emotionViewSourceKey(value) ? Math.min(view.blockIndex, Math.max(0, value.blocks.length - 1)) : 0); setSelection({ start: 0, end: 0 });
  }
  function recover(value: EmotionContext, owner: EmotionDraftOwner) {
    const durable = localDraft.client.getSnapshot().value;
    const cached = readEmotionPageDraft(owner, value.scope) ?? (durable && emotionScopeKey(durable.scope) === emotionScopeKey(value.scope) ? durable : null);
    if (!cached) { accept(value, owner); return; }
    const restored = restoreEmotionPageDraft(value, cached);
    editing.current = null;
    setContext(restored.context); setDraft(restored.draft); setBaselineKey(restored.baselineKey); setLoaded({ owner, scopeKey: emotionScopeKey(value.scope) });
    setRecordId(restored.recordId); setRebind(restored.rebind); setSelected(restored.selected); setCustom(restored.custom); setBlockIndex(Math.min(cached.blockIndex ?? 0, Math.max(0, value.blocks.length - 1))); setSelection({ start: 0, end: 0 });
    if (restored.confirmed && !restored.custom.length) forgetEmotionPageDraft(owner, value.scope);
    setNotice(restored.confirmed ? "已核对原保存记录，未加入的自定义输入仍保留。" : "已恢复本页未保存的填写，原文按当前版本重新读取。");
    if (restored.conflict) setError("服务端设计已有新版。未保存填写和原保存版本已保留，不能直接覆盖；重新读取前请先核对。");
  }
  useHelpPreservedOperation(() => { mounted.current = false; });
  useEffect(() => { mounted.current = true; }, []);
  const initializedScope = useRef<string | null>(null);
  useEffect(() => {
    const identity = JSON.stringify([key, ownerKey, session.csrfToken]), restored = initializedScope.current === identity;
    let alive = true;
    if (!restored) { setLoaded(null); setContext(null); setDraft(null); setError(""); setNotice(""); setDiscard(null); setBusy("正在读取"); }
    else if (!lock.current) setBusy("");
    void (async () => { const owner = await verifiedOwner(); if (!alive || !active()) return; activateEmotionDraftOwner(owner); if (restored) return; const value = await loadEmotionDesign(scope); if (alive && active()) { recover(value, owner); initializedScope.current = identity; } })().catch(e => { if (alive) setError(emotionErrorMessage(e)); }).finally(() => { if (alive && !lock.current) setBusy(""); });
    return () => { alive = false; stashCurrent(); };
  }, [key, ownerKey, session.csrfToken]);
  useEffect(() => { if (!dirty) return; window.addEventListener("beforeunload", protectEmotionPageUnload); return () => window.removeEventListener("beforeunload", protectEmotionPageUnload); }, [dirty]);
  useEffect(() => { if (ready && !dirty && loaded) forgetEmotionPageDraft(loaded.owner, scope); }, [ready, dirty, key, loaded]);
  function changeIntent<K extends keyof EmotionIntent>(field: K, value: EmotionIntent[K]) { setDraft(d => d ? { ...d, intent: { ...d.intent, [field]: value } } : d); setNotice(""); }
  function feeling(field: "primary" | "secondary", value: string) {
    if (!draft) return false; const list = draft.intent[field], max = field === "primary" ? 2 : 3;
    if (!list.includes(value) && list.length >= max) { setError(`最多选择${max}项，请先取消一项。`); return false; }
    setError(""); changeIntent(field, list.includes(value) ? list.filter(s => s !== value) : [...list, value]); return true;
  }
  function beatField(id: string, field: "title" | "event" | "choice" | "cost" | "feeling", value: string) { setDraft(d => d ? { ...d, beats: d.beats.map(b => b.id === id ? { ...b, [field]: value } : b) } : d); }
  function move(id: string, step: number) { setDraft(d => { if (!d) return d; const a = [...d.beats], i = a.findIndex(b => b.id === id), j = i + step; if (j < 0 || j >= a.length) return d; [a[i], a[j]] = [a[j], a[i]]; return { ...d, beats: a }; }); }
  function remove(id: string) {
    if (draft?.reveals.some(r => [r.revealBeatId, ...r.setupBeatIds, ...r.payoffBeatIds].includes(id))) { setError("这条节拍仍被信息揭示引用，请先移除对应引用。"); return; }
    setDraft(d => d ? { ...d, beats: d.beats.filter(b => b.id !== id) } : d); setSelected(s => s.filter(x => x !== id));
  }
  async function mark(replaceId?: string) {
    if (!context || !draft || !block || busy) return;
    try {
      const anchor = await anchorEmotionSelection(context, block, selection.start, selection.end); if (!active()) return;
      const id = replaceId ?? crypto.randomUUID();
      setDraft(d => d ? { ...d, source: context.source, beats: replaceId ? d.beats.map(b => b.id === id ? { ...b, anchor } : b) : [...d.beats, { id, title: `关键节拍 ${d.beats.length + 1}`, anchor, event: "", choice: "", cost: "", feeling: "" }] } : d);
      if (!replaceId) setSelected(s => [...s, id]); setError(""); setNotice("选段已标记，保存后会随作品保留。");
    } catch (e) { if (active()) setError(emotionErrorMessage(e)); }
  }
  function locate(id: string) {
    const beat = draft?.beats.find(b => b.id === id); if (!beat || !context) return;
    const i = beat.anchor.blockId ? context.blocks.findIndex(b => b.id === beat.anchor.blockId) : 0, source = context.blocks[i];
    if (!source || Array.from(source.text).slice(beat.anchor.start, beat.anchor.end).join("") !== beat.anchor.quote) { setError("这个选段已在新稿中变化，请重新标记；原引用仍保留。"); return; }
    try {
      const range = scalarEmotionSelection(source.text, beat.anchor.start, beat.anchor.end); setBlockIndex(i);
      requestAnimationFrame(() => { const box = original.current; if (box) { box.focus(); box.setSelectionRange(range.start, range.end); box.scrollIntoView({ block: "center" }); } });
    } catch (e) { setError(emotionErrorMessage(e)); }
  }
  async function refresh(discardChanges = false) {
    setDiscard(null); setBusy("正在读取"); setError("");
    try { const owner = await verifiedOwner(); if (!active()) return; const value = await loadEmotionDesign(scope); if (active()) { if (discardChanges) { forgetEmotionPageDraft(owner, scope); localDraft.client.setValue(null); accept(value, owner); setNotice("已放弃本次填写，读取实际保存的原稿和设计。"); } else { activateEmotionDraftOwner(owner); recover(value, owner); if (!readEmotionPageDraft(owner, scope) && !localDraft.client.getSnapshot().value) setNotice("已读取实际保存的原稿和设计。"); } } } catch (e) { if (active()) setError(emotionErrorMessage(e)); } finally { if (active()) setBusy(""); }
  }
  function discardAndClose() { if (loaded) forgetEmotionPageDraft(loaded.owner, scope); localDraft.client.setValue(null); editing.current = null; setLoaded(null); props.onClose(); }
  async function useCurrent() {
    if (!draft || busy || !ready) return; setBusy("正在核对原稿");
    try {
      await verifiedOwner(); if (!active()) return;
      const value = await loadEmotionDesign(scope); if (!active()) return;
      if (value.record?.id !== context?.record?.id || value.record?.revision !== context?.record?.revision) throw new EmotionDesignError("设计已由其他操作更新，当前填写保留，请重新读取后核对。", "emotion_record_conflict");
      const next = foreign ? await rebindEmotionDraft(value, draft) : { ...draft, source: value.source };
      if (!active()) return; setContext(value); setDraft(next); setRebind(foreign); setError(""); setNotice(foreign ? "已核对当前原文，保存后才完成重新绑定。" : "已连接当前原稿，旧节拍标记保留；可以局部审校或重新选段。");
    } catch (e) { if (active()) setError(emotionErrorMessage(e)); } finally { if (active()) setBusy(""); }
  }
  async function mutate(action: "save" | "review") {
    if (lock.current || !context || !draft || !ready) return;
    if (custom.length) { setError("请先加入自定义感受，或清空这项输入，再保存或审校。"); return; }
    lock.current = true; setBusy(action === "save" ? "正在保存" : "正在审校"); setError(""); setNotice("");
    const captured = key, edited = structuredClone(draft); edited.intent.constraints = edited.intent.constraints.filter(s => s.trim());
    try {
      const owner = await verifiedOwner(); if (!active(captured)) return;
      if (await props.onBeforeMutation() !== true || !active(captured)) { if (active(captured)) setError("原稿尚未确认保存，没有继续提交。"); return; }
      let result = await loadEmotionDesign(scope); if (!active(captured)) return;
      if (result.record?.id !== context.record?.id || result.record?.revision !== context.record?.revision) throw new EmotionDesignError("设计已由其他操作更新，当前填写保留，请重新读取后核对。", "emotion_record_conflict");
      setContext(result);
      if (dirty) { result = await saveEmotionDesign({ scope, recordId, expectedRevision: context.record?.revision ?? null, draft: edited, rebind, owner, isCurrent: () => active(captured) }); if (!active(captured)) return; editing.current = null; forgetEmotionPageDraft(owner, scope); setContext(result); setDraft(emotionDraft(result.record!.design)); setBaselineKey(emotionDraftKey(emotionDraft(result.record!.design))); setRebind(false); }
      if (action === "review") {
        if (!result.record?.design.source) throw new EmotionDesignError("请先标记实际原文，再审校节拍。");
        result = await reviewEmotionDesign({ scope, recordId: result.record.id, expectedRevision: result.record.revision, source: result.record.design.source, beatIds: selected, owner, isCurrent: () => active(captured) });
        if (!active(captured)) return; editing.current = null; forgetEmotionPageDraft(owner, scope); setContext(result); setDraft(emotionDraft(result.record!.design)); setBaselineKey(emotionDraftKey(emotionDraft(result.record!.design)));
      }
      setNotice(action === "save" ? "创作意图已保存并回读核对，原稿没有改动。" : "局部结构审校已保存，未改写原稿或调用模型。");
      try { await props.onRefresh?.(); } catch { if (active(captured)) setNotice("记录已保存，作品视图尚未刷新，可以重新读取核对。"); }
    } catch (e) { if (active(captured)) setError(emotionErrorMessage(e)); } finally { lock.current = false; if (active(captured)) setBusy(""); }
  }
  return <section ref={root} data-draft-scroll="emotion-workspace" className="emotion-workspace" aria-label="情绪创作工作区" aria-busy={!!busy}>
    <header className="emotion-head"><div><h2>创作意图</h2><p>把希望留下的感受，落到原文中的选择与发现。</p></div><FunctionHelp topic="creation-intent" compact /><button type="button" disabled={!!busy} onClick={() => dirty ? setDiscard("close") : props.onClose()}>返回剧本</button></header>
    <div className="emotion-status"><span>{ready && context?.record ? `已保存版本 ${context.record.revision}` : "尚未保存"}{dirty ? " · 有未保存填写" : ""}</span><button type="button" disabled={!!busy} onClick={() => dirty ? setDiscard("refresh") : void refresh()}>重新读取</button></div>
    <EditorDraftStatus snapshot={localDraft.snapshot} onRestore={id => { if (!loaded) return; forgetEmotionPageDraft(loaded.owner, scope); localDraft.client.restore(id); void refresh(); }} />
    {localView.snapshot.error && <p role="alert">{localView.snapshot.error}</p>}
    {positionError && <p role="alert">{positionError}</p>}
    {discard && <div className="emotion-warning" role="alert"><p>当前有未保存的填写。可以继续编辑，或明确放弃这次填写。</p><div className="emotion-actions"><button type="button" onClick={() => setDiscard(null)}>继续编辑</button><button type="button" onClick={() => discard === "close" ? discardAndClose() : void refresh(true)}>放弃填写并{discard === "close" ? "返回" : "重新读取"}</button></div></div>}
    {error && <p className="emotion-error" role="alert">{error}</p>}{notice && <p className="emotion-notice" role="status">{notice}</p>}{busy && <p role="status">{busy}…</p>}{!ready && !busy && surface.kind === 'load-error' && <p className="emotion-empty" role="status">{surface.message}</p>}{!ready && !!busy && surface.kind === 'loading' && !error && <p className="emotion-empty" role="status">{surface.message}</p>}
    {ready && draft && context && <>
      {(stale || foreign) && <div className="emotion-warning"><strong>{foreign ? "复制来源的设计需要重新绑定" : "原稿已更新，旧标记需要核对"}</strong><p>旧节拍引用仍保留，可以按当前原稿重新定位。审校会指出失效标记。</p><button type="button" disabled={!!busy} onClick={() => void useCurrent()}>{foreign ? "核对当前原稿并重新绑定" : "连接当前原稿并保留旧标记"}</button></div>}
      <fieldset disabled={!!busy} className="emotion-section"><legend>情绪意图</legend><div className="emotion-fields"><Field label="目标受众" value={draft.intent.audience} onChange={v => changeIntent("audience", v)} /><Field label="体验情境" value={draft.intent.context} onChange={v => changeIntent("context", v)} /><label>作品媒介<select aria-label="作品媒介" value={draft.intent.medium} onChange={e => changeIntent("medium", e.target.value as EmotionIntent["medium"])}>{Object.entries(media).map(([value, label]) => <option value={value} key={value}>{label}</option>)}</select></label><Field label="结尾余韵" max={500} value={draft.intent.aftertaste} onChange={v => changeIntent("aftertaste", v)} /></div>
        {(["primary", "secondary"] as const).map(field => <div className="emotion-feeling" key={field}><h3>{field === "primary" ? "主感受（最多2项）" : "次感受（最多3项）"}</h3><div>{[...new Set([...FEELINGS, ...draft.intent[field]])].map(value => <label key={value}><input type="checkbox" aria-label={`${field === "primary" ? "主感受" : "次感受"}${value}`} checked={draft.intent[field].includes(value)} onChange={() => feeling(field, value)} />{value}</label>)}</div></div>)}
        <div className="emotion-custom"><label>自定义感受<input data-draft-field="custom-feeling" aria-label="自定义感受" value={custom} maxLength={500} onChange={e => setCustom(e.target.value)} /></label><button type="button" disabled={!custom.trim()} onClick={() => { if (feeling("primary", custom.trim())) setCustom(""); }}>加入主感受</button></div><Field label="创作约束（每行一项，最多20项）" max={10000} value={draft.intent.constraints.join("\n")} onChange={v => changeIntent("constraints", v.split("\n"))} />
      </fieldset>
      <fieldset disabled={!!busy} className="emotion-section"><legend>关键节拍（最多 64）</legend><p className="emotion-help">从真实原稿选中文字。节拍排列表示呈现顺序，人物选择不适用时可留空。最多标记 64 个关键节拍。</p><div className="emotion-writing"><div className="emotion-source">
        {context.blocks.length > 1 && <label>原文块<select aria-label="选择原文块" value={blockIndex} onChange={e => { setBlockIndex(Number(e.target.value)); setSelection({ start: 0, end: 0 }); }}>{context.blocks.map((b, i) => <option key={b.id ?? i} value={i}>{i + 1} · {Array.from(b.text).slice(0, 28).join("") || "空白块"}</option>)}</select></label>}
        <textarea ref={original} data-draft-field={`source-${block?.id ?? blockIndex}`} readOnly className="emotion-original" aria-label="用于标记的原文" value={block?.text.replace(/\r\n?/g,'\n') ?? ""} placeholder="先在剧本中写入原文，再回来标记。" onSelect={e => { try { setSelection(domEmotionSelection(block?.text ?? "", e.currentTarget.value, e.currentTarget.selectionStart, e.currentTarget.selectionEnd)); } catch { setSelection({ start: 0, end: 0 }); } }} />
        <button type="button" className="emotion-primary" disabled={selection.end <= selection.start || draft.beats.length >= 64} aria-describedby={draft.beats.length >= 64 ? "emotion-beat-limit" : undefined} onClick={() => void mark()}>标记所选文字为关键节拍</button>{draft.beats.length >= 64 && <p id="emotion-beat-limit" className="emotion-help" role="status">最多 64 个关键节拍，请先移除一个。</p>}</div>
        <ol className="emotion-beats">{draft.beats.map((beat, i) => <li key={beat.id}><div className="emotion-row"><label className="emotion-inline"><input type="checkbox" aria-label={`审校节拍${i + 1}`} checked={selected.includes(beat.id)} onChange={e => setSelected(s => e.target.checked ? [...s, beat.id] : s.filter(id => id !== beat.id))} />节拍 {i + 1}</label><div className="emotion-actions"><button type="button" aria-label={`上移节拍${i + 1}`} disabled={!i} onClick={() => move(beat.id, -1)}>上移</button><button type="button" aria-label={`下移节拍${i + 1}`} disabled={i === draft.beats.length - 1} onClick={() => move(beat.id, 1)}>下移</button><button type="button" onClick={() => remove(beat.id)}>移除</button></div></div>
          <blockquote>{beat.anchor.quote}</blockquote>{(beat.anchor.sourceKind !== context.source.kind || beat.anchor.sourceId !== context.source.id || beat.anchor.sourceRevision !== context.source.revision) && <p className="emotion-help">引用来自旧稿，保留标记待核对。</p>}<div className="emotion-actions"><button type="button" onClick={() => locate(beat.id)}>定位节拍{i + 1}原文</button><button type="button" disabled={selection.end <= selection.start} onClick={() => void mark(beat.id)}>用当前选段重新定位节拍{i + 1}</button></div>
          <Field id={`beat-${beat.id}-title`} label={`节拍${i + 1}标题`} max={120} value={beat.title} onChange={v => beatField(beat.id, "title", v)} /><Field id={`beat-${beat.id}-event`} label={`节拍${i + 1}发生的事`} value={beat.event} onChange={v => beatField(beat.id, "event", v)} /><div className="emotion-fields"><Field id={`beat-${beat.id}-choice`} label={`节拍${i + 1}人物选择`} max={500} value={beat.choice} onChange={v => beatField(beat.id, "choice", v)} /><Field id={`beat-${beat.id}-cost`} label={`节拍${i + 1}代价或后果`} max={500} value={beat.cost} onChange={v => beatField(beat.id, "cost", v)} /></div><Field id={`beat-${beat.id}-feeling`} label={`节拍${i + 1}观众感受或理解`} max={200} value={beat.feeling} onChange={v => beatField(beat.id, "feeling", v)} />
        </li>)}</ol></div>{!draft.beats.length && <p className="emotion-empty">尚未标记节拍，可以先保存意图。</p>}
      </fieldset>
      <fieldset disabled={!!busy} className="emotion-section"><legend>信息揭示（最多 32）</legend><p className="emotion-help">连接先前铺垫、揭示和后续回收。每一处都引用上面已有的节拍。最多 32 条信息揭示。</p><button type="button" disabled={!draft.beats.length || draft.reveals.length >= 32} aria-describedby={draft.reveals.length >= 32 ? "emotion-reveal-limit" : undefined} onClick={() => setDraft(d => d ? { ...d, reveals: [...d.reveals, { id: crypto.randomUUID(), fact: "", setupBeatIds: [], revealBeatId: d.beats.at(-1)!.id, payoffBeatIds: [], audienceBefore: "", audienceAfter: "" }] } : d)}>添加信息揭示</button>{draft.reveals.length >= 32 && <p id="emotion-reveal-limit" className="emotion-help" role="status">最多 32 条信息揭示，请先移除一条。</p>}
        {draft.reveals.map((r, i) => { const patch = (p: Partial<typeof r>) => setDraft(d => d ? { ...d, reveals: d.reveals.map(row => row.id === r.id ? { ...row, ...p } : row) } : d); return <section className="emotion-reveal" aria-label={`信息揭示${i + 1}`} key={r.id}><div className="emotion-row"><h3>揭示 {i + 1}</h3><button type="button" onClick={() => setDraft(d => d ? { ...d, reveals: d.reveals.filter(row => row.id !== r.id) } : d)}>移除此揭示</button></div><Field id={`reveal-${r.id}-fact`} label={`揭示${i + 1}事实`} value={r.fact} onChange={v => patch({ fact: v })} /><label>发生节拍<select aria-label={`揭示${i + 1}发生节拍`} value={r.revealBeatId} onChange={e => patch({ revealBeatId: e.target.value })}>{draft.beats.map((b, n) => <option value={b.id} key={b.id}>{n + 1} · {b.title}</option>)}</select></label>
          {(["setupBeatIds", "payoffBeatIds"] as const).map(field => <div className="emotion-reveal-choices" key={field}><h4>{field === "setupBeatIds" ? "先前铺垫" : "后续回收"}</h4>{draft.beats.map((b, n) => <label className="emotion-inline" key={b.id}><input type="checkbox" aria-label={`揭示${i + 1}${field === "setupBeatIds" ? "铺垫" : "回收"}节拍${n + 1}`} checked={r[field].includes(b.id)} onChange={e => patch({ [field]: e.target.checked ? [...r[field], b.id] : r[field].filter(id => id !== b.id) })} />{n + 1} · {b.title}</label>)}</div>)}
          <div className="emotion-fields"><Field id={`reveal-${r.id}-before`} label={`揭示${i + 1}先前理解`} value={r.audienceBefore} onChange={v => patch({ audienceBefore: v })} /><Field id={`reveal-${r.id}-after`} label={`揭示${i + 1}随后理解`} value={r.audienceAfter} onChange={v => patch({ audienceAfter: v })} /></div></section>; })}
      </fieldset>
      <section className="emotion-section" aria-label="局部结构审校"><h3>局部审校</h3><p className="emotion-help">核对所选节拍及关联的信息关系，检查结构和原文引用。不补写情节、不预测热度，也不代替真实观众反馈。媒介选项只记录创作意图。</p><div className="emotion-actions"><button type="button" className="emotion-primary" disabled={!!busy || stale || foreign || !selected.length} onClick={() => void mutate("review")}>{dirty ? "保存并审校选中节拍" : "审校选中节拍"}</button><span>已选 {selected.length} / {draft.beats.length}</span></div>
        {dirty && context.record?.design.review && <p className="emotion-help">设计已修改，原审校只对应旧保存版本。</p>}{review ? <div className="emotion-review"><p>结构检查：{review.beatIds.length}条节拍，{review.findings.length}项待核对</p>{review.findings.length ? <ul>{review.findings.map(f => <li key={f.id}><strong>{f.severity === "warning" ? "需核对" : "可补充"}</strong><p>{f.message}</p>{f.beatId && <button type="button" onClick={() => locate(f.beatId!)}>回到对应原文</button>}</li>)}</ul> : <p>本次未列出结构问题。创意质量和实际感受仍需评阅。</p>}</div> : <p className="emotion-empty">尚无与当前保存版本对应的审校结果。</p>}
      </section>
      <div className="emotion-actions"><button type="button" aria-expanded={comparisonOpen} onClick={() => setComparisonOpen(value => !value)}>{comparisonOpen ? '收起文字修改比较' : '比较文字修改'}</button>{ready && !surface.canOpenComparison && <span className="emotion-help" role="status">{surface.message || '比较文字修改需先有已保存节拍。'}</span>}</div>
      <p className="emotion-empty" role="note">{emotionWalkableNotClosedLoopNotice()}</p>
      {comparisonOpen && <EmotionComparison scope={scope} isCurrent={() => active()} onReturn={() => setComparisonOpen(false)} onLocate={(anchor,sourceHash) => {
        if (!context || anchor.sourceId !== context.source.id || anchor.sourceRevision !== context.source.revision || sourceHash !== context.source.sha256) { setError('原文已更新，请重新读取后定位。'); return; }
        const index = anchor.blockId ? context.blocks.findIndex(b => b.id === anchor.blockId && b.revision === anchor.blockRevision && b.sha256 === anchor.blockSHA256) : 0;
        const target = context.blocks[index];
        if (!target || Array.from(target.text).slice(anchor.start,anchor.end).join('') !== anchor.quote) { setError('原文引用已变化，没有猜测新位置。'); return; }
        const range = scalarEmotionSelection(target.text,anchor.start,anchor.end), generation = getSessionScope().generation; setBlockIndex(index);
        requestAnimationFrame(() => { if (!active() || getSessionScope().generation !== generation) return; const box = original.current; if (box) { box.focus(); box.setSelectionRange(range.start,range.end); box.scrollIntoView({block:'center'}); } });
      }} />}
      <footer className="emotion-footer"><p>设计随项目保存，原稿保持原样。新制作、采用和交付继续使用原流程。</p><button type="button" className="emotion-primary" disabled={!!busy || stale || foreign || !dirty} onClick={() => void mutate("save")}>保存创作意图</button></footer>
    </>}
  </section>;
}

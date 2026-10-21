"use client";

import { useEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react';
import { toast } from 'sonner';
import { ComposerMic } from '@/components/canvas/composer-mic';
import { insertDictationText } from '@/lib/orafo/dictation';
import { addBlock, addTextLayer, POSTER_RATIOS, posterRatio, posterTextChanges, selectPosterRatio, updateTextLayer, type PosterSizes, type PosterTextKind } from '@/lib/orafo/poster';
import { addSticker, STUDIO_FONTS, STUDIO_STICKERS, typefaceId } from '@/lib/orafo/studio-packs';
import { applyPosterTextDraft, posterTextSource, type PosterAssistantTarget } from '@/lib/orafo/poster-text-editor';
import { applyPosterLayoutDraft, posterLayoutSource } from '@/lib/orafo/poster-layout-editor';
import { useXiaopaiPosterEditor } from '@/components/assistant/xiaopai';
import type { PosterElement, PosterLayout } from '@/lib/studio';
import './canvas-editors.css';

const TEXT_KINDS: { kind: PosterTextKind; label: string }[] = [
 { kind: 'title', label: '标题' },
 { kind: 'body', label: '正文' },
 { kind: 'caption', label: '标签' },
];

const ALIGNS = [
 { value: 'left' as const, label: '左' },
 { value: 'center' as const, label: '中' },
 { value: 'right' as const, label: '右' },
];

const HEX = /^#[0-9a-fA-F]{6}$/;

function paintBlock(layout: PosterLayout, id: string, color: string): PosterLayout {
 if (!HEX.test(color)) return layout;
 return {
  ...layout,
  elements: layout.elements.map(element => element.id === id && element.type === 'rect' && element.color !== color ? { ...element, color } : element),
 };
}

function layerStyle(element: PosterElement): CSSProperties {
 return {
  left: element.x,
  top: element.y,
  width: element.width,
  height: element.height,
  color: element.type === 'text' ? element.color : undefined,
  background: element.type === 'rect' ? element.color : undefined,
  fontSize: element.fontSize,
  fontFamily: element.fontFamily,
  fontWeight: element.type === 'text' ? element.fontWeight : undefined,
  letterSpacing: element.type === 'text' ? element.letterSpacing : undefined,
  lineHeight: element.type === 'text' ? element.lineHeight : undefined,
  textAlign: element.type === 'text' ? element.textAlign ?? 'left' : undefined,
  opacity: element.opacity,
  transform: element.rotation ? `rotate(${element.rotation}deg)` : undefined,
 };
}

export function PosterEditor({ title, image, layout, layouts, typeface, onApply, onExport, exporting, onClose, assistantSlot, assistantTarget, canDictate }: {
 canDictate?: boolean;
 assistantSlot?: ReactNode;
 assistantTarget?: PosterAssistantTarget;
 title: string;
 image: string;
 layout: PosterLayout;
 layouts?: PosterSizes['layouts'];
 onApply: (next: { layout: PosterLayout; layouts: PosterSizes['layouts'] }) => void;
 onExport: (layout: PosterLayout) => void;
 exporting?: boolean;
 onClose: () => void;
 typeface?: string;
}) {
 const savedLayouts = layouts ?? {};
 const savedKey = JSON.stringify({ layout, layouts: savedLayouts });
 const layoutRef = useRef(layout);
 const layoutsRef = useRef(savedLayouts);
 layoutRef.current = layout;
 layoutsRef.current = savedLayouts;
 const [sizes, updateSizes] = useState<PosterSizes>(() => ({ ratio: posterRatio(layout), layout, layouts: savedLayouts }));
 const [selectedId, updateSelectedId] = useState<string | null>(null);
 const [assistantSession] = useState(() => crypto.randomUUID());
 const assistantState = useRef({ sizes, selectedId, savedKey, target: assistantTarget, epoch: 0 });
 // Update the source before React commits a state change so a repeated apply
 // in the same event cannot reuse the revision that was just consumed.
 if (assistantState.current.savedKey !== savedKey) {
  assistantState.current.savedKey = savedKey;
  assistantState.current.epoch += 1;
 }
 assistantState.current.target = assistantTarget;
 const textInput = useRef<HTMLTextAreaElement>(null);
 const sidebar = useRef<HTMLElement>(null);
 const [bottomInset, setBottomInset] = useState(0);
 const revision = `${assistantSession}:${assistantState.current.epoch}`;
 const selection = posterTextSource(assistantTarget, sizes, selectedId, revision);
 const layoutSource = posterLayoutSource(assistantTarget, sizes, selectedId, revision);
 const { expanded, setExpanded } = useXiaopaiPosterEditor(assistantTarget ? {
  source: { ...assistantTarget, revision, selection, ...(layoutSource ? { layoutSource } : {}) },
  bottomInset,
  apply: (proposal, original) => {
   const current = assistantState.current;
   const next = applyPosterTextDraft(current.target, current.sizes, current.selectedId, `${assistantSession}:${current.epoch}`, proposal, original);
   setSizes(next);
   return { message: '文字已放入当前图文草稿，点击顶部“应用”保存。', target: textInput.current };
  },
  applyLayout: (proposal, original) => {
   const current = assistantState.current;
   const next = applyPosterLayoutDraft(current.target, current.sizes, current.selectedId, `${assistantSession}:${current.epoch}`, proposal, original);
   setSizes(next);
   return { message: '排版与样式已放入当前图文草稿，点击顶部“应用”保存。', target: stage.current };
  },
  previewLayout: (proposal, original) => {
   const current = assistantState.current;
   const next = applyPosterLayoutDraft(current.target, current.sizes, current.selectedId, `${assistantSession}:${current.epoch}`, proposal, original);
   return { before: current.sizes.layout, after: next.layout, image };
  },
 } : null);
 const stage = useRef<HTMLDivElement>(null);
 const [scale, setScale] = useState(1);
 const draft = sizes.layout;
 const dirty = JSON.stringify({ layout: draft, layouts: sizes.layouts }) !== savedKey;
 const dirtyRef = useRef(dirty);
 dirtyRef.current = dirty;
 useEffect(() => {
  if (dirtyRef.current) return;
  const nextLayout = layoutRef.current;
  setSizes({ ratio: posterRatio(nextLayout), layout: nextLayout, layouts: layoutsRef.current });
  setSelectedId(null);
 }, [savedKey]);
 useEffect(() => {
  const node = sidebar.current;
  if (!node) return;
  const measure = () => {
   const next = window.innerWidth <= 800 ? Math.max(0, window.innerHeight - node.getBoundingClientRect().top) : 0;
   setBottomInset(current => current === next ? current : next);
  };
  measure();
  const observer = new ResizeObserver(measure);
  observer.observe(node);
  window.addEventListener('resize', measure);
  return () => { observer.disconnect(); window.removeEventListener('resize', measure); };
 }, []);
 useEffect(() => {
  const node = stage.current;
  if (!node) return;
  const fit = () => {
   const width = draft.width > 0 ? draft.width : 1;
   const height = draft.height > 0 ? draft.height : 1;
   const next = Math.min(Math.max(0, node.clientWidth - 48) / width, Math.max(0, node.clientHeight - 48) / height);
   setScale(Number.isFinite(next) && next > 0 ? next : 1);
  };
  fit();
  const observer = new ResizeObserver(fit);
  observer.observe(node);
  return () => observer.disconnect();
 }, [draft.width, draft.height]);
 useEffect(() => {
  const onKey = (event: KeyboardEvent) => {
   if (event.key !== 'Escape' || event.defaultPrevented) return;
   if (expanded) { setExpanded(false); return; }
   onClose();
  };
  window.addEventListener('keydown', onKey);
  return () => window.removeEventListener('keydown', onKey);
 }, [onClose, expanded, setExpanded]);
 const changes = useMemo(() => posterTextChanges(layout, draft), [layout, draft]);
 const selected = draft.elements.find(element => element.id === selectedId) ?? null;
 const spoken = (text: string) => {
  if (!selected || selected.type !== 'text') return;
  const current = selected.text ?? '';
  const field = textInput.current;
  const next = insertDictationText(current, field?.selectionStart ?? current.length, field?.selectionEnd ?? current.length, 4000, text);
  if (next.status === 'full') { toast.error('这里已经写满了，语音没有写进去'); return; }
  changeLayout(currentLayout => updateTextLayer(currentLayout, selected.id, { text: next.value }));
  requestAnimationFrame(() => field?.setSelectionRange(next.caret, next.caret));
 };
 const colorValue = HEX.test(selected?.color ?? '') ? selected!.color! : '#f5f5f5';
 function setSizes(next: PosterSizes | ((current: PosterSizes) => PosterSizes)) {
  const current = assistantState.current;
  const result = typeof next === 'function' ? next(current.sizes) : next;
  if (result === current.sizes) return;
  current.sizes = result;
  current.epoch += 1;
  updateSizes(result);
 }
 function setSelectedId(id: string | null) {
  const current = assistantState.current;
  if (id === current.selectedId) return;
  current.selectedId = id;
  current.epoch += 1;
  updateSelectedId(id);
 }
 function changeLayout(next: PosterLayout | ((current: PosterLayout) => PosterLayout)) {
  setSizes(current => ({ ...current, layout: typeof next === 'function' ? next(current.layout) : next }));
 }
 function chooseRatio(ratio: string) {
  setSizes(current => selectPosterRatio(current, ratio));
  setSelectedId(null);
 }
 function addKind(kind: PosterTextKind) {
  const id = crypto.randomUUID();
  changeLayout(current => addTextLayer(current, kind, id, typeface === 'serif' ? 'serif' : 'sans-serif'));
  setSelectedId(id);
 }
 function placeSticker(stickerId: string) {
  const id = crypto.randomUUID();
  changeLayout(current => addSticker(current, stickerId, id));
  setSelectedId(id);
 }
 function addColorBlock() {
  const id = crypto.randomUUID();
  changeLayout(current => addBlock(current, id));
  setSelectedId(id);
 }
 return <div className="poster-editor canvas-surface" role="dialog" aria-modal="true" aria-label="图文">
  <header className="poster-editor-bar">
   <div>
    <p>图文</p>
    <strong>{title || '页面'}</strong>
    <span>页面</span>
   </div>
   <div className="poster-editor-actions">
    <button type="button" onClick={onClose}>关闭</button>
    <button type="button" disabled={exporting} onClick={() => onExport(draft)}>导出</button>
    <button type="button" className="is-apply" disabled={!dirty} onClick={() => onApply({ layout: draft, layouts: sizes.layouts })}>应用</button>
   </div>
  </header>
  <div className="poster-editor-body">
   <div className="poster-stage" ref={stage}>
    <div className="poster-fit" style={{ width: draft.width * scale, height: draft.height * scale }}>
     <div className="poster-board" style={{ width: draft.width, height: draft.height, background: draft.background || '#141414', transform: `scale(${scale})` }} onClick={event => { if (event.target instanceof Element && event.target.closest(".poster-layer")) return; setSelectedId(null); }}>
      {image ? <img className="poster-base" src={image} alt="" /> : null}
      {draft.elements.map(element => {
       if (element.hidden) return null;
       const selectedClass = element.id === selectedId ? ' is-selected' : '';
       if (element.type === 'text') {
        return <button type="button" key={element.id} className={`poster-layer is-text${selectedClass}`} style={layerStyle(element)} onClick={() => setSelectedId(element.id)}>{element.text}</button>;
       }
       if (element.type === 'rect') {
        return <button type="button" key={element.id} className={`poster-layer is-rect${selectedClass}`} style={layerStyle(element)} aria-label="色块" onClick={() => setSelectedId(element.id)} />;
       }
       if (element.type === 'image' && element.url) {
        return <img key={element.id} className="poster-layer is-image" style={layerStyle(element)} src={element.url} alt="" />;
       }
       return null;
      })}
     </div>
    </div>
   </div>
   <aside className="poster-side" ref={sidebar}>
    <p className="poster-section-label">尺寸</p>
    <div className="poster-sizes">
     {POSTER_RATIOS.map(ratio => <button type="button" key={ratio} aria-pressed={sizes.ratio === ratio} onClick={() => chooseRatio(ratio)}>{ratio}</button>)}
    </div>
    <p className="poster-section-label">文字</p>
    <div className="poster-add">
     {TEXT_KINDS.map(item => <button type="button" key={item.kind} onClick={() => addKind(item.kind)}>{item.label}</button>)}
     <button type="button" onClick={addColorBlock}>色块</button>
    </div>
    <p className="poster-section-label">表情</p>
    <div className="poster-stickers" role="group" aria-label="表情包">
     {STUDIO_STICKERS.map(sticker => <button type="button" key={sticker.id} aria-label={`放入${sticker.label}`} onClick={() => placeSticker(sticker.id)}><b aria-hidden="true">{sticker.glyph}</b><span>{sticker.label}</span></button>)}
    </div>
    {assistantTarget && <div className="poster-add"><button type="button" onClick={() => setExpanded(true)}>让小拍改排版与样式</button></div>}
    {(selected?.type === 'text' || selected?.type === 'rect') && <p className="poster-section-label">图层属性</p>}
    {selected?.type === 'text' && <>
     <label className="poster-field">文字
      <span className="poster-voice">
       <textarea ref={textInput} data-voice-ignore aria-label="文字" value={selected.text ?? ''} onChange={event => {
        const text = event.target.value;
        changeLayout(current => updateTextLayer(current, selected.id, { text }));
       }} />
       <ComposerMic available={!!canDictate} onText={spoken} />
      </span>
     </label>
     {assistantTarget && <div className="poster-add"><button type="button" disabled={!selection} onClick={() => setExpanded(true)}>让小拍改文字</button></div>}
     <div className="poster-field">
      <span>字体</span>
      <div className="poster-align" role="group" aria-label="字体">
       {STUDIO_FONTS.map(font => <button type="button" key={font.id} aria-pressed={typefaceId(selected.fontFamily) === font.id} style={{ fontFamily: font.preview }} onClick={() => changeLayout(current => updateTextLayer(current, selected.id, { fontFamily: font.id }))}>{font.label}</button>)}
      </div>
     </div>
     <label className="poster-field">字号
      <input aria-label="字号" type="number" min={1} max={30000} value={selected.fontSize ?? ''} onChange={event => {
       const fontSize = Number(event.target.value);
       changeLayout(current => updateTextLayer(current, selected.id, { fontSize }));
      }} />
     </label>
    </>}
    {assistantTarget && !selection && <p className="poster-selection-hint">先选中一个可编辑的文字层，再让小拍修改文字。</p>}
    {(selected?.type === 'text' || selected?.type === 'rect') && <label className="poster-field">颜色
     <input aria-label="颜色" type="color" value={colorValue} onChange={event => {
      const color = event.target.value;
      changeLayout(current => selected.type === 'text' ? updateTextLayer(current, selected.id, { color }) : paintBlock(current, selected.id, color));
     }} />
    </label>}
    {selected?.type === 'text' && <div className="poster-field">
     <span>对齐</span>
     <div className="poster-align">
      {ALIGNS.map(item => <button type="button" key={item.value} aria-pressed={selected.textAlign === item.value} onClick={() => changeLayout(current => updateTextLayer(current, selected.id, { textAlign: item.value }))}>{item.label}</button>)}
     </div>
    </div>}
    {changes.length > 0 && <div className="poster-diff">
     {changes.map(change => <div key={change.id}>
      <p>文字</p>
      <p>改前</p>
      <p className="poster-before">{change.before}</p>
      <p>改后</p>
      <p className="poster-after">{change.after}</p>
     </div>)}
    </div>}
   </aside>
  </div>
  {assistantSlot}
 </div>;
}

"use client";

import { useEffect, useRef, useState, type PointerEvent as ReactPointerEvent } from 'react';
import { toast } from 'sonner';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { generationQuoteLabel, quoteError, quoteGeneration, sameGenerationQuote, type GenerationQuote } from '@/lib/orafo/generation-quote';
import './canvas-editors.css';
import './repaint.css';

function brush(node: HTMLCanvasElement) {
 return Math.max(8, Math.round(Math.min(node.width, node.height) * 0.03));
}

function contextOf(node: HTMLCanvasElement) {
 const context = node.getContext('2d');
 if (!context) return null;
 context.lineCap = 'round';
 context.lineJoin = 'round';
 context.strokeStyle = '#ffffff';
 context.fillStyle = '#ffffff';
 context.lineWidth = brush(node);
 return context;
}

function pointOf(event: ReactPointerEvent<HTMLCanvasElement>) {
 const node = event.currentTarget;
 const rect = node.getBoundingClientRect();
 return {
  x: ((event.clientX - rect.left) / rect.width) * node.width,
  y: ((event.clientY - rect.top) / rect.height) * node.height,
 };
}

function hasPaint(node: HTMLCanvasElement) {
 const context = node.getContext('2d');
 if (!context || node.width < 1 || node.height < 1) return false;
 const pixels = context.getImageData(0, 0, node.width, node.height).data;
 for (let index = 3; index < pixels.length; index += 4) if (pixels[index] > 0) return true;
 return false;
}

export function PosterRepaint({ image, busy, error, status, onClose, onPaint }: { image: string; busy: boolean; error?: string; status?: string; onClose: () => void; onPaint: (file: File, size: string) => Promise<void> }) {
 const stage = useRef<HTMLDivElement>(null);
 const canvas = useRef<HTMLCanvasElement>(null);
 const returnFocus = useRef<HTMLElement | null>(null);
 const mounted = useRef(true);
 const submittingLock = useRef(false);
 const drawing = useRef<{ x: number; y: number } | null>(null);
 const [natural, setNatural] = useState<{ width: number; height: number } | null>(null);
 const [box, setBox] = useState<{ width: number; height: number } | null>(null);
 const [imageFailed, setImageFailed] = useState(false);
 const [submitting, setSubmitting] = useState(false);
 const [localStatus, setLocalStatus] = useState('');
 const [feedback, setFeedback] = useState<{ error: boolean; text: string } | null>(null);
 const [editQuote, setEditQuote] = useState<GenerationQuote | null>(null);
 const [editQuoteError, setEditQuoteError] = useState<string | null>(null);
 const locked = busy || submitting;
 const errorText = locked ? '' : error || (feedback?.error ? feedback.text : '');
 const statusText = locked ? status || localStatus || '正在提交重绘…' : feedback && !feedback.error ? feedback.text : '';

 useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
 useEffect(() => {
  if (!natural) { setEditQuote(null); setEditQuoteError(null); return; }
  let cancelled = false;
  setEditQuote(null);
  void quoteGeneration([{ modality: "image", calls: 1, edit: true, size: `${natural.width}x${natural.height}` }]).then(quote => { if (!cancelled) setEditQuote(quote); }, error => { if (!cancelled) setEditQuoteError(quoteError(error)); });
  return () => { cancelled = true; };
 }, [natural]);

 useEffect(() => {
  setNatural(null);
  setBox(null);
  setImageFailed(false);
  setFeedback(null);
 }, [image]);

 useEffect(() => {
  if (!natural || !stage.current) return;
  const fit = () => {
   const parent = stage.current;
   if (!parent || parent.clientWidth < 1 || parent.clientHeight < 1) return;
   const scale = Math.min(parent.clientWidth / natural.width, parent.clientHeight / natural.height, 1);
   setBox({ width: Math.max(1, Math.floor(natural.width * scale)), height: Math.max(1, Math.floor(natural.height * scale)) });
  };
  fit();
  const observer = new ResizeObserver(fit);
  observer.observe(stage.current);
  return () => observer.disconnect();
 }, [natural]);

 function down(event: ReactPointerEvent<HTMLCanvasElement>) {
  if (event.button !== 0 || locked) return;
  const node = event.currentTarget;
  const context = contextOf(node);
  if (!context) return;
  setFeedback(null);
  node.setPointerCapture(event.pointerId);
  const at = pointOf(event);
  drawing.current = at;
  context.beginPath();
  context.arc(at.x, at.y, context.lineWidth / 2, 0, Math.PI * 2);
  context.fill();
 }

 function move(event: ReactPointerEvent<HTMLCanvasElement>) {
  const from = drawing.current;
  if (!from || locked) return;
  const node = event.currentTarget;
  const context = contextOf(node);
  if (!context) return;
  const at = pointOf(event);
  context.beginPath();
  context.moveTo(from.x, from.y);
  context.lineTo(at.x, at.y);
  context.stroke();
  drawing.current = at;
 }

 function up() {
  drawing.current = null;
 }

 async function submit() {
  const node = canvas.current;
  if (!node || busy || submittingLock.current || !natural) return;
  submittingLock.current = true;
  setSubmitting(true);
  setFeedback(null);
  setLocalStatus('正在保存涂抹…');
  let submitted = false;
  try {
   if (!hasPaint(node)) {
    setFeedback({ error: false, text: '先涂抹要改的地方' });
    toast.info('先涂抹要改的地方');
    return;
   }
   const blob = await new Promise<Blob | null>(resolve => node.toBlob(resolve, 'image/png'));
   if (!blob) throw new Error('mask_not_saved');
   if (!mounted.current) return;
   setLocalStatus('正在提交重绘…');
   const size = `${node.width}x${node.height}`;
   const fresh = await quoteGeneration([{ modality: "image", calls: 1, edit: true, size }]);
   if (!editQuote || !sameGenerationQuote(editQuote, fresh)) {
    setEditQuote(fresh);
    toast.info('价目已更新，请再看一次积分后确认');
    return;
   }
   submitted = true;
   await onPaint(new File([blob], 'mask.png', { type: 'image/png' }), size);
  } catch {
   const message = submitted ? '提交尚未确认，请保留涂抹并到制作进度核对原任务。' : '涂抹没有保存，可以再试一次';
   if (mounted.current) { setFeedback({ error: true, text: message }); toast.error(message); }
  } finally {
   submittingLock.current = false;
   if (mounted.current) { setSubmitting(false); setLocalStatus(''); }
  }
 }

 return <Dialog open onOpenChange={open => { if (!open && !locked) onClose(); }}><DialogContent className="poster-repaint canvas-surface" style={{ translate: 'none', transform: 'none' }} showCloseButton={false} aria-busy={locked}
  onOpenAutoFocus={() => { returnFocus.current = document.activeElement instanceof HTMLElement ? document.activeElement : null; }}
  onEscapeKeyDown={event => { if (locked) event.preventDefault(); }}
  onCloseAutoFocus={event => {
   event.preventDefault();
   const previous = returnFocus.current;
   const target = previous?.isConnected && previous !== document.body && previous !== document.documentElement && previous.getClientRects().length > 0 && !previous.matches(':disabled')
    ? previous
    : Array.from(document.querySelectorAll<HTMLButtonElement>('button.canvas-more')).find(button => !button.disabled && button.getClientRects().length > 0);
   target?.focus({ preventScroll: true });
  }}>
  <header className="poster-repaint-bar">
   <div>
    <DialogTitle asChild><strong>局部重绘</strong></DialogTitle>
    <DialogDescription asChild><p>涂抹要修改的地方</p></DialogDescription>
   </div>
   <div className="poster-repaint-actions">
    <button type="button" onClick={onClose} disabled={locked}>取消</button>
    <button type="button" className="is-apply" disabled={locked || !box || imageFailed || !editQuote} title={editQuoteError ?? (editQuote ? `价目 ${editQuote.version}` : undefined)} onClick={() => { void submit(); }}>{locked ? '正在提交…' : editQuoteError ? '还不能报价' : editQuote ? `开始重绘 · ${generationQuoteLabel(editQuote)}` : '正在核价'}</button>
   </div>
  </header>
  {errorText ? <div className="poster-repaint-feedback is-error" role="alert">{errorText}</div> : statusText && <div className="poster-repaint-feedback" role="status" aria-atomic="true">{locked && <span className="poster-repaint-spinner" aria-hidden="true" />}<span>{statusText}</span></div>}
  <div className="poster-repaint-viewport"><div className="poster-repaint-stage" ref={stage}>
   <img className="poster-repaint-probe" src={image} alt="" draggable={false} onLoad={event => {
    const loaded = event.currentTarget;
    if (loaded.naturalWidth < 1 || loaded.naturalHeight < 1) return;
    setImageFailed(false);
    setNatural({ width: loaded.naturalWidth, height: loaded.naturalHeight });
   }} onError={() => { setImageFailed(true); setNatural(null); setBox(null); }} />
   {box && natural ? <div className="poster-repaint-frame" style={{ width: box.width, height: box.height }}>
    <img src={image} alt="" draggable={false} />
    <canvas ref={canvas} width={natural.width} height={natural.height} aria-label="涂抹区域" onPointerDown={down} onPointerMove={move} onPointerUp={up} onPointerCancel={up} />
   </div> : <div className="poster-repaint-empty" role={imageFailed ? 'alert' : 'status'} aria-atomic="true">{imageFailed ? <><strong>原图暂时没有读出来</strong><p>请关闭后重新打开。</p></> : <><span className="poster-repaint-spinner" aria-hidden="true" /><p>正在读取原图…</p></>}</div>}
  </div></div>
 </DialogContent></Dialog>;
}

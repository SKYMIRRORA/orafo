"use client";

import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { Check, Copy, FileText, List } from 'lucide-react';
import { MarkdownContent } from './markdown-content';
import { extractMarkdownHeadings, queryUniqueOutlineTarget } from '@/lib/orafo/markdown';
import './markdown-viewer.css';

export type MarkdownViewerProps = {
 text: string;
 title?: string;
 outline?: boolean;
 linkMode?: 'safe' | 'inert';
 copyLabel?: string;
 className?: string;
};

/** A read-only document surface. Source and copy always use the unmodified input. */
export function MarkdownViewer({ text, title = '文档', outline = true, linkMode = 'safe', copyLabel = '复制全文', className = '' }: MarkdownViewerProps) {
 const instance = useId().replace(/[^a-zA-Z0-9_-]/g, '');
 // Remount the local reader when the document changes so it cannot retain stale copy or navigation state.
 return <Reader key={text} text={text} title={title} outline={outline} linkMode={linkMode} copyLabel={copyLabel} className={className} idPrefix={`md-${instance}`} />;
}

function Reader({ text, title, outline, linkMode, copyLabel, className, idPrefix }: Required<MarkdownViewerProps> & { idPrefix: string }) {
 const [view, setView] = useState<'reading' | 'source'>('reading');
 const [outlineOpen, setOutlineOpen] = useState(false);
 const [copyState, setCopyState] = useState<'idle' | 'copied' | 'failed'>('idle');
 const [active, setActive] = useState('');
 const region = useRef<HTMLDivElement>(null);
 const copyTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
 const copyAttempt = useRef(0);
 const alive = useRef(true);
 const headings = useMemo(() => extractMarkdownHeadings(text, idPrefix), [text, idPrefix]);
 const outlineHeadings = useMemo(() => headings[0]?.depth === 1 ? headings.slice(1) : headings, [headings]);
 const outlineDepth = outlineHeadings.length ? Math.min(...outlineHeadings.map(heading => heading.depth)) : 1;
 const hasOutline = outline && outlineHeadings.length > 1 && view === 'reading';
 useEffect(() => {
  alive.current = true;
  return () => { alive.current = false; clearTimeout(copyTimer.current); };
 }, []);
 useEffect(() => {
  if (!hasOutline || !region.current || typeof IntersectionObserver === 'undefined') return;
  const visible = new Set<string>();
  const observer = new IntersectionObserver(entries => {
   entries.forEach(entry => { if (entry.isIntersecting) visible.add(entry.target.id); else visible.delete(entry.target.id); });
   const first = outlineHeadings.find(heading => visible.has(heading.id));
   if (first) setActive(first.id);
  }, { rootMargin: '-8% 0px -55% 0px', threshold: 0 });
  region.current.querySelectorAll<HTMLElement>('.markdown-content [id]').forEach(element => {
   if (outlineHeadings.some(heading => heading.id === element.id)) observer.observe(element);
  });
  return () => observer.disconnect();
 }, [hasOutline, outlineHeadings]);
 async function copy() {
  const attempt = ++copyAttempt.current;
  clearTimeout(copyTimer.current);
  try {
   await navigator.clipboard.writeText(text);
   if (!alive.current || attempt !== copyAttempt.current) return;
   setCopyState('copied');
  } catch {
   if (!alive.current || attempt !== copyAttempt.current) return;
   setCopyState('failed');
  }
  copyTimer.current = setTimeout(() => setCopyState('idle'), 3000);
 }
 function jump(id: string) {
  if (!region.current) return;
  // Missing or duplicate rendered ids are not accurately locatable.
  const target = queryUniqueOutlineTarget(region.current, id);
  if (!target) return;
  target.scrollIntoView({ block: 'start', behavior: 'instant' });
  target.focus({ preventScroll: true });
  setActive(id);
 }
 return <section className={`markdown-viewer ${className}`} aria-label={title}>
  <header className="markdown-viewer-toolbar">
   <span className="markdown-viewer-title"><FileText size={16} aria-hidden="true" /><span>{title}</span></span>
   <div className="markdown-viewer-actions">
    <div className="markdown-viewer-modes" role="group" aria-label={`${title}查看方式`}>
     <button type="button" aria-pressed={view === 'reading'} aria-controls={`${idPrefix}-body`} onClick={() => setView('reading')}>阅读</button>
     <button type="button" aria-pressed={view === 'source'} aria-controls={`${idPrefix}-body`} onClick={() => setView('source')}>原文</button>
    </div>
    {hasOutline && <button type="button" className="markdown-viewer-outline-toggle" aria-label="文档目录" onClick={() => setOutlineOpen(value => !value)} aria-expanded={outlineOpen} aria-controls={`${idPrefix}-outline`}><List size={15} aria-hidden="true" /><span>目录</span></button>}
    <button type="button" className="markdown-viewer-copy" onClick={() => { void copy(); }} aria-label={copyLabel}>{copyState === 'copied' ? <Check size={15} aria-hidden="true" /> : <Copy size={15} aria-hidden="true" />}<span>{copyState === 'copied' ? '已复制' : copyLabel}</span></button>
   </div>
  </header>
  <span className="markdown-viewer-status" role="status">{copyState === 'copied' ? '已复制原始 Markdown 全文' : copyState === 'failed' ? '复制失败，请切换到原文选择文字复制。' : ''}</span>
  <div ref={region} id={`${idPrefix}-body`} className={`markdown-viewer-layout${hasOutline ? ' has-outline' : ''}`}>
   {hasOutline && <aside className={`markdown-viewer-outline${outlineOpen ? ' is-open' : ''}`}>
    <nav id={`${idPrefix}-outline`} className="markdown-viewer-outline-nav" aria-label={`${title}目录`}>
     <span className="markdown-viewer-outline-label">本文目录</span>
     <ol>{outlineHeadings.map(heading => <li key={heading.id}><button type="button" style={{ paddingInlineStart: 16 + Math.min(heading.depth - outlineDepth, 3) * 12 }} aria-current={active === heading.id ? 'location' : undefined} onClick={() => jump(heading.id)}>{heading.text}</button></li>)}</ol>
    </nav>
   </aside>}
   <div className="markdown-viewer-document">{!text.trim() ? <p className="markdown-viewer-empty">暂无文档内容</p> : view === 'source' ? <pre className="markdown-viewer-source" tabIndex={0} aria-label={`${title} Markdown 原文`}>{text}</pre> : <MarkdownContent text={text} idPrefix={idPrefix} headings={headings} linkMode={linkMode} />}</div>
  </div>
 </section>;
}

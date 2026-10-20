"use client";

import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { BookOpen, Check, ChevronDown, Code2, Copy, FileText, List } from 'lucide-react';
import { MarkdownContent } from './markdown-content';
import { extractMarkdownHeadings } from '@/lib/orafo/markdown';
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
 const alive = useRef(true);
 const headings = useMemo(() => extractMarkdownHeadings(text, idPrefix), [text, idPrefix]);
 const hasOutline = outline && headings.length > 1 && view === 'reading';
 useEffect(() => {
  alive.current = true;
  return () => { alive.current = false; clearTimeout(copyTimer.current); };
 }, []);
 useEffect(() => {
  if (!hasOutline || !region.current || typeof IntersectionObserver === 'undefined') return;
  const visible = new Set<string>();
  const observer = new IntersectionObserver(entries => {
   entries.forEach(entry => { if (entry.isIntersecting) visible.add(entry.target.id); else visible.delete(entry.target.id); });
   const first = headings.find(heading => visible.has(heading.id));
   if (first) setActive(first.id);
  }, { rootMargin: '-8% 0px -55% 0px', threshold: 0 });
  region.current.querySelectorAll<HTMLElement>('.markdown-content [id]').forEach(element => {
   if (headings.some(heading => heading.id === element.id)) observer.observe(element);
  });
  return () => observer.disconnect();
 }, [hasOutline, headings]);
 async function copy() {
  clearTimeout(copyTimer.current);
  try {
   await navigator.clipboard.writeText(text);
   if (!alive.current) return;
   setCopyState('copied');
  } catch {
   if (!alive.current) return;
   setCopyState('failed');
  }
  copyTimer.current = setTimeout(() => setCopyState('idle'), 3000);
 }
 function jump(id: string) {
  const target = document.getElementById(id);
  if (!target || !region.current?.contains(target)) return;
  target.scrollIntoView({ block: 'start', behavior: 'instant' });
  target.focus({ preventScroll: true });
  setActive(id);
 }
 return <section className={`markdown-viewer ${className}`} aria-label={title}>
  <header className="markdown-viewer-toolbar">
   <span className="markdown-viewer-title"><FileText size={16} aria-hidden="true" /><span>{title}</span></span>
   <div className="markdown-viewer-actions">
    <div className="markdown-viewer-modes" role="group" aria-label={`${title}查看方式`}>
     <button type="button" aria-pressed={view === 'reading'} aria-controls={`${idPrefix}-body`} onClick={() => setView('reading')}><BookOpen size={15} aria-hidden="true" />阅读</button>
     <button type="button" aria-pressed={view === 'source'} aria-controls={`${idPrefix}-body`} onClick={() => setView('source')}><Code2 size={15} aria-hidden="true" />原文</button>
    </div>
    <button type="button" className="markdown-viewer-copy" onClick={() => { void copy(); }} aria-label={copyLabel}>{copyState === 'copied' ? <Check size={15} aria-hidden="true" /> : <Copy size={15} aria-hidden="true" />}<span>{copyState === 'copied' ? '已复制' : copyLabel}</span></button>
   </div>
  </header>
  <span className="markdown-viewer-status" role="status">{copyState === 'copied' ? '已复制原始 Markdown 全文' : copyState === 'failed' ? '复制失败，请切换到原文选择文字复制。' : ''}</span>
  <div ref={region} id={`${idPrefix}-body`} className={`markdown-viewer-layout${hasOutline ? ' has-outline' : ''}`}>
   {hasOutline && <aside className={`markdown-viewer-outline${outlineOpen ? ' is-open' : ''}`}>
    <button type="button" className="markdown-viewer-outline-toggle" onClick={() => setOutlineOpen(value => !value)} aria-expanded={outlineOpen} aria-controls={`${idPrefix}-outline`}><span><List size={16} aria-hidden="true" />文档目录</span><ChevronDown size={15} aria-hidden="true" /></button>
    <nav id={`${idPrefix}-outline`} className="markdown-viewer-outline-nav" aria-label={`${title}目录`}>
     <span className="markdown-viewer-outline-label">本页内容</span>
     <ol>{headings.map(heading => <li key={heading.id} style={{ paddingInlineStart: Math.min(heading.depth - 1, 3) * 12 }}><button type="button" aria-current={active === heading.id ? 'location' : undefined} onClick={() => jump(heading.id)}>{heading.text}</button></li>)}</ol>
    </nav>
   </aside>}
   <div className="markdown-viewer-document">{!text.trim() ? <p className="markdown-viewer-empty">暂无文档内容</p> : view === 'source' ? <pre className="markdown-viewer-source" tabIndex={0} aria-label={`${title} Markdown 原文`}>{text}</pre> : <MarkdownContent text={text} idPrefix={idPrefix} headings={headings} linkMode={linkMode} />}</div>
  </div>
 </section>;
}

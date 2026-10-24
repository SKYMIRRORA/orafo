import { createElement, useEffect, useId, useMemo, useRef, useState } from 'react';
import type { ComponentPropsWithoutRef, ReactNode } from 'react';
import type { Element, Root } from 'hast';
import ReactMarkdown from 'react-markdown';
import type { Components } from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { extractMarkdownHeadings, normalizeMarkdownIdPrefix, resolveMarkdownAnchor, safeMarkdownUrl } from '../lib/orafo/markdown';
import type { MarkdownHeading } from '../lib/orafo/markdown';
import './markdown-viewer.css';

export type { MarkdownHeading } from '../lib/orafo/markdown';

export interface MarkdownContentProps {
  text: string;
  idPrefix?: string;
  className?: string;
  linkMode?: 'safe' | 'inert';
  headings?: MarkdownHeading[];
  actionLinks?: Readonly<Record<string, { id: string; onClick: () => void }>>;
}

function nodeText(node: { value?: string; children?: unknown[] }): string {
  if (typeof node.value === 'string') return node.value;
  return (node.children || []).map(child => nodeText(child as Parameters<typeof nodeText>[0])).join('');
}

function CodeBlock({ node, children }: { node?: Element; children?: ReactNode }) {
  const [copyState, setCopyState] = useState({ text: '', message: '' });
  const mounted = useRef(false);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  const code = node?.children.find(child => child.type === 'element' && child.tagName === 'code') as Element | undefined;
  const classNames = code?.properties.className;
  const language = (Array.isArray(classNames) ? classNames : []).find(value => typeof value === 'string' && value.startsWith('language-'))?.toString().slice(9);
  const text = node ? nodeText(node) : '';
  const currentText = useRef(text);
  const copyAttempt = useRef(0);
  currentText.current = text;
  const notice = copyState.text === text ? copyState.message : '';
  const copy = async () => {
    const attempt = ++copyAttempt.current;
    setCopyState({ text, message: '' });
    try {
      await navigator.clipboard.writeText(text);
      if (mounted.current && currentText.current === text && copyAttempt.current === attempt) setCopyState({ text, message: '代码已复制' });
    } catch {
      if (mounted.current && currentText.current === text && copyAttempt.current === attempt) setCopyState({ text, message: '复制失败，请选中代码后复制' });
    }
  };
  return <div className="markdown-codeblock">
    <div className="markdown-code-header"><span className="markdown-code-language">{language || '纯文本'}</span><button type="button" onClick={() => void copy()} aria-label={`复制${language ? ` ${language}` : ''}代码`}>{notice === '代码已复制' ? '已复制' : '复制代码'}</button></div>
    <pre tabIndex={0} role="region" aria-label={`${language || '纯文本'}代码，可横向滚动`}>{children}</pre>
    <span className="markdown-copy-status" role="status" aria-live="polite">{notice}</span>
  </div>;
}

function namespaceFootnotes(prefix: string) {
  return () => (tree: Root) => {
    const visit = (node: Root | Element) => {
      if (node.type === 'element') {
        if (node.properties.id === 'footnote-label') node.properties.id = `${prefix}-footnote-label`;
        if (Array.isArray(node.properties.ariaDescribedBy)) {
          node.properties.ariaDescribedBy = node.properties.ariaDescribedBy.map(value => value === 'footnote-label' ? `${prefix}-footnote-label` : value);
        }
      }
      for (const child of node.children) if (child.type === 'element') visit(child);
    };
    visit(tree);
  };
}

/** Shared read-only Markdown. Raw HTML is escaped and images never fetch. */
export function MarkdownContent({ text, idPrefix, className, linkMode = 'safe', headings: suppliedHeadings, actionLinks }: MarkdownContentProps) {
  const instanceId = useId();
  const prefix = normalizeMarkdownIdPrefix(idPrefix || `markdown-${instanceId}`);
  const root = useRef<HTMLDivElement>(null);
  const headings = useMemo(() => suppliedHeadings || extractMarkdownHeadings(text, prefix), [text, prefix, suppliedHeadings]);
  const footnotes = useMemo(() => namespaceFootnotes(prefix), [prefix]);
  // Component identities must survive outline state updates: replacing these
  // functions remounts focused headings and discards each block's copy state.
  const components = useMemo<Components>(() => {
    const byLine = new Map(headings.map(heading => [heading.line, heading]));
    const heading = (tag: 'h1' | 'h2' | 'h3' | 'h4' | 'h5' | 'h6'): NonNullable<Components['h1']> => ({ node, children, ...props }) => {
      const match = node?.position ? byLine.get(node.position.start.line) : undefined;
      return createElement(tag, { ...props, ...(match ? { id: match.id, tabIndex: -1 } : {}) }, children);
    };
    return {
    h1: heading('h1'), h2: heading('h2'), h3: heading('h3'), h4: heading('h4'), h5: heading('h5'), h6: heading('h6'),
    pre: ({ node, children }) => <CodeBlock node={node}>{children}</CodeBlock>,
    table: ({ node: _node, children, ...props }) => <div className="markdown-table-scroll" role="region" aria-label="Markdown 表格，可横向滚动" tabIndex={0}><table {...props}>{children}</table></div>,
    input: ({ node: _node, ...props }) => <input {...props} disabled />,
    img: ({ alt }) => <span className="markdown-image-placeholder" role="img" aria-label={alt || '图片，未自动加载'}><span aria-hidden="true">图片</span>{alt && <span>{alt}</span>}</span>,
    a: ({ node, children, href, ...props }) => {
      const action = href && actionLinks && Object.prototype.hasOwnProperty.call(actionLinks, href) ? actionLinks[href] : null;
      if (linkMode !== 'inert' && action) return <button type="button" role="link" className="markdown-anchor markdown-action" data-help-action={action.id} onClick={action.onClick}>{children}</button>;
      const safe = safeMarkdownUrl(href);
      if (linkMode === 'inert' || !safe) return <span className="markdown-inert-link" title={props.title} id={props.id}>{children}</span>;
      if (!safe.startsWith('#')) return <a {...props} href={safe} target="_blank" rel="noopener noreferrer">{children}</a>;
      const targetId = resolveMarkdownAnchor(safe, headings, prefix);
      if (!targetId) return <span className="markdown-inert-link" title={props.title} id={props.id}>{children}</span>;
      const follow: ComponentPropsWithoutRef<'button'>['onClick'] = event => {
        event.preventDefault();
        const target = root.current?.ownerDocument.getElementById(targetId);
        if (!target || !root.current?.contains(target)) return;
        target.scrollIntoView({ block: 'start' });
        if (!target.hasAttribute('tabindex')) target.setAttribute('tabindex', '-1');
        target.focus({ preventScroll: true });
      };
      return <button type="button" role="link" className={['markdown-anchor', props.className].filter(Boolean).join(' ')} id={props.id} title={props.title} aria-label={props['aria-label']} aria-describedby={props['aria-describedby']} data-footnote-ref={node?.properties.dataFootnoteRef !== undefined ? '' : undefined} data-footnote-backref={node?.properties.dataFootnoteBackref !== undefined ? '' : undefined} data-markdown-target={targetId} onClick={follow}>{children}</button>;
    },
    };
  }, [headings, prefix, linkMode, actionLinks]);
  return <div ref={root} className={['markdown-content', className].filter(Boolean).join(' ')}><ReactMarkdown remarkPlugins={[remarkGfm]} rehypePlugins={[footnotes]} remarkRehypeOptions={{ clobberPrefix: `${prefix}-footnote-`, footnoteLabel: '脚注', footnoteBackLabel: '返回正文引用' }} components={components} urlTransform={value => safeMarkdownUrl(value) || ''}>{text}</ReactMarkdown></div>;
}

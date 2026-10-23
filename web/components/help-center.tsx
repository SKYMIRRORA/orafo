import { useEffect, useMemo, useRef, useState } from 'react';
import { ArrowLeft, BookOpen, ChevronRight, ExternalLink, Search, X } from 'lucide-react';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from './ui/dialog';
import { MarkdownContent } from './markdown-content';
import { helpArticles, helpCategories } from '../lib/orafo/help-content';
import { resolveHelpUrl, searchHelp, suggestedHelpId } from '../lib/orafo/help-navigation';
import apifox from '../../docs/help/apifox.json';
import './help-center.css';

export default function HelpCenter({ open, onOpenChange, context = 'home', fallbackFocusSelector }: { open: boolean; onOpenChange: (open: boolean) => void; context?: string; fallbackFocusSelector?: string }) {
  const [query, setQuery] = useState('');
  const [category, setCategory] = useState('');
  const [selected, setSelected] = useState<string | null>(null);
  const search = useRef<HTMLInputElement>(null);
  const reader = useRef<HTMLDivElement>(null);
  const articleTitle = useRef<HTMLHeadingElement>(null);
  const returnFocus = useRef<HTMLElement | null>(null);
  const listScroll = useRef(0);
  const list = useRef<HTMLDivElement>(null);
  const results = useMemo(() => searchHelp(helpArticles, query, category), [query, category]);
  const article = helpArticles.find(item => item.id === selected);
  const suggestion = helpArticles.find(item => item.id === suggestedHelpId(context));
  const siteUrl = resolveHelpUrl(apifox.siteUrl);
  const articleUrl = article ? resolveHelpUrl((apifox.articles as Record<string, string>)[article.id]) : null;
  const showArticle = (id: string) => { listScroll.current = list.current?.scrollTop ?? listScroll.current; setSelected(id); };
  const back = () => setSelected(null);
  useEffect(() => { if (list.current) list.current.scrollTop = 0; }, [query, category]);
  useEffect(() => {
    if (!open) return;
    if (article) { reader.current?.scrollTo(0, 0); articleTitle.current?.focus({ preventScroll: true }); }
    else { if (list.current) list.current.scrollTop = listScroll.current; search.current?.focus({ preventScroll: true }); }
  }, [open, article]);

  return <Dialog open={open} onOpenChange={onOpenChange}>
    <DialogContent className="help-center" showCloseButton={false}
      onOpenAutoFocus={event => {
        event.preventDefault();
        returnFocus.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
        // Dialog's portal may mount after the parent's open effect has run.
        if (list.current) list.current.scrollTop = listScroll.current;
        (article ? articleTitle.current : search.current)?.focus({ preventScroll: true });
      }}
      onCloseAutoFocus={event => {
        event.preventDefault();
        // A profile-menu item is removed when that menu closes to open help.
        const target = returnFocus.current?.isConnected ? returnFocus.current : fallbackFocusSelector ? document.querySelector<HTMLElement>(fallbackFocusSelector) : null;
        target?.focus();
      }}>
      <header className="help-header">
        <div className="help-heading"><BookOpen size={21}/><div><DialogTitle>帮助中心</DialogTitle><DialogDescription>找到方法，继续创作。</DialogDescription></div></div>
        <button type="button" className="help-icon-button" aria-label="关闭帮助" onClick={() => onOpenChange(false)}><X size={20}/></button>
      </header>
      {article ? <>
        <div className="help-reader-toolbar"><button type="button" className="help-back" onClick={back}><ArrowLeft size={16}/>返回文档列表</button>{articleUrl && <a href={articleUrl} target="_blank" rel="noopener noreferrer" className="help-external">在 Apifox 阅读<ExternalLink size={14}/></a>}</div>
        <div className="help-reader" ref={reader}>
          <article className="help-article font-document">
            <p className="help-category-label">{article.category}</p>
            <h2 ref={articleTitle} tabIndex={-1}>{article.title}</h2>
            <p className="help-article-summary">{article.summary}</p>
            <MarkdownContent text={article.body.replace(/^#\s+[^\n]+\n/, '')} idPrefix={`help-${article.id}`} className="markdown-embedded"/>
            {!!article.related.length && <nav className="help-related" aria-label="相关阅读"><h3>接着看</h3>{article.related.map(id => {
              const related = helpArticles.find(item => item.id === id);
              return related && <button type="button" key={id} onClick={() => showArticle(id)}>{related.title}<ChevronRight size={16}/></button>;
            })}</nav>}
          </article>
        </div>
      </> : <>
        <div className="help-search"><Search size={18}/><input ref={search} aria-label="搜索帮助" placeholder="搜索问题、功能或操作" value={query} maxLength={200} onChange={event => { setQuery(event.target.value); listScroll.current = 0; }}/>{query && <button type="button" className="help-icon-button" aria-label="清除帮助搜索" onClick={() => { setQuery(''); search.current?.focus(); }}><X size={16}/></button>}</div>
        <div className="help-body">
          <nav className="help-categories" aria-label="帮助分类">{['', ...helpCategories].map(name => <button type="button" key={name} aria-pressed={category === name} onClick={() => { setCategory(name); listScroll.current = 0; }}>{name || '全部文档'}<span>{name ? helpArticles.filter(item => item.category === name).length : helpArticles.length}</span></button>)}</nav>
          <div className="help-results" ref={list} onScroll={event => { listScroll.current = event.currentTarget.scrollTop; }}>
            {!query.trim() && !category && suggestion && <button type="button" className="help-suggestion" onClick={() => showArticle(suggestion.id)}><span>从这里开始</span><strong>{suggestion.title}</strong><p>{suggestion.summary}</p><ChevronRight size={20}/></button>}
            <p className="help-result-count" role="status" aria-live="polite">{query.trim() ? `找到 ${results.length} 篇相关文档` : `${category || '全部文档'} · ${results.length} 篇`}</p>
            {results.length ? <ul className="help-result-list">{results.map(item => <li key={item.id}><button type="button" onClick={() => showArticle(item.id)}><div><span>{item.category}</span><h3>{item.title}</h3><p>{item.summary}</p></div><ChevronRight size={17}/></button></li>)}</ul> : <div className="help-empty"><h3>还没找到对应文档</h3><p>试试“保存”“引用”或“生成失败”，也可以查看全部文档。</p><button type="button" onClick={() => { setQuery(''); setCategory(''); }}>查看全部文档</button></div>}
          </div>
        </div>
      </>}
      <footer className="help-footer"><span>阅读帮助不会开始生成或扣除积分</span>{siteUrl ? <a href={siteUrl} target="_blank" rel="noopener noreferrer">Apifox 文档站<ExternalLink size={13}/></a> : <span className="help-local-status">站内帮助可用 · Apifox 文档站待发布</span>}</footer>
    </DialogContent>
  </Dialog>;
}

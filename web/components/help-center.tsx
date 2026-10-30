import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { ArrowLeft, ArrowRight, BookOpen, Check, ChevronDown, ChevronRight, CircleHelp, Clapperboard, Copy, ExternalLink, FileText, FolderOpen, Home, List, Menu, Search, X } from 'lucide-react';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from './ui/dialog';
import { MarkdownContent } from './markdown-content';
import { helpArticles, helpCategories } from '../lib/orafo/help-content';
import { helpSearchExcerpt, resolveHelpUrl, searchHelp, suggestedHelpId } from '../lib/orafo/help-navigation';
import { helpActionHref, helpActions, type HelpActionId, type HelpNavigationResult } from '../lib/orafo/help-actions';
import { extractMarkdownHeadings } from '../lib/orafo/markdown';
import { helpTopics, type HelpOpenRequest } from '../lib/orafo/help-context';
import HelpSupport, { type SupportMode } from './help-support';
import apifox from '../../docs/help/apifox.json';
import './account-card-theme.css';
import './help-center.css';

const orderedArticles = helpCategories.flatMap(category => helpArticles.filter(article => article.category === category));
const starts = [
  { title: '第一次使用', description: '认识创作空间，从一句想法开始。', icon: BookOpen, tone: 'violet', links: ['getting-started', 'canvas'] },
  { title: '把想法做成作品', description: '写剧本、用技能，为画面设置参考。', icon: Clapperboard, tone: 'blue', links: ['scripts-and-skills', 'assets-and-references'] },
  { title: '管理与继续创作', description: '保存工程、回看记录，接着上次的工作。', icon: FolderOpen, tone: 'green', links: ['projects-and-reopen', 'history-and-sharing'] },
];
const questions = [
  ['recovery', '生成失败或一直等待，怎么办？'],
  ['projects-and-reopen', '怎样保存和重新打开工程？'],
  ['assets-and-references', '怎样把素材用作参考？'],
  ['account-and-billing', '账号、工作室和积分怎么看？'],
];

export default function HelpCenter({ open, onOpenChange, context = 'home', request, fallbackFocusSelector, onNavigate }: { open: boolean; onOpenChange: (open: boolean) => void; context?: string; request?: HelpOpenRequest; fallbackFocusSelector?: string; onNavigate?: (id: HelpActionId) => HelpNavigationResult | Promise<HelpNavigationResult> }) {
  const [selected, setSelected] = useState<string | null>(null);
  const [support, setSupport] = useState<{ id: string; mode: SupportMode } | null>(null);
  const [query, setQuery] = useState('');
  const [searchOpen, setSearchOpen] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);
  const [outlineOpen, setOutlineOpen] = useState(false);
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
  const [activeResult, setActiveResult] = useState(0);
  const [activeHeading, setActiveHeading] = useState('');
  const [copyNotice, setCopyNotice] = useState({ id: '', message: '' });
  const [navigationNotice, setNavigationNotice] = useState<{ text: string; failed: boolean; project?: boolean } | null>(null);
  const reader = useRef<HTMLElement>(null);
  const title = useRef<HTMLHeadingElement>(null);
  const searchInput = useRef<HTMLInputElement>(null);
  const searchTrigger = useRef<HTMLButtonElement>(null);
  const menuTrigger = useRef<HTMLButtonElement>(null);
  const returnFocus = useRef<HTMLElement | null>(null);
  const searchChoice = useRef(false);
  const menuChoice = useRef(false);
  const positions = useRef<Record<string, number>>({});
  const copyAttempt = useRef(0);
  const navigationAttempt = useRef(0);
  const navigationPending = useRef(false);
  const navigationSucceeded = useRef(false);
  const navigationAlert = useRef<HTMLDivElement>(null);
  const openActionRef = useRef<(id: HelpActionId) => void>(() => {});
  const resumeEntry = useRef<{ article: string | null; id: HelpActionId; index: number } | null>(null);
  const handledRequest = useRef<number | undefined>(undefined);
  const directEntry = useRef<{ article: string; heading: string } | null>(null);
  const currentPage = useRef({ open, selected });
  currentPage.current = { open, selected };
  const article = helpArticles.find(item => item.id === selected);
  const pageKey = article?.id ?? 'home';
  const articleText = article?.body.replace(/^#\s+[^\n]+\r?\n/, '') ?? '';
  const prefix = `help-${article?.id ?? 'home'}`;
  const headings = useMemo(() => extractMarkdownHeadings(articleText, prefix).filter(heading => heading.depth <= 3), [articleText, prefix]);
  const results = useMemo(() => searchHelp(orderedArticles, query), [query]);
  const suggestion = helpArticles.find(item => item.id === suggestedHelpId(context));
  const siteUrl = resolveHelpUrl(apifox.siteUrl);
  const articleUrl = article ? resolveHelpUrl((apifox.articles as Record<string, string>)[article.id]) : null;
  const articleIndex = orderedArticles.findIndex(item => item.id === selected);
  const previous = orderedArticles[articleIndex - 1];
  const next = orderedArticles[articleIndex + 1];

  const openDocument = (id: string | null) => {
    directEntry.current = null;
    resumeEntry.current = null;
    navigationAttempt.current++; navigationPending.current = false; setNavigationNotice(null);
    copyAttempt.current++;
    setCopyNotice({ id: '', message: '' });
    if (reader.current) positions.current[pageKey] = reader.current.scrollTop;
    positions.current[id ?? 'home'] = 0;
    const destination = helpArticles.find(item => item.id === id);
    if (destination) setCollapsed(old => { const value = new Set(old); value.delete(destination.category); return value; });
    setSelected(id);
    setOutlineOpen(false);
    setMenuOpen(false);
    if (id === selected) { reader.current?.scrollTo(0, 0); title.current?.focus({ preventScroll: true }); }
  };
  const restoreReading = () => {
    // The portal can mount after the open effect. Keep the request until its
    // real reader exists, and let mount autofocus repeat the same destination.
    if (!reader.current || !title.current) return;
    const direct = directEntry.current;
    if (direct) {
      if (selected !== direct.article) return;
      const heading = headings.find(item => item.text === direct.heading);
      const target = heading ? reader.current?.ownerDocument.getElementById(heading.id) : null;
      if (target && reader.current?.contains(target)) {
        target.scrollIntoView({ block: 'start' }); target.focus({ preventScroll: true }); setActiveHeading(heading!.id);
      } else { reader.current?.scrollTo(0, 0); title.current?.focus({ preventScroll: true }); }
      if (reader.current) positions.current[pageKey] = reader.current.scrollTop;
      return;
    }
    if (reader.current) reader.current.scrollTop = positions.current[pageKey] ?? 0;
    const resume = resumeEntry.current;
    const entry = resume?.article === selected ? reader.current?.querySelectorAll<HTMLElement>(`[data-help-action="${resume.id}"]`)[resume.index] : null;
    (entry ?? title.current)?.focus({ preventScroll: true });
  };
  const changeOpen = (value: boolean) => {
    if (!value) { setSupport(null); navigationAttempt.current++; navigationPending.current = false; setNavigationNotice(null); copyAttempt.current++; setCopyNotice({ id: '', message: '' }); setSearchOpen(false); setMenuOpen(false); }
    onOpenChange(value);
  };
  const openAction = async (id: HelpActionId) => {
    if (!open || navigationPending.current) return;
    const attempt = ++navigationAttempt.current;
    const entries = Array.from(reader.current?.querySelectorAll<HTMLElement>(`[data-help-action="${id}"]`) ?? []);
    const entryIndex = Math.max(0, entries.indexOf(document.activeElement as HTMLElement));
    navigationPending.current = true;
    setNavigationNotice({ text: `正在打开${helpActions[id].label.replace(/^(打开|查看)/, '')}…`, failed: false });
    try {
      const result = onNavigate ? await onNavigate(id) : { ok: false, message: '当前阅读页面不能直接打开功能，请回到 ORAFO 站内帮助使用此入口。' };
      if (attempt !== navigationAttempt.current || !currentPage.current.open) return;
      navigationPending.current = false;
      if (result.ok) { resumeEntry.current = { article: selected, id, index: entryIndex }; navigationSucceeded.current = true; changeOpen(false); }
      else setNavigationNotice({ text: result.message || '暂时无法打开，请保留当前草稿并稍后重试。', failed: true, project: helpActions[id].project });
    } catch {
      if (attempt === navigationAttempt.current && currentPage.current.open) {
        navigationPending.current = false;
        setNavigationNotice({ text: '暂时无法打开，当前创作和帮助阅读位置已保留。', failed: true });
      }
    }
  };
  openActionRef.current = id => { void openAction(id); };
  const actionLinks = useMemo(() => Object.fromEntries((Object.keys(helpActions) as HelpActionId[]).map(id => [helpActionHref(id), { id, onClick: () => openActionRef.current(id) }])), []);
  const followHeading = (id: string) => {
    const target = reader.current?.ownerDocument.getElementById(id);
    if (!target || !reader.current?.contains(target)) return;
    directEntry.current = null;
    target.scrollIntoView({ block: 'start' });
    target.focus({ preventScroll: true });
    setActiveHeading(id);
  };
  const scrollReader = () => {
    const element = reader.current;
    if (!element) return;
    positions.current[pageKey] = element.scrollTop;
    const edge = element.getBoundingClientRect().top + 100;
    const active = headings.filter(heading => {
      const target = element.ownerDocument.getElementById(heading.id);
      return target && element.contains(target) && target.getBoundingClientRect().top <= edge;
    }).at(-1);
    setActiveHeading(active?.id ?? headings[0]?.id ?? '');
  };
  const copyArticle = async () => {
    if (!article) return;
    const { id, title, summary } = article;
    const attempt = ++copyAttempt.current;
    const rendered = reader.current?.querySelector('.markdown-content')?.textContent
      ?.replace(/\u00a0/g, ' ')
      .replace(/[ \t]+\n/g, '\n')
      .replace(/\n{3,}/g, '\n\n')
      .trim();
    const fallback = article.body
      .replace(/^#{1,6}\s+/gm, '')
      .replace(/\*\*([^*]+)\*\*/g, '$1')
      .replace(/\*([^*]+)\*/g, '$1')
      .replace(/\[([^\]]+)\]\([^)]+\)/g, '$1')
      .replace(/`([^`]+)`/g, '$1')
      .trim();
    const text = [title, summary, rendered || fallback].filter(Boolean).join('\n\n');
    try {
      await navigator.clipboard.writeText(text);
      if (attempt === copyAttempt.current && currentPage.current.open && currentPage.current.selected === id) setCopyNotice({ id, message: '已复制' });
    } catch {
      if (attempt === copyAttempt.current && currentPage.current.open && currentPage.current.selected === id) setCopyNotice({ id, message: '复制失败，请选中文本复制' });
    }
  };

  useLayoutEffect(() => {
    if (!open || !request || handledRequest.current === request.id) return;
    handledRequest.current = request.id;
    const topic = helpTopics[request.topic];
    if (!topic || !helpArticles.some(item => item.id === topic.article)) return;
    openDocument(topic.article);
    directEntry.current = { article: topic.article, heading: topic.heading };
    setSearchOpen(false); setOutlineOpen(false); setMenuOpen(false);
  }, [open, request?.id]);
  
  useEffect(() => {
    if (!open) return;
    const close = () => onOpenChange(false);
    window.addEventListener('hashchange', close);
    return () => window.removeEventListener('hashchange', close);
  }, [open, onOpenChange]); /* e16-hashclose */
  useEffect(() => { if (open) restoreReading(); }, [open, selected, request?.id]);
  useEffect(() => {
    if (open) return;
    setSupport(null);
    directEntry.current = null;
    navigationAttempt.current++;
    navigationPending.current = false;
    setNavigationNotice(null);
    copyAttempt.current++;
    setCopyNotice({ id: '', message: '' });
  }, [open]);
  useEffect(() => () => { copyAttempt.current++; navigationAttempt.current++; }, []);
  useEffect(() => { if (navigationNotice?.failed) navigationAlert.current?.focus(); }, [navigationNotice]);
  useEffect(() => { if (!directEntry.current) scrollReader(); }, [headings]);
  useEffect(() => { setActiveResult(0); }, [query, searchOpen]);
  useEffect(() => {
    if (!searchOpen) return;
    document.getElementById(`help-search-option-${results[activeResult]?.id}`)?.scrollIntoView({ block: 'nearest' });
  }, [activeResult, searchOpen, results]);
  useEffect(() => {
    if (!open || support) return;
    const shortcut = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') { event.preventDefault(); setMenuOpen(false); setSearchOpen(true); }
    };
    document.addEventListener('keydown', shortcut);
    return () => document.removeEventListener('keydown', shortcut);
  }, [open, support?.id]);

  const tree = (instance: string) => <>
    <button type="button" className="help-tree-home" aria-label="帮助首页" aria-current={!article ? 'page' : undefined} onClick={() => { menuChoice.current = true; openDocument(null); }}><Home size={16}/>帮助中心</button>
    {helpCategories.map((category, index) => <section className="help-tree-section" key={category}>
      <button type="button" className="help-tree-group" aria-expanded={!collapsed.has(category)} aria-controls={`help-${instance}-group-${index}`} onClick={() => setCollapsed(old => { const value = new Set(old); if (value.has(category)) value.delete(category); else value.add(category); return value; })}>{category}<ChevronDown size={14}/></button>
      <div id={`help-${instance}-group-${index}`} hidden={collapsed.has(category)}>{helpArticles.filter(item => item.category === category).map(item => <button type="button" className="help-tree-article" key={item.id} aria-current={selected === item.id ? 'page' : undefined} onClick={() => { menuChoice.current = true; openDocument(item.id); }}>{item.title}</button>)}</div>
    </section>)}
  </>;

  return <Dialog open={open} onOpenChange={changeOpen}>
    <DialogContent className="help-center help-docs account-card-surface" overlayClassName="help-docs-backdrop" showCloseButton={false} style={{ inset: 0, top: 0, left: 0, translate: 'none', transform: 'none', width: '100vw', height: '100dvh' }}
      onOpenAutoFocus={event => { event.preventDefault(); returnFocus.current = document.activeElement instanceof HTMLElement ? document.activeElement : null; restoreReading(); }}
      onCloseAutoFocus={event => { event.preventDefault(); if (navigationSucceeded.current) { navigationSucceeded.current = false; return; } const target = returnFocus.current?.isConnected ? returnFocus.current : fallbackFocusSelector ? document.querySelector<HTMLElement>(fallbackFocusSelector) : null; target?.focus(); }}>
      <DialogTitle className="sr-only">帮助中心</DialogTitle>
      <DialogDescription className="sr-only">阅读操作说明、搜索问题，随时返回当前创作。</DialogDescription>
      <header className="help-docs-header">
        <button type="button" ref={menuTrigger} className="help-icon-button help-menu-trigger" aria-label="打开文档目录" onClick={() => { menuChoice.current = false; setMenuOpen(true); }}><Menu size={21}/></button>
        <button type="button" className="help-brand" aria-label="返回帮助首页" onClick={() => openDocument(null)}><BookOpen size={25}/><strong>ORAFO</strong><span className="help-brand-divider"/><span>帮助文档</span></button>
        <button type="button" ref={searchTrigger} className="help-search-trigger" aria-label="搜索帮助" onClick={() => setSearchOpen(true)}><Search size={17}/><span>搜索文档、功能或问题</span><kbd>Ctrl K</kbd></button>
        <button type="button" className="help-return" aria-label="关闭帮助" onClick={() => changeOpen(false)}><ArrowLeft size={16}/><span>返回创作</span></button>
      </header>
      {navigationNotice && <div ref={navigationAlert} tabIndex={-1} className={`help-action-notice${navigationNotice.failed ? ' is-error' : ''}`} role={navigationNotice.failed ? 'alert' : 'status'}><span>{navigationNotice.text}</span>{navigationNotice.failed && navigationNotice.project && <button type="button" onClick={() => { void openAction('nav.projects'); }}>选择已有工程</button>}</div>}
      <div className="help-docs-tabs" role="tablist" aria-label="帮助分区" onKeyDown={event => { if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return; event.preventDefault(); const order = ['docs', 'recovery', 'feedback', 'contact'] as const; const current = support?.mode === 'feedback' ? 'feedback' : support?.mode === 'contact' ? 'contact' : selected === 'recovery' ? 'recovery' : 'docs'; const idx = order.indexOf(current); const next = event.key === 'Home' ? order[0] : event.key === 'End' ? order[3] : event.key === 'ArrowRight' ? order[Math.min(idx + 1, 3)] : order[Math.max(idx - 1, 0)]; if (next === 'docs') { setSupport(null); openDocument(null); } else if (next === 'recovery') { setSupport(null); openDocument('recovery'); } else if (next === 'feedback') setSupport({ id: crypto.randomUUID(), mode: 'feedback' }); else setSupport({ id: crypto.randomUUID(), mode: 'contact' }); requestAnimationFrame(() => document.getElementById('help-tab-' + next)?.focus()); }}><button id="help-tab-docs" type="button" role="tab" tabIndex={!support && selected !== 'recovery' ? 0 : -1} aria-controls="help-docs-panel" className={!support && selected !== 'recovery' ? 'is-active' : undefined} aria-selected={!support && selected !== 'recovery'} onClick={() => { setSupport(null); openDocument(null); }}>帮助文档</button><button id="help-tab-recovery" type="button" role="tab" tabIndex={!support && selected === 'recovery' ? 0 : -1} aria-controls="help-docs-panel" className={!support && selected === 'recovery' ? 'is-active' : undefined} aria-selected={!support && selected === 'recovery'} onClick={() => { setSupport(null); openDocument('recovery'); }}>常见问题</button><button id="help-tab-feedback" type="button" role="tab" tabIndex={support?.mode === 'feedback' ? 0 : -1} aria-controls="help-docs-panel" className={support?.mode === 'feedback' ? 'is-active' : undefined} aria-selected={support?.mode === 'feedback'} onClick={() => setSupport({ id: crypto.randomUUID(), mode: 'feedback' })}>问题反馈</button><button id="help-tab-contact" type="button" role="tab" tabIndex={support?.mode === 'contact' ? 0 : -1} aria-controls="help-docs-panel" className={support?.mode === 'contact' ? 'is-active' : undefined} aria-selected={support?.mode === 'contact'} onClick={() => setSupport({ id: crypto.randomUUID(), mode: 'contact' })}>联系我们</button>{siteUrl && <a href={siteUrl} target="_blank" rel="noopener noreferrer">在线文档<ExternalLink size={12}/></a>}</div>
      <div className="help-docs-layout" id="help-docs-panel" role="tabpanel" aria-labelledby={!support && selected === 'recovery' ? 'help-tab-recovery' : support?.mode === 'feedback' ? 'help-tab-feedback' : support?.mode === 'contact' ? 'help-tab-contact' : 'help-tab-docs'}>
        <aside className="help-sidebar account-surface-card"><nav aria-label="帮助文档目录">{tree('desktop')}</nav><div className="help-sidebar-note"><BookOpen size={14}/><span>一步一步，把想法做出来。</span></div></aside>
        <main ref={reader} className="help-reader" aria-label="帮助正文" tabIndex={-1} onScroll={scrollReader}>
          {article ? <div className="help-article-layout">
            <article className="help-article font-document account-surface-card">
              <div className="help-article-tools"><div className="help-breadcrumb"><button type="button" onClick={() => openDocument(null)}>帮助文档</button><ChevronRight size={12}/><span>{article.category}</span></div><button type="button" className="help-copy" aria-label="复制页面正文" onClick={() => void copyArticle()}>{copyNotice.id === article.id && copyNotice.message === '已复制' ? <Check size={14}/> : <Copy size={14}/>}<span>{copyNotice.id === article.id && copyNotice.message === '已复制' ? '已复制' : '复制页面'}</span></button></div>
              <h1 ref={title} tabIndex={-1}>{article.title}</h1>
              <p className="help-article-summary">{article.summary}</p>
              <span className="help-copy-status" role="status">{copyNotice.id === article.id && copyNotice.message !== '已复制' ? copyNotice.message : ''}</span>
              {articleUrl && <a href={articleUrl} target="_blank" rel="noopener noreferrer" className="help-online-link">在 Apifox 阅读<ExternalLink size={13}/></a>}
              <MarkdownContent text={articleText} idPrefix={prefix} headings={headings} actionLinks={actionLinks}/>
              <nav className="help-related" aria-label="相关阅读"><h2>相关阅读</h2>{article.related.map(id => { const related = helpArticles.find(item => item.id === id); return related && <button type="button" key={id} onClick={() => openDocument(id)}><FileText size={15}/>{related.title}<ChevronRight size={14}/></button>; })}</nav>
              <nav className="help-pagination" aria-label="前后文档">{previous ? <button type="button" aria-label={`上一页：${previous.title}`} onClick={() => openDocument(previous.id)}><span><ArrowLeft size={13}/>上一页</span><strong>{previous.title}</strong></button> : <span/>}{next && <button type="button" aria-label={`下一页：${next.title}`} onClick={() => openDocument(next.id)}><span>下一页<ArrowRight size={13}/></span><strong>{next.title}</strong></button>}</nav>
              <footer className="help-page-footer">功能入口只打开页面或面板，不会自动生成或提交</footer>
            </article>
            {!!headings.length && <aside className={`help-outline${outlineOpen ? ' is-open' : ''}`}><button type="button" className="help-outline-toggle" aria-expanded={outlineOpen} onClick={() => setOutlineOpen(value => !value)}><List size={16}/>本文目录<ChevronDown size={14}/></button><nav aria-label="本文目录"><p>本文目录</p>{headings.map(heading => <button type="button" key={heading.id} className={heading.depth === 3 ? 'is-subheading' : ''} data-heading-id={heading.id} aria-current={activeHeading === heading.id ? 'location' : undefined} onClick={() => followHeading(heading.id)}>{heading.text}</button>)}</nav></aside>}
          </div> : <div className="help-home">
            <div className="help-home-heading account-surface-hero"><p className="help-home-breadcrumb">使用指南</p><h1 ref={title} tabIndex={-1}>帮助中心</h1><p className="help-home-intro">从第一句想法到整理工程，在这里找到每一步的操作方法。</p>
            {suggestion && suggestion.id !== 'getting-started' && <button type="button" className="help-context-link" onClick={() => openDocument(suggestion.id)}>与你当前页面相关：{suggestion.title}<ArrowRight size={14}/></button>}
            </div>
            <section className="help-start-section"><h2>快速开始</h2><div className="help-start-grid">{starts.map(start => <section key={start.title} className={`help-start-card tone-${start.tone}`}><span className="help-start-icon"><start.icon size={25} strokeWidth={1.7}/></span><h3>{start.title}</h3><p>{start.description}</p><div>{start.links.map(id => { const item = helpArticles.find(item => item.id === id); return item && <button type="button" key={id} onClick={() => openDocument(id)}>{item.title}<ChevronRight size={14}/></button>; })}</div></section>)}</div></section>
            <section className="help-questions"><h2>常见问题</h2><div>{questions.map(([id, question]) => <button type="button" key={question} onClick={() => openDocument(id)}><CircleHelp size={17}/><span>{question}</span><ChevronRight size={15}/></button>)}</div></section>
            <div className="help-home-search-note"><Search size={17}/><span>想找具体的操作？</span><button type="button" onClick={() => setSearchOpen(true)}>搜索帮助文档</button></div>
            <footer className="help-page-footer">阅读帮助不会修改工程或开始生成</footer>
          </div>}
        </main>
      </div>
      <Dialog open={searchOpen && open} onOpenChange={setSearchOpen}>
        <DialogContent className="help-search-dialog account-card-surface" overlayClassName="help-search-overlay" showCloseButton={false} style={{ translate: 'none', transform: 'translateX(-50%)' }} onOpenAutoFocus={event => { event.preventDefault(); searchInput.current?.focus(); }} onCloseAutoFocus={event => { event.preventDefault(); const target = searchChoice.current ? title.current : searchTrigger.current; if (target?.isConnected) target.focus({ preventScroll: true }); searchChoice.current = false; }}>
          <DialogTitle className="sr-only">搜索帮助</DialogTitle><DialogDescription className="sr-only">搜索标题、关键词和完整帮助正文。</DialogDescription>
          <div className="help-search-field"><Search size={21}/><input ref={searchInput} role="combobox" aria-label="搜索帮助" aria-controls="help-search-results" aria-expanded="true" aria-activedescendant={results[activeResult] ? `help-search-option-${results[activeResult].id}` : undefined} placeholder="搜索文档、功能或问题" value={query} maxLength={200} onChange={event => setQuery(event.target.value)} onKeyDown={event => {
            if (event.nativeEvent.isComposing || event.nativeEvent.keyCode === 229) return;
            if ((event.key === 'ArrowDown' || event.key === 'ArrowUp') && results.length) { event.preventDefault(); setActiveResult(value => (value + (event.key === 'ArrowDown' ? 1 : -1) + results.length) % results.length); }
            else if (event.key === 'Enter' && results[activeResult]) { event.preventDefault(); searchChoice.current = true; openDocument(results[activeResult].id); setSearchOpen(false); }
          }}/>{query && <button type="button" className="help-icon-button" aria-label="清除帮助搜索" onClick={() => { setQuery(''); searchInput.current?.focus(); }}><X size={15}/></button>}<button type="button" className="help-icon-button" aria-label="关闭搜索" onClick={() => setSearchOpen(false)}><X size={19}/></button></div>
          <div className="help-search-results" id="help-search-results" role="listbox" aria-label="搜索结果"><p role="status">{query.trim() ? `${results.length} 篇相关文档` : '浏览帮助文档'}</p>{results.map((item, index) => <button type="button" role="option" id={`help-search-option-${item.id}`} aria-selected={activeResult === index} tabIndex={-1} key={item.id} onClick={() => { searchChoice.current = true; openDocument(item.id); setSearchOpen(false); }}><FileText size={19}/><span><small>{item.category}</small><strong>{item.title}</strong><span>{helpSearchExcerpt(item, query)}</span></span><ArrowRight size={16}/></button>)}{!results.length && <div className="help-search-empty"><CircleHelp size={28}/><h2>没有找到相关文档</h2><p>换个关键词试试，例如“保存”“引用”或“积分”。</p><button type="button" onClick={() => { setQuery(''); searchInput.current?.focus(); }}>查看全部文档</button></div>}</div>
          <footer className="help-search-footer"><span><kbd>↑</kbd><kbd>↓</kbd>选择</span><span><kbd>Enter</kbd>打开</span><button type="button" onClick={() => setSearchOpen(false)}><kbd>Esc</kbd>关闭</button></footer>
        </DialogContent>
      </Dialog>
      <Dialog open={menuOpen && open} onOpenChange={setMenuOpen}>
        <DialogContent className="help-nav-sheet account-card-surface" overlayClassName="help-search-overlay" showCloseButton={false} style={{ inset: '0 auto 0 0', top: 0, left: 0, translate: 'none', transform: 'none' }} onCloseAutoFocus={event => { event.preventDefault(); const target = menuChoice.current ? title.current : menuTrigger.current; if (target?.isConnected) target.focus({ preventScroll: true }); menuChoice.current = false; }}><header><DialogTitle>文档目录</DialogTitle><button type="button" className="help-icon-button" aria-label="关闭文档目录" onClick={() => setMenuOpen(false)}><X size={20}/></button></header><DialogDescription className="sr-only">选择要阅读的帮助文章。</DialogDescription><nav aria-label="帮助文档目录">{tree('mobile')}</nav></DialogContent>
      </Dialog>
      {open && support && <HelpSupport key={support.id} mode={support.mode} onClose={() => setSupport(previous => previous?.id === support.id ? null : previous)}/>}
    </DialogContent>
  </Dialog>;
}

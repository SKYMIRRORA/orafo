"use client";

import { useEffect, useRef, useState, type ReactNode } from 'react';
import { ArrowLeft, ArrowUpRight, BookOpen, Check, ChevronDown, ChevronRight, CircleHelp, CreditCard, FileText, Layers, LifeBuoy, Mail, MessageSquare, Search, Send, Sparkles, X } from 'lucide-react';
import { helpArticles, helpCategories, searchHelp, type HelpCategory, type HelpArticle } from '@/lib/orafo/support-content';
import { getSupportContact, listMyFeedback, recoverFeedback, submitFeedback, type SupportFeedback, type SupportFeedbackInput } from '@/lib/orafo/support-feedback';
import { OrafoApiError } from '@/lib/orafo/http';
import './support-center.css';

export type SupportPage = 'help' | 'feedback' | 'contact';
type Draft = { category: SupportFeedbackInput['category']; title: string; description: string; steps: string; expected: string; related: string; projectId: string; contact: string };
const blankDraft: Draft = { category: 'bug', title: '', description: '', steps: '', expected: '', related: '', projectId: '', contact: '' };
const categoryLabels = { bug: '使用问题', idea: '功能建议', billing: '订单与积分', other: '其他问题', business: '合作咨询' };
function readStored<T>(key: string): T | null { try { return JSON.parse(sessionStorage.getItem(key) || 'null') as T | null; } catch { return null; } }
function readDraft(key: string): Draft {
  const stored = readStored<Partial<Draft>>(key);
  if (!stored || typeof stored !== 'object') return { ...blankDraft };
  return Object.fromEntries(Object.entries(blankDraft).map(([field, value]) => [field, typeof stored[field as keyof Draft] === 'string' ? stored[field as keyof Draft] : value])) as Draft;
}
function when(value: string) { return new Date(value).toLocaleString('zh-CN', { month: 'long', day: 'numeric', hour: '2-digit', minute: '2-digit' }); }
function CategoryIcon({ id, size = 23 }: { id: string; size?: number }) { const Icon = id === 'start' ? Sparkles : id === 'canvas' ? Layers : id === 'generation' ? FileText : CreditCard; return <Icon size={size} strokeWidth={1.5} />; }

export default function SupportCenter({ page, namespace, projects = [], assistantTrigger }: { page: SupportPage; namespace: string; projects?: { id: string; title: string }[]; assistantTrigger?: ReactNode }) {
  const [query, setQuery] = useState('');
  const [category, setCategory] = useState<HelpCategory | 'all'>('all');
  const [route, setRoute] = useState(() => typeof location === 'undefined' ? '' : location.hash);
  useEffect(() => { const update = () => setRoute(location.hash); window.addEventListener('hashchange', update); window.addEventListener('popstate', update); return () => { window.removeEventListener('hashchange', update); window.removeEventListener('popstate', update); }; }, []);
  const articleId = route.startsWith('#help/') ? route.slice(6).split('?')[0] : '';
  const article = helpArticles.find(item => item.id === articleId);
  const results = searchHelp(query, category);
  const searchRef = useRef<HTMLInputElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => { heading.current?.focus({ preventScroll: true }); }, [page, articleId]);
  return <div className="support-center">
    <nav className="support-navigation" aria-label="帮助与支持"><a href="#help" aria-current={page === 'help' ? 'page' : undefined}><BookOpen size={16} />帮助中心</a><a href="#feedback" aria-current={page === 'feedback' ? 'page' : undefined}><MessageSquare size={16} />问题反馈</a><a href="#contact" aria-current={page === 'contact' ? 'page' : undefined}><LifeBuoy size={16} />联系我们</a>{assistantTrigger && <span className="support-assistant xiaopai-inline-launcher">{assistantTrigger}</span>}</nav>
    {page === 'help' && !articleId && <>
      <header className="support-hero"><div className="support-hero-copy"><h1 ref={heading} tabIndex={-1}>帮助中心</h1><p>工程、素材、生成与积分。<br className="support-mobile-break" />找到创作的下一步。</p></div><div className="support-search"><Search size={20} /><input ref={searchRef} aria-label="搜索帮助" placeholder="搜索问题，例如：生成等待、积分、参考素材" value={query} onChange={event => setQuery(event.target.value)} />{query && <button type="button" aria-label="清除帮助搜索" onClick={() => { setQuery(''); searchRef.current?.focus(); }}><X size={17} /></button>}</div><div className="support-search-suggestions"><span>常被问到</span>{['生成等待', '积分', '参考素材'].map(term => <button type="button" key={term} onClick={() => { setQuery(term); setCategory('all'); searchRef.current?.focus(); }}>{term}</button>)}</div></header>
      <div className="support-categories" aria-label="帮助分类">{helpCategories.map(item => <button type="button" key={item.id} aria-pressed={category === item.id} onClick={() => setCategory(category === item.id ? 'all' : item.id)}><CategoryIcon id={item.id} /><h2>{item.title}</h2><p>{item.description}</p><ChevronRight size={17} /></button>)}</div>
      <section className="support-help-list" aria-labelledby="support-results-heading"><div className="support-section-heading"><h2 id="support-results-heading">{query.trim() ? '搜索结果' : category === 'all' ? '从这些问题开始' : helpCategories.find(item => item.id === category)?.title}</h2><span role="status" aria-live="polite">{results.length} 篇帮助{(query || category !== 'all') && <button type="button" onClick={() => { setQuery(''); setCategory('all'); }}>查看全部</button>}</span></div>
        {results.length > 0 ? <div className="support-article-list">{results.map(item => <a key={item.id} href={`#help/${item.id}`}><div><h3>{item.title}</h3><p>{item.summary}</p></div><ChevronRight size={18} /></a>)}</div> : <div className="support-no-results"><Search size={28} /><h3>还没找到对应的解答</h3><p>试试更短的关键词，或直接告诉我们遇到的问题。</p><a className="support-primary" href="#feedback">填写问题反馈</a></div>}
      </section><SupportFooter />
    </>}
    {page === 'help' && articleId && (article ? <HelpArticleDetail article={article} headingRef={heading} /> : <section className="support-no-results"><h1 ref={heading} tabIndex={-1}>这篇帮助暂时找不到</h1><p>回到帮助中心，按关键词重新查找。</p><a className="support-primary" href="#help">返回帮助中心</a></section>)}
    {page === 'feedback' && <FeedbackForm namespace={namespace} projects={projects} headingRef={heading} route={route} />}
    {page === 'contact' && <ContactPage headingRef={heading} />}
  </div>;
}

function HelpArticleDetail({ article, headingRef }: { article: HelpArticle; headingRef: React.RefObject<HTMLHeadingElement | null> }) {
  function navigateSection(index: number) {
    const target = document.getElementById('support-section-' + article.id + '-' + index);
    if (!target) return;
    target.querySelector('h2')?.focus({ preventScroll: true });
    target.scrollIntoView({ behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start' });
  }
  const contents = article.sections.map((section, index) => <button type="button" key={section.title} onClick={() => navigateSection(index)}>{section.title}</button>);
  return <div className="support-article-layout">
    <aside className="support-article-sidebar"><a href="#help"><ArrowLeft size={15} />全部帮助</a>{helpCategories.map(group => <div key={group.id}><h2>{group.title}</h2>{helpArticles.filter(item => item.category === group.id).map(item => <a key={item.id} href={'#help/' + item.id} aria-current={item.id === article.id ? 'page' : undefined}>{item.title}</a>)}</div>)}</aside>
    <article className="support-article"><div className="support-breadcrumb"><a href="#help">帮助中心</a><ChevronRight size={13} /><span>{helpCategories.find(item => item.id === article.category)?.title}</span></div><h1 ref={headingRef} tabIndex={-1}>{article.title}</h1><p className="support-article-lead">{article.summary}</p>
      <details className="support-mobile-contents"><summary>本篇内容<ChevronDown size={16} /></summary><nav aria-label="文章章节">{contents}</nav></details>
      {article.sections.map((section, index) => <section key={section.title} id={'support-section-' + article.id + '-' + index}><h2 tabIndex={-1}>{section.title}</h2>{section.paragraphs?.map(text => <p key={text}>{text}</p>)}{section.steps && <ol>{section.steps.map(step => <li key={step}>{step}</li>)}</ol>}</section>)}
      {article.action && <a className="support-secondary" href={article.action.href}>{article.action.label}<ArrowUpRight size={15} /></a>}<div className="support-article-end"><CircleHelp size={20} /><div><h2>还有疑问？</h2><p>描述你遇到的情况，留下可追溯的反馈。</p></div><a href="#feedback">反馈问题<ArrowUpRight size={15} /></a></div>
    </article><aside className="support-contents" aria-label="本篇内容"><span>本篇内容</span>{contents}</aside>
  </div>;
}

function SupportFooter() { return <footer className="support-footer"><div><h2>没有找到答案？</h2><p>一个具体的问题，是解决它的开始。</p></div><a className="support-secondary" href="#feedback">填写问题反馈<ArrowUpRight size={16} /></a><a href="#contact">联系我们</a></footer>; }

function FeedbackForm({ namespace, projects, headingRef, route }: { namespace: string; projects: { id: string; title: string }[]; headingRef: React.RefObject<HTMLHeadingElement | null>; route: string }) {
  const draftKey = `orafo.support.draft:${namespace}`;
  const pendingKey = `orafo.support.pending:${namespace}`;
  const [draft, setDraft] = useState<Draft>(() => readDraft(draftKey));
  const [pending, setPending] = useState<SupportFeedbackInput | null>(() => readStored<SupportFeedbackInput>(pendingKey));
  const [busy, setBusy] = useState(false);
  const locked = useRef(false);
  const [problem, setProblem] = useState('');
  const [receipt, setReceipt] = useState<SupportFeedback | null>(null);
  const [history, setHistory] = useState<SupportFeedback[]>([]);
  const [historyState, setHistoryState] = useState<'loading' | 'error' | 'ready'>('loading');
  const [truncated, setTruncated] = useState(false);
  const [storageNote, setStorageNote] = useState('');
  const formRef = useRef<HTMLFormElement>(null);
  const receiptRef = useRef<HTMLDivElement>(null);
  useEffect(() => { const selected = new URLSearchParams(route.split('?')[1] || '').get('category'); if (selected && selected in categoryLabels && !pending) setDraft(current => ({ ...current, category: selected as Draft['category'] })); }, [route]);
  useEffect(() => { try { sessionStorage.setItem(draftKey, JSON.stringify(draft)); setStorageNote(''); } catch { setStorageNote('当前浏览器无法保存草稿，离开前请先复制内容。'); } }, [draftKey, draft]);
  useEffect(() => { receiptRef.current?.focus(); }, [receipt]);
  async function loadHistory() { setHistoryState('loading'); try { const data = await listMyFeedback(); setHistory(data.items); setTruncated(data.truncated); setHistoryState('ready'); } catch { setHistoryState('error'); } }
  useEffect(() => { let active = true; setHistoryState('loading'); void listMyFeedback().then(data => { if (active) { setHistory(data.items); setTruncated(data.truncated); setHistoryState('ready'); } }, () => { if (active) setHistoryState('error'); }); return () => { active = false; }; }, [namespace]);
  function update<K extends keyof Draft>(field: K, value: Draft[K]) { setDraft(current => ({ ...current, [field]: value })); setProblem(''); }
  const body = [draft.description.trim(), draft.category === 'bug' && draft.steps.trim() && `操作步骤：\n${draft.steps.trim()}`, draft.category === 'bug' && draft.expected.trim() && `希望的结果：\n${draft.expected.trim()}`, draft.related.trim() && `相关任务或订单：${draft.related.trim()}`].filter(Boolean).join('\n\n');
  function received(item: SupportFeedback) { try { sessionStorage.setItem(draftKey, JSON.stringify(blankDraft)); sessionStorage.removeItem(pendingKey); } catch { /* The original request remains safe to query after reload. */ } setPending(null); setReceipt(item); setHistory(current => [item, ...current.filter(entry => entry.id !== item.id)]); setDraft({ ...blankDraft }); setProblem(''); }
  function rejected(error: unknown) {
    if (!(error instanceof OrafoApiError) || ![400, 401, 403, 404, 413, 422].includes(error.status)) return false;
    try { sessionStorage.removeItem(pendingKey); } catch { /* No new request is sent here. */ }
    setPending(null);
    setProblem(error.status === 404 ? '当前服务尚未开放反馈受理，内容已保留，请稍后再试。' : '这次反馈未被受理。请检查填写内容、工程权限与登录状态后再提交。');
    return true;
  }
  async function send() {
    if (locked.current || pending) return;
    if (!formRef.current?.reportValidity()) return;
    if (!draft.title.trim() || !draft.description.trim()) { setProblem('请填写标题和具体情况。'); return; }
    if (body.length > 6000) { setProblem('内容合计超过 6000 字，请精简后再提交。'); return; }
    const input: SupportFeedbackInput = { requestId: crypto.randomUUID(), category: draft.category, title: draft.title.trim(), body, contact: draft.contact.trim(), ...(draft.projectId ? { projectId: draft.projectId } : {}) };
    try { sessionStorage.setItem(pendingKey, JSON.stringify(input)); } catch { setProblem('当前浏览器无法保存提交凭据，请允许此站点的会话存储后再试。内容已保留。'); return; }
    locked.current = true; setBusy(true); setPending(input); setProblem('');
    try { received(await submitFeedback(input)); } catch (error) { if (!rejected(error)) setProblem('暂时无法确认是否受理，内容已保留。请查询这一次提交，不要重复填写。'); } finally { locked.current = false; setBusy(false); }
  }
  async function recover() {
    if (!pending || locked.current) return;
    locked.current = true; setBusy(true); setProblem('');
    try { received(await recoverFeedback(pending.requestId)); } catch { setProblem('还没有查到受理回执，或服务暂时不可用。可以稍后查询，或用同一份提交安全重试。'); } finally { locked.current = false; setBusy(false); }
  }
  async function replay() {
    if (!pending || locked.current) return;
    locked.current = true; setBusy(true); setProblem('');
    try { received(await submitFeedback(pending)); } catch { setProblem('这次提交仍未确认。请保留原编号，确认登录和权限恢复后继续查询。原提交内容已保留。'); } finally { locked.current = false; setBusy(false); }
  }
  return <><header className="support-page-heading"><h1 ref={headingRef} tabIndex={-1}>问题反馈</h1><p>遇到问题、有个建议，或想聊聊合作，都可以从这里开始。</p></header><div className="support-feedback-layout"><div>
    {receipt ? <div className="support-receipt" ref={receiptRef} tabIndex={-1} role="status"><span className="support-receipt-icon"><Check size={28} /></span><h2>反馈已受理</h2><p>内容已保存到当前工作室。受理表示已收到，后续处理结果以实际跟进为准。</p><dl><dt>受理编号</dt><dd>{receipt.id}</dd><dt>提交时间</dt><dd>{when(receipt.createdAt)}</dd><dt>反馈标题</dt><dd>{receipt.title}</dd></dl><button type="button" className="support-secondary" onClick={() => setReceipt(null)}>再写一条反馈</button></div> : <form ref={formRef} className="support-form" onSubmit={event => { event.preventDefault(); void send(); }}>
      {pending && <div className="support-pending" role="status"><h2>有一次提交需要核对</h2><p>原内容已保留，查询或重试都会使用同一个提交编号。</p><code>{pending.requestId}</code><p>{pending.title}</p><div><button type="button" className="support-secondary" disabled={busy} onClick={() => void recover()}>查询原提交</button><button type="button" className="support-text-button" disabled={busy} onClick={() => void replay()}>用原提交重试</button></div></div>}
      <fieldset disabled={busy || !!pending}><legend>填写反馈</legend><div className="support-field"><span id="support-kind-label">这次想反馈什么</span><div className="support-kind-options" role="group" aria-labelledby="support-kind-label">{Object.entries(categoryLabels).map(([value, label]) => <button key={value} type="button" aria-pressed={draft.category === value} onClick={() => update('category', value as Draft['category'])}>{label}</button>)}</div></div>
        <label className="support-field">用一句话描述<span className="support-field-meta">必填 · {draft.title.length}/120</span><input required maxLength={120} value={draft.title} onChange={event => update('title', event.target.value)} placeholder={draft.category === 'business' ? '例如：想了解团队创作合作' : '例如：图片生成后，节点里没有出现候选结果'} /></label>
        <label className="support-field">具体情况<span className="support-field-meta">必填</span><textarea required maxLength={5000} rows={6} value={draft.description} onChange={event => update('description', event.target.value)} placeholder={draft.category === 'business' ? '介绍你的团队、合作方向与希望达成的目标。' : '发生了什么？在什么页面、什么时候发生？页面显示了什么提示？'} /></label>
        {draft.category === 'bug' && <div className="support-form-pair"><label className="support-field">操作步骤<span className="support-field-meta">选填</span><textarea maxLength={1500} rows={3} value={draft.steps} onChange={event => update('steps', event.target.value)} placeholder="先打开哪个页面，再点了什么？" /></label><label className="support-field">希望的结果<span className="support-field-meta">选填</span><textarea maxLength={1000} rows={3} value={draft.expected} onChange={event => update('expected', event.target.value)} placeholder="你原本希望发生什么？" /></label></div>}
        <div className="support-form-pair"><label className="support-field">关联工程<span className="support-field-meta">选填</span><select value={draft.projectId} onChange={event => update('projectId', event.target.value)}><option value="">不关联工程</option>{projects.map(project => <option key={project.id} value={project.id}>{project.title || '未命名工程'}</option>)}</select></label><label className="support-field">任务或订单编号<span className="support-field-meta">选填</span><input maxLength={200} value={draft.related} onChange={event => update('related', event.target.value)} placeholder="填写原编号，方便定位" /></label></div>
        <label className="support-field">方便联系你的方式<span className="support-field-meta">选填</span><input maxLength={200} value={draft.contact} onChange={event => update('contact', event.target.value)} placeholder="邮箱或其他你愿意提供的联系方式" /><small>仅用于跟进这次反馈，请勿填写密码、密钥或支付凭据。</small></label>
      </fieldset>{storageNote && <p className="support-form-note" role="status">{storageNote}</p>}{problem && <p className="support-form-error" role="alert">{problem}</p>}<div className="support-form-submit"><p>提交到当前工作室<br /><span>内容合计 {body.length}/6000 字</span></p><button type="submit" className="support-primary" disabled={busy || !!pending || body.length > 6000}><Send size={16} />{busy ? '正在核对…' : '提交反馈'}</button></div>
    </form>}
    <section className="support-history"><div className="support-section-heading"><h2>我的反馈</h2><button type="button" className="support-text-button" disabled={historyState === 'loading'} onClick={() => void loadHistory()}>刷新记录</button></div>{historyState === 'loading' && <p role="status">正在读取反馈记录…</p>}{historyState === 'error' && <p className="support-form-note" role="status">反馈记录暂时无法读取。请确认服务已更新，或稍后再试。</p>}{historyState === 'ready' && history.length === 0 && <p>还没有已受理的反馈。提交后的记录会出现在这里。</p>}{history.map(item => <details key={item.id}><summary><span>{categoryLabels[item.category]}<strong>{item.title}</strong></span><span className="support-history-status">已受理<ChevronDown size={15} /></span></summary><div><p className="support-history-body">{item.body}</p><small>{when(item.createdAt)}</small><code>受理编号 {item.id}</code>{item.contact && <p>联系信息：{item.contact}</p>}</div></details>)}{truncated && <p>当前显示最近 100 条反馈。</p>}</section>
  </div><aside className="support-feedback-aside"><MessageSquare size={25} strokeWidth={1.4} /><h2>说具体一点，<br />更容易找到答案。</h2><p>告诉我们发生的位置、操作步骤和实际结果。如果涉及生成或积分，带上原任务或订单编号。</p><p>当前支持文字反馈。暂不接收附件，不会自动收集你的工程内容或浏览器日志。</p><a href="#help/task-recovery">生成还在等待？<ChevronRight size={15} /></a><a href="#help/generation-cost">对积分有疑问？<ChevronRight size={15} /></a><a href="#contact">了解联系渠道<ChevronRight size={15} /></a></aside></div></>;
}

function ContactPage({ headingRef }: { headingRef: React.RefObject<HTMLHeadingElement | null> }) {
  const [contact, setContact] = useState<{ email: string; businessEmail: string } | null>(null);
  const [failed, setFailed] = useState(false);
  useEffect(() => { let active = true; void getSupportContact().then(data => { if (active) setContact(data); }, () => { if (active) setFailed(true); }); return () => { active = false; }; }, []);
  return <><header className="support-page-heading support-contact-heading"><h1 ref={headingRef} tabIndex={-1}>联系我们</h1><p>关于创作、产品与合作，找到适合你的联系入口。</p></header><div className="support-contact-grid"><section className="support-contact-feature"><LifeBuoy size={30} strokeWidth={1.4} /><h2>创作遇到问题</h2><p>页面使用、生成任务、订单和积分。<br />描述具体情况，留下可追溯的反馈记录。</p><a className="support-primary" href="#feedback">填写问题反馈<ArrowUpRight size={16} /></a><a className="support-contact-help" href="#help">先看看帮助中心<ChevronRight size={15} /></a></section><section className="support-contact-business"><Layers size={30} strokeWidth={1.4} /><h2>一起创造更多可能</h2><p>团队使用、内容合作或产品建议。<br />介绍你的想法，让我们了解彼此。</p><a className="support-secondary" href="#feedback?category=business">发起合作咨询<ArrowUpRight size={16} /></a><a className="support-contact-help" href="#feedback?category=idea">我有一个产品建议<ChevronRight size={15} /></a></section></div><section className="support-contact-channels"><Mail size={20} /><div><h2>其他联系渠道</h2>{contact?.email || contact?.businessEmail ? <div className="support-contact-addresses">{contact.email && <a href={`mailto:${contact.email}`}>使用支持：{contact.email}</a>}{contact.businessEmail && <a href={`mailto:${contact.businessEmail}`}>合作咨询：{contact.businessEmail}</a>}</div> : <p>{!contact && !failed ? '正在读取联系渠道…' : failed ? '联系渠道暂时无法读取，你可以先使用站内反馈。' : '邮箱、微信等外部联系方式尚未公布，请先通过站内反馈联系我们。'}</p>}</div></section><footer className="support-contact-foot"><span>让想法被看见，也让问题有去处。</span><a href="#feedback">查看我的反馈<ArrowUpRight size={15} /></a></footer></>;
}

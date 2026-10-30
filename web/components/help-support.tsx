import { useEffect, useLayoutEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { useSession } from './auth-gate';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from './ui/dialog';
import { useEditorDraft } from '../lib/orafo/use-editor-draft';
import { getSessionScope, onSessionScope } from '../lib/orafo/session-scope';
import { emptySupportDraft, filterSupportFeedback, normalizeSupportInput, parseSupportDraft, sameSupportContent, supportCategories, SupportFeedbackJournal, type SupportDraft, type SupportFeedback, type SupportPending } from '../lib/orafo/support-feedback';
import { shownError } from '../lib/orafo/shown-error';
import type { Session } from '../lib/orafo/types';
import './help-support.css';

export type SupportMode = 'feedback' | 'contact';
const subscribe = (listener: () => void) => onSessionScope(() => listener());
const failure = (cause: unknown) => shownError(cause, '暂时无法核对，请保留原输入和请求编号。');
export default function HelpSupport({ mode, onClose }: { mode: SupportMode; onClose: () => void }) {
  const { session } = useSession();
  const scope = useSyncExternalStore(subscribe, getSessionScope, getSessionScope);
  // Authentication owns the top modal while a session is suspended. Retire
  // this window before showing a successor so it cannot hide reauthentication.
  // R-1029-05 I3-01：会话未核对时不再静默消失，给出可读的占位说明。
  if (scope.phase !== 'active') return <Dialog open onOpenChange={() => onClose()}><DialogContent className="help-support" style={{ translate: 'none' }} showCloseButton={false} overlayClassName="help-support-overlay"><header className="help-support-header"><div><DialogTitle>{mode === 'feedback' ? '问题反馈' : '联系我们'}</DialogTitle><DialogDescription>当前工作室</DialogDescription></div><button type="button" aria-label="关闭反馈与联系" onClick={onClose}>关闭</button></header><p role="status">登录状态待核对，恢复后可填写反馈与联系渠道。请先确认账号与工作室会话。</p></DialogContent></Dialog>;
  return <SupportWindow key={`${session.workspace.id}:${session.user.id}:${scope.generation}`} initialMode={mode} session={session} onClose={onClose}/>;
}
function SupportWindow({ initialMode, session, onClose }: { initialMode: SupportMode; session: Session; onClose: () => void }) {
  const [mode, setMode] = useState(initialMode);
  const active = useRef(true);
  useLayoutEffect(() => { active.current = true; return () => { active.current = false; }; }, []);
  const close = () => { if (active.current) onClose(); };
  return <Dialog open onOpenChange={next => { if (!next) close(); }}>
    <DialogContent className="help-support" style={{ translate: 'none' }} showCloseButton={false} overlayClassName="help-support-overlay">
      <header className="help-support-header"><div><DialogTitle>{mode === 'feedback' ? '问题反馈' : '联系我们'}</DialogTitle><DialogDescription>当前工作室 · {session.workspace.name}</DialogDescription></div><button type="button" aria-label="关闭反馈与联系" onClick={close}>关闭</button></header>
      <nav className="help-support-tabs" aria-label="反馈与联系"><button type="button" aria-current={mode === 'feedback' ? 'page' : undefined} onClick={() => setMode('feedback')}>问题反馈</button><button type="button" aria-current={mode === 'contact' ? 'page' : undefined} onClick={() => setMode('contact')}>联系我们</button></nav>
      <SupportBody key={mode} session={session} mode={mode} onFeedback={() => setMode('feedback')}/>
    </DialogContent>
  </Dialog>;
}
function SupportBody({ session, mode, onFeedback }: { session: Session; mode: SupportMode; onFeedback: () => void }) {
  const active = useRef(true), working = useRef(false), listEpoch = useRef(0);
  useLayoutEffect(() => { active.current = true; return () => { active.current = false; listEpoch.current++; }; }, []);
  const journal = useMemo(() => new SupportFeedbackJournal(session, () => active.current), [session]);
  const draft = useEditorDraft([session.workspace.id, session.user.id, 'support-feedback'], parseSupportDraft);
  const value = draft.snapshot.value ?? emptySupportDraft;
  const [pending, setPending] = useState<SupportPending | null>(null), [ready, setReady] = useState(false), [storageError, setStorageError] = useState('');
  const [items, setItems] = useState<SupportFeedback[]>([]), [truncated, setTruncated] = useState(false), [loading, setLoading] = useState(false), [listError, setListError] = useState('');
  const [listQuery, setListQuery] = useState(''), [nextCursor, setNextCursor] = useState(''), [loadingMore, setLoadingMore] = useState(false), [expanded, setExpanded] = useState<Record<string, boolean>>({});
  const [busy, setBusy] = useState(false), [error, setError] = useState(''), [notice, setNotice] = useState(''), [originalId, setOriginalId] = useState('');
  const [contact, setContact] = useState<{ email: string; businessEmail: string } | null>(null);
  const [receipt, setReceipt] = useState<SupportFeedback | null>(null);
  const current = () => active.current;
  async function readPending() {
    try { const entry = await journal.read(); if (!current()) return; setPending(entry); setReady(true); setStorageError(''); }
    catch (cause) { if (current()) { setReady(false); setStorageError(failure(cause)); } }
  }
  async function loadList() {
    const epoch = ++listEpoch.current; setLoading(true); setListError(''); setNextCursor(''); setExpanded({});
    try { const result = await journal.list(); if (!current() || epoch !== listEpoch.current) return; setItems(result.items); setTruncated(result.truncated); setNextCursor(result.nextCursor); }
    catch (cause) { if (current() && epoch === listEpoch.current) setListError(failure(cause)); }
    finally { if (current() && epoch === listEpoch.current) setLoading(false); }
  }
  async function loadMore() {
    if (!nextCursor || loadingMore || loading) return;
    const epoch = ++listEpoch.current; setLoadingMore(true); setListError('');
    try {
      const result = await journal.list(nextCursor);
      if (!current() || epoch !== listEpoch.current) return;
      setItems(previous => [...previous, ...result.items.filter(item => !previous.some(old => old.id === item.id))]);
      setTruncated(result.truncated); setNextCursor(result.nextCursor);
    } catch (cause) { if (current() && epoch === listEpoch.current) setListError(failure(cause)); }
    finally { if (current() && epoch === listEpoch.current) setLoadingMore(false); }
  }
  async function loadContact() {
    setLoading(true); setError('');
    try { const result = await journal.contacts(); if (current()) setContact(result); }
    catch (cause) { if (current()) setError(failure(cause)); }
    finally { if (current()) setLoading(false); }
  }
  useEffect(() => { if (mode === 'feedback') { void readPending(); void loadList(); } else void loadContact(); }, []);
  function change(patch: Partial<SupportDraft>) { draft.client.setValue({ ...value, ...patch }); setNotice(''); }
  function showReceipt(item: SupportFeedback, retained: boolean) {
    listEpoch.current++; setLoading(false); setReceipt(item); setItems(previous => [item, ...previous.filter(row => row.id !== item.id)].slice(0, 100));
    setNotice(retained ? '已核对受理回执。本机原请求标识继续保留，请查询原请求后再提交新的反馈。' : '反馈已受理。受理表示已保存，不代表问题已解决或已向外部联系人发送。');
  }
  async function submit() {
    if (working.current || !ready || pending || storageError) return;
    working.current = true; setBusy(true); setError(''); setNotice(''); listEpoch.current++; setLoading(false);
    try { const result = await journal.submit(value); if (current()) showReceipt(result.item, result.retained); }
    catch (cause) { if (current()) setError(`${failure(cause)} 未确认结果时，请核对原请求，不会自动重新提交。`); }
    finally { if (current()) { await readPending(); if (current()) { working.current = false; setBusy(false); } } }
  }
  async function recover(id?: string) {
    if (working.current) return;
    working.current = true; setBusy(true); setError(''); setNotice('');
    try { const result = await journal.recover(id); if (current()) showReceipt(result.item, result.retained); }
    catch (cause) { if (current()) setError(`${failure(cause)} 原内容和请求编号继续保留。`); }
    finally { if (current()) { await readPending(); if (current()) { working.current = false; setBusy(false); } } }
  }
  let submitted = false;
  try { const normalized = normalizeSupportInput({ ...value, requestId: '11111111-1111-4111-8111-111111111111' }); submitted = !!receipt && sameSupportContent(normalized, receipt); } catch { /* Validation stays inline on explicit submission. */ }
  return <div className="help-support-body">
    {mode === 'contact' ? <>
      <h2>选择适合的联系渠道</h2><p>使用问题与积分疑问可以提交站内反馈。合作咨询可选择合作类型，补充需求和你愿意提供的联系方式。</p>
      {loading && <p role="status">正在读取联系渠道…</p>}{error && <p role="alert">{error}</p>}
      {contact && <div className="help-support-contact"><section><h3>使用支持</h3>{contact.email ? <a href={`mailto:${contact.email}`}>{contact.email}</a> : <p>还没有支持邮箱。管理员可配置 ORAFO_SUPPORT_EMAIL，配置后点「重新读取联系渠道」。现在请使用站内反馈。</p>}</section><section><h3>商务合作</h3>{contact.businessEmail ? <a href={`mailto:${contact.businessEmail}`}>{contact.businessEmail}</a> : <p>还没有商务邮箱。管理员可配置 ORAFO_BUSINESS_EMAIL，配置后点「重新读取联系渠道」。合作咨询可以先写站内反馈。</p>}</section></div>}
      <p className="help-support-note">邮箱链接只会在你点击后打开邮件应用，由你决定是否发送。站内不自动外发，也不承诺回复时限。</p><div className="help-support-actions"><button type="button" className="help-support-primary" onClick={onFeedback}>填写站内反馈</button><button type="button" disabled={loading} onClick={() => void loadContact()}>重新读取联系渠道</button></div>
    </> : <>
      <p>写清发生的步骤、实际结果和你期望的结果，方便核对。请勿填写密码、密钥或支付凭据。</p>
      <p className="help-support-note">输入草稿和待核对的原反馈正文仅保存在本机浏览器、当前站点，按当前账号与工作室隔离。明确提交后才保存到站内，不自动附带工程正文、媒体或日志。</p>
      {draft.snapshot.error && <p role="alert">{draft.snapshot.error}</p>}{storageError && <div role="alert"><p>{storageError}</p><button type="button" disabled={busy} onClick={() => void readPending()}>重新核对本机记录</button></div>}
      {error && <p className="help-support-error" role="alert">{error}</p>}{notice && <p className="help-support-notice" role="status">{notice}</p>}
      {pending && <section className="help-support-pending" aria-label="待核对的原反馈"><h2>原反馈结果待核对</h2><p>保持原编号和原内容，查询不会重新提交。</p><code>{pending.input.requestId}</code><p>{pending.input.title}</p><button type="button" disabled={busy} onClick={() => void recover(pending.input.requestId)}>核对原反馈</button></section>}
      {receipt && <section className="help-support-receipt" aria-label="当前反馈受理回执"><h2>已受理</h2><p>{receipt.title}</p><dl><dt>受理编号</dt><dd>{receipt.id}</dd><dt>原请求编号</dt><dd>{receipt.requestId}</dd></dl></section>}
      <form onSubmit={event => { event.preventDefault(); void submit(); }}>
        <label>反馈类型<select aria-label="反馈类型" value={value.category} onChange={event => change({ category: event.target.value as SupportDraft['category'] })}>{Object.entries(supportCategories).map(([id, label]) => <option key={id} value={id}>{label}</option>)}</select></label>
        <label>反馈标题<input aria-label="反馈标题" value={value.title} maxLength={240} onChange={event => change({ title: event.target.value })}/><small>最多 120 字</small></label>
        <label>反馈说明<textarea aria-label="反馈说明" value={value.body} maxLength={12000} rows={6} onChange={event => change({ body: event.target.value })}/><small>{Array.from(value.body).length} / 6000 字</small></label>
        <label>联系方式（选填）<input aria-label="反馈联系方式" value={value.contact} maxLength={400} onChange={event => change({ contact: event.target.value })}/><small>最多 200 字，仅提供你愿意留下的联系方式</small></label>
        <label>关联工程编号（选填）<input aria-label="反馈关联工程编号" value={value.projectId} maxLength={36} onChange={event => change({ projectId: event.target.value })}/></label>
        {draft.snapshot.value && <p className="help-support-note" role="status">{draft.snapshot.saved ? '输入草稿已保存在本机浏览器' : '当前输入尚未保存，请保留页面或复制内容'}</p>}
        {!!draft.snapshot.alternatives.length && <div className="help-support-draft-copies"><p>其他窗口还有输入副本，请核对后选择。</p>{draft.snapshot.alternatives.map((choice, index) => <button type="button" key={choice.id} onClick={() => draft.client.restore(choice.id)}>查看输入副本 {index + 1}</button>)}</div>}
        <button className="help-support-primary" type="submit" disabled={!ready || !!pending || !!storageError || busy || submitted}>{busy ? '正在核对…' : '提交站内反馈'}</button>{submitted && <p className="help-support-note">这次内容已受理。修改输入后可以提交新的反馈。</p>}
      </form>
      <section className="help-support-original"><h2>查询原请求</h2><p>已记录原请求编号时，可以在此只读核对。</p><label>原反馈请求编号<input aria-label="原反馈请求编号" value={originalId} maxLength={36} onChange={event => setOriginalId(event.target.value)}/></label><button type="button" disabled={busy || !originalId} onClick={() => void recover(originalId)}>按编号查询反馈</button></section>
      <section className="help-support-history" aria-label="本人反馈记录"><div className="help-support-section-heading"><h2>本人反馈记录</h2><button type="button" disabled={busy || loading} onClick={() => void loadList()}>刷新本人反馈</button></div><p>仅显示本人在当前工作室最近的反馈，每次最多 100 条。受理表示已保存，尚无处理进度或回复承诺。</p><label className="help-support-history-search">搜索本人反馈<input aria-label="搜索本人反馈" value={listQuery} placeholder="标题、受理编号或请求编号" onChange={event => setListQuery(event.target.value)} /></label>{loading && <p role="status">正在读取本人反馈…</p>}{listError && <p role="alert">{listError}</p>}{!loading && !listError && !items.length && <p>当前没有本人反馈记录。</p>}{!loading && !listError && items.length > 0 && filterSupportFeedback(items, listQuery.trim()).length === 0 && <p>没有匹配的本人反馈。</p>}<ol>{filterSupportFeedback(items, listQuery.trim()).map(item => { const open = !!expanded[item.id]; return <li key={item.id}><button type="button" className="help-support-history-summary" aria-expanded={open} onClick={() => setExpanded(previous => ({ ...previous, [item.id]: !open }))}><div><strong>{item.title}</strong><span>已受理 · {supportCategories[item.category]} · {new Date(item.createdAt).toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })}</span></div><small>{open ? '收起详情' : '查看详情'}</small></button>{open && <div className="help-support-history-detail"><p className="help-support-history-body">{item.body}</p><dl><dt>受理编号</dt><dd>{item.id}</dd><dt>原请求编号</dt><dd>{item.requestId}</dd></dl></div>}</li>; })}</ol>{nextCursor && !loading && !listError && <button type="button" className="help-support-more" disabled={loadingMore || busy} onClick={() => void loadMore()}>{loadingMore ? '正在读取更早记录…' : '继续读取更早反馈'}</button>}{truncated && !nextCursor && <p role="status">还有更早的反馈未显示，可用原请求编号查询。</p>}</section>
    </>}
  </div>;
}

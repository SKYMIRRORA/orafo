import { useEffect, useMemo, useRef, useState } from 'react';
import { Search, RefreshCw, FileText } from 'lucide-react';
import { useSession } from './auth-gate';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from './ui/dialog';
import { filterProgressModules, getFeatureProgress, getFeatureSource, PROGRESS_LEVELS, readableFeatureSource, type FeatureProgress, type ProgressSource } from '@/lib/orafo/feature-progress';
import { isDeveloper } from '@/lib/orafo/developer-navigation';
import './feature-progress.css';

export default function FeatureProgressPage() {
  const { session } = useSession();
  if (!isDeveloper(session)) return <section className="feature-progress"><h1>功能与进度</h1><p role="status">仅开发者可查看。</p></section>;
  return <FeatureProgressContent key={`${session.workspace.id}:${session.user.id}`}/>;
}

function FeatureProgressContent() {
  const [data, setData] = useState<FeatureProgress | null>(null);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const [tab, setTab] = useState('modules');
  const [query, setQuery] = useState('');
  const [level, setLevel] = useState('');
  const [group, setGroup] = useState('');
  const [source, setSource] = useState<{ path: string; line: number; text?: string; failed?: boolean } | null>(null);
  const sourceEpoch = useRef(0);
  const sourceOpener = useRef<HTMLButtonElement | null>(null);
  useEffect(() => {
    let current = true;
    setData(null); setFailed(false);
    getFeatureProgress().then(value => { if (current) setData(value); }, () => { if (current) setFailed(true); });
    return () => { current = false; sourceEpoch.current++; };
  }, [attempt]);
  useEffect(() => {
    if (source?.text !== undefined) document.querySelector('.feature-source-dialog .is-source-line')?.scrollIntoView({ block: 'center' });
  }, [source?.text]);
  const snapshot = data?.snapshot;
  const modules = useMemo(() => filterProgressModules(snapshot?.modules ?? [], query, level, group, snapshot?.details ?? []), [snapshot, query, level, group]);
  const groups = [...new Set(snapshot?.modules.map(item => item.group) ?? [])];
  const matches = (value: unknown) => query.trim().toLocaleLowerCase().split(/\s+/).every(word => JSON.stringify(value).toLocaleLowerCase().includes(word));
  const openSource = async (target: ProgressSource) => {
    const epoch = ++sourceEpoch.current;
    setSource({ ...target });
    const index = snapshot?.sources.findIndex(item => item.path === target.path) ?? -1;
    const expected = snapshot?.sources[index];
    if (!expected || !readableFeatureSource(target.path)) { setSource({ ...target, failed: true }); return; }
    try { const value = await getFeatureSource(index, expected.path, expected.sha256); if (value.path !== expected.path || value.sha256 !== expected.sha256) throw new Error('Source identity changed'); if (epoch === sourceEpoch.current) setSource({ ...target, text: value.text }); }
    catch { if (epoch === sourceEpoch.current) setSource({ ...target, failed: true }); }
  };
  const origin = (value: ProgressSource) => <button type="button" className="feature-source" onClick={event => { sourceOpener.current = event.currentTarget; void openSource(value); }}><FileText size={14}/>阅读来源 · 第 {value.line} 行</button>;
  return <section className="feature-progress" aria-label="功能与进度">
    <header className="feature-heading"><div><h1>功能与进度</h1><p>查找功能、当前边界和需求变化。</p></div><button type="button" className="secondary-button" onClick={() => { sourceEpoch.current++; setSource(null); setAttempt(value => value + 1); }}><RefreshCw size={15}/>刷新资料</button></header>
    {!data ? <div className="feature-status" role="status">{failed ? <>进度资料暂时无法读取，可以刷新重试。</> : '正在读取进度资料…'}</div> : <>
      <p className="feature-meta">文档版本 {snapshot!.version} · {new Date(snapshot!.generatedAt).toLocaleString('zh-CN')} 生成。功能状态与部署、视觉评阅分别记录。</p>
      {data.status === 'stale' && <div className="feature-stale" role="alert"><strong>来源已更新，以下为旧快照。</strong><p>请重新生成进度资料后刷新。发生变化：{data.changedSources.join('、')}</p></div>}
      <nav className="feature-tabs" aria-label="进度视图">{[['modules', '模块与操作'], ['requirements', '需求记录'], ['changes', '最近变化'], ['checks', '待核对']].map(([id, label]) => <button type="button" key={id} aria-current={tab === id ? 'page' : undefined} onClick={() => setTab(id)}>{label}</button>)}</nav>
      <div className="feature-filters"><label className="feature-search"><Search size={17}/><input aria-label="搜索功能、编号或边界" value={query} onChange={event => setQuery(event.target.value)} placeholder="搜索功能、编号或边界"/></label>{tab === 'modules' && <><select aria-label="五档进度" value={level} onChange={event => setLevel(event.target.value)}><option value="">全部进度</option>{PROGRESS_LEVELS.map(item => <option key={item}>{item}</option>)}<option value="unverified">未核定五档</option></select><select aria-label="模块分组" value={group} onChange={event => setGroup(event.target.value)}><option value="">全部分组</option>{groups.map(item => <option key={item}>{item}</option>)}</select></>}{(query || level || group) && <button type="button" className="feature-source" onClick={() => { setQuery(''); setLevel(''); setGroup(''); }}>清空筛选</button>}</div>
      {tab === 'modules' && <><p className="feature-count" role="status">{modules.length} 条模块记录；操作细项保留各自进度。</p><div className="feature-module-list">{groups.filter(name => modules.some(item => item.group === name)).map(name => <section key={name} className="feature-group"><h2>{name}</h2>{modules.filter(item => item.group === name).map(item => <details key={item.key} className="feature-module" open={query.trim() ? true : undefined}><summary><span>{item.name}</span><span className="feature-level">{item.progress ?? '未核定五档'}</span></summary><div className="feature-module-body"><p>{item.now}</p><p><strong>还停着：</strong>{item.boundary || '未记录'}</p><p className="feature-meta">{item.requirementIds.join('、') || '尚未关联需求'}</p>{origin(item.source)}{snapshot!.details.filter(detail => detail.parentKey === item.key).map(detail => <details className="feature-detail" open={query.trim() ? true : undefined} key={detail.id} id={`feature-${detail.id}`}><summary>{detail.title}<span>{detail.progress ?? '未核定五档'}</span></summary><div><p>{detail.intent}</p>{[['输入', detail.inputs], ['输出', detail.outputs], ['前置', detail.preconditions], ['完成标准', detail.acceptance]].map(([label, values]) => <div key={label as string}><strong>{label as string}</strong><ul>{(values as string[]).map(text => <li key={text}>{text}</li>)}</ul></div>)}<p><strong>还停着：</strong>{detail.boundary || '未记录'}</p>{detail.relations.length > 0 && <ul>{detail.relations.map(relation => <li key={`${relation.type}:${relation.targetId}`}><button type="button" className="feature-source" onClick={() => { const target = snapshot!.details.find(value => value.id === relation.targetId); if (!target) return; setQuery(''); setGroup(''); setLevel(''); requestAnimationFrame(() => { const element = document.getElementById(`feature-${target.id}`); if (!element) return; const parent = element.closest('.feature-module') as HTMLDetailsElement | null; if (parent) parent.open = true; (element as HTMLDetailsElement).open = true; element.querySelector('summary')?.focus(); element.scrollIntoView({ block: 'center', behavior: 'instant' }); }); }}>{snapshot!.details.find(value => value.id === relation.targetId)?.title ?? relation.targetId}</button>：{relation.reason}</li>)}</ul>}{origin(detail.source)}</div></details>)}</div></details>)}</section>)}</div>{modules.length === 0 && <p className="feature-status">没有匹配的功能。清空筛选后查看全部记录。</p>}</>}
      {tab === 'requirements' && <div className="feature-records">{snapshot!.requirements.filter(matches).map(item => <article key={item.id}><h2>{item.id} <span>{item.progress ?? '未核定五档'}{item.review ? ` · ${item.review}` : ''}</span></h2><p>{item.requirement}</p><p><strong>还停着：</strong>{item.boundary}</p>{origin(item.source)}</article>)}</div>}
      {tab === 'changes' && <div className="feature-records">{[...snapshot!.advances.map((item, index) => ({ key: `a${index}`, date: item.date, title: `进度前进 · ${item.ids}`, body: item.change, boundary: item.boundary, source: item.source })), ...snapshot!.changes.map((item, index) => ({ key: `c${index}`, date: item.date, title: `改口 · ${item.oldIds} → ${item.newIds}`, body: `${item.oldDecision}；现在：${item.newDecision}`, boundary: '', source: item.source }))].filter(matches).sort((a, b) => b.date.localeCompare(a.date)).map(item => <article key={item.key}><p className="feature-meta">{item.date}</p><h2>{item.title}</h2><p>{item.body}</p>{item.boundary && <p><strong>还停着：</strong>{item.boundary}</p>}{origin(item.source)}</article>)}</div>}
      {tab === 'checks' && <div className="feature-records">{snapshot!.checks.filter(matches).map(item => <article key={item.title}><h2>{item.title}{item.count > 0 ? `（${item.count}）` : ''}</h2><p>{item.detail}</p></article>)}</div>}
    </>}
    <Dialog open={source !== null} onOpenChange={open => { if (!open) { sourceEpoch.current++; setSource(null); } }}><DialogContent className="feature-source-dialog" onCloseAutoFocus={event => { event.preventDefault(); if (sourceOpener.current?.isConnected) sourceOpener.current.focus(); }}><DialogTitle>来源原文</DialogTitle><DialogDescription>{source?.path} · 第 {source?.line} 行</DialogDescription>{source?.failed ? <p role="status">这份来源暂时无法阅读，资料可能已经更新。关闭后刷新重试。</p> : source?.text === undefined ? <p role="status">正在读取来源…</p> : <pre tabIndex={0}>{source.text.split('\n').map((line, index) => <span key={index} className={index + 1 === source.line ? 'is-source-line' : undefined}>{index + 1}　{line}</span>)}</pre>}</DialogContent></Dialog>
  </section>;
}

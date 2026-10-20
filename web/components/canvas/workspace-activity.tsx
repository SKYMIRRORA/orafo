"use client";

import { useEffect, useRef, useState } from 'react';
import { Check, ChevronDown, Clock3, FileText, Focus, History, ImageIcon, LoaderCircle, Music2, RefreshCw, Video } from 'lucide-react';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { getSnapshot } from '@/lib/orafo/projects';
import { getRun, listRuns, type RunRow } from '@/lib/orafo/runtime';
import { activityState, collectWorkspaceActivity, type ActivitySnapshot, type WorkspaceActivityEntry } from '@/lib/orafo/workspace-activity';
import './workspace-activity.css';

type Artifact = WorkspaceActivityEntry['artifacts'][number];
export function WorkspaceActivity({ projectId, branchId, onFocus }: { projectId: string; branchId: string; onFocus: (id: string) => void }) {
 const [snapshot, setSnapshot] = useState<ActivitySnapshot | null>(null);
 const [runs, setRuns] = useState<RunRow[]>([]);
 const [busy, setBusy] = useState(false);
 const [error, setError] = useState('');
 const [filter, setFilter] = useState<'all' | 'run' | 'edit'>('all');
 const [preview, setPreview] = useState<Artifact | null>(null);
 const [checking, setChecking] = useState('');
 const token = useRef(0);
 const load = async () => {
  const turn = ++token.current;
  setBusy(true); setError('');
  const [source, tasks] = await Promise.allSettled([getSnapshot(projectId), listRuns(projectId, branchId)]);
  if (turn !== token.current) return;
  if (source.status === 'fulfilled') setSnapshot(source.value);
  if (tasks.status === 'fulfilled') setRuns(tasks.value);
  if (source.status === 'rejected' || tasks.status === 'rejected') setError('部分创作记录暂时无法读取，请刷新核对。');
  setBusy(false);
 };
 useEffect(() => { void load(); return () => { token.current++; }; }, [projectId, branchId]);
 const entries = snapshot ? collectWorkspaceActivity(snapshot, runs) : [];
 const shown = entries.filter(entry => filter === 'all' || entry.kind === filter);
 const check = async (id: string) => {
  if (checking) return;
  setChecking(id);
  try {
   const run = await getRun(id);
   if (run.id !== id || run.scope.projectId !== projectId || run.scope.branchId && run.scope.branchId !== branchId) throw new Error('scope');
   setRuns(current => current.map(item => item.id === id ? run : item));
  } catch { setError('原任务状态暂时无法核对，没有重新提交。'); }
  finally { setChecking(''); }
 };
 const format = (time: number) => time ? new Date(time).toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }) : '时间未记录';
 return <section className="workspace-activity" aria-label="创作记录">
  <header className="workspace-activity-heading"><div><span>当前项目</span><h1>创作记录</h1><p>从实际保存与运行回执，找到每一步和对应素材。</p></div><button type="button" disabled={busy} onClick={() => void load()}><RefreshCw size={14} className={busy ? 'is-spinning' : ''} />刷新记录</button></header>
  <nav className="workspace-activity-filters" aria-label="记录类型">{([{ id: 'all', title: '全部记录' }, { id: 'run', title: '创作任务' }, { id: 'edit', title: '项目修改' }] as const).map(item => <button type="button" key={item.id} aria-pressed={filter === item.id} onClick={() => setFilter(item.id)}>{item.title}<span>{entries.filter(entry => item.id === 'all' || entry.kind === item.id).length}</span></button>)}</nav>
  {error && <p className="workspace-activity-error" role="status">{error}</p>}
  <p className="workspace-activity-coverage">显示当前分支最近 50 条保存记录，以及服务端返回的创作任务。记录用于追溯，点击不会重放操作。</p>
  {!shown.length && <div className="workspace-activity-empty">{busy ? <LoaderCircle size={27} className="is-spinning" /> : <History size={27} />}<h2>{busy ? '正在读取记录' : '这里还没有这类记录'}</h2><p>编辑、上传和创作后，可以回到这里核对。</p></div>}
  <div className="workspace-activity-list">{shown.map(entry => <article className={`workspace-activity-item is-${entry.kind}`} key={entry.id}>
   <div className="workspace-activity-line-icon">{entry.kind === 'edit' ? <Check size={13} /> : <Clock3 size={13} />}</div>
   <details open={entry.kind === 'run' && ['failed', 'waiting_external'].includes(entry.state)}>
    <summary><span className="workspace-activity-title">{entry.title}<small>{entry.count > 1 ? `${entry.count} 项` : ''}</small></span><span className={`workspace-activity-state is-${entry.state}`}>{activityState[entry.state] ?? '状态待核对'}</span><time>{format(entry.time)}</time><ChevronDown size={13} /></summary>
    <div className="workspace-activity-content">
     <div className="workspace-activity-targets">{entry.targets.map(target => <button type="button" key={target.id} disabled={!target.located} onClick={() => onFocus(target.id)}><Focus size={12} />{target.title}</button>)}{!entry.targets.length && <span>项目范围</span>}</div>
     {!!entry.artifacts.length && <div className="workspace-activity-artifacts">{entry.artifacts.map(asset => <button type="button" key={asset.assetId} onClick={() => setPreview(asset)}>{asset.media === 'image' ? <img src={asset.url} alt="" loading="lazy" /> : asset.media === 'audio' ? <Music2 size={20} /> : asset.media === 'video' ? <Video size={20} /> : <FileText size={20} />}<span>{asset.name}</span></button>)}</div>}
     {entry.kind === 'run' && <div className="workspace-activity-run"><small>更新于 {format(entry.updated)}{entry.state === 'succeeded' && !entry.artifacts.length ? ' · 未返回可预览的素材' : ''}</small><button type="button" disabled={!!checking} onClick={() => void check(entry.runId!)}><RefreshCw size={11} className={checking === entry.runId ? 'is-spinning' : ''} />核对原任务</button></div>}
    </div>
   </details>
  </article>)}</div>
  <Dialog open={!!preview} onOpenChange={open => { if (!open) setPreview(null); }}>{preview && <DialogContent className="workspace-activity-preview canvas-surface"><DialogHeader><DialogTitle>{preview.name}</DialogTitle><DialogDescription>原任务返回的项目素材</DialogDescription></DialogHeader>{preview.media === 'image' ? <img src={preview.url} alt={preview.name} /> : preview.media === 'audio' ? <audio src={preview.url} controls preload="metadata" /> : preview.media === 'video' ? <video src={preview.url} controls playsInline preload="metadata" /> : <p>可在项目素材中查看这份文字或文件。</p>}</DialogContent>}</Dialog>
 </section>;
}

import { useState } from 'react';
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from './ui/alert-dialog';
import type { ProjectEditRecoveryStatus } from '@/lib/orafo/sync';

export function ProjectDraftRecovery({ status, onServer, onLocal, onSave, onSelect }: { status: ProjectEditRecoveryStatus | null; onServer: () => Promise<unknown>; onLocal: () => unknown; onSave: (expectedServerVersion?: string) => Promise<unknown>; onSelect: (revision: string) => Promise<unknown> }) {
  const [busy, setBusy] = useState(false), [error, setError] = useState(''), [confirm, setConfirm] = useState<string | null>(null);
  if (!status) return null;
  const work = async (action: () => Promise<unknown>) => { if (busy) return; setBusy(true); setError(''); try { await action(); } catch { setError('尚未确认保存成功，草稿已保留。请重新核对服务器版本后再继续。'); } finally { setBusy(false); } };
  return <aside aria-label="本机工程恢复稿" style={{ padding: '10px 20px', borderBottom: '1px solid var(--border)', background: 'var(--background, #202328)', fontSize: 13, lineHeight: 1.7, flex: '0 0 auto' }}>
    <p role={status.savedLocally ? 'status' : 'alert'}>{status.message}{status.view === 'server' ? ' 当前查看服务器版本，本机编辑仍已保留。' : ' 当前查看本机编辑。'}</p>
    {!!status.changedFields.length && <details><summary>服务器相比原保存基线有 {status.changedFieldCount} 类变化</summary><p>{status.changedFields.join('、')}</p></details>}
    {!!status.conflicts.length && <details><summary>需要核对 {status.conflicts.length} 处双方修改</summary><p>{status.conflicts.join('、')}</p></details>}
    <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, marginTop: 6 }}>
      <button type="button" className="secondary-button" disabled={busy} onClick={() => { void work(onServer); }}>查看服务器版本</button>
      {status.view === 'server' && <button type="button" className="secondary-button" disabled={busy} onClick={onLocal}>返回本机编辑</button>}
      <button type="button" className="primary-button" disabled={busy || status.view === 'server'} onClick={() => status.kind === 'conflict' ? setConfirm(status.serverVersion) : void work(() => onSave())}>{busy ? '正在核对并保存' : status.kind === 'conflict' ? '核对后保存本机编辑' : '继续保存恢复稿'}</button>
    </div>
    {status.alternatives > 0 && <div style={{ marginTop: 8 }}><p>另有 {status.alternatives} 份窗口草稿保存在本机。切换前会先保存当前稿的独立副本。</p><select aria-label="选择其他工程草稿" disabled={busy} value="" onChange={event => { const revision=event.target.value;if(revision)void work(()=>onSelect(revision)); }}><option value="">选择要查看的本机草稿</option>{status.choices.filter(choice=>choice.revision!==status.selectedRevision).map((choice,index)=><option key={choice.revision} value={choice.revision}>草稿 {index+1} · {new Date(choice.updatedAt).toLocaleString()} · {choice.revision.slice(-6)}</option>)}</select></div>}
    {error && <p role="alert">{error}</p>}
    <AlertDialog open={confirm !== null} onOpenChange={open => { if (!open) setConfirm(null); }}><AlertDialogContent><AlertDialogHeader><AlertDialogTitle>保存已核对的本机编辑？</AlertDialogTitle><AlertDialogDescription>本机编辑将替换刚才核对过的服务器文字与布局字段。素材、生成结果和原任务状态继续使用服务器版本。保存前会再次检查版本，期间服务器版本变化就停止，保留双方内容。</AlertDialogDescription></AlertDialogHeader><AlertDialogFooter><AlertDialogCancel>继续核对</AlertDialogCancel><AlertDialogAction onClick={() => { const version = confirm; setConfirm(null); if (version) void work(() => onSave(version)); }}>保存本机编辑</AlertDialogAction></AlertDialogFooter></AlertDialogContent></AlertDialog>
  </aside>;
}

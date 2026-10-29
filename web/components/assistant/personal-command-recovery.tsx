import type { PersonalCommandEntry } from '@/lib/orafo/personal-command-journal';

export function PersonalCommandRecovery({ entry, error, busy, onRecover }: { entry: PersonalCommandEntry | null; error: string; busy: boolean; onRecover: () => void }) {
  if (!entry && !error) return null;
  return <section className="pa-error" aria-label="原个人资料操作"><div style={{minWidth:0,overflowWrap:'anywhere'}}>
    <p>{entry ? error || '原操作结果尚未确认。只查询原编号，不会重新发送。' : error}</p>
    {entry && <small>原操作 · {entry.messageId} · {entry.kind}</small>}
  </div>{entry && <button type="button" disabled={busy} onClick={onRecover}>{busy ? '查询中…' : '查询原操作'}</button>}</section>;
}

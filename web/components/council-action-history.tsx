import { actionLabels, councilWhen, type ActionStatus, type CouncilAction } from '@/lib/orafo/council';

export function CouncilActionHistory({ action }: { action: CouncilAction }) {
 const events = action.history;
 if (events === undefined || Array.isArray(events) && !events.length) return <p className="council-helper">未记录处理历史；不从当前状态补造事件。</p>;
 if (!Array.isArray(events)) return <p className="council-helper" role="alert">原处理历史格式无法核对，请重新读取原日报。</p>;
 return <details className="council-action-history"><summary>处理历史 · {events.length} 条已存记录</summary><ol>{events.map((event, index) => {
  if (!event || !['from', 'to', 'verification', 'actorId', 'changedAt'].every(key => typeof event[key as keyof typeof event] === 'string')) return <li key={index}>第 {index + 1} 条原记录格式无法核对，没有补造内容。</li>;
  return <li key={index}><strong>{actionLabels[event.from as ActionStatus] ?? event.from} → {actionLabels[event.to as ActionStatus] ?? event.to}</strong><p>{event.verification || '此事件未填写决定说明。'}</p><small><time dateTime={event.changedAt}>{councilWhen(event.changedAt)}</time> · 记录人 {event.actorId}</small></li>;
 })}</ol></details>;
}

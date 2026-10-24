"use client";

import { useRef, useState } from 'react';
import { LoaderCircle } from 'lucide-react';
import { toast } from 'sonner';
import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet';
import { FunctionHelp } from '@/components/function-help';
import type { ProductionFailure, ProductionSummary } from '@/lib/orafo/production';
import './canvas-progress.css';

type Item = ProductionSummary['items'][number];

const GROUPS: { kind: Item['kind']; title: string }[] = [
 { kind: 'running', title: '进行中' },
 { kind: 'failed', title: '待处理' },
 { kind: 'waiting', title: '待选' },
];

function detail(item: Item) {
 if (item.kind === 'running') return `正在生成 ${item.count} 张`;
 if (item.kind === 'waiting') return `${item.count} 张新候选`;
 return item.message ?? '';
}

export function FailureSourceDetails({ failures }: { failures: ProductionFailure[] }) {
 return <details className="progress-failure-details progress-failure-record">
  <summary>查看运行记录</summary>
  <p className="progress-failure-notice">尝试发送不代表供应商已收到请求，也不能据此判断计费或成功。</p>
  {failures.map(failure => {
   const source = failure.source;
   const execution = source?.execution;
   return <section key={failure.runId} className="progress-failure-item">
    <p className="progress-failure-message">{failure.message}</p>
    <dl className="progress-failure-source">
     <dt>生成任务</dt><dd>{failure.runId}</dd>
     <dt>目标版本</dt><dd>{source?.targetSnapshot ? `${source.targetSnapshot.entityId} · 第 ${source.targetSnapshot.revision} 版` : '未记录'}</dd>
     <dt>发送记录</dt><dd>{execution ? '尝试发送' : '未记录'}</dd>
     <dt>生成模型</dt><dd>{execution?.providerModel ?? '未记录'}</dd>
     <dt>生成通道</dt><dd>{execution?.providerAdapter ?? '未记录'}</dd>
     <dt>调用记录</dt><dd>{execution?.operationId ?? '未记录'}</dd>
     <dt>供应商请求</dt><dd>{source?.providerRequestId ?? '未记录'}</dd>
    </dl>
   </section>;
  })}
 </details>;
}

export function ProgressPill({ summary, onOpen }: { summary: ProductionSummary; onOpen: () => void }) {
 const parts = [
  summary.running ? `${summary.running} 个生成中` : '',
  summary.failed ? `${summary.failed} 个待处理` : '',
  summary.waiting ? `${summary.waiting} 张待选` : '',
 ].filter(Boolean);
 if (!parts.length) return null;
 return <button type="button" className="canvas-progress-pill" onClick={onOpen}>{parts.join(' · ')}</button>;
}

export function ProgressDrawer({ open, onOpenChange, summary, cardTitle, cardImage, onFocus, onCancel, onRetry, onDismiss }: {
 open: boolean;
 onOpenChange: (open: boolean) => void;
 summary: ProductionSummary;
 cardTitle: (cardId: string) => string;
 cardImage: (cardId: string) => string;
 onFocus: (cardId: string) => void;
 onCancel: (cardId: string) => void | Promise<unknown>;
 onRetry: (runId: string) => void | Promise<unknown>;
 onDismiss: (runId: string) => void;
}) {
 const pending = useRef(false);
 const [pendingAction, setPendingAction] = useState<{ cardId: string; kind: 'cancel' | 'retry' | 'continue' } | null>(null);
 const locked = pendingAction !== null;
 function focus(cardId: string) {
  if (pending.current) return;
  onOpenChange(false);
  onFocus(cardId);
 }
 function act(cardId: string, kind: 'cancel' | 'retry' | 'continue', action: () => void | Promise<unknown>) {
  if (pending.current) return;
  pending.current = true;
  setPendingAction({ cardId, kind });
  void Promise.resolve()
   .then(action)
   .catch(() => { toast.error(kind === 'cancel' ? '取消尚未确认，请核对原运行后再试一次' : kind === 'continue' ? '继续尚未确认，请核对原运行后再试一次' : '重试尚未确认，请核对制作进度后再试一次'); })
   .finally(() => { pending.current = false; setPendingAction(null); });
 }
 const groups = GROUPS
  .map(group => ({ ...group, items: summary.items.filter(item => item.kind === group.kind) }))
  .filter(group => group.items.length > 0);
 const pendingButtonVisible = pendingAction && summary.items.some(item => item.cardId === pendingAction.cardId && item.kind === (pendingAction.kind === 'cancel' ? 'running' : 'failed'));
 return (
  <Sheet open={open} onOpenChange={onOpenChange}>
   <SheetContent side="right" className="progress-drawer canvas-surface canvas-progress-panel" aria-describedby={undefined}>
    <SheetHeader className="progress-drawer-head">
     <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12, paddingRight: 32 }}><SheetTitle>制作进度</SheetTitle><FunctionHelp topic="progress" compact /></div>
    </SheetHeader>
    <div className="progress-body">
     {pendingAction && !pendingButtonVisible && <p className="progress-action-feedback" role="status"><LoaderCircle className="animate-spin motion-reduce:animate-none" size={15} aria-hidden /><span>{cardTitle(pendingAction.cardId)} · {pendingAction.kind === 'cancel' ? '正在取消…' : pendingAction.kind === 'continue' ? '正在继续…' : '正在重试…'}</span></p>}
     {groups.length === 0 ? !pendingAction && <p className="progress-empty">没有进行中的制作</p> : groups.map(group => (
      <section className="progress-group" key={group.kind}>
       <h3>{group.title}</h3>
       {group.items.map(item => {
        const image = cardImage(item.cardId);
        const cancelling = item.kind === 'running' && pendingAction?.cardId === item.cardId && pendingAction.kind === 'cancel';
        const retrying = item.kind === 'failed' && pendingAction?.cardId === item.cardId && (pendingAction.kind === 'retry' || pendingAction.kind === 'continue');
        const working = cancelling || retrying;
        return (
         <div className="progress-item" key={`${group.kind}:${item.cardId}`}><div className={`progress-row${working ? ' is-pending' : ''}`} aria-busy={working || undefined}>
          <button type="button" className="progress-row-open" disabled={locked} onClick={() => focus(item.cardId)}>
           {image ? <img className="progress-thumb" src={image} alt="" /> : <span className="progress-thumb" />}
           <span className="progress-copy">
            <strong>{cardTitle(item.cardId)}</strong>
            <span>{detail(item)}</span>
           </span>
          </button>
          <span className="progress-row-actions">
           {item.kind === 'running' && <button type="button" disabled={locked} aria-busy={cancelling || undefined} onClick={() => act(item.cardId, 'cancel', () => onCancel(item.cardId))}>{cancelling ? <><LoaderCircle className="animate-spin motion-reduce:animate-none" size={14} aria-hidden /><span role="status">正在取消…</span></> : '取消'}</button>}
           {item.kind === 'failed' && <>
            <button type="button" disabled={locked} aria-busy={retrying || undefined} onClick={() => act(item.cardId, item.continuesOriginal ? 'continue' : 'retry', async () => { for (const runId of item.runIds) await onRetry(runId); })}>{retrying ? <><LoaderCircle className="animate-spin motion-reduce:animate-none" size={14} aria-hidden /><span role="status">{item.continuesOriginal ? '正在继续…' : '正在重试…'}</span></> : item.continuesOriginal ? '继续原运行' : '重试'}</button>
            <button type="button" disabled={locked} onClick={() => { for (const runId of item.runIds) onDismiss(runId); }}>忽略</button>
           </>}
           {item.kind === 'waiting' && <button type="button" disabled={locked} onClick={() => focus(item.cardId)}>查看</button>}
          </span>
         </div>{item.kind === 'failed' && <FailureSourceDetails failures={item.failures ?? item.runIds.map(runId => ({ runId, message: item.message ?? '' }))} />}</div>
        );
       })}
      </section>
     ))}
    </div>
   </SheetContent>
  </Sheet>
 );
}

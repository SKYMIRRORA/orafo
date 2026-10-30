"use client";

import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { followRunTraceLink, RunTraceReader, runTraceScopeKey, type RunTrace, type RunTraceConversationTarget, type RunTraceDestination, type RunTraceScope, type RunTraceUsageTarget } from '@/lib/orafo/run-trace';
import { getSessionScope, onSessionScope } from '@/lib/orafo/session-scope';
import { activityState } from '@/lib/orafo/workspace-activity';
import './run-trace-dialog.css';

const subscribeSession = (listener: () => void) => onSessionScope(() => listener());
const idle = { loading: false, trace: null, error: null };
const seconds = (tick: number, timebase: number) => `${Number((tick / timebase).toFixed(3))}秒`;
const mediaNames: Record<string, string> = { text: '文字', image: '图片', video: '视频', speech: '语音', audio: '声音' };
const takeStates: Record<string, string> = { candidate: '候选', accepted: '已接纳', rejected: '已拒绝' };

export type RunTraceDialogProps = {
  open: boolean; scope: RunTraceScope | null; onOpenChange: (open: boolean) => void;
  expectedTakeId?: string;
  onOpenUsage?: (target: RunTraceUsageTarget) => void | Promise<void>;
  onFocusEntity?: (entityId: string) => void | Promise<void>;
  onOpenConversation?: (target: RunTraceConversationTarget) => void | Promise<void>;
  isCurrent?: () => boolean;
};

export function RunTraceContent({ trace, disabled = false, onOpenUsage, onFocusEntity, onOpenConversation }: { trace: RunTrace; disabled?: boolean; onOpenUsage?: (target: RunTraceUsageTarget) => void; onFocusEntity?: (entityId: string) => void; onOpenConversation?: (target: RunTraceConversationTarget) => void }) {
  return <section className="run-trace-content" data-trace-run={trace.identity.runId}>
    <dl className="run-trace-facts"><div><dt>原任务</dt><dd><code>{trace.identity.runId}</code></dd></div><div><dt>当前状态</dt><dd>{mediaNames[trace.run.modality] ?? trace.run.modality} · {activityState[trace.run.state] ?? trace.run.state}</dd></div><div><dt>任务修订</dt><dd>{trace.run.revision}</dd></div></dl>
    {!trace.source.available && <p role="status">原来源已不可用或当前不可读取。保留原任务身份，不借用当前选中节点的内容。</p>}
    {trace.nodeConversation && <p className="run-trace-note">原话题 <code>{trace.nodeConversation.threadId}</code>，原轮次 <code>{trace.nodeConversation.turnId}</code>。</p>}
    {trace.nodeConversation && trace.source.available && trace.source.targets.length === 1 && onOpenConversation && <button type="button" disabled={disabled} onClick={() => onOpenConversation({ ...trace.nodeConversation!, targetObjectId: trace.source.targets[0].entityId })}>打开原会话</button>}
    {trace.production && <details className="run-trace-proof"><summary>原制作任务</summary><dl><div><dt>计划</dt><dd><code>{trace.production.planId}</code></dd></div><div><dt>制作运行</dt><dd><code>{trace.production.runId}</code></dd></div>{trace.production.taskId && <div><dt>任务</dt><dd><code>{trace.production.taskId}</code>{trace.production.generation && <> · 第{trace.production.generation}代</>}</dd></div>}</dl></details>}
    <h3>已核实的结果</h3>
    {!trace.outputs.length && <p role="status">尚无可核实的结果关联。任务完成不等于产物已登记，这里不会按名称或素材说明猜测。</p>}
    {trace.outputs.map(output => <article className="run-trace-output" key={output.takeId} data-trace-take={output.takeId} data-trace-asset={output.assetId}>
      <header><h4>{mediaNames[trace.run.modality] ?? '原'}结果</h4><span>{takeStates[output.status] ?? output.status}</span></header>
      <p className="run-trace-selection">{output.selected ? '当前节点采用此 Take' : '当前节点未采用此 Take'}。片段使用独立于节点采用。</p>
      <dl className="run-trace-facts"><div><dt>原 Take</dt><dd><code>{output.takeId}</code> · 修订 {output.takeRevision}</dd></div><div><dt>原 Asset</dt><dd><code>{output.assetId}</code></dd></div><div><dt>原件 SHA256</dt><dd><code>{output.sha256}</code></dd></div></dl>
      {onFocusEntity && <button type="button" disabled={disabled || !trace.source.available} onClick={() => onFocusEntity(output.entityId)}>定位原节点</button>}
      <details className="run-trace-proof"><summary>原登记与采用回执</summary><dl><div data-trace-command={output.registration.commandId}><dt>登记命令</dt><dd><code>{output.registration.commandId}</code><small>原事件 {output.registration.eventId}</small></dd></div>{output.adoption ? <div data-trace-adoption={output.adoption.commandId}><dt>可核采用命令</dt><dd><code>{output.adoption.commandId}</code><small>原事件 {output.adoption.eventId}</small></dd></div> : <div><dt>采用回执</dt><dd>当前没有可核实的采用命令关联。</dd></div>}</dl><p className="run-trace-note">回执证明原操作，当前采用与使用位置以本次服务端读取为准。</p></details>
      <h4>当前剪辑使用位置</h4>
      {!output.usages.length && <p className="run-trace-note">当前没有使用这个 Take 的媒体片段；不代表它从未被使用。</p>}
      <ul className="run-trace-usages">{output.usages.map(usage => <li key={usage.usageId} data-trace-usage={usage.usageId}><div><code>{usage.usageId}</code><small>时间线 {seconds(usage.startTick, usage.timebase)}，时长 {seconds(usage.durationTick, usage.timebase)}，修订 {usage.revision}</small></div>{onOpenUsage && <button type="button" disabled={disabled} onClick={() => onOpenUsage({ usageId: usage.usageId, takeId: usage.takeId, revision: usage.revision })}>定位这处剪辑</button>}</li>)}</ul>
    </article>)}
    {!!trace.omissions.length && <div className="run-trace-omissions"><h3>本次读取范围</h3><ul>{trace.omissions.map((reason, index) => <li key={index}>{reason}</li>)}</ul></div>}
  </section>;
}

export function RunTraceDialog({ open, scope, expectedTakeId, onOpenChange, onOpenUsage, onFocusEntity, onOpenConversation, isCurrent }: RunTraceDialogProps) {
  const session = useSyncExternalStore(subscribeSession, getSessionScope, getSessionScope);
  const key = scope ? `${runTraceScopeKey(scope)}:${expectedTakeId ?? ''}` : '', reader = useMemo(() => scope ? new RunTraceReader(scope, undefined, expectedTakeId) : null, [key, session.generation]); // eslint-disable-line react-hooks/exhaustive-deps
  const state = useSyncExternalStore(reader?.subscribe ?? (() => () => undefined), reader?.getSnapshot ?? (() => idle), reader?.getSnapshot ?? (() => idle));
  const [navigating, setNavigating] = useState(false), [navigationError, setNavigationError] = useState('');
  const owner = useRef({ open, key, generation: 0 }), currentRef = useRef(isCurrent), navigationLock = useRef<symbol | null>(null); currentRef.current = isCurrent;
  if (owner.current.open !== open || owner.current.key !== key) owner.current = { open, key, generation: owner.current.generation + 1 };
  const verified = !!scope && session.phase === 'active' && session.identity === `${scope.workspaceId}:${scope.actorId}`;
  const current = (generation: number, sessionGeneration: number, route: string) => owner.current.open && owner.current.key === key && owner.current.generation === generation && currentRef.current?.() !== false && getSessionScope().phase === 'active' && getSessionScope().generation === sessionGeneration && getSessionScope().identity === `${scope?.workspaceId}:${scope?.actorId}` && (typeof location === 'undefined' || location.hash === route);
  useEffect(() => {
    navigationLock.current = null; setNavigating(false); setNavigationError('');
    if (!reader || !open || !verified) { reader?.cancel(); return; }
    const generation = owner.current.generation, sessionGeneration = session.generation, route = typeof location === 'undefined' ? '' : location.hash;
    void reader.load(() => current(generation, sessionGeneration, route));
    return () => { owner.current.generation++; reader.cancel(); };
  }, [reader, open, verified, session.generation]); // eslint-disable-line react-hooks/exhaustive-deps
  const navigate = async (destination: RunTraceDestination, action: () => void | Promise<void>) => {
    if (!reader || !verified || navigationLock.current || !open) return;
    const generation = owner.current.generation, sessionGeneration = session.generation, route = typeof location === 'undefined' ? '' : location.hash;
    if (!current(generation, sessionGeneration, route)) return;
    const navigation = Symbol(); navigationLock.current = navigation; setNavigating(true); setNavigationError('');
    try { await followRunTraceLink(reader, destination, () => current(generation, sessionGeneration, route), action); } catch { if (current(generation, sessionGeneration, route)) setNavigationError('原位置未能核实，当前稿和剪辑保持。请重新读取原任务去向。'); }
    finally { if (navigationLock.current === navigation) { navigationLock.current = null; if (current(generation, sessionGeneration, route)) setNavigating(false); } }
  };
  const trace = open && verified && currentRef.current?.() !== false ? state.trace : null;
  return <Dialog open={open} onOpenChange={onOpenChange}><DialogContent className="run-trace-dialog canvas-surface" data-run-trace={scope?.runId}><DialogHeader><DialogTitle>原任务去向</DialogTitle><DialogDescription>只读核对原结果、当前采用与剪辑使用位置。打开和定位不会生成、采用或组接。</DialogDescription></DialogHeader><div className="run-trace-body" aria-busy={state.loading}>
    {!verified && <p role="status">当前账号或工程范围尚未核实，原任务关联已收起。</p>}
    {verified && state.loading && <p role="status">正在读取原任务去向…</p>}
    {verified && state.error && <p role="alert">{state.error}</p>}
    {navigationError && <p role="alert">{navigationError}</p>}
    {trace && expectedTakeId && <p className="run-trace-note">本次从候选 <code>{expectedTakeId}</code> 核对原任务产物。</p>}
    {trace && <RunTraceContent trace={trace} disabled={navigating} onOpenUsage={onOpenUsage ? target => { void navigate({ kind: 'usage', target }, () => onOpenUsage(target)); } : undefined} onFocusEntity={onFocusEntity ? entityId => { void navigate({ kind: 'entity', entityId }, () => onFocusEntity(entityId)); } : undefined} onOpenConversation={onOpenConversation ? target => { void navigate({ kind: 'conversation', target }, () => onOpenConversation(target)); } : undefined} />}
  </div><footer><button type="button" disabled={!verified || state.loading || navigating} onClick={() => { if (!reader || !verified) return; const generation = owner.current.generation, route = typeof location === 'undefined' ? '' : location.hash; void reader.load(() => current(generation, session.generation, route)); }}>重新读取原任务去向</button></footer></DialogContent></Dialog>;
}

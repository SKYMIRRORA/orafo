import { tabListKeyDown } from '@/lib/orafo/tab-keyboard';
import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import { useDraftPosition } from '@/lib/orafo/use-draft-position';
import { ConversationDraftStatus, type ConversationDraftStatusProps } from '@/components/canvas/conversation-draft-status';
import { ArrowUp, Brain, Check, ChevronLeft, Expand, ExternalLink, FileCheck2, GitFork, History, LoaderCircle, MessageSquare, Pause, Play, Plus, RefreshCw, Square, Trash2, Workflow, X } from 'lucide-react';
import { personalImageQuote, personalRunActive, personalRunLabels, personalTurnActive, personalTurnForkable, turnIdForReadSeq, type PersonalImageProposal, type PersonalRun, type PersonalRuntimeScope, type PersonalTurn } from '@/lib/orafo/personal-agent-runtime';
import {
  CONTINUOUS_SCROLL_PERSIST_DEBOUNCE_MS,
  continuousScrollPersistCopy,
  continuousScrollPersistDataAttr,
  continuousScrollPersistHonestyFromPlan,
  continuousScrollPersistHonestyFromResult,
  hardScrollDataSyncAttr,
  hardScrollTipCopy,
  measureTurnRelativeOffset,
  planContinuousScrollPersist,
  planHardScrollAutoSync,
  planRelativeOffsetRestore,
  planUnconditionalHardSync,
  relativeOffsetRestoreCopy,
  relativeOffsetRestoreDataSyncAttr,
  scheduleUnconditionalHardSyncWhenPresent,
  tipAheadOfLocal,
  unconditionalHardSyncAttemptKey,
  unconditionalHardSyncCopy,
  unconditionalHardSyncDataSyncAttr,
  type ContinuousScrollPersistHonesty,
} from '@/lib/orafo/personal-hard-scroll';
import { inspectionEventLabel } from '@/lib/orafo/sandbox-inspection';
import {
  assemblePersonalTrajectoryChildren,
  fetchRunAttempts,
  fetchRunEvents,
  mergeTrajectoryEvents,
  subscribeRunEvents,
  type TrajectoryAttempt,
  type TrajectoryRunEvent,
} from '@/lib/orafo/node-trajectory-harness';
import { turnMemoryNote } from '@/lib/orafo/personal-archive';
import { formatEventOccurrenceTime, EVENT_TIME_VS_READ_REFRESH_ATTR, resolveEventDisplayTime } from '@/lib/orafo/event-time-vs-read-refresh-honesty';
import { fetchPersonalMemoryPrefs, personalMemoryPrefsLoadErrorMessage, personalMemoryPrefsSaveErrorMessage, personalMemoryPrefsSurface, putPersonalMemoryPrefs, type PersonalMemoryPrefs } from '@/lib/orafo/personal-memory-prefs';
import { personalNodeForkDataAttr, personalNodeForkHonestyNote, personalNodeHardDeleteDataAttr, personalNodeHardDeleteHonestyNote } from '@/lib/orafo/personal-node-boundary';
import { deletionMarkerFullChainRefused, pendingDeletionMarkerHonesty } from '@/lib/orafo/personal-deletion-marker';
import { compileWorkSheet } from '@/lib/orafo/work-details';
import { syncImageMinimalTaskGraph } from '@/lib/orafo/minimal-task-graph';
import { resolveCreationP1FHandoffForChain, type CreationP1FHandoff } from '@/lib/orafo/creation-p1f-readonly-handoff';
import type { PersonalAgentRuntimeController } from '@/lib/orafo/use-personal-agent-runtime';
import { MemberConversationScope, type MemberScopeState } from '@/lib/orafo/member-conversation-scope';
import { nextCreationHandoffScope, pawFirstSendFailureMessage, type CreationHandoffScope } from '@/lib/orafo/home-studio-paw-handoff';
import {
  SCOPE_IDENTITY_DATA_ATTR,
  acknowledgeScopeFirstRequest,
  assertScopeFirstRequest,
  lockScopeIdentity,
  type ScopeIdentityKind,
  type ScopeIdentityLockState,
} from '@/lib/orafo/agent-scope-first-request-honesty';
import MemberTargetPicker from './member-target-picker';
import { XiaopaiAvatar } from './xiaopai-avatar';
import { SandboxInspection } from './sandbox-inspection';
import './personal-agent-workspace.css';
import { ResourceTags } from '../resource-tags';

export type PersonalAgentWorkspaceProps = {
  controller: PersonalAgentRuntimeController; projects: { id: string; title: string }[];
  projectsReady?: boolean;
  namespace?: string | null;
  inspectionRequest?: number;
  name?: string;
  member?: { personaId: string; title: string };
  sendingUnavailable?: boolean;
  context?: PersonalRuntimeScope; compact?: boolean;
  beforeSend?: (scope?: PersonalRuntimeScope) => Promise<void>;
  onMemoryIntent?: (text: string, scope?: PersonalRuntimeScope) => boolean;
  draft?: string; onDraftChange?: (value: string) => void; draftStatus?: ConversationDraftStatusProps;
  onDraftSubmit?: (text: string) => () => void;
  onExpand?: () => void;
  onOpenProject?: (projectId: string) => void; onClose?: () => void; onSettings?: () => void;
};
const deliveryLabels: Record<PersonalImageProposal['deliveryState'], string> = {
  waiting_approval: '等待你审阅', producing: '图片制作中', candidate_ready: '候选已准备好', failed: '图片制作未完成',
  unknown: '图片结果待核对', cancelled: '图片制作已停止', rejected: '已保留原内容',
};
function proposalStatus(proposal: PersonalImageProposal) {
  const child = proposal.childRun;
  if (child?.control === 'cancel' && personalRunActive(child)) return '正在停止后续制作';
  const waiting: Record<string, string> = { paused: '图片制作已暂停', pausing: '正在暂停后续制作', waiting_input: '图片制作等待补充', waiting_approval: '图片制作等待审阅', cancel_requested: '正在停止后续制作' };
  return waiting[child?.state ?? ''] ?? deliveryLabels[proposal.deliveryState] ?? '请重新核对提案';
}
function time(value?: string) {
  // A22-N05: never fill missing occurredAt from Date.now / refresh clock.
  return formatEventOccurrenceTime(value ?? '');
}
function eventLabel(type: string) {
  const known: Record<string, string> = {
    'run.created': '请求已接收', 'run.accepted': '请求已接收', 'run.started': '开始处理', 'run.queued': '进入处理队列', 'run.state_changed': '原运行进度已更新',
    'run.succeeded': '本轮处理完成', 'run.failed': '本轮未完成', 'run.cancelled': '已停止后续处理',
    'run.paused': '执行已暂停', 'run.resumed': '继续处理', 'tool.started': '开始读取或处理资料',
    'tool.completed': '这一步已完成', 'tool.succeeded': '这一步已完成', 'tool.failed': '这一步需要处理',
    'step.started': '开始下一步', 'step.completed': '这一步已完成', 'personal.context.bound': '核对本步使用依据',
    'attempt.intent_saved': '本步请求与原编号已保存', 'attempt.succeeded': '模型或制作通道已返回结果', 'attempt.failed': '本步未完成，回执已保留', 'attempt.unknown': '本步结果尚待核对',
    'input.received': '已收到你的执行指令', 'input.applied': '执行指令已生效', 'input.rejected': '执行指令未生效', 'personal.image.proposed': '单张图片提案已保存，等待审阅',
  };
  return known[type] ?? (/tool/i.test(type) ? '工具执行记录' : /approval/i.test(type) ? '审阅记录' : /context|memory/i.test(type) ? '读取依据记录' : '任务状态已更新');
}
function eventEvidence(event: { eventType: string; payload?: unknown }) {
  if (event.eventType !== 'personal.context.bound' || !event.payload || typeof event.payload !== 'object') return '';
  const value = event.payload as Record<string, unknown>;
  const entries = value.memorySources && typeof value.memorySources === 'object' && !Array.isArray(value.memorySources) ? Object.entries(value.memorySources) : [];
  const memories = entries.filter((entry): entry is [string, number] => /^[0-9a-f-]{36}$/i.test(entry[0]) && Number.isSafeInteger(entry[1])).map(([id, revision]) => `${id.slice(0, 8)} · 版本 ${revision}`);
  return value.memoryEnabled === false ? '本步未读取个人资料和记忆。' : `个人资料版本 ${Number.isSafeInteger(value.profileRevision) ? value.profileRevision : '待核对'}；${memories.length ? `已读记忆 ${memories.join('、')}` : '尚未读取长期记忆'}${Array.isArray(value.excluded) && value.excluded.length ? `；已排除 ${value.excluded.length} 条撤回的历史来源` : ''}。`;
}

function RunControls({ run, turnId, controller, child }: { run: PersonalRun; turnId: string; controller: PersonalAgentRuntimeController; child?: boolean }) {
  const pending = controller.pendingRunIds.includes(run.id);
  const invoke = (kind: 'pause' | 'resume' | 'cancel') => void controller.controlRun(turnId, kind, child ? run.id : undefined).catch(() => undefined);
  const active = personalRunActive(run), paused = run.state === 'paused' && run.control !== 'cancel';
  const exhausted = paused && /MAX_STEPS_REACHED|BUDGET_BLOCKED/u.test(run.reason ?? '');
  return <div className="paw-run-actions">
    {active && run.control !== 'cancel' && !['pausing', 'cancel_requested'].includes(run.state) && <button type="button" disabled={controller.working || pending} onClick={() => invoke('pause')}><Pause size={13} />暂停后续</button>}
    {paused && !exhausted && <button type="button" disabled={controller.working || pending} onClick={() => invoke('resume')}><Play size={13} />继续</button>}
    {run.state === 'interrupted' && run.control !== 'cancel' && <button type="button" disabled={controller.working || pending} onClick={() => invoke('resume')}><Play size={13} />继续同一运行</button>}
    {exhausted && <p className="paw-subtle">本轮已到步骤或预算上限。停止原轮后，可明确提出后续请求。</p>}
    {(active || paused || ['waiting_input', 'waiting_approval', 'waiting_external', 'interrupted'].includes(run.state)) && <button type="button" disabled={controller.working || run.state === 'cancel_requested' || run.control === 'cancel'} onClick={() => invoke('cancel')}><Square size={12} />停止后续</button>}
    {['waiting_external', 'interrupted', 'failed'].includes(run.state) && <button type="button" disabled={controller.refreshing} onClick={() => void controller.refresh()}><RefreshCw size={13} />核对原运行</button>}
  </div>;
}

function ImageProposal({ proposal, turn, controller, onOpenProject, projectTitle }: {
  proposal: PersonalImageProposal; turn: PersonalTurn; controller: PersonalAgentRuntimeController;
  onOpenProject?: (projectId: string) => void; projectTitle: string;
}) {
  const assetRefs = proposal.artifactRefs.filter(ref => /^asset:[0-9a-f-]{36}$/i.test(ref));
  const quote = personalImageQuote(proposal);
  const awaitingReceipt = controller.unknownSubmission?.kind === 'proposal' && controller.unknownSubmission.proposalId === proposal.id;
  const readyToConfirm = turn.run.state === 'succeeded' && !turn.run.control && !!quote && !awaitingReceipt;
  return <section className={`paw-proposal is-${proposal.deliveryState}`} aria-label="图片制作提案">
    <div className="paw-proposal-head"><span><Workflow size={14} />制作 1 张图片</span><small>{proposalStatus(proposal)}</small></div>
    <p className="paw-proposal-target">{projectTitle} · {proposal.targetTitle || `指定卡片 ${proposal.targetObjectId.slice(0, 8)}`} · {proposal.size}</p>
    <p className="paw-proposal-prompt">{proposal.prompt}</p>
    {quote && <dl className="paw-proposal-quote" role="group" aria-label="本次图片费用"><div><dt>模型</dt><dd>{proposal.model}</dd></div><div><dt>数量与尺寸</dt><dd>{proposal.count} 张 · {proposal.size}</dd></div><div><dt>本次冻结</dt><dd><strong>{quote.credits} 积分</strong></dd></div><div><dt>价目版本</dt><dd>{quote.version}</dd></div></dl>}
    {proposal.state === 'pending' && <><p className="paw-subtle">{!quote ? '原提案没有完整报价，暂不能确认。请保留原内容，重新提出图片请求。' : awaitingReceipt ? '原审批回执还需核对。请重新读取原提案，不会再次提交或制作。' : '确认后冻结积分，制作 1 张候选，不自动采用。未派发失败释放冻结；结果未知保留原请求核对。'}{turn.run.state !== 'succeeded' && '请先等本轮答复完成；已停止的原轮需重新提出请求。'}</p><div className="paw-proposal-actions"><button className="paw-primary" type="button" disabled={controller.working || !readyToConfirm} onClick={() => void controller.reviewProposal(turn.id, proposal.id, 'confirm').catch(() => undefined)}>{quote ? `确认制作 1 张 · 冻结 ${quote.credits} 积分` : '报价未就绪'}</button><button type="button" disabled={controller.working || awaitingReceipt} onClick={() => void controller.reviewProposal(turn.id, proposal.id, 'reject').catch(() => undefined)}>保留原内容</button></div></>}
    {proposal.deliveryState === 'candidate_ready' && <div className="paw-candidates">{assetRefs.map(ref => <a key={ref} href={`/api/v1/assets/${ref.slice(6)}/file`} target="_blank" rel="noreferrer" aria-label="预览图片候选"><img src={`/api/v1/assets/${ref.slice(6)}/file`} alt="本次生成的图片候选" loading="lazy" /></a>)}<p>候选已保存，尚未采用。</p></div>}
    {proposal.childRun && <RunControls run={proposal.childRun} turnId={turn.id} controller={controller} child />}
    {(proposal.deliveryState === 'failed' || proposal.deliveryState === 'unknown' && (!proposal.childRun || ['waiting_external', 'interrupted'].includes(proposal.childRun.state))) && <p className="paw-subtle">保留原请求与结果记录，重新读取可核对当前状态。</p>}
    {onOpenProject && proposal.state !== 'pending' && <button type="button" className="paw-project-link" onClick={() => onOpenProject(proposal.projectId)}><ExternalLink size={13} />在原项目查看</button>}
  </section>;
}

function WorkSheetNote({ text, chainId }: { text: string; chainId?: string }) {
  const sheet = compileWorkSheet(text);
  const quiet = sheet.kind === 'discuss' && sheet.locked.length === 0 && sheet.ask.length === 0;
  const [graphHonesty, setGraphHonesty] = useState<string | null>(null);
  const [p1fHandoff, setP1fHandoff] = useState<CreationP1FHandoff | null>(null);
  // A20-N03: image work type only — persist minimal task graph with original IDs; never dispatch.
  useEffect(() => {
    if (!chainId) {
      setGraphHonesty(null);
      return;
    }
    const result = syncImageMinimalTaskGraph({ chainId, sheet, inputText: text });
    if (result.status === 'persist_failed' || result.status === 'corrupt' || result.status === 'invalid') {
      setGraphHonesty(result.message);
      return;
    }
    setGraphHonesty(null);
  }, [chainId, text, sheet.kind]);
  // A21-N04: read-only P1-F handoff — only when explicit association exists; never guess-match chainId; no decisions.
  useEffect(() => {
    if (!chainId) {
      setP1fHandoff(null);
      return;
    }
    setP1fHandoff(resolveCreationP1FHandoffForChain(chainId));
  }, [chainId]);
  return <section className={`paw-sheet${quiet ? ' is-quiet' : ''}`} aria-label="这一轮的工作细节">
    <p className="paw-sheet-outcome">{sheet.outcome}</p>
    {sheet.locked.map((item) => <p key={`${item.label}-${item.value}`}><span>{item.label}</span>{item.value}</p>)}
    {sheet.ask.map((item) => <p key={item.label} className="is-ask"><span>先问</span>{item.value}</p>)}
    {sheet.defaults.map((item) => <p key={item.label}><span>{item.label}</span>{item.value}</p>)}
    <p className="paw-sheet-next">{sheet.next}</p>
    {!quiet && <ul>{sheet.checks.map((item) => <li key={item}>{item}</li>)}</ul>}
    {graphHonesty && <p className="paw-subtle" role="status">{graphHonesty}</p>}
    {p1fHandoff?.kind === 'linked' && <p className="paw-subtle" data-p1f-handoff="linked"><a className="paw-project-link" href={p1fHandoff.href}><ExternalLink size={13} />在项目任务中查看（只读交接）</a>{p1fHandoff.resultRef ? <span> · resultRef={p1fHandoff.resultRef}</span> : null}</p>}
    {p1fHandoff?.kind === 'not-wired' && <p className="paw-subtle" role="status" data-p1f-handoff="not-wired">{p1fHandoff.message}</p>}
  </section>;
}

function Turn({ turn, controller, projects, taskView, onOpenProject, member }: {
  turn: PersonalTurn; controller: PersonalAgentRuntimeController; projects: { id: string; title: string }[];
  taskView: boolean; onOpenProject?: (projectId: string) => void; member?: PersonalAgentWorkspaceProps['member'];
}) {
  const [detailsOpen, setDetailsOpen] = useState(false);
  const [attempts, setAttempts] = useState<TrajectoryAttempt[]>([]);
  const [liveEvents, setLiveEvents] = useState<TrajectoryRunEvent[]>([]);
  const [liveStatus, setLiveStatus] = useState<'connecting' | 'open' | 'reconnecting' | 'closed' | null>(null);
  const projectId = turn.run.personalAgent?.projectId || turn.run.scope.projectId;
  const projectTitle = projects.find(project => project.id === projectId)?.title || (projectId ? '原项目' : '工作室');
  const active = personalTurnActive(turn);
  const storedEvents = controller.events[turn.run.id] ?? [];
  const events: TrajectoryRunEvent[] = mergeTrajectoryEvents(
    storedEvents.map(event => ({
      eventId: event.eventId,
      eventType: event.eventType,
      runId: event.runId,
      seq: event.seq,
      occurredAt: event.occurredAt,
      payload: event.payload,
    })),
    liveEvents,
  );
  const enrichOpen = Boolean(taskView && (detailsOpen || active));
  useEffect(() => {
    if (!enrichOpen) return;
    const runId = turn.run.id;
    let cancelled = false;
    void Promise.allSettled([fetchRunAttempts(runId), fetchRunEvents(runId)]).then(([attemptsResult, eventsResult]) => {
      if (cancelled) return;
      if (attemptsResult.status === 'fulfilled') setAttempts(attemptsResult.value);
      if (eventsResult.status === 'fulfilled') {
        setLiveEvents(prev => mergeTrajectoryEvents(prev, eventsResult.value));
      }
      void controller.loadEvents(runId).catch(() => undefined);
    });
    return () => {
      cancelled = true;
    };
  }, [enrichOpen, turn.run.id, controller]);
  useEffect(() => {
    if (!enrichOpen) {
      setLiveStatus(null);
      return;
    }
    const runId = turn.run.id;
    const after = Math.max(
      0,
      ...events.map(event => event.seq),
      ...liveEvents.map(event => event.seq),
    );
    return subscribeRunEvents(runId, {
      after,
      onStatus: status => setLiveStatus(status),
      onEvents: batch => {
        setLiveEvents(prev => mergeTrajectoryEvents(prev, batch));
        void fetchRunAttempts(runId).then(setAttempts).catch(() => undefined);
      },
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- resume cursor from latest known seq at subscribe time
  }, [enrichOpen, turn.run.id]);
  const delivered = turn.proposals.find(proposal => proposal.deliveryState === 'producing' || proposal.deliveryState === 'unknown' || proposal.deliveryState === 'waiting_approval') ?? turn.proposals.at(-1);
  const statusLabel = delivered ? proposalStatus(delivered) : turn.run.control === 'cancel' && personalRunActive(turn.run) ? '正在停止' : personalRunLabels[turn.run.state] ?? '状态待核对';
  const trajectoryChildren = assemblePersonalTrajectoryChildren({
    turnId: turn.id,
    step: turn.run.step,
    state: turn.run.state,
    stateLabel: delivered ? proposalStatus(delivered) : turn.run.control === 'cancel' && personalRunActive(turn.run) ? '正在停止' : personalRunLabels[turn.run.state] ?? '状态待核对',
    reason: turn.run.reason,
    attempts,
    events,
  });
  return <article data-turn-id={turn.id} className={`paw-turn${taskView ? ' is-task' : ''}`} aria-label="智能体请求">
    <div className="paw-turn-meta"><span>{projectTitle}{turn.run.personalAgent?.targetObjectId || turn.run.scope.objectIds?.length ? ' · 指定对象' : ''}</span><time dateTime={turn.createdAt}>{time(turn.createdAt)}</time></div>
    <div className="paw-user-message">{turn.text}</div>
    {!member && <WorkSheetNote text={turn.text} chainId={turn.id} />}
    <div className="paw-reply">
      <div className="paw-task-status" role={active ? 'status' : undefined}>{active ? <LoaderCircle className="paw-spin" size={14} /> : (delivered?.deliveryState === 'candidate_ready' || !delivered && turn.run.state === 'succeeded') ? <Check size={14} /> : <span className="paw-state-dot" />}<span>{statusLabel}</span>{turn.run.step ? <small>执行步骤 {turn.run.step}</small> : null}</div>
      {taskView && liveStatus && liveStatus !== 'closed' && <span className="paw-trajectory-live" data-live={liveStatus} aria-label="实时事件流">live {liveStatus}</span>}
      {taskView && trajectoryChildren.length > 0 && <ul className="paw-trajectory-children" aria-label="步骤与工具轨迹">{trajectoryChildren.map(child => <li key={child.key} data-child-kind={child.kind}><strong>{child.title}</strong><span>{child.summary}</span>{child.statusLabel && <em>{child.statusLabel}</em>}{child.error && <em className="is-error">{child.error}</em>}</li>)}</ul>}
      {member && turn.run.personalAgent?.memberDefinitionRef && <p className="paw-subtle">本轮使用配置 v{turn.run.personalAgent.memberDefinitionRef.revision}{turn.run.personalAgent.memberPolicy ? `，最多 ${turn.run.personalAgent.memberPolicy.maxSteps} 步` : ''}。</p>}
      {turn.run.result?.text && <p className="paw-reply-text">{turn.run.result.text}</p>}
      {!turn.run.result?.text && ['queued', 'running'].includes(turn.run.state) && <p className="paw-subtle">正在整理上下文并处理请求，离开页面后仍可回来看进度。</p>}
      {turn.run.state === 'waiting_external' && <p className="paw-subtle">请求已发出，结果尚未核实。先查询原运行。</p>}
      {turn.run.state === 'interrupted' && <p className="paw-subtle">执行已中断。可以继续同一运行；已经发出的请求只核对，不会再发一次。</p>}
      {turn.run.state === 'failed' && <p className="paw-subtle">这轮没有完成。原请求和已返回的结果保留在这里。</p>}
      <RunControls run={turn.run} turnId={turn.id} controller={controller} />
      {controller.pendingRunIds.includes(turn.run.id) && <p className="paw-subtle" role="status">正在核对原操作回执，执行状态以服务端为准。</p>}
      {turn.proposals.map(proposal => <ImageProposal key={proposal.id} proposal={proposal} turn={turn} controller={controller} projectTitle={projects.find(project => project.id === proposal.projectId)?.title || '原项目'} onOpenProject={onOpenProject} />)}
      <button type="button" className="paw-details-toggle" aria-expanded={detailsOpen} onClick={() => { setDetailsOpen(open => !open); if (!detailsOpen) void controller.loadEvents(turn.run.id); }}>{detailsOpen ? '收起执行经过' : '查看执行经过'}</button>
      {detailsOpen && <div className="paw-execution"><p>来自原运行的执行记录</p>{trajectoryChildren.some(child => child.kind === 'event' || child.kind === 'tool' || child.kind === 'attempt') ? <ul className="paw-trajectory-children" aria-label="步骤与工具轨迹">{trajectoryChildren.map(child => <li key={child.key} data-child-kind={child.kind}><strong>{child.title}</strong><span>{child.summary}</span>{child.statusLabel && <em>{child.statusLabel}</em>}{child.error && <em className="is-error">{child.error}</em>}</li>)}</ul> : events.length ? <ol>{events.map(event => <li key={event.seq}><span>{inspectionEventLabel(event) ?? eventLabel(event.eventType)}{eventEvidence(event) && <small className="paw-evidence">{eventEvidence(event)}</small>}</span><time {...{ [EVENT_TIME_VS_READ_REFRESH_ATTR]: resolveEventDisplayTime({ occurredAt: event.occurredAt ?? '', displayFieldName: 'occurredAt' }).dataState }}>{time(event.occurredAt ?? '')}</time></li>)}</ol> : <p className="paw-subtle">暂时没有更多记录，可重新读取。</p>}<button type="button" onClick={() => void controller.loadEvents(turn.run.id)}><RefreshCw size={12} />读取最新经过</button></div>}
      {!member && personalTurnForkable(turn) && <div className="paw-run-actions"><button type="button" className="paw-fork" aria-label="从此处另开对话" disabled={controller.working || controller.loading} onClick={() => void controller.forkConversation(turn.id).catch(() => undefined)}><GitFork size={12} />从此处另开对话</button></div>}

    </div>
  </article>;
}

export function PersonalAgentWorkspace({ controller, projects, projectsReady = true, namespace = null, inspectionRequest = 0, name = '小拍', member, sendingUnavailable = false, context, compact = false, beforeSend, onMemoryIntent, draft, onDraftChange, draftStatus, onDraftSubmit, onExpand, onOpenProject, onClose, onSettings }: PersonalAgentWorkspaceProps) {
  const root=useRef<HTMLElement>(null);
  const positionError=useDraftPosition([namespace||'inactive','personal',controller.currentConversationId||'new'],root,!!namespace&&!controller.loading);
  const panelId = useId();
  const [tab, setTab] = useState<'chat' | 'tasks'>('chat');
  const [inspectionOpen, setInspectionOpen] = useState(false);
  const [historyOpen, setHistoryOpen] = useState(() => !compact && typeof window !== 'undefined' && window.innerWidth > 760);
  const [pendingDeleteId, setPendingDeleteId] = useState<string | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [search, setSearch] = useState('');
  const [localInput, setLocalInput] = useState('');
  const input = draft ?? localInput;
  const inputRef = useRef(input); inputRef.current = input;
  const setInput = (value: string | ((previous: string) => string)) => {
    const next = typeof value === 'function' ? value(inputRef.current) : value;
    inputRef.current = next;
    if (onDraftChange) onDraftChange(next); else setLocalInput(next);
  };
  const [chosenScope, setChosenScope] = useState<PersonalRuntimeScope | undefined>(() => context ? { ...context } : undefined);
  const studioContextRef = useRef<CreationHandoffScope | undefined>(context ? { ...context } : undefined);
  useEffect(() => {
    if (member) { studioContextRef.current = context ? { ...context } : undefined; return; }
    const prior = studioContextRef.current;
    const next = context ? { ...context } : undefined;
    studioContextRef.current = next;
    setChosenScope(previous => nextCreationHandoffScope({ previousChosen: previous, priorStudio: prior, nextStudio: next }) as PersonalRuntimeScope | undefined);
  }, [member, context?.projectId, context?.branchId, context?.targetObjectId]);
  const memberScope = useRef<MemberConversationScope | null>(null);
  if (!memberScope.current && member) memberScope.current = new MemberConversationScope(member.personaId);
  const [memberRange, setMemberRange] = useState<MemberScopeState>({ conversationId: null, ready: !member });
  const [memberTargetError, setMemberTargetError] = useState<string | null>(null);
  /** A20-N02: scope	o first-request identity lock (config lock ≠ execution auth). */
  const scopeIdentityLockRef = useRef<ScopeIdentityLockState | null>(null);
  const [scopeIdentityKind, setScopeIdentityKind] = useState<ScopeIdentityKind | null>(null);
  const resolveComposeProfileRevision = (): number => {
    const turns = controller.detail?.turns ?? [];
    for (let i = turns.length - 1; i >= 0; i -= 1) {
      const rev = turns[i]?.run?.personalAgent?.profileRevision;
      if (typeof rev === 'number' && Number.isSafeInteger(rev) && rev >= 0) return rev;
    }
    // Align with harness Go zero when profile material not yet bound — not inventing a project.
    return 0;
  };
  const lockChosenScopeIdentity = (scope?: PersonalRuntimeScope) => {
    const gate = lockScopeIdentity({
      scope: scope ?? null,
      profileRevision: resolveComposeProfileRevision(),
      memberPersonaId: member?.personaId,
    });
    scopeIdentityLockRef.current = gate.lock;
    setScopeIdentityKind(gate.dataKind);
    return gate;
  };
  const chooseScope = (scope?: PersonalRuntimeScope) => {
    setChosenScope(scope); setMemberTargetError(null);
    lockChosenScopeIdentity(scope);
    if (member && memberScope.current) setMemberRange(memberScope.current.choose(controller.currentConversationId, scope));
  };
  useEffect(() => {
    if (!member || !memberScope.current) return;
    const next = memberScope.current.restore({ conversationId: controller.currentConversationId, detail: controller.detail, loading: controller.loading, working: controller.working, projectsReady, projectIds: projects.map(project => project.id) });
    setMemberRange(next);
    setChosenScope(previous => previous?.projectId === next.scope?.projectId && previous?.branchId === next.scope?.branchId && previous?.targetObjectId === next.scope?.targetObjectId ? previous : next.scope);
  }, [member?.personaId, controller.currentConversationId, controller.detail, controller.loading, controller.working, projects, projectsReady]);
  useEffect(() => { if (inspectionRequest > 0) { setTab('tasks'); setInspectionOpen(true); if (context) setChosenScope({ ...context }); } }, [inspectionRequest]);
  useEffect(() => {
    if (!namespace || member) return;
    try {
      const saved = JSON.parse(localStorage.getItem(`orafo:inspection-view:v1:${namespace}`) || 'null');
      if (saved && projects.some(project => project.id === saved.projectId)) {
        if (!context) setChosenScope({ projectId: saved.projectId, ...(typeof saved.branchId === 'string' ? { branchId: saved.branchId } : {}) });
        if (saved.open) { setTab('tasks'); setInspectionOpen(true); }
      }
    } catch { /* Server history can still be opened by selecting its project. */ }
  }, [namespace, member?.personaId]);
  useEffect(() => {
    if (!namespace || !chosenScope?.projectId || !inspectionOpen) return;
    try { localStorage.setItem(`orafo:inspection-view:v1:${namespace}`, JSON.stringify({ projectId: chosenScope.projectId, branchId: chosenScope.branchId, open: tab === 'tasks' })); } catch { /* View preferences are optional. */ }
  }, [namespace, chosenScope?.projectId, chosenScope?.branchId, tab, inspectionOpen]);
  const scopeId = chosenScope?.projectId ?? '';
  const [preparing, setPreparing] = useState(false);
  const preparingRef = useRef(false);
  const [useMemories, setUseMemories] = useState(!member);
  const [memoryPrefs, setMemoryPrefs] = useState<PersonalMemoryPrefs | null>(null);
  const [memoryPrefsLoading, setMemoryPrefsLoading] = useState(!member);
  const [memoryPrefsSaving, setMemoryPrefsSaving] = useState(false);
  const [memoryPrefsError, setMemoryPrefsError] = useState('');
  useEffect(() => {
    if (member) { setMemoryPrefsLoading(false); setMemoryPrefs(null); setMemoryPrefsError(''); return; }
    let cancelled = false;
    setMemoryPrefsLoading(true);
    void fetchPersonalMemoryPrefs()
      .then(prefs => { if (cancelled) return; setMemoryPrefs(prefs); setUseMemories(prefs.personalMemoryEnabled); setMemoryPrefsError(''); })
      .catch(error => { if (cancelled) return; setMemoryPrefs(null); setMemoryPrefsError(personalMemoryPrefsLoadErrorMessage(error)); })
      .finally(() => { if (!cancelled) setMemoryPrefsLoading(false); });
    return () => { cancelled = true; };
  }, [member]);
  const togglePersonalMemory = async (enabled: boolean) => {
    if (member || memoryPrefsLoading || memoryPrefsSaving) return;
    const expected = memoryPrefs?.revision ?? 0;
    setMemoryPrefsSaving(true); setMemoryPrefsError('');
    try {
      const saved = await putPersonalMemoryPrefs(expected, enabled);
      setMemoryPrefs(saved); setUseMemories(saved.personalMemoryEnabled);
    } catch (error) {
      setMemoryPrefsError(personalMemoryPrefsSaveErrorMessage(error));
      // Do not flip local checkbox on failure — no fake green local-only.
      if (memoryPrefs) setUseMemories(memoryPrefs.personalMemoryEnabled);
    } finally { setMemoryPrefsSaving(false); }
  };
  const memoryPrefsKind = personalMemoryPrefsSurface({ loading: memoryPrefsLoading, saving: memoryPrefsSaving, prefs: memoryPrefs, loadError: memoryPrefsError, saveError: memoryPrefsError.includes('没有保存') || memoryPrefsError.includes('另一处') || memoryPrefsError.includes('不能修改') ? memoryPrefsError : undefined });
  const [localNotice, setLocalNotice] = useState('');
  const scroll = useRef<HTMLDivElement>(null);
  const viewedConversation = useRef<string | undefined>(undefined);
  const followLatest = useRef(true);
  const olderReadAnchor = useRef<{ conversationId: string; height: number; top: number; firstTurnId?: string; tab: 'chat' | 'tasks' } | null>(null);
  const hardScrollAttempted = useRef<string | null>(null);
  const [hardScrollStatus, setHardScrollStatus] = useState<'soft' | 'armed' | 'awaiting' | 'applied'>('soft');
  const relativeOffsetRestoreAttempted = useRef<string | null>(null);
  const [relativeOffsetRestoreStatus, setRelativeOffsetRestoreStatus] = useState<'soft' | 'armed' | 'awaiting' | 'applied'>('soft');
  const unconditionalHardSyncAttempted = useRef<string | null>(null);
  const [unconditionalHardSyncStatus, setUnconditionalHardSyncStatus] = useState<'soft' | 'armed' | 'awaiting' | 'applied'>('soft');
  const continuousScrollPersistTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [continuousScrollPersistHonesty, setContinuousScrollPersistHonesty] = useState<ContinuousScrollPersistHonesty>('empty');
  const field = useRef<HTMLTextAreaElement>(null);
  const currentContext = useRef(context); currentContext.current = context;
  const turns = controller.detail?.turns ?? [];
  const active = turns.some(personalTurnActive);
  const unknown = controller.unknownSubmission?.conversationId === controller.currentConversationId;
  const memberRangeUnresolved = !!member && (!memberRange.ready || memberRange.conversationId !== controller.currentConversationId || !!memberRange.error);
  const disabled = sendingUnavailable || memberRangeUnresolved || !!memberTargetError || preparing || controller.working || controller.loading || controller.accessRevoked || active || unknown || controller.pendingRunIds.length > 0 || !!draftStatus?.server && !draftStatus.server.canSubmit;
  const reread = () => { void (controller.accessRevoked ? controller.initialize() : controller.refresh()); };
  const currentTitle = controller.detail?.conversation.title || '新的对话';
  const histories = controller.conversations;
  useLayoutEffect(() => {
    const anchor = olderReadAnchor.current, element = scroll.current;
    if (!anchor || !element) return;
    if (anchor.conversationId !== controller.currentConversationId || anchor.tab !== tab) { olderReadAnchor.current = null; return; }
    if (controller.loadingOlderTurns) return;
    if (tab === 'chat' && anchor.firstTurnId !== turns[0]?.id) element.scrollTop = anchor.top + element.scrollHeight - anchor.height;
    olderReadAnchor.current = null;
  }, [controller.currentConversationId, controller.loadingOlderTurns, turns[0]?.id, turns.length, tab]);
  const loadOlder = () => {
    const element = scroll.current;
    if (!element || !controller.currentConversationId || controller.loadingOlderTurns) return;
    followLatest.current = false;
    olderReadAnchor.current = { conversationId: controller.currentConversationId, height: element.scrollHeight, top: element.scrollTop, firstTurnId: turns[0]?.id, tab };
    void controller.loadOlderTurns();
  };
  useEffect(() => {
    const element = scroll.current;
    if (!element) return;
    const conversationId = controller.detail?.conversation.id;
    if (conversationId && viewedConversation.current !== conversationId) {
      viewedConversation.current = conversationId;
      hardScrollAttempted.current = null;
      setHardScrollStatus('soft');
      relativeOffsetRestoreAttempted.current = null;
      setRelativeOffsetRestoreStatus('soft');
      unconditionalHardSyncAttempted.current = null;
      setUnconditionalHardSyncStatus('soft');
      setContinuousScrollPersistHonesty('empty');
      // Batch N: unconditional open-path planner decides first paint (tip-ahead OR relative-offset).
      const openPlan = planUnconditionalHardSync({
        conversationId,
        tipLastReadSeq: controller.readTip?.lastReadSeq,
        localLastReadSeq: controller.readState?.lastReadSeq,
        anchorItemId: controller.readState?.anchorItemId,
        relativeOffset: controller.readState?.relativeOffset,
        turns,
      });
      followLatest.current = !(openPlan.shouldAttempt || openPlan.reason === 'awaiting_element');
    }
    // Reopening a conversation and submitting a new request follows its latest
    // result. A reader who scrolls back keeps their own position during polling.
    // Batch L restore path keeps followLatest false until applied/skipped.
    if (followLatest.current) element.scrollTo({ top: tab === 'tasks' ? 0 : element.scrollHeight });
  }, [controller.detail?.conversation.id, turns.length, turns.at(-1)?.run.updatedAt, tab, controller.readTip?.lastReadSeq, controller.readState?.lastReadSeq, controller.readState?.anchorItemId, controller.readState?.relativeOffset]);

  // Batch N: unconditional open-path hard sync (tip-ahead OR relative-offset) — when-present only; tip-ahead boundary honest.
  useEffect(() => {
    if (tab !== 'chat' || member || controller.loading || !controller.currentConversationId) return;
    const plan = planUnconditionalHardSync({
      tipLastReadSeq: controller.readTip?.lastReadSeq,
      localLastReadSeq: controller.readState?.lastReadSeq,
      anchorItemId: controller.readState?.anchorItemId,
      relativeOffset: controller.readState?.relativeOffset,
      turns,
    });
    if (plan.path === 'tip-ahead') {
      setRelativeOffsetRestoreStatus('soft');
    } else if (plan.path === 'relative-offset') {
      setHardScrollStatus('soft');
    } else {
      setHardScrollStatus('soft');
      setRelativeOffsetRestoreStatus('soft');
    }
    if (plan.reason === 'awaiting_element') {
      setUnconditionalHardSyncStatus('awaiting');
      if (plan.path === 'tip-ahead') setHardScrollStatus('awaiting');
      if (plan.path === 'relative-offset') setRelativeOffsetRestoreStatus('awaiting');
      followLatest.current = false;
      return;
    }
    if (!plan.shouldAttempt || !plan.turnId) {
      setUnconditionalHardSyncStatus('soft');
      return;
    }
    const key = unconditionalHardSyncAttemptKey(plan);
    if (unconditionalHardSyncAttempted.current === key) return;
    setUnconditionalHardSyncStatus('armed');
    if (plan.path === 'tip-ahead') {
      hardScrollAttempted.current = key;
      setHardScrollStatus('armed');
    } else {
      relativeOffsetRestoreAttempted.current = key;
      setRelativeOffsetRestoreStatus('armed');
    }
    followLatest.current = false;
    return scheduleUnconditionalHardSyncWhenPresent(() => scroll.current, plan, result => {
      if (result === 'scrolled') {
        unconditionalHardSyncAttempted.current = key;
        setUnconditionalHardSyncStatus('applied');
        followLatest.current = false;
        if (plan.path === 'tip-ahead') {
          hardScrollAttempted.current = key;
          setHardScrollStatus('applied');
        } else {
          relativeOffsetRestoreAttempted.current = key;
          setRelativeOffsetRestoreStatus('applied');
          const measured = measureTurnRelativeOffset(scroll.current, plan.turnId);
          void controller.reportReadThrough(plan.turnId!, measured);
        }
      } else if (result === 'element_missing') {
        setUnconditionalHardSyncStatus('awaiting');
        if (plan.path === 'tip-ahead') setHardScrollStatus('awaiting');
        else setRelativeOffsetRestoreStatus('awaiting');
      }
    });
  }, [tab, member, controller.loading, controller.currentConversationId, controller.readTip?.lastReadSeq, controller.readState?.lastReadSeq, controller.readState?.anchorItemId, controller.readState?.relativeOffset, controller.readTip?.deviceId, controller.reportReadThrough, turns.map(turn => turn.id).join(','), turns.map(turn => turn.historyOrder ?? '').join(',')]);

  useEffect(() => () => {
    if (continuousScrollPersistTimer.current) clearTimeout(continuousScrollPersistTimer.current);
  }, []);

  useEffect(() => {
    if (tab !== 'chat' || !followLatest.current || controller.loading || !turns.length) return;
    const tip = turns.at(-1);
    if (!tip?.historyOrder) return;
    void controller.reportReadThrough(tip.id);
  }, [tab, controller.loading, controller.detail?.conversation.id, turns.at(-1)?.id, turns.at(-1)?.historyOrder, controller.reportReadThrough]);
  const send = async () => {
    const text = input.trim();
    if (!text || disabled || preparingRef.current) return;
    setLocalNotice('');
    if (scopeId && !projects.some(project => project.id === scopeId)) { setLocalNotice('原项目已不在当前列表，请重新选择本次范围。'); return; }
    const scope = chosenScope ? { ...chosenScope } : undefined;
    if (!member && onMemoryIntent?.(text, scope)) return;
    // A20-N02: first-request identity must match locked scope; mismatch/unordered/duplicate block; draft kept.
    if (!scopeIdentityLockRef.current) lockChosenScopeIdentity(chosenScope);
    const requestNonce = typeof crypto !== 'undefined' && crypto.randomUUID
      ? crypto.randomUUID()
      : ('req:' + Date.now() + ':' + Math.random().toString(16).slice(2));
    const identityGate = assertScopeFirstRequest(
      scopeIdentityLockRef.current,
      {
        scope: scope ?? null,
        profileRevision: resolveComposeProfileRevision(),
        memberPersonaId: member?.personaId,
      },
      requestNonce,
    );
    scopeIdentityLockRef.current = identityGate.lock;
    setScopeIdentityKind(identityGate.dataKind);
    if (!identityGate.allowSend) {
      setLocalNotice(identityGate.message || '范围身份未贯通，已保留草稿。');
      return;
    }
    followLatest.current = true;
    preparingRef.current = true; setPreparing(true);
    try {
      const acknowledge = onDraftSubmit?.(text);
      await controller.send({ text, scope, useMemories: !member && useMemories }, () => beforeSend?.(scope) ?? Promise.resolve());
      const ack = acknowledgeScopeFirstRequest(scopeIdentityLockRef.current, requestNonce);
      scopeIdentityLockRef.current = ack.lock;
      setScopeIdentityKind(ack.dataKind);
      if (acknowledge) acknowledge(); else setInput(value => value.trim() === text ? '' : value);
    }
    catch (error) { setLocalNotice(pawFirstSendFailureMessage(error)); }
    finally { preparingRef.current = false; setPreparing(false); }
  };
  const newConversation = async () => {
    setLocalNotice('');
    try { await controller.newConversation(); setHistoryOpen(false); setTab('chat'); field.current?.focus(); }
    catch { /* The shared controller presents the verified failure. */ }
  };
  const confirmDelete = async (conversationId: string) => {
    if (member || deleting) return;
    setDeleting(true); setLocalNotice('');
    try {
      await controller.deleteConversation(conversationId);
      setPendingDeleteId(null);
    } catch { /* controller surfaces verified failure */ }
    finally { setDeleting(false); }
  };
  const tipAhead = tipAheadOfLocal(controller.readTip?.lastReadSeq, controller.readState?.lastReadSeq);
  const hardScrollPlan = tipAhead && controller.currentConversationId
    ? planHardScrollAutoSync({
      tipLastReadSeq: controller.readTip?.lastReadSeq,
      localLastReadSeq: controller.readState?.lastReadSeq,
      turns,
      relativeOffset: 0,
    })
    : null;
  const relativeOffsetRestorePlan = !tipAhead && controller.currentConversationId
    ? planRelativeOffsetRestore({
      tipLastReadSeq: controller.readTip?.lastReadSeq,
      localLastReadSeq: controller.readState?.lastReadSeq,
      anchorItemId: controller.readState?.anchorItemId,
      relativeOffset: controller.readState?.relativeOffset,
      turns,
    })
    : null;
  const unconditionalPlan = controller.currentConversationId
    ? planUnconditionalHardSync({
      tipLastReadSeq: controller.readTip?.lastReadSeq,
      localLastReadSeq: controller.readState?.lastReadSeq,
      anchorItemId: controller.readState?.anchorItemId,
      relativeOffset: controller.readState?.relativeOffset,
      turns,
    })
    : null;
  const tipHardScrollStatus: 'soft' | 'armed' | 'awaiting' | 'applied' =
    hardScrollStatus === 'applied' ? 'applied'
      : hardScrollStatus === 'awaiting' || hardScrollPlan?.reason === 'no_turn' || unconditionalPlan?.path === 'tip-ahead' && unconditionalPlan.reason === 'awaiting_element' ? 'awaiting'
        : tipAhead && hardScrollPlan?.shouldAttempt ? (hardScrollStatus === 'soft' ? 'armed' : hardScrollStatus)
          : tipAhead ? 'armed'
            : 'soft';
  const tipRelativeOffsetRestoreStatus: 'soft' | 'armed' | 'awaiting' | 'applied' =
    relativeOffsetRestoreStatus === 'applied' ? 'applied'
      : relativeOffsetRestoreStatus === 'awaiting' || relativeOffsetRestorePlan?.reason === 'anchor_missing_in_turns' || unconditionalPlan?.path === 'relative-offset' && unconditionalPlan.reason === 'awaiting_element' ? 'awaiting'
        : relativeOffsetRestorePlan?.shouldAttempt ? (relativeOffsetRestoreStatus === 'soft' ? 'armed' : relativeOffsetRestoreStatus)
          : 'soft';
  const tipUnconditionalHardSyncStatus: 'soft' | 'armed' | 'awaiting' | 'applied' =
    unconditionalHardSyncStatus === 'applied' ? 'applied'
      : unconditionalHardSyncStatus === 'awaiting' || unconditionalPlan?.reason === 'awaiting_element' ? 'awaiting'
        : unconditionalPlan?.shouldAttempt ? (unconditionalHardSyncStatus === 'soft' ? 'armed' : unconditionalHardSyncStatus)
          : 'soft';
  return <section ref={root} className={`personal-agent-workspace${compact ? ' is-compact' : ''}${historyOpen ? ' is-history-open' : ''}${member ? ' is-member-agent' : ''}`} data-view={tab} aria-label={member ? `${name}的对话工作区` : '小拍个人智能体工作区'} onKeyDown={event => event.stopPropagation()}>
    {positionError&&<p role="alert">{positionError}</p>}
    {!compact && !member && <div style={{ padding: '12px 16px 0' }}><ResourceTags tags={['自由讨论', '个人记忆', '图像提案']} /></div>}
    <header className="paw-header">{member ? <div className="paw-member-heading"><MessageSquare size={16} aria-hidden="true" /><strong>{compact ? '对话预览' : currentTitle}</strong></div> : <div className="paw-identity"><XiaopaiAvatar size={32} state={active ? 'working' : unknown ? 'attention' : 'idle'} /><div><strong>{name}</strong><small>一起把想法做成作品</small></div></div>}<div className="paw-header-actions"><button type="button" aria-label={historyOpen ? '关闭对话记录' : '打开对话记录'} aria-expanded={historyOpen} onClick={() => setHistoryOpen(value => !value)}><History size={17} /></button><button type="button" aria-label={member ? '新建成员对话' : '新建个人对话'} title="新建对话" disabled={sendingUnavailable || controller.working || controller.loading || preparing} onClick={() => void newConversation()}><Plus size={18} /></button>{!member && onSettings && !(compact && onExpand) && <button type="button" aria-label="个人资料与记忆" onClick={onSettings}><Brain size={17} /></button>}{compact && onExpand && <button type="button" aria-label={member ? "展开对话与历史" : "打开个人智能体工作区"} title={member ? "展开对话" : "打开完整工作区"} onClick={onExpand}><Expand size={17} /></button>}{onClose && <button type="button" aria-label="收起个人智能体" onClick={onClose}><X size={17} /></button>}</div></header>
    <div className="paw-body">
      <aside className="paw-history" aria-label={member ? `${name}的对话记录` : '个人对话记录'}>
        <div className="paw-history-title"><strong>对话记录</strong><button type="button" className="paw-history-back" onClick={() => setHistoryOpen(false)}><ChevronLeft size={15} />返回</button></div>
        <form className="paw-history-search" onSubmit={event => { event.preventDefault(); event.stopPropagation(); if (!controller.loading && !controller.accessRevoked) void controller.searchConversations(search); }}><input type="search" disabled={controller.loading || controller.accessRevoked} aria-label={member ? '搜索成员对话全文' : '搜索个人对话全文'} placeholder="搜索原话与已保存回复" value={search} onChange={event => setSearch(event.target.value)} /><button type="submit" disabled={controller.loading || controller.accessRevoked}>搜索</button>{(search || controller.conversationQuery) && <button type="button" disabled={controller.loading || controller.accessRevoked} onClick={() => { setSearch(''); void controller.searchConversations(''); }}>清除</button>}</form>
        <p className="paw-subtle">{controller.conversationQuery !== controller.conversationResultQuery ? controller.loadingConversations ? '正在核对新的搜索条件，下方暂保留上次列表。' : '本次搜索未完成，下方保留上次列表。' : controller.conversationResultQuery ? `当前全文搜索：${controller.conversationResultQuery} · 仅本人可读历史` : '搜索本人可读历史的原话和已保存回复，最多 200 字。'}</p>
        {controller.conversationsError && <div role="alert" className="paw-error"><p>{controller.conversationsError}</p><button type="button" disabled={controller.loadingConversations} onClick={() => void controller.refreshConversations()}>重新读取对话列表</button></div>}
        {controller.accessRevoked && <p className="paw-subtle" role="alert">历史权限已失效。返回原对话，恢复登录或权限并重新读取后再搜索。</p>}
        <nav>
          {controller.unresolvedSubmissions.filter(pending => !controller.conversations.some(row => row.id === pending.conversationId)).map(pending => <button key={pending.conversationId} type="button" disabled={controller.working || preparing} onClick={() => { setHistoryOpen(false); void controller.openConversation(pending.conversationId); }}><span>待核对的原请求</span><small>接收结果尚未核实</small></button>)}
          {histories.length ? <div className="paw-history-list skill-capsules" role="list">{histories.map(row => {
            const pending = controller.unresolvedSubmissions.some(item => item.conversationId === row.id);
            const current = row.id === controller.currentConversationId;
            return <div role="listitem" key={row.id} className={`paw-history-capsule skill-row${current ? ' is-current' : ''}${pendingDeleteId === row.id ? ' is-confirm-delete' : ''}`}>
              <button type="button" className="skill-row-open" aria-current={current ? 'true' : undefined} disabled={controller.working || preparing || deleting} onClick={() => { setHistoryOpen(false); setLocalNotice(''); setPendingDeleteId(null); void controller.openConversation(row.id); }}>
                <span className="skill-row-art" aria-hidden="true"><span>{member ? '成' : '个'}</span></span>
                <span className="skill-row-copy">
                  <strong>{row.title || '未命名对话'}</strong>
                  <small>{pending ? '有请求待核对' : time(row.updatedAt)}</small>
                  {(pending || current) && <span className="paw-history-tags">{current && <span>当前</span>}{pending && <span>待核对</span>}</span>}
                </span>
              </button>
              {!member && (pendingDeleteId === row.id ? (
                <div className="paw-delete-confirm" role="group" aria-label="确认删除这段个人对话">
                  <p data-delete-kind="personal-logical">确认删除这段个人对话？删除后不可从这里恢复。此为个人逻辑删除 + DeletionMarker pending，不是节点硬删除，也不宣称异步全链路完成。</p>
                  <div className="paw-delete-confirm-actions">
                    <button type="button" className="paw-danger" disabled={deleting || controller.working} onClick={() => void confirmDelete(row.id)}>{deleting ? '正在删除…' : '确认删除'}</button>
                    <button type="button" disabled={deleting} onClick={() => setPendingDeleteId(null)}>取消</button>
                  </div>
                </div>
              ) : (
                <button type="button" className="paw-history-delete" aria-label="删除对话" title="删除对话" disabled={controller.working || preparing || deleting} onClick={event => { event.stopPropagation(); setPendingDeleteId(row.id); }}><Trash2 size={14} /><span className="paw-sr-only">删除对话</span></button>
              ))}
            </div>;
          })}</div> : !controller.conversationsError && !controller.accessRevoked && <p className="paw-subtle">{controller.loading || controller.loadingConversations ? '正在读取…' : controller.conversationResultQuery ? '可读历史中没有找到匹配文字。' : '你的对话会保存在这里。'}</p>}
          {controller.nextConversationsCursor && !controller.conversationsCursorExpired && <button type="button" disabled={controller.loadingMoreConversations || controller.loadingConversations} onClick={() => void controller.loadMoreConversations()}><span>{controller.loadingMoreConversations ? '正在读取更多对话…' : '加载更多对话'}</span></button>}
        </nav>
      </aside>
      <main className="paw-main"><div className="paw-toolbar"><div className="paw-tabs" role="tablist" onKeyDown={tabListKeyDown} aria-label={member ? '成员对话记录与节点记录' : '个人对话记录与节点记录'}><button id={`${panelId}-chat`} type="button" role="tab" aria-controls={`${panelId}-panel`} aria-selected={tab === 'chat'} tabIndex={tab === 'chat' ? 0 : -1} onClick={() => setTab('chat')}><MessageSquare size={14} />对话</button><button id={`${panelId}-tasks`} type="button" role="tab" aria-controls={`${panelId}-panel`} aria-selected={tab === 'tasks'} tabIndex={tab === 'tasks' ? 0 : -1} onClick={() => setTab('tasks')}><Workflow size={14} />节点{active && <i />}</button></div><button type="button" className="paw-refresh" aria-label="检查项目素材" title="检查项目素材" onClick={() => { setTab('tasks'); setInspectionOpen(true); }}><FileCheck2 size={16} /></button><button className="paw-refresh" type="button" aria-label="重新读取原对话与运行" disabled={controller.refreshing || controller.loading} onClick={reread}><RefreshCw className={controller.refreshing ? 'paw-spin' : ''} size={14} /></button></div>
        <div data-draft-scroll="personal-thread" data-draft-scroll-basis={controller.detail?.turns.map(turn=>turn.id).join(",")} ref={scroll} className="paw-thread" role="tabpanel" id={`${panelId}-panel`} aria-labelledby={tab === 'chat' ? `${panelId}-chat` : `${panelId}-tasks`} aria-label={tab === 'chat' ? member ? '成员对话记录' : '个人对话记录' : '节点记录'} onScroll={event => { const element = event.currentTarget; followLatest.current = tab === 'tasks' ? element.scrollTop < 200 : element.scrollHeight - element.scrollTop - element.clientHeight < 200; if (tab !== 'chat' || member || followLatest.current) { if (followLatest.current || tab !== 'chat' || member) setContinuousScrollPersistHonesty('empty'); return; } const visible = element.querySelector('[data-turn-id]') as HTMLElement | null; const visibleTurnId = visible?.getAttribute('data-turn-id'); const measured = measureTurnRelativeOffset(element, visibleTurnId); const persist = planContinuousScrollPersist({ conversationId: controller.currentConversationId, tipLastReadSeq: controller.readTip?.lastReadSeq, localLastReadSeq: controller.readState?.lastReadSeq, followLatest: followLatest.current, visibleTurnId, relativeOffset: measured }); setContinuousScrollPersistHonesty(continuousScrollPersistHonestyFromPlan(persist)); if (!persist.shouldPersist || !persist.turnId) return; if (continuousScrollPersistTimer.current) clearTimeout(continuousScrollPersistTimer.current); continuousScrollPersistTimer.current = setTimeout(() => { void controller.reportReadThrough(persist.turnId!, persist.relativeOffset).then(result => { setContinuousScrollPersistHonesty(continuousScrollPersistHonestyFromResult(result)); }); }, CONTINUOUS_SCROLL_PERSIST_DEBOUNCE_MS); }}>
          {!compact && !member && <h2 className="paw-conversation-title">{currentTitle}</h2>}
          {controller.readTip && tipAheadOfLocal(controller.readTip.lastReadSeq, controller.readState?.lastReadSeq) && (
            <div className="paw-read-tip" role="status" data-hard-scroll-status={tipHardScrollStatus} data-unconditional-hard-sync={tipUnconditionalHardSyncStatus} data-unconditional-path={unconditionalPlan?.path ?? undefined}>
              <p className="paw-subtle" data-sync={hardScrollDataSyncAttr(tipHardScrollStatus)} data-unconditional-sync={unconditionalHardSyncDataSyncAttr(tipUnconditionalHardSyncStatus)}>{hardScrollTipCopy(tipHardScrollStatus, controller.readTip.lastReadSeq, !!(controller.readState && controller.readTip.deviceId !== controller.readState.deviceId))} {unconditionalHardSyncCopy(tipUnconditionalHardSyncStatus, { path: unconditionalPlan?.path ?? null, tipAhead: true, tipSeq: controller.readTip.lastReadSeq, relativeOffset: 0 })}</p>
              <button
                type="button"
                className="paw-read-tip-jump"
                disabled={controller.loading || !turns.length}
                onClick={() => {
                  const tipSeq = controller.readTip?.lastReadSeq;
                  if (tipSeq == null) return;
                  const turnId = turnIdForReadSeq(turns, tipSeq);
                  const element = scroll.current;
                  if (!turnId || !element) return;
                  const target = element.querySelector(`[data-turn-id="${turnId}"]`) as HTMLElement | null;
                  followLatest.current = false;
                  if (target) target.scrollIntoView({ block: 'start', behavior: 'smooth' });
                }}
              >跳到该序号</button>
            </div>
          )}
          {!tipAhead && relativeOffsetRestorePlan && (relativeOffsetRestorePlan.shouldAttempt || tipRelativeOffsetRestoreStatus === 'awaiting' || tipRelativeOffsetRestoreStatus === 'applied') && (
            <div className="paw-read-tip" role="status" data-relative-offset-restore={tipRelativeOffsetRestoreStatus} data-unconditional-hard-sync={tipUnconditionalHardSyncStatus} data-unconditional-path={unconditionalPlan?.path ?? undefined}>
              <p className="paw-subtle" data-sync={relativeOffsetRestoreDataSyncAttr(tipRelativeOffsetRestoreStatus)} data-unconditional-sync={unconditionalHardSyncDataSyncAttr(tipUnconditionalHardSyncStatus)}>{relativeOffsetRestoreCopy(tipRelativeOffsetRestoreStatus, relativeOffsetRestorePlan.relativeOffset)} {unconditionalHardSyncCopy(tipUnconditionalHardSyncStatus, { path: unconditionalPlan?.path ?? null, tipAhead: false, tipSeq: unconditionalPlan?.tipSeq ?? 0, relativeOffset: relativeOffsetRestorePlan.relativeOffset })}</p>
            </div>
          )}
          {continuousScrollPersistHonesty !== 'empty' && continuousScrollPersistHonesty !== 'armed' && (
            <p className="paw-subtle" role="status" data-continuous-scroll-persist-note={continuousScrollPersistDataAttr(continuousScrollPersistHonesty)}>{continuousScrollPersistCopy(continuousScrollPersistHonesty, controller.readState?.relativeOffset)}</p>
          )}
          {controller.readStateError && <p className="paw-subtle" role="status">{controller.readStateError}</p>}
          {controller.olderTurnsError && <div role="alert" className="paw-error"><p>{controller.olderTurnsError}</p><button type="button" disabled={controller.refreshing} onClick={() => void controller.refresh()}>重新读取历史范围</button></div>}
          {controller.olderTurnsCursor && !controller.turnsCursorExpired && <div className="paw-run-actions"><button type="button" disabled={controller.loadingOlderTurns || controller.loading} onClick={loadOlder}>{controller.loadingOlderTurns ? '正在读取更早记录…' : '查看更早记录'}</button></div>}
          {tab === 'tasks' && <SandboxInspection draftScope={['personal-task', controller.currentConversationId ?? 'new', chosenScope?.targetObjectId ?? 'project']} key={`${namespace}:${chosenScope?.projectId ?? ''}:${chosenScope?.branchId ?? ''}`} namespace={namespace} scope={chosenScope} projectTitle={projects.find(project => project.id === scopeId)?.title} open={inspectionOpen} onToggle={() => setInspectionOpen(value => !value)} beforePrepare={beforeSend} />}
          {controller.error && <div role="alert" className="paw-error"><p>{controller.error}</p><button type="button" disabled={controller.refreshing || controller.loading} onClick={reread}><RefreshCw size={13} />{controller.accessRevoked ? '登录后重新读取' : unknown ? '核对原请求' : '重新读取'}</button></div>}
          {unknown && !controller.error && <div role="status" className="paw-error"><p>上一次请求的接收结果还需核对。原编号已保留。</p><button type="button" onClick={() => void controller.refresh()}>核对原请求</button></div>}
          {controller.loading && !turns.length ? <div className="paw-loading" role="status"><LoaderCircle className="paw-spin" size={18} />正在读取对话</div> : turns.length ? (tab === 'tasks' ? [...turns].reverse() : turns).map(row => <Turn key={row.id} turn={row} controller={controller} projects={projects} taskView={tab === 'tasks'} member={member} onOpenProject={onOpenProject} />) : <div className="paw-welcome">{!member && <XiaopaiAvatar size={56} state="idle" />}<h3>{member ? '想先解决什么？' : '从一个想法开始。'}</h3><p>{member ? '选择项目，说明这次要完成的事。成员会按已启用配置处理，每一步都可回看。' : '聊聊创作方向，或选一个项目一起推进。对话与执行进度会保存在这里。'}</p><div><button type="button" disabled={disabled} onClick={() => { setInput('帮我梳理一个创作想法，先和我讨论。'); field.current?.focus(); }}>一起理清想法</button><button type="button" disabled={disabled} onClick={() => { setInput('先看看当前项目，告诉我下一步可以做什么。'); field.current?.focus(); }}>看看下一步</button></div></div>}
        </div>
        <form className="paw-compose" onSubmit={event => { event.preventDefault(); void send(); }}>
          <div className="paw-scope-row"><label><span>本次范围</span><select aria-label={member ? '成员智能体本次范围' : '个人智能体本次范围'} value={memberRangeUnresolved ? "__unresolved__" : scopeId} disabled={controller.working || preparing} onChange={event => { const projectId = event.target.value; chooseScope(projectId ? currentContext.current?.projectId === projectId ? { ...currentContext.current } : { projectId } : undefined); }}>{memberRangeUnresolved && <option value="__unresolved__" disabled>请选择本次范围</option>}<option value="">工作室 · 自由讨论</option>{projects.map(project => <option key={project.id} value={project.id}>{project.title}{chosenScope?.projectId === project.id && chosenScope.targetObjectId ? ' · 已选对象' : ''}</option>)}</select></label>{!member && <label className="paw-memory-toggle" data-surface={memoryPrefsKind} data-prefs-path="/personal-agent/preferences"><input type="checkbox" aria-label="使用个人记忆" checked={useMemories} disabled={controller.working || preparing || memoryPrefsLoading || memoryPrefsSaving || !memoryPrefs} onChange={event => void togglePersonalMemory(event.target.checked)} /><span>使用个人记忆</span></label>}<button type="button" className="paw-task-chat-return" onClick={() => setTab('chat')}>回到对话记录</button></div>
          {member && memberRange.error && <p className="paw-compose-notice" role="status">{memberRange.error}</p>}
          {member && !memberRange.error && memberRangeUnresolved && <p className="paw-compose-notice" role="status">正在核对原对话的项目范围。</p>}
          {member && !memberRangeUnresolved && <MemberTargetPicker namespace={namespace} conversationId={controller.currentConversationId} scope={chosenScope} disabled={controller.working || preparing} onChange={chooseScope} onBlocked={setMemberTargetError} />}
          {!member && <p className="paw-memory-note" data-surface={memoryPrefsKind}>{memoryPrefsError ? memoryPrefsError : memoryPrefsLoading ? '正在读取个人记忆偏好…' : turnMemoryNote(useMemories)}</p>}
          {!member && <p className="paw-sr-only" data-deletion-marker-honesty={pendingDeletionMarkerHonesty().processingState}>{deletionMarkerFullChainRefused()}</p>}
          {!member && <p className="paw-sr-only" data-node-hard-delete={personalNodeHardDeleteDataAttr()}>{personalNodeHardDeleteHonestyNote()}</p>}
          {!member && <p className="paw-sr-only" data-node-fork={personalNodeForkDataAttr()}>{personalNodeForkHonestyNote()}</p>}
          {context && (context.projectId !== chosenScope?.projectId || context.branchId !== chosenScope?.branchId || context.targetObjectId !== chosenScope?.targetObjectId) && <button className="paw-use-context" type="button" disabled={controller.working || preparing} onClick={() => chooseScope({ ...context })}>使用当前项目与选中对象</button>}
          <div className="paw-input-shell"><textarea data-draft-field="personal-input" ref={field} aria-label={member ? `给${name}的请求` : '给个人智能体的请求'} disabled={controller.loading || draftStatus?.server?.canEdit === false} placeholder={active ? '这轮正在处理，可以查看节点记录' : unknown ? '先核对上一条请求的接收结果' : '想一起完成什么？'} rows={2} maxLength={4000} value={input} onChange={event => setInput(event.target.value)} onKeyDown={event => { if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing && event.nativeEvent.keyCode !== 229) { event.preventDefault(); void send(); } }} /><div className="paw-compose-bottom"><small>{preparing ? '正在保存并核对项目内容' : member ? '成员对话自动保留，制作提案由你确认' : !useMemories ? '本次不读取个人资料和记忆' : scopeId ? '使用已保存的项目内容' : '个人对话 · 自动保留'}</small><button type="submit" className="paw-send" aria-label={member ? `发送给${name}` : '发送给个人智能体'} disabled={disabled || !input.trim()}>{controller.working || preparing ? <LoaderCircle className="paw-spin" size={16} /> : <ArrowUp size={17} />}</button></div></div>
          {draftStatus && <ConversationDraftStatus {...draftStatus} />}
          {localNotice && <p className="paw-compose-notice" role="status" {...(scopeIdentityKind && scopeIdentityKind !== 'ok' ? { [SCOPE_IDENTITY_DATA_ATTR]: scopeIdentityKind } : {})}>{localNotice}</p>}
          {scopeIdentityKind && scopeIdentityKind !== 'ok' && !localNotice && <p className="paw-sr-only" {...{ [SCOPE_IDENTITY_DATA_ATTR]: scopeIdentityKind }}>范围身份门禁：{scopeIdentityKind}</p>}
        </form>
      </main>
    </div>
  </section>;
}

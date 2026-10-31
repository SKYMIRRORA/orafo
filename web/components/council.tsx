"use client";
import { useEditorDraft } from '@/lib/orafo/use-editor-draft';
import { EditorDraftStatus } from './editor-draft-status';

import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from 'react';
import { BrainCircuit, Check, ChevronDown, ExternalLink, MessageSquarePlus, RefreshCw, Search, ShieldCheck } from 'lucide-react';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { SIGNAL_KINDS, councilActionStates, councilWriteUncertain, actionLabels, councilApi, councilDailyStatus, councilDiscussionProgress, councilStateLabel as reportState, councilReportStateLabel, councilReportClosed, councilActionsEditable, councilActionExecutionLabel, councilConfigCallRange, chooseCouncilProfile, validateCouncilConfig, councilValidationLabel, councilRepairRecorded, councilSemanticReviewTarget, councilError, councilObservedAt, councilObservedInput, councilPermissionLabels, councilRepairNotes, councilRepairReason, isCouncilRepairPhase, councilSourceUrl, councilStale, councilWhen, evidenceLabels, signalLabels, validateCouncilRepairNotes, validateCouncilSignal, type ActionStatus, type CouncilAction, type CouncilConfig, type CouncilExecution, type CouncilHealth, type CouncilObservationLimits, type CouncilMember, type CouncilOverview, type CouncilReport, type CouncilRepairIntent, type CouncilSignal, type EvidenceType, type SignalKind } from '@/lib/orafo/council';
import { CouncilObservationReceipts, CouncilObservationSettings, CouncilToolCatalog } from './council-observation';
import { councilModelCallCeiling, validateCouncilObservationConfig } from '@/lib/orafo/council-observation';
import { MarkdownContent } from './markdown-content';
import { CouncilActionHistory } from './council-action-history';
import { CouncilActionHistoryReader, councilHistoryAction, type CouncilHistoryReference } from '@/lib/orafo/council-action-history';
import { CouncilActionDraftSession, type CouncilActionDraft, type CouncilActionDraftReference } from '@/lib/orafo/council-action-draft';
import { useCacheScope, cacheScopeKey } from '@/lib/orafo/cache';
import { getSessionScope, onSessionScope } from '@/lib/orafo/session-scope';
import { CreativeAdminNeedsYouCard, listNeedsYouAdminTasks, loadCreativeAdminTasks, saveCreativeAdminTasks } from './creative-admin';
import { continueAdminTask } from '@/lib/orafo/admin-task';
import './council.css';

type Pane = 'reports' | 'signals' | 'tools' | 'members' | 'settings';
const panes: { id: Pane; label: string }[] = [{ id: 'reports', label: '改进报告' }, { id: 'signals', label: '信号池' }, { id: 'tools', label: '观测工具' }, { id: 'members', label: '成员分工' }, { id: 'settings', label: '运行设置' }];
const phaseLabels: Record<string, string> = { independent: '独立判断', challenge: '交叉质询', synthesis: '综合决策', opening: '独立判断', rebuttal: '交叉质询', final: '综合决策' };


function ProductTeamMembers({ config, team, legacy }: { config: CouncilConfig; team: CouncilMember[]; legacy: CouncilMember[] }) {
  const active = config.observationVersion === 3;
  return <><div className="council-section-heading"><div><h2>产品团队十四席</h2><p>{active ? `已保存${config.productTeamTier === 'full' ? '全员档' : '值日档'}讨论编排。同一模型换席位，不是十四个供应商。` : '名册已经接上。当前日程仍是七人观察团，保存产品团队档位后，新的模型讨论才改用这些席位。'}</p></div></div><div className="council-members">{team.map(member => <article key={member.id}><div className="council-member-name"><BrainCircuit size={19} /><h3>{member.name}</h3><small>{active ? '按当日排班发言或质询' : '未接入今日讨论'}</small></div><div><span className="council-label">可以做</span><p>{member.may || member.perspective}</p></div><div><span className="council-label">不能做</span><p>{member.mustNot || member.challenge}</p>{member.deliver && <p className="council-helper">合格交付：{member.deliver}</p>}</div></article>)}</div>{!active && <><h3>已保存的七人观察团名册</h3><div className="council-members">{legacy.map(member => <article key={member.id}><div className="council-member-name"><BrainCircuit size={19} /><h3>{member.name}</h3></div><div><span className="council-label">关注什么</span><p>{member.perspective}</p></div><div><span className="council-label">怎样提出异议</span><p>{member.challenge}</p></div></article>)}</div></>}<details className="council-rule-details"><summary>协作规则</summary><p className="council-helper">昨天没做完的事继续做。只有风险席已经写明并且满足的停止条件才暂停。未值日的开发席不另写意见，但负责的源码仍点名由该席改。团队自选的事只进行动，不写成你亲口提出的新需求。付费、采用、成片、未知重派、价目和部署仍要你确认。模型不能声称已经提交代码。</p></details></>;
}

export function ProductTeamSettings({ draft, onChange }: { draft: CouncilConfig; onChange: (next: CouncilConfig) => void }) {
  const choose = (version: 1 | 2 | 3, tier?: 'duty' | 'full') => onChange(chooseCouncilProfile(draft, version, tier));
  return <fieldset className="council-settings"><legend>讨论名册</legend><label className="council-toggle"><input type="radio" name="council-roster" checked={draft.observationVersion !== 3} onChange={() => choose(draft.observationVersion === 3 ? 2 : (draft.observationVersion ?? 1))} /><span><strong>七人观察团</strong><small>保持当前版本 1 或版本 2。不会改成十四席。</small></span></label><label className="council-toggle"><input type="radio" name="council-roster" checked={draft.observationVersion === 3 && draft.productTeamTier !== 'full'} onChange={() => choose(3, 'duty')} /><span><strong>产品团队值日档</strong><small>六个职能各一名主笔，另一席质询。至少 21 次调用，包含只读证据观察；开启开发执行另留 6 次。保存后只影响新的模型讨论。</small></span></label><label className="council-toggle"><input type="radio" name="council-roster" checked={draft.observationVersion === 3 && draft.productTeamTier === 'full'} onChange={() => choose(3, 'full')} /><span><strong>产品团队全员档</strong><small>十四席都发言。至少 44 次调用，包含只读证据观察；开启开发执行另留 6 次。次数不是积分，也不是金额上限。</small></span></label></fieldset>;
}

export function CouncilExecutionSetting({ config, supported, onChange }: { config: CouncilConfig; supported: boolean; onChange: (next: CouncilConfig) => void }) {
  if (config.observationVersion !== 3) return null;
  return <label className="council-toggle"><input type="checkbox" aria-label="允许产品团队执行开发与检查" checked={config.executionEnabled === true} disabled={!supported && !config.executionEnabled} onChange={event => onChange(chooseCouncilProfile({ ...config, executionEnabled: event.target.checked }, 3, config.productTeamTier === 'full' ? 'full' : 'duty'))} /><span><strong>允许产品团队执行开发与检查</strong><small>在隔离的源码副本修改代码、运行固定检查，未完成行动在后续日报继续。实际差异和检查回执保留待合入；不会自动部署。{!supported && '固定仓库绑定或执行器尚未配置，当前不能开启。'}</small></span></label>;
}

export function CouncilBudgetFields({ config, limits, onChange }: { config: CouncilConfig; limits?: CouncilObservationLimits; onChange: (next: CouncilConfig) => void }) {
  const range = councilConfigCallRange(config);
  return <><label>单份报告最多调用模型<input aria-label="单份报告最多调用模型" type="number" min={range.min} max={range.max} step={1} value={config.maxModelCalls} onChange={event => onChange({ ...config, maxModelCalls: Number(event.target.value) })} /><small>{config.observationVersion === 3 ? '当前档位至少 ' + range.min + ' 次，最多 ' + range.max + ' 次；证据读取、讨论及执行共用已保存上限' : config.observationVersion === 2 ? '含工具回合的基础讨论最多 ' + (limits?.baseModelCalls ?? 21) + ' 次模型调用，另留 ' + (limits?.maxRepairs ?? 2) + ' 次综合修订' : '基础讨论 14 次；预算允许时最多再修订 2 次综合'}</small></label><label>每次回复最多输出 token<input aria-label="每次回复最多输出 token" type="number" min={256} max={4000} step={1} value={config.maxOutputTokens} onChange={event => onChange({ ...config, maxOutputTokens: Number(event.target.value) })} /><small>最多 {councilModelCallCeiling(config, limits)} × 此值输出 token，另有输入费用；这不是积分金额预算</small></label></>;
}

function ExecutionReceipt({ execution }: { execution: CouncilExecution }) {
  return <div className="council-observation-json"><p className="council-helper">执行编号 {execution.id}{execution.updatedAt ? ' · ' + councilWhen(execution.updatedAt) : ''}</p><p className="council-helper">原执行回执：{({ queued: '等待执行', running: '正在执行', succeeded: '已完成', failed: '未通过', blocked: '执行受阻', unknown: '结果待核对' })[execution.state]}</p>{execution.runId && <p className="council-helper">原任务编号 {execution.runId}</p>}{execution.worktreeRef && <p className="council-helper">隔离副本编号 {execution.worktreeRef}</p>}{execution.error && <p className="council-gap">{execution.error}</p>}{execution.state === 'unknown' && <p className="council-helper">结果尚未核实，继续查询原执行，不重新派发。</p>}<h5>已修改文件</h5>{execution.changedFiles?.length ? <div>{execution.changedFiles.map(file => <p className="council-helper" key={file}>{file}</p>)}</div> : <p className="council-helper">尚无已记录的文件改动。</p>}{execution.diff && <details><summary>查看代码差异</summary><pre>{execution.diff}</pre></details>}<h5>实际检查</h5>{execution.checks?.length ? execution.checks.map((check, index) => <details key={check.name + ':' + index}><summary>{check.name} · {check.exitCode === 0 ? '通过' : '未通过（退出码 ' + check.exitCode + '）'}</summary><pre>{check.output || '未返回输出内容。'}</pre></details>) : <p className="council-helper">尚无已记录的检查结果。</p>}{execution.state === 'succeeded' && <p className="council-helper">本次执行已完成，差异保留待合入；检查通过不代表用户已验收或已经部署。</p>}</div>;
}

function HealthStrip({ health, polling }: { health: CouncilHealth; polling: boolean }) {
  return <div className="council-health"><span><i className={polling ? 'is-live' : ''} />{polling ? '业务运行状态 · 每 30 秒核对' : '业务运行状态快照'}</span><dl><div><dt>项目</dt><dd>{health.projects}</dd></div><div><dt>未结束任务</dt><dd>{health.activeRuns}</dd></div><div><dt>失败任务</dt><dd>{health.failedRuns}</dd></div><div><dt>结果未知</dt><dd>{health.unknownRuns}</dd></div></dl><time>{councilWhen(health.observedAt)}</time></div>;
}

function EvidenceRail({ report }: { report: CouncilReport }) {
  const evidence = report.health?.evidence ?? [];
  const signals = report.signals ?? [];
  return <aside className="council-evidence"><h3>业务运行状态依据</h3><details><summary>报告更新说明</summary><p className="council-helper">每种分析每天保留一份报告。今天新增的证据进入下一次日报；业务状态仍会独立更新。</p></details>{evidence.length === 0 && <p className="council-helper">没有返回项目证据，请先核对数据来源。</p>}{evidence.map(item => <details key={item.id}><summary><span>{evidenceLabels[item.type] ?? '待核对'}</span>{item.label}<ChevronDown size={13} /></summary><p>{item.detail}</p><small>{item.source} · {councilWhen(item.observedAt)}</small><code>{item.id}</code></details>)}{signals.length > 0 && <details><summary><span>输入</span>{signals.length} 条反馈信号<ChevronDown size={13} /></summary>{signals.map(signal => <div className="council-frozen-signal" key={signal.id}><strong>{signal.title}</strong><p>{signal.body}</p><small>{signal.sourceLabel} · {evidenceLabels[signal.evidenceType]}</small></div>)}</details>}<h3>开发工程资料</h3>{!(report.development ?? []).length && <p className="council-helper">尚未连接开发工程资料。业务项目和任务数量不能代表产品开发进度。</p>}{(report.development ?? []).map(item => <details key={item.id}><summary><span>{evidenceLabels[item.type] ?? '待核对'}</span>{item.label}<ChevronDown size={13} /></summary><p>{item.detail}</p><small>{item.source} · {councilWhen(item.observedAt)}</small><code>{item.id}</code></details>)}<h3>尚缺的材料</h3>{[...new Set([...(report.gaps ?? []), ...(report.health?.gaps ?? [])])].map(gap => <p className="council-gap" key={gap}>{gap}</p>)}{!report.gaps?.length && !report.health?.gaps?.length && <p className="council-helper">本次未列出缺口，仍需逐项核对证据。</p>}</aside>;
}

function ActionItem({ action, busy, onEdit, editLabel = '记录处理决定' }: { action: CouncilAction; busy: boolean; onEdit?: () => void; editLabel?: string }) {
  return <article className="council-action"><div className="council-action-heading"><span className="council-priority">{action.priority}</span><h4>{action.title}</h4><span className="council-status" data-state={action.execution?.state ?? action.status}>{councilActionExecutionLabel(action) ?? '待核对'}</span></div><MarkdownContent className="council-prose markdown-embedded" text={action.rationale} linkMode="inert" />{action.status === 'deferred' && action.execution?.id && <p className="council-helper">暂缓保留原执行身份，已发出的请求仍按原回执核对。</p>}{action.verification && <p className="council-verification"><ShieldCheck size={14} />{action.verification}</p>}{action.execution?.id ? <details className="council-observation-json"><summary>实际执行回执</summary><ExecutionReceipt execution={action.execution} /></details> : action.status === 'in_progress' ? <p className="council-helper">尚无实际执行回执，登记状态不能证明已改代码或跑过检查。</p> : null}{(action.executionAttempts ?? []).map((attempt, index) => <details className="council-observation-json" key={attempt.id}><summary>以往执行 {index + 1} · {councilActionExecutionLabel({ ...action, execution: attempt })}</summary><ExecutionReceipt execution={attempt} /></details>)}<CouncilActionHistory action={action}/>{onEdit && <button type="button" className="council-text-button" disabled={busy} onClick={onEdit}>{editLabel}</button>}</article>;
}

function DiscussionProgress({ report, roster }: { report: CouncilReport; roster: CouncilMember[] }) {
  const phases = councilDiscussionProgress(report, roster);
  const completed = phases.reduce((sum, phase) => sum + phase.completed, 0);
  const total = phases.reduce((sum, phase) => sum + phase.total, 0);
  return <div className="council-discussion-progress"><p>{report.observationVersion === 2 ? '原讨论任务已完成' : '已完成'} {completed} / {total} {report.observationVersion === 2 ? '个任务' : '次文字调用'}</p><ol>{phases.map(phase => <li key={phase.id}><span>{phase.label}</span><strong>{phase.completed} / {phase.total}</strong><small>{phase.started === 0 ? '尚未登记原任务' : phase.completed === phase.total ? '原任务已完成' : `已登记 ${phase.started} 个原任务，继续核对`}</small></li>)}</ol><details><summary>讨论流程说明</summary><p className="council-helper">{report.observationVersion === 3 ? '产品团队席位使用当前配置的文字模型，实际开发和检查另见行动回执。刷新只读取原报告和任务。' : '七种职责使用当前配置的文字模型。刷新只读取原报告和任务，不会再发起一次讨论。'}</p></details></div>;
}

function SynthesisRepairs({ report, busy, pending, onRepair }: { report: CouncilReport; busy: boolean; pending: boolean; onRepair: (notes: string[], reviewRunId?: string) => Promise<void> }) {
  const [notes, setNotes] = useState('');
  const [problem, setProblem] = useState('');
  const eligibility = report.repairEligibility;
  const turns = (report.discussion ?? []).filter(turn => isCouncilRepairPhase(turn.phase));
  const authorization = report.repairAuthorization;
  const semanticReview = eligibility?.reason === 'semantic_review_ready';
  const reviewRunId = councilSemanticReviewTarget(report);
  const allowed = (!semanticReview || !!reviewRunId) && eligibility?.allowed === true && eligibility.remaining > 0 && eligibility.remaining <= 2 && Number.isSafeInteger(report.revision) && (report.revision ?? 0) > 0;
  async function repair() {
    const review = councilRepairNotes(notes);
    const error = validateCouncilRepairNotes(review);
    if (error || (semanticReview && review.length === 0)) { setProblem(error || '请至少写一条需要再修订的语义评议意见'); return; }
    setProblem('');
    try { await onRepair(review, reviewRunId); }
    catch (error) { setProblem(councilError(error)); }
  }
  return <section className="council-reading-section council-repairs"><h3>综合校验与修订</h3><p className="council-helper">已登记 {turns.length} 次综合修订，每份日报最多 2 次；原任务成功返回 {turns.filter(turn => turn.state === 'succeeded').length} 次。当前综合内容{report.state === 'succeeded' ? '已通过格式与引用校验' : '仍需核对校验记录'}；观点和行动仍待人工审阅。</p><details><summary>修订流程说明</summary><p className="council-helper">原十四个讨论任务的完成情况和综合内容校验分别记录。综合修订最多两次，原讨论完整保留。</p></details>{(report.validationErrors ?? []).map((failure, index) => <div className="council-validation" key={`${failure.runId}:${index}`}><p>{councilValidationLabel(failure.code)}</p><small>{councilWhen(failure.recordedAt)} · {isCouncilRepairPhase(failure.phase) ? `第 ${failure.phase.endsWith('_1') ? '1' : '2'} 次综合修订` : '原综合'}</small><small>原任务编号 {failure.runId}</small></div>)}{authorization && <details className="council-repair-authorization"><summary>已保存的综合修订授权</summary><p>最多 {authorization.maxRepairs} 次修订，每次输出上限 {authorization.maxOutputTokens} token。基础调用上限 {authorization.originalMaxModelCalls}，授权依据设置修订号 {authorization.configRevision}。</p><small>{councilWhen(authorization.approvedAt)} · 授权请求 {authorization.requestId}</small>{Boolean(authorization.reviewNotes?.length) && <><p>所有者提交的待核对意见</p><ul>{authorization.reviewNotes!.map((note, index) => <li key={index}>{note}</li>)}</ul><p className="council-helper">这些意见用于审查与修订，不作为新增来源事实。</p></>}</details>}{(report.repairReviews ?? []).map(review => <details className="council-repair-authorization council-repair-review" key={review.requestId}><summary>内容评议要求再修订</summary><small>{councilWhen(review.reviewedAt)} · 评议请求 {review.requestId}</small><small>被评议任务编号 {review.targetRunId}</small><ul>{review.reviewNotes.map((note, index) => <li key={index}>{note}</li>)}</ul><p className="council-helper">评议意见按原文保留，用于核对与修订，不作为新增来源事实。原授权及原讨论不变。</p></details>)}{turns.map(turn => <details className="council-repair-result" key={turn.runId}><summary>第 {turn.phase.endsWith('_1') ? '1' : '2'} 次综合修订 · {reportState(turn.state)}</summary><article className="council-turn council-repair-turn"><header><strong>综合主持人</strong><span>第 {turn.phase.endsWith('_1') ? '1' : '2'} 次综合修订</span></header><MarkdownContent className="council-prose markdown-embedded" text={turn.text || '原修订尚未返回内容，继续查询同一个任务。'} linkMode="inert" /><small>{reportState(turn.state)}</small><small>任务编号 {turn.runId}</small></article></details>)}<p className="council-helper">{councilRepairReason(eligibility?.reason)}</p>{allowed && <form className="council-repair-form" onSubmit={event => { event.preventDefault(); void repair(); }}><label>{semanticReview ? '语义评议意见（必填）' : '本次修订要求（可选）'}<textarea value={notes} maxLength={6000} disabled={busy || pending} onChange={event => setNotes(event.target.value)} placeholder="每行一条，指出需要核对的证据、过强判断或遗漏的分歧" /></label><p className="council-helper">最多 12 条，每条 800 字，合计 6000 字。{semanticReview ? '将登记对首次修订的语义评议，使用原授权剩余的一次调用，保留原授权及原文。' : eligibility.requiresBudgetApproval ? '点击会保存本次额外修订授权。' : '修订使用原报告已授权的剩余预算。'}最多再调用 {eligibility.remaining} 次文字模型，按真实任务计费；不会重跑原十四轮或自动采用建议。</p><button type="submit" className="council-primary" disabled={busy || pending}>{busy ? '正在处理' : semanticReview ? '提交评议并最后修订' : eligibility.requiresBudgetApproval ? '授权并修订综合' : '修订综合内容'}</button></form>}{problem && <p role="alert" className="council-notice">{problem}</p>}</section>;
}

export function ReportReading({ report, roster, busy, repairPending, onEdit, onRepair, onReadAction }: { report: CouncilReport; roster: CouncilMember[]; busy: boolean; repairPending: boolean; onReadAction?: (reference: CouncilHistoryReference) => void; onEdit: (action: CouncilAction) => void; onRepair: (notes: string[], reviewRunId?: string) => Promise<void> }) {
  const names = new Map(roster.map(member => [member.id, member.name]));
  const executionActive = report.state === 'running' && Boolean(report.developmentAction) && !repairPending && !(report.discussion ?? []).some(turn => isCouncilRepairPhase(turn.phase) && !['succeeded', 'failed', 'cancelled'].includes(turn.state ?? ''));
  const discussion = (report.discussion ?? []).filter(turn => !isCouncilRepairPhase(turn.phase));
  return <div className="council-report-layout">
    <article className="council-report-reading">
      <header className="council-report-cover">
        <div className="council-report-meta"><span className="council-engine">{report.engine === 'ai' ? '模型讨论' : '规则巡检'}</span><span>{councilReportStateLabel(report.state)}</span><time>{councilWhen(report.createdAt)}</time></div>
        <h2>{report.day} 改进报告</h2>
      </header>
      {report.engine === 'ai' && <details><summary>报告依据说明</summary><p className="council-note">报告只依据开始时冻结的采样资料；未采集证据，不代表功能未实现。采集过程未执行构建或测试，不代表项目从未执行。</p></details>}
      <MarkdownContent className="council-report-summary council-prose markdown-embedded" text={report.summary || '报告还在整理中，请稍后查看原报告。'} linkMode="inert" />
      {report.engine === 'ai' && <DiscussionProgress report={report} roster={roster} />}
      {report.engine === 'rules' && <p className="council-helper">这一份来自真实项目记录和固定检查规则。成员讨论只会在模型分析真正完成后出现。</p>}
      {report.engine === 'ai' && (report.state === 'failed' || !!report.validationErrors?.length || !!report.repairAuthorization || (report.discussion ?? []).some(turn => isCouncilRepairPhase(turn.phase))) && <SynthesisRepairs key={report.id} report={report} busy={busy} pending={repairPending} onRepair={onRepair} />}
      <CouncilObservationReceipts report={report} />
      <section className="council-reading-section">
        <h3>发现与判断</h3>
        {(report.findings ?? []).length === 0 && <p className="council-helper">暂未形成发现。缺少材料不代表项目没有问题。</p>}
        {(report.findings ?? []).map(finding => <article className="council-finding" key={finding.id}>
          <span className="council-severity" data-level={finding.severity}>{finding.severity === 'critical' ? '优先核对' : finding.severity === 'warning' ? '需要关注' : '观察'}</span>
          <h4>{finding.title}</h4>
          <MarkdownContent className="council-prose markdown-embedded" text={finding.detail} linkMode="inert" />
          {finding.evidenceIds?.length > 0 && <small>依据 {finding.evidenceIds.join('、')}</small>}
        </article>)}
      </section>
      {(report.dissent ?? []).length > 0 && <section className="council-reading-section"><h3>保留的分歧</h3>{report.dissent!.map((item, index) => <MarkdownContent key={index} className="council-dissent council-prose markdown-embedded" text={item} linkMode="inert" />)}</section>}
      {Boolean(report.carryoverActions?.length) && <section className="council-reading-section"><h3>接续的未完成行动</h3><details><summary>接续记录说明</summary><p className="council-helper">沿用原行动和执行编号继续。以下是当时接续的历史快照，不代表原行动的当前状态。读取原日报可核对最新已存记录；不会修改行动。</p></details>{report.carryoverActions!.map(item => <div key={item.reportId + ":" + item.action.id}><p className="council-helper">来源日报 {item.day} · {item.reportId}</p><ActionItem action={item.action} busy />{onReadAction && <button type="button" className="council-text-button" onClick={()=>onReadAction({reportId:item.reportId,actionId:item.action.id})}>读取原日报中的这项行动</button>}</div>)}</section>}
      {(report.repairReviews ?? []).some(review => review.previousActions?.length) && <section className="council-reading-section"><h3>综合修订前的历史行动</h3><details><summary>历史行动说明</summary><p className="council-helper">以下保留当时的行动和处理历史，不作为当前行动修改，也不恢复旧审批。</p></details>{report.repairReviews!.filter(review=>review.previousActions?.length).map(review=><details key={review.requestId}><summary>原评议 {review.requestId} · {councilWhen(review.reviewedAt)}</summary>{review.previousActions!.map(action=><div key={action.id}><ActionItem action={action} busy/>{onReadAction && <button type="button" className="council-text-button" onClick={()=>onReadAction({reportId:report.id,actionId:action.id})}>读取这项历史行动的原记录</button>}</div>)}</details>)}</section>}
      <section className="council-reading-section">
        <h3>下一步行动</h3>
        <p className="council-helper">{executionActive ? report.developmentAction?.reportId === report.id ? '当前正在开发，可暂缓或不采用当前行动；已暂缓的行动可以继续实施。其余建议保持只读。' : '正在接续开发。接续行动请打开原报告处置，其余建议保持只读。' : councilActionsEditable(report) && !repairPending ? report.observationVersion === 3 ? '行动登记与实际执行分开记录。修改文件、检查结果与阻碍以执行回执为准；隔离差异仍待合入。' : '接受建议只登记决定。实施、测试和验证需要各自的记录。' : '报告尚未定稿，旧行动仅供阅读，不能登记处理决定。'}</p>
        {!(report.actions ?? []).length && <p className="council-helper">本次还没有可执行的行动建议。</p>}
        {(report.actions ?? []).map(action => <ActionItem key={action.id} action={action} busy={busy || councilActionStates(report, action, repairPending).length === 0} editLabel={report.state === 'running' && councilActionStates(report, action, repairPending).length > 0 ? action.status === 'deferred' ? '继续实施' : '暂缓或不采用' : '记录处理决定'} onEdit={() => onEdit(action)} />)}
      </section>
      <section className="council-reading-section council-discussion">
        <h3>原始讨论记录 <span>{discussion.length}</span></h3>
        {!discussion.length && <p className="council-helper">本次没有模型讨论记录。可在运行设置中核对模型分析能力。</p>}
        {discussion.map((turn, index) => <details className="council-discussion-turn" key={`${turn.agentId}:${index}`}>
          <summary><strong>{names.get(turn.agentId) ?? turn.agentId}</strong><span>{phaseLabels[turn.phase] ?? '讨论'}</span>{turn.state && <small>{reportState(turn.state)}</small>}<ChevronDown size={15} aria-hidden="true" /></summary>
          <div className="council-turn">
            <MarkdownContent className="council-prose markdown-embedded" text={turn.text || (turn.state === 'failed' ? '这一步未完成，请核对原任务记录。' : '这一步尚未返回内容，继续核对原任务。')} linkMode="inert" />
            {turn.runId && <small>任务编号 {turn.runId}</small>}
          </div>
        </details>)}
      </section>
      <p className="council-report-id">报告编号 {report.id}</p>
    </article>
    <EvidenceRail report={report} />
  </div>;
}

export default function CreativeAdminCouncilCards({ namespace }: { namespace: string }) {
  const [tick, setTick] = useState(0);
  useEffect(() => {
    const onStorage = () => setTick(value => value + 1);
    window.addEventListener('storage', onStorage);
    const timer = window.setInterval(onStorage, 1500);
    return () => { window.removeEventListener('storage', onStorage); window.clearInterval(timer); };
  }, []);
  void tick;
  const cards = listNeedsYouAdminTasks(namespace);
  if (!cards.length) return null;
  return <div className="council-creative-admin-cards" aria-label="创作管理员待拍板">
    {cards.map(task => (
      <CreativeAdminNeedsYouCard
        key={task.id}
        task={task}
        onChoose={option => {
          try {
            const all = loadCreativeAdminTasks(namespace);
            const next = all.map(item => item.id === task.id ? continueAdminTask(item, { option }) : item);
            saveCreativeAdminTasks(namespace, next);
            setTick(value => value + 1);
          } catch (error) {
            console.error(error);
          }
        }}
      />
    ))}
  </div>;
}

function Council({ owner, namespace, assistantTrigger }: { owner: boolean; namespace: string; assistantTrigger?: ReactNode }) {
  const verifiedScope = useCacheScope(), liveScope = useRef(verifiedScope); liveScope.current = verifiedScope;
  const sessionScope = useSyncExternalStore(listener => onSessionScope(() => listener()), getSessionScope, getSessionScope);
  const verifiedKey = verifiedScope ? cacheScopeKey(verifiedScope) : '';
  const actionDraftStore = useMemo(() => new CouncilActionDraftSession(namespace, verifiedScope, () => liveScope.current), [namespace, verifiedKey, sessionScope.generation]);
  const actionDrafts = useSyncExternalStore(actionDraftStore.subscribe, actionDraftStore.getSnapshot, actionDraftStore.getSnapshot);
  const [restoredActionDraft, setRestoredActionDraft] = useState<CouncilActionDraft | null>(null);
  const editReportId = useRef(''), restoreVersion = useRef(0);
  const [restoringDraft, setRestoringDraft] = useState(false);
  useEffect(() => { setEditAction(null); setRestoredActionDraft(null); return () => { restoreVersion.current++; }; }, [actionDraftStore]);
  const [pane, setPane] = useState<Pane>('reports');
  const [data, setData] = useState<CouncilOverview | null>(null);
  const [phase, setPhase] = useState<'loading' | 'ready' | 'error'>('loading');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const [selected, setSelected] = useState('');
  const [historyEngine, setHistoryEngine] = useState<'all' | 'rules' | 'ai'>('all');
  const [historyStatusFilter, setHistoryStatusFilter] = useState<'all' | 'open' | 'closed'>('all');
  const [reportQuery, setReportQuery] = useState('');
  const [report, setReport] = useState<CouncilReport | null>(null);
  const [detailPhase, setDetailPhase] = useState<'loading' | 'ready' | 'error'>('ready');
  const [signalOpen, setSignalOpen] = useState(false);
  const [signalKind, setSignalKind] = useState<SignalKind | 'all'>('all');
  const [query, setQuery] = useState('');
  const [configDraft, setConfigDraft] = useState<CouncilConfig | null>(null);
  const [configDirty, setConfigDirty] = useState(false);
  const [editAction, setEditAction] = useState<CouncilAction | null>(null);
  const [pending, setPending] = useState('');
  const [pendingRepair, setPendingRepair] = useState<CouncilRepairIntent | null>(null);
  const [checkedAt, setCheckedAt] = useState(Date.now());
  const [refreshError, setRefreshError] = useState('');
  const mounted = useRef(false);
  const loadVersion = useRef(0);
  const detailVersion = useRef(0);
  const detailId = useRef('');
  const dirtyRef = useRef(false);
  dirtyRef.current = configDirty;
  const pendingKey = `orafo:council-report:${namespace}`;
  const pendingRepairKey = `orafo:council-repair:${namespace}`;
  const signalOpener = useRef<HTMLElement | null>(null);
  const actionOpener = useRef<HTMLElement | null>(null);
  const historyReader = useMemo(() => new CouncilActionHistoryReader(namespace), [namespace, verifiedKey, sessionScope.generation]);
  const historyState = useSyncExternalStore(historyReader.subscribe, historyReader.getSnapshot, historyReader.getSnapshot);
  const historyOpener = useRef<HTMLElement | null>(null);
  const openHistory = (reference: CouncilHistoryReference) => { historyOpener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null; void historyReader.open(reference); };
  useEffect(() => { if (owner) historyReader.activate(); return () => historyReader.dispose(); }, [historyReader, owner]);
  function openSignal() { signalOpener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null; setSignalOpen(true); }
  function openAction(action: CouncilAction) {
    if (!report || councilActionStates(report, action, !!pendingRepair || !!pending).length === 0 || busy) return;
    if (!actionDraftStore.isCurrent()) { setNotice('正在核对当前账号和存档服务，暂不能开始编辑，避免未发送文字丢失。'); return; }
    if (!actionDraftStore.begin(report.id, action.id)) { setNotice('此行动有未发送的本页输入，请先核对原记录并恢复，或在恢复后明确取消。'); return; }
    actionOpener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    editReportId.current = report.id; setRestoredActionDraft(null); setEditAction(action);
  }
  function closeAction() { if (editAction) actionDraftStore.clear(editReportId.current, editAction.id); setEditAction(null); setRestoredActionDraft(null); }
  async function restoreActionDraft(reference: CouncilActionDraftReference) {
    const version = ++restoreVersion.current;
    const current = () => mounted.current && version === restoreVersion.current && actionDraftStore.isCurrent() && actionDraftStore.getSnapshot().some(draft => draft.version === reference.version);
    if (!current()) return;
    setRestoringDraft(true); setNotice('');
    try {
      const next = await councilApi.report(reference.reportId);
      if (!current()) return;
      const resolved = councilHistoryAction(next, reference), draft = actionDraftStore.read(reference.reportId, reference.actionId);
      if (!resolved.action || !draft || draft.version !== reference.version) { setNotice('原日报未返回这项行动，未发送文字仍保留；没有补造或提交决定。'); return; }
      // Only this fresh authorized GET supplies report/action content. The RAM
      // record contributes user-edited fields and its original CAS baseline.
      loadVersion.current++; detailVersion.current++; detailId.current = next.id;
      setData(previous => previous ? { ...previous, reports: previous.reports.some(report => report.id === next.id) ? previous.reports.map(report => report.id === next.id ? next : report) : [...previous.reports, next] } : previous);
      setSelected(next.id); setReport(next); setDetailPhase('ready'); setPane('reports');
      editReportId.current = next.id; setRestoredActionDraft(draft); setEditAction({ ...resolved.action, revision: draft.baseRevision });
      setNotice('已恢复本页未发送输入；没有提交决定。原版本已变化时仍须重新核对。');
    } catch (error) { if (current()) setNotice(councilError(error)); }
    finally { if (mounted.current && version === restoreVersion.current) setRestoringDraft(false); }
  }

  const load = useCallback(async (quiet = false) => {
    const version = ++loadVersion.current;
    try {
      const next = await councilApi.overview();
      if (!mounted.current || version !== loadVersion.current) return;
      setData(next); setPhase('ready'); setCheckedAt(Date.now()); setRefreshError('');
      if (!dirtyRef.current) setConfigDraft(next.config);
      setSelected(current => current || next.reports?.[0]?.id || '');
    } catch (error) {
      if (!mounted.current || version !== loadVersion.current) return;
      setCheckedAt(Date.now()); if (quiet) setRefreshError('自动更新没有完成，下面保留上次读到的记录。可刷新核对原报告。'); if (!quiet) { setPhase('error'); setNotice(councilError(error)); }
    }
  }, []);

  const readReport = useCallback(async (id: string) => {
    const version = ++detailVersion.current;
    detailId.current = id;
    setDetailPhase('loading'); setReport(null);
    try {
      const next = await councilApi.report(id);
      if (!mounted.current || version !== detailVersion.current || detailId.current !== id) return;
      setReport(next); setDetailPhase('ready');
    } catch (error) {
      if (!mounted.current || version !== detailVersion.current) return;
      setDetailPhase('error'); setNotice(councilError(error));
    }
  }, []);

  useEffect(() => {
    mounted.current = true;
    if (owner) { void load(); try { setPending(sessionStorage.getItem(pendingKey) ?? ''); const repair = JSON.parse(sessionStorage.getItem(pendingRepairKey) ?? 'null'); const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i; if (repair && typeof repair.reportId === 'string' && typeof repair.requestId === 'string' && uuid.test(repair.reportId) && uuid.test(repair.requestId) && Number.isSafeInteger(repair.expectedRevision) && repair.expectedRevision > 0 && Array.isArray(repair.reviewNotes) && repair.reviewNotes.every((note: unknown) => typeof note === 'string') && !validateCouncilRepairNotes(repair.reviewNotes) && (repair.reviewRunId === undefined || (typeof repair.reviewRunId === 'string' && uuid.test(repair.reviewRunId) && repair.reviewNotes.length > 0))) setPendingRepair({ reportId: repair.reportId, requestId: repair.requestId, expectedRevision: repair.expectedRevision, reviewNotes: repair.reviewNotes, ...(repair.reviewRunId ? { reviewRunId: repair.reviewRunId } : {}) }); } catch { /* Storage is optional. */ } }
    return () => { mounted.current = false; loadVersion.current++; detailVersion.current++; };
  }, [load, owner, pendingKey, pendingRepairKey]);

  useEffect(() => {
    if (!selected || !owner) return;
    const snapshot = data?.reports?.find(item => item.id === selected);
    if (snapshot) { detailVersion.current++; detailId.current = selected; setReport(snapshot); setDetailPhase('ready'); }
    else void readReport(selected);
  }, [selected, readReport, owner, data?.reports]);
  useEffect(() => {
    if (!owner) return;
    const refresh = () => { if (document.visibilityState === 'visible') void load(true); };
    const timer = window.setInterval(refresh, 30_000);
    window.addEventListener('focus', refresh);
    return () => { window.clearInterval(timer); window.removeEventListener('focus', refresh); };
  }, [load, owner]);

  function rememberPending(id: string) {
    setPending(id);
    try { if (id) sessionStorage.setItem(pendingKey, id); else sessionStorage.removeItem(pendingKey); } catch { /* Queries still use the in-memory original ID. */ }
  }

  function rememberRepair(value: CouncilRepairIntent | null) {
    if (value) {
      try { sessionStorage.setItem(pendingRepairKey, JSON.stringify(value)); }
      catch { throw new Error('council_repair_intent_unavailable'); }
    } else { try { sessionStorage.removeItem(pendingRepairKey); } catch { /* A retained old intent only queries the same report after reload. */ } }
    setPendingRepair(value);
  }

  async function repairSynthesis(notes: string[], reviewRunId?: string) {
    if (!report || busy || pending || pendingRepair || report.repairEligibility?.allowed !== true || !Number.isSafeInteger(report.revision)) return;
    if (report.repairEligibility.reason === 'semantic_review_ready' && reviewRunId !== councilSemanticReviewTarget(report)) return;
    const requestId = crypto.randomUUID();
    setBusy(true); setNotice('');
    try {
      const next = await councilApi.repair(report, requestId, notes, rememberRepair, reviewRunId);
      if (!mounted.current) return;
      rememberRepair(null); setSelected(next.id); setReport(next); setDetailPhase('ready');
      setNotice('综合修订已提交，继续核对同一日报的原修订任务'); await load(true);
    } catch (error) {
      if (mounted.current) { if (!councilWriteUncertain(error)) rememberRepair(null); setNotice(councilError(error)); await load(true); }
      throw error;
    } finally { if (mounted.current) setBusy(false); }
  }

  async function recoverRepair() {
    if (!pendingRepair || busy) return;
    const request = pendingRepair;
    setBusy(true);
    try {
      const next = await councilApi.report(request.reportId);
      if (!mounted.current) return;
      setSelected(next.id); setReport(next); setDetailPhase('ready'); setPane('reports');
      if (councilRepairRecorded(next, request.requestId)) { rememberRepair(null); setNotice('已取回原综合修订授权或语义评议与任务'); }
      else setNotice('原报告尚未确认这次授权编号，请继续核对，不重新提交');
      await load(true);
    } catch (error) { if (mounted.current) setNotice(councilError(error)); }
    finally { if (mounted.current) setBusy(false); }
  }

  async function createReport(mode: 'rules' | 'ai') {
    if (busy || pending) return;
    const id = crypto.randomUUID();
    rememberPending(id); setBusy(true); setNotice('');
    try {
      const next = await councilApi.createReport(id, mode);
      if (!mounted.current) return;
      rememberPending(''); setSelected(next.id); setReport(next); setDetailPhase('ready'); setPane('reports');
      setNotice(next.engine === 'ai' ? '已打开模型讨论报告，继续按原任务编号核对' : mode === 'ai' ? '今天已有规则巡检报告，已打开原报告；本次没有新建模型讨论' : '规则巡检报告已保存或取回原记录');
      await load(true);
    } catch (error) { if (mounted.current) { if (!councilWriteUncertain(error)) rememberPending(''); setNotice(councilError(error)); } }
    finally { if (mounted.current) setBusy(false); }
  }

  async function recoverPending() {
    if (!pending || busy) return;
    setBusy(true);
    try {
      const next = await councilApi.report(pending);
      if (!mounted.current) return;
      rememberPending(''); setSelected(next.id); setReport(next); setDetailPhase('ready'); setPane('reports'); setNotice('已取回原报告'); await load(true);
    } catch (error) { if (mounted.current) setNotice(councilError(error)); }
    finally { if (mounted.current) setBusy(false); }
  }

  async function saveConfig() {
    if (!configDraft || !data || busy) return;
    const observationError = validateCouncilConfig(configDraft) || validateCouncilObservationConfig(configDraft, data.capabilities.observationToolsSupported === true, data.observationLimits, data.config.observationVersion ?? 1);
    if (observationError) { setNotice(observationError); return; }
    setBusy(true); setNotice('');
    try { await councilApi.config(configDraft); if (!mounted.current) return; dirtyRef.current = false; setConfigDirty(false); setNotice('运行设置已保存'); await load(true); }
    catch (error) { if (mounted.current) { setNotice(councilError(error)); await load(true); } }
    finally { if (mounted.current) setBusy(false); }
  }

  // A background read must not destroy unsubmitted action text. Keep the old
  // editor mounted, but an obsolete revision has no writable state choices.
  const draftConflict = !!editAction && !actionDraftStore.canEdit(editReportId.current, editAction.id);
  const editStates = editAction && !draftConflict && report?.id === editReportId.current && report?.actions.some(action => action.id === editAction.id && action.revision === editAction.revision) ? councilActionStates(report, editAction, !!pendingRepair || !!pending) : [];

  async function saveAction(status: ActionStatus, verification: string) {
    if (!editAction || !report || report.id !== editReportId.current || busy || !actionDraftStore.isCurrent() || !editStates.includes(status)) return;
    setBusy(true); setNotice('');
    const draftVersion = actionDraftStore.ownedVersion(report.id, editAction.id);
    try { await councilApi.action(report.id, editAction, status, verification); if (!mounted.current) return; if(draftVersion)actionDraftStore.clear(report.id,editAction.id,draftVersion); setEditAction(null); setRestoredActionDraft(null); setNotice('处理决定已记录'); await readReport(report.id); await load(true); }
    catch (error) { if (mounted.current) { setNotice(councilError(error)); throw error; } }
    finally { if (mounted.current) setBusy(false); }
  }

  const filteredReports = (data?.reports ?? []).filter(item => (!reportQuery.trim() || [item.day, item.summary, item.id].join(' ').toLocaleLowerCase().includes(reportQuery.trim().toLocaleLowerCase())) && (historyEngine === 'all' || item.engine === historyEngine) && (historyStatusFilter === 'all' || (historyStatusFilter === 'open' ? !councilReportClosed(item.state) : councilReportClosed(item.state))));
  const reportFilters = <div className="council-signal-tools"><label>搜索日报<input type="search" aria-label="搜索历史日报" placeholder="日期、摘要或原报告ID" value={reportQuery} onChange={event => setReportQuery(event.target.value)} /></label><span role="status">近期已返回范围内 {filteredReports.length} 份匹配</span></div>;
  const heading = <header className="council-heading"><div><h1>智囊团</h1><p>查看改进报告、核对证据，记录下一步决定。</p></div><div className="council-heading-actions">{owner && data && (data.permissions?.canAct !== false) && <><button type="button" className="council-secondary" onClick={openSignal}><MessageSquarePlus size={16} />登记信号</button><button type="button" className="council-secondary council-refresh" disabled={busy} aria-label="刷新智囊团" onClick={() => { void load(); if (selected) void readReport(selected); }}><RefreshCw size={16} /></button></>}{assistantTrigger && <span className="xiaopai-inline-launcher">{assistantTrigger}</span>}</div></header>;

  if (!owner) return <main className="council">
   <CreativeAdminCouncilCards namespace={namespace} />{heading}<div className="council-empty"><ShieldCheck size={24} /><h2>智囊团由工作室所有者管理</h2><p>请使用所有者账户查看项目巡检、反馈来源和改进报告。</p></div></main>;
  if (!data && phase === 'loading') return <main className="council">
   <CreativeAdminCouncilCards namespace={namespace} />{heading}<div className="council-empty" role="status"><BrainCircuit size={24} /><h2>正在核对智囊团记录</h2><p>读取项目状态、已登记信号和历史报告。</p></div></main>;
  if (!data) return <main className="council">
   <CreativeAdminCouncilCards namespace={namespace} />{heading}<div className="council-empty"><h2>智囊团暂时没有读出来</h2><p>{notice}</p><button type="button" className="council-primary" onClick={() => { setPhase('loading'); void load(); }}>重新读取</button></div></main>;

  const visibleSignals = (data.signals ?? []).filter(item => (signalKind === 'all' || item.kind === signalKind) && `${item.title} ${item.body} ${item.sourceLabel}`.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()));
  const cap = data.capabilities;
  const daily = councilDailyStatus(data.config, data.reports ?? [], cap, checkedAt);
  const openHistoryCount = (data.reports ?? []).filter(item => !councilReportClosed(item.state)).length;
  const closedHistoryCount = (data.reports ?? []).length - openHistoryCount;
  const permissions = data.permissions;
  const canRun = permissions ? permissions.canRun : true;
  const canConfigure = permissions ? permissions.canConfigure : true;
  return <main className="council">
   <CreativeAdminCouncilCards namespace={namespace} />{heading}<HealthStrip health={data.health} polling={true} />{permissions && <p className="council-permissions" role="status" aria-label="智囊团权限">权限：{councilPermissionLabels(permissions).join(' · ')}{permissions.role === 'owner' ? ' · 所有者' : ''}{permissions.tokenScope === 'read' ? ' · 只读凭证' : ''}</p>}{councilStale(data.health.observedAt, checkedAt) && <p className="council-notice" role="status">项目状态已超过两分钟未更新，请刷新核对后再判断。</p>}<div className="council-tabs" aria-label="智囊团栏目">{panes.map(item => <button type="button" key={item.id} aria-pressed={pane === item.id} onClick={() => setPane(item.id)}>{item.label}</button>)}</div><div className="council-schedule"><strong>{daily.label}</strong><span>{daily.detail}</span></div>{refreshError && <p className="council-notice" role="status">{refreshError}</p>}{notice && <p className="council-notice" role="status">{notice}</p>}{phase === 'error' && <p className="council-helper">刷新没有完成，下面保留上一次读到的记录。</p>}{actionDrafts.length>0 && <section className="council-pending" aria-label="未发送的处理决定"><h2>本页面有未发送的处理决定</h2><p>处理决定仅在本页临时保留。人工编辑的说明另存本机，在原行动编辑框中可明确取回；状态选择与审批不会跨刷新恢复。先读取原日报和行动核对，不会自动提交。</p>{actionDrafts.map(draft=><div key={draft.reportId+':'+draft.actionId} data-action-draft-id={draft.actionId}><p style={{overflowWrap:'anywhere'}}>原日报 {draft.reportId}<br/>原行动 {draft.actionId} · 原修订 {draft.baseRevision}</p><button type="button" className="council-secondary" disabled={restoringDraft} onClick={()=>void restoreActionDraft(draft)}>{restoringDraft?'正在核对原记录…':'核对原记录并恢复输入'}</button></div>)}</section>}{pending && <div className="council-pending"><p>有一份已提交的报告需要按原编号核对。{pending}</p><button type="button" className="council-secondary" disabled={busy} onClick={() => void recoverPending()}>查询原报告</button></div>}
    {pendingRepair && <div className="council-pending"><p>有一次综合修订提交需要核对。授权请求 {pendingRepair.requestId}</p><button type="button" className="council-secondary" disabled={busy} onClick={() => void recoverRepair()}>查询原修订</button></div>}{pane === 'reports' && <><div className="council-section-heading"><div><h2>改进报告</h2><p>规则巡检与模型讨论分别保留，报告生成后仍需审阅。</p></div><div className="council-generate"><button type="button" className="council-secondary" disabled={busy || !!pending || !canRun} onClick={() => void createReport('rules')}>{busy ? '正在处理' : '生成巡检报告'}</button><button type="button" className="council-primary" disabled={busy || !!pending || !canRun || !cap.aiSupported || !data.config.aiEnabled} onClick={() => void createReport('ai')}>发起模型讨论</button></div>{!canRun && <p className="council-helper">当前凭证不能运行智囊团报告（只读）。</p>}</div>{!cap.aiSupported || !data.config.aiEnabled ? <p className="council-helper">{!cap.aiSupported ? '当前服务尚未提供模型讨论能力。' : '模型讨论尚未启用，可在运行设置中核对调用上限后开启。'}</p> : null}{data.config.observationVersion === 2 && <p className="council-helper">当前版本 2：含只读工具回合的基础讨论最多 {data.observationLimits?.baseModelCalls ?? 21} 次模型调用，另留 {data.observationLimits?.maxRepairs ?? 2} 次综合修订，按实际模型步骤计费。</p>}{reportFilters}<div className="council-history"><label>历史报告<select aria-label="选择历史报告" value={selected} onChange={event => setSelected(event.target.value)}><option value="">选择一份报告</option>{selected && !filteredReports.some(item => item.id === selected) && <option value={selected}>当前打开的原日报（筛选范围之外）</option>}{filteredReports.map(item => <option key={item.id} value={item.id}>{item.day} {item.engine === 'ai' ? '模型讨论' : '规则巡检'} · {councilWhen(item.createdAt)} · {councilReportStateLabel(item.state)}</option>)}</select></label><div className="council-history-filters"><select aria-label="筛选报告引擎" value={historyEngine} onChange={event => setHistoryEngine(event.target.value as 'all' | 'rules' | 'ai')}><option value="all">全部引擎</option><option value="rules">规则巡检</option><option value="ai">模型讨论</option></select><select aria-label="筛选报告状态" value={historyStatusFilter} onChange={event => setHistoryStatusFilter(event.target.value as 'all' | 'open' | 'closed')}><option value="all">全部状态</option><option value="open">待处理</option><option value="closed">已关闭</option></select></div><span>{filteredReports.length} / {data.reports.length} 份近期记录 · 待处理 {openHistoryCount} · 已关闭 {closedHistoryCount}</span></div>{detailPhase === 'loading' ? <div className="council-empty" role="status"><p>正在读取原报告。</p></div> : detailPhase === 'error' ? <div className="council-empty"><h2>这份报告暂时无法打开</h2><button type="button" className="council-secondary" onClick={() => void readReport(selected)}>重新读取原报告</button></div> : report ? <ReportReading report={report} roster={data.roster} busy={busy} repairPending={!!pendingRepair || !!pending} onRepair={repairSynthesis} onEdit={openAction} onReadAction={openHistory} /> : <div className="council-empty"><BrainCircuit size={28} /><h2>还没有改进报告</h2><p>生成巡检报告，核对当前项目与任务。也可以先登记反馈，作为后续讨论的材料。</p><button type="button" className="council-text-button" onClick={openSignal}>登记第一条信号</button></div>}</>}
    {pane === 'signals' && <><div className="council-section-heading"><div><h2>把反馈连回出处</h2><p>事实、观察和推断分别记录；手动链接保存为依据。版本 2 只对工具目录已启用的来源进行采样，并保留执行回执。</p></div></div><div className="council-signal-tools"><label className="council-search"><Search size={16} /><input aria-label="搜索信号" placeholder="搜索问题、反馈和来源" value={query} onChange={event => setQuery(event.target.value)} /></label><select aria-label="筛选信号类型" value={signalKind} onChange={event => setSignalKind(event.target.value as SignalKind | 'all')}><option value="all">全部类型</option>{SIGNAL_KINDS.map(kind => <option key={kind} value={kind}>{signalLabels[kind]}</option>)}</select></div><div className="council-signals">{visibleSignals.length === 0 && <div className="council-empty"><h3>{query || signalKind !== 'all' ? '没有对应的信号' : '还没有登记反馈'}</h3><p>一条信号写清发生了什么、观察时间和来源，智囊团才能核对。</p></div>}{visibleSignals.map(signal => <article key={signal.id} className="council-signal"><header><span>{signalLabels[signal.kind] ?? '反馈'}</span><span>{evidenceLabels[signal.evidenceType] ?? '待核对'}</span><time>{councilWhen(signal.observedAt)}</time></header><h3>{signal.title}</h3><p>{signal.body}</p><footer><span>{signal.sourceLabel}</span>{councilSourceUrl(signal.sourceUrl) && <a href={councilSourceUrl(signal.sourceUrl)} target="_blank" rel="noopener noreferrer">查看来源<ExternalLink size={12} /></a>}</footer></article>)}</div></>}
    {pane === 'tools' && <CouncilToolCatalog data={data} />}
    {pane === 'members' && <ProductTeamMembers config={data.config} team={data.productTeam ?? []} legacy={data.roster ?? []} />}
    {pane === 'settings' && configDraft && <><div className="council-section-heading"><div><h2>在边界内持续观察</h2><details><summary>设置范围说明</summary><p>所有设置仅作用于当前工作室。产品团队的实际改动和检查可在行动回执中查看。</p></details></div></div><ProductTeamSettings draft={configDraft} onChange={next => { setConfigDraft(next); setConfigDirty(true); }} /><form className="council-settings" onSubmit={event => { event.preventDefault(); void saveConfig(); }}><label className="council-toggle"><input type="checkbox" checked={configDraft.enabled} disabled={!cap.schedulerSupported} onChange={event => { setConfigDraft({ ...configDraft, enabled: event.target.checked }); setConfigDirty(true); }} /><span><strong>每天生成改进报告</strong><small>{cap.schedulerSupported ? '服务后台按下方时间生成，在报告列表中查看。' : '当前服务尚未运行每日调度，暂不能启用。'}</small></span></label><div className="council-settings-grid"><label>报告时间<select aria-label="报告时间" value={configDraft.dailyHour} onChange={event => { setConfigDraft({ ...configDraft, dailyHour: Number(event.target.value) }); setConfigDirty(true); }}>{Array.from({ length: 24 }, (_, hour) => <option key={hour} value={hour}>{String(hour).padStart(2, '0')}:00</option>)}</select><small>Asia/Singapore（新加坡时间）</small></label><CouncilBudgetFields config={configDraft} limits={data.observationLimits} onChange={next => { setConfigDraft(next); setConfigDirty(true); }} /></div><label className="council-toggle"><input type="checkbox" checked={configDraft.aiEnabled} disabled={!cap.aiSupported} onChange={event => { setConfigDraft({ ...configDraft, aiEnabled: event.target.checked }); setConfigDirty(true); }} /><span><strong>允许真实模型讨论</strong><small>{cap.aiSupported ? configDraft.observationVersion === 3 ? '按已保存档位读取证据、讨论，并在开启开发执行时修改隔离副本和运行检查；各模型步骤共用已保存调用上限并按真实文字任务计费。每日调度和 AI 同开时，保存后后台可能补跑当天日报并计费。' : configDraft.observationVersion === 2 ? '版本 2 的七份独立判断可使用只读工具，最多 21 次基础模型调用与 2 次综合修订；每个模型步骤按真实文字任务计费；同步保存不调用模型，每日调度和 AI 同开时后台可能补跑当天日报并计费。' : '每天基础讨论使用 14 次模型调用（7 次独立判断、6 次质询、1 次综合）。保存至少 16 次上限后，未来日报在格式或引用校验失败时最多再修订 2 次综合，按真实文字任务计费。' : '当前服务没有接入模型讨论。规则巡检可独立使用。'}</small></span></label><CouncilExecutionSetting config={configDraft} supported={cap.automaticFixes} onChange={next => { setConfigDraft(next); setConfigDirty(true); }} />{configDraft.observationVersion !== 3 && <CouncilObservationSettings config={configDraft} supported={cap.observationToolsSupported === true} limits={data.observationLimits} onChange={version => { setConfigDraft({ ...configDraft, observationVersion: version, productTeamTier: '', executionEnabled: false }); setConfigDirty(true); }} />}<div className="council-settings-boundaries"><h3>当前观察范围</h3><p><Check size={15} />当前工作室的项目状态、任务结果与已登记信号</p><p>{cap.observationToolsSupported ? '已启用工具的新版日报可按来源目录进行有界采样，实际读取范围和失败缺口以工具回执为准。' : '外部观测工具尚未接通，可先登记有出处的来源信号。'}</p><p>{configDraft.observationVersion === 3 ? '开启开发执行后，团队可在固定仓库的隔离副本修改源码、运行检查并接续未完成行动；差异待合入，不自动部署、生成媒体、采用候选或发送外部消息。' : '处理决定会保留记录；不会据此自动修改代码、部署、花费媒体积分或发送外部消息。'}</p></div><div className="council-settings-actions"><button type="submit" className="council-primary" disabled={busy || !configDirty || !canConfigure}>{busy ? '正在保存' : '保存运行设置'}</button>{!canConfigure && <p className="council-helper">当前凭证不能修改运行设置（只读）。</p>}{configDirty && <button type="button" className="council-text-button" disabled={busy} onClick={() => { setConfigDraft(data.config); setConfigDirty(false); }}>恢复已保存设置</button>}</div></form></>}
    <SignalDialog onReturnFocus={() => signalOpener.current?.focus()} open={signalOpen} busy={busy} onClose={() => setSignalOpen(false)} onSave={async signal => { setBusy(true); setNotice(''); try { await councilApi.signal(signal); if (!mounted.current) return; setSignalOpen(false); setPane('signals'); setNotice('信号已登记，生成下一份报告时会使用'); await load(true); } catch (error) { if (mounted.current) setNotice(councilError(error)); throw error; } finally { if (mounted.current) setBusy(false); } }} />
    {editAction && <ActionDialog draftNamespace={`${namespace}:${verifiedKey}:${editReportId.current}`} draftConflict={draftConflict} states={editStates} restricted={report?.state === 'running'} onReturnFocus={() => actionOpener.current?.focus()} action={editAction} busy={busy} onClose={closeAction} onSave={saveAction} initialDraft={restoredActionDraft} onDraftEdit={patch=>actionDraftStore.edit(editReportId.current,editAction.id,editAction.revision,patch)} onHistory={()=>openHistory({reportId:editReportId.current,actionId:editAction.id})} />}
    <Dialog open={!!historyState.reference} onOpenChange={open=>{if(!open)historyReader.close()}}><DialogContent className="council-dialog council-history-dialog" onCloseAutoFocus={event=>{event.preventDefault();historyOpener.current?.focus()}}><DialogHeader><DialogTitle>原日报与行动记录</DialogTitle><DialogDescription>只读核对已保存记录；返回后继续当前未保存的编辑。</DialogDescription></DialogHeader><div className="council-dialog-body">
     {historyState.reference && <p className="council-helper">原日报 {historyState.reference.reportId}<br/>原行动 {historyState.reference.actionId}</p>}
     {historyState.loading && <p role="status">正在读取原日报与行动…</p>}{historyState.error && <p role="alert" className="council-notice">{historyState.error}</p>}
     {historyState.report && <><h3>{historyState.report.day} 原日报</h3><details><summary>原日报摘要</summary><MarkdownContent className="council-prose markdown-embedded" text={historyState.report.summary} linkMode="inert"/></details>{historyState.source==='previous' && <p className="council-helper">此行动保存在原综合修订前的历史中，不能当作当前行动修改。</p>}{historyState.action ? <ActionItem action={historyState.action} busy/> : <p role="status">原日报未返回这项行动；保留原编号，没有补造历史。</p>}</>}
    </div><DialogFooter>{historyState.reference && <button type="button" className="council-secondary" disabled={historyState.loading} onClick={()=>void historyReader.open(historyState.reference!)}>重新读取原记录</button>}<button type="button" className="council-primary" onClick={()=>historyReader.close()}>返回当前编辑</button></DialogFooter></DialogContent></Dialog>
  </main>;
}

function SignalDialog({ open, busy, onClose, onSave, onReturnFocus }: { open: boolean; busy: boolean; onReturnFocus: () => void; onClose: () => void; onSave: (signal: CouncilSignal) => Promise<void> }) {
  const [kind, setKind] = useState<SignalKind>('improvement');
  const [title, setTitle] = useState(''); const [body, setBody] = useState(''); const [evidenceType, setEvidenceType] = useState<EvidenceType>('observation');
  const [observedTime, setObservedTime] = useState(councilObservedInput);
  const [sourceLabel, setSourceLabel] = useState(''); const [sourceUrl, setSourceUrl] = useState(''); const [problem, setProblem] = useState('');
  const id = useRef('');
  useEffect(() => { if (open) { id.current = crypto.randomUUID(); setObservedTime(councilObservedInput()); setProblem(''); } }, [open]);
  async function save() {
    const signal: CouncilSignal = { id: id.current, kind, title, body, evidenceType, sourceLabel, sourceUrl, observedAt: councilObservedAt(observedTime) };
    const validation = validateCouncilSignal(signal); if (validation) { setProblem(validation); return; }
    try { await onSave(signal); setTitle(''); setBody(''); setSourceLabel(''); setSourceUrl(''); }
    catch (error) { setProblem(councilError(error)); }
  }
  return <Dialog open={open} onOpenChange={value => { if (!value && !busy) onClose(); }}><DialogContent className="council-dialog" onCloseAutoFocus={event => { event.preventDefault(); onReturnFocus(); }}><DialogHeader><DialogTitle>登记一条信号</DialogTitle><DialogDescription>写清问题与出处。链接会保存，当前不会自动抓取网页。</DialogDescription></DialogHeader><form onSubmit={event => { event.preventDefault(); void save(); }}><div className="council-dialog-body"><div className="council-form-grid"><label>类型<select value={kind} onChange={event => setKind(event.target.value as SignalKind)}>{SIGNAL_KINDS.map(item => <option key={item} value={item}>{signalLabels[item]}</option>)}</select></label><label>依据性质<select value={evidenceType} onChange={event => setEvidenceType(event.target.value as EvidenceType)}>{Object.entries(evidenceLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select></label></div><label>标题<input required maxLength={120} value={title} onChange={event => setTitle(event.target.value)} placeholder="例如：首次进入画布时找不到保存状态" /></label><label>具体情况<textarea required maxLength={6000} value={body} onChange={event => setBody(event.target.value)} placeholder="发生了什么、影响谁、有什么依据，以及哪些还只是猜测" /></label><label>来源名称<input required maxLength={200} value={sourceLabel} onChange={event => setSourceLabel(event.target.value)} placeholder="例如：我的使用反馈、访谈记录、竞品官方说明" /></label><label>来源链接（可选）<input type="url" maxLength={2000} value={sourceUrl} onChange={event => setSourceUrl(event.target.value)} placeholder="https://" /></label><label>观察时间（新加坡时间）<input type="datetime-local" required value={observedTime} onChange={event => setObservedTime(event.target.value)} /></label><p className="council-helper">填写实际观察时间。原始材料的发表日期请写在具体情况中，不以登记日期代替。</p>{problem && <p className="council-notice" role="alert">{problem}</p>}</div><DialogFooter><button type="button" className="council-secondary" disabled={busy} onClick={onClose}>取消</button><button type="submit" className="council-primary" disabled={busy}>{busy ? '正在登记' : '登记信号'}</button></DialogFooter></form></DialogContent></Dialog>;
}

export function ActionStatusSelect({ status, states, resume = false, onChange }: { status: ActionStatus; states: ActionStatus[]; resume?: boolean; onChange: (status: ActionStatus) => void }) {
  return <label>处理状态<select aria-label="处理状态" value={status} onChange={event => onChange(event.target.value as ActionStatus)}>{states.map(value => <option key={value} value={value}>{resume && value === 'accepted' ? '继续实施' : actionLabels[value]}</option>)}</select></label>;
}

function ActionDialog({ draftNamespace, action, states, restricted, busy, onClose, onSave, onReturnFocus, onHistory, initialDraft, onDraftEdit, draftConflict = false }: { draftNamespace: string; draftConflict?: boolean; action: CouncilAction; states: ActionStatus[]; restricted: boolean; busy: boolean; onReturnFocus: () => void; onClose: () => void; onSave: (status: ActionStatus, verification: string) => Promise<void>; onHistory?: () => void; initialDraft?: CouncilActionDraft | null; onDraftEdit?: (patch: {verification?:string;status?:ActionStatus})=>boolean }) {
  const [status, setStatus] = useState<ActionStatus>(initialDraft?.status ?? (states.includes(action.status) ? action.status : states[0] ?? action.status)); const [verification, setVerification] = useState(initialDraft?.verification ?? action.verification ?? ''); const [problem, setProblem] = useState('');
  const privateText = useEditorDraft([draftNamespace, action.id, 'decision-description'], value => value && typeof value === 'object' && typeof (value as {text?:unknown}).text === 'string' && (value as {text:string}).text.length <= 4000 ? { text: (value as {text:string}).text } : null);
  const rememberDraft = (patch: {verification?:string;status?:ActionStatus}) => { if (patch.verification !== undefined) privateText.client.setValue({ text: patch.verification }); if (onDraftEdit?.(patch) === false) setProblem('这项行动的本页输入版本已在另一处变化。本框文字仍在，未覆盖或重建恢复记录；请关闭后重新核对。'); };
  return <Dialog open onOpenChange={value => { if (!value && !busy) onClose(); }}><DialogContent className="council-dialog" onCloseAutoFocus={event => { event.preventDefault(); onReturnFocus(); }}><DialogHeader><DialogTitle>记录处理决定</DialogTitle><DialogDescription>{action.title}</DialogDescription></DialogHeader><form onSubmit={event => { event.preventDefault(); if (!states.includes(status)) { setProblem('行动可选状态已改变，请关闭后重新核对'); return; } if (status === 'verified' && !verification.trim()) { setProblem('请写下验证方式和结果，再标为已验证'); return; } void onSave(status, verification).then(() => { if (privateText.client.getSnapshot().value?.text === verification) privateText.client.setValue(null); }).catch(error => setProblem(councilError(error))); }}><div className="council-dialog-body"><EditorDraftStatus snapshot={privateText.snapshot} onRestore={id => privateText.client.restore(id)} />{privateText.snapshot.value && <button type="button" className="council-secondary" disabled={busy || draftConflict} onClick={() => { const value = privateText.client.getSnapshot().value; if (value) { setVerification(value.text); rememberDraft({verification:value.text}); } }}>取回本机未提交说明（不恢复状态选择）</button>}{draftConflict && <p className="council-notice" role="status">这项行动的本页输入版本已在另一处变化。本框文字仍在，未覆盖或重建恢复记录；请关闭后重新核对。</p>}{!states.length && !draftConflict && <p className="council-notice" role="status">原行动版本或可用操作已变化，未发送文字仍保留；请核对后再明确编辑。</p>}<ActionStatusSelect status={status} states={states.length?states:[status]} resume={restricted && action.status === 'deferred'} onChange={value=>{setStatus(value);rememberDraft({status:value})}} /><label>决定说明与验证记录<textarea maxLength={4000} value={verification} onChange={event => {setVerification(event.target.value);rememberDraft({verification:event.target.value})}} placeholder="写明处理理由、实施位置、验证方法与结果" /></label><p className="council-helper">{restricted ? '当前只调整这项原执行的暂缓、不采用或继续实施决定。不会改写原Run编号；恢复后继续原执行。' : '这里只登记工作流。标为已验证时需要留下可核对的验证结果。'}</p>{problem && <p className="council-notice" role="alert">{problem}</p>}</div><DialogFooter>{onHistory && <button type="button" className="council-secondary council-history-open" onClick={onHistory}>查看已记录处理历史</button>}<button type="button" className="council-secondary" disabled={busy} onClick={onClose}>取消</button><button type="submit" className="council-primary" disabled={busy || !states.includes(status)}>{busy ? '正在保存' : '保存决定'}</button></DialogFooter></form></DialogContent></Dialog>;
}

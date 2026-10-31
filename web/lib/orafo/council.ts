import { api, OrafoApiError } from './http';

export const SIGNAL_KINDS = ['requirement', 'improvement', 'error', 'market', 'competitor', 'correction'] as const;
export type SignalKind = typeof SIGNAL_KINDS[number];
export const signalLabels: Record<SignalKind, string> = { requirement: '潜在需求', improvement: '改进建议', error: '错误反馈', market: '市场反馈', competitor: '竞品分析', correction: '事实修正' };
export const evidenceLabels = { fact: '事实', observation: '观察', inference: '推断' } as const;
export type EvidenceType = keyof typeof evidenceLabels;
export const ACTION_STATES = ['proposed', 'accepted', 'in_progress', 'verified', 'rejected', 'deferred'] as const;
export type ActionStatus = typeof ACTION_STATES[number];
export const actionLabels: Record<ActionStatus, string> = { proposed: '待决策', accepted: '已接受', in_progress: '实施中', verified: '已验证', rejected: '不采用', deferred: '暂缓' };

export type CouncilConfig = { enabled: boolean; aiEnabled: boolean; dailyHour: number; timezone: string; maxModelCalls: number; maxOutputTokens: number; revision: number; observationVersion?: 1 | 2 | 3; productTeamTier?: 'duty' | 'full' | ''; executionEnabled?: boolean; productTeamTools?: boolean };
export type CouncilMember = { id: string; name: string; perspective: string; challenge: string; may?: string; mustNot?: string; deliver?: string };
export type CouncilSignal = { id: string; kind: SignalKind; title: string; body: string; evidenceType: EvidenceType; sourceLabel: string; sourceUrl?: string; observedAt: string; createdAt?: string };
export type CouncilEvidence = { id: string; type: EvidenceType; label: string; detail: string; source: string; observedAt: string };
export type CouncilHealth = { projects: number; activeRuns: number; failedRuns: number; unknownRuns: number; observedAt: string; evidence: CouncilEvidence[]; gaps: string[] };
export type CouncilExecution = { id: string; state: 'queued' | 'running' | 'succeeded' | 'failed' | 'blocked' | 'unknown'; changedFiles: string[]; checks: { name: string; exitCode: number; output: string }[]; error?: string; updatedAt?: string; runId?: string; runIds?: string[]; schedulerReportId?: string; step?: number; planHash?: string; diff?: string; worktreeRef?: string };
export type CouncilActionEvent = { from: string; to: string; verification: string; actorId: string; changedAt: string };
export type CouncilAction = { id: string; title: string; rationale: string; priority: string; status: ActionStatus; verification: string; revision: number; history?: CouncilActionEvent[]; execution?: CouncilExecution; executionAttempts?: CouncilExecution[] };
export type CouncilObservationTool = { id: string; title: string; version: 2; effectClass: 'read'; availability: 'available' | 'unavailable'; scope: string; description: string; gaps: string[] };
export type CouncilExternalSource = { id: string; title: string; url: string; sourceType: string; format: string; enabled: boolean; coverage: string };
export type CouncilObservationLimits = { maxIndependentSteps: number; maxToolsPerTurn: number; baseModelCalls: number; maxRepairs: number; minimumModelCalls: number; maxReceiptBytes: number };
export type CouncilObservationReceipt = { id: string; toolName: string; toolVersion: 2; runId: string; callId: string; step: number; status: 'observed' | 'unavailable' | 'denied' | 'failed'; observedAt: string; sourceType: string; sourceUrl?: string; publishedAt?: string; fetchedAt?: string; coverage: string; gaps: string[]; data: Record<string, unknown>; contentHash: string };
export type CouncilExternalObservationData = { sourceId: string; sourceTitle: string; sourceURL: string; sourceType: string; format: string; status: 'ok' | 'unavailable' | 'no_content' | 'no_matches'; publishedAt?: string; fetchedAt: string; consumedAt: string; sha256: string; lastModified?: string; failureStage?: string; httpStatus?: number; cached: boolean; trust: 'untrusted_source_data'; items: { title: string; url: string; publishedAt?: string; excerpt: string; points?: number; comments?: number }[]; coverage: { observedItems: number; returnedItems: number; maxItems: number; bytesFetched: number; contentTruncated: boolean; queryAppliedLocally: boolean; scope: string }; gaps: string[] };
export type CouncilReport = {
  id: string; day: string; state: string; engine: 'rules' | 'ai'; createdAt: string; summary: string;
  revision?: number; updatedAt?: string; config?: CouncilConfig;
  health: CouncilHealth; development?: CouncilEvidence[]; developmentCaptured?: boolean; findings: { id: string; title: string; detail: string; severity: 'critical' | 'warning' | 'info'; evidenceIds: string[] }[];
  discussion: { agentId: string; phase: string; text: string; runId?: string; state?: string }[];
  dissent?: string[];
  validationErrors?: { runId: string; phase: string; code: string; message: string; recordedAt: string }[];
  repairEligibility?: { allowed: boolean; reason: string; remaining: number; requiresBudgetApproval: boolean };
  repairAuthorization?: { requestId: string; actorId: string; approvedAt: string; configRevision: number; originalMaxModelCalls: number; maxRepairs: number; maxOutputTokens: number; reviewNotes?: string[] };
  repairReviews?: { requestId: string; targetRunId: string; actorId: string; reviewedAt: string; reviewNotes: string[]; previousActions?: CouncilAction[] }[];
  observationVersion?: 1 | 2 | 3; observations?: CouncilObservationReceipt[];
  carryoverActions?: { reportId: string; day: string; action: CouncilAction }[]; carryoverCaptured?: boolean; developmentAction?: { reportId: string; actionId: string; executionId: string };
  actions: CouncilAction[]; gaps: string[]; signals?: CouncilSignal[];
};

export function councilConfigCallRange(config: Pick<CouncilConfig, 'observationVersion' | 'productTeamTier' | 'executionEnabled'>) {
  if (config.observationVersion === 3) return { min: (config.productTeamTier === 'full' ? 44 : 21) + (config.executionEnabled ? 6 : 0), max: 64 };
  return { min: config.observationVersion === 2 ? 23 : 14, max: 24 };
}

export function chooseCouncilProfile(config: CouncilConfig, version: 1 | 2 | 3, tier?: 'duty' | 'full'): CouncilConfig {
  const next = { ...config, observationVersion: version, productTeamTier: version === 3 ? (tier ?? 'duty') : '', ...(version !== 3 ? { executionEnabled: false } : {}) } as CouncilConfig;
  const range = councilConfigCallRange(next);
  const previous = Number.isSafeInteger(config.maxModelCalls) ? config.maxModelCalls : range.min;
  return { ...next, maxModelCalls: Math.max(range.min, Math.min(range.max, previous)) };
}

export function validateCouncilConfig(config: CouncilConfig) {
  if (config.observationVersion === 3 && config.productTeamTier !== 'duty' && config.productTeamTier !== 'full') return '请选择产品团队值日档或全员档';
  const range = councilConfigCallRange(config);
  if (!Number.isSafeInteger(config.maxModelCalls) || config.maxModelCalls < range.min || config.maxModelCalls > range.max) return '当前档位需保存 ' + range.min + ' 至 ' + range.max + ' 次模型调用上限';
  if (!Number.isSafeInteger(config.maxOutputTokens) || config.maxOutputTokens < 256 || config.maxOutputTokens > 4000) return '单次输出上限需为 256 至 4000 token';
  return '';
}

export function councilActionExecutionLabel(action: CouncilAction) {
  if (!action.execution?.id) return action.status === 'in_progress' ? '实施已登记 · 无执行回执' : actionLabels[action.status];
  if (action.status === 'deferred' && ['queued', 'running'].includes(action.execution.state)) return '已暂缓 · 保留原执行';
  return ({ queued: '等待执行', running: '正在执行', succeeded: '执行完成 · 待评阅', failed: '执行未通过', blocked: '执行受阻', unknown: '执行结果待核对' } as const)[action.execution.state] ?? '执行状态待核对';
}

export function isCouncilRepairPhase(phase: string) {
  return /^synthesis_repair_[12]$/.test(phase);
}

export function councilRepairReason(reason?: string) {
  if (reason === 'semantic_review_ready') return '可提交语义评议，使用原授权剩余的一次综合修订；原讨论与首次修订完整保留。';
  if (reason === 'actions_disposed') return '已有行动处理记录，不能用新综合内容覆盖已登记的决定。';
  return ({ ready: '仅修订综合内容，原十四轮讨论完整保留。', ai_disabled: '模型讨论已关闭，请先核对运行设置。', budget_required: '额外修订预算不足，请先保存足够的模型调用上限。', original_incomplete: '原十四轮尚未全部完成，只能继续核对原任务。', synthesis_valid: '综合内容已通过格式与引用校验，观点和行动仍需人工审阅。', report_not_failed: '当前报告不处于可追加综合修订的失败状态。', already_running: '原综合或修订任务尚未结束，请继续核对原任务。', repair_limit_reached: '已达到最多两次综合修订，不再追加模型调用。', report_expired: '旧日报不能新开修订；已经授权的原修订仍可继续查询。' } as Record<string, string>)[reason ?? ''] ?? '当前报告不满足综合修订条件，请刷新核对。';
}

export function councilRepairNotes(value: string) {
  return value.split(/\r?\n/).map(note => note.trim()).filter(Boolean);
}

export function validateCouncilRepairNotes(notes: readonly string[]) {
  if (notes.length > 12) return '修订要求最多写 12 条，每行一条';
  if (notes.some(note => !note.trim() || [...note].length > 800)) return '每条修订要求写 800 字以内';
  if (notes.reduce((sum, note) => sum + [...note].length, 0) > 6000) return '修订要求合计写 6000 字以内';
  return '';
}
export type CouncilPermissions = { role: string; tokenScope: string; canObserve: boolean; canRun: boolean; canAct: boolean; canConfigure: boolean };
export type CouncilOverview = { config: CouncilConfig; roster: CouncilMember[]; productTeam?: CouncilMember[]; signals: CouncilSignal[]; reports: CouncilReport[]; health: CouncilHealth; tools?: CouncilObservationTool[]; sources?: CouncilExternalSource[]; observationLimits?: CouncilObservationLimits; capabilities: { schedulerSupported: boolean; aiSupported: boolean; externalMonitoring: boolean; automaticFixes: boolean; pollSeconds: number; observationToolsSupported?: boolean }; permissions?: CouncilPermissions };

/** Labels for the server permissions object; missing flags stay off without inventing access. */
export function councilPermissionLabels(permissions: CouncilPermissions): string[] {
  const labels: string[] = [];
  if (permissions.canObserve) labels.push('可观察');
  if (permissions.canRun) labels.push('可运行');
  if (permissions.canAct) labels.push('可记录行动');
  if (permissions.canConfigure) labels.push('可配置');
  if (!labels.length) labels.push('无写入权限');
  return labels;
}

export type CouncilRepairIntent = Readonly<{ reportId: string; requestId: string; expectedRevision: number; reviewNotes: readonly string[]; reviewRunId?: string }>;

export function councilRepairRecorded(report: Pick<CouncilReport, 'repairAuthorization' | 'repairReviews'>, requestId: string) {
  return report.repairAuthorization?.requestId === requestId || report.repairReviews?.some(review => review.requestId === requestId) === true;
}

export function councilSemanticReviewTarget(report: Pick<CouncilReport, 'repairEligibility' | 'discussion'>) {
  if (report.repairEligibility?.allowed !== true || report.repairEligibility.reason !== 'semantic_review_ready' || report.repairEligibility.remaining !== 1) return undefined;
  const repairs = (report.discussion ?? []).filter(turn => isCouncilRepairPhase(turn.phase));
  if (repairs.length !== 1 || repairs[0].phase !== 'synthesis_repair_1' || repairs[0].state !== 'succeeded') return undefined;
  const runId = repairs[0].runId;
  return runId && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(runId) ? runId : undefined;
}

function validId(id: string) {
  if (!/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(id)) throw new Error('invalid_council_id');
  return id;
}

export function councilSourceUrl(value?: string): string | undefined {
  if (!value) return undefined;
  try { const url = new URL(value); return ['https:', 'http:'].includes(url.protocol) && !url.username && !url.password ? url.href : undefined; } catch { return undefined; }
}

export function councilWhen(value?: string, withTime = true) {
  if (!value || Number.isNaN(Date.parse(value))) return '时间未提供';
  return new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Singapore', month: '2-digit', day: '2-digit', ...(withTime ? { hour: '2-digit', minute: '2-digit', hour12: false } : {}) }).format(new Date(value));
}

export function councilStale(value?: string, now = Date.now()) {
  return !value || Number.isNaN(Date.parse(value)) || now - Date.parse(value) > 120_000;
}

export function councilObservedInput(value = Date.now()) {
  return new Date(value + 8 * 60 * 60 * 1000).toISOString().slice(0, 16);
}

export function councilObservedAt(value: string) {
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(value)) return '';
  const date = new Date(`${value}:00+08:00`);
  return Number.isNaN(date.getTime()) ? '' : date.toISOString();
}

export function councilStateLabel(state?: string) {
  return ({ pending: '等待分析', queued: '等待分析', running: '正在讨论', generating: '正在讨论', completed: '已完成', succeeded: '已完成', ready: '已完成', failed: '分析失败', cancelled: '已取消', unknown: '结果待核对', unknown_outcome: '结果待核对', waiting_input: '等待处理', waiting_approval: '等待确认', waiting_external: '等待原回执', paused: '已暂停', interrupted: '中断待核对' } as Record<string, string>)[state ?? ''] ?? '待核对';
}

export function councilReportStateLabel(state?: string) {
  return state === 'succeeded' || state === 'completed' || state === 'ready' ? '已生成 · 待审' : councilStateLabel(state);
}

/** Terminal report states count as closed for the history overview; anything
 * else (queued, running, unknown, waiting) stays open until it settles. */
export function councilReportClosed(state?: string) {
  return state === 'succeeded' || state === 'completed' || state === 'ready' || state === 'failed' || state === 'cancelled';
}

export function councilActionsEditable(report: Pick<CouncilReport, 'state'> | null) {
  return report?.state === 'succeeded';
}

export function councilValidationLabel(code: string) {
  if (code === 'owner_review_rejected') return '内容评议要求再修订，原文已保留。';
  if (code === 'invalid_synthesis') return '综合内容未通过格式或引用校验，原文已保留。';
  return '综合内容有待核对的校验记录，原文已保留。';
}

export function councilDiscussionProgress(report: Pick<CouncilReport, 'discussion'>, roster: CouncilMember[]) {
  const discussed = report.discussion ?? [];
  const product = discussed.some(turn => turn.agentId === 'editor' || /^(?:pm|dev|qa|ui|strategy|market)-/.test(turn.agentId));
  const members = roster.map(member => member.id);
  const phases = product
    ? (['independent', 'challenge', 'synthesis'] as const).map(id => ({ id, label: id === 'independent' ? '独立判断' : id === 'challenge' ? '交叉质询' : '综合决策', agents: [...new Set(discussed.filter(turn => turn.phase === id).map(turn => turn.agentId))] }))
    : [{ id: 'independent', label: '独立判断', agents: members }, { id: 'challenge', label: '交叉质询', agents: members.filter(id => id !== 'moderator') }, { id: 'synthesis', label: '综合决策', agents: members.includes('moderator') ? ['moderator'] : [] }];
  return phases.map(phase => {
    const turns = phase.agents.map(id => report.discussion?.find(turn => turn.agentId === id && turn.phase === phase.id));
    return { id: phase.id, label: phase.label, total: phase.agents.length, completed: turns.filter(turn => turn?.state === 'succeeded').length, started: turns.filter(turn => Boolean(turn?.runId)).length };
  });
}

export function councilDailyStatus(config: CouncilConfig, reports: CouncilReport[], capabilities: Pick<CouncilOverview['capabilities'], 'schedulerSupported' | 'aiSupported'>, now = Date.now()) {
  if (!capabilities.schedulerSupported) return { label: '每日调度尚未接通', detail: '当前服务未提供每日调度，可手动读取或生成报告。' };
  if (!config.enabled) return { label: '每日报告已关闭', detail: '保存开启设置后，由服务后台按约定时间检查。' };
  if (config.aiEnabled && !capabilities.aiSupported) return { label: '模型日报暂时无法生成', detail: '当前文字模型能力不可用，请先核对服务和原任务状态。' };
  try {
    const parts = new Intl.DateTimeFormat('en-CA', { timeZone: config.timezone, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', hourCycle: 'h23' }).formatToParts(now);
    const part = (type: string) => parts.find(item => item.type === type)?.value ?? '';
    const day = `${part('year')}-${part('month')}-${part('day')}`;
    const engine = config.aiEnabled ? 'ai' : 'rules';
    const today = reports.find(report => report.day === day && report.engine === engine);
    const clock = `${String(config.dailyHour).padStart(2, '0')}:00`;
    if (today?.state === 'running') return { label: today.repairAuthorization || today.discussion?.some(turn => isCouncilRepairPhase(turn.phase)) ? '今日日报正在修订' : '今日日报正在生成', detail: `继续核对今天的原报告；下一次日报预计明天 ${clock}（${config.timezone}）。` };
    if (today) return { label: `下次日报预计明天 ${clock}`, detail: `今天的${engine === 'ai' ? '模型讨论' : '规则巡检'}报告已保留。服务运行时每 30 秒检查调度（${config.timezone}）。` };
    if (Number(part('hour')) < config.dailyHour) return { label: `下次日报预计今天 ${clock}`, detail: `服务运行时每 30 秒检查调度（${config.timezone}），结果保存在改进报告中。` };
    return { label: `今天 ${clock} 已到，等待后台调度`, detail: `尚未读到今天的${engine === 'ai' ? '模型讨论' : '规则巡检'}报告；请刷新核对。服务运行时每 30 秒检查（${config.timezone}）。` };
  } catch {
    return { label: '日报时间需要核对', detail: '已保存的时区无法识别，请核对运行设置。' };
  }
}

export function councilError(error: unknown) {
  if (error instanceof Error && error.message === 'council_repair_intent_unavailable') return '浏览器未能保存修订请求编号，本次未发送。请核对浏览器存储后再试。';
  if (error instanceof OrafoApiError) {
    if (error.status === 401) return '登录已失效，请重新登录后再打开智囊团';
    if (error.code === 'csrf_failed') return '会话校验没有通过，请重新加载工作台后再试';
    if (error.status === 403) return '只有工作室所有者可以使用智囊团';
    if (error.status === 404) return '当前服务尚未提供智囊团，或这份报告还未生成';
    if (error.status === 409) return '记录已更新，请刷新后核对最新内容再保存';
    if (error.code === 'dependency_unavailable') return '当前文字模型或调度服务暂时不可用，请核对服务后刷新原报告';
    if (error.status === 0) return '暂时无法连接服务。已提交的报告请按原编号查询';
    if (error.status === 422 || error.status === 400) return '内容未通过检查，请核对填写范围、时间和来源';
  }
  return '这次操作没有完成，请刷新核对后再试';
}

export function councilWriteUncertain(error: unknown) {
  if (error instanceof OrafoApiError && error.code === 'dependency_unavailable') return false;
  return !(error instanceof OrafoApiError) || error.status === 0 || error.status >= 500;
}

export function availableActionStates(current: ActionStatus) {
  return ACTION_STATES.filter(state => state === current || ((state !== 'in_progress' || current === 'accepted') && (state !== 'verified' || current === 'in_progress')));
}

export function councilActionStates(report: CouncilReport | null, action: CouncilAction, repairPending = false): ActionStatus[] {
  if (!report || repairPending) return [];
  if (councilActionsEditable(report)) return availableActionStates(action.status);
  if (report.state !== 'running' || (report.observationVersion ?? report.config?.observationVersion) !== 3) return [];
  if ((report.discussion ?? []).some(turn => isCouncilRepairPhase(turn.phase) && !['succeeded', 'failed', 'cancelled'].includes(turn.state ?? ''))) return [];
  const current = report.developmentAction;
  if (!current || current.reportId !== report.id || current.actionId !== action.id || !action.execution?.id || current.executionId !== action.execution.id) return [];
  if (action.status === 'rejected' || action.status === 'verified') return [];
  return action.status === 'deferred' ? ['accepted', 'rejected'] : ['deferred', 'rejected'];
}

export function validateCouncilSignal(signal: Omit<CouncilSignal, 'id' | 'createdAt'>) {
  if (!SIGNAL_KINDS.includes(signal.kind)) return '请选择信号类型';
  if (!signal.title.trim() || [...signal.title.trim()].length > 120) return '请填写 120 字以内的标题';
  if (!signal.body.trim() || [...signal.body.trim()].length > 6000) return '请填写 6000 字以内的具体情况';
  if (!signal.sourceLabel.trim() || [...signal.sourceLabel.trim()].length > 200) return '请填写 200 字以内的来源名称';
  if (!Object.hasOwn(evidenceLabels, signal.evidenceType)) return '请区分事实、观察和推断';
  if (!signal.observedAt || Number.isNaN(Date.parse(signal.observedAt))) return '请填写有效的观察时间';
  if (signal.sourceUrl && !councilSourceUrl(signal.sourceUrl)) return '来源链接只接受不含账户密码的 http 或 https 地址';
  return '';
}

export const councilApi = {
  overview: () => api.request<CouncilOverview>('GET', '/council'),
  config: (config: CouncilConfig) => { const { revision, ...values } = config; return api.request<CouncilConfig>('PATCH', '/council/config', { ...values, expectedRevision: revision }); },
  signal: (signal: CouncilSignal) => api.request<CouncilSignal>('POST', '/council/signals', { id: validId(signal.id), kind: signal.kind, title: signal.title.trim(), body: signal.body.trim(), evidenceType: signal.evidenceType, sourceLabel: signal.sourceLabel.trim(), ...(signal.sourceUrl ? { sourceUrl: signal.sourceUrl.trim() } : {}), observedAt: signal.observedAt }),
  report: (id: string) => api.request<CouncilReport>('GET', `/council/reports/${validId(id)}`),
  createReport: (id: string, mode: 'rules' | 'ai') => api.request<CouncilReport>('POST', '/council/reports', { id: validId(id), mode }),
  action: (reportId: string, action: CouncilAction, status: ActionStatus, verification: string) => api.request<CouncilReport>('PATCH', `/council/reports/${validId(reportId)}/actions/${encodeURIComponent(action.id)}`, { status, verification: verification.trim(), expectedRevision: action.revision }),
  repair: (report: Pick<CouncilReport, 'id' | 'revision'>, requestId: string, reviewNotes: readonly string[], persist: (intent: CouncilRepairIntent) => void, reviewRunId?: string) => {
    if (!Number.isSafeInteger(report.revision) || (report.revision ?? 0) < 1) throw new Error('invalid_council_revision');
    const notesError = validateCouncilRepairNotes(reviewNotes);
    if (notesError || (reviewRunId && !reviewNotes.length)) throw new Error('invalid_council_repair_notes');
    const intent: CouncilRepairIntent = Object.freeze({ reportId: validId(report.id), requestId: validId(requestId), expectedRevision: report.revision!, reviewNotes: Object.freeze([...reviewNotes]), ...(reviewRunId ? { reviewRunId: validId(reviewRunId) } : {}) });
    persist(intent);
    return api.request<CouncilReport>('POST', `/council/reports/${intent.reportId}/repair`, { id: intent.requestId, expectedRevision: intent.expectedRevision, ...(intent.reviewNotes.length ? { reviewNotes: intent.reviewNotes } : {}), ...(intent.reviewRunId ? { reviewRunId: intent.reviewRunId } : {}) });
  },
};

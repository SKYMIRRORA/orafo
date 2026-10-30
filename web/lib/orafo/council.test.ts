import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, OrafoApiError } from './http';
import { availableActionStates, councilActionsEditable, councilActionStates, councilActionExecutionLabel, councilConfigCallRange, chooseCouncilProfile, validateCouncilConfig, councilApi, councilDailyStatus, councilDiscussionProgress, councilError, councilObservedAt, councilObservedInput, councilPermissionLabels, councilRepairNotes, councilRepairReason, councilRepairRecorded, councilSemanticReviewTarget, councilReportStateLabel, councilReportClosed, councilSourceUrl, councilStateLabel, councilStale, councilValidationLabel, councilWhen, councilWriteUncertain, isCouncilRepairPhase, validateCouncilRepairNotes, validateCouncilSignal, type CouncilAction, type CouncilConfig, type CouncilMember, type CouncilPermissions, type CouncilRepairIntent, type CouncilReport, type CouncilSignal } from './council';

const id = 'ddfb3093-b421-4a2b-bc1a-bc1866c14fd1';
const reportId = 'a8db873b-0a94-4f9a-87ac-123456789abc';
const signal: CouncilSignal = { id, kind: 'error', title: '保存后缺少状态', body: '刷新后仍显示未保存，请核对任务记录。', evidenceType: 'observation', sourceLabel: '使用反馈', sourceUrl: 'https://example.com/feedback', observedAt: '2026-10-20T02:00:00Z' };

afterEach(() => vi.restoreAllMocks());

describe('council permissions perception', () => {
  it('labels observe/run/act/configure from server flags without inventing access', () => {
    const full: CouncilPermissions = { role: 'owner', tokenScope: '', canObserve: true, canRun: true, canAct: true, canConfigure: true };
    expect(councilPermissionLabels(full)).toEqual(['可观察', '可运行', '可记录行动', '可配置']);
    const readOnly: CouncilPermissions = { role: 'owner', tokenScope: 'read', canObserve: true, canRun: false, canAct: false, canConfigure: false };
    expect(councilPermissionLabels(readOnly)).toEqual(['可观察']);
    expect(councilPermissionLabels({ role: 'owner', tokenScope: 'read', canObserve: false, canRun: false, canAct: false, canConfigure: false })).toEqual(['无写入权限']);
  });
});

describe('council source and evidence boundaries', () => {
  it('keeps public source URLs and refuses executable URLs or credentials', () => {
    expect(councilSourceUrl('https://example.com/article')).toBe('https://example.com/article');
    for (const url of ['javascript:alert(1)', 'data:text/html,hello', 'file:///private', 'https://name:secret@example.com/', '/relative']) expect(councilSourceUrl(url)).toBeUndefined();
    expect(validateCouncilSignal({ ...signal, sourceUrl: 'https://name:secret@example.com/' })).toContain('账户密码');
  });

  it('keeps server text bounds and explicit source classification', () => {
    expect(validateCouncilSignal(signal)).toBe('');
    expect(validateCouncilSignal({ ...signal, title: '字'.repeat(121) })).toContain('120');
    expect(validateCouncilSignal({ ...signal, body: '字'.repeat(6001) })).toContain('6000');
    expect(validateCouncilSignal({ ...signal, sourceLabel: ' ' })).toContain('来源名称');
    expect(validateCouncilSignal({ ...signal, observedAt: 'not a date' })).toContain('时间');
  });

  it('uses Singapore time even when the host is in another timezone', () => {
    expect(councilWhen('2026-10-20T01:00:00Z')).toContain('09:00');
    expect(councilWhen('invalid')).toBe('时间未提供');
    expect(councilStale('2026-10-20T01:00:00Z', Date.parse('2026-10-20T01:01:59Z'))).toBe(false);
    expect(councilStale('2026-10-20T01:00:00Z', Date.parse('2026-10-20T01:02:01Z'))).toBe(true);
    expect(councilStale(undefined)).toBe(true);
    expect(councilObservedInput(Date.parse('2026-10-20T01:00:00Z'))).toBe('2026-10-20T09:00');
    expect(councilObservedAt('2026-10-19T09:00')).toBe('2026-10-19T01:00:00.000Z');
    expect(councilObservedAt('invalid')).toBe('');
  });

  it('does not echo server error payloads and retains ambiguous writes', () => {
    const secret = 'https://private.example?token=super-secret';
    const denied = new OrafoApiError(403, { code: 'forbidden', message: secret });
    expect(councilError(denied)).toContain('所有者');
    expect(councilError(new Error(secret))).not.toContain('secret');
    expect(councilWriteUncertain(denied)).toBe(false);
    expect(councilWriteUncertain(new OrafoApiError(0, { code: 'network', message: secret }))).toBe(true);
    expect(councilWriteUncertain(new OrafoApiError(503, { code: 'unavailable', message: secret }))).toBe(true);
    const unavailable = new OrafoApiError(503, { code: 'dependency_unavailable', message: secret });
    expect(councilWriteUncertain(unavailable)).toBe(false);
    expect(councilError(unavailable)).toContain('暂时不可用');
    expect(councilError(unavailable)).not.toContain('secret');
  });

  it('makes acceptance, implementation and verification separate decisions', () => {
    expect(availableActionStates('proposed')).not.toContain('in_progress');
    expect(availableActionStates('proposed')).not.toContain('verified');
    expect(availableActionStates('accepted')).toContain('in_progress');
    expect(availableActionStates('accepted')).not.toContain('verified');
    expect(availableActionStates('in_progress')).toContain('verified');
    expect(availableActionStates('verified')).toContain('verified');
  });
});

describe('council API contracts', () => {
  it('sends the full saved config revision without leaking local fields', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({});
    const config: CouncilConfig = { enabled: true, aiEnabled: false, dailyHour: 9, timezone: 'Asia/Singapore', maxModelCalls: 16, maxOutputTokens: 1500, revision: 3 };
    await councilApi.config(config);
    expect(request).toHaveBeenCalledWith('PATCH', '/council/config', { enabled: true, aiEnabled: false, dailyHour: 9, timezone: 'Asia/Singapore', maxModelCalls: 16, maxOutputTokens: 1500, expectedRevision: 3 });
  });

  it('uses the original report UUID for creation and recovery, with no automatic write retry', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({});
    await councilApi.createReport(reportId, 'ai');
    await councilApi.report(reportId);
    expect(request.mock.calls).toEqual([['POST', '/council/reports', { id: reportId, mode: 'ai' }], ['GET', `/council/reports/${reportId}`]]);
    const failed = new OrafoApiError(0, { code: 'network', message: 'network' });
    request.mockRejectedValue(failed);
    await expect(councilApi.createReport(reportId, 'rules')).rejects.toBe(failed);
    expect(request).toHaveBeenCalledTimes(3);
  });

  it('sends only signal input fields and preserves its retry identity', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({});
    await councilApi.signal({ ...signal, title: ` ${signal.title} `, createdAt: 'ignored' });
    expect(request).toHaveBeenCalledWith('POST', '/council/signals', signal);
  });

  it('keeps the action revision and verification record', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({});
    const action: CouncilAction = { id, title: '核对保存', rationale: '有反馈', priority: 'P1', status: 'in_progress', verification: '', revision: 2 };
    await councilApi.action(reportId, action, 'verified', ' 核对保存前后版本一致 ');
    expect(request).toHaveBeenCalledWith('PATCH', `/council/reports/${reportId}/actions/${id}`, { status: 'verified', verification: '核对保存前后版本一致', expectedRevision: 2 });
    expect(() => councilApi.report('../../other')).toThrow('invalid_council_id');
  });
});

describe('live council discussion and daily schedule', () => {
  const config: CouncilConfig = { enabled: true, aiEnabled: true, dailyHour: 9, timezone: 'Asia/Singapore', maxModelCalls: 16, maxOutputTokens: 1500, revision: 3 };
  const capabilities = { schedulerSupported: true, aiSupported: true };
  const roster: CouncilMember[] = ['strategist', 'empathy', 'engineering', 'market', 'creative', 'redteam', 'moderator'].map(id => ({ id, name: id, perspective: '', challenge: '' }));
  const today = (patch: Partial<CouncilReport> = {}) => ({ id: reportId, day: '2026-10-20', engine: 'ai', state: 'succeeded', ...patch } as CouncilReport);

  it('shows planned 7/6/1 stages while counting only completed persisted turns', () => {
    const discussion = roster.map(member => ({ agentId: member.id, phase: 'independent', text: '观点', runId: id, state: 'succeeded' }));
    discussion.push({ ...discussion[0] });
    const result = councilDiscussionProgress({ discussion }, roster);
    expect(result.map(phase => [phase.label, phase.completed, phase.total])).toEqual([['独立判断', 7, 7], ['交叉质询', 0, 6], ['综合决策', 0, 1]]);
    expect(result.reduce((sum, phase) => sum + phase.completed, 0)).toBe(7);
    expect(councilDiscussionProgress({ discussion: [] }, roster).every(phase => phase.started === 0)).toBe(true);
  });

  it('keeps pending and unknown original task states distinct from completion', () => {
    const result = councilDiscussionProgress({ discussion: [{ agentId: 'strategist', phase: 'independent', text: '', runId: id, state: 'waiting_external' }] }, roster);
    expect(result[0]).toMatchObject({ completed: 0, started: 1 });
    expect(councilStateLabel('waiting_external')).toBe('等待原回执');
    expect(councilStateLabel('interrupted')).toBe('中断待核对');
    expect(councilStateLabel('cancelled')).toBe('已取消');
    expect(councilStateLabel('unknown_outcome')).toBe('结果待核对');
  });

  it('distinguishes generated reports from completed model tasks and semantic review from JSON validation', () => {
    expect(councilReportStateLabel('succeeded')).toBe('已生成 · 待审');
    expect(councilStateLabel('succeeded')).toBe('已完成');
    expect(councilReportStateLabel('unknown_outcome')).toBe('结果待核对');
    expect(councilValidationLabel('owner_review_rejected')).toContain('内容评议要求再修订');
    expect(councilValidationLabel('owner_review_rejected')).not.toContain('格式');
    expect(councilValidationLabel('invalid_synthesis')).toContain('格式或引用');
    expect(councilValidationLabel('private arbitrary error')).not.toContain('private');
  });

  it('classifies only terminal report states as closed for the history overview', () => {
    expect(councilReportClosed('succeeded')).toBe(true);
    expect(councilReportClosed('completed')).toBe(true);
    expect(councilReportClosed('ready')).toBe(true);
    expect(councilReportClosed('failed')).toBe(true);
    expect(councilReportClosed('cancelled')).toBe(true);
    expect(councilReportClosed('queued')).toBe(false);
    expect(councilReportClosed('running')).toBe(false);
    expect(councilReportClosed('unknown_outcome')).toBe(false);
    expect(councilReportClosed(undefined)).toBe(false);
  });

  it('keeps prior action candidates read only until the report succeeds', () => {
    expect(councilActionsEditable({ state: 'succeeded' })).toBe(true);
    for (const state of ['running', 'failed', 'unknown_outcome', 'pending', 'cancelled']) expect(councilActionsEditable({ state })).toBe(false);
    expect(councilActionsEditable(null)).toBe(false);
  });

  it('does not mix additional synthesis repairs into the original fourteen calls', () => {
    const saved = (agentId: string, phase: string) => ({ agentId, phase, text: '原文', runId: id, state: 'succeeded' });
    const discussion = [...roster.map(member => saved(member.id, 'independent')), ...roster.filter(member => member.id !== 'moderator').map(member => saved(member.id, 'challenge')), saved('moderator', 'synthesis'), saved('moderator', 'synthesis_repair_1'), saved('moderator', 'synthesis_repair_2')];
    const stages = councilDiscussionProgress({ discussion }, roster);
    expect(stages.reduce((sum, stage) => sum + stage.completed, 0)).toBe(14);
    expect(stages.reduce((sum, stage) => sum + stage.total, 0)).toBe(14);
    expect(stages.map(stage => stage.completed)).toEqual([7, 6, 1]);
  });

  it('does not advertise a schedule when disabled or unavailable', () => {
    expect(councilDailyStatus({ ...config, enabled: false }, [], capabilities).label).toContain('已关闭');
    expect(councilDailyStatus(config, [], { ...capabilities, schedulerSupported: false }).label).toContain('尚未接通');
    expect(councilDailyStatus(config, [], { ...capabilities, aiSupported: false }).label).toContain('暂时无法生成');
  });

  it('uses saved Singapore time and distinguishes expected time from scheduler receipt', () => {
    expect(councilDailyStatus(config, [], capabilities, Date.parse('2026-10-20T00:59:00Z')).label).toBe('下次日报预计今天 09:00');
    expect(councilDailyStatus(config, [], capabilities, Date.parse('2026-10-20T01:00:00Z')).label).toContain('等待后台调度');
    const done = councilDailyStatus(config, [today()], capabilities, Date.parse('2026-10-20T03:00:00Z'));
    expect(done.label).toBe('下次日报预计明天 09:00');
    expect(done.detail).toContain('Asia/Singapore');
  });

  it('keeps current AI report recovery separate from next day and from rule reports', () => {
    const now = Date.parse('2026-10-20T03:00:00Z');
    expect(councilDailyStatus(config, [today({ state: 'running' })], capabilities, now).label).toBe('今日日报正在生成');
    expect(councilDailyStatus(config, [today({ engine: 'rules' })], capabilities, now).label).toContain('等待后台调度');
    expect(councilDailyStatus(config, [today({ state: 'failed' })], capabilities, now).label).toContain('明天');
    expect(councilDailyStatus({ ...config, timezone: 'Invalid/Zone' }, [], capabilities, now).label).toContain('需要核对');
  });
});

describe('bounded synthesis repair submission', () => {
  it('offers semantic review only for a server-eligible completed first repair', () => {
    const report = { repairEligibility: { allowed: true, reason: 'semantic_review_ready', remaining: 1, requiresBudgetApproval: false }, discussion: [{ agentId: 'moderator', phase: 'synthesis_repair_1', runId: id, state: 'succeeded', text: '待核对' }] };
    expect(councilSemanticReviewTarget(report)).toBe(id);
    expect(councilSemanticReviewTarget({ ...report, repairEligibility: { ...report.repairEligibility, allowed: false } })).toBeUndefined();
    expect(councilSemanticReviewTarget({ ...report, discussion: [{ ...report.discussion[0], state: 'unknown_outcome' }] })).toBeUndefined();
    expect(councilSemanticReviewTarget({ ...report, discussion: [...report.discussion, { ...report.discussion[0], phase: 'synthesis_repair_2' }] })).toBeUndefined();
    expect(councilRepairReason('actions_disposed')).toContain('不能');
  });

  it('persists the semantic review target and notes before its single POST and recognizes the review audit on recovery', async () => {
    const order: string[] = []; let stored: CouncilRepairIntent | undefined;
    const request = vi.spyOn(api, 'request').mockImplementation(async () => { order.push('post'); return {} as never; });
    await councilApi.repair({ id: reportId, revision: 43 }, id, ['核对原十三份讨论，不外推局部样本'], intent => { order.push('persist'); stored = intent; }, reportId);
    expect(order).toEqual(['persist', 'post']);
    expect(stored?.reviewRunId).toBe(reportId);
    expect(request).toHaveBeenCalledExactlyOnceWith('POST', `/council/reports/${reportId}/repair`, { id, expectedRevision: 43, reviewNotes: ['核对原十三份讨论，不外推局部样本'], reviewRunId: reportId });
    const review = { requestId: id, targetRunId: reportId, actorId: 'owner', reviewedAt: '2026-10-20T10:00:00Z', reviewNotes: ['核对原文'] };
    expect(councilRepairRecorded({ repairReviews: [review] }, stored!.requestId)).toBe(true);
    expect(councilRepairRecorded({ repairReviews: [{ ...review, requestId: reportId }] }, stored!.requestId)).toBe(false);
  });

  it('rejects semantic rejection without notes or with an invalid original Run before persistence', () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({}); const persist = vi.fn();
    expect(() => councilApi.repair({ id: reportId, revision: 43 }, id, [], persist, reportId)).toThrow('invalid_council_repair_notes');
    expect(() => councilApi.repair({ id: reportId, revision: 43 }, id, ['核对原文'], persist, 'new-run')).toThrow('invalid_council_id');
    expect(persist).not.toHaveBeenCalled(); expect(request).not.toHaveBeenCalled();
  });

  it('retains the semantic target after an ambiguous submission and only reads its original report', async () => {
    const failure = new OrafoApiError(503, { code: 'unavailable', message: 'unavailable' });
    const request = vi.spyOn(api, 'request').mockRejectedValueOnce(failure).mockResolvedValue({});
    let stored: CouncilRepairIntent | undefined;
    await expect(councilApi.repair({ id: reportId, revision: 43 }, id, ['核对原文'], intent => { stored = intent; }, reportId)).rejects.toBe(failure);
    expect(councilWriteUncertain(failure)).toBe(true);
    expect(stored).toMatchObject({ reviewRunId: reportId, requestId: id, expectedRevision: 43, reviewNotes: ['核对原文'] });
    await councilApi.report(stored!.reportId);
    expect(request.mock.calls).toEqual([['POST', `/council/reports/${reportId}/repair`, { id, expectedRevision: 43, reviewNotes: ['核对原文'], reviewRunId: reportId }], ['GET', `/council/reports/${reportId}`]]);
  });

  it('recognizes only the two authorized repair stages and keeps eligibility failures readable', () => {
    expect(isCouncilRepairPhase('synthesis_repair_1')).toBe(true);
    expect(isCouncilRepairPhase('synthesis_repair_2')).toBe(true);
    expect(isCouncilRepairPhase('synthesis_repair_3')).toBe(false);
    expect(isCouncilRepairPhase('synthesis')).toBe(false);
    expect(councilRepairReason('budget_required')).toContain('预算不足');
    expect(councilRepairReason('repair_limit_reached')).toContain('不再追加');
    expect(councilRepairReason('report_expired')).toContain('旧日报不能新开');
    expect(councilRepairReason('https://private.example/token')).not.toContain('private');
  });

  it('bounds owner review notes by Unicode characters without presenting them as source facts', () => {
    expect(councilRepairNotes(' 核对任务口径 \n\n 保留反方意见 ')).toEqual(['核对任务口径', '保留反方意见']);
    expect(validateCouncilRepairNotes(['🙂'.repeat(800)])).toBe('');
    expect(validateCouncilRepairNotes(['字'.repeat(801)])).toContain('800');
    expect(validateCouncilRepairNotes(Array(13).fill('意见'))).toContain('12');
    expect(validateCouncilRepairNotes(Array(8).fill('字'.repeat(800)))).toContain('6000');
    expect(validateCouncilRepairNotes([' '])).toContain('800');
  });

  it('freezes and persists the original request body before one repair POST', async () => {
    const order: string[] = []; let stored: CouncilRepairIntent | undefined;
    const notes = ['核对未结束任务口径'];
    const request = vi.spyOn(api, 'request').mockImplementation(async () => { order.push('post'); return {} as never; });
    await councilApi.repair({ id: reportId, revision: 42 }, id, notes, intent => { order.push('persist'); stored = JSON.parse(JSON.stringify(intent)); expect(Object.isFrozen(intent)).toBe(true); expect(Object.isFrozen(intent.reviewNotes)).toBe(true); notes[0] = '后续编辑不会改掉冻结请求'; });
    expect(order).toEqual(['persist', 'post']);
    expect(stored).toEqual({ reportId, requestId: id, expectedRevision: 42, reviewNotes: ['核对未结束任务口径'] });
    expect(request).toHaveBeenCalledExactlyOnceWith('POST', `/council/reports/${reportId}/repair`, { id, expectedRevision: 42, reviewNotes: ['核对未结束任务口径'] });
  });

  it('does not submit if the original request identity cannot be saved', () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({});
    const failure = new Error('council_repair_intent_unavailable');
    expect(() => councilApi.repair({ id: reportId, revision: 42 }, id, [], () => { throw failure; })).toThrow(failure);
    expect(request).not.toHaveBeenCalled();
    expect(councilError(failure)).toContain('本次未发送');
  });

  it('queries the same report after an ambiguous repair POST without replaying the write', async () => {
    const failure = new OrafoApiError(0, { code: 'network', message: 'network' });
    const request = vi.spyOn(api, 'request').mockRejectedValueOnce(failure).mockResolvedValue({});
    let stored: CouncilRepairIntent | undefined;
    await expect(councilApi.repair({ id: reportId, revision: 42 }, id, [], intent => { stored = intent; })).rejects.toBe(failure);
    expect(councilWriteUncertain(failure)).toBe(true);
    await councilApi.report(stored!.reportId);
    expect(request.mock.calls).toEqual([['POST', `/council/reports/${reportId}/repair`, { id, expectedRevision: 42 }], ['GET', `/council/reports/${reportId}`]]);
    expect(stored?.requestId).toBe(id);
  });

  it('rejects missing revisions and oversized notes before persistence or POST', () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({});
    const persist = vi.fn();
    expect(() => councilApi.repair({ id: reportId }, id, [], persist)).toThrow('invalid_council_revision');
    expect(() => councilApi.repair({ id: reportId, revision: 1 }, id, ['字'.repeat(801)], persist)).toThrow('invalid_council_repair_notes');
    expect(persist).not.toHaveBeenCalled(); expect(request).not.toHaveBeenCalled();
  });
});


describe('product team configuration and execution evidence', () => {
  const saved: CouncilConfig = { enabled: true, aiEnabled: true, dailyHour: 9, timezone: 'Asia/Singapore', maxModelCalls: 23, maxOutputTokens: 1500, revision: 4, observationVersion: 2 };
  it('keeps native input and save validation inside the same profile budget', () => {
    for (const tier of ['duty', 'full'] as const) for (const executionEnabled of [false, true]) {
      const config = chooseCouncilProfile({ ...saved, executionEnabled }, 3, tier);
      const minimum = (tier === 'full' ? 44 : 21) + (executionEnabled ? 6 : 0);
      expect(councilConfigCallRange(config)).toEqual({ min: minimum, max: 64 });
      expect(config.maxModelCalls).toBe(Math.max(23, minimum));
      expect(validateCouncilConfig(config)).toBe('');
      expect(validateCouncilConfig({ ...config, maxModelCalls: minimum - 1 })).toContain(minimum + ' 至 64');
      expect(validateCouncilConfig({ ...config, maxModelCalls: 65 })).toContain(minimum + ' 至 64');
    }
    expect(saved.maxModelCalls).toBe(23); expect(saved.observationVersion).toBe(2);
  });
  it('bounds return to old observers and clears development permission without changing saved input', () => {
    const full = chooseCouncilProfile({ ...saved, executionEnabled: true }, 3, 'full');
    const legacy = chooseCouncilProfile(full, 2);
    expect(legacy).toMatchObject({ observationVersion: 2, productTeamTier: '', executionEnabled: false, maxModelCalls: 24 });
    expect(validateCouncilConfig(legacy)).toBe('');
    expect(validateCouncilConfig({ ...full, maxModelCalls: 30 })).toContain('50 至 64');
    expect(full.maxModelCalls).toBe(50);
    expect(validateCouncilConfig({ ...full, maxModelCalls: 50.5 })).not.toBe('');
  });
  it('does not present an action registry state as execution evidence', () => {
    const action: CouncilAction = { id, title: '修改页面', rationale: '真实证据', priority: 'P1', status: 'in_progress', verification: '', revision: 1 };
    expect(councilActionExecutionLabel(action)).toBe('实施已登记 · 无执行回执');
    expect(councilActionExecutionLabel({ ...action, execution: { id: 'execution', state: 'succeeded', changedFiles: ['web/page.tsx'], checks: [{ name: 'typecheck', exitCode: 0, output: 'passed' }] } })).toBe('执行完成 · 待评阅');
    expect(councilActionExecutionLabel({ ...action, execution: { id: 'execution', state: 'unknown', changedFiles: [], checks: [] } })).toBe('执行结果待核对');
  });
  it('saves explicit development permission and frozen budget in the same revision', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({});
    const config = chooseCouncilProfile({ enabled: true, aiEnabled: true, dailyHour: 9, timezone: 'Asia/Singapore', maxModelCalls: 23, maxOutputTokens: 4000, executionEnabled: true, revision: 4 }, 3, 'full');
    await councilApi.config(config);
    expect(request).toHaveBeenCalledWith('PATCH', '/council/config', { enabled: true, aiEnabled: true, dailyHour: 9, timezone: 'Asia/Singapore', maxModelCalls: 50, maxOutputTokens: 4000, executionEnabled: true, observationVersion: 3, productTeamTier: 'full', expectedRevision: 4 });
  });
});


describe('owner pause and resume of the exact running development action', () => {
  const action: CouncilAction = { id, title: '当前开发', rationale: '原证据', priority: 'P1', status: 'in_progress', verification: '', revision: 2, execution: { id: 'execution-original', state: 'running', changedFiles: [], checks: [] } };
  const running: CouncilReport = { id: reportId, day: '2026-10-21', engine: 'ai', state: 'running', createdAt: '2026-10-21T00:00:00Z', summary: '', observationVersion: 3, discussion: [], actions: [action], gaps: [], findings: [], health: { projects: 1, activeRuns: 0, failedRuns: 0, unknownRuns: 0, observedAt: '2026-10-21T00:00:00Z', evidence: [], gaps: [] }, developmentAction: { reportId, actionId: id, executionId: 'execution-original' } };
  it('offers only pause or rejection for the precise current report, action and execution identity', () => {
    expect(councilActionStates(running, action)).toEqual(['deferred', 'rejected']);
    expect(councilActionStates(running, { ...action, id: 'another-action' })).toEqual([]);
    expect(councilActionStates(running, { ...action, execution: { ...action.execution!, id: 'another-execution' } })).toEqual([]);
    expect(councilActionStates({ ...running, developmentAction: { ...running.developmentAction!, reportId: 'previous-report' } }, action)).toEqual([]);
    expect(councilActionStates({ ...running, developmentAction: undefined }, action)).toEqual([]);
  });
  it('resumes deferred original work through accepted, while retaining the old receipt state', () => {
    const paused = { ...action, status: 'deferred' as const };
    expect(councilActionStates(running, paused)).toEqual(['accepted', 'rejected']);
    expect(councilActionExecutionLabel(paused)).toBe('已暂缓 · 保留原执行');
    expect(paused.execution!.state).toBe('running');
    expect(councilActionExecutionLabel({ ...paused, execution: { ...paused.execution!, state: 'queued' } })).toBe('已暂缓 · 保留原执行');
    expect(councilActionStates(running, { ...action, status: 'rejected' })).toEqual([]);
  });
  it('keeps pending or active synthesis repair read only and preserves succeeded workflow rules', () => {
    expect(councilActionStates(running, action, true)).toEqual([]);
    expect(councilActionStates({ ...running, discussion: [{ agentId: 'editor', phase: 'synthesis_repair_1', text: '', state: 'running' }] }, action)).toEqual([]);
    expect(councilActionStates({ ...running, state: 'succeeded' }, action)).toEqual(availableActionStates(action.status));
    expect(councilActionStates({ ...running, observationVersion: 2 }, action)).toEqual([]);
  });
});

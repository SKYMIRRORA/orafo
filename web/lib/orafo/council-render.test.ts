import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import Council, { ActionStatusSelect, CouncilBudgetFields, CouncilExecutionSetting, ReportReading } from '../../components/council';
import { councilActionStates, chooseCouncilProfile, type CouncilConfig, type CouncilReport } from './council';

const report: CouncilReport = {
  id: 'a8db873b-0a94-4f9a-87ac-123456789abc', day: '2026-10-20', engine: 'ai', state: 'succeeded', createdAt: '2026-10-20T10:00:00Z', summary: '原始汇总，保持不变。',
  health: { projects: 1, activeRuns: 0, failedRuns: 0, unknownRuns: 0, observedAt: '2026-10-20T10:00:00Z', evidence: [], gaps: [] },
  discussion: [{ agentId: 'moderator', phase: 'synthesis', runId: 'a8db873b-0a94-4f9a-87ac-123456789abc', state: 'succeeded', text: '原始讨论，保持不变。' }], findings: [], gaps: [],
  actions: [{ id: 'proposal', title: '候选行动', rationale: '待核对的建议', priority: 'P1', status: 'proposed', verification: '记录实测结果', revision: 1 }],
};
const render = (value: CouncilReport) => renderToStaticMarkup(createElement(ReportReading, { report: value, roster: [], busy: false, repairPending: false, onEdit: vi.fn(), onRepair: vi.fn() }));

describe('R20 reading and page shell preservation', () => {
  it('keeps the report cover, folded original discussion and rendered Markdown after adding execution receipts', () => {
    const html = render({ ...report, summary: '**新阅读排版保留**', discussion: [{ ...report.discussion![0], text: '**原讨论排版保留**' }], actions: [{ ...report.actions[0], rationale: '**行动依据排版保留**', execution: { id: 'verified-receipt', state: 'succeeded', changedFiles: ['web/example.tsx'], checks: [] } }] });
    expect(html).toContain('class="council-report-cover"');
    expect(html).toContain('class="council-discussion-turn"');
    expect(html).toContain('<strong>新阅读排版保留</strong>');
    expect(html).toContain('<strong>原讨论排版保留</strong>');
    expect(html).toContain('<strong>行动依据排版保留</strong>');
    expect(html).toContain('verified-receipt');
  });
  it('keeps the inline assistant and single page heading in the non-owner shell', () => {
    const html = renderToStaticMarkup(createElement(Council, { owner: false, namespace: 'preserved-shell', assistantTrigger: createElement('button', { type: 'button' }, '原小拍入口') }));
    expect(html).toContain('xiaopai-inline-launcher');
    expect(html).toContain('原小拍入口');
    expect(html.match(/<h1>/g)).toHaveLength(1);
    expect(html).toContain('工作室所有者管理');
  });
});

describe('council report reading', () => {
  it('places the frozen sampling boundary before the unchanged summary and keeps report generation separate from task completion', () => {
    const html = render(report);
    const note = '报告只依据开始时冻结的采样资料；未采集证据，不代表功能未实现。采集过程未执行构建或测试，不代表项目从未执行。';
    expect(html).toContain(note);
    expect(html.indexOf(note)).toBeLessThan(html.indexOf(report.summary));
    expect(html).toContain('已生成 · 待审');
    expect(html).toContain('原始讨论，保持不变。');
    expect(html).toContain('<small>已完成</small>');
  });

  it('renders previous action candidates read only while the report is being repaired', () => {
    const html = render({ ...report, state: 'running' });
    expect(html).toContain('报告尚未定稿，旧行动仅供阅读，不能登记处理决定。');
    expect(html).toMatch(/disabled=""[^>]*>记录处理决定/);
    expect(html).toContain('候选行动');
  });

  it('shows semantic review separately from formatting failure without presenting the reviewer as the user', () => {
    const html = render({ ...report, state: 'running', validationErrors: [{ runId: report.id, phase: 'synthesis_repair_1', code: 'owner_review_rejected', message: 'private internal text', recordedAt: report.createdAt }], repairReviews: [{ requestId: report.id, targetRunId: report.id, actorId: 'owner', reviewedAt: report.createdAt, reviewNotes: ['核对样本范围'] }] });
    expect(html).toContain('内容评议要求再修订');
    expect(html).toContain('核对样本范围');
    expect(html).not.toContain('未通过格式或引用校验');
    expect(html).not.toContain('private internal text');
    expect(html).not.toContain('用户已审核');
  });
});


describe('product team real execution display', () => {
  it('renders actual changed files and failed checks with escaped output', () => {
    const html = render({ ...report, observationVersion: 3, actions: [{ ...report.actions[0], status: 'in_progress', execution: { id: 'execution-original', state: 'failed', changedFiles: ['web/components/example.tsx'], checks: [{ name: 'typecheck', exitCode: 2, output: '<script>unsafe()</script>' }], error: '检查未通过' } }] });
    expect(html).toContain('实际执行回执'); expect(html).toContain('execution-original'); expect(html).toContain('web/components/example.tsx');
    expect(html).toContain('未通过（退出码 2）'); expect(html).toContain('&lt;script&gt;unsafe()&lt;/script&gt;'); expect(html).not.toContain('<script>');
    expect(html).not.toContain('原十四轮讨论'); expect(html).not.toContain('执行完成 · 待评阅');
  });
  it('keeps cross-day action and original unknown execution read only', () => {
    const html = render({ ...report, observationVersion: 3, carryoverActions: [{ reportId: 'previous-report', day: '2026-10-19', action: { ...report.actions[0], id: 'previous-action', title: '昨日未完成', status: 'in_progress', execution: { id: 'original-execution', runId: 'original-run', state: 'unknown', changedFiles: [], checks: [] } } }] });
    expect(html).toContain('接续的未完成行动'); expect(html).toContain('previous-report'); expect(html).toContain('original-execution'); expect(html).toContain('original-run');
    expect(html).toContain('继续查询原执行，不重新派发'); expect(html.match(/>记录处理决定</g)).toHaveLength(1);
  });
  it('does not claim unobserved in_progress work as performed', () => {
    const html = render({ ...report, actions: [{ ...report.actions[0], status: 'in_progress' }] });
    expect(html).toContain('实施已登记 · 无执行回执'); expect(html).toContain('登记状态不能证明已改代码或跑过检查');
    expect(html).not.toContain('<summary>实际执行回执</summary>');
  });
  it('keeps original failed attempts and shows the escaped isolated patch for review', () => {
    const html = render({ ...report, observationVersion: 3, actions: [{ ...report.actions[0], execution: { id: 'new-attempt', state: 'succeeded', changedFiles: ['web/page.ts'], checks: [{ name: 'typecheck', exitCode: 0, output: 'actual-pass' }], diff: '+ <script>patch</script>', worktreeRef: 'relative-execution-id' }, executionAttempts: [{ id: 'old-attempt', state: 'failed', changedFiles: [], checks: [{ name: 'typecheck', exitCode: 2, output: 'old-error' }] }] }] });
    expect(html).toContain('查看代码差异'); expect(html).toContain('relative-execution-id'); expect(html).toContain('+ &lt;script&gt;patch&lt;/script&gt;'); expect(html).not.toContain('<script>');
    expect(html).toContain('以往执行 1'); expect(html).toContain('old-attempt'); expect(html).toContain('old-error'); expect(html).toContain('actual-pass');
    expect(html).toContain('检查通过不代表用户已验收或已经部署');
  });
});

describe('product team settings markup', () => {
  const config: CouncilConfig = { enabled: false, aiEnabled: false, dailyHour: 9, timezone: 'Asia/Singapore', maxModelCalls: 23, maxOutputTokens: 1500, revision: 1, observationVersion: 2 };
  it('allows the selected full-team budget in the actual number input', () => {
    const full = chooseCouncilProfile({ ...config, executionEnabled: true }, 3, 'full');
    const html = renderToStaticMarkup(createElement(CouncilBudgetFields, { config: full, onChange: vi.fn() }));
    expect(html).toMatch(/aria-label="单份报告最多调用模型"[^>]*min="50"[^>]*max="64"[^>]*value="50"/); expect(html).not.toContain('max="24"');
    expect(html).toContain('证据读取、讨论及执行共用已保存上限');
  });
  it('requires ready operator binding to enable new development, while allowing revocation', () => {
    const full = chooseCouncilProfile(config, 3, 'full');
    const unavailable = renderToStaticMarkup(createElement(CouncilExecutionSetting, { config: full, supported: false, onChange: vi.fn() }));
    expect(unavailable).toMatch(/aria-label="允许产品团队执行开发与检查"[^>]*disabled=""/); expect(unavailable).toContain('固定仓库绑定或执行器尚未配置');
    const saved = renderToStaticMarkup(createElement(CouncilExecutionSetting, { config: { ...full, executionEnabled: true }, supported: false, onChange: vi.fn() }));
    expect(saved).not.toContain('disabled=""'); expect(saved).toContain('差异和检查回执保留待合入'); expect(saved).toContain('不会自动部署');
  });
});


describe('running product action pause controls', () => {
  const action = { ...report.actions[0], status: 'in_progress' as const, execution: { id: 'active-execution', state: 'running' as const, changedFiles: [], checks: [] } };
  const running: CouncilReport = { ...report, state: 'running', observationVersion: 3, actions: [action, { ...report.actions[0], id: 'unrelated', title: '其他建议' }], developmentAction: { reportId: report.id, actionId: action.id, executionId: action.execution.id } };
  it('enables pause only on the current execution and describes development rather than draft-only state', () => {
    const html = render(running);
    expect(html).toContain('<button type="button" class="council-text-button">暂缓或不采用</button>');
    expect(html).toMatch(/disabled=""[^>]*>记录处理决定/);
    expect(html).toContain('当前正在开发，可暂缓或不采用当前行动');
    expect(html).not.toContain('报告尚未定稿，旧行动仅供阅读');
    const states = councilActionStates(running, action);
    const select = renderToStaticMarkup(createElement(ActionStatusSelect, { status: 'deferred', states, onChange: vi.fn() }));
    expect(select).toContain('value="deferred"'); expect(select).toContain('value="rejected"');
    for (const forbidden of ['verified', 'in_progress', 'proposed', 'accepted']) expect(select).not.toContain('value="' + forbidden + '"');
  });
  it('offers continue for a paused action without misrepresenting the original running receipt', () => {
    const paused = { ...action, status: 'deferred' as const };
    const html = render({ ...running, actions: [paused] });
    expect(html).toContain('已暂缓 · 保留原执行'); expect(html).toContain('>继续实施</button>');
    expect(html).toContain('原执行回执：正在执行'); expect(html).toContain('已发出的请求仍按原回执核对');
    const select = renderToStaticMarkup(createElement(ActionStatusSelect, { status: 'accepted', states: councilActionStates(running, paused), resume: true, onChange: vi.fn() }));
    expect(select).toContain('value="accepted" selected="">继续实施'); expect(select).not.toContain('value="verified"'); expect(select).not.toContain('value="in_progress"');
  });
  it('keeps the active action read only during repair and cross-day snapshots read only', () => {
    const html = renderToStaticMarkup(createElement(ReportReading, { report: running, roster: [], busy: false, repairPending: true, onEdit: vi.fn(), onRepair: vi.fn() }));
    expect(html).not.toContain('>暂缓或不采用</button>');
    expect(html.match(/disabled=""[^>]*>记录处理决定/g)).toHaveLength(2);
    const previous = render({ ...running, developmentAction: { ...running.developmentAction!, reportId: 'previous-report' }, carryoverActions: [{ reportId: 'previous-report', day: '2026-10-20', action }] });
    expect(previous).toContain('接续行动请打开原报告处置'); expect(previous).not.toContain('>暂缓或不采用</button>');
  });
});

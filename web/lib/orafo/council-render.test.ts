import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import Council, { ReportReading } from '../../components/council';
import type { CouncilReport } from './council';

const report: CouncilReport = {
  id: 'a8db873b-0a94-4f9a-87ac-123456789abc', day: '2026-10-20', engine: 'ai', state: 'succeeded', createdAt: '2026-10-20T10:00:00Z', summary: '原始汇总，保持不变。',
  health: { projects: 1, activeRuns: 0, failedRuns: 0, unknownRuns: 0, observedAt: '2026-10-20T10:00:00Z', evidence: [], gaps: [] },
  discussion: [{ agentId: 'moderator', phase: 'synthesis', runId: 'a8db873b-0a94-4f9a-87ac-123456789abc', state: 'succeeded', text: '原始讨论，保持不变。' }], findings: [], gaps: [],
  actions: [{ id: 'proposal', title: '候选行动', rationale: '待核对的建议', priority: 'P1', status: 'proposed', verification: '记录实测结果', revision: 1 }],
};
const render = (value: CouncilReport) => renderToStaticMarkup(createElement(ReportReading, { report: value, roster: [], busy: false, repairPending: false, onEdit: vi.fn(), onRepair: vi.fn() }));

describe('council report reading', () => {
  it('keeps exactly one header assistant entry during initial loading and the owner boundary', () => {
    const onAssistant = vi.fn();
    for (const owner of [true, false]) {
      const html = renderToStaticMarkup(createElement(Council, { owner, namespace: 'render-check', assistantTrigger: createElement('button', { onClick: onAssistant, 'aria-label': '打开小拍' }, '小拍') }));
      expect(html.match(/aria-label="打开小拍"/g)).toHaveLength(1);
      expect(html).toContain('class="xiaopai-inline-launcher"');
      expect(html).not.toContain('登记信号</button>');
      expect(html).toContain(owner ? '正在核对智囊团记录' : '智囊团由工作室所有者管理');
    }
    expect(onAssistant).not.toHaveBeenCalled();
  });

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

  it('renders report and finding Markdown without turning model text into navigation or executable HTML', () => {
    const html = render({
      ...report,
      summary: '## 核对结论\n\n**仍需实测** [查看](#messages)\n\n<img src=x onerror=alert(1)>',
      findings: [{ id: 'finding', severity: 'warning', title: '核对来源', detail: '| 材料 | 状态 |\n| --- | --- |\n| 原任务 | 未采用 |', evidenceIds: [] }],
    });
    expect(html).toContain('核对结论</h2>');
    expect(html).toContain('<strong>仍需实测</strong>');
    expect(html).toContain('<table>');
    expect(html).toContain('未采用</td>');
    expect(html).toContain('&lt;img src=x onerror=alert(1)&gt;');
    expect(html).not.toMatch(/<a\b|<img\b|<script\b/);
  });

  it('keeps original discussion and task IDs in closed disclosure rows after review actions without invoking callbacks', () => {
    const onEdit = vi.fn();
    const onRepair = vi.fn();
    const html = renderToStaticMarkup(createElement(ReportReading, { report, roster: [], busy: false, repairPending: false, onEdit, onRepair }));
    expect(html).toContain('<details class="council-discussion-turn">');
    expect(html).not.toMatch(/<details[^>]*class="council-discussion-turn"[^>]*\bopen=/);
    expect(html).toContain('原始讨论，保持不变。');
    expect(html).toContain(`任务编号 ${report.id}`);
    expect(html.indexOf('下一步行动')).toBeLessThan(html.indexOf('原始讨论记录'));
    expect(onEdit).not.toHaveBeenCalled();
    expect(onRepair).not.toHaveBeenCalled();
  });

  it('keeps succeeded report actions read only while an original repair request is being reconciled', () => {
    const html = renderToStaticMarkup(createElement(ReportReading, { report, roster: [], busy: false, repairPending: true, onEdit: vi.fn(), onRepair: vi.fn() }));
    expect(html).toContain('报告尚未定稿，旧行动仅供阅读，不能登记处理决定。');
    expect(html).toMatch(/disabled=""[^>]*>记录处理决定/);
    expect(html).toContain('原始讨论，保持不变。');
  });
});

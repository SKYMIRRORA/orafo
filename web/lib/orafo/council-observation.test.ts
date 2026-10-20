import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { CouncilObservationReceipts, CouncilObservationSettings, CouncilToolCatalog } from '../../components/council-observation';
import { councilExternalData, councilExternalFailureLabel, councilModelCallCeiling, councilObservationJSON, councilObservationWhen, councilReceiptLabel, councilReceiptObserved, validateCouncilObservationConfig } from './council-observation';
import type { CouncilConfig, CouncilExternalObservationData, CouncilObservationLimits, CouncilObservationReceipt, CouncilOverview, CouncilReport } from './council';

const date = '2026-10-20T10:00:00Z';
const limits: CouncilObservationLimits = { maxIndependentSteps: 2, maxToolsPerTurn: 4, baseModelCalls: 21, maxRepairs: 2, minimumModelCalls: 23, maxReceiptBytes: 16000 };
const config: CouncilConfig = { revision: 1, enabled: true, aiEnabled: false, dailyHour: 9, timezone: 'Asia/Singapore', maxModelCalls: 16, maxOutputTokens: 1500 };
const external: CouncilExternalObservationData = { sourceId: 'official', sourceTitle: '公开资料样本', sourceURL: 'https://example.org/feed.xml', sourceType: 'official_feed', format: 'rss', status: 'ok', fetchedAt: date, consumedAt: date, sha256: 'source-hash', cached: true, trust: 'untrusted_source_data', items: [{ title: '公开文章', url: 'https://example.org/article', excerpt: '网页文字只是来源材料。' }], coverage: { observedItems: 20, returnedItems: 1, maxItems: 8, bytesFetched: 2048, contentTruncated: true, queryAppliedLocally: true, scope: '仅这20条公开样本' }, gaps: ['样本不代表客户反馈'] };
const receipt: CouncilObservationReceipt = { id: 'receipt-1', toolName: 'council.read_source', toolVersion: 2, runId: 'original-run', callId: 'original-call', step: 1, status: 'observed', observedAt: date, sourceType: 'official_feed', fetchedAt: date, coverage: '公开来源局部采样', gaps: [], data: external as unknown as Record<string, unknown>, contentHash: 'receipt-hash' };
const health = { projects: 1, activeRuns: 0, failedRuns: 0, unknownRuns: 0, observedAt: date, evidence: [], gaps: [] };
const overview: CouncilOverview = { config, roster: [], signals: [], reports: [], health, capabilities: { schedulerSupported: true, aiSupported: true, externalMonitoring: true, automaticFixes: false, pollSeconds: 30, observationToolsSupported: true }, observationLimits: limits, tools: [{ id: 'read_source', title: '读取来源', version: 2, effectClass: 'read', availability: 'available', scope: '当前工作室允许的公开来源', description: '按固定目录读取来源', gaps: [] }], sources: [{ id: 'official', title: '公开来源', url: external.sourceURL, sourceType: 'official_feed', format: 'rss', enabled: true, coverage: '最多8条样本' }] };
const report: CouncilReport = { id: 'original-report', day: '2026-10-20', state: 'succeeded', engine: 'ai', createdAt: date, summary: '冻结报告', health, discussion: [], findings: [], actions: [], gaps: [], observationVersion: 2, observations: [receipt] };
const renderReceipts = (value = report) => renderToStaticMarkup(createElement(CouncilObservationReceipts, { report: value }));

describe('council observation permissions and budget', () => {
  it('requires explicit sufficient model budget without mutating the saved version-one settings', () => {
    const draft = { ...config, observationVersion: 2 as const };
    expect(validateCouncilObservationConfig(draft, true, limits)).toContain('23');
    expect(draft.maxModelCalls).toBe(16);
    expect(config.observationVersion).toBeUndefined();
    expect(validateCouncilObservationConfig({ ...draft, maxModelCalls: 23 }, true, limits)).toBe('');
    expect(validateCouncilObservationConfig({ ...draft, maxModelCalls: 23 }, false, limits)).toContain('当前服务');
  });

  it('permits saved v2 with AI off and preserves it when the service capability becomes unavailable', () => {
    const saved = { ...config, observationVersion: 2 as const, maxModelCalls: 23, aiEnabled: false };
    expect(validateCouncilObservationConfig(saved, false, limits, 2)).toBe('');
    expect(saved.observationVersion).toBe(2);
    expect(councilModelCallCeiling({ ...config, maxModelCalls: 24 })).toBe(16);
    expect(councilModelCallCeiling({ ...saved, maxModelCalls: 24 }, limits)).toBe(23);
  });

  it('does not enable new tools solely because a catalog says available', () => {
    const html = renderToStaticMarkup(createElement(CouncilToolCatalog, { data: overview }));
    expect(html).toContain('可用 · 尚需执行回执');
    expect(html).toContain('当前使用版本 1');
    expect(html).not.toContain('已取得来源样本');
    const settings = renderToStaticMarkup(createElement(CouncilObservationSettings, { config, supported: false, limits, onChange: () => {} }));
    expect(settings).toMatch(/type="checkbox"[^>]*disabled=""/);
    expect(settings).not.toContain('checked=""');
    expect(settings).not.toContain('保存后后台可能补跑');
    const scheduled = renderToStaticMarkup(createElement(CouncilObservationSettings, { config: { ...config, aiEnabled: true, observationVersion: 2, maxModelCalls: 23 }, supported: true, limits, onChange: () => {} }));
    expect(scheduled).toContain('保存后后台可能补跑当天日报，并按实际模型步骤计费');
  });
});

describe('council observation receipts and source boundaries', () => {
  it('requires persisted receipt provenance before counting a completed observation', () => {
    expect(councilReceiptObserved(receipt)).toBe(true);
    expect(councilReceiptObserved({ ...receipt, data: {} })).toBe(false);
    expect(councilReceiptLabel({ ...receipt, data: {} })).toBe('已执行 · 未返回采样内容');
    for (const field of ['id', 'callId', 'runId', 'contentHash', 'observedAt'] as const) {
      const incomplete = { ...receipt, [field]: '' };
      expect(councilReceiptObserved(incomplete)).toBe(false);
      expect(councilReceiptLabel(incomplete)).toContain('待核对');
    }
  });

  it('keeps no-content, no-match and unavailable source results separate from actual source samples', () => {
    for (const status of ['no_content', 'no_matches', 'unavailable'] as const) {
      const value = { ...receipt, data: { ...external, status, items: [] } };
      expect(councilReceiptObserved(value)).toBe(false);
      expect(councilReceiptLabel(value)).not.toContain('已取得');
      expect(councilReceiptLabel(value)).not.toContain('宕机');
      expect(renderReceipts({ ...report, observations: [value] })).toContain('本次没有返回可读来源样本');
    }
    expect(councilReceiptLabel({ ...receipt, status: 'failed' })).toBe('执行失败');
    expect(councilReceiptLabel({ ...receipt, status: 'denied' })).toBe('读取受限');
    expect(councilReceiptLabel({ ...receipt, data: { ...external, status: 'unavailable', sha256: '', fetchedAt: '', items: [] } })).toBe('已执行 · 来源不可读');
    expect(councilExternalFailureLabel('transport')).toBe('网络读取未完成');
    expect(councilExternalFailureLabel('raw error secret')).not.toContain('secret');
  });

  it('does not accept malformed external source metadata as an internal successful observation', () => {
    const malformed = { ...receipt, data: { ...external, sourceURL: 'javascript:alert(1)' } };
    expect(councilExternalData(malformed)).toBeUndefined();
    expect(councilReceiptObserved(malformed)).toBe(false);
    expect(councilReceiptLabel(malformed)).toContain('待核对');
  });

  it('preserves absent publication dates instead of substituting a fresh fetch timestamp', () => {
    const html = renderReceipts();
    expect(html).toContain('条目发布时间 未提供');
    expect(html).toContain('实际抓取时间');
    expect(html).toContain('2026/10/20');
    expect(councilObservationWhen('2024-01-02T01:00:00Z')).toContain('2024');
    expect(councilObservationWhen()).toBe('未提供');
  });

  it('renders exact URLs, cache/truncation/local filtering coverage and untrusted source boundaries', () => {
    const html = renderReceipts();
    expect(html).toContain('https://example.org/article');
    expect(html).toContain('使用已抓取的来源缓存');
    expect(html).toContain('内容有截断');
    expect(html).toContain('关键词仅筛选已取得的本地样本');
    expect(html).toContain('样本不代表客户反馈');
    expect(html).toContain('不能授予工具权限');
  });

  it('keeps public community votes and comments distinct from actual customer satisfaction', () => {
    const html = renderReceipts({ ...report, observations: [{ ...receipt, data: { ...external, sourceType: 'public_community_sample', items: [{ ...external.items[0], points: 8, comments: 3 }] } }] });
    expect(html).toContain('8 票');
    expect(html).toContain('3 条评论');
    expect(html).toContain('不代表客户满意度');
  });

  it('keeps historical v1 reports and v2 reports without receipts explicitly unobserved', () => {
    const old = renderReceipts({ ...report, observationVersion: undefined });
    expect(old).toContain('版本 1 的冻结材料，未记录工具观测回执');
    expect(old).not.toContain('已取得来源样本');
    expect(renderReceipts({ ...report, observations: [] })).toContain('本报告尚无已保存的工具回执');
  });

  it('bounds readable JSON and hides raw errors or credential fields without executing source text', () => {
    const json = councilObservationJSON({ error: 'private internal error', authorization: 'private token', safe: '🙂'.repeat(17000) });
    expect(json.text).not.toContain('private');
    expect(json.truncated).toBe(true);
    expect([...json.text]).toHaveLength(16000);
  });
});

import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { DramaReviewResult, DramaScriptRecheckAdoptEvidenceNote } from '@/components/canvas/drama-rework-panel';
import type { DramaPrepared, DramaReview } from './drama-production';
import {
  DRAMA_CANDIDATE_SCRIPT_REF,
  DRAMA_SCRIPT_AUDIT_TASK,
  DRAMA_SCRIPT_REVISION_READ,
  dramaScriptRecheckAdoptEvidenceWarning,
  dramaScriptRecheckReportIsRecheck,
  dramaScriptRecheckResultCitesCandidateRead,
  dramaScriptRecheckResultEvidenceLists,
  dramaScriptRecheckResultEvidenceNote,
  dramaScriptRecheckReviewIsRecheck,
  dramaScriptReviewInputReadGuidance,
  dramaScriptReviewPrepareNote,
  dramaScriptReviewRequiresCandidateRead,
  dramaScriptReviewSoftApplies,
  dramaScriptReviewSoftAppliesToReview,
  dramaScriptReviewSoftTasks,
} from './drama-script-recheck';

const id = (n: number) => `a3000000-0000-4000-8000-${String(n).padStart(12, '0')}`;

function review(overrides: Partial<DramaReview> = {}): DramaReview {
  return {
    artifactId: id(5),
    taskId: id(6),
    generation: 1,
    runId: id(7),
    candidateArtifactId: id(1),
    eligible: true,
    reason: '',
    report: {
      taskType: 'script.recheck',
      payload: {
        reviewedRefId: DRAMA_CANDIDATE_SCRIPT_REF,
        coverage: { readReceiptIds: ['read-cand-1', 'read-src-1'], omittedTargets: [] },
        criteria: [{ criterion: 'filmability', outcome: 'supported', explanation: '动作可拍' }],
        findings: [],
      },
    },
    ...overrides,
  };
}

describe('drama script.recheck candidate-script soft-check helpers', () => {
  it('requires reviewedRefId candidate-script with coverage read receipts', () => {
    const cited = {
      taskType: 'script.recheck',
      payload: {
        reviewedRefId: DRAMA_CANDIDATE_SCRIPT_REF,
        coverage: { readReceiptIds: ['read-cand-1'], omittedTargets: [] },
      },
    };
    expect(dramaScriptRecheckResultCitesCandidateRead(cited)).toBe(true);
    expect(dramaScriptRecheckResultEvidenceLists(cited)).toEqual({
      reviewedRefId: DRAMA_CANDIDATE_SCRIPT_REF,
      readReceiptIds: ['read-cand-1'],
    });
    expect(dramaScriptRecheckResultCitesCandidateRead({
      payload: { reviewedRefId: 'script-source', coverage: { readReceiptIds: ['x'] } },
    })).toBe(false);
    expect(dramaScriptRecheckResultCitesCandidateRead({
      payload: { reviewedRefId: DRAMA_CANDIDATE_SCRIPT_REF, coverage: { readReceiptIds: [] } },
    })).toBe(false);
    expect(dramaScriptRecheckResultCitesCandidateRead({ payload: { findings: [] } })).toBe(false);
    expect(dramaScriptRecheckResultEvidenceNote(true)).toContain(DRAMA_SCRIPT_REVISION_READ);
    expect(dramaScriptRecheckResultEvidenceNote(false)).toContain('未同时标示');
    expect(dramaScriptRecheckResultEvidenceNote(false)).toContain('不扩媒体');
  });

  it('recognizes script.recheck reports and falls back to bare payload', () => {
    expect(dramaScriptRecheckReportIsRecheck({ taskType: 'script.recheck' })).toBe(true);
    expect(dramaScriptRecheckReportIsRecheck({ taskType: 'script.audit' })).toBe(false);
    expect(dramaScriptRecheckReviewIsRecheck(review())).toBe(true);
    expect(dramaScriptRecheckReviewIsRecheck(review({ report: { taskType: 'script.audit', payload: {} } }))).toBe(false);
    expect(dramaScriptRecheckResultCitesCandidateRead(null, {
      reviewedRefId: DRAMA_CANDIDATE_SCRIPT_REF,
      coverage: { readReceiptIds: ['only-payload'] },
    })).toBe(true);
  });

  it('reminds at adopt time when soft-check failed without blocking', () => {
    expect(dramaScriptRecheckAdoptEvidenceWarning(true)).toBeNull();
    const warn = dramaScriptRecheckAdoptEvidenceWarning(false);
    expect(warn).toContain('采用前提示');
    expect(warn).toContain(DRAMA_CANDIDATE_SCRIPT_REF);
    expect(warn).toContain('不是服务端门禁');
    expect(warn).toContain(DRAMA_SCRIPT_REVISION_READ);
    expect(warn).toContain('不扩媒体');
  });

  it('soft-checks script.recheck result evidence on the review article', () => {
    const cited = renderToStaticMarkup(createElement(DramaReviewResult, { review: review() }));
    for (const value of [
      'candidate-script 读取软校验',
      '面板软校验（script.audit / script.recheck）：结果已将 reviewedRefId',
      DRAMA_SCRIPT_REVISION_READ,
      '审校对象 candidate-script',
      '读取回执 read-cand-1',
      '不扩媒体',
    ]) {
      expect(cited).toContain(value);
    }
    expect(cited).not.toContain('未同时标示');

    const missing = renderToStaticMarkup(createElement(DramaReviewResult, {
      review: review({
        eligible: false,
        reason: '原问题尚未全部复验',
        report: { taskType: 'script.recheck', payload: { findings: [], criteria: [] } },
      }),
    }));
    expect(missing).toContain('未同时标示');
    expect(missing).toContain(DRAMA_SCRIPT_REVISION_READ);
    expect(missing).toContain('candidate-script 读取软校验');

    const auditMissing = renderToStaticMarkup(createElement(DramaReviewResult, {
      review: review({ report: { taskType: 'script.audit', payload: { findings: [] } } }),
    }));
    expect(auditMissing).toContain('candidate-script 读取软校验');
    expect(auditMissing).toContain('未同时标示');
    expect(auditMissing).toContain('script.audit / script.recheck');
  });

  it('soft-checks script.audit the same way as script.recheck', () => {
    expect([...dramaScriptReviewSoftTasks]).toEqual(['script.recheck', 'script.audit']);
    expect(dramaScriptReviewSoftApplies({ taskType: DRAMA_SCRIPT_AUDIT_TASK })).toBe(true);
    expect(dramaScriptReviewSoftApplies({ taskType: 'episode.revise' })).toBe(false);
    const citedAudit = review({
      report: {
        taskType: 'script.audit',
        payload: {
          reviewedRefId: DRAMA_CANDIDATE_SCRIPT_REF,
          coverage: { readReceiptIds: ['audit-read-1'], omittedTargets: [] },
          criteria: [{ criterion: 'filmability', outcome: 'supported', explanation: '动作可拍' }],
          findings: [],
        },
      },
    });
    expect(dramaScriptReviewSoftAppliesToReview(citedAudit)).toBe(true);
    expect(dramaScriptRecheckReviewIsRecheck(citedAudit)).toBe(false);
    expect(dramaScriptRecheckResultCitesCandidateRead(citedAudit.report)).toBe(true);
    const html = renderToStaticMarkup(createElement(DramaReviewResult, { review: citedAudit }));
    for (const value of [
      'candidate-script 读取软校验',
      'script.audit / script.recheck',
      DRAMA_SCRIPT_REVISION_READ,
      '审校对象 candidate-script',
      '读取回执 audit-read-1',
      '不扩媒体',
    ]) {
      expect(html).toContain(value);
    }
    expect(html).not.toContain('未同时标示');
    const warn = dramaScriptRecheckAdoptEvidenceWarning(false);
    expect(warn).toContain('script.audit / script.recheck');
  });

  it('renders adopt-time soft warning without claiming a server block', () => {
    const warn = renderToStaticMarkup(createElement(DramaScriptRecheckAdoptEvidenceNote, { cites: false }));
    expect(warn).toContain('采用前提示');
    expect(warn).toContain(DRAMA_CANDIDATE_SCRIPT_REF);
    expect(warn).toContain('不是服务端门禁');
    expect(renderToStaticMarkup(createElement(DramaScriptRecheckAdoptEvidenceNote, { cites: true }))).toBe('');
  });


  it('guides prepare and confirm that opened candidate is not yet a revision read', () => {
    expect(dramaScriptReviewPrepareNote(false)).toContain(DRAMA_SCRIPT_REVISION_READ);
    expect(dramaScriptReviewPrepareNote(false)).toContain(DRAMA_CANDIDATE_SCRIPT_REF);
    expect(dramaScriptReviewPrepareNote(true)).toContain('不等于实际读取');
    expect(dramaScriptReviewPrepareNote(true)).toContain(DRAMA_SCRIPT_REVISION_READ);
    expect(dramaScriptReviewPrepareNote(true)).toContain('不扩媒体');
    expect(dramaScriptReviewInputReadGuidance()).toContain(DRAMA_SCRIPT_REVISION_READ);
    expect(dramaScriptReviewInputReadGuidance()).toContain(DRAMA_CANDIDATE_SCRIPT_REF);
    expect(dramaScriptReviewInputReadGuidance()).toContain('不扩媒体');
    const prepared = {
      request: { taskType: 'script.recheck', candidateArtifactId: id(1) },
    } as unknown as DramaPrepared;
    expect(dramaScriptReviewRequiresCandidateRead(prepared)).toBe(true);
    expect(dramaScriptReviewRequiresCandidateRead({
      request: { taskType: 'script.audit', candidateArtifactId: id(2) },
    } as unknown as DramaPrepared)).toBe(true);
    expect(dramaScriptReviewRequiresCandidateRead({
      request: { taskType: 'script.recheck' },
    } as unknown as DramaPrepared)).toBe(false);
    expect(dramaScriptReviewRequiresCandidateRead({
      request: { taskType: 'episode.revise', candidateArtifactId: id(3) },
    } as unknown as DramaPrepared)).toBe(false);
  });

});

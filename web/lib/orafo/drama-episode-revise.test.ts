import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { DramaCandidatePreview, DramaEpisodeReviseAdoptEvidenceNote } from '@/components/canvas/drama-rework-panel';
import type { DramaCandidateRead, DramaPrepared } from './drama-production';
import {
  DRAMA_WRITING_PLAN_READ,
  DRAMA_WRITING_PLAN_REF,
  DRAMA_WRITING_PLAN_REVIEW_REF,
  dramaEpisodeReviseAdoptEvidenceWarning,
  dramaEpisodeReviseResultCitesWritingPlanRead,
  dramaEpisodeReviseResultEvidenceLists,
  dramaEpisodeReviseResultEvidenceNote,
  dramaEpisodeReviseWritingPlanBound,
  dramaEpisodeReviseWritingPlanReadGuidance,
  episodeReviseWritingPlanRequiredSources,
} from './drama-episode-revise';
import type { WritingPlanContext } from './drama-professional';

const id = (n: number) => `a2000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const sha = 'a'.repeat(64);

function candidate(): DramaCandidateRead {
  const before = { blockId: 'original-block', kind: 'dialogue', sceneId: 'scene', speakerId: null, text: '原稿' };
  const after = { ...before, text: '改后原句' };
  return {
    candidate: {
      artifactId: id(1), taskId: id(2), generation: 2, runId: id(3), inputDigest: sha, artifactDigest: sha,
      baseRefId: 'script-source', baseSource: { kind: 'script', id: id(4), revision: 9, digest: sha },
      baseDocumentDigest: sha, contentDigest: sha, mode: 'patch',
      baseView: { blocks: [before] },
      view: { scriptRefId: 'candidate-script', scriptRevision: 2, documentDigest: sha, blocks: [after] },
      patches: [], changes: [{ op: 'replace_block', blockId: before.blockId, resultBlockIds: [after.blockId] }],
      retiredBlockIds: [], findingIds: [],
    },
    reviews: [],
    adoption: null,
  };
}

describe('drama episode.revise writing-plan soft-check helpers', () => {
  it('requires writing-plan and writing-plan-review with read receipts', () => {
    expect([...episodeReviseWritingPlanRequiredSources]).toEqual([DRAMA_WRITING_PLAN_REF, DRAMA_WRITING_PLAN_REVIEW_REF]);
    const cited = {
      taskType: 'episode.revise',
      payload: {
        evidence: {
          sourceRefIds: [DRAMA_WRITING_PLAN_REF, DRAMA_WRITING_PLAN_REVIEW_REF, 'script-source'],
          readReceiptIds: ['read-plan-1', 'read-review-1'],
        },
      },
    };
    expect(dramaEpisodeReviseResultCitesWritingPlanRead(cited)).toBe(true);
    expect(dramaEpisodeReviseResultEvidenceLists(cited)).toEqual({
      sourceRefIds: [DRAMA_WRITING_PLAN_REF, DRAMA_WRITING_PLAN_REVIEW_REF, 'script-source'],
      readReceiptIds: ['read-plan-1', 'read-review-1'],
    });
    expect(dramaEpisodeReviseResultCitesWritingPlanRead({
      payload: { evidence: { sourceRefIds: [DRAMA_WRITING_PLAN_REF], readReceiptIds: ['only-one'] } },
    })).toBe(false);
    expect(dramaEpisodeReviseResultCitesWritingPlanRead({ payload: { mode: 'patch' } })).toBe(false);
    expect(dramaEpisodeReviseResultEvidenceNote(true)).toContain(DRAMA_WRITING_PLAN_READ);
    expect(dramaEpisodeReviseResultEvidenceNote(false)).toContain('不是已读');
    expect(dramaEpisodeReviseResultEvidenceNote(false)).toContain('不扩媒体');
  });

  it('detects writing-plan binding from context or prepared receipt', () => {
    const context: WritingPlanContext = { schemaVersion: 1, artifactId: id(8), reviewArtifactId: id(9) };
    expect(dramaEpisodeReviseWritingPlanBound(context, null)).toBe(true);
    const prepared = {
      request: { taskType: 'episode.revise', writingPlanContext: context },
      writingPlan: context,
    } as unknown as DramaPrepared;
    expect(dramaEpisodeReviseWritingPlanBound(null, prepared)).toBe(true);
    expect(dramaEpisodeReviseWritingPlanBound(null, {
      request: { taskType: 'episode.draft' },
    } as unknown as DramaPrepared)).toBe(false);
    expect(dramaEpisodeReviseWritingPlanBound(null, null)).toBe(false);
    expect(dramaEpisodeReviseWritingPlanReadGuidance()).toContain(DRAMA_WRITING_PLAN_READ);
    expect(dramaEpisodeReviseWritingPlanReadGuidance()).toContain(DRAMA_WRITING_PLAN_REF);
  });

  it('reminds at adopt time when soft-check failed without blocking', () => {
    expect(dramaEpisodeReviseAdoptEvidenceWarning(true)).toBeNull();
    const warn = dramaEpisodeReviseAdoptEvidenceWarning(false);
    expect(warn).toContain('采用前提示');
    expect(warn).toContain(DRAMA_WRITING_PLAN_REF);
    expect(warn).toContain(DRAMA_WRITING_PLAN_REVIEW_REF);
    expect(warn).toContain('不是服务端门禁');
    expect(warn).toContain(DRAMA_WRITING_PLAN_READ);
    expect(warn).toContain('不扩媒体');
  });

  it('soft-checks episode.revise result evidence on the candidate preview when writing-plan bound', () => {
    const read = candidate();
    const citedReport = {
      taskType: 'episode.revise',
      payload: {
        evidence: {
          sourceRefIds: [DRAMA_WRITING_PLAN_REF, DRAMA_WRITING_PLAN_REVIEW_REF],
          readReceiptIds: ['read-plan-1'],
        },
      },
    };
    const cited = renderToStaticMarkup(createElement(DramaCandidatePreview, {
      read, writingPlanBound: true, reviseReport: citedReport,
    }));
    for (const value of ['writing-plan 读取软校验', '已引用 writing-plan', DRAMA_WRITING_PLAN_READ, '来源 writing-plan', '读取回执 read-plan-1', '不扩媒体']) {
      expect(cited).toContain(value);
    }
    expect(cited).not.toContain('未同时引用');
    const missing = renderToStaticMarkup(createElement(DramaCandidatePreview, {
      read, writingPlanBound: true, reviseReport: { taskType: 'episode.revise', payload: { mode: 'patch' } },
    }));
    expect(missing).toContain('未同时引用');
    expect(missing).toContain('不是已读');
    expect(missing).toContain(DRAMA_WRITING_PLAN_READ);
    const unbound = renderToStaticMarkup(createElement(DramaCandidatePreview, { read, reviseReport: citedReport }));
    expect(unbound).not.toContain('writing-plan 读取软校验');
  });

  it('reminds again before adopt when episode.revise writing-plan soft-check failed without blocking', () => {
    const missing = renderToStaticMarkup(createElement(DramaEpisodeReviseAdoptEvidenceNote, { cites: false }));
    expect(missing).toContain('episode-revise-adopt-evidence-warning');
    expect(missing).toContain('采用前提示');
    expect(missing).toContain('不是服务端门禁');
    expect(missing).toContain(DRAMA_WRITING_PLAN_REF);
    expect(missing).toContain(DRAMA_WRITING_PLAN_READ);
    expect(missing).toContain('不扩媒体');
    const ok = renderToStaticMarkup(createElement(DramaEpisodeReviseAdoptEvidenceNote, { cites: true }));
    expect(ok).toBe('');
  });
});

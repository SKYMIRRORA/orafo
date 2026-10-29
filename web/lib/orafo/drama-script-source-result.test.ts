import { describe, expect, it } from 'vitest';
import { DRAMA_SCRIPT_REVISION_READ } from './drama-script-recheck';
import { DRAMA_SCRIPT_SOURCE_REF } from './drama-script-source-prepare';
import {
  dramaScriptSourceAdoptEvidenceWarning,
  dramaScriptSourceResultCitesRead,
  dramaScriptSourceResultEvidenceLists,
  dramaScriptSourceResultEvidenceNote,
  dramaScriptSourceResultSoftApplies,
} from './drama-script-source-result';

describe('drama script-source result soft UX', () => {
  it('applies to draft/plan/revise text tasks only', () => {
    expect(dramaScriptSourceResultSoftApplies('episode.draft')).toBe(true);
    expect(dramaScriptSourceResultSoftApplies('shot.plan')).toBe(true);
    expect(dramaScriptSourceResultSoftApplies('episode.revise')).toBe(true);
    expect(dramaScriptSourceResultSoftApplies('shot.revise')).toBe(true);
    expect(dramaScriptSourceResultSoftApplies('script.audit')).toBe(false);
    expect(dramaScriptSourceResultSoftApplies('professional.episode_writer')).toBe(false);
  });

  it('soft-checks script-source + readReceiptIds on RoleResult or payload', () => {
    const report = {
      schemaVersion: 1,
      taskType: 'episode.draft',
      payload: {
        evidence: {
          sourceRefIds: [DRAMA_SCRIPT_SOURCE_REF],
          readReceiptIds: ['read-1'],
        },
      },
    };
    expect(dramaScriptSourceResultCitesRead(report)).toBe(true);
    expect(dramaScriptSourceResultEvidenceLists(report)).toEqual({
      sourceRefIds: [DRAMA_SCRIPT_SOURCE_REF],
      readReceiptIds: ['read-1'],
    });
    expect(dramaScriptSourceResultCitesRead({
      payload: { evidence: { sourceRefIds: ['other'], readReceiptIds: ['read-1'] } },
    })).toBe(false);
    expect(dramaScriptSourceResultCitesRead({ payload: {} })).toBe(false);
    expect(dramaScriptSourceResultCitesRead(null)).toBe(false);
    expect(dramaScriptSourceResultCitesRead(undefined, {
      evidence: { sourceRefIds: [DRAMA_SCRIPT_SOURCE_REF], readReceiptIds: ['r2'] },
    })).toBe(true);
  });

  it('notes and adopt warnings stay soft and do not claim server gate', () => {
    const ok = dramaScriptSourceResultEvidenceNote(true);
    const bad = dramaScriptSourceResultEvidenceNote(false);
    expect(ok).toContain(DRAMA_SCRIPT_SOURCE_REF);
    expect(ok).toContain(DRAMA_SCRIPT_REVISION_READ);
    expect(ok).toContain('不扩媒体');
    expect(bad).toContain('未同时引用');
    expect(dramaScriptSourceAdoptEvidenceWarning(true)).toBeNull();
    const warn = dramaScriptSourceAdoptEvidenceWarning(false);
    expect(warn).toContain('不是服务端门禁');
    expect(warn).toContain(DRAMA_SCRIPT_REVISION_READ);
  });
});

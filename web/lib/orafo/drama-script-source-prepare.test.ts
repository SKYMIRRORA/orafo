import { describe, expect, it } from 'vitest';
import type { DramaPrepared } from './drama-production';
import { DRAMA_SCRIPT_REVISION_READ } from './drama-script-recheck';
import {
  DRAMA_SCRIPT_SOURCE_REF,
  dramaScriptSourceInputReadGuidance,
  dramaScriptSourcePrepareApplies,
  dramaScriptSourcePrepareNote,
  dramaScriptSourcePrepareTasks,
  dramaScriptSourceRequiresRead,
} from './drama-script-source-prepare';

const id = (n: number) => `92000000-0000-4000-8000-${String(n).padStart(12, '0')}`;

describe('drama script-source prepare soft UX', () => {
  it('covers shot.plan / episode.draft / episode.revise / shot.revise only', () => {
    expect([...dramaScriptSourcePrepareTasks]).toEqual([
      'shot.plan',
      'episode.draft',
      'episode.revise',
      'shot.revise',
    ]);
    expect(dramaScriptSourcePrepareApplies('shot.plan')).toBe(true);
    expect(dramaScriptSourcePrepareApplies('episode.draft')).toBe(true);
    expect(dramaScriptSourcePrepareApplies('episode.revise')).toBe(true);
    expect(dramaScriptSourcePrepareApplies('shot.revise')).toBe(true);
    expect(dramaScriptSourcePrepareApplies('script.audit')).toBe(false);
    expect(dramaScriptSourcePrepareApplies('script.recheck')).toBe(false);
    expect(dramaScriptSourcePrepareApplies('professional.episode_writer')).toBe(false);
  });

  it('guides prepare that freeze is not yet a revision read', () => {
    for (const taskType of dramaScriptSourcePrepareTasks) {
      const note = dramaScriptSourcePrepareNote(taskType);
      expect(note).toContain(DRAMA_SCRIPT_SOURCE_REF);
      expect(note).toContain(DRAMA_SCRIPT_REVISION_READ);
      expect(note).toContain('不等于实际读取');
      expect(note).toContain('不扩媒体');
    }
    expect(dramaScriptSourcePrepareNote('shot.plan')).toContain('导演分镜规划');
    expect(dramaScriptSourcePrepareNote('episode.draft')).toContain('草拟全文候选');
  });

  it('guides confirm that binding is not evidence', () => {
    const guidance = dramaScriptSourceInputReadGuidance();
    expect(guidance).toContain(DRAMA_SCRIPT_REVISION_READ);
    expect(guidance).toContain(DRAMA_SCRIPT_SOURCE_REF);
    expect(guidance).toContain('不是证据');
    expect(guidance).toContain('不扩媒体');
  });

  it('requires read guidance when prepared task freezes script-source', () => {
    const withResource = {
      request: { taskType: 'shot.plan' },
      resources: [{ inputRefId: DRAMA_SCRIPT_SOURCE_REF, kind: 'script', id: id(1) }],
    } as unknown as DramaPrepared;
    expect(dramaScriptSourceRequiresRead(withResource)).toBe(true);
    expect(dramaScriptSourceRequiresRead({
      request: { taskType: 'episode.draft' },
      resources: [],
    } as unknown as DramaPrepared)).toBe(true);
    expect(dramaScriptSourceRequiresRead({
      request: { taskType: 'shot.plan' },
      resources: [{ inputRefId: 'candidate-source', kind: 'production_artifact', id: id(2) }],
    } as unknown as DramaPrepared)).toBe(false);
    expect(dramaScriptSourceRequiresRead({
      request: { taskType: 'script.audit', candidateArtifactId: id(3) },
      resources: [{ inputRefId: DRAMA_SCRIPT_SOURCE_REF, kind: 'script', id: id(1) }],
    } as unknown as DramaPrepared)).toBe(false);
    expect(dramaScriptSourceRequiresRead(null)).toBe(false);
  });
});

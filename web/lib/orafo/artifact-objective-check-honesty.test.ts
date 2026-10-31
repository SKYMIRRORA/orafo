import { describe, expect, it } from 'vitest';
import {
  ARTIFACT_OBJECTIVE_CHECK_ATTR,
  artifactObjectiveCheckDataProps,
  assessArtifactObjective,
  assessLocalProductionAcceptance,
  localRecipeArtifactType,
} from './artifact-objective-check-honesty';

describe('A21-N02 localRecipeArtifactType — single type per call', () => {
  it('maps known recipes; unknown → null (never invent)', () => {
    expect(localRecipeArtifactType('asset.inspect')).toBe('local.asset_inspect');
    expect(localRecipeArtifactType('text.prepare')).toBe('local.text_prepare');
    expect(localRecipeArtifactType('unknown.recipe')).toBeNull();
  });
});

describe('A21-N02 assessArtifactObjective — pass | fail | not_assessable | needs_evidence', () => {
  it('all required evidence present → pass; allowAcceptance true', () => {
    const a = assessArtifactObjective('local.asset_inspect', {
      contractPassed: true,
      checks: ['authorized_actual_asset_bytes'],
      payloadPresent: true,
      refs: ['asset:abc'],
    });
    expect(a.outcome).toBe('pass');
    expect(a.allowAcceptance).toBe(true);
    expect(a.missing).toEqual([]);
    expect(a.notAssessable).toEqual([]);
    expect(a.failed).toEqual([]);
    expect(a.message).toBe('');
    expect(artifactObjectiveCheckDataProps(a.dataState)[ARTIFACT_OBJECTIVE_CHECK_ATTR]).toBe('pass');
  });

  it('contractPassed false → fail (≠ not_assessable); never auto-pass', () => {
    const a = assessArtifactObjective('local.asset_inspect', {
      contractPassed: false,
      checks: ['x'],
      payloadPresent: true,
      refs: ['r1'],
    });
    expect(a.outcome).toBe('fail');
    expect(a.allowAcceptance).toBe(false);
    expect(a.failed).toEqual(['contract']);
    expect(a.message).toContain('未通过');
    expect(a.message).toContain('不会自动验收');
  });

  it('null/undefined contract → not_assessable (≠ fail ≠ pass); never auto-pass', () => {
    const a = assessArtifactObjective('local.text_prepare', {
      contractPassed: null,
      checks: ['schema_ok'],
      payloadPresent: true,
    });
    const b = assessArtifactObjective('local.text_prepare', {
      contractPassed: undefined,
      checks: ['schema_ok'],
      payloadPresent: true,
    });
    expect(a.outcome).toBe('not_assessable');
    expect(b.outcome).toBe('not_assessable');
    expect(a.allowAcceptance).toBe(false);
    expect(a.notAssessable).toContain('contract');
    expect(a.failed).toEqual([]);
    expect(a.message).toContain('不可判断');
    expect(a.message).toContain('not_assessable');
  });

  it('empty checks → needs_evidence (≠ not_assessable); never auto-pass on missing', () => {
    const a = assessArtifactObjective('local.text_prepare', {
      contractPassed: true,
      checks: [],
      payloadPresent: true,
    });
    expect(a.outcome).toBe('needs_evidence');
    expect(a.allowAcceptance).toBe(false);
    expect(a.missing).toEqual(['checks']);
    expect(a.message).toContain('缺证');
    expect(a.message).toContain('不会因缺证自动验收');
  });

  it('absent checks array → not_assessable (cannot judge); never treat as pass', () => {
    const a = assessArtifactObjective('local.asset_inspect', {
      contractPassed: true,
      checks: null,
      payloadPresent: true,
      refs: ['r1'],
    });
    expect(a.outcome).toBe('not_assessable');
    expect(a.allowAcceptance).toBe(false);
    expect(a.notAssessable).toContain('checks');
  });

  it('missing payload → needs_evidence; allowAcceptance false', () => {
    const a = assessArtifactObjective('local.text_prepare', {
      contractPassed: true,
      checks: ['ok'],
      payloadPresent: false,
    });
    expect(a.outcome).toBe('needs_evidence');
    expect(a.missing).toEqual(['payload']);
    expect(a.allowAcceptance).toBe(false);
  });

  it('asset_inspect empty refs → needs_evidence; text_prepare does not require refs', () => {
    const asset = assessArtifactObjective('local.asset_inspect', {
      contractPassed: true,
      checks: ['ok'],
      payloadPresent: true,
      refs: [],
    });
    expect(asset.outcome).toBe('needs_evidence');
    expect(asset.missing).toEqual(['refs']);
    expect(asset.allowAcceptance).toBe(false);

    const text = assessArtifactObjective('local.text_prepare', {
      contractPassed: true,
      checks: ['ok'],
      payloadPresent: true,
    });
    expect(text.outcome).toBe('pass');
    expect(text.allowAcceptance).toBe(true);
  });

  it('fail wins over not_assessable and needs_evidence', () => {
    const a = assessArtifactObjective('local.asset_inspect', {
      contractPassed: false,
      checks: null,
      payloadPresent: false,
      refs: [],
    });
    expect(a.outcome).toBe('fail');
    expect(a.failed).toContain('contract');
    expect(a.allowAcceptance).toBe(false);
  });

  it('not_assessable wins over needs_evidence when no fail', () => {
    const a = assessArtifactObjective('local.asset_inspect', {
      contractPassed: true,
      checks: null,
      payloadPresent: false,
      refs: [],
    });
    expect(a.outcome).toBe('not_assessable');
    expect(a.notAssessable).toContain('checks');
    expect(a.allowAcceptance).toBe(false);
  });
});

describe('A21-N02 assessLocalProductionAcceptance — never auto-pass', () => {
  it('unknown recipe → not_assessable; allowAcceptance false', () => {
    const a = assessLocalProductionAcceptance({
      recipe: 'drama.role.result',
      contractPassed: true,
      checks: ['ok'],
      payloadPresent: true,
      refs: ['r'],
    });
    expect(a.outcome).toBe('not_assessable');
    expect(a.allowAcceptance).toBe(false);
    expect(a.notAssessable).toContain('artifact_type');
  });

  it('asset.inspect full evidence → pass', () => {
    const a = assessLocalProductionAcceptance({
      recipe: 'asset.inspect',
      contractPassed: true,
      checks: ['sha256_matches_registration'],
      payloadPresent: true,
      refs: ['asset:1'],
    });
    expect(a.outcome).toBe('pass');
    expect(a.allowAcceptance).toBe(true);
    expect(a.artifactType).toBe('local.asset_inspect');
  });

  it('contractPassed alone is NOT enough when payload/checks incomplete', () => {
    const a = assessLocalProductionAcceptance({
      recipe: 'asset.inspect',
      contractPassed: true,
      checks: ['ok'],
      payloadPresent: false,
      refs: ['r'],
    });
    expect(a.outcome).toBe('needs_evidence');
    expect(a.allowAcceptance).toBe(false);
  });
});
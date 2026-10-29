import { createHash } from 'node:crypto';
import { describe, expect, it } from 'vitest';
import { methodLearningEvidenceFromCase, methodLearningEvidenceReference, methodLearningEvidenceSchema, type MethodLearningEvidence } from './method-learning-evidence';
import { teamJSON } from './creative-team-center';

const id = (n: number) => `aaaaaaaa-aaaa-4aaa-8aaa-${String(n).padStart(12, '0')}`;
const ref = { kind: 'definition' as const, id: 'episode_writer', revision: 1, digest: 'd'.repeat(64) };
const evidence = (): MethodLearningEvidence => ({ schemaVersion: 1, scope: 'original_author_project', authorId: id(1), projectId: id(2), branchId: id(3), sources: [{ evaluationId: id(4), taskId: id(5), generation: 1, runId: id(6), definitionRef: ref, inputDigest: 'b'.repeat(64), sourceDigest: 'c'.repeat(64) }], deidentifiedConfirmed: true, reuseRightsConfirmed: true });
function candidate(options: { projectId?: string; branchId?: string; evaluationId?: string; artifactId?: string } = {}) {
  const body = { schemaVersion: 1, kind: 'creative_team_case_candidate', caseId: options.evaluationId ?? id(4), revisionId: id(8), createdAt: '2026-10-29T00:00:00.000Z', scope: { workspaceId: id(9), projectId: options.projectId ?? id(2), branchId: options.branchId ?? id(3), target: options.artifactId ? 'artifact' : 'generation', ...(options.artifactId ? { artifactId: options.artifactId } : {}) }, origin: { planId: id(10), taskId: id(5), generation: 1, runId: id(6), definitionRef: ref, inputDigest: 'b'.repeat(64), sourceDigest: 'c'.repeat(64), evaluationCommandId: options.evaluationId ?? id(4) }, rubric: { version: 1, criteria: ['grounding'], failureClass: 'missing_evidence' }, observed: { verdict: 'needs_revision', score: 1, readReceiptIds: [], sourceReferences: [], knownArtifacts: options.artifactId ? [options.artifactId] : [], unknownAttempts: 0, observedAt: '2026-10-29T00:00:00.000Z', loadedEntries: 0, coverage: { returned: 0, hasMore: false, completeForQuery: true } }, gaps: ['input_reference_only', 'full_agent_adapter_missing', 'history_snapshot_unverified'], modelCalled: false, state: 'candidate' };
  return { ...body, digest: createHash('sha256').update(teamJSON(body)).digest('hex') };
}

describe('method learning source metadata and opaque reference', () => {
  it('matches the Go canonical digest vector and exposes only the opaque author operation reference', async () => {
    const result = await methodLearningEvidenceReference(id(7), evidence());
    expect(result).toEqual({ schemaVersion: 1, operationId: id(7), digest: 'c6e6f71a2d32afcf1b0aa85aff2c7a4cd9e9a2bc5a42349695108c8e6e453929' });
    expect(JSON.stringify(result)).not.toContain(id(4)); expect(JSON.stringify(result)).not.toContain('deidentifiedConfirmed');
    expect(await methodLearningEvidenceReference('', undefined)).toBeUndefined();
  });
  it.each(['deidentifiedConfirmed', 'reuseRightsConfirmed'] as const)('requires explicit %s before building a publication reference', async key => {
    await expect(methodLearningEvidenceReference(id(7), { ...evidence(), [key]: false })).rejects.toThrow('明确确认');
  });
  it('rejects duplicate evaluations, unknown body fields and invented non-author scope', () => {
    expect(() => methodLearningEvidenceSchema.parse({ ...evidence(), sources: [...evidence().sources, ...evidence().sources] })).toThrow();
    expect(() => methodLearningEvidenceSchema.parse({ ...evidence(), rawReport: 'PRIVATE_RAW_REPORT' })).toThrow();
    expect(() => methodLearningEvidenceSchema.parse({ ...evidence(), scope: 'workspace_public' })).toThrow();
  });
  it('imports only source pins and resets both rights confirmations, keeping local snapshot limitations honest', async () => {
    const c = candidate(), selected = await methodLearningEvidenceFromCase(JSON.stringify(c), id(1), id(2));
    expect(selected).toEqual({ ...evidence(), deidentifiedConfirmed: false, reuseRightsConfirmed: false });
    expect(selected).not.toHaveProperty('score'); expect(selected).not.toHaveProperty('observed'); expect(selected).not.toHaveProperty('rubric'); expect(selected).not.toHaveProperty('gaps');
    expect(c.gaps).toContain('history_snapshot_unverified');
  });
  it('preserves exact original artifact scope instead of widening a partial evaluation', async () => {
    const selected = await methodLearningEvidenceFromCase(JSON.stringify(candidate({ artifactId: id(11) })), id(1), id(2));
    expect(selected.sources[0].artifactId).toBe(id(11));
  });
  it('refuses corrupt candidate JSON or local digest without accepting any source', async () => {
    await expect(methodLearningEvidenceFromCase('{', id(1), id(2))).rejects.toThrow();
    const c = candidate(); c.origin.sourceDigest = 'f'.repeat(64);
    await expect(methodLearningEvidenceFromCase(JSON.stringify(c), id(1), id(2))).rejects.toThrow('摘要不一致');
  });
  it('does not merge sources across project, author or branch, or silently replace an old evaluation', async () => {
    await expect(methodLearningEvidenceFromCase(JSON.stringify(candidate({ projectId: id(90) })), id(1), id(2))).rejects.toThrow('本工程');
    await expect(methodLearningEvidenceFromCase(JSON.stringify(candidate({ evaluationId: id(12) })), id(90), id(2), evidence())).rejects.toThrow('其他作者');
    await expect(methodLearningEvidenceFromCase(JSON.stringify(candidate({ branchId: id(90), evaluationId: id(12) })), id(1), id(2), evidence())).rejects.toThrow('其他作者');
    await expect(methodLearningEvidenceFromCase(JSON.stringify(candidate()), id(1), id(2), evidence())).rejects.toThrow('已选入');
  });
  it('caps explicit sources and clears previous attestations after a source change', async () => {
    const current = evidence(); current.sources = [4, 12, 13, 14].map(n => ({ ...current.sources[0], evaluationId: id(n) }));
    await expect(methodLearningEvidenceFromCase(JSON.stringify(candidate({ evaluationId: id(15) })), id(1), id(2), current)).rejects.toThrow();
    const next = await methodLearningEvidenceFromCase(JSON.stringify(candidate({ evaluationId: id(12) })), id(1), id(2), evidence());
    expect(next.sources).toHaveLength(2); expect(next.deidentifiedConfirmed).toBe(false); expect(next.reuseRightsConfirmed).toBe(false);
  });
});

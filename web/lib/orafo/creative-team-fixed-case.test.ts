import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TeamFixedCaseBuilder, TeamFixedCaseSummary } from '@/components/creative-team-fixed-case';
import { CreativeTeamClient, teamJSON, type TeamComparison, type TeamDocumentView, type TeamEvaluations, type TeamIdentity, type TeamTraceDetail } from './creative-team-center';
import { buildTeamFixedCase, exportTeamFixedCase, parseTeamFixedCase, readTeamFixedCase, saveTeamFixedCase, teamFixedCaseComparison, teamFixedCaseComparisonMatches, teamFixedCaseComparisonProblem, teamFixedCaseKey, teamFixedCaseOriginMatches, type TeamFixedCase } from './creative-team-fixed-case';

const id = (n: number) => `94000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const identity: TeamIdentity = { userId: id(1), workspaceId: id(2) }, projectId = id(3), branchId = id(4);
const ref = { kind: 'definition', id: 'episode_writer', revision: 7, digest: 'a'.repeat(64) };
const at = '2026-10-26T00:00:00.000Z';
function fixture() {
  const detail: TeamTraceDetail = {
    trace: { planId: id(5), taskId: id(6), generation: 2, currentGeneration: 3, planRevision: 4, taskRevision: 5, runId: id(7), taskType: 'episode.revise', roleId: 'episode_writer', roleRevision: 1,
      gatewayConfigurationId: 'b'.repeat(64), definitionRef: { ...ref }, definitionSource: 'fixed_definition', sourceDigest: 'c'.repeat(64), inputDigest: 'd'.repeat(64), state: 'succeeded', createdAt: at, updatedAt: at,
      counts: { attempts: 1, tools: 1, reads: 1, handoffs: 0, findings: 0, reworks: 0, artifacts: 1, adoptions: 0 },
      usage: { inputTokens: 30, outputTokens: 40, reportedAttempts: 1, unknownAttempts: 0, costStatus: 'settled' } },
    entries: [
      { id: id(8), kind: 'read', at, state: 'succeeded', readReceiptId: id(9), complete: true, coveredCount: 3, omittedCount: 0 },
      { id: id(10), kind: 'artifact', at, artifactId: id(10), state: 'candidate' },
      { id: id(7), kind: 'memory_selection', at, state: 'selected_not_usage', memoryIds: [id(11)], retrievalIds: [id(12)] },
      { id: id(13), kind: 'knowledge_usage', at, state: 'failed', usageCertainty: 'not_dispatched', knowledgeIds: [id(14)], knowledgePreviewIds: [id(15)] },
    ],
    coverage: { returned: 4, limit: 30, hasMore: false, completeForQuery: true, scope: 'original_author_project_branch' }, observedAt: at,
  };
  const evaluation: TeamEvaluations['evaluations'][number] = { commandId: id(16), projectId, branchId, taskId: id(6), generation: 2, definitionRef: { ...ref }, artifactId: id(10), score: 2, verdict: 'needs_revision', comment: 'SECRET 原稿和隐藏 prompt，不得外带', planId: id(5), runId: id(7), inputDigest: 'd'.repeat(64), sourceDigest: 'c'.repeat(64), createdAt: at };
  return { detail, evaluation };
}
const options = { criteria: ['grounding', 'scope'] as const, failureClass: 'missing_evidence' as const, target: 'artifact' as const };
async function build(f = fixture(), parent?: string) { return buildTeamFixedCase(identity, projectId, branchId, f.detail, f.evaluation, { ...options, criteria: [...options.criteria] }, parent); }
async function rehash(value: TeamFixedCase) { const { digest: _ignored, ...payload } = value; const bytes = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(teamJSON(payload))); return { ...payload, digest: Array.from(new Uint8Array(bytes), row => row.toString(16).padStart(2, '0')).join('') }; }
let current: TeamIdentity | null, memory: Map<string, string>;
const store = { getItem: (key: string) => memory.get(key) ?? null, setItem: (key: string, value: string) => { memory.set(key, value); }, removeItem: (key: string) => { memory.delete(key); } };
const client = (request = vi.fn()) => new CreativeTeamClient(identity, { current: () => current, storage: store, http: { request } });
beforeEach(() => { current = { ...identity }; memory = new Map(); });

describe('fixed case candidate from an existing original human evaluation', () => {
  it('projects only versioned references and rubric, excluding private bodies, comments and approvals', async () => {
    const f = fixture(); Object.assign(f.detail, { prompt: 'SECRET', payload: 'PRIVATE', approved: true }); Object.assign(f.evaluation, { hiddenPrompt: 'HIDDEN', quoteId: id(99) });
    const candidate = await build(f), exported = await exportTeamFixedCase(candidate);
    expect(candidate).toMatchObject({ caseId: f.evaluation.commandId, state: 'candidate', modelCalled: false, scope: { projectId, branchId, target: 'artifact', artifactId: id(10) }, origin: { generation: 2, definitionRef: ref, inputDigest: f.detail.trace.inputDigest } });
    expect(exported).not.toMatch(/SECRET|PRIVATE|HIDDEN|comment|prompt|approved|quoteId|professionalPrompt/);
    expect(JSON.parse(exported)).toEqual(candidate); expect(candidate.digest).toMatch(/^[a-f0-9]{64}$/);
  });
  it.each(['projectId', 'branchId', 'planId', 'taskId', 'runId', 'inputDigest', 'sourceDigest', 'generation', 'definitionRef'] as const)('refuses a different original evaluation identity: %s', field => {
    const f = fixture(); Object.assign(f.evaluation, { [field]: field === 'generation' ? 3 : field === 'definitionRef' ? { ...ref, id: 'script_reviewer' } : id(99) });
    return expect(build(f)).rejects.toThrow('不一致');
  });
  it('does not make a fixed definition out of a legacy builtin or a PromptDefinition', async () => {
    const f = fixture(); delete f.detail.trace.definitionRef; await expect(build(f)).rejects.toThrow('不一致');
    f.detail.trace.definitionRef = { ...ref, kind: 'promptDefinition' }; f.evaluation.definitionRef = f.detail.trace.definitionRef; await expect(build(f)).rejects.toThrow('不一致');
  });
  it('keeps a local artifact review scoped to that artifact and requires its observed original record', async () => {
    const f = fixture();
    await expect(buildTeamFixedCase(identity, projectId, branchId, f.detail, f.evaluation, { ...options, criteria: ['scope'], target: 'generation' })).rejects.toThrow('局部产物');
    f.detail.entries = f.detail.entries.filter(row => row.kind !== 'artifact'); await expect(build(f)).rejects.toThrow('补读');
    f.evaluation.artifactId = id(99); await expect(build(f)).rejects.toThrow('补读');
  });
  it('keeps a whole-generation review distinct from an artifact review', async () => {
    const f = fixture(); delete f.evaluation.artifactId;
    await expect(build(f)).rejects.toThrow('用途范围');
    const candidate = await buildTeamFixedCase(identity, projectId, branchId, f.detail, f.evaluation, { criteria: ['creative_quality'], failureClass: 'positive', target: 'generation' });
    expect(candidate.scope.target).toBe('generation'); expect(candidate.scope.artifactId).toBeUndefined();
  });
  it('preserves selections versus dispatched usage and explicit read receipts without claiming selected content was read', async () => {
    const candidate = await build();
    expect(candidate.observed.readReceiptIds).toEqual([id(9)]);
    expect(candidate.observed.sourceReferences).toEqual(expect.arrayContaining([
      expect.objectContaining({ kind: 'memory_selection', state: 'selected_not_usage', memoryIds: [id(11)], retrievalIds: [id(12)] }),
      expect.objectContaining({ kind: 'knowledge_usage', state: 'failed', usageCertainty: 'not_dispatched', knowledgeIds: [id(14)] }),
    ]));
    expect(candidate.gaps).toContain('history_snapshot_unverified');
  });
  it('preserves real provider call IDs, read-hash receipts and operation-step IDs as separate original references', async () => {
    const f = fixture(), readReceiptId = 'read-1488060f1b889b27f61c2dbbe74fbb63baa82432';
    f.detail.entries[0] = { ...f.detail.entries[0], id: 'read-script-source', operationId: id(7) + '-step-0001', operationType: 'drama.script.revision.read', readReceiptId };
    f.detail.entries[3].id = id(7) + '-step-0001';
    const candidate = await build(f), exported = JSON.parse(await exportTeamFixedCase(candidate));
    expect(candidate.observed.readReceiptIds).toEqual([readReceiptId]);
    expect(candidate.observed.sourceReferences[0]).toMatchObject({ entryId: 'read-script-source', readReceiptId, kind: 'read', state: 'succeeded', complete: true });
    expect(candidate.observed.sourceReferences[2].entryId).toBe(id(7) + '-step-0001');
    expect(exported.observed.readReceiptIds).toEqual([readReceiptId]); expect(exported.observed.sourceReferences[0].entryId).toBe('read-script-source');
  });
  it('accepts the bounded punctuation of the original call-ID contract without rewriting identifiers', async () => {
    const f = fixture(), callId = 'call:Original.Source_01-Read';
    f.detail.entries[0].id = callId; f.detail.entries[0].readReceiptId = callId;
    expect((await build(f)).observed.sourceReferences[0]).toMatchObject({ entryId: callId, readReceiptId: callId });
  });
  it.each(['private body', 'bad\nreference', '<script>', 'x'.repeat(129)])('refuses invalid source reference metadata instead of silently dropping evidence: %s', async invalid => {
    const f = fixture(); f.detail.entries[0].id = invalid; await expect(build(f)).rejects.toThrow('没有丢弃证据');
    f.detail.entries[0].id = 'read-script-source'; f.detail.entries[0].readReceiptId = invalid; await expect(build(f)).rejects.toThrow('读取回执');
  });
  it('refuses a successful read without its original receipt rather than exporting empty evidence', async () => {
    const f = fixture(); delete f.detail.entries[0].readReceiptId; await expect(build(f)).rejects.toThrow('读取回执');
  });
  it('keeps page coverage, entry coverage, deleted sources and unknown attempts as separate gaps', async () => {
    const f = fixture(); f.detail.coverage = { ...f.detail.coverage, returned: 1 }; f.detail.entries[0].complete = false; f.detail.entries[0].omittedCount = 2;
    f.detail.entries[2].memoryInvalidated = true; f.detail.entries[3].payloadDeleted = true; f.detail.trace.usage.unknownAttempts = 1;
    const candidate = await build(f);
    expect(candidate.observed).toMatchObject({ loadedEntries: 4, coverage: { returned: 1, completeForQuery: true }, unknownAttempts: 1 });
    expect(candidate.gaps).toEqual(expect.arrayContaining(['trace_incomplete', 'source_unavailable', 'unknown_attempts']));
    expect(candidate.observed.sourceReferences.filter(row => row.unavailable)).toHaveLength(2);
  });
  it('does not silently mark an unread page as a complete trace', async () => {
    const f = fixture(); f.detail.coverage.hasMore = true; f.detail.coverage.completeForQuery = false;
    expect((await build(f)).gaps).toContain('trace_incomplete');
  });
  it('does not carry arbitrary source metadata strings or invalid IDs into export', async () => {
    const f = fixture(); f.detail.entries[2].memoryIds!.push('SECRET source body'); f.detail.entries[2].state = 'SECRET_STATE'; f.detail.entries[3].usageCertainty = 'PRIVATE_CERTAINTY';
    const candidate = await build(f), exported = await exportTeamFixedCase(candidate);
    expect(exported).not.toMatch(/SECRET|PRIVATE/); expect(candidate.observed.sourceReferences[1].state).toBe('not_reported');
  });
  it('marks an unavailable gateway reference and rejects an empty rubric', async () => {
    const f = fixture(); f.detail.trace.gatewayConfigurationId = 'unsupported-config';
    expect((await build(f)).gaps).toContain('configuration_unrecorded');
    await expect(buildTeamFixedCase(identity, projectId, branchId, f.detail, f.evaluation, { ...options, criteria: [] })).rejects.toThrow();
    f.detail.trace.gatewayConfigurationId = id(40); expect((await build(f)).origin.gatewayConfigurationId).toBe(id(40));
  });
  it('creates a new immutable candidate revision while retaining its parent and the original definition', async () => {
    const first = await build(), second = await build(fixture(), first.revisionId);
    expect(second.revisionId).not.toBe(first.revisionId); expect(second.parentRevisionId).toBe(first.revisionId); expect(second.caseId).toBe(first.caseId);
    expect(teamFixedCaseComparison(second)).toEqual({ projectId, branchId, selection: { kind: 'definition', key: 'episode_writer' }, leftRevision: 7 });
  });
  it.each(['digest', 'extra', 'called', 'definition'] as const)('refuses a tampered or widened export: %s', async mutation => {
    const candidate = await build(); let value: unknown = candidate;
    if (mutation === 'digest') value = { ...candidate, rubric: { ...candidate.rubric, failureClass: 'positive' } };
    if (mutation === 'extra') value = { ...candidate, prompt: 'SECRET' };
    if (mutation === 'called') value = { ...candidate, modelCalled: true };
    if (mutation === 'definition') value = { ...candidate, origin: { ...candidate.origin, definitionRef: { ...ref, kind: 'promptDefinition' } } };
    await expect(parseTeamFixedCase(value)).rejects.toThrow();
  });
  it('keeps the original definition and scope pinned until old versions have actually been read', async () => {
    const candidate = await build(), selection = { kind: 'definition' as const, key: ref.id };
    const view = { versions: [{ revision: 7, digest: ref.digest }] } as TeamDocumentView;
    expect(teamFixedCaseComparisonProblem(candidate, selection, view, projectId, branchId, '7')).toBe('');
    expect(teamFixedCaseComparisonProblem(candidate, { ...selection, key: 'script_reviewer' }, view, projectId, branchId, '7')).toContain('原定义不同');
    expect(teamFixedCaseComparisonProblem(candidate, selection, { ...view, versions: [] }, projectId, branchId, '7')).toContain('尚未读到');
    expect(teamFixedCaseComparisonProblem(candidate, selection, { ...view, versions: [{ ...view.versions[0], digest: 'f'.repeat(64) }] }, projectId, branchId, '7')).toContain('摘要');
    expect(teamFixedCaseComparisonProblem(candidate, selection, view, id(99), branchId, '7')).toContain('固定范围');
    expect(teamFixedCaseComparisonProblem(candidate, selection, view, projectId, branchId, '8')).toContain('固定范围');
  });
  it('restores only the exact original task, scope, definition and evaluation purpose', async () => {
    const f = fixture(), candidate = await build(f);
    expect(teamFixedCaseOriginMatches(candidate, projectId, branchId, f.detail, f.evaluation)).toBe(true);
    expect(teamFixedCaseOriginMatches(candidate, id(99), branchId, f.detail, f.evaluation)).toBe(false);
    for (const patch of [{ planId: id(99) }, { runId: id(99) }, { definitionRef: { ...ref, id: 'script_reviewer' } }, { inputDigest: 'e'.repeat(64) }]) expect(teamFixedCaseOriginMatches(candidate, projectId, branchId, { ...f.detail, trace: { ...f.detail.trace, ...patch } }, f.evaluation)).toBe(false);
    expect(teamFixedCaseOriginMatches(candidate, projectId, branchId, f.detail, { ...f.evaluation, artifactId: undefined })).toBe(false);
    await expect(parseTeamFixedCase({ ...candidate, scope: { ...candidate.scope, target: 'generation' } })).rejects.toThrow();
  });
  it('checks both comparison definitions, selected revisions and their immutable digests', async () => {
    const candidate = await build(), right = { ...ref, revision: 8, digest: 'e'.repeat(64) };
    const result = { left: { ref }, right: { ref: right } } as TeamComparison;
    expect(teamFixedCaseComparisonMatches(candidate, result, 8, right.digest)).toBe(true);
    expect(teamFixedCaseComparisonMatches(candidate, result, 9, right.digest)).toBe(false);
    expect(teamFixedCaseComparisonMatches(candidate, result, 8)).toBe(false);
    expect(teamFixedCaseComparisonMatches(candidate, { ...result, left: { ...result.left, ref: { ...ref, kind: 'promptDefinition' } } }, 8, right.digest)).toBe(false);
    expect(teamFixedCaseComparisonMatches(candidate, { ...result, right: { ...result.right, ref: { ...right, id: 'script_reviewer' } } }, 8, right.digest)).toBe(false);
    expect(teamFixedCaseComparisonMatches(candidate, { ...result, right: { ...result.right, ref: { ...right, digest: 'f'.repeat(64) } } }, 8, right.digest)).toBe(false);
  });
});

describe('local version save and original maintenance draft boundaries', () => {
  it('saves and restores metadata without HTTP calls or changing existing definition and evaluation drafts', async () => {
    const request = vi.fn(), c = client(request), f = fixture(), key = teamFixedCaseKey(f.detail.trace, f.evaluation);
    const originalDefinition = c.saveDraft('definition', 'episode_writer', 3, '保留原专业草稿'), originalEvaluation = c.saveDraft('evaluation', 'original-evaluation', 0, '保留原人工评价');
    const candidate = await build(f); expect(await saveTeamFixedCase(c, key, candidate)).toMatchObject({ headSaved: true });
    expect(await readTeamFixedCase(c, key)).toEqual(candidate); expect(c.draft('definition', 'episode_writer')).toEqual(originalDefinition); expect(c.draft('evaluation', 'original-evaluation')).toEqual(originalEvaluation);
    expect(c.operations()).toEqual([]); expect(request).not.toHaveBeenCalled();
  });
  it('does not show another maintainer or workspace the saved candidate, then restores the original account', async () => {
    const c = client(), f = fixture(), key = teamFixedCaseKey(f.detail.trace, f.evaluation), candidate = await build(); await saveTeamFixedCase(c, key, candidate);
    current = { userId: id(90), workspaceId: identity.workspaceId }; await expect(readTeamFixedCase(c, key)).rejects.toThrow('身份');
    const other = new CreativeTeamClient(current, { current: () => current, storage: store }); expect(await readTeamFixedCase(other, key)).toBeNull();
    current = { userId: identity.userId, workspaceId: id(91) }; const workspace = new CreativeTeamClient(current, { current: () => current, storage: store }); expect(await readTeamFixedCase(workspace, key)).toBeNull();
    current = identity; expect(await readTeamFixedCase(c, key)).toEqual(candidate);
  });
  it('keeps both immutable revisions and refuses replacement of an existing revision', async () => {
    const c = client(), f = fixture(), key = teamFixedCaseKey(f.detail.trace, f.evaluation), first = await build(), second = await build(f, first.revisionId);
    await saveTeamFixedCase(c, key, first); await saveTeamFixedCase(c, key, second);
    expect(c.draft('evaluation', `${key}:revision:${first.revisionId}`)?.text).toContain(first.digest); expect(await readTeamFixedCase(c, key)).toEqual(second);
    const altered = await rehash({ ...first, rubric: { ...first.rubric, failureClass: 'positive' } }); await expect(saveTeamFixedCase(c, key, altered)).rejects.toThrow('不能覆盖');
  });
  it('keeps the immutable revision when the latest pointer fails and exposes the failure for immediate export', async () => {
    const f = fixture(), key = teamFixedCaseKey(f.detail.trace, f.evaluation), candidate = await build();
    const failing = { ...store, setItem: (storageKey: string, value: string) => { if (storageKey.endsWith(encodeURIComponent(key + ':head'))) throw new Error('quota'); store.setItem(storageKey, value); } };
    const c = new CreativeTeamClient(identity, { current: () => current, storage: failing });
    expect(await saveTeamFixedCase(c, key, candidate)).toMatchObject({ headSaved: false }); expect(await readTeamFixedCase(c, key)).toBeNull();
    expect(c.draft('evaluation', `${key}:revision:${candidate.revisionId}`)?.text).toContain(candidate.digest); expect(await exportTeamFixedCase(candidate)).toContain(candidate.digest);
  });
  it('refuses storage identity mismatches and moved indexes without overwriting original candidates', async () => {
    const c = client(), f = fixture(), key = teamFixedCaseKey(f.detail.trace, f.evaluation), candidate = await build();
    await expect(saveTeamFixedCase(c, key + 'other', candidate)).rejects.toThrow('身份不一致');
    c.saveDraft('evaluation', key + ':head', 0, JSON.stringify({ owner: { ...identity, userId: id(99) }, candidate })); await expect(readTeamFixedCase(c, key)).rejects.toThrow('不属于');
    c.saveDraft('evaluation', key + 'other:head', 0, JSON.stringify({ owner: identity, candidate })); await expect(readTeamFixedCase(c, key + 'other')).rejects.toThrow('索引不一致');
  });
  it('rechecks identity after asynchronous digest verification before saving or returning old-account data', async () => {
    const c = client(), f = fixture(), key = teamFixedCaseKey(f.detail.trace, f.evaluation), candidate = await build();
    const saving = saveTeamFixedCase(c, key, candidate); current = null; await expect(saving).rejects.toThrow('身份'); expect(memory.size).toBe(0);
    current = identity; await saveTeamFixedCase(c, key, candidate); const reading = readTeamFixedCase(c, key); current = null; await expect(reading).rejects.toThrow('身份');
  });
  it('renders actionable metadata controls and visible limits without evaluating or copying private comments', async () => {
    const request = vi.fn(), c = client(request), f = fixture(), candidate = await build();
    const summary = renderToStaticMarkup(createElement(TeamFixedCaseSummary, { candidate }));
    expect(summary).toContain('未运行评测'); expect(summary).toContain('分页未固定'); expect(summary).toContain('不能证明配置造成提升'); expect(summary).not.toContain('SECRET');
    const perform = vi.fn(), onComparison = vi.fn(), ui = renderToStaticMarkup(createElement(TeamFixedCaseBuilder, { client: c, projectId, branchId, ...f, busy: false, perform, onComparison }));
    expect(ui).toContain('在本机保存候选修订'); expect(ui).toContain('生成白名单导出 JSON'); expect(ui).toContain('带入原版本比较'); expect(ui).toContain('局部评价');
    expect(request).not.toHaveBeenCalled(); expect(perform).not.toHaveBeenCalled(); expect(onComparison).not.toHaveBeenCalled();
  });
});

import { describe, expect, it, vi } from 'vitest';
import { OrafoApiError } from './http';
import type { RunRow } from './runtime';
import {
  fetchPreparationRunsPage,
  mergePreparationDiscovery,
  preparationGoalKind,
  preparationJobsListCopy,
  preparationJobsListKind,
  PREPARATION_AUDIT_MARKER,
  PREPARATION_PLAN_MARKER,
  type PreparationLocalJobRef,
} from './script-preparation-discover';

const projectId = '11111111-1111-4111-8111-111111111111';
const branchId = '22222222-2222-4222-8222-222222222222';
const scriptId = '33333333-3333-4333-8333-333333333333';

function run(partial: Partial<RunRow> & Pick<RunRow, 'id' | 'state' | 'goal'>): RunRow {
  return {
    planRevision: 1,
    modality: 'text',
    scope: { projectId, branchId, objectIds: [scriptId] },
    createdAt: '2026-10-30T00:00:00Z',
    updatedAt: '2026-10-30T00:00:00Z',
    ...partial,
  };
}

describe('preparationJobsListKind empty ≠ truncated ≠ auth ≠ fail (A20-N05)', () => {
  const base = { localCount: 0, jobCount: 0, discoveredCount: 0, truncated: false };

  it('keeps loading, empty, truncated, auth, and load-error pairwise distinct', () => {
    expect(preparationJobsListKind({ ...base, loadState: 'loading' })).toBe('loading');
    expect(preparationJobsListKind({ ...base, loadState: 'ready' })).toBe('empty');
    expect(preparationJobsListKind({ ...base, loadState: 'ready', truncated: true })).toBe('truncated');
    expect(preparationJobsListKind({ ...base, loadState: 'auth' })).toBe('auth-denied');
    expect(preparationJobsListKind({ ...base, loadState: 'error' })).toBe('load-error');
    expect(preparationJobsListKind({ ...base, loadState: 'ready', discoveredCount: 1 })).toBe('ready');
  });

  it('keeps copy strings pairwise distinct for empty vs truncated vs auth vs fail', () => {
    const empty = preparationJobsListCopy('empty');
    const truncated = preparationJobsListCopy('truncated');
    const auth = preparationJobsListCopy('auth-denied');
    const fail = preparationJobsListCopy('load-error');
    const ready = preparationJobsListCopy('ready');
    const titles = [empty.title, truncated.title, auth.title, fail.title, ready.title];
    expect(new Set(titles).size).toBe(5);
    expect(empty.title).toMatch(/没有未完成/);
    expect(empty.body).toMatch(/不是截断|无权|读取失败/);
    expect(truncated.title).toMatch(/截断/);
    expect(auth.title).toMatch(/无权/);
    expect(fail.title).toMatch(/没有读出来/);
    expect(ready.body).toMatch(/不会自动重新提交|不会自动重派|只核对原/);
    expect(empty.title).not.toMatch(/截断|无权|读出来/);
    expect(truncated.title).not.toMatch(/无权|读出来|没有未完成/);
    expect(auth.title).not.toMatch(/截断|读出来|没有未完成/);
    expect(fail.title).not.toMatch(/截断|无权|没有未完成/);
  });
});

describe('mergePreparationDiscovery local recent-12 miss ≠ lost', () => {
  it('surfaces server unfinished RunID when local index is empty', () => {
    const server = run({
      id: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',
      state: 'running',
      goal: `${PREPARATION_PLAN_MARKER}\n${JSON.stringify({ source: { title: '来信' } })}`,
    });
    const merged = mergePreparationDiscovery({
      localJobs: [],
      serverRuns: [server],
      projectId,
      branchId,
      truncated: false,
      loadState: 'ready',
    });
    expect(merged.jobs).toHaveLength(0);
    expect(merged.discovered).toHaveLength(1);
    expect(merged.discovered[0].runId).toBe(server.id);
    expect(merged.discovered[0].localIndexMiss).toBe(true);
    expect(merged.discovery.localMissNotLost).toBe(true);
    expect(merged.discovery.kind).toBe('ready');
    expect(merged.discovery.message).toMatch(/不判定任务丢失|recent-12/);
    expect(merged.discovery.message).toMatch(/不会自动重派/);
  });

  it('keeps local job and does not duplicate into discovered', () => {
    const local: PreparationLocalJobRef = {
      runId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',
      kind: 'plan',
      projectId,
      branchId,
      scriptId,
      state: 'pending',
    };
    const server = run({
      id: local.runId,
      state: 'running',
      goal: `${PREPARATION_PLAN_MARKER}\n{}`,
    });
    const merged = mergePreparationDiscovery({
      localJobs: [local],
      serverRuns: [server],
      projectId,
      branchId,
      truncated: false,
      loadState: 'ready',
    });
    expect(merged.jobs).toHaveLength(1);
    expect(merged.discovered).toHaveLength(0);
    expect(merged.discovery.localMissNotLost).toBe(false);
  });

  it('marks truncated distinctly from empty even with zero matches on the visible page', () => {
    const merged = mergePreparationDiscovery({
      localJobs: [],
      serverRuns: [run({ id: 'cccccccc-cccc-4ccc-8ccc-cccccccccccc', state: 'succeeded', goal: 'unrelated' })],
      projectId,
      branchId,
      truncated: true,
      loadState: 'ready',
    });
    expect(merged.discovery.kind).toBe('truncated');
    expect(merged.discovery.truncated).toBe(true);
    expect(merged.discovery.message).toMatch(/截断/);
    expect(merged.discovery.message).not.toMatch(/没有未完成的原文字任务/);
  });

  it('preserves auth and load-error over empty', () => {
    expect(
      mergePreparationDiscovery({
        localJobs: [],
        serverRuns: [],
        projectId,
        branchId,
        truncated: false,
        loadState: 'auth',
      }).discovery.kind,
    ).toBe('auth-denied');
    expect(
      mergePreparationDiscovery({
        localJobs: [],
        serverRuns: [],
        projectId,
        branchId,
        truncated: false,
        loadState: 'error',
      }).discovery.kind,
    ).toBe('load-error');
  });
});

describe('preparationGoalKind markers', () => {
  it('recognizes plan and audit markers only', () => {
    expect(preparationGoalKind(`${PREPARATION_PLAN_MARKER} x`)).toBe('plan');
    expect(preparationGoalKind(`${PREPARATION_AUDIT_MARKER} x`)).toBe('audit');
    expect(preparationGoalKind('ordinary text goal')).toBeNull();
  });
});

describe('fetchPreparationRunsPage GET-only + honesty (no redispatch)', () => {
  it('never POSTs and surfaces truncation when nextCursor remains', async () => {
    const request = vi.fn(async (_projectId: string, _branchId: string, options: { cursor?: string; limit?: number } = {}) => {
      if (!options.cursor) {
        return {
          runs: [run({ id: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', state: 'running', goal: PREPARATION_PLAN_MARKER })],
          nextCursor: 'page-2',
        };
      }
      return {
        runs: [run({ id: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb', state: 'running', goal: PREPARATION_AUDIT_MARKER })],
        nextCursor: 'page-3',
      };
    });
    // Force truncation after max pages by always returning a new cursor.
    let page = 0;
    request.mockImplementation(async () => {
      page += 1;
      return {
        runs: [run({ id: `aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa${page}`, state: 'running', goal: PREPARATION_PLAN_MARKER })],
        nextCursor: `cursor-${page}`,
      };
    });
    const result = await fetchPreparationRunsPage(projectId, branchId, request as never);
    expect(result.truncated).toBe(true);
    expect(result.loadState).toBe('truncated');
    expect(result.runs.length).toBeGreaterThan(0);
    expect(request.mock.calls.every((call) => call.length >= 2)).toBe(true);
    // listRunsPage contract is GET; this wrapper must not invent POST.
    expect(JSON.stringify(request.mock.calls)).not.toMatch(/POST/);
  });

  it('maps 401/403 to auth and other failures to error without inventing runs', async () => {
    const auth = vi.fn(async () => {
      throw new OrafoApiError(401, { code: 'unauthorized', message: 'nope' });
    });
    expect(await fetchPreparationRunsPage(projectId, branchId, auth as never)).toEqual({
      runs: [],
      truncated: false,
      loadState: 'auth',
    });
    const fail = vi.fn(async () => {
      throw new OrafoApiError(500, { code: 'boom', message: 'nope' });
    });
    expect(await fetchPreparationRunsPage(projectId, branchId, fail as never)).toEqual({
      runs: [],
      truncated: false,
      loadState: 'error',
    });
  });
});

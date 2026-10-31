/** A20-N05 / A14-05: auth-scoped unfinished preparation discover + honesty.
 *  Local recent-12 miss ≠ lost. Empty ≠ truncated ≠ auth ≠ load-fail.
 *  Refresh/select recover reads original RunID only — never auto-redispatch.
 */

import { OrafoApiError } from './http';
import { listRunsPage, TERMINAL_STATES, type RunRow } from './runtime';

export const PREPARATION_PLAN_MARKER = '[[script-preparation:v1]]';
export const PREPARATION_AUDIT_MARKER = '[[script-preparation-audit:v1]]';

type JobState = 'pending' | 'unknown' | 'succeeded' | 'failed' | 'cancelled';

/** Minimal local recent-12 row shape used for merge (avoids circular imports). */
export type PreparationLocalJobRef = {
  runId: string;
  kind: 'plan' | 'audit';
  projectId: string;
  branchId: string;
  scriptId: string;
  state?: JobState;
};

/** Server pointer when local recent-12 lacks the original job (not "lost"). */
export type PreparationDiscoveredRun = {
  runId: string;
  kind: 'plan' | 'audit';
  projectId: string;
  branchId: string;
  scriptId: string;
  state: string;
  title: string;
  createdAt: string;
  /** True when this RunID was absent from the browser recent-12 index. */
  localIndexMiss: true;
};

export type PreparationDiscoverLoadState = 'ready' | 'error' | 'auth' | 'truncated';

export type PreparationJobsListKind =
  | 'loading'
  | 'load-error'
  | 'auth-denied'
  | 'truncated'
  | 'empty'
  | 'ready';

export type PreparationDiscoveryView = {
  kind: PreparationJobsListKind;
  truncated: boolean;
  localCount: number;
  serverMatchedCount: number;
  discoveredCount: number;
  /** Local miss with server hit must never be presented as task-lost. */
  localMissNotLost: boolean;
  message: string;
};

export function preparationGoalKind(goal: string): 'plan' | 'audit' | null {
  if (typeof goal !== 'string' || !goal) return null;
  if (goal.includes(PREPARATION_PLAN_MARKER)) return 'plan';
  if (goal.includes(PREPARATION_AUDIT_MARKER)) return 'audit';
  return null;
}

export function isUnfinishedPreparationState(state: string): boolean {
  return typeof state === 'string' && state.length > 0 && !TERMINAL_STATES.includes(state);
}

export function preparationJobsListKind(input: {
  loadState: PreparationDiscoverLoadState | 'loading';
  localCount: number;
  jobCount: number;
  discoveredCount: number;
  truncated: boolean;
}): PreparationJobsListKind {
  if (input.loadState === 'loading') return 'loading';
  if (input.loadState === 'auth') return 'auth-denied';
  if (input.loadState === 'error') return 'load-error';
  if (input.truncated) return 'truncated';
  if (input.jobCount + input.discoveredCount > 0) return 'ready';
  return 'empty';
}

export function preparationJobsListCopy(kind: PreparationJobsListKind): { title: string; body?: string } {
  switch (kind) {
    case 'loading':
      return { title: '正在读取原文字任务' };
    case 'load-error':
      return { title: '授权范围内的原任务列表暂时没有读出来', body: '已保留本机索引；不会自动重派。可重新读取。' };
    case 'auth-denied':
      return { title: '当前账户无权读取此范围的原任务', body: '请重新登录或联系工作室管理员。本地索引缺项不代表任务丢失。' };
    case 'truncated':
      return { title: '原任务列表已截断，未读完全部页', body: '下方只是已读到的授权范围结果；本地缺项仍可按原 RunID 查询，不会自动重派。' };
    case 'empty':
      return { title: '这个范围内没有未完成的原文字任务', body: '这是读完后的空结果，不是截断、无权或读取失败。' };
    case 'ready':
      return { title: '已发现原文字任务', body: '刷新与选择只核对原 RunID；不会自动重新提交模型请求。' };
    default:
      return { title: '' };
  }
}

function titleFromGoal(goal: string): string {
  try {
    const start = goal.indexOf('{');
    if (start < 0) return '';
    const parsed = JSON.parse(goal.slice(start)) as { source?: { title?: string } };
    return typeof parsed?.source?.title === 'string' ? parsed.source.title.slice(0, 120) : '';
  } catch {
    return '';
  }
}

function mapServerState(runState: string, localState?: JobState): JobState | undefined {
  if (runState === 'succeeded' || runState === 'failed' || runState === 'cancelled') return runState;
  if (runState === 'interrupted') return 'failed';
  if (localState === 'cancelled') return localState;
  if (isUnfinishedPreparationState(runState)) return 'pending';
  return localState;
}

export function mergePreparationDiscovery<T extends PreparationLocalJobRef>(input: {
  localJobs: T[];
  serverRuns: RunRow[];
  projectId: string;
  branchId: string;
  truncated: boolean;
  loadState: PreparationDiscoverLoadState;
}): {
  jobs: T[];
  discovered: PreparationDiscoveredRun[];
  discovery: PreparationDiscoveryView;
} {
  const localById = new Map(input.localJobs.map((job) => [job.runId, job]));
  const jobs: T[] = input.localJobs.map((job) => ({ ...job }));
  const discovered: PreparationDiscoveredRun[] = [];
  let serverMatched = 0;

  for (const run of input.serverRuns) {
    const kind = preparationGoalKind(run.goal ?? '');
    if (!kind) continue;
    if (run.modality !== 'text') continue;
    if (run.scope?.projectId !== input.projectId || run.scope?.branchId !== input.branchId) continue;
    const scriptId = run.scope.objectIds?.length === 1 ? run.scope.objectIds[0] : '';
    if (!scriptId) continue;
    if (!isUnfinishedPreparationState(run.state) && !localById.has(run.id)) continue;
    serverMatched += 1;
    const local = localById.get(run.id);
    if (local) {
      const mapped = mapServerState(run.state, local.state);
      const index = jobs.findIndex((job) => job.runId === run.id);
      if (index >= 0 && mapped && jobs[index].state !== mapped) {
        jobs[index] = { ...jobs[index], state: mapped };
      }
      continue;
    }
    if (!isUnfinishedPreparationState(run.state)) continue;
    discovered.push({
      runId: run.id,
      kind,
      projectId: input.projectId,
      branchId: input.branchId,
      scriptId,
      state: run.state,
      title: titleFromGoal(run.goal) || (kind === 'plan' ? '制作提案' : '独立复核'),
      createdAt: run.createdAt,
      localIndexMiss: true,
    });
  }

  const listKind = preparationJobsListKind({
    loadState: input.loadState,
    localCount: input.localJobs.length,
    jobCount: jobs.length,
    discoveredCount: discovered.length,
    truncated: input.truncated && input.loadState === 'ready',
  });
  const copy = preparationJobsListCopy(listKind);
  const localMissNotLost = discovered.some((row) => row.localIndexMiss);
  const message =
    localMissNotLost && (listKind === 'ready' || listKind === 'truncated')
      ? `${copy.title}。本地 recent-12 缺项不判定任务丢失；可按原 RunID 回读，不会自动重派。`
      : copy.body
        ? `${copy.title}。${copy.body}`
        : copy.title;

  return {
    jobs,
    discovered,
    discovery: {
      kind: listKind,
      truncated: input.truncated && input.loadState === 'ready',
      localCount: input.localJobs.length,
      serverMatchedCount: serverMatched,
      discoveredCount: discovered.length,
      localMissNotLost,
      message,
    },
  };
}

const DISCOVER_PAGE_LIMIT = 50;
const DISCOVER_MAX_PAGES = 4;

/** Auth-scoped GET pages only. Never POSTs or redispatches. Truncation is visible. */
export async function fetchPreparationRunsPage(
  projectId: string,
  branchId: string,
  request: typeof listRunsPage = listRunsPage,
): Promise<{ runs: RunRow[]; truncated: boolean; loadState: PreparationDiscoverLoadState }> {
  const runs: RunRow[] = [];
  const ids = new Set<string>();
  const cursors = new Set<string>();
  let cursor: string | undefined;
  try {
    for (let page = 0; page < DISCOVER_MAX_PAGES; page++) {
      const current = await request(projectId, branchId, {
        limit: DISCOVER_PAGE_LIMIT,
        ...(cursor ? { cursor } : {}),
      });
      for (const run of current.runs) {
        if (ids.has(run.id)) continue;
        ids.add(run.id);
        runs.push(run);
      }
      if (!current.nextCursor) return { runs, truncated: false, loadState: 'ready' };
      if (cursors.has(current.nextCursor)) return { runs, truncated: true, loadState: 'truncated' };
      cursors.add(current.nextCursor);
      cursor = current.nextCursor;
    }
    return { runs, truncated: true, loadState: 'truncated' };
  } catch (error) {
    if (error instanceof OrafoApiError && (error.status === 401 || error.status === 403)) {
      return { runs, truncated: false, loadState: 'auth' };
    }
    return { runs, truncated: false, loadState: 'error' };
  }
}

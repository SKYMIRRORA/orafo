/** A22-N03: honest unit labeling for ProductionSummary badge totals.
 * running/failed count Runs; waiting counts unseen candidates (产物).
 * Do not heterogeneous-sum Run + candidate into one "任务数".
 * empty !== not_comparable; no new stats API / counting rules.
 */

import type { ProductionSummary } from './production';

export type ProductionProgressFields = Pick<ProductionSummary, 'running' | 'failed' | 'waiting'>;

export type ProductionProgressHonesty =
  | { status: 'empty' }
  | { status: 'runs'; count: number; unit: 'run'; label: string }
  | { status: 'candidates'; count: number; unit: 'candidate'; label: string }
  | {
      status: 'not_comparable';
      reason: 'mixed_run_and_candidate';
      runCount: number;
      candidateCount: number;
      label: string;
    };

/** Split Run tallies from candidate tallies; refuse a single total when mixed. */
export function honestProductionProgressTally(summary: ProductionProgressFields): ProductionProgressHonesty {
  const runCount = summary.running + summary.failed;
  const candidateCount = summary.waiting;
  if (runCount === 0 && candidateCount === 0) return { status: 'empty' };
  if (runCount > 0 && candidateCount > 0) {
    return {
      status: 'not_comparable',
      reason: 'mixed_run_and_candidate',
      runCount,
      candidateCount,
      label: `运行 ${runCount} · 新候选 ${candidateCount}（单位不同，不可合计）`,
    };
  }
  if (runCount > 0) {
    return { status: 'runs', count: runCount, unit: 'run', label: `${runCount} 个运行` };
  }
  return { status: 'candidates', count: candidateCount, unit: 'candidate', label: `${candidateCount} 张新候选` };
}

export function productionProgressHasActivity(tally: ProductionProgressHonesty): boolean {
  return tally.status !== 'empty';
}

/** Badge number only when units are homogeneous; null when empty or not comparable. */
export function productionProgressBadgeCount(tally: ProductionProgressHonesty): number | null {
  if (tally.status === 'runs' || tally.status === 'candidates') return tally.count;
  return null;
}

export function productionProgressTitle(tally: ProductionProgressHonesty): string {
  if (tally.status === 'empty') return '制作进度';
  return `制作进度 · ${tally.label}`;
}

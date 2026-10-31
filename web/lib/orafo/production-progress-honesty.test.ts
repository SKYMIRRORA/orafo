import { describe, expect, it } from 'vitest';
import {
  honestProductionProgressTally,
  productionProgressBadgeCount,
  productionProgressHasActivity,
  productionProgressTitle,
} from './production-progress-honesty';

describe('A22-N03 production progress unit honesty', () => {
  it('keeps empty distinct from mixed or single-unit tallies', () => {
    const empty = honestProductionProgressTally({ running: 0, failed: 0, waiting: 0 });
    expect(empty).toEqual({ status: 'empty' });
    expect(productionProgressHasActivity(empty)).toBe(false);
    expect(productionProgressBadgeCount(empty)).toBeNull();
    expect(productionProgressTitle(empty)).toBe('制作进度');
  });

  it('labels homogeneous Run tallies as runs, not 任务数', () => {
    const tally = honestProductionProgressTally({ running: 2, failed: 1, waiting: 0 });
    expect(tally).toEqual({ status: 'runs', count: 3, unit: 'run', label: '3 个运行' });
    expect(productionProgressBadgeCount(tally)).toBe(3);
    expect(productionProgressHasActivity(tally)).toBe(true);
    expect(productionProgressTitle(tally)).toBe('制作进度 · 3 个运行');
    expect(tally.label).not.toMatch(/任务/);
  });

  it('labels candidate-only waiting as 新候选, not 任务数', () => {
    const tally = honestProductionProgressTally({ running: 0, failed: 0, waiting: 4 });
    expect(tally).toEqual({ status: 'candidates', count: 4, unit: 'candidate', label: '4 张新候选' });
    expect(productionProgressBadgeCount(tally)).toBe(4);
    expect(tally.label).not.toMatch(/任务/);
  });

  it('refuses a single badge number when Run and candidate units are mixed', () => {
    const tally = honestProductionProgressTally({ running: 1, failed: 2, waiting: 5 });
    expect(tally).toMatchObject({
      status: 'not_comparable',
      reason: 'mixed_run_and_candidate',
      runCount: 3,
      candidateCount: 5,
    });
    expect(productionProgressBadgeCount(tally)).toBeNull();
    expect(productionProgressHasActivity(tally)).toBe(true);
    expect(tally.status === 'not_comparable' && tally.label).toContain('不可合计');
    expect(tally.status === 'not_comparable' && tally.label).not.toMatch(/^\d+$/);
    // Must not report a summed 任务数 of 8
    expect(JSON.stringify(tally)).not.toMatch(/"count":\s*8/);
  });
});

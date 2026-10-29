import { describe, expect, it } from 'vitest';
import { feeObservationText, queueObservationText, workerObservationText, type ConsoleObservationData, type AttemptObservation, type RunObservation, type WorkerObservation } from './console-observations';

const run: RunObservation = { runId: 'original', state: 'waiting_external', createdAt: '2026-10-25T00:00:00Z', firstRunningAt: null, queueWaitMillis: null, queueKind: 'unknown', attempts: [] };
const worker: WorkerObservation = { instanceId: 'original-boot', kind: 'general', queues: ['orafo-creative'], state: 'ready', startedAt: '2026-10-25T00:00:00Z', lastObservedAt: '2026-10-25T00:00:00Z', freshness: 'fresh' };
const data: ConsoleObservationData = { coverage: 'bounded_sample', serverObservedAt: '2026-10-25T00:00:05Z', heartbeatStaleSeconds: 60, runLimit: 100, attemptLimit: 1000, runs: [], workers: [worker], backupStatus: 'uncollected' };
const attempt: AttemptObservation = { operationId: 'original-op', step: 1, status: 'unknown_outcome', recordedAt: '', updatedAt: '', feeStatus: 'held', reservedCredits: '9007199254740993', settledCredits: null, priceVersion: 'frozen', sku: 'original' };

describe('console original observations', () => {
  it('does not invent a missing first-running event or provider duration', () => {
    expect(queueObservationText(run)).toContain('未知');
    expect(queueObservationText({ ...run, queueKind: 'first_running_event', queueWaitMillis: 1250 })).toBe('首次运行事件前等待 1.3 秒');
    expect(queueObservationText({ ...run, queueKind: 'still_queued', queueWaitMillis: 1000 })).toContain('采样时仍排队');
  });
  it('keeps the original held fee and exact integer string without final invoice claims', () => {
    expect(feeObservationText(attempt)).toContain('9007199254740993');
    expect(feeObservationText(attempt)).toContain('原结算 未记录');
    expect(feeObservationText({ ...attempt, feeStatus: 'unrecorded', reservedCredits: null })).toContain('金额未知');
    expect(feeObservationText({ ...attempt, feeStatus: 'released', settledCredits: '0' })).toContain('原结算 0 积分');
  });
  it('ages the server sample while the page remains open and never infers process death', () => {
    expect(workerObservationText(data, worker, 0)).toContain('有效窗内');
    const stale = workerObservationText(data, worker, 56_000);
    expect(stale).toContain('当前状态未知');
    expect(stale).not.toMatch(/已死|已停止/);
    expect(workerObservationText(data, { ...worker, lastObservedAt: '2026-10-26T00:00:00Z' }, 0)).toContain('采样时间未知');
    expect(workerObservationText(data, { ...worker, lastObservedAt: '2026-10-25T00:01:00Z' }, 60_000)).toContain('采样时间未知');
    expect(workerObservationText(data, { ...worker, state: 'stopped' }, 0)).toContain('已记录停止');
  });
});

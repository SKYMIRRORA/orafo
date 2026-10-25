import { api } from './http';
import { getSessionScope } from './session-scope';

export type AttemptObservation = { operationId: string; step: number; status: string; recordedAt: string; updatedAt: string; feeStatus: string; reservedCredits: string | null; settledCredits: string | null; priceVersion: string | null; sku: string | null };
export type RunObservation = { runId: string; state: string; createdAt: string; firstRunningAt: string | null; queueWaitMillis: number | null; queueKind: string; attempts: AttemptObservation[] };
export type WorkerObservation = { instanceId: string; kind: string; queues: string[]; state: string; startedAt: string; lastObservedAt: string; freshness: string };
export type ConsoleObservationData = { coverage: 'bounded_sample'; serverObservedAt: string; heartbeatStaleSeconds: number; runLimit: number; attemptLimit: number; runs: RunObservation[]; workers: WorkerObservation[]; backupStatus: string };
export type ConsoleObservationPacket = { data: ConsoleObservationData; requestedMonotonic: number };

// Preserve one clock mapping per current verified session epoch. A repeated or
// older successful server frame must not obtain a new heartbeat lifetime just
// because Refresh fetched it again. Account changes always establish a new map.
let observationClock: { scope: string; serverMillis: number; requestedMonotonic: number } | null = null;

export async function readConsoleObservations(): Promise<ConsoleObservationPacket | null> {
  const requestedMonotonic = performance.now();
  const scope = getSessionScope();
  const scopeKey = `${scope.generation}:${scope.identity ?? ''}`;
  try {
    const data = await api.request<ConsoleObservationData>('GET', '/developer/console/observations');
    if (data.coverage !== 'bounded_sample' || !Number.isFinite(Date.parse(data.serverObservedAt)) || data.heartbeatStaleSeconds !== 60 || !Array.isArray(data.runs) || !Array.isArray(data.workers)) return null;
    const serverMillis = Date.parse(data.serverObservedAt);
    if (observationClock?.scope !== scopeKey) observationClock = { scope: scopeKey, serverMillis, requestedMonotonic };
    const sampleAnchor = observationClock.requestedMonotonic + serverMillis - observationClock.serverMillis;
    // Count transport/query time conservatively rather than extending freshness.
    return { data, requestedMonotonic: Math.min(requestedMonotonic, sampleAnchor) };
  } catch { return null; }
}

export function queueObservationText(run: RunObservation): string {
  const ms = run.queueWaitMillis;
  if (ms === null || !Number.isSafeInteger(ms) || ms < 0) return '首次排队等待未知：没有可核对的首次运行事件';
  const seconds = (ms / 1000).toFixed(1);
  if (run.queueKind === 'first_running_event') return `首次运行事件前等待 ${seconds} 秒`;
  if (run.queueKind === 'still_queued') return `采样时仍排队，已等待 ${seconds} 秒`;
  return '首次排队等待未知';
}

export function feeObservationText(attempt: AttemptObservation): string {
  const integer = (value: string | null) => typeof value === 'string' && /^\d+$/.test(value) ? value : null;
  const reserved = integer(attempt.reservedCredits);
  const settled = integer(attempt.settledCredits);
  if (attempt.feeStatus === 'unrecorded' || reserved === null) return '原费用分录未记录，金额未知';
  const status = ({ held: '保留冻结', settled: '账本已记结算', released: '账本已记释放' } as Record<string, string>)[attempt.feeStatus] ?? '状态未知';
  return `${status} · 原预留 ${reserved} 积分 · 原结算 ${settled ?? '未记录'}${settled !== null ? ' 积分' : ''}`;
}

// Age the original server sample with elapsed monotonic time. Merely leaving
// this page open must never keep an old successful heartbeat looking fresh.
export function workerObservationText(data: ConsoleObservationData, worker: WorkerObservation, elapsedMillis: number): string {
  const state = ({ starting: '已记录启动中', ready: '曾记录就绪', startup_failed: '已记录启动未完成', stopped: '已记录停止' } as Record<string, string>)[worker.state] ?? '状态未知';
  const sampleAge = Date.parse(data.serverObservedAt) - Date.parse(worker.lastObservedAt);
  if (!Number.isFinite(sampleAge) || sampleAge < 0) return `${state} · 采样时间未知`;
  const age = sampleAge + Math.max(0, elapsedMillis);
  return age > data.heartbeatStaleSeconds * 1000 ? `${state} · 采样已过期，当前状态未知` : `${state} · 采样在 ${data.heartbeatStaleSeconds} 秒有效窗内`;
}

import { api } from './http';
import { formatQueueWaitMillisDisplay } from './platform-console-number-format';
import { getSessionScope } from './session-scope';
import { cacheScopeKey, readCacheScope, type CacheScope } from './cache/scope';

export type AttemptObservation = { operationId: string; step: number; status: string; recordedAt: string; updatedAt: string; feeStatus: string; reservedCredits: string | null; settledCredits: string | null; priceVersion: string | null; sku: string | null };
export type RunObservation = { runId: string; state: string; createdAt: string; firstRunningAt: string | null; queueWaitMillis: number | null; queueKind: string; attempts: AttemptObservation[] };
export type WorkerObservation = { instanceId: string; kind: string; queues: string[]; state: string; startedAt: string; lastObservedAt: string; freshness: string };
export type AssetVerificationObservation = { receiptId: string; authorityId: string; dataEpoch: string; workspaceId: string; kind: 'provided_index_local_bytes'; coverage: 'provided_index'; state: 'pending' | 'verified' | 'failed'; recordCount: number; objectCount: number; totalBytes: string; startedAt: string; finishedAt: string | null; errorCode: string | null };
export type ConsoleObservationData = { coverage: 'bounded_sample'; serverObservedAt: string; heartbeatStaleSeconds: number; runLimit: number; attemptLimit: number; runs: RunObservation[]; workers: WorkerObservation[]; backupStatus: string; assetVerifications?: AssetVerificationObservation[] };
export type ConsoleObservationPacket = { data: ConsoleObservationData; requestedMonotonic: number };

// Preserve one clock mapping per current verified session epoch. A repeated or
// older successful server frame must not obtain a new heartbeat lifetime just
// because Refresh fetched it again. Account changes always establish a new map.
let observationClock: { scope: string; serverMillis: number; requestedMonotonic: number } | null = null;

export async function readConsoleObservations(): Promise<ConsoleObservationPacket | null> {
  const requestedMonotonic = performance.now();
  const scope = getSessionScope();
  if (scope.phase !== 'active' || !scope.identity) return null;
  const [workspaceId, userId] = scope.identity.split(':');
  const current = () => { const live = getSessionScope(); return live.phase === 'active' && live.generation === scope.generation && live.identity === scope.identity; };
  try {
    const proof = await readCacheScope({ workspaceId, userId });
    if (!current()) return null;
    const data = await api.request<ConsoleObservationData>('GET', '/developer/console/observations');
    if (!current()) return null;
    const after = await readCacheScope({ workspaceId, userId });
    if (!current() || cacheScopeKey(after) !== cacheScopeKey(proof)) return null;
    if (data.coverage !== 'bounded_sample' || !Number.isFinite(Date.parse(data.serverObservedAt)) || data.heartbeatStaleSeconds !== 60 || !Array.isArray(data.runs) || !Array.isArray(data.workers)) return null;
    if (data.backupStatus !== 'uncollected' || data.assetVerifications !== undefined && (!Array.isArray(data.assetVerifications) || data.assetVerifications.length > 10 || !data.assetVerifications.every(value => validAssetVerification(value, proof)) || new Set(data.assetVerifications.map(value => value.receiptId)).size !== data.assetVerifications.length)) return null;
    const scopeKey = `${scope.generation}:${cacheScopeKey(proof)}`;
    const serverMillis = Date.parse(data.serverObservedAt);
    if (observationClock?.scope !== scopeKey) observationClock = { scope: scopeKey, serverMillis, requestedMonotonic };
    const sampleAnchor = observationClock.requestedMonotonic + serverMillis - observationClock.serverMillis;
    // Count transport/query time conservatively rather than extending freshness.
    return { data, requestedMonotonic: Math.min(requestedMonotonic, sampleAnchor) };
  } catch { return null; }
}

const assetErrors = new Set(['ROOT_UNAVAILABLE', 'OBJECT_UNAVAILABLE', 'SIZE_MISMATCH', 'HASH_MISMATCH', 'SOURCE_CHANGED']);
export function validAssetVerification(value: AssetVerificationObservation, proof: CacheScope): boolean {
  if (!value || typeof value !== 'object' || !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(value.receiptId) || value.authorityId !== proof.authorityId || value.dataEpoch !== proof.dataEpoch || value.workspaceId !== proof.workspaceId || value.kind !== 'provided_index_local_bytes' || value.coverage !== 'provided_index') return false;
  if (!Number.isInteger(value.recordCount) || value.recordCount < 1 || value.recordCount > 10000 || !Number.isInteger(value.objectCount) || value.objectCount < 1 || value.objectCount > value.recordCount || typeof value.totalBytes !== 'string' || !/^[1-9][0-9]*$/.test(value.totalBytes) || value.totalBytes.length > 13 || value.totalBytes.length === 13 && value.totalBytes > '1099511627776' || !Number.isFinite(Date.parse(value.startedAt))) return false;
  if (value.state === 'pending') return value.finishedAt === null && value.errorCode === null;
  if (value.state !== 'verified' && value.state !== 'failed' || typeof value.finishedAt !== 'string' || !Number.isFinite(Date.parse(value.finishedAt)) || Date.parse(value.finishedAt) < Date.parse(value.startedAt)) return false;
  return value.state === 'verified' ? value.errorCode === null : typeof value.errorCode === 'string' && assetErrors.has(value.errorCode);
}

export function assetVerificationText(value: AssetVerificationObservation): string {
  if (value.state === 'verified') return '已核验所提供清单的本地素材字节';
  if (value.state === 'pending') return '原核验未结束，结果未知；仅由运维按原编号明确恢复核验';
  const reason: Record<string, string> = { ROOT_UNAVAILABLE: '核验目录不可读', OBJECT_UNAVAILABLE: '原对象不可读', SIZE_MISMATCH: '字节大小不符', HASH_MISMATCH: '字节摘要不符', SOURCE_CHANGED: '原登记来源已变化' };
  return `原核验已记录失败：${reason[value.errorCode ?? ''] ?? '原因未核对'}，原回执保留`;
}

export function queueObservationText(run: RunObservation): string {
  const ms = run.queueWaitMillis;
  if (ms === null || !Number.isSafeInteger(ms) || ms < 0) return '首次排队等待未知：没有可核对的首次运行事件';
  const amount = formatQueueWaitMillisDisplay(ms);
  if (run.queueKind === 'first_running_event') return `首次运行事件前等待 ${amount}`;
  if (run.queueKind === 'still_queued') return `采样时仍排队，已等待 ${amount}`;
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

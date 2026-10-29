import { z } from 'zod';
import { api, OrafoApiError, type Http } from './http';
import { getSessionScope } from './session-scope';
import { runTraceScopeKey, type RunTraceScope } from './run-trace';

const uuid = z.string().uuid();
const count = z.number().int().nonnegative().max(Number.MAX_SAFE_INTEGER);
const stamp = z.string().datetime({ offset: true });
const label = z.string().max(128);
// Match the existing console observation contract: never round int64 credits
// through JavaScript Number, and keep unknown different from recorded zero.
const credits = z.string().regex(/^(0|[1-9][0-9]{0,18})$/).refine(value => BigInt(value) <= BigInt('9223372036854775807'));
const parameter = z.object({ key: z.string().min(1).max(80), value: z.string().max(200), source: z.enum(['run_snapshot', 'attempt_request']) }).strict();
const fee = z.object({ priceVersion: label, sku: label, reservedCredits: credits.refine(value => BigInt(value) > BigInt(0)), settledCredits: credits.optional(), releasedCredits: credits.optional(), status: z.enum(['held', 'settled', 'released']), createdAt: stamp, updatedAt: stamp }).strict();
const schema = z.object({
  schemaVersion: z.literal(1),
  identity: z.object({ workspaceId: uuid, actorId: uuid, projectId: uuid, branchId: uuid, runId: uuid }).strict(),
  run: z.object({ revision: count.positive(), state: z.string().max(64), modality: z.string().max(32), createdAt: stamp }).strict(),
  updatedAt: stamp, sourceAvailable: z.boolean(),
  parameters: z.array(parameter).max(32),
  attempts: z.array(z.object({ operationId: z.string().min(1).max(192), step: count.positive(), status: z.string().max(64), createdAt: stamp, updatedAt: stamp, providerModel: label.optional(), providerAdapter: label.optional(), dispatchState: label.optional(), failureCode: label.optional(), certainty: label.optional(), parameters: z.array(parameter).max(16), fee: fee.optional() }).strict()).max(32),
  events: z.array(z.object({ seq: count.positive(), type: z.string().max(64), occurredAt: stamp, operationId: z.string().max(192).optional() }).strict()).max(200),
  omissions: z.array(z.string().min(1).max(600)).max(16),
}).strict();
export type RunDiagnostics = z.infer<typeof schema>;
export type RunDiagnosticsSnapshot = { loading: boolean; value: RunDiagnostics | null; error: string | null };
export const EMPTY_RUN_DIAGNOSTICS: RunDiagnosticsSnapshot = { loading: false, value: null, error: null };

export function parseRunDiagnostics(value: unknown, scope: RunTraceScope): RunDiagnostics {
  const parsed = schema.safeParse(value);
  if (!parsed.success || runTraceScopeKey(parsed.data.identity) !== runTraceScopeKey(scope)) throw new Error('原运行诊断的范围或数据无法核对。');
  const result = parsed.data, operations = new Set<string>(), steps = new Set<number>();
  for (const attempt of result.attempts) {
    if (operations.has(attempt.operationId) || steps.has(attempt.step)) throw new Error('原尝试重复，未累计费用。');
    operations.add(attempt.operationId);
    steps.add(attempt.step);
    const f = attempt.fee;
    if (!f) continue;
    if (f.status === 'held' && (f.settledCredits !== undefined || f.releasedCredits !== undefined)
      || f.settledCredits !== undefined && BigInt(f.settledCredits) > BigInt(f.reservedCredits)
      || f.releasedCredits !== undefined && BigInt(f.releasedCredits) > BigInt(f.reservedCredits)
      || f.status === 'released' && (f.settledCredits !== undefined || f.releasedCredits !== f.reservedCredits)
      || f.status === 'settled' && f.settledCredits === undefined && f.releasedCredits !== undefined
      || f.status === 'settled' && f.settledCredits !== undefined && f.releasedCredits !== (BigInt(f.reservedCredits) - BigInt(f.settledCredits)).toString()) throw new Error('原账本状态与金额无法核对，未推算本次费用。');
  }
  const sequences = new Set<number>();
  let previousSequence = 0;
  for (const event of result.events) {
    if (sequences.has(event.seq) || event.seq <= previousSequence || event.operationId !== undefined && !operations.has(event.operationId)) throw new Error('原事件与尝试无法核对。');
    sequences.add(event.seq);
    previousSequence = event.seq;
  }
  return result;
}

/** One explicit GET of original records; no write, execution or recovery queue. */
export class RunDiagnosticsReader {
  private state: RunDiagnosticsSnapshot = EMPTY_RUN_DIAGNOSTICS;
  private serial = 0;
  private abort: AbortController | null = null;
  private listeners = new Set<() => void>();
  readonly session = getSessionScope();
  constructor(readonly scope: RunTraceScope, private readonly http: Pick<Http, 'request'> = api) {}
  getSnapshot = () => this.state;
  subscribe = (listener: () => void) => { this.listeners.add(listener); return () => { this.listeners.delete(listener); }; };
  private publish(next: RunDiagnosticsSnapshot) { this.state = next; this.listeners.forEach(listener => listener()); }
  isCurrent = () => { const now = getSessionScope(); return schema.shape.identity.safeParse(this.scope).success && now.phase === 'active' && now.generation === this.session.generation && now.identity === `${this.scope.workspaceId}:${this.scope.actorId}`; };
  cancel = () => { this.serial++; this.abort?.abort(); this.abort = null; this.publish(EMPTY_RUN_DIAGNOSTICS); };
  load = async () => {
    this.abort?.abort(); const serial = ++this.serial, abort = new AbortController(); this.abort = abort;
    const current = () => serial === this.serial && !abort.signal.aborted && this.isCurrent();
    const assertCurrent = () => { if (!current()) throw new Error('原任务或会话已变化。'); };
    if (!current()) { this.publish({ loading: false, value: null, error: '请在原账号和工作室重新核对原运行。' }); return; }
    this.publish({ loading: true, value: null, error: null });
    try {
      const q = new URLSearchParams({ projectId: this.scope.projectId, branchId: this.scope.branchId });
      const raw = await this.http.request<unknown>('GET', `/runtime/runs/${this.scope.runId}/diagnostics?${q}`, undefined, { 'Cache-Control': 'no-store' }, { signal: abort.signal, assertCurrent });
      assertCurrent(); const value = parseRunDiagnostics(raw, this.scope); assertCurrent(); this.publish({ loading: false, value, error: null });
    } catch (error) {
      if (current()) this.publish({ loading: false, value: null, error: error instanceof OrafoApiError && [401, 403, 404].includes(error.status) ? '原运行或开发者权限当前不可访问，已收起明细。' : '原记录暂未核对，可重新读取同一运行；没有重发或变更费用。' });
      else if (serial === this.serial) this.publish(EMPTY_RUN_DIAGNOSTICS);
    }
  };
}

import { z } from 'zod';
import { api, OrafoApiError, type Http } from './http';
import { shownError } from './shown-error';

const uuid = z.string().uuid();
const revision = z.number().int().positive().max(Number.MAX_SAFE_INTEGER);
const tick = z.number().int().nonnegative().max(Number.MAX_SAFE_INTEGER);
const receipt = z.object({ commandId: uuid, eventId: revision }).strict();
const scopeSchema = z.object({ workspaceId: uuid, actorId: uuid, projectId: uuid, branchId: uuid, runId: uuid }).strict();
const usageSchema = z.object({
  usageId: uuid, revision, targetEntityId: uuid, takeId: uuid, trackId: uuid, kind: z.literal('media'),
  startTick: tick, sourceInTick: tick, durationTick: revision, timebase: revision, sourceTimebase: revision,
  playbackRate: z.object({ numerator: revision, denominator: revision }).strict(),
}).strict();
const traceSchema = z.object({
  schemaVersion: z.literal(1), identity: scopeSchema,
  run: z.object({ revision, state: z.string().regex(/^[a-z][a-z0-9_]{0,63}$/), modality: z.string().regex(/^[a-z][a-z0-9_]{0,31}$/), createdAt: z.string().datetime({ offset: true }) }).strict(),
  source: z.object({ available: z.boolean(), readOnly: z.boolean(), targets: z.array(z.object({ entityId: uuid, revision }).strict()) }).strict(),
  nodeConversation: z.object({ threadId: uuid, turnId: uuid }).strict().optional(),
  production: z.object({ planId: uuid, runId: uuid, taskId: uuid.optional(), generation: revision.optional() }).strict().optional(),
  outputs: z.array(z.object({
    entityId: uuid, takeId: uuid, takeRevision: revision, assetId: uuid, sha256: z.string().regex(/^[a-f0-9]{64}$/),
    selected: z.boolean(), status: z.string().regex(/^[a-z][a-z0-9_]{0,63}$/), registration: receipt, adoption: receipt.optional(), usages: z.array(usageSchema),
  }).strict()),
  omissions: z.array(z.string().min(1)),
}).strict();

export type RunTraceScope = z.infer<typeof scopeSchema>;
export type RunTrace = z.infer<typeof traceSchema>;
export type RunTraceUsageTarget = Pick<z.infer<typeof usageSchema>, 'usageId' | 'takeId' | 'revision'>;
export type RunTraceConversationTarget = { threadId: string; turnId: string; targetObjectId: string };
export type RunTraceDestination = { kind: 'usage'; target: RunTraceUsageTarget } | { kind: 'entity'; entityId: string } | { kind: 'conversation'; target: RunTraceConversationTarget };
export const runTraceScopeKey = (scope: RunTraceScope) => [scope.workspaceId, scope.actorId, scope.projectId, scope.branchId, scope.runId].join(':');
const invalid = () => new Error('原任务去向的身份或证明无法核对，未建立结果关联。');
const candidateMismatch = () => new Error('这条候选尚不能与原任务产物核对，未建立结果关联。');

export function requireRunTraceCandidate(trace: RunTrace, expectedTakeId?: string) {
  if (expectedTakeId !== undefined && (!uuid.safeParse(expectedTakeId).success || !trace.source.available || !trace.outputs.some(output => output.takeId === expectedTakeId))) throw candidateMismatch();
}

/** This is a read projection of server proofs, never a provenance-based join. */
export function parseRunTrace(value: unknown, scope: RunTraceScope): RunTrace {
  if (!scopeSchema.safeParse(scope).success) throw invalid();
  const parsed = traceSchema.safeParse(value);
  if (!parsed.success) throw invalid();
  const trace = parsed.data;
  if (runTraceScopeKey(trace.identity) !== runTraceScopeKey(scope)) throw invalid();
  if (!trace.source.available && (trace.source.targets.length || trace.outputs.length || trace.nodeConversation || trace.production)) throw invalid();
  const takes = new Set<string>(), usages = new Set<string>(), targets = new Set<string>();
  for (const target of trace.source.targets) {
    if (targets.has(target.entityId)) throw invalid();
    targets.add(target.entityId);
  }
  for (const output of trace.outputs) {
    if (takes.has(output.takeId)) throw invalid();
    takes.add(output.takeId);
    for (const usage of output.usages) {
      if (usage.takeId !== output.takeId || usages.has(usage.usageId)) throw invalid();
      usages.add(usage.usageId);
    }
  }
  return trace;
}

export async function readRunTrace(scope: RunTraceScope, options: { http?: Pick<Http, 'request'>; signal?: AbortSignal; expectedTakeId?: string } = {}): Promise<RunTrace> {
  if (!scopeSchema.safeParse(scope).success) throw invalid();
  if (options.expectedTakeId !== undefined && !uuid.safeParse(options.expectedTakeId).success) throw candidateMismatch();
  const query = new URLSearchParams({ projectId: scope.projectId, branchId: scope.branchId });
  const value = await (options.http ?? api).request<unknown>('GET', `/runtime/runs/${scope.runId}/trace?${query}`, undefined, { 'Cache-Control': 'no-store' }, { signal: options.signal });
  const trace = parseRunTrace(value, scope);
  requireRunTraceCandidate(trace, options.expectedTakeId);
  return trace;
}

export type RunTraceSnapshot = { loading: boolean; trace: RunTrace | null; error: string | null };
function readError(error: unknown) {
  return error instanceof OrafoApiError && [401, 403, 404].includes(error.status)
    ? '原任务或来源当前不可访问，已收起结果关联。原稿与原请求编号保持。'
    : error instanceof OrafoApiError ? '原任务去向暂未读出，可重新查询；没有创建或重发任务。'
    : shownError(error, '原任务去向暂未核实，没有建立关联。');
}

/** No persisted private projection, polling, execution, or automatic retry queue. */
export class RunTraceReader {
  private state: RunTraceSnapshot = { loading: false, trace: null, error: null };
  private generation = 0;
  private abort: AbortController | null = null;
  private listeners = new Set<() => void>();
  constructor(readonly scope: RunTraceScope, private readonly http: Pick<Http, 'request'> = api, readonly expectedTakeId?: string) {}
  getSnapshot = () => this.state;
  subscribe = (listener: () => void) => { this.listeners.add(listener); return () => { this.listeners.delete(listener); }; };
  private publish(state: RunTraceSnapshot) { this.state = state; this.listeners.forEach(listener => listener()); }
  cancel = () => { this.generation++; this.abort?.abort(); this.abort = null; this.publish({ loading: false, trace: null, error: null }); };
  load = async (isCurrent: () => boolean = () => true) => {
    this.abort?.abort(); const generation = ++this.generation, controller = new AbortController(); this.abort = controller;
    this.publish({ loading: true, trace: null, error: null });
    const current = () => generation === this.generation && !controller.signal.aborted && isCurrent();
    if (!current()) { if (generation === this.generation) this.publish({ loading: false, trace: null, error: null }); return; }
    try {
      const trace = await readRunTrace(this.scope, { http: this.http, signal: controller.signal, expectedTakeId: this.expectedTakeId });
      if (current()) this.publish({ loading: false, trace, error: null });
      else if (generation === this.generation) this.publish({ loading: false, trace: null, error: null });
    } catch (error) {
      if (current()) this.publish({ loading: false, trace: null, error: readError(error) });
      else if (generation === this.generation) this.publish({ loading: false, trace: null, error: null });
    }
  };
}

/** An open dialog is not a durable permission or an authority to follow old links. */
export async function followRunTraceLink(reader: RunTraceReader, destination: RunTraceDestination, isCurrent: () => boolean, action: () => void | Promise<void>) {
  const target = structuredClone(destination);
  if (!isCurrent()) throw new Error('已离开原任务，未继续定位。');
  await reader.load(isCurrent);
  if (!isCurrent()) throw new Error('原任务范围已改变，未继续定位。');
  const fresh = reader.getSnapshot().trace;
  const proven = fresh?.source.available && (target.kind === 'usage'
    ? fresh.outputs.some(output => output.takeId === target.target.takeId && output.usages.some(usage => usage.usageId === target.target.usageId && usage.takeId === target.target.takeId && usage.revision === target.target.revision))
    : target.kind === 'conversation'
    ? fresh.nodeConversation?.threadId === target.target.threadId && fresh.nodeConversation.turnId === target.target.turnId && fresh.source.targets.length === 1 && fresh.source.targets[0].entityId === target.target.targetObjectId
    : fresh.source.targets.some(entity => entity.entityId === target.entityId) || fresh.outputs.some(output => output.entityId === target.entityId));
  if (!proven) throw new Error('原来源或使用位置已无法核实，未继续定位。');
  await action();
}

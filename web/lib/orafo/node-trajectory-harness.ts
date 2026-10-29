/**
 * DeepSeek Harness-lite Event Definition / assembler for 节点记录 trajectory.
 * Match by stable (kind,id); start or update; buildViewNode → TrajectoryChild.
 * Prefer backend-exposed canvasToolProgress / attempts / events; fall back to turn.run fields.
 */
import { api, OrafoApiError } from './http';
import { getSessionScope } from './session-scope';
import { canvasToolProgressFromRun, type CanvasToolProgress } from './canvas-assistant';

export type TrajectoryChildKind = 'step' | 'tool' | 'io' | 'execution' | 'attempt' | 'event';

export type TrajectoryChild = {
  key: string;
  kind: TrajectoryChildKind;
  title: string;
  summary: string;
  status?: string;
  statusLabel?: string;
  latencyMs?: number;
  latencyLabel?: string;
  error?: string;
};

export type TrajectoryEventKind = TrajectoryChildKind;

export type TrajectoryEventRecord = {
  kind: TrajectoryEventKind;
  id: string;
  title: string;
  summary: string;
  status?: string;
  statusLabel?: string;
  latencyMs?: number;
  latencyLabel?: string;
  error?: string;
  source: 'turn' | 'canvasToolProgress' | 'attempt' | 'event';
  order: number;
};

export type EventDefinition<T> = {
  kind: TrajectoryEventKind;
  idOf: (item: T) => string;
  start: (item: T) => Omit<TrajectoryEventRecord, 'kind' | 'id' | 'order'>;
  update?: (prev: TrajectoryEventRecord, item: T) => Omit<TrajectoryEventRecord, 'kind' | 'id' | 'order'> | TrajectoryEventRecord;
};

export type TrajectoryAttempt = {
  operationId: string;
  runId?: string;
  step: number;
  status: string;
  error?: { code?: string; message?: string; certainty?: string };
  result?: {
    toolCalls?: Array<{ id?: string; type?: string; function?: { name?: string; arguments?: string } }>;
    toolMessages?: Array<{ role?: string; tool_call_id?: string; toolCallId?: string; content?: string }>;
    outcome?: string;
    finishReason?: string;
    providerRequestId?: string;
    text?: string;
    execution?: { operationId?: string; providerModel?: string; providerAdapter?: string; modality?: string; dispatchState?: string };
  } | null;
};

export type TrajectoryRunEvent = {
  eventId: string;
  eventType: string;
  runId?: string;
  seq: number;
  occurredAt?: string;
  payload?: unknown;
};

export type TrajectoryEnrichment = {
  attemptsByRunId?: Record<string, TrajectoryAttempt[]>;
  eventsByRunId?: Record<string, TrajectoryRunEvent[]>;
};

const TOOL_OUTCOME: Record<string, string> = {
  succeeded: '已完成',
  denied: '未通过',
  pending: '进行中',
  failed: '本步未完成',
  unknown: '待核对',
};

const ATTEMPT_STATUS: Record<string, string> = {
  succeeded: '已完成',
  failed: '本步未完成',
  unknown: '待核对',
  running: '进行中',
  pending: '排队中',
};

const EVENT_LABELS: Record<string, string> = {
  'run.created': '请求已接收',
  'run.accepted': '请求已接收',
  'run.started': '开始处理',
  'run.queued': '进入处理队列',
  'run.state_changed': '原运行进度已更新',
  'run.succeeded': '本轮处理完成',
  'run.failed': '本轮未完成',
  'run.cancelled': '已停止后续处理',
  'run.paused': '执行已暂停',
  'run.resumed': '继续处理',
  'tool.started': '开始工具步骤',
  'tool.completed': '工具步骤已完成',
  'tool.succeeded': '工具步骤已完成',
  'tool.failed': '工具步骤需要处理',
  'step.started': '开始下一步',
  'step.completed': '这一步已完成',
  'personal.context.bound': '核对本步使用依据',
  'attempt.intent_saved': '本步请求与原编号已保存',
  'attempt.succeeded': '模型或制作通道已返回结果',
  'attempt.failed': '本步未完成，回执已保留',
  'attempt.unknown': '本步结果尚待核对',
  'input.received': '已收到执行指令',
  'input.applied': '执行指令已生效',
  'input.rejected': '执行指令未生效',
  'personal.image.proposed': '单张图片提案已保存',
};

function clip(text: string, max = 72) {
  const value = text.replace(/\s+/g, ' ').trim();
  if (!value) return '';
  return Array.from(value).length <= max ? value : Array.from(value).slice(0, max).join('') + '…';
}

export function formatTrajectoryLatency(ms: number | undefined) {
  if (ms === undefined) return undefined;
  if (ms < 1000) return `${ms} ms`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(ms < 10_000 ? 1 : 0)} s`;
  const minutes = Math.floor(ms / 60_000);
  const seconds = Math.round((ms % 60_000) / 1000);
  return seconds ? `${minutes} m ${seconds} s` : `${minutes} m`;
}

export function eventTypeLabel(type: string) {
  if (EVENT_LABELS[type]) return EVENT_LABELS[type];
  if (/tool/i.test(type)) return '工具执行记录';
  if (/approval/i.test(type)) return '审阅记录';
  if (/context|memory/i.test(type)) return '读取依据记录';
  if (/attempt/i.test(type)) return '尝试回执';
  if (/step/i.test(type)) return '步骤记录';
  return '任务状态已更新';
}

function keyOf(kind: string, id: string) {
  return `${kind}:${id}`;
}

export class TrajectoryEventAssembler {
  private readonly byKey = new Map<string, TrajectoryEventRecord>();
  private nextOrder = 0;

  apply<T>(def: EventDefinition<T>, items: readonly T[] | null | undefined) {
    for (const item of items ?? []) {
      const id = def.idOf(item);
      if (!id) continue;
      const key = keyOf(def.kind, id);
      const existing = this.byKey.get(key);
      if (!existing) {
        const started = def.start(item);
        this.byKey.set(key, { ...started, kind: def.kind, id, order: this.nextOrder++ });
        continue;
      }
      if (!def.update) continue;
      const updated = def.update(existing, item);
      this.byKey.set(key, {
        ...updated,
        kind: def.kind,
        id,
        order: existing.order,
      });
    }
    return this;
  }

  /** Insert a fully built record when no EventDefinition is needed. */
  upsert(record: Omit<TrajectoryEventRecord, 'order'> & { order?: number }) {
    const key = keyOf(record.kind, record.id);
    const existing = this.byKey.get(key);
    if (!existing) {
      this.byKey.set(key, { ...record, order: record.order ?? this.nextOrder++ });
      return this;
    }
    this.byKey.set(key, {
      ...existing,
      ...record,
      kind: record.kind,
      id: record.id,
      order: existing.order,
    });
    return this;
  }

  buildViewNodes(): TrajectoryChild[] {
    return [...this.byKey.values()]
      .sort((a, b) => a.order - b.order || a.id.localeCompare(b.id))
      .map(buildViewNode);
  }

  hasKind(kind: TrajectoryEventKind) {
    for (const row of this.byKey.values()) if (row.kind === kind) return true;
    return false;
  }
}

export function buildViewNode(record: TrajectoryEventRecord): TrajectoryChild {
  return {
    key: keyOf(record.kind, record.id),
    kind: record.kind,
    title: record.title,
    summary: record.summary,
    status: record.status,
    statusLabel: record.statusLabel,
    latencyMs: record.latencyMs,
    latencyLabel: record.latencyLabel ?? formatTrajectoryLatency(record.latencyMs),
    error: record.error,
  };
}

const canvasToolDef: EventDefinition<CanvasToolProgress['calls'][number]> = {
  kind: 'tool',
  idOf: call => `${call.name}@${call.step}`,
  start: call => ({
    title: call.label || call.name,
    summary: clip(call.name) || '工具步骤',
    status: call.outcome,
    statusLabel: TOOL_OUTCOME[call.outcome] ?? call.outcome,
    source: 'canvasToolProgress',
  }),
  update: (prev, call) => ({
    title: call.label || call.name || prev.title,
    summary: clip(call.name) || prev.summary,
    status: call.outcome,
    statusLabel: TOOL_OUTCOME[call.outcome] ?? call.outcome,
    source: 'canvasToolProgress',
    latencyMs: prev.latencyMs,
    latencyLabel: prev.latencyLabel,
    error: prev.error,
  }),
};

const attemptDef: EventDefinition<TrajectoryAttempt> = {
  kind: 'attempt',
  idOf: attempt => attempt.operationId || `step-${attempt.step}`,
  start: attempt => ({
    title: `尝试步骤 ${attempt.step}`,
    summary: clip([attempt.status, attempt.result?.providerRequestId, attempt.error?.code].filter(Boolean).join(' · ')) || `步骤 ${attempt.step}`,
    status: attempt.status,
    statusLabel: ATTEMPT_STATUS[attempt.status] ?? attempt.status,
    error: attempt.error?.message || attempt.error?.code || undefined,
    source: 'attempt',
  }),
  update: (prev, attempt) => ({
    title: `尝试步骤 ${attempt.step}`,
    summary: clip([attempt.status, attempt.result?.providerRequestId, attempt.error?.code].filter(Boolean).join(' · ')) || prev.summary,
    status: attempt.status,
    statusLabel: ATTEMPT_STATUS[attempt.status] ?? attempt.status,
    error: attempt.error?.message || attempt.error?.code || prev.error,
    source: 'attempt',
    latencyMs: prev.latencyMs,
    latencyLabel: prev.latencyLabel,
  }),
};

const runEventDef: EventDefinition<TrajectoryRunEvent> = {
  kind: 'event',
  idOf: event => event.eventId || `seq-${event.seq}`,
  start: event => {
    const toolName = toolNameFromPayload(event.payload);
    const label = eventTypeLabel(event.eventType);
    return {
      title: toolName ? `${label} · ${toolName}` : label,
      summary: clip(eventSummary(event)) || event.eventType,
      status: eventStatus(event.eventType),
      statusLabel: eventStatusLabel(event.eventType),
      source: 'event',
    };
  },
  update: (prev, event) => {
    const toolName = toolNameFromPayload(event.payload);
    const label = eventTypeLabel(event.eventType);
    return {
      title: toolName ? `${label} · ${toolName}` : label,
      summary: clip(eventSummary(event)) || prev.summary,
      status: eventStatus(event.eventType) ?? prev.status,
      statusLabel: eventStatusLabel(event.eventType) ?? prev.statusLabel,
      source: 'event',
      error: prev.error,
      latencyMs: prev.latencyMs,
      latencyLabel: prev.latencyLabel,
    };
  },
};

function toolNameFromPayload(payload: unknown) {
  if (!payload || typeof payload !== 'object' || Array.isArray(payload)) return '';
  const row = payload as Record<string, unknown>;
  for (const key of ['tool', 'toolName', 'name', 'function'] as const) {
    const value = row[key];
    if (typeof value === 'string' && value.trim()) return value.trim();
    if (value && typeof value === 'object' && !Array.isArray(value) && typeof (value as { name?: unknown }).name === 'string') {
      return String((value as { name: string }).name).trim();
    }
  }
  return '';
}

function eventSummary(event: TrajectoryRunEvent) {
  const tool = toolNameFromPayload(event.payload);
  if (tool) return tool;
  if (event.payload && typeof event.payload === 'object' && !Array.isArray(event.payload)) {
    const row = event.payload as Record<string, unknown>;
    if (typeof row.message === 'string' && row.message.trim()) return row.message;
    if (typeof row.reason === 'string' && row.reason.trim()) return row.reason;
    if (typeof row.state === 'string' && row.state.trim()) return row.state;
  }
  return event.eventType;
}

function eventStatus(type: string) {
  if (/\.failed$|denied/i.test(type)) return 'failed';
  if (/\.succeeded$|\.completed$/i.test(type)) return 'succeeded';
  if (/\.started$|\.queued$/i.test(type)) return 'running';
  return undefined;
}

function eventStatusLabel(type: string) {
  const status = eventStatus(type);
  return status ? (TOOL_OUTCOME[status] ?? status) : undefined;
}

function foldAttemptToolCalls(assembler: TrajectoryEventAssembler, attempts: readonly TrajectoryAttempt[]) {
  for (const attempt of attempts) {
    const calls = attempt.result?.toolCalls ?? [];
    for (const [index, call] of calls.entries()) {
      const name = call.function?.name?.split('_').join('.') || call.id || `tool-${index}`;
      const callId = call.id || `${attempt.operationId || attempt.step}:${index}`;
      const messages = attempt.result?.toolMessages ?? [];
      let outcome = attempt.status === 'failed' ? 'denied' : 'pending';
      let error: string | undefined;
      for (const message of messages) {
        const messageCallId = message.toolCallId || message.tool_call_id;
        if (call.id && messageCallId && messageCallId !== call.id) continue;
        if (message.role && message.role !== 'tool') continue;
        outcome = 'succeeded';
        if (typeof message.content === 'string' && message.content.trim()) {
          try {
            const parsed = JSON.parse(message.content) as { outcome?: string; error?: string; message?: string };
            if (parsed?.outcome === 'denied') outcome = 'denied';
            if (typeof parsed?.error === 'string') error = parsed.error;
            else if (typeof parsed?.message === 'string' && outcome === 'denied') error = parsed.message;
          } catch {
            /* Tool receipt body may be plain text; keep status only. */
          }
        }
        break;
      }
      assembler.upsert({
        kind: 'tool',
        id: `${name}@attempt-${attempt.step}-${callId}`,
        title: name,
        summary: clip(`步骤 ${attempt.step} · ${name}`) || name,
        status: outcome,
        statusLabel: TOOL_OUTCOME[outcome] ?? outcome,
        error,
        source: 'attempt',
      });
    }
  }
}

export type TurnRunFields = {
  turnId: string;
  step?: number;
  state?: string;
  stateLabel?: string;
  instruction?: string;
  goal?: string;
  reply?: string;
  resultText?: string;
  reason?: string;
  artifactRefs?: string[];
  execution?: {
    operationId?: string;
    providerModel?: string;
    providerAdapter?: string;
    modality?: string;
    dispatchState?: string;
  } | null;
};

/** Fold Wave-B field synthesis + real canvasToolProgress / attempts / events. */
export function assembleTrajectoryChildren(input: {
  turn: TurnRunFields;
  run?: unknown;
  attempts?: readonly TrajectoryAttempt[] | null;
  events?: readonly TrajectoryRunEvent[] | null;
}): TrajectoryChild[] {
  const assembler = new TrajectoryEventAssembler();
  const { turn } = input;
  const progress = canvasToolProgressFromRun(input.run);

  if (typeof turn.step === 'number' && turn.step > 0) {
    assembler.upsert({
      kind: 'step',
      id: `${turn.turnId}:${turn.step}`,
      title: `执行步骤 ${turn.step}`,
      summary: turn.stateLabel || turn.state || '步骤记录',
      status: turn.state,
      statusLabel: turn.stateLabel || turn.state,
      source: 'turn',
    });
  }

  // Real tool receipts already projected on canvas agent runs (node conversation + GET run).
  if (progress?.calls?.length) {
    assembler.apply(canvasToolDef, progress.calls);
  }

  if (input.attempts?.length) {
    assembler.apply(attemptDef, input.attempts);
    // Only synthesize tool rows from attempts when canvasToolProgress is absent —
    // progress is the redacted display projection over the same attempts.
    if (!progress?.calls?.length) foldAttemptToolCalls(assembler, input.attempts);
  }

  const execution = turn.execution;
  if (execution?.operationId || execution?.providerModel || execution?.dispatchState) {
    assembler.upsert({
      kind: 'execution',
      id: `${turn.turnId}:${execution.operationId || execution.providerModel || 'execution'}`,
      title: execution.providerModel || '执行回执',
      summary: clip([execution.providerAdapter, execution.modality, execution.dispatchState].filter(Boolean).join(' · ')) || '原执行回执',
      status: execution.dispatchState,
      statusLabel: execution.dispatchState === 'attempted' ? '已派发' : execution.dispatchState,
      source: 'turn',
    });
  }

  const inputSummary = clip(turn.instruction || turn.goal || '');
  if (inputSummary) {
    assembler.upsert({
      kind: 'io',
      id: `in:${turn.turnId}`,
      title: '输入摘要',
      summary: inputSummary,
      source: 'turn',
    });
  }

  const outputSummary = clip(turn.reply || turn.resultText || '');
  if (outputSummary) {
    assembler.upsert({
      kind: 'io',
      id: `out:${turn.turnId}`,
      title: '输出摘要',
      summary: outputSummary,
      source: 'turn',
    });
  }

  const artifacts = turn.artifactRefs?.filter(Boolean) ?? [];
  if (artifacts.length) {
    assembler.upsert({
      kind: 'tool',
      id: `artifacts:${turn.turnId}`,
      title: `产物 ${artifacts.length} 项`,
      summary: clip(artifacts.map(ref => ref.replace(/^asset:/, '素材 ')).join(' · ')),
      source: 'turn',
    });
  }

  if (turn.reason?.trim()) {
    assembler.upsert({
      kind: 'tool',
      id: `reason:${turn.turnId}`,
      title: '原因说明',
      summary: clip(turn.reason),
      status: turn.state,
      statusLabel: turn.stateLabel || turn.state,
      error: turn.state === 'failed' ? clip(turn.reason) : undefined,
      source: 'turn',
    });
  }

  if (input.events?.length) {
    assembler.apply(runEventDef, input.events);
  }

  return assembler.buildViewNodes();
}

/** Personal / non-canvas runs: fold step + reason + live /events into the same child shape. */
export function assemblePersonalTrajectoryChildren(input: {
  turnId: string;
  step?: number;
  state?: string;
  stateLabel?: string;
  reason?: string;
  events?: readonly TrajectoryRunEvent[] | null;
  attempts?: readonly TrajectoryAttempt[] | null;
}): TrajectoryChild[] {
  return assembleTrajectoryChildren({
    turn: {
      turnId: input.turnId,
      step: input.step,
      state: input.state,
      stateLabel: input.stateLabel,
      reason: input.reason,
    },
    events: input.events,
    attempts: input.attempts,
  });
}

function asObject(value: unknown): Record<string, unknown> | null {
  return value && typeof value === 'object' && !Array.isArray(value) ? (value as Record<string, unknown>) : null;
}

export function parseTrajectoryAttempts(raw: unknown): TrajectoryAttempt[] {
  const body = asObject(raw);
  const list = Array.isArray(raw) ? raw : Array.isArray(body?.attempts) ? body!.attempts : [];
  const out: TrajectoryAttempt[] = [];
  for (const item of list) {
    const row = asObject(item);
    if (!row) continue;
    if (typeof row.operationId !== 'string' || !row.operationId.trim()) continue;
    if (!Number.isSafeInteger(row.step)) continue;
    if (typeof row.status !== 'string') continue;
    const result = asObject(row.result);
    const error = asObject(row.error);
    out.push({
      operationId: row.operationId,
      runId: typeof row.runId === 'string' ? row.runId : undefined,
      step: row.step as number,
      status: row.status,
      error: error
        ? {
            code: typeof error.code === 'string' ? error.code : undefined,
            message: typeof error.message === 'string' ? error.message : undefined,
            certainty: typeof error.certainty === 'string' ? error.certainty : undefined,
          }
        : undefined,
      result: result
        ? {
            toolCalls: Array.isArray(result.toolCalls) ? result.toolCalls as NonNullable<TrajectoryAttempt['result']>['toolCalls'] : undefined,
            toolMessages: Array.isArray(result.toolMessages) ? result.toolMessages as NonNullable<TrajectoryAttempt['result']>['toolMessages'] : undefined,
            outcome: typeof result.outcome === 'string' ? result.outcome : undefined,
            finishReason: typeof result.finishReason === 'string' ? result.finishReason : undefined,
            providerRequestId: typeof result.providerRequestId === 'string' ? result.providerRequestId : undefined,
            text: typeof result.text === 'string' ? result.text : undefined,
            execution: (asObject(result.execution) ?? undefined) as NonNullable<TrajectoryAttempt['result']>['execution'],
          }
        : null,
    });
  }
  return out;
}

export function parseTrajectoryEvents(raw: unknown): TrajectoryRunEvent[] {
  const body = asObject(raw);
  const list = Array.isArray(raw) ? raw : Array.isArray(body?.events) ? body!.events : [];
  const out: TrajectoryRunEvent[] = [];
  for (const item of list) {
    const row = asObject(item);
    if (!row) continue;
    const eventId = typeof row.eventId === 'string' ? row.eventId : '';
    const eventType = typeof row.eventType === 'string' ? row.eventType : '';
    const seq = typeof row.seq === 'number' && Number.isSafeInteger(row.seq) ? row.seq : NaN;
    if (!eventType || !Number.isFinite(seq)) continue;
    out.push({
      eventId: eventId || `seq-${seq}`,
      eventType,
      runId: typeof row.runId === 'string' ? row.runId : undefined,
      seq,
      occurredAt: typeof row.occurredAt === 'string' ? row.occurredAt : undefined,
      payload: row.payload,
    });
  }
  return out;
}

export async function fetchRunAttempts(runId: string): Promise<TrajectoryAttempt[]> {
  const body = await api.request<unknown>('GET', `/runtime/runs/${encodeURIComponent(runId)}/attempts`);
  return parseTrajectoryAttempts(body);
}

export async function fetchRunEvents(runId: string, after = 0): Promise<TrajectoryRunEvent[]> {
  const query = after > 0 ? `?after=${after}` : '';
  const body = await api.request<unknown>('GET', `/runtime/runs/${encodeURIComponent(runId)}/events${query}`);
  return parseTrajectoryEvents(body);
}

export function mergeTrajectoryEvents(previous: readonly TrajectoryRunEvent[], incoming: readonly TrajectoryRunEvent[]): TrajectoryRunEvent[] {
  const bySeq = new Map<number, TrajectoryRunEvent>();
  for (const event of previous) bySeq.set(event.seq, event);
  for (const event of incoming) bySeq.set(event.seq, event);
  return [...bySeq.values()].sort((a, b) => a.seq - b.seq);
}

export function parseSseBlocks(buffer: string): { frames: Array<{ id?: string; event?: string; data: string }>; rest: string } {
  const normalized = buffer.replace(/\r\n/g, '\n');
  const parts = normalized.split('\n\n');
  const rest = parts.pop() ?? '';
  const frames: Array<{ id?: string; event?: string; data: string }> = [];
  for (const part of parts) {
    if (!part.trim() || part.startsWith(':')) continue;
    let id: string | undefined;
    let event: string | undefined;
    const dataLines: string[] = [];
    for (const line of part.split('\n')) {
      if (line.startsWith('id:')) id = line.slice(3).trimStart();
      else if (line.startsWith('event:')) event = line.slice(6).trimStart();
      else if (line.startsWith('data:')) dataLines.push(line.slice(5).trimStart());
    }
    if (dataLines.length) frames.push({ id, event, data: dataLines.join('\n') });
  }
  return { frames, rest };
}

export function eventsFromSseData(data: string): TrajectoryRunEvent[] {
  try {
    const parsed = JSON.parse(data) as unknown;
    if (Array.isArray(parsed)) return parseTrajectoryEvents({ events: parsed });
    const row = parsed && typeof parsed === 'object' ? (parsed as Record<string, unknown>) : null;
    if (row && Array.isArray(row.events)) return parseTrajectoryEvents(parsed);
    if (row && typeof row.eventType === 'string') return parseTrajectoryEvents({ events: [parsed] });
  } catch {
    return [];
  }
  return [];
}

function principalHeaders(): Record<string, string> {
  const scope = getSessionScope();
  const parts = scope.identity?.split(':');
  if (scope.phase === 'active' && parts?.length === 2) {
    return { 'X-ORAFO-Workspace-ID': parts[0]!, 'X-ORAFO-Actor-ID': parts[1]! };
  }
  return {};
}

export type SubscribeRunEventsOptions = {
  after?: number;
  signal?: AbortSignal;
  onEvents: (events: TrajectoryRunEvent[]) => void;
  onStatus?: (status: 'connecting' | 'open' | 'reconnecting' | 'closed') => void;
  onError?: (error: unknown) => void;
  /** Base delay before first reconnect; doubles up to 15s. */
  backoffMs?: number;
};

/** Live durable events for one run via existing GET /runtime/runs/{id}/events SSE. */
export function subscribeRunEvents(runId: string, options: SubscribeRunEventsOptions): () => void {
  const controller = new AbortController();
  const onAbort = () => controller.abort();
  options.signal?.addEventListener('abort', onAbort, { once: true });
  let closed = false;
  let after = Math.max(0, options.after ?? 0);
  let attempt = 0;
  const baseDelay = options.backoffMs ?? 800;

  const stop = () => {
    if (closed) return;
    closed = true;
    controller.abort();
    options.signal?.removeEventListener('abort', onAbort);
    options.onStatus?.('closed');
  };

  const sleep = (ms: number) => new Promise<void>((resolve, reject) => {
    if (controller.signal.aborted) {
      reject(new DOMException('aborted', 'AbortError'));
      return;
    }
    const timer = setTimeout(() => resolve(), ms);
    controller.signal.addEventListener('abort', () => {
      clearTimeout(timer);
      reject(new DOMException('aborted', 'AbortError'));
    }, { once: true });
  });

  const runLoop = async () => {
    while (!closed && !controller.signal.aborted) {
      options.onStatus?.(attempt === 0 ? 'connecting' : 'reconnecting');
      try {
        const query = after > 0 ? `?after=${after}&stream=1` : '?stream=1';
        const response = await fetch(`/api/v1/runtime/runs/${encodeURIComponent(runId)}/events${query}`, {
          method: 'GET',
          credentials: 'same-origin',
          headers: {
            Accept: 'text/event-stream',
            ...(after > 0 ? { 'Last-Event-ID': String(after) } : {}),
            ...principalHeaders(),
          },
          signal: controller.signal,
        });
        if (!response.ok || !response.body) {
          const isJson = (response.headers.get('content-type') ?? '').includes('application/json');
          const body = isJson ? await response.json().catch(() => undefined) : undefined;
          throw new OrafoApiError(response.status, body && typeof body === 'object' && 'code' in (body as object)
            ? (body as { code: string; message: string })
            : { code: `http_${response.status}`, message: `SSE failed (${response.status})` });
        }
        options.onStatus?.('open');
        attempt = 0;
        const reader = response.body.getReader();
        const decoder = new TextDecoder();
        let buffer = '';
        while (!closed) {
          const { done, value } = await reader.read();
          if (done) break;
          buffer += decoder.decode(value, { stream: true });
          const { frames, rest } = parseSseBlocks(buffer);
          buffer = rest;
          const batch: TrajectoryRunEvent[] = [];
          let streamDone = false;
          for (const frame of frames) {
            if (frame.event === 'done') {
              streamDone = true;
              continue;
            }
            const parsed = eventsFromSseData(frame.data);
            for (const event of parsed) batch.push(event);
          }
          if (batch.length) {
            after = Math.max(after, ...batch.map(event => event.seq));
            options.onEvents(batch);
          }
          if (streamDone) {
            closed = true;
            break;
          }
        }
      } catch (error) {
        if (closed || controller.signal.aborted) break;
        options.onError?.(error);
      }
      if (closed || controller.signal.aborted) break;
      attempt += 1;
      const delay = Math.min(15_000, baseDelay * 2 ** Math.min(attempt - 1, 4));
      try { await sleep(delay); } catch { break; }
    }
    options.onStatus?.('closed');
  };

  void runLoop();
  return stop;
}

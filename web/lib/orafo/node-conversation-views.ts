import type { NodeConversationDetail, NodeConversationMessage, NodeConversationTurn } from './node-conversation-history';
import { nodeConversationMessages } from './node-conversation-history';

export type ChatViewItem = {
  key: string;
  kind: 'message';
  id: string;
  message: NodeConversationMessage;
};

export type TrajectoryChild = {
  key: string;
  kind: 'step' | 'tool' | 'io' | 'execution';
  title: string;
  summary: string;
  status?: string;
  statusLabel?: string;
};

export type TrajectoryViewItem = {
  key: string;
  kind: 'run' | 'notice' | 'legacy';
  id: string;
  title: string;
  summary: string;
  status?: string;
  statusLabel?: string;
  runId?: string;
  createdAt: string;
  modality?: string;
  modalityLabel?: string;
  latencyMs?: number;
  latencyLabel?: string;
  threadId?: string;
  nodeId?: string;
  inputSummary?: string;
  outputSummary?: string;
  step?: number;
  children: TrajectoryChild[];
};

export type TrajectoryFilter = {
  state?: string;
  modality?: string;
  kind?: '' | 'run' | 'notice' | 'legacy';
  threadId?: string;
  nodeId?: string;
  query?: string;
};

const RUN_STATES: Record<string, string> = {
  queued: '排队中',
  running: '正在处理',
  succeeded: '已完成',
  failed: '本轮未完成',
  cancelled: '已停止',
  interrupted: '处理已中断',
  waiting_external: '原结果待核对',
  paused: '已暂停',
  waiting_input: '等待补充',
  waiting_approval: '等待审阅',
};

const MODALITY_LABELS: Record<string, string> = {
  text: '文本',
  image: '图片',
  video: '视频',
  speech: '语音',
  audio: '音频',
};

function clip(text: string, max = 72) {
  const value = text.replace(/\s+/g, ' ').trim();
  if (!value) return '';
  return Array.from(value).length <= max ? value : Array.from(value).slice(0, max).join('') + '…';
}

function storedReply(turn: NodeConversationTurn) {
  if (turn.run?.state !== 'succeeded') return '';
  try {
    const raw = JSON.parse(turn.run.result?.text ?? '');
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return '';
    return typeof (raw as { reply?: unknown }).reply === 'string' ? (raw as { reply: string }).reply : '';
  } catch {
    return '';
  }
}

function latencyMs(createdAt?: string, updatedAt?: string) {
  if (!createdAt || !updatedAt) return undefined;
  const start = Date.parse(createdAt);
  const end = Date.parse(updatedAt);
  if (!Number.isFinite(start) || !Number.isFinite(end) || end < start) return undefined;
  return end - start;
}

function formatLatency(ms: number | undefined) {
  if (ms === undefined) return undefined;
  if (ms < 1000) return `${ms} ms`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(ms < 10_000 ? 1 : 0)} s`;
  const minutes = Math.floor(ms / 60_000);
  const seconds = Math.round((ms % 60_000) / 1000);
  return seconds ? `${minutes} m ${seconds} s` : `${minutes} m`;
}

function runChildren(turn: NodeConversationTurn, reply: string): TrajectoryChild[] {
  const run = turn.run;
  if (!run) return [];
  const children: TrajectoryChild[] = [];
  if (typeof run.step === 'number' && run.step > 0) {
    children.push({
      key: `step:${turn.id}:${run.step}`,
      kind: 'step',
      title: `执行步骤 ${run.step}`,
      summary: run.state ? (RUN_STATES[run.state] ?? run.state) : '步骤记录',
      status: run.state,
      statusLabel: run.state ? (RUN_STATES[run.state] ?? run.state) : undefined,
    });
  }
  const execution = run.result?.execution;
  if (execution) {
    children.push({
      key: `execution:${turn.id}:${execution.operationId}`,
      kind: 'execution',
      title: execution.providerModel || '执行回执',
      summary: clip([execution.providerAdapter, execution.modality, execution.dispatchState].filter(Boolean).join(' · ')) || '原执行回执',
      status: execution.dispatchState,
      statusLabel: execution.dispatchState === 'attempted' ? '已派发' : execution.dispatchState,
    });
  }
  const input = clip(turn.instruction || run.goal || '');
  if (input) {
    children.push({
      key: `io:in:${turn.id}`,
      kind: 'io',
      title: '输入摘要',
      summary: input,
    });
  }
  const output = clip(reply || (run.state === 'succeeded' ? run.result?.text || '' : '') || '');
  if (output) {
    children.push({
      key: `io:out:${turn.id}`,
      kind: 'io',
      title: '输出摘要',
      summary: output,
    });
  }
  const artifacts = run.result?.artifactRefs?.filter(Boolean) ?? [];
  if (artifacts.length) {
    children.push({
      key: `tool:artifacts:${turn.id}`,
      kind: 'tool',
      title: `产物 ${artifacts.length} 项`,
      summary: clip(artifacts.map(ref => ref.replace(/^asset:/, '素材 ')).join(' · ')),
    });
  }
  if (run.reason?.trim()) {
    children.push({
      key: `tool:reason:${turn.id}`,
      kind: 'tool',
      title: '原因说明',
      summary: clip(run.reason),
      status: run.state,
      statusLabel: run.state ? (RUN_STATES[run.state] ?? run.state) : undefined,
    });
  }
  return children;
}

/** Stable chat timeline over the same turns; keys are (kind,id). */
export function buildChatView(detail: NodeConversationDetail | null | undefined): ChatViewItem[] {
  return nodeConversationMessages(detail ?? null).map(message => ({
    key: `message:${message.id}`,
    kind: 'message' as const,
    id: message.id,
    message,
  }));
}

/** Execution / trajectory rows for 节点记录; keys are (kind,id). */
export function buildTrajectoryView(turns: NodeConversationTurn[] | null | undefined): TrajectoryViewItem[] {
  const rows: TrajectoryViewItem[] = [];
  for (const turn of turns ?? []) {
    if (turn.kind === 'legacy') {
      const count = turn.legacy?.messages?.length ?? 0;
      rows.push({
        key: `legacy:${turn.id}`,
        kind: 'legacy',
        id: turn.id,
        title: '旧版记录',
        summary: clip(turn.legacy?.messages?.map(m => m.text).join(' · ') || turn.instruction || '作者未知的旧版副本') || `${count} 条消息`,
        statusLabel: '旧版',
        createdAt: turn.createdAt,
        threadId: turn.conversationId,
        children: [],
      });
      continue;
    }
    if (turn.kind === 'client_notice') {
      rows.push({
        key: `notice:${turn.id}`,
        kind: 'notice',
        id: turn.id,
        title: '客户端提示',
        summary: clip(turn.notice?.text || turn.instruction || '本地规则提示'),
        statusLabel: '提示',
        createdAt: turn.createdAt,
        threadId: turn.conversationId,
        children: turn.notice?.issues?.length
          ? turn.notice.issues.map((issue, index) => ({
              key: `io:notice:${turn.id}:${index}`,
              kind: 'io' as const,
              title: '提示细节',
              summary: clip(issue),
            }))
          : [],
      });
      continue;
    }
    const state = turn.run?.state;
    const reply = storedReply(turn);
    const modality = turn.run?.modality;
    const latency = latencyMs(turn.run?.createdAt ?? turn.createdAt, turn.run?.updatedAt);
    const inputSummary = clip(turn.instruction || turn.run?.goal || '') || undefined;
    const outputSummary = clip(reply || (state === 'succeeded' ? turn.run?.result?.text || '' : '') || '') || undefined;
    const nodeId = turn.run?.scope?.objectIds?.length === 1 ? turn.run.scope.objectIds[0] : undefined;
    rows.push({
      key: `run:${turn.id}`,
      kind: 'run',
      id: turn.id,
      title: clip(turn.instruction || (turn.instructionSource === 'run_prompt' ? '原任务（无独立原话）' : '节点运行')) || '节点运行',
      summary: outputSummary || (state ? (RUN_STATES[state] ?? state) : '运行记录'),
      status: state,
      statusLabel: state ? (RUN_STATES[state] ?? state) : undefined,
      runId: turn.runId || turn.run?.id,
      createdAt: turn.createdAt,
      modality,
      modalityLabel: modality ? (MODALITY_LABELS[modality] ?? modality) : undefined,
      latencyMs: latency,
      latencyLabel: formatLatency(latency),
      threadId: turn.conversationId,
      nodeId,
      inputSummary,
      outputSummary,
      step: typeof turn.run?.step === 'number' && turn.run.step > 0 ? turn.run.step : undefined,
      children: runChildren(turn, reply),
    });
  }
  return rows;
}

/** Filter trajectory rows client-side from turns' runs — no new event store. */
export function filterTrajectoryView(rows: TrajectoryViewItem[], filter: TrajectoryFilter | null | undefined): TrajectoryViewItem[] {
  if (!filter) return rows;
  const query = filter.query?.trim().toLocaleLowerCase();
  return rows.filter(row => {
    if (filter.kind && row.kind !== filter.kind) return false;
    if (filter.state && row.status !== filter.state) return false;
    if (filter.modality && row.modality !== filter.modality) return false;
    if (filter.threadId && row.threadId !== filter.threadId) return false;
    if (filter.nodeId && row.nodeId !== filter.nodeId) return false;
    if (query) {
      const hay = [row.title, row.summary, row.inputSummary, row.outputSummary, row.statusLabel, row.modalityLabel, ...row.children.map(child => `${child.title} ${child.summary}`)]
        .filter(Boolean)
        .join('\n')
        .toLocaleLowerCase();
      if (!hay.includes(query)) return false;
    }
    return true;
  });
}

export function trajectoryFilterOptions(rows: TrajectoryViewItem[]) {
  const states = new Set<string>();
  const modalities = new Set<string>();
  const kinds = new Set<TrajectoryViewItem['kind']>();
  const threads = new Set<string>();
  const nodes = new Set<string>();
  for (const row of rows) {
    kinds.add(row.kind);
    if (row.status) states.add(row.status);
    if (row.modality) modalities.add(row.modality);
    if (row.threadId) threads.add(row.threadId);
    if (row.nodeId) nodes.add(row.nodeId);
  }
  return {
    states: [...states],
    modalities: [...modalities],
    kinds: [...kinds],
    threads: [...threads],
    nodes: [...nodes],
  };
}

/** Map a run id to the trajectory row key used for focus (turn-scoped). */
export function trajectoryKeyForRun(rows: TrajectoryViewItem[], runId: string | null | undefined) {
  if (!runId) return null;
  return rows.find(row => row.runId === runId)?.key ?? null;
}

export function trajectoryFocusKey(runId: string | null | undefined) {
  return runId ? `focus-run:${runId}` : null;
}

export function runStateLabel(state: string | null | undefined) {
  if (!state) return '';
  return RUN_STATES[state] ?? state;
}

export function modalityLabel(modality: string | null | undefined) {
  if (!modality) return '';
  return MODALITY_LABELS[modality] ?? modality;
}
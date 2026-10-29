import type { NodeConversationDetail, NodeConversationMessage, NodeConversationTurn } from './node-conversation-history';
import { nodeConversationMessages } from './node-conversation-history';

export type ChatViewItem = {
  key: string;
  kind: 'message';
  id: string;
  message: NodeConversationMessage;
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
      });
      continue;
    }
    const state = turn.run?.state;
    rows.push({
      key: `run:${turn.id}`,
      kind: 'run',
      id: turn.id,
      title: clip(turn.instruction || (turn.instructionSource === 'run_prompt' ? '原任务（无独立原话）' : '节点运行')) || '节点运行',
      summary: clip(storedReply(turn) || turn.run?.result?.text || '') || (state ? (RUN_STATES[state] ?? state) : '运行记录'),
      status: state,
      statusLabel: state ? (RUN_STATES[state] ?? state) : undefined,
      runId: turn.runId || turn.run?.id,
      createdAt: turn.createdAt,
    });
  }
  return rows;
}

export function trajectoryFocusKey(runId: string | null | undefined) {
  return runId ? `run:${runId}` : null;
}

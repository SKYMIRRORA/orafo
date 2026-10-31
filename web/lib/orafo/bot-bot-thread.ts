/** Bot↔Bot thread model (local P1-E). Mock messages only — no network / no LLM. */

export type BotBotMessage = {
  id: string;
  fromBotId: string;
  toBotId: string;
  text: string;
  /** ISO-8601 timestamp (local mock). */
  at: string;
};

export type BotBotThread = {
  id: string;
  /** Current desk bot (owner of this thread view). */
  ownerBotId: string;
  /** Peer bot id in the conversation. */
  peerBotId: string;
  /**
   * Optional link to a Goal on the task board.
   * `null` / omitted = unbound (honest empty — not a fake success).
   */
  goalId?: string | null;
  messages: BotBotMessage[];
  updatedAt: string;
};

/** Chinese UI labels — product CN copy. */
export const BOT_BOT_THREAD_LABELS = {
  sectionTitle: 'Bot ↔ Bot 线程',
  collapsedHint: '默认收起摘要（终端用户）',
  adminExpandDemo: '演示：管理员展开（非真实鉴权）',
  adminExpandHonesty: '此开关仅为本地演示，不代表已登录管理员。',
  unboundGoal: '未绑定目标',
  boundGoalPrefix: '已绑定目标',
  mockBadge: '本地 mock',
  emptyMessages: '暂无消息（本地 mock 为空）',
  noPeer: '未指定对端 Bot',
  summaryEmpty: '无线程摘要',
} as const;

export function botBotThreadLabel(
  key: keyof typeof BOT_BOT_THREAD_LABELS,
): string {
  return BOT_BOT_THREAD_LABELS[key];
}

/** Collapsed one-line summary for end users. */
export function summarizeBotBotThread(
  thread: Pick<BotBotThread, 'peerBotId' | 'messages' | 'goalId' | 'updatedAt'>,
): string {
  const peer = (thread.peerBotId ?? '').trim() || '（未知对端）';
  const count = Array.isArray(thread.messages) ? thread.messages.length : 0;
  const last = count
    ? thread.messages[thread.messages.length - 1]
    : null;
  const lastText = last?.text?.trim()
    ? truncate(last.text.trim(), 36)
    : BOT_BOT_THREAD_LABELS.summaryEmpty;
  const goalPart = isThreadGoalBound(thread)
    ? `${BOT_BOT_THREAD_LABELS.boundGoalPrefix} ${thread.goalId}`
    : BOT_BOT_THREAD_LABELS.unboundGoal;
  return `与 ${peer} · ${count} 条 · ${goalPart} · ${lastText}`;
}

function truncate(text: string, max: number): string {
  if (text.length <= max) return text;
  return `${text.slice(0, Math.max(0, max - 1))}…`;
}

export function isThreadGoalBound(
  thread: Pick<BotBotThread, 'goalId'>,
): boolean {
  return typeof thread.goalId === 'string' && thread.goalId.trim().length > 0;
}

export type BindThreadGoalInput = {
  goalId: string | null | undefined;
  /** When binding, goalId must exist on the board — caller passes known ids. */
  knownGoalIds?: readonly string[];
  now?: string;
};

/**
 * Bind / unbind optional goalId.
 * Empty / null clears binding (honest unbound).
 * Unknown goalId → throws (no silent fake bind).
 */
export function bindThreadGoalId(
  thread: BotBotThread,
  input: BindThreadGoalInput,
): BotBotThread {
  const raw = input.goalId;
  if (raw == null || !String(raw).trim()) {
    return {
      ...thread,
      goalId: null,
      updatedAt: input.now ?? new Date().toISOString(),
    };
  }
  const goalId = String(raw).trim();
  if (input.knownGoalIds && !input.knownGoalIds.includes(goalId)) {
    throw new Error(`目标不存在，无法绑定：${goalId}`);
  }
  return {
    ...thread,
    goalId,
    updatedAt: input.now ?? new Date().toISOString(),
  };
}

export type CreateMockBotBotThreadInput = {
  ownerBotId: string;
  peerBotId?: string;
  goalId?: string | null;
  now?: string;
  /** Override mock messages; default = 3 local typed stubs. */
  messages?: BotBotMessage[];
};

/**
 * Local mock thread only. Does not claim network delivery or model replies.
 */
export function createMockBotBotThread(
  input: CreateMockBotBotThreadInput,
): BotBotThread {
  const owner = input.ownerBotId.trim();
  if (!owner) throw new Error('缺少 ownerBotId');
  const peer = (input.peerBotId ?? 'peer-helper').trim() || 'peer-helper';
  const now = input.now ?? '2026-10-31T10:00:00.000Z';
  const messages =
    input.messages ??
    defaultMockMessages(owner, peer, now);
  // Normalize empty/whitespace to null — honest unbound, not a silent half-bound id.
  const rawGoal = input.goalId;
  const goalId =
    rawGoal == null || !String(rawGoal).trim() ? null : String(rawGoal).trim();
  return {
    id: `${owner}__${peer}`,
    ownerBotId: owner,
    peerBotId: peer,
    goalId,
    messages,
    updatedAt: now,
  };
}

function defaultMockMessages(
  owner: string,
  peer: string,
  now: string,
): BotBotMessage[] {
  // Fixed relative offsets so tests stay stable when `now` is pinned.
  const t0 = now;
  const t1 = shiftIso(now, 60_000);
  const t2 = shiftIso(now, 120_000);
  return [
    {
      id: `${owner}-${peer}-m0`,
      fromBotId: peer,
      toBotId: owner,
      text: '（本地 mock）你好，我是对端助手占位。不会假装走网络或模型。',
      at: t0,
    },
    {
      id: `${owner}-${peer}-m1`,
      fromBotId: owner,
      toBotId: peer,
      text: '（本地 mock）收到。这条线程可在管理员演示展开里查看。',
      at: t1,
    },
    {
      id: `${owner}-${peer}-m2`,
      fromBotId: peer,
      toBotId: owner,
      text: '（本地 mock）可选绑定 goalId；未绑定时显示「未绑定目标」。',
      at: t2,
    },
  ];
}

function shiftIso(iso: string, ms: number): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Date(d.getTime() + ms).toISOString();
}

/** Validate mock message shape — no role inventing as LLM. */
export function validateBotBotMessage(
  msg: Partial<BotBotMessage>,
): string {
  if (!msg.id?.trim()) return '缺少消息编号';
  if (!msg.fromBotId?.trim()) return '缺少 fromBotId';
  if (!msg.toBotId?.trim()) return '缺少 toBotId';
  if (!msg.text?.trim()) return '消息正文为空';
  if (!msg.at?.trim()) return '缺少时间戳';
  return '';
}

export function validateBotBotThread(
  thread: Partial<BotBotThread>,
): string {
  if (!thread.id?.trim()) return '缺少线程编号';
  if (!thread.ownerBotId?.trim()) return '缺少 ownerBotId';
  if (!thread.peerBotId?.trim()) return '缺少 peerBotId';
  if (!Array.isArray(thread.messages)) return '消息列表格式无效';
  for (const m of thread.messages) {
    const err = validateBotBotMessage(m);
    if (err) return err;
  }
  return '';
}

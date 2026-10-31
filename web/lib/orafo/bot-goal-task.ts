/** Bot mode Goal→Task state machine (local P0-C). No live model / bot↔bot wiring. */

export const BOT_TASK_STATUSES = [
  'draft',
  'planned',
  'running',
  'blocked',
  'review',
  'done',
  'failed',
  'cancelled',
] as const;

export type BotTaskStatus = (typeof BOT_TASK_STATUSES)[number];

/** Chinese UI labels — match product CN copy elsewhere. */
export const BOT_TASK_STATUS_LABELS: Record<BotTaskStatus, string> = {
  draft: '草稿',
  planned: '已规划',
  running: '进行中',
  blocked: '受阻',
  review: '待验收',
  done: '已完成',
  failed: '失败',
  cancelled: '已取消',
};

/** Allowed manual transitions for the clickable local board. */
export const BOT_TASK_TRANSITIONS: Record<BotTaskStatus, readonly BotTaskStatus[]> = {
  draft: ['planned', 'cancelled'],
  planned: ['draft', 'running', 'cancelled'],
  running: ['blocked', 'review', 'failed', 'cancelled'],
  blocked: ['running', 'failed', 'cancelled'],
  review: ['done', 'failed', 'running'],
  done: [],
  failed: ['draft'],
  cancelled: ['draft'],
};

export type BotTask = {
  id: string;
  title: string;
  status: BotTaskStatus;
  /** Required when status === 'blocked'. */
  blockedReason?: string;
  /** Acceptance checklist shown in review. */
  successCriteria: string[];
  parentGoalId: string;
  createdAt: string;
  updatedAt: string;
};

export type BotGoal = {
  id: string;
  title: string;
  status: BotTaskStatus;
  blockedReason?: string;
  successCriteria: string[];
  taskIds: string[];
  createdAt: string;
  updatedAt: string;
};

export type BotBoard = {
  botId: string;
  goals: BotGoal[];
  tasks: BotTask[];
};

export type BotChatMessage = {
  id: string;
  role: 'user' | 'bot';
  text: string;
  at: string;
};

export function botTaskStatusLabel(status: BotTaskStatus): string {
  return BOT_TASK_STATUS_LABELS[status];
}

export function isBotTaskStatus(value: unknown): value is BotTaskStatus {
  return typeof value === 'string' && (BOT_TASK_STATUSES as readonly string[]).includes(value);
}

export function allowedBotTaskTransitions(status: BotTaskStatus): readonly BotTaskStatus[] {
  return BOT_TASK_TRANSITIONS[status];
}

export function canTransitionBotTask(from: BotTaskStatus, to: BotTaskStatus): boolean {
  return BOT_TASK_TRANSITIONS[from].includes(to);
}

/** Empty string = ok. Honest errors for blocked without reason, illegal transition, etc. */
export function validateBotTaskTransition(
  task: Pick<BotTask, 'status' | 'blockedReason' | 'successCriteria'>,
  next: BotTaskStatus,
  options?: { blockedReason?: string },
): string {
  if (!canTransitionBotTask(task.status, next)) {
    return `不能从「${botTaskStatusLabel(task.status)}」转到「${botTaskStatusLabel(next)}」`;
  }
  if (next === 'blocked') {
    const reason = (options?.blockedReason ?? task.blockedReason ?? '').trim();
    if (!reason) return '受阻状态必须填写受阻原因';
  }
  if (next === 'done') {
    const criteria = task.successCriteria.map(c => c.trim()).filter(Boolean);
    if (!criteria.length) return '验收通过前需要至少一条成功标准';
  }
  return '';
}

export function validateBotTask(task: Partial<BotTask> & { status?: string }): string {
  if (!task.id?.trim()) return '缺少任务编号';
  if (!task.title?.trim()) return '缺少任务标题';
  if (!task.parentGoalId?.trim()) return '缺少所属目标';
  if (!isBotTaskStatus(task.status)) return '任务状态无效';
  if (!Array.isArray(task.successCriteria)) return '成功标准格式无效';
  if (task.status === 'blocked' && !task.blockedReason?.trim()) return '受阻状态必须填写受阻原因';
  return '';
}

export function validateBotGoal(goal: Partial<BotGoal> & { status?: string }): string {
  if (!goal.id?.trim()) return '缺少目标编号';
  if (!goal.title?.trim()) return '缺少目标标题';
  if (!isBotTaskStatus(goal.status)) return '目标状态无效';
  if (!Array.isArray(goal.successCriteria)) return '成功标准格式无效';
  if (goal.status === 'blocked' && !goal.blockedReason?.trim()) return '受阻状态必须填写受阻原因';
  return '';
}

export type CreateBotGoalInput = {
  id: string;
  title: string;
  successCriteria?: string[];
  now?: string;
};

export function createBotGoal(input: CreateBotGoalInput): BotGoal {
  const now = input.now ?? new Date().toISOString();
  const title = input.title.trim();
  if (!title) throw new Error('目标标题为空，无法创建');
  const criteria =
    input.successCriteria?.map(c => c.trim()).filter(Boolean) ??
    [`完成：${title}`];
  return {
    id: input.id,
    title,
    status: 'draft',
    successCriteria: criteria,
    taskIds: [],
    createdAt: now,
    updatedAt: now,
  };
}

export type TransitionBotTaskInput = {
  status: BotTaskStatus;
  blockedReason?: string;
  now?: string;
};

export function transitionBotTask(task: BotTask, input: TransitionBotTaskInput): BotTask {
  const error = validateBotTaskTransition(task, input.status, {
    blockedReason: input.blockedReason,
  });
  if (error) throw new Error(error);
  const now = input.now ?? new Date().toISOString();
  const blockedReason =
    input.status === 'blocked'
      ? (input.blockedReason ?? task.blockedReason ?? '').trim()
      : undefined;
  return {
    ...task,
    status: input.status,
    blockedReason,
    updatedAt: now,
  };
}

export function transitionBotGoal(goal: BotGoal, input: TransitionBotTaskInput): BotGoal {
  const asTask: Pick<BotTask, 'status' | 'blockedReason' | 'successCriteria'> = {
    status: goal.status,
    blockedReason: goal.blockedReason,
    successCriteria: goal.successCriteria,
  };
  const error = validateBotTaskTransition(asTask, input.status, {
    blockedReason: input.blockedReason,
  });
  if (error) throw new Error(error);
  const now = input.now ?? new Date().toISOString();
  return {
    ...goal,
    status: input.status,
    blockedReason:
      input.status === 'blocked'
        ? (input.blockedReason ?? goal.blockedReason ?? '').trim()
        : undefined,
    updatedAt: now,
  };
}

/**
 * Local rule decompose only — no model call.
 * Splits a goal into 2–3 child task titles.
 */
export function decomposeGoalToTasks(
  goal: BotGoal,
  options?: { now?: string; idPrefix?: string },
): BotTask[] {
  const now = options?.now ?? new Date().toISOString();
  const prefix = options?.idPrefix ?? goal.id;
  const title = goal.title.trim();
  if (!title) throw new Error('目标标题为空，无法拆解');
  const pieces = [
    `澄清范围：${title}`,
    `执行：${title}`,
    `对照标准验收：${title}`,
  ];
  // Keep 2–3: if title is very short, still return 2.
  const titles = title.length < 4 ? pieces.slice(0, 2) : pieces;
  return titles.map((taskTitle, index) => ({
    id: `${prefix}-t${index + 1}`,
    title: taskTitle,
    status: 'draft' as const,
    successCriteria: goal.successCriteria.length
      ? [...goal.successCriteria]
      : [`完成子任务：${taskTitle}`],
    parentGoalId: goal.id,
    createdAt: now,
    updatedAt: now,
  }));
}

export function applyDecompose(board: BotBoard, goalId: string, now?: string): BotBoard {
  const goal = board.goals.find(g => g.id === goalId);
  if (!goal) throw new Error('目标不存在，无法拆解');
  if (!goal.title.trim()) throw new Error('目标标题为空，无法拆解');
  if (goal.taskIds.length) throw new Error('该目标已有子任务，勿重复拆解');
  const tasks = decomposeGoalToTasks(goal, { now, idPrefix: goal.id });
  const plannedGoal: BotGoal = {
    ...goal,
    status: goal.status === 'draft' ? 'planned' : goal.status,
    taskIds: tasks.map(t => t.id),
    updatedAt: now ?? new Date().toISOString(),
  };
  return {
    ...board,
    goals: board.goals.map(g => (g.id === goalId ? plannedGoal : g)),
    tasks: [...board.tasks, ...tasks],
  };
}

export function emptyBotBoard(botId: string): BotBoard {
  return { botId, goals: [], tasks: [] };
}

export function stubBotChat(botId: string, now?: string): BotChatMessage[] {
  const at = now ?? new Date().toISOString();
  return [
    {
      id: `${botId}-m0`,
      role: 'bot',
      text: '我是本地助手占位。可以说一个目标，我会用规则拆成 2–3 条子任务（不会假装调用模型）。',
      at,
    },
  ];
}

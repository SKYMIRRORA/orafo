/** Creative Admin (创作管理员) P0 — AdminTask domain + labels + validation + continue. */

export const ADMIN_TASK_STATUSES = ['running', 'needs_you', 'done', 'blocked'] as const;
export type AdminTaskStatus = (typeof ADMIN_TASK_STATUSES)[number];

export const ADMIN_TASK_STATUS_LABELS: Record<AdminTaskStatus, string> = {
  running: '进行中',
  needs_you: '要你拍板',
  done: '已完成',
  blocked: '卡住',
};

export const ADMIN_TASK_STATUS_HINTS: Record<AdminTaskStatus, string> = {
  running: '正在推进你的目标',
  needs_you: '需要你选一下方向',
  done: '可以去试用了',
  blocked: '暂时走不下去',
};

export const ADMIN_TASK_EVENT_TYPES = [
  'dispatch',
  'expand_lock',
  'accept',
  'reassign',
  'ask_you',
  'blocked',
  'done',
] as const;
export type AdminTaskEventType = (typeof ADMIN_TASK_EVENT_TYPES)[number];

/** Ban tokens that must never appear in user-facing copy (goal/summary/options/events). */
export const ADMIN_TASK_BANNED_USER_COPY = [
  'tip sha',
  'tip:',
  'worktree',
  'gpu',
  'musetalk',
  'g-04',
  'harness',
  'payment',
  '支付',
] as const;

export type AdminTaskEvent = {
  id: string;
  type: AdminTaskEventType;
  summary: string;
  at: string;
};

/** Internal Brief — never expand field table to the user; fold to one plan line. */
export type AdminBrief = {
  id: string;
  goal: string;
  scopePaths: string[];
  outOfScope: string[];
  successChecks: string[];
  avoidAgents: string[];
  gitRules: string;
  reportTemplate: string;
  decisionChannel: string;
  planLine: string;
};

export type AdminTask = {
  id: string;
  goal: string;
  status: AdminTaskStatus;
  summary: string;
  createdAt: string;
  updatedAt: string;
  reason?: string;
  nextStep?: string;
  howToTry?: string;
  decisionOptions?: string[];
  selectedOption?: string;
  briefId?: string | null;
  projectId: string;
  events: AdminTaskEvent[];
  /** Internal only; UI shows planLine via briefPlanLine(). */
  brief?: AdminBrief | null;
};

export type CreateAdminTaskInput = {
  id: string;
  goal: string;
  projectId: string;
  now?: string;
};

export type ContinueAdminTaskInput = {
  option: string;
  now?: string;
};

function isStatus(value: unknown): value is AdminTaskStatus {
  return typeof value === 'string' && (ADMIN_TASK_STATUSES as readonly string[]).includes(value);
}

function isEventType(value: unknown): value is AdminTaskEventType {
  return typeof value === 'string' && (ADMIN_TASK_EVENT_TYPES as readonly string[]).includes(value);
}

export function adminTaskStatusLabel(status: AdminTaskStatus): string {
  return ADMIN_TASK_STATUS_LABELS[status];
}

export function adminTaskStatusHint(status: AdminTaskStatus): string {
  return ADMIN_TASK_STATUS_HINTS[status];
}

/** User-visible「执行计划」one-liner; never dump Brief field tables. */
export function briefPlanLine(task: AdminTask): string {
  const line = task.brief?.planLine?.trim();
  if (line) return line;
  const goal = task.goal.trim();
  return goal ? `按你的目标推进：${goal}` : '执行计划待确认';
}

export function containsBannedUserCopy(text: string): boolean {
  const lower = text.toLowerCase();
  return ADMIN_TASK_BANNED_USER_COPY.some(token => lower.includes(token.toLowerCase()));
}

/** Validate a persisted/ready AdminTask. Empty string = ok. */
export function validateAdminTask(task: Partial<AdminTask> & { status?: string }): string {
  if (!task.id?.trim()) return '任务缺少编号';
  if (!task.goal?.trim()) return '请用一句话说出你的目标';
  if (!task.projectId?.trim()) return '任务缺少所属项目';
  if (!isStatus(task.status)) return '任务状态无效';
  if (!task.summary?.trim()) return '任务缺少摘要';
  if (!task.createdAt || Number.isNaN(Date.parse(task.createdAt))) return '创建时间无效';
  if (!task.updatedAt || Number.isNaN(Date.parse(task.updatedAt))) return '更新时间无效';

  const userFields = [task.goal, task.summary, task.reason, task.nextStep, task.howToTry, ...(task.decisionOptions ?? [])];
  for (const field of userFields) {
    if (field && containsBannedUserCopy(field)) return '用户可见文案不能包含内部工程词';
  }

  if (task.status === 'blocked') {
    if (!task.reason?.trim()) return '卡住时必须说明原因';
    if (!task.nextStep?.trim()) return '卡住时必须给出下一步';
  }
  if (task.status === 'done') {
    if (!task.howToTry?.trim()) return '已完成时必须说明怎么试用';
  }
  if (task.status === 'needs_you') {
    const options = task.decisionOptions ?? [];
    if (options.length < 2 || options.length > 4) return '要你拍板时需要 2–4 个白话选项';
    if (options.some(o => !o.trim())) return '决策选项不能为空';
    if (options.some(containsBannedUserCopy)) return '决策选项不能包含内部工程词';
  }

  if (task.events) {
    for (const event of task.events) {
      if (!event.id?.trim()) return '行动历史缺少编号';
      if (!isEventType(event.type)) return '行动历史事件类型无效';
      if (!event.summary?.trim()) return '行动历史缺少摘要';
      if (containsBannedUserCopy(event.summary)) return '行动历史不能包含内部工程词';
      if (!event.at || Number.isNaN(Date.parse(event.at))) return '行动历史时间无效';
    }
  }
  return '';
}

/** Create running AdminTask. Initial dispatch event is owner/demo journal only (no live agent loop). */
export function createAdminTask(input: CreateAdminTaskInput): AdminTask {
  const now = input.now ?? new Date().toISOString();
  const goal = input.goal.trim();
  const briefId = `brief-${input.id}`;
  const brief: AdminBrief = {
    id: briefId,
    goal,
    scopePaths: [],
    outOfScope: ['支付', 'G-04', 'GPU', 'MuseTalk', 'harness'],
    successChecks: ['用户能按 howToTry 试用结果'],
    avoidAgents: [],
    gitRules: '干净树；只 stage 本轨；默认不 push',
    reportTemplate: 'tip · 做了什么 · 证据 · 耗尽/阻断 · 下一步',
    decisionChannel: '创作管理员',
    planLine: `按你的目标推进：${goal}`,
  };
  const dispatch: AdminTaskEvent = {
    id: `${input.id}-dispatch`,
    type: 'dispatch',
    summary: `已安排处理：${goal}`,
    at: now,
  };
  const task: AdminTask = {
    id: input.id,
    goal,
    status: 'running',
    summary: '已接到目标，正在安排执行',
    createdAt: now,
    updatedAt: now,
    projectId: input.projectId,
    briefId,
    brief,
    events: [dispatch],
  };
  const err = validateAdminTask(task);
  if (err) throw new Error(err);
  return task;
}

/** Owner/demo status transition: append history. Not a real agent dispatch/expand loop. */
export function applyAdminTaskTransition(
  task: AdminTask,
  next: {
    status: AdminTaskStatus;
    summary: string;
    reason?: string;
    nextStep?: string;
    howToTry?: string;
    decisionOptions?: string[];
    eventSummary?: string;
    now?: string;
    eventId?: string;
  },
): AdminTask {
  const now = next.now ?? new Date().toISOString();
  const eventType: AdminTaskEventType =
    next.status === 'needs_you' ? 'ask_you' : next.status === 'blocked' ? 'blocked' : next.status === 'done' ? 'done' : 'reassign';
  const defaultSummary =
    next.status === 'needs_you'
      ? `需要你拍板：${(next.decisionOptions ?? []).slice(0, 2).join(' / ')}`
      : next.status === 'blocked'
        ? `卡住：${next.reason ?? ''}`
        : next.status === 'done'
          ? `已完成：${next.summary}`
          : next.summary;
  const event: AdminTaskEvent = {
    id: next.eventId ?? `${task.id}-${eventType}-${now}`,
    type: eventType,
    summary: (next.eventSummary ?? defaultSummary).trim(),
    at: now,
  };
  const updated: AdminTask = {
    ...task,
    status: next.status,
    summary: next.summary.trim(),
    updatedAt: now,
    reason: next.status === 'blocked' ? next.reason?.trim() : undefined,
    nextStep: next.status === 'blocked' ? next.nextStep?.trim() : undefined,
    howToTry: next.status === 'done' ? next.howToTry?.trim() : undefined,
    decisionOptions: next.status === 'needs_you' ? next.decisionOptions?.map(o => o.trim()) : undefined,
    selectedOption: next.status === 'needs_you' ? undefined : task.selectedOption,
    events: [...task.events, event],
  };
  const err = validateAdminTask(updated);
  if (err) throw new Error(err);
  return updated;
}

/** User picks a decision option → record choice, append history, return to running. */
export function continueAdminTask(task: AdminTask, input: ContinueAdminTaskInput): AdminTask {
  if (task.status !== 'needs_you' && task.status !== 'blocked') {
    throw new Error('只有要你拍板或卡住的任务才能续跑');
  }
  const option = input.option.trim();
  if (!option) throw new Error('请选择一个选项');
  if (containsBannedUserCopy(option)) throw new Error('选项不能包含内部工程词');
  if (task.status === 'needs_you') {
    const options = task.decisionOptions ?? [];
    if (!options.includes(option)) throw new Error('请从给出的选项里选择');
  }
  const now = input.now ?? new Date().toISOString();
  const event: AdminTaskEvent = {
    id: `${task.id}-continue-${now}`,
    type: 'reassign',
    summary: `你已选择：${option}，继续推进`,
    at: now,
  };
  const updated: AdminTask = {
    ...task,
    status: 'running',
    summary: `已按你的选择继续：${option}`,
    updatedAt: now,
    reason: undefined,
    nextStep: undefined,
    decisionOptions: undefined,
    selectedOption: option,
    events: [...task.events, event],
  };
  const err = validateAdminTask(updated);
  if (err) throw new Error(err);
  return updated;
}

export function adminTaskEventLabel(type: AdminTaskEventType): string {
  switch (type) {
    case 'dispatch':
      return '派工';
    case 'expand_lock':
      return '扩范围';
    case 'accept':
      return '验收';
    case 'reassign':
      return '改派/续跑';
    case 'ask_you':
      return '请你拍板';
    case 'blocked':
      return '卡住';
    case 'done':
      return '完成';
  }
}

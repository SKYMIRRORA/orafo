import { describe, expect, it } from 'vitest';
import {
  BOT_TASK_STATUS_LABELS,
  BOT_TASK_STATUSES,
  applyDecompose,
  canTransitionBotTask,
  createBotGoal,
  decomposeGoalToTasks,
  emptyBotBoard,
  transitionBotGoal,
  transitionBotTask,
  validateBotGoal,
  validateBotTask,
  validateBotTaskTransition,
} from './bot-goal-task';

const goal = () =>
  createBotGoal({
    id: 'goal-1',
    title: '整理本周待办并验收',
    successCriteria: ['清单已更新', '每项有负责人'],
    now: '2026-10-31T10:00:00.000Z',
  });

describe('bot-goal-task labels', () => {
  it('covers all statuses with Chinese product copy', () => {
    expect(BOT_TASK_STATUSES).toEqual([
      'draft',
      'planned',
      'running',
      'blocked',
      'review',
      'done',
      'failed',
      'cancelled',
    ]);
    expect(BOT_TASK_STATUS_LABELS.draft).toBe('草稿');
    expect(BOT_TASK_STATUS_LABELS.planned).toBe('已规划');
    expect(BOT_TASK_STATUS_LABELS.running).toBe('进行中');
    expect(BOT_TASK_STATUS_LABELS.blocked).toBe('受阻');
    expect(BOT_TASK_STATUS_LABELS.review).toBe('待验收');
    expect(BOT_TASK_STATUS_LABELS.done).toBe('已完成');
    expect(BOT_TASK_STATUS_LABELS.failed).toBe('失败');
    expect(BOT_TASK_STATUS_LABELS.cancelled).toBe('已取消');
  });
});

describe('transitions', () => {
  it('allows draft→planned→running→review→done', () => {
    expect(canTransitionBotTask('draft', 'planned')).toBe(true);
    expect(canTransitionBotTask('planned', 'running')).toBe(true);
    expect(canTransitionBotTask('running', 'review')).toBe(true);
    expect(canTransitionBotTask('review', 'done')).toBe(true);
    expect(canTransitionBotTask('done', 'running')).toBe(false);
  });

  it('requires blockedReason when entering blocked', () => {
    const task = {
      id: 't1',
      title: '执行',
      status: 'running' as const,
      successCriteria: ['完成'],
      parentGoalId: 'goal-1',
      createdAt: '2026-10-31T10:00:00.000Z',
      updatedAt: '2026-10-31T10:00:00.000Z',
    };
    expect(validateBotTaskTransition(task, 'blocked')).toMatch(/受阻原因/);
    expect(validateBotTaskTransition(task, 'blocked', { blockedReason: '缺少权限' })).toBe('');
    const blocked = transitionBotTask(task, {
      status: 'blocked',
      blockedReason: '缺少权限',
      now: '2026-10-31T11:00:00.000Z',
    });
    expect(blocked.status).toBe('blocked');
    expect(blocked.blockedReason).toBe('缺少权限');
    expect(validateBotTask(blocked)).toBe('');
  });

  it('rejects done without successCriteria', () => {
    const task = {
      status: 'review' as const,
      successCriteria: [] as string[],
    };
    expect(validateBotTaskTransition(task, 'done')).toMatch(/成功标准/);
  });

  it('throws on illegal transition', () => {
    const task = {
      id: 't1',
      title: '执行',
      status: 'draft' as const,
      successCriteria: ['完成'],
      parentGoalId: 'goal-1',
      createdAt: '2026-10-31T10:00:00.000Z',
      updatedAt: '2026-10-31T10:00:00.000Z',
    };
    expect(() => transitionBotTask(task, { status: 'done' })).toThrow(/不能从/);
  });
});

describe('decompose (local rule only)', () => {
  it('splits a goal into 2–3 draft child tasks and marks goal planned', () => {
    const g = goal();
    const tasks = decomposeGoalToTasks(g, { now: '2026-10-31T10:05:00.000Z' });
    expect(tasks.length).toBeGreaterThanOrEqual(2);
    expect(tasks.length).toBeLessThanOrEqual(3);
    expect(tasks.every(t => t.status === 'draft')).toBe(true);
    expect(tasks.every(t => t.parentGoalId === g.id)).toBe(true);

    expect(() => applyDecompose(emptyBotBoard('local-assistant'), 'missing')).toThrow(/不存在/);

    const withGoal = { botId: 'local-assistant', goals: [g], tasks: [] as typeof tasks };
    const next = applyDecompose(withGoal, g.id, '2026-10-31T10:05:00.000Z');
    expect(next.goals[0].status).toBe('planned');
    expect(next.tasks).toHaveLength(tasks.length);
    expect(next.goals[0].taskIds).toEqual(next.tasks.map(t => t.id));
  });
});

describe('empty-title honesty (no fake-success)', () => {
  it('rejects createBotGoal with empty / whitespace title', () => {
    expect(() => createBotGoal({ id: 'g-empty', title: '' })).toThrow(/标题为空/);
    expect(() => createBotGoal({ id: 'g-ws', title: '   ' })).toThrow(/标题为空/);
  });

  it('validateBotGoal reports missing title', () => {
    expect(
      validateBotGoal({
        id: 'g1',
        title: '  ',
        status: 'draft',
        successCriteria: [],
      }),
    ).toMatch(/目标标题/);
  });

  it('refuses decompose on empty-title goal (no 未命名 soft-success)', () => {
    const emptyTitleGoal = {
      id: 'goal-empty',
      title: '',
      status: 'draft' as const,
      successCriteria: [] as string[],
      taskIds: [] as string[],
      createdAt: '2026-10-31T10:00:00.000Z',
      updatedAt: '2026-10-31T10:00:00.000Z',
    };
    expect(() => decomposeGoalToTasks(emptyTitleGoal)).toThrow(/标题为空/);
    const board = {
      botId: 'local-assistant',
      goals: [emptyTitleGoal],
      tasks: [],
    };
    expect(() => applyDecompose(board, emptyTitleGoal.id)).toThrow(/标题为空/);
  });
});

describe('illegal transitions (adjacency regression)', () => {
  const baseTask = {
    id: 't1',
    title: '执行',
    successCriteria: ['完成'],
    parentGoalId: 'goal-1',
    createdAt: '2026-10-31T10:00:00.000Z',
    updatedAt: '2026-10-31T10:00:00.000Z',
  } as const;

  it('rejects skip-ahead and terminal illegal edges with CN honesty copy', () => {
    const cases = [
      { from: 'draft', to: 'running' },
      { from: 'draft', to: 'review' },
      { from: 'planned', to: 'blocked' },
      { from: 'planned', to: 'done' },
      { from: 'running', to: 'done' },
      { from: 'blocked', to: 'done' },
      { from: 'blocked', to: 'review' },
      { from: 'done', to: 'draft' },
      { from: 'done', to: 'cancelled' },
      { from: 'failed', to: 'running' },
      { from: 'cancelled', to: 'running' },
    ] as const;
    for (const { from, to } of cases) {
      const task = { ...baseTask, status: from };
      const msg = validateBotTaskTransition(task, to);
      expect(msg).toMatch(/不能从/);
      expect(msg).toContain(BOT_TASK_STATUS_LABELS[from]);
      expect(msg).toContain(BOT_TASK_STATUS_LABELS[to]);
      expect(() => transitionBotTask(task, { status: to })).toThrow(/不能从/);
    }
  });

  it('rejects whitespace-only blockedReason (no silent blocked)', () => {
    const task = { ...baseTask, status: 'running' as const };
    expect(validateBotTaskTransition(task, 'blocked', { blockedReason: '   ' })).toMatch(/受阻原因/);
    expect(() =>
      transitionBotTask(task, { status: 'blocked', blockedReason: '   ' }),
    ).toThrow(/受阻原因/);
  });

  it('transitionBotGoal throws on illegal edge (UI catch → setError contract)', () => {
    const g = goal();
    expect(() => transitionBotGoal(g, { status: 'done' })).toThrow(/不能从/);
    // draft cannot go blocked; must fail honestly (not silent)
    expect(() =>
      transitionBotGoal(g, { status: 'blocked', blockedReason: 'x' }),
    ).toThrow(/不能从/);
  });

  it('done has no allowed outs; failed/cancelled only reopen to draft', () => {
    expect(canTransitionBotTask('done', 'failed')).toBe(false);
    expect(canTransitionBotTask('failed', 'draft')).toBe(true);
    expect(canTransitionBotTask('cancelled', 'draft')).toBe(true);
    expect(canTransitionBotTask('failed', 'planned')).toBe(false);
  });
});

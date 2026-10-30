import { describe, expect, it } from 'vitest';
import {
  ADMIN_TASK_STATUS_LABELS,
  applyAdminTaskTransition,
  briefPlanLine,
  containsBannedUserCopy,
  continueAdminTask,
  createAdminTask,
  validateAdminTask,
} from './admin-task';

const base = () =>
  createAdminTask({
    id: '11111111-1111-4111-8111-111111111111',
    goal: '把海报导出修好并验收',
    projectId: '22222222-2222-4222-8222-222222222222',
    now: '2026-10-30T07:00:00.000Z',
  });

describe('admin-task labels', () => {
  it('maps four statuses to product Chinese copy', () => {
    expect(ADMIN_TASK_STATUS_LABELS.running).toBe('进行中');
    expect(ADMIN_TASK_STATUS_LABELS.needs_you).toBe('要你拍板');
    expect(ADMIN_TASK_STATUS_LABELS.done).toBe('已完成');
    expect(ADMIN_TASK_STATUS_LABELS.blocked).toBe('卡住');
  });
});

describe('createAdminTask', () => {
  it('creates running task with dispatch history and folded brief plan', () => {
    const task = base();
    expect(task.status).toBe('running');
    expect(task.events).toHaveLength(1);
    expect(task.events[0].type).toBe('dispatch');
    expect(task.events[0].summary).toContain('已安排处理');
    expect(briefPlanLine(task)).toContain('把海报导出修好并验收');
    expect(validateAdminTask(task)).toBe('');
  });
});

describe('validateAdminTask', () => {
  it('rejects blocked without reason and nextStep', () => {
    const task = base();
    expect(
      validateAdminTask({
        ...task,
        status: 'blocked',
        reason: '',
        nextStep: '去设置里授权',
      }),
    ).toMatch(/原因/);
    expect(
      validateAdminTask({
        ...task,
        status: 'blocked',
        reason: '缺少导出权限',
        nextStep: '',
      }),
    ).toMatch(/下一步/);
  });

  it('rejects done without howToTry', () => {
    const task = base();
    expect(validateAdminTask({ ...task, status: 'done', howToTry: '' })).toMatch(/试用/);
  });

  it('rejects needs_you without 2–4 options', () => {
    const task = base();
    expect(validateAdminTask({ ...task, status: 'needs_you', decisionOptions: ['只存草稿'] })).toMatch(/2–4/);
  });

  it('rejects banned engineering words in user copy', () => {
    expect(containsBannedUserCopy('see worktree path')).toBe(true);
    const task = base();
    expect(validateAdminTask({ ...task, summary: 'open the worktree now' })).toMatch(/内部工程词/);
  });
});

describe('transitions and continue', () => {
  it('records done with history', () => {
    const done = applyAdminTaskTransition(base(), {
      status: 'done',
      summary: '海报导出已修好',
      howToTry: '打开工作台 → 导出 → 下载 PDF',
      now: '2026-10-30T08:00:00.000Z',
      eventId: 'e-done',
    });
    expect(done.status).toBe('done');
    expect(done.howToTry).toContain('导出');
    expect(done.events.map(e => e.type)).toEqual(['dispatch', 'done']);
  });

  it('records blocked with reason and nextStep', () => {
    const blocked = applyAdminTaskTransition(base(), {
      status: 'blocked',
      summary: '暂时无法导出',
      reason: '缺少导出权限',
      nextStep: '在设置里打开导出权限后再试',
      now: '2026-10-30T08:00:00.000Z',
      eventId: 'e-blocked',
    });
    expect(blocked.status).toBe('blocked');
    expect(blocked.events.at(-1)?.type).toBe('blocked');
  });

  it('needs_you then continue returns to running with choice recorded', () => {
    const asking = applyAdminTaskTransition(base(), {
      status: 'needs_you',
      summary: '发布还是先存草稿？',
      decisionOptions: ['先发布到灵感广场', '只存草稿', '先给我预览'],
      now: '2026-10-30T08:00:00.000Z',
      eventId: 'e-ask',
    });
    expect(asking.status).toBe('needs_you');
    expect(asking.events.at(-1)?.type).toBe('ask_you');

    const continued = continueAdminTask(asking, {
      option: '只存草稿',
      now: '2026-10-30T09:00:00.000Z',
    });
    expect(continued.status).toBe('running');
    expect(continued.selectedOption).toBe('只存草稿');
    expect(continued.decisionOptions).toBeUndefined();
    expect(continued.events.at(-1)?.summary).toContain('只存草稿');
  });

  it('rejects continue with unknown option', () => {
    const asking = applyAdminTaskTransition(base(), {
      status: 'needs_you',
      summary: '选方向',
      decisionOptions: ['发布', '存草稿'],
      now: '2026-10-30T08:00:00.000Z',
      eventId: 'e-ask2',
    });
    expect(() => continueAdminTask(asking, { option: '偷偷改 tip' })).toThrow(/选项/);
  });
});

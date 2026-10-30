import { describe, expect, it } from 'vitest';
import { normalizeAdminTask } from './admin-task-api';
import type { AdminTask } from './admin-task';

describe('normalizeAdminTask', () => {
  it('keeps string timestamps and event times', () => {
    const task = normalizeAdminTask({
      id: '11111111-1111-4111-8111-111111111111',
      goal: '修好海报导出',
      status: 'running',
      summary: '已接到目标，正在安排执行',
      createdAt: '2026-10-30T07:00:00Z',
      updatedAt: '2026-10-30T07:00:00Z',
      projectId: '22222222-2222-4222-8222-222222222222',
      events: [{ id: 'e1', type: 'dispatch', summary: '已安排处理：修好海报导出', at: '2026-10-30T07:00:00Z' }],
    } as AdminTask);
    expect(task.createdAt).toBe('2026-10-30T07:00:00Z');
    expect(task.events[0].at).toBe('2026-10-30T07:00:00Z');
  });
});

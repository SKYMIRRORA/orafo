import { describe, expect, it } from 'vitest';
import {
  ADMIN_TASK_UX_COPY,
  adminTaskErrorCopy,
  classifyAdminTaskError,
  isAdminTaskApiUnavailable,
  normalizeAdminTask,
} from './admin-task-api';
import { OrafoApiError } from './http';
import type { AdminTask } from './admin-task';

describe('normalizeAdminTask', () => {
  it('keeps string timestamps and event times', () => {
    const task = normalizeAdminTask({
      id: '11111111-1111-4111-8111-111111111111',
      goal: '修好海报导出',
      status: 'running',
      summary: '正在推进，稍等一下',
      createdAt: '2026-10-30T07:00:00Z',
      updatedAt: '2026-10-30T07:00:00Z',
      projectId: '22222222-2222-4222-8222-222222222222',
      events: [{ id: 'e1', type: 'dispatch', summary: '已派工：修好海报导出', at: '2026-10-30T07:00:00Z' }],
    } as AdminTask);
    expect(task.createdAt).toBe('2026-10-30T07:00:00Z');
    expect(task.events[0].at).toBe('2026-10-30T07:00:00Z');
  });
});

describe('classifyAdminTaskError + UX honesty', () => {
  it('maps 401 to unauthenticated and does not treat as soft unavailable', () => {
    const err = new OrafoApiError(401, { code: 'unauthenticated', message: '请先登录' });
    expect(classifyAdminTaskError(err)).toBe('unauthenticated');
    expect(isAdminTaskApiUnavailable(err)).toBe(false);
    expect(adminTaskErrorCopy('unauthenticated')).toBe(ADMIN_TASK_UX_COPY.notLoggedIn.body);
  });

  it('maps 403 to forbidden and does not treat as soft unavailable', () => {
    const err = new OrafoApiError(403, { code: 'forbidden', message: '没有权限' });
    expect(classifyAdminTaskError(err)).toBe('forbidden');
    expect(isAdminTaskApiUnavailable(err)).toBe(false);
    expect(adminTaskErrorCopy('forbidden')).toBe(ADMIN_TASK_UX_COPY.noPermission.body);
  });

  it('maps dependency_unavailable + migrate copy to schema_missing (labeled local fallback ok)', () => {
    const err = new OrafoApiError(503, {
      code: 'dependency_unavailable',
      message: '创作管理员任务存储尚未开通（数据库迁移未应用），本次未改动任何数据',
    });
    expect(classifyAdminTaskError(err)).toBe('schema_missing');
    expect(isAdminTaskApiUnavailable(err)).toBe(true);
    expect(adminTaskErrorCopy('schema_missing')).toBe(ADMIN_TASK_UX_COPY.schemaMissing.body);
  });

  it('maps network/502 to unavailable (soft local fallback ok)', () => {
    const err = new OrafoApiError(502, { code: 'network', message: 'bad gateway' });
    expect(classifyAdminTaskError(err)).toBe('unavailable');
    expect(isAdminTaskApiUnavailable(err)).toBe(true);
  });

  it('maps 400/422 to create_failed', () => {
    const err = new OrafoApiError(400, { code: 'invalid_argument', message: '目标无效' });
    expect(classifyAdminTaskError(err)).toBe('create_failed');
    expect(isAdminTaskApiUnavailable(err)).toBe(false);
    expect(adminTaskErrorCopy('create_failed')).toBe(ADMIN_TASK_UX_COPY.createFailed);
  });

  it('exposes empty/no-project/no-permission copy for gates', () => {
    expect(ADMIN_TASK_UX_COPY.noProject.title.length).toBeGreaterThan(0);
    expect(ADMIN_TASK_UX_COPY.emptyList.length).toBeGreaterThan(0);
    expect(ADMIN_TASK_UX_COPY.localPersistNote).toContain('sessionStorage');
  });
});

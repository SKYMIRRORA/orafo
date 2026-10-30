/** Creative Admin AdminTask HTTP client — prefers /council/admin-tasks; callers keep honest local fallback. */

import { api, OrafoApiError } from './http';
import type { AdminTask, AdminTaskStatus } from './admin-task';

export type AdminTaskListResponse = { tasks: AdminTask[] };

export type AdminTaskCreateBody = {
  id: string;
  goal: string;
  projectId: string;
};

export type AdminTaskContinueBody = {
  option: string;
};

export type AdminTaskTransitionBody = {
  status: AdminTaskStatus;
  summary: string;
  reason?: string;
  nextStep?: string;
  howToTry?: string;
  decisionOptions?: string[];
  eventSummary?: string;
};

function validId(id: string): string {
  const trimmed = id.trim();
  if (!/^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(trimmed)) {
    throw new Error('任务或项目编号无效');
  }
  return trimmed;
}

/** Normalize API timestamps (Go time.Time RFC3339) into FE string fields. */
export function normalizeAdminTask(raw: AdminTask): AdminTask {
  const asString = (value: unknown, fallback = ''): string => {
    if (typeof value === 'string') return value;
    if (value instanceof Date) return value.toISOString();
    return fallback;
  };
  return {
    ...raw,
    createdAt: asString(raw.createdAt),
    updatedAt: asString(raw.updatedAt),
    events: (raw.events ?? []).map(event => ({
      ...event,
      at: asString(event.at),
    })),
  };
}

export const adminTaskApi = {
  list: async (projectId: string) => {
    const out = await api.request<AdminTaskListResponse>('GET', `/council/admin-tasks?projectId=${encodeURIComponent(validId(projectId))}`);
    return { tasks: (out.tasks ?? []).map(normalizeAdminTask) };
  },
  get: async (id: string) => normalizeAdminTask(await api.request<AdminTask>('GET', `/council/admin-tasks/${validId(id)}`)),
  create: async (body: AdminTaskCreateBody) =>
    normalizeAdminTask(
      await api.request<AdminTask>('POST', '/council/admin-tasks', {
        id: validId(body.id),
        goal: body.goal.trim(),
        projectId: validId(body.projectId),
      }),
    ),
  continue: async (id: string, body: AdminTaskContinueBody) =>
    normalizeAdminTask(await api.request<AdminTask>('POST', `/council/admin-tasks/${validId(id)}/continue`, { option: body.option.trim() })),
  /** Owner/demo path: POST transition (not real agent dispatch). */
  transition: async (id: string, body: AdminTaskTransitionBody) =>
    normalizeAdminTask(
      await api.request<AdminTask>('POST', `/council/admin-tasks/${validId(id)}/transition`, {
        status: body.status,
        summary: body.summary.trim(),
        ...(body.reason ? { reason: body.reason.trim() } : {}),
        ...(body.nextStep ? { nextStep: body.nextStep.trim() } : {}),
        ...(body.howToTry ? { howToTry: body.howToTry.trim() } : {}),
        ...(body.decisionOptions ? { decisionOptions: body.decisionOptions.map(o => o.trim()) } : {}),
        ...(body.eventSummary ? { eventSummary: body.eventSummary.trim() } : {}),
      }),
    ),
};

export function isAdminTaskApiUnavailable(error: unknown): boolean {
  if (error instanceof OrafoApiError) {
    return error.status === 0 || error.status === 401 || error.status === 403 || error.status === 404 || error.status === 501 || error.status === 502 || error.status === 503 || error.code === 'network' || error.code === 'dependency_unavailable';
  }
  if (error instanceof TypeError) return true;
  return false;
}

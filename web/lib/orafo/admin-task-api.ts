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

/** Honest empty / blocked / failure copy for 创作管理员 (product language; no tip/worktree). */
export const ADMIN_TASK_UX_COPY = {
  noProject: {
    title: '还没有选中项目',
    body: '创作管理员按项目推进目标。请先打开或创建一个项目，再回来下单。',
    action: '去项目列表',
  },
  noPermission: {
    title: '没有创作管理员权限',
    body: '创作管理员与智囊团同边界：需要当前工作室所有者，且为允许的开发者会话。当前账号不能创建或改任务。',
  },
  notLoggedIn: {
    title: '请先登录',
    body: '创作管理员需要已登录的浏览器会话。登录后再打开本页；未登录时不会静默创建任务。',
  },
  schemaMissing: {
    title: '任务存储尚未开通',
    body: '服务端创作管理员任务表还没就绪（迁移未应用）。不会假装已保存到服务器；若使用本机会话暂存，会明确标注。',
  },
  emptyList: '还没有任务。说一句目标开始。',
  createFailed: '创建任务失败，原内容未写入。请核对目标后重试；不会假装已创建成功。',
  loadFailed: '加载任务失败，未改动本机已有记录。',
  localPersistNote: '当前为标注的本机会话暂存（sessionStorage）；服务端未接通，不会跨设备保留，也未假装已持久化。',
  schemaLocalFallback: '服务端任务存储尚未开通。已改为标注的本机会话暂存（sessionStorage），不会跨设备保留。',
} as const;

export type AdminTaskErrorKind =
  | 'unauthenticated'
  | 'forbidden'
  | 'schema_missing'
  | 'unavailable'
  | 'create_failed'
  | 'other';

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

function looksLikeSchemaMissing(error: OrafoApiError): boolean {
  const msg = (error.message || '').toLowerCase();
  return (
    error.code === 'dependency_unavailable' &&
    (msg.includes('迁移') || msg.includes('任务存储') || msg.includes('尚未开通') || msg.includes('admin_tasks') || msg.includes('schema'))
  );
}

/** Classify AdminTask API failures for honest UX (auth vs permission vs schema vs soft unavailable). */
export function classifyAdminTaskError(error: unknown): AdminTaskErrorKind {
  if (error instanceof OrafoApiError) {
    if (error.status === 401 || error.code === 'auth_scope_changed' || error.code === 'unauthenticated') return 'unauthenticated';
    if (error.status === 403 || error.code === 'forbidden' || error.code === 'csrf_failed') return 'forbidden';
    if (looksLikeSchemaMissing(error)) return 'schema_missing';
    if (error.status === 0 || error.status === 404 || error.status === 501 || error.status === 502 || error.status === 503 || error.code === 'network' || error.code === 'dependency_unavailable') {
      return 'unavailable';
    }
    if (error.status === 400 || error.status === 409 || error.status === 422) return 'create_failed';
    return 'other';
  }
  if (error instanceof TypeError) return 'unavailable';
  return 'other';
}

/** Soft transport / schema gaps that may use labeled sessionStorage fallback (never for auth/forbidden). */
export function isAdminTaskApiUnavailable(error: unknown): boolean {
  const kind = classifyAdminTaskError(error);
  return kind === 'unavailable' || kind === 'schema_missing';
}

export function adminTaskErrorCopy(kind: AdminTaskErrorKind): string {
  switch (kind) {
    case 'unauthenticated':
      return ADMIN_TASK_UX_COPY.notLoggedIn.body;
    case 'forbidden':
      return ADMIN_TASK_UX_COPY.noPermission.body;
    case 'schema_missing':
      return ADMIN_TASK_UX_COPY.schemaMissing.body;
    case 'create_failed':
      return ADMIN_TASK_UX_COPY.createFailed;
    case 'unavailable':
      return '创作管理员服务暂时不可用；未假装已持久化。';
    default:
      return ADMIN_TASK_UX_COPY.loadFailed;
  }
}

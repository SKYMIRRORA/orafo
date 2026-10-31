/**
 * Durable personal-memory master toggle API (Batch G).
 * Non-禁区 entry for mem-2 / settings surfaces — do not depend only on
 * personal-agent-workspace* local checkbox state.
 *
 * Contract:
 * - GET  /api/v1/personal-agent/preferences
 * - PUT  /api/v1/personal-agent/preferences  { expectedRevision, preferences: { personalMemoryEnabled } }
 * - Field: personalMemoryEnabled (boolean). Default true when unset (revision 0).
 * - CAS on revision; lost-ack same body returns current without bump.
 * - Independent of per-turn useMemories on POST /runtime/personal/.../messages.
 */
import { api, OrafoApiError, type Method } from '@/lib/orafo/http';

export const PERSONAL_MEMORY_PREFS_PATH = '/personal-agent/preferences';

export type PersonalMemoryPrefs = {
  revision: number;
  personalMemoryEnabled: boolean;
};

export type PersonalMemoryPrefsSurface =
  | 'loading'
  | 'ready'
  | 'load-error'
  | 'forbidden'
  | 'saving'
  | 'save-error'
  | 'revision-conflict';

export function defaultPersonalMemoryPrefs(): PersonalMemoryPrefs {
  return { revision: 0, personalMemoryEnabled: true };
}

export function parsePersonalMemoryPrefs(value: unknown): PersonalMemoryPrefs {
  if (!value || typeof value !== 'object') throw new Error('个人记忆偏好回执无法识别');
  const row = value as Record<string, unknown>;
  if (typeof row.personalMemoryEnabled !== 'boolean') throw new Error('个人记忆偏好缺少开关字段');
  if (!Number.isSafeInteger(row.revision) || (row.revision as number) < 0) throw new Error('个人记忆偏好版本无法核对');
  return { revision: row.revision as number, personalMemoryEnabled: row.personalMemoryEnabled };
}

export function personalMemoryPrefsLoadErrorMessage(error: unknown): string {
  if (error instanceof OrafoApiError) {
    if (error.status === 403 || error.code === 'forbidden') return '当前身份不能读取个人记忆偏好。';
    if (error.status === 401) return '请先登录后再读取个人记忆偏好。';
  }
  return '个人记忆偏好暂时无法读取，不会假装本地开关已同步。';
}

export function personalMemoryPrefsSaveErrorMessage(error: unknown): string {
  if (error instanceof OrafoApiError) {
    if (error.status === 409 || error.code === 'revision_conflict') {
      return '个人记忆偏好已在另一处更新，请先读取当前版本。';
    }
    if (error.status === 403 || error.code === 'forbidden') return '当前身份不能修改个人记忆偏好。';
    if (error.status === 400 || error.code === 'invalid_argument') return '个人记忆偏好内容无效。';
  }
  return '个人记忆偏好没有保存，不会假装已切换。';
}

export function personalMemoryPrefsSurface(input: {
  loading?: boolean;
  saving?: boolean;
  prefs: PersonalMemoryPrefs | null;
  loadError?: string;
  saveError?: string;
  conflict?: boolean;
}): PersonalMemoryPrefsSurface {
  if (input.loading) return 'loading';
  if (input.conflict) return 'revision-conflict';
  if (input.saving) return 'saving';
  if (input.loadError) {
    return input.loadError.includes('不能读取') || input.loadError.includes('身份') ? 'forbidden' : 'load-error';
  }
  if (input.saveError) return 'save-error';
  if (input.prefs) return 'ready';
  return 'loading';
}

type RequestFn = <T>(method: Method, path: string, body?: unknown, headers?: Record<string, string>, init?: RequestInit) => Promise<T>;

export async function fetchPersonalMemoryPrefs(request: RequestFn = api.request.bind(api)): Promise<PersonalMemoryPrefs> {
  const raw = await request<unknown>('GET', PERSONAL_MEMORY_PREFS_PATH);
  return parsePersonalMemoryPrefs(raw);
}

export async function putPersonalMemoryPrefs(
  expectedRevision: number,
  personalMemoryEnabled: boolean,
  request: RequestFn = api.request.bind(api),
): Promise<PersonalMemoryPrefs> {
  const raw = await request<unknown>('PUT', PERSONAL_MEMORY_PREFS_PATH, {
    expectedRevision,
    preferences: { personalMemoryEnabled },
  });
  return parsePersonalMemoryPrefs(raw);
}

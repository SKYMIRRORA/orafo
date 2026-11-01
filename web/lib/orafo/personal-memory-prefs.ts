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
  | 'unauthorized'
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
    if (error.status === 401 || error.code === 'unauthorized') return '请先登录后再保存个人记忆偏好。';
    if (error.status === 400 || error.code === 'invalid_argument') return '个人记忆偏好内容无效。';
  }
  return '个人记忆偏好没有保存，不会假装已切换。';
}

/** 401 login gap stays off the empty/off and generic-failure buckets. */
function personalMemoryPrefsAuthKind(message: string): 'unauthorized' | 'forbidden' | null {
  if (message.includes('请先登录')) return 'unauthorized';
  if (message.includes('不能读取') || message.includes('身份')) return 'forbidden';
  return null;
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
    const auth = personalMemoryPrefsAuthKind(input.loadError);
    if (auth === 'unauthorized') return 'unauthorized';
    if (auth === 'forbidden') return 'forbidden';
    return 'load-error';
  }
  if (input.saveError?.includes('请先登录')) return 'unauthorized';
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

export type PersonalMemorySettingsPrefsToggleView = {
  surface: PersonalMemoryPrefsSurface;
  checked: boolean;
  disabled: boolean;
  message: string;
  showRetry: boolean;
};

/**
 * Settings-page master toggle. Checked only after a server ack.
 * Loading, unauthorized, forbidden, and load-error stay unchecked and
 * must not read as an empty or prefs-off success.
 * A failed save keeps the last acked checked value.
 */
export function personalMemorySettingsPrefsToggleView(input: {
  loading?: boolean;
  saving?: boolean;
  prefs: PersonalMemoryPrefs | null;
  loadError?: string;
  saveError?: string;
  conflict?: boolean;
}): PersonalMemorySettingsPrefsToggleView {
  const surface = personalMemoryPrefsSurface(input);
  const checked = input.prefs?.personalMemoryEnabled === true;
  let message = '';
  let showRetry = false;
  switch (surface) {
    case 'loading':
      message = '正在读取个人记忆偏好…';
      break;
    case 'saving':
      message = '正在保存个人记忆偏好…';
      break;
    case 'unauthorized':
      message = [input.loadError, input.saveError].find(text => text?.includes('请先登录'))
        || '请先登录后再读取个人记忆偏好。';
      showRetry = true;
      break;
    case 'forbidden':
      message = input.loadError || '当前身份不能读取个人记忆偏好。';
      showRetry = true;
      break;
    case 'load-error':
      message = input.loadError || '个人记忆偏好暂时无法读取，不会假装本地开关已同步。';
      showRetry = true;
      break;
    case 'revision-conflict':
      message = input.saveError || '个人记忆偏好已在另一处更新，请先读取当前版本。';
      showRetry = true;
      break;
    case 'save-error':
      message = input.saveError || '个人记忆偏好没有保存，不会假装已切换。';
      showRetry = true;
      break;
    case 'ready':
      message = checked
        ? '已开启。对话会按账号偏好使用个人记忆。'
        : '已关闭。账号偏好不使用个人记忆；已发出的轮次仍按当时核对。';
      break;
  }
  const disabled =
    !input.prefs ||
    surface === 'loading' ||
    surface === 'saving' ||
    surface === 'load-error' ||
    surface === 'unauthorized' ||
    surface === 'forbidden' ||
    surface === 'revision-conflict';
  return { surface, checked, disabled, message, showRetry };
}

/**
 * Drop stale tokens. A GET that arrives while a PUT is in flight does not
 * replace the row, except the PUT-owned conflict refresh.
 */
export function personalMemoryPrefsShouldApplyResult(input: {
  requestToken: number;
  epoch: number;
  kind: 'get' | 'put';
  putInFlight?: boolean;
  conflictRefresh?: boolean;
}): boolean {
  if (input.requestToken !== input.epoch) return false;
  if (input.kind === 'get' && input.putInFlight && !input.conflictRefresh) return false;
  return true;
}

export type PersonalMemoryIntentPrefsEntrySurface =
  | 'unknown'
  | 'loading'
  | 'unauthorized'
  | 'forbidden'
  | 'load-error'
  | 'ready-on'
  | 'ready-off';

export type PersonalMemoryIntentPrefsEntry = {
  allowReview: boolean;
  surface: PersonalMemoryIntentPrefsEntrySurface;
  message: string;
};

/**
 * Review may still open. Prefs-off is a real ack, not a failed read.
 * Unauthorized and load-error stay off the ready-off copy.
 */
export function personalMemoryIntentPrefsEntry(input: {
  loading?: boolean;
  prefs: PersonalMemoryPrefs | null;
  loadError?: string;
}): PersonalMemoryIntentPrefsEntry {
  if (input.loading) {
    return { allowReview: true, surface: 'loading', message: '正在核对个人记忆偏好…' };
  }
  if (input.loadError) {
    const auth = personalMemoryPrefsAuthKind(input.loadError);
    return {
      allowReview: true,
      surface: auth ?? 'load-error',
      message: input.loadError,
    };
  }
  if (!input.prefs) {
    return { allowReview: true, surface: 'unknown', message: '' };
  }
  if (!input.prefs.personalMemoryEnabled) {
    return {
      allowReview: true,
      surface: 'ready-off',
      message: '个人记忆偏好已关闭：本次仍可审阅写入，但对话默认不会使用个人记忆。',
    };
  }
  return { allowReview: true, surface: 'ready-on', message: '' };
}

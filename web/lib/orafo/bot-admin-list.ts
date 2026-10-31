/**
 * P1-D3: #bot-admin list/supervise wiring — honest stub until a real bots list API exists.
 *
 * Desk evidence (WT tip ae5aeb399, 2026-10-31 Asia/Singapore):
 * - No backend/internal/httpapi route or OpenAPI path for /bots* list.
 * - No ListBot / listBots / supervise handler; no backend file named *bot*.
 * - Existing /personal-agent (GET/PUT), /profile, /memories, /preferences, /commands/*
 *   is single-user personal-agent state — not multi-bot admin list for #bot-admin.
 * Decision: wiring = not-wired. Never GET a stand-in; never fake listed success / empty-as-listed.
 */

/** live is reserved for a future real multi-bot list API; production constant stays not-wired. */
export type BotAdminListWiring = 'not-wired' | 'live';

/** Frozen until a real multi-bot list API is registered and reviewed. */
export const BOT_ADMIN_LIST_WIRING: BotAdminListWiring = 'not-wired';

export type BotAdminListUiState = 'empty' | 'not-wired' | 'loading' | 'error';

export const BOT_ADMIN_LIST_NOT_WIRED_COPY =
  '列表接口尚未接线。这不是空队列，也不是读取失败。';

export const BOT_ADMIN_LIST_EMPTY_COPY =
  '管理队列为空。这不是读取失败，也不是权限不足。';

export function botAdminListStatusCopy(
  wiring: BotAdminListWiring = BOT_ADMIN_LIST_WIRING,
): string {
  if (wiring === 'not-wired') return BOT_ADMIN_LIST_NOT_WIRED_COPY;
  return '';
}

export type BotAdminListResolved = {
  state: BotAdminListUiState;
  title: string;
  copy: string;
  role: 'status' | 'alert';
};

/**
 * Resolve admin list/supervise UI phase.
 * Distinguishes empty / not-wired / loading / error; no fake listed success.
 * When hypothetically live with count > 0, returns null (caller renders rows).
 */
export function resolveBotAdminListState(input: {
  wiring?: BotAdminListWiring;
  count?: number;
  loading?: boolean;
  error?: string | null;
}): BotAdminListResolved | null {
  const wiring = input.wiring ?? BOT_ADMIN_LIST_WIRING;
  if (wiring === 'not-wired') {
    return {
      state: 'not-wired',
      title: '列表尚未接线',
      copy: botAdminListStatusCopy(wiring),
      role: 'status',
    };
  }
  if (input.loading) {
    return {
      state: 'loading',
      title: '正在读取助手…',
      copy: '正在读取管理队列。',
      role: 'status',
    };
  }
  if (input.error) {
    return {
      state: 'error',
      title: '助手列表暂时读不出来',
      copy: input.error,
      role: 'alert',
    };
  }
  const count = input.count ?? 0;
  if (count > 0) return null;
  return {
    state: 'empty',
    title: '暂无助手',
    copy: BOT_ADMIN_LIST_EMPTY_COPY,
    role: 'status',
  };
}

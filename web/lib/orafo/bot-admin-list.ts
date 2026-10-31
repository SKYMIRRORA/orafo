/**
 * P1-D3 / Track5: #bot + #bot-admin list honesty against live GET /bots.
 *
 * empty ≠ loading ≠ error; 401 (unauthenticated) ≠ 403 (forbidden).
 * Empty items[] is success empty — never infinite loading or fail banner.
 * Reuses bots-api classify + UX copy; no invent messaging / openInAgent.
 */

import {
  BOTS_UX_COPY,
  botsErrorCopy,
  type BotsErrorKind,
} from './bots-api';

/** live = GET /bots (P0 API + P1-D shell); not-wired retained for tests/helpers. */
export type BotAdminListWiring = 'not-wired' | 'live';

/** Live against GET /bots (creator-private). Empty items is 200 empty≠fail≠401. */
export const BOT_ADMIN_LIST_WIRING: BotAdminListWiring = 'live';

/** Closed UI set for data-list-state / data-bots-kind hooks. */
export type BotAdminListUiState =
  | 'empty'
  | 'not-wired'
  | 'loading'
  | 'error'
  | 'unauthenticated'
  | 'forbidden';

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

function listFailResolved(kind: BotsErrorKind, copyOverride?: string | null): BotAdminListResolved {
  if (kind === 'unauthenticated') {
    return {
      state: 'unauthenticated',
      title: BOTS_UX_COPY.notLoggedIn.title,
      copy: copyOverride?.trim() ? copyOverride : botsErrorCopy('unauthenticated', 'list'),
      role: 'alert',
    };
  }
  if (kind === 'forbidden') {
    return {
      state: 'forbidden',
      title: BOTS_UX_COPY.forbidden.title,
      copy: copyOverride?.trim() ? copyOverride : botsErrorCopy('forbidden', 'list'),
      role: 'alert',
    };
  }
  return {
    state: 'error',
    title: '助手列表暂时读不出来',
    copy: copyOverride?.trim() ? copyOverride : botsErrorCopy(kind === 'create_failed' ? 'other' : kind, 'list'),
    role: 'alert',
  };
}

/**
 * Resolve admin/list UI phase for BotShell surfaces that feed desk/detail.
 * Distinguishes empty / not-wired / loading / error / unauthenticated / forbidden.
 * When live with count > 0 and no fail, returns null (caller renders rows).
 */
export function resolveBotAdminListState(input: {
  wiring?: BotAdminListWiring;
  count?: number;
  loading?: boolean;
  error?: string | null;
  /** Prefer classified kind so 401 ≠ 403 land on distinct data-* states. */
  errorKind?: BotsErrorKind | null;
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
  if (input.errorKind || input.error) {
    const kind: BotsErrorKind = input.errorKind ?? 'other';
    return listFailResolved(kind, input.error);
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

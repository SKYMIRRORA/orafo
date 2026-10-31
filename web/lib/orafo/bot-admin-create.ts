/**
 * P1-D2: #bot-admin/bots/new create wiring — honest stub until a real bots create API exists.
 *
 * Desk evidence (WT tip f715a9698, 2026-10-31 Asia/Singapore):
 * - No backend/internal/httpapi route or OpenAPI path for /bots* create.
 * - No CreateBot / createBot handler; no backend file named *bot*.
 * - Existing /personal-agent (GET/PUT), /profile, /memories, /preferences, /commands/*
 *   is single-user personal-agent state — not multi-bot admin create for #bot-admin.
 * Decision: wiring = not-wired. Never POST a stand-in; never fake success / bot id.
 */

/** live = POST /bots (P0 API + P1-D shell); not-wired retained for tests/helpers. */
export type BotAdminCreateWiring = 'not-wired' | 'live';

/** Live against POST /bots (real persist). Submit enabled only when live + name filled. */
export const BOT_ADMIN_CREATE_WIRING: BotAdminCreateWiring = 'live';

export type BotAdminCreateUiState = 'empty' | 'not-wired' | 'loading' | 'error';

export const BOT_ADMIN_CREATE_NOT_WIRED_COPY =
  '创建接口尚未接线。可本地填写草稿；提交已禁用，不会假装创建成功。';

export function botAdminCreateSubmitEnabled(
  wiring: BotAdminCreateWiring = BOT_ADMIN_CREATE_WIRING,
): boolean {
  return wiring === 'live';
}

export function botAdminCreateStatusCopy(
  wiring: BotAdminCreateWiring = BOT_ADMIN_CREATE_WIRING,
): string {
  if (wiring === 'not-wired') return BOT_ADMIN_CREATE_NOT_WIRED_COPY;
  return '';
}

/** Sync gate for create POST: blocks empty name, not-wired, loading, and in-flight latch (double-submit). */
export function botAdminCreateShouldPost(input: {
  wiring?: BotAdminCreateWiring;
  name: string;
  loading?: boolean;
  inFlight?: boolean;
}): boolean {
  const wiring = input.wiring ?? BOT_ADMIN_CREATE_WIRING;
  if (wiring !== 'live') return false;
  if (input.loading || input.inFlight) return false;
  if (!input.name.trim()) return false;
  return true;
}

/** Resolve create-form UI phase. Distinguishes empty / not-wired / loading / error; no fake success. */
export function resolveBotAdminCreateState(input: {
  wiring?: BotAdminCreateWiring;
  name: string;
  loading?: boolean;
  error?: string | null;
}): { state: BotAdminCreateUiState; canSubmit: boolean; copy: string } {
  const wiring = input.wiring ?? BOT_ADMIN_CREATE_WIRING;
  if (wiring === 'not-wired') {
    return {
      state: 'not-wired',
      canSubmit: false,
      copy: botAdminCreateStatusCopy(wiring),
    };
  }
  if (input.loading) {
    return { state: 'loading', canSubmit: false, copy: '正在创建…' };
  }
  if (input.error) {
    return { state: 'error', canSubmit: true, copy: input.error };
  }
  if (!input.name.trim()) {
    return { state: 'empty', canSubmit: false, copy: '请填写名称。' };
  }
  return { state: 'empty', canSubmit: true, copy: '' };
}

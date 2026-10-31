/**
 * P1-D4: #bot/local-assistant personal-assistant cross — honest stub until a
 * hash-routable personal-agent conversation entry exists.
 *
 * Desk evidence (WT tip 0e685eed3, 2026-10-31 Asia/Singapore):
 * - PersonalAgentWorkspace opens via XiaopaiProvider dialog (openPersonal), not a hash route.
 * - No #personal-agent / #assistant / #xiaopai hash deep-link in page.tsx resolve.
 * - /personal-agent (+ profile/memories/preferences/commands) is single-user PA state API,
 *   not a conversation deep-link target for Bot mode.
 * - AgentStudio embeds member-agent workspace; that is not the local personal assistant entry.
 * Decision: wiring = not-wired. Do not invent list/create bots APIs; do not fake openPersonal
 * success from BotShell; document gap for a future hash-routable PA conversation entry.
 */

/** live is reserved for a future hash-routable PA conversation entry; production stays not-wired. */
export type BotLocalAssistantWiring = 'not-wired' | 'live';

/** Frozen until a real hash deep-link into personal-agent conversation is registered. */
export const BOT_LOCAL_ASSISTANT_WIRING: BotLocalAssistantWiring = 'not-wired';

export type BotLocalAssistantUiState = 'empty' | 'not-wired' | 'loading' | 'error';

export const BOT_LOCAL_ASSISTANT_NOT_WIRED_COPY =
  '本机个人助手对话尚无 hash 深链入口；现有入口是小拍对话框。这不是空会话，也不是读取失败。';

export const BOT_LOCAL_ASSISTANT_EMPTY_COPY =
  '还没有本机助手对话。这不是读取失败，也不是入口未接线。';

export function botLocalAssistantStatusCopy(
  wiring: BotLocalAssistantWiring = BOT_LOCAL_ASSISTANT_WIRING,
): string {
  if (wiring === 'not-wired') return BOT_LOCAL_ASSISTANT_NOT_WIRED_COPY;
  return '';
}

export type BotLocalAssistantResolved = {
  state: BotLocalAssistantUiState;
  title: string;
  copy: string;
  role: 'status' | 'alert';
};

/**
 * Resolve #bot/local-assistant UI phase.
 * Distinguishes empty / not-wired / loading / error; no fake opened workspace.
 * When hypothetically live with ready=true, returns null (caller mounts PA entry).
 */
export function resolveBotLocalAssistantState(input: {
  wiring?: BotLocalAssistantWiring;
  ready?: boolean;
  loading?: boolean;
  error?: string | null;
} = {}): BotLocalAssistantResolved | null {
  const wiring = input.wiring ?? BOT_LOCAL_ASSISTANT_WIRING;
  if (wiring === 'not-wired') {
    return {
      state: 'not-wired',
      title: '本机助手入口尚未接线',
      copy: botLocalAssistantStatusCopy(wiring),
      role: 'status',
    };
  }
  if (input.loading) {
    return {
      state: 'loading',
      title: '正在打开本机助手…',
      copy: '正在打开个人助手对话。',
      role: 'status',
    };
  }
  if (input.error) {
    return {
      state: 'error',
      title: '本机助手暂时打不开',
      copy: input.error,
      role: 'alert',
    };
  }
  if (input.ready) return null;
  return {
    state: 'empty',
    title: '暂无本机助手会话',
    copy: BOT_LOCAL_ASSISTANT_EMPTY_COPY,
    role: 'status',
  };
}

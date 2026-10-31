/**
 * Track5 Bot desk/taskboard board-phase honesty (local Goal→Task board).
 * empty ≠ error; missing-id gate ≠ ready. No GET /bots invent; auth 401/403
 * belong to BotShell list surfaces (resolveBotAdminListState), not local board.
 */

export type BotDeskBoardUiState = 'missing-id' | 'empty' | 'ready' | 'error';

export function resolveBotDeskBoardState(input: {
  botId?: string | null;
  goalCount?: number;
  error?: string | null;
}): BotDeskBoardUiState {
  const botId = (input.botId ?? '').trim();
  if (!botId) return 'missing-id';
  if (input.error?.trim()) return 'error';
  const count = input.goalCount ?? 0;
  if (count <= 0) return 'empty';
  return 'ready';
}

import { describe, expect, it } from 'vitest';
import { resolveBotDeskBoardState } from './bot-desk-board-state';

describe('bot-desk board state honesty', () => {
  it('missing-id ≠ empty ≠ ready ≠ error', () => {
    expect(resolveBotDeskBoardState({ botId: '', goalCount: 0 })).toBe('missing-id');
    expect(resolveBotDeskBoardState({ botId: '  ', goalCount: 3 })).toBe('missing-id');
    expect(resolveBotDeskBoardState({ botId: 'bot-1', goalCount: 0 })).toBe('empty');
    expect(resolveBotDeskBoardState({ botId: 'bot-1', goalCount: 2 })).toBe('ready');
    expect(
      resolveBotDeskBoardState({ botId: 'bot-1', goalCount: 2, error: '状态切换失败' }),
    ).toBe('error');
    expect(
      resolveBotDeskBoardState({ botId: 'bot-1', goalCount: 0, error: '请先填写目标，空目标不会创建' }),
    ).toBe('error');

    const closed = [
      resolveBotDeskBoardState({ botId: null, goalCount: 0 }),
      resolveBotDeskBoardState({ botId: 'x', goalCount: 0 }),
      resolveBotDeskBoardState({ botId: 'x', goalCount: 1 }),
      resolveBotDeskBoardState({ botId: 'x', goalCount: 1, error: 'x' }),
    ];
    expect(closed).toEqual(['missing-id', 'empty', 'ready', 'error']);
    expect(new Set(closed).size).toBe(4);
  });

  it('local board error is not an auth kind stand-in (401/403 stay on list shell)', () => {
    const err = resolveBotDeskBoardState({ botId: 'bot-1', error: '拆解失败' });
    expect(err).toBe('error');
    expect(err).not.toBe('missing-id');
    expect(err).not.toBe('empty');
  });
});
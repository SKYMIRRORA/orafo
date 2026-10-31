import { describe, expect, it } from 'vitest';
import {
  BOT_ADMIN_LIST_EMPTY_COPY,
  BOT_ADMIN_LIST_NOT_WIRED_COPY,
  BOT_ADMIN_LIST_WIRING,
  botAdminListStatusCopy,
  resolveBotAdminListState,
} from './bot-admin-list';

describe('bot-admin-list wiring', () => {
  it('production wiring is live against GET /bots (empty≠fail)', () => {
    expect(BOT_ADMIN_LIST_WIRING).toBe('live');
    expect(botAdminListStatusCopy('not-wired')).toBe(BOT_ADMIN_LIST_NOT_WIRED_COPY);
    expect(BOT_ADMIN_LIST_NOT_WIRED_COPY).toMatch(/尚未接线/);
    expect(BOT_ADMIN_LIST_EMPTY_COPY).toMatch(/不是读取失败/);
  });

  it('resolveBotAdminListState: not-wired wins over count / loading / error', () => {
    expect(
      resolveBotAdminListState({ wiring: 'not-wired', count: 3, loading: true, error: 'boom' }),
    ).toEqual({
      state: 'not-wired',
      title: '列表尚未接线',
      copy: BOT_ADMIN_LIST_NOT_WIRED_COPY,
      role: 'status',
    });
  });

  it('resolveBotAdminListState: distinguishes empty / loading / error when hypothetically live', () => {
    expect(resolveBotAdminListState({ wiring: 'live', count: 0 })).toEqual({
      state: 'empty',
      title: '暂无助手',
      copy: BOT_ADMIN_LIST_EMPTY_COPY,
      role: 'status',
    });
    expect(resolveBotAdminListState({ wiring: 'live', loading: true })).toEqual({
      state: 'loading',
      title: '正在读取助手…',
      copy: '正在读取管理队列。',
      role: 'status',
    });
    expect(
      resolveBotAdminListState({ wiring: 'live', error: '暂时失败' }),
    ).toEqual({
      state: 'error',
      title: '助手列表暂时读不出来',
      copy: '暂时失败',
      role: 'alert',
    });
    expect(resolveBotAdminListState({ wiring: 'live', count: 2 })).toBeNull();
  });
});
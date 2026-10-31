import { describe, expect, it } from 'vitest';
import {
  BOT_ADMIN_LIST_EMPTY_COPY,
  BOT_ADMIN_LIST_NOT_WIRED_COPY,
  BOT_ADMIN_LIST_WIRING,
  botAdminListStatusCopy,
  resolveBotAdminListState,
} from './bot-admin-list';

describe('bot-admin-list wiring', () => {
  it('stays not-wired (no fake list API / no empty-as-listed)', () => {
    expect(BOT_ADMIN_LIST_WIRING).toBe('not-wired');
    expect(botAdminListStatusCopy()).toBe(BOT_ADMIN_LIST_NOT_WIRED_COPY);
    expect(BOT_ADMIN_LIST_NOT_WIRED_COPY).toMatch(/尚未接线/);
    expect(BOT_ADMIN_LIST_NOT_WIRED_COPY).toMatch(/不是空队列/);
  });

  it('resolveBotAdminListState: not-wired wins over count / loading / error', () => {
    expect(
      resolveBotAdminListState({ count: 3, loading: true, error: 'boom' }),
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
      resolveBotAdminListState({ wiring: 'live', error: '网络失败' }),
    ).toEqual({
      state: 'error',
      title: '助手列表暂时读不出来',
      copy: '网络失败',
      role: 'alert',
    });
    expect(resolveBotAdminListState({ wiring: 'live', count: 2 })).toBeNull();
  });
});

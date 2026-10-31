import { describe, expect, it } from 'vitest';
import {
  BOT_ADMIN_LIST_EMPTY_COPY,
  BOT_ADMIN_LIST_NOT_WIRED_COPY,
  BOT_ADMIN_LIST_WIRING,
  botAdminListStatusCopy,
  resolveBotAdminListState,
} from './bot-admin-list';
import { BOTS_UX_COPY } from './bots-api';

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

  it('resolveBotAdminListState: empty ≠ loading ≠ error when live', () => {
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
    expect(resolveBotAdminListState({ wiring: 'live', error: '暂时失败', errorKind: 'other' })).toEqual({
      state: 'error',
      title: '助手列表暂时读不出来',
      copy: '暂时失败',
      role: 'alert',
    });
    expect(resolveBotAdminListState({ wiring: 'live', count: 2 })).toBeNull();
  });

  it('resolveBotAdminListState: 401 ≠ 403 ≠ soft error (data-* states)', () => {
    const unauth = resolveBotAdminListState({
      wiring: 'live',
      errorKind: 'unauthenticated',
    });
    const forbid = resolveBotAdminListState({
      wiring: 'live',
      errorKind: 'forbidden',
    });
    const soft = resolveBotAdminListState({
      wiring: 'live',
      errorKind: 'load_failed',
    });
    expect(unauth).toEqual({
      state: 'unauthenticated',
      title: BOTS_UX_COPY.notLoggedIn.title,
      copy: BOTS_UX_COPY.notLoggedIn.body,
      role: 'alert',
    });
    expect(forbid).toEqual({
      state: 'forbidden',
      title: BOTS_UX_COPY.forbidden.title,
      copy: BOTS_UX_COPY.forbidden.body,
      role: 'alert',
    });
    expect(soft?.state).toBe('error');
    expect(soft?.role).toBe('alert');
    expect(soft?.copy).toBe(BOTS_UX_COPY.loadFailed);

    const states = [unauth!.state, forbid!.state, soft!.state, 'empty', 'loading'] as const;
    expect(new Set(states).size).toBe(5);
    expect(unauth!.state).not.toBe(forbid!.state);
    expect(unauth!.state).not.toBe('empty');
    expect(forbid!.state).not.toBe('empty');
    expect(unauth!.copy).toMatch(/未登录|登录/);
    expect(forbid!.copy).toMatch(/不是未登录/);
  });

  it('loading wins over errorKind; errorKind wins over empty count', () => {
    expect(
      resolveBotAdminListState({
        wiring: 'live',
        loading: true,
        errorKind: 'unauthenticated',
        count: 0,
      })?.state,
    ).toBe('loading');
    expect(
      resolveBotAdminListState({
        wiring: 'live',
        errorKind: 'forbidden',
        count: 0,
      })?.state,
    ).toBe('forbidden');
  });
});
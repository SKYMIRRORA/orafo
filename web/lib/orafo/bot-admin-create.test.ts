import { describe, expect, it } from 'vitest';
import {
  BOT_ADMIN_CREATE_NOT_WIRED_COPY,
  BOT_ADMIN_CREATE_WIRING,
  botAdminCreateStatusCopy,
  botAdminCreateSubmitEnabled,
  botAdminCreateShouldPost,
  resolveBotAdminCreateState,
} from './bot-admin-create';

describe('bot-admin-create wiring', () => {
  it('production wiring is live; submit enabled only when live', () => {
    expect(BOT_ADMIN_CREATE_WIRING).toBe('live');
    expect(botAdminCreateSubmitEnabled()).toBe(true);
    expect(botAdminCreateSubmitEnabled('not-wired')).toBe(false);
    expect(botAdminCreateStatusCopy('not-wired')).toBe(BOT_ADMIN_CREATE_NOT_WIRED_COPY);
    expect(BOT_ADMIN_CREATE_NOT_WIRED_COPY).toMatch(/不会假装创建成功/);
  });

  it('resolveBotAdminCreateState: not-wired wins over filled name / loading / error', () => {
    expect(resolveBotAdminCreateState({ wiring: 'not-wired', name: '助手甲', loading: true, error: 'boom' })).toEqual({
      state: 'not-wired',
      canSubmit: false,
      copy: BOT_ADMIN_CREATE_NOT_WIRED_COPY,
    });
  });

  it('resolveBotAdminCreateState: distinguishes empty / loading / error when hypothetically live', () => {
    expect(resolveBotAdminCreateState({ wiring: 'live', name: '' })).toEqual({
      state: 'empty',
      canSubmit: false,
      copy: '请填写名称。',
    });
    expect(resolveBotAdminCreateState({ wiring: 'live', name: '甲', loading: true })).toEqual({
      state: 'loading',
      canSubmit: false,
      copy: '正在创建…',
    });
    expect(resolveBotAdminCreateState({ wiring: 'live', name: '甲', error: '暂时失败' })).toEqual({
      state: 'error',
      canSubmit: true,
      copy: '暂时失败',
    });
    expect(resolveBotAdminCreateState({ wiring: 'live', name: '甲' }).canSubmit).toBe(true);
    expect(botAdminCreateSubmitEnabled('live')).toBe(true);
  });

  it('botAdminCreateShouldPost blocks empty/not-wired/loading/inFlight; allows live filled', () => {
    expect(botAdminCreateShouldPost({ wiring: 'not-wired', name: '甲' })).toBe(false);
    expect(botAdminCreateShouldPost({ wiring: 'live', name: '' })).toBe(false);
    expect(botAdminCreateShouldPost({ wiring: 'live', name: '   ' })).toBe(false);
    expect(botAdminCreateShouldPost({ wiring: 'live', name: '甲', loading: true })).toBe(false);
    expect(botAdminCreateShouldPost({ wiring: 'live', name: '甲', inFlight: true })).toBe(false);
    expect(botAdminCreateShouldPost({ wiring: 'live', name: '甲', loading: true, inFlight: true })).toBe(false);
    expect(botAdminCreateShouldPost({ wiring: 'live', name: '甲' })).toBe(true);
  });
});
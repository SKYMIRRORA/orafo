import { describe, expect, it } from 'vitest';
import {
  BOT_ADMIN_CREATE_NOT_WIRED_COPY,
  BOT_ADMIN_CREATE_WIRING,
  botAdminCreateStatusCopy,
  botAdminCreateSubmitEnabled,
  resolveBotAdminCreateState,
} from './bot-admin-create';

describe('bot-admin-create wiring', () => {
  it('stays not-wired with submit disabled (no fake create API)', () => {
    expect(BOT_ADMIN_CREATE_WIRING).toBe('not-wired');
    expect(botAdminCreateSubmitEnabled()).toBe(false);
    expect(botAdminCreateStatusCopy()).toBe(BOT_ADMIN_CREATE_NOT_WIRED_COPY);
    expect(BOT_ADMIN_CREATE_NOT_WIRED_COPY).toMatch(/尚未接线/);
    expect(BOT_ADMIN_CREATE_NOT_WIRED_COPY).toMatch(/不会假装创建成功/);
  });

  it('resolveBotAdminCreateState: not-wired wins over filled name / loading / error', () => {
    expect(resolveBotAdminCreateState({ name: '助手甲', loading: true, error: 'boom' })).toEqual({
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
    expect(resolveBotAdminCreateState({ wiring: 'live', name: '甲', error: '网络失败' })).toEqual({
      state: 'error',
      canSubmit: true,
      copy: '网络失败',
    });
    expect(resolveBotAdminCreateState({ wiring: 'live', name: '甲' }).canSubmit).toBe(true);
    expect(botAdminCreateSubmitEnabled('live')).toBe(true);
  });
});

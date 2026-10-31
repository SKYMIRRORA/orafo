import { describe, expect, it } from 'vitest';
import {
  BOT_LOCAL_ASSISTANT_EMPTY_COPY,
  BOT_LOCAL_ASSISTANT_NOT_WIRED_COPY,
  BOT_LOCAL_ASSISTANT_WIRING,
  botLocalAssistantStatusCopy,
  resolveBotLocalAssistantState,
} from './bot-local-assistant';

describe('bot-local-assistant wiring', () => {
  it('stays not-wired (no fake PA hash entry / no fake openPersonal)', () => {
    expect(BOT_LOCAL_ASSISTANT_WIRING).toBe('not-wired');
    expect(botLocalAssistantStatusCopy()).toBe(BOT_LOCAL_ASSISTANT_NOT_WIRED_COPY);
    expect(BOT_LOCAL_ASSISTANT_NOT_WIRED_COPY).toMatch(/尚无 hash 深链入口/);
    expect(BOT_LOCAL_ASSISTANT_NOT_WIRED_COPY).toMatch(/小拍对话框/);
  });

  it('resolveBotLocalAssistantState: not-wired wins over ready / loading / error', () => {
    expect(
      resolveBotLocalAssistantState({ ready: true, loading: true, error: 'boom' }),
    ).toEqual({
      state: 'not-wired',
      title: '本机助手入口尚未接线',
      copy: BOT_LOCAL_ASSISTANT_NOT_WIRED_COPY,
      role: 'status',
    });
  });

  it('resolveBotLocalAssistantState: distinguishes empty / loading / error when hypothetically live', () => {
    expect(resolveBotLocalAssistantState({ wiring: 'live' })).toEqual({
      state: 'empty',
      title: '暂无本机助手会话',
      copy: BOT_LOCAL_ASSISTANT_EMPTY_COPY,
      role: 'status',
    });
    expect(resolveBotLocalAssistantState({ wiring: 'live', loading: true })).toEqual({
      state: 'loading',
      title: '正在打开本机助手…',
      copy: '正在打开个人助手对话。',
      role: 'status',
    });
    expect(
      resolveBotLocalAssistantState({ wiring: 'live', error: '网络失败' }),
    ).toEqual({
      state: 'error',
      title: '本机助手暂时打不开',
      copy: '网络失败',
      role: 'alert',
    });
    expect(resolveBotLocalAssistantState({ wiring: 'live', ready: true })).toBeNull();
  });
});

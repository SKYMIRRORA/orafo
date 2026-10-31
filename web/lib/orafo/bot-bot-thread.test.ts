import { describe, expect, it } from 'vitest';
import {
  BOT_BOT_THREAD_LABELS,
  bindThreadGoalId,
  botBotThreadLabel,
  createMockBotBotThread,
  isThreadGoalBound,
  summarizeBotBotThread,
  validateBotBotMessage,
  validateBotBotThread,
} from './bot-bot-thread';

const NOW = '2026-10-31T10:00:00.000Z';

describe('bot-bot-thread labels', () => {
  it('exposes Chinese product copy for section / honesty', () => {
    expect(BOT_BOT_THREAD_LABELS.sectionTitle).toBe('Bot ↔ Bot 线程');
    expect(BOT_BOT_THREAD_LABELS.unboundGoal).toBe('未绑定目标');
    expect(BOT_BOT_THREAD_LABELS.adminExpandHonesty).toMatch(/非真实|不代表已登录/);
    expect(botBotThreadLabel('mockBadge')).toBe('本地 mock');
    expect(botBotThreadLabel('collapsedHint')).toBe('默认收起摘要（终端用户）');
  });
});

describe('summarizeBotBotThread', () => {
  it('builds collapsed summary with peer, count, goal, last text', () => {
    const thread = createMockBotBotThread({
      ownerBotId: 'local-assistant',
      peerBotId: 'peer-helper',
      now: NOW,
    });
    const summary = summarizeBotBotThread(thread);
    expect(summary).toContain('peer-helper');
    expect(summary).toContain('3 条');
    expect(summary).toContain('未绑定目标');
    expect(summary).toMatch(/本地 mock/);
  });

  it('shows bound goal id when present', () => {
    const thread = createMockBotBotThread({
      ownerBotId: 'local-assistant',
      goalId: 'goal-abc',
      now: NOW,
      messages: [
        {
          id: 'm1',
          fromBotId: 'peer-helper',
          toBotId: 'local-assistant',
          text: '短消息',
          at: NOW,
        },
      ],
    });
    expect(isThreadGoalBound(thread)).toBe(true);
    expect(summarizeBotBotThread(thread)).toContain('已绑定目标 goal-abc');
  });
});

describe('bindThreadGoalId', () => {
  it('binds a known goalId and clears to honest unbound', () => {
    const base = createMockBotBotThread({
      ownerBotId: 'local-assistant',
      now: NOW,
    });
    const bound = bindThreadGoalId(base, {
      goalId: 'goal-1',
      knownGoalIds: ['goal-1', 'goal-2'],
      now: '2026-10-31T11:00:00.000Z',
    });
    expect(bound.goalId).toBe('goal-1');
    expect(isThreadGoalBound(bound)).toBe(true);
    expect(bound.updatedAt).toBe('2026-10-31T11:00:00.000Z');

    const cleared = bindThreadGoalId(bound, { goalId: null, now: '2026-10-31T12:00:00.000Z' });
    expect(cleared.goalId).toBeNull();
    expect(isThreadGoalBound(cleared)).toBe(false);
  });

  it('rejects unknown goalId (no silent fake bind)', () => {
    const base = createMockBotBotThread({
      ownerBotId: 'local-assistant',
      now: NOW,
    });
    expect(() =>
      bindThreadGoalId(base, { goalId: 'missing', knownGoalIds: ['goal-1'] }),
    ).toThrow(/不存在/);
  });
});

describe('mock message rules', () => {
  it('createMockBotBotThread returns typed from/to messages (no LLM claim)', () => {
    const thread = createMockBotBotThread({
      ownerBotId: 'local-assistant',
      peerBotId: 'research-bot',
      now: NOW,
    });
    expect(validateBotBotThread(thread)).toBe('');
    expect(thread.messages.length).toBe(3);
    for (const m of thread.messages) {
      expect(validateBotBotMessage(m)).toBe('');
      expect([thread.ownerBotId, thread.peerBotId]).toContain(m.fromBotId);
      expect([thread.ownerBotId, thread.peerBotId]).toContain(m.toBotId);
      expect(m.text).toMatch(/本地 mock/);
    }
  });

  it('rejects empty message text', () => {
    expect(
      validateBotBotMessage({
        id: 'x',
        fromBotId: 'a',
        toBotId: 'b',
        text: '  ',
        at: NOW,
      }),
    ).toMatch(/正文为空/);
  });
});

describe('unbound goal + empty adjacency honesty', () => {
  it('treats missing / empty / whitespace goalId as unbound', () => {
    expect(isThreadGoalBound({ goalId: null })).toBe(false);
    expect(isThreadGoalBound({ goalId: undefined })).toBe(false);
    expect(isThreadGoalBound({ goalId: '' })).toBe(false);
    expect(isThreadGoalBound({ goalId: '   ' })).toBe(false);
    expect(isThreadGoalBound({ goalId: 'goal-1' })).toBe(true);
  });

  it('createMockBotBotThread normalizes empty/whitespace goalId to null', () => {
    const empty = createMockBotBotThread({
      ownerBotId: 'local-assistant',
      goalId: '',
      now: NOW,
      messages: [],
    });
    expect(empty.goalId).toBeNull();
    expect(isThreadGoalBound(empty)).toBe(false);
    expect(summarizeBotBotThread(empty)).toContain('未绑定目标');

    const ws = createMockBotBotThread({
      ownerBotId: 'local-assistant',
      goalId: '  ',
      now: NOW,
      messages: [],
    });
    expect(ws.goalId).toBeNull();
    expect(isThreadGoalBound(ws)).toBe(false);
  });

  it('bind whitespace / empty clears to honest unbound (no half-bound)', () => {
    const bound = bindThreadGoalId(
      createMockBotBotThread({ ownerBotId: 'local-assistant', now: NOW, messages: [] }),
      { goalId: 'goal-1', knownGoalIds: ['goal-1'], now: NOW },
    );
    expect(bound.goalId).toBe('goal-1');
    const clearedWs = bindThreadGoalId(bound, { goalId: '   ', now: '2026-10-31T12:00:00.000Z' });
    expect(clearedWs.goalId).toBeNull();
    expect(isThreadGoalBound(clearedWs)).toBe(false);
    const clearedEmpty = bindThreadGoalId(bound, { goalId: '', now: '2026-10-31T12:30:00.000Z' });
    expect(clearedEmpty.goalId).toBeNull();
  });

  it('empty messages summarize without fake last-text success', () => {
    const thread = createMockBotBotThread({
      ownerBotId: 'local-assistant',
      now: NOW,
      messages: [],
    });
    const summary = summarizeBotBotThread(thread);
    expect(summary).toContain('0 条');
    expect(summary).toContain(BOT_BOT_THREAD_LABELS.summaryEmpty);
    expect(summary).toContain('未绑定目标');
  });

  it('createMock rejects empty ownerBotId', () => {
    expect(() => createMockBotBotThread({ ownerBotId: '  ', now: NOW })).toThrow(/ownerBotId/);
  });
});

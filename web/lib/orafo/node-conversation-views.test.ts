import { describe, expect, it } from 'vitest';
import type { NodeConversationDetail, NodeConversationTurn } from './node-conversation-history';
import { buildChatView, buildTrajectoryView } from './node-conversation-views';

function turn(partial: Partial<NodeConversationTurn> & Pick<NodeConversationTurn, 'id' | 'kind' | 'createdAt'>): NodeConversationTurn {
  return {
    instruction: '',
    instructionSource: 'user',
    ...partial,
  } as NodeConversationTurn;
}

describe('node-conversation-views', () => {
  it('buildChatView flattens messages with stable keys', () => {
    const detail = {
      id: 'c1',
      turns: [
        turn({
          id: 't1',
          kind: 'run',
          createdAt: '2026-01-01T00:00:00.000Z',
          runId: 'r1',
          instruction: 'hello',
          run: { id: 'r1', state: 'succeeded', result: { text: JSON.stringify({ reply: 'world' }) } } as NodeConversationTurn['run'],
        }),
      ],
    } as unknown as NodeConversationDetail;
    const chat = buildChatView(detail);
    expect(chat.every(item => item.key.startsWith('message:'))).toBe(true);
    expect(chat.some(item => item.message.role === 'user' && item.message.text.includes('hello'))).toBe(true);
  });

  it('buildTrajectoryView maps run/notice/legacy with (kind,id) keys', () => {
    const turns: NodeConversationTurn[] = [
      turn({
        id: 't-run',
        kind: 'run',
        createdAt: '2026-01-01T00:00:00.000Z',
        runId: 'r1',
        instruction: '写一场戏',
        run: { id: 'r1', state: 'succeeded', result: { text: JSON.stringify({ reply: '完成' }) } } as NodeConversationTurn['run'],
      }),
      turn({
        id: 't-notice',
        kind: 'client_notice',
        createdAt: '2026-01-01T00:01:00.000Z',
        notice: { kind: 'general_prerequisite', text: '本地规则提示', issues: [] },
      }),
      turn({
        id: 't-legacy',
        kind: 'legacy',
        createdAt: '2026-01-01T00:02:00.000Z',
        legacy: { messages: [{ role: 'user', text: '旧话' }], author: 'unknown', sourceEntityId: 'e1', sourceRevision: 1, legacyTopicId: 'lt1' },
      }),
    ];
    const rows = buildTrajectoryView(turns);
    expect(rows.map(r => r.key)).toEqual(['run:t-run', 'notice:t-notice', 'legacy:t-legacy']);
    expect(rows[0]?.statusLabel).toBe('已完成');
    expect(rows[0]?.runId).toBe('r1');
    expect(rows[1]?.statusLabel).toBe('提示');
    expect(rows[2]?.statusLabel).toBe('旧版');
  });
});

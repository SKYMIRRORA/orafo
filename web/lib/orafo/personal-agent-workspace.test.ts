import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { PersonalAgentRuntimeClient, type PersonalRuntimeSnapshot } from '@/lib/orafo/personal-agent-runtime';
import type { PersonalAgentRuntimeController } from '@/lib/orafo/use-personal-agent-runtime';
import { PersonalAgentWorkspace } from '@/components/assistant/personal-agent-workspace';

function page(patch: Partial<PersonalRuntimeSnapshot>, member = false, extras: Record<string, unknown> = {}) {
  const client = new PersonalAgentRuntimeClient('history-render', { request: async () => ({}) as never }, { storage: null });
  const controller: PersonalAgentRuntimeController = {
    ...client.getSnapshot(), loading: false, ...patch,
    initialize: client.initialize, openConversation: client.openConversation, newConversation: client.newConversation, send: client.send,
    refresh: client.refresh, controlRun: client.controlRun, reviewProposal: client.reviewProposal,
    loadEvents: client.loadEvents, setPolling: client.setPolling,
    searchConversations: client.searchConversations, refreshConversations: client.refreshConversations, loadMoreConversations: client.loadMoreConversations, loadOlderTurns: client.loadOlderTurns,
    reportReadThrough: client.reportReadThrough,
    deleteConversation: client.deleteConversation, forkConversation: client.forkConversation,
  };
  return renderToStaticMarkup(createElement(PersonalAgentWorkspace, { controller, projects: [], ...(member ? { name: '苏言', member: { personaId: 'episode_writer', title: '分集编剧' } } : {}), ...extras }));
}

describe('personal history controls', () => {
  it('presents member identity and member history without personal-memory controls', () => {
    const html = page({}, true);
    expect(html).toContain('苏言的对话工作区');
    expect(html).toContain('搜索成员对话全文');
    expect(html).toContain('给苏言的请求');
    expect(html).toContain('新建成员对话');
    expect(html).not.toContain('使用个人记忆');
    expect(html).not.toContain('小拍个人智能体');
    expect(html).not.toContain('一起把想法做成作品');
  });
  it('offers explicit server search and GET pagination without a model action', () => {
    const html = page({ nextConversationsCursor: 'list-page', olderTurnsCursor: 'turn-page' });
    expect(html).toContain('加载更多对话'); expect(html).toContain('查看更早记录');
    expect(html).toContain('aria-label="搜索个人对话全文"');
    expect(html).toContain('搜索本人可读历史的原话和已保存回复');
    expect(html).not.toContain('仅筛选已载入的对话标题');
  });

  it('disables each pagination action while its own page is in flight', () => {
    const html = page({ nextConversationsCursor: 'list-page', olderTurnsCursor: 'turn-page', loadingMoreConversations: true, loadingOlderTurns: true });
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*><span>正在读取更多对话…/);
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>正在读取更早记录…/);
  });

  it('does not offer a stale cursor again after expiry and presents explicit fresh-read actions', () => {
    const html = page({ nextConversationsCursor: 'expired-list', olderTurnsCursor: 'expired-turns', conversationsCursorExpired: true, turnsCursorExpired: true, conversationsError: '列表范围已过期', olderTurnsError: '历史范围已过期' });
    expect(html).not.toContain('加载更多对话'); expect(html).not.toContain('查看更早记录');
    expect(html).toContain('重新读取对话列表'); expect(html).toContain('重新读取历史范围');
    expect(html).toContain('列表范围已过期'); expect(html).toContain('历史范围已过期');
  });

  it('offers explicit reinitialization after access loss while keeping draft input available', () => {
    const html = page({ accessRevoked: true, error: '当前登录或访问权限已失效。' });
    expect(html).toContain('登录后重新读取');
    expect(html).toMatch(/<button[^>]*aria-label="发送给个人智能体"[^>]*disabled=""/);
    expect(html).toContain('aria-label="给个人智能体的请求"');
    expect(html).toMatch(/type="search" disabled="" aria-label="搜索个人对话全文"/);
    expect(html).not.toContain('你的对话会保存在这里。');
  });

  it('offers delete confirm and fork from a completed turn only on personal path', () => {
    const turn = {
      id: '22222222-2222-4222-8222-222222222222',
      text: '讨论一个创作想法',
      run: { id: '33333333-3333-4333-8333-333333333333', state: 'succeeded', planRevision: 1, scope: {}, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' },
      createdAt: '2026-10-18T00:00:00Z',
      historyOrder: '1',
      proposals: [],
    };
    const html = page({
      conversations: [{ id: '11111111-1111-4111-8111-111111111111', title: '创作想法', revision: 2, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' }],
      currentConversationId: '11111111-1111-4111-8111-111111111111',
      detail: {
        conversation: { id: '11111111-1111-4111-8111-111111111111', title: '创作想法', revision: 2, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' },
        turns: [turn as never],
      },
    });
    expect(html).toContain('删除对话');
    expect(html).toContain('从此处另开对话');
    expect(html).not.toContain('确认删除这段个人对话');
  });

  it('hides personal delete and fork controls in member preview', () => {
    const turn = {
      id: '22222222-2222-4222-8222-222222222222',
      text: '讨论一个创作想法',
      run: {
        id: '33333333-3333-4333-8333-333333333333', state: 'succeeded', planRevision: 1, scope: {}, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z',
        personalAgent: { useMemories: false, profileRevision: 0, memoryRevisions: {}, memberPersonaId: 'episode_writer', memberDefinitionRef: { kind: 'definition', id: 'episode_writer', revision: 1, digest: 'a'.repeat(64) }, memberPolicy: { toolIds: ['web.search'], maxSteps: 2 } },
      },
      createdAt: '2026-10-18T00:00:00Z',
      historyOrder: '1',
      proposals: [],
    };
    const html = page({
      conversations: [{ id: '11111111-1111-4111-8111-111111111111', title: '成员对话', revision: 1, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z', personaId: 'episode_writer' }],
      currentConversationId: '11111111-1111-4111-8111-111111111111',
      detail: {
        conversation: { id: '11111111-1111-4111-8111-111111111111', title: '成员对话', revision: 1, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z', personaId: 'episode_writer' },
        turns: [turn as never],
      },
    }, true);
    expect(html).not.toContain('删除对话');
    expect(html).not.toContain('从此处另开对话');
  });

  it('offers soft jump to last-read tip without claiming hard-scroll sync', () => {
    const turn = {
      id: '22222222-2222-4222-8222-222222222222',
      text: 'hello',
      run: { id: '33333333-3333-4333-8333-333333333333', state: 'succeeded', planRevision: 1, scope: {}, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' },
      createdAt: '2026-10-18T00:00:00Z',
      historyOrder: '3',
      proposals: [],
    };
    const html = page({
      conversations: [{ id: '11111111-1111-4111-8111-111111111111', title: 't', revision: 1, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' }],
      currentConversationId: '11111111-1111-4111-8111-111111111111',
      detail: {
        conversation: { id: '11111111-1111-4111-8111-111111111111', title: 't', revision: 1, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' },
        turns: [turn as never],
      },
      readTip: { lastReadSeq: 3, deviceId: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb', updatedAt: '2026-10-18T00:00:00Z' },
      readState: null,
    });
    expect(html).toContain('上次读到序号 3');
    // Batch K: tip-ahead + turn resolvable → when-present honesty (auto path armed; soft jump CTA remains).
    expect(html).toContain('data-sync="hard-scroll-when-present"');
    expect(html).toContain('data-hard-scroll-status="armed"');
    expect(html).toContain('目标在页内时自动滚到该轮');
    expect(html).toContain('跳到该序号');
    expect(html).toContain('data-turn-id="22222222-2222-4222-8222-222222222222"');
    expect(html).not.toContain('硬滚动同步已完成');
    expect(html).not.toContain('仅软跳提示，非硬同步；自动硬滚动未就绪');
    // Batch N: unconditional umbrella honesty on tip-ahead path.
    expect(html).toContain('data-unconditional-hard-sync="armed"');
    expect(html).toContain('data-unconditional-path="tip-ahead"');
    expect(html).toContain('data-unconditional-sync="unconditional-hard-sync"');
    expect(html).toContain('无条件');
    expect(html).toContain('不宣称跨设备/主台同步');
  });

  it('marks awaiting honesty when tip turn is not in the loaded page (Batch K)', () => {
    const turn = {
      id: '22222222-2222-4222-8222-222222222222',
      text: 'hello',
      run: { id: '33333333-3333-4333-8333-333333333333', state: 'succeeded', planRevision: 1, scope: {}, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' },
      createdAt: '2026-10-18T00:00:00Z',
      historyOrder: '1',
      proposals: [],
    };
    const html = page({
      conversations: [{ id: '11111111-1111-4111-8111-111111111111', title: 't', revision: 1, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' }],
      currentConversationId: '11111111-1111-4111-8111-111111111111',
      detail: {
        conversation: { id: '11111111-1111-4111-8111-111111111111', title: 't', revision: 1, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' },
        turns: [turn as never],
      },
      readTip: { lastReadSeq: 9, deviceId: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb', updatedAt: '2026-10-18T00:00:00Z' },
      readState: { conversationId: '11111111-1111-4111-8111-111111111111', deviceId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', anchorItemId: turn.id, relativeOffset: 0, lastReadSeq: 1, revision: 1, updatedAt: '2026-10-18T00:00:00Z' },
    });
    expect(html).toContain('上次读到序号 9');
    expect(html).toContain('data-sync="hard-scroll-awaiting-element"');
    expect(html).toContain('目标轮次不在当前页');
    expect(html).toContain('跳到该序号');
    expect(html).not.toContain('硬滚动同步已完成');
  });

  it('shows relativeOffset restore honesty when tip is not ahead (Batch L)', () => {
    const turn = {
      id: '22222222-2222-4222-8222-222222222222',
      text: 'hello',
      run: { id: '33333333-3333-4333-8333-333333333333', state: 'succeeded', planRevision: 1, scope: {}, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' },
      createdAt: '2026-10-18T00:00:00Z',
      historyOrder: '3',
      proposals: [],
    };
    const html = page({
      conversations: [{ id: '11111111-1111-4111-8111-111111111111', title: 't', revision: 1, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' }],
      currentConversationId: '11111111-1111-4111-8111-111111111111',
      detail: {
        conversation: { id: '11111111-1111-4111-8111-111111111111', title: 't', revision: 1, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' },
        turns: [turn as never],
      },
      readTip: { lastReadSeq: 3, deviceId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', updatedAt: '2026-10-18T00:00:00Z' },
      readState: { conversationId: '11111111-1111-4111-8111-111111111111', deviceId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', anchorItemId: turn.id, relativeOffset: 0.35, lastReadSeq: 3, revision: 1, updatedAt: '2026-10-18T00:00:00Z' },
    });
    expect(html).toContain('data-sync="relative-offset-restore"');
    expect(html).toContain('data-relative-offset-restore="armed"');
    expect(html).toContain('relativeOffset');
    expect(html).toContain('非无条件全量硬同步');
    expect(html).not.toContain('硬滚动同步已完成');
    expect(html).not.toContain('data-sync="hard-scroll-when-present"');
    // Batch N: unconditional umbrella honesty on relative-offset path.
    expect(html).toContain('data-unconditional-hard-sync="armed"');
    expect(html).toContain('data-unconditional-path="relative-offset"');
    expect(html).toContain('data-unconditional-sync="unconditional-hard-sync"');
    expect(html).toContain('relativeOffset 路径');
  });

  it('marks relativeOffset restore awaiting when anchor turn is not loaded (Batch L)', () => {
    const turn = {
      id: '22222222-2222-4222-8222-222222222222',
      text: 'hello',
      run: { id: '33333333-3333-4333-8333-333333333333', state: 'succeeded', planRevision: 1, scope: {}, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' },
      createdAt: '2026-10-18T00:00:00Z',
      historyOrder: '1',
      proposals: [],
    };
    const missingAnchor = '44444444-4444-4444-8444-444444444444';
    const html = page({
      conversations: [{ id: '11111111-1111-4111-8111-111111111111', title: 't', revision: 1, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' }],
      currentConversationId: '11111111-1111-4111-8111-111111111111',
      detail: {
        conversation: { id: '11111111-1111-4111-8111-111111111111', title: 't', revision: 1, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' },
        turns: [turn as never],
      },
      readTip: { lastReadSeq: 1, deviceId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', updatedAt: '2026-10-18T00:00:00Z' },
      readState: { conversationId: '11111111-1111-4111-8111-111111111111', deviceId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', anchorItemId: missingAnchor, relativeOffset: 0.2, lastReadSeq: 1, revision: 1, updatedAt: '2026-10-18T00:00:00Z' },
    });
    expect(html).toContain('data-sync="relative-offset-awaiting-element"');
    expect(html).toContain('锚点轮次不在当前页');
    expect(html).not.toContain('硬滚动同步已完成');
  });

  it('shows unconditional hard-sync awaiting honesty when tip turn missing (Batch N)', () => {
    const turn = {
      id: '22222222-2222-4222-8222-222222222222',
      text: 'hello',
      run: { id: '33333333-3333-4333-8333-333333333333', state: 'succeeded', planRevision: 1, scope: {}, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' },
      createdAt: '2026-10-18T00:00:00Z',
      historyOrder: '1',
      proposals: [],
    };
    const html = page({
      conversations: [{ id: '11111111-1111-4111-8111-111111111111', title: 't', revision: 1, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' }],
      currentConversationId: '11111111-1111-4111-8111-111111111111',
      detail: {
        conversation: { id: '11111111-1111-4111-8111-111111111111', title: 't', revision: 1, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' },
        turns: [turn as never],
      },
      readTip: { lastReadSeq: 9, deviceId: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb', updatedAt: '2026-10-18T00:00:00Z' },
      readState: { conversationId: '11111111-1111-4111-8111-111111111111', deviceId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', anchorItemId: turn.id, relativeOffset: 0, lastReadSeq: 1, revision: 1, updatedAt: '2026-10-18T00:00:00Z' },
    });
    expect(html).toContain('data-unconditional-hard-sync="awaiting"');
    expect(html).toContain('data-unconditional-path="tip-ahead"');
    expect(html).toContain('data-unconditional-sync="unconditional-hard-sync-awaiting"');
    expect(html).toContain('DOM 缺失时不假滚');
    expect(html).not.toContain('跨设备/主台同步完成');
  });

  it('ignores miswired personal settings under member preview', () => {
    const html = page({}, true, { onSettings: () => undefined });
    expect(html).not.toContain('个人资料与记忆');
    expect(html).not.toContain('使用个人记忆');
  });
});

describe('personal agent workspace continuous scroll-persist honesty (Batch P)', () => {
  it('exposes continuous-scroll-persist empty data attr on thread (default)', () => {
    const turn = {
      id: '22222222-2222-4222-8222-222222222222',
      text: 'hello',
      run: { id: '33333333-3333-4333-8333-333333333333', state: 'succeeded', planRevision: 1, scope: {}, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' },
      createdAt: '2026-10-18T00:00:00Z',
      historyOrder: '3',
      proposals: [],
    };
    const html = page({
      conversations: [{ id: '11111111-1111-4111-8111-111111111111', title: 't', revision: 1, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' }],
      currentConversationId: '11111111-1111-4111-8111-111111111111',
      detail: {
        conversation: { id: '11111111-1111-4111-8111-111111111111', title: 't', revision: 1, createdAt: '2026-10-18T00:00:00Z', updatedAt: '2026-10-18T00:00:00Z' },
        turns: [turn as never],
      },
      readTip: { lastReadSeq: 3, deviceId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', updatedAt: '2026-10-18T00:00:00Z' },
      readState: { conversationId: '11111111-1111-4111-8111-111111111111', deviceId: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', anchorItemId: turn.id, relativeOffset: 0.35, lastReadSeq: 3, revision: 1, updatedAt: '2026-10-18T00:00:00Z' },
    });
    expect(html).toContain('data-continuous-scroll-persist="continuous-scroll-persist-empty"');
    // Batch P does not claim cross-device / DeletionMarker cron complete
    expect(html).not.toContain('data-continuous-scroll-persist="continuous-scroll-persist-applied"');
  });
});

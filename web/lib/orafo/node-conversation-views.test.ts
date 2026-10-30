import { describe, expect, it } from 'vitest';
import type { NodeConversationDetail, NodeConversationTurn } from './node-conversation-history';
import { buildChatView, buildTrajectoryView, filterTrajectoryView, trajectoryFilterOptions, trajectoryFocusKey, trajectoryFocusPresent, trajectoryFocusState, trajectoryFocusVisible, trajectoryKeyForRun } from './node-conversation-views';

function turn(partial: Partial<NodeConversationTurn> & Pick<NodeConversationTurn, 'id' | 'kind' | 'createdAt'>): NodeConversationTurn {
  return {
    instruction: '',
    instructionSource: 'submitted',
    conversationId: 'c1',
    historyOrder: partial.id,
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
        instruction: '写一镜',
        run: { id: 'r1', state: 'succeeded', result: { text: JSON.stringify({ reply: '成了' }) } } as NodeConversationTurn['run'],
      }),
      turn({
        id: 't-notice',
        kind: 'client_notice',
        createdAt: '2026-01-01T00:01:00.000Z',
        notice: { kind: 'general_prerequisite', text: '先补资料', issues: [] },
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

  it('buildTrajectoryView expands step/tool/io children with latency and modality', () => {
    const turns: NodeConversationTurn[] = [
      turn({
        id: 't-deep',
        kind: 'run',
        createdAt: '2026-01-01T00:00:00.000Z',
        conversationId: 'thread-a',
        runId: 'run-deep',
        instruction: '生成一张参考图',
        run: {
          id: 'run-deep',
          state: 'succeeded',
          step: 2,
          modality: 'image',
          goal: '参考图',
          scope: { projectId: 'p1', branchId: 'b1', objectIds: ['node-9'] },
          createdAt: '2026-01-01T00:00:00.000Z',
          updatedAt: '2026-01-01T00:00:02.500Z',
          result: {
            text: JSON.stringify({ reply: '已生成' }),
            artifactRefs: ['asset:img-1'],
            execution: {
              schemaVersion: 1,
              operationId: 'op-1',
              modality: 'image',
              providerModel: 'demo-model',
              providerAdapter: 'demo-adapter',
              dispatchState: 'attempted',
            },
          },
        } as NodeConversationTurn['run'],
      }),
    ];
    const [row] = buildTrajectoryView(turns);
    expect(row?.modalityLabel).toBe('图片');
    expect(row?.latencyLabel).toBe('2.5 s');
    expect(row?.nodeId).toBe('node-9');
    expect(row?.children.map(child => child.kind)).toEqual(expect.arrayContaining(['step', 'execution', 'io', 'tool']));
    expect(row?.children.some(child => child.title.includes('执行步骤 2'))).toBe(true);
    expect(row?.children.some(child => child.title === '产物 1 项')).toBe(true);
    expect(trajectoryKeyForRun([row!], 'run-deep')).toBe('run:t-deep');
  });

  it('filterTrajectoryView composes client-side filters without a new event store', () => {
    const rows = buildTrajectoryView([
      turn({
        id: 'ok',
        kind: 'run',
        createdAt: '2026-01-01T00:00:00.000Z',
        conversationId: 't1',
        runId: 'r-ok',
        instruction: '文本任务',
        run: { id: 'r-ok', state: 'succeeded', modality: 'text', scope: { projectId: 'p', objectIds: ['n1'] }, createdAt: '2026-01-01T00:00:00.000Z', updatedAt: '2026-01-01T00:00:01.000Z', result: { text: JSON.stringify({ reply: '好' }) } } as NodeConversationTurn['run'],
      }),
      turn({
        id: 'bad',
        kind: 'run',
        createdAt: '2026-01-01T00:01:00.000Z',
        conversationId: 't1',
        runId: 'r-bad',
        instruction: '图片任务',
        run: { id: 'r-bad', state: 'failed', modality: 'image', reason: '超时', scope: { projectId: 'p', objectIds: ['n2'] }, createdAt: '2026-01-01T00:01:00.000Z', updatedAt: '2026-01-01T00:01:03.000Z' } as NodeConversationTurn['run'],
      }),
      turn({
        id: 'note',
        kind: 'client_notice',
        createdAt: '2026-01-01T00:02:00.000Z',
        notice: { kind: 'general_prerequisite', text: '提示一下', issues: ['缺资料'] },
      }),
    ]);
    expect(filterTrajectoryView(rows, { state: 'failed' }).map(r => r.id)).toEqual(['bad']);
    expect(filterTrajectoryView(rows, { modality: 'image' }).map(r => r.id)).toEqual(['bad']);
    expect(filterTrajectoryView(rows, { kind: 'notice' }).map(r => r.id)).toEqual(['note']);
    expect(filterTrajectoryView(rows, { nodeId: 'n1' }).map(r => r.id)).toEqual(['ok']);
    expect(filterTrajectoryView(rows, { query: '超时' }).map(r => r.id)).toEqual(['bad']);
    const options = trajectoryFilterOptions(rows);
    expect(options.states).toEqual(expect.arrayContaining(['succeeded', 'failed']));
    expect(options.modalities).toEqual(expect.arrayContaining(['text', 'image']));
  });

  it('empty trajectory stays empty under filters and options', () => {
    expect(buildTrajectoryView(null)).toEqual([]);
    expect(buildTrajectoryView([])).toEqual([]);
    expect(filterTrajectoryView(null, { state: 'failed' })).toEqual([]);
    expect(filterTrajectoryView([], { query: 'x' })).toEqual([]);
    expect(trajectoryFilterOptions(null)).toEqual({ states: [], modalities: [], kinds: [], threads: [], nodes: [] });
    expect(trajectoryFilterOptions([])).toEqual({ states: [], modalities: [], kinds: [], threads: [], nodes: [] });
    expect(trajectoryKeyForRun([], 'missing')).toBeNull();
    expect(trajectoryFocusState([], [], 'missing-run')).toBe('missing');
    expect(trajectoryFocusState([], [], null)).toBe('none');
  });

  it('multi-node filters isolate rows and report focus filtered/visible', () => {
    const rows = buildTrajectoryView([
      turn({
        id: 'n1',
        kind: 'run',
        createdAt: '2026-01-01T00:00:00.000Z',
        conversationId: 'thread-a',
        runId: 'run-n1',
        instruction: '节点一',
        run: { id: 'run-n1', state: 'succeeded', modality: 'text', scope: { projectId: 'p', objectIds: ['node-a'] }, createdAt: '2026-01-01T00:00:00.000Z', updatedAt: '2026-01-01T00:00:01.000Z', result: { text: JSON.stringify({ reply: 'a' }) } } as NodeConversationTurn['run'],
      }),
      turn({
        id: 'n2',
        kind: 'run',
        createdAt: '2026-01-01T00:01:00.000Z',
        conversationId: 'thread-b',
        runId: 'run-n2',
        instruction: '节点二',
        run: { id: 'run-n2', state: 'running', modality: 'image', scope: { projectId: 'p', objectIds: ['node-b'] }, createdAt: '2026-01-01T00:01:00.000Z', updatedAt: '2026-01-01T00:01:01.000Z' } as NodeConversationTurn['run'],
      }),
    ]);
    const options = trajectoryFilterOptions(rows);
    expect(options.nodes.sort()).toEqual(['node-a', 'node-b']);
    expect(options.threads.sort()).toEqual(['thread-a', 'thread-b']);
    const onlyA = filterTrajectoryView(rows, { nodeId: 'node-a' });
    expect(onlyA.map(row => row.runId)).toEqual(['run-n1']);
    expect(filterTrajectoryView(rows, { nodeId: 'node-b', threadId: 'thread-a' })).toEqual([]);
    expect(trajectoryFocusState(rows, onlyA, 'run-n2')).toBe('filtered');
    expect(trajectoryFocusState(rows, onlyA, 'run-n1')).toBe('visible');
    expect(trajectoryFocusState(rows, onlyA, 'run-gone')).toBe('missing');
  });

  it('trajectory focus state-machine: key/present/visible and filter clear restores visible (ED3)', () => {
    expect(trajectoryFocusKey(null)).toBeNull();
    expect(trajectoryFocusKey(undefined)).toBeNull();
    expect(trajectoryFocusKey('')).toBeNull();
    expect(trajectoryFocusKey('run-a')).toBe('focus-run:run-a');

    const rows = buildTrajectoryView([
      turn({
        id: 'f1',
        kind: 'run',
        createdAt: '2026-01-01T00:00:00.000Z',
        conversationId: 'thread-f',
        runId: 'run-focus',
        instruction: '聚焦项',
        run: { id: 'run-focus', state: 'succeeded', modality: 'text', scope: { projectId: 'p', objectIds: ['node-f'] }, createdAt: '2026-01-01T00:00:00.000Z', updatedAt: '2026-01-01T00:00:01.000Z', result: { text: JSON.stringify({ reply: 'ok' }) } } as NodeConversationTurn['run'],
      }),
      turn({
        id: 'f2',
        kind: 'run',
        createdAt: '2026-01-01T00:01:00.000Z',
        conversationId: 'thread-f',
        runId: 'run-other',
        instruction: '其它',
        run: { id: 'run-other', state: 'failed', modality: 'image', scope: { projectId: 'p', objectIds: ['node-g'] }, createdAt: '2026-01-01T00:01:00.000Z', updatedAt: '2026-01-01T00:01:01.000Z' } as NodeConversationTurn['run'],
      }),
    ]);
    expect(trajectoryFocusPresent(rows, 'run-focus')).toBe(true);
    expect(trajectoryFocusPresent(rows, 'run-gone')).toBe(false);
    expect(trajectoryFocusPresent(null, 'run-focus')).toBe(false);
    expect(trajectoryKeyForRun(rows, 'run-focus')).toBe(rows[0].key);

    const filteredAway = filterTrajectoryView(rows, { modality: 'image' });
    expect(trajectoryFocusVisible(rows, filteredAway, 'run-focus')).toBe(false);
    expect(trajectoryFocusState(rows, filteredAway, 'run-focus')).toBe('filtered');
    expect(trajectoryFocusState(rows, filteredAway, 'run-other')).toBe('visible');
    expect(trajectoryFocusState(rows, filteredAway, null)).toBe('none');
    expect(trajectoryFocusState(rows, filteredAway, '')).toBe('none');

    const cleared = filterTrajectoryView(rows, {});
    expect(trajectoryFocusState(rows, cleared, 'run-focus')).toBe('visible');
    expect(trajectoryFocusVisible(rows, cleared, 'run-focus')).toBe(true);
    expect(trajectoryFocusVisible(rows, cleared, null)).toBe(false);

    expect(trajectoryFocusState([], [], 'run-focus')).toBe('missing');
    expect(trajectoryFocusState(null, null, 'run-focus')).toBe('missing');
  });

});

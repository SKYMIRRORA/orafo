import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  TrajectoryEventAssembler,
  assembleTrajectoryChildren,
  buildViewNode,
  eventsFromSseData,
  mergeTrajectoryEvents,
  parseSseBlocks,
  parseTrajectoryAttempts,
  parseTrajectoryEvents,
  assemblePersonalTrajectoryChildren,
  subscribeRunEvents,
  type EventDefinition,
} from './node-trajectory-harness';
import { buildTrajectoryView } from './node-conversation-views';
import type { NodeConversationTurn } from './node-conversation-history';

describe('node-trajectory-harness', () => {
  it('matches by stable (kind,id) and updates in place', () => {
    const def: EventDefinition<{ id: string; title: string; summary: string }> = {
      kind: 'tool',
      idOf: item => item.id,
      start: item => ({ title: item.title, summary: item.summary, status: 'pending', statusLabel: '进行中', source: 'attempt' }),
      update: (prev, item) => ({ ...prev, title: item.title, summary: item.summary, status: 'succeeded', statusLabel: '已完成', source: 'attempt' }),
    };
    const assembler = new TrajectoryEventAssembler();
    assembler.apply(def, [{ id: 'canvas.project.read', title: '读取项目', summary: 'start' }]);
    assembler.apply(def, [{ id: 'canvas.project.read', title: '读取项目要求', summary: 'done' }]);
    const nodes = assembler.buildViewNodes();
    expect(nodes).toHaveLength(1);
    expect(nodes[0]?.key).toBe('tool:canvas.project.read');
    expect(nodes[0]?.title).toBe('读取项目要求');
    expect(nodes[0]?.status).toBe('succeeded');
    expect(buildViewNode({ kind: 'tool', id: 'x', title: 't', summary: 's', source: 'turn', order: 0 }).key).toBe('tool:x');
  });

  it('folds canvasToolProgress into named tool rows with outcome', () => {
    const children = assembleTrajectoryChildren({
      turn: { turnId: 't1', step: 2, state: 'succeeded', stateLabel: '已完成', instruction: '改镜头', reply: '好了' },
      run: {
        canvasToolProgress: {
          calls: [
            { step: 1, name: 'canvas.project.read', label: '读取项目要求', outcome: 'succeeded' },
            { step: 2, name: 'canvas.object.propose', label: '准备当前节点修改', outcome: 'denied' },
          ],
          completedSteps: 2,
          visionAvailable: false,
        },
      },
    });
    expect(children.some(child => child.kind === 'step' && child.title.includes('2'))).toBe(true);
    const tools = children.filter(child => child.kind === 'tool' && child.key.includes('canvas.'));
    expect(tools.map(child => child.title)).toEqual(['读取项目要求', '准备当前节点修改']);
    expect(tools[1]?.status).toBe('denied');
    expect(tools[1]?.statusLabel).toBe('未通过');
  });

  it('folds attempts and events when canvasToolProgress is absent', () => {
    const attempts = parseTrajectoryAttempts({
      attempts: [{
        operationId: 'op-1',
        runId: 'r1',
        step: 1,
        status: 'succeeded',
        result: {
          toolCalls: [{ id: 'tc1', type: 'function', function: { name: 'project_list' } }],
          toolMessages: [{ role: 'tool', tool_call_id: 'tc1', content: '{"ok":true}' }],
        },
      }],
    });
    const events = parseTrajectoryEvents({
      events: [
        { eventId: 'e1', eventType: 'tool.started', runId: 'r1', seq: 1, occurredAt: '2026-01-01T00:00:00.000Z', payload: { toolName: 'project_list' } },
        { eventId: 'e2', eventType: 'tool.completed', runId: 'r1', seq: 2, occurredAt: '2026-01-01T00:00:01.000Z', payload: { toolName: 'project_list' } },
      ],
    });
    const children = assembleTrajectoryChildren({
      turn: { turnId: 't-personal', step: 1, state: 'succeeded', stateLabel: '已完成' },
      attempts,
      events,
    });
    expect(children.some(child => child.kind === 'attempt')).toBe(true);
    expect(children.some(child => child.kind === 'tool' && child.title.includes('project'))).toBe(true);
    expect(children.some(child => child.kind === 'event' && child.title.includes('project_list'))).toBe(true);
  });

  it('buildTrajectoryView enrichment merges attempt tools without dropping field children', () => {
    const turn = {
      id: 't-enrich',
      conversationId: 'c1',
      historyOrder: 't-enrich',
      kind: 'run',
      instruction: '做一个镜头',
      instructionSource: 'submitted',
      createdAt: '2026-01-01T00:00:00.000Z',
      runId: 'run-enrich',
      run: {
        id: 'run-enrich',
        state: 'succeeded',
        step: 1,
        modality: 'text',
        goal: '镜头',
        planRevision: 1,
        scope: { projectId: 'p', branchId: 'b', objectIds: ['n1'] },
        createdAt: '2026-01-01T00:00:00.000Z',
        updatedAt: '2026-01-01T00:00:01.200Z',
        result: { text: JSON.stringify({ reply: '写好了' }) },
      },
    } as NodeConversationTurn;
    const [row] = buildTrajectoryView([turn], {
      attemptsByRunId: {
        'run-enrich': parseTrajectoryAttempts({
          attempts: [{
            operationId: 'op-9',
            step: 1,
            status: 'failed',
            error: { code: 'TOOL_DENIED', message: '工具未授权' },
            result: { toolCalls: [{ id: 'c1', function: { name: 'sandbox_inspect' } }], toolMessages: [] },
          }],
        }),
      },
      eventsByRunId: {
        'run-enrich': parseTrajectoryEvents({
          events: [{ eventId: 'ev1', eventType: 'attempt.failed', seq: 3, payload: { reason: 'denied' } }],
        }),
      },
    });
    expect(row?.children.some(child => child.kind === 'io')).toBe(true);
    expect(row?.children.some(child => child.kind === 'attempt' && child.error === '工具未授权')).toBe(true);
    expect(row?.children.some(child => child.kind === 'tool' && child.title.includes('sandbox'))).toBe(true);
    expect(row?.children.some(child => child.kind === 'event')).toBe(true);
  });

  it('merges SSE event frames by seq without duplicates', () => {
    const first = parseTrajectoryEvents({ events: [{ eventId: 'e1', eventType: 'run.started', seq: 1 }] });
    const second = parseTrajectoryEvents({
      events: [
        { eventId: 'e2', eventType: 'run.succeeded', seq: 2 },
        { eventId: 'e1b', eventType: 'run.started', seq: 1 },
      ],
    });
    const merged = mergeTrajectoryEvents(first, second);
    expect(merged.map(event => event.seq)).toEqual([1, 2]);
    expect(merged[0]?.eventId).toBe('e1b');
  });

  it('parses SSE blocks and runtime event payloads', () => {
    const block =
      'id: 3\nevent: runtime\ndata: {"eventId":"e3","eventType":"tool.started","seq":3,"payload":{"toolName":"x"}}\n\n' +
      ': heartbeat\n\n' +
      'id: 4\ndata: {"eventId":"e4","eventType":"tool.completed","seq":4}\n\n' +
      'partial';
    const { frames, rest } = parseSseBlocks(block);
    expect(rest).toBe('partial');
    expect(frames).toHaveLength(2);
    expect(eventsFromSseData(frames[0]!.data)[0]?.eventType).toBe('tool.started');
    expect(eventsFromSseData(frames[1]!.data)[0]?.seq).toBe(4);
  });

  it('assemblePersonalTrajectoryChildren folds attempts like canvas', () => {
    const attempts = parseTrajectoryAttempts({
      attempts: [{
        operationId: 'op-personal-1',
        runId: 'run-p',
        step: 1,
        status: 'succeeded',
        result: { outcome: 'completed', text: 'ok', toolCalls: [{ id: 't1', name: 'search', status: 'succeeded' }] },
      }],
    });
    const children = assemblePersonalTrajectoryChildren({
      turnId: 'turn-1',
      step: 1,
      state: 'succeeded',
      stateLabel: '已完成',
      attempts,
      events: [{ eventId: 'e1', eventType: 'attempt.completed', seq: 2, runId: 'run-p' }],
    });
    expect(children.some(child => child.kind === 'attempt' || child.kind === 'tool')).toBe(true);
  });


  it('mergeTrajectoryEvents is idempotent on duplicate seq (incoming wins)', () => {
    const merged = mergeTrajectoryEvents(
      [
        { eventId: 'e1', eventType: 'attempt.started', seq: 1, runId: 'r1', payload: { v: 1 } },
        { eventId: 'e2', eventType: 'tool.started', seq: 2, runId: 'r1' },
      ],
      [
        { eventId: 'e1b', eventType: 'attempt.started', seq: 1, runId: 'r1', payload: { v: 2 } },
        { eventId: 'e3', eventType: 'attempt.completed', seq: 3, runId: 'r1' },
        { eventId: 'e2', eventType: 'tool.started', seq: 2, runId: 'r1' },
      ],
    );
    expect(merged.map(event => event.seq)).toEqual([1, 2, 3]);
    expect(merged[0]?.eventId).toBe('e1b');
    expect((merged[0]?.payload as { v: number }).v).toBe(2);
  });

  describe('subscribeRunEvents live reconnect', () => {
    const originalFetch = globalThis.fetch;

    afterEach(() => {
      globalThis.fetch = originalFetch;
      vi.useRealTimers();
    });

    function sseStream(chunks: string[]): ReadableStream<Uint8Array> {
      const encoder = new TextEncoder();
      let i = 0;
      return new ReadableStream({
        pull(controller) {
          if (i >= chunks.length) {
            controller.close();
            return;
          }
          controller.enqueue(encoder.encode(chunks[i]!));
          i += 1;
        },
      });
    }

    it('reconnects with after cursor, merges duplicates, and tears down cleanly', async () => {
      vi.useFakeTimers();
      const statuses: string[] = [];
      const batches: number[][] = [];
      let fetchCount = 0;

      globalThis.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        fetchCount += 1;
        const url = String(input);
        const signal = init?.signal;
        if (fetchCount === 1) {
          expect(url).toContain('stream=1');
          expect(url).not.toContain('after=');
          return {
            ok: true,
            body: sseStream([
              'id: 1\nevent: runtime\ndata: {"eventId":"e1","eventType":"attempt.started","seq":1,"runId":"run-live"}\n\n',
              'id: 2\nevent: runtime\ndata: {"eventId":"e2","eventType":"tool.started","seq":2,"runId":"run-live"}\n\n',
            ]),
            headers: new Headers({ 'content-type': 'text/event-stream' }),
          } as Response;
        }
        if (fetchCount === 2) {
          expect(url).toContain('after=2');
          expect((init?.headers as Record<string, string>)['Last-Event-ID']).toBe('2');
          // simulate hang until aborted after open+one duplicate+new event
          return {
            ok: true,
            body: sseStream([
              'id: 2\nevent: runtime\ndata: {"eventId":"e2-dup","eventType":"tool.started","seq":2,"runId":"run-live"}\n\n',
              'id: 3\nevent: runtime\ndata: {"eventId":"e3","eventType":"attempt.completed","seq":3,"runId":"run-live"}\n\n',
              'event: done\ndata: {}\n\n',
            ]),
            headers: new Headers({ 'content-type': 'text/event-stream' }),
          } as Response;
        }
        // should not reach; if teardown races, abort
        if (signal?.aborted) throw new DOMException('aborted', 'AbortError');
        throw new Error(`unexpected fetch #${fetchCount}`);
      }) as typeof fetch;

      const stop = subscribeRunEvents('run-live', {
        backoffMs: 10,
        onStatus: status => statuses.push(status),
        onEvents: batch => batches.push(batch.map(event => event.seq)),
      });

      // first connection delivers 1,2 then ends -> reconnect
      await vi.advanceTimersByTimeAsync(0);
      await Promise.resolve();
      await Promise.resolve();
      await vi.advanceTimersByTimeAsync(50);
      await Promise.resolve();
      await Promise.resolve();
      await vi.advanceTimersByTimeAsync(50);
      await Promise.resolve();
      await Promise.resolve();

      // allow second stream to finish (done closes)
      await vi.advanceTimersByTimeAsync(0);
      await Promise.resolve();
      await Promise.resolve();

      const flat = batches.flat();
      expect(flat).toContain(1);
      expect(flat).toContain(2);
      expect(flat).toContain(3);
      expect(statuses).toContain('connecting');
      expect(statuses).toContain('open');
      expect(statuses).toContain('reconnecting');

      // merged view stays idempotent across reconnect duplicates
      const merged = mergeTrajectoryEvents(
        batches.flatMap((seqs, index) =>
          seqs.map(seq => ({
            eventId: `b${index}-${seq}`,
            eventType: 'x',
            seq,
            runId: 'run-live',
          })),
        ),
        [],
      );
      expect(merged.map(event => event.seq)).toEqual([1, 2, 3]);

      stop();
      await Promise.resolve();
      expect(statuses.at(-1)).toBe('closed');
      const fetchesAfterStop = fetchCount;
      await vi.advanceTimersByTimeAsync(1000);
      expect(fetchCount).toBe(fetchesAfterStop);
    });
  });

});

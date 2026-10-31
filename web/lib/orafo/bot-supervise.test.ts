import { describe, expect, it } from 'vitest';
import {
  BOT_SUPERVISE_DETAIL_NOT_WIRED_COPY,
  BOT_SUPERVISE_DETAIL_UNKNOWN_FIELD,
  BOT_SUPERVISE_LIST_NOT_WIRED_COPY,
  BOT_SUPERVISE_LIST_WIRING,
  BOT_SUPERVISE_LIST_ZERO_COPY,
  normalizeSuperviseDetailFields,
  resolveBotSuperviseDetailState,
  resolveBotSuperviseListState,
  shouldApplySuperviseDetailRead,
} from './bot-supervise';

describe('bot-supervise WO-01 / P1-F honesty', () => {
  it('production wiring stays not-wired until real supervise API exists', () => {
    expect(BOT_SUPERVISE_LIST_WIRING).toBe('not-wired');
    expect(BOT_SUPERVISE_LIST_NOT_WIRED_COPY).toMatch(/尚未接线/);
    expect(BOT_SUPERVISE_LIST_NOT_WIRED_COPY).not.toMatch(/^暂无待验收$/);
    expect(BOT_SUPERVISE_LIST_ZERO_COPY).toMatch(/不是读取失败/);
  });

  it('list: not-wired wins over count / loading / errors', () => {
    expect(
      resolveBotSuperviseListState({
        wiring: 'not-wired',
        count: 0,
        loading: true,
        errorKind: 'service',
      }),
    ).toEqual({
      state: 'not-wired',
      title: '待验收列表尚未接线',
      copy: BOT_SUPERVISE_LIST_NOT_WIRED_COPY,
      role: 'status',
    });
  });

  it('list: only success zero-records shows 暂无待验收 when live', () => {
    expect(resolveBotSuperviseListState({ wiring: 'live', count: 0 })).toEqual({
      state: 'zero',
      title: '暂无待验收',
      copy: BOT_SUPERVISE_LIST_ZERO_COPY,
      role: 'status',
    });
    expect(resolveBotSuperviseListState({ wiring: 'live', loading: true })?.state).toBe('loading');
    expect(resolveBotSuperviseListState({ wiring: 'live', errorKind: 'unauthorized' })?.state).toBe(
      'unauthorized',
    );
    expect(resolveBotSuperviseListState({ wiring: 'live', errorKind: 'network' })?.state).toBe('network');
    expect(resolveBotSuperviseListState({ wiring: 'live', errorKind: 'service' })?.state).toBe('service');
    expect(resolveBotSuperviseListState({ wiring: 'live', count: 2 })).toBeNull();
  });

  it('detail: not-wired; opening never implies decision; missing fields unknown', () => {
    const ui = resolveBotSuperviseDetailState({ wiring: 'not-wired', selectedId: 'x' });
    expect(ui.state).toBe('not-wired');
    expect(ui.showFields).toBe(false);
    expect(ui.copy).toBe(BOT_SUPERVISE_DETAIL_NOT_WIRED_COPY);
    expect(ui.copy).toMatch(/不会发送 accept\/reject/);
    expect(normalizeSuperviseDetailFields({}, 'obj-1')).toEqual({
      objectId: 'obj-1',
      taskStatus: BOT_SUPERVISE_DETAIL_UNKNOWN_FIELD,
      taskComplete: BOT_SUPERVISE_DETAIL_UNKNOWN_FIELD,
      acceptanceStatus: BOT_SUPERVISE_DETAIL_UNKNOWN_FIELD,
      evidenceRef: BOT_SUPERVISE_DETAIL_UNKNOWN_FIELD,
    });
  });

  it('detail: live ready only when payload id matches selected; stale keeps old fields', () => {
    expect(
      resolveBotSuperviseDetailState({
        wiring: 'live',
        selectedId: 'b',
        payloadId: 'a',
        hasPayload: true,
      }).showFields,
    ).toBe(false);
    expect(
      resolveBotSuperviseDetailState({
        wiring: 'live',
        selectedId: 'b',
        payloadId: 'b',
        hasPayload: true,
      }),
    ).toMatchObject({ state: 'ready', showFields: true });
    expect(
      resolveBotSuperviseDetailState({
        wiring: 'live',
        selectedId: 'b',
        payloadId: 'b',
        hasPayload: true,
        staleRead: true,
        errorKind: 'network',
      }),
    ).toMatchObject({ state: 'stale', showFields: true });
  });

  it('A to B race: late A must not apply onto B', () => {
    expect(
      shouldApplySuperviseDetailRead({
        generation: 2,
        selectedId: 'b',
        settledGeneration: 1,
        settledId: 'a',
      }),
    ).toBe(false);
    expect(
      shouldApplySuperviseDetailRead({
        generation: 2,
        selectedId: 'b',
        settledGeneration: 2,
        settledId: 'b',
      }),
    ).toBe(true);
  });
});

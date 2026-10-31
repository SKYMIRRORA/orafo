import { describe, expect, it } from 'vitest';
import {
  BOT_SUPERVISE_DECISION_ACCEPTED_COPY,
  BOT_SUPERVISE_DECISION_ALREADY_COPY,
  BOT_SUPERVISE_DECISION_NOT_WIRED_COPY,
  BOT_SUPERVISE_DECISION_WIRING,
  BOT_SUPERVISE_DETAIL_NOT_WIRED_COPY,
  BOT_SUPERVISE_DETAIL_UNKNOWN_FIELD,
  BOT_SUPERVISE_LIST_NOT_WIRED_COPY,
  BOT_SUPERVISE_LIST_WIRING,
  BOT_SUPERVISE_LIST_ZERO_COPY,
  normalizeSuperviseDetailFields,
  resolveBotSuperviseDecisionControls,
  resolveBotSuperviseDetailState,
  resolveBotSuperviseListState,
  resolvePersistedDecisionSuccess,
  shouldApplySuperviseDetailRead,
  shouldSendSuperviseDecision,
  superviseDetailEnterImpliesDecision,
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


describe('bot-supervise WO-02 / P1-F explicit accept-reject honesty', () => {
  it('production decision wiring stays not-wired; enter detail ≠ decide', () => {
    expect(BOT_SUPERVISE_DECISION_WIRING).toBe('not-wired');
    expect(superviseDetailEnterImpliesDecision()).toBe(false);
    expect(
      shouldSendSuperviseDecision({
        wiring: BOT_SUPERVISE_DECISION_WIRING,
        explicitAction: null,
      }),
    ).toBe(false);
    expect(
      shouldSendSuperviseDecision({
        wiring: 'not-wired',
        explicitAction: 'accept',
      }),
    ).toBe(false);
    expect(
      shouldSendSuperviseDecision({
        wiring: 'not-wired',
        explicitAction: 'reject',
      }),
    ).toBe(false);
  });

  it('accept/reject only send when live + explicit action; already-decided blocks', () => {
    expect(
      shouldSendSuperviseDecision({
        wiring: 'live',
        explicitAction: 'accept',
      }),
    ).toBe(true);
    expect(
      shouldSendSuperviseDecision({
        wiring: 'live',
        explicitAction: 'reject',
      }),
    ).toBe(true);
    expect(
      shouldSendSuperviseDecision({
        wiring: 'live',
        explicitAction: null,
      }),
    ).toBe(false);
    expect(
      shouldSendSuperviseDecision({
        wiring: 'live',
        explicitAction: 'accept',
        alreadyDecided: true,
      }),
    ).toBe(false);
  });

  it('not-wired: buttons visible but disabled; no fake 已验收 success', () => {
    const ui = resolveBotSuperviseDecisionControls({
      wiring: 'not-wired',
      listWiring: 'not-wired',
    });
    expect(ui.state).toBe('not-wired');
    expect(ui.showActions).toBe(true);
    expect(ui.acceptEnabled).toBe(false);
    expect(ui.rejectEnabled).toBe(false);
    expect(ui.mayShowPersistedSuccess).toBe(false);
    expect(ui.statusCopy).toBe(BOT_SUPERVISE_DECISION_NOT_WIRED_COPY);
    expect(ui.statusCopy).toMatch(/尚未接线/);
    expect(ui.statusCopy).toMatch(/不会假装/);
    expect(ui.statusTitle).not.toBe('已验收');
    expect(ui.acceptLabel).toMatch(/未接线/);
    expect(ui.rejectLabel).toMatch(/未接线/);
  });

  it('list not-wired forces decision not-wired even if decision wiring overridden', () => {
    const ui = resolveBotSuperviseDecisionControls({
      wiring: 'live',
      listWiring: 'not-wired',
    });
    expect(ui.state).toBe('not-wired');
    expect(ui.acceptEnabled).toBe(false);
    expect(ui.mayShowPersistedSuccess).toBe(false);
  });

  it('distinguishes not-wired vs already-decided vs live accepted', () => {
    const notWired = resolveBotSuperviseDecisionControls({ wiring: 'not-wired' });
    const already = resolveBotSuperviseDecisionControls({
      wiring: 'live',
      listWiring: 'live',
      alreadyDecided: true,
    });
    const accepted = resolveBotSuperviseDecisionControls({
      wiring: 'live',
      listWiring: 'live',
      persistedSuccess: 'accepted',
    });
    expect(notWired.state).toBe('not-wired');
    expect(already.state).toBe('already-decided');
    expect(already.statusCopy).toBe(BOT_SUPERVISE_DECISION_ALREADY_COPY);
    expect(accepted.state).toBe('accepted');
    expect(accepted.mayShowPersistedSuccess).toBe(true);
    expect(accepted.statusTitle).toBe('已验收');
    expect(accepted.statusCopy).toBe(BOT_SUPERVISE_DECISION_ACCEPTED_COPY);
    expect(notWired.mayShowPersistedSuccess).toBe(false);
    expect(already.mayShowPersistedSuccess).toBe(false);
  });

  it('no false persisted success: request-accepted-only / not-wired / id mismatch', () => {
    expect(
      resolvePersistedDecisionSuccess({
        wiring: 'not-wired',
        contractConfirmed: true,
        targetId: 'obj-1',
        receiptId: 'obj-1',
        action: 'accept',
        reReadStatus: 'accepted',
      }),
    ).toBeNull();
    expect(
      resolvePersistedDecisionSuccess({
        wiring: 'live',
        requestAcceptedOnly: true,
        contractConfirmed: false,
        targetId: 'obj-1',
        receiptId: 'obj-1',
        action: 'accept',
        reReadStatus: 'accepted',
      }),
    ).toBeNull();
    expect(
      resolvePersistedDecisionSuccess({
        wiring: 'live',
        contractConfirmed: true,
        targetId: 'obj-1',
        receiptId: 'obj-OTHER',
        action: 'accept',
        reReadStatus: 'accepted',
      }),
    ).toBeNull();
    expect(
      resolvePersistedDecisionSuccess({
        wiring: 'live',
        contractConfirmed: true,
        targetId: 'obj-1',
        receiptId: 'obj-1',
        action: 'accept',
        reReadStatus: 'accepted',
      }),
    ).toBe('accepted');
    expect(
      resolvePersistedDecisionSuccess({
        wiring: 'live',
        contractConfirmed: true,
        targetId: 'obj-1',
        receiptId: 'obj-1',
        action: 'reject',
        reReadStatus: 'rejected',
      }),
    ).toBe('rejected');
  });

  it('live error paths never claim 已验收', () => {
    for (const errorKind of ['unauthorized', 'network', 'service'] as const) {
      const ui = resolveBotSuperviseDecisionControls({
        wiring: 'live',
        listWiring: 'live',
        errorKind,
      });
      expect(ui.mayShowPersistedSuccess).toBe(false);
      expect(ui.statusTitle).not.toBe('已验收');
      expect(ui.statusCopy).not.toMatch(/^已验收$/);
    }
  });
});

import { describe, expect, it } from 'vitest';
import {
  BOT_SUPERVISE_DECISION_ACCEPTED_COPY,
  BOT_SUPERVISE_DECISION_ALREADY_COPY,
  BOT_SUPERVISE_DECISION_NOT_WIRED_COPY,
  BOT_SUPERVISE_DECISION_WIRING,
  BOT_SUPERVISE_DETAIL_NOT_WIRED_COPY,
  BOT_SUPERVISE_DETAIL_UNKNOWN_FIELD,
  BOT_SUPERVISE_ENQUEUE_NOT_WIRED_COPY,
  BOT_SUPERVISE_ENQUEUE_NOT_WIRED_TITLE,
  BOT_SUPERVISE_ENQUEUE_WIRING,
  BOT_SUPERVISE_LIST_NOT_WIRED_COPY,
  BOT_SUPERVISE_LIST_WIRING,
  BOT_SUPERVISE_LIST_ZERO_COPY,
  BOT_SUPERVISE_OUTCOME_NOT_FOUND_COPY,
  BOT_SUPERVISE_OUTCOME_NOT_WIRED_COPY,
  BOT_SUPERVISE_OUTCOME_QUERY_FAILED_COPY,
  BOT_SUPERVISE_OUTCOME_QUERY_WIRING,
  BOT_SUPERVISE_OUTCOME_STILL_PROCESSING_COPY,
  BOT_SUPERVISE_OUTCOME_UNCONFIRMED_COPY,
  buildSuperviseOperationIdentity,
  isSuperviseOutcomeUnconfirmed,
  normalizeSuperviseDetailFields,
  resolveBotSuperviseDecisionControls,
  resolveBotSuperviseDetailState,
  resolveBotSuperviseEnqueueControls,
  resolveBotSuperviseListState,
  resolvePersistedDecisionSuccess,
  resolveRecoveredOutcomeSuccess,
  resolveSuperviseOutcomeQueryControls,
  shouldApplyRecoveredSuperviseOutcome,
  shouldApplySuperviseDetailRead,
  shouldQuerySuperviseOutcomeByIdentity,
  shouldReplaySuperviseDecisionAsRecovery,
  shouldSendSuperviseDecision,
  shouldSendSuperviseEnqueue,
  superviseDetailEnterImpliesDecision,
} from './bot-supervise';

describe('bot-supervise WO-01 / P1-F honesty', () => {
  it('production list wiring is live against bot-acceptances API', () => {
    expect(BOT_SUPERVISE_LIST_WIRING).toBe('live');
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
  it('production decision wiring is live; enter detail ≠ decide', () => {
    expect(BOT_SUPERVISE_DECISION_WIRING).toBe('live');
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


describe('bot-supervise WO-03 / P1-F lost-response original-operation query', () => {
  it('production outcome-query wiring is live; replay-as-recovery always false', () => {
    expect(BOT_SUPERVISE_OUTCOME_QUERY_WIRING).toBe('live');
    expect(shouldReplaySuperviseDecisionAsRecovery()).toBe(false);
    expect(
      shouldReplaySuperviseDecisionAsRecovery({
        wiring: 'live',
        identity: { acceptanceId: 'acc-1', intendedAction: 'accept' },
        responseLostOrUnknown: true,
      }),
    ).toBe(false);
    expect(BOT_SUPERVISE_OUTCOME_NOT_WIRED_COPY).toMatch(/原回执查询合同未满足/);
    expect(BOT_SUPERVISE_OUTCOME_NOT_WIRED_COPY).toMatch(/再次写请求/);
    expect(BOT_SUPERVISE_OUTCOME_UNCONFIRMED_COPY).toMatch(/结果未确认，可按原操作查询/);
  });

  it('buildSuperviseOperationIdentity preserves id+action; never invents', () => {
    expect(buildSuperviseOperationIdentity({ acceptanceId: '', intendedAction: 'accept' })).toBeNull();
    expect(buildSuperviseOperationIdentity({ acceptanceId: 'acc-1', intendedAction: null })).toBeNull();
    expect(
      buildSuperviseOperationIdentity({
        acceptanceId: '  acc-1  ',
        intendedAction: 'reject',
        clientRequestId: ' cr-9 ',
      }),
    ).toEqual({
      acceptanceId: 'acc-1',
      intendedAction: 'reject',
      clientRequestId: 'cr-9',
    });
  });

  it('lost response is unconfirmed; confirmed outcome clears unconfirmed; no invent success', () => {
    expect(
      isSuperviseOutcomeUnconfirmed({
        decideAttempted: true,
        responseLostOrUnknown: true,
      }),
    ).toBe(true);
    expect(
      isSuperviseOutcomeUnconfirmed({
        decideAttempted: true,
        responseLostOrUnknown: true,
        confirmedOutcome: 'accepted',
      }),
    ).toBe(false);
    expect(
      isSuperviseOutcomeUnconfirmed({
        decideAttempted: false,
        responseLostOrUnknown: true,
      }),
    ).toBe(false);
  });

  it('shouldQuery only when live + explicitQuery + preserved identity', () => {
    const identity = buildSuperviseOperationIdentity({
      acceptanceId: 'acc-1',
      intendedAction: 'accept',
    });
    expect(
      shouldQuerySuperviseOutcomeByIdentity({
        wiring: 'not-wired',
        identity,
        explicitQuery: true,
      }),
    ).toBe(false);
    expect(
      shouldQuerySuperviseOutcomeByIdentity({
        wiring: 'live',
        identity: null,
        explicitQuery: true,
      }),
    ).toBe(false);
    expect(
      shouldQuerySuperviseOutcomeByIdentity({
        wiring: 'live',
        identity,
        explicitQuery: false,
      }),
    ).toBe(false);
    expect(
      shouldQuerySuperviseOutcomeByIdentity({
        wiring: 'live',
        identity,
        explicitQuery: true,
      }),
    ).toBe(true);
  });

  it('not-wired outcome UI: 核对原操作 visible but disabled; no fake 已验收', () => {
    const ui = resolveSuperviseOutcomeQueryControls({
      wiring: 'not-wired',
      decisionWiring: 'not-wired',
      listWiring: 'not-wired',
      outcomeUnconfirmed: true,
      identity: { acceptanceId: 'acc-1', intendedAction: 'accept' },
    });
    expect(ui.state).toBe('not-wired');
    expect(ui.showQueryAction).toBe(true);
    expect(ui.queryEnabled).toBe(false);
    expect(ui.mayShowPersistedSuccess).toBe(false);
    expect(ui.statusTitle).not.toBe('已验收');
    expect(ui.statusCopy).toBe(BOT_SUPERVISE_OUTCOME_NOT_WIRED_COPY);
    expect(ui.queryLabel).toMatch(/未接线/);
  });

  it('decision/list not-wired forces outcome not-wired even if outcome wiring overridden', () => {
    const ui = resolveSuperviseOutcomeQueryControls({
      wiring: 'live',
      decisionWiring: 'not-wired',
      listWiring: 'live',
    });
    expect(ui.state).toBe('not-wired');
    expect(ui.mayShowPersistedSuccess).toBe(false);
    expect(ui.queryEnabled).toBe(false);
  });

  it('outcome-unconfirmed shows 结果待核对 / 结果未确认 path; never invents success', () => {
    const identity = { acceptanceId: 'acc-1', intendedAction: 'accept' as const };
    const ui = resolveSuperviseOutcomeQueryControls({
      wiring: 'live',
      decisionWiring: 'live',
      listWiring: 'live',
      identity,
      outcomeUnconfirmed: true,
    });
    expect(ui.state).toBe('outcome-unconfirmed');
    expect(ui.statusTitle).toBe('结果待核对');
    expect(ui.statusCopy).toBe(BOT_SUPERVISE_OUTCOME_UNCONFIRMED_COPY);
    expect(ui.mayShowPersistedSuccess).toBe(false);
    expect(ui.queryEnabled).toBe(true);
  });

  it('not-found / query-fail / still-processing never claim 已验收 or "did not execute"', () => {
    for (const partial of [
      { notFoundYet: true, state: 'not-found-yet', copy: BOT_SUPERVISE_OUTCOME_NOT_FOUND_COPY },
      {
        stillProcessing: true,
        state: 'still-processing',
        copy: BOT_SUPERVISE_OUTCOME_STILL_PROCESSING_COPY,
      },
      {
        queryErrorKind: 'network' as const,
        state: 'query-failed',
        copy: BOT_SUPERVISE_OUTCOME_QUERY_FAILED_COPY,
      },
    ]) {
      const ui = resolveSuperviseOutcomeQueryControls({
        wiring: 'live',
        decisionWiring: 'live',
        listWiring: 'live',
        identity: { acceptanceId: 'acc-1', intendedAction: 'reject' },
        notFoundYet: partial.notFoundYet,
        stillProcessing: partial.stillProcessing,
        queryErrorKind: partial.queryErrorKind,
      });
      expect(ui.state).toBe(partial.state);
      expect(ui.statusCopy).toBe(partial.copy);
      expect(ui.mayShowPersistedSuccess).toBe(false);
      expect(ui.statusTitle).not.toBe('已验收');
      expect(ui.statusCopy).toMatch(/不能据此判定原操作未执行|不会推断成功或失败/);
    }
  });

  it('apply recovered outcome only when identity matches selected + receipt; switch-object blocked', () => {
    const identity = { acceptanceId: 'acc-A', intendedAction: 'accept' as const };
    expect(
      shouldApplyRecoveredSuperviseOutcome({
        identity,
        currentSelectedId: 'acc-A',
        receiptId: 'acc-A',
      }),
    ).toBe(true);
    expect(
      shouldApplyRecoveredSuperviseOutcome({
        identity,
        currentSelectedId: 'acc-B',
        receiptId: 'acc-A',
      }),
    ).toBe(false);
    expect(
      shouldApplyRecoveredSuperviseOutcome({
        identity,
        currentSelectedId: 'acc-A',
        receiptId: 'acc-OTHER',
      }),
    ).toBe(false);
  });

  it('resolveRecoveredOutcomeSuccess: not-wired / unconfirmed / mismatch invent nothing', () => {
    const identity = { acceptanceId: 'acc-1', intendedAction: 'accept' as const };
    expect(
      resolveRecoveredOutcomeSuccess({
        wiring: 'not-wired',
        identity,
        currentSelectedId: 'acc-1',
        receiptId: 'acc-1',
        receiptStatus: 'accepted',
        contractConfirmed: true,
      }),
    ).toBeNull();
    expect(
      resolveRecoveredOutcomeSuccess({
        wiring: 'live',
        identity,
        currentSelectedId: 'acc-1',
        receiptId: 'acc-1',
        receiptStatus: 'accepted',
        contractConfirmed: false,
      }),
    ).toBeNull();
    expect(
      resolveRecoveredOutcomeSuccess({
        wiring: 'live',
        identity,
        currentSelectedId: 'acc-B',
        receiptId: 'acc-1',
        receiptStatus: 'accepted',
        contractConfirmed: true,
      }),
    ).toBeNull();
    expect(
      resolveRecoveredOutcomeSuccess({
        wiring: 'live',
        identity,
        currentSelectedId: 'acc-1',
        receiptId: 'acc-1',
        receiptStatus: 'pending',
        contractConfirmed: true,
      }),
    ).toBeNull();
    expect(
      resolveRecoveredOutcomeSuccess({
        wiring: 'live',
        identity,
        currentSelectedId: 'acc-1',
        receiptId: 'acc-1',
        receiptStatus: 'accepted',
        contractConfirmed: true,
      }),
    ).toBe('accepted');
    expect(
      resolveRecoveredOutcomeSuccess({
        wiring: 'live',
        identity: { acceptanceId: 'acc-1', intendedAction: 'reject' },
        currentSelectedId: 'acc-1',
        receiptId: 'acc-1',
        receiptStatus: 'rejected',
        contractConfirmed: true,
      }),
    ).toBe('rejected');
  });
});


describe('bot-supervise enqueue/create entry honesty (pending 从哪来)', () => {
  it('production enqueue wiring is not-wired (no public create API)', () => {
    expect(BOT_SUPERVISE_ENQUEUE_WIRING).toBe('not-wired');
    expect(BOT_SUPERVISE_ENQUEUE_NOT_WIRED_TITLE).toMatch(/尚未接线/);
    expect(BOT_SUPERVISE_ENQUEUE_NOT_WIRED_COPY).toMatch(/暂无入队合同/);
    expect(BOT_SUPERVISE_ENQUEUE_NOT_WIRED_COPY).toMatch(/不会假装已入队/);
    expect(BOT_SUPERVISE_ENQUEUE_NOT_WIRED_COPY).not.toMatch(/^已入队$/);
  });

  it('not-wired: entry visible but disabled; no fake persisted success', () => {
    const ui = resolveBotSuperviseEnqueueControls();
    expect(ui.state).toBe('not-wired');
    expect(ui.showEntry).toBe(true);
    expect(ui.entryEnabled).toBe(false);
    expect(ui.entryLabel).toMatch(/未接线/);
    expect(ui.mayShowPersistedSuccess).toBe(false);
    expect(ui.statusCopy).toBe(BOT_SUPERVISE_ENQUEUE_NOT_WIRED_COPY);
  });

  it('shouldSendSuperviseEnqueue: not-wired / no explicit / inFlight never POST', () => {
    expect(shouldSendSuperviseEnqueue({ wiring: 'not-wired', explicitEnqueue: true })).toBe(false);
    expect(shouldSendSuperviseEnqueue({ wiring: 'live', explicitEnqueue: false })).toBe(false);
    expect(shouldSendSuperviseEnqueue({ wiring: 'live', explicitEnqueue: true, inFlight: true })).toBe(false);
    expect(shouldSendSuperviseEnqueue({ wiring: 'live', explicitEnqueue: true })).toBe(true);
  });

  it('live idle enables entry; unauthorized disables; never invents success under not-wired override', () => {
    const idle = resolveBotSuperviseEnqueueControls({ wiring: 'live' });
    expect(idle.state).toBe('idle');
    expect(idle.entryEnabled).toBe(true);
    expect(idle.mayShowPersistedSuccess).toBe(false);

    const unauth = resolveBotSuperviseEnqueueControls({
      wiring: 'live',
      errorKind: 'unauthorized',
    });
    expect(unauth.state).toBe('unauthorized');
    expect(unauth.entryEnabled).toBe(false);
    expect(unauth.mayShowPersistedSuccess).toBe(false);

    const submitting = resolveBotSuperviseEnqueueControls({ wiring: 'live', submitting: true });
    expect(submitting.state).toBe('submitting');
    expect(submitting.entryEnabled).toBe(false);
    expect(submitting.mayShowPersistedSuccess).toBe(false);
  });
});

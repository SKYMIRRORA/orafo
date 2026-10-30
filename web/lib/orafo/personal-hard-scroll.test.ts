import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  applyHardScrollWhenPresent,
  applyRelativeOffsetRestore,
  applyUnconditionalHardSyncWhenPresent,
  hardScrollAttemptKey,
  hardScrollDataSyncAttr,
  hardScrollTipCopy,
  measureTurnRelativeOffset,
  CONTINUOUS_SCROLL_PERSIST_DEBOUNCE_MS,
  continuousScrollPersistCopy,
  continuousScrollPersistDataAttr,
  continuousScrollPersistHonestyFromPlan,
  continuousScrollPersistHonestyFromResult,
  planContinuousScrollPersist,
  planHardScrollAutoSync,
  planRelativeOffsetRestore,
  planUnconditionalHardSync,
  relativeOffsetRestoreAttemptKey,
  relativeOffsetRestoreCopy,
  relativeOffsetRestoreDataSyncAttr,
  tipAheadOfLocal,
  unconditionalHardSyncAttemptKey,
  unconditionalHardSyncCopy,
  unconditionalHardSyncDataSyncAttr,
} from './personal-hard-scroll';

const C = '11111111-1111-4111-8111-111111111111';
const T1 = '22222222-2222-4222-8222-222222222222';
const T3 = '33333333-3333-4333-8333-333333333333';

describe('personal hard-scroll auto sync helpers (Batch K)', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('gates tip-ahead honestly', () => {
    expect(tipAheadOfLocal(null, 1)).toBe(false);
    expect(tipAheadOfLocal(0, null)).toBe(false);
    expect(tipAheadOfLocal(3, null)).toBe(true);
    expect(tipAheadOfLocal(3, 2)).toBe(true);
    expect(tipAheadOfLocal(3, 3)).toBe(false);
    expect(tipAheadOfLocal(3, 4)).toBe(false);
  });

  it('plans sync only when tip is ahead and turn id resolves', () => {
    const turns = [
      { id: T1, historyOrder: '1' },
      { id: T3, historyOrder: '3' },
    ];
    expect(planHardScrollAutoSync({ conversationId: C, tipLastReadSeq: 3, localLastReadSeq: 1, turns }).shouldAttempt).toBe(true);
    expect(planHardScrollAutoSync({ conversationId: C, tipLastReadSeq: 3, localLastReadSeq: 1, turns }).turnId).toBe(T3);
    expect(planHardScrollAutoSync({ conversationId: C, tipLastReadSeq: 3, localLastReadSeq: 3, turns }).reason).toBe('local_caught_up');
    expect(planHardScrollAutoSync({ conversationId: C, tipLastReadSeq: 2, localLastReadSeq: 1, turns }).reason).toBe('no_turn');
    expect(planHardScrollAutoSync({ conversationId: null, tipLastReadSeq: 3, localLastReadSeq: 1, turns }).reason).toBe('no_conversation');
    expect(planHardScrollAutoSync({ conversationId: C, tipLastReadSeq: 3, localLastReadSeq: 1, turns, relativeOffset: 0.25 }).relativeOffset).toBe(0.25);
    expect(planHardScrollAutoSync({ conversationId: C, tipLastReadSeq: 3, localLastReadSeq: 1, turns, relativeOffset: Number.NaN }).relativeOffset).toBe(0);
  });

  it('keeps data-sync honesty labels without claiming global hard sync done', () => {
    expect(hardScrollDataSyncAttr('soft')).toBe('soft-only');
    expect(hardScrollDataSyncAttr('armed')).toBe('hard-scroll-when-present');
    expect(hardScrollDataSyncAttr('awaiting')).toBe('hard-scroll-awaiting-element');
    expect(hardScrollDataSyncAttr('applied')).toBe('hard-scroll-applied');
    expect(hardScrollTipCopy('soft', 3, true)).toContain('仅软跳提示，非硬同步；自动硬滚动未就绪');
    expect(hardScrollTipCopy('armed', 3, false)).toContain('目标在页内时自动滚到该轮');
    expect(hardScrollTipCopy('awaiting', 3, false)).toContain('目标轮次不在当前页');
    expect(hardScrollTipCopy('applied', 3, false)).toContain('已滚到该轮');
    expect(hardScrollTipCopy('applied', 3, false)).not.toContain('硬滚动同步已完成');
    expect(hardScrollAttemptKey({ conversationId: C, tipSeq: 3 })).toBe(`${C}:3`);
  });

  it('applies scroll only when the turn element is present (relativeOffset fraction)', () => {
    const scrollTo = vi.fn();
    const container = {
      clientTop: 0,
      querySelector: (sel: string) => {
        if (sel === `[data-turn-id="${T3}"]`) {
          return { offsetTop: 400, offsetHeight: 100 };
        }
        return null;
      },
      scrollTo,
    } as unknown as HTMLElement;

    const ready = planHardScrollAutoSync({
      conversationId: C,
      tipLastReadSeq: 3,
      localLastReadSeq: 1,
      turns: [{ id: T3, historyOrder: '3' }],
      relativeOffset: 0.5,
    });
    expect(applyHardScrollWhenPresent(container, ready)).toBe('scrolled');
    expect(scrollTo).toHaveBeenCalledWith({ top: 450, behavior: 'auto' });

    const missing = { ...ready, turnId: T1 };
    expect(applyHardScrollWhenPresent(container, missing)).toBe('element_missing');
    expect(applyHardScrollWhenPresent(container, { ...ready, shouldAttempt: false })).toBe('skipped');
    expect(applyHardScrollWhenPresent(null, ready)).toBe('skipped');
  });
});


describe('personal relativeOffset restore when tip not ahead (Batch L)', () => {
  it('plans restore only when tip is not ahead and anchor is in loaded turns', () => {
    const turns = [
      { id: T1, historyOrder: '1' },
      { id: T3, historyOrder: '3' },
    ];
    expect(planRelativeOffsetRestore({
      conversationId: C, tipLastReadSeq: 3, localLastReadSeq: 1, anchorItemId: T1, relativeOffset: 0.4, turns,
    }).reason).toBe('tip_ahead');
    expect(planRelativeOffsetRestore({
      conversationId: C, tipLastReadSeq: 3, localLastReadSeq: 3, anchorItemId: T3, relativeOffset: 0.4, turns,
    }).shouldAttempt).toBe(true);
    expect(planRelativeOffsetRestore({
      conversationId: C, tipLastReadSeq: 3, localLastReadSeq: 3, anchorItemId: T3, relativeOffset: 0.4, turns,
    }).turnId).toBe(T3);
    expect(planRelativeOffsetRestore({
      conversationId: C, tipLastReadSeq: null, localLastReadSeq: 3, anchorItemId: T3, relativeOffset: 0.25, turns,
    }).relativeOffset).toBe(0.25);
    expect(planRelativeOffsetRestore({
      conversationId: C, tipLastReadSeq: 3, localLastReadSeq: 3, anchorItemId: '', relativeOffset: 0.4, turns,
    }).reason).toBe('no_anchor');
    expect(planRelativeOffsetRestore({
      conversationId: C, tipLastReadSeq: 3, localLastReadSeq: 3, anchorItemId: T1, relativeOffset: 0.4, turns: [{ id: T3, historyOrder: '3' }],
    }).reason).toBe('anchor_missing_in_turns');
    expect(planRelativeOffsetRestore({
      conversationId: null, tipLastReadSeq: 3, localLastReadSeq: 3, anchorItemId: T3, turns,
    }).reason).toBe('no_conversation');
  });

  it('keeps restore data-sync honesty without claiming global hard sync', () => {
    expect(relativeOffsetRestoreDataSyncAttr('soft')).toBe('soft-only');
    expect(relativeOffsetRestoreDataSyncAttr('armed')).toBe('relative-offset-restore');
    expect(relativeOffsetRestoreDataSyncAttr('awaiting')).toBe('relative-offset-awaiting-element');
    expect(relativeOffsetRestoreDataSyncAttr('applied')).toBe('relative-offset-applied');
    expect(relativeOffsetRestoreCopy('armed', 0.3)).toContain('relativeOffset');
    expect(relativeOffsetRestoreCopy('armed', 0.3)).toContain('非无条件全量硬同步');
    expect(relativeOffsetRestoreCopy('applied', 0.5)).toContain('已按上次阅读偏移');
    expect(relativeOffsetRestoreCopy('applied', 0.5)).not.toContain('硬滚动同步已完成');
    expect(relativeOffsetRestoreAttemptKey({ conversationId: C, turnId: T3, relativeOffset: 0.2 })).toBe(`${C}:${T3}:0.2`);
  });

  it('applies restore scroll with relativeOffset fraction when tip not ahead', () => {
    const scrollTo = vi.fn();
    const container = {
      clientTop: 0,
      querySelector: (sel: string) => {
        if (sel === `[data-turn-id="${T3}"]`) {
          return { offsetTop: 200, offsetHeight: 80 };
        }
        return null;
      },
      scrollTo,
    } as unknown as HTMLElement;

    const plan = planRelativeOffsetRestore({
      conversationId: C,
      tipLastReadSeq: 3,
      localLastReadSeq: 3,
      anchorItemId: T3,
      relativeOffset: 0.25,
      turns: [{ id: T3, historyOrder: '3' }],
    });
    expect(plan.shouldAttempt).toBe(true);
    expect(applyRelativeOffsetRestore(container, plan)).toBe('scrolled');
    expect(scrollTo).toHaveBeenCalledWith({ top: 220, behavior: 'auto' });
    expect(applyRelativeOffsetRestore(container, { ...plan, turnId: T1 })).toBe('element_missing');
    expect(applyRelativeOffsetRestore(container, { ...plan, shouldAttempt: false })).toBe('skipped');
  });

  it('measures relativeOffset fraction for PUT persist honesty', () => {
    const container = {
      scrollTop: 450,
      clientTop: 0,
      querySelector: (sel: string) => {
        if (sel === `[data-turn-id="${T3}"]`) {
          return { offsetTop: 400, offsetHeight: 100 };
        }
        return null;
      },
    } as unknown as HTMLElement;
    expect(measureTurnRelativeOffset(container, T3)).toBe(0.5);
    expect(measureTurnRelativeOffset(container, T1)).toBe(0);
    expect(measureTurnRelativeOffset(null, T3)).toBe(0);
  });
});


describe('personal unconditional hard sync (Batch N)', () => {
  it('plans tip-ahead path when tip is ahead and turn resolves', () => {
    const turns = [
      { id: T1, historyOrder: '1' },
      { id: T3, historyOrder: '3' },
    ];
    const plan = planUnconditionalHardSync({
      conversationId: C,
      tipLastReadSeq: 3,
      localLastReadSeq: 1,
      anchorItemId: T1,
      relativeOffset: 0.9,
      turns,
    });
    expect(plan.shouldAttempt).toBe(true);
    expect(plan.path).toBe('tip-ahead');
    expect(plan.tipAhead).toBe(true);
    expect(plan.turnId).toBe(T3);
    expect(plan.relativeOffset).toBe(0);
    expect(plan.reason).toBe('ready');
  });

  it('plans relative-offset path when tip is not ahead and anchor is loaded', () => {
    const turns = [{ id: T3, historyOrder: '3' }];
    const plan = planUnconditionalHardSync({
      conversationId: C,
      tipLastReadSeq: 3,
      localLastReadSeq: 3,
      anchorItemId: T3,
      relativeOffset: 0.4,
      turns,
    });
    expect(plan.shouldAttempt).toBe(true);
    expect(plan.path).toBe('relative-offset');
    expect(plan.tipAhead).toBe(false);
    expect(plan.turnId).toBe(T3);
    expect(plan.relativeOffset).toBe(0.4);
  });

  it('stays awaiting when tip-ahead target turn is not loaded (honest when-present boundary)', () => {
    const plan = planUnconditionalHardSync({
      conversationId: C,
      tipLastReadSeq: 9,
      localLastReadSeq: 1,
      anchorItemId: T1,
      turns: [{ id: T1, historyOrder: '1' }],
    });
    expect(plan.shouldAttempt).toBe(false);
    expect(plan.path).toBe('tip-ahead');
    expect(plan.reason).toBe('awaiting_element');
  });

  it('stays awaiting when relative-offset anchor is missing from loaded turns', () => {
    const plan = planUnconditionalHardSync({
      conversationId: C,
      tipLastReadSeq: 3,
      localLastReadSeq: 3,
      anchorItemId: T1,
      relativeOffset: 0.2,
      turns: [{ id: T3, historyOrder: '3' }],
    });
    expect(plan.shouldAttempt).toBe(false);
    expect(plan.path).toBe('relative-offset');
    expect(plan.reason).toBe('awaiting_element');
  });

  it('keeps unconditional data-sync honesty without claiming cross-device / main-desk done', () => {
    expect(unconditionalHardSyncDataSyncAttr('soft')).toBe('soft-only');
    expect(unconditionalHardSyncDataSyncAttr('armed')).toBe('unconditional-hard-sync');
    expect(unconditionalHardSyncDataSyncAttr('awaiting')).toBe('unconditional-hard-sync-awaiting');
    expect(unconditionalHardSyncDataSyncAttr('applied')).toBe('unconditional-hard-sync-applied');
    const copy = unconditionalHardSyncCopy('armed', {
      path: 'tip-ahead',
      tipAhead: true,
      tipSeq: 3,
      relativeOffset: 0,
    });
    expect(copy).toContain('无条件');
    expect(copy).toContain('tip-ahead');
    expect(copy).not.toContain('跨设备/主台同步完成');
    expect(unconditionalHardSyncCopy('applied', {
      path: 'relative-offset',
      tipAhead: false,
      tipSeq: 3,
      relativeOffset: 0.2,
    })).toContain('非跨设备/主台全量硬同步完成');
    expect(unconditionalHardSyncAttemptKey({
      conversationId: C,
      path: 'tip-ahead',
      turnId: T3,
      tipSeq: 3,
      relativeOffset: 0,
    })).toBe(`${C}:tip-ahead:${T3}:3:0`);
  });

  it('applies unconditional when-present scroll for tip-ahead path', () => {
    const scrollTo = vi.fn();
    const container = {
      clientTop: 0,
      querySelector: (sel: string) => {
        if (sel === `[data-turn-id="${T3}"]`) {
          return { offsetTop: 300, offsetHeight: 100 };
        }
        return null;
      },
      scrollTo,
    } as unknown as HTMLElement;
    const plan = planUnconditionalHardSync({
      conversationId: C,
      tipLastReadSeq: 3,
      localLastReadSeq: 1,
      turns: [{ id: T3, historyOrder: '3' }],
    });
    expect(applyUnconditionalHardSyncWhenPresent(container, plan)).toBe('scrolled');
    expect(scrollTo).toHaveBeenCalledWith({ top: 300, behavior: 'auto' });
    expect(applyUnconditionalHardSyncWhenPresent(container, { ...plan, shouldAttempt: false })).toBe('skipped');
  });

  it('plans continuous scroll-persist only when not followLatest and tip not ahead', () => {
    expect(planContinuousScrollPersist({
      conversationId: C,
      tipLastReadSeq: 3,
      localLastReadSeq: 1,
      followLatest: false,
      visibleTurnId: T3,
      relativeOffset: 0.5,
    }).reason).toBe('tip_ahead');
    expect(planContinuousScrollPersist({
      conversationId: C,
      tipLastReadSeq: 3,
      localLastReadSeq: 3,
      followLatest: true,
      visibleTurnId: T3,
      relativeOffset: 0.5,
    }).reason).toBe('follow_latest');
    const ready = planContinuousScrollPersist({
      conversationId: C,
      tipLastReadSeq: 3,
      localLastReadSeq: 3,
      followLatest: false,
      visibleTurnId: T3,
      relativeOffset: 0.55,
    });
    expect(ready.shouldPersist).toBe(true);
    expect(ready.turnId).toBe(T3);
    expect(ready.relativeOffset).toBe(0.55);
  });
});

describe('continuous scroll-persist same-seq honesty (Batch P)', () => {
  const C = '11111111-1111-4111-8111-111111111111';
  const T3 = '33333333-3333-4333-8333-333333333333';

  it('exposes debounce constant and honesty attrs/copy', () => {
    expect(CONTINUOUS_SCROLL_PERSIST_DEBOUNCE_MS).toBe(280);
    expect(continuousScrollPersistDataAttr('empty')).toBe('continuous-scroll-persist-empty');
    expect(continuousScrollPersistDataAttr('applied')).toBe('continuous-scroll-persist-applied');
    expect(continuousScrollPersistDataAttr('conflict')).toBe('continuous-scroll-persist-conflict');
    expect(continuousScrollPersistDataAttr('error')).toBe('continuous-scroll-persist-error');
    expect(continuousScrollPersistCopy('empty')).toContain('empty');
    expect(continuousScrollPersistCopy('empty')).toContain('followLatest');
    expect(continuousScrollPersistCopy('conflict')).toContain('conflict');
  });

  it('maps plan emptiness to empty honesty and ready to armed', () => {
    const empty = planContinuousScrollPersist({
      conversationId: C,
      tipLastReadSeq: 3,
      localLastReadSeq: 1,
      followLatest: false,
      visibleTurnId: T3,
      relativeOffset: 0.5,
    });
    expect(empty.reason).toBe('tip_ahead');
    expect(continuousScrollPersistHonestyFromPlan(empty)).toBe('empty');
    const ready = planContinuousScrollPersist({
      conversationId: C,
      tipLastReadSeq: 3,
      localLastReadSeq: 3,
      followLatest: false,
      visibleTurnId: T3,
      relativeOffset: 0.55,
    });
    expect(continuousScrollPersistHonestyFromPlan(ready)).toBe('armed');
  });

  it('maps reportReadThrough results to honest empty/error/conflict/applied', () => {
    expect(continuousScrollPersistHonestyFromResult({ status: 'empty', reason: 'no_anchor' })).toBe('empty');
    expect(continuousScrollPersistHonestyFromResult({ status: 'skipped', reason: 'duplicate' })).toBe('skipped');
    expect(continuousScrollPersistHonestyFromResult({ status: 'applied', lastReadSeq: 4, relativeOffset: 0.5, revision: 2, sameSeq: true })).toBe('applied');
    expect(continuousScrollPersistHonestyFromResult({ status: 'conflict', reason: 'remote_ahead' })).toBe('conflict');
    expect(continuousScrollPersistHonestyFromResult({ status: 'error', message: 'x' })).toBe('error');
    expect(continuousScrollPersistHonestyFromResult(null)).toBe('empty');
  });
});

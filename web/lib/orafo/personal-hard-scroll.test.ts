import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  applyHardScrollWhenPresent,
  hardScrollAttemptKey,
  hardScrollDataSyncAttr,
  hardScrollTipCopy,
  planHardScrollAutoSync,
  tipAheadOfLocal,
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

/** Batch K: bounded hard-scroll auto sync helpers (personal-agent).
 * Honest thin slice: sync only when the target turn element is already in the DOM.
 * Does not claim full cross-device hard sync, mixed DeletionMarker chain, or default force-scroll without a tip.
 */
import { normalizeReadRelativeOffset, turnIdForReadSeq } from './personal-agent-runtime';

export type HardScrollDataSync =
  | 'soft-only'
  | 'hard-scroll-when-present'
  | 'hard-scroll-awaiting-element'
  | 'hard-scroll-applied';

export type HardScrollPlanReason =
  | 'no_conversation'
  | 'no_tip'
  | 'local_caught_up'
  | 'no_turn'
  | 'ready';

export type HardScrollPlan = {
  conversationId: string;
  tipSeq: number;
  turnId: string | null;
  relativeOffset: number;
  shouldAttempt: boolean;
  reason: HardScrollPlanReason;
};

export type HardScrollApplyResult = 'scrolled' | 'element_missing' | 'skipped';

/** Tip is ahead of local read-state (or no local yet) — same gate as the soft tip banner. */
export function tipAheadOfLocal(
  tipLastReadSeq: number | null | undefined,
  localLastReadSeq: number | null | undefined,
): boolean {
  if (tipLastReadSeq == null || !Number.isSafeInteger(tipLastReadSeq) || tipLastReadSeq < 1) return false;
  if (localLastReadSeq == null || !Number.isSafeInteger(localLastReadSeq)) return true;
  return tipLastReadSeq > localLastReadSeq;
}

/** Plan a one-shot tip hard-scroll. relativeOffset is applied only when finite; tip path usually passes 0. */
export function planHardScrollAutoSync(input: {
  conversationId: string | null | undefined;
  tipLastReadSeq: number | null | undefined;
  localLastReadSeq: number | null | undefined;
  turns: { id: string; historyOrder?: string }[];
  relativeOffset?: unknown;
}): HardScrollPlan {
  const offset = normalizeReadRelativeOffset(input.relativeOffset ?? 0);
  const conversationId = typeof input.conversationId === 'string' ? input.conversationId : '';
  if (!conversationId) {
    return { conversationId: '', tipSeq: 0, turnId: null, relativeOffset: offset, shouldAttempt: false, reason: 'no_conversation' };
  }
  const tipSeq = input.tipLastReadSeq;
  if (tipSeq == null || !Number.isSafeInteger(tipSeq) || tipSeq < 1) {
    return { conversationId, tipSeq: 0, turnId: null, relativeOffset: offset, shouldAttempt: false, reason: 'no_tip' };
  }
  if (!tipAheadOfLocal(tipSeq, input.localLastReadSeq)) {
    return { conversationId, tipSeq, turnId: null, relativeOffset: offset, shouldAttempt: false, reason: 'local_caught_up' };
  }
  const turnId = turnIdForReadSeq(input.turns, tipSeq);
  if (!turnId) {
    return { conversationId, tipSeq, turnId: null, relativeOffset: offset, shouldAttempt: false, reason: 'no_turn' };
  }
  return { conversationId, tipSeq, turnId, relativeOffset: offset, shouldAttempt: true, reason: 'ready' };
}

export function hardScrollAttemptKey(plan: Pick<HardScrollPlan, 'conversationId' | 'tipSeq'>): string {
  return `${plan.conversationId}:${plan.tipSeq}`;
}

/** data-sync value for tip honesty — never claim global hard sync complete. */
export function hardScrollDataSyncAttr(status: 'soft' | 'armed' | 'awaiting' | 'applied'): HardScrollDataSync {
  if (status === 'applied') return 'hard-scroll-applied';
  if (status === 'awaiting') return 'hard-scroll-awaiting-element';
  if (status === 'armed') return 'hard-scroll-when-present';
  return 'soft-only';
}

export function hardScrollTipCopy(status: 'soft' | 'armed' | 'awaiting' | 'applied', tipSeq: number, otherDevice: boolean): string {
  const device = otherDevice ? '（其他设备）' : '';
  if (status === 'applied') {
    return `上次读到序号 ${tipSeq}${device} — 已滚到该轮（页内元素；非全量硬同步）`;
  }
  if (status === 'awaiting') {
    return `上次读到序号 ${tipSeq}${device} — 目标轮次不在当前页；请加载更早记录或点跳到`;
  }
  if (status === 'armed') {
    return `上次读到序号 ${tipSeq}${device} — 目标在页内时自动滚到该轮；否则请点跳到（非全量硬同步）`;
  }
  return `上次读到序号 ${tipSeq}${device} — 仅软跳提示，非硬同步；自动硬滚动未就绪`;
}

/**
 * Scroll container to the planned turn when the element is present.
 * relativeOffset in [0, 1] is treated as a fraction of the turn height; otherwise ignored (0).
 */
export function applyHardScrollWhenPresent(
  container: HTMLElement | null | undefined,
  plan: HardScrollPlan,
  opts?: { behavior?: ScrollBehavior },
): HardScrollApplyResult {
  if (!plan.shouldAttempt || !plan.turnId || !container) return 'skipped';
  const target = container.querySelector(`[data-turn-id="${plan.turnId}"]`) as HTMLElement | null;
  if (!target) return 'element_missing';
  const fraction = plan.relativeOffset >= 0 && plan.relativeOffset <= 1 ? plan.relativeOffset : 0;
  const top = target.offsetTop + target.offsetHeight * fraction - container.clientTop;
  container.scrollTo({ top: Math.max(0, top), behavior: opts?.behavior ?? 'auto' });
  return 'scrolled';
}

/** Schedule apply on the next frames so layout has the turn nodes. */
export function scheduleHardScrollWhenPresent(
  getContainer: () => HTMLElement | null | undefined,
  plan: HardScrollPlan,
  onResult: (result: HardScrollApplyResult) => void,
): () => void {
  let cancelled = false;
  const outer = requestAnimationFrame(() => {
    const inner = requestAnimationFrame(() => {
      if (cancelled) return;
      onResult(applyHardScrollWhenPresent(getContainer(), plan));
    });
    if (cancelled) cancelAnimationFrame(inner);
  });
  return () => {
    cancelled = true;
    cancelAnimationFrame(outer);
  };
}

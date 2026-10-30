/** Batch K/L: bounded hard-scroll + relativeOffset restore helpers (personal-agent).
 * Batch K: tip-ahead when-present auto sync. Batch L: restore persisted relativeOffset when tip is NOT ahead.
 * Does not claim full cross-device hard sync, mixed DeletionMarker chain, or unconditional force-scroll.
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

/** Plan a one-shot tip hard-scroll. relativeOffset is applied only when finite; tip-ahead path usually passes 0 (Batch L restore owns non-ahead). */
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


// --- Batch L: relativeOffset restore when tip is NOT ahead ---

export type RelativeOffsetRestoreDataSync =
  | 'soft-only'
  | 'relative-offset-restore'
  | 'relative-offset-awaiting-element'
  | 'relative-offset-applied';

export type RelativeOffsetRestoreReason =
  | 'no_conversation'
  | 'tip_ahead'
  | 'no_anchor'
  | 'anchor_missing_in_turns'
  | 'ready';

export type RelativeOffsetRestorePlan = {
  conversationId: string;
  turnId: string | null;
  relativeOffset: number;
  shouldAttempt: boolean;
  reason: RelativeOffsetRestoreReason;
};

/**
 * Plan restore from persisted read-state when tip is NOT ahead.
 * Tip-ahead stays on Batch K hard-scroll path (reason tip_ahead → shouldAttempt false).
 */
export function planRelativeOffsetRestore(input: {
  conversationId: string | null | undefined;
  tipLastReadSeq: number | null | undefined;
  localLastReadSeq: number | null | undefined;
  anchorItemId: string | null | undefined;
  relativeOffset?: unknown;
  turns: { id: string; historyOrder?: string }[];
}): RelativeOffsetRestorePlan {
  const offset = normalizeReadRelativeOffset(input.relativeOffset ?? 0);
  const conversationId = typeof input.conversationId === 'string' ? input.conversationId : '';
  if (!conversationId) {
    return { conversationId: '', turnId: null, relativeOffset: offset, shouldAttempt: false, reason: 'no_conversation' };
  }
  if (tipAheadOfLocal(input.tipLastReadSeq, input.localLastReadSeq)) {
    return { conversationId, turnId: null, relativeOffset: offset, shouldAttempt: false, reason: 'tip_ahead' };
  }
  const anchor = typeof input.anchorItemId === 'string' ? input.anchorItemId.trim() : '';
  if (!anchor) {
    return { conversationId, turnId: null, relativeOffset: offset, shouldAttempt: false, reason: 'no_anchor' };
  }
  if (!input.turns.some(row => row.id === anchor)) {
    return { conversationId, turnId: null, relativeOffset: offset, shouldAttempt: false, reason: 'anchor_missing_in_turns' };
  }
  return { conversationId, turnId: anchor, relativeOffset: offset, shouldAttempt: true, reason: 'ready' };
}

export function relativeOffsetRestoreAttemptKey(
  plan: Pick<RelativeOffsetRestorePlan, 'conversationId' | 'turnId' | 'relativeOffset'>,
): string {
  return `${plan.conversationId}:${plan.turnId ?? ''}:${plan.relativeOffset}`;
}

/** data-sync for restore honesty — never claim global hard sync / full offset sync complete. */
export function relativeOffsetRestoreDataSyncAttr(
  status: 'soft' | 'armed' | 'awaiting' | 'applied',
): RelativeOffsetRestoreDataSync {
  if (status === 'applied') return 'relative-offset-applied';
  if (status === 'awaiting') return 'relative-offset-awaiting-element';
  if (status === 'armed') return 'relative-offset-restore';
  return 'soft-only';
}

export function relativeOffsetRestoreCopy(
  status: 'soft' | 'armed' | 'awaiting' | 'applied',
  relativeOffset: number,
): string {
  const frac = Number.isFinite(relativeOffset) ? relativeOffset : 0;
  if (status === 'applied') {
    return `已按上次阅读偏移 ${frac} 恢复滚动位置 — 非无条件全量硬同步，DeletionMarker 全链路未宣称。`;
  }
  if (status === 'awaiting') {
    return `准备按上次阅读偏移 ${frac} 恢复，但锚点轮次不在当前页 — 不宣称已恢复。`;
  }
  if (status === 'armed') {
    return `tip 未超前：将按已保存 relativeOffset ${frac} 在页内锚点恢复 — 非无条件全量硬同步。`;
  }
  return `阅读偏移恢复未就绪（soft-only）；不宣称硬滚动同步已完成。`;
}

/** Map restore plan → HardScrollPlan so apply/schedule helpers stay shared. */
export function hardScrollPlanFromRelativeOffsetRestore(plan: RelativeOffsetRestorePlan): HardScrollPlan {
  return {
    conversationId: plan.conversationId,
    tipSeq: 0,
    turnId: plan.turnId,
    relativeOffset: plan.relativeOffset,
    shouldAttempt: plan.shouldAttempt,
    reason: plan.shouldAttempt ? 'ready' : 'no_turn',
  };
}

/**
 * Measure relativeOffset fraction of a turn inside the scroll container (for PUT persist honesty).
 * Returns 0 when element missing or height is 0. Clamped to [0, 1].
 */
export function measureTurnRelativeOffset(
  container: HTMLElement | null | undefined,
  turnId: string | null | undefined,
): number {
  if (!container || !turnId) return 0;
  const target = container.querySelector(`[data-turn-id="${turnId}"]`) as HTMLElement | null;
  if (!target || !(target.offsetHeight > 0)) return 0;
  const raw = (container.scrollTop + container.clientTop - target.offsetTop) / target.offsetHeight;
  if (!Number.isFinite(raw)) return 0;
  if (raw < 0) return 0;
  if (raw > 1) return 1;
  return raw;
}

export function applyRelativeOffsetRestore(
  container: HTMLElement | null | undefined,
  plan: RelativeOffsetRestorePlan,
  opts?: { behavior?: ScrollBehavior },
): HardScrollApplyResult {
  return applyHardScrollWhenPresent(container, hardScrollPlanFromRelativeOffsetRestore(plan), opts);
}

export function scheduleRelativeOffsetRestore(
  getContainer: () => HTMLElement | null | undefined,
  plan: RelativeOffsetRestorePlan,
  onResult: (result: HardScrollApplyResult) => void,
): () => void {
  return scheduleHardScrollWhenPresent(getContainer, hardScrollPlanFromRelativeOffsetRestore(plan), onResult);
}

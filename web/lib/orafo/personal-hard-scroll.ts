/** Batch K/L/N/P: hard-scroll + relativeOffset restore + unconditional when-present + continuous same-seq persist (personal-agent).
 * Batch K: tip-ahead when-present auto sync. Batch L: restore persisted relativeOffset when tip is NOT ahead.
 * Batch N: unconditional open-path hard sync planner (tip-ahead OR relative-offset) with when-present / tip-ahead boundary honesty.
 * Batch P: continuous scroll-persist same-seq PUT for relativeOffset (honest empty/error/conflict); not DeletionMarker cron / cross-device GREEN.
 * Does not claim full cross-device / main-desk hard sync, DeletionMarker cron/full-chain, or node fork.
 */
import { normalizeReadRelativeOffset, turnIdForReadSeq, type ReportReadThroughResult } from './personal-agent-runtime';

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


// --- Batch N: unconditional hard sync (when-present; tip-ahead / relative-offset path honesty) ---

export type UnconditionalHardSyncPath = 'tip-ahead' | 'relative-offset';

export type UnconditionalHardSyncDataSync =
  | 'soft-only'
  | 'unconditional-hard-sync'
  | 'unconditional-hard-sync-awaiting'
  | 'unconditional-hard-sync-applied';

export type UnconditionalHardSyncReason =
  | 'no_conversation'
  | 'no_target'
  | 'awaiting_element'
  | 'ready';

export type UnconditionalHardSyncPlan = {
  conversationId: string;
  path: UnconditionalHardSyncPath | null;
  tipAhead: boolean;
  tipSeq: number;
  turnId: string | null;
  relativeOffset: number;
  shouldAttempt: boolean;
  reason: UnconditionalHardSyncReason;
  tipPlan: HardScrollPlan | null;
  restorePlan: RelativeOffsetRestorePlan | null;
};

/**
 * Unconditional open-path planner: always pick tip-ahead hard-scroll OR relativeOffset restore when a target exists.
 * Still when-present gated at apply time; never claims cross-device / main-desk sync complete.
 */
export function planUnconditionalHardSync(input: {
  conversationId: string | null | undefined;
  tipLastReadSeq: number | null | undefined;
  localLastReadSeq: number | null | undefined;
  anchorItemId: string | null | undefined;
  relativeOffset?: unknown;
  turns: { id: string; historyOrder?: string }[];
}): UnconditionalHardSyncPlan {
  const conversationId = typeof input.conversationId === 'string' ? input.conversationId : '';
  const tipAhead = tipAheadOfLocal(input.tipLastReadSeq, input.localLastReadSeq);
  const tipSeq =
    input.tipLastReadSeq != null && Number.isSafeInteger(input.tipLastReadSeq) && input.tipLastReadSeq >= 1
      ? input.tipLastReadSeq
      : 0;
  if (!conversationId) {
    return {
      conversationId: '',
      path: null,
      tipAhead,
      tipSeq,
      turnId: null,
      relativeOffset: 0,
      shouldAttempt: false,
      reason: 'no_conversation',
      tipPlan: null,
      restorePlan: null,
    };
  }

  if (tipAhead) {
    const tipPlan = planHardScrollAutoSync({
      conversationId,
      tipLastReadSeq: input.tipLastReadSeq,
      localLastReadSeq: input.localLastReadSeq,
      turns: input.turns,
      relativeOffset: 0,
    });
    if (tipPlan.reason === 'no_turn') {
      return {
        conversationId,
        path: 'tip-ahead',
        tipAhead: true,
        tipSeq: tipPlan.tipSeq,
        turnId: null,
        relativeOffset: tipPlan.relativeOffset,
        shouldAttempt: false,
        reason: 'awaiting_element',
        tipPlan,
        restorePlan: null,
      };
    }
    if (tipPlan.shouldAttempt && tipPlan.turnId) {
      return {
        conversationId,
        path: 'tip-ahead',
        tipAhead: true,
        tipSeq: tipPlan.tipSeq,
        turnId: tipPlan.turnId,
        relativeOffset: tipPlan.relativeOffset,
        shouldAttempt: true,
        reason: 'ready',
        tipPlan,
        restorePlan: null,
      };
    }
    return {
      conversationId,
      path: null,
      tipAhead: true,
      tipSeq: tipPlan.tipSeq,
      turnId: null,
      relativeOffset: tipPlan.relativeOffset,
      shouldAttempt: false,
      reason: 'no_target',
      tipPlan,
      restorePlan: null,
    };
  }

  const restorePlan = planRelativeOffsetRestore({
    conversationId,
    tipLastReadSeq: input.tipLastReadSeq,
    localLastReadSeq: input.localLastReadSeq,
    anchorItemId: input.anchorItemId,
    relativeOffset: input.relativeOffset,
    turns: input.turns,
  });
  if (restorePlan.reason === 'anchor_missing_in_turns') {
    return {
      conversationId,
      path: 'relative-offset',
      tipAhead: false,
      tipSeq,
      turnId: null,
      relativeOffset: restorePlan.relativeOffset,
      shouldAttempt: false,
      reason: 'awaiting_element',
      tipPlan: null,
      restorePlan,
    };
  }
  if (restorePlan.shouldAttempt && restorePlan.turnId) {
    return {
      conversationId,
      path: 'relative-offset',
      tipAhead: false,
      tipSeq,
      turnId: restorePlan.turnId,
      relativeOffset: restorePlan.relativeOffset,
      shouldAttempt: true,
      reason: 'ready',
      tipPlan: null,
      restorePlan,
    };
  }
  return {
    conversationId,
    path: null,
    tipAhead: false,
    tipSeq,
    turnId: null,
    relativeOffset: restorePlan.relativeOffset,
    shouldAttempt: false,
    reason: 'no_target',
    tipPlan: null,
    restorePlan,
  };
}

export function unconditionalHardSyncAttemptKey(
  plan: Pick<UnconditionalHardSyncPlan, 'conversationId' | 'path' | 'turnId' | 'tipSeq' | 'relativeOffset'>,
): string {
  return `${plan.conversationId}:${plan.path ?? 'none'}:${plan.turnId ?? ''}:${plan.tipSeq}:${plan.relativeOffset}`;
}

/** data-sync umbrella — never claim cross-device / main-desk / full hard sync done. */
export function unconditionalHardSyncDataSyncAttr(
  status: 'soft' | 'armed' | 'awaiting' | 'applied',
): UnconditionalHardSyncDataSync {
  if (status === 'applied') return 'unconditional-hard-sync-applied';
  if (status === 'awaiting') return 'unconditional-hard-sync-awaiting';
  if (status === 'armed') return 'unconditional-hard-sync';
  return 'soft-only';
}

export function unconditionalHardSyncCopy(
  status: 'soft' | 'armed' | 'awaiting' | 'applied',
  plan: Pick<UnconditionalHardSyncPlan, 'path' | 'tipAhead' | 'tipSeq' | 'relativeOffset'>,
): string {
  const pathLabel =
    plan.path === 'tip-ahead'
      ? `tip-ahead 路径（序号 ${plan.tipSeq}）`
      : plan.path === 'relative-offset'
        ? `relativeOffset 路径（${plan.relativeOffset}）`
        : plan.tipAhead
          ? 'tip-ahead 边界'
          : '非 tip-ahead 边界';
  if (status === 'applied') {
    return `打开时无条件 when-present 硬同步已应用（${pathLabel}）— 非跨设备/主台全量硬同步完成`;
  }
  if (status === 'awaiting') {
    return `打开时无条件硬同步等待目标轮次进页（${pathLabel}）— DOM 缺失时不假滚；非跨设备/主台已验`;
  }
  if (status === 'armed') {
    return `打开时无条件 when-present 硬同步已武装（${pathLabel}）— 目标在页内才滚；不宣称跨设备/主台同步`;
  }
  return `打开时无条件硬同步未武装（${pathLabel}）— soft-only；不宣称跨设备/主台硬同步`;
}

/** Map unconditional plan → HardScrollPlan for shared when-present apply/schedule. */
export function hardScrollPlanFromUnconditional(plan: UnconditionalHardSyncPlan): HardScrollPlan {
  if (plan.path === 'tip-ahead' && plan.tipPlan) return plan.tipPlan;
  if (plan.path === 'relative-offset' && plan.restorePlan) {
    return hardScrollPlanFromRelativeOffsetRestore(plan.restorePlan);
  }
  return {
    conversationId: plan.conversationId,
    tipSeq: plan.tipSeq,
    turnId: plan.turnId,
    relativeOffset: plan.relativeOffset,
    shouldAttempt: plan.shouldAttempt,
    reason: plan.shouldAttempt ? 'ready' : 'no_turn',
  };
}

export function applyUnconditionalHardSyncWhenPresent(
  container: HTMLElement | null | undefined,
  plan: UnconditionalHardSyncPlan,
  opts?: { behavior?: ScrollBehavior },
): HardScrollApplyResult {
  if (!plan.shouldAttempt) return 'skipped';
  return applyHardScrollWhenPresent(container, hardScrollPlanFromUnconditional(plan), opts);
}

export function scheduleUnconditionalHardSyncWhenPresent(
  getContainer: () => HTMLElement | null | undefined,
  plan: UnconditionalHardSyncPlan,
  onResult: (result: HardScrollApplyResult) => void,
): () => void {
  return scheduleHardScrollWhenPresent(getContainer, hardScrollPlanFromUnconditional(plan), onResult);
}

// --- Batch N/P: continuous scroll-persist (planner + same-seq PUT honesty; Batch P opens same-seq gate) ---

export const CONTINUOUS_SCROLL_PERSIST_DEBOUNCE_MS = 280;

export type ContinuousScrollPersistPlan = {
  conversationId: string;
  turnId: string | null;
  relativeOffset: number;
  shouldPersist: boolean;
  reason: 'no_conversation' | 'follow_latest' | 'tip_ahead' | 'no_anchor' | 'ready';
};

export type ContinuousScrollPersistHonesty =
  | 'empty'
  | 'armed'
  | 'applied'
  | 'skipped'
  | 'conflict'
  | 'error';

/**
 * Plan a continuous relativeOffset persist while the user scrolls.
 * Tip-ahead opens stay on tip path (no continuous overwrite). followLatest skips.
 * Batch P: runtime same-seq PUT is allowed when offset/anchor changes; planner only gates scroll context.
 */
export function planContinuousScrollPersist(input: {
  conversationId: string | null | undefined;
  tipLastReadSeq: number | null | undefined;
  localLastReadSeq: number | null | undefined;
  followLatest: boolean;
  visibleTurnId: string | null | undefined;
  relativeOffset: unknown;
}): ContinuousScrollPersistPlan {
  const conversationId = typeof input.conversationId === 'string' ? input.conversationId : '';
  const offset = normalizeReadRelativeOffset(input.relativeOffset ?? 0);
  if (!conversationId) {
    return { conversationId: '', turnId: null, relativeOffset: offset, shouldPersist: false, reason: 'no_conversation' };
  }
  if (input.followLatest) {
    return { conversationId, turnId: null, relativeOffset: offset, shouldPersist: false, reason: 'follow_latest' };
  }
  if (tipAheadOfLocal(input.tipLastReadSeq, input.localLastReadSeq)) {
    return { conversationId, turnId: null, relativeOffset: offset, shouldPersist: false, reason: 'tip_ahead' };
  }
  const turnId = typeof input.visibleTurnId === 'string' ? input.visibleTurnId.trim() : '';
  if (!turnId) {
    return { conversationId, turnId: null, relativeOffset: offset, shouldPersist: false, reason: 'no_anchor' };
  }
  return { conversationId, turnId, relativeOffset: offset, shouldPersist: true, reason: 'ready' };
}

/** Map planner emptiness to honesty empty (not applied / not cross-device sync). */
export function continuousScrollPersistHonestyFromPlan(
  plan: ContinuousScrollPersistPlan,
): ContinuousScrollPersistHonesty {
  if (!plan.shouldPersist) return 'empty';
  return 'armed';
}

/** Map reportReadThrough result to continuous-persist honesty (empty/error/conflict boundaries). */
export function continuousScrollPersistHonestyFromResult(
  result: ReportReadThroughResult | null | undefined,
): ContinuousScrollPersistHonesty {
  if (!result) return 'empty';
  if (result.status === 'empty') return 'empty';
  if (result.status === 'skipped') return 'skipped';
  if (result.status === 'applied') return 'applied';
  if (result.status === 'conflict') return 'conflict';
  return 'error';
}

export function continuousScrollPersistDataAttr(
  honesty: ContinuousScrollPersistHonesty,
): string {
  switch (honesty) {
    case 'armed':
      return 'continuous-scroll-persist';
    case 'applied':
      return 'continuous-scroll-persist-applied';
    case 'skipped':
      return 'continuous-scroll-persist-skipped';
    case 'conflict':
      return 'continuous-scroll-persist-conflict';
    case 'error':
      return 'continuous-scroll-persist-error';
    default:
      return 'continuous-scroll-persist-empty';
  }
}

export function continuousScrollPersistCopy(
  honesty: ContinuousScrollPersistHonesty,
  relativeOffset?: number,
): string {
  const frac = relativeOffset != null && Number.isFinite(relativeOffset) ? relativeOffset : null;
  const fracText = frac == null ? '' : ` relativeOffset ${frac}`;
  switch (honesty) {
    case 'armed':
      return `连续滚动将保存同 seq 的${fracText}——非跨设备/主台全量硬同步。`;
    case 'applied':
      return `已保存同 seq 滚动位置${fracText}——仅本机设备 tip；非 DeletionMarker cron / 跨设备 GREEN。`;
    case 'skipped':
      return `跳过重复/已超前的同 seq 保存——诚实边界，非失败。`;
    case 'conflict':
      return `阅读位置冲突（远端超前或视图过期）——未假写成功。 conflict`;
    case 'error':
      return `阅读位置保存失败——诚实 error 边界，非跨设备同步完成。`;
    default:
      return `连续滚动保存未触发（empty）——followLatest / tip-ahead / 无锚点时不上报。`;
  }
}

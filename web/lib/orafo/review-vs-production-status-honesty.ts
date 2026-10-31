/**
 * A22-N02 — P1-F 审阅状态 ≠ 生产执行完成（thin honesty）。
 *
 * Orthogonal axes for creation-side consumers:
 * - production_*: local/run execution lifecycle
 * - review_*:     P1-F / BotTask review decision lifecycle
 *
 * BotTask status='review' → review_pending ONLY. Never production_done.
 * Local production delivered/accepted → production_done ONLY. Never review_accepted.
 * openInAgent is never production proof (consume if present; do not invent).
 *
 * Does not change Decision buttons, P1-F state machine, or A21-N02 objective checks.
 */
import type { BotTaskStatus } from './bot-agent-crosslink';

export const REVIEW_VS_PRODUCTION_STATUS_ATTR =
  'data-review-vs-production' as const;

/** Production / run execution axis — never derived from BotTask review alone. */
export type ProductionExecutionState =
  | 'production_idle'
  | 'production_running'
  | 'production_done'
  | 'production_failed'
  | 'production_unknown';

/** P1-F / BotTask review decision axis — never derived from run terminal alone. */
export type ReviewDecisionState =
  | 'review_none'
  | 'review_pending'
  | 'review_accepted'
  | 'review_rejected'
  | 'review_unknown';

/** Honesty outcomes when axes are assessed together. */
export type ReviewVsProductionOutcome =
  | 'orthogonal_ok'
  | 'review_as_production_done'
  | 'production_as_review_accepted'
  | 'not_assessable';

export type ReviewVsProductionAxes = {
  production: ProductionExecutionState;
  review: ReviewDecisionState;
  outcome: ReviewVsProductionOutcome;
  /**
   * true ONLY when production === 'production_done'.
   * review_pending / review_accepted NEVER set this.
   */
  allowClaimProductionComplete: boolean;
  /**
   * true ONLY when review === 'review_accepted'.
   * production_done NEVER sets this by itself.
   */
  allowClaimReviewAccepted: boolean;
  mismatches: string[];
  message: string;
  dataAttr: typeof REVIEW_VS_PRODUCTION_STATUS_ATTR;
  dataState: ReviewVsProductionOutcome;
};

function clean(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined;
  const trimmed = value.trim();
  return trimmed ? trimmed : undefined;
}

/** Map BotTask status → review axis only. status=review ≠ production_done. */
export function reviewStateFromBotTaskStatus(
  status: BotTaskStatus | string | null | undefined,
): ReviewDecisionState {
  const s = clean(status);
  if (!s) return 'review_unknown';
  switch (s) {
    case 'draft':
    case 'planned':
    case 'running':
    case 'blocked':
    case 'cancelled':
      return 'review_none';
    case 'review':
      return 'review_pending';
    case 'done':
      return 'review_accepted';
    case 'failed':
      return 'review_rejected';
    default:
      return 'review_unknown';
  }
}

/**
 * Map local-production / run task.state → production axis only.
 * delivered/accepted ≠ review_accepted.
 */
export function productionStateFromLocalTaskState(
  state: string | null | undefined,
): ProductionExecutionState {
  const s = clean(state)?.toLowerCase();
  if (!s) return 'production_unknown';
  if (
    s === 'running' ||
    s === 'queued' ||
    s === 'pending' ||
    s === 'in_progress' ||
    s === 'dispatching' ||
    s === 'started'
  ) {
    return 'production_running';
  }
  if (
    s === 'delivered' ||
    s === 'accepted' ||
    s === 'completed' ||
    s === 'succeeded' ||
    s === 'success' ||
    s === 'applied'
  ) {
    return 'production_done';
  }
  if (
    s === 'failed' ||
    s === 'error' ||
    s === 'rejected' ||
    s === 'cancelled' ||
    s === 'canceled'
  ) {
    return 'production_failed';
  }
  if (s === 'idle' || s === 'draft' || s === 'created' || s === 'planned') {
    return 'production_idle';
  }
  return 'production_unknown';
}

/** Distinct CN labels — never reuse 已完成 for review_pending. */
export function reviewDecisionStateLabel(state: ReviewDecisionState): string {
  switch (state) {
    case 'review_none':
      return '无审阅';
    case 'review_pending':
      return '待审阅';
    case 'review_accepted':
      return '审阅已接受';
    case 'review_rejected':
      return '审阅已驳回';
    case 'review_unknown':
      return '审阅未知';
  }
}

export function productionExecutionStateLabel(
  state: ProductionExecutionState,
): string {
  switch (state) {
    case 'production_idle':
      return '未执行';
    case 'production_running':
      return '执行中';
    case 'production_done':
      return '执行完成';
    case 'production_failed':
      return '执行失败';
    case 'production_unknown':
      return '执行未知';
  }
}

/**
 * Production execution complete? ONLY the production axis.
 * BotTask status='review' / review_pending / review_accepted → false.
 */
export function isProductionExecutionComplete(input: {
  production?: ProductionExecutionState | null;
  review?: ReviewDecisionState | null;
  botTaskStatus?: BotTaskStatus | string | null;
}): boolean {
  if (input.production === 'production_done') return true;
  // Explicit anti-conflation: review axis alone never proves production complete.
  void input.review;
  void input.botTaskStatus;
  return false;
}

/**
 * Review accepted? ONLY the review axis.
 * production_done / local delivered alone → false.
 */
export function isReviewAccepted(input: {
  production?: ProductionExecutionState | null;
  review?: ReviewDecisionState | null;
  localProductionTaskState?: string | null;
}): boolean {
  if (input.review === 'review_accepted') return true;
  void input.production;
  void input.localProductionTaskState;
  return false;
}

function result(
  production: ProductionExecutionState,
  review: ReviewDecisionState,
  outcome: ReviewVsProductionOutcome,
  mismatches: string[],
  message: string,
): ReviewVsProductionAxes {
  return {
    production,
    review,
    outcome,
    allowClaimProductionComplete: production === 'production_done' && outcome === 'orthogonal_ok',
    allowClaimReviewAccepted: review === 'review_accepted' && outcome === 'orthogonal_ok',
    mismatches,
    message,
    dataAttr: REVIEW_VS_PRODUCTION_STATUS_ATTR,
    dataState: outcome,
  };
}

/**
 * Assess orthogonal axes for a creation-side consumer.
 *
 * - Prefer explicit production/review overrides when supplied.
 * - Else derive review from BotTask status; production from local task state.
 * - Detect forbidden conflation claims via claimProductionComplete / claimReviewAccepted.
 */
export function assessReviewVsProductionAxes(input: {
  botTaskStatus?: BotTaskStatus | string | null;
  localProductionTaskState?: string | null;
  production?: ProductionExecutionState | null;
  review?: ReviewDecisionState | null;
  /** Caller claim that production is complete (e.g. UI treating review as done). */
  claimProductionComplete?: boolean;
  /** Caller claim that review is accepted (e.g. UI treating delivered as accepted). */
  claimReviewAccepted?: boolean;
}): ReviewVsProductionAxes {
  const hasBot = input.botTaskStatus != null && clean(String(input.botTaskStatus)) != null;
  const hasLocal =
    input.localProductionTaskState != null &&
    clean(String(input.localProductionTaskState)) != null;
  const hasExplicitProduction = input.production != null;
  const hasExplicitReview = input.review != null;

  if (
    !hasBot &&
    !hasLocal &&
    !hasExplicitProduction &&
    !hasExplicitReview &&
    input.claimProductionComplete !== true &&
    input.claimReviewAccepted !== true
  ) {
    return result(
      'production_unknown',
      'review_unknown',
      'not_assessable',
      [],
      '审阅轴与生产执行轴均未提供；无法核对，不自动视为完成。',
    );
  }

  const review: ReviewDecisionState =
    input.review ??
    (hasBot
      ? reviewStateFromBotTaskStatus(input.botTaskStatus)
      : 'review_unknown');

  const production: ProductionExecutionState =
    input.production ??
    (hasLocal
      ? productionStateFromLocalTaskState(input.localProductionTaskState)
      : 'production_unknown');

  const mismatches: string[] = [];

  // Forbidden: claim production complete while only review_pending (BotTask status=review).
  if (input.claimProductionComplete === true) {
    if (production !== 'production_done') {
      mismatches.push('claimProductionComplete');
      if (review === 'review_pending' || clean(String(input.botTaskStatus ?? '')) === 'review') {
        return result(
          production,
          review,
          'review_as_production_done',
          mismatches,
          'BotTask status=review / 待审阅不得冒充生产执行完成；审阅轴 ≠ 执行轴。',
        );
      }
      return result(
        production,
        review,
        'review_as_production_done',
        mismatches,
        '宣称生产执行完成但生产轴并非 production_done；不得用审阅状态代填。',
      );
    }
  }

  // Forbidden: claim review accepted while only production_done (local delivered).
  if (input.claimReviewAccepted === true) {
    if (review !== 'review_accepted') {
      mismatches.push('claimReviewAccepted');
      if (production === 'production_done') {
        return result(
          production,
          review,
          'production_as_review_accepted',
          mismatches,
          '本地生产 delivered/accepted 不得反填审阅已接受；执行终态 ≠ 审阅决定。',
        );
      }
      return result(
        production,
        review,
        'production_as_review_accepted',
        mismatches,
        '宣称审阅已接受但审阅轴并非 review_accepted；不得用执行终态代填。',
      );
    }
  }

  return result(production, review, 'orthogonal_ok', mismatches, '');
}

/**
 * Gate a production-complete UI claim through orthogonal axes.
 * review_pending never passes.
 */
export function gateProductionCompleteClaim(input: {
  botTaskStatus?: BotTaskStatus | string | null;
  localProductionTaskState?: string | null;
  production?: ProductionExecutionState | null;
  review?: ReviewDecisionState | null;
}): {
  allow: boolean;
  axes: ReviewVsProductionAxes;
} {
  const axes = assessReviewVsProductionAxes({
    ...input,
    claimProductionComplete: true,
  });
  return {
    allow: axes.allowClaimProductionComplete,
    axes,
  };
}

/** UI data-attr helper — outcomes stay distinct. */
export function reviewVsProductionStatusDataProps(
  outcome: ReviewVsProductionOutcome,
): { [REVIEW_VS_PRODUCTION_STATUS_ATTR]: ReviewVsProductionOutcome } {
  return { [REVIEW_VS_PRODUCTION_STATUS_ATTR]: outcome };
}

import { describe, expect, it } from 'vitest';
import {
  assessReviewVsProductionAxes,
  gateProductionCompleteClaim,
  isProductionExecutionComplete,
  isReviewAccepted,
  productionExecutionStateLabel,
  productionStateFromLocalTaskState,
  reviewDecisionStateLabel,
  reviewStateFromBotTaskStatus,
  reviewVsProductionStatusDataProps,
  REVIEW_VS_PRODUCTION_STATUS_ATTR,
} from './review-vs-production-status-honesty';

describe('reviewStateFromBotTaskStatus', () => {
  it('status=review → review_pending (never production_done)', () => {
    expect(reviewStateFromBotTaskStatus('review')).toBe('review_pending');
  });

  it('status=done → review_accepted', () => {
    expect(reviewStateFromBotTaskStatus('done')).toBe('review_accepted');
  });

  it('status=running → review_none', () => {
    expect(reviewStateFromBotTaskStatus('running')).toBe('review_none');
  });

  it('status=failed → review_rejected', () => {
    expect(reviewStateFromBotTaskStatus('failed')).toBe('review_rejected');
  });

  it('blank → review_unknown', () => {
    expect(reviewStateFromBotTaskStatus('')).toBe('review_unknown');
    expect(reviewStateFromBotTaskStatus(null)).toBe('review_unknown');
  });
});

describe('productionStateFromLocalTaskState', () => {
  it('delivered / accepted → production_done (not review_accepted)', () => {
    expect(productionStateFromLocalTaskState('delivered')).toBe('production_done');
    expect(productionStateFromLocalTaskState('accepted')).toBe('production_done');
  });

  it('running → production_running', () => {
    expect(productionStateFromLocalTaskState('running')).toBe('production_running');
  });

  it('failed → production_failed', () => {
    expect(productionStateFromLocalTaskState('failed')).toBe('production_failed');
  });

  it('blank → production_unknown', () => {
    expect(productionStateFromLocalTaskState(undefined)).toBe('production_unknown');
  });
});

describe('labels stay distinct', () => {
  it('review_pending label ≠ production_done label', () => {
    expect(reviewDecisionStateLabel('review_pending')).not.toBe(
      productionExecutionStateLabel('production_done'),
    );
    expect(reviewDecisionStateLabel('review_pending')).toBe('待审阅');
    expect(productionExecutionStateLabel('production_done')).toBe('执行完成');
  });

  it('review_accepted label ≠ production_done label', () => {
    expect(reviewDecisionStateLabel('review_accepted')).not.toBe(
      productionExecutionStateLabel('production_done'),
    );
  });
});

describe('isProductionExecutionComplete / isReviewAccepted', () => {
  it('BotTask status=review alone is NOT production complete', () => {
    expect(
      isProductionExecutionComplete({
        botTaskStatus: 'review',
        review: 'review_pending',
      }),
    ).toBe(false);
  });

  it('review_accepted alone is NOT production complete', () => {
    expect(
      isProductionExecutionComplete({
        review: 'review_accepted',
        botTaskStatus: 'done',
      }),
    ).toBe(false);
  });

  it('production_done alone IS production complete', () => {
    expect(isProductionExecutionComplete({ production: 'production_done' })).toBe(true);
  });

  it('production_done alone is NOT review accepted', () => {
    expect(
      isReviewAccepted({
        production: 'production_done',
        localProductionTaskState: 'delivered',
      }),
    ).toBe(false);
  });

  it('review_accepted alone IS review accepted', () => {
    expect(isReviewAccepted({ review: 'review_accepted' })).toBe(true);
  });
});

describe('assessReviewVsProductionAxes', () => {
  it('both omitted → not_assessable', () => {
    const a = assessReviewVsProductionAxes({});
    expect(a.outcome).toBe('not_assessable');
    expect(a.allowClaimProductionComplete).toBe(false);
    expect(a.allowClaimReviewAccepted).toBe(false);
  });

  it('BotTask review → review_pending + production_unknown; orthogonal_ok without claims', () => {
    const a = assessReviewVsProductionAxes({ botTaskStatus: 'review' });
    expect(a.review).toBe('review_pending');
    expect(a.production).toBe('production_unknown');
    expect(a.outcome).toBe('orthogonal_ok');
    expect(a.allowClaimProductionComplete).toBe(false);
  });

  it('claim production complete from status=review → review_as_production_done', () => {
    const a = assessReviewVsProductionAxes({
      botTaskStatus: 'review',
      claimProductionComplete: true,
    });
    expect(a.outcome).toBe('review_as_production_done');
    expect(a.allowClaimProductionComplete).toBe(false);
    expect(a.mismatches).toContain('claimProductionComplete');
    expect(a.message).toContain('不得冒充生产执行完成');
  });

  it('claim review accepted from local delivered → production_as_review_accepted', () => {
    const a = assessReviewVsProductionAxes({
      localProductionTaskState: 'delivered',
      claimReviewAccepted: true,
    });
    expect(a.production).toBe('production_done');
    expect(a.review).toBe('review_unknown');
    expect(a.outcome).toBe('production_as_review_accepted');
    expect(a.allowClaimReviewAccepted).toBe(false);
    expect(a.message).toContain('不得反填审阅已接受');
  });

  it('delivered + review_pending coexist: production complete allowed; review not accepted', () => {
    const a = assessReviewVsProductionAxes({
      botTaskStatus: 'review',
      localProductionTaskState: 'delivered',
    });
    expect(a.production).toBe('production_done');
    expect(a.review).toBe('review_pending');
    expect(a.outcome).toBe('orthogonal_ok');
    expect(a.allowClaimProductionComplete).toBe(true);
    expect(a.allowClaimReviewAccepted).toBe(false);
  });

  it('delivered + done: both claims allowed when orthogonal', () => {
    const a = assessReviewVsProductionAxes({
      botTaskStatus: 'done',
      localProductionTaskState: 'accepted',
      claimProductionComplete: true,
      claimReviewAccepted: true,
    });
    expect(a.production).toBe('production_done');
    expect(a.review).toBe('review_accepted');
    expect(a.outcome).toBe('orthogonal_ok');
    expect(a.allowClaimProductionComplete).toBe(true);
    expect(a.allowClaimReviewAccepted).toBe(true);
  });

  it('running local + review_pending: neither complete', () => {
    const a = assessReviewVsProductionAxes({
      botTaskStatus: 'review',
      localProductionTaskState: 'running',
      claimProductionComplete: true,
    });
    expect(a.production).toBe('production_running');
    expect(a.review).toBe('review_pending');
    expect(a.outcome).toBe('review_as_production_done');
    expect(a.allowClaimProductionComplete).toBe(false);
  });
});

describe('gateProductionCompleteClaim', () => {
  it('blocks BotTask status=review', () => {
    const g = gateProductionCompleteClaim({ botTaskStatus: 'review' });
    expect(g.allow).toBe(false);
    expect(g.axes.outcome).toBe('review_as_production_done');
  });

  it('allows local delivered without inventing review', () => {
    const g = gateProductionCompleteClaim({
      localProductionTaskState: 'delivered',
    });
    expect(g.allow).toBe(true);
    expect(g.axes.production).toBe('production_done');
    expect(g.axes.review).toBe('review_unknown');
  });

  it('blocks review_accepted without production_done', () => {
    const g = gateProductionCompleteClaim({
      botTaskStatus: 'done',
      review: 'review_accepted',
    });
    expect(g.allow).toBe(false);
  });
});

describe('data props', () => {
  it('exposes distinct data attr', () => {
    const props = reviewVsProductionStatusDataProps('review_as_production_done');
    expect(props[REVIEW_VS_PRODUCTION_STATUS_ATTR]).toBe('review_as_production_done');
  });
});

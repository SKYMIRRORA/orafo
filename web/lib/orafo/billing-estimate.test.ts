import { describe, expect, it } from 'vitest';
import { billingEstimateCount, BILLING_ESTIMATES, PUBLISHED_PRICE_CATALOG } from './billing-estimate';

describe('membership estimate snapshot', () => {
  it('pins the estimates to the published price catalog', () => {
    expect(PUBLISHED_PRICE_CATALOG).toBe('api-cost-2026-10-19');
    expect(BILLING_ESTIMATES.image).toEqual({ model: 'image-01', params: '1024×1024 单张', credits: 25 });
    expect(BILLING_ESTIMATES.video480.credits).toBe(2310);
    expect(BILLING_ESTIMATES.video720.credits).toBe(4970);
    expect(BILLING_ESTIMATES.video1080.credits).toBe(12390);
  });

  it('derives counts with floor semantics and rejects invalid inputs', () => {
    expect(billingEstimateCount(100000, BILLING_ESTIMATES.image)).toBe(4000);
    expect(billingEstimateCount(100000, BILLING_ESTIMATES.video480)).toBe(43);
    expect(billingEstimateCount(24, BILLING_ESTIMATES.image)).toBe(0);
    expect(billingEstimateCount(100, { model: 'x', params: 'y', credits: 0 })).toBe(0);
    expect(billingEstimateCount(-1, BILLING_ESTIMATES.image)).toBe(0);
  });
});

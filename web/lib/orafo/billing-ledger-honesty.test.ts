import { describe, expect, it } from 'vitest';
import {
  BILLING_LEDGER_SEPARATION_NOTE,
  BILLING_MANAGE_ACCOUNT_NOTE,
  MODEL_DESK_LEAD,
  MODEL_DESK_LEDGER_NOTE,
  billingManageHonestyNote,
  modelDeskHonestyLead,
} from './billing-ledger-honesty';

describe('BL2 billing ledger honesty copy', () => {
  it('keeps manage and model-desk notes explicit about separate ledgers', () => {
    expect(BILLING_LEDGER_SEPARATION_NOTE).toContain('不同账本');
    expect(BILLING_LEDGER_SEPARATION_NOTE).toContain('无统一流水');
    expect(BILLING_MANAGE_ACCOUNT_NOTE).toContain('发票与收据暂不支持线上开具');
    expect(MODEL_DESK_LEDGER_NOTE).toContain('不是账单流水');
    expect(MODEL_DESK_LEAD).toContain('启用只放开资料层');
    expect(billingManageHonestyNote()).toBe(BILLING_MANAGE_ACCOUNT_NOTE);
    expect(modelDeskHonestyLead()).toBe(MODEL_DESK_LEAD);
  });

  it('does not claim a unified ledger API exists', () => {
    for (const text of [BILLING_MANAGE_ACCOUNT_NOTE, MODEL_DESK_LEAD]) {
      expect(text).not.toMatch(/统一账本 API|已打通流水|合并账单/);
    }
  });
});

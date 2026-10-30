/** BL2 honesty: billing manage vs developer model-desk usage are separate ledgers. */
export const BILLING_LEDGER_SEPARATION_NOTE =
  "账户余额与订单以账单页为准，与开发者模型台的调用用量分属不同账本，当前无统一流水；模型用量请到开发者模型台单独核对。";

export const BILLING_MANAGE_ACCOUNT_NOTE =
  "发票与收据暂不支持线上开具；" + BILLING_LEDGER_SEPARATION_NOTE;

export const MODEL_DESK_LEDGER_NOTE =
  "本台展示的是模型资料与调用登记分类，不是账单流水。账户余额与订单在账单页核对；两边分属不同账本，当前无统一流水。";

export const MODEL_DESK_LEAD =
  "管理模型资料与接入状态。启用只放开资料层；通道、单价与密钥仍各自核对。" + MODEL_DESK_LEDGER_NOTE;

export function billingManageHonestyNote(): string {
  return BILLING_MANAGE_ACCOUNT_NOTE;
}

export function modelDeskHonestyLead(): string {
  return MODEL_DESK_LEAD;
}

// R-1029-02 W10：会员与加油包的「约可生成数量」按同一份已发布价目快照估算。
// 实际生成仍以服务端原报价为准；这里只让页面文案与价目版本一致，不改变
// 计费、冻结或扣款逻辑。
export const PUBLISHED_PRICE_CATALOG = 'api-cost-2026-10-19';
export const PUBLISHED_PRICE_CATALOG_DATE = '2026-10-19';

export type BillingEstimateRow = { model: string; params: string; credits: number };

export const BILLING_ESTIMATES = {
  image: { model: 'image-01', params: '1024×1024 单张', credits: 25 },
  video480: { model: 'Seedance 2.0', params: '480P · 5 秒 · 16:9 · 无视频输入', credits: 2310 },
  video720: { model: 'Seedance 2.0', params: '720P · 5 秒 · 16:9 · 无视频输入', credits: 4970 },
  video1080: { model: 'Seedance 2.0', params: '1080P · 5 秒 · 16:9 · 无视频输入', credits: 12390 },
} as const satisfies Record<string, BillingEstimateRow>;

export function billingEstimateCount(credits: number, row: BillingEstimateRow): number {
  if (!Number.isSafeInteger(credits) || credits < 0 || !Number.isSafeInteger(row.credits) || row.credits < 1) return 0;
  return Math.floor(credits / row.credits);
}

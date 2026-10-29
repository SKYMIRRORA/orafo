import { describe, expect, it } from 'vitest';
import { topupPrice, formatMoney, checkoutFor, filterBillingOrders, type BillingOrder } from './billing';
const order = (patch: Partial<BillingOrder>): BillingOrder => ({ id: 'aaaa1111-1111-4111-8111-111111111111', kind: 'topup', tier: '加油包', cycle: '', credits: 100000, amountFen: 12000, status: 'pending', createdAt: '2026-10-28T01:00:00Z', ...patch });
describe('billing prices',()=>{
 it('matches retail, monthly and annual purchase rates in fen',()=>{expect(topupPrice(100000)).toBe(12000);expect(topupPrice(100000,'month')).toBe(11000);expect(topupPrice(100000,'year')).toBe(10500);expect(formatMoney(10500)).toBe('105')});
 it('builds resumable payment links only for HTTPS checkout',()=>{expect(checkoutFor('https://checkout.example/pay?source=orafo','order-1')).toBe('https://checkout.example/pay?source=orafo&order_id=order-1');expect(checkoutFor('javascript:alert(1)','order-1')).toBeUndefined();expect(checkoutFor(undefined,'order-1')).toBeUndefined();expect(checkoutFor('https://user:secret@checkout.example/pay','order-1')).toBeUndefined();expect(checkoutFor('https://checkout.example/pay#private','order-1')).toBeUndefined()});
});
describe('order list filtering',()=>{
 const rows = [order({ id: 'aaaa1111-1111-4111-8111-111111111111', status: 'pending' }), order({ id: 'bbbb2222-2222-4222-8222-222222222222', status: 'paid' }), order({ id: 'cccc3333-3333-4333-8333-333333333333', status: 'cancelled' })];
 it('searches by full id and filters by status without mutating',()=>{
  expect(filterBillingOrders(rows, '', 'all')).toHaveLength(3);
  expect(filterBillingOrders(rows, 'bbbb', 'all').map(o => o.id)).toEqual(['bbbb2222-2222-4222-8222-222222222222']);
  expect(filterBillingOrders(rows, '', 'pending').map(o => o.status)).toEqual(['pending']);
  expect(filterBillingOrders(rows, '', 'paid')).toHaveLength(1);
  expect(filterBillingOrders(rows, '不存在', 'all')).toEqual([]);
  expect(filterBillingOrders(rows, '', 'all')).not.toBe(rows);
  expect(filterBillingOrders([], 'x', 'all')).toEqual([]);
 });
});

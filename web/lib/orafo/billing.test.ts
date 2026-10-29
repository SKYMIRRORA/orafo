import { describe, expect, it } from 'vitest';
import { topupPrice, formatMoney, checkoutFor } from './billing';
describe('billing prices',()=>{
 it('matches retail, monthly and annual purchase rates in fen',()=>{expect(topupPrice(100000)).toBe(12000);expect(topupPrice(100000,'month')).toBe(11000);expect(topupPrice(100000,'year')).toBe(10500);expect(formatMoney(10500)).toBe('105')});
 it('builds resumable payment links only for HTTPS checkout',()=>{expect(checkoutFor('https://checkout.example/pay?source=orafo','order-1')).toBe('https://checkout.example/pay?source=orafo&order_id=order-1');expect(checkoutFor('javascript:alert(1)','order-1')).toBeUndefined();expect(checkoutFor(undefined,'order-1')).toBeUndefined();expect(checkoutFor('https://user:secret@checkout.example/pay','order-1')).toBeUndefined();expect(checkoutFor('https://checkout.example/pay#private','order-1')).toBeUndefined()});
});

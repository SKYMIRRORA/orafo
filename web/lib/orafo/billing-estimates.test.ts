import {describe,it,expect} from 'vitest';
import {billingEstimates} from './billing-estimates';
describe('billing estimates use original quote lines',()=>{
 const quote={version:'current',estimate:false,credits:100,lines:[25,15,20,40].map((cost,i)=>({sku:String(i),model:'actual-'+i,calls:1,perCall:cost,credits:cost}))};
 it('keeps actual models and rates',()=>{expect(billingEstimates(quote).video480.perCall).toBe(15);expect(billingEstimates(quote).version).toBe('current')});
 it('refuses partial or uncertain prices rather than using old constants',()=>{expect(()=>billingEstimates({...quote,lines:quote.lines.slice(0,3)})).toThrow();expect(()=>billingEstimates({...quote,estimate:true})).toThrow();expect(()=>billingEstimates({...quote,lines:quote.lines.map(x=>({...x,perCall:0}))})).toThrow()});
});

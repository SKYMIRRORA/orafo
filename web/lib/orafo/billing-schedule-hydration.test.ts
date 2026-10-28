import {describe,expect,it} from 'vitest';
import {createBillingScheduleHydrator} from '../../components/billing-change-planner';
const stored={active:true,targetTier:'yufeng',targetCycle:'year' as const};
describe('billing schedule initial preferences',()=>{
 it('hydrates the saved tier and cycle only on the first successful read',()=>{const initial=createBillingScheduleHydrator();expect(initial.read(stored)).toEqual({target:'yufeng',cycle:'year'});expect(initial.read({...stored,targetTier:'lingxu'})).toBeNull()});
 it('never overwrites edits made while the original GET is pending, including an ABA edit',async()=>{
  const initial=createBillingScheduleHydrator();let form={target:'chenghuai',cycle:'month' as 'month'|'year'},resolve!:(item:typeof stored)=>void;const pendingGET=new Promise<typeof stored>(done=>{resolve=done});
  const read=pendingGET.then(item=>{const value=initial.read(item);if(value)form=value});
  initial.edit();form={target:'lingxu',cycle:'year'};initial.edit();form={target:'chenghuai',cycle:'month'};
  resolve(stored);await read;expect(form).toEqual({target:'chenghuai',cycle:'month'});expect(initial.read(stored)).toBeNull();
 });
 it('keeps a later refresh from changing the current selection after an initial empty schedule',()=>{const initial=createBillingScheduleHydrator();expect(initial.read(null)).toBeNull();expect(initial.read(stored)).toBeNull()});
});

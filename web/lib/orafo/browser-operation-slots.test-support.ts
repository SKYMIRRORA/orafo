import { vi } from 'vitest';
import type { BrowserOperationSlots } from './browser-operation-slots';
// Deterministic journal/error tests only. Real IDB transaction exclusion is
// exercised in two independent browser pages, never inferred from this fake.
export function operationSlotFake() {
  const values=new Map<string,string>(),initialized=new Set<string>();
  const read:BrowserOperationSlots['read']=vi.fn(async(key,current=()=>{})=>{current();return{initialized:initialized.has(key)||values.has(key),raw:values.get(key)??null};});
  const compareAndSet:BrowserOperationSlots['compareAndSet']=vi.fn(async(key,expected,next,current=()=>{})=>{current();const actual=await read(key,current);current();if(actual.initialized!==expected.initialized||actual.raw!==expected.raw)return false;initialized.add(key);if(next===null)values.delete(key);else values.set(key,next);return true;});
  const legacyValues=new Map<string,string>();
  const storage={getItem:(key:string)=>legacyValues.get(key)??null,setItem:(key:string,value:string)=>{legacyValues.set(key,value);},removeItem:(key:string)=>{legacyValues.delete(key);}} as Storage;
  return{values,legacyValues,storage,slots:{read,compareAndSet} as BrowserOperationSlots,initialized};
}

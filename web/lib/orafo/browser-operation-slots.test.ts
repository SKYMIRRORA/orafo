import { afterEach,expect,it,vi } from 'vitest';
import { compareAndSetBrowserOperationSlot as cas,readBrowserOperationSlot as read,BrowserOperationSlotUnavailable } from './browser-operation-slots';
function idb() {
  const requests:{kind:string;request:IDBRequest;value?:unknown}[]=[];
  const tx={oncomplete:null,onabort:null,onerror:null,abort:vi.fn(()=>queueMicrotask(()=>tx.onabort?.({} as Event))),objectStore:()=>({get:()=>request('get'),put:(value:unknown)=>request('put',value)})} as unknown as IDBTransaction;
  const request=(kind:string,value?:unknown)=>{const request={onsuccess:null,onerror:null,result:undefined} as unknown as IDBRequest;requests.push({kind,request,value});return request;};
  const db={objectStoreNames:{contains:()=>true},transaction:vi.fn(()=>tx),close:vi.fn(),onversionchange:null} as unknown as IDBDatabase;
  const openRequest={result:db,onsuccess:null,onerror:null,onblocked:null,onupgradeneeded:null} as unknown as IDBOpenDBRequest;
  vi.stubGlobal('isSecureContext',true);vi.stubGlobal('indexedDB',{open:()=>{queueMicrotask(()=>openRequest.onsuccess?.({} as Event));return openRequest;}});
  const success=(index:number,result:unknown)=>{Object.assign(requests[index].request,{result});requests[index].request.onsuccess?.({} as Event);};
  return{requests,tx,db,success,openRequest};
}
afterEach(()=>{vi.unstubAllGlobals();vi.useRealTimers();});
it('CAS resolves only after same-transaction readback AND commit, using strict durable readwrite',async()=>{
  const h=idb();let resolved=false;const result=cas('test:scope',{initialized:false,raw:null},'original').then(value=>{resolved=true;return value;});
  await vi.waitFor(()=>expect(h.requests).toHaveLength(1));h.success(0,undefined);expect(h.requests[1]).toMatchObject({kind:'put',value:{version:1,raw:'original'}});h.success(1,undefined);h.success(2,{version:1,raw:'original'});
  await Promise.resolve();expect(resolved).toBe(false);expect(h.db.transaction).toHaveBeenCalledWith('slots','readwrite',{durability:'strict'});
  h.tx.oncomplete?.({} as Event);expect(await result).toBe(true);expect(h.db.close).toHaveBeenCalledOnce();
});
it('CAS mismatch never puts and returns false only after transaction completion',async()=>{
  const h=idb(),result=cas('scope',{initialized:false,raw:null},'B');await vi.waitFor(()=>expect(h.requests).toHaveLength(1));h.success(0,{version:1,raw:'A'});expect(h.requests).toHaveLength(1);h.tx.oncomplete?.({} as Event);expect(await result).toBe(false);
});
it('stored null is initialized and cannot be mistaken for an absent legacy slot',async()=>{
  const h=idb(),result=read('scope');await vi.waitFor(()=>expect(h.requests).toHaveLength(1));h.success(0,{version:1,raw:null});h.tx.oncomplete?.({} as Event);expect(await result).toEqual({initialized:true,raw:null});
});
for(const failure of ['abort','quota','bad-readback'])it(`transaction ${failure} never acknowledges a prepared operation`,async()=>{
  const h=idb(),result=cas('scope',{initialized:false,raw:null},'A');const rejected=expect(result).rejects.toBeInstanceOf(BrowserOperationSlotUnavailable);await vi.waitFor(()=>expect(h.requests).toHaveLength(1));
  if(failure==='abort')h.tx.onabort?.({} as Event);
  else {h.success(0,undefined);if(failure==='quota')h.requests[1].request.onerror?.({} as Event);else{h.success(1,undefined);h.success(2,{version:1,raw:'different'});}}
  await rejected;expect(h.db.close).toHaveBeenCalledOnce();
});
it('scope is rechecked after durable commit and a late scope change cannot authorize dispatch',async()=>{
  const h=idb();let current=true;const result=cas('scope',{initialized:false,raw:null},'A',()=>{if(!current)throw new Error('scope changed');});const rejected=expect(result).rejects.toThrow('scope changed');await vi.waitFor(()=>expect(h.requests).toHaveLength(1));h.success(0,undefined);h.success(1,undefined);h.success(2,{version:1,raw:'A'});current=false;h.tx.oncomplete?.({} as Event);await rejected;
});
it('missing IDB and insecure contexts fail closed',async()=>{
  vi.stubGlobal('isSecureContext',false);await expect(read('scope')).rejects.toBeInstanceOf(BrowserOperationSlotUnavailable);vi.stubGlobal('isSecureContext',true);vi.stubGlobal('indexedDB',undefined);await expect(cas('scope',{initialized:false,raw:null},'A')).rejects.toBeInstanceOf(BrowserOperationSlotUnavailable);
});

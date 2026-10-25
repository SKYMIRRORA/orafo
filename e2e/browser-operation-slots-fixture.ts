import type { Page } from '@playwright/test';
export const operationSlotsDB='orafo:browser-operation-slots:v1';
export async function readOperationSlots(page:Page,prefix:string){return page.evaluate(async({dbName,prefix})=>new Promise<Record<string,string>>((resolve,reject)=>{const open=indexedDB.open(dbName,1);open.onsuccess=()=>{const db=open.result;if(!db.objectStoreNames.contains('slots')){db.close();resolve({});return;}const tx=db.transaction('slots','readonly'),out:Record<string,string>={},cursor=tx.objectStore('slots').openCursor();cursor.onsuccess=()=>{const row=cursor.result;if(row){if(typeof row.key==='string'&&row.key.startsWith(prefix)&&typeof row.value?.raw==='string')out[row.key]=row.value.raw;row.continue();}};tx.oncomplete=()=>{db.close();resolve(out);};tx.onabort=()=>{db.close();reject(tx.error);};};open.onerror=()=>reject(open.error);}),{dbName:operationSlotsDB,prefix});}
export async function readOperationSlot(page:Page,key:string){return page.evaluate(async({dbName,key})=>new Promise<string|null>((resolve,reject)=>{const open=indexedDB.open(dbName,1);open.onsuccess=()=>{const db=open.result;if(!db.objectStoreNames.contains('slots')){db.close();resolve(null);return;}const tx=db.transaction('slots','readonly'),get=tx.objectStore('slots').get(key);get.onsuccess=()=>{const raw=get.result?.raw??null;tx.oncomplete=()=>{db.close();resolve(raw);};};tx.onabort=()=>{db.close();reject(tx.error);};};open.onerror=()=>reject(open.error);}),{dbName:operationSlotsDB,key});}
export async function failOperationSlots(page:Page,mode:'missing'|'abort'|'quota'){
  await page.evaluate(({name,mode})=>{
    if(mode==='missing'){Object.defineProperty(globalThis,'indexedDB',{configurable:true,value:undefined});return;}
    const original=IDBDatabase.prototype.transaction;
    IDBDatabase.prototype.transaction=function(...args:Parameters<IDBDatabase['transaction']>){
      if(this.name===name&&args[1]==='readwrite'){
        if(mode==='quota')throw new DOMException('fixture quota','QuotaExceededError');
        const tx=original.apply(this,args);queueMicrotask(()=>tx.abort());return tx;
      }
      return original.apply(this,args);
    } as IDBDatabase['transaction'];
  },{name:operationSlotsDB,mode});
}

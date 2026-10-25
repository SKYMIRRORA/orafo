// These two original-operation journals share only the browser coordination
// primitive. Their payloads, bindings, recovery and HTTP remain independent.
export class BrowserSlotLockUnavailable extends Error {
  constructor(){super('当前浏览器无法安全协调多个标签页，没有发送请求；已保存的原操作仍可查询。');}
}
export function requireBrowserSlotLock(): LockManager {
  try{if(!globalThis.isSecureContext||typeof navigator==='undefined'||typeof navigator.locks?.request!=='function')throw new BrowserSlotLockUnavailable();return navigator.locks;}
  catch{throw new BrowserSlotLockUnavailable();}
}
export async function withBrowserSlotLock<T>(name:string,assertCurrent:()=>void,action:()=>T|Promise<T>):Promise<T>{
  if(!name.startsWith('orafo:personal-command:v1:')&&!name.startsWith('orafo:skill-manual-project:v2:'))throw new Error('原操作存储位置无法核对，没有发送请求。');
  const locks=requireBrowserSlotLock();let entered=false;
  try{return await locks.request(name,{mode:'exclusive'},lock=>{
    entered=true;if(!lock||lock.name!==name||lock.mode!=='exclusive')throw new BrowserSlotLockUnavailable();
    assertCurrent();return action();
  });}catch(cause){if(!entered)throw new BrowserSlotLockUnavailable();throw cause;}
}

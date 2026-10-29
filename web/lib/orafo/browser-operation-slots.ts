// The transaction, rather than a renderer's localStorage cache, owns this slot.
// A stored null is an initialized tombstone: never import legacy storage again.
export type BrowserOperationSlotSnapshot = { initialized: boolean; raw: string | null };
export class BrowserOperationSlotUnavailable extends Error {
  constructor() { super('当前浏览器无法持久核对原操作，没有发送新请求；已保存的原编号仍可查询。'); }
}
export const BROWSER_OPERATION_SLOTS_DATABASE = 'orafo:browser-operation-slots:v1';
const store = 'slots', budget = 3000;
function validateKey(key: string) {
  if (!key || key.length > 4096 || key.includes('\0')) throw new BrowserOperationSlotUnavailable();
}
function decode(value: unknown): BrowserOperationSlotSnapshot {
  if (value === undefined) return { initialized: false, raw: null };
  if (!value || typeof value !== 'object' || Object.keys(value).length !== 2 || !('version' in value) || value.version !== 1 || !('raw' in value) || value.raw !== null && typeof value.raw !== 'string') throw new BrowserOperationSlotUnavailable();
  return { initialized: true, raw: value.raw as string | null };
}
function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    let request: IDBOpenDBRequest, settled = false;
    const fail = () => { if (!settled) { settled = true; clearTimeout(timer); reject(new BrowserOperationSlotUnavailable()); } };
    const timer = setTimeout(fail, budget);
    try { if (!globalThis.isSecureContext || !globalThis.indexedDB) throw new Error(); request = indexedDB.open(BROWSER_OPERATION_SLOTS_DATABASE, 1); }
    catch { fail(); return; }
    request.onupgradeneeded = () => { try { if (!request.result.objectStoreNames.contains(store)) request.result.createObjectStore(store); } catch { request.transaction?.abort(); fail(); } };
    request.onerror = fail; request.onblocked = fail;
    request.onsuccess = () => {
      const db = request.result; db.onversionchange = () => db.close();
      if (settled) { db.close(); return; }
      settled = true; clearTimeout(timer); resolve(db);
    };
  });
}
async function transaction<T>(key: string, assertCurrent: () => void, write: boolean, action: (objectStore: IDBObjectStore, finish: (value: T) => void, fail: (cause?: unknown) => void) => void): Promise<T> {
  validateKey(key); assertCurrent();
  const db = await open();
  try {
    assertCurrent();
    return await new Promise<T>((resolve, reject) => {
      let tx: IDBTransaction, result: T, ready = false, failure: unknown, settled = false;
      const rejectOnce = (cause: unknown) => { if (!settled) { settled = true; clearTimeout(timer); reject(cause); } };
      const fail = (cause?: unknown) => { failure = cause ?? new BrowserOperationSlotUnavailable(); try { tx?.abort(); } catch { rejectOnce(failure); } };
      const timer = setTimeout(() => fail(), budget);
      try { tx = write ? db.transaction(store, 'readwrite', { durability: 'strict' }) : db.transaction(store, 'readonly'); }
      catch { rejectOnce(new BrowserOperationSlotUnavailable()); return; }
      tx.onabort = () => rejectOnce(failure ?? new BrowserOperationSlotUnavailable());
      tx.onerror = () => { failure ??= new BrowserOperationSlotUnavailable(); };
      tx.oncomplete = () => {
        if (settled) return;
        try { assertCurrent(); if (!ready) throw new BrowserOperationSlotUnavailable(); settled = true; clearTimeout(timer); resolve(result); }
        catch (cause) { rejectOnce(cause); }
      };
      try { action(tx.objectStore(store), value => { assertCurrent(); result = value; ready = true; }, fail); }
      catch (cause) { fail(cause); }
    });
  } finally { db.close(); }
}
export function readBrowserOperationSlot(key: string, assertCurrent: () => void = () => {}): Promise<BrowserOperationSlotSnapshot> {
  return transaction(key, assertCurrent, false, (objectStore, finish, fail) => {
    const request = objectStore.get(key);
    request.onsuccess = () => { try { assertCurrent(); finish(decode(request.result)); } catch (cause) { fail(cause); } };
    request.onerror = () => fail();
  });
}
export function compareAndSetBrowserOperationSlot(key: string, expected: BrowserOperationSlotSnapshot, next: string | null, assertCurrent: () => void = () => {}): Promise<boolean> {
  if (typeof next !== 'string' && next !== null || typeof next === 'string' && next.length > 2 * 1024 * 1024 || !expected.initialized && expected.raw !== null) return Promise.reject(new BrowserOperationSlotUnavailable());
  return transaction(key, assertCurrent, true, (objectStore, finish, fail) => {
    const request = objectStore.get(key);
    request.onsuccess = () => {
      try {
        assertCurrent(); const actual = decode(request.result);
        if (actual.initialized !== expected.initialized || actual.raw !== expected.raw) { finish(false); return; }
        const put = objectStore.put({ version: 1, raw: next }, key);
        put.onerror = () => fail();
        put.onsuccess = () => {
          const check = objectStore.get(key);
          check.onerror = () => fail();
          check.onsuccess = () => { try { assertCurrent(); const saved = decode(check.result); if (!saved.initialized || saved.raw !== next) throw new BrowserOperationSlotUnavailable(); finish(true); } catch (cause) { fail(cause); } };
        };
      } catch (cause) { fail(cause instanceof DOMException ? undefined : cause); }
    };
    request.onerror = () => fail();
  });
}
export type BrowserOperationSlots = { read: typeof readBrowserOperationSlot; compareAndSet: typeof compareAndSetBrowserOperationSlot };
export const browserOperationSlots: BrowserOperationSlots = { read: readBrowserOperationSlot, compareAndSet: compareAndSetBrowserOperationSlot };

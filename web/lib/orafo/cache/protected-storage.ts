export type ProtectedStorage = Pick<Storage, 'getItem' | 'setItem'>;

export class ProtectedStorageError extends Error {
  constructor(message = '本机无法保留恢复身份或未发送内容，本次没有提交。请检查浏览器存储后重试。') { super(message); this.name = 'ProtectedStorageError'; }
}

/** Protected data is never silently truncated, evicted or treated as a cache miss. */
export function readProtected(storage: ProtectedStorage | null, key: string): string | null {
  if (!storage) throw new ProtectedStorageError();
  try { return storage.getItem(key); } catch { throw new ProtectedStorageError(); }
}

/** A successful setItem alone does not prove that the original recovery ID survived. */
export function writeProtected(storage: ProtectedStorage | null, key: string, value: string): void {
  if (!storage) throw new ProtectedStorageError();
  try { storage.setItem(key, value); if (storage.getItem(key) !== value) throw new Error('verification failed'); }
  catch { throw new ProtectedStorageError(); }
}

export function browserProtectedStorage(): ProtectedStorage | null {
  try { return typeof localStorage === 'undefined' ? null : localStorage; } catch { return null; }
}

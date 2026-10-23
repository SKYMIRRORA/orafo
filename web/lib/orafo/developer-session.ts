import type { Session } from './types';

export type DeveloperSessionGrant = { userId: string; workspaceId: string; developer: boolean };
export type DeveloperSessionSnapshot = { session: Session; epoch: number; ready: boolean };

// A permission refresh must not remember a returned CSRF token before its
// identity/epoch has been checked. Login and normal API recovery remain separate.
export async function readDeveloperSession(fetchImpl: typeof fetch = fetch): Promise<DeveloperSessionGrant | null> {
  const response = await fetchImpl('/api/v1/auth/session', { method: 'GET', credentials: 'same-origin', cache: 'no-store' });
  if (response.status === 401) return null;
  if (!response.ok) throw new Error('开发者权限暂时无法核对');
  const value: unknown = await response.json();
  if (!value || typeof value !== 'object') throw new Error('会话身份无法核对');
  const session = value as Partial<Session>;
  if (typeof session.user?.id !== 'string' || !session.user.id || typeof session.workspace?.id !== 'string' || !session.workspace.id) throw new Error('会话身份无法核对');
  return { userId: session.user.id, workspaceId: session.workspace.id, developer: session.developer === true };
}

export function expiredDeveloperSession(session: Session): Session {
  return session.developer === false ? session : { ...session, developer: false };
}

function sameSnapshot(left: DeveloperSessionSnapshot, right: DeveloperSessionSnapshot | null): boolean {
  return !!right && right.ready && right.epoch === left.epoch
    && right.session.user.id === left.session.user.id
    && right.session.workspace.id === left.session.workspace.id;
}

export function createDeveloperSessionRefresh(options: {
  current: () => DeveloperSessionSnapshot | null;
  load: () => Promise<DeveloperSessionGrant | null>;
  apply: (grant: { developer: boolean; expired: boolean }) => void;
}): () => Promise<boolean> {
  let pending: { snapshot: DeveloperSessionSnapshot; promise: Promise<boolean> } | null = null;
  return () => {
    const snapshot = options.current();
    if (!snapshot?.ready) return Promise.resolve(false);
    if (pending && sameSnapshot(pending.snapshot, snapshot)) return pending.promise;
    const promise = Promise.resolve().then(options.load).then(fresh => {
      if (!sameSnapshot(snapshot, options.current())) return false;
      const developer = fresh?.userId === snapshot.session.user.id && fresh.workspaceId === snapshot.session.workspace.id && fresh.developer === true;
      options.apply({ developer, expired: fresh === null });
      return developer;
    }).catch(error => {
      if (!sameSnapshot(snapshot, options.current())) return false;
      throw error;
    }).finally(() => {
      if (pending?.promise === promise) pending = null;
    });
    pending = { snapshot, promise };
    return promise;
  };
}

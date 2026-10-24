import { describe, expect, it, vi } from 'vitest';
import { createDeveloperSessionRefresh, expiredDeveloperSession, readDeveloperSession, type DeveloperSessionGrant, type DeveloperSessionSnapshot } from './developer-session';
import type { Session } from './types';

function session(userId = 'user-1', workspaceId = 'workspace-1', developer = true): Session {
  return { role: 'owner', user: { id: userId, name: '创作者', role: 'owner' }, workspace: { id: workspaceId, name: '工作室', role: 'owner' }, csrfToken: 'retained-csrf', developer };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (error: Error) => void;
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
}

const granted: DeveloperSessionGrant = { userId: 'user-1', workspaceId: 'workspace-1', developer: true };

describe('fresh developer session lookup', () => {
  it('uses a fresh same-origin session read and returns no CSRF or account payload', async () => {
    const fetchImpl = vi.fn(async () => new Response(JSON.stringify(session())));
    expect(await readDeveloperSession(fetchImpl)).toEqual(granted);
    expect(fetchImpl).toHaveBeenCalledExactlyOnceWith('/api/v1/auth/session', { method: 'GET', credentials: 'same-origin', cache: 'no-store' });
  });

  it('fails closed for an old server or a non-boolean developer claim', async () => {
    for (const developer of [undefined, 'true', 1, false]) {
      const fetchImpl = vi.fn(async () => new Response(JSON.stringify({ ...session(), developer })));
      expect((await readDeveloperSession(fetchImpl))?.developer).toBe(false);
    }
  });

  it('distinguishes an expired session from network, server and malformed-response failures', async () => {
    expect(await readDeveloperSession(vi.fn(async () => new Response(null, { status: 401 })))).toBeNull();
    await expect(readDeveloperSession(vi.fn(async () => new Response(null, { status: 503 })))).rejects.toThrow();
    await expect(readDeveloperSession(vi.fn(async () => { throw new Error('offline'); }))).rejects.toThrow('offline');
    for (const value of [{}, null, { user: { id: 'user-1' }, workspace: {} }]) {
      const fetchImpl = vi.fn(async () => new Response(JSON.stringify(value)));
      await expect(readDeveloperSession(fetchImpl)).rejects.toThrow();
    }
  });
});

describe('developer permission refresh concurrency', () => {
  it('coalesces simultaneous center and focus checks for the same epoch', async () => {
    const response = deferred<DeveloperSessionGrant | null>();
    const load = vi.fn(() => response.promise);
    const apply = vi.fn();
    const snapshot: DeveloperSessionSnapshot = { session: session(), epoch: 1, ready: true };
    const refresh = createDeveloperSessionRefresh({ current: () => snapshot, load, apply });
    const first = refresh();
    expect(refresh()).toBe(first);
    response.resolve(granted);
    expect(await first).toBe(true);
    expect(load).toHaveBeenCalledTimes(1);
    expect(apply).toHaveBeenCalledExactlyOnceWith({ developer: true, expired: false });
  });

  it('revokes the grant without replacing creator identity, role, workspace or CSRF', async () => {
    const original = session();
    const apply = vi.fn();
    const refresh = createDeveloperSessionRefresh({ current: () => ({ session: original, epoch: 1, ready: true }), load: async () => ({ ...granted, developer: false }), apply });
    expect(await refresh()).toBe(false);
    expect(apply).toHaveBeenCalledExactlyOnceWith({ developer: false, expired: false });
    expect(original).toEqual(session());
  });

  it.each(['account', 'workspace', 'epoch', 'expired', 'logout'])('ignores a delayed grant after an %s change', async change => {
    const response = deferred<DeveloperSessionGrant | null>();
    let snapshot: DeveloperSessionSnapshot | null = { session: session(), epoch: 1, ready: true };
    const apply = vi.fn();
    const refresh = createDeveloperSessionRefresh({ current: () => snapshot, load: () => response.promise, apply });
    const request = refresh();
    if (change === 'logout') snapshot = null;
    else snapshot = { session: session(change === 'account' ? 'user-2' : 'user-1', change === 'workspace' ? 'workspace-2' : 'workspace-1'), epoch: change === 'epoch' ? 2 : 1, ready: change !== 'expired' };
    response.resolve(granted);
    expect(await request).toBe(false);
    expect(apply).not.toHaveBeenCalled();
  });

  it('does not grant a different cookie identity or overwrite the open account', async () => {
    const apply = vi.fn();
    const refresh = createDeveloperSessionRefresh({ current: () => ({ session: session(), epoch: 1, ready: true }), load: async () => ({ ...granted, userId: 'other-user' }), apply });
    expect(await refresh()).toBe(false);
    expect(apply).toHaveBeenCalledExactlyOnceWith({ developer: false, expired: false });
  });

  it('marks only a confirmed current-session 401 as expired', async () => {
    const apply = vi.fn();
    const refresh = createDeveloperSessionRefresh({ current: () => ({ session: session(), epoch: 1, ready: true }), load: async () => null, apply });
    expect(await refresh()).toBe(false);
    expect(apply).toHaveBeenCalledExactlyOnceWith({ developer: false, expired: true });
  });

  it('preserves the creator session on network failure and can retry', async () => {
    const apply = vi.fn();
    const load = vi.fn().mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce(granted);
    const refresh = createDeveloperSessionRefresh({ current: () => ({ session: session(), epoch: 1, ready: true }), load, apply });
    await expect(refresh()).rejects.toThrow('offline');
    expect(apply).not.toHaveBeenCalled();
    expect(await refresh()).toBe(true);
    expect(apply).toHaveBeenCalledTimes(1);
  });

  it('does not let an old completion clear another account pending request', async () => {
    const oldResponse = deferred<DeveloperSessionGrant | null>();
    const newResponse = deferred<DeveloperSessionGrant | null>();
    let snapshot: DeveloperSessionSnapshot = { session: session(), epoch: 1, ready: true };
    const load = vi.fn().mockReturnValueOnce(oldResponse.promise).mockReturnValueOnce(newResponse.promise);
    const apply = vi.fn();
    const refresh = createDeveloperSessionRefresh({ current: () => snapshot, load, apply });
    const oldRequest = refresh();
    await Promise.resolve();
    snapshot = { session: session('user-2'), epoch: 2, ready: true };
    const newRequest = refresh();
    oldResponse.reject(new Error('old request failed'));
    expect(await oldRequest).toBe(false);
    expect(refresh()).toBe(newRequest);
    newResponse.resolve({ ...granted, userId: 'user-2' });
    expect(await newRequest).toBe(true);
    expect(load).toHaveBeenCalledTimes(2);
    expect(apply).toHaveBeenCalledTimes(1);
  });

  it('does not read permissions from an expired or logged-out phase', async () => {
    const load = vi.fn();
    const refresh = createDeveloperSessionRefresh({ current: () => ({ session: session(), epoch: 1, ready: false }), load, apply: vi.fn() });
    expect(await refresh()).toBe(false);
    expect(load).not.toHaveBeenCalled();
  });
});

describe('expired-session creator preservation', () => {
  it('removes developer visibility while retaining the same creator objects and stored original grant', () => {
    const original = session();
    const visible = expiredDeveloperSession(original);
    expect(visible.developer).toBe(false);
    expect(visible.user).toBe(original.user);
    expect(visible.workspace).toBe(original.workspace);
    expect(visible.csrfToken).toBe(original.csrfToken);
    expect(visible.role).toBe(original.role);
    expect(original.developer).toBe(true);
  });
});

import { describe, expect, it, vi } from 'vitest';
import { createDevSessionAccess } from './dev-auth';

const session = { role: 'owner', user: { id: 'u1', name: '开发工作室', role: 'owner' }, workspace: { id: 'w1', name: '本地', role: 'owner' }, csrfToken: 'csrf-new' };
describe('development session access', () => {
  it('never requests a dev session outside the enabled development profile', async () => {
    const fetchImpl = vi.fn();
    expect(await createDevSessionAccess({ enabled: false, fetchImpl }).restore()).toBeNull();
    expect(fetchImpl).not.toHaveBeenCalled();
  });
  it('coalesces simultaneous restores and sends no credentials from the browser', async () => {
    const fetchImpl = vi.fn(async () => new Response(JSON.stringify(session)));
    const onSession = vi.fn();
    const access = createDevSessionAccess({ enabled: true, fetchImpl, onSession });
    const first = access.restore();
    expect(access.restore()).toBe(first);
    expect(await first).toEqual(session);
    expect(fetchImpl).toHaveBeenCalledTimes(1);
    expect(fetchImpl.mock.calls[0]).toEqual(['/__orafo/dev-session', { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: '{}' }]);
    expect(onSession).toHaveBeenCalledWith(session);
  });
  it('can retry after a network failure, including a synchronous fetch failure', async () => {
    const fetchImpl = vi.fn().mockImplementationOnce(() => { throw new Error('offline'); }).mockResolvedValue(new Response(JSON.stringify(session)));
    const access = createDevSessionAccess({ enabled: true, fetchImpl });
    expect(await access.restore()).toBeNull();
    expect(await access.restore()).toEqual(session);
    expect(fetchImpl).toHaveBeenCalledTimes(2);
  });
  it('reuses the shared current cookie and CSRF without rotating another tab session', async () => {
    const fetchImpl = vi.fn(async () => new Response(JSON.stringify(session)));
    const onSession = vi.fn();
    expect(await createDevSessionAccess({ enabled: true, fetchImpl, onSession }).restore(true)).toEqual(session);
    expect(fetchImpl).toHaveBeenCalledExactlyOnceWith('/api/v1/auth/session', { method: 'GET', credentials: 'same-origin' });
    expect(onSession).toHaveBeenCalledWith(session);
  });
  it.each([{}, { ...session, csrfToken: '' }, { ...session, user: {} }])('does not announce an invalid session', async value => {
    const onSession = vi.fn();
    expect(await createDevSessionAccess({ enabled: true, fetchImpl: vi.fn(async () => new Response(JSON.stringify(value))), onSession }).restore()).toBeNull();
    expect(onSession).not.toHaveBeenCalled();
  });
});

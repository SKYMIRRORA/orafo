import { afterEach, describe, expect, it, vi } from 'vitest';
import { contactAddressProblem, contactCodeProblem, getLoginContacts, getLoginMethodSettings, getPublicLoginMethods, remainingCodeSeconds, requestContactBindingCode, requestLoginCode, saveLoginMethodSettings } from './contact-auth';
import { api, createHttp } from './http';
import { activateSessionScope, clearSessionScope } from './session-scope';
import { login, loginContactCode } from './auth';
import type { Session } from './types';

const account = (id: string): Session => ({ role: 'owner', user: { id, name: id, role: 'owner' }, workspace: { id: 'studio', name: '工作室', role: 'owner' }, csrfToken: `csrf-${id}` });
function deferred<T>() { let resolve!: (value: T) => void; const promise = new Promise<T>(r => { resolve = r; }); return { promise, resolve }; }
const receipt = { challengeId: 'original-challenge', expiresAt: '2026-10-27T10:05:00Z', retryAfter: 60 };
afterEach(() => { vi.restoreAllMocks(); clearSessionScope(); });

describe('contact login contract', () => {
  it('retains plus and dot email identities and accepts mainland or explicit international phone numbers', () => {
    expect(contactAddressProblem('email', 'writer+draft@example.com')).toBe('');
    expect(contactAddressProblem('email', 'first.last@example.com')).toBe('');
    expect(contactAddressProblem('email', 'not-an-email')).not.toBe('');
    expect(contactAddressProblem('email', 'Name <a@example.com>')).not.toBe('');
    expect(contactAddressProblem('phone', '+8613800138000')).toBe('');
    expect(contactAddressProblem('phone', '+14155552671')).toBe('');
    expect(contactAddressProblem('phone', '13800138000')).toBe('');
    expect(contactAddressProblem('phone', '+1234567')).not.toBe('');
    expect(contactAddressProblem('phone', '+00012345')).not.toBe('');
  });
  it('preserves leading zeros in six-digit codes and calculates cooldown across background time', () => {
    expect(contactCodeProblem('000012')).toBe('');
    expect(contactCodeProblem('12345')).not.toBe('');
    expect(contactCodeProblem('１２３４５６')).not.toBe('');
    expect(remainingCodeSeconds(160_000, 100_001)).toBe(60);
    expect(remainingCodeSeconds(160_000, 161_000)).toBe(0);
  });
  it('reads public methods separately from private account contacts and administrator settings', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({});
    await getPublicLoginMethods(); await getLoginContacts(); await getLoginMethodSettings();
    expect(request.mock.calls).toEqual([['GET', '/auth/methods'], ['GET', '/auth/contacts'], ['GET', '/auth/login-settings']]);
  });
  it('sends the explicit reviewed settings revision and never sends readiness or credentials', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({});
    await saveLoginMethodSettings({ revision: 7, emailEnabled: true, phoneEnabled: false });
    expect(request).toHaveBeenCalledExactlyOnceWith('PUT', '/auth/login-settings', { expectedRevision: 7, emailEnabled: true, phoneEnabled: false });
  });
  it('keeps login and binding purposes on distinct endpoints with the binding password only on its request', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue(receipt);
    await requestLoginCode('email', '  writer+draft@example.com  ');
    await requestContactBindingCode('phone', '+8613800138000', 'synthetic-password');
    expect(request.mock.calls).toEqual([
      ['POST', '/auth/code/request', { method: 'email', address: 'writer+draft@example.com' }],
      ['POST', '/auth/contacts/code', { method: 'phone', address: '+8613800138000', password: 'synthetic-password' }],
    ]);
  });
  it('does not accept malformed challenge receipts or retry an ambiguous send', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({ challengeId: '', expiresAt: 'bad', retryAfter: 0 });
    await expect(requestLoginCode('email', 'a@example.com')).rejects.toMatchObject({ code: 'bad_response' });
    expect(request).toHaveBeenCalledTimes(1);
    const fetchImpl = vi.fn<typeof fetch>().mockRejectedValue(new TypeError('connection interrupted'));
    await expect(createHttp({ fetchImpl }).request('POST', '/auth/code/request', { method: 'email', address: 'a@example.com' })).rejects.toMatchObject({ status: 0 });
    expect(fetchImpl).toHaveBeenCalledTimes(1);
  });
});

describe('OTP session commit fencing', () => {
  it('commits an accepted current login to the ordinary session authority', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue(account('A'));
    expect(await loginContactCode('original', '001234')).toEqual(account('A'));
    expect(request).toHaveBeenCalledExactlyOnceWith('POST', '/auth/code/login', { challengeId: 'original', code: '001234' }, undefined, { assertCurrent: expect.any(Function) });
  });
  it('rejects an OTP result after the login form was closed or replaced', async () => {
    const response = deferred<Session>(); let active = true;
    vi.spyOn(api, 'request').mockReturnValue(response.promise as never);
    const result = loginContactCode('original', '001234', () => active), failed = expect(result).rejects.toMatchObject({ code: 'auth_scope_changed' });
    active = false; response.resolve(account('A')); await failed;
  });
  it('rejects an OTP response after a different account or session generation became active', async () => {
    const response = deferred<Session>();
    vi.spyOn(api, 'request').mockReturnValue(response.promise as never);
    const result = loginContactCode('original', '001234'), failed = expect(result).rejects.toMatchObject({ code: 'auth_scope_changed' });
    activateSessionScope(account('B')); response.resolve(account('A')); await failed;
  });
  it('shares auth intent ordering with password login', async () => {
    const response = deferred<Session>();
    vi.spyOn(api, 'request').mockReturnValueOnce(response.promise as never).mockResolvedValueOnce(account('B'));
    const result = loginContactCode('original', '001234'), failed = expect(result).rejects.toMatchObject({ code: 'auth_scope_changed' });
    await login('B', 'synthetic'); response.resolve(account('A')); await failed;
  });
});

describe('private authentication routes preserve current principal', () => {
  it('business proof rejection keeps the authenticated session available without unauthorized recovery', async () => {
    activateSessionScope(account('A'));
    const onUnauthorized = vi.fn(), recoverUnauthorized = vi.fn();
    const http = createHttp({ fetchImpl: vi.fn<typeof fetch>().mockResolvedValue(Response.json({ code: 'contact_verification_failed', message: '验证码不正确或已失效' }, { status: 400 })), guardSessionScope: true, onUnauthorized, recoverUnauthorized });
    await expect(http.request('POST', '/auth/contacts', { challengeId: 'original', code: '000000' })).rejects.toMatchObject({ status: 400, code: 'contact_verification_failed' });
    expect(onUnauthorized).not.toHaveBeenCalled(); expect(recoverUnauthorized).not.toHaveBeenCalled();
  });
  it('bind and settings writes send principal headers while public OTP does not', async () => {
    activateSessionScope(account('A'));
    const fetchImpl = vi.fn<typeof fetch>().mockImplementation(async () => Response.json({ ok: true }));
    const http = createHttp({ fetchImpl, guardSessionScope: true });
    await http.request('POST', '/auth/contacts/code', {});
    await http.request('PUT', '/auth/login-settings', {});
    await http.request('POST', '/auth/code/request', {});
    const headers = fetchImpl.mock.calls.map(([, init]) => init?.headers as Record<string, string>);
    expect(headers[0]).toMatchObject({ 'X-ORAFO-Workspace-ID': 'studio', 'X-ORAFO-Actor-ID': 'A' });
    expect(headers[1]).toMatchObject({ 'X-ORAFO-Workspace-ID': 'studio', 'X-ORAFO-Actor-ID': 'A' });
    expect(headers[2]['X-ORAFO-Actor-ID']).toBeUndefined();
  });
  it('rejects a deferred private contact read from an older account', async () => {
    activateSessionScope(account('A'));
    const response = deferred<Response>();
    const http = createHttp({ fetchImpl: vi.fn<typeof fetch>().mockReturnValue(response.promise), guardSessionScope: true });
    const result = http.request('GET', '/auth/contacts'), failed = expect(result).rejects.toMatchObject({ code: 'auth_scope_changed' });
    activateSessionScope(account('B')); response.resolve(Response.json({ items: [{ address: 'private-a@example.com' }] })); await failed;
  });
});

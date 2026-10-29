import { afterEach, describe, expect, it, vi } from 'vitest';
import { acceptInvitation, currentSession, login, loginContactCode, logout, registerAccount, setupOwner } from './auth';
import { api } from './http';
import { activateSessionScope, clearSessionScope, getSessionScope } from './session-scope';
import type { Session } from './types';

const account=(id:string):Session=>({role:'owner',user:{id,name:id,role:'owner'},workspace:{id:'workspace',name:'工作室',role:'owner'},csrfToken:id});
function deferred<T>(){let resolve!:(v:T)=>void;const promise=new Promise<T>(r=>{resolve=r;});return{promise,resolve};}
afterEach(()=>{vi.restoreAllMocks();clearSessionScope();});
describe('authentication responses keep their original intent',()=>{
  it('shares the initial session read across StrictMode resolving effects and publishes one active generation',async()=>{
    const deferredRead=deferred<Session>(),request=vi.spyOn(api,'request').mockReturnValueOnce(deferredRead.promise as never);
    const originalGeneration=getSessionScope().generation,firstEffect=currentSession(),secondEffect=currentSession();
    expect(request).toHaveBeenCalledExactlyOnceWith('GET','/auth/session',undefined,undefined,{assertCurrent:expect.any(Function)});expect(secondEffect).toBe(firstEffect);
    deferredRead.resolve(account('A'));expect(await firstEffect).toEqual(account('A'));expect(await secondEffect).toEqual(account('A'));
    expect(getSessionScope().phase).toBe('active');expect(getSessionScope().generation).toBe(originalGeneration+1);
  });
  it('separates deferred reads from different generations without letting the older completion clear the current read',async()=>{
    activateSessionScope(account('A'));const old=deferred<Session>(),renewed=deferred<Session>(),request=vi.spyOn(api,'request').mockReturnValueOnce(old.promise as never).mockReturnValueOnce(renewed.promise as never);
    const first=currentSession(),rejected=expect(first).rejects.toMatchObject({code:'auth_scope_changed'});activateSessionScope(account('B'));const second=currentSession();old.resolve(account('A'));await rejected;
    expect(currentSession()).toBe(second);expect(request).toHaveBeenCalledTimes(2);renewed.resolve(account('B'));expect(await second).toEqual(account('B'));expect(getSessionScope().identity).toBe('workspace:B');
  });
  it('does not let an older login replace the latest account',async()=>{
    const old=deferred<Session>();vi.spyOn(api,'request').mockImplementationOnce(()=>old.promise as never).mockResolvedValueOnce(account('B'));
    const older=login('A','synthetic'),rejected=expect(older).rejects.toMatchObject({code:'auth_scope_changed'});await login('B','synthetic');old.resolve(account('A'));await rejected;
    expect(getSessionScope().identity).toBe('workspace:B');
  });
  it.each([
    ['setup', '/auth/setup', (guard: () => boolean) => setupOwner('A', 'synthetic', guard)],
    ['register', '/auth/register', (guard: () => boolean) => registerAccount('A', 'synthetic', guard)],
    ['login', '/auth/login', (guard: () => boolean) => login('A', 'synthetic', guard)],
    ['contact login', '/auth/code/login', (guard: () => boolean) => loginContactCode('original-challenge', '001234', guard)],
    ['invitation', '/invitations/accept', (guard: () => boolean) => acceptInvitation({ token: 'original-invitation', name: 'A', password: 'synthetic', accountMode: 'new' }, guard)],
  ] as const)('does not publish a late %s response after its form is retired', async (_kind, path, submit) => {
    activateSessionScope(account('B'));
    const before = getSessionScope(), old = deferred<Session>();
    const request = vi.spyOn(api, 'request').mockReturnValueOnce(old.promise as never), csrf = vi.spyOn(api, 'setCsrf');
    let current = true;
    const pending = submit(() => current), rejected = expect(pending).rejects.toMatchObject({ code: 'auth_scope_changed' });
    current = false;
    old.resolve(account('A'));
    await rejected;
    expect(request).toHaveBeenCalledTimes(1);
    expect(request.mock.calls[0].slice(0, 2)).toEqual(['POST', path]);
    expect(csrf).not.toHaveBeenCalled();
    expect(getSessionScope()).toBe(before);
  });
  it('publishes the current invitation registration with its explicit new-account mode', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValueOnce(account('A')), csrf = vi.spyOn(api, 'setCsrf');
    const input = { token: 'original-invitation', name: 'A', password: 'synthetic', accountMode: 'new' as const };
    expect(await acceptInvitation(input, () => true)).toEqual(account('A'));
    expect(request).toHaveBeenCalledExactlyOnceWith('POST', '/invitations/accept', input, undefined, {assertCurrent:expect.any(Function)});
    expect(csrf).toHaveBeenCalledExactlyOnceWith('A');
    expect(getSessionScope().identity).toBe('workspace:A');
  });
  it('does not let an old session read reactivate an earlier account',async()=>{
    activateSessionScope(account('A'));const old=deferred<Session>();vi.spyOn(api,'request').mockReturnValueOnce(old.promise as never);
    const reading=currentSession(),rejected=expect(reading).rejects.toMatchObject({code:'auth_scope_changed'});activateSessionScope(account('B'));old.resolve(account('A'));await rejected;
    expect(getSessionScope().identity).toBe('workspace:B');
  });
  it('does not clear a newer login when the original logout returns late',async()=>{
    activateSessionScope(account('A'));const old=deferred<unknown>();vi.spyOn(api,'request').mockReturnValueOnce(old.promise as never).mockResolvedValueOnce(account('B'));
    const exiting=logout();await login('B','synthetic');old.resolve(undefined);await exiting;
    expect(getSessionScope().identity).toBe('workspace:B');expect(getSessionScope().phase).toBe('active');
  });
});

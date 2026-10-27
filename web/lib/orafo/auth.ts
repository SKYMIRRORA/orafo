import { api, OrafoApiError } from "./http";
import type { Session } from "./types";
import { activateSessionScope, clearSessionScope, getSessionScope, notifySessionChange, suspendSessionScope } from './session-scope';
let authIntent = 0;

function remember(session: Session, intent?: number, isCurrent: () => boolean = () => true) {
  if (intent !== undefined && intent !== authIntent || !isCurrent()) throw new OrafoApiError(401, { code: 'auth_scope_changed', message: '登录操作已变化，请核对当前账号。' });
  activateSessionScope(session);
  api.setCsrf(session.csrfToken);
  if(intent!==undefined)notifySessionChange();
  return session;
}

export function authStatus() {
  return api.request<{ needsSetup: boolean }>("GET", "/auth/status");
}

export async function setupOwner(name: string, password: string, isCurrent: () => boolean = () => true) {
  const intent=++authIntent; return remember(await api.request<Session>("POST", "/auth/setup", { name, password }),intent,isCurrent);
}

export async function registerAccount(name: string, password: string, isCurrent: () => boolean = () => true) {
  const intent=++authIntent; return remember(await api.request<Session>("POST", "/auth/register", { name, password }),intent,isCurrent);
}

export async function login(name: string, password: string, isCurrent: () => boolean = () => true) {
  const intent=++authIntent; return remember(await api.request<Session>("POST", "/auth/login", { name, password }),intent,isCurrent);
}

export async function loginContactCode(challengeId: string, code: string, isCurrent: () => boolean = () => true) {
  const intent = ++authIntent, generation = getSessionScope().generation;
  const session = await api.request<Session>('POST', '/auth/code/login', { challengeId, code });
  return remember(session, intent, () => isCurrent() && getSessionScope().generation === generation);
}

export type Invitation = { workspaceName?: string; role?: string; status?: string; expiresAt?: string };

export function inspectInvitation(token: string) {
  return api.request<Invitation>("GET", `/invitations/inspect?token=${encodeURIComponent(token)}`);
}

export async function acceptInvitation(input: { token: string; name: string; password: string; accountMode?: 'existing' | 'new' }, isCurrent: () => boolean = () => true) {
  const intent=++authIntent; return remember(await api.request<Session>("POST", "/invitations/accept", input),intent,isCurrent);
}

export async function logout() {
  const intent=++authIntent;
  suspendSessionScope();
  try { await api.request("POST", "/auth/logout"); }
  finally { if(intent===authIntent) {api.setCsrf(null); clearSessionScope();notifySessionChange();} }
}

let sessionRead: {generation:number;intent:number;promise:Promise<Session|null>} | null=null;
export function currentSession(): Promise<Session | null> {
  const generation=getSessionScope().generation, intent=authIntent;
  if(sessionRead?.generation===generation&&sessionRead.intent===intent)return sessionRead.promise;
  // StrictMode can mount two resolving effects before either read completes.
  // They share one authentication read, so it publishes this generation once.
  const promise=(async()=>{
    try {
      const result=await api.request<Session>("GET", "/auth/session");
      if(generation!==getSessionScope().generation||intent!==authIntent)throw new OrafoApiError(401,{code:'auth_scope_changed',message:'登录已变化，请重新核对当前账号。'});
      return remember(result);
    } catch (error) {
      if (error instanceof OrafoApiError && error.status === 401) return null;
      throw error;
    }
  })();
  const entry={generation,intent,promise};sessionRead=entry;
  const clear=()=>{if(sessionRead===entry)sessionRead=null;};void promise.then(clear,clear);
  return promise;
}

import { api, OrafoApiError } from "./http";
import type { Session } from "./types";
import { activateSessionScope, clearSessionScope, getSessionScope, notifySessionChange, suspendSessionScope } from './session-scope';
let authIntent = 0;
export function captureAuthOperation() { return { intent: authIntent, generation: getSessionScope().generation }; }
export function authOperationCurrent(ticket: ReturnType<typeof captureAuthOperation>) { return ticket.intent === authIntent && ticket.generation === getSessionScope().generation; }
function assertAuthOperation(ticket: ReturnType<typeof captureAuthOperation>, isCurrent: () => boolean = () => true) {
  if (!authOperationCurrent(ticket) || !isCurrent()) throw new OrafoApiError(401, { code: 'auth_scope_changed', message: '登录操作已变化，请在原账号核对原请求。' });
}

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
  const intent=++authIntent, ticket=captureAuthOperation(); return remember(await api.request<Session>("POST", "/auth/setup", { name, password }, undefined, { assertCurrent: () => assertAuthOperation(ticket,isCurrent) }),intent,()=>authOperationCurrent(ticket)&&isCurrent());
}

export async function registerAccount(name: string, password: string, isCurrent: () => boolean = () => true) {
  const intent=++authIntent, ticket=captureAuthOperation(); return remember(await api.request<Session>("POST", "/auth/register", { name, password }, undefined, { assertCurrent: () => assertAuthOperation(ticket,isCurrent) }),intent,()=>authOperationCurrent(ticket)&&isCurrent());
}

export async function login(name: string, password: string, isCurrent: () => boolean = () => true) {
  const intent=++authIntent, ticket=captureAuthOperation(); return remember(await api.request<Session>("POST", "/auth/login", { name, password }, undefined, { assertCurrent: () => assertAuthOperation(ticket,isCurrent) }),intent,()=>authOperationCurrent(ticket)&&isCurrent());
}

export async function loginContactCode(challengeId: string, code: string, isCurrent: () => boolean = () => true) {
  const intent = ++authIntent, ticket=captureAuthOperation();
  const session = await api.request<Session>('POST', '/auth/code/login', { challengeId, code }, undefined, { assertCurrent: () => assertAuthOperation(ticket,isCurrent) });
  return remember(session, intent, () => isCurrent() && authOperationCurrent(ticket));
}

export type Invitation = { workspaceName?: string; role?: string; status?: string; expiresAt?: string };

export function inspectInvitation(token: string) {
  return api.request<Invitation>("GET", `/invitations/inspect?token=${encodeURIComponent(token)}`);
}

export async function acceptInvitation(input: { token: string; name: string; password: string; accountMode?: 'existing' | 'new' }, isCurrent: () => boolean = () => true) {
  const intent=++authIntent, ticket=captureAuthOperation(); return remember(await api.request<Session>("POST", "/invitations/accept", input, undefined, { assertCurrent: () => assertAuthOperation(ticket,isCurrent) }),intent,()=>authOperationCurrent(ticket)&&isCurrent());
}

export async function logout() {
  const intent=++authIntent;
  suspendSessionScope();
  const ticket=captureAuthOperation();
  try { await api.request("POST", "/auth/logout", undefined, undefined, { assertCurrent: () => assertAuthOperation(ticket) }); }
  finally { if(intent===authIntent&&authOperationCurrent(ticket)) {api.setCsrf(null); clearSessionScope();notifySessionChange();} }
}

let sessionRead: {generation:number;intent:number;promise:Promise<Session|null>} | null=null;
export function currentSession(): Promise<Session | null> {
  const original=getSessionScope(), generation=original.generation, intent=authIntent;
  if(sessionRead?.generation===generation&&sessionRead.intent===intent)return sessionRead.promise;
  // StrictMode can mount two resolving effects before either read completes.
  // They share one authentication read, so it publishes this generation once.
  const promise=(async()=>{
    try {
      const result=await api.request<Session>("GET", "/auth/session", undefined, undefined, { assertCurrent: () => assertAuthOperation({generation,intent}) });
      if(generation!==getSessionScope().generation||intent!==authIntent)throw new OrafoApiError(401,{code:'auth_scope_changed',message:'登录已变化，请重新核对当前账号。'});
      return remember(result);
    } catch (error) {
      if (error instanceof OrafoApiError && error.status === 401 && error.code !== 'auth_scope_changed') {
        const current=getSessionScope();
        const unchanged=current.generation===generation&&current.identity===original.identity&&current.phase===original.phase;
        // A current real 401 synchronously suspends active/unknown exactly once.
        // Anonymous/already-suspended scopes do not advance on that callback.
        const ownSuspension=original.phase!=='anonymous'&&original.phase!=='suspended'&&current.phase==='suspended'&&current.identity===original.identity&&current.generation===generation+1;
        if(intent===authIntent&&(unchanged||ownSuspension))return null;
        throw new OrafoApiError(401,{code:'auth_scope_changed',message:'登录已变化，请重新核对当前账号。'});
      }
      throw error;
    }
  })();
  const entry={generation,intent,promise};sessionRead=entry;
  const clear=()=>{if(sessionRead===entry)sessionRead=null;};void promise.then(clear,clear);
  return promise;
}

import type { Session } from './types';

export type SessionScope = { identity: string | null; generation: number; phase: 'unknown' | 'active' | 'suspended' | 'anonymous' };
let current: SessionScope = { identity: null, generation: 0, phase: 'unknown' };
let credential: string | null = null;
const listeners = new Set<(scope: SessionScope, previous: SessionScope) => void>();
const externalListeners = new Set<() => void>();
const NOTICE_KEY='orafo:session-change:v1';
const noticeSource=typeof crypto!=='undefined'&&crypto.randomUUID?crypto.randomUUID():`${Date.now()}:${Math.random()}`;
const seenNotices=new Set<string>();
let sessionChannel: BroadcastChannel | null=null;
export function onExternalSessionChange(listener:()=>void){externalListeners.add(listener);return()=>{externalListeners.delete(listener);};}
/** Notices carry no user content, credentials or account identity. */
export function receiveSessionNotice(value: unknown){
  if(!value||typeof value!=='object')return;
  const notice=value as {version?:unknown;source?:unknown;nonce?:unknown};
  if(notice.version!==1||typeof notice.source!=='string'||typeof notice.nonce!=='string'||notice.source===noticeSource||seenNotices.has(notice.nonce))return;
  seenNotices.add(notice.nonce);if(seenNotices.size>40)seenNotices.delete(seenNotices.values().next().value!);
  suspendSessionScope(true);for(const listener of externalListeners)listener();
}
export function notifySessionChange(){
  const notice={version:1,source:noticeSource,nonce:typeof crypto!=='undefined'&&crypto.randomUUID?crypto.randomUUID():`${Date.now()}:${Math.random()}`};
  try{sessionChannel?.postMessage(notice);}catch{/* Storage event remains available. */}
  try{if(typeof localStorage!=='undefined')localStorage.setItem(NOTICE_KEY,JSON.stringify(notice));}catch{/* Expected-principal headers still prevent cross-account requests. */}
}
if(typeof window!=='undefined'){
  window.addEventListener('storage',event=>{if(event.key!==NOTICE_KEY||!event.newValue)return;try{receiveSessionNotice(JSON.parse(event.newValue));}catch{/* Invalid notices have no authority. */}});
  try{sessionChannel=new BroadcastChannel(NOTICE_KEY);sessionChannel.onmessage=event=>receiveSessionNotice(event.data);}catch{/* Storage events provide the fallback. */}
}
export const sessionIdentity = (session: Pick<Session, 'workspace' | 'user'>) => `${session.workspace.id}:${session.user.id}`;
export const getSessionScope = () => current;
/** Compare a fresh cookie response without exposing or silently replacing the active credential. */
export function matchesVerifiedSession(session:Session){return current.phase==='active'&&current.identity===sessionIdentity(session)&&credential!==null&&credential===session.csrfToken;}
export function onSessionScope(listener: (scope: SessionScope, previous: SessionScope) => void) { listeners.add(listener); return () => { listeners.delete(listener); }; }
function publish(identity: string | null, phase: SessionScope['phase'], force = false) {
  if (!force && current.identity === identity && current.phase === phase) return;
  const previous = current;
  current = { identity, phase, generation: current.generation + 1 };
  for (const listener of listeners) listener(current, previous);
}
/** Called before React publishes a newly authenticated session. */
export function activateSessionScope(session: Session) { const changed = credential !== null && credential !== session.csrfToken; credential = session.csrfToken; publish(sessionIdentity(session), 'active', changed); }
/** Preserve pending work in its old identity while preventing any new writes. */
export function suspendSessionScope(force = false) { if (current.phase !== 'anonymous' || force) publish(current.identity, 'suspended', force); }
export function clearSessionScope() { credential = null; publish(null, 'anonymous'); }
export function sessionScopeMatches(session: Pick<Session, 'workspace' | 'user'>) { return current.phase === 'unknown' || current.phase === 'active' && current.identity === sessionIdentity(session); }

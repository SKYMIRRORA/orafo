import type { Session } from './types';

export type SessionScope = { identity: string | null; generation: number; phase: 'unknown' | 'active' | 'suspended' | 'anonymous' };
let current: SessionScope = { identity: null, generation: 0, phase: 'unknown' };
let credential: string | null = null;
const listeners = new Set<(scope: SessionScope, previous: SessionScope) => void>();
export const sessionIdentity = (session: Pick<Session, 'workspace' | 'user'>) => `${session.workspace.id}:${session.user.id}`;
export const getSessionScope = () => current;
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
export function suspendSessionScope() { if (current.phase !== 'anonymous') publish(current.identity, 'suspended'); }
export function clearSessionScope() { credential = null; publish(null, 'anonymous'); }
export function sessionScopeMatches(session: Pick<Session, 'workspace' | 'user'>) { return current.phase === 'unknown' || current.phase === 'active' && current.identity === sessionIdentity(session); }

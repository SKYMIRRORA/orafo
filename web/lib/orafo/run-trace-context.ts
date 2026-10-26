import type { SessionScope } from './session-scope';
/** Session events can arrive before React has rendered the next scope. */
export function runTraceSessionIsCurrent(identity: { workspaceId: string; actorId: string }, generation: number, current: SessionScope) {
  return current.phase === 'active' && current.generation === generation && current.identity === `${identity.workspaceId}:${identity.actorId}`;
}

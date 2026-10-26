import type { SessionScope } from './session-scope';
/** Session events can arrive before React has rendered the next scope. */
export function runTraceSessionIsCurrent(identity: { workspaceId: string; actorId: string }, generation: number, current: SessionScope) {
  return current.phase === 'active' && current.generation === generation && current.identity === `${identity.workspaceId}:${identity.actorId}`;
}

export type RunTraceFocusContext = {
  identity: { workspaceId: string; actorId: string };
  contextKey: string; sessionGeneration: number; route: string;
};

/** The dialog may close before an auxiliary-node snapshot has returned. */
export function runTraceFocusIsCurrent(original: RunTraceFocusContext, current: { contextKey: string; session: SessionScope; route: string; enabled: boolean }) {
  return current.enabled && original.contextKey === current.contextKey && original.route === current.route && runTraceSessionIsCurrent(original.identity, original.sessionGeneration, current.session);
}

/** A stale read must not focus a node or reopen an old workspace section. */
export async function readRunTraceFocus<T>(read: () => Promise<T>, isCurrent: () => boolean, focus: (value: T) => void) {
  if (!isCurrent()) return false;
  const value = await read();
  if (!isCurrent()) return false;
  focus(value);
  return true;
}

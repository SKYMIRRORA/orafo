import { useSyncExternalStore, type ReactNode } from 'react';
import { getSessionScope, onSessionScope } from '@/lib/orafo/session-scope';

const subscribe = (listener: () => void) => onSessionScope(() => listener());

/** Defer workspace projection until this exact account is active. AuthGate
 * keeps its old React subtree while verifying a session notice; evaluating a
 * render callback before this boundary would still read that suspended Store.
 * This grants no authority and leaves Store's own operation guards intact. */
export function WorkspaceSessionBoundary({ identity, render }: { identity: string; render: () => ReactNode }) {
 const scope = useSyncExternalStore(subscribe, getSessionScope, getSessionScope);
 return scope.phase === 'active' && scope.identity === identity ? render() : null;
}

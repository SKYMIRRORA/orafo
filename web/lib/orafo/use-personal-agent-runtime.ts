import { useEffect, useMemo, useSyncExternalStore } from 'react';
import { PersonalAgentRuntimeClient } from './personal-agent-runtime';
import { getSessionScope, onSessionScope } from './session-scope';
const subscribeSession = (listener: () => void) => onSessionScope(() => listener());

export function usePersonalAgentRuntime(namespace: string | null) {
  const session = useSyncExternalStore(subscribeSession, getSessionScope, getSessionScope);
  const client = useMemo(() => { const value = new PersonalAgentRuntimeClient(namespace ?? 'unverified', undefined, {requireDurableStorage:true,...(!namespace?{storage:null}:{})}); if (!namespace) value.dispose(); return value; }, [namespace, session.generation]);
  const snapshot = useSyncExternalStore(client.subscribe, client.getSnapshot, client.getSnapshot);
  useEffect(() => {
    if (namespace) { client.activate(); void client.initialize(); }
    return client.dispose;
  }, [client, namespace]);
  return { ...snapshot, initialize: client.initialize, openConversation: client.openConversation, newConversation: client.newConversation, send: client.send,
    refresh: client.refresh, controlRun: client.controlRun, reviewProposal: client.reviewProposal, loadEvents: client.loadEvents,
    refreshConversations: client.refreshConversations, loadMoreConversations: client.loadMoreConversations, loadOlderTurns: client.loadOlderTurns,
    setPolling: client.setPolling };
}
export type PersonalAgentRuntimeController = ReturnType<typeof usePersonalAgentRuntime>;

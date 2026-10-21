import { useEffect, useMemo, useSyncExternalStore } from 'react';
import { PersonalAgentRuntimeClient } from './personal-agent-runtime';

export function usePersonalAgentRuntime(namespace: string | null) {
  const client = useMemo(() => new PersonalAgentRuntimeClient(namespace ?? 'signed-out'), [namespace]);
  const snapshot = useSyncExternalStore(client.subscribe, client.getSnapshot, client.getSnapshot);
  useEffect(() => {
    client.activate();
    if (namespace) void client.initialize();
    return client.dispose;
  }, [client, namespace]);
  return { ...snapshot, initialize: client.initialize, openConversation: client.openConversation, newConversation: client.newConversation, send: client.send,
    refresh: client.refresh, controlRun: client.controlRun, reviewProposal: client.reviewProposal, loadEvents: client.loadEvents,
    refreshConversations: client.refreshConversations, loadMoreConversations: client.loadMoreConversations, loadOlderTurns: client.loadOlderTurns,
    setPolling: client.setPolling };
}
export type PersonalAgentRuntimeController = ReturnType<typeof usePersonalAgentRuntime>;

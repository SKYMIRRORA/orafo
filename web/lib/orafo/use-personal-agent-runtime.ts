import { useEffect, useMemo, useRef, useSyncExternalStore } from 'react';
import { PersonalAgentRuntimeClient } from './personal-agent-runtime';

export function usePersonalAgentRuntime(namespace: string | null, beforeCreate?: (conversationId: string) => void) {
  const preserveDraft = useRef(beforeCreate); preserveDraft.current = beforeCreate;
  const client = useMemo(() => new PersonalAgentRuntimeClient(namespace ?? 'signed-out', undefined, { beforeCreate: id => preserveDraft.current?.(id) }), [namespace]);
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

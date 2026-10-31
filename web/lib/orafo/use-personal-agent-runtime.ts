import { useEffect, useMemo, useRef, useSyncExternalStore } from 'react';
import { PersonalAgentRuntimeClient } from './personal-agent-runtime';
import { getSessionScope, onSessionScope } from './session-scope';
const subscribeSession = (listener: () => void) => onSessionScope(() => listener());

export function usePersonalAgentRuntime(namespace: string | null, beforeCreate?: (conversationId: string) => void, personaId?: string) {
  const preserveDraft = useRef(beforeCreate); preserveDraft.current = beforeCreate;
  const session = useSyncExternalStore(subscribeSession, getSessionScope, getSessionScope);
  const client = useMemo(() => { const value = new PersonalAgentRuntimeClient(namespace ?? 'unverified', undefined, { personaId, beforeCreate: id => preserveDraft.current?.(id), ...(!namespace ? {storage:null} : {}) }); if(!namespace)value.dispose(); return value; }, [namespace, personaId, session.generation]);
  const snapshot = useSyncExternalStore(client.subscribe, client.getSnapshot, client.getSnapshot);
  useEffect(() => {
    if (namespace) { client.activate(); void client.initialize(); }
    return client.dispose;
  }, [client, namespace]);
  return { ...snapshot, initialize: client.initialize, openConversation: client.openConversation, newConversation: client.newConversation, send: client.send,
    refresh: client.refresh, controlRun: client.controlRun, reviewProposal: client.reviewProposal, loadEvents: client.loadEvents,
    searchConversations: client.searchConversations, refreshConversations: client.refreshConversations, loadMoreConversations: client.loadMoreConversations, loadOlderTurns: client.loadOlderTurns,
    reportReadThrough: client.reportReadThrough, deleteConversation: client.deleteConversation, forkConversation: client.forkConversation, setPolling: client.setPolling };
}
export type PersonalAgentRuntimeController = ReturnType<typeof usePersonalAgentRuntime>;

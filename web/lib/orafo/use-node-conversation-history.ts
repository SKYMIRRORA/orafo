import { useEffect, useMemo, useSyncExternalStore } from 'react';
import { NodeConversationHistoryClient } from './node-conversation-history';
import { getSessionScope, onSessionScope } from './session-scope';
const subscribeSession = (listener: () => void) => onSessionScope(() => listener());

export function useNodeConversationHistory(namespace: string | null, projectId: string, branchId: string, targetObjectId: string) {
  const session = useSyncExternalStore(subscribeSession, getSessionScope, getSessionScope);
  const client = useMemo(() => { const value = new NodeConversationHistoryClient(projectId, branchId, namespace ?? 'unverified', undefined, namespace ? undefined : null, undefined, true); if (!namespace) value.dispose(); return value; }, [namespace, projectId, branchId, session.generation]);
  const snapshot = useSyncExternalStore(client.subscribe, client.getSnapshot, client.getSnapshot);
  useEffect(() => { if (namespace) { client.activate(); if (branchId) void client.initialize(targetObjectId); } return () => client.dispose(); }, [client, namespace]);
  useEffect(() => { if (namespace && branchId && !client.getSnapshot().loadingList) void client.selectTarget(targetObjectId); }, [client, namespace, targetObjectId, branchId, snapshot.loadingList]);
  return { client, snapshot };
}

import { useEffect, useMemo, useRef, useSyncExternalStore } from 'react';
import { NodeConversationHistoryClient } from './node-conversation-history';

export function useNodeConversationHistory(namespace: string, projectId: string, branchId: string, targetObjectId: string, beforeCreate?: (threadId: string, targetObjectId: string) => void) {
  const preserveDraft = useRef(beforeCreate); preserveDraft.current = beforeCreate;
  const client = useMemo(() => new NodeConversationHistoryClient(projectId, branchId, namespace, undefined, undefined, undefined, (threadId, target) => preserveDraft.current?.(threadId, target)), [namespace, projectId, branchId]);
  const snapshot = useSyncExternalStore(client.subscribe, client.getSnapshot, client.getSnapshot);
  useEffect(() => { client.activate(); if (branchId) void client.initialize(targetObjectId); return () => client.dispose(); }, [client]);
  useEffect(() => { if (branchId && !client.getSnapshot().loadingList) void client.selectTarget(targetObjectId); }, [client, targetObjectId, branchId, snapshot.loadingList]);
  return { client, snapshot };
}

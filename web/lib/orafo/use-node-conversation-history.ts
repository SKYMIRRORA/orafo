import { useEffect, useMemo, useRef, useSyncExternalStore } from 'react';
import { NodeConversationHistoryClient } from './node-conversation-history';

export function useNodeConversationHistory(namespace: string, projectId: string, branchId: string, targetObjectId: string, beforeCreate?: (threadId: string, targetObjectId: string) => void) {
  const preserveDraft = useRef(beforeCreate); preserveDraft.current = beforeCreate;
  const latestTarget = useRef(targetObjectId); latestTarget.current = targetObjectId;
  const initialized = useRef<NodeConversationHistoryClient | null>(null);
  const client = useMemo(() => new NodeConversationHistoryClient(projectId, branchId, namespace, undefined, undefined, undefined, (threadId, target) => preserveDraft.current?.(threadId, target)), [namespace, projectId, branchId]);
  const snapshot = useSyncExternalStore(client.subscribe, client.getSnapshot, client.getSnapshot);
  useEffect(() => {
    let alive = true; client.activate(); initialized.current = null;
    if (branchId) void (async () => { await client.refreshList(); if (!alive) return; initialized.current = client; await client.selectTarget(latestTarget.current); })();
    return () => { alive = false; if (initialized.current === client) initialized.current = null; client.dispose(); };
  }, [client]);
  useEffect(() => { if (branchId && initialized.current === client) void client.selectTarget(targetObjectId); }, [client, targetObjectId, branchId]);
  return { client, snapshot };
}

import { useEffect, useMemo, useRef, useSyncExternalStore } from 'react';
import { NodeConversationHistoryClient } from './node-conversation-history';
import { getSessionScope, onSessionScope } from './session-scope';
import type { CacheScope } from './cache/scope';
const subscribeSession = (listener: () => void) => onSessionScope(() => listener());

export function useNodeConversationHistory(namespace: string | null, projectId: string, branchId: string, targetObjectId: string, beforeCreate?: (threadId: string, targetObjectId: string) => void, exportScope?: CacheScope | null) {
  const preserveDraft = useRef(beforeCreate); preserveDraft.current = beforeCreate;
  const exportScopeRef=useRef(exportScope);exportScopeRef.current=exportScope;
  const session = useSyncExternalStore(subscribeSession, getSessionScope, getSessionScope);
  const latestTarget = useRef(targetObjectId); latestTarget.current = targetObjectId;
  const initialized = useRef<NodeConversationHistoryClient | null>(null);
  const client = useMemo(() => { const value = new NodeConversationHistoryClient(projectId, branchId, namespace ?? 'unverified', undefined, namespace ? undefined : null, undefined, (threadId, target) => preserveDraft.current?.(threadId, target),()=>exportScopeRef.current??null); if(!namespace)value.dispose(); return value; }, [namespace, projectId, branchId, session.generation]);
  const snapshot = useSyncExternalStore(client.subscribe, client.getSnapshot, client.getSnapshot);
  useEffect(() => {
    let alive = true; initialized.current = null;
    if(namespace){client.activate();if (branchId) void (async () => { await client.refreshList(); if (!alive) return; initialized.current = client; await client.selectTarget(latestTarget.current); })();}
    return () => { alive = false; if (initialized.current === client) initialized.current = null; client.dispose(); };
  }, [client,namespace,branchId]);
  useEffect(() => { if (namespace && branchId && initialized.current === client) void client.selectTarget(targetObjectId); }, [client,namespace,targetObjectId,branchId]);
  return { client, snapshot };
}

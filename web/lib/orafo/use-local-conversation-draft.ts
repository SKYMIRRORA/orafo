import { useEffect, useMemo, useSyncExternalStore } from 'react';
import { conversationDraftScopeKey, LocalConversationDraftStore, type ConversationDraftScope } from './local-conversation-draft';
import { TEXT_ONLY_DRAFT, type ConversationDraftManifest } from './conversation-draft-source';

export function useLocalConversationDraft(scope: ConversationDraftScope, manifest: ConversationDraftManifest = TEXT_ONLY_DRAFT) {
  const key = conversationDraftScopeKey(scope), manifestKey = JSON.stringify(manifest);
  const client = useMemo(() => new LocalConversationDraftStore(scope, undefined, undefined, undefined, manifest), [key, manifestKey]);
  const snapshot = useSyncExternalStore(client.subscribe, client.getSnapshot, client.getSnapshot);
  useEffect(() => {
    const changed = (event: StorageEvent) => { if (client.isStorageEvent(event.key)) client.refreshAlternatives(); };
    const flush = () => client.flush();
    const leaving = (event: BeforeUnloadEvent) => { if (client.getSnapshot().text && !client.getSnapshot().saved) { event.preventDefault(); event.returnValue = ''; } };
    window.addEventListener('storage', changed); window.addEventListener('pagehide', flush); window.addEventListener('beforeunload', leaving);
    return () => { client.flush(); window.removeEventListener('storage', changed); window.removeEventListener('pagehide', flush); window.removeEventListener('beforeunload', leaving); };
  }, [client]);
  return { client, snapshot };
}
